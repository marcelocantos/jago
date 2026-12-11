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
	// InitializationFailTimeout is initializationFailTimeout in
	// milliseconds: when the pool starts it tries one connection
	// (positive: and fails the start if it cannot be made; zero: and
	// carries on; negative: it does not try). Only 1, 0 and negative
	// values are accepted by the data source.
	InitializationFailTimeout int64
	// MinIdle, IdleTimeout, MaxLifetime and KeepaliveTime are HikariCP's
	// minimumIdle, idleTimeout, maxLifetime and keepaliveTime, after
	// HikariConfig.validateNumerics (pool_lifecycle.go).
	MinIdle       int
	IdleTimeout   time.Duration
	MaxLifetime   time.Duration
	KeepaliveTime time.Duration
}

// aliveBypassWindow is HikariCP's: a connection idle for longer is
// checked before it is handed out.
const aliveBypassWindow = 500 * time.Millisecond

// threadListMax is how many returned connections ConcurrentBag keeps
// on a thread's own list.
const threadListMax = 16

// Bag entry states (ConcurrentBag.IConcurrentBagEntry).
const (
	entryNotInUse = iota
	entryInUse
	entryRemoved
	// entryReserved is a connection the housekeeper or a keepalive
	// task has taken aside: neither idle nor in use.
	entryReserved
)

// entry is a PoolEntry in HikariCP's ConcurrentBag.
type entry struct {
	conn         *Conn
	state        int
	lastAccessed time.Time
	evicted      bool
	// endOfLife and keepalive are the entry's maxLifetime and
	// keepaliveTime tasks (PoolEntry.setFutureEol, setKeepalive).
	endOfLife *time.Timer
	keepalive *time.Timer
}

// Pool hands out connections as HikariCP's ConcurrentBag does
// (HikariCP 6.3.3 and 7.1.0, com.zaxxer.hikari.util.ConcurrentBag.borrow
// and requite, which agree on this): a borrowing thread first walks
// its own list of connections it returned, newest first, dropping each
// entry it looks at; then it scans the shared list of every connection
// in the order they were created and takes the first idle one; then it
// waits, first come first served, for one to be handed over. A
// returned connection goes to the longest waiter if there is one, and
// otherwise onto the returning thread's list (at most 16 entries).
// HikariCP opens connections in the background up to the pool's size;
// this pool opens one when a borrower finds none idle, which puts it at
// the same place in the shared list. Fixtures:
// jdbc/r2-pool-session-state-and-thread-bag, jdbc/r3-pool-*.
type Pool struct {
	cfg *PoolConfig

	mu sync.Mutex
	// shared is the bag's sharedList: every connection, in the order
	// it was added.
	shared []*entry
	// local are the thread-local lists, keyed by the borrower passed
	// to Get (a *java.Thread); newest last.
	local map[any][]*entry
	// opening counts connections being opened.
	opening int
	// waiters are the borrowers waiting for a hand-over, oldest first.
	waiters []chan *entry
	closed  bool
	// isolation is the level connections are reset to: the configured
	// one, or the server's default read from the first connection.
	isolation   int
	initialised bool
	lastFailure *SQLError
	// started is a HikariPool built (the first getConnection);
	// housekeeping stops the housekeeper.
	started      bool
	starting     chan struct{}
	housekeeping chan struct{}
	// pendingAdds are PoolEntryCreator tasks queued for the single
	// connection-adder; adderRunning says the adder is working.
	pendingAdds  int
	adderRunning bool
}

// NewPool validates nothing and opens nothing: HikariCP under Spring
// Boot starts its pool on the first getConnection.
func NewPool(cfg *PoolConfig) *Pool {
	return &Pool{cfg: cfg, local: map[any][]*entry{}}
}

// Name is the pool name.
func (p *Pool) Name() string { return p.cfg.Name }

// MaxSize is maximumPoolSize.
func (p *Pool) MaxSize() int { return p.cfg.MaxSize }

// MinIdle is the minimumIdle HikariCP is using, which is maximumPoolSize
// when the setting was left unset.
func (p *Pool) MinIdle() int { return p.cfg.MinIdle }

// Close closes every idle connection and refuses new borrows.
func (p *Pool) Close() {
	p.mu.Lock()
	var idle []*entry
	for _, e := range p.shared {
		if e.state == entryNotInUse {
			e.state = entryRemoved
			idle = append(idle, e)
		}
	}
	p.closed = true
	if p.housekeeping != nil {
		close(p.housekeeping)
		p.housekeeping = nil
	}
	for _, e := range p.shared {
		e.stopTasks()
	}
	p.mu.Unlock()
	for _, e := range idle {
		e.conn.Close()
	}
}

// Counts are HikariPoolMXBean's getTotalConnections,
// getActiveConnections, getIdleConnections and
// getThreadsAwaitingConnection.
func (p *Pool) Counts() (total, active, idle, waiting int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.counts()
}

func (p *Pool) counts() (total, active, idle, waiting int) {
	for _, e := range p.shared {
		switch e.state {
		case entryInUse:
			active++
		case entryNotInUse:
			idle++
		}
	}
	return len(p.shared), active, idle, len(p.waiters)
}

// SoftEvict is HikariPoolMXBean.softEvictConnections: idle connections
// are closed now (and leave the calling thread's own list), connections
// in use when they come back.
func (p *Pool) SoftEvict(borrower any) {
	p.mu.Lock()
	var idle []*entry
	for _, e := range p.shared {
		e.evicted = true
		if e.state == entryNotInUse {
			idle = append(idle, e)
		}
	}
	p.mu.Unlock()
	for _, e := range idle {
		p.mu.Lock()
		if e.state != entryNotInUse {
			p.mu.Unlock()
			continue
		}
		e.state = entryInUse
		p.mu.Unlock()
		p.remove(e, borrower)
	}
}

// Get is HikariDataSource.getConnection (HikariPool.getConnection):
// borrow, then close and borrow again a connection that was evicted or
// that, idle for more than 500 ms, fails its check. borrower is the
// calling java thread, or nil when the caller has none.
func (p *Pool) Get(ctx context.Context, borrower any) (*PooledConn, *SQLError) {
	if err := p.start(ctx); err != nil {
		return nil, err
	}
	start := time.Now()
	deadline := start.Add(p.cfg.ConnectionTimeout)
	for {
		e, err := p.borrow(ctx, borrower, deadline, start)
		if err != nil {
			return nil, err
		}
		if e.evicted || e.conn.IsClosed() || (time.Since(e.lastAccessed) > aliveBypassWindow && !p.alive(ctx, e.conn)) {
			p.remove(e, borrower)
			if time.Now().After(deadline) {
				return nil, p.timeout(start)
			}
			continue
		}
		return p.proxy(e, borrower), nil
	}
}

// borrow is ConcurrentBag.borrow.
func (p *Pool) borrow(ctx context.Context, borrower any, deadline, start time.Time) (*entry, *SQLError) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, &SQLError{Class: ClassSQLException, Message: "HikariDataSource HikariDataSource (" + p.cfg.Name + ") has been closed."}
		}
		if borrower != nil {
			list := p.local[borrower]
			for i := len(list) - 1; i >= 0; i-- {
				e := list[i]
				list = list[:i]
				if e.state == entryNotInUse {
					e.state = entryInUse
					p.local[borrower] = list
					p.mu.Unlock()
					return e, nil
				}
			}
			delete(p.local, borrower)
		}
		for _, e := range p.shared {
			if e.state == entryNotInUse {
				e.state = entryInUse
				p.mu.Unlock()
				return e, nil
			}
		}
		if len(p.shared)+p.opening < p.cfg.MaxSize {
			// addBagItem: a new connection, taken by this borrower.
			p.opening++
			first := !p.initialised
			p.mu.Unlock()
			conn, err := p.open(ctx, first)
			p.mu.Lock()
			p.opening--
			if err == nil {
				e := &entry{conn: conn, state: entryInUse, lastAccessed: time.Now()}
				p.shared = append(p.shared, e)
				p.scheduleTasks(e)
				p.mu.Unlock()
				return e, nil
			}
			p.lastFailure = err
			p.mu.Unlock()
			if time.Now().Before(deadline) {
				time.Sleep(min(250*time.Millisecond, time.Until(deadline)))
				continue
			}
			return nil, p.timeout(start)
		}
		// Wait for a hand-over (the bag's handoffQueue, which is fair).
		ch := make(chan *entry, 1)
		p.waiters = append(p.waiters, ch)
		p.mu.Unlock()
		timer := time.NewTimer(time.Until(deadline))
		select {
		case e := <-ch:
			timer.Stop()
			return e, nil
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
		p.mu.Lock()
		for i, w := range p.waiters {
			if w == ch {
				p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
				break
			}
		}
		p.mu.Unlock()
		select {
		case e := <-ch:
			// Handed over as the wait ended.
			return e, nil
		default:
		}
		return nil, p.timeout(start)
	}
}

// requite is ConcurrentBag.requite: the connection goes to the longest
// waiter, or onto the returning thread's own list.
func (p *Pool) requite(e *entry, borrower any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e.lastAccessed = time.Now()
	if p.closed {
		e.state = entryRemoved
		go e.conn.Close()
		return
	}
	if len(p.waiters) > 0 {
		ch := p.waiters[0]
		p.waiters = p.waiters[1:]
		e.state = entryInUse
		ch <- e
		return
	}
	e.state = entryNotInUse
	if borrower != nil && len(p.local[borrower]) < threadListMax {
		p.local[borrower] = append(p.local[borrower], e)
	}
}

// remove is HikariPool.closeConnection: the connection leaves the
// shared list and the removing thread's own list, and is closed.
func (p *Pool) remove(e *entry, borrower any) {
	p.mu.Lock()
	e.state = entryRemoved
	e.stopTasks()
	for i, x := range p.shared {
		if x == e {
			p.shared = append(p.shared[:i], p.shared[i+1:]...)
			break
		}
	}
	if borrower != nil {
		list := p.local[borrower]
		for i, x := range list {
			if x == e {
				p.local[borrower] = append(list[:i], list[i+1:]...)
				break
			}
		}
	}
	closed := p.closed
	p.mu.Unlock()
	e.conn.Close()
	if !closed {
		// closeConnection: fillPool(false) once the connection is
		// closed.
		p.fillPool()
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
	total, active, idle, waiting := p.counts()
	e := &SQLError{Class: ClassTransientConnection,
		Message: fmt.Sprintf("%s - Connection is not available, request timed out after %dms (total=%d, active=%d, idle=%d, waiting=%d)",
			p.cfg.Name, time.Since(start).Milliseconds(), total, active, idle, waiting)}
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

func (p *Pool) proxy(e *entry, borrower any) *PooledConn {
	p.mu.Lock()
	isolation := p.isolation
	p.mu.Unlock()
	return &PooledConn{pool: p, conn: e.conn, entry: e, borrower: borrower, autoCommit: p.cfg.AutoCommit, readOnly: p.cfg.ReadOnly, isolation: isolation}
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
	entry   *entry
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
		// ProxyConnection.checkException: PoolEntry.evict, by the
		// borrowing thread.
		pc.evicted = true
		pc.conn = nil
		pc.pool.remove(pc.entry, pc.borrower)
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

// Execute runs one execution on this connection.
func (pc *PooledConn) Execute(ctx context.Context, ex *Exec) ([]*Result, *SQLError) {
	if pc.conn == nil {
		return nil, errClosed
	}
	if !pc.autoCommit {
		pc.commitDirty = true
	}
	res, err := pc.conn.Execute(ctx, ex)
	return res, pc.check(err)
}

// ExecuteBatch runs a batch on this connection. The handler's final
// error goes through Check.
func (pc *PooledConn) ExecuteBatch(ctx context.Context, b *BatchExec, sink BatchSink) {
	if pc.conn == nil {
		sink.Group(nil, errClosed)
		return
	}
	if !pc.autoCommit {
		pc.commitDirty = true
	}
	pc.conn.ExecuteBatch(ctx, b, sink)
}

// Borrow and Release use the physical connection's statement cache.
func (pc *PooledConn) Borrow(key string, size int64, natives int) *CachedQuery {
	if pc.conn == nil {
		return newUncachedQuery(natives)
	}
	return pc.conn.Borrow(key, size, natives)
}

func (pc *PooledConn) Release(q *CachedQuery) {
	if pc.conn != nil {
		pc.conn.Release(q)
	}
}

// ParameterStatus is the value the server last reported for a
// run-time parameter, "" when closed or unknown.
func (pc *PooledConn) ParameterStatus(name string) string {
	if pc.conn == nil {
		return ""
	}
	return pc.conn.pc.ParameterStatus(name)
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

// Close is Connection.close on the proxy, by the thread that borrowed
// it.
func (pc *PooledConn) Close(ctx context.Context) *SQLError { return pc.CloseBy(ctx, pc.borrower) }

// CloseBy is Connection.close on the proxy by the given thread: the
// connection goes back to the pool in the state the pool hands
// connections out in, onto that thread's own list (ConcurrentBag.requite
// uses the returning thread's list, not the borrower's).
func (pc *PooledConn) CloseBy(ctx context.Context, returner any) *SQLError {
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
		pc.pool.remove(pc.entry, returner)
		return nil
	}
	// HikariPool.recycle: a connection marked evicted while in use is
	// closed instead of returned.
	pc.pool.mu.Lock()
	evicted := pc.entry.evicted
	pc.pool.mu.Unlock()
	if evicted {
		pc.pool.remove(pc.entry, returner)
		return failure
	}
	pc.pool.requite(pc.entry, returner)
	return failure
}
