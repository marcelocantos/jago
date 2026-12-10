// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// ArrayDeque's storage, kept from the list runtime before the lists
// were rewritten on the JDK's structure (D55). The generator for the
// queues (family 4) holds it to the JVM.

var arrayDequeClass = jdkClass("java.util.ArrayDeque", KindClass)

// dequeBase is the storage and behaviour shared by the list classes.
type dequeBase struct {
	elems     []any
	modCount  int32
	fixedSize bool // Arrays.asList: set is allowed, resizing is not
	immutable bool
	noNulls   bool // List.of: null arguments to queries throw
	class     *Class
	self      Collection
}

func (l *dequeBase) Class_() *Class { return l.class }
func (l *dequeBase) Size() int32    { return int32(len(l.elems)) }
func (l *dequeBase) IsEmpty() bool  { return len(l.elems) == 0 }

func (l *dequeBase) mutable() {
	if l.immutable {
		panic(unsupported())
	}
}

func (l *dequeBase) resizable() {
	if l.immutable || l.fixedSize {
		panic(unsupported())
	}
}

func (l *dequeBase) query(o any) {
	if l.noNulls && o == nil {
		panic(NewNullPointerException(NullString))
	}
}

func (l *dequeBase) index(i int32) {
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

func (l *dequeBase) Get(i int32) any {
	l.index(i)
	return l.elems[i]
}

func (l *dequeBase) Set(i int32, e any) any {
	l.mutable()
	l.index(i)
	old := l.elems[i]
	l.elems[i] = e
	return old
}

func (l *dequeBase) Add(e any) bool {
	l.resizable()
	l.modCount++
	l.elems = append(l.elems, e)
	return true
}

func (l *dequeBase) AddAt(i int32, e any) {
	l.resizable()
	if i < 0 || int(i) > len(l.elems) {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: " + IntToString(int32(len(l.elems)))))
	}
	l.modCount++
	l.elems = append(l.elems, nil)
	copy(l.elems[i+1:], l.elems[i:])
	l.elems[i] = e
}

func (l *dequeBase) AddAll(c Collection) bool {
	l.resizable()
	if c == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.Collection.toArray()\" because \"c\" is null"))
	}
	add := c.ToArray()
	l.modCount++
	l.elems = append(l.elems, add...)
	return len(add) > 0
}

func (l *dequeBase) AddAllAt(i int32, c Collection) bool {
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

func (l *dequeBase) RemoveAt(i int32) any {
	l.resizable()
	l.index(i)
	old := l.elems[i]
	l.modCount++
	copy(l.elems[i:], l.elems[i+1:])
	l.elems[len(l.elems)-1] = nil
	l.elems = l.elems[:len(l.elems)-1]
	return old
}

func (l *dequeBase) IndexOf(o any) int32 {
	l.query(o)
	for i, e := range l.elems {
		if ObjectsEquals(o, e) {
			return int32(i)
		}
	}
	return -1
}

func (l *dequeBase) LastIndexOf(o any) int32 {
	l.query(o)
	for i := len(l.elems) - 1; i >= 0; i-- {
		if ObjectsEquals(o, l.elems[i]) {
			return int32(i)
		}
	}
	return -1
}

func (l *dequeBase) Contains(o any) bool { return l.IndexOf(o) >= 0 }

func (l *dequeBase) Remove(o any) bool {
	l.resizable()
	i := l.IndexOf(o)
	if i < 0 {
		return false
	}
	l.RemoveAt(i)
	return true
}

func (l *dequeBase) Clear() {
	l.resizable()
	l.modCount++
	l.elems = nil
}

func (l *dequeBase) ContainsAll(c Collection) bool { return containsAll(l.self, c) }

func (l *dequeBase) filter(keep func(any) bool) bool {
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

func (l *dequeBase) RemoveAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return l.filter(func(e any) bool { return !c.Contains(e) })
}

func (l *dequeBase) RetainAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return l.filter(func(e any) bool { return c.Contains(e) })
}

func (l *dequeBase) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	if l.immutable {
		panic(unsupported())
	}
	return l.filter(func(e any) bool { return !p(e) })
}

func (l *dequeBase) ToArray() []any { return append([]any{}, l.elems...) }

func (l *dequeBase) Stream() *Stream { return streamOfIterable(l.self) }

func (l *dequeBase) ForEach(f Consumer) {
	needFn(f == nil)
	mc := l.modCount
	for i := 0; i < len(l.elems) && l.modCount == mc; i++ {
		f(l.elems[i])
	}
	if l.modCount != mc {
		panic(newConcurrentModification())
	}
}

func (l *dequeBase) ToString() string  { return collectionToString(l.self) }

func (l *dequeBase) Sort(c Comparator) {
	l.mutable()
	mc := l.modCount
	sortStable(l.elems, c)
	if l.modCount != mc {
		panic(newConcurrentModification())
	}
	l.modCount++
}

func (l *dequeBase) ReplaceAll(op UnaryOperator) {
	needFn(op == nil)
	l.mutable()
	for i := range l.elems {
		l.elems[i] = op(l.elems[i])
	}
}

func (l *dequeBase) GetFirst() any {
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[0]
}

func (l *dequeBase) GetLast() any {
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.elems[len(l.elems)-1]
}

func (l *dequeBase) RemoveFirst() any {
	l.resizable()
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(0)
}

func (l *dequeBase) RemoveLast() any {
	l.resizable()
	if len(l.elems) == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.RemoveAt(int32(len(l.elems) - 1))
}

func (l *dequeBase) AddFirst(e any) { l.AddAt(0, e) }
func (l *dequeBase) AddLast(e any)  { l.Add(e) }

// Reversed is List.reversed(): a view that reads and writes through.

// dequeIterList is what the list iterators need of a list: a dequeBase, or a
// view.
type dequeIterList interface {
	Size() int32
	Get(i int32) any
	Set(i int32, e any) any
	AddAt(i int32, e any)
	RemoveAt(i int32) any
	dequeModCnt() int32
	// noResize is set for an immutable or fixed-size list: Iterator.remove
	// is unsupported.
	noResize() bool
}

func (l *dequeBase) dequeModCnt() int32  { return l.modCount }
func (l *dequeBase) noResize() bool { return l.immutable || l.fixedSize }

// dequeIter is ArrayList.Itr: fail-fast on next and remove.
type dequeIter struct {
	l        dequeIterList
	cursor   int
	last     int
	expected int32
}

func (l *dequeBase) Iterator() Iterator {
	return &dequeIter{l: l, last: -1, expected: l.modCount}
}

func (it *dequeIter) HasNext() bool { return it.cursor != int(it.l.Size()) }

func (it *dequeIter) check() {
	if it.l.dequeModCnt() != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *dequeIter) Next() any {
	it.check()
	if it.cursor >= int(it.l.Size()) {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.last = it.cursor
	it.cursor++
	return it.l.Get(int32(it.last))
}

func (it *dequeIter) Remove() {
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
	it.expected = it.l.dequeModCnt()
}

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

func (l *dequeBase) Push(e any)            { l.AddAt(0, e) }
func (l *dequeBase) Pop() any              { return l.RemoveFirst() }
func (l *dequeBase) Offer(e any) bool      { return l.Add(e) }
func (l *dequeBase) OfferFirst(e any) bool { l.AddAt(0, e); return true }
func (l *dequeBase) OfferLast(e any) bool  { return l.Add(e) }
func (l *dequeBase) Element() any          { return l.GetFirst() }
func (l *dequeBase) RemoveHead() any       { return l.RemoveFirst() }
func (l *dequeBase) Peek() any             { return l.PeekFirst() }
func (l *dequeBase) Poll() any             { return l.PollFirst() }

func (l *dequeBase) PeekFirst() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.elems[0]
}

func (l *dequeBase) PeekLast() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.elems[len(l.elems)-1]
}

func (l *dequeBase) PollFirst() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.RemoveAt(0)
}

func (l *dequeBase) PollLast() any {
	if len(l.elems) == 0 {
		return nil
	}
	return l.RemoveAt(int32(len(l.elems) - 1))
}

func (l *dequeBase) DescendingIterator() Iterator {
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
type ArrayDeque struct{ dequeBase }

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

func (d *ArrayDeque) Add(e any) bool        { return d.dequeBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) AddLast(e any)         { d.dequeBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) AddFirst(e any)        { d.dequeBase.AddAt(0, nonNullArg(e)) }
func (d *ArrayDeque) Push(e any)            { d.dequeBase.AddAt(0, nonNullArg(e)) }
func (d *ArrayDeque) Offer(e any) bool      { return d.dequeBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) OfferLast(e any) bool  { return d.dequeBase.Add(nonNullArg(e)) }
func (d *ArrayDeque) OfferFirst(e any) bool { d.dequeBase.AddAt(0, nonNullArg(e)); return true }
func (d *ArrayDeque) Equals(o any) bool     { return o == any(d) }
func (d *ArrayDeque) HashCode() int32       { return identityHash(d) }
func (d *ArrayDeque) ToString() string      { return collectionToString(d) }
func (d *ArrayDeque) Stream() *Stream       { return streamOfIterable(d) }
func (d *ArrayDeque) ContainsAll(c Collection) bool {
	return containsAll(d, c)
}

