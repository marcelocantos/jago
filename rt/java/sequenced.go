// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// Sequenced collections (Java 21): SequencedCollection, SequencedSet and
// SequencedMap. List and Deque already carry getFirst, getLast,
// removeFirst, removeLast, addFirst and addLast; this file adds them to
// LinkedHashSet, LinkedHashMap, TreeSet and the views the JDK hands out,
// with the exception and null behaviour of the JDK 21 sources
// (LinkedHashMap, LinkedHashSet, SequencedMap, SortedSet).

const (
	putNorm int8 = iota
	putFirst
	putLast
)

func noSuchElement() Throwable { return New0((*NoSuchElementException).Init0) }

// afterNodeAccess is LinkedHashMap.afterNodeAccess (without access
// order): putFirst and putLast move an existing entry.
func (m *hashMapBase) afterNodeAccess(e *hashNode) {
	if !m.linked {
		return
	}
	switch {
	case (m.putMode == putLast || m.putMode == putNorm && m.accessOrder) && m.tail != e:
		b, a := e.ext.before, e.ext.after
		e.ext.after = nil
		if b == nil {
			m.head = a
		} else {
			b.ext.after = a
		}
		last := m.tail
		if a != nil {
			a.ext.before = b
		} else {
			last = b
		}
		if last == nil {
			m.head = e
		} else {
			e.ext.before = last
			last.ext.after = e
		}
		m.tail = e
		m.modCount++
	case m.putMode == putFirst && m.head != e:
		b, a := e.ext.before, e.ext.after
		e.ext.before = nil
		if a == nil {
			m.tail = b
		} else {
			a.ext.before = b
		}
		first := m.head
		if b != nil {
			b.ext.after = a
		} else {
			first = a
		}
		if first == nil {
			m.tail = e
		} else {
			e.ext.after = first
			first.ext.before = e
		}
		m.head = e
		m.modCount++
	}
}

// PutFirst is LinkedHashMap.putFirst.
func (m *LinkedHashMap) PutFirst(k, v any) any {
	defer func() { m.putMode = putNorm }()
	m.putMode = putFirst
	return m.Put(k, v)
}

// PutLast is LinkedHashMap.putLast.
func (m *LinkedHashMap) PutLast(k, v any) any {
	defer func() { m.putMode = putNorm }()
	m.putMode = putLast
	return m.Put(k, v)
}

// keyValueHolder is the entry SequencedMap's default firstEntry,
// lastEntry, pollFirstEntry and pollLastEntry return (the JDK's
// NullableKeyValueHolder): a copy that refuses setValue with "not
// supported".
type keyValueHolder struct{ key, value any }

func (h *keyValueHolder) GetKey() any      { return h.key }
func (h *keyValueHolder) GetValue() any    { return h.value }
func (h *keyValueHolder) SetValue(any) any { panic(NewUnsupportedOperationException("not supported")) }
func (h *keyValueHolder) Equals(o any) bool {
	return entryEquals(h, o)
}
func (h *keyValueHolder) HashCode() int32  { return entryHash(h.key, h.value) }
func (h *keyValueHolder) ToString() string { return canonical(Str(h.key) + "=" + Str(h.value)) }

func snapshot(n *hashNode) MapEntry {
	if n == nil {
		return nil
	}
	return &keyValueHolder{key: n.key, value: n.value}
}

// FirstEntry is SequencedMap.firstEntry: an immutable copy of the entry.
func (m *LinkedHashMap) FirstEntry() MapEntry { return snapshot(m.head) }

// LastEntry is SequencedMap.lastEntry.
func (m *LinkedHashMap) LastEntry() MapEntry { return snapshot(m.tail) }

// PollFirstEntry is SequencedMap.pollFirstEntry.
func (m *LinkedHashMap) PollFirstEntry() MapEntry {
	n := m.head
	if n == nil {
		return nil
	}
	e := snapshot(n)
	m.deleteNode(n.key, false, nil)
	return e
}

// PollLastEntry is SequencedMap.pollLastEntry.
func (m *LinkedHashMap) PollLastEntry() MapEntry {
	n := m.tail
	if n == nil {
		return nil
	}
	e := snapshot(n)
	m.deleteNode(n.key, false, nil)
	return e
}

// seqView is one of a LinkedHashMap's sequenced views: the key set, the
// values or the entries, in either direction.
type seqView struct {
	*mapView
	base *hashMapBase
	rev  bool
}

var (
	linkedKeySetClass   = jdkClass("java.util.LinkedHashMap$LinkedKeySet", KindClass)
	linkedValuesClass   = jdkClass("java.util.LinkedHashMap$LinkedValues", KindClass)
	linkedEntrySetClass = jdkClass("java.util.LinkedHashMap$LinkedEntrySet", KindClass)
	reverseSetClass     = jdkClass("java.util.LinkedHashSet$1ReverseLinkedHashSetView", KindClass)
)

func (m *hashMapBase) seqView(kind int, rev bool) *seqView {
	pick := pickKey
	switch kind {
	case viewValues:
		pick = pickValue
	case viewEntries:
		pick = func(n *hashNode) any { return n }
	}
	mv := &mapView{m: m.self, kind: kind}
	mv.iter = func() Iterator {
		if rev {
			return &hashIterator{cls: hashIterClass(m.linked, kind), m: m, back: true, next: m.tail, expected: m.modCount, pick: pick}
		}
		return m.iterator(pick, kind)
	}
	return &seqView{mapView: mv, base: m, rev: rev}
}

func (v *seqView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return linkedKeySetClass
	case viewValues:
		return linkedValuesClass
	}
	return linkedEntrySetClass
}

func (v *seqView) end(first bool) *hashNode {
	if first != v.rev {
		return v.base.head
	}
	return v.base.tail
}

func (v *seqView) pick(n *hashNode) any {
	switch v.kind {
	case viewKeys:
		return n.key
	case viewValues:
		return n.value
	}
	// LinkedEntrySet hands out the entry itself.
	return n
}

func (v *seqView) GetFirst() any {
	n := v.end(true)
	if n == nil {
		panic(noSuchElement())
	}
	return v.pick(n)
}

func (v *seqView) GetLast() any {
	n := v.end(false)
	if n == nil {
		panic(noSuchElement())
	}
	return v.pick(n)
}

func (v *seqView) RemoveFirst() any {
	n := v.end(true)
	if n == nil {
		panic(noSuchElement())
	}
	r := v.pick(n)
	v.base.deleteNode(n.key, false, nil)
	return r
}

func (v *seqView) RemoveLast() any {
	n := v.end(false)
	if n == nil {
		panic(noSuchElement())
	}
	r := v.pick(n)
	v.base.deleteNode(n.key, false, nil)
	return r
}

// AddFirst and AddLast throw; LinkedEntrySet declares them with a
// Map.Entry parameter, so its bridge casts first.
func (v *seqView) AddFirst(e any) { v.entryCast(e); panic(unsupported()) }
func (v *seqView) AddLast(e any)  { v.entryCast(e); panic(unsupported()) }

func (v *seqView) entryCast(e any) {
	if _, ok := e.(MapEntry); v.kind == viewEntries && !ok && e != nil {
		panic(classCast(e, JDKInterface("java.util.Map$Entry")))
	}
}

// Reversed is SequencedCollection.reversed of the view.
func (v *seqView) Reversed() Collection { return v.base.seqView(v.kind, !v.rev) }

// The ToString, ToArray, Stream and ForEach of the embedded view use its
// own iterator, which is the reversed one for a reversed view.

// KeySet, Values and EntrySet are LinkedHashMap's own views
// (LinkedKeySet, LinkedValues, LinkedEntrySet): sequenced.
func (m *LinkedHashMap) KeySet() Set        { return m.seqView(viewKeys, false) }
func (m *LinkedHashMap) Values() Collection { return m.seqView(viewValues, false) }
func (m *LinkedHashMap) EntrySet() Set      { return m.seqView(viewEntries, false) }

// SequencedKeySet, SequencedValues and SequencedEntrySet are the
// LinkedHashMap views with the sequenced methods.
func (m *LinkedHashMap) SequencedKeySet() Collection   { return m.seqView(viewKeys, false) }
func (m *LinkedHashMap) SequencedValues() Collection   { return m.seqView(viewValues, false) }
func (m *LinkedHashMap) SequencedEntrySet() Collection { return m.seqView(viewEntries, false) }

// reverseMap is LinkedHashMap.reversed(): the same entries in the
// opposite order, reading and writing through. The methods that do not
// depend on the order are the base map's.
type reverseMap struct{ *LinkedHashMap }

var reverseMapClass = jdkClass("java.util.LinkedHashMap$ReversedLinkedHashMapView", KindClass)

// Reversed is SequencedMap.reversed of a LinkedHashMap.
func (m *LinkedHashMap) Reversed() Map { return &reverseMap{m} }

func (r *reverseMap) Class_() *Class           { return reverseMapClass }
func (r *reverseMap) Put(k, v any) any         { return r.LinkedHashMap.Put(k, v) }
func (r *reverseMap) PutFirst(k, v any) any    { return r.LinkedHashMap.PutLast(k, v) }
func (r *reverseMap) PutLast(k, v any) any     { return r.LinkedHashMap.PutFirst(k, v) }
func (r *reverseMap) PutAll(m Map)             { r.LinkedHashMap.PutAll(m) }
func (r *reverseMap) KeySet() Set              { return r.seqView(viewKeys, true) }
func (r *reverseMap) Values() Collection       { return r.seqView(viewValues, true) }
func (r *reverseMap) EntrySet() Set            { return r.seqView(viewEntries, true) }
func (r *reverseMap) FirstEntry() MapEntry     { return r.LinkedHashMap.LastEntry() }
func (r *reverseMap) LastEntry() MapEntry      { return r.LinkedHashMap.FirstEntry() }
func (r *reverseMap) PollFirstEntry() MapEntry { return r.LinkedHashMap.PollLastEntry() }
func (r *reverseMap) PollLastEntry() MapEntry  { return r.LinkedHashMap.PollFirstEntry() }
func (r *reverseMap) Reversed() Map            { return r.LinkedHashMap }
func (r *reverseMap) SequencedKeySet() Collection {
	return r.seqView(viewKeys, true)
}
func (r *reverseMap) SequencedValues() Collection {
	return r.seqView(viewValues, true)
}
func (r *reverseMap) SequencedEntrySet() Collection {
	return r.seqView(viewEntries, true)
}

// Equals and HashCode are the base map's (measured: the view equals
// itself only through the base, so in access order comparing the view
// with itself is a ConcurrentModificationException).
func (r *reverseMap) Equals(o any) bool { return r.LinkedHashMap.Equals(o) }
func (r *reverseMap) HashCode() int32   { return r.LinkedHashMap.HashCode() }
func (r *reverseMap) ToString() string  { return mapToString(r) }
func (r *reverseMap) ForEach(f BiConsumer) {
	needFn(f == nil)
	mc := r.modCount
	for n := r.tail; n != nil; n = n.ext.before {
		f(n.key, n.value)
	}
	if r.modCount != mc {
		panic(newConcurrentModification())
	}
}
func (r *reverseMap) ReplaceAll(f BiFunction) {
	needFn(f == nil)
	r.writable()
	mc := r.modCount
	for n := r.tail; n != nil; n = n.ext.before {
		n.value = f(n.key, n.value)
	}
	if r.modCount != mc {
		panic(newConcurrentModification())
	}
}

func putAllEach(m Map, src Map) {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	for it := src.EntrySet().Iterator(); it.HasNext(); {
		e := it.Next().(MapEntry)
		m.Put(e.GetKey(), e.GetValue())
	}
}

// LinkedHashSet.

func (s *LinkedHashSet) lhm() *LinkedHashMap { return s.m.(*LinkedHashMap) }

// AddFirst is LinkedHashSet.addFirst.
func (s *LinkedHashSet) AddFirst(e any) { s.writable(); s.lhm().PutFirst(e, present) }

// AddLast is LinkedHashSet.addLast.
func (s *LinkedHashSet) AddLast(e any) { s.writable(); s.lhm().PutLast(e, present) }

// GetFirst is LinkedHashSet.getFirst.
func (s *LinkedHashSet) GetFirst() any {
	n := s.lhm().head
	if n == nil {
		panic(noSuchElement())
	}
	return n.key
}

// GetLast is LinkedHashSet.getLast.
func (s *LinkedHashSet) GetLast() any {
	n := s.lhm().tail
	if n == nil {
		panic(noSuchElement())
	}
	return n.key
}

// RemoveFirst is LinkedHashSet.removeFirst.
func (s *LinkedHashSet) RemoveFirst() any {
	k := s.GetFirst()
	s.writable()
	s.lhm().deleteNode(k, false, nil)
	return k
}

// RemoveLast is LinkedHashSet.removeLast.
func (s *LinkedHashSet) RemoveLast() any {
	k := s.GetLast()
	s.writable()
	s.lhm().deleteNode(k, false, nil)
	return k
}

// reverseSet is LinkedHashSet.reversed().
type reverseSet struct{ *LinkedHashSet }

// Reversed is SequencedSet.reversed of a LinkedHashSet.
func (s *LinkedHashSet) Reversed() Set { return &reverseSet{s} }

func (r *reverseSet) Class_() *Class { return reverseSetClass }
func (r *reverseSet) Iterator() Iterator {
	return r.lhm().seqView(viewKeys, true).Iterator()
}
func (r *reverseSet) AddFirst(e any)     { r.LinkedHashSet.AddLast(e) }
func (r *reverseSet) AddLast(e any)      { r.LinkedHashSet.AddFirst(e) }
func (r *reverseSet) GetFirst() any      { return r.LinkedHashSet.GetLast() }
func (r *reverseSet) GetLast() any       { return r.LinkedHashSet.GetFirst() }
func (r *reverseSet) RemoveFirst() any   { return r.LinkedHashSet.RemoveLast() }
func (r *reverseSet) RemoveLast() any    { return r.LinkedHashSet.RemoveFirst() }
func (r *reverseSet) Reversed() Set      { return r.LinkedHashSet }
func (r *reverseSet) ToArray() []any     { return toArray(r) }
func (r *reverseSet) Stream() *Stream    { return streamOfIterable(r) }
func (r *reverseSet) ForEach(f Consumer) { iterableForEach(r, f) }
func (r *reverseSet) ToString() string   { return collectionToString(r) }
func (r *reverseSet) Equals(o any) bool  { return abstractSetEquals(r, o) }
func (r *reverseSet) HashCode() int32    { return setHashCode(r) }

// The rest of ReverseLinkedHashSetView is AbstractSet's and
// AbstractCollection's, through its own (reversed) iterator.
func (r *reverseSet) IsEmpty() bool                 { return r.Size() == 0 }
func (r *reverseSet) Contains(o any) bool           { return abstractContains(r, o) }
func (r *reverseSet) Remove(o any) bool             { return abstractRemove(r, o) }
func (r *reverseSet) Clear()                        { abstractClear(r) }
func (r *reverseSet) AddAll(c Collection) bool      { return abstractAddAll(r, c) }
func (r *reverseSet) ContainsAll(c Collection) bool { return abstractContainsAll(r, c) }
func (r *reverseSet) RemoveAll(c Collection) bool   { return abstractSetRemoveAll(r, c) }
func (r *reverseSet) RetainAll(c Collection) bool   { return abstractRetainAll(r, c) }
func (r *reverseSet) RemoveIf(p Predicate) bool     { return collectionRemoveIf(r, p) }

// Deque.reversed().

// reverseDeque is Deque.reversed(): ReverseOrderDequeView.
type reverseDeque struct{ base Deque }

var reverseDequeClass = jdkClass("java.util.ReverseOrderDequeView", KindClass)

// reverseInPlace is ArraysSupport.reverse: the array reversed in place.
// ReverseOrderDequeView.toArray is the base's array reversed, so it
// copies what the base's slots hold without iterating (round 3, queues
// 113, 117, 135: a deque whose state an invalid iterator use corrupted
// gives nulls, not a ConcurrentModificationException).
func reverseInPlace(a []any) []any {
	for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
		a[i], a[j] = a[j], a[i]
	}
	return a
}

// DequeReversed is Deque.reversed().
func DequeReversed(d Deque) Deque {
	if d == nil {
		panic(NewNullPointerException(NullString))
	}
	if r, ok := d.(*reverseDeque); ok {
		return r.base
	}
	return &reverseDeque{base: d}
}

func (r *reverseDeque) Class_() *Class               { return reverseDequeClass }
func (r *reverseDeque) Iterator() Iterator           { return r.base.DescendingIterator() }
func (r *reverseDeque) DescendingIterator() Iterator { return r.base.Iterator() }
func (r *reverseDeque) Size() int32                  { return r.base.Size() }
func (r *reverseDeque) IsEmpty() bool                { return r.base.IsEmpty() }
func (r *reverseDeque) Contains(o any) bool          { return r.base.Contains(o) }
func (r *reverseDeque) Add(e any) bool               { r.base.AddFirst(e); return true }
func (r *reverseDeque) Remove(o any) bool {
	for it := r.Iterator(); it.HasNext(); {
		if ObjectsEquals(o, it.Next()) {
			IteratorRemove(it)
			return true
		}
	}
	return false
}

// AddAll adds each element at the base's front, in the argument's order.
func (r *reverseDeque) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("iterator", "c"))
	}
	modified := false
	for it := c.Iterator(); it.HasNext(); {
		r.base.AddFirst(it.Next())
		modified = true
	}
	return modified
}

// RemoveAll and RetainAll are AbstractCollection's, through the view's
// own (descending) iterator.
func (r *reverseDeque) RemoveAll(c Collection) bool { return abstractRemoveAll(r, c) }
func (r *reverseDeque) RetainAll(c Collection) bool { return abstractRetainAll(r, c) }
func (r *reverseDeque) RemoveFirstOccurrence(o any) bool {
	return DequeRemoveLastOccurrence(r.base, o)
}
func (r *reverseDeque) RemoveLastOccurrence(o any) bool {
	return DequeRemoveFirstOccurrence(r.base, o)
}
func (r *reverseDeque) ContainsAll(c Collection) bool { return r.base.ContainsAll(c) }
func (r *reverseDeque) RemoveIf(p Predicate) bool     { return collectionRemoveIf(r, p) }
func (r *reverseDeque) Clear()                        { r.base.Clear() }
func (r *reverseDeque) ToArray() []any                { return reverseInPlace(r.base.ToArray()) }
func (r *reverseDeque) Stream() *Stream               { return streamOfIterable(r) }
func (r *reverseDeque) ForEach(f Consumer)            { forEach(r, f) }
func (r *reverseDeque) Equals(o any) bool             { return Same(o, any(r)) }
func (r *reverseDeque) HashCode() int32               { return identityHash(r) }
func (r *reverseDeque) ToString() string              { return collectionToString(r) }
func (r *reverseDeque) Push(e any)                    { r.base.AddLast(e) }
func (r *reverseDeque) Pop() any                      { return r.base.RemoveLast() }
func (r *reverseDeque) Peek() any                     { return r.base.PeekLast() }
func (r *reverseDeque) Poll() any                     { return r.base.PollLast() }
func (r *reverseDeque) Offer(e any) bool              { return r.base.OfferFirst(e) }
func (r *reverseDeque) Element() any                  { return r.base.GetLast() }
func (r *reverseDeque) RemoveHead() any               { return r.base.RemoveLast() }
func (r *reverseDeque) AddFirst(e any)                { r.base.AddLast(e) }
func (r *reverseDeque) AddLast(e any)                 { r.base.AddFirst(e) }
func (r *reverseDeque) OfferFirst(e any) bool         { return r.base.OfferLast(e) }
func (r *reverseDeque) OfferLast(e any) bool          { return r.base.OfferFirst(e) }
func (r *reverseDeque) PollFirst() any                { return r.base.PollLast() }
func (r *reverseDeque) PollLast() any                 { return r.base.PollFirst() }
func (r *reverseDeque) PeekFirst() any                { return r.base.PeekLast() }
func (r *reverseDeque) PeekLast() any                 { return r.base.PeekFirst() }
func (r *reverseDeque) GetFirst() any                 { return r.base.GetLast() }
func (r *reverseDeque) GetLast() any                  { return r.base.GetFirst() }
func (r *reverseDeque) RemoveFirst() any              { return r.base.RemoveLast() }
func (r *reverseDeque) RemoveLast() any               { return r.base.RemoveFirst() }

// The members of SequencedCollection, SequencedSet and SequencedMap
// called on a receiver typed as the interface (or as a class whose
// Go type is the shared interface): dispatch on the concrete kind.

type sequenced interface {
	GetFirst() any
	GetLast() any
	RemoveFirst() any
	RemoveLast() any
	AddFirst(any)
	AddLast(any)
}

func seq(c Collection) sequenced {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	if s, ok := c.(sequenced); ok {
		return s
	}
	panic(unsupported())
}

// SeqGetFirst, SeqGetLast, SeqRemoveFirst, SeqRemoveLast, SeqAddFirst
// and SeqAddLast are the SequencedCollection methods.
func SeqGetFirst(c Collection) any    { return seq(c).GetFirst() }
func SeqGetLast(c Collection) any     { return seq(c).GetLast() }
func SeqRemoveFirst(c Collection) any { return seq(c).RemoveFirst() }
func SeqRemoveLast(c Collection) any  { return seq(c).RemoveLast() }
func SeqAddFirst(c Collection, e any) { seq(c).AddFirst(e) }
func SeqAddLast(c Collection, e any)  { seq(c).AddLast(e) }

// SeqReversed is SequencedCollection.reversed().
func SeqReversed(c Collection) Collection {
	switch v := c.(type) {
	case List:
		return v.Reversed()
	case *reverseSet:
		return v.Reversed()
	case *LinkedHashSet:
		return v.Reversed()
	case NavigableSet:
		return v.DescendingSet()
	case *seqMapView:
		return v.Reversed()
	case *seqView:
		return v.Reversed()
	case Deque:
		return DequeReversed(v)
	case nil:
		panic(NewNullPointerException(NullString))
	}
	panic(unsupported())
}

// SeqSetReversed is SequencedSet.reversed().
func SeqSetReversed(c Collection) Set { return SeqReversed(c).(Set) }

// notModelled is the failure of a SequencedMap method called on a kind
// of map the runtime does not give it: loud, never a wrong answer.
func notModelled(what string) any {
	return &NotTranslated{What: what}
}

// The SequencedMap methods of the maps that have them: LinkedHashMap and
// its reversed view, and (the ones SortedMap gives) TreeMap.

type linkedMap interface {
	FirstEntry() MapEntry
	LastEntry() MapEntry
	PollFirstEntry() MapEntry
	PollLastEntry() MapEntry
	PutFirst(k, v any) any
	PutLast(k, v any) any
	Reversed() Map
	SequencedKeySet() Collection
	SequencedValues() Collection
	SequencedEntrySet() Collection
}

func nn(m Map) Map {
	if m == nil {
		panic(NewNullPointerException(NullString))
	}
	return m
}

// MapFirstEntry, MapLastEntry, MapPollFirstEntry, MapPollLastEntry,
// MapPutFirst, MapPutLast and MapReversed are SequencedMap's.
func MapFirstEntry(m Map) MapEntry {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.FirstEntry()
	case NavigableMap:
		return v.FirstEntry()
	}
	panic(notModelled("SequencedMap.firstEntry of " + nn(m).Class_().name))
}

func MapLastEntry(m Map) MapEntry {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.LastEntry()
	case NavigableMap:
		return v.LastEntry()
	}
	panic(notModelled("SequencedMap.lastEntry of " + nn(m).Class_().name))
}

func MapPollFirstEntry(m Map) MapEntry {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.PollFirstEntry()
	case NavigableMap:
		return v.PollFirstEntry()
	}
	panic(notModelled("SequencedMap.pollFirstEntry of " + nn(m).Class_().name))
}

func MapPollLastEntry(m Map) MapEntry {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.PollLastEntry()
	case NavigableMap:
		return v.PollLastEntry()
	}
	panic(notModelled("SequencedMap.pollLastEntry of " + nn(m).Class_().name))
}

func MapPutFirst(m Map, k, v any) any {
	switch x := nn(m).(type) {
	case linkedMap:
		return x.PutFirst(k, v)
	case NavigableMap:
		panic(unsupported())
	}
	panic(notModelled("SequencedMap.putFirst of " + nn(m).Class_().name))
}

func MapPutLast(m Map, k, v any) any {
	switch x := nn(m).(type) {
	case linkedMap:
		return x.PutLast(k, v)
	case NavigableMap:
		panic(unsupported())
	}
	panic(notModelled("SequencedMap.putLast of " + nn(m).Class_().name))
}

func MapReversed(m Map) Map {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.Reversed()
	case NavigableMap:
		return v.DescendingMap()
	}
	panic(notModelled("SequencedMap.reversed of " + nn(m).Class_().name))
}

// MapSequencedKeySet, MapSequencedValues and MapSequencedEntrySet are
// LinkedHashMap's own, and SequencedMap's defaults (SeqKeySet,
// SeqValues, SeqEntrySet over AbstractMap.ViewCollection) for a sorted
// map.
func MapSequencedKeySet(m Map) Collection {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.SequencedKeySet()
	case NavigableMap:
		return &seqMapView{m: v, kind: viewKeys}
	}
	panic(notModelled("SequencedMap.sequencedKeySet of " + nn(m).Class_().name))
}

func MapSequencedValues(m Map) Collection {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.SequencedValues()
	case NavigableMap:
		return &seqMapView{m: v, kind: viewValues}
	}
	panic(notModelled("SequencedMap.sequencedValues of " + nn(m).Class_().name))
}

func MapSequencedEntrySet(m Map) Collection {
	switch v := nn(m).(type) {
	case linkedMap:
		return v.SequencedEntrySet()
	case NavigableMap:
		return &seqMapView{m: v, kind: viewEntries}
	}
	panic(notModelled("SequencedMap.sequencedEntrySet of " + nn(m).Class_().name))
}

var (
	seqKeySetClass   = jdkClass("java.util.SequencedMap$1SeqKeySet", KindClass)
	seqValuesClass   = jdkClass("java.util.SequencedMap$1SeqValues", KindClass)
	seqEntrySetClass = jdkClass("java.util.SequencedMap$1SeqEntrySet", KindClass)
)

// seqMapView is SequencedMap's SeqKeySet, SeqValues and SeqEntrySet: an
// AbstractMap.ViewCollection over the map's keySet, values or entrySet,
// reversed through the reversed map.
type seqMapView struct {
	m    NavigableMap
	kind int
}

func (v *seqMapView) view() Collection {
	switch v.kind {
	case viewKeys:
		return v.m.KeySet()
	case viewValues:
		return v.m.Values()
	}
	return v.m.EntrySet()
}

func (v *seqMapView) Class_() *Class {
	switch v.kind {
	case viewKeys:
		return seqKeySetClass
	case viewValues:
		return seqValuesClass
	}
	return seqEntrySetClass
}
func (v *seqMapView) Add(any) bool                  { panic(unsupported()) }
func (v *seqMapView) AddAll(Collection) bool        { panic(unsupported()) }
func (v *seqMapView) Clear()                        { v.view().Clear() }
func (v *seqMapView) Contains(o any) bool           { return v.view().Contains(o) }
func (v *seqMapView) ContainsAll(c Collection) bool { return v.view().ContainsAll(c) }
func (v *seqMapView) Equals(o any) bool             { return v.view().Equals(o) }
func (v *seqMapView) HashCode() int32               { return v.view().HashCode() }
func (v *seqMapView) IsEmpty() bool                 { return v.view().IsEmpty() }
func (v *seqMapView) Iterator() Iterator            { return v.view().Iterator() }
func (v *seqMapView) Remove(o any) bool             { return v.view().Remove(o) }
func (v *seqMapView) RemoveAll(c Collection) bool   { return v.view().RemoveAll(c) }
func (v *seqMapView) RetainAll(c Collection) bool   { return v.view().RetainAll(c) }
func (v *seqMapView) Size() int32                   { return v.view().Size() }
func (v *seqMapView) ToArray() []any                { return v.view().ToArray() }
func (v *seqMapView) ToString() string              { return v.view().ToString() }
func (v *seqMapView) RemoveIf(p Predicate) bool     { return collectionRemoveIf(v, p) }
func (v *seqMapView) Stream() *Stream               { return streamOfIterable(v) }
func (v *seqMapView) ForEach(f Consumer)            { iterableForEach(v, f) }
func (v *seqMapView) Reversed() Collection {
	return &seqMapView{m: v.m.DescendingMap(), kind: v.kind}
}
func (v *seqMapView) GetFirst() any { return v.Iterator().Next() }
func (v *seqMapView) GetLast() any  { return v.Reversed().Iterator().Next() }
func (v *seqMapView) RemoveFirst() any {
	it := v.Iterator()
	e := it.Next()
	IteratorRemove(it)
	return e
}
func (v *seqMapView) RemoveLast() any {
	it := v.Reversed().Iterator()
	e := it.Next()
	IteratorRemove(it)
	return e
}
func (v *seqMapView) AddFirst(any) { panic(unsupported()) }
func (v *seqMapView) AddLast(any)  { panic(unsupported()) }
