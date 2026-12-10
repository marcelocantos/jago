// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "testing"

// A String[] cannot be seen as an Object[] (D2): the cast fails loudly
// where it used to copy, losing write-through and ArrayStoreException.
func TestCastObjectArrayRefusesNarrowerArrays(t *testing.T) {
	objs := []any{SAny("a"), nil}
	if got := CastObjectArray(any(objs)); &got[0] != &objs[0] {
		t.Error("an Object[] must come back as itself")
	}
	if CastObjectArray(nil) != nil {
		t.Error("null casts to null")
	}
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("a []string was copied into an Object[]")
			}
			th := Caught(r)
			if _, ok := th.Self().(*UnsupportedOperationException); !ok {
				t.Fatalf("panic %v is not UnsupportedOperationException", r)
			}
		}()
		CastObjectArray(any([]string{"a"}))
	}()
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("an int[] is not an Object[]")
			}
		}()
		CastObjectArray(any([]int32{1}))
	}()
}
