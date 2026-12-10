// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// PoolConfig is the part of HikariCP's configuration the pool
// reproduces.
type PoolConfig struct {
	Conn *ConnConfig
	// Name is HikariCP's poolName; it begins the pool's messages.
	Name string
	// MaxSize is maximumPoolSize.
	MaxSize int
	// ConnectionTimeout is how long a caller waits for a connection.
	ConnectionTimeout time.Duration
	// ValidationTimeout bounds the liveness check of an idle
	// connection.
	ValidationTimeout time.Duration
	// AutoCommit and ReadOnly are the state a connection is handed
	// out in.
	AutoCommit bool
	ReadOnly   bool
	// Isolation is the configured transactionIsolation, 0 for the
	// server's default.
	Isolation int
	// Schema is HikariCP's schema setting, applied to each new
	// connection with pgjdbc's setSchema; InitSQL is connectionInitSql,
	// run after it as a statement of its own.
	Schema  string
	InitSQL string
	// NoFailFast is a negative initializationFailTimeout: a first
	// connection that cannot be made is retried until the connection
	// timeout like any other, instead of failing the pool's start.
	NoFailFast bool
}

// aliveBypassWindow is HikariCP's: a connection idle for longer is
// checked before it is handed out.
const aliveBypassWindow = 500 * time.Millisecond

// Pool hands out connections as HikariCP's ConcurrentBag does. A
// thread that returned a connection while nobody was waiting is
// offered that connection again before any other. Otherwise the most
// recently returned connection is offered. A new connection is opened
// while fewer than MaxSize exist, and a wait past that ends in
// SQLTransientConnectionException.
type Pool struct {
	cfg *PoolConfig

	mu   sync.Mutex
	idle []*Conn // a stack: last returned, first borrowed
	// local is the thread-local list. The key is the borrower passed
	// to Get (a *java.Thread). The most recently returned connection
	// is last. owner says which list an idle connection sits in.
	local   map[any][]*Conn
	owner   map[*Conn]any
	total   int
	waiting int
	wake    chan struct{}
	closed  bool
	// isolation is the level connections are reset to: the configured
	// one, or the server's default read from the first connection.
	isolation   int
	initialised bool
	lastFailure *SQLError
}

// NewPool validates nothing and opens nothing: HikariCP under Spring
// Boot starts its pool on the first getConnection.
func NewPool(cfg *PoolConfig) *Pool {
	return &Pool{
		cfg:   cfg,
		wake:  make(chan struct{}, 1),
		local: map[any][]*Conn{},
		owner: map[*Conn]any{},
	}
}

// Name is the pool name.
func (p *Pool) Name() string { return p.cfg.Name }

// Close closes every idle connection and refuses new borrows.
func (p *Pool) Close() {
	p.mu.Lock()
	idle := p.idle
	p.idle = nil
	p.closed = true
	p.mu.Unlock()
	for _, c := range idle {
		c.Close()
	}
}

func (p *Pool) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Get is HikariDataSource.getConnection. borrower is the calling
// java thread, or nil when the caller has none; a thread is handed
// back a connection it returned while the pool had no waiters.
func (p *Pool) Get(ctx context.Context, borrower any) (*PooledConn, *SQLError) {
	start := time.Now()
	deadline := start.Add(p.cfg.ConnectionTimeout)
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, &SQLError{Class: ClassSQLException, Message: "HikariDataSource HikariDataSource (" + p.cfg.Name + ") has been closed."}
		}
		var conn *Conn
		create := false
		switch {
		case len(p.idle) > 0:
			conn = p.take(borrower)
		case p.total < p.cfg.MaxSize:
			p.total++
			create = true
		default:
			p.waiting++
		}
		first := !p.initialised
		p.mu.Unlock()

		if conn != nil {
			if conn.IsClosed() || (time.Since(conn.lastUsed) > aliveBypassWindow && !p.alive(ctx, conn)) {
				p.discard(conn)
				continue
			}
			return p.proxy(conn, borrower), nil
		}
		if create {
			conn, err := p.open(ctx, first)
			if err == nil {
				return p.proxy(conn, borrower), nil
			}
			p.mu.Lock()
			p.total--
			p.lastFailure = err
			p.mu.Unlock()
			p.signal()
			if first && !p.cfg.NoFailFast {
				// HikariCP fails fast when its first connection
				// cannot be made.
				return nil, &SQLError{Class: ClassPoolInitialization, Runtime: true, Cause: err,
					Message: "Failed to initialize pool: " + err.Message}
			}
			if time.Now().Before(deadline) {
				time.Sleep(min(250*time.Millisecond, time.Until(deadline)))
				continue
			}
			return nil, p.timeout(start)
		}

		// Wait for a connection to come back.
		timer := time.NewTimer(time.Until(deadline))
		timedOut := false
		select {
		case <-p.wake:
		case <-timer.C:
			timedOut = true
		case <-ctx.Done():
			timedOut = true
		}
		timer.Stop()
		p.mu.Lock()
		p.waiting--
		p.mu.Unlock()
		if timedOut {
			return nil, p.timeout(start)
		}
	}
}

func (p *Pool) alive(ctx context.Context, c *Conn) bool {
	ctx, cancel := context.WithTimeout(ctx, p.cfg.ValidationTimeout)
	defer cancel()
	return c.IsValid(ctx)
}

func (p *Pool) timeout(start time.Time) *SQLError {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := &SQLError{Class: ClassTransientConnection,
		Message: fmt.Sprintf("%s - Connection is not available, request timed out after %dms (total=%d, active=%d, idle=%d, waiting=%d)",
			p.cfg.Name, time.Since(start).Milliseconds(), p.total, p.total-len(p.idle), len(p.idle), p.waiting)}
	if p.lastFailure != nil {
		e.SQLState = p.lastFailure.SQLState
		e.Cause = p.lastFailure
		e.Next = p.lastFailure
	}
	return e
}

// open creates a physical connection and sets it up as
// PoolBase.setupConnection does.
func (p *Pool) open(ctx context.Context, first bool) (*Conn, *SQLError) {
	conn, err := Dial(ctx, p.cfg.Conn)
	if err != nil {
		return nil, err
	}
	fail := func(err *SQLError) (*Conn, *SQLError) {
		conn.Close()
		return nil, err
	}
	conn.readOnly = p.cfg.ReadOnly
	conn.autoCommit = p.cfg.AutoCommit
	if first {
		// HikariCP reads the server's default isolation level from
		// its first connection.
		level, err := conn.TransactionIsolation(ctx)
		if err != nil {
			return fail(err)
		}
		p.mu.Lock()
		p.isolation = level
		if p.cfg.Isolation != 0 {
			p.isolation = p.cfg.Isolation
		}
		defaultLevel := level
		p.initialised = true
		p.mu.Unlock()
		if p.cfg.Isolation != 0 && p.cfg.Isolation != defaultLevel {
			if err := conn.SetTransactionIsolation(ctx, p.cfg.Isolation); err != nil {
				return fail(err)
			}
		}
	} else if p.cfg.Isolation != 0 {
		if err := conn.SetTransactionIsolation(ctx, p.cfg.Isolation); err != nil {
			return fail(err)
		}
	}
	if p.cfg.Schema != "" {
		// PgConnection.setSchema: a statement of its own, and no
		// commit follows it.
		st := NewStatement(conn)
		if _, err := st.ExecuteUpdate(ctx, "SET SESSION search_path TO '"+EscapeLiteral(p.cfg.Schema)+"'"); err != nil {
			return fail(err)
		}
	}
	if sql := p.cfg.InitSQL; sql != "" {
		st := NewStatement(conn)
		if _, err := st.Execute(ctx, sql); err != nil {
			return fail(err)
		}
		// HikariCP commits after it only when internal queries are
		// isolated, which the pack refuses: with auto-commit off the
		// transaction these statements opened stays open, and the
		// application's first transaction continues it. Fixture:
		// jdbc/datasource-relaxed-keys.
	}
	return conn, nil
}

func (p *Pool) discard(c *Conn) {
	c.Close()
	p.mu.Lock()
	p.total--
	p.mu.Unlock()
	p.signal()
}

// take removes one idle connection. The borrower's own last return
// wins; otherwise the stack top does. The lock is held.
func (p *Pool) take(borrower any) *Conn {
	if c := p.takeLocal(borrower); c != nil {
		return c
	}
	c := p.idle[len(p.idle)-1]
	p.idle = p.idle[:len(p.idle)-1]
	p.forget(c)
	return c
}

// takeLocal removes the borrower's most recently returned connection
// that is still idle. Connections taken by someone else are dropped
// from the list.
func (p *Pool) takeLocal(borrower any) *Conn {
	if borrower == nil {
		return nil
	}
	list := p.local[borrower]
	for i := len(list) - 1; i >= 0; i-- {
		c := list[i]
		if p.owner[c] != borrower || !p.dropIdle(c) {
			continue
		}
		delete(p.owner, c)
		kept := list[:0]
		for _, x := range list[:i] {
			if p.owner[x] == borrower {
				kept = append(kept, x)
			}
		}
		if len(kept) == 0 {
			delete(p.local, borrower)
		} else {
			p.local[borrower] = kept
		}
		return c
	}
	delete(p.local, borrower)
	return nil
}

func (p *Pool) dropIdle(c *Conn) bool {
	for i, x := range p.idle {
		if x == c {
			p.idle = append(p.idle[:i], p.idle[i+1:]...)
			return true
		}
	}
	return false
}

// forget drops the connection from its returner's list. The lock is
// held. The connection is no longer idle.
func (p *Pool) forget(c *Conn) {
	borrower, ok := p.owner[c]
	if !ok {
		return
	}
	delete(p.owner, c)
	list := p.local[borrower]
	for i, x := range list {
		if x == c {
			p.local[borrower] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(p.local[borrower]) == 0 {
		delete(p.local, borrower)
	}
}

func (p *Pool) proxy(c *Conn, borrower any) *PooledConn {
	p.mu.Lock()
	isolation := p.isolation
	p.mu.Unlock()
	return &PooledConn{pool: p, conn: c, borrower: borrower, autoCommit: p.cfg.AutoCommit, readOnly: p.cfg.ReadOnly, isolation: isolation}
}

// Dirty bits, as HikariCP tracks them.
const (
	dirtyReadOnly = 1 << iota
	dirtyAutoCommit
	dirtyIsolation
)

// PooledConn is HikariCP's connection proxy: it remembers what the
// borrower changed and puts it back when the connection is returned,
// rolls back work left uncommitted, and drops the physical connection
// after an error that means it is broken.
type PooledConn struct {
	pool *Pool
	// conn is nil once the proxy is closed or the connection evicted.
	conn    *Conn
	evicted bool
	// borrower is the java thread this proxy was handed to.
	borrower    any
	autoCommit  bool
	readOnly    bool
	isolation   int
	dirty       int
	commitDirty bool
}

var errClosed = &SQLError{Class: ClassSQLException, Message: "Connection is closed"}

// broken says whether HikariCP evicts a connection after this error:
// SQL state class 08 or one of its listed states, on the exception or
// one chained after it.
func broken(e *SQLError) bool {
	for depth := 0; e != nil && depth < 10; depth++ {
		switch {
		case strings.HasPrefix(e.SQLState, "08"):
			return true
		case e.SQLState == "0A000", e.SQLState == "57P01", e.SQLState == "57P02", e.SQLState == "57P03",
			e.SQLState == "01002", e.SQLState == "JZ0C0", e.SQLState == "JZ0C1":
			return true
		}
		e = e.Next
	}
	return false
}

func (pc *PooledConn) check(err *SQLError) *SQLError {
	if err != nil && pc.conn != nil && broken(err) {
		pc.evicted = true
		conn := pc.conn
		pc.conn = nil
		pc.pool.discard(conn)
	}
	return err
}

// Check passes an error the driver raised without the server through
// the pool's eviction rule, as HikariCP's proxies pass every
// SQLException a JDBC call throws: after one whose SQL state says the
// connection is unusable (a JDBC method the driver does not implement
// has state 0A000, which is on HikariCP's list) the connection is
// closed. Fixture: jdbc/review-sql-parameter-value-scale.
func (pc *PooledConn) Check(err *SQLError) *SQLError { return pc.check(err) }

// IsClosed is Connection.isClosed on the proxy.
func (pc *PooledConn) IsClosed() bool { return pc.conn == nil }

// PID is the backend process id, 0 when closed.
func (pc *PooledConn) PID() uint32 {
	if pc.conn == nil {
		return 0
	}
	return pc.conn.PID()
}

// AutoCommit is Connection.getAutoCommit.
func (pc *PooledConn) AutoCommit() bool {
	if pc.conn == nil {
		return pc.autoCommit
	}
	return pc.conn.AutoCommit()
}

// SetAutoCommit is Connection.setAutoCommit.
func (pc *PooledConn) SetAutoCommit(ctx context.Context, on bool) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	if err := pc.check(pc.conn.SetAutoCommit(ctx, on)); err != nil {
		return err
	}
	pc.autoCommit = on
	pc.dirty |= dirtyAutoCommit
	return nil
}

// ReadOnly is Connection.isReadOnly.
func (pc *PooledConn) ReadOnly() bool {
	if pc.conn == nil {
		return pc.readOnly
	}
	return pc.conn.ReadOnly()
}

// SetReadOnly is Connection.setReadOnly.
func (pc *PooledConn) SetReadOnly(on bool) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	if err := pc.check(pc.conn.SetReadOnly(on)); err != nil {
		return err
	}
	pc.readOnly = on
	pc.commitDirty = false
	pc.dirty |= dirtyReadOnly
	return nil
}

// TransactionIsolation is Connection.getTransactionIsolation.
func (pc *PooledConn) TransactionIsolation(ctx context.Context) (int, *SQLError) {
	if pc.conn == nil {
		return 0, errClosed
	}
	level, err := pc.conn.TransactionIsolation(ctx)
	return level, pc.check(err)
}

// SetTransactionIsolation is Connection.setTransactionIsolation.
func (pc *PooledConn) SetTransactionIsolation(ctx context.Context, level int) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	if err := pc.check(pc.conn.SetTransactionIsolation(ctx, level)); err != nil {
		return err
	}
	pc.isolation = level
	pc.dirty |= dirtyIsolation
	return nil
}

// Commit is Connection.commit.
func (pc *PooledConn) Commit(ctx context.Context) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	err := pc.check(pc.conn.Commit(ctx))
	if err == nil {
		pc.commitDirty = false
	}
	return err
}

// Rollback is Connection.rollback.
func (pc *PooledConn) Rollback(ctx context.Context) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	err := pc.check(pc.conn.Rollback(ctx))
	if err == nil {
		pc.commitDirty = false
	}
	return err
}

// NextSavepointID is the id of the next unnamed savepoint of the
// physical connection.
func (pc *PooledConn) NextSavepointID() (int, *SQLError) {
	if pc.conn == nil {
		return 0, errClosed
	}
	return pc.conn.NextSavepointID(), nil
}

// SetSavepoint is Connection.setSavepoint.
func (pc *PooledConn) SetSavepoint(ctx context.Context, name string) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	pc.commitDirty = pc.commitDirty || !pc.autoCommit
	return pc.check(pc.conn.SetSavepoint(ctx, name))
}

// RollbackToSavepoint is Connection.rollback(Savepoint).
func (pc *PooledConn) RollbackToSavepoint(ctx context.Context, name string) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	return pc.check(pc.conn.RollbackToSavepoint(ctx, name))
}

// ReleaseSavepoint is Connection.releaseSavepoint.
func (pc *PooledConn) ReleaseSavepoint(ctx context.Context, name string) *SQLError {
	if pc.conn == nil {
		return errClosed
	}
	return pc.check(pc.conn.ReleaseSavepoint(ctx, name))
}

// Run runs statements for a Statement on this connection.
func (pc *PooledConn) Run(ctx context.Context, queries []Bound, suppressBegin bool) ([]*Result, *SQLError) {
	if pc.conn == nil {
		return nil, errClosed
	}
	if !pc.autoCommit {
		pc.commitDirty = true
	}
	res, err := pc.conn.Run(ctx, queries, suppressBegin)
	return res, pc.check(err)
}

// Catalog returns the database name the physical connection has
// already asked the server for, if it has.
func (pc *PooledConn) Catalog() (string, bool) {
	if pc.conn == nil {
		return "", false
	}
	return pc.conn.catalog, pc.conn.hasCatalog
}

// SetCatalog remembers the database name for the physical connection.
func (pc *PooledConn) SetCatalog(name string) {
	if pc.conn != nil {
		pc.conn.catalog, pc.conn.hasCatalog = name, true
	}
}

// NewPortal names a cursor on the physical connection.
func (pc *PooledConn) NewPortal() string {
	if pc.conn == nil {
		return ""
	}
	return pc.conn.NewPortal()
}

// Fetch reads more rows of a cursor.
func (pc *PooledConn) Fetch(ctx context.Context, portal string, rows int32) (*Result, *SQLError) {
	if pc.conn == nil {
		return nil, errClosed
	}
	res, err := pc.conn.Fetch(ctx, portal, rows)
	return res, pc.check(err)
}

// ClosePortal closes a cursor with the next exchange.
func (pc *PooledConn) ClosePortal(portal string) {
	if pc.conn != nil {
		pc.conn.ClosePortal(portal)
	}
}

// Cancel cancels what the connection is running.
func (pc *PooledConn) Cancel() {
	if conn := pc.conn; conn != nil {
		conn.Cancel()
	}
}

// Close is Connection.close on the proxy: the connection goes back to
// the pool in the state the pool hands connections out in.
func (pc *PooledConn) Close(ctx context.Context) *SQLError {
	conn := pc.conn
	if conn == nil {
		return nil
	}
	var failure *SQLError
	if pc.commitDirty && !pc.autoCommit {
		failure = conn.Rollback(ctx)
	}
	if failure == nil && pc.dirty != 0 {
		p := pc.pool
		if pc.dirty&dirtyReadOnly != 0 && pc.readOnly != p.cfg.ReadOnly {
			failure = conn.SetReadOnly(p.cfg.ReadOnly)
		}
		if failure == nil && pc.dirty&dirtyAutoCommit != 0 && pc.autoCommit != p.cfg.AutoCommit {
			failure = conn.SetAutoCommit(ctx, p.cfg.AutoCommit)
		}
		p.mu.Lock()
		isolation := p.isolation
		p.mu.Unlock()
		if failure == nil && pc.dirty&dirtyIsolation != 0 && pc.isolation != isolation {
			failure = conn.SetTransactionIsolation(ctx, isolation)
		}
	}
	pc.conn = nil
	if failure != nil && broken(failure) || conn.IsClosed() {
		pc.pool.discard(conn)
		return nil
	}
	conn.lastUsed = time.Now()
	p := pc.pool
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		conn.Close()
		return failure
	}
	p.idle = append(p.idle, conn)
	// HikariCP keeps a returned connection on the returning thread's
	// list only when nobody is waiting. A waiter takes the stack top.
	if p.waiting == 0 && pc.borrower != nil {
		p.owner[conn] = pc.borrower
		p.local[pc.borrower] = append(p.local[pc.borrower], conn)
	}
	p.mu.Unlock()
	p.signal()
	return failure
}
