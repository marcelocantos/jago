// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.ArrayList, its iterators and its sub-lists (🎯T36, D-lists).
//
// Clean-room: written from the public Javadoc of ArrayList, List,
// Collection, Iterator, ListIterator, AbstractList and the Collections
// framework overview, and from what JDK 21 does when it is run (the
// generator `lists` in internal/translate/testdata/gen, and the probes
// in scripts/listsprobe, one of which reads an ArrayList's backing array
// by reflection). Not opened: OpenJDK's
// source (lib/src.zip or any JDK .java file, local or online), GPL forks
// of it, and the bodies of the Go files this one replaces.
//
// What a program can see of an ArrayList beyond its elements, as
// measured on JDK 21:
//
//   - The backing array has a length (the capacity) that no method
//     reports but a stale sub-list and a stale iterator can see (a read
//     past the size is null, and past the capacity a
//     ConcurrentModificationException): `new ArrayList()` has none until
//     the first element needs room, and then 10 or what is needed if
//     that is more; `new ArrayList(0)` and a copy of an empty collection
//     have none, and grow by one; `new ArrayList(n)` has n; a copy of a
//     collection has its size. A list that is full grows to its
//     capacity plus the larger of what is needed and half the capacity.
//     Nothing shrinks it: clear, remove and removeIf leave it.
//   - modCount is the count of structural changes. add, addAll (even of
//     nothing), remove, clear, removeIf (only when something goes),
//     removeRange and sort count; set does not; replaceAll counts.
//     Iterators and sub-lists compare it with their own copy and throw
//     ConcurrentModificationException when it differs.
//   - hasNext() is cursor != size, so an iterator that is past the end
//     of a list that shrank says true and next() throws
//     ConcurrentModificationException, not NoSuchElementException.
//   - removeIf asks the predicate about every element before it removes
//     any (so an exception from it removes nothing), and throws if the
//     predicate changed the list; removeAll and retainAll go element by
//     element, and keep a consistent list if contains throws.

// ArrayList is java.util.ArrayList.
type ArrayList struct {
	absList
	// elems is the backing array: its length is the capacity.
	elems []any
	size  int32
	// lazy is set for a list made by `new ArrayList()`, until its first
	// growth: that makes room for ten.
	lazy bool
}

var (
	arrayListClass        = jdkClass("java.util.ArrayList", KindClass)
	arrayListItrClass     = jdkClass("java.util.ArrayList$Itr", KindClass)
	arrayListListItrClass = jdkClass("java.util.ArrayList$ListItr", KindClass)
	arraySubListClass     = jdkClass("java.util.ArrayList$SubList", KindClass)
)

const (
	arrayListInitialRoom = 10
	arrayListMaxLength   = 1<<31 - 1 - 8
)

func (l *ArrayList) init() *ArrayList {
	l.self = l
	return l
}

// NewArrayList is `new ArrayList()`.
func NewArrayList() List { return (&ArrayList{lazy: true}).init() }

// NewArrayListCap is `new ArrayList(capacity)`.
func NewArrayListCap(n int32) List {
	if n < 0 {
		panic(NewIllegalArgumentException("Illegal Capacity: " + IntToString(n)))
	}
	l := (&ArrayList{}).init()
	if n > 0 {
		l.elems = make([]any, n)
	}
	return l
}

// NewArrayListOf is `new ArrayList(collection)`.
func NewArrayListOf(c Collection) List {
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	a := c.ToArray()
	l := (&ArrayList{}).init()
	l.size = int32(len(a))
	l.elems = append(make([]any, 0, len(a)), a...)
	return l
}

// newArrayOf is an empty slice with room for n, to append the elements of
// an array a program is to be given: it always has storage of its own, as
// every array has an identity (two empty ones are never the same array).
func newArrayOf(n int32) []any { return make([]any, 0, max(n, 1)) }

func (l *ArrayList) As_ArrayList() *ArrayList { return l }
func (l *ArrayList) Class_() *Class           { return arrayListClass }
func (l *ArrayList) randomAccess()            {}

// makeRoom replaces the backing array by one that holds at least min.
func (l *ArrayList) makeRoom(min int32) {
	old := int64(len(l.elems))
	var n int64
	if old == 0 && l.lazy {
		n = max(arrayListInitialRoom, int64(min))
		l.lazy = false
	} else {
		n = old + max(int64(min)-old, old>>1)
	}
	if n > arrayListMaxLength {
		n = max(int64(min), arrayListMaxLength)
	}
	room := make([]any, n)
	copy(room, l.elems[:l.size])
	l.elems = room
}

// dropRange takes the elements from lo up to hi out of the list and
// closes the gap; the slots that become free are cleared.
func (l *ArrayList) dropRange(lo, hi int32) {
	copy(l.elems[lo:], l.elems[hi:l.size])
	n := l.size - (hi - lo)
	clear(l.elems[n:l.size])
	l.size = n
}

// findFirst is the index at or after from, and before to, of the first
// element that o equals, or -1.
func (l *ArrayList) findFirst(o any, from, to int32) int32 {
	for i := from; i < to; i++ {
		if eq(o, l.elems[i]) {
			return i
		}
	}
	return -1
}

func (l *ArrayList) findLast(o any, from, to int32) int32 {
	for i := to - 1; i >= from; i-- {
		if eq(o, l.elems[i]) {
			return i
		}
	}
	return -1
}

func (l *ArrayList) checkMod(expected int32) {
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
}

func (l *ArrayList) Size() int32             { return l.size }
func (l *ArrayList) IsEmpty() bool           { return l.size == 0 }
func (l *ArrayList) Contains(o any) bool     { return l.findFirst(o, 0, l.size) >= 0 }
func (l *ArrayList) IndexOf(o any) int32     { return l.findFirst(o, 0, l.size) }
func (l *ArrayList) LastIndexOf(o any) int32 { return l.findLast(o, 0, l.size) }

func (l *ArrayList) ToArray() []any {
	return append(newArrayOf(l.size), l.elems[:l.size]...)
}

func (l *ArrayList) Get(i int32) any {
	checkIndex(i, l.size)
	return l.elems[i]
}

func (l *ArrayList) Set(i int32, e any) any {
	checkIndex(i, l.size)
	old := l.elems[i]
	l.elems[i] = e
	return old
}

func (l *ArrayList) GetFirst() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[0]
}

func (l *ArrayList) GetLast() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[l.size-1]
}

func (l *ArrayList) Add(e any) bool {
	l.modCount++
	if int(l.size) == len(l.elems) {
		l.makeRoom(l.size + 1)
	}
	l.elems[l.size] = e
	l.size++
	return true
}

func (l *ArrayList) AddAt(i int32, e any) {
	l.rangeCheckForAdd(i)
	l.modCount++
	if int(l.size) == len(l.elems) {
		l.makeRoom(l.size + 1)
	}
	copy(l.elems[i+1:], l.elems[i:l.size])
	l.elems[i] = e
	l.size++
}

func (l *ArrayList) AddFirst(e any) { l.AddAt(0, e) }
func (l *ArrayList) AddLast(e any)  { l.Add(e) }

// removeIndex takes out the element at i, which is in range.
func (l *ArrayList) removeIndex(i int32) any {
	old := l.elems[i]
	l.modCount++
	l.dropRange(i, i+1)
	return old
}

func (l *ArrayList) RemoveAt(i int32) any {
	checkIndex(i, l.size)
	return l.removeIndex(i)
}

func (l *ArrayList) RemoveFirst() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.removeIndex(0)
}

func (l *ArrayList) RemoveLast() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.removeIndex(l.size - 1)
}

func (l *ArrayList) Remove(o any) bool {
	i := l.findFirst(o, 0, l.size)
	if i < 0 {
		return false
	}
	l.removeIndex(i)
	return true
}

func (l *ArrayList) Clear() {
	l.modCount++
	clear(l.elems[:l.size])
	l.size = 0
}

func (l *ArrayList) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	return l.insertAll(l.size, c.ToArray())
}

func (l *ArrayList) AddAllAt(i int32, c Collection) bool {
	l.rangeCheckForAdd(i)
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	return l.insertAll(i, c.ToArray())
}

// insertAll puts the elements a in at i. The change is counted even when
// a is empty.
func (l *ArrayList) insertAll(i int32, a []any) bool {
	l.modCount++
	n := int32(len(a))
	if n == 0 {
		return false
	}
	if int(n) > len(l.elems)-int(l.size) {
		l.makeRoom(l.size + n)
	}
	copy(l.elems[i+n:], l.elems[i:l.size])
	copy(l.elems[i:], a)
	l.size += n
	return true
}

// removeRange is the protected AbstractList.removeRange.
func (l *ArrayList) removeRange(from, to int32) {
	if from > to {
		panic(NewIndexOutOfBoundsException("From Index: " + IntToString(from) + " > To Index: " + IntToString(to)))
	}
	l.modCount++
	l.dropRange(from, to)
}

func (l *ArrayList) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	return l.filterBy(c, false, 0, l.size)
}

func (l *ArrayList) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	return l.filterBy(c, true, 0, l.size)
}

// filterBy removes, from the elements between from and to, those that c
// contains (when keep is false) or does not contain (when keep is true).
// Whatever the outcome, even a panic from c.Contains, the list is left as
// it is after the elements before the one in question were dealt with.
func (l *ArrayList) filterBy(c Collection, keep bool, from, to int32) (removed bool) {
	r := from
	for ; ; r++ {
		if r == to {
			return false
		}
		if c.Contains(l.elems[r]) != keep {
			break
		}
	}
	w := r
	r++
	defer func() {
		if p := recover(); p != nil {
			copy(l.elems[w:], l.elems[r:to])
			w += to - r
			l.modCount += to - w
			l.dropRange(w, to)
			panic(p)
		}
		l.modCount += to - w
		l.dropRange(w, to)
		removed = true
	}()
	for ; r < to; r++ {
		e := l.elems[r]
		if c.Contains(e) == keep {
			l.elems[w] = e
			w++
		}
	}
	return true
}

func (l *ArrayList) RemoveIf(p Predicate) bool {
	requireNonNull(p == nil)
	return l.removeWhere(p, 0, l.size)
}

// removeWhere removes the elements between from and to that p accepts.
// The predicate sees every one of them before any is removed.
func (l *ArrayList) removeWhere(p Predicate, from, to int32) bool {
	expected := l.modCount
	i := from
	for ; i < to && !p(l.elems[i]); i++ {
	}
	if i == to {
		l.checkMod(expected)
		return false
	}
	first := i
	doomed := make([]bool, to-first)
	doomed[0] = true
	for i = first + 1; i < to; i++ {
		if p(l.elems[i]) {
			doomed[i-first] = true
		}
	}
	l.checkMod(expected)
	l.modCount++
	w := first
	for i = first; i < to; i++ {
		if !doomed[i-first] {
			l.elems[w] = l.elems[i]
			w++
		}
	}
	l.dropRange(w, to)
	return true
}

func (l *ArrayList) ForEach(f Consumer) {
	requireNonNull(f == nil)
	expected, n := l.modCount, l.size
	for i := int32(0); l.modCount == expected && i < n; i++ {
		f(l.elems[i])
	}
	l.checkMod(expected)
}

func (l *ArrayList) ReplaceAll(op UnaryOperator) {
	requireNonNull(op == nil)
	l.applyRange(op, 0, l.size)
	l.modCount++
}

// applyRange replaces each element from from to to by what op makes of it.
func (l *ArrayList) applyRange(op UnaryOperator, from, to int32) {
	expected := l.modCount
	for i := from; l.modCount == expected && i < to; i++ {
		l.elems[i] = op(l.elems[i])
	}
	l.checkMod(expected)
}

func (l *ArrayList) Sort(c Comparator) {
	expected := l.modCount
	sortObjects(l.elems, 0, int(l.size), c)
	l.checkMod(expected)
	l.modCount++
}

func (l *ArrayList) Equals(o any) bool {
	if Same(o, any(l)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	expected := l.modCount
	var equal bool
	if al, ok := other.(*ArrayList); ok {
		equal = l.sameElements(al)
	} else {
		equal = l.sameAsRun(other, 0, l.size)
	}
	l.checkMod(expected)
	return equal
}

// sameElements compares with another ArrayList, array against array.
func (l *ArrayList) sameElements(o *ArrayList) bool {
	expected := o.modCount
	equal := l.size == o.size
	if equal {
		if int(l.size) > len(l.elems) || int(l.size) > len(o.elems) {
			panic(newConcurrentModification())
		}
		for i := int32(0); i < l.size; i++ {
			if !eq(l.elems[i], o.elems[i]) {
				equal = false
				break
			}
		}
	}
	o.checkMod(expected)
	return equal
}

// sameAsRun compares the elements from from to to with what o
// iterates.
func (l *ArrayList) sameAsRun(o List, from, to int32) bool {
	if int(to) > len(l.elems) {
		panic(newConcurrentModification())
	}
	it := o.Iterator()
	for ; from < to; from++ {
		if !it.HasNext() || !eq(l.elems[from], it.Next()) {
			return false
		}
	}
	return !it.HasNext()
}

func (l *ArrayList) HashCode() int32 {
	expected := l.modCount
	h := l.hashRange(0, l.size)
	l.checkMod(expected)
	return h
}

func (l *ArrayList) hashRange(from, to int32) int32 {
	if int(to) > len(l.elems) {
		panic(newConcurrentModification())
	}
	h := int32(1)
	for i := from; i < to; i++ {
		var eh int32
		if e := l.elems[i]; e != nil {
			eh = HashCode(e)
		}
		h = 31*h + eh
	}
	return h
}

// --- iterators ---

// arrayItr is ArrayList.Itr; arrayListItr is ArrayList.ListItr.
type arrayItr struct {
	l        *ArrayList
	cursor   int32
	last     int32
	expected int32
}

type arrayListItr struct{ arrayItr }

func (l *ArrayList) Iterator() Iterator {
	return &arrayItr{l: l, last: -1, expected: l.modCount}
}

func (l *ArrayList) ListIterator() ListIterator { return l.ListIteratorAt(0) }

func (l *ArrayList) ListIteratorAt(i int32) ListIterator {
	l.rangeCheckForAdd(i)
	return &arrayListItr{arrayItr{l: l, cursor: i, last: -1, expected: l.modCount}}
}

func (it *arrayItr) Class_() *Class     { return arrayListItrClass }
func (it *arrayListItr) Class_() *Class { return arrayListListItrClass }

func (it *arrayItr) HasNext() bool { return it.cursor != it.l.size }

func (it *arrayItr) Next() any {
	l := it.l
	l.checkMod(it.expected)
	i := it.cursor
	if i >= l.size {
		panic(New0((*NoSuchElementException).Init0))
	}
	if int(i) >= len(l.elems) {
		panic(newConcurrentModification())
	}
	it.cursor = i + 1
	it.last = i
	return l.elems[i]
}

// changed runs a change to the list that the iterator makes: if the list
// is too short for it, the iterator was stale.
func (it *arrayItr) changed(f func()) {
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

func (it *arrayItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.l.checkMod(it.expected)
	it.changed(func() {
		it.l.RemoveAt(it.last)
		it.cursor = it.last
		it.last = -1
		it.expected = it.l.modCount
	})
}

func (it *arrayItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	l := it.l
	n, i := l.size, it.cursor
	if i >= n {
		return
	}
	if int(i) >= len(l.elems) {
		panic(newConcurrentModification())
	}
	for ; i < n && l.modCount == it.expected; i++ {
		f(l.elems[i])
	}
	it.cursor = i
	it.last = i - 1
	l.checkMod(it.expected)
}

func (it *arrayListItr) HasPrevious() bool    { return it.cursor != 0 }
func (it *arrayListItr) NextIndex() int32     { return it.cursor }
func (it *arrayListItr) PreviousIndex() int32 { return it.cursor - 1 }

func (it *arrayListItr) Previous() any {
	l := it.l
	l.checkMod(it.expected)
	i := it.cursor - 1
	if i < 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	if int(i) >= len(l.elems) {
		panic(newConcurrentModification())
	}
	it.cursor = i
	it.last = i
	return l.elems[i]
}

func (it *arrayListItr) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.l.checkMod(it.expected)
	it.changed(func() { it.l.Set(it.last, e) })
}

func (it *arrayListItr) Add(e any) {
	it.l.checkMod(it.expected)
	it.changed(func() {
		i := it.cursor
		it.l.AddAt(i, e)
		it.cursor = i + 1
		it.last = -1
		it.expected = it.l.modCount
	})
}

// arrayStream is the stream over the window [from, to) of an array list,
// with the late binding and the checks of its spliterator: the window and
// the modification count are taken when the terminal operation first asks,
// the elements are read from the array as it was then, and the traversal
// ends in a ConcurrentModificationException if the count has moved.
func arrayStream(root *ArrayList, window func() (from, to int32), count func() int32) *Stream {
	var a []any
	var i, hi, mc int32
	bound := false
	bind := func() {
		if !bound {
			bound = true
			a = root.elems
			i, hi = window()
			mc = count()
			if hi > int32(len(a)) {
				hi, i = 0, 0
				mc = -1 << 31
			}
		}
	}
	st := newStream(func() (any, bool) {
		bind()
		if i < hi {
			e := a[i]
			i++
			return e, true
		}
		if count() != mc {
			panic(newConcurrentModification())
		}
		return nil, false
	}, sizeLazy)
	st.lazySize = func() int64 {
		bind()
		return int64(hi - i)
	}
	return st
}

func (l *ArrayList) Stream() *Stream {
	return arrayStream(l, func() (int32, int32) { return 0, l.size }, func() int32 { return l.modCount })
}

func (s *arraySubList) Stream() *Stream {
	s.check()
	return arrayStream(s.root, func() (int32, int32) { return s.offset, s.offset + s.size }, func() int32 { return s.root.modCount })
}

// --- sub-lists ---

// arraySubList is ArrayList.SubList: a window on root, itself a window on
// parent (when it was made by subList of one). Its modCount is its copy of
// root's.
type arraySubList struct {
	absList
	root   *ArrayList
	parent *arraySubList
	offset int32
	size   int32
}

func (l *ArrayList) SubList(from, to int32) List {
	subListRangeCheck(from, to, l.size)
	s := &arraySubList{root: l, offset: from, size: to - from}
	s.self = s
	s.modCount = l.modCount
	return s
}

func (s *arraySubList) Class_() *Class { return arraySubListClass }
func (s *arraySubList) randomAccess()  {}

func (s *arraySubList) check() {
	if s.root.modCount != s.modCount {
		panic(newConcurrentModification())
	}
}

// resized notes that the list changed size by delta, here and in every
// sub-list it is a window on.
func (s *arraySubList) resized(delta int32) {
	for p := s; p != nil; p = p.parent {
		p.size += delta
		p.modCount = s.root.modCount
	}
}

func (s *arraySubList) Size() int32 {
	s.check()
	return s.size
}

func (s *arraySubList) Get(i int32) any {
	checkIndex(i, s.size)
	s.check()
	return s.root.elems[s.offset+i]
}

func (s *arraySubList) Set(i int32, e any) any {
	checkIndex(i, s.size)
	s.check()
	old := s.root.elems[s.offset+i]
	s.root.elems[s.offset+i] = e
	return old
}

func (s *arraySubList) rangeCheckForAdd(i int32) {
	if i < 0 || i > s.size {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(i, s.size)))
	}
}

func (s *arraySubList) AddAt(i int32, e any) {
	s.rangeCheckForAdd(i)
	s.check()
	s.root.AddAt(s.offset+i, e)
	s.resized(1)
}

func (s *arraySubList) RemoveAt(i int32) any {
	checkIndex(i, s.size)
	s.check()
	old := s.root.RemoveAt(s.offset + i)
	s.resized(-1)
	return old
}

func (s *arraySubList) removeRange(from, to int32) {
	s.check()
	s.root.removeRange(s.offset+from, s.offset+to)
	s.resized(from - to)
}

func (s *arraySubList) AddAll(c Collection) bool { return s.AddAllAt(s.size, c) }

func (s *arraySubList) AddAllAt(i int32, c Collection) bool {
	s.rangeCheckForAdd(i)
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	n := c.Size()
	if n == 0 {
		return false
	}
	s.check()
	s.root.AddAllAt(s.offset+i, c)
	s.resized(n)
	return true
}

func (s *arraySubList) ReplaceAll(op UnaryOperator) {
	requireNonNull(op == nil)
	s.root.applyRange(op, s.offset, s.offset+s.size)
}

func (s *arraySubList) RemoveAll(c Collection) bool { return s.filterBy(c, false) }
func (s *arraySubList) RetainAll(c Collection) bool { return s.filterBy(c, true) }

func (s *arraySubList) filterBy(c Collection, keep bool) bool {
	s.check()
	requireNonNull(c == nil)
	before := s.root.size
	changed := s.root.filterBy(c, keep, s.offset, s.offset+s.size)
	if changed {
		s.resized(s.root.size - before)
	}
	return changed
}

func (s *arraySubList) RemoveIf(p Predicate) bool {
	s.check()
	requireNonNull(p == nil)
	before := s.root.size
	changed := s.root.removeWhere(p, s.offset, s.offset+s.size)
	if changed {
		s.resized(s.root.size - before)
	}
	return changed
}

func (s *arraySubList) ToArray() []any {
	s.check()
	return append(newArrayOf(s.size), s.root.elems[s.offset:s.offset+s.size]...)
}

func (s *arraySubList) Equals(o any) bool {
	if Same(o, any(s)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	equal := s.root.sameAsRun(other, s.offset, s.offset+s.size)
	s.check()
	return equal
}

func (s *arraySubList) HashCode() int32 {
	h := s.root.hashRange(s.offset, s.offset+s.size)
	s.check()
	return h
}

func (s *arraySubList) IndexOf(o any) int32 {
	i := s.root.findFirst(o, s.offset, s.offset+s.size)
	s.check()
	if i < 0 {
		return -1
	}
	return i - s.offset
}

func (s *arraySubList) LastIndexOf(o any) int32 {
	i := s.root.findLast(o, s.offset, s.offset+s.size)
	s.check()
	if i < 0 {
		return -1
	}
	return i - s.offset
}

func (s *arraySubList) Contains(o any) bool { return s.IndexOf(o) >= 0 }

func (s *arraySubList) Iterator() Iterator         { return s.ListIteratorAt(0) }
func (s *arraySubList) ListIterator() ListIterator { return s.ListIteratorAt(0) }

func (s *arraySubList) ListIteratorAt(i int32) ListIterator {
	s.check()
	s.rangeCheckForAdd(i)
	return &arraySubListItr{s: s, cursor: i, last: -1, expected: s.modCount}
}

func (s *arraySubList) SubList(from, to int32) List {
	subListRangeCheck(from, to, s.size)
	t := &arraySubList{root: s.root, parent: s, offset: s.offset + from, size: to - from}
	t.self = t
	t.modCount = s.modCount
	return t
}

// arraySubListItr is the list iterator of a sub-list (the anonymous
// ArrayList$SubList$1). Its expected count is the sub-list's own.
type arraySubListItr struct {
	s        *arraySubList
	cursor   int32
	last     int32
	expected int32
}

func (it *arraySubListItr) check() {
	if it.s.root.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *arraySubListItr) HasNext() bool        { return it.cursor != it.s.size }
func (it *arraySubListItr) HasPrevious() bool    { return it.cursor != 0 }
func (it *arraySubListItr) NextIndex() int32     { return it.cursor }
func (it *arraySubListItr) PreviousIndex() int32 { return it.cursor - 1 }

func (it *arraySubListItr) Next() any {
	it.check()
	i := it.cursor
	if i >= it.s.size {
		panic(New0((*NoSuchElementException).Init0))
	}
	root := it.s.root
	if int(it.s.offset+i) >= len(root.elems) {
		panic(newConcurrentModification())
	}
	it.cursor = i + 1
	it.last = i
	return root.elems[it.s.offset+i]
}

func (it *arraySubListItr) Previous() any {
	it.check()
	i := it.cursor - 1
	if i < 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	root := it.s.root
	if int(it.s.offset+i) >= len(root.elems) {
		panic(newConcurrentModification())
	}
	it.cursor = i
	it.last = i
	return root.elems[it.s.offset+i]
}

func (it *arraySubListItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	s := it.s
	n, i := s.size, it.cursor
	if i >= n {
		return
	}
	if int(s.offset+i) >= len(s.root.elems) {
		panic(newConcurrentModification())
	}
	for ; i < n && s.root.modCount == it.expected; i++ {
		f(s.root.elems[s.offset+i])
	}
	it.cursor = i
	it.last = i - 1
	it.check()
}

func (it *arraySubListItr) changed(f func()) {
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

func (it *arraySubListItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.changed(func() {
		it.s.RemoveAt(it.last)
		it.cursor = it.last
		it.last = -1
		it.expected = it.s.modCount
	})
}

func (it *arraySubListItr) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.changed(func() { it.s.root.Set(it.s.offset+it.last, e) })
}

func (it *arraySubListItr) Add(e any) {
	it.check()
	it.changed(func() {
		i := it.cursor
		it.s.AddAt(i, e)
		it.cursor = i + 1
		it.last = -1
		it.expected = it.s.modCount
	})
}
