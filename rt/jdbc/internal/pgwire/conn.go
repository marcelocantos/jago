// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

func itoa(i int) string { return strconv.Itoa(i) }

// JDBC transaction isolation levels (java.sql.Connection constants).
const (
	IsolationReadUncommitted = 1
	IsolationReadCommitted   = 2
	IsolationRepeatableRead  = 4
	IsolationSerializable    = 8
)

// IsolationName is the SQL name of a JDBC isolation level, "" for a
// level PostgreSQL does not have.
func IsolationName(level int) string {
	switch level {
	case IsolationReadUncommitted:
		return "READ UNCOMMITTED"
	case IsolationReadCommitted:
		return "READ COMMITTED"
	case IsolationRepeatableRead:
		return "REPEATABLE READ"
	case IsolationSerializable:
		return "SERIALIZABLE"
	}
	return ""
}

// ConnConfig is what a physical connection is opened with.
type ConnConfig struct {
	Host     string
	Port     int
	Database string
	User     string
	Password string
	// SSLMode is pgjdbc's sslmode: disable, allow, prefer, require,
	// verify-ca or verify-full.
	SSLMode     string
	SSLRootCert string
	SSLCert     string
	SSLKey      string
	// Startup are the startup-packet parameters after user and
	// database, as pgjdbc sends them.
	Startup        map[string]string
	ConnectTimeout time.Duration
	// PrepareThreshold and CacheQueries are pgjdbc's prepareThreshold
	// and preparedStatementCacheQueries (warm.go); zero values are
	// meant, so a caller sets the defaults.
	PrepareThreshold int
	CacheQueries     int
	// LoginTimeout bounds the whole connection attempt, the
	// authentication included (pgjdbc's loginTimeout); zero is no
	// bound.
	LoginTimeout time.Duration
}

// Conn is one physical connection that behaves as a pgjdbc
// PgConnection: auto-commit and read-only are client-side state, BEGIN
// is sent with the first statement of a transaction, and a commit or
// rollback of a transaction that sent nothing sends nothing.
type Conn struct {
	pc         *pgconn.PgConn
	autoCommit bool
	readOnly   bool
	// failCause is the error that failed the current transaction;
	// pgjdbc chains it as the cause of later errors in it.
	failCause *SQLError
	lastUsed  time.Time
	// savepointID numbers the unnamed savepoints of this connection
	// (PgConnection.savepointId): it is never reset.
	savepointID int
	// portalID numbers cursors ("C_n"); closePortals are cursors to
	// close with the next exchange, as pgjdbc does.
	portalID     int
	closePortals []string
	// catalog is the database name once the driver has asked for it
	// (PgConnection.getCatalog asks once per connection).
	catalog    string
	hasCatalog bool
	// warm tracks which statements pgjdbc would have server-prepared.
	warm *warmCache
}

// Dial opens a connection.
func Dial(ctx context.Context, cfg *ConnConfig) (*Conn, *SQLError) {
	kv := func(k, v string) string {
		return k + "='" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
	}
	parts := []string{kv("host", cfg.Host), kv("port", itoa(cfg.Port)), kv("dbname", cfg.Database), kv("user", cfg.User),
		kv("password", cfg.Password), kv("sslmode", cfg.SSLMode)}
	if cfg.SSLRootCert != "" {
		parts = append(parts, kv("sslrootcert", cfg.SSLRootCert))
	}
	if cfg.SSLCert != "" {
		parts = append(parts, kv("sslcert", cfg.SSLCert))
	}
	if cfg.SSLKey != "" {
		parts = append(parts, kv("sslkey", cfg.SSLKey))
	}
	pcfg, err := pgconn.ParseConfig(strings.Join(parts, " "))
	if err != nil {
		return nil, PSQL("Unable to parse the connection configuration: "+err.Error(), "08001")
	}
	// Only what pgjdbc sends; nothing from the PG* environment.
	pcfg.RuntimeParams = map[string]string{}
	for k, v := range cfg.Startup {
		pcfg.RuntimeParams[k] = v
	}
	pcfg.ConnectTimeout = cfg.ConnectTimeout
	if cfg.LoginTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.LoginTimeout)
		defer cancel()
	}
	pc, err := pgconn.ConnectConfig(ctx, pcfg)
	if err != nil {
		if cfg.LoginTimeout > 0 && ctx.Err() == context.DeadlineExceeded {
			return nil, PSQL("Connection attempt timed out.", "08001")
		}
		return nil, connectError(cfg, err)
	}
	return &Conn{pc: pc, autoCommit: true, lastUsed: time.Now(), warm: newWarmCache(cfg.PrepareThreshold, cfg.CacheQueries)}, nil
}

// connectError words a failed connection attempt as pgjdbc does.
func connectError(cfg *ConnConfig, err error) *SQLError {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		e := pgError(pgErr)
		e.Message = strings.Replace(e.Message, "ERROR: ", "FATAL: ", 1)
		if pgErr.Severity != "" {
			e = serverError(&pgproto3.ErrorResponse{Severity: pgErr.Severity, Code: pgErr.Code, Message: pgErr.Message,
				Detail: pgErr.Detail, Hint: pgErr.Hint})
		}
		return e
	}
	var netErr *net.OpError
	if errors.As(err, &netErr) || strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "dial") {
		return &SQLError{Class: ClassPSQLException, SQLState: "08001",
			Message: fmt.Sprintf("Connection to %s:%d refused. Check that the hostname and port are correct and that the postmaster is accepting TCP/IP connections.", cfg.Host, cfg.Port),
			Cause:   &SQLError{Class: "java.net.ConnectException", Message: "Connection refused", Runtime: true}}
	}
	return &SQLError{Class: ClassPSQLException, SQLState: "08001", Message: "The connection attempt failed.",
		Cause: &SQLError{Class: "java.io.IOException", Message: err.Error(), Runtime: true}}
}

// PID is the backend process id.
func (c *Conn) PID() uint32 { return c.pc.PID() }

// Close closes the physical connection.
func (c *Conn) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.pc.Close(ctx)
}

// IsClosed reports whether the connection is no longer usable.
func (c *Conn) IsClosed() bool { return c.pc.IsClosed() }

// idle reports whether no transaction is open on the server.
func (c *Conn) idle() bool { return c.pc.TxStatus() == 'I' }

// InTransaction reports whether a transaction block is open on the
// server (BEGIN has been sent and not ended).
func (c *Conn) InTransaction() bool { return !c.idle() }

// AutoCommit is Connection.getAutoCommit.
func (c *Conn) AutoCommit() bool { return c.autoCommit }

// SetAutoCommit is Connection.setAutoCommit: turning auto-commit on
// commits an open transaction.
func (c *Conn) SetAutoCommit(ctx context.Context, on bool) *SQLError {
	if c.autoCommit == on {
		return nil
	}
	if !c.autoCommit {
		if err := c.Commit(ctx); err != nil {
			return err
		}
	}
	c.autoCommit = on
	return nil
}

// ReadOnly is Connection.isReadOnly.
func (c *Conn) ReadOnly() bool { return c.readOnly }

// SetReadOnly is Connection.setReadOnly. With pgjdbc's default
// readOnlyMode (transaction), the flag takes effect as BEGIN READ ONLY
// on the next transaction and sends nothing by itself.
func (c *Conn) SetReadOnly(on bool) *SQLError {
	if !c.idle() {
		return PSQL("Cannot change transaction read-only property in the middle of a transaction.", "25001")
	}
	c.readOnly = on
	return nil
}

// TransactionIsolation is Connection.getTransactionIsolation: pgjdbc
// asks the server every time.
func (c *Conn) TransactionIsolation(ctx context.Context) (int, *SQLError) {
	res, err := c.Run(ctx, []Bound{{SQL: "SHOW TRANSACTION ISOLATION LEVEL"}}, true)
	if err != nil {
		return 0, err
	}
	level := ""
	if len(res) > 0 && len(res[0].Rows) > 0 && res[0].Rows[0][0] != nil {
		level = strings.ToUpper(string(res[0].Rows[0][0]))
	}
	switch level {
	case "READ UNCOMMITTED":
		return IsolationReadUncommitted, nil
	case "REPEATABLE READ":
		return IsolationRepeatableRead, nil
	case "SERIALIZABLE":
		return IsolationSerializable, nil
	}
	return IsolationReadCommitted, nil
}

// SetTransactionIsolation is Connection.setTransactionIsolation.
func (c *Conn) SetTransactionIsolation(ctx context.Context, level int) *SQLError {
	if !c.idle() {
		return PSQL("Cannot change transaction isolation level in the middle of a transaction.", "25001")
	}
	name := IsolationName(level)
	if name == "" {
		return PSQL("Transaction isolation level "+FormatInt(int64(level))+" not supported.", "0A000")
	}
	_, err := c.Run(ctx, []Bound{{SQL: "SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL " + name}}, true)
	return err
}

// Commit is Connection.commit: nothing is sent unless the server has a
// transaction open.
func (c *Conn) Commit(ctx context.Context) *SQLError {
	if c.autoCommit {
		return PSQL("Cannot commit when autoCommit is enabled.", "25P01")
	}
	if !c.idle() {
		_, err := c.Run(ctx, []Bound{{SQL: "COMMIT"}}, true)
		return err
	}
	return nil
}

// Rollback is Connection.rollback.
func (c *Conn) Rollback(ctx context.Context) *SQLError {
	if c.autoCommit {
		return PSQL("Cannot rollback when autoCommit is enabled.", "25P01")
	}
	if !c.idle() {
		_, err := c.Run(ctx, []Bound{{SQL: "ROLLBACK"}}, true)
		return err
	}
	return nil
}

// NextSavepointID is the id of the next unnamed savepoint.
func (c *Conn) NextSavepointID() int {
	id := c.savepointID
	c.savepointID++
	return id
}

// SetSavepoint is Connection.setSavepoint: pgName is the savepoint's
// name as it is written in SQL. Unlike the other transaction commands
// it starts the transaction if none is open.
func (c *Conn) SetSavepoint(ctx context.Context, pgName string) *SQLError {
	if c.autoCommit {
		return PSQL("Cannot establish a savepoint in auto-commit mode.", "25P01")
	}
	_, err := c.Run(ctx, []Bound{{SQL: "SAVEPOINT " + pgName}}, false)
	return err
}

// RollbackToSavepoint is Connection.rollback(Savepoint).
func (c *Conn) RollbackToSavepoint(ctx context.Context, pgName string) *SQLError {
	_, err := c.Run(ctx, []Bound{{SQL: "ROLLBACK TO SAVEPOINT " + pgName}}, true)
	return err
}

// ReleaseSavepoint is Connection.releaseSavepoint.
func (c *Conn) ReleaseSavepoint(ctx context.Context, pgName string) *SQLError {
	_, err := c.Run(ctx, []Bound{{SQL: "RELEASE SAVEPOINT " + pgName}}, true)
	return err
}

// IsValid is Connection.isValid: an empty query.
func (c *Conn) IsValid(ctx context.Context) bool {
	if c.pc.IsClosed() {
		return false
	}
	_, err := c.pc.Exec(ctx, "").ReadAll()
	return err == nil
}

// Param is one bind value as pgjdbc sends it: the parameter type it
// declares, the value in text form, and the literal pgjdbc prints for
// it in a failed batch entry.
type Param struct {
	// OID is the declared parameter type; 0 leaves it to the server.
	OID uint32
	// Text is the value; ignored when Null.
	Text string
	Null bool
	// Literal is SimpleParameterList.toString for this value.
	Literal string
}

// Bound is one native statement with its parameters.
type Bound struct {
	SQL    string
	Params []Param
	// Prepared says the statement is an execution of a
	// PreparedStatement, which pgjdbc counts towards preparing it on
	// the server (warm.go).
	Prepared bool
	// MaxRows is the row limit of the Execute message; 0 is no limit.
	MaxRows int32
	// Portal names the portal the statement is bound to when its rows
	// are fetched in parts (a cursor); empty for the unnamed portal.
	Portal string
}

// Field describes one result column.
type Field struct {
	Name         string
	TableOID     uint32
	ColumnNumber uint16
	TypeOID      uint32
	TypeSize     int16
	TypeModifier int32
}

// Result is the outcome of one native statement.
type Result struct {
	// Fields is nil when the statement returns no row set.
	Fields []Field
	// Rows hold each value in text form; nil is NULL.
	Rows [][][]byte
	// Tag is the command tag ("INSERT 0 1").
	Tag string
	// Count is the row count from the tag.
	Count int64
	// Suspended says the Execute stopped at its row limit with rows
	// left; Portal is the portal they can be fetched from, if named.
	Suspended bool
	Portal    string
	// Binary says pgjdbc would have received this result in binary
	// form for the column types it transfers so (warm.go).
	Binary bool
}

// HasRows reports whether the statement produced a row set (possibly
// empty).
func (r *Result) HasRows() bool { return r.Fields != nil }

// Run sends the statements before one Sync, as pgjdbc sends one JDBC
// execution, and reads every response. When the connection is not in
// auto-commit, no transaction is open and suppressBegin is false, it
// first sends BEGIN (BEGIN READ ONLY on a read-only connection) as a
// simple query. The server skips the statements after one that fails;
// their results are absent.
func (c *Conn) Run(ctx context.Context, queries []Bound, suppressBegin bool) ([]*Result, *SQLError) {
	if c.pc.IsClosed() {
		return nil, PSQL("This connection has been closed.", "08003")
	}
	c.lastUsed = time.Now()
	begin := !suppressBegin && !c.autoCommit && c.idle()
	fe := c.pc.Frontend()
	readies := 1
	if begin {
		sql := "BEGIN"
		if c.readOnly {
			sql = "BEGIN READ ONLY"
		}
		fe.SendQuery(&pgproto3.Query{String: sql})
		readies++
	}
	c.sendPortalCloses(fe)
	portals := make([]string, len(queries))
	binary := make([]bool, len(queries))
	for i, q := range queries {
		oids := make([]uint32, len(q.Params))
		values := make([][]byte, len(q.Params))
		for i, p := range q.Params {
			oids[i] = p.OID
			if !p.Null {
				values[i] = []byte(p.Text)
			}
		}
		portals[i] = q.Portal
		binary[i] = q.Prepared && c.warm.execute(q.SQL, oids)
		fe.SendParse(&pgproto3.Parse{Query: q.SQL, ParameterOIDs: oids})
		fe.SendBind(&pgproto3.Bind{DestinationPortal: q.Portal, Parameters: values})
		fe.SendDescribe(&pgproto3.Describe{ObjectType: 'P', Name: q.Portal})
		fe.SendExecute(&pgproto3.Execute{Portal: q.Portal, MaxRows: uint32(q.MaxRows)})
	}
	fe.SendSync(&pgproto3.Sync{})
	results, err := c.exchange(ctx, readies, begin, portals)
	for i, r := range results {
		if r != nil && i < len(binary) {
			r.Binary = binary[i]
		}
	}
	return results, err
}

// NewPortal names a cursor ("C_n", as pgjdbc numbers them).
func (c *Conn) NewPortal() string {
	c.portalID++
	return "C_" + strconv.Itoa(c.portalID)
}

// Fetch reads up to rows more rows of a suspended portal: one Execute
// and a Sync, which the server logs as "execute fetch from".
func (c *Conn) Fetch(ctx context.Context, portal string, rows int32) (*Result, *SQLError) {
	if c.pc.IsClosed() {
		return nil, PSQL("This connection has been closed.", "08003")
	}
	c.lastUsed = time.Now()
	fe := c.pc.Frontend()
	fe.SendExecute(&pgproto3.Execute{Portal: portal, MaxRows: uint32(rows)})
	fe.SendSync(&pgproto3.Sync{})
	results, err := c.exchange(ctx, 1, false, []string{portal})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return &Result{}, nil
	}
	return results[0], nil
}

// ClosePortal queues a cursor to be closed with the next exchange.
func (c *Conn) ClosePortal(portal string) { c.closePortals = append(c.closePortals, portal) }

func (c *Conn) sendPortalCloses(fe *pgproto3.Frontend) {
	for _, portal := range c.closePortals {
		fe.SendClose(&pgproto3.Close{ObjectType: 'P', Name: portal})
	}
	c.closePortals = nil
}

// Cancel asks the server, over a second connection, to cancel what
// this connection is running (PgConnection.cancelQuery, which a
// statement's query timeout calls).
func (c *Conn) Cancel() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.pc.CancelRequest(ctx)
}

// exchange flushes what was queued and reads the responses up to the
// given number of ReadyForQuery messages. portals names the portal of
// each statement sent, to label a suspended result.
func (c *Conn) exchange(ctx context.Context, readies int, begin bool, portals []string) ([]*Result, *SQLError) {
	fe := c.pc.Frontend()
	// Write while reading: a long batch could otherwise fill both
	// socket buffers.
	flushed := make(chan error, 1)
	go func() { flushed <- fe.Flush() }()

	var results []*Result
	var failure *SQLError
	cur := &Result{}
	sawBegin := !begin
	var ioErr error
	for readies > 0 {
		msg, err := c.pc.ReceiveMessage(ctx)
		if err != nil {
			ioErr = err
			break
		}
		switch m := msg.(type) {
		case *pgproto3.RowDescription:
			cur.Fields = make([]Field, len(m.Fields))
			for i, f := range m.Fields {
				cur.Fields[i] = Field{Name: string(f.Name), TableOID: f.TableOID, ColumnNumber: f.TableAttributeNumber,
					TypeOID: f.DataTypeOID, TypeSize: f.DataTypeSize, TypeModifier: f.TypeModifier}
			}
		case *pgproto3.DataRow:
			row := make([][]byte, len(m.Values))
			for i, v := range m.Values {
				if v != nil {
					row[i] = append([]byte{}, v...)
				}
			}
			cur.Rows = append(cur.Rows, row)
		case *pgproto3.CommandComplete:
			if !sawBegin {
				sawBegin = true
				continue
			}
			cur.Tag = string(m.CommandTag)
			cur.Count = tagCount(cur.Tag)
			results = append(results, cur)
			cur = &Result{}
		case *pgproto3.PortalSuspended:
			cur.Suspended = true
			if len(results) < len(portals) {
				cur.Portal = portals[len(results)]
			}
			results = append(results, cur)
			cur = &Result{}
		case *pgproto3.EmptyQueryResponse:
			results = append(results, cur)
			cur = &Result{}
		case *pgproto3.ErrorResponse:
			e := serverError(m)
			if c.failCause == nil {
				c.failCause = e
			} else {
				e.Cause = c.failCause
			}
			if failure == nil {
				failure = e
			} else {
				last := failure
				for last.Next != nil {
					last = last.Next
				}
				last.Next = e
			}
			cur = &Result{}
		case *pgproto3.ReadyForQuery:
			readies--
			if m.TxStatus != 'E' {
				c.failCause = nil
			}
		}
	}
	if ioErr == nil {
		ioErr = <-flushed
	}
	if ioErr != nil {
		c.Close()
		return nil, &SQLError{Class: ClassPSQLException, SQLState: "08006",
			Message: "An I/O error occurred while sending to the backend.",
			Cause:   &SQLError{Class: "java.io.IOException", Message: ioErr.Error(), Runtime: true}}
	}
	return results, failure
}

// tagCount is the row count pgjdbc reads from a command tag: its last
// number, 0 when it has none.
func tagCount(tag string) int64 {
	i := strings.LastIndexByte(tag, ' ')
	if i < 0 {
		return 0
	}
	n, err := strconv.ParseInt(tag[i+1:], 10, 64)
	if err != nil {
		return 0
	}
	return n
}
