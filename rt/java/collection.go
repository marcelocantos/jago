// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
)

// The collection types are erased, as the JVM's are: an element is an
// `any` under the representation rules in object.go, and translated
// code inserts the casts javac inserted.

// Iterator is java.util.Iterator.
type Iterator interface {
	HasNext() bool
	Next() any
}

// IteratorRemove is Iterator.remove(): the iterator's own Remove, or
// the interface's default, which throws.
func IteratorRemove(it Iterator) {
	if r, ok := it.(interface{ Remove() }); ok {
		r.Remove()
		return
	}
	panic(NewUnsupportedOperationException("remove"))
}

// IteratorForEachRemaining is Iterator.forEachRemaining: the
// iterator's own, when its class overrides the default.
func IteratorForEachRemaining(it Iterator, f Consumer) {
	if o, ok := it.(interface{ ForEachRemaining(Consumer) }); ok {
		o.ForEachRemaining(f)
		return
	}
	if f == nil {
		panic(NewNullPointerException(NullString))
	}
	for it.HasNext() {
		f(it.Next())
	}
}

// Iterable is java.lang.Iterable.
type Iterable interface {
	Iterator() Iterator
}

// Collection is java.util.Collection.
type Collection interface {
	Iterable
	Size() int32
	IsEmpty() bool
	Contains(o any) bool
	Add(e any) bool
	Remove(o any) bool
	AddAll(c Collection) bool
	RemoveAll(c Collection) bool
	RetainAll(c Collection) bool
	ContainsAll(c Collection) bool
	RemoveIf(p Predicate) bool
	Clear()
	ToArray() []any
	Stream() *Stream
	ForEach(c Consumer)
	Equals(o any) bool
	HashCode() int32
	ToString() string
	Class_() *Class
}

// List is java.util.List (with the SequencedCollection methods).
type List interface {
	Collection
	Get(i int32) any
	Set(i int32, e any) any
	AddAt(i int32, e any)
	AddAllAt(i int32, c Collection) bool
	RemoveAt(i int32) any
	IndexOf(o any) int32
	LastIndexOf(o any) int32
	SubList(from, to int32) List
	Sort(c Comparator)
	ReplaceAll(op UnaryOperator)
	GetFirst() any
	GetLast() any
	RemoveFirst() any
	RemoveLast() any
	AddFirst(e any)
	AddLast(e any)
	Reversed() List
	ListIterator() ListIterator
	// ListIteratorAt is listIterator(int).
	ListIteratorAt(index int32) ListIterator
}

// Set is java.util.Set.
type Set interface {
	Collection
}

// MapEntry is java.util.Map.Entry.
type MapEntry interface {
	GetKey() any
	GetValue() any
	SetValue(v any) any
	Equals(o any) bool
	HashCode() int32
	ToString() string
}

// Map is java.util.Map.
type Map interface {
	Size() int32
	IsEmpty() bool
	Get(k any) any
	Put(k, v any) any
	Remove(k any) any
	ContainsKey(k any) bool
	ContainsValue(v any) bool
	PutAll(m Map)
	Clear()
	KeySet() Set
	Values() Collection
	EntrySet() Set
	GetOrDefault(k, def any) any
	PutIfAbsent(k, v any) any
	ComputeIfAbsent(k any, f Function) any
	ComputeIfPresent(k any, f BiFunction) any
	Compute(k any, f BiFunction) any
	Merge(k, v any, f BiFunction) any
	Replace(k, v any) any
	RemoveEntry(k, v any) bool
	ForEach(c BiConsumer)
	ReplaceAll(f BiFunction)
	Equals(o any) bool
	HashCode() int32
	ToString() string
	Class_() *Class
}

// Shared behaviour, written once over the interfaces.

// collectionToString is AbstractCollection.toString: the iterator, then
// its elements ("(this Collection)" for itself).
func collectionToString(c Collection) string {
	it := c.Iterator()
	if !it.HasNext() {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	first := true
	for it.HasNext() {
		if !first {
			b.WriteString(", ")
		}
		first = false
		e := it.Next()
		if Same(e, any(c)) {
			b.WriteString("(this Collection)")
		} else {
			b.WriteString(Str(e))
		}
	}
	b.WriteByte(']')
	return canonical(b.String())
}

// mapToString is AbstractMap.toString: the entry set's iterator, then
// its entries ("(this Map)" for the map itself).
func mapToString(m Map) string {
	it := m.EntrySet().Iterator()
	if !it.HasNext() {
		return "{}"
	}
	var b strings.Builder
	b.WriteByte('{')
	first := true
	for it.HasNext() {
		if !first {
			b.WriteString(", ")
		}
		first = false
		e := it.Next().(MapEntry)
		k, v := e.GetKey(), e.GetValue()
		if Same(k, any(m)) {
			b.WriteString("(this Map)")
		} else {
			b.WriteString(Str(k))
		}
		b.WriteByte('=')
		if Same(v, any(m)) {
			b.WriteString("(this Map)")
		} else {
			b.WriteString(Str(v))
		}
	}
	b.WriteByte('}')
	return canonical(b.String())
}

func listEquals(l List, o any) bool {
	if Same(o, any(l)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	a, b := l.Iterator(), other.Iterator()
	for a.HasNext() && b.HasNext() {
		if !ObjectsEquals(a.Next(), b.Next()) {
			return false
		}
	}
	return !a.HasNext() && !b.HasNext()
}

func listHashCode(l Collection) int32 {
	h := int32(1)
	for it := l.Iterator(); it.HasNext(); {
		h = 31*h + ObjectsHashCode(it.Next())
	}
	return h
}

func setEquals(s Set, o any) bool {
	if Same(o, any(s)) {
		return true
	}
	// Set has Collection's method set, so the Go assertion alone also
	// accepts a values view or a list: Java's test is instanceof Set.
	other, ok := o.(Set)
	if !ok || !IsSet(o) || other.Size() != s.Size() {
		return false
	}
	return s.ContainsAll(other)
}

func setHashCode(s Collection) int32 {
	h := int32(0)
	for it := s.Iterator(); it.HasNext(); {
		h += ObjectsHashCode(it.Next())
	}
	return h
}

// mapEquals is AbstractMap.equals.
func mapEquals(m Map, o any) bool { return absMapEquals(m, o) }

func mapHashCode(m Map) int32 {
	h := int32(0)
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		h += it.Next().(MapEntry).HashCode()
	}
	return h
}

func containsAll(c, other Collection) bool {
	if other == nil {
		panic(NewNullPointerException(NullString))
	}
	for it := other.Iterator(); it.HasNext(); {
		if !c.Contains(it.Next()) {
			return false
		}
	}
	return true
}

func addAll(c, other Collection) bool {
	if other == nil {
		panic(NewNullPointerException(NullString))
	}
	changed := false
	for _, e := range other.ToArray() {
		if c.Add(e) {
			changed = true
		}
	}
	return changed
}

// removeMatching removes through the iterator, as
// AbstractCollection.removeAll/retainAll and Collection.removeIf do.
func removeMatching(c Collection, match func(any) bool) bool {
	changed := false
	for it := c.Iterator(); it.HasNext(); {
		if match(it.Next()) {
			IteratorRemove(it)
			changed = true
		}
	}
	return changed
}

func toArray(c Collection) []any {
	out := make([]any, 0, max(1, c.Size()))
	for it := c.Iterator(); it.HasNext(); {
		out = append(out, it.Next())
	}
	return out
}

func forEach(c Iterable, f Consumer) {
	needFn(f == nil)
	for it := c.Iterator(); it.HasNext(); {
		f(it.Next())
	}
}

// IterableForEach is Iterable.forEach on any Iterable.
func IterableForEach(c Iterable, f Consumer) { forEach(c, f) }

func unsupported() Throwable { return New0((*UnsupportedOperationException).Init0) }

// MapEntryObject is AbstractMap.SimpleEntry / Map.entry: a detached
// key and value.
type MapEntryObject struct {
	key, value any
	immutable  bool
}

// NewMapEntry is `new AbstractMap.SimpleEntry<>(k, v)`.
func NewMapEntry(k, v any) *MapEntryObject { return &MapEntryObject{key: k, value: v} }

// MapEntryOf is Map.entry(k, v): immutable, nulls rejected.
func MapEntryOf(k, v any) *MapEntryObject {
	return &MapEntryObject{key: nonNullArg(k), value: nonNullArg(v), immutable: true}
}

func (e *MapEntryObject) GetKey() any   { return e.key }
func (e *MapEntryObject) GetValue() any { return e.value }
func (e *MapEntryObject) SetValue(v any) any {
	if e.immutable {
		panic(unsupported())
	}
	old := e.value
	e.value = v
	return old
}
func (e *MapEntryObject) Equals(o any) bool { return entryEquals(e, o) }
func (e *MapEntryObject) HashCode() int32   { return entryHash(e.key, e.value) }
func (e *MapEntryObject) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.value)) }

func entryEquals(e MapEntry, o any) bool {
	other, ok := o.(MapEntry)
	return ok && ObjectsEquals(e.GetKey(), other.GetKey()) && ObjectsEquals(e.GetValue(), other.GetValue())
}

func entryHash(k, v any) int32 { return ObjectsHashCode(k) ^ ObjectsHashCode(v) }

// MapEntryComparingByKey is Map.Entry.comparingByKey().
func MapEntryComparingByKey() Comparator {
	return func(a, b any) int32 {
		k1 := entryKey(entryArg(a, "c1"), "c1")
		k2 := entryKey(entryArg(b, "c2"), "c2")
		return naturalCompareWhy(k1, k2, `the return value of "java.util.Map$Entry.getKey()"`)
	}
}

// entryArg is a comparator's entry parameter, named for the
// NullPointerException of calling a method on it.
func entryArg(x any, name string) MapEntry {
	if x == nil {
		return nil
	}
	return x.(MapEntry)
}

func entryKey(e MapEntry, name string) any {
	if e == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map$Entry.getKey()" because "` + name + `" is null`))
	}
	return e.GetKey()
}

func entryValue(e MapEntry, name string) any {
	if e == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map$Entry.getValue()" because "` + name + `" is null`))
	}
	return e.GetValue()
}

// MapEntryComparingByValue is Map.Entry.comparingByValue().
func MapEntryComparingByValue() Comparator {
	return func(a, b any) int32 {
		v1 := entryValue(entryArg(a, "c1"), "c1")
		v2 := entryValue(entryArg(b, "c2"), "c2")
		return naturalCompareWhy(v1, v2, `the return value of "java.util.Map$Entry.getValue()"`)
	}
}

// MapEntryComparingByKeyWith is Map.Entry.comparingByKey(Comparator).
func MapEntryComparingByKeyWith(c Comparator) Comparator {
	requireNonNull(c == nil)
	return func(a, b any) int32 { return c(entryKey(entryArg(a, "c1"), "c1"), entryKey(entryArg(b, "c2"), "c2")) }
}

// MapEntryComparingByValueWith is Map.Entry.comparingByValue(Comparator).
func MapEntryComparingByValueWith(c Comparator) Comparator {
	requireNonNull(c == nil)
	return func(a, b any) int32 {
		return c(entryValue(entryArg(a, "c1"), "c1"), entryValue(entryArg(b, "c2"), "c2"))
	}
}

// sortStable is the stable sort of Stream.sorted: Arrays.sort's
// TimSort, so that the comparisons are the JDK's; a nil comparator is
// natural ordering.
func sortStable(a []any, c Comparator) { sortObjects(a, 0, len(a), c) }

// sliceIterator iterates a snapshot; Remove is delegated.
type sliceIterator struct {
	elems  []any
	i      int
	remove func(i int, e any)
}

func (it *sliceIterator) HasNext() bool { return it.i < len(it.elems) }
func (it *sliceIterator) Next() any {
	if it.i >= len(it.elems) {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.i++
	return it.elems[it.i-1]
}
func (it *sliceIterator) Remove() {
	if it.remove == nil {
		panic(unsupported())
	}
	if it.i == 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.remove(it.i-1, it.elems[it.i-1])
}

// IterableFn is a lambda for java.lang.Iterable: a func that makes the
// iterator.
type IterableFn func() Iterator

func (f IterableFn) Iterator() Iterator { return f() }
