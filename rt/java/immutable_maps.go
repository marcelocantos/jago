// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Set.of, Set.copyOf, Map.of, Map.copyOf and Map.ofEntries
// (ImmutableCollections.Set12, SetN, Map1, MapN), and Collections'
// emptySet, singleton, emptyMap and singletonMap, as their JDK classes
// (D63). The JDK salts the iteration order of the immutable sets and maps
// per run; these keep the order of the arguments (a Known difference no
// program can rely on).

var (
	set12Class          = jdkClass("java.util.ImmutableCollections$Set12", KindClass)
	setNClass           = jdkClass("java.util.ImmutableCollections$SetN", KindClass)
	map1Class           = jdkClass("java.util.ImmutableCollections$Map1", KindClass)
	mapNClass           = jdkClass("java.util.ImmutableCollections$MapN", KindClass)
	immMapEntrySetClass = jdkClass("java.util.ImmutableCollections$MapN$1", KindClass)
	keyValueHolderClass = jdkClass("java.util.KeyValueHolder", KindClass)
	absMapKeySetClass   = jdkClass("java.util.AbstractMap$1", KindClass)
)

// immSet is Set12 (when it has one or two elements and was made so) and
// SetN.
type immSet struct {
	es     []any
	twelve bool
}

// SetOf is Set.of(...).
func SetOf(elems []any) Set {
	s := &immSet{twelve: len(elems) == 1 || len(elems) == 2}
	if len(elems) == 2 {
		// Set12(e0, e1): e0.equals(Objects.requireNonNull(e1)).
		requireNonNull(elems[1] == nil)
		if elems[0] == nil {
			panic(NewNullPointerException(`Cannot invoke "Object.equals(Object)" because "e0" is null`))
		}
	}
	for _, e := range elems {
		if e == nil {
			if len(elems) > 2 {
				// SetN probes with pe.hashCode().
				panic(NewNullPointerException(`Cannot invoke "Object.hashCode()" because "pe" is null`))
			}
			panic(NewNullPointerException(NullString))
		}
		for _, x := range s.es {
			if Equals(x, e) {
				panic(NewIllegalArgumentException("duplicate element: " + Str(e)))
			}
		}
		s.es = append(s.es, e)
	}
	return s
}

// SetCopyOf is Set.copyOf: an immutable set unchanged, any other
// collection through a HashSet (so duplicates collapse) to Set.of.
func SetCopyOf(c Collection) Set {
	if s, ok := c.(*immSet); ok {
		return s
	}
	if c == nil {
		panic(nullCollection("isEmpty", "coll"))
	}
	// Set.copyOf asks isEmpty first: on a sub-map's view that compares
	// the first key with the bound, which decides the exception.
	if c.IsEmpty() {
		return SetOf(nil)
	}
	return SetOf(NewHashSetOf(c).ToArray())
}

func (s *immSet) Class_() *Class {
	if s.twelve {
		return set12Class
	}
	return setNClass
}
func (s *immSet) Size() int32   { return int32(len(s.es)) }
func (s *immSet) IsEmpty() bool { return len(s.es) == 0 }
func (s *immSet) Contains(o any) bool {
	if o == nil {
		if s.twelve {
			panic(NewNullPointerException(`Cannot invoke "Object.equals(Object)" because "o" is null`))
		}
		panic(NewNullPointerException(NullString))
	}
	for _, e := range s.es {
		if Equals(o, e) {
			return true
		}
	}
	return false
}
func (s *immSet) Iterator() Iterator {
	if s.twelve {
		return &noRemoveIter{set12ItrClass, &sliceIterator{elems: s.es}}
	}
	return &noRemoveIter{jdkClass("java.util.ImmutableCollections$SetN$SetNIterator", KindClass), &sliceIterator{elems: s.es}}
}

var set12ItrClass = jdkClass("java.util.ImmutableCollections$Set12$1", KindClass)

func (s *immSet) Add(any) bool                  { panic(unsupported()) }
func (s *immSet) AddAll(Collection) bool        { panic(unsupported()) }
func (s *immSet) Clear()                        { panic(unsupported()) }
func (s *immSet) Remove(any) bool               { panic(unsupported()) }
func (s *immSet) RemoveAll(Collection) bool     { panic(unsupported()) }
func (s *immSet) RemoveIf(Predicate) bool       { panic(unsupported()) }
func (s *immSet) RetainAll(Collection) bool     { panic(unsupported()) }
func (s *immSet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *immSet) ToArray() []any                { return ownArray(append([]any{}, s.es...)) }
func (s *immSet) Stream() *Stream               { return streamOfIterable(s) }
func (s *immSet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *immSet) ToString() string              { return collectionToString(s) }
func (s *immSet) HashCode() int32               { return setHashCode(s) }

// Equals is AbstractImmutableSet.equals: every element of the other set
// must be non-null and contained.
func (s *immSet) Equals(o any) bool {
	if Same(o, any(s)) {
		return true
	}
	if !IsSet(o) {
		return false
	}
	c := o.(Collection)
	if c.Size() != s.Size() {
		return false
	}
	for it := c.Iterator(); it.HasNext(); {
		e := it.Next()
		if e == nil || !s.Contains(e) {
			return false
		}
	}
	return true
}

// immMap is Map1 (one entry, made so) and MapN.
type immMap struct {
	ks, vs []any
	one    bool
}

// MapOf is Map.of(k1, v1, ...).
func MapOf(kv []any) Map {
	m := &immMap{one: len(kv) == 2}
	for i := 0; i+1 < len(kv); i += 2 {
		k, v := kv[i], kv[i+1]
		requireNonNull(k == nil)
		requireNonNull(v == nil)
		for _, x := range m.ks {
			if Equals(x, k) {
				panic(NewIllegalArgumentException("duplicate key: " + Str(k)))
			}
		}
		m.ks = append(m.ks, k)
		m.vs = append(m.vs, v)
	}
	return m
}

// MapOfEntries is Map.ofEntries(Map.Entry...).
func MapOfEntries(entries []any) Map {
	kv := make([]any, 0, 2*len(entries))
	for _, e := range entries {
		if e == nil {
			if len(entries) == 1 {
				panic(NewNullPointerException(`Cannot invoke "java.util.Map$Entry.getKey()" because "entries[0]" is null`))
			}
			panic(NewNullPointerException(`Cannot invoke "java.util.Map$Entry.getKey()" because "entry" is null`))
		}
		en := e.(MapEntry)
		kv = append(kv, en.GetKey(), en.GetValue())
	}
	m := MapOf(kv).(*immMap)
	m.one = false
	if len(entries) == 1 {
		m.one = true
	}
	return m
}

// MapCopyOf is Map.copyOf.
func MapCopyOf(src Map) Map {
	if m, ok := src.(*immMap); ok {
		return m
	}
	if src == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map.isEmpty()" because "map" is null`))
	}
	// Map.copyOf asks isEmpty first (JDK 21 and 25), as Set.copyOf does.
	if src.IsEmpty() {
		return MapOf(nil)
	}
	return MapOfEntries(src.EntrySet().ToArray())
}

func (m *immMap) Class_() *Class {
	if m.one {
		return map1Class
	}
	return mapNClass
}
func (m *immMap) Size() int32   { return int32(len(m.ks)) }
func (m *immMap) IsEmpty() bool { return len(m.ks) == 0 }

func (m *immMap) index(key any) int {
	if key == nil {
		if m.one {
			panic(NewNullPointerException(`Cannot invoke "Object.equals(Object)" because "o" is null`))
		}
		if len(m.ks) == 0 {
			panic(NewNullPointerException(NullString))
		}
		panic(NewNullPointerException(`Cannot invoke "Object.hashCode()" because "pk" is null`))
	}
	for i, k := range m.ks {
		if Equals(key, k) {
			return i
		}
	}
	return -1
}

func (m *immMap) Get(key any) any {
	if i := m.index(key); i >= 0 {
		return m.vs[i]
	}
	return nil
}

func (m *immMap) ContainsKey(key any) bool {
	if key == nil && !m.one {
		panic(NewNullPointerException(NullString))
	}
	return m.index(key) >= 0
}

func (m *immMap) ContainsValue(v any) bool {
	if v == nil {
		if m.one {
			panic(NewNullPointerException(`Cannot invoke "Object.equals(Object)" because "o" is null`))
		}
		panic(NewNullPointerException(NullString))
	}
	for _, x := range m.vs {
		if Equals(v, x) {
			return true
		}
	}
	return false
}

func (m *immMap) GetOrDefault(key, def any) any {
	if v := m.Get(key); v != nil {
		return v
	}
	return def
}

func (m *immMap) Put(any, any) any                     { panic(unsupported()) }
func (m *immMap) Remove(any) any                       { panic(unsupported()) }
func (m *immMap) PutAll(Map)                           { panic(unsupported()) }
func (m *immMap) Clear()                               { panic(unsupported()) }
func (m *immMap) PutIfAbsent(any, any) any             { panic(unsupported()) }
func (m *immMap) ComputeIfAbsent(any, Function) any    { panic(unsupported()) }
func (m *immMap) ComputeIfPresent(any, BiFunction) any { panic(unsupported()) }
func (m *immMap) Compute(any, BiFunction) any          { panic(unsupported()) }
func (m *immMap) Merge(any, any, BiFunction) any       { panic(unsupported()) }
func (m *immMap) Replace(any, any) any                 { panic(unsupported()) }
func (m *immMap) ReplaceIf(any, any, any) bool         { panic(unsupported()) }
func (m *immMap) RemoveEntry(any, any) bool            { panic(unsupported()) }
func (m *immMap) ReplaceAll(BiFunction)                { panic(unsupported()) }
func (m *immMap) ForEach(f BiConsumer)                 { mapForEach(m, f) }
func (m *immMap) Equals(o any) bool                    { return absMapEquals(m, o) }
func (m *immMap) HashCode() int32                      { return mapHashCode(m) }
func (m *immMap) ToString() string                     { return mapToString(m) }
func (m *immMap) KeySet() Set                          { return &absMapKeySet{m} }
func (m *immMap) Values() Collection                   { return &absMapValues{m} }
func (m *immMap) EntrySet() Set {
	es := make([]any, len(m.ks))
	for i := range m.ks {
		es[i] = &immEntry{m.ks[i], m.vs[i]}
	}
	if m.one {
		return &immSet{es: es, twelve: true}
	}
	return &immMapEntrySet{m: m, es: es}
}

// MapEntryKV is Map.entry(k, v): a KeyValueHolder, nulls rejected.
func MapEntryKV(k, v any) MapEntry {
	requireNonNull(k == nil)
	requireNonNull(v == nil)
	return &immEntry{k, v}
}

// immEntry is java.util.KeyValueHolder: the immutable entry of Map.of.
type immEntry struct{ key, value any }

func (e *immEntry) Class_() *Class    { return keyValueHolderClass }
func (e *immEntry) GetKey() any       { return e.key }
func (e *immEntry) GetValue() any     { return e.value }
func (e *immEntry) SetValue(any) any  { panic(NewUnsupportedOperationException("not supported")) }
func (e *immEntry) Equals(o any) bool { return entryEquals(e, o) }
func (e *immEntry) HashCode() int32   { return entryHash(e.key, e.value) }
func (e *immEntry) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.value)) }

// immMapEntrySet is MapN.entrySet(): an AbstractSet whose iterator has
// no remove of its own.
type immMapEntrySet struct {
	m  *immMap
	es []any
}

func (s *immMapEntrySet) Class_() *Class { return immMapEntrySetClass }
func (s *immMapEntrySet) Size() int32    { return int32(len(s.es)) }
func (s *immMapEntrySet) IsEmpty() bool  { return len(s.es) == 0 }
func (s *immMapEntrySet) Iterator() Iterator {
	if s.m.one {
		return &noRemoveIter{set12ItrClass, &sliceIterator{elems: s.es}}
	}
	return &noRemoveIter{jdkClass("java.util.ImmutableCollections$MapN$MapNIterator", KindClass), &sliceIterator{elems: s.es}}
}
func (s *immMapEntrySet) Contains(o any) bool {
	for _, e := range s.es {
		if Equals(e, o) {
			return true
		}
	}
	return false
}
func (s *immMapEntrySet) Add(any) bool                  { panic(unsupported()) }
func (s *immMapEntrySet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *immMapEntrySet) Clear()                        { abstractClear(s) }
func (s *immMapEntrySet) Remove(o any) bool             { return abstractRemove(s, o) }
func (s *immMapEntrySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *immMapEntrySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *immMapEntrySet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *immMapEntrySet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *immMapEntrySet) ToArray() []any                { return abstractToArray(s) }
func (s *immMapEntrySet) Stream() *Stream               { return streamOfIterable(s) }
func (s *immMapEntrySet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *immMapEntrySet) ToString() string              { return collectionToString(s) }
func (s *immMapEntrySet) HashCode() int32               { return setHashCode(s) }
func (s *immMapEntrySet) Equals(o any) bool             { return abstractSetEquals(s, o) }

// noRemoveIter is an iterator whose class does not override remove:
// Iterator.remove's UnsupportedOperationException("remove").
type noRemoveIter struct {
	cls *Class
	it  Iterator
}

func (n *noRemoveIter) Class_() *Class { return n.cls }

func (n *noRemoveIter) HasNext() bool { return n.it.HasNext() }
func (n *noRemoveIter) Next() any     { return n.it.Next() }
func (n *noRemoveIter) Remove()       { panic(NewUnsupportedOperationException("remove")) }

// absMapKeySet is AbstractMap.keySet(): an AbstractSet over the entry
// set.
type absMapKeySet struct{ m Map }

func (s *absMapKeySet) Class_() *Class { return absMapKeySetClass }
func (s *absMapKeySet) Iterator() Iterator {
	// JDK 21's AbstractMap.keySet() is an anonymous AbstractSet (1) whose
	// iterator is its anonymous class (1$1).
	return &mappedIter{cls: jdkClass("java.util.AbstractMap$1$1", KindClass), it: s.m.EntrySet().Iterator(), f: func(x any) any { return x.(MapEntry).GetKey() }}
}
func (s *absMapKeySet) Size() int32                   { return s.m.Size() }
func (s *absMapKeySet) IsEmpty() bool                 { return s.m.IsEmpty() }
func (s *absMapKeySet) Clear()                        { s.m.Clear() }
func (s *absMapKeySet) Contains(o any) bool           { return s.m.ContainsKey(o) }
func (s *absMapKeySet) Add(any) bool                  { panic(unsupported()) }
func (s *absMapKeySet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *absMapKeySet) Remove(o any) bool             { return abstractRemove(s, o) }
func (s *absMapKeySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *absMapKeySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *absMapKeySet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *absMapKeySet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *absMapKeySet) ToArray() []any                { return abstractToArray(s) }
func (s *absMapKeySet) Stream() *Stream               { return streamOfIterable(s) }
func (s *absMapKeySet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *absMapKeySet) ToString() string              { return collectionToString(s) }
func (s *absMapKeySet) HashCode() int32               { return setHashCode(s) }
func (s *absMapKeySet) Equals(o any) bool             { return abstractSetEquals(s, o) }

// ---- Collections.emptySet, singleton --------------------------------

type emptySet struct{} // same:ok Collections.emptySet is a singleton value

// CollectionsEmptySet is Collections.emptySet.
func CollectionsEmptySet() Set { return emptySet{} }

func (emptySet) Class_() *Class     { return emptySetClass }
func (emptySet) Iterator() Iterator { return emptyIterator{} }
func (emptySet) Size() int32        { return 0 }
func (emptySet) IsEmpty() bool      { return true }
func (emptySet) Clear()             {}
func (emptySet) Contains(any) bool  { return false }
func (emptySet) ToArray() []any     { return make([]any, 0, 1) }
func (emptySet) HashCode() int32    { return 0 }
func (emptySet) ToString() string   { return "[]" }
func (emptySet) Add(any) bool       { panic(unsupported()) }
func (emptySet) Remove(any) bool    { return false }
func (emptySet) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	return false
}
func (emptySet) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	return false
}
func (emptySet) ForEach(f Consumer)         { requireNonNull(f == nil) }
func (emptySet) RemoveIf(p Predicate) bool  { requireNonNull(p == nil); return false }
func (e emptySet) AddAll(c Collection) bool { return abstractAddAll(e, c) }
func (emptySet) ContainsAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("isEmpty", "c"))
	}
	return c.IsEmpty()
}
func (e emptySet) Stream() *Stream   { return streamOfIterable(e) }
func (e emptySet) Equals(o any) bool { return abstractSetEquals(e, o) }

type singletonSet struct{ e any }

// CollectionsSingleton is Collections.singleton.
func CollectionsSingleton(e any) Set { return &singletonSet{e} }

func (s *singletonSet) Class_() *Class                { return singletonSetClass }
func (s *singletonSet) Iterator() Iterator            { return &singletonItr{e: s.e, has: true} }
func (s *singletonSet) Size() int32                   { return 1 }
func (s *singletonSet) IsEmpty() bool                 { return false }
func (s *singletonSet) Contains(o any) bool           { return eq(o, s.e) }
func (s *singletonSet) ForEach(f Consumer)            { f(s.e) }
func (s *singletonSet) RemoveIf(Predicate) bool       { panic(unsupported()) }
func (s *singletonSet) HashCode() int32               { return ObjectsHashCode(s.e) }
func (s *singletonSet) Add(any) bool                  { panic(unsupported()) }
func (s *singletonSet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *singletonSet) Clear()                        { abstractClear(s) }
func (s *singletonSet) Remove(o any) bool             { return abstractRemove(s, o) }
func (s *singletonSet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *singletonSet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *singletonSet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *singletonSet) ToArray() []any                { return []any{s.e} }
func (s *singletonSet) Stream() *Stream               { return streamOfIterable(s) }
func (s *singletonSet) ToString() string              { return collectionToString(s) }
func (s *singletonSet) Equals(o any) bool             { return abstractSetEquals(s, o) }

// ---- Collections.emptyMap, singletonMap -----------------------------

type emptyMap struct{} // same:ok Collections.emptyMap is a singleton value

// CollectionsEmptyMap is Collections.emptyMap.
func CollectionsEmptyMap() Map { return emptyMap{} }

func (emptyMap) Class_() *Class                       { return emptyMapClass }
func (emptyMap) Size() int32                          { return 0 }
func (emptyMap) IsEmpty() bool                        { return true }
func (emptyMap) Clear()                               {}
func (emptyMap) ContainsKey(any) bool                 { return false }
func (emptyMap) ContainsValue(any) bool               { return false }
func (emptyMap) Get(any) any                          { return nil }
func (emptyMap) KeySet() Set                          { return emptySet{} }
func (emptyMap) Values() Collection                   { return emptySet{} }
func (emptyMap) EntrySet() Set                        { return emptySet{} }
func (emptyMap) HashCode() int32                      { return 0 }
func (emptyMap) ToString() string                     { return "{}" }
func (emptyMap) GetOrDefault(_, def any) any          { return def }
func (emptyMap) ForEach(f BiConsumer)                 { requireNonNull(f == nil) }
func (emptyMap) ReplaceAll(f BiFunction)              { requireNonNull(f == nil) }
func (emptyMap) PutIfAbsent(any, any) any             { panic(unsupported()) }
func (emptyMap) RemoveEntry(any, any) bool            { panic(unsupported()) }
func (emptyMap) ReplaceIf(any, any, any) bool         { panic(unsupported()) }
func (emptyMap) Replace(any, any) any                 { panic(unsupported()) }
func (emptyMap) ComputeIfAbsent(any, Function) any    { panic(unsupported()) }
func (emptyMap) ComputeIfPresent(any, BiFunction) any { panic(unsupported()) }
func (emptyMap) Compute(any, BiFunction) any          { panic(unsupported()) }
func (emptyMap) Merge(any, any, BiFunction) any       { panic(unsupported()) }
func (emptyMap) Put(any, any) any                     { panic(unsupported()) }
func (emptyMap) Remove(any) any                       { return nil }
func (m emptyMap) PutAll(src Map)                     { absMapPutAll(m, src) }
func (emptyMap) Equals(o any) bool {
	other, ok := o.(Map)
	return ok && other.IsEmpty()
}

type singletonMap struct{ k, v any }

// CollectionsSingletonMap is Collections.singletonMap.
func CollectionsSingletonMap(k, v any) Map { return &singletonMap{k, v} }

func (m *singletonMap) Class_() *Class           { return singletonMapClass }
func (m *singletonMap) Size() int32              { return 1 }
func (m *singletonMap) IsEmpty() bool            { return false }
func (m *singletonMap) ContainsKey(k any) bool   { return eq(k, m.k) }
func (m *singletonMap) ContainsValue(v any) bool { return eq(v, m.v) }
func (m *singletonMap) Get(k any) any {
	if eq(k, m.k) {
		return m.v
	}
	return nil
}
func (m *singletonMap) KeySet() Set        { return &singletonSet{m.k} }
func (m *singletonMap) Values() Collection { return &singletonSet{m.v} }
func (m *singletonMap) EntrySet() Set {
	return &singletonSet{&SimpleImmutableEntry{m.k, m.v}}
}
func (m *singletonMap) GetOrDefault(k, def any) any {
	if eq(k, m.k) {
		return m.v
	}
	return def
}
func (m *singletonMap) ForEach(f BiConsumer)                 { f(m.k, m.v) }
func (m *singletonMap) ReplaceAll(BiFunction)                { panic(unsupported()) }
func (m *singletonMap) PutIfAbsent(any, any) any             { panic(unsupported()) }
func (m *singletonMap) RemoveEntry(any, any) bool            { panic(unsupported()) }
func (m *singletonMap) ReplaceIf(any, any, any) bool         { panic(unsupported()) }
func (m *singletonMap) Replace(any, any) any                 { panic(unsupported()) }
func (m *singletonMap) ComputeIfAbsent(any, Function) any    { panic(unsupported()) }
func (m *singletonMap) ComputeIfPresent(any, BiFunction) any { panic(unsupported()) }
func (m *singletonMap) Compute(any, BiFunction) any          { panic(unsupported()) }
func (m *singletonMap) Merge(any, any, BiFunction) any       { panic(unsupported()) }
func (m *singletonMap) Put(any, any) any                     { panic(unsupported()) }
func (m *singletonMap) HashCode() int32                      { return ObjectsHashCode(m.k) ^ ObjectsHashCode(m.v) }
func (m *singletonMap) ToString() string                     { return mapToString(m) }
func (m *singletonMap) Equals(o any) bool                    { return absMapEquals(m, o) }
func (m *singletonMap) PutAll(src Map)                       { absMapPutAll(m, src) }
func (m *singletonMap) Clear()                               { abstractClear(m.EntrySet()) }

// Remove is AbstractMap.remove: through the entry set's iterator, so the
// key that is there throws (the iterator cannot remove) and any other is
// absent.
func (m *singletonMap) Remove(k any) any {
	it := m.EntrySet().Iterator()
	for it.HasNext() {
		e := it.Next().(MapEntry)
		if eq(k, e.GetKey()) {
			v := e.GetValue()
			IteratorRemove(it)
			return v
		}
	}
	return nil
}
