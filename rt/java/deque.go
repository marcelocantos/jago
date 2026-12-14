// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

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
	arrayDequeItrClass  = jdkClass("java.util.ArrayDeque$DeqIterator", KindClass)
	arrayDequeDescClass = jdkClass("java.util.ArrayDeque$DescendingIterator", KindClass)
)

// ArrayDeque is java.util.ArrayDeque (JDK 21): a circular array with the
// JDK's growth and deletion, so that an iterator meets a concurrent
// modification exactly where the JVM's does (a null slot, D66).
type ArrayDeque struct {
	es         []any
	head, tail int
}

const arrayDequeMaxSize = 1<<31 - 1 - 8

// NewArrayDeque is `new ArrayDeque<>()`.
func NewArrayDeque() *ArrayDeque { return &ArrayDeque{es: make([]any, 16+1)} }

// NewArrayDequeCap is `new ArrayDeque<>(int)`.
func NewArrayDequeCap(n int32) *ArrayDeque {
	switch {
	case n < 1:
		n = 1
	case n == 1<<31-1:
	default:
		n++
	}
	return &ArrayDeque{es: make([]any, n)}
}

// NewArrayDequeOf is `new ArrayDeque<>(Collection)`.
func NewArrayDequeOf(c Collection) *ArrayDeque {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	d := NewArrayDequeCap(c.Size())
	d.copyElements(c)
	return d
}

// As_ArrayDeque is the instanceof ArrayDeque test.
func (d *ArrayDeque) As_ArrayDeque() *ArrayDeque { return d }
func (d *ArrayDeque) Class_() *Class             { return arrayDequeClass }

func dqInc(i, modulus int) int {
	if i++; i >= modulus {
		i = 0
	}
	return i
}

func dqDec(i, modulus int) int {
	if i--; i < 0 {
		i = modulus - 1
	}
	return i
}

func dqSub(i, j, modulus int) int {
	if i -= j; i < 0 {
		i += modulus
	}
	return i
}

func (d *ArrayDeque) grow(needed int) {
	old := len(d.es)
	jump := old >> 1
	if old < 64 {
		jump = old + 2
	}
	newCap := old + jump
	if jump < needed || newCap-arrayDequeMaxSize > 0 {
		newCap = d.newCapacity(needed, jump)
	}
	es := make([]any, newCap)
	copy(es, d.es)
	d.es = es
	if d.tail < d.head || d.tail == d.head && es[d.head] != nil {
		newSpace := newCap - old
		copy(es[d.head+newSpace:], es[d.head:old])
		to := d.head + newSpace
		for i := d.head; i < to; i++ {
			es[i] = nil
		}
		d.head = to
	}
}

func (d *ArrayDeque) newCapacity(needed, jump int) int {
	old := len(d.es)
	minCap := old + needed
	if minCap-arrayDequeMaxSize > 0 {
		if minCap < 0 {
			panic(NewIllegalStateException("Sorry, deque too big"))
		}
		return 1<<31 - 1
	}
	if needed > jump {
		return minCap
	}
	if old+jump-arrayDequeMaxSize < 0 {
		return old + jump
	}
	return arrayDequeMaxSize
}

func (d *ArrayDeque) AddFirst(e any) {
	requireNonNull(e == nil)
	d.head = dqDec(d.head, len(d.es))
	d.es[d.head] = e
	if d.head == d.tail {
		d.grow(1)
	}
}

func (d *ArrayDeque) AddLast(e any) {
	requireNonNull(e == nil)
	d.es[d.tail] = e
	if d.tail = dqInc(d.tail, len(d.es)); d.head == d.tail {
		d.grow(1)
	}
}

func (d *ArrayDeque) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	s := d.size()
	if needed := s + int(c.Size()) + 1 - len(d.es); needed > 0 {
		d.grow(needed)
	}
	d.copyElements(c)
	return d.size() > s
}

func (d *ArrayDeque) copyElements(c Collection) { c.ForEach(func(e any) { d.AddLast(e) }) }

func (d *ArrayDeque) OfferFirst(e any) bool { d.AddFirst(e); return true }
func (d *ArrayDeque) OfferLast(e any) bool  { d.AddLast(e); return true }

func (d *ArrayDeque) RemoveFirst() any {
	e := d.PollFirst()
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return e
}

func (d *ArrayDeque) RemoveLast() any {
	e := d.PollLast()
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return e
}

func (d *ArrayDeque) PollFirst() any {
	h := d.head
	e := d.es[h]
	if e != nil {
		d.es[h] = nil
		d.head = dqInc(h, len(d.es))
	}
	return e
}

func (d *ArrayDeque) PollLast() any {
	t := dqDec(d.tail, len(d.es))
	e := d.es[t]
	if e != nil {
		d.tail = t
		d.es[t] = nil
	}
	return e
}

func (d *ArrayDeque) GetFirst() any {
	e := d.es[d.head]
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return e
}

func (d *ArrayDeque) GetLast() any {
	e := d.es[dqDec(d.tail, len(d.es))]
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return e
}

func (d *ArrayDeque) PeekFirst() any { return d.es[d.head] }
func (d *ArrayDeque) PeekLast() any  { return d.es[dqDec(d.tail, len(d.es))] }

// legs calls f over the occupied slots from head to tail, in the two
// runs a wrapped array has, as the JDK's loops do; f returns false to
// stop.
func (d *ArrayDeque) eachSlot(f func(i int) bool) (stopped bool) {
	es := d.es
	end := d.tail
	to := len(es)
	if d.head <= end {
		to = end
	}
	for i := d.head; ; i, to = 0, end {
		for ; i < to; i++ {
			if !f(i) {
				return true
			}
		}
		if to == end {
			return false
		}
	}
}

func (d *ArrayDeque) RemoveFirstOccurrence(o any) bool {
	if o == nil {
		return false
	}
	found := -1
	d.eachSlot(func(i int) bool {
		if Equals(o, d.es[i]) {
			found = i
			return false
		}
		return true
	})
	if found < 0 {
		return false
	}
	d.delete(found)
	return true
}

func (d *ArrayDeque) RemoveLastOccurrence(o any) bool {
	if o == nil {
		return false
	}
	es := d.es
	end := d.head
	to := 0
	if d.tail >= end {
		to = end
	}
	for i := d.tail; ; i, to = len(es), end {
		for i--; i > to-1; i-- {
			if Equals(o, es[i]) {
				d.delete(i)
				return true
			}
		}
		if to == end {
			return false
		}
	}
}

func (d *ArrayDeque) Add(e any) bool                { d.AddLast(e); return true }
func (d *ArrayDeque) Offer(e any) bool              { return d.OfferLast(e) }
func (d *ArrayDeque) RemoveHead() any               { return d.RemoveFirst() }
func (d *ArrayDeque) Poll() any                     { return d.PollFirst() }
func (d *ArrayDeque) Element() any                  { return d.GetFirst() }
func (d *ArrayDeque) Peek() any                     { return d.PeekFirst() }
func (d *ArrayDeque) Push(e any)                    { d.AddFirst(e) }
func (d *ArrayDeque) Pop() any                      { return d.RemoveFirst() }
func (d *ArrayDeque) Remove(o any) bool             { return d.RemoveFirstOccurrence(o) }
func (d *ArrayDeque) size() int                     { return dqSub(d.tail, d.head, len(d.es)) }
func (d *ArrayDeque) Size() int32                   { return int32(d.size()) }
func (d *ArrayDeque) IsEmpty() bool                 { return d.head == d.tail }
func (d *ArrayDeque) Equals(o any) bool             { return Same(o, any(d)) }
func (d *ArrayDeque) HashCode() int32               { return IdentityHashCode(d) }
func (d *ArrayDeque) ToString() string              { return collectionToString(d) }
func (d *ArrayDeque) Stream() *Stream               { return streamOfIterable(d) }
func (d *ArrayDeque) ContainsAll(c Collection) bool { return abstractContainsAll(d, c) }

// delete is ArrayDeque.delete: the shorter side moves; true when the
// elements after i moved left.
func (d *ArrayDeque) delete(i int) bool {
	es := d.es
	capacity := len(es)
	h, t := d.head, d.tail
	front := dqSub(i, h, capacity)
	back := dqSub(t, i, capacity) - 1
	// System.arraycopy, whose checks decide what a delete through a
	// stale iterator throws.
	ac := func(sp, dp, n int) { ArrayCopy(es, int32(sp), es, int32(dp), int32(n)) }
	if front < back {
		if h <= i {
			ac(h, h+1, front)
		} else {
			ac(0, 1, i)
			es[0] = es[capacity-1]
			ac(h, h+1, front-(i+1))
		}
		es[h] = nil
		d.head = dqInc(h, capacity)
		return false
	}
	d.tail = dqDec(t, capacity)
	if i <= d.tail {
		ac(i+1, i, back)
	} else {
		ac(i+1, i, capacity-(i+1))
		es[capacity-1] = es[0]
		ac(1, 0, t-1)
	}
	es[d.tail] = nil
	return true
}

func (d *ArrayDeque) Contains(o any) bool {
	if o == nil {
		return false
	}
	found := false
	d.eachSlot(func(i int) bool {
		if Equals(o, d.es[i]) {
			found = true
			return false
		}
		return true
	})
	return found
}

func (d *ArrayDeque) Clear() {
	circularClear(d.es, d.head, d.tail)
	d.head, d.tail = 0, 0
}

func circularClear(es []any, i, end int) {
	to := len(es)
	if i <= end {
		to = end
	}
	for ; ; i, to = 0, end {
		for ; i < to; i++ {
			es[i] = nil
		}
		if to == end {
			return
		}
	}
}

func (d *ArrayDeque) ToArray() []any {
	out := make([]any, 0, d.size())
	d.eachSlot(func(i int) bool { out = append(out, d.es[i]); return true })
	return out
}

func (d *ArrayDeque) ForEach(f Consumer) {
	requireNonNull(f == nil)
	es := d.es
	end := d.tail
	to := len(es)
	if d.head <= end {
		to = end
	}
	for i := d.head; ; i, to = 0, end {
		for ; i < to; i++ {
			f(es[i])
		}
		if to == end {
			if end != d.tail {
				panic(newConcurrentModification())
			}
			return
		}
	}
}

func (d *ArrayDeque) RemoveIf(p Predicate) bool {
	requireNonNull(p == nil)
	return d.bulkRemove(p)
}

func (d *ArrayDeque) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	return d.bulkRemove(func(e any) bool { return c.Contains(e) })
}

func (d *ArrayDeque) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	return d.bulkRemove(func(e any) bool { return !c.Contains(e) })
}

func (d *ArrayDeque) bulkRemove(filter Predicate) bool {
	es := d.es
	end := d.tail
	to := len(es)
	if d.head <= end {
		to = end
	}
	for i := d.head; ; i, to = 0, end {
		for ; i < to; i++ {
			if filter(es[i]) {
				return d.bulkRemoveModified(filter, i)
			}
		}
		if to == end {
			if end != d.tail {
				panic(newConcurrentModification())
			}
			return false
		}
	}
}

func (d *ArrayDeque) bulkRemoveModified(filter Predicate, beg int) bool {
	es := d.es
	capacity := len(es)
	end := d.tail
	dead := make([]bool, dqSub(end, beg, capacity))
	dead[0] = true
	{
		to := len(es)
		i := beg + 1
		if i <= end {
			to = end
		}
		for k := beg; ; i, to, k = 0, end, k-capacity {
			for ; i < to; i++ {
				if filter(es[i]) {
					dead[i-k] = true
				}
			}
			if to == end {
				break
			}
		}
	}
	w := beg
	{
		i := beg + 1
		to := len(es)
		if i <= end {
			to = end
		}
		k := beg
		for {
			for ; i < to; i++ {
				if !dead[i-k] {
					es[w] = es[i]
					w++
				}
			}
			if to == end {
				break
			}
			for i, to, k = 0, end, k-capacity; i < to && w < capacity; i++ {
				if !dead[i-k] {
					es[w] = es[i]
					w++
				}
			}
			if i >= to {
				if w == capacity {
					w = 0
				}
				break
			}
			w = 0
		}
	}
	if end != d.tail {
		panic(newConcurrentModification())
	}
	d.tail = w
	circularClear(es, w, end)
	return true
}

func (d *ArrayDeque) Iterator() Iterator {
	return &deqItr{d: d, cursor: d.head, remaining: d.size(), lastRet: -1}
}

func (d *ArrayDeque) DescendingIterator() Iterator {
	return &deqItr{d: d, cursor: dqDec(d.tail, len(d.es)), remaining: d.size(), lastRet: -1, desc: true}
}

// deqItr is ArrayDeque.DeqIterator and DescendingIterator.
type deqItr struct {
	d                 *ArrayDeque
	cursor, remaining int
	lastRet           int
	desc              bool
}

func (it *deqItr) Class_() *Class {
	if it.desc {
		return arrayDequeDescClass
	}
	return arrayDequeItrClass
}
func (it *deqItr) HasNext() bool { return it.remaining > 0 }

func (it *deqItr) Next() any {
	if it.remaining <= 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	es := it.d.es
	e := es[it.cursor]
	if e == nil {
		panic(newConcurrentModification())
	}
	it.lastRet = it.cursor
	if it.desc {
		it.cursor = dqDec(it.cursor, len(es))
	} else {
		it.cursor = dqInc(it.cursor, len(es))
	}
	it.remaining--
	return e
}

func (it *deqItr) Remove() {
	if it.lastRet < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	left := it.d.delete(it.lastRet)
	if it.desc {
		if !left {
			it.cursor = dqInc(it.cursor, len(it.d.es))
		}
	} else if left {
		it.cursor = dqDec(it.cursor, len(it.d.es))
	}
	it.lastRet = -1
}

func (it *deqItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	r := it.remaining
	if r <= 0 {
		return
	}
	it.remaining = 0
	d := it.d
	es := d.es
	if !it.desc {
		if es[it.cursor] == nil || dqSub(d.tail, it.cursor, len(es)) != r {
			panic(newConcurrentModification())
		}
		end := d.tail
		to := len(es)
		if it.cursor <= end {
			to = end
		}
		for i := it.cursor; ; i, to = 0, end {
			for ; i < to; i++ {
				f(es[i])
			}
			if to == end {
				if end != d.tail {
					panic(newConcurrentModification())
				}
				it.lastRet = dqDec(end, len(es))
				return
			}
		}
	}
	if es[it.cursor] == nil || dqSub(it.cursor, d.head, len(es))+1 != r {
		panic(newConcurrentModification())
	}
	end := d.head
	to := 0
	if it.cursor >= end {
		to = end
	}
	for i := it.cursor; ; i, to = len(es)-1, end {
		for ; i > to-1; i-- {
			f(es[i])
		}
		if to == end {
			if end != d.head {
				panic(newConcurrentModification())
			}
			it.lastRet = end
			return
		}
	}
}
