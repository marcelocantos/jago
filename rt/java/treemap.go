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
}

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
	if m.cmp == nil {
		nonNullArg(key)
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
	if len(m.entries) == 0 {
		if m.cmp == nil {
			nonNullArg(key)
		}
		return 0, false
	}
	return m.find(key)
}

func (m *TreeMap) Size() int32   { return int32(len(m.entries)) }
func (m *TreeMap) IsEmpty() bool { return len(m.entries) == 0 }

func (m *TreeMap) Get(key any) any {
	if i, ok := m.lookup(key); ok {
		return m.entries[i].value
	}
	return nil
}

func (m *TreeMap) ContainsKey(key any) bool {
	_, ok := m.lookup(key)
	return ok
}

func (m *TreeMap) ContainsValue(v any) bool {
	for _, e := range m.entries {
		if ObjectsEquals(v, e.value) {
			return true
		}
	}
	return false
}

func (m *TreeMap) GetOrDefault(key, def any) any {
	if i, ok := m.lookup(key); ok {
		return m.entries[i].value
	}
	return def
}

func (m *TreeMap) Put(key, value any) any {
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
	m.modCount++
	m.entries = append(m.entries, nil)
	copy(m.entries[i+1:], m.entries[i:])
	m.entries[i] = &MapEntryObject{key: key, value: value}
}

func (m *TreeMap) removeAt(i int) *MapEntryObject {
	e := m.entries[i]
	m.modCount++
	m.entries = append(m.entries[:i], m.entries[i+1:]...)
	return e
}

func (m *TreeMap) Remove(key any) any {
	if i, ok := m.lookup(key); ok {
		return m.removeAt(i).value
	}
	return nil
}

func (m *TreeMap) RemoveEntry(key, value any) bool {
	if i, ok := m.lookup(key); ok && ObjectsEquals(m.entries[i].value, value) {
		m.removeAt(i)
		return true
	}
	return false
}

func (m *TreeMap) PutAll(src Map) {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.Put(e.GetKey(), e.GetValue())
	}
}

func (m *TreeMap) Clear() {
	m.modCount++
	m.entries = nil
}

func (m *TreeMap) PutIfAbsent(key, value any) any {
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
	needFn(f == nil)
	i, ok := m.find(key)
	if ok && m.entries[i].value != nil {
		return m.entries[i].value
	}
	mc := m.modCount
	v := f(key)
	if mc != m.modCount {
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
	needFn(f == nil)
	i, ok := m.find(key)
	var old any
	if ok {
		old = m.entries[i].value
	}
	mc := m.modCount
	v := f(key, old)
	if mc != m.modCount {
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
	if i, ok := m.lookup(key); ok {
		old := m.entries[i].value
		m.entries[i].value = value
		return old
	}
	return nil
}

func (m *TreeMap) ForEach(f BiConsumer) {
	needFn(f == nil)
	mc := m.modCount
	for _, e := range m.entries {
		f(e.key, e.value)
		if m.modCount != mc {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) ReplaceAll(f BiFunction) {
	needFn(f == nil)
	for _, e := range m.entries {
		e.value = f(e.key, e.value)
	}
}

func (m *TreeMap) Equals(o any) bool { return mapEquals(m, o) }
func (m *TreeMap) HashCode() int32   { return mapHashCode(m) }
func (m *TreeMap) ToString() string  { return mapToString(m) }

type treeIterator struct {
	m        *TreeMap
	i        int
	last     *MapEntryObject
	expected int32
	pick     func(*MapEntryObject) any
	desc     bool
}

func (it *treeIterator) HasNext() bool {
	if it.desc {
		return it.i >= 0
	}
	return it.i < len(it.m.entries)
}

func (it *treeIterator) Next() any {
	if !it.HasNext() {
		panic(New0((*NoSuchElementException).Init0))
	}
	if it.m.modCount != it.expected {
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
	if it.m.modCount != it.expected {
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
	it.expected = it.m.modCount
}

func (m *TreeMap) iterator(pick func(*MapEntryObject) any) Iterator {
	return &treeIterator{m: m, expected: m.modCount, pick: pick}
}

func treeKey(e *MapEntryObject) any   { return e.key }
func treeValue(e *MapEntryObject) any { return e.value }
func treeEntry(e *MapEntryObject) any { return e }

func (m *TreeMap) KeySet() Set {
	return &mapView{m: m, kind: viewKeys, iter: func() Iterator { return m.iterator(treeKey) }}
}
func (m *TreeMap) Values() Collection {
	return &mapView{m: m, kind: viewValues, iter: func() Iterator { return m.iterator(treeValue) }}
}
func (m *TreeMap) EntrySet() Set {
	return &mapView{m: m, kind: viewEntries, iter: func() Iterator { return m.iterator(treeEntry) }}
}

func (m *TreeMap) need() {
	if len(m.entries) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
}

// FirstKey is TreeMap.firstKey.
func (m *TreeMap) FirstKey() any { m.need(); return m.entries[0].key }

// LastKey is TreeMap.lastKey.
func (m *TreeMap) LastKey() any { m.need(); return m.entries[len(m.entries)-1].key }

func entryOrNil(e *MapEntryObject) MapEntry {
	if e == nil {
		return nil
	}
	return &MapEntryObject{key: e.key, value: e.value, immutable: true}
}

func (m *TreeMap) at(i int) *MapEntryObject {
	if i < 0 || i >= len(m.entries) {
		return nil
	}
	return m.entries[i]
}

// FirstEntry is TreeMap.firstEntry.
func (m *TreeMap) FirstEntry() MapEntry { return entryOrNil(m.at(0)) }

// LastEntry is TreeMap.lastEntry.
func (m *TreeMap) LastEntry() MapEntry { return entryOrNil(m.at(len(m.entries) - 1)) }

// PollFirstEntry is TreeMap.pollFirstEntry.
func (m *TreeMap) PollFirstEntry() MapEntry {
	if len(m.entries) == 0 {
		return nil
	}
	return entryOrNil(m.removeAt(0))
}

// PollLastEntry is TreeMap.pollLastEntry.
func (m *TreeMap) PollLastEntry() MapEntry {
	if len(m.entries) == 0 {
		return nil
	}
	return entryOrNil(m.removeAt(len(m.entries) - 1))
}

// rel finds the entry relative to key: floor (<=), ceiling (>=),
// lower (<), higher (>).
func (m *TreeMap) rel(key any, below, inclusive bool) *MapEntryObject {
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

func (m *TreeMap) FloorKey(k any) any        { return keyOrNil(m.rel(k, true, true)) }
func (m *TreeMap) CeilingKey(k any) any      { return keyOrNil(m.rel(k, false, true)) }
func (m *TreeMap) LowerKey(k any) any        { return keyOrNil(m.rel(k, true, false)) }
func (m *TreeMap) HigherKey(k any) any       { return keyOrNil(m.rel(k, false, false)) }
func (m *TreeMap) FloorEntry(k any) MapEntry { return entryOrNil(m.rel(k, true, true)) }
func (m *TreeMap) CeilingEntry(k any) MapEntry {
	return entryOrNil(m.rel(k, false, true))
}
func (m *TreeMap) LowerEntry(k any) MapEntry  { return entryOrNil(m.rel(k, true, false)) }
func (m *TreeMap) HigherEntry(k any) MapEntry { return entryOrNil(m.rel(k, false, false)) }

func (m *TreeMap) sub(lo, hi int) *TreeMap {
	out := &TreeMap{cmp: m.cmp}
	if lo < hi {
		for _, e := range m.entries[lo:hi] {
			out.entries = append(out.entries, &MapEntryObject{key: e.key, value: e.value})
		}
	}
	return out
}

func (m *TreeMap) bound(key any, inclusive bool) int {
	i, ok := m.lookup(key)
	if ok && inclusive {
		return i + 1
	}
	return i
}

// HeadMap is TreeMap.headMap(toKey): a snapshot, where the JDK returns
// a view.
func (m *TreeMap) HeadMap(to any) *TreeMap { return m.sub(0, m.bound(to, false)) }

// HeadMapInclusive is TreeMap.headMap(toKey, inclusive).
func (m *TreeMap) HeadMapInclusive(to any, inclusive bool) *TreeMap {
	return m.sub(0, m.bound(to, inclusive))
}

// TailMap is TreeMap.tailMap(fromKey).
func (m *TreeMap) TailMap(from any) *TreeMap { return m.sub(m.bound(from, false), len(m.entries)) }

// TailMapInclusive is TreeMap.tailMap(fromKey, inclusive).
func (m *TreeMap) TailMapInclusive(from any, inclusive bool) *TreeMap {
	return m.sub(m.bound(from, !inclusive), len(m.entries))
}

// SubMap is TreeMap.subMap(from, to).
func (m *TreeMap) SubMap(from, to any) *TreeMap {
	if m.compare(from, to) > 0 {
		panic(NewIllegalArgumentException("fromKey > toKey"))
	}
	return m.sub(m.bound(from, false), m.bound(to, false))
}

// DescendingMap is TreeMap.descendingMap: a snapshot in reverse order.
func (m *TreeMap) DescendingMap() *TreeMap {
	out := &TreeMap{cmp: ComparatorReversed(m.comparator())}
	for i := len(m.entries) - 1; i >= 0; i-- {
		e := m.entries[i]
		out.entries = append(out.entries, &MapEntryObject{key: e.key, value: e.value})
	}
	return out
}

func (m *TreeMap) comparator() Comparator {
	if m.cmp != nil {
		return m.cmp
	}
	return ComparatorNaturalOrder()
}

// DescendingKeySet is TreeMap.descendingKeySet.
func (m *TreeMap) DescendingKeySet() Set { return m.DescendingMap().KeySet() }

// NavigableKeySet is TreeMap.navigableKeySet.
func (m *TreeMap) NavigableKeySet() Set { return m.KeySet() }

// TreeSet is java.util.TreeSet.
type TreeSet struct {
	setBase
	tm *TreeMap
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
func (s *TreeSet) HeadSet(to any) Set   { return newTreeSet(s.tm.HeadMap(to)) }
func (s *TreeSet) TailSet(from any) Set { return newTreeSet(s.tm.TailMapInclusive(from, true)) }
func (s *TreeSet) SubSet(from, to any) Set {
	return newTreeSet(s.tm.sub(s.tm.bound(from, false), s.tm.bound(to, false)))
}
func (s *TreeSet) DescendingSet() Set { return newTreeSet(s.tm.DescendingMap()) }
func (s *TreeSet) DescendingIterator() Iterator {
	return &treeIterator{m: s.tm, i: len(s.tm.entries) - 1, expected: s.tm.modCount, pick: treeKey, desc: true}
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
