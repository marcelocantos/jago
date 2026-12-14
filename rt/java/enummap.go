// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math/bits"

// java.util.EnumMap and RegularEnumSet (JDK 21): an array of values by
// ordinal and a bit vector, with the JDK's type checks (a key of
// another class is a ClassCastException to put, and simply absent to
// get, containsKey and remove), its iterators (not fail-fast: they see
// the array or the bits as they go), and its messages (D63).

var (
	enumMapClass   = jdkClass("java.util.EnumMap", KindClass)
	regEnumSetCls  = jdkClass("java.util.RegularEnumSet", KindClass)
	enumMapKeys    = jdkClass("java.util.EnumMap$KeySet", KindClass)
	enumMapValues  = jdkClass("java.util.EnumMap$Values", KindClass)
	enumMapEntries = jdkClass("java.util.EnumMap$EntrySet", KindClass)
)

// enumNull is EnumMap.NULL: the stored form of a null value.
var enumNull any = new(struct{ enumNull bool })

func maskNull(v any) any {
	if v == nil {
		return enumNull
	}
	return v
}

func unmaskNull(v any) any {
	if Same(v, enumNull) {
		return nil
	}
	return v
}

// EnumMap is java.util.EnumMap.
type EnumMap struct {
	keyType  *Class
	universe []any
	vals     []any
	size     int32
}

// NewEnumMap is `new EnumMap<>(Class)`.
func NewEnumMap(c *Class) *EnumMap {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	u := c.GetEnumConstants()
	if u == nil {
		panic(NewNullPointerException(`Cannot read the array length because "this.keyUniverse" is null`))
	}
	return &EnumMap{keyType: c, universe: u, vals: make([]any, len(u))}
}

// As_EnumMap is the instanceof EnumMap test.
func (m *EnumMap) As_EnumMap() *EnumMap { return m }

func (m *EnumMap) Class_() *Class { return enumMapClass }
func (m *EnumMap) Size() int32    { return m.size }
func (m *EnumMap) IsEmpty() bool  { return m.size == 0 }

func (m *EnumMap) isValidKey(key any) bool {
	if key == nil {
		return false
	}
	c := GetClass(key)
	return c == m.keyType || c.enumOf == m.keyType
}

func (m *EnumMap) typeCheck(key any) {
	if key == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.getClass()" because "key" is null`))
	}
	c := GetClass(key)
	if c != m.keyType && c.enumOf != m.keyType {
		panic(New1((*ClassCastException).InitM, c.ToString()+" != "+m.keyType.ToString()))
	}
}

func ordinalOf(key any) int { return int(key.(EnumValue).Ordinal()) }

func (m *EnumMap) Get(key any) any {
	if !m.isValidKey(key) {
		return nil
	}
	return unmaskNull(m.vals[ordinalOf(key)])
}

func (m *EnumMap) ContainsKey(key any) bool {
	return m.isValidKey(key) && m.vals[ordinalOf(key)] != nil
}

func (m *EnumMap) ContainsValue(v any) bool {
	v = maskNull(v)
	for _, x := range m.vals {
		if x != nil && (Same(x, v) || Equals(v, x)) {
			return true
		}
	}
	return false
}

func (m *EnumMap) Put(key, value any) any {
	if _, ok := key.(EnumValue); !ok && key != nil {
		// The bridge put(Object, Object) casts the key to Enum first.
		panic(classCast(key, JDKClass("java.lang.Enum")))
	}
	m.typeCheck(key)
	i := ordinalOf(key)
	old := m.vals[i]
	m.vals[i] = maskNull(value)
	if old == nil {
		m.size++
	}
	return unmaskNull(old)
}

func (m *EnumMap) Remove(key any) any {
	if !m.isValidKey(key) {
		return nil
	}
	i := ordinalOf(key)
	old := m.vals[i]
	m.vals[i] = nil
	if old != nil {
		m.size--
	}
	return unmaskNull(old)
}

func (m *EnumMap) containsMapping(key, value any) bool {
	return m.isValidKey(key) && eqMasked(maskNull(value), m.vals[ordinalOf(key)])
}

func eqMasked(a, b any) bool { return b != nil && (Same(a, b) || Equals(a, b)) }

func (m *EnumMap) removeMapping(key, value any) bool {
	if !m.isValidKey(key) {
		return false
	}
	i := ordinalOf(key)
	if eqMasked(maskNull(value), m.vals[i]) {
		m.vals[i] = nil
		m.size--
		return true
	}
	return false
}

func (m *EnumMap) PutAll(src Map) {
	if src == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map.entrySet()" because "m" is null`))
	}
	if em, ok := src.(*EnumMap); ok {
		if em.keyType != m.keyType {
			if em.IsEmpty() {
				return
			}
			panic(New1((*ClassCastException).InitM, em.keyType.ToString()+" != "+m.keyType.ToString()))
		}
		for i, v := range em.vals {
			if v != nil {
				if m.vals[i] == nil {
					m.size++
				}
				m.vals[i] = v
			}
		}
		return
	}
	absMapPutAll(m, src)
}

func (m *EnumMap) Clear() {
	for i := range m.vals {
		m.vals[i] = nil
	}
	m.size = 0
}

func (m *EnumMap) Equals(o any) bool {
	if Same(o, any(m)) {
		return true
	}
	if em, ok := o.(*EnumMap); ok {
		if em.keyType != m.keyType {
			return m.size == 0 && em.size == 0
		}
		for i, ours := range m.vals {
			his := em.vals[i]
			if !Same(his, ours) && (his == nil || !Equals(his, ours)) {
				return false
			}
		}
		return true
	}
	other, ok := o.(Map)
	if !ok || m.size != other.Size() {
		return false
	}
	for i, x := range m.vals {
		if x == nil {
			continue
		}
		key, value := m.universe[i], unmaskNull(x)
		if value == nil {
			if !(other.Get(key) == nil && other.ContainsKey(key)) {
				return false
			}
		} else if !Equals(value, other.Get(key)) {
			return false
		}
	}
	return true
}

func (m *EnumMap) HashCode() int32 {
	h := int32(0)
	for i, x := range m.vals {
		if x != nil {
			vh := int32(0)
			if !Same(x, enumNull) {
				vh = HashCode(x)
			}
			h += HashCode(m.universe[i]) ^ vh
		}
	}
	return h
}

func (m *EnumMap) ToString() string { return mapToString(m) }

func (m *EnumMap) GetOrDefault(key, def any) any   { return mapGetOrDefault(m, key, def) }
func (m *EnumMap) ForEach(f BiConsumer)            { mapForEach(m, f) }
func (m *EnumMap) ReplaceAll(f BiFunction)         { mapReplaceAll(m, f) }
func (m *EnumMap) Replace(key, value any) any      { return mapReplace(m, key, value) }
func (m *EnumMap) ReplaceIf(key, old, v any) bool  { return mapReplaceIf(m, key, old, v) }
func (m *EnumMap) RemoveEntry(key, value any) bool { return mapRemoveIf(m, key, value) }
func (m *EnumMap) PutIfAbsent(key, value any) any  { return mapPutIfAbsent(m, key, value) }
func (m *EnumMap) ComputeIfAbsent(key any, f Function) any {
	return mapComputeIfAbsent(m, key, f)
}
func (m *EnumMap) ComputeIfPresent(key any, f BiFunction) any {
	return mapComputeIfPresent(m, key, f)
}
func (m *EnumMap) Compute(key any, f BiFunction) any { return mapCompute(m, key, f) }
func (m *EnumMap) Merge(key, value any, f BiFunction) any {
	return mapMerge(m, key, value, f)
}

func (m *EnumMap) KeySet() Set        { return &enumMapView{m: m, kind: viewKeys} }
func (m *EnumMap) Values() Collection { return &enumMapView{m: m, kind: viewValues} }
func (m *EnumMap) EntrySet() Set      { return &enumMapView{m: m, kind: viewEntries} }

// enumMapIter is EnumMap.EnumMapIterator.
type enumMapIter struct {
	m         *EnumMap
	index     int
	lastIndex int
	kind      int
	lastEntry *enumMapEntry
}

func (it *enumMapIter) HasNext() bool {
	for it.index < len(it.m.vals) && it.m.vals[it.index] == nil {
		it.index++
	}
	return it.index != len(it.m.vals)
}

func (it *enumMapIter) Next() any {
	if !it.HasNext() {
		panic(New0((*NoSuchElementException).Init0))
	}
	switch it.kind {
	case viewKeys:
		it.lastIndex = it.index
		it.index++
		return it.m.universe[it.lastIndex]
	case viewValues:
		it.lastIndex = it.index
		it.index++
		return unmaskNull(it.m.vals[it.lastIndex])
	}
	it.lastEntry = &enumMapEntry{m: it.m, index: it.index}
	it.index++
	return it.lastEntry
}

func (it *enumMapIter) Remove() {
	if it.kind == viewEntries {
		if it.lastEntry == nil {
			it.lastIndex = -1
		} else {
			it.lastIndex = it.lastEntry.index
		}
	}
	if it.lastIndex < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	if it.m.vals[it.lastIndex] != nil {
		it.m.vals[it.lastIndex] = nil
		it.m.size--
	}
	if it.kind == viewEntries {
		it.lastEntry.index = -1
		it.lastEntry = nil
	}
	it.lastIndex = -1
}

// enumMapEntry is EnumMap.EntryIterator.Entry: a live slot; after
// remove through the iterator it is detached.
type enumMapEntry struct {
	m     *EnumMap
	index int
}

var enumMapEntryClass = jdkClass("java.util.EnumMap$EntryIterator$Entry", KindClass)

func (e *enumMapEntry) Class_() *Class { return enumMapEntryClass }

func (e *enumMapEntry) check() {
	if e.index < 0 {
		panic(NewIllegalStateException("Entry was removed"))
	}
}
func (e *enumMapEntry) GetKey() any   { e.check(); return e.m.universe[e.index] }
func (e *enumMapEntry) GetValue() any { e.check(); return unmaskNull(e.m.vals[e.index]) }
func (e *enumMapEntry) SetValue(v any) any {
	e.check()
	old := unmaskNull(e.m.vals[e.index])
	e.m.vals[e.index] = maskNull(v)
	return old
}
func (e *enumMapEntry) Equals(o any) bool {
	if e.index < 0 {
		return Same(o, any(e))
	}
	x, ok := o.(MapEntry)
	if !ok {
		return false
	}
	ours := unmaskNull(e.m.vals[e.index])
	his := x.GetValue()
	return Same(x.GetKey(), e.m.universe[e.index]) && (Same(ours, his) || ours != nil && Equals(ours, his))
}
func (e *enumMapEntry) HashCode() int32 {
	if e.index < 0 {
		return IdentityHashCode(e)
	}
	// EnumMap.entryHashCode: vals[index].hashCode(), the stored NULL's
	// being 0, and a slot emptied since a NullPointerException.
	v := e.m.vals[e.index]
	if v == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.hashCode()" because "this.vals[index]" is null`))
	}
	vh := int32(0)
	if !Same(v, enumNull) {
		vh = HashCode(v)
	}
	return HashCode(e.m.universe[e.index]) ^ vh
}
func (e *enumMapEntry) ToString() string {
	if e.index < 0 {
		return "java.util.EnumMap$EntryIterator$Entry@" + IntToHexString(IdentityHashCode(e))
	}
	return canonical(Str(e.m.universe[e.index]) + "=" + Str(unmaskNull(e.m.vals[e.index])))
}

// enumMapView is EnumMap's KeySet, Values and EntrySet.
type enumMapView struct {
	m    *EnumMap
	kind int
}

func (v *enumMapView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return enumMapKeys
	case viewValues:
		return enumMapValues
	}
	return enumMapEntries
}
func (v *enumMapView) Iterator() Iterator { return &enumMapIter{m: v.m, kind: v.kind, lastIndex: -1} }
func (v *enumMapView) Size() int32        { return v.m.size }
func (v *enumMapView) IsEmpty() bool      { return v.m.size == 0 }
func (v *enumMapView) Clear()             { v.m.Clear() }
func (v *enumMapView) Contains(o any) bool {
	switch v.kind {
	case viewKeys:
		return v.m.ContainsKey(o)
	case viewValues:
		return v.m.ContainsValue(o)
	}
	e, ok := o.(MapEntry)
	return ok && v.m.containsMapping(e.GetKey(), e.GetValue())
}
func (v *enumMapView) Remove(o any) bool {
	switch v.kind {
	case viewKeys:
		old := v.m.size
		v.m.Remove(o)
		return v.m.size != old
	case viewValues:
		o = maskNull(o)
		for i, x := range v.m.vals {
			if x != nil && (Same(x, o) || Equals(o, x)) {
				v.m.vals[i] = nil
				v.m.size--
				return true
			}
		}
		return false
	}
	e, ok := o.(MapEntry)
	return ok && v.m.removeMapping(e.GetKey(), e.GetValue())
}
func (v *enumMapView) ToArray() []any {
	if v.kind == viewEntries {
		// EntrySet.fillEntryArray: an array of the map's size, filled from
		// the slots. An entry's setValue after its mapping was removed
		// refills a slot without counting it, and then the slots outnumber
		// the size (round 3, maps 101, 105, 106: the JVM's
		// ArrayIndexOutOfBoundsException) or fall short of it (nulls).
		a := make([]any, v.m.size)
		j := 0
		for i, x := range v.m.vals {
			if x == nil {
				continue
			}
			if j >= len(a) {
				panic(New1((*ArrayIndexOutOfBoundsException).InitM, "Index "+IntToString(int32(j))+" out of bounds for length "+IntToString(int32(len(a)))))
			}
			a[j] = NewMapEntry(v.m.universe[i], unmaskNull(x))
			j++
		}
		return a
	}
	out := make([]any, 0, v.m.size)
	for i, x := range v.m.vals {
		if x == nil {
			continue
		}
		switch v.kind {
		case viewKeys:
			out = append(out, v.m.universe[i])
		case viewValues:
			out = append(out, unmaskNull(x))
		default:
			out = append(out, NewMapEntry(v.m.universe[i], unmaskNull(x)))
		}
	}
	return out
}
func (v *enumMapView) Add(any) bool                  { panic(unsupported()) }
func (v *enumMapView) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *enumMapView) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *enumMapView) RemoveAll(c Collection) bool {
	if v.kind == viewValues {
		return abstractRemoveAll(v, c)
	}
	return abstractSetRemoveAll(v, c)
}
func (v *enumMapView) RetainAll(c Collection) bool { return abstractRetainAll(v, c) }
func (v *enumMapView) RemoveIf(p Predicate) bool   { return collectionRemoveIf(v, p) }
func (v *enumMapView) Stream() *Stream             { return streamOfIterable(v) }
func (v *enumMapView) ForEach(f Consumer)          { iterableForEach(v, f) }
func (v *enumMapView) Equals(o any) bool {
	if v.kind == viewValues {
		return Same(o, any(v))
	}
	return abstractSetEquals(v, o)
}
func (v *enumMapView) HashCode() int32 {
	if v.kind == viewValues {
		return IdentityHashCode(v)
	}
	return setHashCode(v)
}
func (v *enumMapView) ToString() string { return collectionToString(v) }

// EnumSet is java.util.RegularEnumSet: a bit vector over the enum's
// constants (the runtime's enums have at most 64).
type EnumSet struct {
	elementType *Class
	universe    []any
	elements    uint64
}

// As_EnumSet is the instanceof EnumSet test.
func (s *EnumSet) As_EnumSet() *EnumSet { return s }

func (s *EnumSet) Class_() *Class { return regEnumSetCls }

// EnumSetNoneOf is EnumSet.noneOf.
func EnumSetNoneOf(c *Class) *EnumSet {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	u := c.GetEnumConstants()
	if u == nil {
		panic(New1((*ClassCastException).InitM, c.ToString()+" not an enum"))
	}
	if len(u) > 64 {
		panic(NewUnsupportedOperationException("jago: EnumSet of an enum with more than 64 constants (JumboEnumSet) is not modelled"))
	}
	return &EnumSet{elementType: c, universe: u}
}

// EnumSetAllOf is EnumSet.allOf.
func EnumSetAllOf(c *Class) *EnumSet {
	s := EnumSetNoneOf(c)
	if n := len(s.universe); n > 0 {
		s.elements = ^uint64(0) >> (64 - n)
	}
	return s
}

func declaringClassOf(e any) *Class {
	if e == nil {
		panic(NewNullPointerException(`Cannot invoke "java.lang.Enum.getDeclaringClass()" because "e" is null`))
	}
	return e.(EnumValue).GetDeclaringClass()
}

// EnumSetOf is EnumSet.of(first, rest...).
func EnumSetOf(elems []any) *EnumSet {
	s := EnumSetNoneOf(declaringClassOf(elems[0]))
	for _, e := range elems {
		s.Add(e)
	}
	return s
}

// EnumSetCopyOf is EnumSet.copyOf(Collection).
func EnumSetCopyOf(c Collection) *EnumSet {
	if c == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Collection.isEmpty()" because "c" is null`))
	}
	if es, ok := c.(*EnumSet); ok {
		cp := *es
		return &cp
	}
	if c.IsEmpty() {
		panic(NewIllegalArgumentException("Collection is empty"))
	}
	it := c.Iterator()
	s := EnumSetOf([]any{it.Next()})
	for it.HasNext() {
		s.Add(it.Next())
	}
	return s
}

// EnumSetComplementOf is EnumSet.complementOf.
func EnumSetComplementOf(src Set) *EnumSet {
	s := EnumSetCopyOf(src)
	if n := len(s.universe); n > 0 {
		s.elements ^= ^uint64(0) >> (64 - n)
	}
	return s
}

// EnumSetRange is EnumSet.range.
func EnumSetRange(from, to any) *EnumSet {
	f := from.(EnumValue)
	if f.CompareTo(to) > 0 {
		panic(NewIllegalArgumentException(f.ToString() + " > " + to.(EnumValue).ToString()))
	}
	s := EnumSetNoneOf(f.GetDeclaringClass())
	lo, hi := uint(f.Ordinal()), uint(to.(EnumValue).Ordinal())
	s.elements = (^uint64(0) >> (63 - hi)) &^ (uint64(1)<<lo - 1)
	return s
}

func (s *EnumSet) member(e any) (uint64, bool) {
	if e == nil {
		return 0, false
	}
	c := GetClass(e)
	if c != s.elementType && c.enumOf != s.elementType {
		return 0, false
	}
	return 1 << uint(ordinalOf(e)), true
}

func (s *EnumSet) Size() int32   { return int32(bits.OnesCount64(s.elements)) }
func (s *EnumSet) IsEmpty() bool { return s.elements == 0 }
func (s *EnumSet) Contains(e any) bool {
	b, ok := s.member(e)
	return ok && s.elements&b != 0
}

func (s *EnumSet) Add(e any) bool {
	if e == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.getClass()" because "e" is null`))
	}
	if _, ok := e.(EnumValue); !ok {
		// The bridge add(Object) casts to Enum first.
		panic(classCast(e, JDKClass("java.lang.Enum")))
	}
	b, ok := s.member(e)
	if !ok {
		panic(New1((*ClassCastException).InitM, GetClass(e).ToString()+" != "+s.elementType.ToString()))
	}
	old := s.elements
	s.elements |= b
	return s.elements != old
}

func (s *EnumSet) Remove(e any) bool {
	b, ok := s.member(e)
	if !ok {
		return false
	}
	old := s.elements
	s.elements &^= b
	return s.elements != old
}

func (s *EnumSet) Clear() { s.elements = 0 }

func (s *EnumSet) AddAll(c Collection) bool {
	es, ok := c.(*EnumSet)
	if !ok {
		return abstractAddAll(s, c)
	}
	if es.elementType != s.elementType {
		if es.IsEmpty() {
			return false
		}
		panic(New1((*ClassCastException).InitM, es.elementType.ToString()+" != "+s.elementType.ToString()))
	}
	old := s.elements
	s.elements |= es.elements
	return s.elements != old
}

func (s *EnumSet) RemoveAll(c Collection) bool {
	es, ok := c.(*EnumSet)
	if !ok {
		return abstractSetRemoveAll(s, c)
	}
	if es.elementType != s.elementType {
		return false
	}
	old := s.elements
	s.elements &^= es.elements
	return s.elements != old
}

func (s *EnumSet) RetainAll(c Collection) bool {
	es, ok := c.(*EnumSet)
	if !ok {
		return abstractRetainAll(s, c)
	}
	if es.elementType != s.elementType {
		changed := s.elements != 0
		s.elements = 0
		return changed
	}
	old := s.elements
	s.elements &= es.elements
	return s.elements != old
}

func (s *EnumSet) ContainsAll(c Collection) bool {
	es, ok := c.(*EnumSet)
	if !ok {
		return abstractContainsAll(s, c)
	}
	if es.elementType != s.elementType {
		return es.IsEmpty()
	}
	return es.elements&^s.elements == 0
}

func (s *EnumSet) Equals(o any) bool {
	es, ok := o.(*EnumSet)
	if !ok {
		return abstractSetEquals(s, o)
	}
	if es.elementType != s.elementType {
		return s.elements == 0 && es.elements == 0
	}
	return es.elements == s.elements
}

func (s *EnumSet) Iterator() Iterator        { return &enumSetIter{s: s, unseen: s.elements} }
func (s *EnumSet) RemoveIf(p Predicate) bool { return collectionRemoveIf(s, p) }
func (s *EnumSet) ToArray() []any            { return abstractToArray(s) }
func (s *EnumSet) Stream() *Stream           { return streamOfIterable(s) }
func (s *EnumSet) ForEach(f Consumer)        { iterableForEach(s, f) }
func (s *EnumSet) HashCode() int32           { return setHashCode(s) }
func (s *EnumSet) ToString() string          { return collectionToString(s) }

// enumSetIter is RegularEnumSet.EnumSetIterator: the bits unseen when it
// was made.
type enumSetIter struct {
	s            *EnumSet
	unseen, last uint64
}

func (it *enumSetIter) HasNext() bool { return it.unseen != 0 }
func (it *enumSetIter) Next() any {
	if it.unseen == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.last = it.unseen & -it.unseen
	it.unseen -= it.last
	return it.s.universe[bits.TrailingZeros64(it.last)]
}
func (it *enumSetIter) Remove() {
	if it.last == 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.s.elements &^= it.last
	it.last = 0
}
