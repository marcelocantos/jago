// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The range and descending views of a TreeMap (subMap, headMap, tailMap,
// descendingMap and the same of a view): one type for all of them, holding
// the bounds in the underlying map's order and whether the view reads
// them backwards. Written from the Javadoc of NavigableMap and SortedMap
// ("the returned map is backed by this map; it supports all optional map
// operations; an attempt to insert a key outside its range throws
// IllegalArgumentException") and the JVM's behaviour (see treemap.go).

type tmSubMap struct {
	m         *TreeMap
	desc      bool // reads the map backwards
	fromStart bool // no lower bound
	lo        any
	loInc     bool
	toEnd     bool // no upper bound
	hi        any
	hiInc     bool

	keys    *tmKeySet
	entries *tmSubEntrySet
	vals    *absMapValues
	reverse *tmSubMap
}

func newSubMap(m *TreeMap, desc, fromStart bool, lo any, loInc, toEnd bool, hi any, hiInc bool) *tmSubMap {
	switch {
	case !fromStart && !toEnd:
		if m.compare(lo, hi) > 0 {
			panic(NewIllegalArgumentException("fromKey > toKey"))
		}
	default:
		if !fromStart {
			m.compare(lo, lo) // a bound of the wrong type, or null, is refused
		}
		if !toEnd {
			m.compare(hi, hi)
		}
	}
	return &tmSubMap{m: m, desc: desc, fromStart: fromStart, lo: lo, loInc: loInc, toEnd: toEnd, hi: hi, hiInc: hiInc}
}

func (s *tmSubMap) Class_() *Class {
	if s.desc {
		return tmDescSubMapClass
	}
	return tmAscSubMapClass
}

// ---- the range ---------------------------------------------------------------

func (s *tmSubMap) tooLow(key any) bool {
	if s.fromStart {
		return false
	}
	c := s.m.compare(key, s.lo)
	return c < 0 || c == 0 && !s.loInc
}

func (s *tmSubMap) tooHigh(key any) bool {
	if s.toEnd {
		return false
	}
	c := s.m.compare(key, s.hi)
	return c > 0 || c == 0 && !s.hiInc
}

func (s *tmSubMap) inRange(key any) bool { return !s.tooLow(key) && !s.tooHigh(key) }

// inClosedRange is inRange as though both bounds were inclusive.
func (s *tmSubMap) inClosedRange(key any) bool {
	return (s.fromStart || s.m.compare(key, s.lo) >= 0) && (s.toEnd || s.m.compare(s.hi, key) >= 0)
}

// inRangeInc is the test for a new bound: an exclusive one may sit on the
// edge of the range.
func (s *tmSubMap) inRangeInc(key any, inclusive bool) bool {
	if inclusive {
		return s.inRange(key)
	}
	return s.inClosedRange(key)
}

func outOfRangeKey() Throwable { return NewIllegalArgumentException("key out of range") }

// ---- neighbours within the range, in the underlying map's order ------------------

func (s *tmSubMap) absLowest() *tmEntry {
	var e *tmEntry
	switch {
	case s.fromStart:
		e = s.m.firstNode()
	case s.loInc:
		e = s.m.ceilingEntry0(s.lo)
	default:
		e = s.m.higherEntry0(s.lo)
	}
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absHighest() *tmEntry {
	var e *tmEntry
	switch {
	case s.toEnd:
		e = s.m.lastNode()
	case s.hiInc:
		e = s.m.floorEntry0(s.hi)
	default:
		e = s.m.lowerEntry0(s.hi)
	}
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absCeiling(key any) *tmEntry {
	if s.tooLow(key) {
		return s.absLowest()
	}
	e := s.m.ceilingEntry0(key)
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absHigher(key any) *tmEntry {
	if s.tooLow(key) {
		return s.absLowest()
	}
	e := s.m.higherEntry0(key)
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absFloor(key any) *tmEntry {
	if s.tooHigh(key) {
		return s.absHighest()
	}
	e := s.m.floorEntry0(key)
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absLower(key any) *tmEntry {
	if s.tooHigh(key) {
		return s.absHighest()
	}
	e := s.m.lowerEntry0(key)
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

// absHighFence is the first entry above the range, absLowFence the first
// below it: where an upward or a downward walk of the range stops.
func (s *tmSubMap) absHighFence() *tmEntry {
	switch {
	case s.toEnd:
		return nil
	case s.hiInc:
		return s.m.higherEntry0(s.hi)
	}
	return s.m.ceilingEntry0(s.hi)
}

func (s *tmSubMap) absLowFence() *tmEntry {
	switch {
	case s.fromStart:
		return nil
	case s.loInc:
		return s.m.lowerEntry0(s.lo)
	}
	return s.m.floorEntry0(s.lo)
}

// The same in the view's own order: a descending view swaps them.

func (s *tmSubMap) subLowest() *tmEntry {
	if s.desc {
		return s.absHighest()
	}
	return s.absLowest()
}

func (s *tmSubMap) subHighest() *tmEntry {
	if s.desc {
		return s.absLowest()
	}
	return s.absHighest()
}

func (s *tmSubMap) subCeiling(k any) *tmEntry {
	if s.desc {
		return s.absFloor(k)
	}
	return s.absCeiling(k)
}

func (s *tmSubMap) subHigher(k any) *tmEntry {
	if s.desc {
		return s.absLower(k)
	}
	return s.absHigher(k)
}

func (s *tmSubMap) subFloor(k any) *tmEntry {
	if s.desc {
		return s.absCeiling(k)
	}
	return s.absFloor(k)
}

func (s *tmSubMap) subLower(k any) *tmEntry {
	if s.desc {
		return s.absHigher(k)
	}
	return s.absLower(k)
}

// ---- iterating -------------------------------------------------------------------

func fenceOf(e *tmEntry) any {
	if e == nil {
		return fenceNone
	}
	return e.key
}

// walk iterates the range in the view's order (backwards false) or the
// reverse of it.
func (s *tmSubMap) walk(backwards bool, pick func(*tmEntry) any, cls *Class) *tmIter {
	if s.desc != backwards {
		return s.m.iterate(s.absHighest(), fenceOf(s.absLowFence()), true, pick, cls)
	}
	return s.m.iterate(s.absLowest(), fenceOf(s.absHighFence()), false, pick, cls)
}

var (
	tmSubKeyIter       = jdkClass("java.util.TreeMap$NavigableSubMap$SubMapKeyIterator", KindClass)
	tmSubDescKeyIter   = jdkClass("java.util.TreeMap$NavigableSubMap$DescendingSubMapKeyIterator", KindClass)
	tmSubEntryIter     = jdkClass("java.util.TreeMap$NavigableSubMap$SubMapEntryIterator", KindClass)
	tmSubDescEntryIter = jdkClass("java.util.TreeMap$NavigableSubMap$DescendingSubMapEntryIterator", KindClass)
)

func (s *tmSubMap) keyIterator() Iterator {
	if s.desc {
		return s.walk(false, pickTmKey, tmSubDescKeyIter)
	}
	return s.walk(false, pickTmKey, tmSubKeyIter)
}

func (s *tmSubMap) descendingKeyIterator() Iterator {
	if s.desc {
		return s.walk(true, pickTmKey, tmSubKeyIter)
	}
	return s.walk(true, pickTmKey, tmSubDescKeyIter)
}

func (s *tmSubMap) entryIterator() Iterator {
	if s.desc {
		return s.walk(false, pickTmEntry, tmSubDescEntryIter)
	}
	return s.walk(false, pickTmEntry, tmSubEntryIter)
}

// ---- the map --------------------------------------------------------------------------

func (s *tmSubMap) Comparator() Comparator {
	if s.desc {
		return collectionsReverseOrder(s.m.cmp)
	}
	return s.m.cmp
}

func (s *tmSubMap) ContainsKey(key any) bool { return s.inRange(key) && s.m.ContainsKey(key) }

func (s *tmSubMap) Get(key any) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.Get(key)
}

func (s *tmSubMap) Remove(key any) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.Remove(key)
}

func (s *tmSubMap) Put(key, value any) any {
	if !s.inRange(key) {
		panic(outOfRangeKey())
	}
	return s.m.Put(key, value)
}

func (s *tmSubMap) PutIfAbsent(key, value any) any {
	if !s.inRange(key) {
		panic(outOfRangeKey())
	}
	return s.m.PutIfAbsent(key, value)
}

func (s *tmSubMap) Merge(key, value any, f BiFunction) any {
	if !s.inRange(key) {
		requireNonNull(f == nil)
		panic(outOfRangeKey())
	}
	return s.m.Merge(key, value, f)
}

// Outside the range, a function that produces nothing leaves the map as it
// is, and one that produces a value is an attempt to insert a key that is
// out of range.

func (s *tmSubMap) ComputeIfAbsent(key any, f Function) any {
	if !s.inRange(key) {
		if v := f(key); v != nil {
			panic(outOfRangeKey())
		}
		return nil
	}
	return s.m.ComputeIfAbsent(key, f)
}

func (s *tmSubMap) Compute(key any, f BiFunction) any {
	if !s.inRange(key) {
		if v := f(key, nil); v != nil {
			panic(outOfRangeKey())
		}
		return nil
	}
	return s.m.Compute(key, f)
}

func (s *tmSubMap) ComputeIfPresent(key any, f BiFunction) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.ComputeIfPresent(key, f)
}

func (s *tmSubMap) CeilingEntry(k any) MapEntry { return exportEntry(s.subCeiling(k)) }
func (s *tmSubMap) CeilingKey(k any) any        { return keyOrNull(s.subCeiling(k)) }
func (s *tmSubMap) HigherEntry(k any) MapEntry  { return exportEntry(s.subHigher(k)) }
func (s *tmSubMap) HigherKey(k any) any         { return keyOrNull(s.subHigher(k)) }
func (s *tmSubMap) FloorEntry(k any) MapEntry   { return exportEntry(s.subFloor(k)) }
func (s *tmSubMap) FloorKey(k any) any          { return keyOrNull(s.subFloor(k)) }
func (s *tmSubMap) LowerEntry(k any) MapEntry   { return exportEntry(s.subLower(k)) }
func (s *tmSubMap) LowerKey(k any) any          { return keyOrNull(s.subLower(k)) }
func (s *tmSubMap) FirstKey() any               { return keyOf(s.subLowest()) }
func (s *tmSubMap) LastKey() any                { return keyOf(s.subHighest()) }
func (s *tmSubMap) FirstEntry() MapEntry        { return exportEntry(s.subLowest()) }
func (s *tmSubMap) LastEntry() MapEntry         { return exportEntry(s.subHighest()) }

func (s *tmSubMap) PollFirstEntry() MapEntry {
	e := s.subLowest()
	r := exportEntry(e)
	if e != nil {
		s.m.deleteNode(e)
	}
	return r
}

func (s *tmSubMap) PollLastEntry() MapEntry {
	e := s.subHighest()
	r := exportEntry(e)
	if e != nil {
		s.m.deleteNode(e)
	}
	return r
}

func (s *tmSubMap) NavigableKeySet() NavigableSet {
	if s.keys == nil {
		s.keys = &tmKeySet{s}
	}
	return s.keys
}

func (s *tmSubMap) KeySet() Set                    { return s.NavigableKeySet() }
func (s *tmSubMap) DescendingKeySet() NavigableSet { return s.DescendingMap().NavigableKeySet() }

func (s *tmSubMap) DescendingMap() NavigableMap {
	if s.reverse == nil {
		r := *s
		r.desc = !s.desc
		// The JVM gives the reverse of a reverse a fresh object (with its own
		// size cache), never the original.
		r.keys, r.entries, r.vals, r.reverse = nil, nil, nil, nil
		s.reverse = &r
	}
	return s.reverse
}

func (s *tmSubMap) SubMap(from, to any) NavigableMap { return s.SubMapInclusive(from, true, to, false) }
func (s *tmSubMap) HeadMap(to any) NavigableMap      { return s.HeadMapInclusive(to, false) }
func (s *tmSubMap) TailMap(from any) NavigableMap    { return s.TailMapInclusive(from, true) }

func (s *tmSubMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) NavigableMap {
	if !s.inRangeInc(from, fromInc) {
		panic(NewIllegalArgumentException("fromKey out of range"))
	}
	if !s.inRangeInc(to, toInc) {
		panic(NewIllegalArgumentException("toKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, false, to, toInc, false, from, fromInc)
	}
	return newSubMap(s.m, false, false, from, fromInc, false, to, toInc)
}

func (s *tmSubMap) HeadMapInclusive(to any, inc bool) NavigableMap {
	if !s.inRangeInc(to, inc) {
		panic(NewIllegalArgumentException("toKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, false, to, inc, s.toEnd, s.hi, s.hiInc)
	}
	return newSubMap(s.m, false, s.fromStart, s.lo, s.loInc, false, to, inc)
}

func (s *tmSubMap) TailMapInclusive(from any, inc bool) NavigableMap {
	if !s.inRangeInc(from, inc) {
		panic(NewIllegalArgumentException("fromKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, s.fromStart, s.lo, s.loInc, false, from, inc)
	}
	return newSubMap(s.m, false, false, from, inc, s.toEnd, s.hi, s.hiInc)
}

func (s *tmSubMap) IsEmpty() bool {
	if s.fromStart && s.toEnd {
		return s.m.IsEmpty()
	}
	return s.EntrySet().IsEmpty()
}

func (s *tmSubMap) Size() int32 {
	if s.fromStart && s.toEnd {
		return s.m.size
	}
	return s.EntrySet().Size()
}

func (s *tmSubMap) EntrySet() Set {
	if s.entries == nil {
		s.entries = &tmSubEntrySet{s: s, size: -1}
	}
	return s.entries
}

func (s *tmSubMap) Values() Collection {
	if s.vals == nil {
		s.vals = &absMapValues{m: s}
	}
	return s.vals
}

func (s *tmSubMap) ContainsValue(v any) bool       { return absMapContainsValue(s, v) }
func (s *tmSubMap) PutAll(src Map)                 { absMapPutAll(s, src) }
func (s *tmSubMap) Clear()                         { s.EntrySet().Clear() }
func (s *tmSubMap) GetOrDefault(key, def any) any  { return mapGetOrDefault(s, key, def) }
func (s *tmSubMap) Replace(key, value any) any     { return mapReplace(s, key, value) }
func (s *tmSubMap) ReplaceIf(key, old, v any) bool { return mapReplaceIf(s, key, old, v) }
func (s *tmSubMap) RemoveEntry(key, value any) bool {
	return mapRemoveIf(s, key, value)
}
func (s *tmSubMap) ForEach(f BiConsumer)    { mapForEach(s, f) }
func (s *tmSubMap) ReplaceAll(f BiFunction) { mapReplaceAll(s, f) }
func (s *tmSubMap) Equals(o any) bool       { return absMapEquals(s, o) }
func (s *tmSubMap) HashCode() int32         { return mapHashCode(s) }
func (s *tmSubMap) ToString() string        { return mapToString(s) }
func (s *tmSubMap) PutFirst(k, v any) any   { panic(unsupported()) }
func (s *tmSubMap) PutLast(k, v any) any    { panic(unsupported()) }

// ---- the entries of a view ---------------------------------------------------------------

// tmSubEntrySet is the entry set of a sub-map, which counts its entries
// by walking them and keeps the count until the tree next changes. The
// count is begun before the walk, so a walk that throws (a bound that
// cannot be compared with the keys) leaves a count of 0 that the next
// call, with the tree as it was, returns without walking again.
type tmSubEntrySet struct {
	s         *tmSubMap
	size      int32
	sizeStamp int32
}

func (v *tmSubEntrySet) Class_() *Class     { return tmSubEntrySetClass }
func (v *tmSubEntrySet) Iterator() Iterator { return v.s.entryIterator() }

func (v *tmSubEntrySet) Size() int32 {
	s := v.s
	if s.fromStart && s.toEnd {
		return s.m.size
	}
	if v.size == -1 || v.sizeStamp != s.m.modCount {
		v.sizeStamp = s.m.modCount
		v.size = 0
		for it := s.entryIterator(); it.HasNext(); it.Next() {
			v.size++
		}
	}
	return v.size
}

func (v *tmSubEntrySet) IsEmpty() bool {
	s := v.s
	if s.fromStart && s.toEnd {
		return s.m.IsEmpty()
	}
	// Observed on the JVM: the high bound is tested a second time on the
	// entry absLowest returned, so a head view's isEmpty costs two compares.
	n := s.absLowest()
	return n == nil || s.tooHigh(n.key)
}

func (v *tmSubEntrySet) Contains(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	k := e.GetKey()
	if !v.s.inRange(k) {
		return false
	}
	n := v.s.m.getEntry(k)
	return n != nil && ObjectsEquals(n.value, e.GetValue())
}

func (v *tmSubEntrySet) Remove(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	k := e.GetKey()
	if !v.s.inRange(k) {
		return false
	}
	n := v.s.m.getEntry(k)
	if n != nil && ObjectsEquals(n.value, e.GetValue()) {
		v.s.m.deleteNode(n)
		return true
	}
	return false
}

func (v *tmSubEntrySet) Clear()                        { abstractClear(v) }
func (v *tmSubEntrySet) Add(any) bool                  { panic(unsupported()) }
func (v *tmSubEntrySet) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *tmSubEntrySet) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *tmSubEntrySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(v, c) }
func (v *tmSubEntrySet) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *tmSubEntrySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *tmSubEntrySet) ToArray() []any                { return abstractToArray(v) }
func (v *tmSubEntrySet) Stream() *Stream               { return streamOfIterable(v) }
func (v *tmSubEntrySet) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *tmSubEntrySet) Equals(o any) bool             { return abstractSetEquals(v, o) }
func (v *tmSubEntrySet) HashCode() int32               { return setHashCode(v) }
func (v *tmSubEntrySet) ToString() string              { return collectionToString(v) }

// ---- TreeMap's own range views -------------------------------------------------------------

func (m *TreeMap) DescendingMap() NavigableMap {
	if m.desc == nil {
		m.desc = newSubMap(m, true, true, nil, true, true, nil, true)
	}
	return m.desc
}

func (m *TreeMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) NavigableMap {
	return newSubMap(m, false, false, from, fromInc, false, to, toInc)
}

func (m *TreeMap) HeadMapInclusive(to any, inclusive bool) NavigableMap {
	return newSubMap(m, false, true, nil, true, false, to, inclusive)
}

func (m *TreeMap) TailMapInclusive(from any, inclusive bool) NavigableMap {
	return newSubMap(m, false, false, from, inclusive, true, nil, true)
}

func (m *TreeMap) SubMap(from, to any) NavigableMap { return m.SubMapInclusive(from, true, to, false) }
func (m *TreeMap) HeadMap(to any) NavigableMap      { return m.HeadMapInclusive(to, false) }
func (m *TreeMap) TailMap(from any) NavigableMap    { return m.TailMapInclusive(from, true) }
