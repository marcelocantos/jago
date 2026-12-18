package java

import (
	"fmt"
	"strings"
	"testing"
)

// Capacities, measured on JDK 21 through reflection on ArrayList's array
// (the capacity is not visible from a program, only its effects are, so
// the generators cannot pin it): the growth rule, the lazy first array,
// and what never shrinks it.

func alCap(l List) int { return len(l.(*ArrayList).elems) }

func alOf(n int) Collection {
	c := NewArrayList()
	for i := 0; i < n; i++ {
		c.Add(int32(i))
	}
	return c
}

// growth adds n elements one at a time and lists "size:capacity" at each
// change of capacity, as the JVM probe did.
func growth(l List, n int) string {
	var sb strings.Builder
	last := -1
	for i := 0; i < n; i++ {
		l.Add(int32(i))
		if c := alCap(l); c != last {
			fmt.Fprintf(&sb, "%d:%d ", i+1, c)
			last = c
		}
	}
	return sb.String()
}

func TestArrayListCapacityGrowth(t *testing.T) {
	for _, c := range []struct {
		name string
		l    List
		n    int
		want string
	}{
		{"default", NewArrayList(), 200, "1:10 11:15 16:22 23:33 34:49 50:73 74:109 110:163 164:244 "},
		{"cap0", NewArrayListCap(0), 50, "1:1 2:2 3:3 4:4 5:6 7:9 10:13 14:19 20:28 29:42 43:63 "},
		{"cap1", NewArrayListCap(1), 50, "1:1 2:2 3:3 4:4 5:6 7:9 10:13 14:19 20:28 29:42 43:63 "},
		{"cap5", NewArrayListCap(5), 50, "1:5 6:7 8:10 11:15 16:22 23:33 34:49 50:73 "},
		{"2000", NewArrayList(), 2000, "1:10 11:15 16:22 23:33 34:49 50:73 74:109 110:163 164:244 245:366 367:549 550:823 824:1234 1235:1851 1852:2776 "},
	} {
		if got := growth(c.l, c.n); got != c.want {
			t.Errorf("%s: capacity changes\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestArrayListCapacityOfConstruction(t *testing.T) {
	if got := alCap(NewArrayList()); got != 0 {
		t.Errorf("new ArrayList(): capacity %d, want 0", got)
	}
	if got := alCap(NewArrayListCap(0)); got != 0 {
		t.Errorf("new ArrayList(0): capacity %d, want 0", got)
	}
	for _, n := range []int{0, 1, 3, 10, 11, 25} {
		if got := alCap(NewArrayListOf(alOf(n))); got != n {
			t.Errorf("copy of %d elements: capacity %d, want %d", n, got, n)
		}
	}
	// A copy of three grows by one, not to ten.
	l := NewArrayListOf(alOf(3))
	l.Add("x")
	if got := alCap(l); got != 4 {
		t.Errorf("copy of 3, then add: capacity %d, want 4", got)
	}
}

func TestArrayListCapacityOfBulkAdds(t *testing.T) {
	type row struct {
		base, n          int // base -1: new ArrayList()
		bulk, two, twoAt int // capacities: addAll to empty; add, add, addAll; add, add, addAll(1, …)
	}
	// From the JVM probe: "addAll base B+N=bulk [2+N=two] [at1 2+N=twoAt]".
	for _, r := range []row{
		{-1, 0, 0, 10, 10}, {-1, 1, 10, 10, 10}, {-1, 2, 10, 10, 10}, {-1, 9, 10, 15, 15},
		{-1, 10, 10, 15, 15}, {-1, 11, 11, 15, 15}, {-1, 30, 30, 32, 32},
		{0, 0, 0, 2, 2}, {0, 1, 1, 3, 3}, {0, 2, 2, 4, 4}, {0, 9, 9, 11, 11},
		{0, 10, 10, 12, 12}, {0, 11, 11, 13, 13}, {0, 30, 30, 32, 32},
		{3, 0, 3, 3, 3}, {3, 1, 3, 3, 3}, {3, 2, 3, 4, 4}, {3, 9, 9, 11, 11},
		{3, 10, 10, 12, 12}, {3, 11, 11, 13, 13}, {3, 30, 30, 32, 32},
	} {
		mk := func() List {
			if r.base < 0 {
				return NewArrayList()
			}
			return NewArrayListCap(int32(r.base))
		}
		l := mk()
		l.AddAll(alOf(r.n))
		if got := alCap(l); got != r.bulk {
			t.Errorf("base %d, addAll of %d: capacity %d, want %d", r.base, r.n, got, r.bulk)
		}
		l = mk()
		l.Add(int32(1))
		l.Add(int32(2))
		l.AddAll(alOf(r.n))
		if got := alCap(l); got != r.two {
			t.Errorf("base %d, two adds, addAll of %d: capacity %d, want %d", r.base, r.n, got, r.two)
		}
		l = mk()
		l.Add(int32(1))
		l.Add(int32(2))
		l.AddAllAt(1, alOf(r.n))
		if got := alCap(l); got != r.twoAt {
			t.Errorf("base %d, two adds, addAll(1, …) of %d: capacity %d, want %d", r.base, r.n, got, r.twoAt)
		}
	}
	// A first element placed at an index, or at the front, takes the default ten.
	l := NewArrayList()
	l.AddAt(0, "x")
	if got := alCap(l); got != 10 {
		t.Errorf("add(0, x) on an empty list: capacity %d, want 10", got)
	}
	l = NewArrayList()
	l.AddAll(alOf(0))
	l.AddAllAt(0, alOf(3))
	if got := alCap(l); got != 10 {
		t.Errorf("addAll(0, three) on an empty list: capacity %d, want 10", got)
	}
}

func TestArrayListCapacityNeverShrinks(t *testing.T) {
	l := NewArrayList()
	for i := 0; i < 30; i++ {
		l.Add(int32(i))
	}
	if alCap(l) != 33 {
		t.Fatalf("30 elements: capacity %d, want 33", alCap(l))
	}
	l.RemoveIf(func(e any) bool { return e.(int32) > 3 })
	if alCap(l) != 33 || l.Size() != 4 {
		t.Errorf("after removeIf: capacity %d size %d, want 33 and 4", alCap(l), l.Size())
	}
	l.SubList(1, 3).Clear()
	if alCap(l) != 33 {
		t.Errorf("after subList clear: capacity %d, want 33", alCap(l))
	}
	l.Clear()
	l.Add("x")
	if alCap(l) != 33 {
		t.Errorf("after clear and add: capacity %d, want 33", alCap(l))
	}
}

// A collection whose size() disagrees with its toArray(): ArrayList,
// LinkedList and ArrayDeque take what it holds, not what size() claims
// (measured on JDK 21 for addAll and the copy constructors).
type liar struct {
	Collection
	items []any
	size  int32
}

func (c liar) Size() int32    { return c.size }
func (c liar) ToArray() []any { return append([]any(nil), c.items...) }
func (c liar) IsEmpty() bool  { return c.size == 0 }
func (c liar) Iterator() Iterator {
	return NewArrayListOf(arraysAsList(c.items)).Iterator()
}
func (c liar) ForEach(f Consumer) {
	for _, e := range c.items {
		f(e)
	}
}

func arraysAsList(a []any) Collection {
	l := NewArrayList()
	for _, e := range a {
		l.Add(e)
	}
	return l
}

func TestArrayListTakesToArrayNotSize(t *testing.T) {
	for _, sz := range []int32{0, 2, 5} {
		c := liar{items: []any{"a", "b", "c"}, size: sz}
		l := NewArrayList()
		if !l.AddAll(c) || l.Size() != 3 || l.ToString() != "[a, b, c]" {
			t.Errorf("addAll with size %d: %s (size %d)", sz, l.ToString(), l.Size())
		}
		m := NewArrayListOf(c)
		if m.Size() != 3 || alCap(m) != 3 {
			t.Errorf("copy with size %d: size %d capacity %d", sz, m.Size(), alCap(m))
		}
		k := NewLinkedList()
		if !k.AddAll(c) || k.ToString() != "[a, b, c]" {
			t.Errorf("LinkedList.addAll with size %d: %s", sz, k.ToString())
		}
		if k = NewLinkedListOf(c); k.ToString() != "[a, b, c]" {
			t.Errorf("LinkedList copy with size %d: %s", sz, k.ToString())
		}
		if d := NewArrayDequeOf(c); d.ToString() != "[a, b, c]" {
			t.Errorf("ArrayDeque copy with size %d: %s", sz, d.ToString())
		}
	}
}

// toArray of an empty list is a new array each time, however empty: two of
// them are never the same array (D87 refuses to say they are).
func TestToArrayOfEmptyHasIdentity(t *testing.T) {
	for name, c := range map[string]Collection{
		"ArrayList":  NewArrayList(),
		"sub-list":   NewArrayList().SubList(0, 0),
		"LinkedList": NewLinkedList(),
		"ArrayDeque": NewArrayDeque(),
	} {
		a, b := c.ToArray(), c.ToArray()
		if Same(any(a), any(b)) || !Same(any(a), any(a)) {
			t.Errorf("%s: toArray() of an empty collection is not a fresh array", name)
		}
	}
}
