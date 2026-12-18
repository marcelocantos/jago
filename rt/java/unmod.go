// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Collections.unmodifiableCollection, unmodifiableSet and unmodifiableMap
// (🎯T36, D89): read-only views that pass reads through and refuse every
// change, their iterators and entry sets included. Clean-room, from the
// Javadoc of java.util.Collections and the JVM's behaviour (a wrapper of
// its own kind is returned as it is; a set's equals and hashCode are the
// wrapped set's, a collection's are the object's own).
//
// Not opened: OpenJDK's source (lib/src.zip and any .java of the JDK, on
// disk or online), GPL forks of it, and the Go files this one replaces
// (hashmap.go, hashmap_tree.go, chm.go).

var (
	unmodCollectionCls = jdkClass("java.util.Collections$UnmodifiableCollection", KindClass)
	unmodEntrySetCls   = jdkClass("java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet", KindClass)
	unmodCollItrClass  = jdkClass("java.util.Collections$UnmodifiableCollection$1", KindClass)
	unmodEntryItrClass = jdkClass("java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet$1", KindClass)
	unmodEntryClass    = jdkClass("java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet$UnmodifiableEntry", KindClass)
)

// unmodifiableCollection is a read-only collection; wrap, when set,
// turns each element handed out into its read-only form (an entry).
type unmodifiableCollection struct {
	Collection
	class *Class
	wrap  func(any) any
}

type readOnlyIterator struct {
	cls  *Class
	it   Iterator
	wrap func(any) any
}

func (it *readOnlyIterator) Class_() *Class { return it.cls }
func (it *readOnlyIterator) HasNext() bool  { return it.it.HasNext() }
func (it *readOnlyIterator) Next() any {
	e := it.it.Next()
	if it.wrap != nil {
		return it.wrap(e)
	}
	return e
}
func (it *readOnlyIterator) Remove() { panic(unsupported()) }

// ForEachRemaining hands what is left to the iterator that is wrapped, which
// walks its own collection as it sees fit.
func (it *readOnlyIterator) ForEachRemaining(f Consumer) {
	if it.wrap == nil {
		IteratorForEachRemaining(it.it, f)
		return
	}
	IteratorForEachRemaining(it.it, func(e any) { f(it.wrap(e)) })
}

// unmodifiableEntry is an entry of an unmodifiable map's entry set.
type unmodifiableEntry struct{ e MapEntry }

func (u *unmodifiableEntry) Class_() *Class    { return unmodEntryClass }
func (u *unmodifiableEntry) GetKey() any       { return u.e.GetKey() }
func (u *unmodifiableEntry) GetValue() any     { return u.e.GetValue() }
func (u *unmodifiableEntry) SetValue(any) any  { panic(unsupported()) }
func (u *unmodifiableEntry) Equals(o any) bool { return Same(o, any(u)) || u.e.Equals(o) }
func (u *unmodifiableEntry) HashCode() int32   { return u.e.HashCode() }
func (u *unmodifiableEntry) ToString() string  { return u.e.ToString() }

func wrapEntry(x any) any {
	if e, ok := x.(MapEntry); ok {
		return &unmodifiableEntry{e}
	}
	return x
}

func (u *unmodifiableCollection) Class_() *Class            { return u.class }
func (u *unmodifiableCollection) Add(any) bool              { panic(unsupported()) }
func (u *unmodifiableCollection) Remove(any) bool           { panic(unsupported()) }
func (u *unmodifiableCollection) AddAll(Collection) bool    { panic(unsupported()) }
func (u *unmodifiableCollection) RemoveAll(Collection) bool { panic(unsupported()) }
func (u *unmodifiableCollection) RetainAll(Collection) bool { panic(unsupported()) }
func (u *unmodifiableCollection) RemoveIf(Predicate) bool   { panic(unsupported()) }
func (u *unmodifiableCollection) Clear()                    { panic(unsupported()) }

func (u *unmodifiableCollection) Iterator() Iterator {
	cls := unmodCollItrClass
	if u.wrap != nil {
		cls = unmodEntryItrClass
	}
	return &readOnlyIterator{cls: cls, it: u.Collection.Iterator(), wrap: u.wrap}
}

func (u *unmodifiableCollection) ToArray() []any {
	a := u.Collection.ToArray()
	if u.wrap != nil {
		out := make([]any, len(a))
		for i, e := range a {
			out[i] = u.wrap(e)
		}
		return out
	}
	return a
}

func (u *unmodifiableCollection) ForEach(f Consumer) {
	needFn(f == nil)
	if u.wrap == nil {
		u.Collection.ForEach(f)
		return
	}
	u.Collection.ForEach(func(e any) { f(u.wrap(e)) })
}

func (u *unmodifiableCollection) Stream() *Stream {
	if u.wrap == nil {
		return u.Collection.Stream()
	}
	return streamOfIterable(u)
}

func (u *unmodifiableCollection) isSet() bool { return u.class != unmodCollectionCls }

func (u *unmodifiableCollection) HashCode() int32 {
	if u.isSet() {
		return u.Collection.HashCode()
	}
	return IdentityHashCode(u)
}

func (u *unmodifiableCollection) Equals(o any) bool {
	if Same(o, any(u)) {
		return true
	}
	return u.isSet() && u.Collection.Equals(o)
}

// CollectionsUnmodifiableSet is Collections.unmodifiableSet.
func CollectionsUnmodifiableSet(s Set) Set {
	if s == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Set.getClass()" because "s" is null`))
	}
	if u, ok := s.(*unmodifiableCollection); ok && u.class == unmodifiableSetCls {
		return s
	}
	return &unmodifiableCollection{Collection: s, class: unmodifiableSetCls}
}

// CollectionsUnmodifiableCollection is Collections.unmodifiableCollection.
func CollectionsUnmodifiableCollection(c Collection) Collection {
	if c == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Collection.getClass()" because "c" is null`))
	}
	if u, ok := c.(*unmodifiableCollection); ok && u.class == unmodCollectionCls {
		return c
	}
	return &unmodifiableCollection{Collection: c, class: unmodCollectionCls}
}

// unmodifiableMap is a read-only map.
type unmodifiableMap struct {
	Map
	ks, es Set
	vs     Collection
}

func (u *unmodifiableMap) Class_() *Class                    { return unmodifiableMapCls }
func (u *unmodifiableMap) ReplaceIf(k, o, v any) bool        { panic(unsupported()) }
func (u *unmodifiableMap) HashCode() int32                   { return u.Map.HashCode() }
func (u *unmodifiableMap) ToString() string                  { return u.Map.ToString() }
func (u *unmodifiableMap) Put(k, v any) any                  { panic(unsupported()) }
func (u *unmodifiableMap) Remove(k any) any                  { panic(unsupported()) }
func (u *unmodifiableMap) PutAll(Map)                        { panic(unsupported()) }
func (u *unmodifiableMap) Clear()                            { panic(unsupported()) }
func (u *unmodifiableMap) PutIfAbsent(k, v any) any          { panic(unsupported()) }
func (u *unmodifiableMap) ComputeIfAbsent(any, Function) any { panic(unsupported()) }
func (u *unmodifiableMap) ComputeIfPresent(any, BiFunction) any {
	panic(unsupported())
}
func (u *unmodifiableMap) Compute(any, BiFunction) any      { panic(unsupported()) }
func (u *unmodifiableMap) Merge(k, v any, f BiFunction) any { panic(unsupported()) }
func (u *unmodifiableMap) Replace(k, v any) any             { panic(unsupported()) }
func (u *unmodifiableMap) RemoveEntry(k, v any) bool        { panic(unsupported()) }
func (u *unmodifiableMap) ReplaceAll(BiFunction)            { panic(unsupported()) }

func (u *unmodifiableMap) KeySet() Set {
	if u.ks == nil {
		u.ks = &unmodifiableCollection{Collection: u.Map.KeySet(), class: unmodifiableSetCls}
	}
	return u.ks
}

func (u *unmodifiableMap) Values() Collection {
	if u.vs == nil {
		u.vs = &unmodifiableCollection{Collection: u.Map.Values(), class: unmodCollectionCls}
	}
	return u.vs
}

func (u *unmodifiableMap) EntrySet() Set {
	if u.es == nil {
		u.es = &unmodifiableCollection{Collection: u.Map.EntrySet(), class: unmodEntrySetCls, wrap: wrapEntry}
	}
	return u.es
}

func (u *unmodifiableMap) Equals(o any) bool { return Same(o, any(u)) || u.Map.Equals(o) }

// CollectionsUnmodifiableMap is Collections.unmodifiableMap.
func CollectionsUnmodifiableMap(m Map) Map {
	if m == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map.getClass()" because "m" is null`))
	}
	if _, ok := m.(*unmodifiableMap); ok {
		return m
	}
	return &unmodifiableMap{Map: m}
}
