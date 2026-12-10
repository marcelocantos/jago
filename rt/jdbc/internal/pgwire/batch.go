// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"math"
)

// pgjdbc's estimate of what a statement sends back, and the reply
// buffer it lets fill before it sends a Sync and reads the replies
// (QueryExecutorImpl: NODATA_QUERY_RESPONSE_SIZE_BYTES,
// MAX_BUFFERED_RECV_BYTES).
const (
	batchReplyBytes  = 250
	batchBufferBytes = 64000
)

// BatchExec is one executeBatch.
type BatchExec struct {
	// Entries are the batch entries: the native statements of the
	// entry's text, with the entry's parameters.
	Entries [][]Bound
	// Query is a PreparedStatement's cached query, which every entry
	// executes; nil for Statement.addBatch entries, each a query of its
	// own that pgjdbc creates outside the cache.
	Query *CachedQuery
	// Keys says the statement returns generated keys
	// (wantsGeneratedKeysAlways).
	Keys          bool
	SuppressBegin bool
}

// BatchSink receives a batch's replies as pgjdbc's BatchResultHandler
// does.
type BatchSink interface {
	// Group takes the replies to the statements sent before one Sync:
	// the results of those that completed, in order, and the error
	// that stopped the rest.
	Group(results []*Result, err *SQLError)
	// Secure is secureProgress, after a Sync the driver forced
	// mid-batch.
	Secure()
	// Failed is getException() != null.
	Failed() bool
	// DescribeFailed takes the error of the Describe pgjdbc 42.7.14
	// sends before a batch that returns rows.
	DescribeFailed(err *SQLError)
}

// ExecuteBatch runs a batch as QueryExecutorImpl.execute(Query[], ...)
// does: the statements are sent one after another, and a Sync is sent
// and the replies read whenever the estimated reply size would fill
// the driver's buffer (flushIfDeadlockRisk), or before every statement
// whose described result row has no bound size. Each such group is
// its own implicit transaction in auto-commit. Nothing more is sent
// once the replies hold an error.
//
// 42.7.14 describes a statement that returns rows before the batch
// (PgStatement.internalExecuteBatch), estimates the first statement
// without a flush check, and starts the next estimate with the
// statement it is about to send; 42.7.11 checks before every
// statement and starts from nothing after a Sync. Fixtures:
// jdbc/batch-boundaries, jdbc/r3-batch-keys-boundaries.
func (c *Conn) ExecuteBatch(ctx context.Context, b *BatchExec, sink BatchSink) {
	if len(b.Entries) == 0 {
		return
	}
	threshold := c.prepareThreshold
	flags := ExecFlags{}
	if b.Keys {
		flags.NoBinary = true
	} else {
		flags.NoResults = true
	}
	oneShot := true
	if b.Query != nil {
		// PgPreparedStatement.executeBatch: several entries make the
		// statement server-prepared at once.
		if len(b.Entries) > 1 && threshold > 0 {
			b.Query.increaseCount(threshold)
		}
		oneShot = isOneShot(b.Query, threshold)
	}
	if !oneShot {
		flags.ForceDescribePortal = true
	}
	static := make([]*CachedQuery, len(b.Entries))
	queryOf := func(entry, native int) *simpleQuery {
		if b.Query != nil {
			return b.Query.natives[native]
		}
		if static[entry] == nil {
			static[entry] = newUncachedQuery(len(b.Entries[entry]))
		}
		return static[entry].natives[native]
	}

	if CurrentDriver == PgJDBC42_7_14 && len(b.Entries[0]) > 0 {
		first := b.Entries[0][0]
		q0 := queryOf(0, 0)
		if (b.Keys || first.Returning) && !q0.described {
			describe := flags
			describe.DescribeOnly = true
			items := []wireItem{{bound: first, plan: q0.plan(first.oids(), oneShot, describe, c.binaryOIDs)}}
			if _, err := c.roundTrip(ctx, items, b.SuppressBegin); err != nil {
				sink.DescribeFailed(err)
				return
			}
		}
	}

	var pending []wireItem
	flush := func() {
		results, err := c.roundTrip(ctx, pending, b.SuppressBegin)
		pending = nil
		sink.Group(results, err)
	}
	estimate := 0
	sent := 0
	for i, entry := range b.Entries {
		for j, bound := range entry {
			q := queryOf(i, j)
			replyBytes, unbounded := batchReplyBytes, false
			if q.described {
				if size := q.maxResultRowSize(); size >= 0 {
					replyBytes += size
				} else {
					unbounded = true
				}
			}
			switch CurrentDriver {
			case PgJDBC42_7_14:
				if unbounded {
					replyBytes = batchBufferBytes
				}
				if sent == 0 {
					estimate += replyBytes
				} else if estimate+replyBytes < batchBufferBytes {
					estimate += replyBytes
				} else {
					flush()
					sink.Secure()
					estimate = replyBytes
				}
			default:
				estimate += replyBytes
				if unbounded || estimate >= batchBufferBytes {
					flush()
					sink.Secure()
					estimate = 0
				}
			}
			if sink.Failed() {
				return
			}
			pending = append(pending, wireItem{bound: bound, plan: q.plan(bound.oids(), oneShot, flags, c.binaryOIDs)})
			sent++
		}
	}
	flush()
}

// batchHandler is pgjdbc's BatchResultHandler.
type batchHandler struct {
	entries     int
	literals    []string
	keys        bool
	autoCommit  bool
	resultIndex int
	counts      []int64
	committed   int
	failure     *SQLError
	last        *SQLError
	// Generated keys: the rows of entries not yet secured, the result
	// that will hold them all, and the rows of the entry being read.
	allRows      [][][][]byte
	keysResult   *Result
	latestResult *Result
	latestRows   [][][]byte
	hasLatest    bool
}

func newBatchHandler(literals []string, keys, autoCommit bool) *batchHandler {
	return &batchHandler{entries: len(literals), literals: literals, keys: keys, autoCommit: autoCommit,
		counts: make([]int64, len(literals))}
}

func (h *batchHandler) Failed() bool { return h.failure != nil }

func (h *batchHandler) Group(results []*Result, err *SQLError) {
	for _, r := range results {
		if r.Fields != nil {
			h.resultRows(r)
			// QUERY_BOTH_ROWS_AND_STATUS: a statement that returns rows
			// also reports its command status when keys are wanted.
			if h.keys && !r.Suspended {
				h.commandStatus(r.Count)
			}
			continue
		}
		h.commandStatus(r.Count)
	}
	for e := err; e != nil; {
		next := e.Next
		e.Next = nil
		h.handleError(e)
		e = next
	}
}

func (h *batchHandler) resultRows(r *Result) {
	h.resultIndex++
	if !h.keys {
		return
	}
	if h.keysResult == nil {
		h.latestResult = &Result{Fields: r.Fields}
	}
	h.latestRows = r.Rows
	h.hasLatest = true
}

func (h *batchHandler) commandStatus(count int64) {
	if h.hasLatest {
		h.resultIndex--
		if count > 0 && (h.failure == nil || h.autoCommit) {
			h.allRows = append(h.allRows, h.latestRows)
			if h.keysResult == nil {
				h.keysResult = h.latestResult
			}
		}
		h.latestRows, h.hasLatest = nil, false
	}
	if h.resultIndex >= h.entries {
		h.handleError(PSQL("Too many update results were returned.", "0100E"))
		return
	}
	h.latestResult = nil
	h.counts[h.resultIndex] = count
	h.resultIndex++
}

// Secure is secureProgress: in auto-commit what reached a Sync is
// committed, keys included.
func (h *batchHandler) Secure() {
	if h.autoCommit {
		h.committed = h.resultIndex
		h.updateKeys()
	}
}

func (h *batchHandler) updateKeys() {
	if len(h.allRows) == 0 {
		return
	}
	for _, rows := range h.allRows {
		h.keysResult.Rows = append(h.keysResult.Rows, rows...)
	}
	h.allRows = nil
}

// updateCounts is uncompressLongUpdateCount.
func (h *batchHandler) updateCounts() []int32 {
	out := make([]int32, len(h.counts))
	for i, n := range h.counts {
		if n > math.MaxInt32 {
			out[i] = -2 // Statement.SUCCESS_NO_INFO
		} else {
			out[i] = int32(n)
		}
	}
	return out
}

func (h *batchHandler) handleError(e *SQLError) {
	if h.failure == nil {
		for i := h.committed; i < len(h.counts); i++ {
			h.counts[i] = ExecuteFailed
		}
		h.allRows = nil
		literal := "<unknown>"
		if h.resultIndex < h.entries {
			literal = h.literals[h.resultIndex]
		}
		h.chain(&SQLError{Class: ClassBatchUpdateException, SQLState: e.SQLState, Cause: e, UpdateCounts: h.updateCounts(),
			Message: "Batch entry " + FormatInt(int64(h.resultIndex)) + " " + literal + " was aborted: " + e.Message +
				"  Call getNextException to see other errors in the batch."})
	}
	h.resultIndex++
	h.chain(e)
}

// chain is ResultHandlerBase.handleError: the first error is the one
// thrown, the rest follow it through getNextException.
func (h *batchHandler) chain(e *SQLError) {
	if h.failure == nil {
		h.failure, h.last = e, e
		return
	}
	tail := h.last
	for tail.Next != nil {
		tail = tail.Next
	}
	tail.Next = e
	h.last = e
}

// DescribeFailed is the 42.7.14 pre-describe's catch: the error is
// handled, and handleCompletion throws.
func (h *batchHandler) DescribeFailed(err *SQLError) { h.handleError(err) }

// complete is handleCompletion: the keys gathered are kept, and the
// exception is thrown, rebuilt in auto-commit with the counts as they
// now stand.
func (h *batchHandler) complete() *SQLError {
	h.updateKeys()
	if h.failure == nil {
		return nil
	}
	if !h.autoCommit {
		return h.failure
	}
	f := h.failure
	return &SQLError{Class: f.Class, SQLState: f.SQLState, Message: f.Message, Cause: f.Cause, Next: f.Next,
		UpdateCounts: h.updateCounts()}
}
