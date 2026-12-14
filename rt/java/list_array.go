// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

var (
	arrayListClass    = jdkClass("java.util.ArrayList", KindClass)
	arraySubListClass = jdkClass("java.util.ArrayList$SubList", KindClass)
	arrayListItrClass = jdkClass("java.util.ArrayList$Itr", KindClass)
)

// ArrayList is java.util.ArrayList. es is elementData: its length is
// the JDK's capacity, grown by the JDK's rule, so that a stale
// sub-list reading past the size sees null as on the JVM (D56).
type ArrayList struct {
	absList
	es   []any
	size int32
	// defaultEmpty is DEFAULTCAPACITY_EMPTY_ELEMENTDATA: the first add
	// grows to ten.
	defaultEmpty bool
}

func (*ArrayList) randomAccess() {}

// newArrayList is an ArrayList whose elementData is elems.
func newArrayList(elems []any) *ArrayList {
	l := &ArrayList{es: elems, size: int32(len(elems))}
	l.self = l
	return l
}

// NewArrayList is `new ArrayList<>()`.
func NewArrayList() List {
	l := newArrayList(nil)
	l.defaultEmpty = true
	return l
}

// NewArrayListCap is `new ArrayList<>(int)`.
func NewArrayListCap(n int32) List {
	if n < 0 {
		panic(NewIllegalArgumentException("Illegal Capacity: " + IntToString(n)))
	}
	l := newArrayList(make([]any, n))
	l.size = 0
	return l
}

// grow is ArrayList.grow(minCapacity).
func (l *ArrayList) grow(minCapacity int32) {
	old := int32(len(l.es))
	var n int32
	if old > 0 || !l.defaultEmpty {
		n = old + max(minCapacity-old, old>>1)
	} else {
		n = max(10, minCapacity)
	}
	l.defaultEmpty = false
	es := make([]any, n)
	copy(es, l.es)
	l.es = es
}

// live is elementData[0:size].
func (l *ArrayList) live() []any { return l.es[:l.size] }

// NewArrayListOf is `new ArrayList<>(Collection)`.
func NewArrayListOf(c Collection) List {
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	return newArrayList(c.ToArray())
}

// arrayElem is es[i] as the JVM reads elementData: past its length is the
// ArrayIndexOutOfBoundsException of the array access.
func arrayElem(es []any, i int32) any {
	if i < 0 || int(i) >= len(es) {
		panic(arrayIndexError(int(i), len(es)))
	}
	return es[i]
}

// As_ArrayList is the instanceof ArrayList test.
func (l *ArrayList) As_ArrayList() *ArrayList { return l }

func (l *ArrayList) Class_() *Class      { return arrayListClass }
func (l *ArrayList) Size() int32         { return l.size }
func (l *ArrayList) IsEmpty() bool       { return l.size == 0 }
func (l *ArrayList) Contains(o any) bool { return l.IndexOf(o) >= 0 }

func (l *ArrayList) IndexOf(o any) int32 { return l.indexOfRange(o, 0, l.size) }

func (l *ArrayList) indexOfRange(o any, start, end int32) int32 {
	es := l.es
	for i := start; i < end; i++ {
		if eq(o, arrayElem(es, i)) {
			return i
		}
	}
	return -1
}

func (l *ArrayList) LastIndexOf(o any) int32 { return l.lastIndexOfRange(o, 0, l.size) }

func (l *ArrayList) lastIndexOfRange(o any, start, end int32) int32 {
	es := l.es
	for i := end - 1; i >= start; i-- {
		if eq(o, arrayElem(es, i)) {
			return i
		}
	}
	return -1
}

func (l *ArrayList) ToArray() []any { return ownArray(append([]any{}, l.live()...)) }

func (l *ArrayList) Get(i int32) any {
	checkIndex(i, l.size)
	return l.es[i]
}

func (l *ArrayList) GetFirst() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.es[0]
}

func (l *ArrayList) GetLast() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	return l.es[l.size-1]
}

func (l *ArrayList) Set(i int32, e any) any {
	checkIndex(i, l.size)
	old := l.es[i]
	l.es[i] = e
	return old
}

func (l *ArrayList) Add(e any) bool {
	l.modCount++
	if l.size == int32(len(l.es)) {
		l.grow(l.size + 1)
	}
	l.es[l.size] = e
	l.size++
	return true
}

func (l *ArrayList) rangeCheckForAdd(i int32) {
	if i > l.size || i < 0 {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(i, l.size)))
	}
}

func (l *ArrayList) AddAt(i int32, e any) {
	l.rangeCheckForAdd(i)
	l.modCount++
	if l.size == int32(len(l.es)) {
		l.grow(l.size + 1)
	}
	copy(l.es[i+1:l.size+1], l.es[i:l.size])
	l.es[i] = e
	l.size++
}

func (l *ArrayList) AddFirst(e any) { l.AddAt(0, e) }
func (l *ArrayList) AddLast(e any)  { l.Add(e) }

func (l *ArrayList) RemoveAt(i int32) any {
	checkIndex(i, l.size)
	old := l.es[i]
	l.fastRemove(i)
	return old
}

func (l *ArrayList) RemoveFirst() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	old := l.es[0]
	l.fastRemove(0)
	return old
}

func (l *ArrayList) RemoveLast() any {
	if l.size == 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	i := l.size - 1
	old := l.es[i]
	l.fastRemove(i)
	return old
}

func (l *ArrayList) fastRemove(i int32) {
	l.modCount++
	copy(l.es[i:l.size], l.es[i+1:l.size])
	l.size--
	l.es[l.size] = nil
}

func (l *ArrayList) Remove(o any) bool {
	i := l.IndexOf(o)
	if i < 0 {
		return false
	}
	l.fastRemove(i)
	return true
}

func (l *ArrayList) Clear() {
	l.modCount++
	for i := int32(0); i < l.size; i++ {
		l.es[i] = nil
	}
	l.size = 0
}

func (l *ArrayList) AddAll(c Collection) bool {
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	a := c.ToArray()
	l.modCount++
	n := int32(len(a))
	if n == 0 {
		return false
	}
	if n > int32(len(l.es))-l.size {
		l.grow(l.size + n)
	}
	copy(l.es[l.size:], a)
	l.size += n
	return true
}

func (l *ArrayList) AddAllAt(i int32, c Collection) bool {
	l.rangeCheckForAdd(i)
	if c == nil {
		panic(nullCollection("toArray", "c"))
	}
	a := c.ToArray()
	l.modCount++
	n := int32(len(a))
	if n == 0 {
		return false
	}
	if n > int32(len(l.es))-l.size {
		l.grow(l.size + n)
	}
	copy(l.es[i+n:l.size+n], l.es[i:l.size])
	copy(l.es[i:], a)
	l.size += n
	return true
}

func (l *ArrayList) removeRange(from, to int32) {
	if from > to {
		panic(NewIndexOutOfBoundsException("From Index: " + IntToString(from) + " > To Index: " + IntToString(to)))
	}
	l.modCount++
	l.shiftTailOverGap(from, to)
}

// shiftTailOverGap is ArrayList.shiftTailOverGap: the elements from hi
// move down to lo and the vacated slots are cleared.
func (l *ArrayList) shiftTailOverGap(lo, hi int32) {
	copy(l.es[lo:], l.es[hi:l.size])
	n := l.size - (hi - lo)
	for i := n; i < l.size; i++ {
		l.es[i] = nil
	}
	l.size = n
}

func (l *ArrayList) RemoveAll(c Collection) bool {
	return l.batchRemove(c, false, 0, l.size)
}

func (l *ArrayList) RetainAll(c Collection) bool {
	return l.batchRemove(c, true, 0, l.size)
}

// batchRemove is ArrayList.batchRemove: the elements of [from, end)
// whose membership in c is not complement are removed; if c.contains
// throws, the elements not yet examined are kept.
func (l *ArrayList) batchRemove(c Collection, complement bool, from, end int32) bool {
	requireNonNull(c == nil)
	es := l.es
	r := from
	for ; ; r++ {
		if r == end {
			return false
		}
		if c.Contains(es[r]) != complement {
			break
		}
	}
	w := r
	r++
	defer func() {
		p := recover()
		if p != nil {
			copy(es[w:], es[r:end])
			w += end - r
		}
		l.modCount += end - w
		l.shiftTailOverGap(w, end)
		if p != nil {
			panic(p)
		}
	}()
	for ; r < end; r++ {
		e := es[r]
		if c.Contains(e) == complement {
			es[w] = e
			w++
		}
	}
	return true
}

func (l *ArrayList) RemoveIf(p Predicate) bool { return l.removeIf(p, 0, l.size) }

// removeIf is ArrayList.removeIf(filter, i, end): the predicate sees
// every element of the range first, then the survivors are compacted.
func (l *ArrayList) removeIf(p Predicate, i, end int32) bool {
	requireNonNull(p == nil)
	expected := l.modCount
	es := l.es
	for i < end && !p(es[i]) {
		i++
	}
	if i < end {
		beg := i
		dead := make([]bool, end-beg)
		dead[0] = true
		for i = beg + 1; i < end; i++ {
			if p(es[i]) {
				dead[i-beg] = true
			}
		}
		if l.modCount != expected {
			panic(newConcurrentModification())
		}
		l.modCount++
		w := beg
		for i = beg; i < end; i++ {
			if !dead[i-beg] {
				es[w] = es[i]
				w++
			}
		}
		l.shiftTailOverGap(w, end)
		return true
	}
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
	return false
}

func (l *ArrayList) ForEach(f Consumer) {
	requireNonNull(f == nil)
	expected := l.modCount
	es, n := l.es, l.size
	for i := int32(0); l.modCount == expected && i < n; i++ {
		f(es[i])
	}
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
}

func (l *ArrayList) ReplaceAll(op UnaryOperator) {
	l.replaceAllRange(op, 0, l.size)
	l.modCount++
}

func (l *ArrayList) replaceAllRange(op UnaryOperator, i, end int32) {
	requireNonNull(op == nil)
	expected := l.modCount
	es := l.es
	for ; l.modCount == expected && i < end; i++ {
		es[i] = op(es[i])
	}
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
}

func (l *ArrayList) Sort(c Comparator) {
	expected := l.modCount
	sortObjects(l.es, 0, int(l.size), c)
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
	l.modCount++
}

func (l *ArrayList) Equals(o any) bool {
	if Same(o, any(l)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	expected := l.modCount
	var equal bool
	if ol, ok := o.(*ArrayList); ok {
		equal = l.equalsArrayList(ol)
	} else {
		equal = l.equalsRange(other, 0, l.size)
	}
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
	return equal
}

func (l *ArrayList) equalsRange(other List, from, to int32) bool {
	es := l.es
	if int(to) > len(es) {
		panic(newConcurrentModification())
	}
	oit := other.Iterator()
	for ; from < to; from++ {
		if !oit.HasNext() || !eq(es[from], oit.Next()) {
			return false
		}
	}
	return !oit.HasNext()
}

func (l *ArrayList) equalsArrayList(other *ArrayList) bool {
	otherMod := other.modCount
	s := l.size
	equal := s == other.size
	if equal {
		for i := int32(0); i < s; i++ {
			if !eq(l.es[i], other.es[i]) {
				equal = false
				break
			}
		}
	}
	if other.modCount != otherMod {
		panic(newConcurrentModification())
	}
	return equal
}

func (l *ArrayList) HashCode() int32 {
	expected := l.modCount
	h := l.hashCodeRange(0, l.size)
	if l.modCount != expected {
		panic(newConcurrentModification())
	}
	return h
}

func (l *ArrayList) hashCodeRange(from, to int32) int32 {
	es := l.es
	if int(to) > len(es) {
		panic(newConcurrentModification())
	}
	h := int32(1)
	for i := from; i < to; i++ {
		h = 31*h + ObjectsHashCode(es[i])
	}
	return h
}

func (l *ArrayList) Iterator() Iterator         { return &arrayItr{l: l, last: -1, expected: l.modCount} }
func (l *ArrayList) ListIterator() ListIterator { return l.ListIteratorAt(0) }

func (l *ArrayList) ListIteratorAt(index int32) ListIterator {
	l.rangeCheckForAdd(index)
	return &arrayListItr{arrayItr{l: l, cursor: index, last: -1, expected: l.modCount}}
}

func (l *ArrayList) SubList(from, to int32) List {
	subListRangeCheck(from, to, l.size)
	s := &arraySubList{root: l, offset: from, size: to - from}
	s.modCount = l.modCount
	s.self = s
	return s
}

// arrayItr is ArrayList.Itr.
type arrayItr struct {
	l        *ArrayList
	cursor   int32
	last     int32
	expected int32
}

func (it *arrayItr) Class_() *Class { return arrayListItrClass }
func (it *arrayItr) HasNext() bool  { return it.cursor != it.l.size }

func (it *arrayItr) check() {
	if it.l.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *arrayItr) Next() any {
	it.check()
	i := it.cursor
	if i >= it.l.size {
		panic(New0((*NoSuchElementException).Init0))
	}
	if i >= int32(len(it.l.es)) {
		panic(newConcurrentModification())
	}
	it.cursor = i + 1
	it.last = i
	return it.l.es[i]
}

func (it *arrayItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() {
		it.l.RemoveAt(it.last)
		it.cursor = it.last
		it.last = -1
		it.expected = it.l.modCount
	})
}

func (it *arrayItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	size := it.l.size
	i := it.cursor
	if i < size {
		es := it.l.es
		if i >= int32(len(es)) {
			panic(newConcurrentModification())
		}
		for ; i < size && it.l.modCount == it.expected; i++ {
			f(es[i])
		}
		it.cursor = i
		it.last = i - 1
		it.check()
	}
}

// arrayListItr is ArrayList.ListItr.
type arrayListItr struct{ arrayItr }

var arrayListListItrClass = jdkClass("java.util.ArrayList$ListItr", KindClass)

func (it *arrayListItr) Class_() *Class { return arrayListListItrClass }

func (it *arrayListItr) HasPrevious() bool    { return it.cursor != 0 }
func (it *arrayListItr) NextIndex() int32     { return it.cursor }
func (it *arrayListItr) PreviousIndex() int32 { return it.cursor - 1 }

func (it *arrayListItr) Previous() any {
	it.check()
	i := it.cursor - 1
	if i < 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	if i >= int32(len(it.l.es)) {
		panic(newConcurrentModification())
	}
	it.cursor = i
	it.last = i
	return it.l.es[i]
}

func (it *arrayListItr) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() { it.l.Set(it.last, e) })
}

func (it *arrayListItr) Add(e any) {
	it.check()
	asCME(func() {
		i := it.cursor
		it.l.AddAt(i, e)
		it.cursor = i + 1
		it.last = -1
		it.expected = it.l.modCount
	})
}

// arraySubList is ArrayList.SubList: a window on the root ArrayList.
// Every structural change goes to the root and updates the size and
// modification count of this sub-list and of each sub-list it was made
// from; every access checks the root's modification count.
type arraySubList struct {
	absList
	root   *ArrayList
	parent *arraySubList
	offset int32
	size   int32
}

func (*arraySubList) randomAccess() {}

func (s *arraySubList) Class_() *Class { return arraySubListClass }

func (s *arraySubList) check() {
	if s.root.modCount != s.modCount {
		panic(newConcurrentModification())
	}
}

func (s *arraySubList) Set(index int32, e any) any {
	checkIndex(index, s.size)
	s.check()
	old := s.root.es[s.offset+index]
	s.root.es[s.offset+index] = e
	return old
}

func (s *arraySubList) Get(index int32) any {
	checkIndex(index, s.size)
	s.check()
	return s.root.es[s.offset+index]
}

func (s *arraySubList) Size() int32 {
	s.check()
	return s.size
}

func (s *arraySubList) rangeCheckForAdd(index int32) {
	if index < 0 || index > s.size {
		panic(NewIndexOutOfBoundsException(outOfBoundsMsg(index, s.size)))
	}
}

func (s *arraySubList) AddAt(index int32, e any) {
	s.rangeCheckForAdd(index)
	s.check()
	s.root.AddAt(s.offset+index, e)
	s.updateSizeAndModCount(1)
}

func (s *arraySubList) RemoveAt(index int32) any {
	checkIndex(index, s.size)
	s.check()
	r := s.root.RemoveAt(s.offset + index)
	s.updateSizeAndModCount(-1)
	return r
}

func (s *arraySubList) removeRange(from, to int32) {
	s.check()
	s.root.removeRange(s.offset+from, s.offset+to)
	s.updateSizeAndModCount(from - to)
}

func (s *arraySubList) AddAll(c Collection) bool { return s.AddAllAt(s.size, c) }

func (s *arraySubList) AddAllAt(index int32, c Collection) bool {
	s.rangeCheckForAdd(index)
	if c == nil {
		panic(nullCollection("size", "c"))
	}
	n := c.Size()
	if n == 0 {
		return false
	}
	s.check()
	s.root.AddAllAt(s.offset+index, c)
	s.updateSizeAndModCount(n)
	return true
}

func (s *arraySubList) ReplaceAll(op UnaryOperator) {
	s.root.replaceAllRange(op, s.offset, s.offset+s.size)
}

func (s *arraySubList) RemoveAll(c Collection) bool { return s.batchRemove(c, false) }
func (s *arraySubList) RetainAll(c Collection) bool { return s.batchRemove(c, true) }

func (s *arraySubList) batchRemove(c Collection, complement bool) bool {
	s.check()
	old := s.root.size
	modified := s.root.batchRemove(c, complement, s.offset, s.offset+s.size)
	if modified {
		s.updateSizeAndModCount(s.root.size - old)
	}
	return modified
}

func (s *arraySubList) RemoveIf(p Predicate) bool {
	s.check()
	old := s.root.size
	modified := s.root.removeIf(p, s.offset, s.offset+s.size)
	if modified {
		s.updateSizeAndModCount(s.root.size - old)
	}
	return modified
}

func (s *arraySubList) ToArray() []any {
	s.check()
	return ownArray(append([]any{}, s.root.es[s.offset:s.offset+s.size]...))
}

func (s *arraySubList) Equals(o any) bool {
	if Same(o, any(s)) {
		return true
	}
	other, ok := o.(List)
	if !ok {
		return false
	}
	equal := s.root.equalsRange(other, s.offset, s.offset+s.size)
	s.check()
	return equal
}

func (s *arraySubList) HashCode() int32 {
	h := s.root.hashCodeRange(s.offset, s.offset+s.size)
	s.check()
	return h
}

func (s *arraySubList) IndexOf(o any) int32 {
	i := s.root.indexOfRange(o, s.offset, s.offset+s.size)
	s.check()
	if i >= 0 {
		return i - s.offset
	}
	return -1
}

func (s *arraySubList) LastIndexOf(o any) int32 {
	i := s.root.lastIndexOfRange(o, s.offset, s.offset+s.size)
	s.check()
	if i >= 0 {
		return i - s.offset
	}
	return -1
}

func (s *arraySubList) Contains(o any) bool { return s.IndexOf(o) >= 0 }

func (s *arraySubList) Iterator() Iterator         { return s.ListIterator() }
func (s *arraySubList) ListIterator() ListIterator { return s.ListIteratorAt(0) }

func (s *arraySubList) ListIteratorAt(index int32) ListIterator {
	s.check()
	s.rangeCheckForAdd(index)
	return &arraySubListItr{s: s, cursor: index, last: -1, expected: s.modCount}
}

func (s *arraySubList) SubList(from, to int32) List {
	subListRangeCheck(from, to, s.size)
	n := &arraySubList{root: s.root, parent: s, offset: s.offset + from, size: to - from}
	n.modCount = s.modCount
	n.self = n
	return n
}

func (s *arraySubList) updateSizeAndModCount(change int32) {
	for l := s; l != nil; l = l.parent {
		l.size += change
		l.modCount = s.root.modCount
	}
}

// arraySubListItr is the anonymous ListIterator of ArrayList.SubList.
type arraySubListItr struct {
	s        *arraySubList
	cursor   int32
	last     int32
	expected int32
}

func (it *arraySubListItr) check() {
	if it.s.root.modCount != it.expected {
		panic(newConcurrentModification())
	}
}

func (it *arraySubListItr) HasNext() bool { return it.cursor != it.s.size }

func (it *arraySubListItr) Next() any {
	it.check()
	i := it.cursor
	if i >= it.s.size {
		panic(New0((*NoSuchElementException).Init0))
	}
	if int(it.s.offset+i) >= len(it.s.root.es) {
		panic(newConcurrentModification())
	}
	it.cursor = i + 1
	it.last = i
	return it.s.root.es[it.s.offset+i]
}

func (it *arraySubListItr) HasPrevious() bool { return it.cursor != 0 }

func (it *arraySubListItr) Previous() any {
	it.check()
	i := it.cursor - 1
	if i < 0 {
		panic(New0((*NoSuchElementException).Init0))
	}
	if int(it.s.offset+i) >= len(it.s.root.es) {
		panic(newConcurrentModification())
	}
	it.cursor = i
	it.last = i
	return it.s.root.es[it.s.offset+i]
}

func (it *arraySubListItr) ForEachRemaining(f Consumer) {
	requireNonNull(f == nil)
	size := it.s.size
	i := it.cursor
	if i < size {
		es := it.s.root.es
		if int(it.s.offset+i) >= len(es) {
			panic(newConcurrentModification())
		}
		for ; i < size && it.s.root.modCount == it.expected; i++ {
			f(es[it.s.offset+i])
		}
		it.cursor = i
		it.last = i - 1
		it.check()
	}
}

func (it *arraySubListItr) NextIndex() int32     { return it.cursor }
func (it *arraySubListItr) PreviousIndex() int32 { return it.cursor - 1 }

func (it *arraySubListItr) Remove() {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() {
		it.s.RemoveAt(it.last)
		it.cursor = it.last
		it.last = -1
		it.expected = it.s.modCount
	})
}

func (it *arraySubListItr) Set(e any) {
	if it.last < 0 {
		panic(New0((*IllegalStateException).Init0))
	}
	it.check()
	asCME(func() { it.s.root.Set(it.s.offset+it.last, e) })
}

func (it *arraySubListItr) Add(e any) {
	it.check()
	asCME(func() {
		i := it.cursor
		it.s.AddAt(i, e)
		it.cursor = i + 1
		it.last = -1
		it.expected = it.s.modCount
	})
}
