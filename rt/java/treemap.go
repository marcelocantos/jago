// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "sort"

var (
	treeMapClass = jdkClass("java.util.TreeMap", KindClass)
	treeSetClass = jdkClass("java.util.TreeSet", KindClass)
)

// TreeMap is java.util.TreeMap: entries kept sorted by key. It is a
// sorted slice, not a red-black tree; the order of every observable
// operation is the same.
type TreeMap struct {
	entries  []*MapEntryObject
	cmp      Comparator
	modCount int32
	// view is set for a headMap, tailMap or subMap: the map is then a
	// window on another one, its entries a slice of that map's (so a
	// write to a value reaches the base through the shared entry), and
	// every use first re-derives the window, since the base can have
	// changed.
	view *treeWindow
}

// treeWindow is the key range of a TreeMap view.
type treeWindow struct {
	base         *TreeMap
	lo, hi       any
	hasLo, hasHi bool
	loInc, hiInc bool
	offset       int // index in base.entries of the first entry of the window
	// desc marks descendingMap: the same entries in the opposite order,
	// rebuilt when the base's structure changes (cachedMod).
	desc      bool
	cached    bool
	cachedMod int32
}

// refresh makes a view's entries the current window of its base.
func (m *TreeMap) refresh() {
	w := m.view
	if w == nil {
		return
	}
	b := w.base
	b.refresh()
	if w.desc {
		if w.cached && w.cachedMod == b.mod() && len(m.entries) == len(b.entries) {
			return
		}
		rev := make([]*MapEntryObject, len(b.entries))
		for i, e := range b.entries {
			rev[len(rev)-1-i] = e
		}
		m.entries, w.cached, w.cachedMod = rev, true, b.mod()
		return
	}
	lo, hi := 0, len(b.entries)
	if w.hasLo {
		lo = b.search(w.lo, !w.loInc)
	}
	if w.hasHi {
		hi = b.search(w.hi, w.hiInc)
	}
	if hi < lo {
		hi = lo
	}
	w.offset = lo
	m.entries = b.entries[lo:hi:hi]
}

// mod is the modification count the iterators compare: a view's is its
// base's.
func (m *TreeMap) mod() int32 {
	if m.view != nil {
		return m.view.base.mod()
	}
	return m.modCount
}

// search is the first index whose key is at or after key (after the
// entries equal to it when past is set), with no range check.
func (m *TreeMap) search(key any, past bool) int {
	return sort.Search(len(m.entries), func(i int) bool {
		c := m.compare(m.entries[i].key, key)
		if past {
			return c > 0
		}
		return c >= 0
	})
}

// inRange reports whether key lies within a view's range.
func (m *TreeMap) inRange(key any) bool {
	w := m.view
	if w == nil {
		return true
	}
	if w.hasLo {
		if c := m.compare(key, w.lo); c < 0 || (c == 0 && !w.loInc) {
			return false
		}
	}
	if w.hasHi {
		if c := m.compare(key, w.hi); c > 0 || (c == 0 && !w.hiInc) {
			return false
		}
	}
	return m.view.base.inRange(key)
}

func outOfRange() Throwable { return NewIllegalArgumentException("key out of range") }

// NewTreeMap is `new TreeMap<>()`.
func NewTreeMap() *TreeMap { return &TreeMap{} }

// NewTreeMapWith is `new TreeMap<>(Comparator)`.
func NewTreeMapWith(c Comparator) *TreeMap { return &TreeMap{cmp: c} }

// NewTreeMapOf is `new TreeMap<>(Map)`.
func NewTreeMapOf(src Map) *TreeMap {
	m := NewTreeMap()
	if sm, ok := src.(*TreeMap); ok {
		m.cmp = sm.cmp
	}
	m.PutAll(src)
	return m
}

// As_TreeMap is the instanceof TreeMap test.
func (m *TreeMap) As_TreeMap() *TreeMap { return m }

func (m *TreeMap) Class_() *Class { return treeMapClass }

func (m *TreeMap) compare(a, b any) int32 {
	if m.cmp != nil {
		return m.cmp(a, b)
	}
	if a == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.Comparable.compareTo(Object)\" because \"k1\" is null"))
	}
	return CompareTo(a, nonNullArg(b))
}

// find returns the position of key and whether it is present.
func (m *TreeMap) find(key any) (int, bool) {
	m.refresh()
	if m.cmp == nil {
		nonNullArg(key)
	}
	if m.view != nil && !m.inRange(key) {
		panic(outOfRange())
	}
	if len(m.entries) == 0 {
		// TreeMap.put type-checks the first key by comparing it with
		// itself.
		m.compare(key, key)
		return 0, false
	}
	i := sort.Search(len(m.entries), func(i int) bool { return m.compare(m.entries[i].key, key) >= 0 })
	return i, i < len(m.entries) && m.compare(m.entries[i].key, key) == 0
}

func (m *TreeMap) lookup(key any) (int, bool) {
	m.refresh()
	if m.view != nil {
		if m.cmp == nil {
			nonNullArg(key)
		}
		if !m.inRange(key) {
			return 0, false
		}
		return m.rawFind(key)
	}
	if len(m.entries) == 0 {
		if m.cmp == nil {
			nonNullArg(key)
		}
		return 0, false
	}
	return m.find(key)
}

// rawFind is find without the empty-map type check or the range check.
func (m *TreeMap) rawFind(key any) (int, bool) {
	i := m.search(key, false)
	return i, i < len(m.entries) && m.compare(m.entries[i].key, key) == 0
}

func (m *TreeMap) Size() int32   { m.refresh(); return int32(len(m.entries)) }
func (m *TreeMap) IsEmpty() bool { m.refresh(); return len(m.entries) == 0 }

func (m *TreeMap) Get(key any) any {
	m.refresh()
	if i, ok := m.lookup(key); ok {
		return m.entries[i].value
	}
	return nil
}

func (m *TreeMap) ContainsKey(key any) bool {
	m.refresh()
	_, ok := m.lookup(key)
	return ok
}

func (m *TreeMap) ContainsValue(v any) bool {
	m.refresh()
	for _, e := range m.entries {
		if ObjectsEquals(v, e.value) {
			return true
		}
	}
	return false
}

func (m *TreeMap) GetOrDefault(key, def any) any {
	m.refresh()
	if i, ok := m.lookup(key); ok {
		return m.entries[i].value
	}
	return def
}

func (m *TreeMap) Put(key, value any) any {
	m.refresh()
	i, ok := m.find(key)
	if ok {
		old := m.entries[i].value
		m.entries[i].value = value
		return old
	}
	m.insert(i, key, value)
	return nil
}

func (m *TreeMap) insert(i int, key, value any) {
	if w := m.view; w != nil {
		if w.desc {
			w.base.insert(len(w.base.entries)-i, key, value)
		} else {
			w.base.insert(w.offset+i, key, value)
		}
		m.refresh()
		return
	}
	m.modCount++
	m.entries = append(m.entries, nil)
	copy(m.entries[i+1:], m.entries[i:])
	m.entries[i] = &MapEntryObject{key: key, value: value}
}

func (m *TreeMap) removeAt(i int) *MapEntryObject {
	e := m.entries[i]
	if w := m.view; w != nil {
		if w.desc {
			w.base.removeAt(len(w.base.entries) - 1 - i)
		} else {
			w.base.removeAt(w.offset + i)
		}
		m.refresh()
		return e
	}
	m.modCount++
	m.entries = append(m.entries[:i], m.entries[i+1:]...)
	return e
}

func (m *TreeMap) Remove(key any) any {
	m.refresh()
	if i, ok := m.lookup(key); ok {
		return m.removeAt(i).value
	}
	return nil
}

func (m *TreeMap) RemoveEntry(key, value any) bool {
	m.refresh()
	if i, ok := m.lookup(key); ok && ObjectsEquals(m.entries[i].value, value) {
		m.removeAt(i)
		return true
	}
	return false
}

func (m *TreeMap) PutAll(src Map) {
	m.refresh()
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.Put(e.GetKey(), e.GetValue())
	}
}

func (m *TreeMap) Clear() {
	m.refresh()
	if w := m.view; w != nil {
		b := w.base
		n := len(m.entries)
		if n > 0 {
			b.removeRange(w.offset, w.offset+n)
		}
		m.refresh()
		return
	}
	m.modCount++
	m.entries = nil
}

// removeRange deletes entries [lo, hi) of a map (through its own base
// for a view).
func (m *TreeMap) removeRange(lo, hi int) {
	if w := m.view; w != nil {
		if w.desc {
			n := len(w.base.entries)
			w.base.removeRange(n-hi, n-lo)
		} else {
			w.base.removeRange(w.offset+lo, w.offset+hi)
		}
		m.refresh()
		return
	}
	m.modCount++
	m.entries = append(m.entries[:lo], m.entries[hi:]...)
}

func (m *TreeMap) PutIfAbsent(key, value any) any {
	m.refresh()
	i, ok := m.find(key)
	if ok {
		old := m.entries[i].value
		if old == nil {
			m.entries[i].value = value
		}
		return old
	}
	m.insert(i, key, value)
	return nil
}

func (m *TreeMap) ComputeIfAbsent(key any, f Function) any {
	m.refresh()
	needFn(f == nil)
	i, ok := m.find(key)
	if ok && m.entries[i].value != nil {
		return m.entries[i].value
	}
	mc := m.mod()
	v := f(key)
	if mc != m.mod() {
		panic(newConcurrentModification())
	}
	if v == nil {
		return nil
	}
	if ok {
		m.entries[i].value = v
	} else {
		m.insert(i, key, v)
	}
	return v
}

func (m *TreeMap) ComputeIfPresent(key any, f BiFunction) any {
	m.refresh()
	needFn(f == nil)
	i, ok := m.lookup(key)
	if !ok || m.entries[i].value == nil {
		return nil
	}
	v := f(key, m.entries[i].value)
	if v == nil {
		m.Remove(key)
		return nil
	}
	m.entries[i].value = v
	return v
}

func (m *TreeMap) Compute(key any, f BiFunction) any {
	m.refresh()
	needFn(f == nil)
	i, ok := m.find(key)
	var old any
	if ok {
		old = m.entries[i].value
	}
	mc := m.mod()
	v := f(key, old)
	if mc != m.mod() {
		panic(newConcurrentModification())
	}
	switch {
	case ok && v != nil:
		m.entries[i].value = v
	case ok:
		m.removeAt(i)
	case v != nil:
		m.insert(i, key, v)
	}
	return v
}

func (m *TreeMap) Merge(key, value any, f BiFunction) any {
	m.refresh()
	if value == nil || f == nil {
		panic(NewNullPointerException(NullString))
	}
	i, ok := m.find(key)
	if !ok {
		m.insert(i, key, value)
		return value
	}
	v := value
	if m.entries[i].value != nil {
		v = f(m.entries[i].value, value)
	}
	if v == nil {
		m.removeAt(i)
	} else {
		m.entries[i].value = v
	}
	return v
}

func (m *TreeMap) Replace(key, value any) any {
	m.refresh()
	if i, ok := m.lookup(key); ok {
		old := m.entries[i].value
		m.entries[i].value = value
		return old
	}
	return nil
}

func (m *TreeMap) ForEach(f BiConsumer) {
	m.refresh()
	needFn(f == nil)
	mc := m.mod()
	for _, e := range m.entries {
		f(e.key, e.value)
		if m.mod() != mc {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) ReplaceAll(f BiFunction) {
	m.refresh()
	needFn(f == nil)
	for _, e := range m.entries {
		e.value = f(e.key, e.value)
	}
}

func (m *TreeMap) Equals(o any) bool { m.refresh(); return mapEquals(m, o) }
func (m *TreeMap) HashCode() int32   { m.refresh(); return mapHashCode(m) }
func (m *TreeMap) ToString() string  { m.refresh(); return mapToString(m) }

type treeIterator struct {
	m        *TreeMap
	i        int
	last     *MapEntryObject
	expected int32
	pick     func(*MapEntryObject) any
	desc     bool
}

func (it *treeIterator) HasNext() bool {
	it.m.refresh()
	if it.desc {
		return it.i >= 0
	}
	return it.i < len(it.m.entries)
}

func (it *treeIterator) Next() any {
	it.m.refresh()
	if !it.HasNext() {
		panic(New0((*NoSuchElementException).Init0))
	}
	if it.m.mod() != it.expected {
		panic(newConcurrentModification())
	}
	it.last = it.m.entries[it.i]
	if it.desc {
		it.i--
	} else {
		it.i++
	}
	return it.pick(it.last)
}

func (it *treeIterator) Remove() {
	if it.last == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	if it.m.mod() != it.expected {
		panic(newConcurrentModification())
	}
	for i, e := range it.m.entries {
		if e == it.last {
			it.m.removeAt(i)
			if !it.desc {
				it.i = i
			}
			break
		}
	}
	it.last = nil
	it.expected = it.m.mod()
}

func (m *TreeMap) iterator(pick func(*MapEntryObject) any) Iterator {
	m.refresh()
	m.refresh()
	return &treeIterator{m: m, expected: m.mod(), pick: pick}
}

func treeKey(e *MapEntryObject) any   { return e.key }
func treeValue(e *MapEntryObject) any { return e.value }
func treeEntry(e *MapEntryObject) any { return e }

func (m *TreeMap) KeySet() Set {
	m.refresh()
	return &mapView{m: m, kind: viewKeys, iter: func() Iterator { return m.iterator(treeKey) }}
}
func (m *TreeMap) Values() Collection {
	m.refresh()
	return &mapView{m: m, kind: viewValues, iter: func() Iterator { return m.iterator(treeValue) }}
}
func (m *TreeMap) EntrySet() Set {
	m.refresh()
	return &mapView{m: m, kind: viewEntries, iter: func() Iterator { return m.iterator(treeEntry) }}
}

func (m *TreeMap) need() {
	m.refresh()
	if len(m.entries) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
}

// FirstKey is TreeMap.firstKey.
func (m *TreeMap) FirstKey() any { m.refresh(); m.need(); return m.entries[0].key }

// LastKey is TreeMap.lastKey.
func (m *TreeMap) LastKey() any { m.refresh(); m.need(); return m.entries[len(m.entries)-1].key }

func entryOrNil(e *MapEntryObject) MapEntry {
	if e == nil {
		return nil
	}
	return &MapEntryObject{key: e.key, value: e.value, immutable: true}
}

func (m *TreeMap) at(i int) *MapEntryObject {
	m.refresh()
	if i < 0 || i >= len(m.entries) {
		return nil
	}
	return m.entries[i]
}

// FirstEntry is TreeMap.firstEntry.
func (m *TreeMap) FirstEntry() MapEntry { m.refresh(); return entryOrNil(m.at(0)) }

// LastEntry is TreeMap.lastEntry.
func (m *TreeMap) LastEntry() MapEntry { m.refresh(); return entryOrNil(m.at(len(m.entries) - 1)) }

// PollFirstEntry is TreeMap.pollFirstEntry.
func (m *TreeMap) PollFirstEntry() MapEntry {
	m.refresh()
	if len(m.entries) == 0 {
		return nil
	}
	return entryOrNil(m.removeAt(0))
}

// PollLastEntry is TreeMap.pollLastEntry.
func (m *TreeMap) PollLastEntry() MapEntry {
	m.refresh()
	if len(m.entries) == 0 {
		return nil
	}
	return entryOrNil(m.removeAt(len(m.entries) - 1))
}

// rel finds the entry relative to key: floor (<=), ceiling (>=),
// lower (<), higher (>).
func (m *TreeMap) rel(key any, below, inclusive bool) *MapEntryObject {
	m.refresh()
	i, ok := m.lookup(key)
	switch {
	case ok && inclusive:
		return m.entries[i]
	case below:
		return m.at(i - 1)
	case ok:
		return m.at(i + 1)
	}
	return m.at(i)
}

func keyOrNil(e *MapEntryObject) any {
	if e == nil {
		return nil
	}
	return e.key
}

func (m *TreeMap) FloorKey(k any) any        { m.refresh(); return keyOrNil(m.rel(k, true, true)) }
func (m *TreeMap) CeilingKey(k any) any      { m.refresh(); return keyOrNil(m.rel(k, false, true)) }
func (m *TreeMap) LowerKey(k any) any        { m.refresh(); return keyOrNil(m.rel(k, true, false)) }
func (m *TreeMap) HigherKey(k any) any       { m.refresh(); return keyOrNil(m.rel(k, false, false)) }
func (m *TreeMap) FloorEntry(k any) MapEntry { m.refresh(); return entryOrNil(m.rel(k, true, true)) }
func (m *TreeMap) CeilingEntry(k any) MapEntry {
	m.refresh()
	return entryOrNil(m.rel(k, false, true))
}
func (m *TreeMap) LowerEntry(k any) MapEntry  { m.refresh(); return entryOrNil(m.rel(k, true, false)) }
func (m *TreeMap) HigherEntry(k any) MapEntry { m.refresh(); return entryOrNil(m.rel(k, false, false)) }

// copyAll is a new map of the same order holding copies of the
// entries.
func (m *TreeMap) copyAll() *TreeMap {
	m.refresh()
	out := &TreeMap{cmp: m.cmp}
	for _, e := range m.entries {
		out.entries = append(out.entries, &MapEntryObject{key: e.key, value: e.value})
	}
	return out
}

// bound is the index of the first entry past key (after the entries
// equal to it when inclusive).
func (m *TreeMap) bound(key any, inclusive bool) int {
	m.refresh()
	return m.search(key, inclusive)
}

// window is a view of the entries between two keys: headMap, tailMap
// and subMap. It checks and range-checks its keys as AscendingSubMap's
// constructor and methods do.
func (m *TreeMap) window(lo any, hasLo, loInc bool, hi any, hasHi, hiInc bool) *TreeMap {
	m.refresh()
	switch {
	case hasLo && hasHi:
		if m.compare(lo, hi) > 0 {
			panic(NewIllegalArgumentException("fromKey > toKey"))
		}
	default:
		if hasLo {
			m.compare(lo, lo) // type (and null) check
		}
		if hasHi {
			m.compare(hi, hi)
		}
	}
	if m.view != nil {
		if hasLo && !m.inClosedRange(lo) {
			panic(NewIllegalArgumentException("fromKey out of range"))
		}
		if hasHi && !m.inClosedRange(hi) {
			panic(NewIllegalArgumentException("toKey out of range"))
		}
	}
	return &TreeMap{cmp: m.cmp, view: &treeWindow{base: m, lo: lo, hi: hi, hasLo: hasLo, hasHi: hasHi, loInc: loInc, hiInc: hiInc}}
}

// inClosedRange reports whether key lies within a view's range with
// both ends counted in, whatever their flags.
func (m *TreeMap) inClosedRange(key any) bool {
	w := m.view
	if w == nil {
		return true
	}
	if w.hasLo && m.compare(key, w.lo) < 0 {
		return false
	}
	if w.hasHi && m.compare(key, w.hi) > 0 {
		return false
	}
	return w.base.inClosedRange(key)
}

// HeadMap is TreeMap.headMap(toKey): a view of the entries below it.
func (m *TreeMap) HeadMap(to any) *TreeMap { return m.window(nil, false, false, to, true, false) }

// HeadMapInclusive is TreeMap.headMap(toKey, inclusive).
func (m *TreeMap) HeadMapInclusive(to any, inclusive bool) *TreeMap {
	return m.window(nil, false, false, to, true, inclusive)
}

// TailMap is TreeMap.tailMap(fromKey).
func (m *TreeMap) TailMap(from any) *TreeMap { return m.window(from, true, true, nil, false, false) }

// TailMapInclusive is TreeMap.tailMap(fromKey, inclusive).
func (m *TreeMap) TailMapInclusive(from any, inclusive bool) *TreeMap {
	return m.window(from, true, inclusive, nil, false, false)
}

// SubMap is TreeMap.subMap(from, to).
func (m *TreeMap) SubMap(from, to any) *TreeMap {
	return m.window(from, true, true, to, true, false)
}

// SubMapInclusive is TreeMap.subMap(from, fromInclusive, to,
// toInclusive).
func (m *TreeMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) *TreeMap {
	return m.window(from, true, fromInc, to, true, toInc)
}

// DescendingMap is TreeMap.descendingMap: the entries in the opposite
// order, as a view.
func (m *TreeMap) DescendingMap() *TreeMap {
	m.refresh()
	return &TreeMap{cmp: ComparatorReversed(m.comparator()), view: &treeWindow{base: m, desc: true}}
}

// DescendingKeySet is TreeMap.descendingKeySet.
func (m *TreeMap) DescendingKeySet() Set { return m.DescendingKeySetSorted() }

// DescendingKeySetSorted is descendingKeySet() as a TreeSet.
func (m *TreeMap) DescendingKeySetSorted() *TreeSet {
	s := newTreeSet(m.DescendingMap())
	s.keysOf = true
	return s
}

func (m *TreeMap) comparator() Comparator {
	if m.cmp != nil {
		return m.cmp
	}
	return ComparatorNaturalOrder()
}

// NavigableKeySet is TreeMap.navigableKeySet: the keys, as a view that
// does not accept additions.
func (m *TreeMap) NavigableKeySet() Set { return m.KeySetSorted() }

// KeySetSorted is navigableKeySet() as a TreeSet.
func (m *TreeMap) KeySetSorted() *TreeSet {
	s := newTreeSet(m.window(nil, false, false, nil, false, false))
	s.keysOf = true
	return s
}

// TreeSet is java.util.TreeSet.
type TreeSet struct {
	setBase
	tm *TreeMap
	// keysOf is set for a TreeMap's navigableKeySet, which is a view of
	// the keys and cannot add.
	keysOf bool
	// enum is the element class of an EnumSet (an EnumSet is a TreeSet
	// in ordinal order).
	enum *Class
}

func newTreeSet(m *TreeMap) *TreeSet {
	s := &TreeSet{tm: m}
	s.m, s.class, s.self = m, treeSetClass, s
	return s
}

// NewTreeSet is `new TreeSet<>()`.
func NewTreeSet() *TreeSet { return newTreeSet(NewTreeMap()) }

// NewTreeSetWith is `new TreeSet<>(Comparator)`.
func NewTreeSetWith(c Comparator) *TreeSet { return newTreeSet(NewTreeMapWith(c)) }

// NewTreeSetOf is `new TreeSet<>(Collection)`.
func NewTreeSetOf(c Collection) *TreeSet {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	s := NewTreeSet()
	if ts, ok := c.(*TreeSet); ok {
		s.tm.cmp = ts.tm.cmp
	}
	s.AddAll(c)
	return s
}

// As_TreeSet is the instanceof TreeSet test.
func (s *TreeSet) As_TreeSet() *TreeSet { return s }

func (s *TreeSet) First() any           { return s.tm.FirstKey() }
func (s *TreeSet) Last() any            { return s.tm.LastKey() }
func (s *TreeSet) Floor(e any) any      { return s.tm.FloorKey(e) }
func (s *TreeSet) Ceiling(e any) any    { return s.tm.CeilingKey(e) }
func (s *TreeSet) Lower(e any) any      { return s.tm.LowerKey(e) }
func (s *TreeSet) Higher(e any) any     { return s.tm.HigherKey(e) }
func (s *TreeSet) HeadSet(to any) Set   { return s.derived(s.tm.HeadMap(to)) }
func (s *TreeSet) TailSet(from any) Set { return s.derived(s.tm.TailMapInclusive(from, true)) }
func (s *TreeSet) SubSet(from, to any) Set {
	return s.derived(s.tm.SubMap(from, to))
}

// derived is a sub-set view over a window of this set's map; a view of
// a key set stays one.
func (s *TreeSet) derived(m *TreeMap) *TreeSet {
	d := newTreeSet(m)
	d.keysOf = s.keysOf
	return d
}

// Add is TreeSet.add; a TreeMap's key set cannot.
func (s *TreeSet) Add(e any) bool {
	if s.keysOf {
		panic(unsupported())
	}
	return s.setBase.Add(e)
}

// AddAll is TreeSet.addAll.
func (s *TreeSet) AddAll(c Collection) bool {
	if s.keysOf {
		panic(unsupported())
	}
	return s.setBase.AddAll(c)
}

// DescendingSet is TreeSet.descendingSet: a view in the opposite order.
func (s *TreeSet) DescendingSet() Set { return s.derived(s.tm.DescendingMap()) }

func (s *TreeSet) DescendingIterator() Iterator {
	s.tm.refresh()
	return &treeIterator{m: s.tm, i: len(s.tm.entries) - 1, expected: s.tm.mod(), pick: treeKey, desc: true}
}
func (s *TreeSet) PollFirst() any {
	if e := s.tm.PollFirstEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
func (s *TreeSet) PollLast() any {
	if e := s.tm.PollLastEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
