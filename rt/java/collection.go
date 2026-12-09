// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sort"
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

// IteratorForEachRemaining is Iterator.forEachRemaining.
func IteratorForEachRemaining(it Iterator, f Consumer) {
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
	ListIterator() *ListIterator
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

func collectionToString(c Collection) string {
	if c.IsEmpty() {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	first := true
	for it := c.Iterator(); it.HasNext(); {
		if !first {
			b.WriteString(", ")
		}
		first = false
		e := it.Next()
		if e == any(c) {
			b.WriteString("(this Collection)")
		} else {
			b.WriteString(Str(e))
		}
	}
	b.WriteByte(']')
	return canonical(b.String())
}

func mapToString(m Map) string {
	if m.IsEmpty() {
		return "{}"
	}
	var b strings.Builder
	b.WriteByte('{')
	first := true
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		if !first {
			b.WriteString(", ")
		}
		first = false
		e := it.Next().(MapEntry)
		k, v := e.GetKey(), e.GetValue()
		if k == any(m) {
			b.WriteString("(this Map)")
		} else {
			b.WriteString(Str(k))
		}
		b.WriteByte('=')
		if v == any(m) {
			b.WriteString("(this Map)")
		} else {
			b.WriteString(Str(v))
		}
	}
	b.WriteByte('}')
	return canonical(b.String())
}

func listEquals(l List, o any) bool {
	if o == any(l) {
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
	if o == any(s) {
		return true
	}
	other, ok := o.(Set)
	if !ok || other.Size() != s.Size() {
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

func mapEquals(m Map, o any) bool {
	if o == any(m) {
		return true
	}
	other, ok := o.(Map)
	if !ok || other.Size() != m.Size() {
		return false
	}
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		k, v := e.GetKey(), e.GetValue()
		if v == nil {
			if other.Get(k) != nil || !other.ContainsKey(k) {
				return false
			}
		} else if !Equals(v, other.Get(k)) {
			return false
		}
	}
	return true
}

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
	out := make([]any, 0, c.Size())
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
	return func(a, b any) int32 { return CompareTo(a.(MapEntry).GetKey(), b.(MapEntry).GetKey()) }
}

// MapEntryComparingByValue is Map.Entry.comparingByValue().
func MapEntryComparingByValue() Comparator {
	return func(a, b any) int32 { return CompareTo(a.(MapEntry).GetValue(), b.(MapEntry).GetValue()) }
}

// MapEntryComparingByKeyWith is Map.Entry.comparingByKey(Comparator).
func MapEntryComparingByKeyWith(c Comparator) Comparator {
	needFn(c == nil)
	return func(a, b any) int32 { return c(a.(MapEntry).GetKey(), b.(MapEntry).GetKey()) }
}

// MapEntryComparingByValueWith is Map.Entry.comparingByValue(Comparator).
func MapEntryComparingByValueWith(c Comparator) Comparator {
	needFn(c == nil)
	return func(a, b any) int32 { return c(a.(MapEntry).GetValue(), b.(MapEntry).GetValue()) }
}

// sortStable is the stable sort List.sort and Collections.sort use; a
// nil comparator is natural order.
func sortStable(a []any, c Comparator) {
	if c == nil {
		c = func(x, y any) int32 { return CompareTo(nonNullArg(x), nonNullArg(y)) }
	}
	sort.SliceStable(a, func(i, j int) bool { return c(a[i], a[j]) < 0 })
}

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

// CollectionsSort is Collections.sort(List).
func CollectionsSort(l List) { l.Sort(nil) }

// CollectionsReverse is Collections.reverse.
func CollectionsReverse(l List) {
	n := l.Size()
	for i := int32(0); i < n/2; i++ {
		a := l.Get(i)
		l.Set(i, l.Set(n-1-i, a))
	}
}

// CollectionsMax is Collections.max(Collection).
func CollectionsMax(c Collection, cmp Comparator) any {
	return extreme(c, cmp, 1)
}

// CollectionsMin is Collections.min(Collection).
func CollectionsMin(c Collection, cmp Comparator) any {
	return extreme(c, cmp, -1)
}

func extreme(c Collection, cmp Comparator, sign int32) any {
	if cmp == nil {
		cmp = func(a, b any) int32 { return CompareTo(nonNullArg(a), b) }
	}
	it := c.Iterator()
	best := it.Next()
	for it.HasNext() {
		e := it.Next()
		if cmp(e, best)*sign > 0 {
			best = e
		}
	}
	return best
}

// CollectionsFrequency is Collections.frequency.
func CollectionsFrequency(c Collection, o any) int32 {
	n := int32(0)
	for it := c.Iterator(); it.HasNext(); {
		if ObjectsEquals(o, it.Next()) {
			n++
		}
	}
	return n
}

// CollectionsAddAll is Collections.addAll(Collection, T...).
func CollectionsAddAll(c Collection, elems []any) bool {
	changed := false
	for _, e := range elems {
		if c.Add(e) {
			changed = true
		}
	}
	return changed
}

// CollectionsSwap is Collections.swap.
func CollectionsSwap(l List, i, j int32) { l.Set(i, l.Set(j, l.Get(i))) }

// CollectionsNCopies is Collections.nCopies: an immutable list.
func CollectionsNCopies(n int32, o any) List {
	if n < 0 {
		panic(NewIllegalArgumentException("List length = " + IntToString(n)))
	}
	elems := make([]any, n)
	for i := range elems {
		elems[i] = o
	}
	return immutableList(elems, copiesListClass)
}

// IterableFn is a lambda for java.lang.Iterable: a func that makes the
// iterator.
type IterableFn func() Iterator

func (f IterableFn) Iterator() Iterator { return f() }
