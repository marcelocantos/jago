// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The JDK's functional interfaces are Go func types with erased
// signatures, as the JVM sees them: a reference is `any`, a primitive
// its Go type. They are aliases, so a func literal of the right shape
// is the functional interface without a conversion.
type (
	Runnable       = func()
	Callable       = func() any
	Supplier       = func() any
	Consumer       = func(any)
	BiConsumer     = func(any, any)
	Function       = func(any) any
	BiFunction     = func(any, any) any
	UnaryOperator  = func(any) any
	BinaryOperator = func(any, any) any
	Predicate      = func(any) bool
	BiPredicate    = func(any, any) bool
	Comparator     = func(any, any) int32

	ToIntFunction      = func(any) int32
	ToLongFunction     = func(any) int64
	ToDoubleFunction   = func(any) float64
	ToIntBiFunction    = func(any, any) int32
	ToLongBiFunction   = func(any, any) int64
	ToDoubleBiFunction = func(any, any) float64

	IntFunction          = func(int32) any
	IntPredicate         = func(int32) bool
	IntUnaryOperator     = func(int32) int32
	IntBinaryOperator    = func(int32, int32) int32
	IntConsumer          = func(int32)
	IntSupplier          = func() int32
	IntToLongFunction    = func(int32) int64
	IntToDoubleFunction  = func(int32) float64
	ObjIntConsumer       = func(any, int32)
	LongFunction         = func(int64) any
	LongPredicate        = func(int64) bool
	LongUnaryOperator    = func(int64) int64
	LongBinaryOperator   = func(int64, int64) int64
	LongConsumer         = func(int64)
	LongSupplier         = func() int64
	LongToIntFunction    = func(int64) int32
	DoubleFunction       = func(float64) any
	DoublePredicate      = func(float64) bool
	DoubleUnaryOperator  = func(float64) float64
	DoubleBinaryOperator = func(float64, float64) float64
	DoubleConsumer       = func(float64)
	DoubleSupplier       = func() float64
	DoubleToIntFunction  = func(float64) int32
	BooleanSupplier      = func() bool
)

func needFn(nilFn bool) {
	if nilFn {
		panic(NewNullPointerException(NullString))
	}
}

// ComparatorNaturalOrder is Comparator.naturalOrder.
func ComparatorNaturalOrder() Comparator { return naturalOrderCmp }

// ComparatorReverseOrder is Comparator.reverseOrder and
// Collections.reverseOrder().
func ComparatorReverseOrder() Comparator { return reverseOrderCmp }

// ComparatorReversed is Comparator.reversed and
// Collections.reverseOrder(Comparator).
func ComparatorReversed(c Comparator) Comparator { return collectionsReverseOrder(c) }

// ComparatorComparing is Comparator.comparing(Function).
func ComparatorComparing(key Function) Comparator {
	needFn(key == nil)
	return func(a, b any) int32 { return CompareTo(nonNullArg(key(a)), key(b)) }
}

// ComparatorComparingWith is Comparator.comparing(Function, Comparator).
func ComparatorComparingWith(key Function, c Comparator) Comparator {
	needFn(key == nil || c == nil)
	return func(a, b any) int32 { return c(key(a), key(b)) }
}

// ComparatorComparingInt is Comparator.comparingInt.
func ComparatorComparingInt(key ToIntFunction) Comparator {
	needFn(key == nil)
	return func(a, b any) int32 { return IntCompare(key(a), key(b)) }
}

// ComparatorComparingLong is Comparator.comparingLong.
func ComparatorComparingLong(key ToLongFunction) Comparator {
	needFn(key == nil)
	return func(a, b any) int32 { return LongCompare(key(a), key(b)) }
}

// ComparatorComparingDouble is Comparator.comparingDouble.
func ComparatorComparingDouble(key ToDoubleFunction) Comparator {
	needFn(key == nil)
	return func(a, b any) int32 { return DoubleCompare(key(a), key(b)) }
}

// ComparatorThenComparing is Comparator.thenComparing(Comparator).
func ComparatorThenComparing(c, other Comparator) Comparator {
	needFn(other == nil)
	return func(a, b any) int32 {
		if r := c(a, b); r != 0 {
			return r
		}
		return other(a, b)
	}
}

// ComparatorThenComparingKey is Comparator.thenComparing(Function).
func ComparatorThenComparingKey(c Comparator, key Function) Comparator {
	return ComparatorThenComparing(c, ComparatorComparing(key))
}

// ComparatorThenComparingKeyWith is thenComparing(Function, Comparator).
func ComparatorThenComparingKeyWith(c Comparator, key Function, kc Comparator) Comparator {
	return ComparatorThenComparing(c, ComparatorComparingWith(key, kc))
}

// ComparatorThenComparingInt is Comparator.thenComparingInt.
func ComparatorThenComparingInt(c Comparator, key ToIntFunction) Comparator {
	return ComparatorThenComparing(c, ComparatorComparingInt(key))
}

// ComparatorThenComparingLong is Comparator.thenComparingLong.
func ComparatorThenComparingLong(c Comparator, key ToLongFunction) Comparator {
	return ComparatorThenComparing(c, ComparatorComparingLong(key))
}

// ComparatorThenComparingDouble is Comparator.thenComparingDouble.
func ComparatorThenComparingDouble(c Comparator, key ToDoubleFunction) Comparator {
	return ComparatorThenComparing(c, ComparatorComparingDouble(key))
}

// ComparatorNullsFirst is Comparator.nullsFirst.
func ComparatorNullsFirst(c Comparator) Comparator {
	return func(a, b any) int32 {
		switch {
		case a == nil && b == nil:
			return 0
		case a == nil:
			return -1
		case b == nil:
			return 1
		case c == nil:
			return 0
		}
		return c(a, b)
	}
}

// ComparatorNullsLast is Comparator.nullsLast.
func ComparatorNullsLast(c Comparator) Comparator {
	return func(a, b any) int32 {
		switch {
		case a == nil && b == nil:
			return 0
		case a == nil:
			return 1
		case b == nil:
			return -1
		case c == nil:
			return 0
		}
		return c(a, b)
	}
}

// FunctionIdentity is Function.identity and UnaryOperator.identity.
func FunctionIdentity() Function { return func(x any) any { return x } }

// FunctionAndThen is Function.andThen.
func FunctionAndThen(f, after Function) Function {
	needFn(after == nil)
	return func(x any) any { return after(f(x)) }
}

// FunctionCompose is Function.compose.
func FunctionCompose(f, before Function) Function {
	needFn(before == nil)
	return func(x any) any { return f(before(x)) }
}

// BiFunctionAndThen is BiFunction.andThen.
func BiFunctionAndThen(f BiFunction, after Function) BiFunction {
	needFn(after == nil)
	return func(a, b any) any { return after(f(a, b)) }
}

// PredicateAnd is Predicate.and.
func PredicateAnd(p, other Predicate) Predicate {
	needFn(other == nil)
	return func(x any) bool { return p(x) && other(x) }
}

// PredicateOr is Predicate.or.
func PredicateOr(p, other Predicate) Predicate {
	needFn(other == nil)
	return func(x any) bool { return p(x) || other(x) }
}

// PredicateNegate is Predicate.negate and Predicate.not.
func PredicateNegate(p Predicate) Predicate {
	needFn(p == nil)
	return func(x any) bool { return !p(x) }
}

// PredicateIsEqual is Predicate.isEqual.
func PredicateIsEqual(target any) Predicate {
	return func(x any) bool { return ObjectsEquals(target, x) }
}

// ConsumerAndThen is Consumer.andThen.
func ConsumerAndThen(c, after Consumer) Consumer {
	needFn(after == nil)
	return func(x any) { c(x); after(x) }
}

// BinaryOperatorMinBy is BinaryOperator.minBy.
func BinaryOperatorMinBy(c Comparator) BinaryOperator {
	return func(a, b any) any {
		if c(a, b) <= 0 {
			return a
		}
		return b
	}
}

// BinaryOperatorMaxBy is BinaryOperator.maxBy.
func BinaryOperatorMaxBy(c Comparator) BinaryOperator {
	return func(a, b any) any {
		if c(a, b) >= 0 {
			return a
		}
		return b
	}
}

// StringCaseInsensitiveOrder is String.CASE_INSENSITIVE_ORDER.
var StringCaseInsensitiveOrder Comparator = func(a, b any) int32 {
	// The bridge compare(Object, Object) casts both, then compare(String,
	// String) reads s1's and s2's value.
	s1, ok1 := a.(string)
	if !ok1 && a != nil {
		panic(classCast(a, stringClass))
	}
	s2, ok2 := b.(string)
	if !ok2 && b != nil {
		panic(classCast(b, stringClass))
	}
	if a == nil {
		panic(NewNullPointerException(`Cannot read field "value" because "s1" is null`))
	}
	if b == nil {
		panic(NewNullPointerException(`Cannot read field "value" because "s2" is null`))
	}
	return StringCompareToIgnoreCase(s1, s2)
}

// The default methods of the two-argument and primitive functional
// interfaces.

func BiConsumerAndThen(c, after BiConsumer) BiConsumer {
	needFn(after == nil)
	return func(a, b any) { c(a, b); after(a, b) }
}

func BiPredicateAnd(p, other BiPredicate) BiPredicate {
	needFn(other == nil)
	return func(a, b any) bool { return p(a, b) && other(a, b) }
}

func BiPredicateOr(p, other BiPredicate) BiPredicate {
	needFn(other == nil)
	return func(a, b any) bool { return p(a, b) || other(a, b) }
}

func BiPredicateNegate(p BiPredicate) BiPredicate {
	return func(a, b any) bool { return !p(a, b) }
}

func IntPredicateAnd(p, other IntPredicate) IntPredicate {
	needFn(other == nil)
	return func(x int32) bool { return p(x) && other(x) }
}

func IntPredicateOr(p, other IntPredicate) IntPredicate {
	needFn(other == nil)
	return func(x int32) bool { return p(x) || other(x) }
}

func IntPredicateNegate(p IntPredicate) IntPredicate {
	return func(x int32) bool { return !p(x) }
}

func IntUnaryOperatorAndThen(f, after IntUnaryOperator) IntUnaryOperator {
	needFn(after == nil)
	return func(x int32) int32 { return after(f(x)) }
}

func IntUnaryOperatorCompose(f, before IntUnaryOperator) IntUnaryOperator {
	needFn(before == nil)
	return func(x int32) int32 { return f(before(x)) }
}

func IntUnaryOperatorIdentity() IntUnaryOperator { return func(x int32) int32 { return x } }
