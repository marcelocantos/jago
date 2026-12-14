// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The list classes follow the JDK's own structure, because what a
// program can observe (which exception, with which message, whether an
// iterator fails fast, what a view writes through) is decided by which
// class implements which method: AbstractCollection and AbstractList
// here are the behaviour every list class inherits, written over the
// methods the concrete class overrides, and each concrete class
// overrides what its JDK class overrides. The generator
// internal/translate/testdata/gen/lists holds them to the JVM.

// ListIterator is java.util.ListIterator.
type ListIterator interface {
	Iterator
	Remove()
	HasPrevious() bool
	Previous() any
	NextIndex() int32
	PreviousIndex() int32
	Set(e any)
	Add(e any)
}

// randomAccess marks the lists that implement java.util.RandomAccess.
type randomAccess interface{ randomAccess() }

// eq is the test the JDK's collections write as
// (o == null ? e == null : o.equals(e)).
func eq(o, e any) bool {
	if o == nil {
		return e == nil
	}
	return Equals(o, e)
}

func requireNonNull(x bool) {
	if x {
		panic(NewNullPointerException(NullString))
	}
}

// nullCollection is the NullPointerException of a JDK method that calls
// method on a Collection parameter named param that is null.
func nullCollection(method, param string) Throwable {
	return NewNullPointerException(`Cannot invoke "java.util.Collection.` + method + `()" because "` + param + `" is null`)
}

func outOfBoundsMsg(index, size int32) string {
	return "Index: " + IntToString(index) + ", Size: " + IntToString(size)
}

// checkIndex is Objects.checkIndex.
func checkIndex(index, length int32) {
	if index < 0 || index >= length {
		panic(NewIndexOutOfBoundsException("Index " + IntToString(index) + " out of bounds for length " + IntToString(length)))
	}
}

// subListRangeCheck is AbstractList.subListRangeCheck.
func subListRangeCheck(from, to, size int32) {
	switch {
	case from < 0:
		panic(NewIndexOutOfBoundsException("fromIndex = " + IntToString(from)))
	case to > size:
		panic(NewIndexOutOfBoundsException("toIndex = " + IntToString(to)))
	case from > to:
		panic(NewIllegalArgumentException("fromIndex(" + IntToString(from) + ") > toIndex(" + IntToString(to) + ")"))
	}
}

// listCore is what a List implementation adds to the List interface:
// the list iterator at a position and the protected removeRange.
type listCore interface {
	List
	ListIteratorAt(index int32) ListIterator
	removeRange(from, to int32)
}

// absList is AbstractCollection and AbstractList, with the default
// methods of Collection, Iterable and List: every method calls the
// others through self, so that a subclass's override is the one that
// runs, as in Java.
type absList struct {
	self     listCore
	modCount int32
}

// AbstractCollection.

func (a *absList) IsEmpty() bool { return a.self.Size() == 0 }

func (a *absList) Contains(o any) bool {
	for it := a.self.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			return true
		}
	}
	return false
}

func (a *absList) ToArray() []any { return abstractToArray(a.self) }

// abstractToArray is AbstractCollection.toArray: an array of size(),
// filled from the iterator, shortened or grown if the iterator gave
// fewer or more.
func abstractToArray(c Collection) []any {
	r := make([]any, c.Size())
	it := c.Iterator()
	for i := range r {
		if !it.HasNext() {
			return r[:i]
		}
		r[i] = it.Next()
	}
	for it.HasNext() {
		r = append(r, it.Next())
	}
	return r
}

func (a *absList) Remove(o any) bool {
	for it := a.self.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

func (a *absList) ContainsAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("iterator", "c"))
	}
	for it := c.Iterator(); it.HasNext(); {
		if !a.self.Contains(it.Next()) {
			return false
		}
	}
	return true
}

// AddAll is AbstractCollection.addAll.
func (a *absList) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("iterator", "c"))
	}
	modified := false
	for it := c.Iterator(); it.HasNext(); {
		if a.self.Add(it.Next()) {
			modified = true
		}
	}
	return modified
}

func (a *absList) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	return removeByIterator(a.self, func(e any) bool { return c.Contains(e) })
}

func (a *absList) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	return removeByIterator(a.self, func(e any) bool { return !c.Contains(e) })
}

// removeByIterator is the loop of AbstractCollection.removeAll and
// retainAll and of Collection.removeIf.
func removeByIterator(c Collection, match func(any) bool) bool {
	modified := false
	for it := c.Iterator(); it.HasNext(); {
		if match(it.Next()) {
			IteratorRemove(it)
			modified = true
		}
	}
	return modified
}

// RemoveIf is Collection.removeIf.
func (a *absList) RemoveIf(p Predicate) bool {
	requireNonNull(p == nil)
	return removeByIterator(a.self, func(e any) bool { return p(e) })
}

// ForEach is Iterable.forEach.
func (a *absList) ForEach(f Consumer) {
	requireNonNull(f == nil)
	for it := a.self.Iterator(); it.HasNext(); {
		f(it.Next())
	}
}

func (a *absList) ToString() string   { return collectionToString(a.self) }
func (a *absList) Stream() *Stream    { return streamOfIterable(a.self) }
func (a *absList) Class_() *Class     { return abstractListClass }
func (a *absList) modCnt() int32      { return a.modCount }
func (a *absList) Reversed() List     { return reverseOrderListOf(a.self, true) }
func (a *absList) GetFirst() any      { return listGetFirst(a.self) }
func (a *absList) GetLast() any       { return listGetLast(a.self) }
func (a *absList) RemoveFirst() any   { return listRemoveFirst(a.self) }
func (a *absList) RemoveLast() any    { return listRemoveLast(a.self) }
func (a *absList) AddFirst(e any)     { a.self.AddAt(0, e) }
func (a *absList) AddLast(e any)      { a.self.Add(e) }
func (a *absList) Clear()             { a.self.removeRange(0, a.self.Size()) }
func (a *absList) Add(e any) bool     { a.self.AddAt(a.self.Size(), e); return true }
func (a *absList) AddAt(int32, any)   { panic(unsupported()) }
func (a *absList) Set(int32, any) any { panic(unsupported()) }
func (a *absList) RemoveAt(int32) any { panic(unsupported()) }

// The List defaults of SequencedCollection.

func listGetFirst(l List) any {
	if l.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.Get(0)
}

func listGetLast(l List) any {
	if l.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.Get(l.Size() - 1)
}

func listRemoveFirst(l List) any {
	if l.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(0)
}

func listRemoveLast(l List) any {
	if l.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(l.Size() - 1)
}

// AbstractList.

func (a *absList) IndexOf(o any) int32 {
	it := a.self.ListIterator()
	for it.HasNext() {
		if eq(o, it.Next()) {
			return it.PreviousIndex()
		}
	}
	return -1
}

func (a *absList) LastIndexOf(o any) int32 {
	it := a.self.ListIteratorAt(a.self.Size())
	for it.HasPrevious() {
		if eq(o, it.Previous()) {
			return it.NextIndex()
		}
	}
	return -1
}

func (a *absList) AddAllAt(index int32, c Collection) bool {
	a.rangeCheckForAdd(index)
	if c == nil {
		panic(nullCollection("iterator", "c"))
	}
	modified := false
	for it := c.Iterator(); it.HasNext(); {
		a.self.AddAt(index, it.Next())
		index++
		modified = true
	}
	return modified
}

func (a *absList) rangeCheckForAdd(index int32) {
	if index < 0 || index > a.self.Size() {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(index, a.self.Size())))
	}
}

func (a *absList) Iterator() Iterator         { return &absItr{l: a, last: -1, expected: a.modCount} }
func (a *absList) ListIterator() ListIterator { return a.self.ListIteratorAt(0) }

func (a *absList) ListIteratorAt(index int32) ListIterator {
	a.rangeCheckForAdd(index)
	return &absListItr{absItr{l: a, cursor: index, last: -1, expected: a.modCount}}
}

func (a *absList) SubList(from, to int32) List {
	subListRangeCheck(from, to, a.self.Size())
	_, ra := a.self.(randomAccess)
	return newAbsSubList(a.self, nil, from, to, ra)
}

func (a *absList) Equals(o any) bool { return abstractListEquals(a.self, o) }

// abstractListEquals is AbstractList.equals.
func abstractListEquals(l List, o any) bool {
	if Same(o, any(l)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	e1, e2 := l.ListIterator(), other.ListIterator()
	for e1.HasNext() && e2.HasNext() {
		if !eq(e1.Next(), e2.Next()) {
			return false
		}
	}
	return !(e1.HasNext() || e2.HasNext())
}

func (a *absList) HashCode() int32 { return listHashCode(a.self) }

func (a *absList) removeRange(from, to int32) {
	it := a.self.ListIteratorAt(from)
	for i, n := int32(0), to-from; i < n; i++ {
		it.Next()
		it.Remove()
	}
}

// ReplaceAll is List.replaceAll.
func (a *absList) ReplaceAll(op UnaryOperator) {
	requireNonNull(op == nil)
	li := a.self.ListIterator()
	for li.HasNext() {
		li.Set(op(li.Next()))
	}
}

// Sort is List.sort: the elements are copied out, sorted and written
// back through a list iterator.
func (a *absList) Sort(c Comparator) { listDefaultSort(a.self, c) }

func listDefaultSort(l List, c Comparator) {
	arr := l.ToArray()
	sortObjects(arr, 0, len(arr), c)
	li := l.ListIterator()
	for _, e := range arr {
		li.Next()
		li.Set(e)
	}
}

// absItr is AbstractList.Itr.
type absItr struct {
	l        *absList
	cursor   int32
	last     int32
	expected int32
}

func (it *absItr) HasNext() bool { return it.cursor != it.l.self.Size() }

func (it *absItr) check() {
	if it.l.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

// indexed calls get and turns an IndexOutOfBoundsException into the
// NoSuchElementException (with it as the cause) that Itr.next throws,
// after checking for a comodification.
func (it *absItr) indexed(i int32) (r any) {
	defer func() {
		if p := recover(); p != nil {
			if ioobe, ok := p.(Throwable); ok && isIndexOutOfBounds(ioobe) {
				it.check()
				panic(New1((*NoSuchElementException).InitC, ioobe))
			}
			panic(p)
		}
	}()
	return it.l.self.Get(i)
}

func isIndexOutOfBounds(t Throwable) bool {
	switch t.(type) {
	case *IndexOutOfBoundsException, *ArrayIndexOutOfBoundsException, *StringIndexOutOfBoundsException:
		return true
	}
	return false
}

// asCME runs f and turns an IndexOutOfBoundsException into a
// ConcurrentModificationException, as the iterators' remove, set and add
// do.
func asCME(f func()) {
	defer func() {
		if p := recover(); p != nil {
			if t, ok := p.(Throwable); ok && isIndexOutOfBounds(t) {
				panic(newConcurrentModification())
			}
			panic(p)
		}
	}()
	f()
}

func (it *absItr) Next() any {
	it.check()
	i := it.cursor
	next := it.indexed(i)
	it.last = i
	it.cursor = i + 1
	return next
}

func (it *absItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() {
		it.l.self.RemoveAt(it.last)
		if it.last < it.cursor {
			it.cursor--
		}
		it.last = -1
		it.expected = it.l.modCount
	})
}

// absListItr is AbstractList.ListItr.
type absListItr struct{ absItr }

func (it *absListItr) HasPrevious() bool    { return it.cursor != 0 }
func (it *absListItr) NextIndex() int32     { return it.cursor }
func (it *absListItr) PreviousIndex() int32 { return it.cursor - 1 }

func (it *absListItr) Previous() any {
	it.check()
	i := it.cursor - 1
	prev := it.indexed(i)
	it.last = i
	it.cursor = i
	return prev
}

func (it *absListItr) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() {
		it.l.self.Set(it.last, e)
		it.expected = it.l.modCount
	})
}

func (it *absListItr) Add(e any) {
	it.check()
	asCME(func() {
		i := it.cursor
		it.l.self.AddAt(i, e)
		it.last = -1
		it.cursor = i + 1
		it.expected = it.l.modCount
	})
}

// absSubList is AbstractList.SubList, and AbstractList.RandomAccessSubList
// when ra is set: a window on root at offset, checking root's
// modification count on every access.
type absSubList struct {
	absList
	root   listCore
	parent *absSubList
	offset int32
	size   int32
	ra     bool
}

type absRASubList struct{ absSubList }

func (*absRASubList) randomAccess() {}

func newAbsSubList(root listCore, parent *absSubList, from, to int32, ra bool) List {
	s := &absSubList{root: root, parent: parent, offset: from, size: to - from, ra: ra}
	if parent != nil {
		s.offset = parent.offset + from
	}
	s.modCount = modCountOf(root)
	if ra {
		r := &absRASubList{*s}
		r.self = r
		return r
	}
	s.self = s
	return s
}

// modCountOf is the protected modCount field of a list.
func modCountOf(l List) int32 {
	if m, ok := l.(interface{ modCnt() int32 }); ok {
		return m.modCnt()
	}
	return 0
}

func (s *absSubList) Class_() *Class {
	if s.ra {
		return randomAccessSubListClass
	}
	return abstractSubListClass
}

func (s *absSubList) check() {
	if modCountOf(s.root) != s.modCount {
		panic(newConcurrentModification())
	}
}

func (s *absSubList) Set(index int32, e any) any {
	checkIndex(index, s.size)
	s.check()
	return s.root.Set(s.offset+index, e)
}

func (s *absSubList) Get(index int32) any {
	checkIndex(index, s.size)
	s.check()
	return s.root.Get(s.offset + index)
}

func (s *absSubList) Size() int32 {
	s.check()
	return s.size
}

func (s *absSubList) rangeCheckForAdd(index int32) {
	if index < 0 || index > s.size {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(index, s.size)))
	}
}

func (s *absSubList) AddAt(index int32, e any) {
	s.rangeCheckForAdd(index)
	s.check()
	s.root.AddAt(s.offset+index, e)
	s.updateSizeAndModCount(1)
}

func (s *absSubList) RemoveAt(index int32) any {
	checkIndex(index, s.size)
	s.check()
	r := s.root.RemoveAt(s.offset + index)
	s.updateSizeAndModCount(-1)
	return r
}

func (s *absSubList) removeRange(from, to int32) {
	s.check()
	s.root.removeRange(s.offset+from, s.offset+to)
	s.updateSizeAndModCount(from - to)
}

func (s *absSubList) AddAll(c Collection) bool { return s.self.AddAllAt(s.size, c) }

func (s *absSubList) AddAllAt(index int32, c Collection) bool {
	s.rangeCheckForAdd(index)
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	n := c.Size()
	if n == 0 {
		return false
	}
	s.check()
	s.root.AddAllAt(s.offset+index, c)
	s.updateSizeAndModCount(n)
	return true
}

func (s *absSubList) Iterator() Iterator         { return s.self.ListIterator() }
func (s *absSubList) ListIterator() ListIterator { return s.self.ListIteratorAt(0) }

func (s *absSubList) ListIteratorAt(index int32) ListIterator {
	s.check()
	s.rangeCheckForAdd(index)
	return &absSubListItr{s: s, i: s.root.ListIteratorAt(s.offset + index)}
}

func (s *absSubList) SubList(from, to int32) List {
	subListRangeCheck(from, to, s.size)
	return newAbsSubList(s.root, s, from, to, s.ra)
}

func (s *absSubList) updateSizeAndModCount(change int32) {
	for l := s; l != nil; l = l.parent {
		l.size += change
		l.modCount = modCountOf(s.root)
	}
}

// absSubListItr is the anonymous ListIterator of AbstractList.SubList:
// the root's list iterator, bounded by the sub-list.
type absSubListItr struct {
	s *absSubList
	i ListIterator
}

func (it *absSubListItr) HasNext() bool { return it.NextIndex() < it.s.size }
func (it *absSubListItr) Next() any {
	if it.HasNext() {
		return it.i.Next()
	}
	panic(New0((*NoSuchElementException).Init0))
}
func (it *absSubListItr) HasPrevious() bool { return it.PreviousIndex() >= 0 }
func (it *absSubListItr) Previous() any {
	if it.HasPrevious() {
		return it.i.Previous()
	}
	panic(New0((*NoSuchElementException).Init0))
}
func (it *absSubListItr) NextIndex() int32     { return it.i.NextIndex() - it.s.offset }
func (it *absSubListItr) PreviousIndex() int32 { return it.i.PreviousIndex() - it.s.offset }
func (it *absSubListItr) Remove() {
	it.i.Remove()
	it.s.updateSizeAndModCount(-1)
}
func (it *absSubListItr) Set(e any) { it.i.Set(e) }
func (it *absSubListItr) Add(e any) {
	it.i.Add(e)
	it.s.updateSizeAndModCount(1)
}

var (
	abstractListClass        = jdkClass("java.util.AbstractList", KindClass)
	abstractSubListClass     = jdkClass("java.util.AbstractList$SubList", KindClass)
	randomAccessSubListClass = jdkClass("java.util.AbstractList$RandomAccessSubList", KindClass)
)
