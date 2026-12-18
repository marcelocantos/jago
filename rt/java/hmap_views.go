// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Iterators and the key, value and entry views of the hashed maps
// (🎯T36, D89). Clean-room, from the Javadoc of Map, Collection, Set and
// Iterator and from the JVM's behaviour (fail-fast iterators; views that
// are the same object each time they are asked for; forEach that walks
// the table to its end and only then notices a change).
//
// Not opened: OpenJDK's source (lib/src.zip and any .java of the JDK, on
// disk or online), GPL forks of it, and the Go files this one replaces
// (hashmap.go, hashmap_tree.go, chm.go).

const (
	viewKeys = iota
	viewValues
	viewEntries
)

// hashIterator walks a hashed map: the table in slot order and each bin
// in chain order, or a linked map's own order (forward, or back).
type hashIterator struct {
	cls      *Class
	m        *hashMapBase
	back     bool
	next     *hashNode
	current  *hashNode
	expected int32
	pick     func(*hashNode) any
	// slot is the next table slot to scan.
	slot int
}

var hashIterClasses = func() (cs [2][3]*Class) {
	for k, name := range [...]string{"Key", "Value", "Entry"} {
		cs[0][k] = jdkClass("java.util.HashMap$"+name+"Iterator", KindClass)
		cs[1][k] = jdkClass("java.util.LinkedHashMap$Linked"+name+"Iterator", KindClass)
	}
	return
}()

func hashIterClass(linked bool, kind int) *Class {
	if linked {
		return hashIterClasses[1][kindIndex(kind)]
	}
	return hashIterClasses[0][kindIndex(kind)]
}

func kindIndex(kind int) int {
	switch kind {
	case viewValues:
		return 1
	case viewEntries:
		return 2
	}
	return 0
}

func pickKey(e *hashNode) any   { return e.key }
func pickValue(e *hashNode) any { return e.value }
func pickEntry(e *hashNode) any { return e }

func pickerOf(kind int) func(*hashNode) any {
	switch kind {
	case viewValues:
		return pickValue
	case viewEntries:
		return pickEntry
	}
	return pickKey
}

func (m *hashMapBase) iterator(pick func(*hashNode) any, kind int) Iterator {
	it := &hashIterator{cls: hashIterClass(m.linked, kind), m: m, expected: m.modCount, pick: pick}
	if m.linked {
		it.next = m.head
	} else {
		it.next = it.scan()
	}
	return it
}

// scan is the first node of the next non-empty slot.
func (it *hashIterator) scan() *hashNode {
	tab := it.m.table
	for it.slot < len(tab) {
		n := tab[it.slot]
		it.slot++
		if n != nil {
			return n
		}
	}
	return nil
}

func (it *hashIterator) Class_() *Class { return it.cls }

func (it *hashIterator) HasNext() bool { return it.next != nil }

func (it *hashIterator) Next() any {
	m := it.m
	if m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	e := it.next
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.current = e
	switch {
	case m.linked && it.back:
		it.next = e.ext.before
	case m.linked:
		it.next = e.ext.after
	case e.next != nil:
		it.next = e.next
	default:
		it.next = it.scan()
	}
	return it.pick(e)
}

func (it *hashIterator) Remove() {
	e := it.current
	if e == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	if it.m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	it.current = nil
	it.m.deleteNodeHash(e.hash, e.key, false, nil, false)
	it.expected = it.m.modCount
}

func (m *hashMapBase) viewOf(kind int) *mapView {
	v := &mapView{m: m.self, kind: kind, base: m}
	pick := pickerOf(kind)
	v.iter = func() Iterator { return m.iterator(pick, kind) }
	return v
}

func (m *hashMapBase) KeySet() Set {
	if m.ks == nil {
		m.ks = m.viewOf(viewKeys)
	}
	return m.ks
}

func (m *hashMapBase) Values() Collection {
	if m.vs == nil {
		m.vs = m.viewOf(viewValues)
	}
	return m.vs
}

func (m *hashMapBase) EntrySet() Set {
	if m.es == nil {
		m.es = m.viewOf(viewEntries)
	}
	return m.es
}

// mapView is the key set, the values or the entry set of a hashed map.
type mapView struct {
	m    Map
	kind int
	iter func() Iterator
	// base is set for the plain views, which walk the table to run
	// forEach; a sequenced view (sequenced.go) has none and goes through
	// its iterator.
	base *hashMapBase
}

func (v *mapView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return keySetClass
	case viewValues:
		return valuesClass
	}
	return entrySetClass
}

func (v *mapView) hashed() *hashMapBase { return v.m.(interface{ base() *hashMapBase }).base() }

func (v *mapView) Iterator() Iterator { return v.iter() }
func (v *mapView) Size() int32        { return v.m.Size() }
func (v *mapView) IsEmpty() bool      { return v.m.IsEmpty() }

func (v *mapView) Contains(o any) bool {
	switch v.kind {
	case viewKeys:
		return v.m.ContainsKey(o)
	case viewValues:
		return v.m.ContainsValue(o)
	}
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	n := v.hashed().findNode(e.GetKey())
	return n != nil && n.Equals(e)
}

func (v *mapView) Add(any) bool             { panic(unsupported()) }
func (v *mapView) AddAll(c Collection) bool { return abstractAddAll(v, c) }

func (v *mapView) Remove(o any) bool {
	switch v.kind {
	case viewKeys:
		return v.hashed().deleteNode(o, false, nil) != nil
	case viewValues:
		return abstractRemove(v, o)
	}
	e, ok := o.(MapEntry)
	return ok && v.hashed().deleteNode(e.GetKey(), true, e.GetValue()) != nil
}

func (v *mapView) RemoveAll(c Collection) bool {
	if v.kind == viewValues {
		return abstractRemoveAll(v, c)
	}
	return abstractSetRemoveAll(v, c)
}

func (v *mapView) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *mapView) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *mapView) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *mapView) Clear()                        { v.m.Clear() }
func (v *mapView) ToArray() []any                { return toArray(v) }
func (v *mapView) Stream() *Stream               { return streamOfIterable(v) }

func (v *mapView) ForEach(f Consumer) {
	if v.base == nil {
		iterableForEach(v, f)
		return
	}
	needFn(f == nil)
	b := v.base
	if b.size == 0 {
		return
	}
	pick := pickerOf(v.kind)
	mc := b.modCount
	if b.linked {
		for e := b.head; e != nil; e = e.ext.after {
			f(pick(e))
		}
	} else {
		for _, e := range b.table {
			for ; e != nil; e = e.next {
				f(pick(e))
			}
		}
	}
	if mc != b.modCount {
		panic(newConcurrentModification())
	}
}

func (v *mapView) Equals(o any) bool {
	if v.kind == viewValues {
		return Same(o, any(v))
	}
	return abstractSetEquals(v, o)
}

func (v *mapView) HashCode() int32 {
	if v.kind == viewValues {
		return IdentityHashCode(v)
	}
	return setHashCode(v)
}

func (v *mapView) ToString() string { return collectionToString(v) }
