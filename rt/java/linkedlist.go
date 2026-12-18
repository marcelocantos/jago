// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.LinkedList (🎯T36, D-lists).
//
// Clean-room: a doubly linked list, as every textbook has it, with the
// behaviour the Javadoc of LinkedList, List, Deque, Queue and
// ListIterator specifies, and what JDK 21 does when it is run (the
// generators `lists` and `queues` in internal/translate/testdata/gen).
// Not opened: OpenJDK's source (lib/src.zip or any JDK .java file, local
// or online), GPL forks of it, and the bodies of the Go files this one
// replaces.
//
// What a program can see of a LinkedList beyond what the Javadoc says, as
// measured on JDK 21:
//
//   - Its index messages are "Index: 5, Size: 3" (an ArrayList's get says
//     "Index 5 out of bounds for length 3").
//   - addAll of nothing is not a structural change; every other add and
//     remove, and clear (even of an empty list), is.
//   - A list iterator is fail-fast through its own expected count, which
//     it keeps in step with the changes it makes itself.
//   - descendingIterator is a list iterator that starts at the end and
//     goes backwards.
//   - reversed() is a view that is itself a LinkedList: its list methods
//     are the reversed list's, its deque methods the reversed deque's.

// LinkedListType is java.util.LinkedList as a static type: a LinkedList, or
// the view LinkedList.reversed() returns, which extends LinkedList in the
// JDK.
type LinkedListType interface {
	List
	Deque
	linkedList()
}

// llNode is a node of a linked list.
type llNode struct {
	item       any
	next, prev *llNode
}

// LinkedList is java.util.LinkedList.
type LinkedList struct {
	absList
	head, tail *llNode
	size       int32
}

var (
	linkedListClass        = jdkClass("java.util.LinkedList", KindClass)
	linkedReverseViewClass = jdkClass("java.util.LinkedList$ReverseOrderLinkedListView", KindClass)
)

func (l *LinkedList) init() *LinkedList {
	l.self = l
	return l
}

// NewLinkedList is `new LinkedList()`.
func NewLinkedList() *LinkedList { return (&LinkedList{}).init() }

// NewLinkedListOf is `new LinkedList(collection)`.
func NewLinkedListOf(c Collection) *LinkedList {
	l := NewLinkedList()
	l.AddAll(c)
	return l
}

func (l *LinkedList) As_LinkedList() *LinkedList { return l }
func (l *LinkedList) Class_() *Class             { return linkedListClass }
func (l *LinkedList) linkedList()                {}

// --- the chain ---

// attachBack, attachFront, attachBefore and detach change the chain and
// the size; whoever calls them counts the change.
func (l *LinkedList) attachBack(e any) {
	n := &llNode{item: e, prev: l.tail}
	if l.tail == nil {
		l.head = n
	} else {
		l.tail.next = n
	}
	l.tail = n
	l.size++
}

func (l *LinkedList) attachFront(e any) {
	n := &llNode{item: e, next: l.head}
	if l.head == nil {
		l.tail = n
	} else {
		l.head.prev = n
	}
	l.head = n
	l.size++
}

// attachBefore links a new node holding e just before at, which is in the
// chain.
func (l *LinkedList) attachBefore(e any, at *llNode) {
	n := &llNode{item: e, next: at, prev: at.prev}
	if at.prev == nil {
		l.head = n
	} else {
		at.prev.next = n
	}
	at.prev = n
	l.size++
}

// detach takes n out of the chain and returns its element.
func (l *LinkedList) detach(n *llNode) any {
	if n.prev == nil {
		l.head = n.next
	} else {
		n.prev.next = n.next
	}
	if n.next == nil {
		l.tail = n.prev
	} else {
		n.next.prev = n.prev
	}
	e := n.item
	n.item, n.next, n.prev = nil, nil, nil
	l.size--
	return e
}

// nodeAt walks from the nearer end to the node at index i, which is in
// range.
func (l *LinkedList) nodeAt(i int32) *llNode {
	if i < l.size>>1 {
		n := l.head
		for ; i > 0; i-- {
			n = n.next
		}
		return n
	}
	n := l.tail
	for i = l.size - 1 - i; i > 0; i-- {
		n = n.prev
	}
	return n
}

func (l *LinkedList) elementIndex(i int32) {
	if i < 0 || i >= l.size {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(i, l.size)))
	}
}

func (l *LinkedList) positionIndex(i int32) {
	if i < 0 || i > l.size {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(i, l.size)))
	}
}

// --- Collection and List ---

func (l *LinkedList) Size() int32 { return l.size }

func (l *LinkedList) GetFirst() any {
	if l.head == nil {
		panic(noSuchElement())
	}
	return l.head.item
}

func (l *LinkedList) GetLast() any {
	if l.tail == nil {
		panic(noSuchElement())
	}
	return l.tail.item
}

func (l *LinkedList) RemoveFirst() any {
	if l.head == nil {
		panic(noSuchElement())
	}
	return l.unlink(l.head)
}

func (l *LinkedList) RemoveLast() any {
	if l.tail == nil {
		panic(noSuchElement())
	}
	return l.unlink(l.tail)
}

// push, append, insert and remove are the counted changes.
func (l *LinkedList) push(e any)   { l.attachFront(e); l.modCount++ }
func (l *LinkedList) append(e any) { l.attachBack(e); l.modCount++ }
func (l *LinkedList) insert(e any, at *llNode) {
	l.attachBefore(e, at)
	l.modCount++
}
func (l *LinkedList) unlink(n *llNode) any {
	e := l.detach(n)
	l.modCount++
	return e
}

func (l *LinkedList) AddFirst(e any) { l.push(e) }
func (l *LinkedList) AddLast(e any)  { l.append(e) }

func (l *LinkedList) Contains(o any) bool { return l.IndexOf(o) >= 0 }

func (l *LinkedList) Add(e any) bool {
	l.append(e)
	return true
}

func (l *LinkedList) Remove(o any) bool {
	for n := l.head; n != nil; n = n.next {
		if eq(o, n.item) {
			l.unlink(n)
			return true
		}
	}
	return false
}

func (l *LinkedList) AddAll(c Collection) bool { return l.AddAllAt(l.size, c) }

func (l *LinkedList) AddAllAt(i int32, c Collection) bool {
	l.positionIndex(i)
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	a := c.ToArray()
	if len(a) == 0 {
		return false
	}
	var at *llNode
	if i < l.size {
		at = l.nodeAt(i)
	}
	for _, e := range a {
		if at == nil {
			l.attachBack(e)
		} else {
			l.attachBefore(e, at)
		}
	}
	// The elements are one change, however many were added.
	l.modCount++
	return true
}

func (l *LinkedList) Clear() {
	for n := l.head; n != nil; {
		next := n.next
		n.item, n.next, n.prev = nil, nil, nil
		n = next
	}
	l.head, l.tail = nil, nil
	l.size = 0
	l.modCount++
}

func (l *LinkedList) Get(i int32) any {
	l.elementIndex(i)
	return l.nodeAt(i).item
}

func (l *LinkedList) Set(i int32, e any) any {
	l.elementIndex(i)
	n := l.nodeAt(i)
	old := n.item
	n.item = e
	return old
}

func (l *LinkedList) AddAt(i int32, e any) {
	l.positionIndex(i)
	if i == l.size {
		l.append(e)
	} else {
		l.insert(e, l.nodeAt(i))
	}
}

func (l *LinkedList) RemoveAt(i int32) any {
	l.elementIndex(i)
	return l.unlink(l.nodeAt(i))
}

func (l *LinkedList) IndexOf(o any) int32 {
	i := int32(0)
	for n := l.head; n != nil; n = n.next {
		if eq(o, n.item) {
			return i
		}
		i++
	}
	return -1
}

func (l *LinkedList) LastIndexOf(o any) int32 {
	i := l.size
	for n := l.tail; n != nil; n = n.prev {
		i--
		if eq(o, n.item) {
			return i
		}
	}
	return -1
}

func (l *LinkedList) ToArray() []any {
	a := make([]any, 0, l.size)
	for n := l.head; n != nil; n = n.next {
		a = append(a, n.item)
	}
	return a
}

// --- Queue and Deque ---

func (l *LinkedList) Peek() any {
	if l.head == nil {
		return nil
	}
	return l.head.item
}

func (l *LinkedList) Element() any    { return l.GetFirst() }
func (l *LinkedList) RemoveHead() any { return l.RemoveFirst() }

func (l *LinkedList) Poll() any {
	if l.head == nil {
		return nil
	}
	return l.unlink(l.head)
}

func (l *LinkedList) Offer(e any) bool { return l.Add(e) }

func (l *LinkedList) OfferFirst(e any) bool {
	l.push(e)
	return true
}

func (l *LinkedList) OfferLast(e any) bool {
	l.append(e)
	return true
}

func (l *LinkedList) PeekFirst() any { return l.Peek() }

func (l *LinkedList) PeekLast() any {
	if l.tail == nil {
		return nil
	}
	return l.tail.item
}

func (l *LinkedList) PollFirst() any { return l.Poll() }

func (l *LinkedList) PollLast() any {
	if l.tail == nil {
		return nil
	}
	return l.unlink(l.tail)
}

func (l *LinkedList) Push(e any) { l.push(e) }
func (l *LinkedList) Pop() any   { return l.RemoveFirst() }

func (l *LinkedList) RemoveFirstOccurrence(o any) bool { return l.Remove(o) }

func (l *LinkedList) RemoveLastOccurrence(o any) bool {
	for n := l.tail; n != nil; n = n.prev {
		if eq(o, n.item) {
			l.unlink(n)
			return true
		}
	}
	return false
}

// --- iterators ---

// llItr is LinkedList.ListItr: next is the node that next() returns (nil
// at the end), last the node that remove and set act on.
type llItr struct {
	l         *LinkedList
	next      *llNode
	last      *llNode
	nextIndex int32
	expected  int32
}

func (l *LinkedList) Iterator() Iterator         { return l.ListIteratorAt(0) }
func (l *LinkedList) ListIterator() ListIterator { return l.ListIteratorAt(0) }

func (l *LinkedList) ListIteratorAt(i int32) ListIterator {
	l.positionIndex(i)
	it := &llItr{l: l, nextIndex: i, expected: l.modCount}
	if i < l.size {
		it.next = l.nodeAt(i)
	}
	return it
}

func (it *llItr) check() {
	if it.l.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *llItr) HasNext() bool        { return it.nextIndex < it.l.size }
func (it *llItr) HasPrevious() bool    { return it.nextIndex > 0 }
func (it *llItr) NextIndex() int32     { return it.nextIndex }
func (it *llItr) PreviousIndex() int32 { return it.nextIndex - 1 }

func (it *llItr) Next() any {
	it.check()
	if !it.HasNext() {
		panic(noSuchElement())
	}
	it.last = it.next
	it.next = it.next.next
	it.nextIndex++
	return it.last.item
}

func (it *llItr) Previous() any {
	it.check()
	if !it.HasPrevious() {
		panic(noSuchElement())
	}
	if it.next == nil {
		it.next = it.l.tail
	} else {
		it.next = it.next.prev
	}
	it.last = it.next
	it.nextIndex--
	return it.last.item
}

func (it *llItr) Remove() {
	it.check()
	if it.last == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	after := it.last.next
	it.l.unlink(it.last)
	if it.next == it.last {
		it.next = after
	} else {
		it.nextIndex--
	}
	it.last = nil
	it.expected++
}

func (it *llItr) Set(e any) {
	if it.last == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.last.item = e
}

func (it *llItr) Add(e any) {
	it.check()
	it.last = nil
	if it.next == nil {
		it.l.append(e)
	} else {
		it.l.insert(e, it.next)
	}
	it.nextIndex++
	it.expected++
}

func (it *llItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	for it.l.modCount == it.expected && it.nextIndex < it.l.size {
		f(it.next.item)
		it.last = it.next
		it.next = it.next.next
		it.nextIndex++
	}
	it.check()
}

// descendingItr is LinkedList.DescendingIterator: a list iterator that
// starts at the end, turned round.
type descendingItr struct{ it *llItr }

func (l *LinkedList) DescendingIterator() Iterator {
	return &descendingItr{it: l.ListIteratorAt(l.size).(*llItr)}
}

func (d *descendingItr) HasNext() bool { return d.it.HasPrevious() }
func (d *descendingItr) Next() any     { return d.it.Previous() }
func (d *descendingItr) Remove()       { d.it.Remove() }

// Stream is stream(): the nodes are followed from the first as it was when
// the terminal operation first asked, at most as many as the list then
// held; a node taken out of the list on the way ends the walk early; and
// the walk ends in a ConcurrentModificationException if the list changed.
func (l *LinkedList) Stream() *Stream {
	var at *llNode
	var left, mc int32
	bound := false
	bind := func() {
		if !bound {
			bound = true
			at, left, mc = l.head, l.size, l.modCount
		}
	}
	st := newStream(func() (any, bool) {
		bind()
		if left > 0 && at != nil {
			e := at.item
			at = at.next
			left--
			return e, true
		}
		if l.modCount != mc {
			panic(newConcurrentModification())
		}
		return nil, false
	}, sizeLazy)
	st.lazySize = func() int64 {
		bind()
		return int64(left)
	}
	return st
}

// --- reversed() ---

// linkedReverse is LinkedList.ReverseOrderLinkedListView: a LinkedList that
// is a view of another, back to front. Its list methods are those of the
// reversed list view, its deque methods those of the reversed deque view.
type linkedReverse struct {
	list   *LinkedList
	rlist  List
	rdeque Deque
}

func (l *LinkedList) Reversed() List { return l.ReversedLinked() }

// ReversedLinked is reversed() with its static type, LinkedList.
func (l *LinkedList) ReversedLinked() LinkedListType {
	return &linkedReverse{list: l, rlist: reverseOrderListOf(l, true), rdeque: DequeReversed(l)}
}

// LinkedListReversed is reversed() of something typed LinkedList: of a
// reversed view, the list it views.
func LinkedListReversed(l LinkedListType) LinkedListType {
	if r, ok := l.(*linkedReverse); ok {
		return r.list
	}
	return l.(*LinkedList).ReversedLinked()
}

func (r *linkedReverse) Class_() *Class { return linkedReverseViewClass }
func (r *linkedReverse) linkedList()    {}

// removeRange completes listCore; the reversed list view refuses it.
func (r *linkedReverse) removeRange(from, to int32) { r.rlist.(listCore).removeRange(from, to) }

// The List and Collection methods.

func (r *linkedReverse) ToString() string                    { return r.rlist.ToString() }
func (r *linkedReverse) RetainAll(c Collection) bool         { return r.rlist.RetainAll(c) }
func (r *linkedReverse) RemoveAll(c Collection) bool         { return r.rlist.RemoveAll(c) }
func (r *linkedReverse) ContainsAll(c Collection) bool       { return r.rlist.ContainsAll(c) }
func (r *linkedReverse) IsEmpty() bool                       { return r.rlist.IsEmpty() }
func (r *linkedReverse) Stream() *Stream                     { return r.rlist.Stream() }
func (r *linkedReverse) RemoveIf(p Predicate) bool           { return r.rlist.RemoveIf(p) }
func (r *linkedReverse) ForEach(f Consumer)                  { r.rlist.ForEach(f) }
func (r *linkedReverse) Iterator() Iterator                  { return r.rlist.Iterator() }
func (r *linkedReverse) HashCode() int32                     { return r.rlist.HashCode() }
func (r *linkedReverse) Equals(o any) bool                   { return r.rlist.Equals(o) }
func (r *linkedReverse) SubList(from, to int32) List         { return r.rlist.SubList(from, to) }
func (r *linkedReverse) ListIterator() ListIterator          { return r.rlist.ListIterator() }
func (r *linkedReverse) ListIteratorAt(i int32) ListIterator { return r.rlist.ListIteratorAt(i) }
func (r *linkedReverse) Sort(c Comparator)                   { r.rlist.Sort(c) }
func (r *linkedReverse) ReplaceAll(op UnaryOperator)         { r.rlist.ReplaceAll(op) }
func (r *linkedReverse) Reversed() List                      { return r.list }
func (r *linkedReverse) ToArray() []any                      { return r.rlist.ToArray() }
func (r *linkedReverse) LastIndexOf(o any) int32             { return r.rlist.LastIndexOf(o) }
func (r *linkedReverse) IndexOf(o any) int32                 { return r.rlist.IndexOf(o) }
func (r *linkedReverse) RemoveAt(i int32) any                { return r.rlist.RemoveAt(i) }
func (r *linkedReverse) AddAt(i int32, e any)                { r.rlist.AddAt(i, e) }
func (r *linkedReverse) Set(i int32, e any) any              { return r.rlist.Set(i, e) }
func (r *linkedReverse) Get(i int32) any                     { return r.rlist.Get(i) }
func (r *linkedReverse) Clear()                              { r.rlist.Clear() }
func (r *linkedReverse) AddAllAt(i int32, c Collection) bool { return r.rlist.AddAllAt(i, c) }
func (r *linkedReverse) AddAll(c Collection) bool            { return r.rlist.AddAll(c) }
func (r *linkedReverse) Remove(o any) bool                   { return r.rlist.Remove(o) }
func (r *linkedReverse) Add(e any) bool                      { return r.rlist.Add(e) }
func (r *linkedReverse) Contains(o any) bool                 { return r.rlist.Contains(o) }
func (r *linkedReverse) Size() int32                         { return r.rlist.Size() }

// The Deque and Queue methods.

func (r *linkedReverse) DescendingIterator() Iterator { return r.rdeque.DescendingIterator() }
func (r *linkedReverse) RemoveLastOccurrence(o any) bool {
	return DequeRemoveLastOccurrence(r.rdeque, o)
}
func (r *linkedReverse) RemoveFirstOccurrence(o any) bool {
	return DequeRemoveFirstOccurrence(r.rdeque, o)
}
func (r *linkedReverse) Pop() any              { return r.rdeque.Pop() }
func (r *linkedReverse) Push(e any)            { r.rdeque.Push(e) }
func (r *linkedReverse) PollLast() any         { return r.rdeque.PollLast() }
func (r *linkedReverse) PollFirst() any        { return r.rdeque.PollFirst() }
func (r *linkedReverse) PeekLast() any         { return r.rdeque.PeekLast() }
func (r *linkedReverse) PeekFirst() any        { return r.rdeque.PeekFirst() }
func (r *linkedReverse) OfferLast(e any) bool  { return r.rdeque.OfferLast(e) }
func (r *linkedReverse) OfferFirst(e any) bool { return r.rdeque.OfferFirst(e) }
func (r *linkedReverse) Offer(e any) bool      { return r.rdeque.Offer(e) }
func (r *linkedReverse) RemoveHead() any       { return r.rdeque.RemoveHead() }
func (r *linkedReverse) Poll() any             { return r.rdeque.Poll() }
func (r *linkedReverse) Element() any          { return r.rdeque.Element() }
func (r *linkedReverse) Peek() any             { return r.rdeque.Peek() }
func (r *linkedReverse) AddLast(e any)         { r.rdeque.AddLast(e) }
func (r *linkedReverse) AddFirst(e any)        { r.rdeque.AddFirst(e) }
func (r *linkedReverse) GetLast() any          { return r.rdeque.GetLast() }
func (r *linkedReverse) GetFirst() any         { return r.rdeque.GetFirst() }
func (r *linkedReverse) RemoveLast() any       { return r.rdeque.RemoveLast() }
func (r *linkedReverse) RemoveFirst() any      { return r.rdeque.RemoveFirst() }
