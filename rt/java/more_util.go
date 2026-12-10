// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"cmp"
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// Members of the collections, String and Character that the wider
// corpus found missing.

// SubMapInclusive is TreeMap.subMap(from, fromInclusive, to,
// toInclusive): a snapshot.
func (m *TreeMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) *TreeMap {
	if m.compare(from, to) > 0 {
		panic(NewIllegalArgumentException("fromKey > toKey"))
	}
	return m.sub(m.bound(from, !fromInc), m.bound(to, toInc))
}

// Comparator is TreeMap.comparator(): null for the natural order.
func (m *TreeMap) Comparator() Comparator { return m.cmp }

// NewTreeMapOfSorted is `new TreeMap<>(SortedMap)`: the same order.
func NewTreeMapOfSorted(src *TreeMap) *TreeMap {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	out := src.sub(0, len(src.entries))
	return out
}

// KeySetSorted is navigableKeySet(): the keys as a sorted set (a
// snapshot).
func (m *TreeMap) KeySetSorted() *TreeSet { return newTreeSet(m.sub(0, len(m.entries))) }

// DescendingKeySetSorted is descendingKeySet().
func (m *TreeMap) DescendingKeySetSorted() *TreeSet { return newTreeSet(m.DescendingMap()) }

// HeadSetInclusive is TreeSet.headSet(to, inclusive).
func (s *TreeSet) HeadSetInclusive(to any, inclusive bool) *TreeSet {
	return newTreeSet(s.tm.HeadMapInclusive(to, inclusive))
}

// TailSetInclusive is TreeSet.tailSet(from, inclusive).
func (s *TreeSet) TailSetInclusive(from any, inclusive bool) *TreeSet {
	return newTreeSet(s.tm.TailMapInclusive(from, inclusive))
}

// SubSetInclusive is TreeSet.subSet(from, fromInclusive, to,
// toInclusive).
func (s *TreeSet) SubSetInclusive(from any, fromInc bool, to any, toInc bool) *TreeSet {
	return newTreeSet(s.tm.SubMapInclusive(from, fromInc, to, toInc))
}

// Comparator is TreeSet.comparator().
func (s *TreeSet) Comparator() Comparator { return s.tm.cmp }

// DequeRemoveFirstOccurrence is Deque.removeFirstOccurrence.
func DequeRemoveFirstOccurrence(d Deque, o any) bool { return d.Remove(o) }

// DequeRemoveLastOccurrence is Deque.removeLastOccurrence.
func DequeRemoveLastOccurrence(d Deque, o any) bool {
	for it := d.DescendingIterator(); it.HasNext(); {
		if Equals(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

// CollectionsBinarySearch is Collections.binarySearch(list, key) and,
// with a comparator, binarySearch(list, key, comparator).
func CollectionsBinarySearch(l List, key any, c Comparator) int32 {
	if c == nil {
		c = ComparatorNaturalOrder()
	}
	low, high := int32(0), l.Size()-1
	for low <= high {
		mid := int32(uint32(low+high) >> 1)
		cmp := c(l.Get(mid), key)
		switch {
		case cmp < 0:
			low = mid + 1
		case cmp > 0:
			high = mid - 1
		default:
			return mid
		}
	}
	return -(low + 1)
}

// CollectionsRotate is Collections.rotate.
func CollectionsRotate(l List, distance int32) {
	n := l.Size()
	if n == 0 {
		return
	}
	d := distance % n
	if d < 0 {
		d += n
	}
	if d == 0 {
		return
	}
	old := l.ToArray()
	for i, v := range old {
		l.Set((int32(i)+d)%n, v)
	}
}

// CollectionsFill is Collections.fill.
func CollectionsFill(l List, v any) {
	for i, n := int32(0), l.Size(); i < n; i++ {
		l.Set(i, v)
	}
}

// CollectionsDisjoint is Collections.disjoint.
func CollectionsDisjoint(a, b Collection) bool {
	if a == nil || b == nil {
		panic(NewNullPointerException(NullString))
	}
	for it := a.Iterator(); it.HasNext(); {
		if b.Contains(it.Next()) {
			return false
		}
	}
	return true
}

// StringContentEquals is String.contentEquals(CharSequence).
func StringContentEquals(s string, cs any) bool {
	return s == CharSequenceToString(nonNullArg(cs))
}

// StringRegionMatches is String.regionMatches, with and without
// ignoreCase.
func StringRegionMatches(s string, ignoreCase bool, toffset int32, other string, ooffset, n int32) bool {
	a, b := units(s), units(argString(other))
	if ooffset < 0 || toffset < 0 || int64(toffset) > int64(len(a))-int64(n) || int64(ooffset) > int64(len(b))-int64(n) {
		return false
	}
	for i := int32(0); i < n; i++ {
		x, y := a[toffset+i], b[ooffset+i]
		if x == y {
			continue
		}
		if !ignoreCase {
			return false
		}
		ux, uy := CharacterToUpperCase(x), CharacterToUpperCase(y)
		if ux != uy && CharacterToLowerCase(ux) != CharacterToLowerCase(uy) {
			return false
		}
	}
	return true
}

// StringCodePointCount is String.codePointCount.
func StringCodePointCount(s string, begin, end int32) int32 {
	u := units(s)
	if begin < 0 || begin > end || int(end) > len(u) {
		panic(NewIndexOutOfBoundsException(NullString))
	}
	n := int32(0)
	for i := begin; i < end; i++ {
		n++
		if u[i] >= 0xD800 && u[i] <= 0xDBFF && i+1 < end && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			i++
		}
	}
	return n
}

// StringCodePoints is String.codePoints().
func StringCodePoints(s string) *IntStream {
	u := units(s)
	var out []int32
	for i := 0; i < len(u); i++ {
		c := int32(u[i])
		if c >= 0xD800 && c <= 0xDBFF && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			c = 0x10000 + (c-0xD800)<<10 + int32(u[i+1]) - 0xDC00
			i++
		}
		out = append(out, c)
	}
	i := 0
	return newIntStream(func() (int32, bool) {
		if i >= len(out) {
			return 0, false
		}
		i++
		return out[i-1], true
	})
}

// StringOffsetByCodePoints is String.offsetByCodePoints.
func StringOffsetByCodePoints(s string, index, offset int32) int32 {
	u := units(s)
	if index < 0 || int(index) > len(u) {
		panic(NewIndexOutOfBoundsException(NullString))
	}
	x := index
	for ; offset > 0; offset-- {
		if int(x) >= len(u) {
			panic(NewIndexOutOfBoundsException(NullString))
		}
		if u[x] >= 0xD800 && u[x] <= 0xDBFF && int(x)+1 < len(u) && u[x+1] >= 0xDC00 && u[x+1] <= 0xDFFF {
			x++
		}
		x++
	}
	for ; offset < 0; offset++ {
		if x <= 0 {
			panic(NewIndexOutOfBoundsException(NullString))
		}
		x--
		if u[x] >= 0xDC00 && u[x] <= 0xDFFF && x > 0 && u[x-1] >= 0xD800 && u[x-1] <= 0xDBFF {
			x--
		}
	}
	return x
}

// StringIndent is String.indent(n).
func StringIndent(s string, n int32) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	rest := s
	for len(rest) > 0 {
		line := rest
		i := strings.IndexAny(rest, "\r\n")
		if i < 0 {
			rest = ""
		} else {
			line = rest[:i]
			if rest[i] == '\r' && i+1 < len(rest) && rest[i+1] == '\n' {
				i++
			}
			rest = rest[i+1:]
		}
		switch {
		case n > 0:
			b.WriteString(strings.Repeat(" ", int(n)))
		case n < 0:
			cut := 0
			for _, r := range line {
				if cut >= int(-n) || !IsWhitespaceCodePoint(r) {
					break
				}
				cut++
				line = line[len(string(r)):]
			}
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return canonical(b.String())
}

// The code point forms of the Character classifications.
func CharacterIsLetterCP(cp int32) bool { return unicode.IsLetter(rune(cp)) }
func CharacterIsDigitCP(cp int32) bool  { return unicode.IsDigit(rune(cp)) }
func CharacterIsLetterOrDigitCP(cp int32) bool {
	return unicode.IsLetter(rune(cp)) || unicode.IsDigit(rune(cp))
}
func CharacterIsWhitespaceCP(cp int32) bool { return IsWhitespaceCodePoint(rune(cp)) }
func CharacterIsUpperCaseCP(cp int32) bool {
	return unicode.IsUpper(rune(cp)) || unicode.Is(unicode.Other_Uppercase, rune(cp))
}
func CharacterIsLowerCaseCP(cp int32) bool {
	return unicode.IsLower(rune(cp)) || unicode.Is(unicode.Other_Lowercase, rune(cp))
}
func CharacterToUpperCaseCP(cp int32) int32 { return int32(unicode.ToUpper(rune(cp))) }
func CharacterToLowerCaseCP(cp int32) int32 { return int32(unicode.ToLower(rune(cp))) }

// ArraysBinarySearch is Arrays.binarySearch on a primitive or
// reference array in natural order.
func ArraysBinarySearch[T any](a []T, key T, cmp func(a, b T) int32) int32 {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	low, high := 0, len(a)-1
	for low <= high {
		mid := int(uint(low+high) >> 1)
		c := cmp(a[mid], key)
		switch {
		case c < 0:
			low = mid + 1
		case c > 0:
			high = mid - 1
		default:
			return int32(mid)
		}
	}
	return int32(-(low + 1))
}

// ArraysDeepToString is Arrays.deepToString: nested arrays are
// printed element by element.
func ArraysDeepToString(a any) string {
	v := reflect.ValueOf(a)
	if a == nil || v.Kind() == reflect.Slice && v.IsNil() {
		return "null"
	}
	var b strings.Builder
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		b.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			e := v.Index(i)
			for e.Kind() == reflect.Interface && !e.IsNil() {
				e = e.Elem()
			}
			switch {
			case e.Kind() == reflect.Slice && e.IsNil():
				b.WriteString("null")
			case e.Kind() == reflect.Slice:
				walk(e)
			case e.Kind() == reflect.Interface:
				b.WriteString("null")
			case e.Kind() == reflect.Uint16:
				b.WriteString(CharToString(uint16(e.Uint())))
			case e.Kind() == reflect.Int32, e.Kind() == reflect.Int16, e.Kind() == reflect.Int8:
				b.WriteString(IntToString(int32(e.Int())))
			case e.Kind() == reflect.Int64:
				b.WriteString(LongToString(e.Int()))
			case e.Kind() == reflect.Bool:
				b.WriteString(BooleanToString(e.Bool()))
			case e.Kind() == reflect.Float64:
				b.WriteString(DoubleToString(e.Float()))
			case e.Kind() == reflect.Float32:
				b.WriteString(FloatToString(float32(e.Float())))
			case e.Kind() == reflect.String:
				b.WriteString(Str(SAny(e.String())))
			default:
				b.WriteString(Str(e.Interface()))
			}
		}
		b.WriteByte(']')
	}
	walk(v)
	return canonical(b.String())
}

func arrayRangeCheck(length int, from, to int32) {
	if from > to {
		panic(NewIllegalArgumentException("fromIndex(" + IntToString(from) + ") > toIndex(" + IntToString(to) + ")"))
	}
	if from < 0 {
		panic(New1((*ArrayIndexOutOfBoundsException).InitM, "Array index out of range: "+IntToString(from)))
	}
	if int(to) > length {
		panic(New1((*ArrayIndexOutOfBoundsException).InitM, "Array index out of range: "+IntToString(to)))
	}
}

// ArraysSortRange is Arrays.sort(a, from, to) on a primitive array.
func ArraysSortRange[T cmp.Ordered](a []T, from, to int32) {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	arrayRangeCheck(len(a), from, to)
	slices.Sort(a[from:to])
}

// ArraysFillRange is Arrays.fill(a, from, to, value).
func ArraysFillRange[T any](a []T, from, to int32, v T) {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	arrayRangeCheck(len(a), from, to)
	for i := from; i < to; i++ {
		a[i] = v
	}
}

// ArraysCopyOfRef is Arrays.copyOf on an array of references: the new
// elements are null.
func ArraysCopyOfRef[S ~[]E, E any](a S, n int32) S {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	if n < 0 {
		panic(NewNegativeArraySizeException(IntToString(n)))
	}
	out := S(NewArray[E](n))
	k := copy(out, a)
	// A null String is the sentinel, not Go's zero string.
	if strs, ok := any([]E(out)).([]string); ok {
		for i := k; i < len(strs); i++ {
			strs[i] = NullString
		}
	}
	return out
}

// ArraysDeepEquals is Arrays.deepEquals.
func ArraysDeepEquals(a, b any) bool {
	var eq func(x, y reflect.Value) bool
	eq = func(x, y reflect.Value) bool {
		for x.Kind() == reflect.Interface && !x.IsNil() {
			x = x.Elem()
		}
		for y.Kind() == reflect.Interface && !y.IsNil() {
			y = y.Elem()
		}
		xs, ys := x.Kind() == reflect.Slice, y.Kind() == reflect.Slice
		if xs != ys {
			return false
		}
		if !xs {
			var xv, yv any
			if x.IsValid() && !(x.Kind() == reflect.Interface && x.IsNil()) {
				xv = x.Interface()
			}
			if y.IsValid() && !(y.Kind() == reflect.Interface && y.IsNil()) {
				yv = y.Interface()
			}
			return Equals(Any(xv), Any(yv))
		}
		if x.IsNil() || y.IsNil() {
			return x.IsNil() && y.IsNil()
		}
		if x.Len() != y.Len() {
			return false
		}
		for i := 0; i < x.Len(); i++ {
			if !eq(x.Index(i), y.Index(i)) {
				return false
			}
		}
		return true
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return eq(reflect.ValueOf(a), reflect.ValueOf(b))
}

// ObjectsDeepEquals is Objects.deepEquals: arrays compare by content.
func ObjectsDeepEquals(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if reflect.TypeOf(a).Kind() == reflect.Slice && reflect.TypeOf(b).Kind() == reflect.Slice {
		return ArraysDeepEquals(a, b)
	}
	return Equals(a, b)
}
