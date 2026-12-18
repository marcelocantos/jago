// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math/bits"

// java.util.HashMap and LinkedHashMap: the table core (🎯T36, D89).
//
// Written clean-room. What a program can see of a hashed map is its
// iteration order, its entries and its exceptions; those follow from a
// few rules, each fixed by running JDK 21 (scripts/mapsprobe/P.java dumps
// the table of a map after each operation of a script) and by the
// `maps` and `concurrent` generators (internal/translate/testdata/gen):
//
//   - the table is a power of two; the index of a key is
//     (n-1) & (h ^ h>>>16), h the key's hashCode (0 for null);
//   - a bin is a chain; a put appends at the chain's tail, and compute,
//     computeIfAbsent and merge insert at its head;
//   - a table is allocated at the first put, of the constructor's
//     capacity rounded up to a power of two (16 by default), and doubles
//     when a put takes the size past the threshold; the threshold is
//     capacity * load factor, and past 16 slots it is doubled with the
//     table (so a load factor that is not a power of two drifts from
//     capacity * load factor);
//   - a split at a growTable keeps the relative order of the nodes;
//   - a bin that a put makes nine nodes long (compute, computeIfAbsent
//     and merge: eight) is made a red-black tree when the table has 64
//     slots or more, and otherwise grows the table (hmap_tree.go).
//
// Sources: the Javadoc of java.util.HashMap, LinkedHashMap, HashSet,
// LinkedHashSet, Map, Set, Collection and Collections; Cormen, Leiserson,
// Rivest and Stein, Introduction to Algorithms (red-black trees); and the
// JVM's observable behaviour. No OpenJDK source (src.zip or any file,
// local or online) and no body of the earlier hashmap.go,
// hashmap_tree.go or chm.go was opened by the author of this file.

var (
	hashMapClass       = jdkClass("java.util.HashMap", KindClass)
	linkedHashMapClass = jdkClass("java.util.LinkedHashMap", KindClass)
	hashSetClass       = jdkClass("java.util.HashSet", KindClass)
	linkedHashSetClass = jdkClass("java.util.LinkedHashSet", KindClass)
	immutableMapClass  = jdkClass("java.util.ImmutableCollections$MapN", KindClass)
	immutableSetClass  = jdkClass("java.util.ImmutableCollections$SetN", KindClass)
	unmodifiableMapCls = jdkClass("java.util.Collections$UnmodifiableMap", KindClass)
	unmodifiableSetCls = jdkClass("java.util.Collections$UnmodifiableSet", KindClass)
	emptyMapClass      = jdkClass("java.util.Collections$EmptyMap", KindClass)
	emptySetClass      = jdkClass("java.util.Collections$EmptySet", KindClass)
	singletonSetClass  = jdkClass("java.util.Collections$SingletonSet", KindClass)
	singletonMapClass  = jdkClass("java.util.Collections$SingletonMap", KindClass)
	keySetClass        = jdkClass("java.util.HashMap$KeySet", KindClass)
	valuesClass        = jdkClass("java.util.HashMap$Values", KindClass)
	entrySetClass      = jdkClass("java.util.HashMap$EntrySet", KindClass)

	hashNodeClass   = jdkClass("java.util.HashMap$Node", KindClass)
	treeNodeClass   = jdkClass("java.util.HashMap$TreeNode", KindClass)
	linkedNodeClass = jdkClass("java.util.LinkedHashMap$Entry", KindClass)
)

const (
	hashDefaultCapacity = 16
	hashMaxCapacity     = 1 << 30
	hashLoadFactor      = 0.75
	// binTreeLen is the length a bin has to hold before an append makes
	// it a tree (a put appends to a bin of this length; compute and its
	// kin insert into a bin one shorter).
	binTreeLen         = 8
	minTreeifyCapacity = 64
	// untreeifyThreshold is the length at or under which a bin split off
	// by a growTable goes back to a chain.
	untreeifyThreshold = 6
)

// hashNode is an entry of a hashed map: a chain node, a linked-map entry
// or (tree set) a tree-bin node.
type hashNode struct {
	hash int32
	// linked marks a node of a linked map; tree one of a tree bin, which
	// also has a colour.
	linked, tree, red bool
	key, value        any
	next              *hashNode
	// ext holds the links a plain node of a plain map does not need: the
	// insertion (or access) order of a linked map, and the tree and chain
	// links of a tree bin. A node that has them is allocated together with
	// them (newExtNode).
	ext *nodeLinks
}

// nodeLinks are the links of a node of a linked map or a tree bin: before
// and after in a linked map's order; parent, left, right and prev (the node
// before it in the bin's chain) in a tree bin.
type nodeLinks struct {
	before, after, parent, left, right, prev *hashNode
}

type extNodeAlloc struct {
	hashNode
	nodeLinks
}

// newExtNode is a node with room for its links, in one allocation.
func newExtNode(h int32, key, value any) *hashNode {
	a := &extNodeAlloc{hashNode: hashNode{hash: h, key: key, value: value}}
	a.ext = &a.nodeLinks
	return &a.hashNode
}

func (n *hashNode) Class_() *Class {
	switch {
	case n.tree:
		return treeNodeClass
	case n.linked:
		return linkedNodeClass
	}
	return hashNodeClass
}

func (n *hashNode) GetKey() any   { return n.key }
func (n *hashNode) GetValue() any { return n.value }
func (n *hashNode) SetValue(v any) any {
	old := n.value
	n.value = v
	return old
}
func (n *hashNode) Equals(o any) bool { return entryEquals(n, o) }
func (n *hashNode) HashCode() int32   { return entryHash(n.key, n.value) }
func (n *hashNode) ToString() string  { return canonical(Str(n.key) + "=" + Str(n.value)) }

type hashMapBase struct {
	table       []*hashNode
	size        int32
	threshold   int32
	loadFactor  float32
	modCount    int32
	linked      bool
	head, tail  *hashNode
	class       *Class
	self        Map
	readOnly    bool
	accessOrder bool
	putMode     int8
	// ks, vs and es are the views the map hands out (one of each, as the
	// JDK's does).
	ks, vs, es *mapView
}

// HashMap is java.util.HashMap.
type HashMap struct{ hashMapBase }

// LinkedHashMap is java.util.LinkedHashMap.
type LinkedHashMap struct{ hashMapBase }

func (m *HashMap) As_HashMap() *HashMap { return m }

func (m *LinkedHashMap) As_LinkedHashMap() *LinkedHashMap { return m }
func (m *LinkedHashMap) As_HashMap() *HashMap             { return (*HashMap)(m) }

func newHashMap() *HashMap {
	m := &HashMap{}
	m.loadFactor, m.class, m.self = hashLoadFactor, hashMapClass, m
	return m
}

// NewHashMap is `new HashMap<>()`.
func NewHashMap() Map { return newHashMap() }

func checkCapacity(n int32) {
	if n < 0 {
		panic(NewIllegalArgumentException("Illegal initial capacity: " + IntToString(n)))
	}
}

func checkLoadFactor(lf float32) {
	if lf <= 0 || lf != lf {
		panic(NewIllegalArgumentException("Illegal load factor: " + FloatToString(lf)))
	}
}

// presize makes the table the first put allocates hold n slots (rounded
// up to a power of two, at most 2^30).
func (m *hashMapBase) presize(n int32) {
	if n > hashMaxCapacity {
		n = hashMaxCapacity
	}
	m.threshold = powerOfTwoAtLeast(n)
}

// NewHashMapCap is `new HashMap<>(n)`.
func NewHashMapCap(n int32) Map {
	checkCapacity(n)
	m := newHashMap()
	m.presize(n)
	return m
}

// NewHashMapCapLoad is `new HashMap<>(n, load)`.
func NewHashMapCapLoad(n int32, load float32) Map {
	checkCapacity(n)
	checkLoadFactor(load)
	m := newHashMap()
	m.loadFactor = load
	m.presize(n)
	return m
}

func nullMapArg() Throwable {
	return NewNullPointerException(`Cannot invoke "java.util.Map.size()" because "m" is null`)
}

// NewHashMapOf is `new HashMap<>(src)`.
func NewHashMapOf(src Map) Map {
	m := newHashMap()
	m.putAllFrom(src)
	return m
}

func newLinkedHashMap() *LinkedHashMap {
	m := &LinkedHashMap{}
	m.loadFactor, m.class, m.self, m.linked = hashLoadFactor, linkedHashMapClass, m, true
	return m
}

// NewLinkedHashMap is `new LinkedHashMap<>()`.
func NewLinkedHashMap() Map { return newLinkedHashMap() }

// NewLinkedHashMapAccess is `new LinkedHashMap<>(n, load, accessOrder)`.
func NewLinkedHashMapAccess(n int32, load float32, accessOrder bool) Map {
	checkCapacity(n)
	checkLoadFactor(load)
	m := newLinkedHashMap()
	m.loadFactor, m.accessOrder = load, accessOrder
	m.presize(n)
	return m
}

// NewLinkedHashMapCap is `new LinkedHashMap<>(n)`.
func NewLinkedHashMapCap(n int32) Map {
	checkCapacity(n)
	m := newLinkedHashMap()
	m.presize(n)
	return m
}

// NewLinkedHashMapOf is `new LinkedHashMap<>(src)`.
func NewLinkedHashMapOf(src Map) Map {
	m := newLinkedHashMap()
	m.putAllFrom(src)
	return m
}

// powerOfTwoAtLeast is the smallest power of two that is at least c (1 for
// c <= 1), at most 2^30.
func powerOfTwoAtLeast(c int32) int32 {
	if c <= 1 {
		return 1
	}
	n := bits.Len32(uint32(c - 1))
	if n >= 30 {
		return hashMaxCapacity
	}
	return 1 << n
}

// mixedHash is the hash a key has in a table: its hashCode with the high
// half folded into the low.
func mixedHash(key any) int32 {
	if key == nil {
		return 0
	}
	h := HashCode(key)
	return h ^ int32(uint32(h)>>16)
}

// keysMatch is `arg == stored || arg != null && arg.equals(stored)`.
func keysMatch(arg, stored any) bool {
	switch x := arg.(type) {
	case nil:
		return stored == nil
	case string:
		y, ok := stored.(string)
		return ok && x == y
	case *int32:
		y, ok := stored.(*int32)
		return ok && (x == y || *x == *y)
	}
	return Same(arg, stored) || Equals(arg, stored)
}

func (m *hashMapBase) Class_() *Class     { return m.class }
func (m *hashMapBase) base() *hashMapBase { return m }
func (m *hashMapBase) Size() int32        { return m.size }
func (m *hashMapBase) IsEmpty() bool      { return m.size == 0 }

func (m *hashMapBase) writable() {
	if m.readOnly {
		panic(unsupported())
	}
}

// findNode is the node of key, or nil.
func (m *hashMapBase) findNode(key any) *hashNode {
	tab := m.table
	if len(tab) == 0 {
		return nil
	}
	h := mixedHash(key)
	e := tab[int(h)&(len(tab)-1)]
	if e == nil {
		return nil
	}
	if e.tree {
		return treeLookup(e, h, key)
	}
	for ; e != nil; e = e.next {
		if e.hash == h && keysMatch(key, e.key) {
			return e
		}
	}
	return nil
}

func (m *hashMapBase) Get(key any) any {
	e := m.findNode(key)
	if e == nil {
		return nil
	}
	if m.accessOrder {
		m.afterNodeAccess(e)
	}
	return e.value
}

func (m *hashMapBase) ContainsKey(key any) bool { return m.findNode(key) != nil }

func (m *hashMapBase) GetOrDefault(key, def any) any {
	e := m.findNode(key)
	if e == nil {
		return def
	}
	if m.accessOrder {
		m.afterNodeAccess(e)
	}
	return e.value
}

// valueMatches is `want == v || want != null && want.equals(v)`.
func valueMatches(want, v any) bool {
	return Same(want, v) || want != nil && Equals(want, v)
}

func (m *hashMapBase) ContainsValue(v any) bool {
	for e := m.first(); e != nil; e = m.following(e) {
		if valueMatches(v, e.value) {
			return true
		}
	}
	return false
}

// first is the node an iteration starts at; following the one after e.
func (m *hashMapBase) first() *hashNode {
	if m.linked {
		return m.head
	}
	return m.fromSlot(0)
}

func (m *hashMapBase) following(e *hashNode) *hashNode {
	if m.linked {
		return e.ext.after
	}
	if e.next != nil {
		return e.next
	}
	return m.fromSlot(int(e.hash)&(len(m.table)-1) + 1)
}

// fromSlot is the first node of the first non-empty bin at or after i.
func (m *hashMapBase) fromSlot(i int) *hashNode {
	for ; i < len(m.table); i++ {
		if n := m.table[i]; n != nil {
			return n
		}
	}
	return nil
}

// newTableSize is what the table grows to (and what its threshold
// becomes) from the present state.
func (m *hashMapBase) nextGeometry() (nextLen, nextLimit int32, ok bool) {
	prevLen := int32(len(m.table))
	switch {
	case prevLen > 0:
		if prevLen >= hashMaxCapacity {
			m.threshold = 1<<31 - 1
			return 0, 0, false
		}
		nextLen = prevLen << 1
		if nextLen < hashMaxCapacity && prevLen >= hashDefaultCapacity {
			nextLimit = m.threshold << 1
		}
	case m.threshold > 0:
		nextLen = m.threshold
	default:
		nextLen, nextLimit = hashDefaultCapacity, int32(hashDefaultCapacity*hashLoadFactor)
	}
	if nextLimit == 0 {
		ft := float32(nextLen) * m.loadFactor
		if nextLen < hashMaxCapacity && ft < hashMaxCapacity {
			nextLimit = int32(ft)
		} else {
			nextLimit = 1<<31 - 1
		}
	}
	return nextLen, nextLimit, true
}

// growTable allocates the table or doubles it, splitting each bin in two
// with the relative order of its nodes kept.
func (m *hashMapBase) growTable() {
	nextLen, nextLimit, ok := m.nextGeometry()
	if !ok {
		return
	}
	m.threshold = nextLimit
	old := m.table
	m.table = make([]*hashNode, nextLen)
	if len(old) == 0 {
		return
	}
	prevLen := len(old)
	for j, e := range old {
		if e == nil {
			continue
		}
		old[j] = nil
		switch {
		case e.next == nil:
			// A lone node moves as it is, a tree node still marked as one.
			m.table[int(e.hash)&(int(nextLen)-1)] = e
		case e.tree:
			m.divideTreeBin(m.table, e, j, prevLen)
		default:
			var lowFirst, lowLast, highFirst, highLast *hashNode
			for e != nil {
				next := e.next
				e.next = nil
				if int(e.hash)&prevLen == 0 {
					if lowLast == nil {
						lowFirst = e
					} else {
						lowLast.next = e
					}
					lowLast = e
				} else {
					if highLast == nil {
						highFirst = e
					} else {
						highLast.next = e
					}
					highLast = e
				}
				e = next
			}
			m.table[j] = lowFirst
			m.table[j+prevLen] = highFirst
		}
	}
}

// makeNode makes the node of a key put into the map, and links it into
// the insertion order of a linked map.
func (m *hashMapBase) makeNode(h int32, key, value any) *hashNode {
	return m.makeNodeIn(h, key, value, false)
}

// makeNodeIn is makeNode, for a node of a tree bin when tree is set.
func (m *hashMapBase) makeNodeIn(h int32, key, value any, tree bool) *hashNode {
	var n *hashNode
	if m.linked || tree {
		n = newExtNode(h, key, value)
	} else {
		n = &hashNode{hash: h, key: key, value: value}
	}
	if m.linked {
		n.linked = true
		if m.putMode == putFirst {
			n.ext.after = m.head
			if m.head == nil {
				m.tail = n
			} else {
				m.head.ext.before = n
			}
			m.head = n
		} else {
			n.ext.before = m.tail
			if m.tail == nil {
				m.head = n
			} else {
				m.tail.ext.after = n
			}
			m.tail = n
		}
	}
	return n
}

func (m *hashMapBase) storeEntry(key, value any, onlyIfAbsent bool) any {
	m.writable()
	h := mixedHash(key)
	if len(m.table) == 0 {
		m.growTable()
	}
	tab := m.table
	i := int(h) & (len(tab) - 1)
	first := tab[i]
	if first == nil {
		tab[i] = m.makeNode(h, key, value)
	} else {
		var e *hashNode
		if first.tree {
			e = m.insertInTree(first, h, key, value)
		} else {
			held := 1
			for p := first; ; p = p.next {
				if p.hash == h && keysMatch(key, p.key) {
					e = p
					break
				}
				if p.next == nil {
					p.next = m.makeNode(h, key, value)
					if held >= binTreeLen {
						m.toTreeBin(h)
					}
					break
				}
				held++
			}
		}
		if e != nil {
			old := e.value
			if !onlyIfAbsent || old == nil {
				e.value = value
			}
			m.afterNodeAccess(e)
			return old
		}
	}
	m.modCount++
	m.size++
	if m.size > m.threshold {
		m.growTable()
	}
	return nil
}

func (m *hashMapBase) Put(key, value any) any { return m.storeEntry(key, value, false) }

func (m *hashMapBase) PutIfAbsent(key, value any) any { return m.storeEntry(key, value, true) }

// putAllFrom fills a map that has not been used (a constructor's copy).
func (m *hashMapBase) putAllFrom(src Map) {
	if src == nil {
		panic(nullMapArg())
	}
	m.copyEntries(src)
}

// copyEntries is putAll: the table is sized for the entries of src
// before they go in.
func (m *hashMapBase) copyEntries(src Map) {
	s := src.Size()
	if s <= 0 {
		return
	}
	if len(m.table) == 0 {
		// The least capacity at which s entries stay under the load
		// factor.
		t := ceilDiv(float64(s), float64(m.loadFactor))
		if t > m.threshold {
			m.presize(t)
		}
	} else {
		for s > m.threshold && len(m.table) < hashMaxCapacity {
			m.growTable()
		}
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.storeEntry(e.GetKey(), e.GetValue(), false)
	}
}

// ceilDiv is ceil(a / b) as an int32, clamped to the table sizes.
func ceilDiv(a, b float64) int32 {
	q := a / b
	t := float64(int64(q))
	if t < q {
		t++
	}
	if t >= hashMaxCapacity {
		return hashMaxCapacity
	}
	return int32(t)
}

func (m *hashMapBase) PutAll(src Map) {
	m.writable()
	if src == nil {
		panic(nullMapArg())
	}
	m.copyEntries(src)
}

// deleteNode takes the node of key out of the map (the one with this
// value when matchValue) and returns it.
func (m *hashMapBase) deleteNode(key any, matchValue bool, value any) *hashNode {
	return m.deleteNodeHash(mixedHash(key), key, matchValue, value, true)
}

// deleteNodeHash is deleteNode with the hash computed. A removal that is
// not movable (an iterator's) leaves the bin's order and shape alone.
func (m *hashMapBase) deleteNodeHash(h int32, key any, matchValue bool, value any, movable bool) *hashNode {
	tab := m.table
	if len(tab) == 0 {
		return nil
	}
	i := int(h) & (len(tab) - 1)
	first := tab[i]
	if first == nil {
		return nil
	}
	var node, pred *hashNode
	if first.tree {
		node = treeLookup(first, h, key)
	} else {
		for p := first; p != nil; pred, p = p, p.next {
			if p.hash == h && keysMatch(key, p.key) {
				node = p
				break
			}
		}
	}
	if node == nil || matchValue && !valueMatches(value, node.value) {
		return nil
	}
	switch {
	case node.tree:
		m.deleteTreeNode(node, i, movable)
	case pred == nil:
		tab[i] = node.next
	default:
		pred.next = node.next
	}
	m.modCount++
	m.size--
	m.unlink(node)
	return node
}

// unlink takes a removed node out of a linked map's order.
func (m *hashMapBase) unlink(e *hashNode) {
	if !m.linked {
		return
	}
	b, a := e.ext.before, e.ext.after
	e.ext.before, e.ext.after = nil, nil
	if b == nil {
		m.head = a
	} else {
		b.ext.after = a
	}
	if a == nil {
		m.tail = b
	} else {
		a.ext.before = b
	}
}

func (m *hashMapBase) Remove(key any) any {
	m.writable()
	if e := m.deleteNode(key, false, nil); e != nil {
		return e.value
	}
	return nil
}

func (m *hashMapBase) RemoveEntry(key, value any) bool {
	m.writable()
	return m.deleteNode(key, true, value) != nil
}

func (m *hashMapBase) Replace(key, value any) any {
	m.writable()
	e := m.findNode(key)
	if e == nil {
		return nil
	}
	old := e.value
	e.value = value
	m.afterNodeAccess(e)
	return old
}

func (m *hashMapBase) ReplaceIf(key, old, value any) bool {
	m.writable()
	e := m.findNode(key)
	if e == nil || !valueMatches(e.value, old) {
		return false
	}
	e.value = value
	m.afterNodeAccess(e)
	return true
}

func (m *hashMapBase) Clear() {
	m.writable()
	m.modCount++
	if m.size > 0 {
		m.size = 0
		clear(m.table)
	}
	m.head, m.tail = nil, nil
}

// readyForInsert is the check the compute family makes before it looks
// for a key: a table that is missing or already over its threshold grows.
func (m *hashMapBase) readyForInsert() {
	if len(m.table) == 0 || m.size > m.threshold {
		m.growTable()
	}
}

// insertAbsent adds a node for a key found absent by compute,
// computeIfAbsent or merge: at the head of its chain, or into its tree.
func (m *hashMapBase) insertAbsent(h int32, key, value any) {
	tab := m.table
	i := int(h) & (len(tab) - 1)
	first := tab[i]
	switch {
	case first == nil:
		tab[i] = m.makeNode(h, key, value)
	case first.tree:
		m.insertInTree(first, h, key, value)
	default:
		n := m.makeNode(h, key, value)
		n.next = first
		tab[i] = n
		length := 0
		for p := first; p != nil; p = p.next {
			length++
		}
		if length >= binTreeLen-1 {
			m.toTreeBin(h)
		}
	}
	m.modCount++
	m.size++
}

// lookupFor finds the node of key for a compute-family method, with the
// hash.
func (m *hashMapBase) lookupFor(key any) (int32, *hashNode) {
	h := mixedHash(key)
	tab := m.table
	e := tab[int(h)&(len(tab)-1)]
	if e != nil && e.tree {
		return h, treeLookup(e, h, key)
	}
	for ; e != nil; e = e.next {
		if e.hash == h && keysMatch(key, e.key) {
			return h, e
		}
	}
	return h, nil
}

func (m *hashMapBase) ComputeIfAbsent(key any, f Function) any {
	m.writable()
	needFn(f == nil)
	m.readyForInsert()
	h, e := m.lookupFor(key)
	if e != nil && e.value != nil {
		m.afterNodeAccess(e)
		return e.value
	}
	mc := m.modCount
	v := f(key)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	if v == nil {
		return nil
	}
	if e != nil {
		e.value = v
		m.afterNodeAccess(e)
		return v
	}
	m.insertAbsent(h, key, v)
	return v
}

func (m *hashMapBase) ComputeIfPresent(key any, f BiFunction) any {
	m.writable()
	needFn(f == nil)
	e := m.findNode(key)
	if e == nil || e.value == nil {
		return nil
	}
	mc := m.modCount
	v := f(key, e.value)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	if v != nil {
		e.value = v
		m.afterNodeAccess(e)
		return v
	}
	m.deleteNode(key, false, nil)
	return nil
}

func (m *hashMapBase) Compute(key any, f BiFunction) any {
	m.writable()
	needFn(f == nil)
	m.readyForInsert()
	h, e := m.lookupFor(key)
	var old any
	if e != nil {
		old = e.value
	}
	mc := m.modCount
	v := f(key, old)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	switch {
	case e != nil && v != nil:
		e.value = v
		m.afterNodeAccess(e)
	case e != nil:
		m.deleteNodeHash(h, key, false, nil, true)
	case v != nil:
		m.insertAbsent(h, key, v)
	}
	return v
}

func (m *hashMapBase) Merge(key, value any, f BiFunction) any {
	m.writable()
	needFn(value == nil)
	needFn(f == nil)
	m.readyForInsert()
	h, e := m.lookupFor(key)
	if e == nil {
		m.insertAbsent(h, key, value)
		return value
	}
	v := value
	if e.value != nil {
		mc := m.modCount
		v = f(e.value, value)
		if mc != m.modCount {
			panic(newConcurrentModification())
		}
	}
	if v != nil {
		e.value = v
		m.afterNodeAccess(e)
	} else {
		m.deleteNodeHash(h, key, false, nil, true)
	}
	return v
}

func (m *hashMapBase) ForEach(f BiConsumer) {
	needFn(f == nil)
	if m.size == 0 {
		return
	}
	mc := m.modCount
	if m.linked {
		for e := m.head; e != nil; e = e.ext.after {
			f(e.key, e.value)
		}
	} else {
		for _, e := range m.table {
			for ; e != nil; e = e.next {
				f(e.key, e.value)
			}
		}
	}
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
}

func (m *hashMapBase) ReplaceAll(f BiFunction) {
	m.writable()
	needFn(f == nil)
	if m.size == 0 {
		return
	}
	mc := m.modCount
	if m.linked {
		for e := m.head; e != nil; e = e.ext.after {
			e.value = f(e.key, e.value)
		}
	} else {
		for _, e := range m.table {
			for ; e != nil; e = e.next {
				e.value = f(e.key, e.value)
			}
		}
	}
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
}

func (m *hashMapBase) Equals(o any) bool { return mapEquals(m.self, o) }
func (m *hashMapBase) HashCode() int32   { return mapHashCode(m.self) }
func (m *hashMapBase) ToString() string  { return mapToString(m.self) }

// MapReplaceEntry is Map.replace(key, oldValue, newValue).
func MapReplaceEntry(m Map, key, old, value any) bool {
	switch x := m.(type) {
	case interface{ ReplaceIf(k, o, v any) bool }:
		return x.ReplaceIf(key, old, value)
	case interface{ ReplaceEntry(k, o, v any) bool }:
		return x.ReplaceEntry(key, old, value)
	}
	return mapReplaceIf(m, key, old, value)
}
