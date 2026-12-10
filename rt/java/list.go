// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	arrayListClass       = jdkClass("java.util.ArrayList", KindClass)
	linkedListClass      = jdkClass("java.util.LinkedList", KindClass)
	arraysListClass      = jdkClass("java.util.Arrays$ArrayList", KindClass)
	immutableListClass   = jdkClass("java.util.ImmutableCollections$ListN", KindClass)
	unmodifiableList     = jdkClass("java.util.Collections$UnmodifiableRandomAccessList", KindClass)
	emptyListClass       = jdkClass("java.util.Collections$EmptyList", KindClass)
	singletonListClass   = jdkClass("java.util.Collections$SingletonList", KindClass)
	copiesListClass      = jdkClass("java.util.Collections$CopiesList", KindClass)
	subListClass         = jdkClass("java.util.ArrayList$SubList", KindClass)
	arrayDequeClass      = jdkClass("java.util.ArrayDeque", KindClass)
	unmodifiableColClass = jdkClass("java.util.Collections$UnmodifiableCollection", KindClass)
)

// listBase is the storage and behaviour shared by the list classes.
type listBase struct {
	elems     []any
	modCount  int32
	fixedSize bool // Arrays.asList: set is allowed, resizing is not
	immutable bool
	noNulls   bool // List.of: null arguments to queries throw
	class     *Class
	self      List
}

// ArrayList is java.util.ArrayList.
type ArrayList struct{ listBase }

// LinkedList is java.util.LinkedList (array-backed; the order of every
// operation is the same).
type LinkedList struct{ listBase }

// ImmutableList is the class of the lists List.of, Arrays.asList,
// Collections.unmodifiableList and Stream.toList return.
type ImmutableList struct{ listBase }

func newArrayList(elems []any) *ArrayList {
	l := &ArrayList{}
	l.elems, l.class, l.self = elems, arrayListClass, l
	return l
}

// NewArrayList is `new ArrayList<>()`.
func NewArrayList() List { return newArrayList(nil) }

// NewArrayListCap is `new ArrayList<>(int)`.
func NewArrayListCap(n int32) List {
	if n < 0 {
		panic(NewIllegalArgumentException("Illegal Capacity: " + IntToString(n)))
	}
	return newArrayList(make([]any, 0, n))
}

// NewArrayListOf is `new ArrayList<>(Collection)`.
func NewArrayListOf(c Collection) List {
	if c == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.Collection.toArray()\" because \"c\" is null"))
	}
	return newArrayList(c.ToArray())
}

// NewLinkedList is `new LinkedList<>()`.
func NewLinkedList() *LinkedList {
	l := &LinkedList{}
	l.class, l.self = linkedListClass, l
	return l
}

// NewLinkedListOf is `new LinkedList<>(Collection)`.
func NewLinkedListOf(c Collection) *LinkedList {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	l := NewLinkedList()
	l.elems = c.ToArray()
	return l
}

func immutableList(elems []any, class *Class) *ImmutableList {
	l := &ImmutableList{}
	l.elems, l.class, l.self, l.immutable = elems, class, l, true
	return l
}

// ListOf is List.of(...): immutable, null elements rejected.
func ListOf(elems []any) List {
	for _, e := range elems {
		nonNullArg(e)
	}
	l := immutableList(append([]any{}, elems...), immutableListClass)
	l.noNulls = true
	return l
}

// ListCopyOf is List.copyOf.
func ListCopyOf(c Collection) List {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	if l, ok := c.(*ImmutableList); ok && l.noNulls {
		return l
	}
	return ListOf(c.ToArray())
}

// CollectionsEmptyList is Collections.emptyList.
func CollectionsEmptyList() List { return immutableList(nil, emptyListClass) }

// CollectionsSingletonList is Collections.singletonList.
func CollectionsSingletonList(e any) List { return immutableList([]any{e}, singletonListClass) }

// CollectionsUnmodifiableList is Collections.unmodifiableList: a
// read-only view of the list.
func CollectionsUnmodifiableList(l List) List {
	if l == nil {
		panic(NewNullPointerException(NullString))
	}
	return &unmodifiableListView{List: l}
}

// unmodifiableListView forwards reads and rejects writes.
type unmodifiableListView struct{ List }

func (u *unmodifiableListView) Class_() *Class            { return unmodifiableList }
func (u *unmodifiableListView) Add(any) bool              { panic(unsupported()) }
func (u *unmodifiableListView) Remove(any) bool           { panic(unsupported()) }
func (u *unmodifiableListView) AddAll(Collection) bool    { panic(unsupported()) }
func (u *unmodifiableListView) RemoveAll(Collection) bool { panic(unsupported()) }
func (u *unmodifiableListView) RetainAll(Collection) bool { panic(unsupported()) }
func (u *unmodifiableListView) RemoveIf(Predicate) bool   { panic(unsupported()) }
func (u *unmodifiableListView) Clear()                    { panic(unsupported()) }
func (u *unmodifiableListView) Set(int32, any) any        { panic(unsupported()) }
func (u *unmodifiableListView) AddAt(int32, any)          { panic(unsupported()) }
func (u *unmodifiableListView) AddAllAt(int32, Collection) bool {
	panic(unsupported())
}
func (u *unmodifiableListView) RemoveAt(int32) any       { panic(unsupported()) }
func (u *unmodifiableListView) Sort(Comparator)          { panic(unsupported()) }
func (u *unmodifiableListView) ReplaceAll(UnaryOperator) { panic(unsupported()) }
func (u *unmodifiableListView) RemoveFirst() any         { panic(unsupported()) }
func (u *unmodifiableListView) RemoveLast() any          { panic(unsupported()) }
func (u *unmodifiableListView) AddFirst(any)             { panic(unsupported()) }
func (u *unmodifiableListView) AddLast(any)              { panic(unsupported()) }
func (u *unmodifiableListView) Iterator() Iterator {
	return &readOnlyIterator{it: u.List.Iterator()}
}

// roList is a list seen through a read-only list iterator.
type roList struct{ List }

func (roList) Set(int32, any) any { panic(unsupported()) }
func (roList) AddAt(int32, any)   { panic(unsupported()) }
func (roList) RemoveAt(int32) any { panic(unsupported()) }
func (roList) modCnt() int32      { return 0 }
func (roList) noResize() bool     { return true }

func (u *unmodifiableListView) ListIterator() *ListIterator {
	return &ListIterator{listIterator{l: roList{u.List}, last: -1}}
}
func (u *unmodifiableListView) SubList(from, to int32) List {
	return &unmodifiableListView{List: u.List.SubList(from, to)}
}
func (u *unmodifiableListView) Equals(o any) bool { return o == any(u) || u.List.Equals(o) }

// As_ArrayList is the instanceof ArrayList test.
func (l *ArrayList) As_ArrayList() *ArrayList { return l }

// As_LinkedList is the instanceof LinkedList test.
func (l *LinkedList) As_LinkedList() *LinkedList { return l }

func (l *listBase) Class_() *Class { return l.class }
func (l *listBase) Size() int32    { return int32(len(l.elems)) }
func (l *listBase) IsEmpty() bool  { return len(l.elems) == 0 }

func (l *listBase) mutable() {
	if l.immutable {
		panic(unsupported())
	}
}

func (l *listBase) resizable() {
	if l.immutable || l.fixedSize {
		panic(unsupported())
	}
}

func (l *listBase) query(o any) {
	if l.noNulls && o == nil {
		panic(NewNullPointerException(NullString))
	}
}

func (l *listBase) index(i int32) {
	if i < 0 || int(i) >= len(l.elems) {
		n := IntToString(int32(len(l.elems)))
		switch l.class {
		case immutableListClass:
			panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + " Size: " + n))
		case linkedListClass:
			panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + n))
		}
		panic(NewIndexOutOfBoundsException("Index " + IntToString(i) + " out of bounds for length " + n))
	}
}

func (l *listBase) Get(i int32) any {
	l.index(i)
	return l.elems[i]
}

func (l *listBase) Set(i int32, e any) any {
	l.mutable()
	l.index(i)
	old := l.elems[i]
	l.elems[i] = e
	return old
}

func (l *listBase) Add(e any) bool {
	l.resizable()
	l.modCount++
	l.elems = append(l.elems, e)
	return true
}

func (l *listBase) AddAt(i int32, e any) {
	l.resizable()
	if i < 0 || int(i) > len(l.elems) {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + IntToString(int32(len(l.elems)))))
	}
	l.modCount++
	l.elems = append(l.elems, nil)
	copy(l.elems[i+1:], l.elems[i:])
	l.elems[i] = e
}

func (l *listBase) AddAll(c Collection) bool {
	l.resizable()
	if c == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.Collection.toArray()\" because \"c\" is null"))
	}
	add := c.ToArray()
	l.modCount++
	l.elems = append(l.elems, add...)
	return len(add) > 0
}

func (l *listBase) AddAllAt(i int32, c Collection) bool {
	l.resizable()
	if i < 0 || int(i) > len(l.elems) {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + IntToString(int32(len(l.elems)))))
	}
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	add := c.ToArray()
	l.modCount++
	out := make([]any, 0, len(l.elems)+len(add))
	out = append(out, l.elems[:i]...)
	out = append(out, add...)
	out = append(out, l.elems[i:]...)
	l.elems = out
	return len(add) > 0
}

func (l *listBase) RemoveAt(i int32) any {
	l.resizable()
	l.index(i)
	old := l.elems[i]
	l.modCount++
	copy(l.elems[i:], l.elems[i+1:])
	l.elems[len(l.elems)-1] = nil
	l.elems = l.elems[:len(l.elems)-1]
	return old
}

func (l *listBase) IndexOf(o any) int32 {
	l.query(o)
	for i, e := range l.elems {
		if ObjectsEquals(o, e) {
			return int32(i)
		}
	}
	return -1
}

func (l *listBase) LastIndexOf(o any) int32 {
	l.query(o)
	for i := len(l.elems) - 1; i >= 0; i-- {
		if ObjectsEquals(o, l.elems[i]) {
			return int32(i)
		}
	}
	return -1
}

func (l *listBase) Contains(o any) bool { return l.IndexOf(o) >= 0 }

func (l *listBase) Remove(o any) bool {
	l.resizable()
	i := l.IndexOf(o)
	if i < 0 {
		return false
	}
	l.RemoveAt(i)
	return true
}

func (l *listBase) Clear() {
	l.resizable()
	l.modCount++
	l.elems = nil
}

func (l *listBase) ContainsAll(c Collection) bool { return containsAll(l.self, c) }

func (l *listBase) filter(keep func(any) bool) bool {
	l.resizable()
	out := l.elems[:0:0]
	for _, e := range l.elems {
		if keep(e) {
			out = append(out, e)
		}
	}
	if len(out) == len(l.elems) {
		return false
	}
	l.modCount++
	l.elems = out
	return true
}

func (l *listBase) RemoveAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return l.filter(func(e any) bool { return !c.Contains(e) })
}

func (l *listBase) RetainAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return l.filter(func(e any) bool { return c.Contains(e) })
}

func (l *listBase) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	if l.immutable {
		panic(unsupported())
	}
	return l.filter(func(e any) bool { return !p(e) })
}

func (l *listBase) ToArray() []any { return append([]any{}, l.elems...) }

func (l *listBase) Stream() *Stream { return streamOfIterable(l.self) }

func (l *listBase) ForEach(f Consumer) {
	needFn(f == nil)
	mc := l.modCount
	for i := 0; i < len(l.elems) && l.modCount == mc; i++ {
		f(l.elems[i])
	}
	if l.modCount != mc {
		panic(newConcurrentModification())
	}
}

func (l *listBase) Equals(o any) bool { return listEquals(l.self, o) }
func (l *listBase) HashCode() int32   { return listHashCode(l.self) }
func (l *listBase) ToString() string  { return collectionToString(l.self) }

func (l *listBase) Sort(c Comparator) {
	l.mutable()
	mc := l.modCount
	sortStable(l.elems, c)
	if l.modCount != mc {
		panic(newConcurrentModification())
	}
	l.modCount++
}

func (l *listBase) ReplaceAll(op UnaryOperator) {
	needFn(op == nil)
	l.mutable()
	for i := range l.elems {
		l.elems[i] = op(l.elems[i])
	}
}

func (l *listBase) GetFirst() any {
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[0]
}

func (l *listBase) GetLast() any {
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[len(l.elems)-1]
}

func (l *listBase) RemoveFirst() any {
	l.resizable()
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(0)
}

func (l *listBase) RemoveLast() any {
	l.resizable()
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(int32(len(l.elems) - 1))
}

func (l *listBase) AddFirst(e any) { l.AddAt(0, e) }
func (l *listBase) AddLast(e any)  { l.Add(e) }

// Reversed is List.reversed(): a view that reads and writes through.
func (l *listBase) Reversed() List { return newReverseView(l.self) }

// iterList is what the list iterators need of a list: a listBase, or a
// view.
type iterList interface {
	Size() int32
	Get(i int32) any
	Set(i int32, e any) any
	AddAt(i int32, e any)
	RemoveAt(i int32) any
	modCnt() int32
	// noResize is set for an immutable or fixed-size list: Iterator.remove
	// is unsupported.
	noResize() bool
}

func (l *listBase) modCnt() int32  { return l.modCount }
func (l *listBase) noResize() bool { return l.immutable || l.fixedSize }

// listIterator is ArrayList.Itr: fail-fast on next and remove.
type listIterator struct {
	l        iterList
	cursor   int
	last     int
	expected int32
}

func (l *listBase) Iterator() Iterator {
	return &listIterator{l: l, last: -1, expected: l.modCount}
}

func (it *listIterator) HasNext() bool { return it.cursor != int(it.l.Size()) }

func (it *listIterator) check() {
	if it.l.modCnt() != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *listIterator) Next() any {
	it.check()
	if it.cursor >= int(it.l.Size()) {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.last = it.cursor
	it.cursor++
	return it.l.Get(int32(it.last))
}

func (it *listIterator) Remove() {
	if it.l.noResize() {
		panic(unsupported())
	}
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.l.RemoveAt(int32(it.last))
	it.cursor = it.last
	it.last = -1
	it.expected = it.l.modCnt()
}

// ListIterator is java.util.ListIterator.
type ListIterator struct {
	listIterator
}

func (l *listBase) ListIterator() *ListIterator {
	return &ListIterator{listIterator{l: l, last: -1, expected: l.modCount}}
}

func (it *ListIterator) HasPrevious() bool    { return it.cursor != 0 }
func (it *ListIterator) NextIndex() int32     { return int32(it.cursor) }
func (it *ListIterator) PreviousIndex() int32 { return int32(it.cursor - 1) }

func (it *ListIterator) Previous() any {
	it.check()
	if it.cursor <= 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.cursor--
	it.last = it.cursor
	return it.l.Get(int32(it.last))
}

func (it *ListIterator) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.l.Set(int32(it.last), e)
}

func (it *ListIterator) Add(e any) {
	it.check()
	it.l.AddAt(int32(it.cursor), e)
	it.cursor++
	it.last = -1
	it.expected = it.l.modCnt()
}

// SubList is List.subList: a view. Reads and element writes go to the
// parent; a structural change through the view resizes the parent.
func (l *listBase) SubList(from, to int32) List {
	if from < 0 {
		panic(NewIndexOutOfBoundsException("fromIndex = " + IntToString(from)))
	}
	if int(to) > len(l.elems) {
		panic(NewIndexOutOfBoundsException("toIndex = " + IntToString(to)))
	}
	if from > to {
		panic(NewIllegalArgumentException("fromIndex(" + IntToString(from) + ") > toIndex(" + IntToString(to) + ")"))
	}
	s := &subList{parent: l, from: from}
	s.elems = l.elems[from:to:to]
	s.class, s.self = subListClass, s
	s.immutable, s.fixedSize = l.immutable, l.fixedSize
	s.expected = l.modCount
	return s
}

// subList shares the parent's backing array for reads and element
// writes. A structural change writes the new window back into the
// parent.
type subList struct {
	listBase
	// root is the list at the top of a chain of sub-lists, whose
	// modification count every sub-list checks; nil when parent is it.
	root     *listBase
	parent   *listBase
	from     int32
	expected int32
}

func (s *subList) sync(before int) {
	p := s.parent
	if p.modCount != s.expected {
		panic(newConcurrentModification())
	}
	out := make([]any, 0, len(p.elems)-before+len(s.elems))
	out = append(out, p.elems[:s.from]...)
	out = append(out, s.elems...)
	out = append(out, p.elems[int(s.from)+before:]...)
	p.elems = out
	p.modCount++
	s.expected = p.modCount
	s.elems = p.elems[s.from : int(s.from)+len(s.elems) : int(s.from)+len(s.elems)]
}

func (s *subList) structural(op func()) {
	before := len(s.elems)
	s.elems = append([]any{}, s.elems...)
	op()
	s.sync(before)
}

func (s *subList) Add(e any) bool {
	s.structural(func() { s.listBase.Add(e) })
	return true
}
func (s *subList) AddAt(i int32, e any) { s.structural(func() { s.listBase.AddAt(i, e) }) }
func (s *subList) AddAll(c Collection) (r bool) {
	s.structural(func() { r = s.listBase.AddAll(c) })
	return r
}
func (s *subList) AddAllAt(i int32, c Collection) (r bool) {
	s.structural(func() { r = s.listBase.AddAllAt(i, c) })
	return r
}
func (s *subList) RemoveAt(i int32) (r any) {
	s.structural(func() { r = s.listBase.RemoveAt(i) })
	return r
}
func (s *subList) Remove(o any) (r bool) {
	s.structural(func() { r = s.listBase.Remove(o) })
	return r
}
func (s *subList) Clear() { s.structural(func() { s.listBase.Clear() }) }
func (s *subList) RemoveAll(c Collection) (r bool) {
	s.structural(func() { r = s.listBase.RemoveAll(c) })
	return r
}
func (s *subList) RetainAll(c Collection) (r bool) {
	s.structural(func() { r = s.listBase.RetainAll(c) })
	return r
}
func (s *subList) RemoveIf(p Predicate) (r bool) {
	s.structural(func() { r = s.listBase.RemoveIf(p) })
	return r
}
func (s *subList) RemoveFirst() any { return s.RemoveAt(0) }
func (s *subList) RemoveLast() any  { return s.RemoveAt(s.Size() - 1) }
func (s *subList) AddFirst(e any)   { s.AddAt(0, e) }
func (s *subList) AddLast(e any)    { s.Add(e) }

// Deque is java.util.Deque; Queue is the same Go type.
type Deque interface {
	Collection
	Push(e any)
	Pop() any
	Peek() any
	Poll() any
	Offer(e any) bool
	Element() any
	RemoveHead() any
	AddFirst(e any)
	AddLast(e any)
	OfferFirst(e any) bool
	OfferLast(e any) bool
	PollFirst() any
	PollLast() any
	PeekFirst() any
	PeekLast() any
	GetFirst() any
	GetLast() any
	RemoveFirst() any
	RemoveLast() any
	DescendingIterator() Iterator
}

// Queue is java.util.Queue.
type Queue = Deque

func (l *listBase) Push(e any)            { l.AddAt(0, e) }
func (l *listBase) Pop() any              { return l.RemoveFirst() }
func (l *listBase) Offer(e any) bool      { return l.Add(e) }
func (l *listBase) OfferFirst(e any) bool { l.AddAt(0, e); return true }
func (l *listBase) OfferLast(e any) bool  { return l.Add(e) }
func (l *listBase) Element() any          { return l.GetFirst() }
func (l *listBase) RemoveHead() any       { return l.RemoveFirst() }
func (l *listBase) Peek() any             { return l.PeekFirst() }
func (l *listBase) Poll() any             { return l.PollFirst() }

func (l *listBase) PeekFirst() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.elems[0]
}

func (l *listBase) PeekLast() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.elems[len(l.elems)-1]
}

func (l *listBase) PollFirst() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.RemoveAt(0)
}

func (l *listBase) PollLast() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.RemoveAt(int32(len(l.elems) - 1))
}

func (l *listBase) DescendingIterator() Iterator {
	out := make([]any, len(l.elems))
	for i, e := range l.elems {
		out[len(out)-1-i] = e
	}
	return &sliceIterator{elems: out, remove: func(_ int, e any) {
		for i := len(l.elems) - 1; i >= 0; i-- {
			if l.elems[i] == e {
				l.RemoveAt(int32(i))
				return
			}
		}
	}}
}

// ArrayDeque is java.util.ArrayDeque: null elements are rejected.
type ArrayDeque struct{ listBase }

// NewArrayDeque is `new ArrayDeque<>()`.
func NewArrayDeque() *ArrayDeque {
	d := &ArrayDeque{}
	d.class, d.self = arrayDequeClass, d
	return d
}

// NewArrayDequeOf is `new ArrayDeque<>(Collection)`.
func NewArrayDequeOf(c Collection) *ArrayDeque {
	d := NewArrayDeque()
	for _, e := range c.ToArray() {
		d.Add(e)
	}
	return d
}

func (d *ArrayDeque) Add(e any) bool        { return d.listBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) AddLast(e any)         { d.listBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) AddFirst(e any)        { d.listBase.AddAt(0, nonNullArg(e)) }
func (d *ArrayDeque) Push(e any)            { d.listBase.AddAt(0, nonNullArg(e)) }
func (d *ArrayDeque) Offer(e any) bool      { return d.listBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) OfferLast(e any) bool  { return d.listBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) OfferFirst(e any) bool { d.listBase.AddAt(0, nonNullArg(e)); return true }
func (d *ArrayDeque) Equals(o any) bool     { return o == any(d) }
func (d *ArrayDeque) HashCode() int32       { return identityHash(d) }
func (d *ArrayDeque) ToString() string      { return collectionToString(d) }
func (d *ArrayDeque) Stream() *Stream       { return streamOfIterable(d) }
func (d *ArrayDeque) ContainsAll(c Collection) bool {
	return containsAll(d, c)
}

// check throws ConcurrentModificationException when the list the view
// was made from has changed in size since, as every method of the
// JDK's sublist does.
func (s *subList) rootList() *listBase {
	if s.root != nil {
		return s.root
	}
	return s.parent
}

// SubList is List.subList of a sub-list: a window on the same root.
func (s *subList) SubList(from, to int32) List {
	s.check()
	n := s.listBase.SubList(from, to).(*subList)
	n.root = s.rootList()
	n.expected = n.root.modCount
	return n
}

func (s *subList) check() {
	if s.rootList().modCount != s.expected {
		panic(newConcurrentModification())
	}
}

func (s *subList) Size() int32                   { s.check(); return s.listBase.Size() }
func (s *subList) IsEmpty() bool                 { s.check(); return s.listBase.IsEmpty() }
func (s *subList) Get(i int32) any               { s.check(); return s.listBase.Get(i) }
func (s *subList) Set(i int32, e any) any        { s.check(); return s.listBase.Set(i, e) }
func (s *subList) IndexOf(o any) int32           { s.check(); return s.listBase.IndexOf(o) }
func (s *subList) LastIndexOf(o any) int32       { s.check(); return s.listBase.LastIndexOf(o) }
func (s *subList) Contains(o any) bool           { s.check(); return s.listBase.Contains(o) }
func (s *subList) ContainsAll(c Collection) bool { s.check(); return s.listBase.ContainsAll(c) }
func (s *subList) ToArray() []any                { s.check(); return s.listBase.ToArray() }
func (s *subList) Stream() *Stream               { s.check(); return s.listBase.Stream() }
func (s *subList) ForEach(f Consumer)            { s.check(); s.listBase.ForEach(f) }
func (s *subList) Equals(o any) bool             { s.check(); return s.listBase.Equals(o) }
func (s *subList) HashCode() int32               { s.check(); return s.listBase.HashCode() }
func (s *subList) ToString() string              { s.check(); return s.listBase.ToString() }
func (s *subList) Sort(c Comparator)             { s.check(); s.listBase.Sort(c) }
func (s *subList) ReplaceAll(op UnaryOperator)   { s.check(); s.listBase.ReplaceAll(op) }
func (s *subList) GetFirst() any                 { s.check(); return s.listBase.GetFirst() }
func (s *subList) GetLast() any                  { s.check(); return s.listBase.GetLast() }
func (s *subList) Iterator() Iterator            { s.check(); return s.listBase.Iterator() }
func (s *subList) ListIterator() *ListIterator   { s.check(); return s.listBase.ListIterator() }
