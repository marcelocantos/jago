// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
	"testing"
	"time"
)

// A function given to a ConcurrentHashMap's compute family that updates
// that map: what the JVM does (measured on JDK 21) and what this runtime
// must do.

// caught runs f and reports the message of the Throwable it throws, or
// "ok". A recursive update that deadlocks fails the test after ten seconds
// instead of hanging it.
func caught(f func()) string {
	done := make(chan string, 1)
	go func() { done <- caughtHere(f) }()
	select {
	case msg := <-done:
		return msg
	case <-time.After(10 * time.Second):
		panic("deadlock: a function's update of its own map did not throw")
	}
}

func caughtHere(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			if t, ok := r.(Throwable); ok {
				msg = t.GetMessage()
				return
			}
			panic(r)
		}
	}()
	f()
	return "ok"
}

func intKeys(m Map, keys ...int32) {
	for _, k := range keys {
		m.Put(BoxInt(k), BoxInt(0))
	}
}

func TestRecursiveUpdate(t *testing.T) {
	i := BoxInt
	cases := []struct {
		name string
		run  func(m Map)
		want string // the outcome, then the map
	}{
		// An empty bin is reserved while the function runs: an update of
		// that bin throws; one of another bin goes ahead.
		{"cia empty, nested put in another bin", func(m Map) {
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any { m.Put(i(2), i(9)); return i(1) })
		}, "ok {1=1, 2=9}"},
		{"cia empty, nested cia in another bin", func(m Map) {
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any {
				m.(*ConcurrentHashMap).ComputeIfAbsent(i(2), func(any) any { return i(7) })
				return i(1)
			})
		}, "ok {1=1, 2=7}"},
		{"cia empty, nested put in the same bin", func(m Map) {
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any { m.Put(i(17), i(9)); return i(1) })
		}, "Recursive update {}"},
		{"cia empty, nested cia of the same key", func(m Map) {
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(5), func(any) any {
				m.(*ConcurrentHashMap).ComputeIfAbsent(i(5), func(any) any { return i(7) })
				return i(1)
			})
		}, "Recursive update {}"},
		{"compute empty, nested put in the same bin", func(m Map) {
			m.(*ConcurrentHashMap).Compute(i(1), func(any, any) any { m.Put(i(33), i(9)); return i(1) })
		}, "Recursive update {}"},
		{"compute empty, nested remove in the same bin", func(m Map) { m.(*ConcurrentHashMap).Compute(i(1), func(any, any) any { m.Remove(i(17)); return i(1) }) }, "Recursive update {}"},
		{"read of the reserved bin", func(m Map) {
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any { m.Get(i(1)); m.Size(); m.ContainsKey(i(17)); return i(1) })
		}, "ok {1=1}"},
		// A bin that has nodes is not reserved: the other keys of it can be
		// updated, but a node added behind the function's back is found out.
		{"merge, nested put in the same bin", func(m Map) {
			m.Put(i(1), i(0))
			m.(*ConcurrentHashMap).Merge(i(1), i(5), func(any, any) any { m.Put(i(17), i(9)); return i(1) })
		}, "ok {1=1, 17=9}"},
		{"cia, bin has a node, nested replace of it", func(m Map) {
			m.Put(i(17), i(0))
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any { m.Put(i(17), i(9)); return i(1) })
		}, "ok {17=9, 1=1}"},
		{"cia, bin has a node, nested add to the bin", func(m Map) {
			m.Put(i(17), i(0))
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any { m.Put(i(33), i(9)); return i(1) })
		}, "Recursive update {17=0, 33=9}"},
		// A doubling while a bin is reserved throws.
		{"cia empty, nested puts that double the table", func(m Map) {
			for k := int32(0); k < 11; k++ {
				m.Put(i(k*100+3), i(k))
			}
			m.(*ConcurrentHashMap).ComputeIfAbsent(i(1), func(any) any {
				for k := int32(0); k < 10; k++ {
					m.Put(i(1000+k*2+1), i(k))
				}
				return i(1)
			})
		}, "Recursive update *"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := NewConcurrentHashMap()
			got := caught(func() { c.run(m) })
			if got != "ok" {
				got += " " + m.ToString()
			} else {
				got = "ok " + m.ToString()
			}
			if c.want == "Recursive update *" {
				if len(got) < 16 || got[:16] != "Recursive update" {
					t.Errorf("got %s", got)
				}
				return
			}
			if got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// Another goroutine's update of the map waits for the function; the
// function's own nested update does not.
func TestRecursiveUpdateOtherGoroutineWaits(t *testing.T) {
	m := NewConcurrentHashMap()
	inFn, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.(*ConcurrentHashMap).ComputeIfAbsent(BoxInt(1), func(any) any {
			close(inFn)
			<-release
			m.Put(BoxInt(2), BoxInt(2)) // nested: goes ahead
			return BoxInt(1)
		})
	}()
	<-inFn
	put := make(chan struct{})
	go func() {
		m.Put(BoxInt(3), BoxInt(3)) // another goroutine: waits
		close(put)
	}()
	select {
	case <-put:
		t.Fatal("another goroutine's put did not wait for the function")
	case <-time.After(100 * time.Millisecond):
	}
	// A read does not wait.
	if v := m.Get(BoxInt(9)); v != nil {
		t.Fatal(v)
	}
	close(release)
	wg.Wait()
	<-put
	if got := m.ToString(); got != "{1=1, 2=2, 3=3}" {
		t.Errorf("got %s", got)
	}
}

// Many goroutines each updating the map recursively get their own
// exceptions and leave the map usable.
func TestRecursiveUpdateConcurrent(t *testing.T) {
	m := NewConcurrentHashMap()
	var wg sync.WaitGroup
	errs := make([]string, 8)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := BoxInt(int32(g * 16)) // one bin: every key is 0 mod 16
			errs[g] = caught(func() {
				m.(*ConcurrentHashMap).ComputeIfAbsent(k, func(any) any {
					m.Put(BoxInt(int32(g*16+256)), BoxInt(1)) // the same bin
					return BoxInt(1)
				})
			})
		}()
	}
	wg.Wait()
	for g, e := range errs {
		if e != "Recursive update" {
			t.Errorf("goroutine %d: %s", g, e)
		}
	}
	m.Put(BoxInt(1), BoxInt(1))
	if got := m.ToString(); got != "{1=1}" {
		t.Error(got)
	}
}
