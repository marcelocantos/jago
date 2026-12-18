// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// How the sorts, binary search, Collections.max and min, TreeMap and the
// natural-order comparators ask two objects which comes first.
//
// Written from what JDK 21 does, read by running it (the natural-order
// probe, scripts/sortedprobe/C.java, against rt/java/cmp_probe_test.go):
// a comparison with no Comparator is ((Comparable) x).compareTo(y), and
// what goes wrong shows to a program as an exception whose message names
// the culprit. No OpenJDK source was opened, and the file this replaces
// was moved aside unread. See D-sorted.
//
//   - A null x is the NullPointerException of calling compareTo on it. The
//     JVM's message names the expression that was null, which only the
//     caller knows (the sort's "a[runHi]", binarySearch's "midVal", a
//     comparator's "c1" or the return value of getKey()).
//   - An x that is not Comparable is a ClassCastException to Comparable.
//   - A y of the wrong class is the ClassCastException of the cast in the
//     class's own compareTo bridge: from y's class to x's.
//   - A null y is the NullPointerException of reading a field of the
//     argument. Which field and which parameter name depends on x's class
//     (String's anotherString.value, Integer's anotherInteger.value, ...).
//   - Any other Comparable (a class of the program's own, java.time and
//     so on) decides for itself.

// sortCmp compares two elements; site names the expression holding the
// first for a natural-order comparison (the comparator ignores it).
type sortCmp func(x, y any, site string) int32

// comparatorCmp is a sort's comparison through a Comparator.
func comparatorCmp(c Comparator) sortCmp {
	return func(x, y any, _ string) int32 { return c(x, y) }
}

// naturalCmp is a sort's comparison in natural order.
func naturalCmp(x, y any, site string) int32 { return naturalCompare(x, y, site) }

// naturalCompare is ((Comparable) x).compareTo(y) where x is the value of
// the JDK expression named recv.
func naturalCompare(x, y any, recv string) int32 {
	return naturalCompareWhy(x, y, `"`+recv+`"`)
}

// naturalCompareWhy is naturalCompare where the null receiver is described
// by why exactly as the JVM's message words it: a quoted name, or
// `the return value of "...getKey()"`.
func naturalCompareWhy(x, y any, why string) int32 {
	switch v := x.(type) {
	case nil:
		panic(NewNullPointerException(`Cannot invoke "java.lang.Comparable.compareTo(Object)" because ` + why + ` is null`))
	case string:
		if y == nil {
			panic(nullArgument("anotherString", "value"))
		}
		s, ok := y.(string)
		if !ok {
			panic(classCast(y, stringClass))
		}
		return StringCompareTo(v, s)
	case *int32:
		return IntCompare(*v, *compareArg[int32](y, integerClass, "anotherInteger"))
	case *int64:
		return LongCompare(*v, *compareArg[int64](y, longClass, "anotherLong"))
	case *float64:
		return DoubleCompare(*v, *compareArg[float64](y, doubleClass, "anotherDouble"))
	case *float32:
		return FloatCompare(*v, *compareArg[float32](y, floatClass, "anotherFloat"))
	case *int16:
		return int32(*v) - int32(*compareArg[int16](y, shortClass, "anotherShort"))
	case *int8:
		return int32(*v) - int32(*compareArg[int8](y, byteClass, "anotherByte"))
	case *uint16:
		return int32(*v) - int32(*compareArg[uint16](y, characterClass, "anotherCharacter"))
	case *bool:
		return BooleanCompare(*v, *compareArg[bool](y, booleanClass, "b"))
	case *StringBuilder:
		if y == nil {
			panic(nullArgument("another", "value"))
		}
		o, ok := y.(*StringBuilder)
		if !ok {
			panic(classCast(y, stringBuilderClass))
		}
		return StringCompareTo(v.ToString(), o.ToString())
	case *BigInteger:
		if y == nil {
			panic(nullArgument("val", "signum"))
		}
		o, ok := y.(*BigInteger)
		if !ok {
			panic(classCast(y, bigIntegerClass))
		}
		return int32(v.v.Cmp(o.v))
	}
	return CompareTo(x, y)
}

// compareArg is the argument of a box's compareTo: a y of another class is
// a ClassCastException, a null y a NullPointerException on reading the
// box's value from the parameter called param.
func compareArg[T any](y any, class *Class, param string) *T {
	if y == nil {
		panic(nullArgument(param, "value"))
	}
	p, ok := y.(*T)
	if !ok {
		panic(classCast(y, class))
	}
	return p
}

// nullArgument is the helpful NullPointerException of a compareTo that
// reads field of its null parameter param.
func nullArgument(param, field string) Throwable {
	return NewNullPointerException(`Cannot read field "` + field + `" because "` + param + `" is null`)
}
