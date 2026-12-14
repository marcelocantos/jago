// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// AbstractMap and the default methods of Map, written once over the Map
// interface, for the map classes that inherit them (D63).

// absMapEquals is AbstractMap.equals: a ClassCastException or
// NullPointerException from the other map's get or containsKey means
// the maps are not equal.
func absMapEquals(m Map, o any) (eq bool) {
	if Same(o, any(m)) {
		return true
	}
	other, ok := o.(Map)
	if !ok || other.Size() != m.Size() {
		return false
	}
	defer func() {
		if p := recover(); p != nil {
			switch p.(type) {
			case *ClassCastException, *NullPointerException:
				eq = false
			default:
				panic(p)
			}
		}
	}()
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		k, v := e.GetKey(), e.GetValue()
		if v == nil {
			if !(other.Get(k) == nil && other.ContainsKey(k)) {
				return false
			}
		} else if !Equals(v, other.Get(k)) {
			return false
		}
	}
	return true
}

// absMapContainsValue is AbstractMap.containsValue.
func absMapContainsValue(m Map, v any) bool {
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		if eq(v, it.Next().(MapEntry).GetValue()) {
			return true
		}
	}
	return false
}

// absMapPutAll is AbstractMap.putAll.
func absMapPutAll(m Map, src Map) {
	if src == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map.entrySet()" because "m" is null`))
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.Put(e.GetKey(), e.GetValue())
	}
}

// mapGetOrDefault is Map.getOrDefault.
func mapGetOrDefault(m Map, key, def any) any {
	if v := m.Get(key); v != nil || m.ContainsKey(key) {
		return v
	}
	return def
}

// mapForEach is Map.forEach.
func mapForEach(m Map, f BiConsumer) {
	requireNonNull(f == nil)
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		f(e.GetKey(), e.GetValue())
	}
}

// mapReplaceAll is Map.replaceAll.
func mapReplaceAll(m Map, f BiFunction) {
	requireNonNull(f == nil)
	for it := m.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		e.SetValue(f(e.GetKey(), e.GetValue()))
	}
}

// mapReplace is Map.replace(key, value).
func mapReplace(m Map, key, value any) any {
	if v := m.Get(key); v != nil || m.ContainsKey(key) {
		return m.Put(key, value)
	}
	return nil
}

// mapReplaceIf is Map.replace(key, oldValue, newValue).
func mapReplaceIf(m Map, key, old, value any) bool {
	cur := m.Get(key)
	if !ObjectsEquals(cur, old) || cur == nil && !m.ContainsKey(key) {
		return false
	}
	m.Put(key, value)
	return true
}

// mapRemoveIf is Map.remove(key, value).
func mapRemoveIf(m Map, key, value any) bool {
	cur := m.Get(key)
	if !ObjectsEquals(cur, value) || cur == nil && !m.ContainsKey(key) {
		return false
	}
	m.Remove(key)
	return true
}

// SimpleImmutableEntry is AbstractMap.SimpleImmutableEntry: the
// snapshot TreeMap's navigation methods return.
type SimpleImmutableEntry struct{ key, value any }

var simpleImmutableEntryClass = jdkClass("java.util.AbstractMap$SimpleImmutableEntry", KindClass)

func exportEntry(e *tmEntry) MapEntry {
	if e == nil {
		return nil
	}
	return &SimpleImmutableEntry{e.key, e.value}
}

func (e *SimpleImmutableEntry) Class_() *Class    { return simpleImmutableEntryClass }
func (e *SimpleImmutableEntry) GetKey() any       { return e.key }
func (e *SimpleImmutableEntry) GetValue() any     { return e.value }
func (e *SimpleImmutableEntry) SetValue(any) any  { panic(unsupported()) }
func (e *SimpleImmutableEntry) Equals(o any) bool { return entryEquals(e, o) }
func (e *SimpleImmutableEntry) HashCode() int32   { return entryHash(e.key, e.value) }
func (e *SimpleImmutableEntry) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.value)) }

// AbstractCollection and AbstractSet over the Collection interface, for
// the collection classes that do not override them.

func abstractAddAll(c Collection, src Collection) bool {
	if src == nil {
		panic(nullCollection("iterator", "c"))
	}
	modified := false
	for it := src.Iterator(); it.HasNext(); {
		if c.Add(it.Next()) {
			modified = true
		}
	}
	return modified
}

func abstractContainsAll(c Collection, src Collection) bool {
	if src == nil {
		panic(nullCollection("iterator", "c"))
	}
	for it := src.Iterator(); it.HasNext(); {
		if !c.Contains(it.Next()) {
			return false
		}
	}
	return true
}

func abstractRemove(c Collection, o any) bool {
	for it := c.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

func abstractRemoveAll(c Collection, src Collection) bool {
	requireNonNull(src == nil)
	return removeByIterator(c, func(e any) bool { return src.Contains(e) })
}

func abstractRetainAll(c Collection, src Collection) bool {
	requireNonNull(src == nil)
	return removeByIterator(c, func(e any) bool { return !src.Contains(e) })
}

// abstractSetRemoveAll is AbstractSet.removeAll: through the argument's
// elements when this set is the larger, else through this set's.
func abstractSetRemoveAll(c Collection, src Collection) bool {
	requireNonNull(src == nil)
	modified := false
	if c.Size() > src.Size() {
		for it := src.Iterator(); it.HasNext(); {
			if c.Remove(it.Next()) {
				modified = true
			}
		}
		return modified
	}
	return removeByIterator(c, func(e any) bool { return src.Contains(e) })
}

func abstractClear(c Collection) {
	for it := c.Iterator(); it.HasNext(); {
		it.Next()
		IteratorRemove(it)
	}
}

// collectionRemoveIf is Collection.removeIf.
func collectionRemoveIf(c Collection, p Predicate) bool {
	requireNonNull(p == nil)
	return removeByIterator(c, func(e any) bool { return p(e) })
}

// iterableForEach is Iterable.forEach.
func iterableForEach(c Iterable, f Consumer) {
	requireNonNull(f == nil)
	for it := c.Iterator(); it.HasNext(); {
		f(it.Next())
	}
}

// abstractSetEquals is AbstractSet.equals: a ClassCastException or
// NullPointerException from containsAll means not equal.
func abstractSetEquals(s Collection, o any) (r bool) {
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
	defer func() {
		if p := recover(); p != nil {
			switch p.(type) {
			case *ClassCastException, *NullPointerException:
				r = false
			default:
				panic(p)
			}
		}
	}()
	return s.ContainsAll(c)
}

// The Map defaults of putIfAbsent, computeIfAbsent, computeIfPresent,
// compute and merge: over get, put, remove and containsKey.

func mapPutIfAbsent(m Map, key, value any) any {
	v := m.Get(key)
	if v == nil {
		v = m.Put(key, value)
	}
	return v
}

func mapComputeIfAbsent(m Map, key any, f Function) any {
	requireNonNull(f == nil)
	v := m.Get(key)
	if v == nil {
		if nv := f(key); nv != nil {
			m.Put(key, nv)
			return nv
		}
	}
	return v
}

func mapComputeIfPresent(m Map, key any, f BiFunction) any {
	requireNonNull(f == nil)
	if old := m.Get(key); old != nil {
		nv := f(key, old)
		if nv != nil {
			m.Put(key, nv)
			return nv
		}
		m.Remove(key)
	}
	return nil
}

func mapCompute(m Map, key any, f BiFunction) any {
	requireNonNull(f == nil)
	old := m.Get(key)
	nv := f(key, old)
	if nv == nil {
		if old != nil || m.ContainsKey(key) {
			m.Remove(key)
		}
		return nil
	}
	m.Put(key, nv)
	return nv
}

func mapMerge(m Map, key, value any, f BiFunction) any {
	requireNonNull(f == nil)
	requireNonNull(value == nil)
	old := m.Get(key)
	nv := value
	if old != nil {
		nv = f(old, value)
	}
	if nv == nil {
		m.Remove(key)
	} else {
		m.Put(key, nv)
	}
	return nv
}

// abstractContains is AbstractCollection.contains: through the iterator.
func abstractContains(c Collection, o any) bool {
	for it := c.Iterator(); it.HasNext(); {
		if eq(o, it.Next()) {
			return true
		}
	}
	return false
}
