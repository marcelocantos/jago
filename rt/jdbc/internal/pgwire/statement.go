// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"time"
)

// ExecuteFailed is Statement.EXECUTE_FAILED.
const ExecuteFailed = -3

// Driver selects which pgjdbc release's behaviour is reproduced where
// releases differ. Each value is a release the fixtures were recorded
// from.
type Driver int

const (
	// PgJDBC42_7_11 is pgjdbc 42.7.11 (Spring Boot 3.5.16).
	PgJDBC42_7_11 Driver = iota
	// PgJDBC42_7_14 is pgjdbc 42.7.14 (Spring Boot 4.2.0).
	PgJDBC42_7_14
)

// CurrentDriver is the release reproduced. Set once, before the first
// connection, by rt/jdbc.
var CurrentDriver = PgJDBC42_7_11

// Session is the connection a statement runs on. *Conn is one; the
// pool's connection proxy is another.
type Session interface {
	Run(ctx context.Context, queries []Bound, suppressBegin bool) ([]*Result, *SQLError)
	Execute(ctx context.Context, ex *Exec) ([]*Result, *SQLError)
	ExecuteBatch(ctx context.Context, b *BatchExec, sink BatchSink)
	Borrow(key string, size int64, natives int) *CachedQuery
	Release(q *CachedQuery)
	// Check passes an error a JDBC call raises through the pool's
	// eviction rule (the identity on a bare connection).
	Check(err *SQLError) *SQLError
	AutoCommit() bool
	NewPortal() string
	Fetch(ctx context.Context, portal string, rows int32) (*Result, *SQLError)
	ClosePortal(portal string)
	Cancel()
}

// Statement is a java.sql.Statement or PreparedStatement on pgjdbc:
// the parsed text, the parameters set so far and the batch.
type Statement struct {
	// SuppressBegin: see SetSuppressBegin.
	SuppressBegin bool
	session       Session
	natives       []Native
	prepared      bool
	// sql is the original text, for messages.
	sql    string
	params []Param
	isSet  []bool
	// wantKeys says generated keys were asked for.
	wantKeys bool
	keys     *Result
	// query is the CachedQuery a prepared statement borrowed from the
	// connection's cache, given back by Close.
	query  *CachedQuery
	closed bool

	batchParams [][]Param
	batchStatic [][]Native

	// QueryTimeout is setQueryTimeout: after it the driver asks the
	// server to cancel the statement. Zero is none.
	QueryTimeout time.Duration
	// MaxRows is setMaxRows and FetchSize setFetchSize; zero is none.
	MaxRows   int32
	FetchSize int32
}

// timed runs an exchange under the statement's query timeout: when it
// expires the driver sends a cancel request on a second connection
// (PgStatement.startTimer and cancel), and the server ends the
// statement with SQL state 57014.
func (st *Statement) timed(run func()) {
	if st.QueryTimeout <= 0 {
		run()
		return
	}
	timer := time.AfterFunc(st.QueryTimeout, st.session.Cancel)
	defer timer.Stop()
	run()
}

// Cursor is the rest of a result whose rows are fetched in parts.
type Cursor struct {
	session Session
	portal  string
	closed  bool
}

// Fetch reads up to rows more rows; done says the result is complete.
func (c *Cursor) Fetch(ctx context.Context, rows int32) (res *Result, done bool, err *SQLError) {
	res, err = c.session.Fetch(ctx, c.portal, rows)
	if err != nil {
		return nil, true, err
	}
	return res, !res.Suspended, nil
}

// Close is ResultCursor.close: the portal is closed with the
// connection's next exchange.
func (c *Cursor) Close() {
	if !c.closed {
		c.closed = true
		c.session.ClosePortal(c.portal)
	}
}

// CursorOf returns the cursor of a suspended result, nil when the
// result is complete or was cut by a row limit alone.
func (st *Statement) CursorOf(r *Result) *Cursor {
	if r == nil || !r.Suspended || r.Portal == "" {
		return nil
	}
	return &Cursor{session: st.session, portal: r.Portal}
}

// limits applies setMaxRows and setFetchSize to the statements of one
// execution, as QueryExecutorImpl.sendOneQuery does. Rows are fetched
// through a cursor only for a single statement, outside auto-commit,
// with a fetch size.
func (st *Statement) limits(queries []Bound) {
	cursor := st.FetchSize > 0 && !st.session.AutoCommit() && len(queries) == 1
	for i := range queries {
		switch {
		case !cursor:
			queries[i].MaxRows = st.MaxRows
		case st.MaxRows != 0 && st.FetchSize > st.MaxRows:
			queries[i].MaxRows = st.MaxRows
			queries[i].Portal = st.session.NewPortal()
		default:
			queries[i].MaxRows = st.FetchSize
			queries[i].Portal = st.session.NewPortal()
		}
	}
}

// Prepare is Connection.prepareStatement. returning is nil, {"*"} for
// RETURN_GENERATED_KEYS, or the key column names.
func Prepare(s Session, sql string, returning []string) *Statement {
	st := &Statement{session: s, sql: sql, prepared: true, wantKeys: len(returning) > 0}
	st.natives = ParseJDBC(sql, true, returning)
	key, size := QueryKey(sql, returning)
	st.query = s.Borrow(key, size, len(st.natives))
	n := 0
	for i := range st.natives {
		n += st.natives[i].NumParams()
	}
	st.params = make([]Param, n)
	st.isSet = make([]bool, n)
	return st
}

// NewStatement is Connection.createStatement.
func NewStatement(s Session) *Statement { return &Statement{session: s} }

// Close is close: a prepared statement's query goes back to the
// connection's statement cache.
func (st *Statement) Close() {
	if st.closed {
		return
	}
	st.closed = true
	if st.query != nil {
		st.session.Release(st.query)
	}
}

// Natives is the number of native statements of a prepared text.
func (st *Statement) Natives() int { return len(st.natives) }

// NumParams is the number of bind parameters of a prepared statement.
func (st *Statement) NumParams() int { return len(st.params) }

// SetParam binds parameter index (from 1).
func (st *Statement) SetParam(index int, p Param) *SQLError {
	if index < 1 || index > len(st.params) {
		return PSQL("The column index is out of range: "+FormatInt(int64(index))+", number of columns: "+FormatInt(int64(len(st.params)))+".", "22023")
	}
	st.params[index-1] = p
	st.isSet[index-1] = true
	return nil
}

func (st *Statement) checkAllSet() *SQLError {
	for i, ok := range st.isSet {
		if !ok {
			return PSQL("No value specified for parameter "+FormatInt(int64(i+1))+".", "22023")
		}
	}
	return nil
}

// bind pairs each native statement with its share of the parameters.
func (st *Statement) bind(params []Param) []Bound {
	out := make([]Bound, len(st.natives))
	at := 0
	for i := range st.natives {
		n := st.natives[i].NumParams()
		out[i] = Bound{SQL: st.natives[i].SQL, Params: params[at : at+n], Returning: st.natives[i].Returning}
		at += n
	}
	return out
}

// SuppressBegin is QUERY_SUPPRESS_BEGIN for every execution of this
// statement: no BEGIN is sent even outside auto-commit
// (PgConnection.execSQLQuery's statements).
func (st *Statement) SetSuppressBegin(on bool) { st.SuppressBegin = on }

// closeForNextExecution is PgStatement.closeForNextExecution, which
// every execution (executeInternal, executeBatch) calls before anything
// that can return early: the previous execution's generated keys are
// gone even if this one fails or has nothing to send.
func (st *Statement) closeForNextExecution() { st.keys = nil }

func (st *Statement) run(ctx context.Context, sql string, flags ExecFlags) ([]*Result, *SQLError) {
	st.closeForNextExecution()
	var queries []Bound
	var query *CachedQuery
	if st.prepared {
		if err := st.checkAllSet(); err != nil {
			return nil, err
		}
		queries = st.bind(append([]Param(nil), st.params...))
		query = st.query
	} else {
		st.sql = sql
		st.natives = ParseJDBC(sql, false, nil)
		for i := range st.natives {
			queries = append(queries, Bound{SQL: st.natives[i].SQL})
		}
	}
	if len(queries) == 0 {
		// pgjdbc executes an empty query for blank text.
		queries = []Bound{{SQL: ""}}
	}
	st.limits(queries)
	var results []*Result
	var failure *SQLError
	ex := &Exec{Queries: queries, SuppressBegin: st.session.AutoCommit() || st.SuppressBegin, Query: query, Flags: flags}
	st.timed(func() { results, failure = st.session.Execute(ctx, ex) })
	return results, failure
}

// ExecuteUpdate is executeUpdate: the update count of the first result.
func (st *Statement) ExecuteUpdate(ctx context.Context, sql string) (int64, *SQLError) {
	// QUERY_NO_RESULTS, which a statement that returns generated keys
	// clears (PgStatement.executeInternal).
	results, err := st.run(ctx, sql, ExecFlags{NoResults: !st.wantKeys})
	if err != nil {
		return 0, err
	}
	if st.wantKeys {
		// Rows from the appended RETURNING are the generated keys.
		for _, r := range results {
			if r.HasRows() {
				st.keys = r
				break
			}
		}
		if st.keys == nil {
			st.keys = &Result{Fields: []Field{}}
		}
	} else {
		for _, r := range results {
			if r.HasRows() {
				return 0, PSQL("A result was returned when none was expected.", "0100E")
			}
		}
	}
	if len(results) == 0 {
		return 0, nil
	}
	return results[0].Count, nil
}

// ExecuteQuery is executeQuery: the single row set.
func (st *Statement) ExecuteQuery(ctx context.Context, sql string) (*Result, *SQLError) {
	results, err := st.run(ctx, sql, ExecFlags{})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 || !results[0].HasRows() {
		return nil, PSQL("No results were returned by the query.", "02000")
	}
	if len(results) > 1 {
		return nil, PSQL("Multiple ResultSets were returned by the query.", "0100D")
	}
	return results[0], nil
}

// Execute is execute: every result, in order. For a statement that
// returns generated keys the first result is the keys
// (PgStatement.executeInternal: generatedKeys = currentResult, result =
// its next), and the rest are returned.
func (st *Statement) Execute(ctx context.Context, sql string) ([]*Result, *SQLError) {
	results, err := st.run(ctx, sql, ExecFlags{})
	if err != nil || !st.wantKeys {
		return results, err
	}
	if len(results) > 0 {
		st.keys, results = results[0], results[1:]
	}
	return results, nil
}

// GeneratedKeys is getGeneratedKeys after ExecuteUpdate.
func (st *Statement) GeneratedKeys() *Result {
	if st.keys == nil {
		return &Result{Fields: []Field{}}
	}
	return st.keys
}

// AddBatch is PreparedStatement.addBatch: the current parameters join
// the batch.
func (st *Statement) AddBatch() *SQLError {
	if err := st.checkAllSet(); err != nil {
		return err
	}
	st.batchParams = append(st.batchParams, append([]Param(nil), st.params...))
	for i := range st.isSet {
		st.isSet[i] = false
	}
	return nil
}

// AddBatchSQL is Statement.addBatch(sql). pgjdbc 42.7.14 rejects a
// text of several statements here; 42.7.11 takes it and fails when the
// batch runs (Fixture: jdbc/r2-batch-returning-and-multi).
func (st *Statement) AddBatchSQL(sql string) *SQLError {
	natives := ParseJDBC(sql, false, nil)
	if CurrentDriver == PgJDBC42_7_14 && len(natives) > 1 {
		return PSQL("Multi-statement SQL is not supported in Statement.addBatch(); call addBatch() once per statement instead.", "0A000")
	}
	st.batchStatic = append(st.batchStatic, natives)
	return nil
}

// literal is how pgjdbc prints a batch entry in its error message
// (Query.toString with the parameters; a text of several statements
// joined by semicolons, CompositeQuery.toString).
func literal(natives []Native, params []Param) string {
	out := ""
	at := 0
	for i := range natives {
		n := natives[i].NumParams()
		var p []Param
		if params != nil {
			p = params[at : at+n]
		}
		at += n
		if i > 0 {
			out += ";"
		}
		out += natives[i].Literal(p)
	}
	return out
}

// ExecuteBatch is executeBatch (PgStatement.internalExecuteBatch with
// BatchResultHandler). On failure the error is the
// BatchUpdateException pgjdbc raises, with its update counts. A
// statement that returns generated keys gathers the rows of every
// entry that changed a row (GeneratedKeys); a batch that does not
// asks for no rows, so an entry that returns rows counts 0.
func (st *Statement) ExecuteBatch(ctx context.Context) ([]int32, *SQLError) {
	// Before the empty-batch return (jdbc/audit-key-reuse: an empty
	// batch after a keyed one has no keys).
	st.closeForNextExecution()
	b := &BatchExec{SuppressBegin: st.session.AutoCommit()}
	var literals []string
	if st.prepared {
		b.Query = st.query
		b.Keys = st.wantKeys
		for _, params := range st.batchParams {
			b.Entries = append(b.Entries, st.bind(params))
			literals = append(literals, literal(st.natives, params))
		}
	} else {
		for _, natives := range st.batchStatic {
			var entry []Bound
			for i := range natives {
				entry = append(entry, Bound{SQL: natives[i].SQL, Returning: natives[i].Returning})
			}
			if len(entry) == 0 {
				entry = []Bound{{SQL: ""}}
			}
			b.Entries = append(b.Entries, entry)
			literals = append(literals, literal(natives, nil))
		}
	}
	st.batchParams, st.batchStatic = nil, nil
	if len(b.Entries) == 0 {
		return []int32{}, nil
	}
	h := newBatchHandler(literals, b.Keys, st.session.AutoCommit())
	st.timed(func() { st.session.ExecuteBatch(ctx, b, h) })
	failure := h.complete()
	if b.Keys {
		st.keys = h.keysResult
	}
	if failure != nil {
		return nil, st.session.Check(failure)
	}
	return h.updateCounts(), nil
}
