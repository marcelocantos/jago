// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"github.com/jackc/pgx/v5/pgconn"
)

// ParameterStatuses is a copy of the server parameters pgjdbc stores
// at connect (QueryExecutorImpl.parameterStatuses). pgconn keeps the
// map unexported; copying it, rather than asking for a fixed list of
// keys, means a parameter the server adds shows up instead of being
// dropped.
func (c *Conn) ParameterStatuses() map[string]string {
	if c == nil || c.pc == nil {
		return nil
	}
	return copyParameterStatuses(c.pc)
}

func copyParameterStatuses(pc *pgconn.PgConn) map[string]string {
	f := reflect.ValueOf(pc).Elem().FieldByName("parameterStatuses")
	if !f.IsValid() || f.Kind() != reflect.Map {
		panic("pgconn.PgConn.parameterStatuses is not the map pgjdbc's parameter statuses are read from")
	}
	live := *(*map[string]string)(unsafe.Pointer(f.UnsafeAddr()))
	out := make(map[string]string, len(live))
	for k, v := range live {
		out[k] = v
	}
	return out
}

// StatementCacheSummary is the connection's statement cache the way
// the JPA recorder prints it: each cached text, its execute count,
// sorted, or "none" when the cache is empty. Statement.execute is a
// one-shot and does not enter the cache.
func (c *Conn) StatementCacheSummary() string {
	if c == nil || c.queries == nil || len(c.queries.entries) == 0 {
		return "none"
	}
	lines := make([]string, 0, len(c.queries.entries))
	for _, e := range c.queries.entries {
		q := e.Value.(*CachedQuery)
		lines = append(lines, q.key+"#"+strconv.Itoa(q.count))
	}
	sort.Strings(lines)
	return strings.Join(lines, " || ")
}

// ParameterStatuses is ParameterStatuses of the physical connection.
func (pc *PooledConn) ParameterStatuses() map[string]string {
	if pc == nil || pc.conn == nil {
		return nil
	}
	return pc.conn.ParameterStatuses()
}

// StatementCacheSummary is StatementCacheSummary of the physical connection.
func (pc *PooledConn) StatementCacheSummary() string {
	if pc == nil || pc.conn == nil {
		return "none"
	}
	return pc.conn.StatementCacheSummary()
}
