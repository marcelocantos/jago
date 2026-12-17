// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import "testing"

func TestPageCount(t *testing.T) {
	for _, c := range []struct {
		page, rows int
		count      bool
	}{
		{0, 0, false}, {0, 1, false}, {0, 2, true}, {1, 0, true}, {1, 1, false}, {1, 2, true},
	} {
		if got := (pageRequest{int32(c.page), 2}).needsCount(c.rows); got != c.count {
			t.Fatal(c)
		}
	}
	for _, c := range []pageRequest{{-1, 1}, {1, 0}, {2147483647, 2}} {
		if c.valid() {
			t.Fatalf("accepted %v", c)
		}
	}
}
