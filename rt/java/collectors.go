// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// Collector is java.util.stream.Collector: a mutable container, an
// accumulator into it and an optional finisher.
type Collector struct {
	supplier    func() any
	accumulator func(acc, e any)
	finisher    func(acc any) any
}

// CollectorOf builds a collector from its parts (Collector.of).
func CollectorOf(supplier Supplier, accumulator BiConsumer, finisher Function) *Collector {
	return &Collector{supplier: supplier, accumulator: accumulator, finisher: finisher}
}

func (c *Collector) finish(acc any) any {
	if c.finisher == nil {
		return acc
	}
	return c.finisher(acc)
}

// CollectorsToList is Collectors.toList: an ArrayList.
func CollectorsToList() *Collector {
	return &Collector{
		supplier:    func() any { return NewArrayList() },
		accumulator: func(acc, e any) { acc.(List).Add(e) },
	}
}

// CollectorsToUnmodifiableList is Collectors.toUnmodifiableList.
func CollectorsToUnmodifiableList() *Collector {
	c := CollectorsToList()
	c.finisher = func(acc any) any { return ListOf(acc.(List).ToArray()) }
	return c
}

// CollectorsToSet is Collectors.toSet: a HashSet.
func CollectorsToSet() *Collector {
	return &Collector{
		supplier:    func() any { return NewHashSet() },
		accumulator: func(acc, e any) { acc.(Set).Add(e) },
	}
}

// CollectorsToUnmodifiableSet is Collectors.toUnmodifiableSet.
func CollectorsToUnmodifiableSet() *Collector {
	c := CollectorsToSet()
	c.finisher = func(acc any) any { return SetCopyOf(acc.(Set)) }
	return c
}

// CollectorsToCollection is Collectors.toCollection(supplier).
func CollectorsToCollection(s Supplier) *Collector {
	needFn(s == nil)
	return &Collector{
		supplier:    s,
		accumulator: func(acc, e any) { acc.(Collection).Add(e) },
	}
}

// CollectorsToMap is Collectors.toMap(key, value): a HashMap; a
// duplicate key is an IllegalStateException.
func CollectorsToMap(key, value Function) *Collector {
	needFn(key == nil || value == nil)
	return &Collector{
		supplier: func() any { return NewHashMap() },
		accumulator: func(acc, e any) {
			k := key(e)
			v := nonNullArg(value(e))
			if old := acc.(Map).PutIfAbsent(k, v); old != nil {
				panic(NewIllegalStateException(canonical("Duplicate key " + Str(k) + " (attempted merging values " + Str(old) + " and " + Str(v) + ")")))
			}
		},
	}
}

// CollectorsToMapMerge is Collectors.toMap(key, value, merge).
func CollectorsToMapMerge(key, value Function, merge BinaryOperator) *Collector {
	return CollectorsToMapMergeInto(key, value, merge, func() any { return NewHashMap() })
}

// CollectorsToMapMergeInto is Collectors.toMap(key, value, merge,
// mapFactory).
func CollectorsToMapMergeInto(key, value Function, merge BinaryOperator, factory Supplier) *Collector {
	needFn(key == nil || value == nil || merge == nil || factory == nil)
	return &Collector{
		supplier:    factory,
		accumulator: func(acc, e any) { acc.(Map).Merge(key(e), value(e), merge) },
	}
}

type joiner struct {
	b     strings.Builder
	first bool
}

// CollectorsJoining is Collectors.joining().
func CollectorsJoining() *Collector { return CollectorsJoiningWith("", "", "") }

// CollectorsJoiningSep is Collectors.joining(delimiter).
func CollectorsJoiningSep(sep any) *Collector { return CollectorsJoiningWith(sep, "", "") }

// CollectorsJoiningWith is Collectors.joining(delimiter, prefix,
// suffix).
func CollectorsJoiningWith(sep, prefix, suffix any) *Collector {
	d := CharSequenceToString(nonNullArg(sep))
	p := CharSequenceToString(nonNullArg(prefix))
	s := CharSequenceToString(nonNullArg(suffix))
	return &Collector{
		supplier: func() any { return &joiner{first: true} },
		accumulator: func(acc, e any) {
			j := acc.(*joiner)
			if !j.first {
				j.b.WriteString(d)
			}
			j.first = false
			j.b.WriteString(charSeqElem(e))
		},
		finisher: func(acc any) any { return canonical(p + acc.(*joiner).b.String() + s) },
	}
}

// CollectorsGroupingBy is Collectors.groupingBy(classifier).
func CollectorsGroupingBy(classifier Function) *Collector {
	return CollectorsGroupingByInto(classifier, func() any { return NewHashMap() }, CollectorsToList())
}

// CollectorsGroupingByDown is Collectors.groupingBy(classifier,
// downstream).
func CollectorsGroupingByDown(classifier Function, down *Collector) *Collector {
	return CollectorsGroupingByInto(classifier, func() any { return NewHashMap() }, down)
}

// CollectorsGroupingByInto is Collectors.groupingBy(classifier,
// mapFactory, downstream).
func CollectorsGroupingByInto(classifier Function, factory Supplier, down *Collector) *Collector {
	needFn(classifier == nil || factory == nil)
	if down == nil {
		panic(NewNullPointerException(NullString))
	}
	c := &Collector{
		supplier: factory,
		accumulator: func(acc, e any) {
			k := classifier(e)
			if k == nil {
				panic(NewNullPointerException("element cannot be mapped to a null key"))
			}
			container := acc.(Map).ComputeIfAbsent(k, func(any) any { return down.supplier() })
			down.accumulator(container, e)
		},
	}
	if down.finisher != nil {
		c.finisher = func(acc any) any {
			acc.(Map).ReplaceAll(func(k, v any) any { return down.finisher(v) })
			return acc
		}
	}
	return c
}

// CollectorsPartitioningBy is Collectors.partitioningBy(predicate).
func CollectorsPartitioningBy(p Predicate) *Collector {
	return CollectorsPartitioningByDown(p, CollectorsToList())
}

// CollectorsPartitioningByDown is Collectors.partitioningBy(predicate,
// downstream). The result always has both keys, false first.
func CollectorsPartitioningByDown(p Predicate, down *Collector) *Collector {
	needFn(p == nil)
	type parts struct{ f, t any }
	return &Collector{
		supplier: func() any { return &parts{f: down.supplier(), t: down.supplier()} },
		accumulator: func(acc, e any) {
			ps := acc.(*parts)
			if p(e) {
				down.accumulator(ps.t, e)
			} else {
				down.accumulator(ps.f, e)
			}
		},
		finisher: func(acc any) any {
			ps := acc.(*parts)
			m := newLinkedHashMap()
			m.Put(BoxBool(false), down.finish(ps.f))
			m.Put(BoxBool(true), down.finish(ps.t))
			m.readOnly = true
			return m
		},
	}
}

// CollectorsCounting is Collectors.counting: a Long.
func CollectorsCounting() *Collector {
	return &Collector{
		supplier:    func() any { return new(int64) },
		accumulator: func(acc, e any) { *acc.(*int64)++ },
		finisher:    func(acc any) any { return BoxLong(*acc.(*int64)) },
	}
}

// CollectorsSummingInt is Collectors.summingInt: an Integer.
func CollectorsSummingInt(f ToIntFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    func() any { return new(int32) },
		accumulator: func(acc, e any) { *acc.(*int32) += f(e) },
		finisher:    func(acc any) any { return BoxInt(*acc.(*int32)) },
	}
}

// CollectorsSummingLong is Collectors.summingLong: a Long.
func CollectorsSummingLong(f ToLongFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    func() any { return new(int64) },
		accumulator: func(acc, e any) { *acc.(*int64) += f(e) },
		finisher:    func(acc any) any { return BoxLong(*acc.(*int64)) },
	}
}

// CollectorsSummingDouble is Collectors.summingDouble: a Double,
// compensated as the JDK sums.
func CollectorsSummingDouble(f ToDoubleFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    func() any { return &kahan{} },
		accumulator: func(acc, e any) { acc.(*kahan).add(f(e)) },
		finisher:    func(acc any) any { return BoxDouble(acc.(*kahan).sum()) },
	}
}

type average struct {
	sum   int64
	count int64
	k     kahan
}

// CollectorsAveragingInt is Collectors.averagingInt: a Double.
func CollectorsAveragingInt(f ToIntFunction) *Collector {
	needFn(f == nil)
	return CollectorsAveragingLong(func(e any) int64 { return int64(f(e)) })
}

// CollectorsAveragingLong is Collectors.averagingLong: a Double.
func CollectorsAveragingLong(f ToLongFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier: func() any { return &average{} },
		accumulator: func(acc, e any) {
			a := acc.(*average)
			a.sum += f(e)
			a.count++
		},
		finisher: func(acc any) any {
			a := acc.(*average)
			if a.count == 0 {
				return BoxDouble(0)
			}
			return BoxDouble(float64(a.sum) / float64(a.count))
		},
	}
}

// CollectorsAveragingDouble is Collectors.averagingDouble: a Double.
func CollectorsAveragingDouble(f ToDoubleFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier: func() any { return &average{} },
		accumulator: func(acc, e any) {
			a := acc.(*average)
			a.k.add(f(e))
			a.count++
		},
		finisher: func(acc any) any {
			a := acc.(*average)
			if a.count == 0 {
				return BoxDouble(0)
			}
			return BoxDouble(a.k.sum() / float64(a.count))
		},
	}
}

// CollectorsMapping is Collectors.mapping(mapper, downstream).
func CollectorsMapping(f Function, down *Collector) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    down.supplier,
		accumulator: func(acc, e any) { down.accumulator(acc, f(e)) },
		finisher:    down.finisher,
	}
}

// CollectorsFiltering is Collectors.filtering(predicate, downstream).
func CollectorsFiltering(p Predicate, down *Collector) *Collector {
	needFn(p == nil)
	return &Collector{
		supplier: down.supplier,
		accumulator: func(acc, e any) {
			if p(e) {
				down.accumulator(acc, e)
			}
		},
		finisher: down.finisher,
	}
}

// CollectorsFlatMapping is Collectors.flatMapping(mapper, downstream).
func CollectorsFlatMapping(f Function, down *Collector) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier: down.supplier,
		accumulator: func(acc, e any) {
			if s, _ := f(e).(*Stream); s != nil {
				s.ForEach(func(x any) { down.accumulator(acc, x) })
			}
		},
		finisher: down.finisher,
	}
}

// CollectorsCollectingAndThen is Collectors.collectingAndThen.
func CollectorsCollectingAndThen(down *Collector, f Function) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    down.supplier,
		accumulator: down.accumulator,
		finisher:    func(acc any) any { return f(down.finish(acc)) },
	}
}

type reduceBox struct {
	value   any
	present bool
}

// CollectorsReducing is Collectors.reducing(op): an Optional.
func CollectorsReducing(op BinaryOperator) *Collector {
	needFn(op == nil)
	return &Collector{
		supplier: func() any { return &reduceBox{} },
		accumulator: func(acc, e any) {
			b := acc.(*reduceBox)
			if b.present {
				b.value = op(b.value, e)
			} else {
				b.value, b.present = e, true
			}
		},
		finisher: func(acc any) any { return OptionalOfNullable(acc.(*reduceBox).value) },
	}
}

// CollectorsReducingIdentity is Collectors.reducing(identity, op).
func CollectorsReducingIdentity(identity any, op BinaryOperator) *Collector {
	needFn(op == nil)
	return &Collector{
		supplier:    func() any { return &reduceBox{value: identity} },
		accumulator: func(acc, e any) { b := acc.(*reduceBox); b.value = op(b.value, e) },
		finisher:    func(acc any) any { return acc.(*reduceBox).value },
	}
}

// CollectorsMinBy is Collectors.minBy.
func CollectorsMinBy(c Comparator) *Collector { return CollectorsReducing(BinaryOperatorMinBy(c)) }

// CollectorsMaxBy is Collectors.maxBy.
func CollectorsMaxBy(c Comparator) *Collector { return CollectorsReducing(BinaryOperatorMaxBy(c)) }
