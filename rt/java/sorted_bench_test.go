// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"fmt"
	"math/rand"
	"testing"
)

// Benchmarks for TreeMap/TreeSet and the merge sort (🎯T36). They use only
// names that exist in the implementation they replaced, so the same file
// measures both.

func benchKeys(n int, seed int64) []any {
	r := rand.New(rand.NewSource(seed))
	ks := make([]any, n)
	for i, v := range r.Perm(n * 4)[:n] {
		ks[i] = BoxInt(int32(v))
	}
	return ks
}

func benchTree(n int) (*TreeMap, []any) {
	ks := benchKeys(n, 1)
	m := NewTreeMap()
	for _, k := range ks {
		m.Put(k, k)
	}
	return m, ks
}

func BenchmarkTreeMapPut(b *testing.B) {
	ks := benchKeys(10000, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := NewTreeMap()
		for _, k := range ks {
			m.Put(k, k)
		}
	}
}

func BenchmarkTreeMapGet(b *testing.B) {
	m, ks := benchTree(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, k := range ks {
			m.Get(k)
		}
	}
}

func BenchmarkTreeMapRemove(b *testing.B) {
	ks := benchKeys(10000, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		m := NewTreeMap()
		for _, k := range ks {
			m.Put(k, k)
		}
		b.StartTimer()
		for _, k := range ks {
			m.Remove(k)
		}
	}
}

func BenchmarkTreeMapIterate(b *testing.B) {
	m, _ := benchTree(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for it := m.EntrySet().Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkTreeMapNavigate(b *testing.B) {
	m, ks := benchTree(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, k := range ks {
			m.FloorKey(k)
			m.CeilingKey(k)
		}
	}
}

func BenchmarkTreeMapSubMapIterate(b *testing.B) {
	m, _ := benchTree(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := m.SubMap(BoxInt(5000), BoxInt(30000))
		for it := s.EntrySet().Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkTreeMapBuildSorted(b *testing.B) {
	m, _ := benchTree(10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		NewTreeMapOfSorted(m)
	}
}

func BenchmarkTreeMapPollFirst(b *testing.B) {
	ks := benchKeys(10000, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		m := NewTreeMap()
		for _, k := range ks {
			m.Put(k, k)
		}
		b.StartTimer()
		for m.Size() > 0 {
			m.PollFirstEntry()
		}
	}
}

func BenchmarkTreeSetAdd(b *testing.B) {
	ks := benchKeys(10000, 2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := NewTreeSet()
		for _, k := range ks {
			s.Add(k)
		}
	}
}

func sortInput(kind string, n int) []any {
	r := rand.New(rand.NewSource(7))
	a := make([]any, n)
	for i := range a {
		var v int32
		switch kind {
		case "random":
			v = r.Int31()
		case "sorted":
			v = int32(i)
		case "reversed":
			v = int32(n - i)
		case "runs":
			v = int32(i%64) + int32(i/64)*3
		case "dups":
			v = int32(r.Intn(8))
		}
		a[i] = BoxInt(v)
	}
	return a
}

func benchSort(b *testing.B, kind string, c Comparator) {
	src := sortInput(kind, 20000)
	buf := make([]any, len(src))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(buf, src)
		sortObjects(buf, 0, len(buf), c)
	}
}

func intCmp(a, b any) int32 { return IntCompare(*a.(*int32), *b.(*int32)) }

func BenchmarkSortRandomNatural(b *testing.B)    { benchSort(b, "random", nil) }
func BenchmarkSortRandomComparator(b *testing.B) { benchSort(b, "random", intCmp) }
func BenchmarkSortSorted(b *testing.B)           { benchSort(b, "sorted", intCmp) }
func BenchmarkSortReversed(b *testing.B)         { benchSort(b, "reversed", intCmp) }
func BenchmarkSortRuns(b *testing.B)             { benchSort(b, "runs", intCmp) }
func BenchmarkSortDuplicates(b *testing.B)       { benchSort(b, "dups", intCmp) }

func BenchmarkArraysSortWith(b *testing.B) {
	src := sortInput("random", 20000)
	buf := make([]any, len(src))
	id := func(x any) any { return x }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(buf, src)
		ArraysSortWith(buf, intCmp, id)
	}
}

func BenchmarkSortStringsNatural(b *testing.B) {
	r := rand.New(rand.NewSource(9))
	src := make([]any, 20000)
	for i := range src {
		src[i] = fmt.Sprint("key", r.Int31())
	}
	buf := make([]any, len(src))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(buf, src)
		sortObjects(buf, 0, len(buf), nil)
	}
}

func BenchmarkTreeMapPutStrings(b *testing.B) {
	r := rand.New(rand.NewSource(9))
	ks := make([]any, 10000)
	for i := range ks {
		ks[i] = fmt.Sprint("key", r.Int31())
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := NewTreeMap()
		for _, k := range ks {
			m.Put(k, k)
		}
	}
}
