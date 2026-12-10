// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"runtime"
	"sync"
	"unsafe"
	"weak"
)

// The JDK compares some comparators by identity:
// Collections.reverseOrder(Collections.reverseOrder()) is natural order,
// reverseOrder of natural order is the reverse order, and reverseOrder
// of a reversed comparator is the comparator it reversed (so its
// exceptions name its own parameters, measured: "c1" where a re-reversed
// one would say "c2"). A Comparator is a Go func, which has no identity
// Go can compare, so the runtime's singletons are package variables and
// a reversed comparator is registered by the address of its closure.

// comparableArgs is the bridge compare(Object, Object) of
// Comparators.NaturalOrderComparator and Collections.ReverseComparator,
// whose compare takes two Comparables: both are cast first.
func comparableArgs(a, b any) {
	if a != nil && !IsComparable(a) {
		panic(classCast(a, comparableClass))
	}
	if b != nil && !IsComparable(b) {
		panic(classCast(b, comparableClass))
	}
}

var (
	naturalOrderCmp Comparator = func(a, b any) int32 { comparableArgs(a, b); return naturalCompare(a, b, "c1") }
	reverseOrderCmp Comparator = func(a, b any) int32 { comparableArgs(a, b); return naturalCompare(b, a, "c2") }
	// reversedOf maps the closure address (a uintptr, so the map does
	// not keep the closure alive) of a reversed comparator to the
	// comparator it reverses; a cleanup removes the entry when the
	// closure is collected.
	reversedOf sync.Map
)

// funcID is the address of a func value's closure: the same for copies
// of one func value, different for two closures.
func funcID(f Comparator) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&f)) }

// collectionsReverseOrder is Collections.reverseOrder(Comparator) and
// Comparator.reversed().
func collectionsReverseOrder(c Comparator) Comparator {
	if c == nil {
		return reverseOrderCmp
	}
	switch funcID(c) {
	case funcID(reverseOrderCmp):
		return naturalOrderCmp
	case funcID(naturalOrderCmp):
		return reverseOrderCmp
	}
	if e, ok := reversedOf.Load(uintptr(funcID(c))); ok {
		// The entry is this closure's, not a dead one's whose address
		// was reused before its cleanup ran.
		if r := e.(reversedEntry); unsafe.Pointer(r.self.Value()) == funcID(c) {
			return r.inner
		}
	}
	r := Comparator(func(t1, t2 any) int32 { return c(t2, t1) })
	id := funcID(r)
	reversedOf.Store(uintptr(id), reversedEntry{self: weak.Make((*byte)(id)), inner: c})
	runtime.AddCleanup((*byte)(id), func(k uintptr) { reversedOf.Delete(k) }, uintptr(id))
	return r
}

type reversedEntry struct {
	self  weak.Pointer[byte]
	inner Comparator
}
