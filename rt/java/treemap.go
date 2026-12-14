// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.TreeMap (JDK 21), ported for what a program observes (D63):
// the red-black tree with the JDK's rebalancing and buildFromSorted, so
// that the shape is the JDK's; deleteEntry copies a successor's key and
// value into the node being deleted, so an entry object obtained before
// can show another key afterwards, as on the JVM; comparisons are made
// with the new or sought key as the receiver; the navigation methods
// return snapshots; the sub-map views (NavigableSubMap, ascending and
// descending) with their fences; the key set, values and entry set; the
// fail-fast iterators; TreeSet over any of them.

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

// tmEntry is TreeMap.Entry.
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
func (e *tmEntry) Equals(o any) bool {
	x, ok := o.(MapEntry)
	return ok && eq(e.key, x.GetKey()) && eq(e.value, x.GetValue())
}
func (e *tmEntry) HashCode() int32  { return entryHash(e.key, e.value) }
func (e *tmEntry) ToString() string { return canonical(Str(e.key) + "=" + Str(e.value)) }

// TreeMap is java.util.TreeMap.
type TreeMap struct {
	cmp      Comparator
	root     *tmEntry
	size     int32
	modCount int32
	keySet   *tmKeySet
	descMap  *tmSubMap
}

// NewTreeMap is `new TreeMap<>()`.
func NewTreeMap() *TreeMap { return &TreeMap{} }

// NewTreeMapWith is `new TreeMap<>(Comparator)`.
func NewTreeMapWith(c Comparator) *TreeMap { return &TreeMap{cmp: c} }

// NewTreeMapOf is `new TreeMap<>(Map)`.
func NewTreeMapOf(src Map) *TreeMap {
	m := &TreeMap{}
	m.PutAll(src)
	return m
}

// NewTreeMapOfSorted is `new TreeMap<>(SortedMap)`: the same comparator,
// built from the sorted entries without comparing.
func NewTreeMapOfSorted(src NavigableMap) *TreeMap {
	if src == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.SortedMap.comparator()" because "m" is null`))
	}
	m := &TreeMap{cmp: src.Comparator()}
	m.buildFromSorted(src.Size(), src.EntrySet().Iterator(), false)
	return m
}

// As_TreeMap is the instanceof TreeMap test.
func (m *TreeMap) As_TreeMap() *TreeMap { return m }

func (m *TreeMap) Class_() *Class         { return treeMapClass }
func (m *TreeMap) Size() int32            { return m.size }
func (m *TreeMap) IsEmpty() bool          { return m.size == 0 }
func (m *TreeMap) Comparator() Comparator { return m.cmp }
func (m *TreeMap) ContainsKey(k any) bool { return m.getEntry(k) != nil }
func (m *TreeMap) ContainsValue(v any) bool {
	for e := m.firstEntry(); e != nil; e = successor(e) {
		if eq(v, e.value) {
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

// compare is TreeMap.compare: k1 is the receiver.
func (m *TreeMap) compare(k1, k2 any) int32 {
	if m.cmp == nil {
		return naturalCompare(k1, k2, "k1")
	}
	return m.cmp(k1, k2)
}

// cmpKey is the comparison of a lookup: the key sought is the receiver,
// and natural ordering first requires it to be non-null (the
// NullPointerException of Objects.requireNonNull, without a message).
func (m *TreeMap) cmpKey(key any) func(k2 any) int32 {
	if m.cmp != nil {
		c := m.cmp
		return func(k2 any) int32 { return c(key, k2) }
	}
	requireNonNull(key == nil)
	// (Comparable) key, before any comparison: an empty map too.
	if !IsComparable(key) {
		panic(classCast(key, comparableClass))
	}
	return func(k2 any) int32 { return naturalCompare(key, k2, "k") }
}

func (m *TreeMap) getEntry(key any) *tmEntry {
	c := m.cmpKey(key)
	for p := m.root; p != nil; {
		switch r := c(p.key); {
		case r < 0:
			p = p.left
		case r > 0:
			p = p.right
		default:
			return p
		}
	}
	return nil
}

func (m *TreeMap) getCeilingEntry(key any) *tmEntry {
	p := m.root
	for p != nil {
		cmp := m.compare(key, p.key)
		if cmp < 0 {
			if p.left != nil {
				p = p.left
			} else {
				return p
			}
		} else if cmp > 0 {
			if p.right != nil {
				p = p.right
			} else {
				parent, ch := p.parent, p
				for parent != nil && ch == parent.right {
					ch, parent = parent, parent.parent
				}
				return parent
			}
		} else {
			return p
		}
	}
	return nil
}

func (m *TreeMap) getFloorEntry(key any) *tmEntry {
	p := m.root
	for p != nil {
		cmp := m.compare(key, p.key)
		if cmp > 0 {
			if p.right != nil {
				p = p.right
			} else {
				return p
			}
		} else if cmp < 0 {
			if p.left != nil {
				p = p.left
			} else {
				parent, ch := p.parent, p
				for parent != nil && ch == parent.left {
					ch, parent = parent, parent.parent
				}
				return parent
			}
		} else {
			return p
		}
	}
	return nil
}

func (m *TreeMap) getHigherEntry(key any) *tmEntry {
	p := m.root
	for p != nil {
		cmp := m.compare(key, p.key)
		if cmp < 0 {
			if p.left != nil {
				p = p.left
			} else {
				return p
			}
		} else {
			if p.right != nil {
				p = p.right
			} else {
				parent, ch := p.parent, p
				for parent != nil && ch == parent.right {
					ch, parent = parent, parent.parent
				}
				return parent
			}
		}
	}
	return nil
}

func (m *TreeMap) getLowerEntry(key any) *tmEntry {
	p := m.root
	for p != nil {
		cmp := m.compare(key, p.key)
		if cmp > 0 {
			if p.right != nil {
				p = p.right
			} else {
				return p
			}
		} else {
			if p.left != nil {
				p = p.left
			} else {
				parent, ch := p.parent, p
				for parent != nil && ch == parent.left {
					ch, parent = parent, parent.parent
				}
				return parent
			}
		}
	}
	return nil
}

func (m *TreeMap) firstEntry() *tmEntry {
	p := m.root
	if p != nil {
		for p.left != nil {
			p = p.left
		}
	}
	return p
}

func (m *TreeMap) lastEntry() *tmEntry {
	p := m.root
	if p != nil {
		for p.right != nil {
			p = p.right
		}
	}
	return p
}

func successor(t *tmEntry) *tmEntry {
	switch {
	case t == nil:
		return nil
	case t.right != nil:
		p := t.right
		for p.left != nil {
			p = p.left
		}
		return p
	}
	p, ch := t.parent, t
	for p != nil && ch == p.right {
		ch, p = p, p.parent
	}
	return p
}

func predecessor(t *tmEntry) *tmEntry {
	switch {
	case t == nil:
		return nil
	case t.left != nil:
		p := t.left
		for p.right != nil {
			p = p.right
		}
		return p
	}
	p, ch := t.parent, t
	for p != nil && ch == p.left {
		ch, p = p, p.parent
	}
	return p
}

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

func (m *TreeMap) FirstKey() any { return keyOf(m.firstEntry()) }
func (m *TreeMap) LastKey() any  { return keyOf(m.lastEntry()) }

// search finds the node for key, or the parent a new node would hang
// from and on which side.
func (m *TreeMap) search(key any) (t, parent *tmEntry, cmp int32) {
	c := m.cmpKey(key)
	t = m.root
	for t != nil {
		parent = t
		cmp = c(t.key)
		switch {
		case cmp < 0:
			t = t.left
		case cmp > 0:
			t = t.right
		default:
			return t, parent, 0
		}
	}
	return nil, parent, cmp
}

func (m *TreeMap) Put(key, value any) any         { return m.put(key, value, true) }
func (m *TreeMap) PutIfAbsent(key, value any) any { return m.put(key, value, false) }

func (m *TreeMap) put(key, value any, replaceOld bool) any {
	if m.root == nil {
		m.addEntryToEmptyMap(key, value)
		return nil
	}
	t, parent, cmp := m.search(key)
	if t != nil {
		old := t.value
		if replaceOld || old == nil {
			t.value = value
		}
		return old
	}
	m.addEntry(key, value, parent, cmp < 0)
	return nil
}

func (m *TreeMap) addEntryToEmptyMap(key, value any) {
	m.compare(key, key) // type (and possibly null) check
	m.root = &tmEntry{key: key, value: value}
	m.size = 1
	m.modCount++
}

func (m *TreeMap) addEntry(key, value any, parent *tmEntry, left bool) {
	e := &tmEntry{key: key, value: value, parent: parent}
	if left {
		parent.left = e
	} else {
		parent.right = e
	}
	m.fixAfterInsertion(e)
	m.size++
	m.modCount++
}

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

func (m *TreeMap) ComputeIfAbsent(key any, f Function) any {
	requireNonNull(f == nil)
	if m.root == nil {
		v := m.callMapping(f, key)
		if v != nil {
			m.addEntryToEmptyMap(key, v)
			return v
		}
		return nil
	}
	t, parent, cmp := m.search(key)
	if t != nil {
		if t.value == nil {
			t.value = m.callMapping(f, key)
		}
		return t.value
	}
	v := m.callMapping(f, key)
	if v != nil {
		m.addEntry(key, v, parent, cmp < 0)
		return v
	}
	return nil
}

func (m *TreeMap) ComputeIfPresent(key any, f BiFunction) any {
	requireNonNull(f == nil)
	if e := m.getEntry(key); e != nil && e.value != nil {
		return m.remapValue(e, key, f)
	}
	return nil
}

func (m *TreeMap) remapValue(t *tmEntry, key any, f BiFunction) any {
	v := m.callRemapping(f, key, t.value)
	if v == nil {
		m.deleteEntry(t)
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
			m.addEntryToEmptyMap(key, v)
			return v
		}
		return nil
	}
	t, parent, cmp := m.search(key)
	if t != nil {
		return m.remapValue(t, key, f)
	}
	v := m.callRemapping(f, key, nil)
	if v != nil {
		m.addEntry(key, v, parent, cmp < 0)
		return v
	}
	return nil
}

func (m *TreeMap) Merge(key, value any, f BiFunction) any {
	requireNonNull(f == nil)
	requireNonNull(value == nil)
	if m.root == nil {
		m.addEntryToEmptyMap(key, value)
		return value
	}
	t, parent, cmp := m.search(key)
	if t != nil {
		var nv any
		if t.value == nil {
			nv = value
		} else {
			mc := m.modCount
			nv = f(t.value, value)
			if mc != m.modCount {
				panic(newConcurrentModification())
			}
		}
		if nv == nil {
			m.deleteEntry(t)
			return nil
		}
		t.value = nv
		return nv
	}
	m.addEntry(key, value, parent, cmp < 0)
	return value
}

func (m *TreeMap) Remove(key any) any {
	p := m.getEntry(key)
	if p == nil {
		return nil
	}
	old := p.value
	m.deleteEntry(p)
	return old
}

func (m *TreeMap) RemoveEntry(key, value any) bool { return mapRemoveIf(m, key, value) }

func (m *TreeMap) Clear() {
	m.modCount++
	m.size = 0
	m.root = nil
}

// PutAll is TreeMap.putAll: into an empty map from a sorted map with an
// equal comparator, built without comparing; otherwise one put each.
func (m *TreeMap) PutAll(src Map) {
	if src == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map.size()" because "map" is null`))
	}
	n := src.Size()
	if m.size == 0 && n != 0 {
		if sm, ok := src.(NavigableMap); ok && IsSortedMap(src) && sameComparator(m.cmp, sm.Comparator()) {
			m.modCount++
			m.buildFromSorted(n, sm.EntrySet().Iterator(), false)
			return
		}
	}
	absMapPutAll(m, src)
}

// sameComparator is Objects.equals of two comparators: identity.
func sameComparator(a, b Comparator) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return funcID(a) == funcID(b)
}

func (m *TreeMap) GetOrDefault(key, def any) any { return mapGetOrDefault(m, key, def) }

func (m *TreeMap) Replace(key, value any) any {
	if p := m.getEntry(key); p != nil {
		old := p.value
		p.value = value
		return old
	}
	return nil
}

// ReplaceIf is TreeMap.replace(key, oldValue, newValue).
func (m *TreeMap) ReplaceIf(key, old, value any) bool {
	if p := m.getEntry(key); p != nil && ObjectsEquals(old, p.value) {
		p.value = value
		return true
	}
	return false
}

func (m *TreeMap) ForEach(f BiConsumer) {
	requireNonNull(f == nil)
	expected := m.modCount
	for e := m.firstEntry(); e != nil; e = successor(e) {
		f(e.key, e.value)
		if expected != m.modCount {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) ReplaceAll(f BiFunction) {
	requireNonNull(f == nil)
	expected := m.modCount
	for e := m.firstEntry(); e != nil; e = successor(e) {
		e.value = f(e.key, e.value)
		if expected != m.modCount {
			panic(newConcurrentModification())
		}
	}
}

func (m *TreeMap) Equals(o any) bool { return absMapEquals(m, o) }
func (m *TreeMap) HashCode() int32   { return mapHashCode(m) }
func (m *TreeMap) ToString() string  { return mapToString(m) }

func (m *TreeMap) FirstEntry() MapEntry { return exportEntry(m.firstEntry()) }
func (m *TreeMap) LastEntry() MapEntry  { return exportEntry(m.lastEntry()) }

func (m *TreeMap) PollFirstEntry() MapEntry {
	p := m.firstEntry()
	r := exportEntry(p)
	if p != nil {
		m.deleteEntry(p)
	}
	return r
}

func (m *TreeMap) PollLastEntry() MapEntry {
	p := m.lastEntry()
	r := exportEntry(p)
	if p != nil {
		m.deleteEntry(p)
	}
	return r
}

func (m *TreeMap) LowerEntry(k any) MapEntry   { return exportEntry(m.getLowerEntry(k)) }
func (m *TreeMap) LowerKey(k any) any          { return keyOrNull(m.getLowerEntry(k)) }
func (m *TreeMap) FloorEntry(k any) MapEntry   { return exportEntry(m.getFloorEntry(k)) }
func (m *TreeMap) FloorKey(k any) any          { return keyOrNull(m.getFloorEntry(k)) }
func (m *TreeMap) CeilingEntry(k any) MapEntry { return exportEntry(m.getCeilingEntry(k)) }
func (m *TreeMap) CeilingKey(k any) any        { return keyOrNull(m.getCeilingEntry(k)) }
func (m *TreeMap) HigherEntry(k any) MapEntry  { return exportEntry(m.getHigherEntry(k)) }
func (m *TreeMap) HigherKey(k any) any         { return keyOrNull(m.getHigherEntry(k)) }

// PutFirst and PutLast are TreeMap's: a sorted map has no position.
func (m *TreeMap) PutFirst(k, v any) any { panic(unsupported()) }
func (m *TreeMap) PutLast(k, v any) any  { panic(unsupported()) }

func (m *TreeMap) KeySet() Set { return m.NavigableKeySet() }

func (m *TreeMap) NavigableKeySet() NavigableSet {
	if m.keySet == nil {
		m.keySet = &tmKeySet{m: m}
	}
	return m.keySet
}

func (m *TreeMap) DescendingKeySet() NavigableSet { return m.DescendingMap().NavigableKeySet() }

func (m *TreeMap) Values() Collection { return &tmValues{m: m} }
func (m *TreeMap) EntrySet() Set      { return &tmEntrySet{m: m} }

func (m *TreeMap) DescendingMap() NavigableMap {
	if m.descMap == nil {
		m.descMap = newSubMap(m, true, true, nil, true, true, nil, true)
	}
	return m.descMap
}

func (m *TreeMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) NavigableMap {
	return newSubMap(m, false, false, from, fromInc, false, to, toInc)
}

func (m *TreeMap) HeadMapInclusive(to any, inclusive bool) NavigableMap {
	return newSubMap(m, false, true, nil, true, false, to, inclusive)
}

func (m *TreeMap) TailMapInclusive(from any, inclusive bool) NavigableMap {
	return newSubMap(m, false, false, from, inclusive, true, nil, true)
}

func (m *TreeMap) SubMap(from, to any) NavigableMap { return m.SubMapInclusive(from, true, to, false) }
func (m *TreeMap) HeadMap(to any) NavigableMap      { return m.HeadMapInclusive(to, false) }
func (m *TreeMap) TailMap(from any) NavigableMap    { return m.TailMapInclusive(from, true) }

// buildFromSorted is TreeMap.buildFromSorted: a balanced tree from n
// sorted entries (or keys, for a TreeSet, when keys is set), the nodes
// of the deepest full level red.
func (m *TreeMap) buildFromSorted(n int32, it Iterator, keys bool) {
	m.size = n
	m.root = buildSorted(0, 0, n-1, computeRedLevel(n), it, keys)
}

func computeRedLevel(n int32) int32 { return 31 - IntNumberOfLeadingZeros(n+1) }

func buildSorted(level, lo, hi, redLevel int32, it Iterator, keys bool) *tmEntry {
	if hi < lo {
		return nil
	}
	mid := int32(uint32(lo+hi) >> 1)
	var left *tmEntry
	if lo < mid {
		left = buildSorted(level+1, lo, mid-1, redLevel, it, keys)
	}
	var key, value any
	if keys {
		key, value = it.Next(), present
	} else {
		e := it.Next().(MapEntry)
		key, value = e.GetKey(), e.GetValue()
	}
	middle := &tmEntry{key: key, value: value}
	if level == redLevel {
		middle.red = true
	}
	if left != nil {
		middle.left = left
		left.parent = middle
	}
	if mid < hi {
		right := buildSorted(level+1, mid+1, hi, redLevel, it, keys)
		middle.right = right
		right.parent = middle
	}
	return middle
}

// deleteEntry is TreeMap.deleteEntry.
func (m *TreeMap) deleteEntry(p *tmEntry) {
	m.modCount++
	m.size--
	if p.left != nil && p.right != nil {
		s := successor(p)
		p.key = s.key
		p.value = s.value
		p = s
	}
	replacement := p.left
	if replacement == nil {
		replacement = p.right
	}
	switch {
	case replacement != nil:
		replacement.parent = p.parent
		switch {
		case p.parent == nil:
			m.root = replacement
		case p == p.parent.left:
			p.parent.left = replacement
		default:
			p.parent.right = replacement
		}
		p.left, p.right, p.parent = nil, nil, nil
		if !p.red {
			m.fixAfterDeletion(replacement)
		}
	case p.parent == nil:
		m.root = nil
	default:
		if !p.red {
			m.fixAfterDeletion(p)
		}
		if p.parent != nil {
			if p == p.parent.left {
				p.parent.left = nil
			} else if p == p.parent.right {
				p.parent.right = nil
			}
			p.parent = nil
		}
	}
}

func colorRed(p *tmEntry) bool { return p != nil && p.red }
func parentOf(p *tmEntry) *tmEntry {
	if p == nil {
		return nil
	}
	return p.parent
}
func setRed(p *tmEntry, red bool) {
	if p != nil {
		p.red = red
	}
}
func leftOf(p *tmEntry) *tmEntry {
	if p == nil {
		return nil
	}
	return p.left
}
func rightOf(p *tmEntry) *tmEntry {
	if p == nil {
		return nil
	}
	return p.right
}

func (m *TreeMap) rotateLeft(p *tmEntry) {
	if p == nil {
		return
	}
	r := p.right
	p.right = r.left
	if r.left != nil {
		r.left.parent = p
	}
	r.parent = p.parent
	switch {
	case p.parent == nil:
		m.root = r
	case p.parent.left == p:
		p.parent.left = r
	default:
		p.parent.right = r
	}
	r.left = p
	p.parent = r
}

func (m *TreeMap) rotateRight(p *tmEntry) {
	if p == nil {
		return
	}
	l := p.left
	p.left = l.right
	if l.right != nil {
		l.right.parent = p
	}
	l.parent = p.parent
	switch {
	case p.parent == nil:
		m.root = l
	case p.parent.right == p:
		p.parent.right = l
	default:
		p.parent.left = l
	}
	l.right = p
	p.parent = l
}

func (m *TreeMap) fixAfterInsertion(x *tmEntry) {
	x.red = true
	for x != nil && x != m.root && x.parent.red {
		if parentOf(x) == leftOf(parentOf(parentOf(x))) {
			y := rightOf(parentOf(parentOf(x)))
			if colorRed(y) {
				setRed(parentOf(x), false)
				setRed(y, false)
				setRed(parentOf(parentOf(x)), true)
				x = parentOf(parentOf(x))
			} else {
				if x == rightOf(parentOf(x)) {
					x = parentOf(x)
					m.rotateLeft(x)
				}
				setRed(parentOf(x), false)
				setRed(parentOf(parentOf(x)), true)
				m.rotateRight(parentOf(parentOf(x)))
			}
		} else {
			y := leftOf(parentOf(parentOf(x)))
			if colorRed(y) {
				setRed(parentOf(x), false)
				setRed(y, false)
				setRed(parentOf(parentOf(x)), true)
				x = parentOf(parentOf(x))
			} else {
				if x == leftOf(parentOf(x)) {
					x = parentOf(x)
					m.rotateRight(x)
				}
				setRed(parentOf(x), false)
				setRed(parentOf(parentOf(x)), true)
				m.rotateLeft(parentOf(parentOf(x)))
			}
		}
	}
	m.root.red = false
}

func (m *TreeMap) fixAfterDeletion(x *tmEntry) {
	for x != m.root && !colorRed(x) {
		if x == leftOf(parentOf(x)) {
			sib := rightOf(parentOf(x))
			if colorRed(sib) {
				setRed(sib, false)
				setRed(parentOf(x), true)
				m.rotateLeft(parentOf(x))
				sib = rightOf(parentOf(x))
			}
			if !colorRed(leftOf(sib)) && !colorRed(rightOf(sib)) {
				setRed(sib, true)
				x = parentOf(x)
			} else {
				if !colorRed(rightOf(sib)) {
					setRed(leftOf(sib), false)
					setRed(sib, true)
					m.rotateRight(sib)
					sib = rightOf(parentOf(x))
				}
				setRed(sib, colorRed(parentOf(x)))
				setRed(parentOf(x), false)
				setRed(rightOf(sib), false)
				m.rotateLeft(parentOf(x))
				x = m.root
			}
		} else {
			sib := leftOf(parentOf(x))
			if colorRed(sib) {
				setRed(sib, false)
				setRed(parentOf(x), true)
				m.rotateRight(parentOf(x))
				sib = leftOf(parentOf(x))
			}
			if !colorRed(rightOf(sib)) && !colorRed(leftOf(sib)) {
				setRed(sib, true)
				x = parentOf(x)
			} else {
				if !colorRed(leftOf(sib)) {
					setRed(rightOf(sib), false)
					setRed(sib, true)
					m.rotateLeft(sib)
					sib = leftOf(parentOf(x))
				}
				setRed(sib, colorRed(parentOf(x)))
				setRed(parentOf(x), false)
				setRed(leftOf(sib), false)
				m.rotateRight(parentOf(x))
				x = m.root
			}
		}
	}
	setRed(x, false)
}

// tmIter is TreeMap.PrivateEntryIterator and NavigableSubMap's
// SubMapIterator: fence is the entry iteration stops at (nil: the end);
// pick turns an entry into what next returns.
type tmIter struct {
	cls        *Class
	m          *TreeMap
	next, last *tmEntry
	fence      *tmEntry
	fenceKey   any
	hasFence   bool
	expected   int32
	desc       bool // walks by predecessor
	sub        bool // a sub-map iterator: removal rules differ
	pick       func(*tmEntry) any
}

func pickTmKey(e *tmEntry) any   { return e.key }
func pickTmValue(e *tmEntry) any { return e.value }
func pickTmEntry(e *tmEntry) any { return e }

func (it *tmIter) HasNext() bool {
	if it.hasFence {
		return it.next != nil && !Same(it.next.key, it.fenceKey)
	}
	return it.next != nil
}

func (it *tmIter) Next() any {
	e := it.next
	if e == nil || it.hasFence && Same(e.key, it.fenceKey) {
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
	// A deleted entry with two children takes its successor's key and
	// value, so an ascending iterator goes on from it.
	if !it.desc && it.last.left != nil && it.last.right != nil {
		it.next = it.last
	}
	it.m.deleteEntry(it.last)
	it.expected = it.m.modCount
	it.last = nil
}

func (m *TreeMap) iterFrom(first *tmEntry, desc bool, pick func(*tmEntry) any, cls string) *tmIter {
	return &tmIter{cls: jdkClass("java.util.TreeMap$"+cls, KindClass), m: m, next: first, expected: m.modCount, desc: desc, pick: pick}
}

func (it *tmIter) Class_() *Class { return it.cls }

// ---- TreeMap.KeySet, Values, EntrySet ---------------------------------

// tmKeySet is TreeMap.KeySet: the navigable key set of a TreeMap or of a
// sub-map.
type tmKeySet struct{ m NavigableMap }

func (s *tmKeySet) Class_() *Class { return tmKeySetClass }
func (s *tmKeySet) Iterator() Iterator {
	switch v := s.m.(type) {
	case *TreeMap:
		return v.iterFrom(v.firstEntry(), false, pickTmKey, "KeyIterator")
	case *tmSubMap:
		return v.keyIterator()
	}
	panic(unsupported())
}
func (s *tmKeySet) DescendingIterator() Iterator {
	switch v := s.m.(type) {
	case *TreeMap:
		return v.iterFrom(v.lastEntry(), true, pickTmKey, "DescendingKeyIterator")
	case *tmSubMap:
		return v.descendingKeyIterator()
	}
	panic(unsupported())
}
func (s *tmKeySet) Size() int32            { return s.m.Size() }
func (s *tmKeySet) IsEmpty() bool          { return s.m.IsEmpty() }
func (s *tmKeySet) Contains(o any) bool    { return s.m.ContainsKey(o) }
func (s *tmKeySet) Clear()                 { s.m.Clear() }
func (s *tmKeySet) Lower(e any) any        { return s.m.LowerKey(e) }
func (s *tmKeySet) Floor(e any) any        { return s.m.FloorKey(e) }
func (s *tmKeySet) Ceiling(e any) any      { return s.m.CeilingKey(e) }
func (s *tmKeySet) Higher(e any) any       { return s.m.HigherKey(e) }
func (s *tmKeySet) First() any             { return s.m.FirstKey() }
func (s *tmKeySet) Last() any              { return s.m.LastKey() }
func (s *tmKeySet) Comparator() Comparator { return s.m.Comparator() }
func (s *tmKeySet) PollFirst() any {
	if e := s.m.PollFirstEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
func (s *tmKeySet) PollLast() any {
	if e := s.m.PollLastEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
func (s *tmKeySet) Remove(o any) bool {
	old := s.Size()
	s.m.Remove(o)
	return s.Size() != old
}
func (s *tmKeySet) SubSetInclusive(from any, fi bool, to any, ti bool) NavigableSet {
	return &tmKeySet{s.m.SubMapInclusive(from, fi, to, ti)}
}
func (s *tmKeySet) HeadSetInclusive(to any, inc bool) NavigableSet {
	return &tmKeySet{s.m.HeadMapInclusive(to, inc)}
}
func (s *tmKeySet) TailSetInclusive(from any, inc bool) NavigableSet {
	return &tmKeySet{s.m.TailMapInclusive(from, inc)}
}
func (s *tmKeySet) SubSet(from, to any) NavigableSet { return s.SubSetInclusive(from, true, to, false) }
func (s *tmKeySet) HeadSet(to any) NavigableSet      { return s.HeadSetInclusive(to, false) }
func (s *tmKeySet) TailSet(from any) NavigableSet    { return s.TailSetInclusive(from, true) }
func (s *tmKeySet) DescendingSet() NavigableSet      { return &tmKeySet{s.m.DescendingMap()} }
func (s *tmKeySet) Add(any) bool                     { panic(unsupported()) }
func (s *tmKeySet) AddAll(c Collection) bool         { return abstractAddAll(s, c) }
func (s *tmKeySet) ContainsAll(c Collection) bool    { return abstractContainsAll(s, c) }
func (s *tmKeySet) RemoveAll(c Collection) bool      { return abstractSetRemoveAll(s, c) }
func (s *tmKeySet) RetainAll(c Collection) bool      { return abstractRetainAll(s, c) }
func (s *tmKeySet) RemoveIf(p Predicate) bool        { return collectionRemoveIf(s, p) }
func (s *tmKeySet) ToArray() []any                   { return abstractToArray(s) }
func (s *tmKeySet) Stream() *Stream                  { return streamOfIterable(s) }
func (s *tmKeySet) ForEach(f Consumer)               { iterableForEach(s, f) }
func (s *tmKeySet) Equals(o any) bool                { return abstractSetEquals(s, o) }
func (s *tmKeySet) HashCode() int32                  { return setHashCode(s) }
func (s *tmKeySet) ToString() string                 { return collectionToString(s) }
func (s *tmKeySet) GetFirst() any                    { return s.First() }
func (s *tmKeySet) GetLast() any                     { return s.Last() }
func (s *tmKeySet) RemoveFirst() any                 { return sortedSetRemoveFirst(s) }
func (s *tmKeySet) RemoveLast() any                  { return sortedSetRemoveLast(s) }
func (s *tmKeySet) AddFirst(any)                     { panic(unsupported()) }
func (s *tmKeySet) AddLast(any)                      { panic(unsupported()) }

// sortedSetRemoveFirst is the removeFirst a TreeSet and a TreeMap key set
// inherit: NavigableSet's default, isEmpty() then pollFirst() (it
// overrides SortedSet's first() then remove()). Round 3, maps 136 and
// 140: on the view of a set whose bound the elements cannot be compared
// with, the order of the comparisons decides which class the
// ClassCastException names.
func sortedSetRemoveFirst(s NavigableSet) any {
	if s.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return s.PollFirst()
}

func sortedSetRemoveLast(s NavigableSet) any {
	if s.IsEmpty() {
		panic(New0((*NoSuchElementException).Init0))
	}
	return s.PollLast()
}

// tmValues is TreeMap.Values.
type tmValues struct{ m *TreeMap }

func (v *tmValues) Class_() *Class { return tmValuesClass }
func (v *tmValues) Iterator() Iterator {
	return v.m.iterFrom(v.m.firstEntry(), false, pickTmValue, "ValueIterator")
}
func (v *tmValues) Size() int32         { return v.m.size }
func (v *tmValues) IsEmpty() bool       { return v.m.size == 0 }
func (v *tmValues) Contains(o any) bool { return v.m.ContainsValue(o) }
func (v *tmValues) Remove(o any) bool {
	for e := v.m.firstEntry(); e != nil; e = successor(e) {
		if eq(e.value, o) {
			v.m.deleteEntry(e)
			return true
		}
	}
	return false
}
func (v *tmValues) Clear()                        { v.m.Clear() }
func (v *tmValues) Add(any) bool                  { panic(unsupported()) }
func (v *tmValues) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *tmValues) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *tmValues) RemoveAll(c Collection) bool   { return abstractRemoveAll(v, c) }
func (v *tmValues) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *tmValues) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *tmValues) ToArray() []any                { return abstractToArray(v) }
func (v *tmValues) Stream() *Stream               { return streamOfIterable(v) }
func (v *tmValues) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *tmValues) Equals(o any) bool             { return Same(o, any(v)) }
func (v *tmValues) HashCode() int32               { return IdentityHashCode(v) }
func (v *tmValues) ToString() string              { return collectionToString(v) }

// tmEntrySet is TreeMap.EntrySet.
type tmEntrySet struct{ m *TreeMap }

func (s *tmEntrySet) Class_() *Class { return tmEntrySetClass }
func (s *tmEntrySet) Iterator() Iterator {
	return s.m.iterFrom(s.m.firstEntry(), false, pickTmEntry, "EntryIterator")
}
func (s *tmEntrySet) Size() int32   { return s.m.size }
func (s *tmEntrySet) IsEmpty() bool { return s.m.size == 0 }
func (s *tmEntrySet) Contains(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	p := s.m.getEntry(e.GetKey())
	return p != nil && eq(p.value, e.GetValue())
}
func (s *tmEntrySet) Remove(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	p := s.m.getEntry(e.GetKey())
	if p != nil && eq(p.value, e.GetValue()) {
		s.m.deleteEntry(p)
		return true
	}
	return false
}
func (s *tmEntrySet) Clear()                        { s.m.Clear() }
func (s *tmEntrySet) Add(any) bool                  { panic(unsupported()) }
func (s *tmEntrySet) AddAll(c Collection) bool      { return abstractAddAll(s, c) }
func (s *tmEntrySet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *tmEntrySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *tmEntrySet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *tmEntrySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *tmEntrySet) ToArray() []any                { return abstractToArray(s) }
func (s *tmEntrySet) Stream() *Stream               { return streamOfIterable(s) }
func (s *tmEntrySet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *tmEntrySet) Equals(o any) bool             { return abstractSetEquals(s, o) }
func (s *tmEntrySet) HashCode() int32               { return setHashCode(s) }
func (s *tmEntrySet) ToString() string              { return collectionToString(s) }

// ---- NavigableSubMap --------------------------------------------------

// tmSubMap is TreeMap.NavigableSubMap: AscendingSubMap, or
// DescendingSubMap when desc is set.
type tmSubMap struct {
	m                        *TreeMap
	lo, hi                   any
	fromStart, toEnd         bool
	loInclusive, hiInclusive bool
	desc                     bool
	keySet                   *tmKeySet
	descMap                  *tmSubMap
	revCmp                   Comparator
	// The cached size of the entry set view (EntrySetView.size).
	size, sizeModCount int32
}

func newSubMap(m *TreeMap, desc bool, fromStart bool, lo any, loInc bool, toEnd bool, hi any, hiInc bool) *tmSubMap {
	if !fromStart && !toEnd {
		if m.compare(lo, hi) > 0 {
			panic(NewIllegalArgumentException("fromKey > toKey"))
		}
	} else {
		if !fromStart {
			m.compare(lo, lo) // type check
		}
		if !toEnd {
			m.compare(hi, hi)
		}
	}
	s := &tmSubMap{m: m, desc: desc, fromStart: fromStart, lo: lo, loInclusive: loInc, toEnd: toEnd, hi: hi, hiInclusive: hiInc, size: -1}
	if desc {
		s.revCmp = collectionsReverseOrder(m.cmp)
	}
	return s
}

func (s *tmSubMap) Class_() *Class {
	if s.desc {
		return tmDescSubMapClass
	}
	return tmAscSubMapClass
}

func (s *tmSubMap) tooLow(key any) bool {
	if !s.fromStart {
		c := s.m.compare(key, s.lo)
		if c < 0 || c == 0 && !s.loInclusive {
			return true
		}
	}
	return false
}

func (s *tmSubMap) tooHigh(key any) bool {
	if !s.toEnd {
		c := s.m.compare(key, s.hi)
		if c > 0 || c == 0 && !s.hiInclusive {
			return true
		}
	}
	return false
}

func (s *tmSubMap) inRange(key any) bool { return !s.tooLow(key) && !s.tooHigh(key) }

func (s *tmSubMap) inClosedRange(key any) bool {
	return (s.fromStart || s.m.compare(key, s.lo) >= 0) && (s.toEnd || s.m.compare(s.hi, key) >= 0)
}

func (s *tmSubMap) inRangeInc(key any, inclusive bool) bool {
	if inclusive {
		return s.inRange(key)
	}
	return s.inClosedRange(key)
}

func (s *tmSubMap) absLowest() *tmEntry {
	var e *tmEntry
	switch {
	case s.fromStart:
		e = s.m.firstEntry()
	case s.loInclusive:
		e = s.m.getCeilingEntry(s.lo)
	default:
		e = s.m.getHigherEntry(s.lo)
	}
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absHighest() *tmEntry {
	var e *tmEntry
	switch {
	case s.toEnd:
		e = s.m.lastEntry()
	case s.hiInclusive:
		e = s.m.getFloorEntry(s.hi)
	default:
		e = s.m.getLowerEntry(s.hi)
	}
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absCeiling(key any) *tmEntry {
	if s.tooLow(key) {
		return s.absLowest()
	}
	e := s.m.getCeilingEntry(key)
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absHigher(key any) *tmEntry {
	if s.tooLow(key) {
		return s.absLowest()
	}
	e := s.m.getHigherEntry(key)
	if e == nil || s.tooHigh(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absFloor(key any) *tmEntry {
	if s.tooHigh(key) {
		return s.absHighest()
	}
	e := s.m.getFloorEntry(key)
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absLower(key any) *tmEntry {
	if s.tooHigh(key) {
		return s.absHighest()
	}
	e := s.m.getLowerEntry(key)
	if e == nil || s.tooLow(e.key) {
		return nil
	}
	return e
}

func (s *tmSubMap) absHighFence() *tmEntry {
	switch {
	case s.toEnd:
		return nil
	case s.hiInclusive:
		return s.m.getHigherEntry(s.hi)
	}
	return s.m.getCeilingEntry(s.hi)
}

func (s *tmSubMap) absLowFence() *tmEntry {
	switch {
	case s.fromStart:
		return nil
	case s.loInclusive:
		return s.m.getLowerEntry(s.lo)
	}
	return s.m.getFloorEntry(s.lo)
}

// The sub* methods are the view's own direction.
func (s *tmSubMap) subLowest() *tmEntry {
	if s.desc {
		return s.absHighest()
	}
	return s.absLowest()
}
func (s *tmSubMap) subHighest() *tmEntry {
	if s.desc {
		return s.absLowest()
	}
	return s.absHighest()
}
func (s *tmSubMap) subCeiling(k any) *tmEntry {
	if s.desc {
		return s.absFloor(k)
	}
	return s.absCeiling(k)
}
func (s *tmSubMap) subHigher(k any) *tmEntry {
	if s.desc {
		return s.absLower(k)
	}
	return s.absHigher(k)
}
func (s *tmSubMap) subFloor(k any) *tmEntry {
	if s.desc {
		return s.absCeiling(k)
	}
	return s.absFloor(k)
}
func (s *tmSubMap) subLower(k any) *tmEntry {
	if s.desc {
		return s.absHigher(k)
	}
	return s.absLower(k)
}

func (s *tmSubMap) subIter(first, fence *tmEntry, desc bool, pick func(*tmEntry) any, what string) *tmIter {
	cls := "java.util.TreeMap$NavigableSubMap$SubMap" + what + "Iterator"
	if desc {
		cls = "java.util.TreeMap$NavigableSubMap$DescendingSubMap" + what + "Iterator"
	}
	it := &tmIter{cls: jdkClass(cls, KindClass), m: s.m, next: first, expected: s.m.modCount, desc: desc, sub: true, pick: pick, hasFence: true}
	if fence != nil {
		it.fenceKey = fence.key
	} else {
		it.fenceKey = unboundedKey
	}
	return it
}

// unboundedKey is NavigableSubMap.UNBOUNDED: a key no entry has.
var unboundedKey any = new(struct{ unbounded bool })

func (s *tmSubMap) ascendingIter(pick func(*tmEntry) any, what string) *tmIter {
	return s.subIter(s.absLowest(), s.absHighFence(), false, pick, what)
}

func (s *tmSubMap) descendingIter(pick func(*tmEntry) any, what string) *tmIter {
	return s.subIter(s.absHighest(), s.absLowFence(), true, pick, what)
}

func (s *tmSubMap) keyIterator() Iterator {
	if s.desc {
		return s.descendingIter(pickTmKey, "Key")
	}
	return s.ascendingIter(pickTmKey, "Key")
}

func (s *tmSubMap) descendingKeyIterator() Iterator {
	if s.desc {
		return s.ascendingIter(pickTmKey, "Key")
	}
	return s.descendingIter(pickTmKey, "Key")
}

func (s *tmSubMap) entryIterator() Iterator {
	if s.desc {
		return s.descendingIter(pickTmEntry, "Entry")
	}
	return s.ascendingIter(pickTmEntry, "Entry")
}

func (s *tmSubMap) Comparator() Comparator {
	if s.desc {
		return s.revCmp
	}
	return s.m.cmp
}

func outOfRangeKey() Throwable { return NewIllegalArgumentException("key out of range") }

func (s *tmSubMap) ContainsKey(key any) bool { return s.inRange(key) && s.m.ContainsKey(key) }

func (s *tmSubMap) Put(key, value any) any {
	if !s.inRange(key) {
		panic(outOfRangeKey())
	}
	return s.m.Put(key, value)
}

func (s *tmSubMap) PutIfAbsent(key, value any) any {
	if !s.inRange(key) {
		panic(outOfRangeKey())
	}
	return s.m.PutIfAbsent(key, value)
}

func (s *tmSubMap) Merge(key, value any, f BiFunction) any {
	if !s.inRange(key) {
		panic(outOfRangeKey())
	}
	return s.m.Merge(key, value, f)
}

func (s *tmSubMap) ComputeIfAbsent(key any, f Function) any {
	if !s.inRange(key) {
		// The default computeIfAbsent's behaviour: no exception when the
		// function gives null.
		if f(key) == nil {
			return nil
		}
		panic(outOfRangeKey())
	}
	return s.m.ComputeIfAbsent(key, f)
}

func (s *tmSubMap) Compute(key any, f BiFunction) any {
	if !s.inRange(key) {
		if f(key, nil) == nil {
			return nil
		}
		panic(outOfRangeKey())
	}
	return s.m.Compute(key, f)
}

func (s *tmSubMap) ComputeIfPresent(key any, f BiFunction) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.ComputeIfPresent(key, f)
}

func (s *tmSubMap) Get(key any) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.Get(key)
}

func (s *tmSubMap) Remove(key any) any {
	if !s.inRange(key) {
		return nil
	}
	return s.m.Remove(key)
}

func (s *tmSubMap) CeilingEntry(k any) MapEntry { return exportEntry(s.subCeiling(k)) }
func (s *tmSubMap) CeilingKey(k any) any        { return keyOrNull(s.subCeiling(k)) }
func (s *tmSubMap) HigherEntry(k any) MapEntry  { return exportEntry(s.subHigher(k)) }
func (s *tmSubMap) HigherKey(k any) any         { return keyOrNull(s.subHigher(k)) }
func (s *tmSubMap) FloorEntry(k any) MapEntry   { return exportEntry(s.subFloor(k)) }
func (s *tmSubMap) FloorKey(k any) any          { return keyOrNull(s.subFloor(k)) }
func (s *tmSubMap) LowerEntry(k any) MapEntry   { return exportEntry(s.subLower(k)) }
func (s *tmSubMap) LowerKey(k any) any          { return keyOrNull(s.subLower(k)) }
func (s *tmSubMap) FirstKey() any               { return keyOf(s.subLowest()) }
func (s *tmSubMap) LastKey() any                { return keyOf(s.subHighest()) }
func (s *tmSubMap) FirstEntry() MapEntry        { return exportEntry(s.subLowest()) }
func (s *tmSubMap) LastEntry() MapEntry         { return exportEntry(s.subHighest()) }

func (s *tmSubMap) PollFirstEntry() MapEntry {
	e := s.subLowest()
	r := exportEntry(e)
	if e != nil {
		s.m.deleteEntry(e)
	}
	return r
}

func (s *tmSubMap) PollLastEntry() MapEntry {
	e := s.subHighest()
	r := exportEntry(e)
	if e != nil {
		s.m.deleteEntry(e)
	}
	return r
}

func (s *tmSubMap) NavigableKeySet() NavigableSet {
	if s.keySet == nil {
		s.keySet = &tmKeySet{m: s}
	}
	return s.keySet
}

func (s *tmSubMap) KeySet() Set                    { return s.NavigableKeySet() }
func (s *tmSubMap) DescendingKeySet() NavigableSet { return s.DescendingMap().NavigableKeySet() }
func (s *tmSubMap) SubMap(from, to any) NavigableMap {
	return s.SubMapInclusive(from, true, to, false)
}
func (s *tmSubMap) HeadMap(to any) NavigableMap   { return s.HeadMapInclusive(to, false) }
func (s *tmSubMap) TailMap(from any) NavigableMap { return s.TailMapInclusive(from, true) }

func (s *tmSubMap) SubMapInclusive(from any, fromInc bool, to any, toInc bool) NavigableMap {
	if !s.inRangeInc(from, fromInc) {
		panic(NewIllegalArgumentException("fromKey out of range"))
	}
	if !s.inRangeInc(to, toInc) {
		panic(NewIllegalArgumentException("toKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, false, to, toInc, false, from, fromInc)
	}
	return newSubMap(s.m, false, false, from, fromInc, false, to, toInc)
}

func (s *tmSubMap) HeadMapInclusive(to any, inclusive bool) NavigableMap {
	if !s.inRangeInc(to, inclusive) {
		panic(NewIllegalArgumentException("toKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, false, to, inclusive, s.toEnd, s.hi, s.hiInclusive)
	}
	return newSubMap(s.m, false, s.fromStart, s.lo, s.loInclusive, false, to, inclusive)
}

func (s *tmSubMap) TailMapInclusive(from any, inclusive bool) NavigableMap {
	if !s.inRangeInc(from, inclusive) {
		panic(NewIllegalArgumentException("fromKey out of range"))
	}
	if s.desc {
		return newSubMap(s.m, true, s.fromStart, s.lo, s.loInclusive, false, from, inclusive)
	}
	return newSubMap(s.m, false, false, from, inclusive, s.toEnd, s.hi, s.hiInclusive)
}

func (s *tmSubMap) DescendingMap() NavigableMap {
	if s.descMap == nil {
		s.descMap = newSubMap(s.m, !s.desc, s.fromStart, s.lo, s.loInclusive, s.toEnd, s.hi, s.hiInclusive)
	}
	return s.descMap
}

func (s *tmSubMap) IsEmpty() bool {
	if s.fromStart && s.toEnd {
		return s.m.IsEmpty()
	}
	n := s.absLowest()
	return n == nil || s.tooHigh(n.key)
}

func (s *tmSubMap) Size() int32 {
	if s.fromStart && s.toEnd {
		return s.m.Size()
	}
	if s.size == -1 || s.sizeModCount != s.m.modCount {
		s.sizeModCount = s.m.modCount
		s.size = 0
		for i := s.entryIterator(); i.HasNext(); i.Next() {
			s.size++
		}
	}
	return s.size
}

func (s *tmSubMap) EntrySet() Set { return &tmSubEntrySet{s} }

// Values is AbstractMap.values: a collection over the entry set.
func (s *tmSubMap) Values() Collection { return &absMapValues{m: s} }

func (s *tmSubMap) ContainsValue(v any) bool       { return absMapContainsValue(s, v) }
func (s *tmSubMap) PutAll(src Map)                 { absMapPutAll(s, src) }
func (s *tmSubMap) Clear()                         { s.EntrySet().Clear() }
func (s *tmSubMap) GetOrDefault(key, def any) any  { return mapGetOrDefault(s, key, def) }
func (s *tmSubMap) Replace(key, value any) any     { return mapReplace(s, key, value) }
func (s *tmSubMap) ReplaceIf(key, old, v any) bool { return mapReplaceIf(s, key, old, v) }
func (s *tmSubMap) RemoveEntry(key, value any) bool {
	return mapRemoveIf(s, key, value)
}
func (s *tmSubMap) ForEach(f BiConsumer)    { mapForEach(s, f) }
func (s *tmSubMap) ReplaceAll(f BiFunction) { mapReplaceAll(s, f) }
func (s *tmSubMap) Equals(o any) bool       { return absMapEquals(s, o) }
func (s *tmSubMap) HashCode() int32         { return mapHashCode(s) }
func (s *tmSubMap) ToString() string        { return mapToString(s) }
func (s *tmSubMap) PutFirst(k, v any) any   { panic(unsupported()) }
func (s *tmSubMap) PutLast(k, v any) any    { panic(unsupported()) }

// tmSubEntrySet is NavigableSubMap.EntrySetView.
type tmSubEntrySet struct{ s *tmSubMap }

func (v *tmSubEntrySet) Class_() *Class     { return tmSubEntrySetClass }
func (v *tmSubEntrySet) Iterator() Iterator { return v.s.entryIterator() }
func (v *tmSubEntrySet) Size() int32        { return v.s.Size() }
func (v *tmSubEntrySet) IsEmpty() bool      { return v.s.IsEmpty() }
func (v *tmSubEntrySet) Contains(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	key := e.GetKey()
	if !v.s.inRange(key) {
		return false
	}
	node := v.s.m.getEntry(key)
	return node != nil && eq(node.value, e.GetValue())
}
func (v *tmSubEntrySet) Remove(o any) bool {
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	key := e.GetKey()
	if !v.s.inRange(key) {
		return false
	}
	node := v.s.m.getEntry(key)
	if node != nil && eq(node.value, e.GetValue()) {
		v.s.m.deleteEntry(node)
		return true
	}
	return false
}
func (v *tmSubEntrySet) Clear()                        { abstractClear(v) }
func (v *tmSubEntrySet) Add(any) bool                  { panic(unsupported()) }
func (v *tmSubEntrySet) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *tmSubEntrySet) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *tmSubEntrySet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(v, c) }
func (v *tmSubEntrySet) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *tmSubEntrySet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *tmSubEntrySet) ToArray() []any                { return abstractToArray(v) }
func (v *tmSubEntrySet) Stream() *Stream               { return streamOfIterable(v) }
func (v *tmSubEntrySet) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *tmSubEntrySet) Equals(o any) bool             { return abstractSetEquals(v, o) }
func (v *tmSubEntrySet) HashCode() int32               { return setHashCode(v) }
func (v *tmSubEntrySet) ToString() string              { return collectionToString(v) }

// absMapValues is AbstractMap.values(): a collection over the map's
// entry set.
type absMapValues struct{ m Map }

func (v *absMapValues) Class_() *Class { return absMapValuesClass }
func (v *absMapValues) Iterator() Iterator {
	return &mappedIter{cls: jdkClass("java.util.AbstractMap$2$1", KindClass), it: v.m.EntrySet().Iterator(), f: func(x any) any { return x.(MapEntry).GetValue() }}
}
func (v *absMapValues) Size() int32                   { return v.m.Size() }
func (v *absMapValues) IsEmpty() bool                 { return v.m.IsEmpty() }
func (v *absMapValues) Contains(o any) bool           { return v.m.ContainsValue(o) }
func (v *absMapValues) Clear()                        { v.m.Clear() }
func (v *absMapValues) Remove(o any) bool             { return abstractRemove(v, o) }
func (v *absMapValues) Add(any) bool                  { panic(unsupported()) }
func (v *absMapValues) AddAll(c Collection) bool      { return abstractAddAll(v, c) }
func (v *absMapValues) ContainsAll(c Collection) bool { return abstractContainsAll(v, c) }
func (v *absMapValues) RemoveAll(c Collection) bool   { return abstractRemoveAll(v, c) }
func (v *absMapValues) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *absMapValues) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *absMapValues) ToArray() []any                { return abstractToArray(v) }
func (v *absMapValues) Stream() *Stream               { return streamOfIterable(v) }
func (v *absMapValues) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *absMapValues) Equals(o any) bool             { return Same(o, any(v)) }
func (v *absMapValues) HashCode() int32               { return IdentityHashCode(v) }
func (v *absMapValues) ToString() string              { return collectionToString(v) }

// mappedIter maps another iterator's elements; remove goes through.
type mappedIter struct {
	cls *Class
	it  Iterator
	f   func(any) any
}

func (m *mappedIter) HasNext() bool { return m.it.HasNext() }
func (m *mappedIter) Next() any     { return m.f(m.it.Next()) }
func (m *mappedIter) Remove()       { IteratorRemove(m.it) }

// ---- TreeSet ----------------------------------------------------------

// TreeSet is java.util.TreeSet: the keys of a NavigableMap (a TreeMap,
// or a view of one for a subSet, headSet, tailSet or descendingSet).
type TreeSet struct{ m NavigableMap }

// NewTreeSet is `new TreeSet<>()`.
func NewTreeSet() *TreeSet { return &TreeSet{NewTreeMap()} }

// NewTreeSetWith is `new TreeSet<>(Comparator)`.
func NewTreeSetWith(c Comparator) *TreeSet { return &TreeSet{NewTreeMapWith(c)} }

// NewTreeSetOf is `new TreeSet<>(Collection)`.
func NewTreeSetOf(c Collection) *TreeSet {
	s := NewTreeSet()
	s.AddAll(c)
	return s
}

// As_TreeSet is the instanceof TreeSet test.
func (s *TreeSet) As_TreeSet() *TreeSet { return s }

func (s *TreeSet) Class_() *Class     { return treeSetClass }
func (s *TreeSet) Iterator() Iterator { return s.m.NavigableKeySet().Iterator() }
func (s *TreeSet) DescendingIterator() Iterator {
	return s.m.DescendingKeySet().Iterator()
}
func (s *TreeSet) DescendingSet() NavigableSet { return &TreeSet{s.m.DescendingMap()} }
func (s *TreeSet) Size() int32                 { return s.m.Size() }
func (s *TreeSet) IsEmpty() bool               { return s.m.IsEmpty() }
func (s *TreeSet) Contains(o any) bool         { return s.m.ContainsKey(o) }
func (s *TreeSet) Add(e any) bool              { return s.m.Put(e, present) == nil }
func (s *TreeSet) Remove(o any) bool           { return Same(s.m.Remove(o), present) }
func (s *TreeSet) Clear()                      { s.m.Clear() }

// AddAll is TreeSet.addAll: into an empty TreeSet from a sorted set with
// an equal comparator, built without comparing.
func (s *TreeSet) AddAll(c Collection) bool {
	// m.size()==0 && c.size() > 0 && c instanceof SortedSet && m
	// instanceof TreeMap, in that order: a sub-map's size iterates it.
	if s.m.Size() == 0 {
		if c == nil {
			panic(nullCollection("size", "c"))
		}
		if c.Size() > 0 && IsSortedSet(c) {
			if tm, ok := s.m.(*TreeMap); ok {
				if ns, ok := c.(NavigableSet); ok && sameComparator(ns.Comparator(), tm.cmp) {
					tm.modCount++
					tm.buildFromSorted(c.Size(), c.Iterator(), true)
					return true
				}
			}
		}
	}
	return abstractAddAll(s, c)
}

func (s *TreeSet) SubSetInclusive(from any, fi bool, to any, ti bool) NavigableSet {
	return &TreeSet{s.m.SubMapInclusive(from, fi, to, ti)}
}
func (s *TreeSet) HeadSetInclusive(to any, inc bool) NavigableSet {
	return &TreeSet{s.m.HeadMapInclusive(to, inc)}
}
func (s *TreeSet) TailSetInclusive(from any, inc bool) NavigableSet {
	return &TreeSet{s.m.TailMapInclusive(from, inc)}
}
func (s *TreeSet) SubSet(from, to any) NavigableSet { return s.SubSetInclusive(from, true, to, false) }
func (s *TreeSet) HeadSet(to any) NavigableSet      { return s.HeadSetInclusive(to, false) }
func (s *TreeSet) TailSet(from any) NavigableSet    { return s.TailSetInclusive(from, true) }
func (s *TreeSet) Comparator() Comparator           { return s.m.Comparator() }
func (s *TreeSet) First() any                       { return s.m.FirstKey() }
func (s *TreeSet) Last() any                        { return s.m.LastKey() }
func (s *TreeSet) Lower(e any) any                  { return s.m.LowerKey(e) }
func (s *TreeSet) Floor(e any) any                  { return s.m.FloorKey(e) }
func (s *TreeSet) Ceiling(e any) any                { return s.m.CeilingKey(e) }
func (s *TreeSet) Higher(e any) any                 { return s.m.HigherKey(e) }
func (s *TreeSet) PollFirst() any {
	if e := s.m.PollFirstEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
func (s *TreeSet) PollLast() any {
	if e := s.m.PollLastEntry(); e != nil {
		return e.GetKey()
	}
	return nil
}
func (s *TreeSet) GetFirst() any                 { return s.First() }
func (s *TreeSet) GetLast() any                  { return s.Last() }
func (s *TreeSet) RemoveFirst() any              { return sortedSetRemoveFirst(s) }
func (s *TreeSet) RemoveLast() any               { return sortedSetRemoveLast(s) }
func (s *TreeSet) AddFirst(any)                  { panic(unsupported()) }
func (s *TreeSet) AddLast(any)                   { panic(unsupported()) }
func (s *TreeSet) ContainsAll(c Collection) bool { return abstractContainsAll(s, c) }
func (s *TreeSet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(s, c) }
func (s *TreeSet) RetainAll(c Collection) bool   { return abstractRetainAll(s, c) }
func (s *TreeSet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(s, p) }
func (s *TreeSet) ToArray() []any                { return abstractToArray(s) }
func (s *TreeSet) Stream() *Stream               { return streamOfIterable(s) }
func (s *TreeSet) ForEach(f Consumer)            { iterableForEach(s, f) }
func (s *TreeSet) Equals(o any) bool             { return abstractSetEquals(s, o) }
func (s *TreeSet) HashCode() int32               { return setHashCode(s) }
func (s *TreeSet) ToString() string              { return collectionToString(s) }
