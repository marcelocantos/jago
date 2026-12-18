// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// How the sorting and searching code compares two elements.
//
// A sort, a binary search, Collections.min/max and TreeMap all need
// "compare a with b" in one of two forms: through a Comparator the
// caller supplied, or by natural ordering, which is a.compareTo(b) on
// the left element. Natural ordering fails in two ways before any
// comparison happens, and the JVM words both failures the same way
// wherever they arise:
//
//   - a null left element is a NullPointerException whose message
//     names the expression that was null ("a[runHi]", "midVal", "k1");
//   - a left element that is not Comparable is a ClassCastException.
//
// The right element is then handed to a.compareTo, and what that does
// with a null or a foreign argument depends on a's class: each JDK
// class names its own parameter in the null message, and StringBuilder
// casts the argument to StringBuilder (naturalOperand below).

// sortCmp compares two elements for the merge sort. site names, for a
// natural-order comparison, the expression the JVM would report as null
// if the left element were; a Comparator ignores it.
type sortCmp func(a, b any, site string) int32

// naturalCmp is the merge sort's natural ordering.
func naturalCmp(a, b any, site string) int32 { return naturalCompare(a, b, site) }

// comparatorCmp adapts a Comparator, which names no site because the
// comparator itself receives nulls.
func comparatorCmp(c Comparator) sortCmp {
	return func(a, b any, _ string) int32 { return c(a, b) }
}

// naturalCompare is ((Comparable) a).compareTo(b), where name is the
// source expression for a in a null-dereference message.
func naturalCompare(a, b any, name string) int32 {
	if r, ok := naturalFast(a, b); ok {
		return r
	}
	return naturalSlow(a, b, name, "")
}

// naturalCompareWhy is naturalCompare with the null receiver already
// described (a quoted local name, or `the return value of "..."`).
func naturalCompareWhy(a, b any, why string) int32 {
	if r, ok := naturalFast(a, b); ok {
		return r
	}
	return naturalSlow(a, b, "", why)
}

// naturalFast is the comparison of two like boxes or strings, which is
// nearly every key of a sorted collection, in one type switch; ok is
// false for anything else, which naturalSlow handles.
func naturalFast(a, b any) (r int32, ok bool) {
	switch x := a.(type) {
	case *int32:
		if y, isInt := b.(*int32); isInt {
			return IntCompare(*x, *y), true
		}
	case string:
		if y, isStr := b.(string); isStr {
			return StringCompareTo(x, y), true
		}
	case *int64:
		if y, isLong := b.(*int64); isLong {
			return LongCompare(*x, *y), true
		}
	case *float64:
		if y, isDouble := b.(*float64); isDouble {
			return DoubleCompare(*x, *y), true
		}
	}
	return 0, false
}

// naturalSlow is the general case: the receiver is checked for null
// (named by why, or by the quoted name) and for Comparable, then the
// argument is checked, then CompareTo runs (and itself throws the
// ClassCastException for a receiver that is not Comparable).
func naturalSlow(a, b any, name, why string) int32 {
	if a == nil {
		if why == "" {
			why = `"` + name + `"`
		}
		panic(NewNullPointerException(`Cannot invoke "java.lang.Comparable.compareTo(Object)" because ` + why + ` is null`))
	}
	naturalOperand(a, b)
	return CompareTo(a, b)
}

// naturalOperand fails the way a.compareTo(b) does for an argument b it
// cannot take, where the shared CompareTo would not: a null b is a
// NullPointerException that names the parameter the receiver's class
// dereferences (and the field it reads), and a StringBuilder takes only
// another StringBuilder.
func naturalOperand(a, b any) {
	if b == nil {
		param, field := "", "value"
		switch a.(type) {
		case string:
			param = "anotherString"
		case *int32:
			param = "anotherInteger"
		case *int64:
			param = "anotherLong"
		case *float64:
			param = "anotherDouble"
		case *float32:
			param = "anotherFloat"
		case *int16:
			param = "anotherShort"
		case *int8:
			param = "anotherByte"
		case *uint16:
			param = "anotherCharacter"
		case *bool:
			param = "b"
		case *StringBuilder:
			param = "another"
		case *BigInteger:
			param, field = "val", "signum"
		case *BigDecimal:
			param, field = "val", "scale"
		default:
			return
		}
		panic(NewNullPointerException(`Cannot read field "` + field + `" because "` + param + `" is null`))
	}
	if _, ok := a.(*StringBuilder); ok {
		if _, ok := b.(*StringBuilder); !ok {
			panic(classCast(b, stringBuilderClass))
		}
	}
}
