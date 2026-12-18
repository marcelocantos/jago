// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// TreeSet is java.util.TreeSet: a NavigableSet backed by a NavigableMap
// whose values are all the same marker. Written from the Javadoc of
// TreeSet and NavigableSet (see treemap.go).
type TreeSet struct{ m NavigableMap }

// NewTreeSet is new TreeSet().
func NewTreeSet() *TreeSet { return &TreeSet{NewTreeMap()} }

// NewTreeSetWith is new TreeSet(Comparator).
func NewTreeSetWith(c Comparator) *TreeSet { return &TreeSet{NewTreeMapWith(c)} }

// NewTreeSetOf is new TreeSet(Collection).
func NewTreeSetOf(c Collection) *TreeSet {
	s := NewTreeSet()
	s.AddAll(c)
	return s
}

func (s *TreeSet) As_TreeSet() *TreeSet { return s }

func (s *TreeSet) Class_() *Class     { return treeSetClass }
func (s *TreeSet) Iterator() Iterator { return s.m.NavigableKeySet().Iterator() }
func (s *TreeSet) DescendingIterator() Iterator {
	return s.m.DescendingKeySet().Iterator()
}
func (s *TreeSet) DescendingSet() NavigableSet { return &TreeSet{s.m.DescendingMap()} }
func (s *TreeSet) Size() int32                 { return s.m.Size() }
func (s *TreeSet) IsEmpty() bool               { return s.m.IsEmpty() }
func (s *TreeSet) Contains(o any) bool         { return s.m.ContainsKey(o) }
func (s *TreeSet) Add(e any) bool              { return s.m.Put(e, present) == nil }
func (s *TreeSet) Remove(o any) bool           { return Same(s.m.Remove(o), present) }
func (s *TreeSet) Clear()                      { s.m.Clear() }

// AddAll: a sorted set with the same comparator, added to an empty set,
// is built from in one pass.
func (s *TreeSet) AddAll(c Collection) bool {
	if s.m.Size() == 0 && c.Size() > 0 {
		ss, sorted := c.(NavigableSet)
		if tm, ok := s.m.(*TreeMap); ok && sorted && sameComparator(tm.cmp, ss.Comparator()) {
			tm.modCount++
			tm.buildFrom(ss.Size(), ss.Iterator(), true)
			return true
		}
	}
	return abstractAddAll(s, c)
}

func (s *TreeSet) SubSetInclusive(from any, fi bool, to any, ti bool) NavigableSet {
	return &TreeSet{s.m.SubMapInclusive(from, fi, to, ti)}
}
func (s *TreeSet) HeadSetInclusive(to any, inc bool) NavigableSet {
	return &TreeSet{s.m.HeadMapInclusive(to, inc)}
}
func (s *TreeSet) TailSetInclusive(from any, inc bool) NavigableSet {
	return &TreeSet{s.m.TailMapInclusive(from, inc)}
}
func (s *TreeSet) SubSet(from, to any) NavigableSet { return s.SubSetInclusive(from, true, to, false) }
func (s *TreeSet) HeadSet(to any) NavigableSet      { return s.HeadSetInclusive(to, false) }
func (s *TreeSet) TailSet(from any) NavigableSet    { return s.TailSetInclusive(from, true) }
func (s *TreeSet) Comparator() Comparator           { return s.m.Comparator() }
func (s *TreeSet) First() any                       { return s.m.FirstKey() }
func (s *TreeSet) Last() any                        { return s.m.LastKey() }
func (s *TreeSet) Lower(e any) any                  { return s.m.LowerKey(e) }
func (s *TreeSet) Floor(e any) any                  { return s.m.FloorKey(e) }
func (s *TreeSet) Ceiling(e any) any                { return s.m.CeilingKey(e) }
func (s *TreeSet) Higher(e any) any                 { return s.m.HigherKey(e) }

func (s *TreeSet) PollFirst() any {
	if e := s.m.PollFirstEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}

func (s *TreeSet) PollLast() any {
	if e := s.m.PollLastEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}

func (s *TreeSet) GetFirst() any                 { return s.First() }
func (s *TreeSet) GetLast() any                  { return s.Last() }
func (s *TreeSet) RemoveFirst() any              { return sortedSetRemoveFirst(s) }
func (s *TreeSet) RemoveLast() any               { return sortedSetRemoveLast(s) }
func (s *TreeSet) AddFirst(any)                  { panic(unsupported()) }
func (s *TreeSet) AddLast(any)                   { panic(unsupported()) }
func (s *TreeSet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *TreeSet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *TreeSet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *TreeSet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *TreeSet) ToArray() []any                { return abstractToArray(s) }
func (s *TreeSet) Stream() *Stream               { return streamOfIterable(s) }
func (s *TreeSet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *TreeSet) Equals(o any) bool             { return abstractSetEquals(s, o) }
func (s *TreeSet) HashCode() int32               { return setHashCode(s) }
func (s *TreeSet) ToString() string              { return collectionToString(s) }
