// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
)

// ConcurrentHashMap is java.util.concurrent.ConcurrentHashMap. Its
// iteration order is the JDK's: the table is sized, grown and split
// as the JDK's is (which differs from HashMap's in when it grows and
// in the order of a bin after a split), new nodes go to the tail of
// their bin, and iteration walks the table. Tree bins are not
// reproduced: nine or more keys in one bin of a table of 64 or more
// may iterate in another order than on the JVM.
//
// Writers are serialised by one lock held across the functions given
// to compute, computeIfAbsent, computeIfPresent and merge, which makes
// those atomic; readers take only a short lock on the table, so a
// function may read the map it is updating. A function that updates
// the same map deadlocks (the JDK throws IllegalStateException or
// livelocks).
type ConcurrentHashMap struct {
	Object
	writers sync.Mutex
	mu      sync.RWMutex
	table   []*chmNode
	size    int32
	// sizeCtl is the size at which the table grows next, or, before
	// the table exists, its initial capacity (0: the default).
	sizeCtl int32
}

type chmNode struct {
	hash     int32
	key, val any
	next     *chmNode
}

var concurrentHashMapClass = jdkClass("java.util.concurrent.ConcurrentHashMap", KindClass)

// NewConcurrentHashMap is `new ConcurrentHashMap<>()`.
func NewConcurrentHashMap() Map {
	m := &ConcurrentHashMap{}
	m.SetSelf(m)
	return m
}

// NewConcurrentHashMapCap is `new ConcurrentHashMap<>(int)`.
func NewConcurrentHashMapCap(n int32) Map { return NewConcurrentHashMapCapLoad(n, hashLoadFactor) }

// NewConcurrentHashMapCapLoad is `new ConcurrentHashMap<>(int, float)`
// (and the three-argument form: the concurrency level only sets a
// floor for the capacity, which callers pass as n).
func NewConcurrentHashMapCapLoad(n int32, load float32) Map {
	if !(load > 0) || n < 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	m := NewConcurrentHashMap().(*ConcurrentHashMap)
	if n < 1 {
		n = 1
	}
	size := int64(1.0 + float64(float32(int64(n))/load))
	if size >= hashMaxCapacity {
		m.sizeCtl = hashMaxCapacity
	} else {
		m.sizeCtl = tableSizeFor(int32(size))
	}
	return m
}

// NewConcurrentHashMapOf is `new ConcurrentHashMap<>(Map)`.
func NewConcurrentHashMapOf(src Map) Map {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	m := NewConcurrentHashMap().(*ConcurrentHashMap)
	m.sizeCtl = hashDefaultCapacity
	m.PutAll(src)
	return m
}

func (m *ConcurrentHashMap) Class_() *Class                           { return concurrentHashMapClass }
func (m *ConcurrentHashMap) As_ConcurrentHashMap() *ConcurrentHashMap { return m }

func chmSpread(h int32) int32 { return (h ^ int32(uint32(h)>>16)) & 0x7fffffff }

func chmKey(k any) any {
	if k == nil {
		panic(NewNullPointerException(NullString))
	}
	return k
}

func (m *ConcurrentHashMap) Size() int32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.size
}

// MappingCount is mappingCount().
func (m *ConcurrentHashMap) MappingCount() int64 { return int64(m.Size()) }

func (m *ConcurrentHashMap) IsEmpty() bool { return m.Size() == 0 }

// find returns the node for a key. The table lock is held.
func (m *ConcurrentHashMap) find(key any, h int32) *chmNode {
	if len(m.table) == 0 {
		return nil
	}
	for e := m.table[int(h)&(len(m.table)-1)]; e != nil; e = e.next {
		if e.hash == h && (Same(e.key, key) || Equals(key, e.key)) {
			return e
		}
	}
	return nil
}

func (m *ConcurrentHashMap) Get(key any) any {
	h := chmSpread(HashCode(chmKey(key)))
	m.mu.RLock()
	defer m.mu.RUnlock()
	if e := m.find(key, h); e != nil {
		return e.val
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

func (m *ConcurrentHashMap) ContainsValue(v any) bool {
	if v == nil {
		panic(NewNullPointerException(NullString))
	}
	for _, e := range m.snapshot() {
		if Same(e.val, v) || Equals(v, e.val) {
			return true
		}
	}
	return false
}

// Contains is the legacy contains(Object): containsValue.
func (m *ConcurrentHashMap) Contains(v any) bool { return m.ContainsValue(v) }

// initTable creates the table. Both locks are held.
func (m *ConcurrentHashMap) initTable() {
	n := m.sizeCtl
	if n <= 0 {
		n = hashDefaultCapacity
	}
	m.table = make([]*chmNode, n)
	m.sizeCtl = n - n>>2
}

// transfer doubles the table. A bin is split in two; the nodes after
// the last change of destination keep their order and the ones before
// it are prepended, as the JDK does.
func (m *ConcurrentHashMap) transfer() {
	old := m.table
	n := len(old)
	next := make([]*chmNode, n*2)
	for i, f := range old {
		if f == nil {
			continue
		}
		runBit := int(f.hash) & n
		lastRun := f
		for p := f.next; p != nil; p = p.next {
			if b := int(p.hash) & n; b != runBit {
				runBit, lastRun = b, p
			}
		}
		var ln, hn *chmNode
		if runBit == 0 {
			ln = lastRun
		} else {
			hn = lastRun
		}
		for p := f; p != lastRun; p = p.next {
			if int(p.hash)&n == 0 {
				ln = &chmNode{hash: p.hash, key: p.key, val: p.val, next: ln}
			} else {
				hn = &chmNode{hash: p.hash, key: p.key, val: p.val, next: hn}
			}
		}
		next[i], next[i+n] = ln, hn
	}
	m.table = next
	m.sizeCtl = int32(n<<1) - int32(n>>1)
}

// addCount adjusts the size and, when check >= 0, grows the table
// while the size has reached the threshold. Both locks are held.
func (m *ConcurrentHashMap) addCount(delta int32, check int) {
	m.size += delta
	if check < 0 {
		return
	}
	for m.size >= m.sizeCtl && m.table != nil && len(m.table) < hashMaxCapacity {
		m.transfer()
	}
}

// tryPresize makes room for size mappings, as putAll and a long bin
// do. Both locks are held.
func (m *ConcurrentHashMap) tryPresize(size int32) {
	c := int32(hashMaxCapacity)
	if size < hashMaxCapacity>>1 {
		c = tableSizeFor(size + size>>1 + 1)
	}
	for {
		sc := m.sizeCtl
		switch {
		case len(m.table) == 0:
			n := c
			if sc > c {
				n = sc
			}
			m.table = make([]*chmNode, n)
			m.sizeCtl = n - n>>2
		case c <= sc || len(m.table) >= hashMaxCapacity:
			return
		default:
			m.transfer()
		}
	}
}

// afterBin does what the JDK does after working in a bin: a bin of
// eight or more nodes makes a table smaller than 64 grow.
func (m *ConcurrentHashMap) afterBin(binCount int) {
	if binCount >= treeifyThreshold && len(m.table) < 64 {
		m.tryPresize(int32(len(m.table)) << 1)
	}
}

func (m *ConcurrentHashMap) putVal(key, value any, onlyIfAbsent bool) any {
	if key == nil || value == nil {
		panic(NewNullPointerException(NullString))
	}
	h := chmSpread(HashCode(key))
	m.writers.Lock()
	defer m.writers.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.table) == 0 {
		m.initTable()
	}
	i := int(h) & (len(m.table) - 1)
	f := m.table[i]
	binCount := 0
	if f == nil {
		m.table[i] = &chmNode{hash: h, key: key, val: value}
	} else {
		var old any
		binCount = 1
		for e := f; ; binCount++ {
			if e.hash == h && (Same(e.key, key) || Equals(key, e.key)) {
				old = e.val
				if !onlyIfAbsent {
					e.val = value
				}
				break
			}
			if e.next == nil {
				e.next = &chmNode{hash: h, key: key, val: value}
				break
			}
			e = e.next
		}
		m.afterBin(binCount)
		if old != nil {
			return old
		}
	}
	m.addCount(1, binCount)
	return nil
}

func (m *ConcurrentHashMap) Put(key, value any) any         { return m.putVal(key, value, false) }
func (m *ConcurrentHashMap) PutIfAbsent(key, value any) any { return m.putVal(key, value, true) }

func (m *ConcurrentHashMap) PutAll(src Map) {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	m.writers.Lock()
	m.mu.Lock()
	m.tryPresize(src.Size())
	m.mu.Unlock()
	m.writers.Unlock()
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.putVal(e.GetKey(), e.GetValue(), false)
	}
}

// replaceNode is the JDK's: it replaces the value of key with value
// (removing the mapping when value is nil), only if the current value
// equals cv when cv is not nil. It returns the previous value.
func (m *ConcurrentHashMap) replaceNode(key, value, cv any) any {
	h := chmSpread(HashCode(chmKey(key)))
	m.writers.Lock()
	defer m.writers.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.table) == 0 {
		return nil
	}
	i := int(h) & (len(m.table) - 1)
	var pred *chmNode
	for e := m.table[i]; e != nil; pred, e = e, e.next {
		if e.hash != h || !(Same(e.key, key) || Equals(key, e.key)) {
			continue
		}
		old := e.val
		if cv != nil && !(Same(cv, old) || Equals(cv, old)) {
			return nil
		}
		switch {
		case value != nil:
			e.val = value
		case pred != nil:
			pred.next = e.next
			m.addCount(-1, -1)
		default:
			m.table[i] = e.next
			m.addCount(-1, -1)
		}
		return old
	}
	return nil
}

func (m *ConcurrentHashMap) Remove(key any) any { return m.replaceNode(key, nil, nil) }

func (m *ConcurrentHashMap) RemoveEntry(key, value any) bool {
	chmKey(key)
	return value != nil && m.replaceNode(key, nil, value) != nil
}

func (m *ConcurrentHashMap) Replace(key, value any) any {
	if key == nil || value == nil {
		panic(NewNullPointerException(NullString))
	}
	return m.replaceNode(key, value, nil)
}

// ReplaceEntry is replace(key, oldValue, newValue).
func (m *ConcurrentHashMap) ReplaceEntry(key, old, value any) bool {
	if key == nil || old == nil || value == nil {
		panic(NewNullPointerException(NullString))
	}
	return m.replaceNode(key, value, old) != nil
}

func (m *ConcurrentHashMap) Clear() {
	m.writers.Lock()
	defer m.writers.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.table {
		m.table[i] = nil
	}
	m.size = 0
}

// update is the shared shape of compute, computeIfAbsent,
// computeIfPresent and merge: locate the key's node, ask decide for
// the new value given the old one (nil: absent), and apply it. decide
// runs with the writers' lock held and the table lock released.
// insertIfAbsent says whether an absent key consults decide at all.
func (m *ConcurrentHashMap) update(key any, onAbsent, onPresent bool, decide func(old any) any) any {
	h := chmSpread(HashCode(chmKey(key)))
	m.writers.Lock()
	defer m.writers.Unlock()
	m.mu.Lock()
	if len(m.table) == 0 {
		m.initTable()
	}
	e := m.find(key, h)
	var old any
	if e != nil {
		old = e.val
	}
	m.mu.Unlock()
	if e != nil && !onPresent {
		return old
	}
	if e == nil && !onAbsent {
		return nil
	}
	val := decide(old)

	m.mu.Lock()
	defer m.mu.Unlock()
	i := int(h) & (len(m.table) - 1)
	f := m.table[i]
	binCount := 0
	delta := int32(0)
	switch {
	case e != nil:
		// The position of the node, as the JDK counts it.
		binCount = 1
		var pred *chmNode
		for p := f; p != e; pred, p = p, p.next {
			binCount++
		}
		if val != nil {
			e.val = val
		} else {
			delta = -1
			if pred != nil {
				pred.next = e.next
			} else {
				m.table[i] = e.next
			}
		}
	case val != nil:
		delta = 1
		if f == nil {
			m.table[i] = &chmNode{hash: h, key: key, val: val}
			binCount = 1
		} else {
			binCount = 1
			p := f
			for ; p.next != nil; p = p.next {
				binCount++
			}
			p.next = &chmNode{hash: h, key: key, val: val}
		}
	default:
		if f != nil {
			for p := f; p != nil; p = p.next {
				binCount++
			}
		}
	}
	if f != nil {
		m.afterBin(binCount)
	}
	if delta != 0 {
		m.addCount(delta, binCount)
	}
	return val
}

func (m *ConcurrentHashMap) ComputeIfAbsent(key any, f Function) any {
	needFn(f == nil)
	return m.update(key, true, false, func(any) any { return f(key) })
}

func (m *ConcurrentHashMap) ComputeIfPresent(key any, f BiFunction) any {
	needFn(f == nil)
	return m.update(key, false, true, func(old any) any { return f(key, old) })
}

func (m *ConcurrentHashMap) Compute(key any, f BiFunction) any {
	needFn(f == nil)
	return m.update(key, true, true, func(old any) any { return f(key, old) })
}

func (m *ConcurrentHashMap) Merge(key, value any, f BiFunction) any {
	if value == nil {
		panic(NewNullPointerException(NullString))
	}
	needFn(f == nil)
	return m.update(key, true, true, func(old any) any {
		if old == nil {
			return value
		}
		return f(old, value)
	})
}

// chmEntry is an entry seen through a view or an iterator: a copy,
// whose setValue writes to the map.
type chmEntry struct {
	m        *ConcurrentHashMap
	key, val any
}

func (e *chmEntry) GetKey() any   { return e.key }
func (e *chmEntry) GetValue() any { return e.val }
func (e *chmEntry) SetValue(v any) any {
	if v == nil {
		panic(NewNullPointerException(NullString))
	}
	old := e.val
	e.val = v
	e.m.Put(e.key, v)
	return old
}
func (e *chmEntry) Equals(o any) bool { return entryEquals(e, o) }
func (e *chmEntry) HashCode() int32   { return entryHash(e.key, e.val) }
func (e *chmEntry) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.val)) }

// snapshot is the mappings in iteration order. Iterators are weakly
// consistent: they show the map as it was when they were made.
func (m *ConcurrentHashMap) snapshot() []*chmEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*chmEntry, 0, m.size)
	for _, f := range m.table {
		for e := f; e != nil; e = e.next {
			out = append(out, &chmEntry{m: m, key: e.key, val: e.val})
		}
	}
	return out
}

type chmIterator struct {
	m    *ConcurrentHashMap
	es   []*chmEntry
	i    int
	pick func(*chmEntry) any
}

func (it *chmIterator) HasNext() bool { return it.i < len(it.es) }

func (it *chmIterator) Next() any {
	if it.i >= len(it.es) {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.i++
	return it.pick(it.es[it.i-1])
}

func (it *chmIterator) Remove() {
	if it.i == 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.m.Remove(it.es[it.i-1].key)
}

func (m *ConcurrentHashMap) iterator(pick func(*chmEntry) any) Iterator {
	return &chmIterator{m: m, es: m.snapshot(), pick: pick}
}

func (m *ConcurrentHashMap) KeySet() Set {
	return &mapView{m: m, kind: viewKeys, iter: func() Iterator { return m.iterator(func(e *chmEntry) any { return e.key }) }}
}

func (m *ConcurrentHashMap) Values() Collection {
	return &mapView{m: m, kind: viewValues, iter: func() Iterator { return m.iterator(func(e *chmEntry) any { return e.val }) }}
}

func (m *ConcurrentHashMap) EntrySet() Set {
	return &mapView{m: m, kind: viewEntries, iter: func() Iterator { return m.iterator(func(e *chmEntry) any { return e }) }}
}

func (m *ConcurrentHashMap) ForEach(f BiConsumer) {
	needFn(f == nil)
	for _, e := range m.snapshot() {
		f(e.key, e.val)
	}
}

func (m *ConcurrentHashMap) ReplaceAll(f BiFunction) {
	needFn(f == nil)
	for _, e := range m.snapshot() {
		for old := e.val; ; {
			v := f(e.key, old)
			if v == nil {
				panic(NewNullPointerException(NullString))
			}
			if m.replaceNode(e.key, v, old) != nil {
				break
			}
			if old = m.Get(e.key); old == nil {
				break
			}
		}
	}
}

func (m *ConcurrentHashMap) Equals(o any) bool { return mapEquals(m, o) }
func (m *ConcurrentHashMap) HashCode() int32   { return mapHashCode(m) }
func (m *ConcurrentHashMap) ToString() string  { return mapToString(m) }

// chmKeySet is ConcurrentHashMap.newKeySet(): a set of the keys of a
// map whose values are all Boolean.TRUE.
type chmKeySet struct {
	*mapView
	m *ConcurrentHashMap
}

// NewConcurrentKeySet is ConcurrentHashMap.newKeySet().
func NewConcurrentKeySet() Set {
	m := NewConcurrentHashMap().(*ConcurrentHashMap)
	return &chmKeySet{mapView: m.KeySet().(*mapView), m: m}
}

func (s *chmKeySet) Add(e any) bool { return s.m.putVal(e, BoxBool(true), true) == nil }

func (s *chmKeySet) AddAll(c Collection) bool {
	changed := false
	for it := c.Iterator(); it.HasNext(); {
		if s.Add(it.Next()) {
			changed = true
		}
	}
	return changed
}

// MapReplaceEntry is Map.replace(key, oldValue, newValue).
func MapReplaceEntry(m Map, key, old, value any) bool {
	switch v := m.(type) {
	case *ConcurrentHashMap:
		return v.ReplaceEntry(key, old, value)
	case interface{ ReplaceIf(k, o, v any) bool }:
		return v.ReplaceIf(key, old, value)
	case nil:
		panic(NewNullPointerException(NullString))
	}
	return mapReplaceIf(m, key, old, value)
}
