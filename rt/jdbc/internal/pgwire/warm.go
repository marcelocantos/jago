// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"container/list"
	"math"
)

// pgjdbc executes the text of a PreparedStatement as a one-shot
// statement until it has been executed prepareThreshold times on a
// connection, and as a named server-prepared statement from then on.
// The named statement is described when it is first prepared, and from
// its next execution pgjdbc asks for the results of most column types
// in binary form, which several ResultSet getters read differently
// from the text form (rt/jdbc/binary.go). Nothing else about a named
// statement is visible to a service, so this pack keeps sending
// unnamed statements and text results and only tracks, per connection
// and per statement text, whether pgjdbc would have received binary
// results: the count is kept in pgjdbc's statement cache
// (preparedStatementCacheQueries entries, least recently used out
// first). The observable result is pinned by jdbc/number-edges and
// jdbc/time-edges, which repeat one statement past the threshold.

// DefaultPrepareThreshold and DefaultCacheQueries are pgjdbc's
// defaults for prepareThreshold and preparedStatementCacheQueries.
const (
	DefaultPrepareThreshold = 5
	DefaultCacheQueries     = 256
)

// cachedQuery is pgjdbc's CachedQuery with what SimpleQuery remembers
// of a server-prepared statement.
type cachedQuery struct {
	sql   string
	count int
	// prepared says the statement has been prepared with a name for
	// the parameter types in types.
	prepared bool
	types    []uint32
}

// warmCache is the statement cache of one connection.
type warmCache struct {
	threshold int // 0: never server-prepared
	capacity  int // 0: nothing is cached, so nothing is ever counted
	entries   map[string]*list.Element
	order     *list.List // most recently used first
}

func newWarmCache(threshold, capacity int) *warmCache {
	return &warmCache{threshold: threshold, capacity: capacity, entries: map[string]*list.Element{}, order: list.New()}
}

// compatible is SimpleQuery.isPreparedFor's test: an unspecified
// parameter type is compatible with whatever the statement was
// prepared with.
func compatible(sent, prepared []uint32) bool {
	if len(sent) != len(prepared) {
		return false
	}
	for i, oid := range sent {
		if oid != 0 && oid != prepared[i] {
			return false
		}
	}
	return true
}

// execute counts one execution of a PreparedStatement's text with the
// given parameter types and reports whether pgjdbc would receive its
// results in binary form.
func (w *warmCache) execute(sql string, types []uint32) bool {
	if w == nil || w.threshold <= 0 || w.capacity <= 0 {
		return false
	}
	var q *cachedQuery
	if e, ok := w.entries[sql]; ok {
		w.order.MoveToFront(e)
		q = e.Value.(*cachedQuery)
	} else {
		q = &cachedQuery{sql: sql}
		w.entries[sql] = w.order.PushFront(q)
		for w.order.Len() > w.capacity {
			last := w.order.Back()
			delete(w.entries, last.Value.(*cachedQuery).sql)
			w.order.Remove(last)
		}
	}
	if q.count < math.MaxInt32 {
		q.count++
	}
	if q.count < w.threshold {
		return false
	}
	if q.prepared && compatible(types, q.types) {
		// Prepared and described by an earlier execution.
		return true
	}
	// This execution prepares it (again, when a parameter type
	// changed): its results are still text.
	q.prepared, q.types = true, append([]uint32(nil), types...)
	return false
}
