// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	linkedListClass        = jdkClass("java.util.LinkedList", KindClass)
	linkedListReverseClass = jdkClass("java.util.LinkedList$ReverseOrderLinkedListView", KindClass)
)

// LinkedListType is java.util.LinkedList as a static type: a LinkedList,
// or the view LinkedList.reversed() returns, which extends LinkedList in
// the JDK.
type LinkedListType interface {
	List
	Deque
	isLinkedList()
}

type llNode struct {
	item       any
	prev, next *llNode
}

// LinkedList is java.util.LinkedList: a doubly linked list, so that its
// list iterator holds nodes as the JDK's does.
type LinkedList struct {
	absList
	size        int32
	first, last *llNode
}

func (*LinkedList) isLinkedList() {}

// NewLinkedList is `new LinkedList<>()`.
func NewLinkedList() *LinkedList {
	l := &LinkedList{}
	l.self = l
	return l
}

// NewLinkedListOf is `new LinkedList<>(Collection)`.
func NewLinkedListOf(c Collection) *LinkedList {
	l := NewLinkedList()
	l.AddAll(c)
	return l
}

// As_LinkedList is the instanceof LinkedList test.
func (l *LinkedList) As_LinkedList() *LinkedList { return l }

func (l *LinkedList) Class_() *Class { return linkedListClass }
func (l *LinkedList) Size() int32    { return l.size }

func (l *LinkedList) linkFirst(e any) {
	f := l.first
	n := &llNode{item: e, next: f}
	l.first = n
	if f == nil {
		l.last = n
	} else {
		f.prev = n
	}
	l.size++
	l.modCount++
}

func (l *LinkedList) linkLast(e any) {
	last := l.last
	n := &llNode{item: e, prev: last}
	l.last = n
	if last == nil {
		l.first = n
	} else {
		last.next = n
	}
	l.size++
	l.modCount++
}

func (l *LinkedList) linkBefore(e any, succ *llNode) {
	pred := succ.prev
	n := &llNode{item: e, prev: pred, next: succ}
	succ.prev = n
	if pred == nil {
		l.first = n
	} else {
		pred.next = n
	}
	l.size++
	l.modCount++
}

func (l *LinkedList) unlink(x *llNode) any {
	e := x.item
	next, prev := x.next, x.prev
	if prev == nil {
		l.first = next
	} else {
		prev.next = next
		x.prev = nil
	}
	if next == nil {
		l.last = prev
	} else {
		next.prev = prev
		x.next = nil
	}
	x.item = nil
	l.size--
	l.modCount++
	return e
}

func (l *LinkedList) GetFirst() any {
	if l.first == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.first.item
}

func (l *LinkedList) GetLast() any {
	if l.last == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.last.item
}

func (l *LinkedList) RemoveFirst() any {
	if l.first == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.unlink(l.first)
}

func (l *LinkedList) RemoveLast() any {
	if l.last == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.unlink(l.last)
}

func (l *LinkedList) AddFirst(e any)      { l.linkFirst(e) }
func (l *LinkedList) AddLast(e any)       { l.linkLast(e) }
func (l *LinkedList) Contains(o any) bool { return l.IndexOf(o) >= 0 }
func (l *LinkedList) Add(e any) bool      { l.linkLast(e); return true }

func (l *LinkedList) Remove(o any) bool {
	for x := l.first; x != nil; x = x.next {
		if eq(o, x.item) {
			l.unlink(x)
			return true
		}
	}
	return false
}

func (l *LinkedList) AddAll(c Collection) bool { return l.AddAllAt(l.size, c) }

func (l *LinkedList) AddAllAt(index int32, c Collection) bool {
	l.checkPositionIndex(index)
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	a := c.ToArray()
	if len(a) == 0 {
		return false
	}
	var pred, succ *llNode
	if index == l.size {
		pred = l.last
	} else {
		succ = l.node(index)
		pred = succ.prev
	}
	for _, e := range a {
		n := &llNode{item: e, prev: pred}
		if pred == nil {
			l.first = n
		} else {
			pred.next = n
		}
		pred = n
	}
	if succ == nil {
		l.last = pred
	} else {
		pred.next = succ
		succ.prev = pred
	}
	l.size += int32(len(a))
	l.modCount++
	return true
}

func (l *LinkedList) Clear() {
	for x := l.first; x != nil; {
		next := x.next
		x.item, x.next, x.prev = nil, nil, nil
		x = next
	}
	l.first, l.last = nil, nil
	l.size = 0
	l.modCount++
}

func (l *LinkedList) Get(index int32) any {
	l.checkElementIndex(index)
	return l.node(index).item
}

func (l *LinkedList) Set(index int32, e any) any {
	l.checkElementIndex(index)
	x := l.node(index)
	old := x.item
	x.item = e
	return old
}

func (l *LinkedList) AddAt(index int32, e any) {
	l.checkPositionIndex(index)
	if index == l.size {
		l.linkLast(e)
	} else {
		l.linkBefore(e, l.node(index))
	}
}

func (l *LinkedList) RemoveAt(index int32) any {
	l.checkElementIndex(index)
	return l.unlink(l.node(index))
}

func (l *LinkedList) checkElementIndex(index int32) {
	if !(index >= 0 && index < l.size) {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(index, l.size)))
	}
}

func (l *LinkedList) checkPositionIndex(index int32) {
	if !(index >= 0 && index <= l.size) {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(index, l.size)))
	}
}

func (l *LinkedList) node(index int32) *llNode {
	if index < l.size>>1 {
		x := l.first
		for i := int32(0); i < index; i++ {
			x = x.next
		}
		return x
	}
	x := l.last
	for i := l.size - 1; i > index; i-- {
		x = x.prev
	}
	return x
}

func (l *LinkedList) IndexOf(o any) int32 {
	i := int32(0)
	for x := l.first; x != nil; x = x.next {
		if eq(o, x.item) {
			return i
		}
		i++
	}
	return -1
}

func (l *LinkedList) LastIndexOf(o any) int32 {
	i := l.size
	for x := l.last; x != nil; x = x.prev {
		i--
		if eq(o, x.item) {
			return i
		}
	}
	return -1
}

// Queue and Deque.

func (l *LinkedList) Peek() any {
	if l.first == nil {
		return nil
	}
	return l.first.item
}
func (l *LinkedList) Element() any { return l.GetFirst() }
func (l *LinkedList) Poll() any {
	if l.first == nil {
		return nil
	}
	return l.unlink(l.first)
}
func (l *LinkedList) RemoveHead() any       { return l.RemoveFirst() }
func (l *LinkedList) Offer(e any) bool      { return l.Add(e) }
func (l *LinkedList) OfferFirst(e any) bool { l.AddFirst(e); return true }
func (l *LinkedList) OfferLast(e any) bool  { l.AddLast(e); return true }
func (l *LinkedList) PeekFirst() any        { return l.Peek() }
func (l *LinkedList) PeekLast() any {
	if l.last == nil {
		return nil
	}
	return l.last.item
}
func (l *LinkedList) PollFirst() any { return l.Poll() }
func (l *LinkedList) PollLast() any {
	if l.last == nil {
		return nil
	}
	return l.unlink(l.last)
}
func (l *LinkedList) Push(e any)                       { l.AddFirst(e) }
func (l *LinkedList) Pop() any                         { return l.RemoveFirst() }
func (l *LinkedList) RemoveFirstOccurrence(o any) bool { return l.Remove(o) }
func (l *LinkedList) RemoveLastOccurrence(o any) bool {
	for x := l.last; x != nil; x = x.prev {
		if eq(o, x.item) {
			l.unlink(x)
			return true
		}
	}
	return false
}

func (l *LinkedList) Iterator() Iterator         { return l.ListIteratorAt(0) }
func (l *LinkedList) ListIterator() ListIterator { return l.ListIteratorAt(0) }

func (l *LinkedList) ListIteratorAt(index int32) ListIterator {
	l.checkPositionIndex(index)
	it := &llItr{l: l, nextIndex: index, expected: l.modCount}
	if index != l.size {
		it.next = l.node(index)
	}
	return it
}

// DescendingIterator is LinkedList.descendingIterator: a list iterator
// from the end, backwards.
func (l *LinkedList) DescendingIterator() Iterator {
	return &descendingItr{l.ListIteratorAt(l.size)}
}

type descendingItr struct{ it ListIterator }

func (d *descendingItr) HasNext() bool { return d.it.HasPrevious() }
func (d *descendingItr) Next() any     { return d.it.Previous() }
func (d *descendingItr) Remove()       { d.it.Remove() }

func (l *LinkedList) ToArray() []any {
	out := make([]any, 0, max(1, l.size))
	for x := l.first; x != nil; x = x.next {
		out = append(out, x.item)
	}
	return out
}

// Reversed is LinkedList.reversed().
func (l *LinkedList) Reversed() List { return l.ReversedLinked() }

// ReversedLinked is LinkedList.reversed() with its static type.
func (l *LinkedList) ReversedLinked() LinkedListType {
	return &linkedReverse{list: l, rlist: reverseOrderListOf(l, true)}
}

// llItr is LinkedList.ListItr.
type llItr struct {
	l            *LinkedList
	lastReturned *llNode
	next         *llNode
	nextIndex    int32
	expected     int32
}

func (it *llItr) check() {
	if it.l.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *llItr) HasNext() bool { return it.nextIndex < it.l.size }

func (it *llItr) Next() any {
	it.check()
	if !it.HasNext() {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.lastReturned = it.next
	it.next = it.next.next
	it.nextIndex++
	return it.lastReturned.item
}

func (it *llItr) HasPrevious() bool { return it.nextIndex > 0 }

func (it *llItr) Previous() any {
	it.check()
	if !it.HasPrevious() {
		panic(New0((*NoSuchElementException).Init0))
	}
	if it.next == nil {
		it.next = it.l.last
	} else {
		it.next = it.next.prev
	}
	it.lastReturned = it.next
	it.nextIndex--
	return it.lastReturned.item
}

func (it *llItr) NextIndex() int32     { return it.nextIndex }
func (it *llItr) PreviousIndex() int32 { return it.nextIndex - 1 }

func (it *llItr) Remove() {
	it.check()
	if it.lastReturned == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	lastNext := it.lastReturned.next
	it.l.unlink(it.lastReturned)
	if it.next == it.lastReturned {
		it.next = lastNext
	} else {
		it.nextIndex--
	}
	it.lastReturned = nil
	it.expected++
}

func (it *llItr) Set(e any) {
	if it.lastReturned == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	it.lastReturned.item = e
}

func (it *llItr) Add(e any) {
	it.check()
	it.lastReturned = nil
	if it.next == nil {
		it.l.linkLast(e)
	} else {
		it.l.linkBefore(e, it.next)
	}
	it.nextIndex++
	it.expected++
}

func (it *llItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	for it.l.modCount == it.expected && it.nextIndex < it.l.size {
		f(it.next.item)
		it.lastReturned = it.next
		it.next = it.next.next
		it.nextIndex++
	}
	it.check()
}

// linkedReverse is LinkedList.ReverseOrderLinkedListView: the list
// methods go to a ReverseOrderListView of the list, the first and last
// ones to the list's opposite ends, the deque ones to a reversed deque.
type linkedReverse struct {
	list  *LinkedList
	rlist List
}

func (*linkedReverse) isLinkedList() {}

func (r *linkedReverse) rdeque() Deque                 { return DequeReversed(r.list) }
func (r *linkedReverse) Class_() *Class                { return linkedListReverseClass }
func (r *linkedReverse) ToString() string              { return r.rlist.ToString() }
func (r *linkedReverse) RetainAll(c Collection) bool   { return r.rlist.RetainAll(c) }
func (r *linkedReverse) RemoveAll(c Collection) bool   { return r.rlist.RemoveAll(c) }
func (r *linkedReverse) ContainsAll(c Collection) bool { return r.rlist.ContainsAll(c) }
func (r *linkedReverse) IsEmpty() bool                 { return r.rlist.IsEmpty() }
func (r *linkedReverse) Stream() *Stream               { return r.rlist.Stream() }
func (r *linkedReverse) RemoveIf(p Predicate) bool     { return r.rlist.RemoveIf(p) }
func (r *linkedReverse) ForEach(f Consumer)            { r.rlist.ForEach(f) }
func (r *linkedReverse) Iterator() Iterator            { return r.rlist.Iterator() }
func (r *linkedReverse) HashCode() int32               { return r.rlist.HashCode() }
func (r *linkedReverse) Equals(o any) bool             { return r.rlist.Equals(o) }
func (r *linkedReverse) SubList(from, to int32) List   { return r.rlist.SubList(from, to) }
func (r *linkedReverse) ListIterator() ListIterator    { return r.rlist.ListIterator() }
func (r *linkedReverse) ListIteratorAt(i int32) ListIterator {
	return r.rlist.(listCore).ListIteratorAt(i)
}
func (r *linkedReverse) Sort(c Comparator)            { r.rlist.Sort(c) }
func (r *linkedReverse) ReplaceAll(op UnaryOperator)  { r.rlist.ReplaceAll(op) }
func (r *linkedReverse) Reversed() List               { return r.list }
func (r *linkedReverse) ToArray() []any               { return r.rlist.ToArray() }
func (r *linkedReverse) DescendingIterator() Iterator { return r.rdeque().DescendingIterator() }
func (r *linkedReverse) RemoveLastOccurrence(o any) bool {
	return DequeRemoveLastOccurrence(r.rdeque(), o)
}
func (r *linkedReverse) RemoveFirstOccurrence(o any) bool {
	return DequeRemoveFirstOccurrence(r.rdeque(), o)
}
func (r *linkedReverse) Pop() any                            { return r.rdeque().Pop() }
func (r *linkedReverse) Push(e any)                          { r.rdeque().Push(e) }
func (r *linkedReverse) PollLast() any                       { return r.rdeque().PollLast() }
func (r *linkedReverse) PollFirst() any                      { return r.rdeque().PollFirst() }
func (r *linkedReverse) PeekLast() any                       { return r.rdeque().PeekLast() }
func (r *linkedReverse) PeekFirst() any                      { return r.rdeque().PeekFirst() }
func (r *linkedReverse) OfferLast(e any) bool                { return r.rdeque().OfferLast(e) }
func (r *linkedReverse) OfferFirst(e any) bool               { return r.rdeque().OfferFirst(e) }
func (r *linkedReverse) Offer(e any) bool                    { return r.rdeque().Offer(e) }
func (r *linkedReverse) RemoveHead() any                     { return r.rdeque().RemoveHead() }
func (r *linkedReverse) Poll() any                           { return r.rdeque().Poll() }
func (r *linkedReverse) Element() any                        { return r.rdeque().Element() }
func (r *linkedReverse) Peek() any                           { return r.rdeque().Peek() }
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
func (r *linkedReverse) AddLast(e any)                       { r.list.AddFirst(e) }
func (r *linkedReverse) AddFirst(e any)                      { r.list.AddLast(e) }
func (r *linkedReverse) GetLast() any                        { return r.list.GetFirst() }
func (r *linkedReverse) GetFirst() any                       { return r.list.GetLast() }
func (r *linkedReverse) RemoveLast() any                     { return r.list.RemoveFirst() }
func (r *linkedReverse) RemoveFirst() any                    { return r.list.RemoveLast() }
func (r *linkedReverse) removeRange(from, to int32)          { r.rlist.(listCore).removeRange(from, to) }

// LinkedListReversed is LinkedList.reversed() on a receiver typed
// LinkedList: a LinkedList's reversed view, or the list a view reverses.
func LinkedListReversed(l LinkedListType) LinkedListType {
	switch v := l.(type) {
	case *LinkedList:
		return v.ReversedLinked()
	case *linkedReverse:
		return v.list
	}
	panic(NewNullPointerException(NullString))
}
