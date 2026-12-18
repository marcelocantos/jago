// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.ArrayDeque, Deque and Queue (🎯T36, D-lists).
//
// Clean-room: ArrayDeque is written from the JSR-166 original of
// ArrayDeque.java (src/main/java/util/ArrayDeque.java of the JSR-166
// project, read from the GitHub mirror kabutz/jsr166), whose header reads
// "Written by Josh Bloch of Google Inc. and released to the public domain,
// as explained at http://creativecommons.org/publicdomain/zero/1.0/" and
// whose project page (gee.cs.oswego.edu/dl/concurrency-interest) says that
// the sources of all classes the JSR-166 group originated are released to
// the public domain; both were read before the file was used. What a
// program can see of an ArrayDeque depends on its circular array (an
// iterator notices a change only when it meets a slot that is null, and a
// delete moves whichever side is shorter), so the array, its growth and
// the order of its operations are the original's, written afresh in Go
// with names of its own, and checked against JDK 21 by the generator
// `queues` and by scripts/listsprobe, which reads the array, the head and
// the tail of a deque by reflection after each operation of a script.
// Not opened: OpenJDK's source (lib/src.zip or any JDK .java file, local
// or online), GPL forks of it, and the bodies of the Go files this one
// replaces.
//
// Where the original differs from JDK 21 in what a program sees, JDK 21
// is the reference (and the probe is what showed it).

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

var (
	arrayDequeClass     = jdkClass("java.util.ArrayDeque", KindClass)
	deqIteratorClass    = jdkClass("java.util.ArrayDeque$DeqIterator", KindClass)
	deqDescendingClass  = jdkClass("java.util.ArrayDeque$DescendingIterator", KindClass)
	arrayDequeMaxLength = int32(1<<31 - 1 - 8)
)

// ArrayDeque is java.util.ArrayDeque: a circular array that always has a
// free slot at back. Every slot outside the deque is nil; front == back
// means the deque is empty.
type ArrayDeque struct {
	Object
	slots       []any
	front, back int32
}

func (d *ArrayDeque) init() *ArrayDeque {
	d.SetSelf(d)
	return d
}

// NewArrayDeque is `new ArrayDeque()`: room for 16.
func NewArrayDeque() *ArrayDeque {
	return (&ArrayDeque{slots: make([]any, 16+1)}).init()
}

// NewArrayDequeCap is `new ArrayDeque(n)`: room for n.
func NewArrayDequeCap(n int32) *ArrayDeque {
	room := int32(1)
	switch {
	case n == 1<<31-1:
		room = n
	case n >= 1:
		room = n + 1
	}
	return (&ArrayDeque{slots: make([]any, room)}).init()
}

// NewArrayDequeOf is `new ArrayDeque(collection)`.
func NewArrayDequeOf(c Collection) *ArrayDeque {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	d := NewArrayDequeCap(c.Size())
	d.addEach(c)
	return d
}

func (d *ArrayDeque) As_ArrayDeque() *ArrayDeque { return d }
func (d *ArrayDeque) Class_() *Class             { return arrayDequeClass }

// --- circular arithmetic ---

// ringNext and ringPrev step an index round a circle of n slots.
func ringNext(i, n int32) int32 {
	if i++; i >= n {
		i = 0
	}
	return i
}

func ringPrev(i, n int32) int32 {
	if i--; i < 0 {
		i = n - 1
	}
	return i
}

// gap is the distance from j on to i round n slots (0 when they are
// equal).
func gap(i, j, n int32) int32 {
	if i -= j; i < 0 {
		i += n
	}
	return i
}

// liveSlot is the element in slot i; a deque that an invalid iterator
// use has corrupted can have a nil one, which is the exception.
func liveSlot(es []any, i int32) any {
	e := es[i]
	if e == nil {
		panic(newConcurrentModification())
	}
	return e
}

func nullElement() Throwable { return NewNullPointerException(NullString) }

// --- growth ---

// makeRoom enlarges the array by at least needed slots: doubled (plus two)
// when under 64, else by half.
func (d *ArrayDeque) makeRoom(needed int32) {
	old := int32(len(d.slots))
	jump := old >> 1
	if old < 64 {
		jump = old + 2
	}
	var n int32
	if jump < needed || int64(old)+int64(jump) > int64(arrayDequeMaxLength) {
		n = d.roomFor(needed, jump)
	} else {
		n = old + jump
	}
	es := make([]any, n)
	copy(es, d.slots)
	d.slots = es
	// front == back is empty or full; a full deque that wrapped must move
	// the part from front to the old end of the array to the new end.
	if d.back < d.front || (d.back == d.front && es[d.front] != nil) {
		space := n - old
		copy(es[d.front+space:], es[d.front:old])
		clear(es[d.front : d.front+space])
		d.front += space
	}
}

// roomFor is the new length for the edge cases of makeRoom: a jump that
// is too small for what is needed, or past the largest array.
func (d *ArrayDeque) roomFor(needed, jump int32) int32 {
	old := int32(len(d.slots))
	if min := int64(old) + int64(needed); min > int64(arrayDequeMaxLength) {
		if min > 1<<31-1 {
			panic(NewIllegalStateException("Sorry, deque too big"))
		}
		return 1<<31 - 1
	}
	if needed > jump {
		return old + needed
	}
	if int64(old)+int64(jump) < int64(arrayDequeMaxLength) {
		return old + jump
	}
	return arrayDequeMaxLength
}

// --- the four basic operations ---

func (d *ArrayDeque) AddFirst(e any) {
	if e == nil {
		panic(nullElement())
	}
	d.front = ringPrev(d.front, int32(len(d.slots)))
	d.slots[d.front] = e
	if d.front == d.back {
		d.makeRoom(1)
	}
}

func (d *ArrayDeque) AddLast(e any) {
	if e == nil {
		panic(nullElement())
	}
	d.slots[d.back] = e
	d.back = ringNext(d.back, int32(len(d.slots)))
	if d.front == d.back {
		d.makeRoom(1)
	}
}

func (d *ArrayDeque) PollFirst() any {
	e := d.slots[d.front]
	if e != nil {
		d.slots[d.front] = nil
		d.front = ringNext(d.front, int32(len(d.slots)))
	}
	return e
}

func (d *ArrayDeque) PollLast() any {
	t := ringPrev(d.back, int32(len(d.slots)))
	e := d.slots[t]
	if e != nil {
		d.back = t
		d.slots[t] = nil
	}
	return e
}

// addEach adds c's elements at the back, as c's forEach gives them.
func (d *ArrayDeque) addEach(c Collection) {
	c.ForEach(func(e any) { d.AddLast(e) })
}

func (d *ArrayDeque) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	s := d.Size()
	if needed := s + c.Size() + 1 - int32(len(d.slots)); needed > 0 {
		d.makeRoom(needed)
	}
	d.addEach(c)
	return d.Size() > s
}

func (d *ArrayDeque) OfferFirst(e any) bool {
	d.AddFirst(e)
	return true
}

func (d *ArrayDeque) OfferLast(e any) bool {
	d.AddLast(e)
	return true
}

func (d *ArrayDeque) RemoveFirst() any {
	e := d.PollFirst()
	if e == nil {
		panic(noSuchElement())
	}
	return e
}

func (d *ArrayDeque) RemoveLast() any {
	e := d.PollLast()
	if e == nil {
		panic(noSuchElement())
	}
	return e
}

func (d *ArrayDeque) GetFirst() any {
	e := d.slots[d.front]
	if e == nil {
		panic(noSuchElement())
	}
	return e
}

func (d *ArrayDeque) GetLast() any {
	e := d.slots[ringPrev(d.back, int32(len(d.slots)))]
	if e == nil {
		panic(noSuchElement())
	}
	return e
}

func (d *ArrayDeque) PeekFirst() any { return d.slots[d.front] }

func (d *ArrayDeque) PeekLast() any {
	return d.slots[ringPrev(d.back, int32(len(d.slots)))]
}

// each calls f for each slot from front round to back; f says whether to
// stop.
func (d *ArrayDeque) each(f func(i int32) (stop bool)) {
	es := d.slots
	i, end := d.front, d.back
	to := end
	if i > end {
		to = int32(len(es))
	}
	for {
		for ; i < to; i++ {
			if f(i) {
				return
			}
		}
		if to == end {
			return
		}
		i, to = 0, end
	}
}

func (d *ArrayDeque) RemoveFirstOccurrence(o any) bool {
	if o == nil {
		return false
	}
	found := false
	es := d.slots
	d.each(func(i int32) bool {
		if Equals(o, es[i]) {
			d.deleteAt(i)
			found = true
		}
		return found
	})
	return found
}

func (d *ArrayDeque) RemoveLastOccurrence(o any) bool {
	if o == nil {
		return false
	}
	es := d.slots
	i, end := d.back, d.front
	to := int32(0)
	if i >= end {
		to = end
	}
	for {
		for i--; i > to-1; i-- {
			if Equals(o, es[i]) {
				d.deleteAt(i)
				return true
			}
		}
		if to == end {
			return false
		}
		i, to = int32(len(es)), end
	}
}

// --- the Queue and stack names ---

func (d *ArrayDeque) Add(e any) bool {
	d.AddLast(e)
	return true
}

func (d *ArrayDeque) Offer(e any) bool  { return d.OfferLast(e) }
func (d *ArrayDeque) RemoveHead() any   { return d.RemoveFirst() }
func (d *ArrayDeque) Poll() any         { return d.PollFirst() }
func (d *ArrayDeque) Element() any      { return d.GetFirst() }
func (d *ArrayDeque) Peek() any         { return d.PeekFirst() }
func (d *ArrayDeque) Push(e any)        { d.AddFirst(e) }
func (d *ArrayDeque) Pop() any          { return d.RemoveFirst() }
func (d *ArrayDeque) Remove(o any) bool { return d.RemoveFirstOccurrence(o) }

// deleteAt takes out the element in slot i, moving whichever side of it
// has fewer elements. It reports whether the elements after it moved back
// (towards front), as against those before it forward.
func (d *ArrayDeque) deleteAt(i int32) bool {
	es := d.slots
	n := int32(len(es))
	h, t := d.front, d.back
	before := gap(i, h, n)
	after := gap(t, i, n) - 1
	if before < after {
		if h <= i {
			ArrayCopy(es, h, es, h+1, before)
		} else {
			ArrayCopy(es, 0, es, 1, i)
			es[0] = es[n-1]
			ArrayCopy(es, h, es, h+1, before-(i+1))
		}
		es[h] = nil
		d.front = ringNext(h, n)
		return false
	}
	d.back = ringPrev(t, n)
	if i <= d.back {
		ArrayCopy(es, i+1, es, i, after)
	} else {
		ArrayCopy(es, i+1, es, i, n-(i+1))
		es[n-1] = es[0]
		ArrayCopy(es, 1, es, 0, t-1)
	}
	es[d.back] = nil
	return true
}

// --- Collection ---

func (d *ArrayDeque) Size() int32   { return gap(d.back, d.front, int32(len(d.slots))) }
func (d *ArrayDeque) IsEmpty() bool { return d.front == d.back }

func (d *ArrayDeque) Contains(o any) bool {
	if o == nil {
		return false
	}
	found := false
	es := d.slots
	d.each(func(i int32) bool {
		found = Equals(o, es[i])
		return found
	})
	return found
}

func (d *ArrayDeque) ContainsAll(c Collection) bool { return containsAll(d, c) }

func (d *ArrayDeque) Equals(o any) bool { return Same(o, any(d)) }
func (d *ArrayDeque) HashCode() int32   { return identityHash(d) }
func (d *ArrayDeque) ToString() string  { return collectionToString(d) }

// Stream is stream(), late-binding: the range is the deque's when the
// terminal operation first asks, and the elements are read from the array
// as it was then. A deque whose ends are empty slots by then has been
// changed under the stream: a ConcurrentModificationException. Slots
// emptied after that are read as null.
func (d *ArrayDeque) Stream() *Stream {
	var es []any
	var at, end int32
	bound := false
	bind := func() {
		if !bound {
			bound = true
			es, at, end = d.slots, d.front, d.back
		}
	}
	started := false
	st := newStream(func() (any, bool) {
		bind()
		if at == end {
			return nil, false
		}
		if !started {
			started = true
			if es[at] == nil || es[ringPrev(end, int32(len(es)))] == nil {
				panic(newConcurrentModification())
			}
		}
		e := es[at]
		at = ringNext(at, int32(len(es)))
		return e, true
	}, sizeLazy)
	st.lazySize = func() int64 {
		bind()
		return int64(gap(end, at, int32(len(es))))
	}
	return st
}

func (d *ArrayDeque) Clear() {
	d.clearRange(d.front, d.back)
	d.front, d.back = 0, 0
}

// clearRange nils the slots from i round to end.
func (d *ArrayDeque) clearRange(i, end int32) {
	es := d.slots
	to := end
	if i > end {
		to = int32(len(es))
	}
	for {
		clear(es[i:to])
		if to == end {
			return
		}
		i, to = 0, end
	}
}

// ToArray copies the slots from front round to back, whatever they hold.
func (d *ArrayDeque) ToArray() []any {
	es := d.slots
	if d.front <= d.back {
		return append(make([]any, 0, d.back-d.front), es[d.front:d.back]...)
	}
	a := make([]any, 0, int32(len(es))-d.front+d.back)
	a = append(a, es[d.front:]...)
	return append(a, es[:d.back]...)
}

func (d *ArrayDeque) ForEach(f Consumer) {
	requireNonNull(f == nil)
	es := d.slots
	end := d.back
	i, to := d.front, end
	if i > end {
		to = int32(len(es))
	}
	for {
		for ; i < to; i++ {
			f(es[i])
		}
		if to == end {
			if end != d.back {
				panic(newConcurrentModification())
			}
			return
		}
		i, to = 0, end
	}
}

func (d *ArrayDeque) RemoveIf(p Predicate) bool {
	requireNonNull(p == nil)
	return d.removeWhere(p)
}

func (d *ArrayDeque) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	return d.removeWhere(func(e any) bool { return c.Contains(e) })
}

func (d *ArrayDeque) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	return d.removeWhere(func(e any) bool { return !c.Contains(e) })
}

// removeWhere removes the elements that p accepts. It looks for the first
// with the elements in place; from there it asks p about every one before
// any is removed, then moves the survivors forward with two fingers.
func (d *ArrayDeque) removeWhere(p Predicate) bool {
	es := d.slots
	end := d.back
	i, to := d.front, end
	if i > end {
		to = int32(len(es))
	}
	for {
		for ; i < to; i++ {
			if p(es[i]) {
				return d.removeFrom(p, i)
			}
		}
		if to == end {
			if end != d.back {
				panic(newConcurrentModification())
			}
			return false
		}
		i, to = 0, end
	}
}

// bitset marks the elements to remove, by distance from the first.
type bitset []uint64

func (b bitset) set(i int32)      { b[i>>6] |= 1 << (uint(i) & 63) }
func (b bitset) has(i int32) bool { return b[i>>6]&(1<<(uint(i)&63)) != 0 }

// removeFrom is removeWhere once the element in slot first is known to go.
func (d *ArrayDeque) removeFrom(p Predicate, first int32) bool {
	es := d.slots
	n := int32(len(es))
	end := d.back
	doomed := make(bitset, (gap(end, first, n)+63)>>6)
	doomed.set(0)
	// k is first's distance, not index: slot i is element i-k, and after
	// the wrap k is lowered by n.
	k := first
	i, to := first+1, end
	if i > end {
		to = n
	}
	for {
		for ; i < to; i++ {
			if p(es[i]) {
				doomed.set(i - k)
			}
		}
		if to == end {
			break
		}
		i, to, k = 0, end, k-n
	}
	// Two fingers: i reads, w writes.
	w := first
	i, to, k = first+1, end, first
	if i > end {
		to = n
	}
	for ; ; w = 0 {
		for ; i < to; i++ {
			if !doomed.has(i - k) {
				es[w] = es[i]
				w++
			}
		}
		if to == end {
			break
		}
		for i, to, k = 0, end, k-n; i < to && w < n; i++ {
			if !doomed.has(i - k) {
				es[w] = es[i]
				w++
			}
		}
		if i >= to {
			if w == n {
				w = 0
			}
			break
		}
	}
	if end != d.back {
		panic(newConcurrentModification())
	}
	d.back = w
	d.clearRange(w, end)
	return true
}

// --- iterators ---

// deqItr is ArrayDeque.DeqIterator, and, with desc set,
// ArrayDeque.DescendingIterator: cursor is the slot of the element that
// ringNext() returns, remaining how many are left to return, last the slot
// that remove() deletes.
type deqItr struct {
	d         *ArrayDeque
	desc      bool
	cursor    int32
	remaining int32
	last      int32
}

func (d *ArrayDeque) Iterator() Iterator {
	return &deqItr{d: d, cursor: d.front, remaining: d.Size(), last: -1}
}

func (d *ArrayDeque) DescendingIterator() Iterator {
	n := int32(len(d.slots))
	it := &deqItr{d: d, desc: true, remaining: 0, last: -1}
	it.remaining = d.Size()
	it.cursor = ringPrev(d.back, n)
	return it
}

func (it *deqItr) Class_() *Class {
	if it.desc {
		return deqDescendingClass
	}
	return deqIteratorClass
}

func (it *deqItr) HasNext() bool { return it.remaining > 0 }

func (it *deqItr) Next() any {
	if it.remaining <= 0 {
		panic(noSuchElement())
	}
	es := it.d.slots
	c := it.cursor
	e := es[c]
	if e == nil {
		panic(newConcurrentModification())
	}
	it.last = c
	it.remaining--
	if !it.desc {
		if c++; int(c) == len(es) {
			c = 0
		}
	} else if c--; c < 0 {
		c = int32(len(es)) - 1
	}
	it.cursor = c
	return e
}

// afterDelete puts the cursor right after the delete of the slot just
// behind it: when the elements after the deleted one moved back, the
// ascending cursor moves back with them; the descending one moves back
// when they did not.
func (it *deqItr) afterDelete(moved bool) {
	n := int32(len(it.d.slots))
	if it.desc {
		if !moved {
			it.cursor = ringNext(it.cursor, n)
		}
	} else if moved {
		it.cursor = ringPrev(it.cursor, n)
	}
}

func (it *deqItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.afterDelete(it.d.deleteAt(it.last))
	it.last = -1
}

func (it *deqItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	r := it.remaining
	if r <= 0 {
		return
	}
	it.remaining = 0
	d := it.d
	es := d.slots
	n := int32(len(es))
	if it.desc {
		if es[it.cursor] == nil || gap(it.cursor, d.front, n)+1 != r {
			panic(newConcurrentModification())
		}
		end := d.front
		i, to := it.cursor, int32(0)
		if i >= end {
			to = end
		}
		for {
			for ; i > to-1; i-- {
				f(es[i])
			}
			if to == end {
				if end != d.front {
					panic(newConcurrentModification())
				}
				it.last = end
				return
			}
			i, to = n-1, end
		}
	}
	if es[it.cursor] == nil || gap(d.back, it.cursor, n) != r {
		panic(newConcurrentModification())
	}
	end := d.back
	i, to := it.cursor, end
	if i > end {
		to = n
	}
	for {
		for ; i < to; i++ {
			f(es[i])
		}
		if to == end {
			if end != d.back {
				panic(newConcurrentModification())
			}
			it.last = ringPrev(end, n)
			return
		}
		i, to = 0, end
	}
}
