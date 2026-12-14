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

// chmHashKey is key.hashCode() of get and replaceNode: a null key is the
// NullPointerException naming "key".
func chmHashKey(k any) int32 {
	if k == nil {
		panic(NewNullPointerException(`Cannot invoke "Object.hashCode()" because "key" is null`))
	}
	return chmSpread(HashCode(k))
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
	h := chmHashKey(key)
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
	h := chmHashKey(key)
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
	requireNonNull(key == nil || f == nil)
	return m.update(key, true, false, func(any) any { return f(key) })
}

func (m *ConcurrentHashMap) ComputeIfPresent(key any, f BiFunction) any {
	requireNonNull(key == nil || f == nil)
	return m.update(key, false, true, func(old any) any { return f(key, old) })
}

func (m *ConcurrentHashMap) Compute(key any, f BiFunction) any {
	requireNonNull(key == nil || f == nil)
	return m.update(key, true, true, func(old any) any { return f(key, old) })
}

func (m *ConcurrentHashMap) Merge(key, value any, f BiFunction) any {
	requireNonNull(key == nil || value == nil || f == nil)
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

var chmMapEntryClass = jdkClass("java.util.concurrent.ConcurrentHashMap$MapEntry", KindClass)

func (e *chmEntry) Class_() *Class { return chmMapEntryClass }

// Equals is ConcurrentHashMap.MapEntry.equals: a null key or value in
// the other entry is unequal.
func (e *chmEntry) Equals(o any) bool {
	x, ok := o.(MapEntry)
	if !ok {
		return false
	}
	k, v := x.GetKey(), x.GetValue()
	return k != nil && v != nil && (Same(k, e.key) || Equals(k, e.key)) && (Same(v, e.val) || Equals(v, e.val))
}
func (e *chmEntry) HashCode() int32  { return HashCode(e.key) ^ HashCode(e.val) }
func (e *chmEntry) ToString() string { return canonical(Str(e.key) + "=" + Str(e.val)) }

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
	cls  *Class
	m    *ConcurrentHashMap
	es   []*chmEntry
	i    int
	last *chmEntry
	pick func(*chmEntry) any
}

func (it *chmIterator) HasNext() bool { return it.i < len(it.es) }

func (it *chmIterator) Next() any {
	if it.i >= len(it.es) {
		panic(New0((*NoSuchElementException).Init0))
	}
	it.i++
	it.last = it.es[it.i-1]
	return it.pick(it.last)
}

// Remove is BaseIterator.remove: the key last returned, once.
func (it *chmIterator) Remove() {
	if it.last == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	p := it.last
	it.last = nil
	it.m.replaceNode(p.key, nil, nil)
}

func (m *ConcurrentHashMap) iterator(pick func(*chmEntry) any, kind int) Iterator {
	name := [...]string{"Key", "Value", "Entry"}[kindIndex(kind)]
	return &chmIterator{cls: jdkClass("java.util.concurrent.ConcurrentHashMap$"+name+"Iterator", KindClass), m: m, es: m.snapshot(), pick: pick}
}

func (it *chmIterator) Class_() *Class { return it.cls }

func (m *ConcurrentHashMap) KeySet() Set        { return &chmView{m: m, kind: viewKeys} }
func (m *ConcurrentHashMap) Values() Collection { return &chmView{m: m, kind: viewValues} }
func (m *ConcurrentHashMap) EntrySet() Set      { return &chmView{m: m, kind: viewEntries} }

var (
	chmKeySetViewClass = jdkClass("java.util.concurrent.ConcurrentHashMap$KeySetView", KindClass)
	chmValuesViewClass = jdkClass("java.util.concurrent.ConcurrentHashMap$ValuesView", KindClass)
	chmEntrySetClass   = jdkClass("java.util.concurrent.ConcurrentHashMap$EntrySetView", KindClass)
)

// chmView is ConcurrentHashMap's KeySetView, ValuesView and
// EntrySetView (CollectionView). addValue is the value a key set adds
// with (nil: add is unsupported, as for keySet()).
type chmView struct {
	m        *ConcurrentHashMap
	kind     int
	addValue any
}

func (v *chmView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return chmKeySetViewClass
	case viewValues:
		return chmValuesViewClass
	}
	return chmEntrySetClass
}

func (v *chmView) Iterator() Iterator {
	switch v.kind {
	case viewKeys:
		return v.m.iterator(func(e *chmEntry) any { return e.key }, viewKeys)
	case viewValues:
		return v.m.iterator(func(e *chmEntry) any { return e.val }, viewValues)
	}
	return v.m.iterator(func(e *chmEntry) any { return e }, viewEntries)
}
func (v *chmView) Size() int32   { return v.m.Size() }
func (v *chmView) IsEmpty() bool { return v.m.IsEmpty() }
func (v *chmView) Clear()        { v.m.Clear() }

func (v *chmView) Contains(o any) bool {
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
	if k == nil {
		return false
	}
	r := v.m.Get(k)
	if r == nil {
		return false
	}
	val := e.GetValue()
	return val != nil && (Same(val, r) || Equals(val, r))
}

func (v *chmView) Remove(o any) bool {
	switch v.kind {
	case viewKeys:
		return v.m.Remove(o) != nil
	case viewValues:
		if o != nil {
			for it := v.Iterator(); it.HasNext(); {
				if Equals(o, it.Next()) {
					it.(*chmIterator).Remove()
					return true
				}
			}
		}
		return false
	}
	e, ok := o.(MapEntry)
	if !ok {
		return false
	}
	k := e.GetKey()
	if k == nil {
		return false
	}
	val := e.GetValue()
	return val != nil && v.m.RemoveEntry(k, val)
}

func (v *chmView) Add(e any) bool {
	switch v.kind {
	case viewKeys:
		if v.addValue == nil {
			panic(unsupported())
		}
		return v.m.putVal(e, v.addValue, true) == nil
	case viewValues:
		panic(unsupported())
	}
	en := e.(MapEntry)
	return v.m.putVal(en.GetKey(), en.GetValue(), false) == nil
}

func (v *chmView) AddAll(c Collection) bool {
	switch v.kind {
	case viewKeys:
		if v.addValue == nil {
			panic(unsupported())
		}
		added := false
		for it := c.Iterator(); it.HasNext(); {
			if v.m.putVal(it.Next(), v.addValue, true) == nil {
				added = true
			}
		}
		return added
	case viewValues:
		panic(unsupported())
	}
	added := false
	for it := c.Iterator(); it.HasNext(); {
		if v.Add(it.Next()) {
			added = true
		}
	}
	return added
}

// ContainsAll is CollectionView.containsAll: a null element is absent.
func (v *chmView) ContainsAll(c Collection) bool {
	if c != Collection(v) {
		for it := c.Iterator(); it.HasNext(); {
			e := it.Next()
			if e == nil || !v.Contains(e) {
				return false
			}
		}
	}
	return true
}

// RemoveAll is CollectionView.removeAll: through this view when the
// argument is a set larger than the table, else through the argument.
func (v *chmView) RemoveAll(c Collection) bool {
	requireNonNull(c == nil)
	v.m.mu.RLock()
	n := len(v.m.table)
	v.m.mu.RUnlock()
	if v.m.table == nil {
		return false
	}
	modified := false
	if IsSet(c) && int(c.Size()) > n {
		for it := v.Iterator(); it.HasNext(); {
			if c.Contains(it.Next()) {
				it.(*chmIterator).Remove()
				modified = true
			}
		}
		return modified
	}
	for it := c.Iterator(); it.HasNext(); {
		if v.Remove(it.Next()) {
			modified = true
		}
	}
	return modified
}

func (v *chmView) RetainAll(c Collection) bool {
	requireNonNull(c == nil)
	modified := false
	for it := v.Iterator(); it.HasNext(); {
		if !c.Contains(it.Next()) {
			it.(*chmIterator).Remove()
			modified = true
		}
	}
	return modified
}

func (v *chmView) RemoveIf(p Predicate) bool {
	requireNonNull(p == nil)
	if v.kind == viewKeys {
		return removeByIterator(v, func(e any) bool { return p(e) })
	}
	removed := false
	for _, e := range v.m.snapshot() {
		x := e.val
		if v.kind == viewEntries {
			x = &SimpleImmutableEntry{e.key, e.val}
		}
		if p(x) && v.m.replaceNode(e.key, nil, e.val) != nil {
			removed = true
		}
	}
	return removed
}

func (v *chmView) ToArray() []any     { return abstractToArray(v) }
func (v *chmView) Stream() *Stream    { return streamOfIterable(v) }
func (v *chmView) ForEach(f Consumer) { iterableForEach(v, f) }
func (v *chmView) ToString() string   { return collectionToString(v) }

func (v *chmView) HashCode() int32 {
	if v.kind == viewValues {
		return IdentityHashCode(v)
	}
	h := int32(0)
	for _, e := range v.m.snapshot() {
		if v.kind == viewKeys {
			h += HashCode(e.key)
		} else {
			h += HashCode(e.key) ^ HashCode(e.val)
		}
	}
	return h
}

// Equals is KeySetView's and EntrySetView's: a set that contains this one
// and that this one contains.
func (v *chmView) Equals(o any) bool {
	if v.kind == viewValues {
		return Same(o, any(v))
	}
	if !IsSet(o) {
		return false
	}
	c := o.(Collection)
	return c == Collection(v) || v.ContainsAll(c) && c.ContainsAll(v)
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

// Equals is ConcurrentHashMap.equals: each of its mappings in the other
// map, then each of the other's in it; no exception is caught.
func (m *ConcurrentHashMap) Equals(o any) bool {
	if Same(o, any(m)) {
		return true
	}
	other, ok := o.(Map)
	if !ok {
		return false
	}
	for _, e := range m.snapshot() {
		v := other.Get(e.key)
		if v == nil || !Same(v, e.val) && !Equals(v, e.val) {
			return false
		}
	}
	for it := other.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		mk, mv := e.GetKey(), e.GetValue()
		if mk == nil || mv == nil {
			return false
		}
		v := m.Get(mk)
		if v == nil || !Same(mv, v) && !Equals(mv, v) {
			return false
		}
	}
	return true
}

func (m *ConcurrentHashMap) HashCode() int32 {
	h := int32(0)
	for _, e := range m.snapshot() {
		h += HashCode(e.key) ^ HashCode(e.val)
	}
	return h
}
func (m *ConcurrentHashMap) ToString() string { return mapToString(m) }

// NewConcurrentKeySet is ConcurrentHashMap.newKeySet(): a key set view
// that adds with Boolean.TRUE.
func NewConcurrentKeySet() Set {
	m := NewConcurrentHashMap().(*ConcurrentHashMap)
	return &chmView{m: m, kind: viewKeys, addValue: BoxBool(true)}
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
