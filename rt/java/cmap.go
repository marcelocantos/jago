// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// java.util.concurrent.ConcurrentHashMap (🎯T36, D89): the table, its
// sizing and growth, tree bins, and the update methods. Iteration, the
// views and the entry type are in cmap_views.go.
//
// Clean-room. Sources used:
//
//   - the Javadoc of ConcurrentHashMap, Map and ConcurrentMap;
//   - the JSR-166 original of ConcurrentHashMap.java, which its header
//     dedicates to the public domain ("Written by Doug Lea with
//     assistance from members of JCP JSR-166 Expert Group and released
//     to the public domain, as explained at
//     http://creativecommons.org/publicdomain/zero/1.0/"), and which the
//     project page of Doug Lea's concurrency-interest repository
//     (gee.cs.oswego.edu/dl/concurrency-interest) states for all code in
//     java.util.concurrent. The copy read was the GitHub mirror of that
//     repository (kabutz/jsr166, src/main/java/util/concurrent/
//     ConcurrentHashMap.java); it carries no Oracle or GPL text;
//   - CLRS for the red-black tree (rotations, insertion and deletion fix-ups
//     are shared with the HashMap tree bins, hmap_tree.go);
//   - the JVM itself (JDK 21), measured with scripts/mapsprobe: table
//     length and sizing control after each put, the order of every bin
//     after each operation, and the NullPointerException messages.
//
// Not opened: OpenJDK's source (lib/src.zip and any .java of the JDK, on
// disk or online), GPL forks of it, and the Go file this one replaces.
//
// The rules that decide what a program sees:
//
//   - the table is a power of two and starts at the size the constructor
//     asks for (16 by default); a bin index is (n-1) & h, h the key's hash
//     code with its high half folded into the low (and the sign bit
//     cleared);
//   - a new node goes to the tail of its bin; the table doubles when the
//     count reaches ctl (0.75 of the table), and keeps doing so
//     while the count is still at or over it;
//   - a bin splits in two at a doubling: the run of nodes at the end of
//     the chain that all go the same way is reused as it is, and the
//     nodes before it are copied one by one on to the front of their new
//     chain, which reverses them;
//   - a bin that held 8 nodes when a ninth is added (a seventh when the
//     compute family or merge adds) becomes a tree bin, or, in a table
//     shorter than 64, doubles the table instead; a tree bin loses its
//     tree when a removal leaves it thin, and when a doubling leaves a
//     half of 6 or fewer;
//   - a tree bin keeps its nodes in a chain (new nodes at the front) for
//     iteration and in a red-black tree for lookup, ordered by hash, then
//     by compareTo for keys of one Comparable class, then by class name and
//     identity hash.
//
// Concurrency. Writers take m.writers for the whole of an update, so a
// function given to compute and merge runs with the map consistent and
// with no other writer; m.mu guards the table's contents and is held for
// writing only while a structure changes (never while a user function
// runs, so the function may read the map). Readers take m.mu for reading.
//
// A function that updates the map it is called from runs, as on the JVM,
// in the goroutine that holds m.writers: that goroutine is recognised, when
// it finds m.writers taken while a function runs, by having runFn of this
// map on its own stack (insideFn), and its nested update goes ahead without
// taking m.writers again, while every other goroutine waits. Nothing is
// noted when a function starts but a count, so a function that does not
// touch the map costs no more than it did. As on the JVM, the nested update throws
// IllegalStateException("Recursive update") when it reaches the bin that a
// computeIfAbsent or compute on an empty bin has reserved (checkBin), when
// it would double the table while such a bin is reserved (moveToNext), and,
// as for computeIfAbsent and compute that add a node to a chain, when the
// function has added one to that chain itself. Any other nested update goes
// ahead, and the update that called the function carries on from the links
// it found before, as the JDK's does; m.frames lists the functions running.

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	cmapMoved   int32 = -1 // hash of the node that stands in a slot of a table that has been replaced
	cmapTreeBin int32 = -2 // hash of the node that stands in a slot that holds a tree bin
)

var concurrentHashMapClass = jdkClass("java.util.concurrent.ConcurrentHashMap", KindClass)

// ConcurrentHashMap is java.util.concurrent.ConcurrentHashMap.
//
// A slot of the table is nil, the first node of a chain, a node of hash
// cmapTreeBin whose value is the bin's *cmapTree, or (in a table that
// has been replaced by a doubling, which only a walker that began before
// it can still see) a node of hash cmapMoved whose value is the table that
// replaced it.
type ConcurrentHashMap struct {
	Object
	writers sync.Mutex
	mu      sync.RWMutex
	// fnActive counts the user functions of the compute family that are
	// running (their goroutine holds writers); frames, only touched under
	// writers, lists them, outermost first.
	fnActive atomic.Int32
	frames   []cmapFrame
	table    []*hashNode
	count    int64
	// ctl is the length the first table will have (0: the default), and
	// once there is a table, the count at which it next doubles.
	ctl int32
	// the views, one of each, as handed out by keySet, values, entrySet.
	ks, vs, es *cmapView
}

// cmapFrame is a compute-family function in progress: the table and slot
// of its key, and whether the slot was empty (the JDK reserves such a slot).
type cmapFrame struct {
	tab      []*hashNode
	i        int
	reserved bool
}

func recursiveUpdate() Throwable {
	return NewIllegalStateException("Recursive update")
}

// cmapTree is a tree bin: its chain (the order iteration follows) and
// the root of the tree over the same nodes.
type cmapTree struct {
	first, root *hashNode
}

func newCMap() *ConcurrentHashMap {
	m := new(ConcurrentHashMap)
	m.SetSelf(m)
	return m
}

// NewConcurrentHashMap is new ConcurrentHashMap().
func NewConcurrentHashMap() Map { return newCMap() }

// NewConcurrentHashMapCap is new ConcurrentHashMap(capacity).
func NewConcurrentHashMapCap(n int32) Map { return NewConcurrentHashMapCapLoad(n, hashLoadFactor) }

// NewConcurrentHashMapCapLoad is new ConcurrentHashMap(capacity, loadFactor):
// a table of the smallest power of two over 1 + capacity/loadFactor.
func NewConcurrentHashMapCapLoad(n int32, load float32) Map {
	if !(load > 0) || n < 0 {
		panic(NewIllegalArgumentException(NullString))
	}
	if n < 1 {
		n = 1
	}
	size := 1.0 + float64(float32(n)/load)
	m := newCMap()
	if math.IsNaN(size) || size >= float64(hashMaxCapacity) {
		m.ctl = hashMaxCapacity
	} else {
		m.ctl = powerOfTwoAtLeast(int32(size))
	}
	return m
}

// NewConcurrentHashMapOf is new ConcurrentHashMap(map): a table of 16, made
// larger by putAll if the source calls for it.
func NewConcurrentHashMapOf(src Map) Map {
	m := newCMap()
	m.ctl = hashDefaultCapacity
	m.PutAll(src)
	return m
}

func (m *ConcurrentHashMap) Class_() *Class                           { return concurrentHashMapClass }
func (m *ConcurrentHashMap) As_ConcurrentHashMap() *ConcurrentHashMap { return m }

func cmapNPE() Throwable { return NewNullPointerException(NullString) }

// cmapSpread is the hash a key has in the table: its hashCode with the
// high half folded into the low, and the sign bit cleared.
func cmapSpread(h int32) int32 { return (h ^ int32(uint32(h)>>16)) & 0x7fffffff }

// cmapKeyHash is the hash of a key the caller dereferences at once: a null
// key fails with the message of the call on null.
func cmapKeyHash(key any) int32 {
	if key == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.hashCode()" because "key" is null`))
	}
	return cmapSpread(HashCode(key))
}

// lock and unlock bracket an update that calls no function of the user's.
// lock reports whether the update is nested in a function that the same
// goroutine is running for the map's own update, which already holds
// m.writers; unlock takes that report back.
func (m *ConcurrentHashMap) lock() (nested bool) {
	if !m.writers.TryLock() {
		if m.fnActive.Load() > 0 && m.insideFn() {
			nested = true
		} else {
			m.writers.Lock()
		}
	}
	m.mu.Lock()
	return nested
}

func (m *ConcurrentHashMap) unlock(nested bool) {
	m.mu.Unlock()
	if !nested {
		m.writers.Unlock()
	}
}

// checkBin is what an update does once it has found the slot i of tab: if a
// function is running that reserved this slot, the update throws.
func (m *ConcurrentHashMap) checkBin(tab []*hashNode, i int) {
	for k := range m.frames {
		if f := &m.frames[k]; f.reserved && f.i == i && sameTable(f.tab, tab) {
			panic(recursiveUpdate())
		}
	}
}

// runFn runs a user function. It is its own frame, never inlined, and
// keeps m live across the call so that a stack trace prints m's address
// as its first argument: insideFn reads that.
//
//go:noinline
func (m *ConcurrentHashMap) runFn(g func() any) any {
	v := g()
	runtime.KeepAlive(m)
	return v
}

// insideFn reports whether the calling goroutine is running a function that
// this map's compute family called (so that it holds m.writers). Go gives a
// goroutine no identity, so it looks at the goroutine's own stack trace for
// a runFn frame whose receiver is m. This is the slow path of a contended
// update while such a function runs.
func (m *ConcurrentHashMap) insideFn() bool {
	buf := make([]byte, 4096)
	for {
		n := runtime.Stack(buf, false)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	want := fmt.Sprintf("0x%x", uintptr(unsafe.Pointer(m)))
	const frame = "(*ConcurrentHashMap).runFn("
	for _, line := range strings.Split(string(buf), "\n") {
		i := strings.Index(line, frame)
		if i < 0 {
			continue
		}
		arg, _, _ := strings.Cut(line[i+len(frame):], ",")
		arg, _, _ = strings.Cut(arg, ")")
		if strings.TrimSuffix(arg, "?") == want {
			return true
		}
	}
	return false
}

func sameTable(a, b []*hashNode) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// --- size ---

func (m *ConcurrentHashMap) Size() int32 {
	m.mu.RLock()
	n := m.count
	m.mu.RUnlock()
	switch {
	case n < 0:
		return 0
	case n > math.MaxInt32:
		return math.MaxInt32
	}
	return int32(n)
}

// MappingCount is mappingCount().
func (m *ConcurrentHashMap) MappingCount() int64 {
	m.mu.RLock()
	n := m.count
	m.mu.RUnlock()
	return max(n, 0)
}

func (m *ConcurrentHashMap) IsEmpty() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.count <= 0
}

// --- lookup ---

// cmapFind is the node of key (hash h) in tab, following the table that
// replaced one.
func cmapFind(tab []*hashNode, h int32, key any) *hashNode {
	for {
		n := len(tab)
		if n == 0 {
			return nil
		}
		e := tab[int(h)&(n-1)]
		if e == nil {
			return nil
		}
		if e.hash < 0 {
			if e.hash == cmapMoved {
				tab = e.value.([]*hashNode)
				continue
			}
			return findInTree(e.value.(*cmapTree).root, h, key, nil, false)
		}
		for ; e != nil; e = e.next {
			if e.hash == h && keysMatch(key, e.key) {
				return e
			}
		}
		return nil
	}
}

func (m *ConcurrentHashMap) Get(key any) any {
	h := cmapKeyHash(key)
	m.mu.RLock()
	defer m.mu.RUnlock()
	if p := cmapFind(m.table, h, key); p != nil {
		return p.value
	}
	return nil
}

func (m *ConcurrentHashMap) ContainsKey(key any) bool { return m.Get(key) != nil }

func (m *ConcurrentHashMap) GetOrDefault(key, def any) any {
	if v := m.Get(key); v != nil {
		return v
	}
	return def
}

func (m *ConcurrentHashMap) ContainsValue(value any) bool {
	if value == nil {
		panic(cmapNPE())
	}
	found := false
	m.walk(func(_, v any) bool {
		found = valueMatches(value, v)
		return !found
	})
	return found
}

// Contains is contains(value), the legacy name of containsValue.
func (m *ConcurrentHashMap) Contains(value any) bool { return m.ContainsValue(value) }

// --- table ---

func (m *ConcurrentHashMap) allocTable() {
	n := m.ctl
	if n <= 0 {
		n = hashDefaultCapacity
	}
	m.table = make([]*hashNode, n)
	m.ctl = n - n>>2
}

// makeRoomFor makes room for size mappings: it creates the table, or
// doubles it until it is at least 1.5 * size + 1 long (rounded up to a
// power of two) or ctl has reached that.
func (m *ConcurrentHashMap) makeRoomFor(size int32) {
	var c int32
	if size >= hashMaxCapacity>>1 {
		c = hashMaxCapacity
	} else {
		c = powerOfTwoAtLeast(size + size>>1 + 1)
	}
	for {
		sc := m.ctl
		n := int32(len(m.table))
		switch {
		case n == 0:
			n = max(sc, c)
			m.table = make([]*hashNode, n)
			m.ctl = n - n>>2
		case c <= sc || n >= hashMaxCapacity:
			return
		default:
			m.moveToNext()
		}
	}
}

// adjustCount adds x to the count and, unless check is negative, doubles the
// table while the count is at or over ctl.
func (m *ConcurrentHashMap) adjustCount(x int64, check int) {
	m.count += x
	if check < 0 {
		return
	}
	for m.table != nil && m.count >= int64(m.ctl) && len(m.table) < hashMaxCapacity {
		m.moveToNext()
	}
}

// moveToNext moves every bin to a table twice as long. The old table is left
// with forwarding nodes, which a walker that began on it follows.
func (m *ConcurrentHashMap) moveToNext() {
	tab := m.table
	for k := range m.frames {
		if f := &m.frames[k]; f.reserved && sameTable(f.tab, tab) {
			// The JDK throws on reaching the reserved slot, having moved
			// the slots above it; this throws before moving any.
			panic(recursiveUpdate())
		}
	}
	n := len(tab)
	next := make([]*hashNode, n<<1)
	fwd := &hashNode{hash: cmapMoved, value: next}
	for i := n - 1; i >= 0; i-- {
		switch f := tab[i]; {
		case f == nil:
		case f.hash >= 0:
			next[i], next[i+n] = splitChain(f, int32(n))
		default:
			next[i], next[i+n] = splitTreeBin(f, int32(n))
		}
		tab[i] = fwd
	}
	m.table = next
	m.ctl = int32(n<<1) - int32(n>>1)
}

// splitChain divides the chain f between the low and high bins of a
// doubling from n slots. The nodes at its end that go the same way are
// kept as they are; the ones before are copied, each on to the front of
// its list.
func splitChain(f *hashNode, n int32) (lo, hi *hashNode) {
	run := f.hash & n
	runStart := f
	for p := f.next; p != nil; p = p.next {
		if b := p.hash & n; b != run {
			run, runStart = b, p
		}
	}
	if run == 0 {
		lo = runStart
	} else {
		hi = runStart
	}
	for p := f; p != runStart; p = p.next {
		c := &hashNode{hash: p.hash, key: p.key, value: p.value}
		if p.hash&n == 0 {
			c.next, lo = lo, c
		} else {
			c.next, hi = hi, c
		}
	}
	return lo, hi
}

// splitTreeBin divides a tree bin the same way, keeping the order of its
// chain; a half of 6 or fewer becomes a plain chain, a larger half is a
// new tree bin, or the old one if the other half is empty.
func splitTreeBin(slot *hashNode, n int32) (lo, hi *hashNode) {
	t := slot.value.(*cmapTree)
	var lh, lt, hh, ht *hashNode
	lc, hc := 0, 0
	for e := t.first; e != nil; e = e.next {
		p := newExtNode(e.hash, e.key, e.value)
		p.tree = true
		if e.hash&n == 0 {
			if p.ext.prev = lt; lt == nil {
				lh = p
			} else {
				lt.next = p
			}
			lt = p
			lc++
		} else {
			if p.ext.prev = ht; ht == nil {
				hh = p
			} else {
				ht.next = p
			}
			ht = p
			hc++
		}
	}
	switch {
	case lc <= untreeifyThreshold:
		lo = cmapToChain(lh)
	case hc != 0:
		lo = newCMapTreeBin(lh)
	default:
		lo = slot
	}
	switch {
	case hc <= untreeifyThreshold:
		hi = cmapToChain(hh)
	case lc != 0:
		hi = newCMapTreeBin(hh)
	default:
		hi = slot
	}
	return lo, hi
}

// cmapToChain is a chain of plain nodes in place of a chain of tree nodes.
func cmapToChain(first *hashNode) *hashNode {
	var hd, tl *hashNode
	for q := first; q != nil; q = q.next {
		p := &hashNode{hash: q.hash, key: q.key, value: q.value}
		if tl == nil {
			hd = p
		} else {
			tl.next = p
		}
		tl = p
	}
	return hd
}

// newCMapTreeBin is the slot node of a tree bin over the chain of tree
// nodes that starts at first.
func newCMapTreeBin(first *hashNode) *hashNode {
	return &hashNode{hash: cmapTreeBin, value: &cmapTree{first: first, root: treeFromChain(first)}}
}

// toTreeBin turns the chain in slot i of tab into a tree bin, or, when
// the table is shorter than 64 slots, doubles the table instead.
func (m *ConcurrentHashMap) toTreeBin(tab []*hashNode, i int) {
	if len(tab) < minTreeifyCapacity {
		m.makeRoomFor(int32(len(tab)) << 1)
		return
	}
	b := tab[i]
	if b == nil || b.hash < 0 {
		return
	}
	var hd, tl *hashNode
	for e := b; e != nil; e = e.next {
		p := newExtNode(e.hash, e.key, e.value)
		p.tree, p.ext.prev = true, tl
		if tl == nil {
			hd = p
		} else {
			tl.next = p
		}
		tl = p
	}
	tab[i] = newCMapTreeBin(hd)
}

// put finds or adds the key in the tree bin: the node that is there, or
// nil after adding one at the front of the chain.
func (t *cmapTree) put(h int32, k, v any) *hashNode {
	kc, kcKnown, searched := (*Class)(nil), false, false
	p := t.root
	for {
		if p == nil {
			n := newExtNode(h, k, v)
			n.tree = true
			t.first, t.root = n, n
			return nil
		}
		var dir int32
		switch {
		case p.hash > h:
			dir = -1
		case p.hash < h:
			dir = 1
		case keysMatch(k, p.key):
			return p
		default:
			if !kcKnown {
				kc, kcKnown = selfComparableClass(k), true
			}
			if kc != nil {
				dir = compareSameClass(kc, k, p.key)
			}
			if dir == 0 {
				if !searched {
					searched = true
					if q := findInTree(p.ext.left, h, k, kc, kcKnown); q != nil {
						return q
					}
					if q := findInTree(p.ext.right, h, k, kc, kcKnown); q != nil {
						return q
					}
				}
				dir = breakTie(k, p.key)
			}
		}
		par := p
		if dir <= 0 {
			p = p.ext.left
		} else {
			p = p.ext.right
		}
		if p != nil {
			continue
		}
		f := t.first
		x := newExtNode(h, k, v)
		x.tree, x.next, x.ext.parent = true, f, par
		t.first = x
		if f != nil {
			f.ext.prev = x
		}
		if dir <= 0 {
			par.ext.left = x
		} else {
			par.ext.right = x
		}
		t.root = fixAfterInsert(t.root, x)
		return nil
	}
}

// remove takes node p out of the bin. It reports true, leaving the tree
// as it was, when what is left is too thin to be a tree: the caller then
// replaces the bin by its chain.
func (t *cmapTree) remove(p *hashNode) bool {
	succ, pred := p.next, p.ext.prev
	if pred == nil {
		t.first = succ
	} else {
		pred.next = succ
	}
	if succ != nil {
		succ.ext.prev = pred
	}
	if t.first == nil {
		t.root = nil
		return true
	}
	if r := t.root; r == nil || r.ext.right == nil || r.ext.left == nil || r.ext.left.ext.left == nil {
		return true
	}
	t.root = deleteFromTree(t.root, p)
	return false
}

// --- put ---

func (m *ConcurrentHashMap) storeEntry(key, value any, onlyIfAbsent bool) any {
	if key == nil || value == nil {
		panic(cmapNPE())
	}
	h := cmapSpread(HashCode(key))
	nested := m.lock()
	defer m.unlock(nested)
	binCount := 0
	for {
		tab := m.table
		n := len(tab)
		if n == 0 {
			m.allocTable()
			continue
		}
		i := int(h) & (n - 1)
		if len(m.frames) > 0 {
			m.checkBin(tab, i)
		}
		f := tab[i]
		if f == nil {
			tab[i] = &hashNode{hash: h, key: key, value: value}
			break
		}
		var old any
		if f.hash >= 0 {
			binCount = 1
			for e := f; ; binCount++ {
				if e.hash == h && keysMatch(key, e.key) {
					old = e.value
					if !onlyIfAbsent {
						e.value = value
					}
					break
				}
				pred := e
				if e = e.next; e == nil {
					pred.next = &hashNode{hash: h, key: key, value: value}
					break
				}
			}
		} else {
			binCount = 2
			if p := f.value.(*cmapTree).put(h, key, value); p != nil {
				old = p.value
				if !onlyIfAbsent {
					p.value = value
				}
			}
		}
		if binCount >= binTreeLen {
			m.toTreeBin(tab, i)
		}
		if old != nil {
			return old
		}
		break
	}
	m.adjustCount(1, binCount)
	return nil
}

func (m *ConcurrentHashMap) Put(key, value any) any         { return m.storeEntry(key, value, false) }
func (m *ConcurrentHashMap) PutIfAbsent(key, value any) any { return m.storeEntry(key, value, true) }

func (m *ConcurrentHashMap) presize(size int32) {
	nested := m.lock()
	defer m.unlock(nested)
	m.makeRoomFor(size)
}

func (m *ConcurrentHashMap) PutAll(src Map) {
	if src == nil {
		panic(nullMapArg())
	}
	m.presize(src.Size())
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.storeEntry(e.GetKey(), e.GetValue(), false)
	}
}

// --- remove and replace ---

// swapOrRemove is the one method behind remove and replace: the node of key
// takes value (or goes, when value is nil), provided cv is nil or matches
// the node's value. It returns the value the node had, or nil if there was
// no change.
func (m *ConcurrentHashMap) swapOrRemove(h int32, key, value, cv any) any {
	nested := m.lock()
	defer m.unlock(nested)
	tab := m.table
	n := len(tab)
	if n == 0 {
		return nil
	}
	i := int(h) & (n - 1)
	if len(m.frames) > 0 {
		m.checkBin(tab, i)
	}
	f := tab[i]
	if f == nil {
		return nil
	}
	var old any
	if f.hash >= 0 {
		var pred *hashNode
		for e := f; e != nil; pred, e = e, e.next {
			if e.hash != h || !keysMatch(key, e.key) {
				continue
			}
			if ev := e.value; cv == nil || valueMatches(cv, ev) {
				old = ev
				switch {
				case value != nil:
					e.value = value
				case pred != nil:
					pred.next = e.next
				default:
					tab[i] = e.next
				}
			}
			break
		}
	} else {
		t := f.value.(*cmapTree)
		if p := findInTree(t.root, h, key, nil, false); p != nil {
			if pv := p.value; cv == nil || valueMatches(cv, pv) {
				old = pv
				if value != nil {
					p.value = value
				} else if t.remove(p) {
					tab[i] = cmapToChain(t.first)
				}
			}
		}
	}
	if old != nil && value == nil {
		m.adjustCount(-1, -1)
	}
	return old
}

func (m *ConcurrentHashMap) Remove(key any) any {
	return m.swapOrRemove(cmapKeyHash(key), key, nil, nil)
}

func (m *ConcurrentHashMap) RemoveEntry(key, value any) bool {
	if key == nil {
		panic(cmapNPE())
	}
	return value != nil && m.swapOrRemove(cmapSpread(HashCode(key)), key, nil, value) != nil
}

func (m *ConcurrentHashMap) Replace(key, value any) any {
	if key == nil || value == nil {
		panic(cmapNPE())
	}
	return m.swapOrRemove(cmapSpread(HashCode(key)), key, value, nil)
}

// ReplaceEntry is replace(key, oldValue, newValue).
func (m *ConcurrentHashMap) ReplaceEntry(key, old, value any) bool {
	if key == nil || old == nil || value == nil {
		panic(cmapNPE())
	}
	return m.swapOrRemove(cmapSpread(HashCode(key)), key, value, old) != nil
}

func (m *ConcurrentHashMap) Clear() {
	nested := m.lock()
	defer m.unlock(nested)
	delta := int64(0)
	for i, f := range m.table {
		if f == nil {
			continue
		}
		p := f
		if f.hash < 0 {
			p = f.value.(*cmapTree).first
		}
		for ; p != nil; p = p.next {
			delta--
		}
		m.table[i] = nil
	}
	if delta != 0 {
		m.adjustCount(delta, -1)
	}
}

// --- the compute family ---
//
// Each runs its user function with m.mu released (only m.writers held), so
// that the function can read the map, and finds the bin again afterwards:
// no writer but this one can have changed it.

// cmapLocker holds m.writers for an update and m.mu except while a user
// function runs; locked says whether m.mu is held, for the deferred end.
// nested is set for an update that a function of another update (the
// same goroutine's) is running: that one holds m.writers.
type cmapLocker struct {
	m      *ConcurrentHashMap
	locked bool
	nested bool
}

func (m *ConcurrentHashMap) begin() *cmapLocker {
	nested := m.lock()
	return &cmapLocker{m: m, locked: true, nested: nested}
}

func (l *cmapLocker) end() {
	if l.locked {
		l.m.mu.Unlock()
	}
	if !l.nested {
		l.m.writers.Unlock()
	}
}

// call runs g (a user function) for the key whose slot is i of tab, with
// m.mu released.
func (l *cmapLocker) call(tab []*hashNode, i int, g func() any) any {
	m := l.m
	m.frames = append(m.frames, cmapFrame{tab: tab, i: i, reserved: tab[i] == nil})
	m.fnActive.Add(1)
	m.mu.Unlock()
	l.locked = false
	defer func() {
		m.mu.Lock()
		l.locked = true
		m.fnActive.Add(-1)
		m.frames = m.frames[:len(m.frames)-1]
	}()
	return m.runFn(g)
}

// unlinkFrom takes e (whose predecessor is pred, or nil) out of the chain
// of slot i.
func unlinkFrom(tab []*hashNode, i int, pred, e *hashNode) {
	if pred != nil {
		pred.next = e.next
	} else {
		tab[i] = e.next
	}
}

func (m *ConcurrentHashMap) ComputeIfAbsent(key any, f Function) any {
	if key == nil || f == nil {
		panic(cmapNPE())
	}
	h := cmapSpread(HashCode(key))
	l := m.begin()
	defer l.end()
	var val any
	binCount := 0
	added := false
	for {
		tab := m.table
		n := len(tab)
		if n == 0 {
			m.allocTable()
			continue
		}
		i := int(h) & (n - 1)
		if len(m.frames) > 0 {
			m.checkBin(tab, i)
		}
		first := tab[i]
		if first == nil {
			binCount = 1
			val = l.call(tab, i, func() any { return f(key) })
			if val != nil {
				tab[i] = &hashNode{hash: h, key: key, value: val}
			}
			break
		}
		if first.hash >= 0 {
			binCount = 1
			for e := first; ; binCount++ {
				if e.hash == h && keysMatch(key, e.key) {
					val = e.value
					break
				}
				pred := e
				if e = e.next; e == nil {
					if val = l.call(tab, i, func() any { return f(key) }); val != nil {
						if pred.next != nil {
							panic(recursiveUpdate())
						}
						added = true
						pred.next = &hashNode{hash: h, key: key, value: val}
					}
					break
				}
			}
		} else {
			binCount = 2
			t := first.value.(*cmapTree)
			if p := findInTree(t.root, h, key, nil, false); p != nil {
				val = p.value
			} else if val = l.call(tab, i, func() any { return f(key) }); val != nil {
				added = true
				t.put(h, key, val)
			}
		}
		if binCount >= binTreeLen {
			m.toTreeBin(tab, i)
		}
		if !added {
			return val
		}
		break
	}
	if val != nil {
		m.adjustCount(1, binCount)
	}
	return val
}

func (m *ConcurrentHashMap) ComputeIfPresent(key any, f BiFunction) any {
	if key == nil || f == nil {
		panic(cmapNPE())
	}
	h := cmapSpread(HashCode(key))
	l := m.begin()
	defer l.end()
	var val any
	delta := 0
	binCount := 0
	for {
		tab := m.table
		n := len(tab)
		if n == 0 {
			m.allocTable()
			continue
		}
		i := int(h) & (n - 1)
		if len(m.frames) > 0 {
			m.checkBin(tab, i)
		}
		first := tab[i]
		if first == nil {
			break
		}
		if first.hash >= 0 {
			binCount = 1
			var pred *hashNode
			for e := first; ; binCount++ {
				if e.hash == h && keysMatch(key, e.key) {
					old := e.value
					val = l.call(tab, i, func() any { return f(key, old) })
					if val != nil {
						e.value = val
					} else {
						delta = -1
						unlinkFrom(tab, i, pred, e)
					}
					break
				}
				pred = e
				if e = e.next; e == nil {
					break
				}
			}
		} else {
			binCount = 2
			t := first.value.(*cmapTree)
			if p := findInTree(t.root, h, key, nil, false); p != nil {
				old := p.value
				val = l.call(tab, i, func() any { return f(key, old) })
				if val != nil {
					p.value = val
				} else {
					delta = -1
					if t.remove(p) {
						tab[i] = cmapToChain(t.first)
					}
				}
			}
		}
		if binCount != 0 {
			break
		}
	}
	if delta != 0 {
		m.adjustCount(int64(delta), binCount)
	}
	return val
}

func (m *ConcurrentHashMap) Compute(key any, f BiFunction) any {
	if key == nil || f == nil {
		panic(cmapNPE())
	}
	h := cmapSpread(HashCode(key))
	l := m.begin()
	defer l.end()
	var val any
	delta := 0
	binCount := 0
	for {
		tab := m.table
		n := len(tab)
		if n == 0 {
			m.allocTable()
			continue
		}
		i := int(h) & (n - 1)
		if len(m.frames) > 0 {
			m.checkBin(tab, i)
		}
		first := tab[i]
		if first == nil {
			binCount = 1
			val = l.call(tab, i, func() any { return f(key, nil) })
			if val != nil {
				delta = 1
				tab[i] = &hashNode{hash: h, key: key, value: val}
			}
			break
		}
		if first.hash >= 0 {
			binCount = 1
			var pred *hashNode
			for e := first; ; binCount++ {
				if e.hash == h && keysMatch(key, e.key) {
					old := e.value
					val = l.call(tab, i, func() any { return f(key, old) })
					if val != nil {
						e.value = val
					} else {
						delta = -1
						unlinkFrom(tab, i, pred, e)
					}
					break
				}
				pred = e
				if e = e.next; e == nil {
					if val = l.call(tab, i, func() any { return f(key, nil) }); val != nil {
						if pred.next != nil {
							panic(recursiveUpdate())
						}
						delta = 1
						pred.next = &hashNode{hash: h, key: key, value: val}
					}
					break
				}
			}
		} else {
			binCount = 1
			t := first.value.(*cmapTree)
			p := findInTree(t.root, h, key, nil, false)
			var pv any
			if p != nil {
				pv = p.value
			}
			val = l.call(tab, i, func() any { return f(key, pv) })
			switch {
			case val != nil && p != nil:
				p.value = val
			case val != nil:
				delta = 1
				t.put(h, key, val)
			case p != nil:
				delta = -1
				if t.remove(p) {
					tab[i] = cmapToChain(t.first)
				}
			}
		}
		if binCount >= binTreeLen {
			m.toTreeBin(tab, i)
		}
		break
	}
	if delta != 0 {
		m.adjustCount(int64(delta), binCount)
	}
	return val
}

func (m *ConcurrentHashMap) Merge(key, value any, f BiFunction) any {
	if key == nil || value == nil || f == nil {
		panic(cmapNPE())
	}
	h := cmapSpread(HashCode(key))
	l := m.begin()
	defer l.end()
	var val any
	delta := 0
	binCount := 0
	for {
		tab := m.table
		n := len(tab)
		if n == 0 {
			m.allocTable()
			continue
		}
		i := int(h) & (n - 1)
		if len(m.frames) > 0 {
			m.checkBin(tab, i)
		}
		first := tab[i]
		if first == nil {
			tab[i] = &hashNode{hash: h, key: key, value: value}
			delta, val = 1, value
			break
		}
		if first.hash >= 0 {
			binCount = 1
			var pred *hashNode
			for e := first; ; binCount++ {
				if e.hash == h && keysMatch(key, e.key) {
					old := e.value
					val = l.call(tab, i, func() any { return f(old, value) })
					if val != nil {
						e.value = val
					} else {
						delta = -1
						unlinkFrom(tab, i, pred, e)
					}
					break
				}
				pred = e
				if e = e.next; e == nil {
					delta, val = 1, value
					pred.next = &hashNode{hash: h, key: key, value: value}
					break
				}
			}
		} else {
			binCount = 2
			t := first.value.(*cmapTree)
			p := findInTree(t.root, h, key, nil, false)
			val = value
			if p != nil {
				old := p.value
				val = l.call(tab, i, func() any { return f(old, value) })
			}
			switch {
			case val != nil && p != nil:
				p.value = val
			case val != nil:
				delta = 1
				t.put(h, key, val)
			case p != nil:
				delta = -1
				if t.remove(p) {
					tab[i] = cmapToChain(t.first)
				}
			}
		}
		if binCount >= binTreeLen {
			m.toTreeBin(tab, i)
		}
		break
	}
	if delta != 0 {
		m.adjustCount(int64(delta), binCount)
	}
	return val
}

// --- bulk methods ---

func (m *ConcurrentHashMap) ForEach(f BiConsumer) {
	needFn(f == nil)
	m.walk(func(k, v any) bool {
		f(k, v)
		return true
	})
}

func (m *ConcurrentHashMap) ReplaceAll(f BiFunction) {
	needFn(f == nil)
	m.walk(func(key, old any) bool {
		for {
			v := f(key, old)
			if v == nil {
				panic(cmapNPE())
			}
			if m.swapOrRemove(cmapSpread(HashCode(key)), key, v, old) != nil {
				return true
			}
			if old = m.Get(key); old == nil {
				return true
			}
		}
	})
}

func (m *ConcurrentHashMap) Equals(o any) bool {
	if Same(o, any(m)) {
		return true
	}
	other, ok := o.(Map)
	if !ok {
		return false
	}
	same := true
	m.walk(func(k, v any) bool {
		w := other.Get(k)
		same = w != nil && (Same(w, v) || Equals(w, v))
		return same
	})
	if !same {
		return false
	}
	for it := other.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		mk, mv := e.GetKey(), e.GetValue()
		if mk == nil || mv == nil {
			return false
		}
		v := m.Get(mk)
		if v == nil || !(Same(mv, v) || Equals(mv, v)) {
			return false
		}
	}
	return true
}

func (m *ConcurrentHashMap) HashCode() int32 {
	var h int32
	m.walk(func(k, v any) bool {
		h += HashCode(k) ^ HashCode(v)
		return true
	})
	return h
}

func (m *ConcurrentHashMap) ToString() string {
	var sb strings.Builder
	sb.WriteByte('{')
	first := true
	m.walk(func(k, v any) bool {
		if !first {
			sb.WriteString(", ")
		}
		first = false
		if Same(k, any(m)) {
			sb.WriteString("(this Map)")
		} else {
			sb.WriteString(Str(k))
		}
		sb.WriteByte('=')
		if Same(v, any(m)) {
			sb.WriteString("(this Map)")
		} else {
			sb.WriteString(Str(v))
		}
		return true
	})
	sb.WriteByte('}')
	return canonical(sb.String())
}
