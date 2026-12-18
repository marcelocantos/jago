// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The views of a TreeMap: its key set (a NavigableSet over any
// NavigableMap, so also over a sub-map), its values and its entries. Written
// from the Javadoc of Map.keySet, values and entrySet, NavigableSet and
// Iterator, and the JVM's behaviour (see treemap.go).

// keyIterable is what a key set needs of the map under it beyond
// NavigableMap: iterators over its keys in its own order and the other way.
type keyIterable interface {
	keyIterator() Iterator
	descendingKeyIterator() Iterator
}

func (m *TreeMap) keyIterator() Iterator {
	return m.iterate(m.firstNode(), fenceNone, false, pickTmKey, tmKeyIterClass)
}

func (m *TreeMap) descendingKeyIterator() Iterator {
	return m.iterate(m.lastNode(), fenceNone, true, pickTmKey, tmDescKeyIter)
}

func (m *TreeMap) KeySet() Set { return m.NavigableKeySet() }

func (m *TreeMap) NavigableKeySet() NavigableSet {
	if m.keys == nil {
		m.keys = &tmKeySet{m}
	}
	return m.keys
}

func (m *TreeMap) DescendingKeySet() NavigableSet { return m.DescendingMap().NavigableKeySet() }

func (m *TreeMap) Values() Collection {
	if m.vals == nil {
		m.vals = &tmValues{m}
	}
	return m.vals
}

func (m *TreeMap) EntrySet() Set {
	if m.entries == nil {
		m.entries = &tmEntrySet{m}
	}
	return m.entries
}

// ---- keys ----------------------------------------------------------------------

// tmKeySet is the key set of a map: a TreeMap, or a sub-map of one.
type tmKeySet struct{ m NavigableMap }

func (s *tmKeySet) Class_() *Class { return tmKeySetClass }

func (s *tmKeySet) Iterator() Iterator           { return s.m.(keyIterable).keyIterator() }
func (s *tmKeySet) DescendingIterator() Iterator { return s.m.(keyIterable).descendingKeyIterator() }

func (s *tmKeySet) Size() int32            { return s.m.Size() }
func (s *tmKeySet) IsEmpty() bool          { return s.m.IsEmpty() }
func (s *tmKeySet) Contains(o any) bool    { return s.m.ContainsKey(o) }
func (s *tmKeySet) Clear()                 { s.m.Clear() }
func (s *tmKeySet) Lower(e any) any        { return s.m.LowerKey(e) }
func (s *tmKeySet) Floor(e any) any        { return s.m.FloorKey(e) }
func (s *tmKeySet) Ceiling(e any) any      { return s.m.CeilingKey(e) }
func (s *tmKeySet) Higher(e any) any       { return s.m.HigherKey(e) }
func (s *tmKeySet) First() any             { return s.m.FirstKey() }
func (s *tmKeySet) Last() any              { return s.m.LastKey() }
func (s *tmKeySet) Comparator() Comparator { return s.m.Comparator() }

func (s *tmKeySet) PollFirst() any {
	if e := s.m.PollFirstEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}

func (s *tmKeySet) PollLast() any {
	if e := s.m.PollLastEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}

func (s *tmKeySet) Remove(o any) bool {
	n := s.m.Size()
	s.m.Remove(o)
	return s.m.Size() != n
}

func (s *tmKeySet) SubSetInclusive(from any, fi bool, to any, ti bool) NavigableSet {
	return &tmKeySet{s.m.SubMapInclusive(from, fi, to, ti)}
}
func (s *tmKeySet) HeadSetInclusive(to any, inc bool) NavigableSet {
	return &tmKeySet{s.m.HeadMapInclusive(to, inc)}
}
func (s *tmKeySet) TailSetInclusive(from any, inc bool) NavigableSet {
	return &tmKeySet{s.m.TailMapInclusive(from, inc)}
}
func (s *tmKeySet) SubSet(from, to any) NavigableSet { return s.SubSetInclusive(from, true, to, false) }
func (s *tmKeySet) HeadSet(to any) NavigableSet      { return s.HeadSetInclusive(to, false) }
func (s *tmKeySet) TailSet(from any) NavigableSet    { return s.TailSetInclusive(from, true) }
func (s *tmKeySet) DescendingSet() NavigableSet      { return &tmKeySet{s.m.DescendingMap()} }

func (s *tmKeySet) Add(any) bool                  { panic(unsupported()) }
func (s *tmKeySet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *tmKeySet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *tmKeySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *tmKeySet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *tmKeySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *tmKeySet) ToArray() []any                { return abstractToArray(s) }
func (s *tmKeySet) Stream() *Stream               { return streamOfIterable(s) }
func (s *tmKeySet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *tmKeySet) Equals(o any) bool             { return abstractSetEquals(s, o) }
func (s *tmKeySet) HashCode() int32               { return setHashCode(s) }
func (s *tmKeySet) ToString() string              { return collectionToString(s) }
func (s *tmKeySet) GetFirst() any                 { return s.First() }
func (s *tmKeySet) GetLast() any                  { return s.Last() }
func (s *tmKeySet) RemoveFirst() any              { return sortedSetRemoveFirst(s) }
func (s *tmKeySet) RemoveLast() any               { return sortedSetRemoveLast(s) }
func (s *tmKeySet) AddFirst(any)                  { panic(unsupported()) }
func (s *tmKeySet) AddLast(any)                   { panic(unsupported()) }

// sortedSetRemoveFirst is SequencedCollection.removeFirst of a navigable
// set: NoSuchElementException when it is empty, else pollFirst.
func sortedSetRemoveFirst(s NavigableSet) any {
	if s.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return s.PollFirst()
}

func sortedSetRemoveLast(s NavigableSet) any {
	if s.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return s.PollLast()
}

// ---- values --------------------------------------------------------------------

// tmValues is the value collection of a TreeMap itself (a sub-map's is an
// absMapValues).
type tmValues struct{ m *TreeMap }

func (v *tmValues) Class_() *Class { return tmValuesClass }

func (v *tmValues) Iterator() Iterator {
	return v.m.iterate(v.m.firstNode(), fenceNone, false, pickTmValue, tmValueIterClass)
}

func (v *tmValues) Size() int32         { return v.m.size }
func (v *tmValues) IsEmpty() bool       { return v.m.size == 0 }
func (v *tmValues) Contains(o any) bool { return v.m.ContainsValue(o) }

func (v *tmValues) Remove(o any) bool {
	for e := v.m.firstNode(); e != nil; e = successor(e) {
		if ObjectsEquals(e.value, o) {
			v.m.deleteNode(e)
			return true
		}
	}
	return false
}

func (v *tmValues) Clear()                        { v.m.Clear() }
func (v *tmValues) Add(any) bool                  { panic(unsupported()) }
func (v *tmValues) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *tmValues) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *tmValues) RemoveAll(c Collection) bool   { return abstractRemoveAll(v, c) }
func (v *tmValues) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *tmValues) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *tmValues) ToArray() []any                { return abstractToArray(v) }
func (v *tmValues) Stream() *Stream               { return streamOfIterable(v) }
func (v *tmValues) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *tmValues) Equals(o any) bool             { return Same(o, any(v)) }
func (v *tmValues) HashCode() int32               { return IdentityHashCode(v) }
func (v *tmValues) ToString() string              { return collectionToString(v) }

// absMapValues is the values() of a map that keeps no collection of its
// own: the values of its entry set.
type absMapValues struct{ m Map }

func (v *absMapValues) Class_() *Class { return absMapValuesClass }

func (v *absMapValues) Iterator() Iterator {
	return &mappedIter{cls: jdkClass("java.util.AbstractMap$2$1", KindClass), it: v.m.EntrySet().Iterator(), f: func(x any) any { return x.(MapEntry).GetValue() }}
}

func (v *absMapValues) Size() int32                   { return v.m.Size() }
func (v *absMapValues) IsEmpty() bool                 { return v.m.IsEmpty() }
func (v *absMapValues) Contains(o any) bool           { return v.m.ContainsValue(o) }
func (v *absMapValues) Clear()                        { v.m.Clear() }
func (v *absMapValues) Remove(o any) bool             { return abstractRemove(v, o) }
func (v *absMapValues) Add(any) bool                  { panic(unsupported()) }
func (v *absMapValues) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *absMapValues) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *absMapValues) RemoveAll(c Collection) bool   { return abstractRemoveAll(v, c) }
func (v *absMapValues) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *absMapValues) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *absMapValues) ToArray() []any                { return abstractToArray(v) }
func (v *absMapValues) Stream() *Stream               { return streamOfIterable(v) }
func (v *absMapValues) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *absMapValues) Equals(o any) bool             { return Same(o, any(v)) }
func (v *absMapValues) HashCode() int32               { return IdentityHashCode(v) }
func (v *absMapValues) ToString() string              { return collectionToString(v) }

// ---- entries ---------------------------------------------------------------------

// tmEntrySet is the entry set of a TreeMap itself. Its iterator yields the
// tree's own nodes.
type tmEntrySet struct{ m *TreeMap }

func (s *tmEntrySet) Class_() *Class { return tmEntrySetClass }

func (s *tmEntrySet) Iterator() Iterator {
	return s.m.iterate(s.m.firstNode(), fenceNone, false, pickTmEntry, tmEntryIterClass)
}

func (s *tmEntrySet) Size() int32   { return s.m.size }
func (s *tmEntrySet) IsEmpty() bool { return s.m.size == 0 }

func (s *tmEntrySet) Contains(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	v := e.GetValue()
	p := s.m.getEntry(e.GetKey())
	return p != nil && ObjectsEquals(p.value, v)
}

func (s *tmEntrySet) Remove(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	v := e.GetValue()
	p := s.m.getEntry(e.GetKey())
	if p != nil && ObjectsEquals(p.value, v) {
		s.m.deleteNode(p)
		return true
	}
	return false
}

func (s *tmEntrySet) Clear()                        { s.m.Clear() }
func (s *tmEntrySet) Add(any) bool                  { panic(unsupported()) }
func (s *tmEntrySet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *tmEntrySet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *tmEntrySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *tmEntrySet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *tmEntrySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *tmEntrySet) ToArray() []any                { return abstractToArray(s) }
func (s *tmEntrySet) Stream() *Stream               { return streamOfIterable(s) }
func (s *tmEntrySet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *tmEntrySet) Equals(o any) bool             { return abstractSetEquals(s, o) }
func (s *tmEntrySet) HashCode() int32               { return setHashCode(s) }
func (s *tmEntrySet) ToString() string              { return collectionToString(s) }
