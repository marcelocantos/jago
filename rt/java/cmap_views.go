// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// ConcurrentHashMap's iteration, entries and views (🎯T36, D89).
// Clean-room; the sources used and not opened are listed in cmap.go. The
// walk over the table follows the JSR-166 original's rules for what a
// weakly consistent iterator sees: it reads the table that was current
// when it began, visits bin i and then bin i+n as a table of n slots
// becomes one of 2n, goes on from a node through the node's own next
// pointer, and follows a forwarding node to the table that replaced its
// own.

var (
	cmapEntryClass      = jdkClass("java.util.concurrent.ConcurrentHashMap$MapEntry", KindClass)
	cmapKeySetViewClass = jdkClass("java.util.concurrent.ConcurrentHashMap$KeySetView", KindClass)
	cmapValuesViewClass = jdkClass("java.util.concurrent.ConcurrentHashMap$ValuesView", KindClass)
	cmapEntrySetClass   = jdkClass("java.util.concurrent.ConcurrentHashMap$EntrySetView", KindClass)
	cmapIteratorClasses = [3]*Class{
		jdkClass("java.util.concurrent.ConcurrentHashMap$KeyIterator", KindClass),
		jdkClass("java.util.concurrent.ConcurrentHashMap$ValueIterator", KindClass),
		jdkClass("java.util.concurrent.ConcurrentHashMap$EntryIterator", KindClass),
	}
)

// cmapWalker is a position in the table: the node it has reached and, when
// it is inside a table that replaced the one it began on, where to go back
// to.
type cmapWalker struct {
	tab       []*hashNode
	next      *hashNode
	stack     []cmapReturn
	index     int // slot to use next
	baseIndex int // slot of the table the walk began on
	baseLimit int
	baseSize  int
}

type cmapReturn struct {
	tab    []*hashNode
	length int
	index  int
}

// newWalker is a walker over the table as it is now.
func (m *ConcurrentHashMap) newWalker() *cmapWalker {
	m.mu.RLock()
	t := m.table
	m.mu.RUnlock()
	return &cmapWalker{tab: t, baseSize: len(t), baseLimit: len(t)}
}

// advance moves to the next node and returns it (nil at the end). The caller
// holds m.mu for reading.
func (w *cmapWalker) advance() *hashNode {
	e := w.next
	if e != nil {
		e = e.next
	}
	for {
		if e != nil {
			w.next = e
			return e
		}
		t := w.tab
		n, i := len(t), w.index
		if w.baseIndex >= w.baseLimit || t == nil || n <= i || i < 0 {
			w.next = nil
			return nil
		}
		if e = t[i]; e != nil && e.hash < 0 {
			if e.hash == cmapMoved {
				w.tab = e.value.([]*hashNode)
				w.stack = append(w.stack, cmapReturn{t, n, i})
				e = nil
				continue
			}
			e = e.value.(*cmapTree).first
		}
		if len(w.stack) > 0 {
			w.recover(n)
		} else if w.index = i + w.baseSize; w.index >= n {
			w.baseIndex++
			w.index = w.baseIndex
		}
	}
}

// recover goes back out of a replacing table, to the slot after the one
// that led into it, or on in it while it has slots that came from the same
// slot of the table before.
func (w *cmapWalker) recover(n int) {
	for len(w.stack) > 0 {
		s := w.stack[len(w.stack)-1]
		if w.index += s.length; w.index < n {
			return
		}
		n = s.length
		w.index, w.tab = s.index, s.tab
		w.stack = w.stack[:len(w.stack)-1]
	}
	if w.index += w.baseSize; w.index >= n {
		w.baseIndex++
		w.index = w.baseIndex
	}
}

// walk calls f with the key and value of each node, in iteration order,
// until f returns false. The lock is not held while f runs.
func (m *ConcurrentHashMap) walk(f func(k, v any) bool) {
	w := m.newWalker()
	for {
		m.mu.RLock()
		p := w.advance()
		var k, v any
		if p != nil {
			k, v = p.key, p.value
		}
		m.mu.RUnlock()
		if p == nil || !f(k, v) {
			return
		}
	}
}

// --- iterators ---

// cmapIterator is the key, value or entry iterator of the map.
type cmapIterator struct {
	m            *ConcurrentHashMap
	w            *cmapWalker
	kind         int
	lastReturned *hashNode
}

func (m *ConcurrentHashMap) iterator(kind int) *cmapIterator {
	it := &cmapIterator{m: m, w: m.newWalker(), kind: kind}
	m.mu.RLock()
	it.w.advance()
	m.mu.RUnlock()
	return it
}

func (it *cmapIterator) Class_() *Class { return cmapIteratorClasses[kindIndex(it.kind)] }

// HasNext needs no lock: the position is the iterator's own, and only its
// own advance changes it.
func (it *cmapIterator) HasNext() bool { return it.w.next != nil }

func (it *cmapIterator) Next() any {
	m := it.m
	m.mu.RLock()
	p := it.w.next
	if p == nil {
		m.mu.RUnlock()
		panic(New0((*NoSuchElementException).Init0))
	}
	k, v := p.key, p.value
	it.lastReturned = p
	it.w.advance()
	m.mu.RUnlock()
	switch it.kind {
	case viewKeys:
		return k
	case viewValues:
		return v
	}
	return &cmapEntry{key: k, val: v, m: m}
}

func (it *cmapIterator) Remove() {
	p := it.lastReturned
	if p == nil {
		panic(New0((*IllegalStateException).Init0))
	}
	it.lastReturned = nil
	it.m.swapOrRemove(cmapSpread(HashCode(p.key)), p.key, nil, nil)
}

// --- entries ---

// cmapEntry is an entry an iterator or the entry set's forEach hands out:
// a copy of the key and value, whose setValue writes through to the map.
type cmapEntry struct {
	key, val any
	m        *ConcurrentHashMap
}

func (e *cmapEntry) Class_() *Class { return cmapEntryClass }
func (e *cmapEntry) GetKey() any    { return e.key }
func (e *cmapEntry) GetValue() any  { return e.val }

func (e *cmapEntry) SetValue(v any) any {
	if v == nil {
		panic(cmapNPE())
	}
	old := e.val
	e.val = v
	e.m.Put(e.key, v)
	return old
}

func (e *cmapEntry) Equals(o any) bool { return entryEquals(e, o) }
func (e *cmapEntry) HashCode() int32   { return HashCode(e.key) ^ HashCode(e.val) }
func (e *cmapEntry) ToString() string  { return canonical(Str(e.key) + "=" + Str(e.val)) }

// --- views ---

// cmapView is the key set, the values and the entry set of the map. A key
// set adds with addValue; a nil one (the map's own keySet()) cannot add.
type cmapView struct {
	m        *ConcurrentHashMap
	kind     int
	addValue any
}

// NewConcurrentKeySet is ConcurrentHashMap.newKeySet(): a key set over a
// new map, which adds a key with Boolean.TRUE.
func NewConcurrentKeySet() Set {
	return &cmapView{m: newCMap(), kind: viewKeys, addValue: true}
}

func (m *ConcurrentHashMap) viewOf(kind int) *cmapView {
	m.mu.Lock()
	defer m.mu.Unlock()
	slot := &m.ks
	switch kind {
	case viewValues:
		slot = &m.vs
	case viewEntries:
		slot = &m.es
	}
	if *slot == nil {
		*slot = &cmapView{m: m, kind: kind}
	}
	return *slot
}

func (m *ConcurrentHashMap) KeySet() Set        { return m.viewOf(viewKeys) }
func (m *ConcurrentHashMap) Values() Collection { return m.viewOf(viewValues) }
func (m *ConcurrentHashMap) EntrySet() Set      { return m.viewOf(viewEntries) }

func (v *cmapView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return cmapKeySetViewClass
	case viewValues:
		return cmapValuesViewClass
	}
	return cmapEntrySetClass
}

func (v *cmapView) Iterator() Iterator { return v.m.iterator(v.kind) }
func (v *cmapView) Size() int32        { return v.m.Size() }
func (v *cmapView) IsEmpty() bool      { return v.m.IsEmpty() }
func (v *cmapView) Clear()             { v.m.Clear() }

func (v *cmapView) Contains(o any) bool {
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
	k, w := e.GetKey(), e.GetValue()
	if k == nil {
		return false
	}
	r := v.m.Get(k)
	return r != nil && w != nil && (Same(w, r) || Equals(w, r))
}

func (v *cmapView) Remove(o any) bool {
	switch v.kind {
	case viewKeys:
		return v.m.Remove(o) != nil
	case viewValues:
		if o != nil {
			for it := v.Iterator(); it.HasNext(); {
				if Equals(o, it.Next()) {
					IteratorRemove(it)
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
	k, w := e.GetKey(), e.GetValue()
	return k != nil && w != nil && v.m.RemoveEntry(k, w)
}

func (v *cmapView) Add(e any) bool {
	switch v.kind {
	case viewKeys:
		if v.addValue == nil {
			panic(unsupported())
		}
		return v.m.storeEntry(e, v.addValue, true) == nil
	case viewValues:
		panic(unsupported())
	}
	ent, ok := e.(MapEntry)
	if !ok {
		panic(NewNullPointerException(`Cannot invoke "java.util.Map$Entry.getKey()" because "e" is null`))
	}
	return v.m.storeEntry(ent.GetKey(), ent.GetValue(), false) == nil
}

func (v *cmapView) AddAll(c Collection) bool {
	if v.kind == viewValues || v.kind == viewKeys && v.addValue == nil {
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

func (v *cmapView) ContainsAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("iterator", "c"))
	}
	if Same(any(c), any(v)) {
		return true
	}
	for it := c.Iterator(); it.HasNext(); {
		if e := it.Next(); e == nil || !v.Contains(e) {
			return false
		}
	}
	return true
}

func (v *cmapView) RemoveAll(c Collection) bool {
	if c == nil {
		panic(cmapNPE())
	}
	modified := false
	if v.kind != viewValues {
		v.m.mu.RLock()
		tab := v.m.table
		v.m.mu.RUnlock()
		if tab == nil {
			return false
		}
		if !IsSet(c) || int(c.Size()) <= len(tab) {
			for it := c.Iterator(); it.HasNext(); {
				if v.Remove(it.Next()) {
					modified = true
				}
			}
			return modified
		}
	}
	for it := v.Iterator(); it.HasNext(); {
		if c.Contains(it.Next()) {
			IteratorRemove(it)
			modified = true
		}
	}
	return modified
}

func (v *cmapView) RetainAll(c Collection) bool {
	if c == nil {
		panic(cmapNPE())
	}
	modified := false
	for it := v.Iterator(); it.HasNext(); {
		if !c.Contains(it.Next()) {
			IteratorRemove(it)
			modified = true
		}
	}
	return modified
}

func (v *cmapView) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	removed := false
	switch v.kind {
	case viewKeys:
		for it := v.Iterator(); it.HasNext(); {
			if p(it.Next()) {
				IteratorRemove(it)
				removed = true
			}
		}
	case viewValues:
		v.m.walkNodes(func(k, w any) {
			if p(w) && v.m.swapOrRemove(cmapSpread(HashCode(k)), k, nil, w) != nil {
				removed = true
			}
		})
	default:
		v.m.walkNodes(func(k, w any) {
			if p(&SimpleImmutableEntry{k, w}) && v.m.swapOrRemove(cmapSpread(HashCode(k)), k, nil, w) != nil {
				removed = true
			}
		})
	}
	return removed
}

// walkNodes is walk without the early exit.
func (m *ConcurrentHashMap) walkNodes(f func(k, v any)) {
	m.walk(func(k, v any) bool {
		f(k, v)
		return true
	})
}

func (v *cmapView) ForEach(f Consumer) {
	needFn(f == nil)
	v.m.walkNodes(func(k, w any) {
		switch v.kind {
		case viewKeys:
			f(k)
		case viewValues:
			f(w)
		default:
			f(&cmapEntry{key: k, val: w, m: v.m})
		}
	})
}

func (v *cmapView) ToArray() []any  { return toArray(v) }
func (v *cmapView) Stream() *Stream { return streamOfIterable(v) }

func (v *cmapView) ToString() string { return collectionToString(v) }

func (v *cmapView) HashCode() int32 {
	var h int32
	switch v.kind {
	case viewKeys:
		v.m.walkNodes(func(k, _ any) { h += HashCode(k) })
	case viewEntries:
		v.m.walkNodes(func(k, w any) { h += HashCode(k) ^ HashCode(w) })
	default:
		return IdentityHashCode(v)
	}
	return h
}

func (v *cmapView) Equals(o any) bool {
	if v.kind == viewValues {
		return Same(o, any(v))
	}
	c, ok := o.(Collection)
	if !ok || !IsSet(o) {
		return false
	}
	return Same(o, any(v)) || v.ContainsAll(c) && c.ContainsAll(v)
}
