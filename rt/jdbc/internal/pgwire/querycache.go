// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"container/list"
	"math"
	"unicode/utf16"
)

// pgjdbc keeps, per connection, a cache of the statements a
// PreparedStatement runs (QueryExecutorBase.statementCache, an LruCache
// of CachedQuery), and per statement the state of its server-side
// preparation (SimpleQuery: statement name, parameter types, the result
// fields it has been told, whether it has been described). That state
// decides three things a service can observe:
//
//   - after prepareThreshold executions of one cached text the
//     statement is prepared under a name, and from the execution after
//     the one that told the driver its result fields, the driver asks
//     for the results of most column types in binary form (Bind result
//     format codes), which the getters read differently (rt/jdbc,
//     binary.go);
//   - a batch's Sync boundaries depend on whether its statement has
//     been described (the estimated reply size, QueryExecutorImpl
//     flushIfDeadlockRisk);
//   - a PreparedStatement borrows its CachedQuery from the cache and
//     gives it back when it is closed, so two open statements of one
//     text count separately.
//
// This file reproduces that state, from pgjdbc 42.7.11 and 42.7.14
// (org.postgresql.util.LruCache, core.CachedQuery, core.v3.SimpleQuery,
// core.v3.QueryExecutorImpl.sendParse, sendBind, sendOneQuery,
// processResults, jdbc.PgStatement.isOneShotQuery,
// jdbc.PgPreparedStatement.executeBatch). The pack still sends every
// statement unnamed, with a Parse each time; what it takes from this
// state is the result formats it asks for and when a batch syncs.

// DefaultPrepareThreshold, DefaultCacheQueries and DefaultCacheSizeMiB
// are pgjdbc's defaults for prepareThreshold,
// preparedStatementCacheQueries and preparedStatementCacheSizeMiB.
const (
	DefaultPrepareThreshold = 5
	DefaultCacheQueries     = 256
	DefaultCacheSizeMiB     = 5
)

// OIDs pgjdbc asks for in binary form by default
// (PgConnection.getSupportedBinaryOids, the same list in 42.7.11 and
// 42.7.14). binaryTransfer=false empties the set.
var supportedBinaryOIDs = []uint32{
	17,   // bytea
	21,   // int2
	23,   // int4
	20,   // int8
	700,  // float4
	701,  // float8
	1700, // numeric
	1083, // time
	1082, // date
	1266, // timetz
	1114, // timestamp
	1184, // timestamptz
	1001, // bytea[]
	1005, // int2[]
	1007, // int4[]
	1016, // int8[]
	1028, // oid[]
	1021, // float4[]
	1022, // float8[]
	1015, // varchar[]
	1009, // text[]
	600,  // point
	603,  // box
	2950, // uuid
}

// DefaultBinaryOIDs is the set of result types pgjdbc receives in
// binary form when binaryTransfer is on.
func DefaultBinaryOIDs() map[uint32]bool {
	set := make(map[uint32]bool, len(supportedBinaryOIDs))
	for _, oid := range supportedBinaryOIDs {
		set[oid] = true
	}
	return set
}

// simpleQuery is the state pgjdbc's SimpleQuery keeps for one native
// statement of a cached text.
type simpleQuery struct {
	// named says the statement has been prepared under a name
	// (statementName != null); types are its prepared parameter types,
	// after a describe the resolved ones, and unspecified marks the
	// positions that were prepared unspecified.
	named       bool
	types       []uint32
	unspecified []bool
	// fields are the result fields the driver has been told, nil when
	// unknown; formats are the formats it will ask for, decided once
	// after fields change (needUpdateFieldFormats, hasBinaryFields).
	fields       []Field
	formats      []int16
	needFormats  bool
	hasBinary    bool
	described    bool // statementDescribed
	portalDescrd bool // portalDescribed
}

func (q *simpleQuery) unprepare() {
	q.named = false
	q.types = nil
	q.unspecified = nil
	q.setFields(nil)
	q.described = false
	q.portalDescrd = false
}

func (q *simpleQuery) setFields(fields []Field) {
	q.fields = fields
	q.formats = nil
	if fields != nil {
		q.formats = make([]int16, len(fields))
		for i, f := range fields {
			q.formats[i] = f.Format
		}
	}
	q.needFormats = fields != nil
	q.hasBinary = false
}

// preparedFor is SimpleQuery.isPreparedFor.
func (q *simpleQuery) preparedFor(types []uint32) bool {
	if !q.named || q.types == nil || len(types) != len(q.types) {
		return false
	}
	for i, t := range types {
		if t != q.types[i] && (t != 0 || !q.unspecified[i]) {
			return false
		}
	}
	return true
}

// unresolved is SimpleQuery.hasUnresolvedTypes.
func (q *simpleQuery) unresolved() bool {
	if q.types == nil {
		return true
	}
	for _, u := range q.unspecified {
		if u {
			return true
		}
	}
	return false
}

// maxResultRowSize is SimpleQuery.getMaxResultRowSize: the summed
// lengths of the fields, -1 when one is unbounded. 42.7.14 estimates a
// field's length from its type (TypeInfoCache.estimateMaxLength);
// 42.7.11 takes the length the server reported and treats lengths
// below 1 or from 65535 as unbounded.
func (q *simpleQuery) maxResultRowSize() int {
	size := 0
	for _, f := range q.fields {
		var n int
		if CurrentDriver == PgJDBC42_7_14 {
			n = estimateMaxLength(f.TypeOID, f.TypeSize, f.TypeModifier)
			if n < 0 {
				return -1
			}
		} else {
			n = int(f.TypeSize)
			if n < 1 || n >= 65535 {
				return -1
			}
		}
		size += n
	}
	return size
}

// estimateMaxLength is TypeInfoCache.estimateMaxLength (42.7.14).
func estimateMaxLength(oid uint32, typlen int16, typmod int32) int {
	if typlen >= 0 {
		return int(typlen)
	}
	switch oid {
	case 1042, 1043, 1562: // bpchar, varchar, varbit
		if typmod == -1 {
			return -1
		}
		return int(typmod - 4)
	case 1700: // numeric
		if typmod == -1 {
			return -1
		}
		precision := int(((typmod - 4) >> 16) & 0xffff)
		return 8 + precision/2
	case 1560, 18: // bit, "char"
		return int(typmod)
	}
	return -1
}

// CachedQuery is pgjdbc's CachedQuery: a statement text with its
// execution count and the state of each of its native statements.
type CachedQuery struct {
	key     string
	size    int64
	count   int
	natives []*simpleQuery
	// cached says the query sits in (or came from, and returns to) the
	// connection's cache; a query pgjdbc creates without the cache
	// (Statement.execute, Statement.addBatch) is always one-shot.
	cached bool
}

// increaseCount is CachedQuery.increaseExecuteCount(n).
func (q *CachedQuery) increaseCount(n int) {
	if q.count < math.MaxInt32-n {
		q.count += n
	} else {
		q.count = math.MaxInt32
	}
}

// QueryKey is what pgjdbc keys a cached statement by
// (QueryExecutorBase.createQueryKey): the text, and for a statement
// that asks for generated keys the column names (nil for
// RETURN_GENERATED_KEYS). size is CachedQuery.getSize.
func QueryKey(sql string, returning []string) (key string, size int64) {
	units := int64(len(utf16.Encode([]rune(sql))))
	if returning == nil {
		// A String key: two bytes per UTF-16 unit.
		return "s\x00" + sql, units*2*2 + 100
	}
	// QueryWithReturningColumnsKey: 16 + 2 per unit, then the column
	// names (none for RETURN_GENERATED_KEYS, which passes a null
	// array).
	keySize := 16 + units*2
	key = "r\x00" + sql
	if !(len(returning) == 1 && returning[0] == "*") {
		keySize += 16
		for _, c := range returning {
			keySize += int64(len(utf16.Encode([]rune(c)))) * 2
			key += "\x00" + c
		}
	}
	return key, keySize*2 + 100
}

// queryCache is the connection's LruCache of CachedQuery: a
// PreparedStatement borrows its query (removing it), and puts it back
// when it is closed, evicting the eldest entries while there are more
// than maxEntries or they take more than maxBytes.
type queryCache struct {
	maxEntries int
	maxBytes   int64
	entries    map[string]*list.Element
	order      *list.List // eldest first
	bytes      int64
}

func newQueryCache(maxEntries int, maxBytes int64) *queryCache {
	return &queryCache{maxEntries: max(0, maxEntries), maxBytes: max(0, maxBytes),
		entries: map[string]*list.Element{}, order: list.New()}
}

// borrow is LruCache.borrow: the cached query of that key, removed
// from the cache, or a new one.
func (c *queryCache) borrow(key string, size int64, natives int) *CachedQuery {
	if e, ok := c.entries[key]; ok {
		q := e.Value.(*CachedQuery)
		c.order.Remove(e)
		delete(c.entries, key)
		c.bytes -= q.size
		if len(q.natives) == natives {
			return q
		}
	}
	q := &CachedQuery{key: key, size: size, cached: true}
	for i := 0; i < natives; i++ {
		q.natives = append(q.natives, &simpleQuery{})
	}
	return q
}

// release is LruCache.put: the query goes back as the most recently
// used entry, replacing one of the same key.
func (c *queryCache) release(q *CachedQuery) {
	if q == nil || !q.cached {
		return
	}
	if e, ok := c.entries[q.key]; ok {
		prev := e.Value.(*CachedQuery)
		c.order.Remove(e)
		c.bytes -= prev.size
	}
	c.entries[q.key] = c.order.PushBack(q)
	c.bytes += q.size
	for c.order.Len() > 0 && (c.order.Len() > c.maxEntries || c.bytes > c.maxBytes) {
		eldest := c.order.Front()
		old := eldest.Value.(*CachedQuery)
		c.order.Remove(eldest)
		delete(c.entries, old.key)
		c.bytes -= old.size
	}
}

// newUncachedQuery is a query pgjdbc creates outside the cache.
func newUncachedQuery(natives int) *CachedQuery {
	q := &CachedQuery{}
	for i := 0; i < natives; i++ {
		q.natives = append(q.natives, &simpleQuery{})
	}
	return q
}

// Execution flags, as pgjdbc's QueryExecutor flags that change what is
// sent.
type ExecFlags struct {
	// NoResults is QUERY_NO_RESULTS (executeUpdate, a batch without
	// generated keys): rows are not kept and the Execute asks for at
	// most one.
	NoResults bool
	// NoBinary is QUERY_NO_BINARY_TRANSFER (a batch that returns
	// generated keys).
	NoBinary bool
	// ForceDescribePortal is QUERY_FORCE_DESCRIBE_PORTAL (a batch on a
	// prepared statement).
	ForceDescribePortal bool
	// DescribeOnly is QUERY_DESCRIBE_ONLY.
	DescribeOnly bool
}

// isOneShot is PgStatement.isOneShotQuery.
func isOneShot(q *CachedQuery, threshold int) bool {
	if q == nil {
		return true
	}
	q.increaseCount(1)
	return threshold == 0 || q.count < threshold
}

// sendPlan is what pgjdbc sends for one native statement of an
// execution, past the Parse.
type sendPlan struct {
	query *simpleQuery
	// describeStatement and describePortal say which Describe pgjdbc
	// sends; the pack always describes the portal, and uses these to
	// know when the driver learns the fields.
	describeStatement bool
	describePortal    bool
	// formats are the result format codes of the Bind, nil for all
	// text.
	formats []int16
	// noResults keeps the rows from the handler; describeOnly sends
	// no Bind or Execute.
	noResults    bool
	describeOnly bool
}

// plan is the sending half of QueryExecutorImpl.sendOneQuery for one
// native statement: sendParse, the describe decisions and sendBind's
// result formats. It changes the query's state as the driver does when
// it sends.
func (q *simpleQuery) plan(types []uint32, oneShot bool, flags ExecFlags, binary map[uint32]bool) *sendPlan {
	p := &sendPlan{query: q, noResults: flags.NoResults, describeOnly: flags.DescribeOnly}
	// sendParse
	if !q.preparedFor(types) {
		q.unprepare()
		if !oneShot {
			q.named = true
			q.types = make([]uint32, len(types))
			copy(q.types, types)
			q.unspecified = make([]bool, len(types))
			for i, t := range types {
				q.unspecified[i] = t == 0
			}
		}
	}
	queryHasUnknown := q.unresolved()
	paramsHasUnknown := false
	for _, t := range types {
		if t == 0 {
			paramsHasUnknown = true
		}
	}
	p.describeStatement = flags.DescribeOnly || (!oneShot && paramsHasUnknown && queryHasUnknown && !q.described)
	if p.describeStatement {
		q.described = true
		q.portalDescrd = true
		if flags.DescribeOnly {
			return p
		}
	}
	// sendBind
	if !flags.NoBinary {
		need := q.needFormats
		q.needFormats = false
		if need && q.fields != nil {
			for i, f := range q.fields {
				if binary[f.TypeOID] {
					q.formats[i] = 1
					q.hasBinary = true
				}
			}
		}
	}
	if flags.NoBinary && q.hasBinary && q.fields != nil {
		for i := range q.formats {
			q.formats[i] = 0
		}
		q.needFormats = true
		q.hasBinary = false
	}
	if !flags.NoBinary && q.hasBinary && q.fields != nil {
		p.formats = append([]int16(nil), q.formats...)
	}
	if !p.describeStatement && (!q.portalDescrd || flags.ForceDescribePortal) {
		p.describePortal = true
		q.portalDescrd = true
	}
	return p
}

// learnFields records a RowDescription answering a Describe the driver
// sent for this statement: the query's fields become those, with the
// formats the server reports (QueryExecutorImpl.processResults,
// ROW_DESCRIPTION_RESPONSE). NoData changes nothing.
func (p *sendPlan) learnFields(fields []Field) {
	if p.describeStatement || p.describePortal {
		p.query.setFields(append([]Field(nil), fields...))
	}
}

// learnParamTypes records a ParameterDescription answering a Describe
// Statement: the prepared parameter types become the resolved ones
// (SimpleQuery.setPrepareTypes), the positions prepared unspecified
// staying marked.
func (p *sendPlan) learnParamTypes(types []uint32) {
	if !p.describeStatement {
		return
	}
	q := p.query
	if len(q.unspecified) < len(types) {
		u := make([]bool, len(types))
		copy(u, q.unspecified)
		q.unspecified = u
	}
	q.types = make([]uint32, len(types))
	copy(q.types, types)
}
