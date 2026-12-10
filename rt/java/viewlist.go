// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	subListViewClass  = jdkClass("java.util.AbstractList$RandomAccessSubList", KindClass)
	reverseListClass  = jdkClass("java.util.ReverseOrderListView$Rand", KindClass)
	arraysIteratorCls = jdkClass("java.util.Arrays$ArrayItr", KindClass)
)

// viewList is a List whose elements live elsewhere: the array under
// Arrays.asList, the window of a sub-list of such a list, the reversed
// order of another list. Reads and element writes go straight to the
// storage, so a change made there or here shows on both sides. When
// addAt and removeAt are nil the list is of fixed size and every
// structural change throws what the JDK's AbstractList throws.
type viewList struct {
	size     func() int
	get      func(i int) any
	set      func(i int, e any)
	addAt    func(i int, e any)
	removeAt func(i int) any
	// outOfRange is the exception for a bad element index.
	outOfRange func(i int) Throwable
	class      *Class
	// arrayCopy marks Arrays.asList itself: its toArray(T[]) copies with
	// System.arraycopy.
	arrayCopy bool
}

func (v *viewList) Class_() *Class { return v.class }
func (v *viewList) fixed() bool    { return v.addAt == nil }

func (v *viewList) check(i int32) int {
	if i < 0 || int(i) >= v.size() {
		panic(v.outOfRange(int(i)))
	}
	return int(i)
}

func (v *viewList) Size() int32   { return int32(v.size()) }
func (v *viewList) IsEmpty() bool { return v.size() == 0 }
func (v *viewList) Get(i int32) any {
	return v.get(v.check(i))
}

func (v *viewList) Set(i int32, e any) any {
	k := v.check(i)
	old := v.get(k)
	v.set(k, e)
	return old
}

func (v *viewList) IndexOf(o any) int32 {
	for i, n := 0, v.size(); i < n; i++ {
		if ObjectsEquals(o, v.get(i)) {
			return int32(i)
		}
	}
	return -1
}

func (v *viewList) LastIndexOf(o any) int32 {
	for i := v.size() - 1; i >= 0; i-- {
		if ObjectsEquals(o, v.get(i)) {
			return int32(i)
		}
	}
	return -1
}

func (v *viewList) Contains(o any) bool { return v.IndexOf(o) >= 0 }

func (v *viewList) Add(e any) bool {
	v.AddAt(int32(v.size()), e)
	return true
}

func (v *viewList) AddAt(i int32, e any) {
	if v.fixed() {
		panic(unsupported())
	}
	if i < 0 || int(i) > v.size() {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + IntToString(int32(v.size()))))
	}
	v.addAt(int(i), e)
}

func (v *viewList) AddAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	modified := false
	for _, e := range c.ToArray() {
		if v.Add(e) {
			modified = true
		}
	}
	return modified
}

func (v *viewList) AddAllAt(i int32, c Collection) bool {
	if i < 0 || int(i) > v.size() {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + IntToString(int32(v.size()))))
	}
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	modified := false
	for _, e := range c.ToArray() {
		v.AddAt(i, e)
		i++
		modified = true
	}
	return modified
}

func (v *viewList) RemoveAt(i int32) any {
	if v.fixed() {
		panic(unsupported())
	}
	return v.removeAt(v.check(i))
}

// removeMatching is the iterator-based removal of AbstractCollection:
// each match is removed through the iterator, which a fixed-size list
// cannot do.
func (v *viewList) removeMatching(match func(any) bool) bool {
	removed := false
	for i := 0; i < v.size(); {
		if match(v.get(i)) {
			if v.fixed() {
				panic(NewUnsupportedOperationException("remove"))
			}
			v.removeAt(i)
			removed = true
			continue
		}
		i++
	}
	return removed
}

func (v *viewList) Remove(o any) bool {
	for i := 0; i < v.size(); i++ {
		if ObjectsEquals(o, v.get(i)) {
			if v.fixed() {
				panic(NewUnsupportedOperationException("remove"))
			}
			v.removeAt(i)
			return true
		}
	}
	return false
}

func (v *viewList) Clear() {
	if v.size() > 0 && v.fixed() {
		panic(unsupported())
	}
	for v.size() > 0 {
		v.removeAt(v.size() - 1)
	}
}

func (v *viewList) ContainsAll(c Collection) bool { return containsAll(v, c) }

func (v *viewList) RemoveAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return v.removeMatching(func(e any) bool { return c.Contains(e) })
}

func (v *viewList) RetainAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return v.removeMatching(func(e any) bool { return !c.Contains(e) })
}

func (v *viewList) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	return v.removeMatching(func(e any) bool { return p(e) })
}

func (v *viewList) ToArray() []any {
	out := make([]any, v.size())
	for i := range out {
		out[i] = v.get(i)
	}
	return out
}

func (v *viewList) Stream() *Stream { return streamOfIterable(v) }

func (v *viewList) ForEach(f Consumer) {
	needFn(f == nil)
	for i := 0; i < v.size(); i++ {
		f(v.get(i))
	}
}

func (v *viewList) Equals(o any) bool { return listEquals(v, o) }
func (v *viewList) HashCode() int32   { return listHashCode(v) }
func (v *viewList) ToString() string  { return collectionToString(v) }

func (v *viewList) Sort(c Comparator) {
	elems := v.ToArray()
	sortStable(elems, c)
	for i, e := range elems {
		v.set(i, e)
	}
}

func (v *viewList) ReplaceAll(op UnaryOperator) {
	needFn(op == nil)
	for i, n := 0, v.size(); i < n; i++ {
		v.set(i, op(v.get(i)))
	}
}

func (v *viewList) GetFirst() any {
	if v.size() == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return v.get(0)
}

func (v *viewList) GetLast() any {
	if v.size() == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return v.get(v.size() - 1)
}

func (v *viewList) RemoveFirst() any {
	if v.size() == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return v.RemoveAt(0)
}

func (v *viewList) RemoveLast() any {
	if v.size() == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return v.RemoveAt(int32(v.size() - 1))
}

func (v *viewList) AddFirst(e any) { v.AddAt(0, e) }
func (v *viewList) AddLast(e any)  { v.Add(e) }

// Reversed is List.reversed: a view in the opposite order.
func (v *viewList) Reversed() List { return newReverseView(v) }

// SubList is List.subList: a window on this list.
func (v *viewList) SubList(from, to int32) List {
	n := v.size()
	switch {
	case from < 0:
		panic(NewIndexOutOfBoundsException("fromIndex = " + IntToString(from)))
	case int(to) > n:
		panic(NewIndexOutOfBoundsException("toIndex = " + IntToString(to)))
	case from > to:
		panic(NewIllegalArgumentException("fromIndex(" + IntToString(from) + ") > toIndex(" + IntToString(to) + ")"))
	}
	lo, hi := int(from), int(to)
	s := &viewList{
		size:  func() int { return hi - lo },
		get:   func(i int) any { return v.get(lo + i) },
		set:   func(i int, e any) { v.set(lo+i, e) },
		class: subListViewClass,
		outOfRange: func(i int) Throwable {
			return NewIndexOutOfBoundsException("Index " + IntToString(int32(i)) + " out of bounds for length " + IntToString(int32(hi-lo)))
		},
	}
	if !v.fixed() {
		s.addAt = func(i int, e any) { v.addAt(lo+i, e); hi++ }
		s.removeAt = func(i int) any { r := v.removeAt(lo + i); hi--; return r }
	}
	return s
}

// viewIterator is the iterator of a view: index-based, and its remove
// is Iterator's default unless the list can resize.
type viewIterator struct {
	v      *viewList
	cursor int
	last   int
}

func (v *viewList) Iterator() Iterator { return &viewIterator{v: v, last: -1} }

func (it *viewIterator) HasNext() bool { return it.cursor < it.v.size() }

func (it *viewIterator) Next() any {
	if it.cursor >= it.v.size() {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.last = it.cursor
	it.cursor++
	return it.v.get(it.last)
}

func (it *viewIterator) Remove() {
	if it.v.fixed() {
		panic(NewUnsupportedOperationException("remove"))
	}
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.v.removeAt(it.last)
	it.cursor = it.last
	it.last = -1
}

func (v *viewList) ListIterator() *ListIterator {
	return &ListIterator{listIterator{l: v, last: -1, expected: v.modCnt()}}
}

func (v *viewList) modCnt() int32  { return 0 }
func (v *viewList) noResize() bool { return v.fixed() }

// newReverseView is List.reversed() of a list: the same elements in the
// opposite order, reading and writing through.
func newReverseView(p List) *viewList {
	n := func() int { return int(p.Size()) }
	return &viewList{
		size:       n,
		get:        func(i int) any { return p.Get(int32(n() - 1 - i)) },
		set:        func(i int, e any) { p.Set(int32(n()-1-i), e) },
		addAt:      func(i int, e any) { p.AddAt(int32(n()-i), e) },
		removeAt:   func(i int) any { return p.RemoveAt(int32(n() - 1 - i)) },
		class:      reverseListClass,
		outOfRange: func(i int) Throwable { return NewIndexOutOfBoundsException("Index " + IntToString(int32(i)) + " out of bounds for length " + IntToString(int32(n()))) },
	}
}

// ArraysAsListOf is Arrays.asList on an array of any reference element
// type: a fixed-size list that reads and writes the array. conv turns
// an element into an interface value; a store of a value that is not
// of the array's type is the ArrayStoreException the JVM throws.
func ArraysAsListOf[T any](a []T, conv func(T) any) List {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return &viewList{
		size:       func() int { return len(a) },
		get:        func(i int) any { return conv(*Idx(a, int32(i))) },
		set:        func(i int, e any) { *Idx(a, int32(i)) = storeElem[T](e, false) },
		outOfRange: func(i int) Throwable { return arrayIndexError(i, len(a)) },
		class:      arraysListClass,
		arrayCopy:  true,
	}
}

// ArraysAsList is Arrays.asList on an Object[].
func ArraysAsList(a []any) List {
	return ArraysAsListOf(a, func(x any) any { return x })
}

func arrayIndexError(i, n int) Throwable {
	return New1((*ArrayIndexOutOfBoundsException).InitM, "Index "+IntToString(int32(i))+" out of bounds for length "+IntToString(int32(n)))
}
