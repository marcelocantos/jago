// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math/bits"
)

// java.util.TreeMap, written from the public Javadoc of TreeMap,
// NavigableMap, SortedMap and Map.Entry, from the red-black tree of
// Cormen, Leiserson, Rivest and Stein (Introduction to Algorithms,
// "Red-Black Trees"), and from the behaviour of JDK 21 observed by
// running it: the maps and mapsb differential generators and the shape
// probe in scripts/sortedprobe. No OpenJDK source (src.zip or any file,
// local or online), no GPL fork and none of the earlier file of this name
// (a port of the JDK's, D63) was opened; of that file only the exported
// declarations, the interfaces below and its callers were read. See D-sorted.
//
// Two things the Javadoc leaves to the implementation show to a program,
// and were fitted to the JVM:
//   - an entry from entrySet() is the tree's node itself, and removing a
//     node that has two children moves its successor's key and value
//     into it and unlinks the successor's node instead, so a held entry
//     changes when another key is removed;
//   - a map built from sorted input (new TreeMap(SortedMap), putAll into
//     an empty map, a TreeSet's addAll of a SortedSet with the same
//     comparator) gets a particular shape, which decides what the first
//     removal does to the held entries.
//
// The map is in this file; its key, value and entry views are in
// treemap_views.go, sub-map and descending views in treemap_sub.go, and
// TreeSet in treeset.go.

var (
	treeMapClass       = jdkClass("java.util.TreeMap", KindClass)
	treeSetClass       = jdkClass("java.util.TreeSet", KindClass)
	tmKeySetClass      = jdkClass("java.util.TreeMap$KeySet", KindClass)
	tmValuesClass      = jdkClass("java.util.TreeMap$Values", KindClass)
	tmEntrySetClass    = jdkClass("java.util.TreeMap$EntrySet", KindClass)
	tmEntryClass       = jdkClass("java.util.TreeMap$Entry", KindClass)
	tmAscSubMapClass   = jdkClass("java.util.TreeMap$AscendingSubMap", KindClass)
	tmDescSubMapClass  = jdkClass("java.util.TreeMap$DescendingSubMap", KindClass)
	tmSubEntrySetClass = jdkClass("java.util.TreeMap$NavigableSubMap$EntrySetView", KindClass)
	absMapValuesClass  = jdkClass("java.util.AbstractMap$2", KindClass)

	tmKeyIterClass   = jdkClass("java.util.TreeMap$KeyIterator", KindClass)
	tmValueIterClass = jdkClass("java.util.TreeMap$ValueIterator", KindClass)
	tmEntryIterClass = jdkClass("java.util.TreeMap$EntryIterator", KindClass)
	tmDescKeyIter    = jdkClass("java.util.TreeMap$DescendingKeyIterator", KindClass)
)

// NavigableMap is java.util.NavigableMap (and SortedMap): a TreeMap or a
// view of one.
type NavigableMap interface {
	Map
	Comparator() Comparator
	FirstKey() any
	LastKey() any
	HeadMap(to any) NavigableMap
	TailMap(from any) NavigableMap
	SubMap(from, to any) NavigableMap
	FirstEntry() MapEntry
	LastEntry() MapEntry
	PollFirstEntry() MapEntry
	PollLastEntry() MapEntry
	FloorKey(k any) any
	CeilingKey(k any) any
	LowerKey(k any) any
	HigherKey(k any) any
	FloorEntry(k any) MapEntry
	CeilingEntry(k any) MapEntry
	LowerEntry(k any) MapEntry
	HigherEntry(k any) MapEntry
	DescendingMap() NavigableMap
	NavigableKeySet() NavigableSet
	DescendingKeySet() NavigableSet
	HeadMapInclusive(to any, inclusive bool) NavigableMap
	TailMapInclusive(from any, inclusive bool) NavigableMap
	SubMapInclusive(from any, fromInc bool, to any, toInc bool) NavigableMap
	PutFirst(k, v any) any
	PutLast(k, v any) any
	ReplaceIf(key, old, value any) bool
}

// NavigableSet is java.util.NavigableSet (and SortedSet).
type NavigableSet interface {
	Collection
	Comparator() Comparator
	First() any
	Last() any
	Floor(e any) any
	Ceiling(e any) any
	Lower(e any) any
	Higher(e any) any
	PollFirst() any
	PollLast() any
	HeadSet(to any) NavigableSet
	TailSet(from any) NavigableSet
	SubSet(from, to any) NavigableSet
	HeadSetInclusive(to any, inclusive bool) NavigableSet
	TailSetInclusive(from any, inclusive bool) NavigableSet
	SubSetInclusive(from any, fromInc bool, to any, toInc bool) NavigableSet
	DescendingSet() NavigableSet
	DescendingIterator() Iterator
	GetFirst() any
	GetLast() any
	RemoveFirst() any
	RemoveLast() any
	AddFirst(e any)
	AddLast(e any)
}

// tmEntry is a node of the tree and the Map.Entry a program sees.
type tmEntry struct {
	key, value          any
	left, right, parent *tmEntry
	red                 bool
}

func (e *tmEntry) Class_() *Class { return tmEntryClass }
func (e *tmEntry) GetKey() any    { return e.key }
func (e *tmEntry) GetValue() any  { return e.value }
func (e *tmEntry) SetValue(v any) any {
	old := e.value
	e.value = v
	return old
}
func (e *tmEntry) Equals(o any) bool { return entryEquals(e, o) }
func (e *tmEntry) HashCode() int32   { return entryHash(e.key, e.value) }
func (e *tmEntry) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.value)) }

// TreeMap is java.util.TreeMap.
type TreeMap struct {
	root     *tmEntry
	size     int32
	modCount int32
	cmp      Comparator // nil: the keys' natural order

	// The views are made once, so that a map's keySet() is always the
	// same object.
	keys    *tmKeySet
	vals    *tmValues
	entries *tmEntrySet
	desc    *tmSubMap
}

// NewTreeMap is new TreeMap().
func NewTreeMap() *TreeMap { return &TreeMap{} }

// NewTreeMapWith is new TreeMap(Comparator).
func NewTreeMapWith(c Comparator) *TreeMap { return &TreeMap{cmp: c} }

// NewTreeMapOf is new TreeMap(Map).
func NewTreeMapOf(src Map) *TreeMap {
	m := &TreeMap{}
	m.PutAll(src)
	return m
}

// NewTreeMapOfSorted is new TreeMap(SortedMap): the comparator is the
// source's, and the tree is built from its entries in order.
func NewTreeMapOfSorted(src NavigableMap) *TreeMap {
	m := &TreeMap{cmp: src.Comparator()}
	m.buildFrom(src.Size(), src.EntrySet().Iterator(), false)
	return m
}

func (m *TreeMap) As_TreeMap() *TreeMap { return m }

func (m *TreeMap) Class_() *Class         { return treeMapClass }
func (m *TreeMap) Size() int32            { return m.size }
func (m *TreeMap) IsEmpty() bool          { return m.size == 0 }
func (m *TreeMap) Comparator() Comparator { return m.cmp }

// ---- comparing keys -------------------------------------------------------

// compare orders two keys: by the comparator, or by Comparable.compareTo
// (k1's, which is the receiver the JVM names when it is null).
func (m *TreeMap) compare(k1, k2 any) int32 {
	if m.cmp != nil {
		return m.cmp(k1, k2)
	}
	return naturalCompare(k1, k2, "k1")
}

// prepare is what a search for key does before it looks at the tree:
// with natural ordering a null key is a NullPointerException and a key
// that is not Comparable a ClassCastException, even in an empty map.
func (m *TreeMap) prepare(key any) {
	if m.cmp != nil {
		return
	}
	if key == nil {
		panic(New0((*NullPointerException).Init0))
	}
	if !IsComparable(key) {
		panic(classCast(key, comparableClass))
	}
}

// ---- looking up ------------------------------------------------------------

func (m *TreeMap) getEntry(key any) *tmEntry {
	m.prepare(key)
	for p := m.root; p != nil; {
		c := m.compare(key, p.key)
		switch {
		case c < 0:
			p = p.left
		case c > 0:
			p = p.right
		default:
			return p
		}
	}
	return nil
}

// The four neighbours of key: the first entry at or above it, at or
// below it, strictly above it, strictly below it.

func (m *TreeMap) ceilingEntry0(key any) *tmEntry {
	var best *tmEntry
	for p := m.root; p != nil; {
		c := m.compare(key, p.key)
		switch {
		case c < 0:
			best, p = p, p.left
		case c > 0:
			p = p.right
		default:
			return p
		}
	}
	return best
}

func (m *TreeMap) floorEntry0(key any) *tmEntry {
	var best *tmEntry
	for p := m.root; p != nil; {
		c := m.compare(key, p.key)
		switch {
		case c > 0:
			best, p = p, p.right
		case c < 0:
			p = p.left
		default:
			return p
		}
	}
	return best
}

func (m *TreeMap) higherEntry0(key any) *tmEntry {
	var best *tmEntry
	for p := m.root; p != nil; {
		if m.compare(key, p.key) < 0 {
			best, p = p, p.left
		} else {
			p = p.right
		}
	}
	return best
}

func (m *TreeMap) lowerEntry0(key any) *tmEntry {
	var best *tmEntry
	for p := m.root; p != nil; {
		if m.compare(key, p.key) > 0 {
			best, p = p, p.right
		} else {
			p = p.left
		}
	}
	return best
}

func (m *TreeMap) firstNode() *tmEntry {
	p := m.root
	if p != nil {
		for p.left != nil {
			p = p.left
		}
	}
	return p
}

func (m *TreeMap) lastNode() *tmEntry {
	p := m.root
	if p != nil {
		for p.right != nil {
			p = p.right
		}
	}
	return p
}

// successor is the node after t in key order, predecessor the one before.
func successor(t *tmEntry) *tmEntry {
	if t == nil {
		return nil
	}
	if t.right != nil {
		t = t.right
		for t.left != nil {
			t = t.left
		}
		return t
	}
	for t.parent != nil && t == t.parent.right {
		t = t.parent
	}
	return t.parent
}

func predecessor(t *tmEntry) *tmEntry {
	if t == nil {
		return nil
	}
	if t.left != nil {
		t = t.left
		for t.right != nil {
			t = t.right
		}
		return t
	}
	for t.parent != nil && t == t.parent.left {
		t = t.parent
	}
	return t.parent
}

// keyOf is the key of a node that must exist: NoSuchElementException
// when it does not (firstKey and lastKey of an empty map).
func keyOf(e *tmEntry) any {
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	return e.key
}

func keyOrNull(e *tmEntry) any {
	if e == nil {
		return nil
	}
	return e.key
}

func (m *TreeMap) ContainsKey(k any) bool { return m.getEntry(k) != nil }

func (m *TreeMap) ContainsValue(v any) bool {
	for e := m.firstNode(); e != nil; e = successor(e) {
		if ObjectsEquals(v, e.value) {
			return true
		}
	}
	return false
}

func (m *TreeMap) Get(key any) any {
	if p := m.getEntry(key); p != nil {
		return p.value
	}
	return nil
}

func (m *TreeMap) GetOrDefault(key, def any) any {
	if p := m.getEntry(key); p != nil {
		return p.value
	}
	return def
}

func (m *TreeMap) FirstKey() any { return keyOf(m.firstNode()) }
func (m *TreeMap) LastKey() any  { return keyOf(m.lastNode()) }

func (m *TreeMap) FirstEntry() MapEntry { return exportEntry(m.firstNode()) }
func (m *TreeMap) LastEntry() MapEntry  { return exportEntry(m.lastNode()) }

func (m *TreeMap) LowerEntry(k any) MapEntry   { return exportEntry(m.lowerEntry0(k)) }
func (m *TreeMap) LowerKey(k any) any          { return keyOrNull(m.lowerEntry0(k)) }
func (m *TreeMap) FloorEntry(k any) MapEntry   { return exportEntry(m.floorEntry0(k)) }
func (m *TreeMap) FloorKey(k any) any          { return keyOrNull(m.floorEntry0(k)) }
func (m *TreeMap) CeilingEntry(k any) MapEntry { return exportEntry(m.ceilingEntry0(k)) }
func (m *TreeMap) CeilingKey(k any) any        { return keyOrNull(m.ceilingEntry0(k)) }
func (m *TreeMap) HigherEntry(k any) MapEntry  { return exportEntry(m.higherEntry0(k)) }
func (m *TreeMap) HigherKey(k any) any         { return keyOrNull(m.higherEntry0(k)) }

func (m *TreeMap) PollFirstEntry() MapEntry {
	e := m.firstNode()
	r := exportEntry(e)
	if e != nil {
		m.deleteNode(e)
	}
	return r
}

func (m *TreeMap) PollLastEntry() MapEntry {
	e := m.lastNode()
	r := exportEntry(e)
	if e != nil {
		m.deleteNode(e)
	}
	return r
}

// SequencedMap's putFirst and putLast: a sorted map has its own order.
func (m *TreeMap) PutFirst(k, v any) any { panic(unsupported()) }
func (m *TreeMap) PutLast(k, v any) any  { panic(unsupported()) }

// ---- changing --------------------------------------------------------------

func (m *TreeMap) Put(key, value any) any         { return m.put(key, value, true) }
func (m *TreeMap) PutIfAbsent(key, value any) any { return m.put(key, value, false) }

// put associates value with key. replaceOld false is putIfAbsent: an
// existing non-null value stays.
func (m *TreeMap) put(key, value any, replaceOld bool) any {
	if m.root == nil {
		m.addToEmpty(key, value)
		return nil
	}
	t, parent, left := m.find(key)
	if t == nil {
		m.insertBelow(parent, left, key, value)
		return nil
	}
	old := t.value
	if replaceOld || old == nil {
		t.value = value
	}
	return old
}

// insertBelow adds a new entry as the left or right child of parent.
func (m *TreeMap) insertBelow(parent *tmEntry, left bool, key, value any) {
	e := &tmEntry{key: key, value: value, parent: parent, red: true}
	if left {
		parent.left = e
	} else {
		parent.right = e
	}
	m.rebalanceInsert(e)
	m.size++
	m.modCount++
}

func (m *TreeMap) Remove(key any) any {
	p := m.getEntry(key)
	if p == nil {
		return nil
	}
	old := p.value
	m.deleteNode(p)
	return old
}

func (m *TreeMap) RemoveEntry(key, value any) bool { return mapRemoveIf(m, key, value) }

func (m *TreeMap) Clear() {
	m.modCount++
	m.size = 0
	m.root = nil
}

func (m *TreeMap) Replace(key, value any) any {
	if p := m.getEntry(key); p != nil {
		old := p.value
		p.value = value
		return old
	}
	return nil
}

func (m *TreeMap) ReplaceIf(key, old, value any) bool {
	p := m.getEntry(key)
	if p == nil || !ObjectsEquals(p.value, old) {
		return false
	}
	p.value = value
	return true
}

// PutAll is putAll: a sorted map with the same comparator, put into an
// empty map, is built from in one pass; anything else is put entry by
// entry.
func (m *TreeMap) PutAll(src Map) {
	if m.size == 0 {
		if n := src.Size(); n != 0 {
			if sm, ok := src.(NavigableMap); ok && sameComparator(m.cmp, sm.Comparator()) {
				m.modCount++
				m.buildFrom(n, sm.EntrySet().Iterator(), false)
				return
			}
		}
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.Put(e.GetKey(), e.GetValue())
	}
}

// sameComparator is Objects.equals(a, b) of two comparators: both
// natural, or the same function object.
func sameComparator(a, b Comparator) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return funcID(a) == funcID(b)
}

// ---- compute and merge -----------------------------------------------------
//
// The function may not change the map: if it does, the call ends in a
// ConcurrentModificationException.

func (m *TreeMap) callMapping(f Function, key any) any {
	mc := m.modCount
	v := f(key)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	return v
}

func (m *TreeMap) callRemapping(f BiFunction, key, old any) any {
	mc := m.modCount
	v := f(key, old)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	return v
}

// find searches for key as a lookup that may go on to insert does: the
// node holding it, or else the node under which it belongs and which side.
func (m *TreeMap) find(key any) (t, parent *tmEntry, left bool) {
	m.prepare(key)
	for p := m.root; p != nil; {
		parent = p
		c := m.compare(key, p.key)
		switch {
		case c < 0:
			left = true
			p = p.left
		case c > 0:
			left = false
			p = p.right
		default:
			return p, parent, left
		}
	}
	return nil, parent, left
}

// addToEmpty makes the first entry of an empty map. Its key is compared
// with itself first, which refuses a null or a wrong type.
func (m *TreeMap) addToEmpty(key, value any) {
	m.compare(key, key)
	m.root = &tmEntry{key: key, value: value}
	m.size = 1
	m.modCount++
}

func (m *TreeMap) ComputeIfAbsent(key any, f Function) any {
	requireNonNull(f == nil)
	if m.root == nil {
		v := m.callMapping(f, key)
		if v != nil {
			m.addToEmpty(key, v)
		}
		return v
	}
	t, parent, left := m.find(key)
	if t != nil && t.value != nil {
		return t.value
	}
	v := m.callMapping(f, key)
	switch {
	case v == nil:
	case t != nil:
		t.value = v
	default:
		m.insertBelow(parent, left, key, v)
	}
	return v
}

func (m *TreeMap) ComputeIfPresent(key any, f BiFunction) any {
	requireNonNull(f == nil)
	t := m.getEntry(key)
	if t == nil || t.value == nil {
		return nil
	}
	return m.remap(t, key, f)
}

// remap replaces the value of t with f(key, value), or removes t when
// that is null.
func (m *TreeMap) remap(t *tmEntry, key any, f BiFunction) any {
	v := m.callRemapping(f, key, t.value)
	if v == nil {
		m.deleteNode(t)
		return nil
	}
	t.value = v
	return v
}

func (m *TreeMap) Compute(key any, f BiFunction) any {
	requireNonNull(f == nil)
	if m.root == nil {
		v := m.callRemapping(f, key, nil)
		if v != nil {
			m.addToEmpty(key, v)
		}
		return v
	}
	t, parent, left := m.find(key)
	if t != nil {
		return m.remap(t, key, f)
	}
	v := m.callRemapping(f, key, nil)
	if v != nil {
		m.insertBelow(parent, left, key, v)
	}
	return v
}

func (m *TreeMap) Merge(key, value any, f BiFunction) any {
	requireNonNull(f == nil)
	RequireNonNull(value)
	if m.root == nil {
		m.addToEmpty(key, value)
		return value
	}
	t, parent, left := m.find(key)
	switch {
	case t == nil:
		m.insertBelow(parent, left, key, value)
		return value
	case t.value == nil:
		t.value = value
		return value
	}
	v := m.callRemapping(f, t.value, value)
	if v == nil {
		m.deleteNode(t)
		return nil
	}
	t.value = v
	return v
}

func (m *TreeMap) ForEach(f BiConsumer) {
	requireNonNull(f == nil)
	mc := m.modCount
	for e := m.firstNode(); e != nil; e = successor(e) {
		f(e.key, e.value)
		if mc != m.modCount {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) ReplaceAll(f BiFunction) {
	requireNonNull(f == nil)
	mc := m.modCount
	for e := m.firstNode(); e != nil; e = successor(e) {
		e.value = f(e.key, e.value)
		if mc != m.modCount {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) Equals(o any) bool { return absMapEquals(m, o) }
func (m *TreeMap) HashCode() int32   { return mapHashCode(m) }
func (m *TreeMap) ToString() string  { return mapToString(m) }

// ---- the red-black tree ----------------------------------------------------
//
// Cormen et al.: the root is black, a red node has black children, and
// every path from a node to a leaf below it has the same number of black
// nodes. The nil child counts as black.

func isRed(p *tmEntry) bool { return p != nil && p.red }

// replaceChild puts n where old was, under old's parent.
func (m *TreeMap) replaceChild(old, n *tmEntry) {
	switch {
	case old.parent == nil:
		m.root = n
	case old == old.parent.left:
		old.parent.left = n
	default:
		old.parent.right = n
	}
}

func (m *TreeMap) rotateLeft(x *tmEntry) {
	y := x.right
	x.right = y.left
	if y.left != nil {
		y.left.parent = x
	}
	y.parent = x.parent
	m.replaceChild(x, y)
	y.left = x
	x.parent = y
}

func (m *TreeMap) rotateRight(x *tmEntry) {
	y := x.left
	x.left = y.right
	if y.right != nil {
		y.right.parent = x
	}
	y.parent = x.parent
	m.replaceChild(x, y)
	y.right = x
	x.parent = y
}

// rebalanceInsert restores the invariants after the red node z was added.
func (m *TreeMap) rebalanceInsert(z *tmEntry) {
	for z != m.root && z.parent.red {
		p := z.parent
		g := p.parent
		if p == g.left {
			if u := g.right; isRed(u) {
				p.red, u.red, g.red = false, false, true
				z = g
				continue
			}
			if z == p.right {
				z = p
				m.rotateLeft(z)
				p = z.parent
			}
			p.red, g.red = false, true
			m.rotateRight(g)
		} else {
			if u := g.left; isRed(u) {
				p.red, u.red, g.red = false, false, true
				z = g
				continue
			}
			if z == p.left {
				z = p
				m.rotateRight(z)
				p = z.parent
			}
			p.red, g.red = false, true
			m.rotateLeft(g)
		}
	}
	m.root.red = false
}

// deleteNode removes the entry z. When z has two children, its
// successor's key and value are moved into z's node and the successor's
// node, which has no left child, is the one unlinked.
func (m *TreeMap) deleteNode(z *tmEntry) {
	m.modCount++
	m.size--
	if z.left != nil && z.right != nil {
		s := successor(z)
		z.key, z.value = s.key, s.value
		z = s
	}
	child := z.left
	if child == nil {
		child = z.right
	}
	parent := z.parent
	if child != nil {
		child.parent = parent
	}
	m.replaceChild(z, child)
	z.left, z.right, z.parent = nil, nil, nil
	if !z.red {
		m.rebalanceDelete(child, parent)
	}
}

// rebalanceDelete restores the invariants after a black node was removed
// from below parent, x being the node (possibly nil) that took its place
// and so carries an extra black.
func (m *TreeMap) rebalanceDelete(x, parent *tmEntry) {
	for x != m.root && !isRed(x) {
		if x == parent.left {
			w := parent.right
			if w.red {
				w.red, parent.red = false, true
				m.rotateLeft(parent)
				w = parent.right
			}
			if !isRed(w.left) && !isRed(w.right) {
				w.red = true
				x, parent = parent, parent.parent
				continue
			}
			if !isRed(w.right) {
				w.left.red, w.red = false, true
				m.rotateRight(w)
				w = parent.right
			}
			w.red, parent.red = parent.red, false
			w.right.red = false
			m.rotateLeft(parent)
		} else {
			w := parent.left
			if w.red {
				w.red, parent.red = false, true
				m.rotateRight(parent)
				w = parent.left
			}
			if !isRed(w.left) && !isRed(w.right) {
				w.red = true
				x, parent = parent, parent.parent
				continue
			}
			if !isRed(w.left) {
				w.right.red, w.red = false, true
				m.rotateLeft(w)
				w = parent.left
			}
			w.red, parent.red = parent.red, false
			w.left.red = false
			m.rotateRight(parent)
		}
		x = m.root
	}
	if x != nil {
		x.red = false
	}
}

// ---- building from sorted input ----------------------------------------------

// buildFrom replaces the tree by one of n entries taken in order from it
// (entries, or keys alone when keys is set, each given the value present):
// the middle entry is the root of each part, and the entries of the
// bottom level, when it is not full, are red.
func (m *TreeMap) buildFrom(n int32, it Iterator, keys bool) {
	m.size = n
	m.root = nil
	if n == 0 {
		return
	}
	red := int32(-1)
	if levels := int32(bits.Len32(uint32(n))); n+1 != 1<<levels {
		red = levels - 1
	}
	m.root = buildTree(0, n, red, it, keys)
}

func buildTree(level, n, red int32, it Iterator, keys bool) *tmEntry {
	if n == 0 {
		return nil
	}
	nl := (n - 1) / 2
	left := buildTree(level+1, nl, red, it, keys)
	e := &tmEntry{red: level == red}
	if keys {
		e.key, e.value = it.Next(), present
	} else {
		me := it.Next().(MapEntry)
		e.key, e.value = me.GetKey(), me.GetValue()
	}
	if left != nil {
		e.left = left
		left.parent = e
	}
	if right := buildTree(level+1, n-1-nl, red, it, keys); right != nil {
		e.right = right
		right.parent = e
	}
	return e
}

// ---- iterating -----------------------------------------------------------------

// fenceNone marks an iterator with no entry to stop at.
var fenceNone any = new(struct{ none bool })

// tmIter walks the nodes from first, upward or downward, and stops
// before the entry whose key is fence. It is fail-fast: any structural
// change made behind its back is a ConcurrentModificationException.
type tmIter struct {
	m        *TreeMap
	next     *tmEntry
	last     *tmEntry
	fence    any
	bounded  bool // fence is an entry's key, not fenceNone
	expected int32
	desc     bool
	pick     func(*tmEntry) any
	cls      *Class
}

func pickTmKey(e *tmEntry) any   { return e.key }
func pickTmValue(e *tmEntry) any { return e.value }
func pickTmEntry(e *tmEntry) any { return e }

func (m *TreeMap) iterate(first *tmEntry, fence any, desc bool, pick func(*tmEntry) any, cls *Class) *tmIter {
	return &tmIter{m: m, next: first, fence: fence, bounded: !Same(fence, fenceNone), expected: m.modCount, desc: desc, pick: pick, cls: cls}
}

func (it *tmIter) Class_() *Class { return it.cls }

func (it *tmIter) HasNext() bool {
	return it.next != nil && !(it.bounded && Same(it.next.key, it.fence))
}

func (it *tmIter) Next() any {
	e := it.next
	if e == nil || (it.bounded && Same(e.key, it.fence)) {
		panic(New0((*NoSuchElementException).Init0))
	}
	if it.m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	if it.desc {
		it.next = predecessor(e)
	} else {
		it.next = successor(e)
	}
	it.last = e
	return it.pick(e)
}

func (it *tmIter) Remove() {
	if it.last == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	if it.m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	// Removing a node with two children leaves the successor's entry in
	// it, which is where an upward walk has to go next.
	if !it.desc && it.last.left != nil && it.last.right != nil {
		it.next = it.last
	}
	it.m.deleteNode(it.last)
	it.expected = it.m.modCount
	it.last = nil
}

// mappedIter is an iterator that passes what another yields through f
// (its Class_ is with the internal classes).
type mappedIter struct {
	cls *Class
	it  Iterator
	f   func(any) any
}

func (m *mappedIter) HasNext() bool { return m.it.HasNext() }
func (m *mappedIter) Next() any     { return m.f(m.it.Next()) }
func (m *mappedIter) Remove()       { IteratorRemove(m.it) }
