// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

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
)

// hashNode is HashMap.Node; before/after are LinkedHashMap.Entry's
// links.
type hashNode struct {
	hash          int32
	key, value    any
	next          *hashNode
	before, after *hashNode
	// HashMap.TreeNode's fields, for a node of a tree bin (tree set).
	tree                      bool
	linked                    bool // a LinkedHashMap.Entry
	parent, left, right, prev *hashNode
	red                       bool
}

var (
	hashNodeClass   = jdkClass("java.util.HashMap$Node", KindClass)
	treeNodeClass   = jdkClass("java.util.HashMap$TreeNode", KindClass)
	linkedNodeClass = jdkClass("java.util.LinkedHashMap$Entry", KindClass)
)

// Class_ is the node's JDK class: HashMap.Node, LinkedHashMap.Entry, or
// HashMap.TreeNode in a tree bin.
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

const (
	hashDefaultCapacity = 16
	hashMaxCapacity     = 1 << 30
	hashLoadFactor      = 0.75
	treeifyThreshold    = 8
	minTreeifyCapacity  = 64
)

// hashMapBase is java.util.HashMap's table, reproduced so iteration
// follows the JVM's order: same hash spreading, same bucket index,
// same resize points, the same position of a new node in its bucket
// (tail for put, head for compute/merge), resize splitting that keeps
// relative order, and the resize a long bin triggers in a small table.
// A bin of eight or more nodes in a table of at least 64 becomes a
// tree bin (hashmap_tree.go), whose iteration order is the JDK's.
type hashMapBase struct {
	table      []*hashNode
	size       int32
	threshold  int32
	loadFactor float32
	modCount   int32
	binCount   int  // nodes in the bin the last compute looked in
	linked     bool // LinkedHashMap: iterate in insertion order
	head, tail *hashNode
	class      *Class
	self       Map
	readOnly   bool
	// accessOrder is LinkedHashMap's: an access moves the entry to the
	// end.
	accessOrder bool
	// putMode is LinkedHashMap.putMode: where putFirst and putLast
	// place the entry (putNorm for every other call).
	putMode int8
}

// HashMap is java.util.HashMap.
type HashMap struct{ hashMapBase }

// LinkedHashMap is java.util.LinkedHashMap (insertion order).
type LinkedHashMap struct{ hashMapBase }

// As_HashMap is the instanceof HashMap test.
func (m *HashMap) As_HashMap() *HashMap { return m }

// As_LinkedHashMap is the instanceof LinkedHashMap test.
func (m *LinkedHashMap) As_LinkedHashMap() *LinkedHashMap { return m }

// As_HashMap: a LinkedHashMap is a HashMap.
func (m *LinkedHashMap) As_HashMap() *HashMap { return (*HashMap)(m) }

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

// NewHashMapCap is `new HashMap<>(int)`.
func NewHashMapCap(n int32) Map {
	checkCapacity(n)
	m := newHashMap()
	m.threshold = tableSizeFor(n)
	return m
}

// NewHashMapCapLoad is `new HashMap<>(int, float)`.
func NewHashMapCapLoad(n int32, load float32) Map {
	checkCapacity(n)
	if load <= 0 || load != load {
		panic(NewIllegalArgumentException("Illegal load factor: " + FloatToString(load)))
	}
	m := newHashMap()
	m.loadFactor = load
	m.threshold = tableSizeFor(n)
	return m
}

// NewHashMapOf is `new HashMap<>(Map)`.
func NewHashMapOf(src Map) Map {
	m := newHashMap()
	m.putMapEntries(src)
	return m
}

func newLinkedHashMap() *LinkedHashMap {
	m := &LinkedHashMap{}
	m.loadFactor, m.class, m.self, m.linked = hashLoadFactor, linkedHashMapClass, m, true
	return m
}

// NewLinkedHashMap is `new LinkedHashMap<>()`.
func NewLinkedHashMap() Map { return newLinkedHashMap() }

// NewLinkedHashMapCap is `new LinkedHashMap<>(int)`.
// NewLinkedHashMapAccess is `new LinkedHashMap<>(int, float, boolean)`:
// with accessOrder set, get and the other accesses move the entry to the
// end.
func NewLinkedHashMapAccess(n int32, load float32, accessOrder bool) Map {
	checkCapacity(n)
	if load <= 0 || load != load {
		panic(NewIllegalArgumentException("Illegal load factor: " + FloatToString(load)))
	}
	m := newLinkedHashMap()
	m.loadFactor = load
	m.threshold = tableSizeFor(n)
	m.accessOrder = accessOrder
	return m
}

// Get and GetOrDefault are LinkedHashMap's: an access in access order.
func (m *LinkedHashMap) Get(key any) any {
	e := m.getNode(key)
	if e == nil {
		return nil
	}
	if m.accessOrder {
		m.afterNodeAccess(e)
	}
	return e.value
}

func (m *LinkedHashMap) GetOrDefault(key, def any) any {
	e := m.getNode(key)
	if e == nil {
		return def
	}
	if m.accessOrder {
		m.afterNodeAccess(e)
	}
	return e.value
}

func NewLinkedHashMapCap(n int32) Map {
	checkCapacity(n)
	m := newLinkedHashMap()
	m.threshold = tableSizeFor(n)
	return m
}

// NewLinkedHashMapOf is `new LinkedHashMap<>(Map)`.
func NewLinkedHashMapOf(src Map) Map {
	m := newLinkedHashMap()
	m.putMapEntries(src)
	return m
}

func tableSizeFor(c int32) int32 {
	if c <= 1 {
		return 1
	}
	n := int32(1)
	for n < c && n < hashMaxCapacity {
		n <<= 1
	}
	return n
}

func spread(key any) int32 {
	if key == nil {
		return 0
	}
	h := HashCode(key)
	return h ^ int32(uint32(h)>>16)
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

func (m *hashMapBase) getNode(key any) *hashNode {
	if len(m.table) == 0 {
		return nil
	}
	h := spread(key)
	if first := m.table[int(h)&(len(m.table)-1)]; first != nil && first.tree {
		if first.hash == h && (Same(first.key, key) || key != nil && keyEquals(key, first.key)) {
			return first
		}
		return first.getTreeNode(h, key)
	}
	for e := m.table[int(h)&(len(m.table)-1)]; e != nil; e = e.next {
		if e.hash == h && (Same(e.key, key) || key != nil && keyEquals(key, e.key)) {
			return e
		}
	}
	return nil
}

// keyEquals is key.equals(k), with the reference comparison HashMap
// tries first folded in by the caller.
func keyEquals(key, k any) bool {
	if k == nil {
		return false
	}
	return Equals(key, k)
}

func (m *hashMapBase) Get(key any) any {
	if e := m.getNode(key); e != nil {
		return e.value
	}
	return nil
}

func (m *hashMapBase) ContainsKey(key any) bool { return m.getNode(key) != nil }

func (m *hashMapBase) GetOrDefault(key, def any) any {
	if e := m.getNode(key); e != nil {
		return e.value
	}
	return def
}

func (m *hashMapBase) ContainsValue(v any) bool {
	for e := m.first(); e != nil; e = m.following(e) {
		if Same(e.value, v) || v != nil && e.value != nil && Equals(v, e.value) {
			return true
		}
	}
	return false
}

func (m *hashMapBase) resize() {
	oldCap := int32(len(m.table))
	oldThr := m.threshold
	var newCap, newThr int32
	switch {
	case oldCap > 0:
		if oldCap >= hashMaxCapacity {
			m.threshold = math.MaxInt32
			return
		}
		newCap = oldCap << 1
		if newCap < hashMaxCapacity && oldCap >= hashDefaultCapacity {
			newThr = oldThr << 1
		}
	case oldThr > 0:
		newCap = oldThr
	default:
		newCap = hashDefaultCapacity
		newThr = int32(hashLoadFactor * hashDefaultCapacity)
	}
	if newThr == 0 {
		ft := float32(newCap) * m.loadFactor
		if newCap < hashMaxCapacity && ft < hashMaxCapacity {
			newThr = int32(ft)
		} else {
			newThr = math.MaxInt32
		}
	}
	m.threshold = newThr
	old := m.table
	m.table = make([]*hashNode, newCap)
	for j, e := range old {
		if e == nil {
			continue
		}
		if e.tree {
			m.split(m.table, e, j, int(oldCap))
			continue
		}
		var loHead, loTail, hiHead, hiTail *hashNode
		for ; e != nil; e = e.next {
			if e.hash&oldCap == 0 {
				if loTail == nil {
					loHead = e
				} else {
					loTail.next = e
				}
				loTail = e
			} else {
				if hiTail == nil {
					hiHead = e
				} else {
					hiTail.next = e
				}
				hiTail = e
			}
		}
		if loTail != nil {
			loTail.next = nil
			m.table[j] = loHead
		}
		if hiTail != nil {
			hiTail.next = nil
			m.table[j+int(oldCap)] = hiHead
		}
	}
}

func (m *hashMapBase) newNode(h int32, key, value any, next *hashNode) *hashNode {
	n := &hashNode{hash: h, key: key, value: value, next: next, linked: m.linked}
	if m.linked && m.putMode == putFirst {
		// LinkedHashMap.linkNodeAtEnd in PUT_FIRST mode.
		if m.head == nil {
			m.tail = n
		} else {
			n.after = m.head
			m.head.before = n
		}
		m.head = n
	} else if m.linked {
		if m.tail == nil {
			m.head = n
		} else {
			n.before = m.tail
			m.tail.after = n
		}
		m.tail = n
	}
	return n
}

// putVal is HashMap.putVal: a new node goes to the tail of its bucket
// and the table grows after the insertion that passes the threshold.
func (m *hashMapBase) putVal(key, value any, onlyIfAbsent bool) any {
	m.writable()
	h := spread(key)
	if len(m.table) == 0 {
		m.resize()
	}
	i := int(h) & (len(m.table) - 1)
	p := m.table[i]
	var e *hashNode
	switch {
	case p == nil:
		m.table[i] = m.newNode(h, key, value, nil)
	case p.hash == h && (Same(p.key, key) || key != nil && keyEquals(key, p.key)):
		e = p
	case p.tree:
		e = m.putTreeVal(p, h, key, value)
	default:
		for binCount := 0; ; binCount++ {
			if p.next == nil {
				p.next = m.newNode(h, key, value, nil)
				if binCount >= treeifyThreshold-1 {
					m.treeifyBinAt(h)
				}
				break
			}
			if q := p.next; q.hash == h && (Same(q.key, key) || key != nil && keyEquals(key, q.key)) {
				e = q
				break
			}
			p = p.next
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
	m.modCount++
	m.size++
	if m.size > m.threshold {
		m.resize()
	}
	return nil
}

func (m *hashMapBase) Put(key, value any) any { return m.putVal(key, value, false) }

func (m *hashMapBase) PutIfAbsent(key, value any) any { return m.putVal(key, value, true) }

// putMapEntries is HashMap.putMapEntries (JDK 21), with its pre-sizing.
func (m *hashMapBase) putMapEntries(src Map) {
	if src == nil {
		panic(NewNullPointerException("Cannot invoke \"java.util.Map.size()\" because \"m\" is null"))
	}
	s := src.Size()
	if s == 0 {
		return
	}
	if len(m.table) == 0 {
		dt := math.Ceil(float64(s) / float64(m.loadFactor))
		t := int32(hashMaxCapacity)
		if dt < hashMaxCapacity {
			t = int32(dt)
		}
		if t > m.threshold {
			m.threshold = tableSizeFor(t)
		}
	} else {
		for s > m.threshold && len(m.table) < hashMaxCapacity {
			m.resize()
		}
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.putVal(e.GetKey(), e.GetValue(), false)
	}
}

func (m *hashMapBase) PutAll(src Map) {
	m.writable()
	m.putMapEntries(src)
}

func (m *hashMapBase) removeNode(key any, matchValue bool, value any) *hashNode {
	return m.removeNodeMovable(key, matchValue, value, true)
}

func (m *hashMapBase) removeNodeMovable(key any, matchValue bool, value any, movable bool) *hashNode {
	m.writable()
	if len(m.table) == 0 {
		return nil
	}
	return m.removeNodeHash(spread(key), key, matchValue, value, movable)
}

// removeNodeHash is HashMap.removeNode(hash, key, ...): an iterator's
// remove passes the hash stored in the node (the key's hash code can have
// changed since) and movable false, which leaves a tree bin's root where
// it is.
func (m *hashMapBase) removeNodeHash(h int32, key any, matchValue bool, value any, movable bool) *hashNode {
	m.writable()
	if len(m.table) == 0 {
		return nil
	}
	i := int(h) & (len(m.table) - 1)
	p := m.table[i]
	if p == nil {
		return nil
	}
	var node, prev *hashNode
	switch {
	case p.hash == h && (Same(p.key, key) || key != nil && keyEquals(key, p.key)):
		node = p
	case p.tree:
		node = p.getTreeNode(h, key)
	default:
		for e := p.next; e != nil; p, e = e, e.next {
			if e.hash == h && (Same(e.key, key) || key != nil && keyEquals(key, e.key)) {
				node, prev = e, p
				break
			}
		}
	}
	if node == nil {
		return nil
	}
	if matchValue && !(Same(node.value, value) || value != nil && Equals(value, node.value)) {
		return nil
	}
	switch {
	case node.tree:
		m.removeTreeNode(node, movable)
	case node == m.table[i]:
		m.table[i] = node.next
	default:
		prev.next = node.next
	}
	m.unlink(node)
	m.modCount++
	m.size--
	return node
}

func (m *hashMapBase) unlink(e *hashNode) {
	if !m.linked {
		return
	}
	if e.before == nil {
		m.head = e.after
	} else {
		e.before.after = e.after
	}
	if e.after == nil {
		m.tail = e.before
	} else {
		e.after.before = e.before
	}
	e.before, e.after = nil, nil
}

func (m *hashMapBase) Remove(key any) any {
	if e := m.removeNode(key, false, nil); e != nil {
		return e.value
	}
	return nil
}

func (m *hashMapBase) RemoveEntry(key, value any) bool {
	return m.removeNode(key, true, value) != nil
}

func (m *hashMapBase) Replace(key, value any) any {
	m.writable()
	if e := m.getNode(key); e != nil {
		old := e.value
		e.value = value
		m.afterNodeAccess(e)
		return old
	}
	return nil
}

// ReplaceIf is HashMap.replace(key, oldValue, newValue).
func (m *hashMapBase) ReplaceIf(key, old, value any) bool {
	m.writable()
	if e := m.getNode(key); e != nil && (Same(e.value, old) || e.value != nil && Equals(e.value, old)) {
		e.value = value
		m.afterNodeAccess(e)
		return true
	}
	return false
}

func (m *hashMapBase) Clear() {
	m.writable()
	m.modCount++
	if m.size > 0 {
		m.size = 0
		for i := range m.table {
			m.table[i] = nil
		}
	}
	m.head, m.tail = nil, nil
}

// preCompute is the start of computeIfAbsent, compute and merge: they
// grow the table before looking, when the size already exceeds the
// threshold, and insert at the head of the bucket.
func (m *hashMapBase) preCompute(key any) (h int32, i int, old *hashNode) {
	m.writable()
	h = spread(key)
	if m.size > m.threshold || len(m.table) == 0 {
		m.resize()
	}
	i = int(h) & (len(m.table) - 1)
	m.binCount = 0
	if first := m.table[i]; first != nil && first.tree {
		return h, i, first.getTreeNode(h, key)
	}
	for e := m.table[i]; e != nil; e = e.next {
		if e.hash == h && (Same(e.key, key) || key != nil && keyEquals(key, e.key)) {
			return h, i, e
		}
		m.binCount++
	}
	return h, i, nil
}

// insertHead is the insertion of computeIfAbsent, compute and merge: at
// the head of a list bin, or into a tree bin.
func (m *hashMapBase) insertHead(h int32, i int, key, value any, mc int32) {
	if first := m.table[i]; first != nil && first.tree {
		m.putTreeVal(first, h, key, value)
	} else {
		m.table[i] = m.newNode(h, key, value, m.table[i])
		if m.binCount >= treeifyThreshold-1 {
			m.treeifyBinAt(h)
		}
	}
	m.modCount = mc + 1
	m.size++
}

func (m *hashMapBase) ComputeIfAbsent(key any, f Function) any {
	needFn(f == nil)
	h, i, old := m.preCompute(key)
	if old != nil && old.value != nil {
		m.afterNodeAccess(old)
		return old.value
	}
	mc := m.modCount
	v := f(key)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	if v == nil {
		return nil
	}
	if old != nil {
		old.value = v
		m.afterNodeAccess(old)
		return v
	}
	m.insertHead(h, i, key, v, mc)
	return v
}

func (m *hashMapBase) ComputeIfPresent(key any, f BiFunction) any {
	needFn(f == nil)
	m.writable()
	e := m.getNode(key)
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
	m.removeNode(key, false, nil)
	return nil
}

func (m *hashMapBase) Compute(key any, f BiFunction) any {
	needFn(f == nil)
	h, i, old := m.preCompute(key)
	var oldValue any
	if old != nil {
		oldValue = old.value
	}
	mc := m.modCount
	v := f(key, oldValue)
	if mc != m.modCount {
		panic(newConcurrentModification())
	}
	switch {
	case old != nil && v != nil:
		old.value = v
		m.afterNodeAccess(old)
	case old != nil:
		m.removeNode(key, false, nil)
	case v != nil:
		m.insertHead(h, i, key, v, mc)
	}
	return v
}

func (m *hashMapBase) Merge(key, value any, f BiFunction) any {
	if value == nil || f == nil {
		panic(NewNullPointerException(NullString))
	}
	h, i, old := m.preCompute(key)
	if old != nil {
		v := value
		if old.value != nil {
			mc := m.modCount
			v = f(old.value, value)
			if mc != m.modCount {
				panic(newConcurrentModification())
			}
		}
		if v != nil {
			old.value = v
			m.afterNodeAccess(old)
		} else {
			m.removeNode(key, false, nil)
		}
		return v
	}
	m.insertHead(h, i, key, value, m.modCount)
	return value
}

// first and following walk the map in iteration order.
func (m *hashMapBase) first() *hashNode {
	if m.linked {
		return m.head
	}
	for _, e := range m.table {
		if e != nil {
			return e
		}
	}
	return nil
}

func (m *hashMapBase) following(e *hashNode) *hashNode {
	if m.linked {
		return e.after
	}
	if e.next != nil {
		return e.next
	}
	for i := (int(e.hash) & (len(m.table) - 1)) + 1; i < len(m.table); i++ {
		if m.table[i] != nil {
			return m.table[i]
		}
	}
	return nil
}

func (m *hashMapBase) ForEach(f BiConsumer) {
	needFn(f == nil)
	mc := m.modCount
	for e := m.first(); e != nil; e = m.following(e) {
		f(e.key, e.value)
	}
	if m.modCount != mc {
		panic(newConcurrentModification())
	}
}

func (m *hashMapBase) ReplaceAll(f BiFunction) {
	needFn(f == nil)
	m.writable()
	mc := m.modCount
	for e := m.first(); e != nil; e = m.following(e) {
		e.value = f(e.key, e.value)
	}
	if m.modCount != mc {
		panic(newConcurrentModification())
	}
}

func (m *hashMapBase) Equals(o any) bool { return mapEquals(m.self, o) }
func (m *hashMapBase) HashCode() int32   { return mapHashCode(m.self) }
func (m *hashMapBase) ToString() string  { return mapToString(m.self) }

// hashIterator is HashMap.HashIterator: fail-fast.
type hashIterator struct {
	cls      *Class
	m        *hashMapBase
	back     bool // walk a linked map from its tail
	next     *hashNode
	current  *hashNode
	expected int32
	pick     func(*hashNode) any
}

func (m *hashMapBase) iterator(pick func(*hashNode) any, kind int) Iterator {
	return &hashIterator{cls: hashIterClass(m.linked, kind), m: m, next: m.first(), expected: m.modCount, pick: pick}
}

// hashIterClass is the class of a HashMap or LinkedHashMap view's
// iterator (HashMap$KeyIterator, LinkedHashMap$LinkedEntryIterator, ...).
func hashIterClass(linked bool, kind int) *Class {
	name := [...]string{"Key", "Value", "Entry"}[kindIndex(kind)]
	if linked {
		return jdkClass("java.util.LinkedHashMap$Linked"+name+"Iterator", KindClass)
	}
	return jdkClass("java.util.HashMap$"+name+"Iterator", KindClass)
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

func (it *hashIterator) Class_() *Class { return it.cls }

func (it *hashIterator) HasNext() bool { return it.next != nil }

func (it *hashIterator) Next() any {
	if it.m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	e := it.next
	if e == nil {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.current = e
	if it.back {
		it.next = e.before
	} else {
		it.next = it.m.following(e)
	}
	return it.pick(e)
}

func (it *hashIterator) Remove() {
	if it.current == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	if it.m.modCount != it.expected {
		panic(newConcurrentModification())
	}
	it.m.removeNodeHash(it.current.hash, it.current.key, false, nil, false)
	it.current = nil
	it.expected = it.m.modCount
}

func pickKey(e *hashNode) any   { return e.key }
func pickValue(e *hashNode) any { return e.value }
func pickEntry(e *hashNode) any { return e }

func (m *hashMapBase) KeySet() Set {
	return &mapView{m: m.self, kind: viewKeys, iter: func() Iterator { return m.iterator(pickKey, viewKeys) }}
}

func (m *hashMapBase) Values() Collection {
	return &mapView{m: m.self, kind: viewValues, iter: func() Iterator { return m.iterator(pickValue, viewValues) }}
}

func (m *hashMapBase) EntrySet() Set {
	return &mapView{m: m.self, kind: viewEntries, iter: func() Iterator { return m.iterator(pickEntry, viewEntries) }}
}

// mapView is a map's keySet, values or entrySet: a live view.
type mapView struct {
	m    Map
	kind int
	iter func() Iterator
}

const (
	viewKeys = iota
	viewValues
	viewEntries
)

func (v *mapView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return keySetClass
	case viewValues:
		return valuesClass
	}
	return entrySetClass
}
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
	k := e.GetKey()
	// HashMap.EntrySet.contains: getNode, not get (no access in access
	// order), then candidate.equals(e).
	if h, ok := v.m.(interface{ base() *hashMapBase }); ok {
		n := h.base().getNode(k)
		return n != nil && entryEquals(n, e)
	}
	return v.m.ContainsKey(k) && ObjectsEquals(v.m.Get(k), e.GetValue())
}
func (v *mapView) Add(any) bool             { panic(unsupported()) }
func (v *mapView) AddAll(c Collection) bool { return abstractAddAll(v, c) }
func (v *mapView) Remove(o any) bool {
	switch v.kind {
	case viewKeys:
		if !v.m.ContainsKey(o) {
			return false
		}
		v.m.Remove(o)
		return true
	case viewEntries:
		e, ok := o.(MapEntry)
		return ok && v.m.RemoveEntry(e.GetKey(), e.GetValue())
	}
	for it := v.iter(); it.HasNext(); {
		if ObjectsEquals(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

// RemoveAll is AbstractSet.removeAll for the key and entry sets and
// AbstractCollection.removeAll for the values.
func (v *mapView) RemoveAll(c Collection) bool {
	if v.kind == viewValues {
		return abstractRemoveAll(v, c)
	}
	return abstractSetRemoveAll(v, c)
}
func (v *mapView) RetainAll(c Collection) bool   { return abstractRetainAll(v, c) }
func (v *mapView) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *mapView) ContainsAll(c Collection) bool { return containsAll(v, c) }
func (v *mapView) Clear()                        { v.m.Clear() }
func (v *mapView) ToArray() []any                { return toArray(v) }
func (v *mapView) Stream() *Stream               { return streamOfIterable(v) }
func (v *mapView) ForEach(f Consumer)            { forEach(v, f) }
func (v *mapView) Equals(o any) bool {
	if v.kind == viewValues {
		return Same(o, any(v))
	}
	return abstractSetEquals(v, o)
}
func (v *mapView) HashCode() int32 {
	if v.kind == viewValues {
		return identityHash(v)
	}
	return setHashCode(v)
}
func (v *mapView) ToString() string { return collectionToString(v) }

// Sets are backed by a map, as the JDK's are.

type setBase struct {
	m     Map
	class *Class
	self  Set
	fixed bool
}

// HashSet is java.util.HashSet.
type HashSet struct{ setBase }

// LinkedHashSet is java.util.LinkedHashSet.
type LinkedHashSet struct{ setBase }

// As_HashSet is the instanceof HashSet test.
func (s *HashSet) As_HashSet() *HashSet { return s }

// As_LinkedHashSet is the instanceof LinkedHashSet test.
func (s *LinkedHashSet) As_LinkedHashSet() *LinkedHashSet { return s }

// As_HashSet: a LinkedHashSet is a HashSet.
func (s *LinkedHashSet) As_HashSet() *HashSet { return (*HashSet)(s) }

var present any = new(struct{})

func newHashSet(m Map) *HashSet {
	s := &HashSet{}
	s.m, s.class, s.self = m, hashSetClass, s
	return s
}

// NewHashSet is `new HashSet<>()`.
func NewHashSet() Set { return newHashSet(newHashMap()) }

// NewHashSetCap is `new HashSet<>(int)`.
func NewHashSetCap(n int32) Set { return newHashSet(NewHashMapCap(n)) }

// NewHashSetOf is `new HashSet<>(Collection)`: the JDK sizes the table
// from the source's size.
// NewHashSetOf is `new HashSet<>(Collection)`: since JDK 19 the table is
// HashMap.newHashMap(max(c.size(), 12)).
func NewHashSetOf(c Collection) Set {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	s := newHashSet(NewHashMapCap(calculateHashMapCapacity(max(c.Size(), 12))))
	s.AddAll(c)
	return s
}

// calculateHashMapCapacity is HashMap.calculateHashMapCapacity: the
// initial capacity that holds n mappings at the default load factor.
func calculateHashMapCapacity(n int32) int32 {
	return int32(math.Ceil(float64(n) / hashLoadFactor))
}

func newLinkedHashSet(m Map) *LinkedHashSet {
	s := &LinkedHashSet{}
	s.m, s.class, s.self = m, linkedHashSetClass, s
	return s
}

// NewLinkedHashSet is `new LinkedHashSet<>()`.
func NewLinkedHashSet() Set { return newLinkedHashSet(newLinkedHashMap()) }

// NewLinkedHashSetCap is `new LinkedHashSet<>(int)`.
func NewLinkedHashSetCap(n int32) Set { return newLinkedHashSet(NewLinkedHashMapCap(n)) }

// NewLinkedHashSetOf is `new LinkedHashSet<>(Collection)`.
func NewLinkedHashSetOf(c Collection) Set {
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	s := newLinkedHashSet(NewLinkedHashMapCap(calculateHashMapCapacity(max(c.Size(), 12))))
	s.AddAll(c)
	return s
}

func (s *setBase) Class_() *Class      { return s.class }
func (s *setBase) Size() int32         { return s.m.Size() }
func (s *setBase) IsEmpty() bool       { return s.m.IsEmpty() }
func (s *setBase) Contains(o any) bool { return s.m.ContainsKey(o) }
func (s *setBase) writable() {
	if s.fixed {
		panic(unsupported())
	}
}
func (s *setBase) Add(e any) bool {
	s.writable()
	return s.m.Put(e, present) == nil
}
func (s *setBase) Remove(o any) bool {
	s.writable()
	return Same(s.m.Remove(o), present)
}
func (s *setBase) Clear() {
	s.writable()
	s.m.Clear()
}
func (s *setBase) Iterator() Iterator { return s.m.KeySet().Iterator() }
func (s *setBase) AddAll(c Collection) bool {
	s.writable()
	// AbstractCollection.addAll walks c's iterator, so adding to the set
	// while it is its own argument fails fast as on the JVM.
	return abstractAddAll(s.self, c)
}
func (s *setBase) ContainsAll(c Collection) bool { return containsAll(s.self, c) }

// RemoveAll is AbstractSet.removeAll: it iterates the smaller side,
// which decides whose equals is used and in which order.
func (s *setBase) RemoveAll(c Collection) bool {
	s.writable()
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	if s.Size() > c.Size() {
		changed := false
		for it := c.Iterator(); it.HasNext(); {
			if s.Remove(it.Next()) {
				changed = true
			}
		}
		return changed
	}
	return removeMatching(s.self, c.Contains)
}
func (s *setBase) RetainAll(c Collection) bool {
	s.writable()
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return removeMatching(s.self, func(e any) bool { return !c.Contains(e) })
}
func (s *setBase) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	s.writable()
	return removeMatching(s.self, p)
}
func (s *setBase) ToArray() []any     { return toArray(s.self) }
func (s *setBase) Stream() *Stream    { return streamOfIterable(s.self) }
func (s *setBase) ForEach(f Consumer) { forEach(s.self, f) }
func (s *setBase) Equals(o any) bool  { return abstractSetEquals(s.self, o) }
func (s *setBase) HashCode() int32    { return setHashCode(s.self) }
func (s *setBase) ToString() string   { return collectionToString(s.self) }

// unmodifiableCollection is a read-only view of a collection.
type unmodifiableCollection struct {
	Collection
	class *Class
	// wrap, when set, is applied to every element handed out: the
	// entries of an unmodifiable map's entry set are read-only too.
	wrap func(any) any
}

// readOnlyIterator iterates a collection live, with remove refused.
var (
	unmodCollItrClass  = jdkClass("java.util.Collections$UnmodifiableCollection$1", KindClass)
	unmodEntryItrClass = jdkClass("java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet$1", KindClass)
	unmodEntryClass    = jdkClass("java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet$UnmodifiableEntry", KindClass)
)

func (it *readOnlyIterator) Class_() *Class { return it.cls }
func (e *unmodifiableEntry) Class_() *Class { return unmodEntryClass }

type readOnlyIterator struct {
	cls  *Class
	it   Iterator
	wrap func(any) any
}

func (r *readOnlyIterator) HasNext() bool { return r.it.HasNext() }
func (r *readOnlyIterator) Next() any {
	e := r.it.Next()
	if r.wrap != nil {
		return r.wrap(e)
	}
	return e
}
func (r *readOnlyIterator) Remove() { panic(unsupported()) }

// ForEachRemaining delegates, as UnmodifiableCollection's iterator does:
// the wrapped iterator decides whether a modification is detected.
func (r *readOnlyIterator) ForEachRemaining(f Consumer) {
	if r.wrap != nil {
		requireNonNull(f == nil)
		IteratorForEachRemaining(r.it, func(e any) { f(r.wrap(e)) })
		return
	}
	IteratorForEachRemaining(r.it, f)
}

// unmodifiableEntry is Collections.UnmodifiableEntrySet's entry: the
// entry itself, without setValue.
type unmodifiableEntry struct{ e MapEntry }

func (u *unmodifiableEntry) GetKey() any       { return u.e.GetKey() }
func (u *unmodifiableEntry) GetValue() any     { return u.e.GetValue() }
func (u *unmodifiableEntry) SetValue(any) any  { panic(unsupported()) }
func (u *unmodifiableEntry) Equals(o any) bool { return u.e.Equals(o) }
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
	out := u.Collection.ToArray()
	if u.wrap != nil {
		for i, e := range out {
			out[i] = u.wrap(e)
		}
	}
	return out
}
func (u *unmodifiableCollection) ForEach(f Consumer) {
	needFn(f == nil)
	for it := u.Iterator(); it.HasNext(); {
		f(it.Next())
	}
}
func (u *unmodifiableCollection) Stream() *Stream {
	if u.wrap == nil {
		return u.Collection.Stream()
	}
	return streamOfIterable(u)
}

// HashCode is Object's identity hash for an UnmodifiableCollection (it
// does not override hashCode) and the set's for an UnmodifiableSet.
func (u *unmodifiableCollection) HashCode() int32 {
	if u.class == unmodifiableColClass {
		return IdentityHashCode(u)
	}
	return u.Collection.HashCode()
}

func (u *unmodifiableCollection) Equals(o any) bool {
	if u.class == unmodifiableColClass {
		return Same(o, any(u))
	}
	return Same(o, any(u)) || u.Collection.Equals(o)
}

// CollectionsUnmodifiableSet is Collections.unmodifiableSet.
func CollectionsUnmodifiableSet(s Set) Set {
	if s == nil {
		panic(NewNullPointerException(NullString))
	}
	return &unmodifiableCollection{Collection: s, class: unmodifiableSetCls}
}

// CollectionsUnmodifiableCollection is
// Collections.unmodifiableCollection.
func CollectionsUnmodifiableCollection(c Collection) Collection {
	if c == nil {
		panic(NewNullPointerException(`Cannot invoke "java.util.Collection.getClass()" because "c" is null`))
	}
	if u, ok := c.(*unmodifiableCollection); ok && u.class == unmodifiableColClass {
		return u
	}
	return &unmodifiableCollection{Collection: c, class: unmodifiableColClass}
}

// unmodifiableMap is a read-only view of a map.
type unmodifiableMap struct{ Map }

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
	return &unmodifiableCollection{Collection: u.Map.KeySet(), class: unmodifiableSetCls}
}
func (u *unmodifiableMap) Values() Collection {
	return &unmodifiableCollection{Collection: u.Map.Values(), class: unmodifiableColClass}
}
func (u *unmodifiableMap) EntrySet() Set {
	return &unmodifiableCollection{Collection: u.Map.EntrySet(), class: unmodifiableSetCls, wrap: wrapEntry}
}
func (u *unmodifiableMap) Equals(o any) bool { return Same(o, any(u)) || u.Map.Equals(o) }

// CollectionsUnmodifiableMap is Collections.unmodifiableMap.
func CollectionsUnmodifiableMap(m Map) Map {
	if m == nil {
		panic(NewNullPointerException(NullString))
	}
	return &unmodifiableMap{Map: m}
}
