// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	arraysListClass       = jdkClass("java.util.Arrays$ArrayList", KindClass)
	arraysIteratorCls     = jdkClass("java.util.Arrays$ArrayItr", KindClass)
	immutableListClass    = jdkClass("java.util.ImmutableCollections$ListN", KindClass)
	immutableList12Class  = jdkClass("java.util.ImmutableCollections$List12", KindClass)
	immutableSubListClass = jdkClass("java.util.ImmutableCollections$SubList", KindClass)
	unmodifiableList      = jdkClass("java.util.Collections$UnmodifiableRandomAccessList", KindClass)
	unmodifiableSeqList   = jdkClass("java.util.Collections$UnmodifiableList", KindClass)
	emptyListClass        = jdkClass("java.util.Collections$EmptyList", KindClass)
	singletonListClass    = jdkClass("java.util.Collections$SingletonList", KindClass)
	copiesListClass       = jdkClass("java.util.Collections$CopiesList", KindClass)
	reverseListClass      = jdkClass("java.util.ReverseOrderListView$Rand", KindClass)
	reverseSeqListClass   = jdkClass("java.util.ReverseOrderListView", KindClass)
	unmodifiableColClass  = jdkClass("java.util.Collections$UnmodifiableCollection", KindClass)
)

// ---- Arrays.asList --------------------------------------------------

// arraysList is Arrays$ArrayList: a fixed-size list over an array of
// any element type. A store of a value the array's type does not admit
// is the ArrayStoreException the JVM throws.
type arraysList struct {
	absList
	n   int
	get func(i int) any
	set func(i int, e any)
}

func (*arraysList) randomAccess() {}

// ArraysAsListOf is Arrays.asList on an array of any reference element
// type: a fixed-size list that reads and writes the array.
func ArraysAsListOf[T any](a []T, conv func(T) any) List {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	l := &arraysList{
		n:   len(a),
		get: func(i int) any { return conv(*Idx(a, int32(i))) },
		set: func(i int, e any) { *Idx(a, int32(i)) = storeElem[T](e, false) },
	}
	l.self = l
	return l
}

// ArraysAsList is Arrays.asList on an Object[].
func ArraysAsList(a []any) List {
	return ArraysAsListOf(a, func(x any) any { return x })
}

func (l *arraysList) Class_() *Class      { return arraysListClass }
func (l *arraysList) Size() int32         { return int32(l.n) }
func (l *arraysList) Get(i int32) any     { return l.get(int(i)) }
func (l *arraysList) Contains(o any) bool { return l.IndexOf(o) != -1 }

func (l *arraysList) Set(i int32, e any) any {
	old := l.get(int(i))
	l.set(int(i), e)
	return old
}

func (l *arraysList) ToArray() []any {
	out := make([]any, l.n)
	for i := range out {
		out[i] = l.get(i)
	}
	return out
}

func (l *arraysList) IndexOf(o any) int32 {
	for i := 0; i < l.n; i++ {
		if eq(o, l.get(i)) {
			return int32(i)
		}
	}
	return -1
}

func (l *arraysList) ForEach(f Consumer) {
	requireNonNull(f == nil)
	for i := 0; i < l.n; i++ {
		f(l.get(i))
	}
}

func (l *arraysList) ReplaceAll(op UnaryOperator) {
	requireNonNull(op == nil)
	for i := 0; i < l.n; i++ {
		l.set(i, op(l.get(i)))
	}
}

// Sort is Arrays.sort of the array itself: a comparison that throws
// leaves the array as far as the sort had got.
func (l *arraysList) Sort(c Comparator) {
	tmp := l.ToArray()
	defer func() {
		for i, e := range tmp {
			l.set(i, e)
		}
	}()
	sortObjects(tmp, 0, len(tmp), c)
}

func (l *arraysList) Iterator() Iterator { return &arrayItrOf{l: l} }

// arrayItrOf is Arrays$ArrayItr: not fail-fast, no remove.
type arrayItrOf struct {
	l      *arraysList
	cursor int
}

func (it *arrayItrOf) Class_() *Class { return arraysIteratorCls }
func (it *arrayItrOf) HasNext() bool  { return it.cursor < it.l.n }
func (it *arrayItrOf) Next() any {
	i := it.cursor
	if i >= it.l.n {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.cursor = i + 1
	return it.l.get(i)
}

// ---- List.of, List.copyOf, Stream.toList ----------------------------

// immList is ImmutableCollections.List12 (twelve) and ListN.
type immList struct {
	absList
	es         []any
	twelve     bool
	allowNulls bool
}

func (*immList) randomAccess() {}

func newImmList(es []any, twelve, allowNulls bool) *immList {
	l := &immList{es: es, twelve: twelve, allowNulls: allowNulls}
	l.self = l
	return l
}

// immutableList is a ListN of these elements (nulls allowed, as
// Stream.toList's are).
func immutableList(es []any, _ *Class) List { return newImmList(es, false, true) }

// ListOf is List.of(...): null elements rejected; one or two elements
// are a List12, any other number a ListN.
func ListOf(elems []any) List {
	for _, e := range elems {
		requireNonNull(e == nil)
	}
	es := append([]any(nil), elems...)
	return newImmList(es, len(es) == 1 || len(es) == 2, false)
}

// ListCopyOf is List.copyOf.
func ListCopyOf(c Collection) List {
	if l, ok := c.(*immList); ok && (l.twelve || !l.allowNulls) {
		return l
	}
	if c == nil {
		panic(nullCollection("isEmpty", "coll"))
	}
	if c.IsEmpty() {
		return ListOf(nil)
	}
	return ListOf(c.ToArray())
}

func (l *immList) Class_() *Class {
	if l.twelve {
		return immutableList12Class
	}
	return immutableListClass
}

func (l *immList) Size() int32   { return int32(len(l.es)) }
func (l *immList) IsEmpty() bool { return len(l.es) == 0 }

func (l *immList) Get(i int32) any {
	if l.twelve {
		if i < 0 || int(i) >= len(l.es) {
			panic(l.outOfBounds(i))
		}
		return l.es[i]
	}
	if i < 0 || int(i) >= len(l.es) {
		panic(arrayIndexError(int(i), len(l.es)))
	}
	return l.es[i]
}

func (l *immList) outOfBounds(i int32) Throwable {
	return NewIndexOutOfBoundsException("Index: " + IntToString(i) + " Size: " + IntToString(l.self.Size()))
}

func (l *immList) Add(any) bool                    { panic(unsupported()) }
func (l *immList) AddAll(Collection) bool          { panic(unsupported()) }
func (l *immList) Clear()                          { panic(unsupported()) }
func (l *immList) Remove(any) bool                 { panic(unsupported()) }
func (l *immList) RemoveAll(Collection) bool       { panic(unsupported()) }
func (l *immList) RemoveIf(Predicate) bool         { panic(unsupported()) }
func (l *immList) RetainAll(Collection) bool       { panic(unsupported()) }
func (l *immList) AddAt(int32, any)                { panic(unsupported()) }
func (l *immList) AddAllAt(int32, Collection) bool { panic(unsupported()) }
func (l *immList) RemoveAt(int32) any              { panic(unsupported()) }
func (l *immList) ReplaceAll(UnaryOperator)        { panic(unsupported()) }
func (l *immList) Set(int32, any) any              { panic(unsupported()) }
func (l *immList) Sort(Comparator)                 { panic(unsupported()) }
func (l *immList) Reversed() List                  { return reverseOrderListOf(l.self, false) }
func (l *immList) Contains(o any) bool             { return l.IndexOf(o) >= 0 }

func (l *immList) IndexOf(o any) int32 {
	if !l.allowNulls {
		requireNonNull(o == nil)
	}
	for i, e := range l.es {
		if o == nil && e == nil || o != nil && Equals(o, e) {
			return int32(i)
		}
	}
	return -1
}

func (l *immList) LastIndexOf(o any) int32 {
	if !l.allowNulls {
		requireNonNull(o == nil)
	}
	for i := len(l.es) - 1; i >= 0; i-- {
		e := l.es[i]
		if o == nil && e == nil || o != nil && Equals(o, e) {
			return int32(i)
		}
	}
	return -1
}

func (l *immList) ToArray() []any { return ownArray(append([]any{}, l.es...)) }

func (l *immList) Equals(o any) bool { return immutableListEquals(l.self, o) }
func (l *immList) HashCode() int32   { return listHashCode(l.self) }

// immutableListEquals is AbstractImmutableList.equals: by get(i) against
// the other list's iterator.
func immutableListEquals(l List, o any) bool {
	if Same(o, any(l)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	oit := other.Iterator()
	for i, s := int32(0), l.Size(); i < s; i++ {
		if !oit.HasNext() || !ObjectsEquals(l.Get(i), oit.Next()) {
			return false
		}
	}
	return !oit.HasNext()
}

func (l *immList) Iterator() Iterator         { return &immItr{l: l.self, size: l.self.Size()} }
func (l *immList) ListIterator() ListIterator { return l.ListIteratorAt(0) }

func (l *immList) ListIteratorAt(index int32) ListIterator {
	size := l.self.Size()
	if index < 0 || index > size {
		panic(l.outOfBounds(index))
	}
	return &immItr{l: l.self, size: size, cursor: index}
}

func (l *immList) SubList(from, to int32) List {
	subListRangeCheck(from, to, l.self.Size())
	return newImmSubList(l, from, to-from)
}

// immItr is ImmutableCollections.ListItr.
type immItr struct {
	l      List
	size   int32
	cursor int32
}

func (it *immItr) HasNext() bool { return it.cursor != it.size }

func (it *immItr) Next() (r any) {
	defer it.noSuch()
	r = it.l.Get(it.cursor)
	it.cursor++
	return r
}

// noSuch turns an IndexOutOfBoundsException from get into the
// NoSuchElementException (without a cause) ListItr throws.
func (it *immItr) noSuch() {
	if p := recover(); p != nil {
		if t, ok := p.(Throwable); ok && isIndexOutOfBounds(t) {
			panic(New0((*NoSuchElementException).Init0))
		}
		panic(p)
	}
}

func (it *immItr) Remove()           { panic(unsupported()) }
func (it *immItr) HasPrevious() bool { return it.cursor != 0 }
func (it *immItr) Previous() (r any) {
	defer it.noSuch()
	i := it.cursor - 1
	r = it.l.Get(i)
	it.cursor = i
	return r
}
func (it *immItr) NextIndex() int32     { return it.cursor }
func (it *immItr) PreviousIndex() int32 { return it.cursor - 1 }
func (it *immItr) Set(any)              { panic(unsupported()) }
func (it *immItr) Add(any)              { panic(unsupported()) }

// immSubList is ImmutableCollections.SubList.
type immSubList struct {
	immList
	root   *immList
	offset int32
	size   int32
}

func newImmSubList(root *immList, offset, size int32) *immSubList {
	s := &immSubList{root: root, offset: offset, size: size}
	s.allowNulls = root.allowNulls
	s.self = s
	return s
}

func (s *immSubList) Class_() *Class { return immutableSubListClass }
func (s *immSubList) Size() int32    { return s.size }
func (s *immSubList) IsEmpty() bool  { return s.size == 0 }

func (s *immSubList) Get(i int32) any {
	checkIndex(i, s.size)
	return s.root.Get(s.offset + i)
}

func (s *immSubList) outOfBounds(i int32) Throwable {
	return NewIndexOutOfBoundsException("Index: " + IntToString(i) + " Size: " + IntToString(s.size))
}

func (s *immSubList) ListIteratorAt(index int32) ListIterator {
	if index < 0 || index > s.size {
		panic(s.outOfBounds(index))
	}
	return &immItr{l: s, size: s.size, cursor: index}
}

func (s *immSubList) ListIterator() ListIterator { return s.ListIteratorAt(0) }

func (s *immSubList) SubList(from, to int32) List {
	subListRangeCheck(from, to, s.size)
	return newImmSubList(s.root, s.offset+from, to-from)
}

func (s *immSubList) IndexOf(o any) int32 {
	if !s.allowNulls {
		requireNonNull(o == nil)
	}
	for i := int32(0); i < s.size; i++ {
		if ObjectsEquals(o, s.Get(i)) {
			return i
		}
	}
	return -1
}

func (s *immSubList) LastIndexOf(o any) int32 {
	if !s.allowNulls {
		requireNonNull(o == nil)
	}
	for i := s.size - 1; i >= 0; i-- {
		if ObjectsEquals(o, s.Get(i)) {
			return i
		}
	}
	return -1
}

func (s *immSubList) Contains(o any) bool { return s.IndexOf(o) >= 0 }

func (s *immSubList) ToArray() []any {
	out := make([]any, s.size)
	for i := range out {
		out[i] = s.Get(int32(i))
	}
	return out
}

func (s *immSubList) Reversed() List { return reverseOrderListOf(s, false) }

// ---- Collections.emptyList, singletonList, nCopies ------------------

type emptyList struct{ absList }

func (*emptyList) randomAccess() {}

// CollectionsEmptyList is Collections.emptyList.
func CollectionsEmptyList() List {
	l := &emptyList{}
	l.self = l
	return l
}

func (l *emptyList) Class_() *Class             { return emptyListClass }
func (l *emptyList) Size() int32                { return 0 }
func (l *emptyList) IsEmpty() bool              { return true }
func (l *emptyList) Contains(any) bool          { return false }
func (l *emptyList) ToArray() []any             { return make([]any, 0, 1) }
func (l *emptyList) Iterator() Iterator         { return emptyIterator{} }
func (l *emptyList) ListIterator() ListIterator { return emptyIterator{list: true} }
func (l *emptyList) Get(i int32) any {
	panic(NewIndexOutOfBoundsException("Index: " + IntToString(i)))
}
func (l *emptyList) ContainsAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("isEmpty", "c"))
	}
	return c.IsEmpty()
}
func (l *emptyList) RemoveIf(p Predicate) bool   { requireNonNull(p == nil); return false }
func (l *emptyList) ReplaceAll(op UnaryOperator) { requireNonNull(op == nil) }
func (l *emptyList) Sort(Comparator)             {}
func (l *emptyList) ForEach(f Consumer)          { requireNonNull(f == nil) }
func (l *emptyList) HashCode() int32             { return 1 }
func (l *emptyList) Equals(o any) bool {
	other, ok := o.(List)
	return ok && other.IsEmpty()
}

// emptyIterator is Collections.EmptyIterator and EmptyListIterator.
type emptyIterator struct{ list bool }

func (e emptyIterator) Class_() *Class {
	if e.list {
		return jdkClass("java.util.Collections$EmptyListIterator", KindClass)
	}
	return jdkClass("java.util.Collections$EmptyIterator", KindClass)
}

func (emptyIterator) HasNext() bool { return false }
func (emptyIterator) Next() any     { panic(New0((*NoSuchElementException).Init0)) }
func (emptyIterator) Remove()       { panic(New0((*IllegalStateException).Init0)) }
func (emptyIterator) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
}
func (emptyIterator) HasPrevious() bool    { return false }
func (emptyIterator) Previous() any        { panic(New0((*NoSuchElementException).Init0)) }
func (emptyIterator) NextIndex() int32     { return 0 }
func (emptyIterator) PreviousIndex() int32 { return -1 }
func (emptyIterator) Set(any)              { panic(New0((*IllegalStateException).Init0)) }
func (emptyIterator) Add(any)              { panic(unsupported()) }

type singletonList struct {
	absList
	e any
}

func (*singletonList) randomAccess() {}

// CollectionsSingletonList is Collections.singletonList.
func CollectionsSingletonList(e any) List {
	l := &singletonList{e: e}
	l.self = l
	return l
}

func (l *singletonList) Class_() *Class      { return singletonListClass }
func (l *singletonList) Size() int32         { return 1 }
func (l *singletonList) Contains(o any) bool { return eq(o, l.e) }
func (l *singletonList) Iterator() Iterator  { return &singletonItr{e: l.e, has: true} }
func (l *singletonList) Get(i int32) any {
	if i != 0 {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(i) + ", Size: 1"))
	}
	return l.e
}
func (l *singletonList) ForEach(f Consumer)       { f(l.e) }
func (l *singletonList) RemoveIf(Predicate) bool  { panic(unsupported()) }
func (l *singletonList) ReplaceAll(UnaryOperator) { panic(unsupported()) }
func (l *singletonList) Sort(Comparator)          {}
func (l *singletonList) HashCode() int32          { return 31 + ObjectsHashCode(l.e) }

// singletonItr is Collections.singletonIterator.
type singletonItr struct {
	e   any
	has bool
}

func (it *singletonItr) HasNext() bool { return it.has }
func (it *singletonItr) Next() any {
	if it.has {
		it.has = false
		return it.e
	}
	panic(New0((*NoSuchElementException).Init0))
}
func (it *singletonItr) Remove() { panic(unsupported()) }
func (it *singletonItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	if it.has {
		it.has = false
		f(it.e)
	}
}

type copiesList struct {
	absList
	n int32
	e any
}

func (*copiesList) randomAccess() {}

// CollectionsNCopies is Collections.nCopies.
func CollectionsNCopies(n int32, o any) List {
	if n < 0 {
		panic(NewIllegalArgumentException("List length = " + IntToString(n)))
	}
	return newCopiesList(n, o)
}

func newCopiesList(n int32, o any) *copiesList {
	l := &copiesList{n: n, e: o}
	l.self = l
	return l
}

func (l *copiesList) Class_() *Class      { return copiesListClass }
func (l *copiesList) Size() int32         { return l.n }
func (l *copiesList) Contains(o any) bool { return l.n != 0 && eq(o, l.e) }
func (l *copiesList) IndexOf(o any) int32 {
	if l.Contains(o) {
		return 0
	}
	return -1
}
func (l *copiesList) LastIndexOf(o any) int32 {
	if l.Contains(o) {
		return l.n - 1
	}
	return -1
}
func (l *copiesList) Get(i int32) any {
	checkIndex(i, l.n)
	return l.e
}
func (l *copiesList) ToArray() []any {
	out := make([]any, l.n)
	for i := range out {
		out[i] = l.e
	}
	return out
}
func (l *copiesList) SubList(from, to int32) List {
	subListRangeCheck(from, to, l.n)
	return newCopiesList(to-from, l.e)
}

// ---- Collections.unmodifiableList and unmodifiableCollection --------

// unmodList is Collections.UnmodifiableList and
// UnmodifiableRandomAccessList: reads go to the list, writes throw.
type unmodList struct {
	list List
	ra   bool
}

type unmodRAList struct{ unmodList }

func (*unmodRAList) randomAccess() {}

// CollectionsUnmodifiableList is Collections.unmodifiableList.
func CollectionsUnmodifiableList(l List) List {
	switch l.(type) {
	case nil:
		panic(NewNullPointerException(`Cannot invoke "java.util.List.getClass()" because "list" is null`))
	case *unmodList, *unmodRAList:
		return l
	}
	return newUnmodList(l)
}

func newUnmodList(l List) List {
	if _, ok := l.(randomAccess); ok {
		return &unmodRAList{unmodList{list: l, ra: true}}
	}
	return &unmodList{list: l}
}

func (u *unmodList) Class_() *Class {
	if u.ra {
		return unmodifiableList
	}
	return unmodifiableSeqList
}
func (u *unmodList) Size() int32                     { return u.list.Size() }
func (u *unmodList) IsEmpty() bool                   { return u.list.IsEmpty() }
func (u *unmodList) Contains(o any) bool             { return u.list.Contains(o) }
func (u *unmodList) ToArray() []any                  { return u.list.ToArray() }
func (u *unmodList) ToString() string                { return u.list.ToString() }
func (u *unmodList) ContainsAll(c Collection) bool   { return u.list.ContainsAll(c) }
func (u *unmodList) ForEach(f Consumer)              { u.list.ForEach(f) }
func (u *unmodList) Stream() *Stream                 { return u.list.Stream() }
func (u *unmodList) Add(any) bool                    { panic(unsupported()) }
func (u *unmodList) Remove(any) bool                 { panic(unsupported()) }
func (u *unmodList) AddAll(Collection) bool          { panic(unsupported()) }
func (u *unmodList) RemoveAll(Collection) bool       { panic(unsupported()) }
func (u *unmodList) RetainAll(Collection) bool       { panic(unsupported()) }
func (u *unmodList) Clear()                          { panic(unsupported()) }
func (u *unmodList) RemoveIf(Predicate) bool         { panic(unsupported()) }
func (u *unmodList) Equals(o any) bool               { return Same(o, any(u)) || u.list.Equals(o) }
func (u *unmodList) HashCode() int32                 { return u.list.HashCode() }
func (u *unmodList) Get(i int32) any                 { return u.list.Get(i) }
func (u *unmodList) Set(int32, any) any              { panic(unsupported()) }
func (u *unmodList) AddAt(int32, any)                { panic(unsupported()) }
func (u *unmodList) RemoveAt(int32) any              { panic(unsupported()) }
func (u *unmodList) IndexOf(o any) int32             { return u.list.IndexOf(o) }
func (u *unmodList) LastIndexOf(o any) int32         { return u.list.LastIndexOf(o) }
func (u *unmodList) AddAllAt(int32, Collection) bool { panic(unsupported()) }
func (u *unmodList) ReplaceAll(UnaryOperator)        { panic(unsupported()) }
func (u *unmodList) Sort(Comparator)                 { panic(unsupported()) }
func (u *unmodList) Iterator() Iterator              { return &unmodItr{i: u.list.Iterator()} }
func (u *unmodList) ListIterator() ListIterator      { return u.ListIteratorAt(0) }
func (u *unmodList) ListIteratorAt(i int32) ListIterator {
	return &unmodListItr{i: u.list.(listCore).ListIteratorAt(i)}
}
func (u *unmodList) SubList(from, to int32) List { return newUnmodList(u.list.SubList(from, to)) }
func (u *unmodList) GetFirst() any               { return listGetFirst(u) }
func (u *unmodList) GetLast() any                { return listGetLast(u) }
func (u *unmodList) RemoveFirst() any {
	if u.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	panic(unsupported())
}
func (u *unmodList) RemoveLast() any {
	if u.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	panic(unsupported())
}
func (u *unmodList) AddFirst(any)             { panic(unsupported()) }
func (u *unmodList) AddLast(any)              { panic(unsupported()) }
func (u *unmodList) Reversed() List           { return reverseOrderListOf(u, true) }
func (u *unmodList) removeRange(int32, int32) { panic(unsupported()) }

func (u *unmodRAList) Reversed() List { return reverseOrderListOf(u, true) }
func (u *unmodRAList) SubList(from, to int32) List {
	return newUnmodList(u.list.SubList(from, to))
}

// unmodItr is UnmodifiableCollection's iterator: the collection's own,
// with remove refused.
type unmodItr struct{ i Iterator }

func (it *unmodItr) HasNext() bool { return it.i.HasNext() }
func (it *unmodItr) Next() any     { return it.i.Next() }
func (it *unmodItr) Remove()       { panic(unsupported()) }
func (it *unmodItr) ForEachRemaining(f Consumer) {
	IteratorForEachRemaining(it.i, f)
}

// unmodListItr is UnmodifiableList's list iterator.
type unmodListItr struct{ i ListIterator }

func (it *unmodListItr) HasNext() bool        { return it.i.HasNext() }
func (it *unmodListItr) Next() any            { return it.i.Next() }
func (it *unmodListItr) HasPrevious() bool    { return it.i.HasPrevious() }
func (it *unmodListItr) Previous() any        { return it.i.Previous() }
func (it *unmodListItr) NextIndex() int32     { return it.i.NextIndex() }
func (it *unmodListItr) PreviousIndex() int32 { return it.i.PreviousIndex() }
func (it *unmodListItr) Remove()              { panic(unsupported()) }
func (it *unmodListItr) Set(any)              { panic(unsupported()) }
func (it *unmodListItr) Add(any)              { panic(unsupported()) }
func (it *unmodListItr) ForEachRemaining(f Consumer) {
	IteratorForEachRemaining(it.i, f)
}

// ---- ReverseOrderListView -------------------------------------------

// reverseList is ReverseOrderListView (and its Rand subclass when the
// base is RandomAccess): the base list in the opposite order, reading
// and, when modifiable, writing through.
type reverseList struct {
	base       List
	modifiable bool
	ra         bool
}

type reverseRAList struct{ reverseList }

func (*reverseRAList) randomAccess() {}

// reverseOrderListOf is ReverseOrderListView.of.
func reverseOrderListOf(l List, modifiable bool) List {
	switch v := l.(type) {
	case *reverseList:
		return v.base
	case *reverseRAList:
		return v.base
	}
	if _, ok := l.(randomAccess); ok {
		return &reverseRAList{reverseList{base: l, modifiable: modifiable, ra: true}}
	}
	return &reverseList{base: l, modifiable: modifiable}
}

func (r *reverseList) Class_() *Class {
	if r.ra {
		return reverseListClass
	}
	return reverseSeqListClass
}

func (r *reverseList) checkModifiable() {
	if !r.modifiable {
		panic(unsupported())
	}
}

func (r *reverseList) ForEach(f Consumer) {
	for it := r.Iterator(); it.HasNext(); {
		f(it.Next())
	}
}

func (r *reverseList) Iterator() Iterator {
	return &revDescItr{r: r, it: r.base.(listCore).ListIteratorAt(r.base.Size())}
}

// revDescItr is ReverseOrderListView.DescendingIterator.
type revDescItr struct {
	r  *reverseList
	it ListIterator
}

func (d *revDescItr) HasNext() bool { return d.it.HasPrevious() }
func (d *revDescItr) Next() any     { return d.it.Previous() }
func (d *revDescItr) Remove() {
	d.r.checkModifiable()
	d.it.Remove()
}

func (r *reverseList) Add(e any) bool {
	r.checkModifiable()
	r.base.AddAt(0, e)
	return true
}

func reversedArray(a []any) []any {
	out := make([]any, len(a))
	for i, e := range a {
		out[len(a)-1-i] = e
	}
	return out
}

func (r *reverseList) AddAll(c Collection) bool {
	r.checkModifiable()
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	adds := c.ToArray()
	if len(adds) == 0 {
		return false
	}
	r.base.AddAllAt(0, ArraysAsList(reversedArray(adds)))
	return true
}

func (r *reverseList) Clear() {
	r.checkModifiable()
	r.base.Clear()
}

func (r *reverseList) Contains(o any) bool           { return r.base.Contains(o) }
func (r *reverseList) ContainsAll(c Collection) bool { return r.base.ContainsAll(c) }
func (r *reverseList) IsEmpty() bool                 { return r.base.IsEmpty() }
func (r *reverseList) Size() int32                   { return r.base.Size() }
func (r *reverseList) Stream() *Stream               { return streamOfIterable(r) }
func (r *reverseList) ToArray() []any                { return reversedArray(r.base.ToArray()) }
func (r *reverseList) ToString() string              { return collectionToString(r) }

func (r *reverseList) Equals(o any) bool { return abstractListEquals(r, o) }

func (r *reverseList) HashCode() int32 { return listHashCode(r) }

func (r *reverseList) Remove(o any) bool {
	r.checkModifiable()
	for it := r.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

func (r *reverseList) RemoveAll(c Collection) bool {
	r.checkModifiable()
	requireNonNull(c == nil)
	return removeByIterator(r, func(e any) bool { return c.Contains(e) })
}

func (r *reverseList) RetainAll(c Collection) bool {
	r.checkModifiable()
	requireNonNull(c == nil)
	return removeByIterator(r, func(e any) bool { return !c.Contains(e) })
}

// The SequencedCollection methods are List's defaults: ReverseOrderListView
// does not override them (round 3, lists 114: addFirst on the reversed view
// of an unmodifiable list over a stale subList reads the base's size first,
// a ConcurrentModificationException, where calling the base's addLast threw
// UnsupportedOperationException).
func (r *reverseList) AddFirst(e any) { r.AddAt(0, e) }
func (r *reverseList) AddLast(e any)  { r.Add(e) }

func (r *reverseList) GetFirst() any {
	if r.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return r.Get(0)
}

func (r *reverseList) GetLast() any {
	if r.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return r.Get(r.Size() - 1)
}

func (r *reverseList) RemoveFirst() any {
	if r.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return r.RemoveAt(0)
}

func (r *reverseList) RemoveLast() any {
	if r.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return r.RemoveAt(r.Size() - 1)
}

func checkClosedRange(index, size int32) {
	if index < 0 || index > size {
		panic(NewIndexOutOfBoundsException("Index: " + IntToString(index) + ", Size: " + IntToString(size)))
	}
}

func (r *reverseList) AddAt(index int32, e any) {
	r.checkModifiable()
	size := r.base.Size()
	checkClosedRange(index, size)
	r.base.AddAt(size-index, e)
}

func (r *reverseList) AddAllAt(index int32, c Collection) bool {
	r.checkModifiable()
	size := r.base.Size()
	checkClosedRange(index, size)
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	adds := c.ToArray()
	if len(adds) == 0 {
		return false
	}
	r.base.AddAllAt(size-index, ArraysAsList(reversedArray(adds)))
	return true
}

func (r *reverseList) Get(i int32) any {
	size := r.base.Size()
	checkIndex(i, size)
	return r.base.Get(size - i - 1)
}

func (r *reverseList) IndexOf(o any) int32 {
	i := r.base.LastIndexOf(o)
	if i == -1 {
		return -1
	}
	return r.base.Size() - i - 1
}

func (r *reverseList) LastIndexOf(o any) int32 {
	i := r.base.IndexOf(o)
	if i == -1 {
		return -1
	}
	return r.base.Size() - i - 1
}

func (r *reverseList) ListIterator() ListIterator {
	return r.descendingListIterator(r.base.Size(), 0)
}

func (r *reverseList) ListIteratorAt(index int32) ListIterator {
	size := r.base.Size()
	checkClosedRange(index, size)
	return r.descendingListIterator(size, index)
}

func (r *reverseList) descendingListIterator(size, pos int32) ListIterator {
	if pos < 0 || pos > size {
		panic(NewIndexOutOfBoundsException("pos " + IntToString(pos) + " size " + IntToString(size)))
	}
	return &revListItr{r: r, it: r.base.(listCore).ListIteratorAt(size - pos)}
}

func (r *reverseList) RemoveAt(index int32) any {
	r.checkModifiable()
	size := r.base.Size()
	checkIndex(index, size)
	return r.base.RemoveAt(size - index - 1)
}

func (r *reverseList) RemoveIf(p Predicate) bool {
	r.checkModifiable()
	return r.base.RemoveIf(p)
}

func (r *reverseList) ReplaceAll(op UnaryOperator) {
	r.checkModifiable()
	r.base.ReplaceAll(op)
}

func (r *reverseList) Sort(c Comparator) {
	r.checkModifiable()
	r.base.Sort(collectionsReverseOrder(c))
}

func (r *reverseList) Set(index int32, e any) any {
	r.checkModifiable()
	size := r.base.Size()
	checkIndex(index, size)
	return r.base.Set(size-index-1, e)
}

func (r *reverseList) SubList(from, to int32) List {
	size := r.base.Size()
	checkFromToIndex(from, to, size)
	return &reverseList{base: r.base.SubList(size-to, size-from), modifiable: r.modifiable}
}

func (r *reverseList) Reversed() List { return r.base }

func (r *reverseList) removeRange(from, to int32) {
	// Not a method of ReverseOrderListView: what reaches here is a
	// List.clear-like call that the view does not have.
	panic(unsupported())
}

// checkFromToIndex is Objects.checkFromToIndex.
func checkFromToIndex(from, to, length int32) {
	if from < 0 || from > to || to > length {
		panic(NewIndexOutOfBoundsException("Range [" + IntToString(from) + ", " + IntToString(to) + ") out of bounds for length " + IntToString(length)))
	}
}

// revListItr is ReverseOrderListView.DescendingListIterator.
type revListItr struct {
	r  *reverseList
	it ListIterator
}

func (d *revListItr) HasNext() bool        { return d.it.HasPrevious() }
func (d *revListItr) Next() any            { return d.it.Previous() }
func (d *revListItr) HasPrevious() bool    { return d.it.HasNext() }
func (d *revListItr) Previous() any        { return d.it.Next() }
func (d *revListItr) NextIndex() int32     { return d.r.base.Size() - d.it.NextIndex() }
func (d *revListItr) PreviousIndex() int32 { return d.NextIndex() - 1 }
func (d *revListItr) Remove() {
	d.r.checkModifiable()
	d.it.Remove()
}
func (d *revListItr) Set(e any) {
	d.r.checkModifiable()
	d.it.Set(e)
}
func (d *revListItr) Add(e any) {
	d.r.checkModifiable()
	d.it.Add(e)
	d.it.Previous()
}

// ---- Collections' list algorithms -----------------------------------

// CollectionsSort is Collections.sort(List).
func CollectionsSort(l List) { l.Sort(nil) }

// CollectionsSwap is Collections.swap.
func CollectionsSwap(l List, i, j int32) { l.Set(i, l.Set(j, l.Get(i))) }

// CollectionsReverse is Collections.reverse.
func CollectionsReverse(l List) {
	size := l.Size()
	if _, ra := l.(randomAccess); size < 18 || ra {
		for i, mid, j := int32(0), size>>1, size-1; i < mid; i, j = i+1, j-1 {
			CollectionsSwap(l, i, j)
		}
		return
	}
	fwd := l.ListIterator()
	rev := l.ListIteratorAt(size)
	for i, mid := int32(0), l.Size()>>1; i < mid; i++ {
		tmp := fwd.Next()
		fwd.Set(rev.Previous())
		rev.Set(tmp)
	}
}

// CollectionsRotate is Collections.rotate.
func CollectionsRotate(l List, distance int32) {
	if _, ra := l.(randomAccess); ra || l.Size() < 100 {
		size := l.Size()
		if size == 0 {
			return
		}
		distance %= size
		if distance < 0 {
			distance += size
		}
		if distance == 0 {
			return
		}
		for cycleStart, nMoved := int32(0), int32(0); nMoved != size; cycleStart++ {
			displaced := l.Get(cycleStart)
			i := cycleStart
			for {
				i += distance
				if i >= size {
					i -= size
				}
				displaced = l.Set(i, displaced)
				nMoved++
				if i == cycleStart {
					break
				}
			}
		}
		return
	}
	size := l.Size()
	if size == 0 {
		return
	}
	mid := -distance % size
	if mid < 0 {
		mid += size
	}
	if mid == 0 {
		return
	}
	CollectionsReverse(l.SubList(0, mid))
	CollectionsReverse(l.SubList(mid, size))
	CollectionsReverse(l)
}

// CollectionsFill is Collections.fill.
func CollectionsFill(l List, v any) {
	size := l.Size()
	if _, ra := l.(randomAccess); size < 25 || ra {
		for i := int32(0); i < size; i++ {
			l.Set(i, v)
		}
		return
	}
	itr := l.ListIterator()
	for i := int32(0); i < size; i++ {
		itr.Next()
		itr.Set(v)
	}
}

// CollectionsBinarySearch is Collections.binarySearch(list, key) and,
// with a comparator, binarySearch(list, key, comparator).
func CollectionsBinarySearch(l List, key any, c Comparator) int32 {
	_, ra := l.(randomAccess)
	if ra || l.Size() < 5000 {
		low, high := int32(0), l.Size()-1
		for low <= high {
			mid := int32(uint32(low+high) >> 1)
			midVal := l.Get(mid)
			var cmp int32
			if c == nil {
				cmp = naturalCompare(midVal, key, "midVal")
			} else {
				cmp = c(midVal, key)
			}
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
	low, high := int32(0), l.Size()-1
	i := l.ListIterator()
	for low <= high {
		mid := int32(uint32(low+high) >> 1)
		midVal := iteratorGet(i, mid)
		var cmp int32
		if c == nil {
			cmp = naturalCompare(midVal, key, "midVal")
		} else {
			cmp = c(midVal, key)
		}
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

// iteratorGet is Collections.get: the element at index, by moving the
// list iterator.
func iteratorGet(i ListIterator, index int32) any {
	var obj any
	pos := i.NextIndex()
	if pos <= index {
		for {
			obj = i.Next()
			if pos >= index {
				break
			}
			pos++
		}
	} else {
		for {
			obj = i.Previous()
			pos--
			if pos <= index {
				break
			}
		}
	}
	return obj
}

// CollectionsDisjoint is Collections.disjoint.
func CollectionsDisjoint(c1, c2 Collection) bool {
	contains, iterate := c2, c1
	if isSet(c1) {
		iterate, contains = c2, c1
	} else if !isSet(c2) {
		n1, n2 := c1.Size(), c2.Size()
		if n1 == 0 || n2 == 0 {
			return true
		}
		if n1 > n2 {
			iterate, contains = c2, c1
		}
	}
	for it := iterate.Iterator(); it.HasNext(); {
		if contains.Contains(it.Next()) {
			return false
		}
	}
	return true
}

// isSet is `instanceof Set`: Set's Go type is Collection, so the test is
// on the runtime's set classes.
func isSet(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return JDKInterface("java.util.Set").IsAssignableFrom(GetClass(c))
}

func arrayIndexError(i, n int) Throwable {
	return New1((*ArrayIndexOutOfBoundsException).InitM, "Index "+IntToString(int32(i))+" out of bounds for length "+IntToString(int32(n)))
}

// CollectionsMax is Collections.max.
func CollectionsMax(c Collection, cmp Comparator) any {
	i := c.Iterator()
	candidate := i.Next()
	for i.HasNext() {
		next := i.Next()
		if cmp == nil {
			if naturalCompare(next, candidate, "next") > 0 {
				candidate = next
			}
		} else if cmp(next, candidate) > 0 {
			candidate = next
		}
	}
	return candidate
}

// CollectionsMin is Collections.min.
func CollectionsMin(c Collection, cmp Comparator) any {
	i := c.Iterator()
	candidate := i.Next()
	for i.HasNext() {
		next := i.Next()
		if cmp == nil {
			if naturalCompare(next, candidate, "next") < 0 {
				candidate = next
			}
		} else if cmp(next, candidate) < 0 {
			candidate = next
		}
	}
	return candidate
}

// CollectionsFrequency is Collections.frequency.
func CollectionsFrequency(c Collection, o any) int32 {
	n := int32(0)
	for it := c.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			n++
		}
	}
	return n
}

// CollectionsAddAll is Collections.addAll(Collection, T...).
func CollectionsAddAll(c Collection, elems []any) bool {
	result := false
	for _, e := range elems {
		if c.Add(e) {
			result = true
		}
	}
	return result
}
