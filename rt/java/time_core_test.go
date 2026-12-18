// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

// The calendar conversions against Go's own proleptic Gregorian calendar
// for years 1 to 9999, and against each other over the whole range of the
// library.
func TestISOCalendarAgainstGo(t *testing.T) {
	for day := int64(-719162); day <= 2932896; day++ {
		y, m, d := isoCivilFromDays(day)
		gy, gm, gd := time.Unix(day*86400, 0).UTC().Date()
		if int(y) != gy || int(m) != int(gm) || int(d) != gd {
			t.Fatalf("day %d: got %d-%d-%d, Go says %d-%d-%d", day, y, m, d, gy, gm, gd)
		}
		if back := isoDaysFromCivil(y, m, d); back != day {
			t.Fatalf("day %d: %d-%d-%d converts back to %d", day, y, m, d, back)
		}
		if ld := LocalDateOfEpochDay(day); int64(ld.year) != y || ld.month != m || ld.day != d {
			t.Fatalf("day %d: LocalDateOfEpochDay gives %d-%d-%d, not %d-%d-%d", day, ld.year, ld.month, ld.day, y, m, d)
		}
	}
}

func TestISOCalendarRoundTripAtTheLimits(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	days := []int64{-365243219528, -365243219163, -365243219162, -365243219161, 365241780471, 365241780472, 365241780800, 0, -1, 1}
	for i := 0; i < 200000; i++ {
		days = append(days, r.Int63n(2*365243219528+1)-365243219528)
	}
	for _, day := range days {
		y, m, d := isoCivilFromDays(day)
		if day >= minEpochDay && day <= maxEpochDay {
			if ld := LocalDateOfEpochDay(day); int64(ld.year) != y || ld.month != m || ld.day != d {
				t.Fatalf("day %d: LocalDateOfEpochDay gives %d-%d-%d, not %d-%d-%d", day, ld.year, ld.month, ld.day, y, m, d)
			}
		}
		if m < 1 || m > 12 || d < 1 || d > monthLength(m, isLeap(y)) {
			t.Fatalf("day %d: %d-%d-%d is not a date", day, y, m, d)
		}
		if back := isoDaysFromCivil(y, m, d); back != day {
			t.Fatalf("day %d: %d-%d-%d converts back to %d", day, y, m, d, back)
		}
	}
}

func TestExactArithmetic(t *testing.T) {
	edges := []int64{0, 1, -1, 2, -2, 3, math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1,
		1 << 31, -(1 << 31), 1 << 32, 1 << 62, -(1 << 62), 3037000499, 3037000500, -3037000500, 1000000000, 86400}
	r := rand.New(rand.NewSource(2))
	for i := 0; i < 20000; i++ {
		edges = append(edges, r.Int63()>>uint(r.Intn(63))*int64(1-2*r.Intn(2)))
	}
	min, max := big.NewInt(math.MinInt64), big.NewInt(math.MaxInt64)
	fits := func(v *big.Int) bool { return v.Cmp(min) >= 0 && v.Cmp(max) <= 0 }
	panics := func(f func() int64) (r int64, p bool) {
		defer func() { p = recover() != nil }()
		return f(), false
	}
	for _, a := range edges[:80] {
		for _, b := range edges {
			want := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
			got, p := panics(func() int64 { return mulExact(a, b) })
			if p == fits(want) || !p && big.NewInt(got).Cmp(want) != 0 {
				t.Fatalf("mulExact(%d, %d) = %d, panic %v; want %s", a, b, got, p, want)
			}
			want = new(big.Int).Add(big.NewInt(a), big.NewInt(b))
			got, p = panics(func() int64 { return addExact(a, b) })
			if p == fits(want) || !p && big.NewInt(got).Cmp(want) != 0 {
				t.Fatalf("addExact(%d, %d) = %d, panic %v; want %s", a, b, got, p, want)
			}
		}
	}
}
