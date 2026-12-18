// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.HashSet and LinkedHashSet (🎯T36, D89): a set is the key set
// of a hashed map whose every value is one marker object. Clean-room,
// from the Javadoc of HashSet, LinkedHashSet, AbstractSet and
// AbstractCollection and from the JVM's behaviour; the capacity a set
// built from a collection gets is fitted to the JVM (a table of the
// collection's size over the load factor, at least 12 / 0.75 slots).
//
// Not opened: OpenJDK's source (lib/src.zip and any .java of the JDK, on
// disk or online), GPL forks of it, and the Go files this one replaces
// (hashmap.go, hashmap_tree.go, chm.go).

type setBase struct {
	m     Map
	hb    *hashMapBase
	class *Class
	self  Set
	fixed bool
}

// HashSet is java.util.HashSet.
type HashSet struct{ setBase }

// LinkedHashSet is java.util.LinkedHashSet.
type LinkedHashSet struct{ setBase }

func (s *HashSet) As_HashSet() *HashSet { return s }

func (s *LinkedHashSet) As_LinkedHashSet() *LinkedHashSet { return s }
func (s *LinkedHashSet) As_HashSet() *HashSet             { return (*HashSet)(s) }

// present is the value every key of a set's map maps to.
var present any = new(struct{})

func hashBaseOf(m Map) *hashMapBase { return m.(interface{ base() *hashMapBase }).base() }

func newHashSet(m Map) *HashSet {
	s := &HashSet{}
	s.m, s.hb, s.class, s.self = m, hashBaseOf(m), hashSetClass, s
	return s
}

// NewHashSet is `new HashSet<>()`.
func NewHashSet() Set { return newHashSet(newHashMap()) }

// NewHashSetCap is `new HashSet<>(n)`.
func NewHashSetCap(n int32) Set { return newHashSet(NewHashMapCap(n)) }

func nullCollectionSize() Throwable {
	return NewNullPointerException(`Cannot invoke "java.util.Collection.size()" because "c" is null`)
}

// NewHashSetOf is `new HashSet<>(c)`.
func NewHashSetOf(c Collection) Set {
	if c == nil {
		panic(nullCollectionSize())
	}
	s := newHashSet(NewHashMapCap(capacityForCount(max(c.Size(), 12))))
	abstractAddAll(s, c)
	return s
}

// capacityForCount is the capacity of a table that holds n
// entries without growing.
func capacityForCount(n int32) int32 { return ceilDiv(float64(n), hashLoadFactor) }

func newLinkedHashSet(m Map) *LinkedHashSet {
	s := &LinkedHashSet{}
	s.m, s.hb, s.class, s.self = m, hashBaseOf(m), linkedHashSetClass, s
	return s
}

// NewLinkedHashSet is `new LinkedHashSet<>()`.
func NewLinkedHashSet() Set { return newLinkedHashSet(newLinkedHashMap()) }

// NewLinkedHashSetCap is `new LinkedHashSet<>(n)`.
func NewLinkedHashSetCap(n int32) Set { return newLinkedHashSet(NewLinkedHashMapCap(n)) }

// NewLinkedHashSetOf is `new LinkedHashSet<>(c)`.
func NewLinkedHashSetOf(c Collection) Set {
	if c == nil {
		panic(nullCollectionSize())
	}
	s := newLinkedHashSet(NewLinkedHashMapCap(max(2*c.Size(), 11)))
	abstractAddAll(s, c)
	return s
}

func (s *setBase) Class_() *Class      { return s.class }
func (s *setBase) Size() int32         { return s.hb.size }
func (s *setBase) IsEmpty() bool       { return s.hb.size == 0 }
func (s *setBase) Contains(o any) bool { return s.hb.findNode(o) != nil }

func (s *setBase) writable() {
	if s.fixed {
		panic(unsupported())
	}
}

func (s *setBase) Add(e any) bool {
	s.writable()
	return s.hb.storeEntry(e, present, false) == nil
}

func (s *setBase) Remove(o any) bool {
	s.writable()
	return s.hb.deleteNode(o, false, nil) != nil
}

func (s *setBase) Clear() {
	s.writable()
	s.hb.Clear()
}

func (s *setBase) Iterator() Iterator {
	return s.hb.iterator(pickKey, viewKeys)
}

func (s *setBase) AddAll(c Collection) bool {
	s.writable()
	return abstractAddAll(s.self, c)
}

func (s *setBase) ContainsAll(c Collection) bool { return abstractContainsAll(s.self, c) }

func (s *setBase) RemoveAll(c Collection) bool {
	s.writable()
	return abstractSetRemoveAll(s.self, c)
}

func (s *setBase) RetainAll(c Collection) bool {
	s.writable()
	return abstractRetainAll(s.self, c)
}

func (s *setBase) RemoveIf(p Predicate) bool {
	s.writable()
	return collectionRemoveIf(s.self, p)
}

func (s *setBase) ToArray() []any     { return toArray(s.self) }
func (s *setBase) Stream() *Stream    { return streamOfIterable(s.self) }
func (s *setBase) ForEach(f Consumer) { forEach(s.self, f) }
func (s *setBase) Equals(o any) bool  { return abstractSetEquals(s.self, o) }
func (s *setBase) HashCode() int32    { return setHashCode(s.self) }
func (s *setBase) ToString() string   { return collectionToString(s.self) }
