// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// ScopedValue (final in Java 25, JEP 506) and the stream Gatherers of
// Java 24 (JEP 485): the built-in gatherers windowFixed, windowSliding,
// fold and scan, and Stream.gather. A user-written Gatherer
// (Gatherer.of, ofSequential) is not modelled.

var (
	scopedValueClass = jdkClass("java.lang.ScopedValue", KindClass)
	carrierClass     = jdkClass("java.lang.ScopedValue$Carrier", KindClass)
	gathererClass    = jdkClass("java.util.stream.Gatherers$GathererImpl", KindClass)
)

// ScopedValue is java.lang.ScopedValue. A binding lives on the thread
// token that made it; a thread the program starts has none (only a
// structured-concurrency scope, which Java 25 has in preview, passes its
// bindings on).
type ScopedValue struct{ Object }

// Carrier is ScopedValue.Carrier: the bindings made by where calls.
type Carrier struct {
	Object
	key   *ScopedValue
	value any
	prev  *Carrier
}

type scopedFrame struct {
	carrier *Carrier
	prev    *scopedFrame
}

func (v *ScopedValue) Class_() *Class { return scopedValueClass }
func (c *Carrier) Class_() *Class     { return carrierClass }

// ScopedValueNewInstance is ScopedValue.newInstance.
func ScopedValueNewInstance() *ScopedValue {
	v := &ScopedValue{}
	v.SetSelf(v)
	return v
}

// ScopedValueWhere is ScopedValue.where(key, value).
func ScopedValueWhere(key *ScopedValue, value any) *Carrier {
	return carrierWhere(key, value, nil)
}

func carrierWhere(key *ScopedValue, value any, prev *Carrier) *Carrier {
	if key == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.ScopedValue.bitmask()\" because \"key\" is null"))
	}
	c := &Carrier{key: key, value: value, prev: prev}
	c.SetSelf(c)
	return c
}

// Where is Carrier.where.
func (c *Carrier) Where(key *ScopedValue, value any) *Carrier {
	return carrierWhere(key, value, c)
}

// Get is Carrier.get(ScopedValue): what this carrier binds, whatever the
// thread has.
func (c *Carrier) Get(key *ScopedValue) any {
	for k := c; k != nil; k = k.prev {
		if k.key == key {
			return k.value
		}
	}
	panic(NewNoSuchElementException("No mapping present"))
}

func (c *Carrier) with(th *Thread, f func()) {
	prev := th.scoped
	th.scoped = &scopedFrame{carrier: c, prev: prev}
	defer func() { th.scoped = prev }()
	f()
}

// Run is Carrier.run(Runnable).
func (c *Carrier) Run(th *Thread, r Runnable) {
	if r == nil {
		panic(NewNullPointerException(NullString))
	}
	c.with(th, r)
}

// Call is Carrier.call(CallableOp).
func (c *Carrier) Call(th *Thread, op Callable) any {
	if op == nil {
		panic(NewNullPointerException(NullString))
	}
	var out any
	c.with(th, func() { out = op() })
	return out
}

// find is the binding of v on the thread: the most recent where.
func (v *ScopedValue) find(th *Thread) (any, bool) {
	for f := th.scoped; f != nil; f = f.prev {
		for k := f.carrier; k != nil; k = k.prev {
			if k.key == v {
				return k.value, true
			}
		}
	}
	return nil, false
}

// Get is ScopedValue.get.
func (v *ScopedValue) Get(th *Thread) any {
	if val, ok := v.find(th); ok {
		return val
	}
	panic(NewNoSuchElementException("ScopedValue not bound"))
}

// IsBound is ScopedValue.isBound.
func (v *ScopedValue) IsBound(th *Thread) bool {
	_, ok := v.find(th)
	return ok
}

// OrElse is ScopedValue.orElse: the other value must not be null.
func (v *ScopedValue) OrElse(th *Thread, other any) any {
	if other == nil {
		panic(NewNullPointerException(NullString))
	}
	if val, ok := v.find(th); ok {
		return val
	}
	return other
}

// OrElseThrow is ScopedValue.orElseThrow(Supplier).
func (v *ScopedValue) OrElseThrow(th *Thread, supplier Supplier) any {
	needFn(supplier == nil)
	if val, ok := v.find(th); ok {
		return val
	}
	x := supplier()
	if t, ok := x.(Throwable); ok {
		panic(t.Self())
	}
	panic(NewNullPointerException(NullString))
}

// Gatherer is java.util.stream.Gatherer, for the built-in gatherers: a
// transformation of one stream into another.
type Gatherer struct {
	Object
	apply func(src *Stream) *Stream
}

func (g *Gatherer) Class_() *Class { return gathererClass }

func newGatherer(apply func(src *Stream) *Stream) *Gatherer {
	g := &Gatherer{apply: apply}
	g.SetSelf(g)
	return g
}

// StreamGather is Stream.gather(Gatherer).
func StreamGather(s *Stream, g *Gatherer) *Stream {
	if g == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.stream.Gatherer.integrator()\" because \"gatherer\" is null"))
	}
	s.use()
	out := g.apply(&Stream{next: s.next, size: -1})
	out.close = s.close
	return out
}

// AndThen is Gatherer.andThen(Gatherer): this gatherer's output goes
// through the next one.
func (g *Gatherer) AndThen(next *Gatherer) *Gatherer {
	if next == nil {
		panic(NewNullPointerException(NullString))
	}
	return newGatherer(func(src *Stream) *Stream { return next.apply(g.apply(src)) })
}

// immutableWindow is the list a window gatherer hands on: immutable, nulls
// allowed (ImmutableCollections.listFromTrustedArrayNullsAllowed).
func immutableWindow(elems []any) List {
	return immutableList(append([]any(nil), elems...), immutableListClass)
}

// GatherersWindowFixed is Gatherers.windowFixed(int).
func GatherersWindowFixed(size int32) *Gatherer {
	if size < 1 {
		panic(NewIllegalArgumentException("'windowSize' must be greater than zero"))
	}
	return newGatherer(func(src *Stream) *Stream {
		var window []any
		done := false
		return &Stream{size: -1, next: func() (any, bool) {
			if done {
				return nil, false
			}
			for {
				v, ok := src.next()
				if !ok {
					done = true
					if len(window) > 0 {
						last := window
						window = nil
						return immutableWindow(last), true
					}
					return nil, false
				}
				window = append(window, v)
				if int32(len(window)) == size {
					full := window
					window = nil
					return immutableWindow(full), true
				}
			}
		}}
	})
}

// GatherersWindowSliding is Gatherers.windowSliding(int): a window of
// the size slides by one element; a stream shorter than the size gives
// one short window.
func GatherersWindowSliding(size int32) *Gatherer {
	if size < 1 {
		panic(NewIllegalArgumentException("'windowSize' must be greater than zero"))
	}
	return newGatherer(func(src *Stream) *Stream {
		var window []any
		first, done := true, false
		return &Stream{size: -1, next: func() (any, bool) {
			if done {
				return nil, false
			}
			for {
				v, ok := src.next()
				if !ok {
					done = true
					if first && len(window) > 0 {
						return immutableWindow(window), true
					}
					return nil, false
				}
				window = append(window, v)
				if int32(len(window)) == size {
					out := immutableWindow(window)
					window = append([]any(nil), window[1:]...)
					first = false
					return out, true
				}
			}
		}}
	})
}

// GatherersFold is Gatherers.fold(Supplier, BiFunction): one element, the
// fold of the stream from the initial value (which an empty stream gives).
func GatherersFold(initial Supplier, folder BiFunction) *Gatherer {
	needFn(initial == nil || folder == nil)
	return newGatherer(func(src *Stream) *Stream {
		done := false
		return &Stream{size: -1, next: func() (any, bool) {
			if done {
				return nil, false
			}
			done = true
			acc := initial()
			for {
				v, ok := src.next()
				if !ok {
					return acc, true
				}
				acc = folder(acc, v)
			}
		}}
	})
}

// GatherersScan is Gatherers.scan(Supplier, BiFunction): each running
// value after the initial one.
func GatherersScan(initial Supplier, scanner BiFunction) *Gatherer {
	needFn(initial == nil || scanner == nil)
	return newGatherer(func(src *Stream) *Stream {
		started := false
		var cur any
		return &Stream{size: -1, next: func() (any, bool) {
			if !started {
				started = true
				cur = initial()
			}
			v, ok := src.next()
			if !ok {
				return nil, false
			}
			cur = scanner(cur, v)
			return cur, true
		}}
	})
}
