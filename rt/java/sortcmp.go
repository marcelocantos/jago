// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// sortCmp compares two elements; site is the receiver expression of the
// JDK's code at that comparison (used only for natural ordering).
type sortCmp func(x, y any, site string) int32

func comparatorCmp(c Comparator) sortCmp {
	return func(x, y any, _ string) int32 { return c(x, y) }
}

func naturalCmp(x, y any, site string) int32 { return naturalCompare(x, y, site) }

// naturalCompare is ((Comparable) x).compareTo(y) where x is the value of
// the JDK's expression recv: a null x is the NullPointerException naming
// recv, a null y the one the box's or String's compareTo throws, a y of
// another class the ClassCastException of the bridge method's cast, and
// an x that is not Comparable the ClassCastException of the cast.
func naturalCompare(x, y any, recv string) int32 {
	return naturalCompareWhy(x, y, `"`+recv+`"`)
}

// naturalCompareWhy is naturalCompare where the receiver is described by
// why, as the JVM's NullPointerException describes it ("\"a\"", or
// "the return value of \"...\"").
func naturalCompareWhy(x, y any, why string) int32 {
	if x == nil {
		panic(NewNullPointerException(`Cannot invoke "java.lang.Comparable.compareTo(Object)" because ` + why + ` is null`))
	}
	field := func(param string) {
		if y == nil {
			panic(NewNullPointerException(`Cannot read field "value" because "` + param + `" is null`))
		}
	}
	switch v := x.(type) {
	case string:
		field("anotherString")
		s, ok := y.(string)
		if !ok {
			panic(classCast(y, stringClass))
		}
		return StringCompareTo(v, s)
	case *int32:
		field("anotherInteger")
		return IntCompare(*v, *castBox[int32](y, integerClass))
	case *int64:
		field("anotherLong")
		return LongCompare(*v, *castBox[int64](y, longClass))
	case *float64:
		field("anotherDouble")
		return DoubleCompare(*v, *castBox[float64](y, doubleClass))
	case *float32:
		field("anotherFloat")
		return FloatCompare(*v, *castBox[float32](y, floatClass))
	case *int16:
		field("anotherShort")
		return int32(*v) - int32(*castBox[int16](y, shortClass))
	case *int8:
		field("anotherByte")
		return int32(*v) - int32(*castBox[int8](y, byteClass))
	case *uint16:
		field("anotherCharacter")
		return int32(*v) - int32(*castBox[uint16](y, characterClass))
	case *bool:
		field("b")
		return BooleanCompare(*v, *castBox[bool](y, booleanClass))
	}
	return CompareTo(x, y)
}
