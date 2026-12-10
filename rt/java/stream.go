// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"sort"
)

// Stream is java.util.stream.Stream, sequential only. It is a pull
// pipeline: each stage asks the one before it for the next element,
// so side effects interleave per element as they do on the JVM, and a
// stateful stage (sorted) drains its source on the first pull.
type Stream struct {
	next func() (any, bool)
	// size is the exact element count when it is known without
	// running the pipeline, or -1. count() uses it, as the JDK does
	// for a SIZED pipeline, and then does not run the stages.
	// lazySize: the size of a collection's stream is bound at the
	// terminal operation (the JDK's IteratorSpliterator makes the
	// iterator, then asks the size); size is then sizeLazy.
	size     int64
	lazySize func() int64
	linked   bool
	close    []Runnable
	// prime runs the pipeline's last sorting stage to completion: the
	// JDK's sorted() is a barrier that takes every upstream element as
	// soon as the terminal operation starts, even when nothing
	// downstream asks for one (limit(0)).
	prime func()
	// natural is the JDK's SORTED flag: the stream is in natural order,
	// so a further sorted() is no stage at all.
	natural bool
}

// terminal is the start of a terminal operation.
func (s *Stream) terminal() {
	s.use()
	if p := s.prime; p != nil {
		s.prime = nil
		p()
	}
}

// keepNatural is a stage that keeps the SORTED flag.
func (s *Stream) keepNatural(d *Stream) *Stream {
	d.natural = s.natural
	return d
}

// sizeLazy marks a size the terminal operation binds (lazySize).
const sizeLazy = -3

// knownSize is the size a terminal operation sees: bound now if it is
// lazy.
func (s *Stream) knownSize() int64 {
	if s.size == sizeLazy {
		s.size = s.lazySize()
		s.lazySize = nil
	}
	return s.size
}

var optionalClass = jdkClass("java.util.Optional", KindClass)

func newStream(next func() (any, bool), size int64) *Stream {
	return &Stream{next: next, size: size}
}

func (s *Stream) use() {
	if s.linked {
		panic(NewIllegalStateException("stream has already been operated upon or closed"))
	}
	s.linked = true
}

func (s *Stream) derive(next func() (any, bool), size int64) *Stream {
	s.use()
	d := &Stream{next: next, size: size, close: s.close, prime: s.prime}
	if size == sizeLazy {
		// A stage that keeps the size: the parent's, bound later.
		d.lazySize = s.knownSize
	}
	return d
}

func streamOfSlice(a []any) *Stream {
	i := 0
	return newStream(func() (any, bool) {
		if i >= len(a) {
			return nil, false
		}
		i++
		return a[i-1], true
	}, int64(len(a)))
}

func streamOfIterable(c Iterable) *Stream {
	var it Iterator
	st := newStream(func() (any, bool) {
		if it == nil {
			it = c.Iterator()
		}
		if !it.HasNext() {
			return nil, false
		}
		return it.Next(), true
	}, -1)
	col, ok := c.(Collection)
	if ok && !unsizedSpliterator(col) {
		// IteratorSpliterator.estimateSize: the iterator, then the size,
		// when the terminal operation asks.
		st.size = sizeLazy
		st.lazySize = func() int64 {
			if it == nil {
				it = c.Iterator()
			}
			return int64(col.Size())
		}
	}
	return st
}

// unsizedSpliterator reports the collections whose spliterator is not
// SIZED: the key and entry sets of a TreeMap's sub-map views (their
// SubMapIterator), so count() and toArray traverse them.
func unsizedSpliterator(c Collection) bool {
	switch v := c.(type) {
	case *tmKeySet:
		_, sub := v.m.(*tmSubMap)
		return sub
	case *tmSubEntrySet:
		return true
	case *TreeSet:
		_, sub := v.m.(*tmSubMap)
		return sub
	}
	return false
}

// StreamOf is Stream.of(T...).
func StreamOf(elems []any) *Stream { return streamOfSlice(elems) }

// StreamOfOne is Stream.of(T).
func StreamOfOne(e any) *Stream { return streamOfSlice([]any{e}) }

// StreamOfNullable is Stream.ofNullable.
func StreamOfNullable(e any) *Stream {
	if e == nil {
		return StreamEmpty()
	}
	return streamOfSlice([]any{e})
}

// StreamEmpty is Stream.empty.
func StreamEmpty() *Stream { return streamOfSlice(nil) }

// StreamConcat is Stream.concat.
func StreamConcat(a, b *Stream) *Stream {
	a.use()
	b.use()
	size := int64(-1)
	if a.knownSize() >= 0 && b.knownSize() >= 0 {
		size = a.size + b.size
	}
	first := true
	return newStream(func() (any, bool) {
		if first {
			if v, ok := a.next(); ok {
				return v, true
			}
			first = false
		}
		return b.next()
	}, size)
}

// StreamIterate is Stream.iterate(seed, f).
func StreamIterate(seed any, f UnaryOperator) *Stream {
	needFn(f == nil)
	started := false
	cur := seed
	return newStream(func() (any, bool) {
		if started {
			cur = f(cur)
		}
		started = true
		return cur, true
	}, -1)
}

// StreamIterateWhile is Stream.iterate(seed, hasNext, next).
func StreamIterateWhile(seed any, hasNext Predicate, f UnaryOperator) *Stream {
	needFn(f == nil || hasNext == nil)
	started, done := false, false
	cur := seed
	return newStream(func() (any, bool) {
		if done {
			return nil, false
		}
		if started {
			cur = f(cur)
		}
		started = true
		if !hasNext(cur) {
			done = true
			return nil, false
		}
		return cur, true
	}, -1)
}

// StreamGenerate is Stream.generate.
func StreamGenerate(s Supplier) *Stream {
	needFn(s == nil)
	return newStream(func() (any, bool) { return s(), true }, -1)
}

func (s *Stream) Filter(p Predicate) *Stream {
	needFn(p == nil)
	return s.keepNatural(s.derive(func() (any, bool) {
		for {
			v, ok := s.next()
			if !ok {
				return nil, false
			}
			if p(v) {
				return v, true
			}
		}
	}, -1))
}

func (s *Stream) Map(f Function) *Stream {
	needFn(f == nil)
	return s.derive(func() (any, bool) {
		v, ok := s.next()
		if !ok {
			return nil, false
		}
		return f(v), true
	}, s.size)
}

func (s *Stream) MapToInt(f ToIntFunction) *IntStream {
	needFn(f == nil)
	s.use()
	return &IntStream{next: func() (int32, bool) {
		v, ok := s.next()
		if !ok {
			return 0, false
		}
		return f(v), true
	}, size: s.primSize(), prime: s.prime}
}

func (s *Stream) MapToLong(f ToLongFunction) *LongStream {
	needFn(f == nil)
	s.use()
	return &LongStream{next: func() (int64, bool) {
		v, ok := s.next()
		if !ok {
			return 0, false
		}
		return f(v), true
	}, size: s.primSize(), prime: s.prime}
}

func (s *Stream) MapToDouble(f ToDoubleFunction) *DoubleStream {
	needFn(f == nil)
	s.use()
	return &DoubleStream{next: func() (float64, bool) {
		v, ok := s.next()
		if !ok {
			return 0, false
		}
		return f(v), true
	}, size: s.primSize(), prime: s.prime}
}

// primSize is the size a primitive stream derived from this one starts
// with: a lazy size is bound here (the primitive streams have no lazy
// size of their own).
func (s *Stream) primSize() int64 {
	if s.size == sizeLazy {
		return s.knownSize()
	}
	return s.size
}

// FlatMap is Stream.flatMap; the function returns a *Stream.
func (s *Stream) FlatMap(f Function) *Stream {
	needFn(f == nil)
	var inner *Stream
	return s.derive(func() (any, bool) {
		for {
			if inner != nil {
				if v, ok := inner.next(); ok {
					return v, true
				}
				inner = nil
			}
			v, ok := s.next()
			if !ok {
				return nil, false
			}
			if r := f(v); r != nil {
				inner = r.(*Stream)
				inner.use()
			}
		}
	}, -1)
}

func (s *Stream) Distinct() *Stream {
	seen := newHashSet(newHashMap())
	return s.keepNatural(s.derive(func() (any, bool) {
		for {
			v, ok := s.next()
			if !ok {
				return nil, false
			}
			if seen.Add(v) {
				return v, true
			}
		}
	}, -1))
}

func (s *Stream) sorted(c Comparator) *Stream {
	natural := Same(c, naturalOrderCmp)
	if natural && s.natural {
		// Already in natural order: SortedOps adds no stage.
		return s.keepNatural(s.derive(s.next, s.size))
	}
	var buf []any
	i := -1
	fill := func() {
		if i >= 0 {
			return
		}
		for {
			v, ok := s.next()
			if !ok {
				break
			}
			buf = append(buf, v)
		}
		sortStable(buf, c)
		i = 0
	}
	d := s.derive(func() (any, bool) {
		fill()
		if i >= len(buf) {
			return nil, false
		}
		i++
		return buf[i-1], true
	}, s.size)
	d.prime = fill
	d.natural = natural
	return d
}

// Sorted is sorted(): the JDK sorts with Comparator.naturalOrder().
func (s *Stream) Sorted() *Stream { return s.sorted(naturalOrderCmp) }

func (s *Stream) SortedWith(c Comparator) *Stream { return s.sorted(c) }

func (s *Stream) Peek(c Consumer) *Stream {
	needFn(c == nil)
	return s.keepNatural(s.derive(func() (any, bool) {
		v, ok := s.next()
		if ok {
			c(v)
		}
		return v, ok
	}, s.size))
}

func (s *Stream) Limit(n int64) *Stream {
	if n < 0 {
		panic(NewIllegalArgumentException(LongToString(n)))
	}
	size := s.size
	if size > n {
		size = n
	}
	taken := int64(0)
	d := s.derive(func() (any, bool) {
		if taken >= n {
			return nil, false
		}
		taken++
		return s.next()
	}, size)
	if d.size == sizeLazy {
		d.lazySize = func() int64 { return min(s.knownSize(), n) }
	}
	return s.keepNatural(d)
}

func (s *Stream) Skip(n int64) *Stream {
	if n < 0 {
		panic(NewIllegalArgumentException(LongToString(n)))
	}
	size := s.size
	if size >= 0 {
		size = max(0, size-n)
	}
	skipped := false
	d := s.derive(func() (any, bool) {
		if !skipped {
			skipped = true
			for i := int64(0); i < n; i++ {
				if _, ok := s.next(); !ok {
					return nil, false
				}
			}
		}
		return s.next()
	}, size)
	if d.size == sizeLazy {
		d.lazySize = func() int64 { return max(0, s.knownSize()-n) }
	}
	return s.keepNatural(d)
}

func (s *Stream) TakeWhile(p Predicate) *Stream {
	needFn(p == nil)
	done := false
	return s.keepNatural(s.derive(func() (any, bool) {
		if done {
			return nil, false
		}
		v, ok := s.next()
		if !ok || !p(v) {
			done = true
			return nil, false
		}
		return v, true
	}, -1))
}

func (s *Stream) DropWhile(p Predicate) *Stream {
	needFn(p == nil)
	dropping := true
	return s.keepNatural(s.derive(func() (any, bool) {
		for {
			v, ok := s.next()
			if !ok {
				return nil, false
			}
			if dropping && p(v) {
				continue
			}
			dropping = false
			return v, true
		}
	}, -1))
}

func (s *Stream) ForEach(c Consumer) {
	needFn(c == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return
		}
		c(v)
	}
}

// ForEachOrdered is the same as ForEach on a sequential stream.
func (s *Stream) ForEachOrdered(c Consumer) { s.ForEach(c) }

func (s *Stream) drain() []any {
	s.terminal()
	var out []any
	for {
		v, ok := s.next()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

func (s *Stream) ToArray() []any {
	out := s.drain()
	if out == nil {
		out = []any{}
	}
	return out
}

// ToList is Stream.toList: an unmodifiable list that allows nulls.
func (s *Stream) ToList() List { return immutableList(s.drain(), immutableListClass) }

func (s *Stream) Collect(c *Collector) any {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	s.terminal()
	acc := c.supplier()
	for {
		v, ok := s.next()
		if !ok {
			break
		}
		c.accumulator(acc, v)
	}
	if c.finisher == nil {
		return acc
	}
	return c.finisher(acc)
}

func (s *Stream) Reduce(identity any, op BinaryOperator) any {
	needFn(op == nil)
	s.terminal()
	acc := identity
	for {
		v, ok := s.next()
		if !ok {
			return acc
		}
		acc = op(acc, v)
	}
}

func (s *Stream) ReduceOptional(op BinaryOperator) *Optional {
	needFn(op == nil)
	s.terminal()
	acc, ok := s.next()
	if !ok {
		return OptionalEmpty()
	}
	for {
		v, more := s.next()
		if !more {
			return OptionalOf(acc)
		}
		acc = op(acc, v)
	}
}

// Count is Stream.count. For a pipeline whose size is known from its
// source the JDK returns it without running the stages; so does this.
func (s *Stream) Count() int64 {
	s.use()
	if s.knownSize() >= 0 {
		return s.size
	}
	if p := s.prime; p != nil {
		s.prime = nil
		p()
	}
	n := int64(0)
	for {
		if _, ok := s.next(); !ok {
			return n
		}
		n++
	}
}

func (s *Stream) AnyMatch(p Predicate) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return false
		}
		if p(v) {
			return true
		}
	}
}

func (s *Stream) AllMatch(p Predicate) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return true
		}
		if !p(v) {
			return false
		}
	}
}

func (s *Stream) NoneMatch(p Predicate) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return true
		}
		if p(v) {
			return false
		}
	}
}

func (s *Stream) FindFirst() *Optional {
	s.terminal()
	v, ok := s.next()
	if !ok {
		return OptionalEmpty()
	}
	return OptionalOf(v)
}

func (s *Stream) FindAny() *Optional { return s.FindFirst() }

func (s *Stream) Min(c Comparator) *Optional {
	needFn(c == nil)
	return s.ReduceOptional(func(a, b any) any {
		if c(a, b) <= 0 {
			return a
		}
		return b
	})
}

func (s *Stream) Max(c Comparator) *Optional {
	needFn(c == nil)
	return s.ReduceOptional(func(a, b any) any {
		if c(a, b) >= 0 {
			return a
		}
		return b
	})
}

func (s *Stream) Iterator() Iterator {
	s.use()
	var peeked any
	has := false
	prime := func() {
		if p := s.prime; p != nil {
			s.prime = nil
			p()
		}
	}
	return &funcIterator{hasNext: func() bool {
		prime()
		if !has {
			peeked, has = s.next()
		}
		return has
	}, next: func() any {
		prime()
		if !has {
			peeked, has = s.next()
		}
		if !has {
			panic(New0((*NoSuchElementException).Init0))
		}
		has = false
		return peeked
	}}
}

type funcIterator struct {
	hasNext func() bool
	next    func() any
}

func (it *funcIterator) HasNext() bool { return it.hasNext() }
func (it *funcIterator) Next() any     { return it.next() }
func (it *funcIterator) Remove()       { panic(unsupported()) }

func (s *Stream) Boxed() *Stream      { return s }
func (s *Stream) Sequential() *Stream { return s }
func (s *Stream) Parallel() *Stream   { return s }
func (s *Stream) Unordered() *Stream  { return s }
func (s *Stream) OnClose(r Runnable) *Stream {
	s.close = append(s.close, r)
	return s
}
func (s *Stream) Close() {
	for _, r := range s.close {
		r()
	}
	s.close = nil
}

// Primitive streams.

type number interface{ ~int32 | ~int64 | ~float64 }

// PrimStream is IntStream, LongStream and DoubleStream.
type PrimStream[T number] struct {
	next   func() (T, bool)
	size   int64
	linked bool
	// prime is the Stream's: the last sorting stage upstream, run to
	// completion when the terminal operation starts (round 3,
	// service_sorted: a sorted() before mapToInt and limit(0) still takes
	// every upstream element).
	prime func()
}

// terminal is the start of a terminal operation.
func (s *PrimStream[T]) terminal() {
	s.use()
	if p := s.prime; p != nil {
		s.prime = nil
		p()
	}
}

type (
	IntStream    = PrimStream[int32]
	LongStream   = PrimStream[int64]
	DoubleStream = PrimStream[float64]
)

func newIntStream(next func() (int32, bool)) *IntStream {
	return &IntStream{next: next, size: -1}
}

func (s *PrimStream[T]) use() {
	if s.linked {
		panic(NewIllegalStateException("stream has already been operated upon or closed"))
	}
	s.linked = true
}

func (s *PrimStream[T]) derive(next func() (T, bool), size int64) *PrimStream[T] {
	s.use()
	return &PrimStream[T]{next: next, size: size, prime: s.prime}
}

// IntStreamRange is IntStream.range.
func IntStreamRange(from, to int32) *IntStream {
	i := int64(from)
	return &IntStream{next: func() (int32, bool) {
		if i >= int64(to) {
			return 0, false
		}
		i++
		return int32(i - 1), true
	}, size: max(0, int64(to)-int64(from))}
}

// IntStreamRangeClosed is IntStream.rangeClosed.
func IntStreamRangeClosed(from, to int32) *IntStream {
	i := int64(from)
	return &IntStream{next: func() (int32, bool) {
		if i > int64(to) {
			return 0, false
		}
		i++
		return int32(i - 1), true
	}, size: max(0, int64(to)-int64(from)+1)}
}

// LongStreamRange is LongStream.range.
func LongStreamRange(from, to int64) *LongStream {
	i := from
	return &LongStream{next: func() (int64, bool) {
		if i >= to {
			return 0, false
		}
		i++
		return i - 1, true
	}, size: max(0, to-from)}
}

// LongStreamRangeClosed is LongStream.rangeClosed.
func LongStreamRangeClosed(from, to int64) *LongStream {
	i, done := from, from > to
	return &LongStream{next: func() (int64, bool) {
		if done {
			return 0, false
		}
		v := i
		if i == to {
			done = true
		} else {
			i++
		}
		return v, true
	}, size: -1}
}

// PrimStreamOf is IntStream.of / LongStream.of / DoubleStream.of.
func PrimStreamOf[T number](a []T) *PrimStream[T] {
	i := 0
	return &PrimStream[T]{next: func() (T, bool) {
		if i >= len(a) {
			return 0, false
		}
		i++
		return a[i-1], true
	}, size: int64(len(a))}
}

func (s *PrimStream[T]) Filter(p func(T) bool) *PrimStream[T] {
	needFn(p == nil)
	return s.derive(func() (T, bool) {
		for {
			v, ok := s.next()
			if !ok {
				return 0, false
			}
			if p(v) {
				return v, true
			}
		}
	}, -1)
}

func (s *PrimStream[T]) Map(f func(T) T) *PrimStream[T] {
	needFn(f == nil)
	return s.derive(func() (T, bool) {
		v, ok := s.next()
		if !ok {
			return 0, false
		}
		return f(v), true
	}, s.size)
}

func (s *PrimStream[T]) Peek(f func(T)) *PrimStream[T] {
	needFn(f == nil)
	return s.derive(func() (T, bool) {
		v, ok := s.next()
		if ok {
			f(v)
		}
		return v, ok
	}, s.size)
}

func (s *PrimStream[T]) MapToObj(f func(T) any) *Stream {
	needFn(f == nil)
	s.use()
	d := newStream(func() (any, bool) {
		v, ok := s.next()
		if !ok {
			return nil, false
		}
		return f(v), true
	}, s.size)
	d.prime = s.prime
	return d
}

func boxNumber[T number](v T) any {
	switch x := any(v).(type) {
	case int32:
		return BoxInt(x)
	case int64:
		return BoxLong(x)
	case float64:
		return BoxDouble(x)
	}
	return nil
}

func (s *PrimStream[T]) Boxed() *Stream { return s.MapToObj(boxNumber[T]) }

func convertPrim[T, U number](s *PrimStream[T], f func(T) U) *PrimStream[U] {
	s.use()
	return &PrimStream[U]{next: func() (U, bool) {
		v, ok := s.next()
		if !ok {
			return 0, false
		}
		return f(v), true
	}, size: s.size, prime: s.prime}
}

func (s *PrimStream[T]) AsLongStream() *LongStream {
	return convertPrim(s, func(v T) int64 { return int64(v) })
}

func (s *PrimStream[T]) AsDoubleStream() *DoubleStream {
	return convertPrim(s, func(v T) float64 { return float64(v) })
}

func (s *PrimStream[T]) MapToInt(f func(T) int32) *IntStream {
	needFn(f == nil)
	return convertPrim(s, f)
}

func (s *PrimStream[T]) MapToLong(f func(T) int64) *LongStream {
	needFn(f == nil)
	return convertPrim(s, f)
}

func (s *PrimStream[T]) MapToDouble(f func(T) float64) *DoubleStream {
	needFn(f == nil)
	return convertPrim(s, f)
}

func (s *PrimStream[T]) Limit(n int64) *PrimStream[T] {
	if n < 0 {
		panic(NewIllegalArgumentException(LongToString(n)))
	}
	size := s.size
	if size > n {
		size = n
	}
	taken := int64(0)
	return s.derive(func() (T, bool) {
		if taken >= n {
			return 0, false
		}
		taken++
		return s.next()
	}, size)
}

func (s *PrimStream[T]) Skip(n int64) *PrimStream[T] {
	if n < 0 {
		panic(NewIllegalArgumentException(LongToString(n)))
	}
	size := s.size
	if size >= 0 {
		size = max(0, size-n)
	}
	skipped := false
	return s.derive(func() (T, bool) {
		if !skipped {
			skipped = true
			for i := int64(0); i < n; i++ {
				if _, ok := s.next(); !ok {
					return 0, false
				}
			}
		}
		return s.next()
	}, size)
}

func (s *PrimStream[T]) drain() []T {
	s.terminal()
	out := []T{}
	for {
		v, ok := s.next()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

func (s *PrimStream[T]) ToArray() []T { return s.drain() }

func primLess[T number](a, b T) bool {
	if x, ok := any(a).(float64); ok {
		return DoubleCompare(x, any(b).(float64)) < 0
	}
	return a < b
}

func (s *PrimStream[T]) Sorted() *PrimStream[T] {
	var buf []T
	i := -1
	fill := func() {
		if i >= 0 {
			return
		}
		for {
			v, ok := s.next()
			if !ok {
				break
			}
			buf = append(buf, v)
		}
		sort.SliceStable(buf, func(a, b int) bool { return primLess(buf[a], buf[b]) })
		i = 0
	}
	d := s.derive(func() (T, bool) {
		fill()
		if i >= len(buf) {
			return 0, false
		}
		i++
		return buf[i-1], true
	}, s.size)
	d.prime = fill
	return d
}

func (s *PrimStream[T]) Distinct() *PrimStream[T] {
	seen := newHashSet(newHashMap())
	return s.derive(func() (T, bool) {
		for {
			v, ok := s.next()
			if !ok {
				return 0, false
			}
			if seen.Add(boxNumber(v)) {
				return v, true
			}
		}
	}, -1)
}

func (s *PrimStream[T]) ForEach(f func(T)) {
	needFn(f == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return
		}
		f(v)
	}
}

func (s *PrimStream[T]) Count() int64 {
	s.use()
	if s.size >= 0 {
		return s.size
	}
	if p := s.prime; p != nil {
		s.prime = nil
		p()
	}
	n := int64(0)
	for {
		if _, ok := s.next(); !ok {
			return n
		}
		n++
	}
}

// Sum is sum(): wrapping for int and long, compensated for double as
// the JDK computes it.
func (s *PrimStream[T]) Sum() T {
	s.terminal()
	var zero T
	if _, isDouble := any(zero).(float64); isDouble {
		var k kahan
		for {
			v, ok := s.next()
			if !ok {
				return T(k.sum())
			}
			k.add(float64(v))
		}
	}
	var sum T
	for {
		v, ok := s.next()
		if !ok {
			return sum
		}
		sum += v
	}
}

// kahan is the JDK's compensated summation
// (Collectors.sumWithCompensation and computeFinalSum).
type kahan struct{ hi, comp, simple float64 }

func (k *kahan) add(v float64) {
	tmp := v - k.comp
	velvel := k.hi + tmp
	k.comp = (velvel - k.hi) - tmp
	k.hi = velvel
	k.simple += v
}

func (k *kahan) sum() float64 {
	tmp := k.hi - k.comp
	if tmp != tmp && math.IsInf(k.simple, 0) {
		return k.simple
	}
	return tmp
}

func (s *PrimStream[T]) Average() *OptionalDouble {
	s.terminal()
	var zero T
	n := int64(0)
	if _, isDouble := any(zero).(float64); isDouble {
		var k kahan
		for {
			v, ok := s.next()
			if !ok {
				break
			}
			n++
			k.add(float64(v))
		}
		if n == 0 {
			return optionalPrimEmpty[float64]()
		}
		return optionalPrimOf(k.sum() / float64(n))
	}
	sum := int64(0)
	for {
		v, ok := s.next()
		if !ok {
			break
		}
		n++
		sum += int64(v)
	}
	if n == 0 {
		return optionalPrimEmpty[float64]()
	}
	return optionalPrimOf(float64(sum) / float64(n))
}

func (s *PrimStream[T]) reduceOpt(op func(a, b T) T) *OptionalPrim[T] {
	s.terminal()
	acc, ok := s.next()
	if !ok {
		return optionalPrimEmpty[T]()
	}
	for {
		v, more := s.next()
		if !more {
			return optionalPrimOf(acc)
		}
		acc = op(acc, v)
	}
}

func primMin[T number](a, b T) T {
	if x, ok := any(a).(float64); ok {
		return T(MathMin(x, any(b).(float64)))
	}
	return min(a, b)
}

func primMax[T number](a, b T) T {
	if x, ok := any(a).(float64); ok {
		return T(MathMax(x, any(b).(float64)))
	}
	return max(a, b)
}

func (s *PrimStream[T]) Min() *OptionalPrim[T] { return s.reduceOpt(primMin[T]) }
func (s *PrimStream[T]) Max() *OptionalPrim[T] { return s.reduceOpt(primMax[T]) }

func (s *PrimStream[T]) Reduce(identity T, op func(a, b T) T) T {
	needFn(op == nil)
	s.terminal()
	acc := identity
	for {
		v, ok := s.next()
		if !ok {
			return acc
		}
		acc = op(acc, v)
	}
}

func (s *PrimStream[T]) ReduceOptional(op func(a, b T) T) *OptionalPrim[T] {
	needFn(op == nil)
	return s.reduceOpt(op)
}

func (s *PrimStream[T]) AnyMatch(p func(T) bool) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return false
		}
		if p(v) {
			return true
		}
	}
}

func (s *PrimStream[T]) AllMatch(p func(T) bool) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return true
		}
		if !p(v) {
			return false
		}
	}
}

func (s *PrimStream[T]) NoneMatch(p func(T) bool) bool {
	needFn(p == nil)
	s.terminal()
	for {
		v, ok := s.next()
		if !ok {
			return true
		}
		if p(v) {
			return false
		}
	}
}

func (s *PrimStream[T]) FindFirst() *OptionalPrim[T] {
	s.terminal()
	v, ok := s.next()
	if !ok {
		return optionalPrimEmpty[T]()
	}
	return optionalPrimOf(v)
}

func (s *PrimStream[T]) FindAny() *OptionalPrim[T] { return s.FindFirst() }

// Optional is java.util.Optional.
type Optional struct {
	value any
}

var emptyOptional = &Optional{}

// OptionalEmpty is Optional.empty: one shared instance, as on the JVM.
func OptionalEmpty() *Optional { return emptyOptional }

// OptionalOf is Optional.of.
func OptionalOf(v any) *Optional { return &Optional{value: nonNullArg(v)} }

// OptionalOfNullable is Optional.ofNullable.
func OptionalOfNullable(v any) *Optional {
	if v == nil {
		return emptyOptional
	}
	return &Optional{value: v}
}

func (o *Optional) Class_() *Class  { return optionalClass }
func (o *Optional) IsPresent() bool { return o.value != nil }
func (o *Optional) IsEmpty() bool   { return o.value == nil }

func (o *Optional) Get() any {
	if o.value == nil {
		panic(NewNoSuchElementException("No value present"))
	}
	return o.value
}

func (o *Optional) OrElseThrow() any { return o.Get() }

func (o *Optional) OrElse(other any) any {
	if o.value != nil {
		return o.value
	}
	return other
}

func (o *Optional) OrElseGet(s Supplier) any {
	if o.value != nil {
		return o.value
	}
	needFn(s == nil)
	return s()
}

// OrElseThrowWith is orElseThrow(Supplier): the supplier returns a
// throwable.
func (o *Optional) OrElseThrowWith(s Supplier) any {
	if o.value != nil {
		return o.value
	}
	needFn(s == nil)
	t, _ := s().(Throwable)
	panic(Throw(t, NullString))
}

func (o *Optional) IfPresent(c Consumer) {
	if o.value != nil {
		needFn(c == nil)
		c(o.value)
	}
}

func (o *Optional) IfPresentOrElse(c Consumer, r Runnable) {
	if o.value != nil {
		c(o.value)
	} else {
		r()
	}
}

func (o *Optional) Map(f Function) *Optional {
	needFn(f == nil)
	if o.value == nil {
		return emptyOptional
	}
	return OptionalOfNullable(f(o.value))
}

func (o *Optional) FlatMap(f Function) *Optional {
	needFn(f == nil)
	if o.value == nil {
		return emptyOptional
	}
	r, _ := nonNullArg(f(o.value)).(*Optional)
	return r
}

func (o *Optional) Filter(p Predicate) *Optional {
	needFn(p == nil)
	if o.value == nil || p(o.value) {
		return o
	}
	return emptyOptional
}

func (o *Optional) Or(s Supplier) *Optional {
	needFn(s == nil)
	if o.value != nil {
		return o
	}
	r, _ := nonNullArg(s()).(*Optional)
	return r
}

func (o *Optional) Stream() *Stream {
	if o.value == nil {
		return StreamEmpty()
	}
	return streamOfSlice([]any{o.value})
}

func (o *Optional) Equals(other any) bool {
	p, ok := other.(*Optional)
	return ok && ObjectsEquals(o.value, p.value)
}

func (o *Optional) HashCode() int32 { return ObjectsHashCode(o.value) }

func (o *Optional) ToString() string {
	if o.value == nil {
		return "Optional.empty"
	}
	return canonical("Optional[" + Str(o.value) + "]")
}

// OptionalPrim is OptionalInt, OptionalLong and OptionalDouble.
type OptionalPrim[T number] struct {
	value   T
	present bool
}

type (
	OptionalInt    = OptionalPrim[int32]
	OptionalLong   = OptionalPrim[int64]
	OptionalDouble = OptionalPrim[float64]
)

func optionalPrimEmpty[T number]() *OptionalPrim[T] { return &OptionalPrim[T]{} }
func optionalPrimOf[T number](v T) *OptionalPrim[T] {
	return &OptionalPrim[T]{value: v, present: true}
}

// OptionalPrimOf is OptionalInt.of and its siblings.
func OptionalPrimOf[T number](v T) *OptionalPrim[T] { return optionalPrimOf(v) }

// OptionalPrimEmpty is OptionalInt.empty and its siblings.
func OptionalPrimEmpty[T number]() *OptionalPrim[T] { return optionalPrimEmpty[T]() }

func (o *OptionalPrim[T]) IsPresent() bool { return o.present }
func (o *OptionalPrim[T]) IsEmpty() bool   { return !o.present }

func (o *OptionalPrim[T]) Get() T {
	if !o.present {
		panic(NewNoSuchElementException("No value present"))
	}
	return o.value
}

func (o *OptionalPrim[T]) OrElse(other T) T {
	if o.present {
		return o.value
	}
	return other
}

func (o *OptionalPrim[T]) OrElseGet(s func() T) T {
	if o.present {
		return o.value
	}
	return s()
}

func (o *OptionalPrim[T]) IfPresent(c func(T)) {
	if o.present {
		c(o.value)
	}
}

func (o *OptionalPrim[T]) Equals(other any) bool {
	p, ok := other.(*OptionalPrim[T])
	if !ok || o.present != p.present {
		return false
	}
	return !o.present || Equals(boxNumber(o.value), boxNumber(p.value))
}

func (o *OptionalPrim[T]) HashCode() int32 {
	if !o.present {
		return 0
	}
	return HashCode(boxNumber(o.value))
}

func (o *OptionalPrim[T]) ToString() string {
	name := "OptionalInt"
	switch any(o.value).(type) {
	case int64:
		name = "OptionalLong"
	case float64:
		name = "OptionalDouble"
	}
	if !o.present {
		return name + ".empty"
	}
	return name + "[" + ToString(boxNumber(o.value)) + "]"
}
