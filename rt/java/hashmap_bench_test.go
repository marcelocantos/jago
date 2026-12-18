// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
	"testing"
)

// Benchmarks for the hashed maps and sets: what a Spring application does
// with HashMap, LinkedHashMap, HashSet and ConcurrentHashMap (build, look
// up, iterate, remove, merge). They use only the constructors and the Map
// and Set interfaces, so any implementation behind the same API is
// measured against the one it replaces.

const mapBenchN = 2000

var (
	mapBenchStrs = func() []any {
		out := make([]any, mapBenchN)
		for i := range out {
			out[i] = "key-" + strconv.Itoa(i*7919%100003)
		}
		return out
	}()
	mapBenchMiss = func() []any {
		out := make([]any, mapBenchN)
		for i := range out {
			out[i] = "absent-" + strconv.Itoa(i)
		}
		return out
	}()
	mapBenchInts = func() []any {
		out := make([]any, mapBenchN)
		for i := range out {
			out[i] = BoxInt(int32(i*31 - 500))
		}
		return out
	}()
)

// benchKey is a key whose hash code collides in groups of 64 and that is
// Comparable<itself>: the bins it fills turn into trees.
type benchKey struct{ id int32 }

var benchKeyClass = NewClass("bench.Key", "Key", KindClass).ComparableSelf()

func (k *benchKey) Class_() *Class        { return benchKeyClass }
func (k *benchKey) HashCode() int32       { return k.id / 64 * 0x1111 }
func (k *benchKey) Equals(o any) bool     { x, ok := o.(*benchKey); return ok && x.id == k.id }
func (k *benchKey) ToString() string      { return "K" + strconv.Itoa(int(k.id)) }
func (k *benchKey) CompareTo(o any) int32 { return k.id - o.(*benchKey).id }

var mapBenchColliding = func() []any {
	out := make([]any, mapBenchN)
	for i := range out {
		out[i] = &benchKey{int32(i)}
	}
	return out
}()

func mapBenchFill(m Map, keys []any) {
	for i, k := range keys {
		m.Put(k, BoxInt(int32(i)))
	}
}

func benchPut(b *testing.B, mk func() Map, keys []any) {
	for i := 0; i < b.N; i++ {
		m := mk()
		mapBenchFill(m, keys)
		if m.Size() == 0 {
			b.Fatal("empty")
		}
	}
}

func benchGet(b *testing.B, mk func() Map, keys, probe []any) {
	m := mk()
	mapBenchFill(m, keys)
	b.ResetTimer()
	n := 0
	for i := 0; i < b.N; i++ {
		for _, k := range probe {
			if m.Get(k) != nil {
				n++
			}
		}
	}
	_ = n
}

func BenchmarkMapHashPutString(b *testing.B) { benchPut(b, NewHashMap, mapBenchStrs) }
func BenchmarkMapHashPutInt(b *testing.B)    { benchPut(b, NewHashMap, mapBenchInts) }
func BenchmarkMapHashPutPresized(b *testing.B) {
	benchPut(b, func() Map { return NewHashMapCap(mapBenchN * 2) }, mapBenchStrs)
}
func BenchmarkMapHashGetHit(b *testing.B)  { benchGet(b, NewHashMap, mapBenchStrs, mapBenchStrs) }
func BenchmarkMapHashGetMiss(b *testing.B) { benchGet(b, NewHashMap, mapBenchStrs, mapBenchMiss) }
func BenchmarkMapHashGetInt(b *testing.B)  { benchGet(b, NewHashMap, mapBenchInts, mapBenchInts) }
func BenchmarkMapTreePut(b *testing.B) {
	benchPut(b, func() Map { return NewHashMapCap(512) }, mapBenchColliding)
}
func BenchmarkMapTreeGet(b *testing.B) {
	benchGet(b, func() Map { return NewHashMapCap(512) }, mapBenchColliding, mapBenchColliding)
}
func BenchmarkMapLinkedPut(b *testing.B) { benchPut(b, NewLinkedHashMap, mapBenchStrs) }
func BenchmarkMapLinkedGet(b *testing.B) { benchGet(b, NewLinkedHashMap, mapBenchStrs, mapBenchStrs) }
func BenchmarkMapConcurrentPut(b *testing.B) {
	benchPut(b, NewConcurrentHashMap, mapBenchStrs)
}
func BenchmarkMapConcurrentGet(b *testing.B) {
	benchGet(b, NewConcurrentHashMap, mapBenchStrs, mapBenchStrs)
}

func BenchmarkMapHashIterate(b *testing.B) {
	m := NewHashMap()
	mapBenchFill(m, mapBenchStrs)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n := 0
		for it := m.EntrySet().Iterator(); it.HasNext(); {
			it.Next()
			n++
		}
		if n != int(m.Size()) {
			b.Fatal(n)
		}
	}
}

func BenchmarkMapHashKeySetIterate(b *testing.B) {
	m := NewHashMap()
	mapBenchFill(m, mapBenchStrs)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n := 0
		for it := m.KeySet().Iterator(); it.HasNext(); {
			it.Next()
			n++
		}
	}
}

func BenchmarkMapConcurrentIterate(b *testing.B) {
	m := NewConcurrentHashMap()
	mapBenchFill(m, mapBenchStrs)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for it := m.EntrySet().Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkMapHashRemove(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		m := NewHashMap()
		mapBenchFill(m, mapBenchStrs)
		b.StartTimer()
		for _, k := range mapBenchStrs {
			m.Remove(k)
		}
	}
}

func BenchmarkMapHashMerge(b *testing.B) {
	add := func(x, y any) any { return BoxInt(*x.(*int32) + *y.(*int32)) }
	one := BoxInt(1)
	for i := 0; i < b.N; i++ {
		m := NewHashMap()
		for j := 0; j < 4; j++ {
			for _, k := range mapBenchStrs[:500] {
				m.Merge(k, one, add)
			}
		}
	}
}

func BenchmarkMapHashComputeIfAbsent(b *testing.B) {
	mk := func(k any) any { return BoxInt(1) }
	for i := 0; i < b.N; i++ {
		m := NewHashMap()
		for j := 0; j < 2; j++ {
			for _, k := range mapBenchStrs {
				m.ComputeIfAbsent(k, mk)
			}
		}
	}
}

func BenchmarkMapHashCopy(b *testing.B) {
	m := NewHashMap()
	mapBenchFill(m, mapBenchStrs)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := NewHashMapOf(m)
		if c.Size() != m.Size() {
			b.Fatal("size")
		}
	}
}

func BenchmarkMapHashForEach(b *testing.B) {
	m := NewHashMap()
	mapBenchFill(m, mapBenchStrs)
	n := 0
	f := func(k, v any) { n++ }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.ForEach(f)
	}
}

func BenchmarkSetHashAddContains(b *testing.B) {
	for i := 0; i < b.N; i++ {
		s := NewHashSet()
		for _, k := range mapBenchStrs {
			s.Add(k)
		}
		for _, k := range mapBenchStrs {
			if !s.Contains(k) {
				b.Fatal("missing")
			}
		}
	}
}

func BenchmarkSetLinkedAddIterate(b *testing.B) {
	for i := 0; i < b.N; i++ {
		s := NewLinkedHashSet()
		for _, k := range mapBenchStrs {
			s.Add(k)
		}
		for it := s.Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkMapHashToString(b *testing.B) {
	m := NewHashMap()
	mapBenchFill(m, mapBenchStrs[:200])
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.ToString()
	}
}

func BenchmarkMapHashEquals(b *testing.B) {
	m, c := NewHashMap(), NewHashMap()
	mapBenchFill(m, mapBenchStrs)
	mapBenchFill(c, mapBenchStrs)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !m.Equals(c) {
			b.Fatal("unequal")
		}
	}
}

func BenchmarkMapConcurrentComputeIfAbsent(b *testing.B) {
	mk := func(k any) any { return BoxInt(1) }
	for i := 0; i < b.N; i++ {
		m := NewConcurrentHashMap()
		for j := 0; j < 2; j++ {
			for _, k := range mapBenchStrs {
				m.ComputeIfAbsent(k, mk)
			}
		}
	}
}

func BenchmarkMapConcurrentMerge(b *testing.B) {
	add := func(a, b any) any { return a }
	for i := 0; i < b.N; i++ {
		m := NewConcurrentHashMap()
		for j := 0; j < 2; j++ {
			for _, k := range mapBenchStrs {
				m.Merge(k, BoxInt(1), add)
			}
		}
	}
}
