package java

import (
	"strconv"
	"testing"
)

// Benchmarks of ArrayList, LinkedList and ArrayDeque, written to run
// unchanged against the engine they replaced (they use only the exported
// API), so the two can be compared: go test ./rt/java -run X -bench
// 'BenchmarkList|BenchmarkDeque' -benchtime 200ms -count 5, minimum of the
// runs.

const benchN = 10000

func benchList(n int) List {
	l := NewArrayList()
	for i := 0; i < n; i++ {
		l.Add(int32(i * 7919 % 10007))
	}
	return l
}

func BenchmarkListAdd(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchList(benchN)
	}
}

func BenchmarkListGet(b *testing.B) {
	l := benchList(benchN)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < benchN; j++ {
			l.Get(j)
		}
	}
}

func BenchmarkListIterate(b *testing.B) {
	l := benchList(benchN)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for it := l.Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkListForEach(b *testing.B) {
	l := benchList(benchN)
	n := 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.ForEach(func(any) { n++ })
	}
}

func BenchmarkListAddMiddle(b *testing.B) {
	for i := 0; i < b.N; i++ {
		l := NewArrayList()
		for j := int32(0); j < 2000; j++ {
			l.AddAt(j/2, j)
		}
	}
}

func BenchmarkListRemoveFront(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchList(2000)
		b.StartTimer()
		for l.Size() > 0 {
			l.RemoveAt(0)
		}
	}
}

func BenchmarkListRemoveIf(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchList(benchN)
		b.StartTimer()
		l.RemoveIf(func(e any) bool { return e.(int32)%2 == 0 })
	}
}

func BenchmarkListRemoveAll(b *testing.B) {
	drop := benchList(50)
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchList(2000)
		b.StartTimer()
		l.RemoveAll(drop)
	}
}

func BenchmarkListSort(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := NewArrayList()
		for j := 0; j < 5000; j++ {
			l.Add(strconv.Itoa(j * 7919 % 10007))
		}
		b.StartTimer()
		l.Sort(nil)
	}
}

func BenchmarkListIndexOf(b *testing.B) {
	l := benchList(1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < 100; j++ {
			l.IndexOf(int32(-1 - j))
		}
	}
}

func BenchmarkListSubList(b *testing.B) {
	l := benchList(1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := l.SubList(100, 900)
		for j := int32(0); j < 800; j++ {
			s.Get(j)
		}
		s.Add(int32(1))
		s.RemoveAt(s.Size() - 1)
	}
}

func BenchmarkListIteratorRemove(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchList(2000)
		b.StartTimer()
		for it := l.Iterator(); it.HasNext(); {
			if it.Next().(int32)%2 == 0 {
				IteratorRemove(it)
			}
		}
	}
}

func benchLinked(n int) *LinkedList {
	l := NewLinkedList()
	for i := 0; i < n; i++ {
		l.Add(int32(i))
	}
	return l
}

func BenchmarkListLinkedAdd(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchLinked(benchN)
	}
}

func BenchmarkListLinkedIterate(b *testing.B) {
	l := benchLinked(benchN)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for it := l.Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

func BenchmarkListLinkedGet(b *testing.B) {
	l := benchLinked(1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < 1000; j++ {
			l.Get(j)
		}
	}
}

func BenchmarkListLinkedIteratorRemove(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchLinked(2000)
		b.StartTimer()
		for it := l.Iterator(); it.HasNext(); {
			if it.Next().(int32)%2 == 0 {
				IteratorRemove(it)
			}
		}
	}
}

func BenchmarkListLinkedQueue(b *testing.B) {
	for i := 0; i < b.N; i++ {
		l := NewLinkedList()
		for j := int32(0); j < 2000; j++ {
			l.AddFirst(j)
			l.AddLast(j)
		}
		for l.Size() > 0 {
			l.PollFirst()
			l.PollLast()
		}
	}
}

func BenchmarkListLinkedRemoveIf(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		l := benchLinked(benchN)
		b.StartTimer()
		l.RemoveIf(func(e any) bool { return e.(int32)%2 == 0 })
	}
}

func BenchmarkDequeOfferPoll(b *testing.B) {
	for i := 0; i < b.N; i++ {
		d := NewArrayDeque()
		for j := int32(0); j < benchN; j++ {
			d.OfferLast(j)
		}
		for d.PollFirst() != nil {
		}
	}
}

func BenchmarkDequePushPopSteady(b *testing.B) {
	d := NewArrayDeque()
	for j := int32(0); j < 100; j++ {
		d.AddLast(j)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < benchN; j++ {
			d.AddLast(j)
			d.PollFirst()
		}
	}
}

func BenchmarkDequeBothEnds(b *testing.B) {
	for i := 0; i < b.N; i++ {
		d := NewArrayDeque()
		for j := int32(0); j < 2000; j++ {
			d.AddFirst(j)
			d.AddLast(j)
		}
		for d.Size() > 0 {
			d.PollFirst()
			d.PollLast()
		}
	}
}

func BenchmarkDequeIterate(b *testing.B) {
	d := NewArrayDeque()
	for j := int32(0); j < benchN; j++ {
		d.AddLast(j)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for it := d.Iterator(); it.HasNext(); {
			it.Next()
		}
	}
}

// BenchmarkDequeRemoveIf removes the even elements of a deque of
// 10,000 and refills it, with the timer running throughout (stopping it
// for setup measures the garbage collector more than the method).
func BenchmarkDequeRemoveIf(b *testing.B) {
	d := NewArrayDeque()
	for j := int32(0); j < benchN; j++ {
		d.AddLast(j)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.RemoveIf(func(e any) bool { return e.(int32)%2 == 0 })
		for j := int32(0); d.Size() < benchN; j += 2 {
			d.AddLast(j)
		}
	}
}

func BenchmarkDequeRemoveOccurrence(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		d := NewArrayDeque()
		for j := int32(0); j < 1000; j++ {
			d.AddLast(j)
		}
		b.StartTimer()
		for j := int32(500); j < 700; j++ {
			d.RemoveFirstOccurrence(j)
		}
	}
}

func BenchmarkDequeContains(b *testing.B) {
	d := NewArrayDeque()
	for j := int32(0); j < 1000; j++ {
		d.AddLast(j)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < 100; j++ {
			d.Contains(int32(-1 - j))
		}
	}
}
