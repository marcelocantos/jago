// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"fmt"
)

// ExecuteFailed is Statement.EXECUTE_FAILED.
const ExecuteFailed = -3

// batchSyncEvery is how many batch entries pgjdbc sends between Sync
// messages (MAX_BUFFERED_RECV_BYTES / NODATA_QUERY_RESPONSE_SIZE_BYTES).
// In auto-commit each such group is its own implicit transaction.
const batchSyncEvery = 256

// Session is the connection a statement runs on. *Conn is one; the
// pool's connection proxy is another.
type Session interface {
	Run(ctx context.Context, queries []Bound, suppressBegin bool) ([]*Result, *SQLError)
	AutoCommit() bool
}

// Statement is a java.sql.Statement or PreparedStatement on pgjdbc:
// the parsed text, the parameters set so far and the batch.
type Statement struct {
	session  Session
	natives  []Native
	prepared bool
	// sql is the original text, for messages.
	sql    string
	params []Param
	isSet  []bool
	// wantKeys says generated keys were asked for.
	wantKeys bool
	keys     *Result

	batchParams [][]Param
	batchStatic []Native
}

// Prepare is Connection.prepareStatement. returning is nil, {"*"} for
// RETURN_GENERATED_KEYS, or the key column names.
func Prepare(s Session, sql string, returning []string) *Statement {
	st := &Statement{session: s, sql: sql, prepared: true, wantKeys: len(returning) > 0}
	st.natives = ParseJDBC(sql, true, returning)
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

// NumParams is the number of bind parameters of a prepared statement.
func (st *Statement) NumParams() int { return len(st.params) }

// SetParam binds parameter index (from 1).
func (st *Statement) SetParam(index int, p Param) *SQLError {
	if index < 1 || index > len(st.params) {
		return PSQL(fmt.Sprintf("The column index is out of range: %d, number of columns: %d.", index, len(st.params)), "22023")
	}
	st.params[index-1] = p
	st.isSet[index-1] = true
	return nil
}

func (st *Statement) checkAllSet() *SQLError {
	for i, ok := range st.isSet {
		if !ok {
			return PSQL(fmt.Sprintf("No value specified for parameter %d.", i+1), "22023")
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
		out[i] = Bound{SQL: st.natives[i].SQL, Params: params[at : at+n]}
		at += n
	}
	return out
}

func (st *Statement) run(ctx context.Context, sql string) ([]*Result, *SQLError) {
	var queries []Bound
	if st.prepared {
		if err := st.checkAllSet(); err != nil {
			return nil, err
		}
		queries = st.bind(append([]Param(nil), st.params...))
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
	return st.session.Run(ctx, queries, st.session.AutoCommit())
}

// ExecuteUpdate is executeUpdate: the update count of the first result.
func (st *Statement) ExecuteUpdate(ctx context.Context, sql string) (int64, *SQLError) {
	results, err := st.run(ctx, sql)
	if err != nil {
		return 0, err
	}
	st.keys = nil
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
	results, err := st.run(ctx, sql)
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

// Execute is execute: every result, in order.
func (st *Statement) Execute(ctx context.Context, sql string) ([]*Result, *SQLError) {
	return st.run(ctx, sql)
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

// AddBatchSQL is Statement.addBatch(sql).
func (st *Statement) AddBatchSQL(sql string) {
	st.batchStatic = append(st.batchStatic, ParseJDBC(sql, false, nil)...)
}

// ExecuteBatch is executeBatch. On failure the error is the
// BatchUpdateException pgjdbc raises, with its update counts.
func (st *Statement) ExecuteBatch(ctx context.Context) ([]int32, *SQLError) {
	type entry struct {
		bound   Bound
		literal string
	}
	var entries []entry
	if st.prepared {
		for _, params := range st.batchParams {
			at := 0
			for i := range st.natives {
				n := st.natives[i].NumParams()
				p := params[at : at+n]
				at += n
				entries = append(entries, entry{Bound{SQL: st.natives[i].SQL, Params: p}, st.natives[i].Literal(p)})
			}
		}
	} else {
		for i := range st.batchStatic {
			entries = append(entries, entry{Bound{SQL: st.batchStatic[i].SQL}, st.batchStatic[i].SQL})
		}
	}
	st.batchParams, st.batchStatic = nil, nil
	counts := make([]int32, len(entries))
	if len(entries) == 0 {
		return counts, nil
	}

	autoCommit := st.session.AutoCommit()
	var failure *SQLError
	committed := 0
	for start := 0; start < len(entries); start += batchSyncEvery {
		end := min(start+batchSyncEvery, len(entries))
		queries := make([]Bound, 0, end-start)
		for _, e := range entries[start:end] {
			queries = append(queries, e.bound)
		}
		results, err := st.session.Run(ctx, queries, autoCommit)
		for i, r := range results {
			if start+i < len(counts) {
				counts[start+i] = int32(r.Count)
			}
		}
		if err != nil {
			if failure == nil {
				for i := committed; i < len(counts); i++ {
					counts[i] = ExecuteFailed
				}
				index := start + len(results)
				literal := "<unknown>"
				if index < len(entries) {
					literal = entries[index].literal
				}
				failure = &SQLError{Class: ClassBatchUpdateException, SQLState: err.SQLState, Cause: err, Next: err,
					Message: fmt.Sprintf("Batch entry %d %s was aborted: %s  Call getNextException to see other errors in the batch.",
						index, literal, err.Message)}
			}
		} else if autoCommit {
			// A group that reached its Sync in auto-commit is
			// committed whatever happens later.
			committed = end
		}
	}
	if failure != nil {
		failure.UpdateCounts = counts
		return nil, failure
	}
	return counts, nil
}
