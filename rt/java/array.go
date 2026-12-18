// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"cmp"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// Idx is the address of a[i] with the JVM's bounds check and message.
// The caller has checked a for null.
func Idx[T any](a []T, i int32) *T {
	if i < 0 || int(i) >= len(a) {
		panic(New1((*ArrayIndexOutOfBoundsException).InitM, "Index "+IntToString(i)+" out of bounds for length "+IntToString(int32(len(a)))))
	}
	return &a[i]
}

// IdxNN is an array element read through a reference that may be null:
// JLS 15.10.4 evaluates the array reference and then the index, and only
// then fails on a null array (adversarial case adv_eval_args_exceptions).
func IdxNN[T any](a []T, i int32, msg string) *T {
	if a == nil {
		panic(NewNullPointerException(msg))
	}
	return Idx(a, i)
}

// checkArrayLength is the JVM's check of a new array's length: a
// negative one is a NegativeArraySizeException, one above 2^31 - 3
// HotSpot's limit (measured, every element type) an OutOfMemoryError
// that does not depend on the heap.
func checkArrayLength(n int32) {
	if n < 0 {
		panic(NewNegativeArraySizeException(IntToString(n)))
	}
	if n > math.MaxInt32-2 {
		panic(NewOutOfMemoryError("Requested array size exceeds VM limit"))
	}
}

// NewArray is `new T[n]` for an element type whose default value is
// Go's zero value.
func NewArray[T any](n int32) []T {
	checkArrayLength(n)
	return mkArray[T](int(n))
}

// mkArray makes a Java array of n elements. An empty one gets storage
// of its own (capacity 1), so that it has an identity (Same, D87): Go
// puts every zero-sized allocation at one address.
func mkArray[T any](n int) []T {
	if n == 0 {
		return make([]T, 0, 1)
	}
	return make([]T, n)
}

// ownArray gives an empty array made elsewhere (a literal, an append to
// nothing) storage of its own; null stays null.
func ownArray[S ~[]E, E any](a S) S {
	if a != nil && len(a) == 0 && cap(a) == 0 {
		return make(S, 0, 1)
	}
	return a
}

// OwnArray is ownArray for generated code: an empty array literal.
func OwnArray[S ~[]E, E any](a S) S { return ownArray(a) }

// CheckDims is the multianewarray instruction's check: every dimension
// given, in order, before anything is allocated (so `new int[0][-2]`
// fails though no inner array is made).
func CheckDims(dims ...int32) {
	for _, d := range dims {
		if d < 0 {
			panic(NewNegativeArraySizeException(IntToString(d)))
		}
	}
}

// NewArray2 is `new T[n][m]`. leaf builds each innermost array.
func NewArray2[T any](n int32, leaf func() []T) [][]T {
	checkArrayLength(n)
	a := mkArray[[]T](int(n))
	for i := range a {
		a[i] = leaf()
	}
	return a
}

// ArrayClone is array.clone().
func ArrayClone[T any](a []T) []T {
	out := mkArray[T](len(a))
	copy(out, a)
	return out
}

// ArrayCopy is System.arraycopy between arrays of one element type,
// with HotSpot's checks in its order and its messages.
func ArrayCopy[T any](src []T, srcPos int32, dst []T, dstPos, length int32) {
	if src == nil || dst == nil {
		panic(NewNullPointerException(NullString))
	}
	arrayCopyCheck(any(src), int32(len(src)), srcPos, any(dst), int32(len(dst)), dstPos, length)
	copy(dst[dstPos:dstPos+length], src[srcPos:srcPos+length])
}

// arrayCopyCheck is ObjArrayKlass/TypeArrayKlass::copy_array's checks: a
// negative source index, then destination index, then length; then the
// last source index, then the last destination index.
func arrayCopyCheck(src any, sl, srcPos int32, dst any, dl, dstPos, length int32) {
	var msg string
	switch {
	case srcPos < 0:
		msg = "arraycopy: source index " + IntToString(srcPos) + " out of bounds for " + arrayNoun(src) + "[" + IntToString(sl) + "]"
	case dstPos < 0:
		msg = "arraycopy: destination index " + IntToString(dstPos) + " out of bounds for " + arrayNoun(dst) + "[" + IntToString(dl) + "]"
	case length < 0:
		msg = "arraycopy: length " + IntToString(length) + " is negative"
	case int64(srcPos)+int64(length) > int64(sl):
		msg = "arraycopy: last source index " + LongToString(int64(srcPos)+int64(length)) + " out of bounds for " + arrayNoun(src) + "[" + IntToString(sl) + "]"
	case int64(dstPos)+int64(length) > int64(dl):
		msg = "arraycopy: last destination index " + LongToString(int64(dstPos)+int64(length)) + " out of bounds for " + arrayNoun(dst) + "[" + IntToString(dl) + "]"
	}
	if msg != "" {
		panic(New1((*ArrayIndexOutOfBoundsException).InitM, msg))
	}
}

// ArraysCopyOf is Arrays.copyOf.
func ArraysCopyOf[T any](a []T, n int32, fill T) []T {
	checkArrayLength(n)
	out := mkArray[T](int(n))
	k := copy(out, a)
	for i := k; i < len(out); i++ {
		out[i] = fill
	}
	return out
}

// ArraysCopyOfRange is Arrays.copyOfRange: the JDK's length arithmetic
// (in int, so it can wrap), then System.arraycopy's checks and messages.
func ArraysCopyOfRange[T any](a []T, from, to int32, fill T) []T {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	if from == 0 && int(to) == len(a) {
		out := mkArray[T](len(a))
		copy(out, a)
		return out
	}
	if from > to {
		panic(NewIllegalArgumentException(IntToString(from) + " > " + IntToString(to)))
	}
	newLength := to - from
	checkArrayLength(newLength)
	out := mkArray[T](int(newLength))
	for k := range out {
		out[k] = fill
	}
	ArrayCopy(a, from, out, 0, min(int32(len(a))-from, newLength))
	return out
}

// ArraysFill is Arrays.fill.
func ArraysFill[T any](a []T, v T) {
	for i := range a {
		a[i] = v
	}
}

// ArraysSort is Arrays.sort on a primitive array.
func ArraysSort[T cmp.Ordered](a []T) { slices.Sort(a) }

// ArraysSortDoubles is Arrays.sort(double[]): Double.compare order.
func ArraysSortDoubles(a []float64) {
	sort.Slice(a, func(i, j int) bool { return DoubleCompare(a[i], a[j]) < 0 })
}

// ArraysSortStrings is Arrays.sort on a String[]: natural order,
// stable.
func ArraysSortStrings(a []string) {
	sort.SliceStable(a, func(i, j int) bool { return StringCompareTo(NNS(a[i], NullString), a[j]) < 0 })
}

// ArraysSortObjects is Arrays.sort(Object[]) by natural order, stable.
func ArraysSortObjects(a []any) { sortObjects(a, 0, len(a), nil) }

// sortItem is an element of an array being sorted by ArraysSortWith: the
// interface value the comparator sees, and where the element came from.
type sortItem struct {
	v any
	i int
}

// ArraysSortWith is Arrays.sort(T[], Comparator) over an array of any
// reference element type; conv turns an element into an interface
// value. It sorts with the same merge sort as List.sort, so the
// comparator is called in the same order, and an exception leaves the
// array as the JVM does, partly sorted.
func ArraysSortWith[T any](a []T, c Comparator, conv func(T) any) {
	n := len(a)
	if n < 2 {
		return
	}
	items := make([]sortItem, n)
	elems := make([]any, n)
	for i := range a {
		items[i] = sortItem{conv(a[i]), i}
		elems[i] = &items[i]
	}
	src := slices.Clone(a)
	base := sortCmp(naturalCmp)
	if c != nil {
		base = comparatorCmp(c)
	}
	defer func() {
		for i, e := range elems {
			a[i] = src[e.(*sortItem).i]
		}
	}()
	timSort(elems, 0, n, func(x, y any, site string) int32 {
		return base(x.(*sortItem).v, y.(*sortItem).v, site)
	})
}

// ArraysEquals is Arrays.equals on primitive arrays.
func ArraysEquals[T comparable](a, b []T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return slices.Equal(a, b)
}

// ArraysEqualsObjects is Arrays.equals(Object[], Object[]).
func ArraysEqualsObjects(a, b []any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !ObjectsEquals(a[i], b[i]) {
			return false
		}
	}
	return true
}

// ArraysHashCodeInts is Arrays.hashCode(int[]).
func ArraysHashCodeInts(a []int32) int32 {
	if a == nil {
		return 0
	}
	h := int32(1)
	for _, v := range a {
		h = 31*h + v
	}
	return h
}

// ArraysHashCodeObjects is Arrays.hashCode(Object[]).
func ArraysHashCodeObjects(a []any) int32 { return ObjectsHash(a) }

func arrayString[T any](a []T, str func(T) string) string {
	if a == nil {
		return "null"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range a {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(str(v))
	}
	b.WriteByte(']')
	return canonical(b.String())
}

// ArraysToStringInts is Arrays.toString(int[]).
func ArraysToStringInts(a []int32) string { return arrayString(a, IntToString) }

// ArraysToStringLongs is Arrays.toString(long[]).
func ArraysToStringLongs(a []int64) string { return arrayString(a, LongToString) }

// ArraysToStringDoubles is Arrays.toString(double[]).
func ArraysToStringDoubles(a []float64) string { return arrayString(a, DoubleToString) }

// ArraysToStringFloats is Arrays.toString(float[]).
func ArraysToStringFloats(a []float32) string { return arrayString(a, FloatToString) }

// ArraysToStringBooleans is Arrays.toString(boolean[]).
func ArraysToStringBooleans(a []bool) string { return arrayString(a, BooleanToString) }

// ArraysToStringChars is Arrays.toString(char[]).
func ArraysToStringChars(a []uint16) string { return arrayString(a, CharToString) }

// ArraysToStringBytes is Arrays.toString(byte[]).
func ArraysToStringBytes(a []int8) string {
	return arrayString(a, func(v int8) string { return IntToString(int32(v)) })
}

// ArraysToStringShorts is Arrays.toString(short[]).
func ArraysToStringShorts(a []int16) string {
	return arrayString(a, func(v int16) string { return IntToString(int32(v)) })
}

// ArraysToStringObjects is Arrays.toString(Object[]).
func ArraysToStringObjects(a []any) string { return arrayString(a, Str) }

// ArraysToStringStrings is Arrays.toString on a String[].
func ArraysToStringStrings(a []string) string {
	return arrayString(a, func(s string) string {
		if s == NullString {
			return "null"
		}
		return s
	})
}

// ArraysStream is Arrays.stream(T[]).
func ArraysStream(a []any) *Stream {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return streamOfSlice(a)
}

// ArraysStreamInts is Arrays.stream(int[]).
func ArraysStreamInts(a []int32) *IntStream {
	i := 0
	return newIntStream(func() (int32, bool) {
		if i >= len(a) {
			return 0, false
		}
		i++
		return a[i-1], true
	})
}

// ObjectArray converts an array of any reference element type to an
// Object[] copy. Java arrays are covariant; Go slices are not, so the
// translator copies where an array of a narrower type is only read as
// Object[] (a varargs call).
func ObjectArray[T any](a []T, conv func(T) any) []any {
	if a == nil {
		return nil
	}
	out := make([]any, len(a))
	for i, v := range a {
		out[i] = conv(v)
	}
	return out
}

// ArrayCopyAny is System.arraycopy: the arrays arrive as Object.
func ArrayCopyAny(src any, srcPos int32, dst any, dstPos, length int32) {
	if src == nil || dst == nil {
		panic(NewNullPointerException(NullString))
	}
	sv, dv := reflect.ValueOf(src), reflect.ValueOf(dst)
	if sv.Kind() != reflect.Slice || dv.Kind() != reflect.Slice || sv.Type() != dv.Type() {
		panic(New1((*ArrayStoreException).InitM, "arraycopy: type mismatch: can not copy "+arrayNoun(src)+"[] into "+arrayNoun(dst)+"[]"))
	}
	sl, dl := int32(sv.Len()), int32(dv.Len())
	arrayCopyCheck(src, sl, srcPos, dst, dl, dstPos, length)
	reflect.Copy(dv.Slice(int(dstPos), int(dstPos+length)), sv.Slice(int(srcPos), int(srcPos+length)))
}

// arrayNoun is how the JVM names an array's element kind in an
// arraycopy message ("int", "object array").
func arrayNoun(a any) string {
	switch a.(type) {
	case []int32:
		return "int"
	case []int64:
		return "long"
	case []bool:
		return "boolean"
	case []uint16:
		return "char"
	case []int8:
		return "byte"
	case []int16:
		return "short"
	case []float64:
		return "double"
	case []float32:
		return "float"
	}
	return "object array"
}

// ArraysStreamOf is Arrays.stream on an array of any reference
// element type.
func ArraysStreamOf[T any](a []T, conv func(T) any) *Stream {
	return ArraysStream(ObjectArray(a, conv))
}

// ArraysToStringOf is Arrays.toString on an array of any reference
// element type.
func ArraysToStringOf[T any](a []T, conv func(T) any) string {
	if a == nil {
		return "null"
	}
	return arrayString(a, func(v T) string { return Str(conv(v)) })
}

// ArraysEqualsOf is Arrays.equals on two arrays of one reference
// element type.
func ArraysEqualsOf[T any](a, b []T, conv func(T) any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !ObjectsEquals(conv(a[i]), conv(b[i])) {
			return false
		}
	}
	return true
}

// ArraysHashCodeOf is Arrays.hashCode on an array of any reference
// element type.
func ArraysHashCodeOf[T any](a []T, conv func(T) any) int32 {
	if a == nil {
		return 0
	}
	h := int32(1)
	for _, v := range a {
		h = 31*h + ObjectsHashCode(conv(v))
	}
	return h
}

// CollectionToArray is Stream.toArray with the elements already
// drained: a new array of element type E holding them.
func CollectionToArray[S ~[]E, E any](elems []any) S {
	out := make(S, len(elems))
	for i, e := range elems {
		out[i] = storeElem[E](e, false)
	}
	return out
}

// storeElem converts an element for storing into an array of element
// type E. A value of another type is the ArrayStoreException the JVM
// throws on the store: with the message of a System.arraycopy
// (arrayCopy set: ArrayList.toArray and the like) or the stored
// value's class name (a plain loop's store).
func storeElem[E any](e any, arrayCopy bool) E {
	if e == nil {
		return As[E](nil)
	}
	if r, ok := e.(E); ok {
		return r
	}
	rt := reflect.TypeFor[E]()
	if rt.Kind() == reflect.Pointer && rt.Elem().Kind() == reflect.Struct {
		if m := reflect.ValueOf(e).MethodByName("As_" + rt.Elem().Name()); m.IsValid() && m.Type().NumIn() == 0 && m.Type().NumOut() == 1 {
			if r, ok := m.Call(nil)[0].Interface().(E); ok {
				return r
			}
		}
	}
	if arrayCopy {
		panic(New1((*ArrayStoreException).InitM, "arraycopy: element type mismatch: can not cast one of the elements of java.lang.Object[] to the type of the destination array, "+classOfGoType(rt).name))
	}
	panic(New1((*ArrayStoreException).InitM, GetClass(e).name))
}

// arrayCopyStore reports whether the JDK's toArray(T[]) of collection
// c, holding n elements, copies with System.arraycopy (whose
// ArrayStoreException has its own message) and not an element-by-
// element store: ArrayList and its sub-lists, ArrayDeque, and the
// immutable lists of more than two elements.
func arrayCopyStore(c Collection, n int) bool {
	switch v := c.(type) {
	case *ArrayList, *ArrayDeque, *arraySubList, *arraysList:
		return true
	case *immList:
		return !v.twelve
	case *unmodifiableCollection:
		return arrayCopyStore(v.Collection, n)
	case *unmodList:
		return arrayCopyStore(v.list, n)
	case *unmodRAList:
		return arrayCopyStore(v.list, n)
	case *reverseList:
		// ArraysSupport.toArrayReversed: the base's toArray(T[0]).
		return arrayCopyStore(v.base, n)
	case *reverseRAList:
		return arrayCopyStore(v.base, n)
	case *linkedReverse:
		return arrayCopyStore(v.rlist, n)
	}
	return false
}

// CollectionToArrayFrom is Collection.toArray(T[]): the given array is
// filled and returned when it is long enough, with a null after the
// last element when it is longer; otherwise a new array of the same
// type is returned. A null array is a NullPointerException, an
// element of another type an ArrayStoreException.
func CollectionToArrayFrom[S ~[]E, E any](c Collection, into S) S {
	if into == nil {
		panic(NewNullPointerException("Cannot read the array length because \"a\" is null"))
	}
	elems := c.ToArray()
	copying := arrayCopyStore(c, len(elems))
	out := into
	if len(into) < len(elems) {
		out = make(S, len(elems))
	}
	for i, e := range elems {
		out[i] = storeElem[E](e, copying)
	}
	if len(out) > len(elems) {
		out[len(elems)] = As[E](nil)
	}
	return out
}

// CollectionToArrayInto is CollectionToArrayFrom for the elements
// alone, kept for code generated before the collection was passed.
func CollectionToArrayInto[S ~[]E, E any](elems []any, into S) S {
	return CollectionToArrayFrom[S](immutableList(elems, immutableListClass), into)
}

// generated calls an array generator (the IntFunction of toArray) and
// returns the array it made as the Go slice type S; a generator that
// is null is the NullPointerException of the call on it.
func generated[S ~[]E, E any](gen IntFunction, n int32) S {
	if gen == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.function.IntFunction.apply(int)\" because \"generator\" is null"))
	}
	arr := gen(n)
	switch v := arr.(type) {
	case nil:
		return nil
	case S:
		return v
	}
	// Erasure can hide the actual component type. Returning nil here
	// would fabricate a catchable NullPointerException.
	panic(&Unsupported{What: fmt.Sprintf("toArray(IntFunction) returning %s through an erased array type", GetClass(arr).GetName()), Decision: "D87"})
}

// CollectionToArrayGen is Collection.toArray(IntFunction): the
// generator is called once, with 0, and the array it makes is filled
// as toArray(T[]) does.
func CollectionToArrayGen[S ~[]E, E any](c Collection, gen IntFunction) S {
	return CollectionToArrayFrom[S](c, generated[S](gen, 0))
}

// StreamToArrayGen is Stream.toArray(IntFunction). A pipeline whose
// size is known calls the generator before any element is pulled, with
// that size, and the array it makes must have exactly that length; one
// whose size is not known is drained first.
func StreamToArrayGen[S ~[]E, E any](s *Stream, gen IntFunction) S {
	s.use()
	if s.knownSize() >= 0 {
		out := generated[S](gen, int32(s.size))
		if int64(len(out)) != s.size {
			panic(NewIllegalStateException(fmt.Sprintf("Begin size %d is not equal to fixed size %d", s.size, len(out))))
		}
		// The array is made, then the pipeline is evaluated: an upstream
		// sorted() takes every element first (fresh streams seed 220).
		if p := s.prime; p != nil {
			s.prime = nil
			p()
		}
		for i := range out {
			v, ok := s.next()
			if !ok {
				break
			}
			out[i] = storeElem[E](v, false)
		}
		// The JDK evaluates the whole pipeline into the array: a skip
		// past the end still pulls (and peeks) what it discards.
		for {
			if _, ok := s.next(); !ok {
				break
			}
		}
		return out
	}
	if p := s.prime; p != nil {
		s.prime = nil
		p()
	}
	var elems []any
	for {
		v, ok := s.next()
		if !ok {
			break
		}
		elems = append(elems, v)
	}
	out := generated[S](gen, int32(len(elems)))
	for i, e := range elems {
		if i >= len(out) {
			panic(New1((*ArrayIndexOutOfBoundsException).InitM, fmt.Sprintf("Index %d out of bounds for length %d", i, len(out))))
		}
		out[i] = storeElem[E](e, true)
	}
	return out
}

// Closeable is java.lang.AutoCloseable and java.io.Closeable.
type Closeable interface {
	Close()
}
