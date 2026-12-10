// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestZoneRulesAgainstJDK compares the runtime's region zones with the
// offset function the JDK's own tz database has, for the 64 zones in
// testdata/zones/sample.txt (written by gen/zones/Gen.java sample, on
// JDK 21.0.13.1 with tz database 2026f; JDK 25.0.5.1 gave the same for
// all 604 zones): the offset before the first transition, at every
// transition and the second before it, every second day between them
// until 2100, and in seven windows of years far in the future. The
// runtime uses Go's embedded tz database (2026c).
func TestZoneRulesAgainstJDK(t *testing.T) {
	f, err := os.Open("testdata/zones/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type step struct{ at, off int64 }
	type block struct {
		id      string
		initial int64
		trans   []step
		windows [][]step
	}
	var blocks []*block
	var cur *block
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			t.Log(line)
			continue
		}
		p := strings.Fields(line)
		switch p[0] {
		case "Z":
			cur = &block{id: p[1]}
			cur.initial, _ = strconv.ParseInt(p[2], 10, 64)
			blocks = append(blocks, cur)
		case "T":
			a, _ := strconv.ParseInt(p[1], 10, 64)
			o, _ := strconv.ParseInt(p[2], 10, 64)
			cur.trans = append(cur.trans, step{a, o})
		case "W":
			a, _ := strconv.ParseInt(p[1], 10, 64)
			o, _ := strconv.ParseInt(p[2], 10, 64)
			cur.windows = append(cur.windows, []step{{a, o}})
		}
	}
	if len(blocks) < 40 {
		t.Fatalf("only %d zones in the sample", len(blocks))
	}
	checked := 0
	for _, b := range blocks {
		z := ZoneIdOf(b.id)
		at := func(sec int64) int64 { return int64(z.offsetSecondsAt(sec)) }
		if got := at(-1 << 55); got != b.initial {
			t.Errorf("%s: before the first transition %d, JDK %d", b.id, got, b.initial)
		}
		cur := b.initial
		next := 0
		expect := func(sec int64) int64 {
			for next < len(b.trans) && b.trans[next].at <= sec {
				cur = b.trans[next].off
				next++
			}
			return cur
		}
		prev := b.initial
		for _, tr := range b.trans {
			if got := at(tr.at - 1); got != prev {
				t.Errorf("%s: at %d-1 got %d, JDK %d", b.id, tr.at, got, prev)
			}
			if got := at(tr.at); got != tr.off {
				t.Errorf("%s: at %d got %d, JDK %d", b.id, tr.at, got, tr.off)
			}
			prev = tr.off
			checked += 2
		}
		start := int64(-1 << 40)
		if len(b.trans) > 0 {
			start = b.trans[0].at - 86400*2
		}
		for sec := start; sec < 4102444800; sec += 2 * 86400 {
			if got, want := at(sec), expect(sec); got != want {
				t.Fatalf("%s: at %d got %d, JDK %d", b.id, sec, got, want)
			}
			checked++
		}
		for _, w := range b.windows {
			if got := at(w[0].at); got != w[0].off {
				t.Errorf("%s: window start %d got %d, JDK %d", b.id, w[0].at, got, w[0].off)
			}
			checked++
		}
	}
	t.Logf("%d zones, %d comparisons", len(blocks), checked)
}

// TestZoneIdOf checks which region ids the runtime accepts and the
// exceptions for the others.
func TestZoneIdOf(t *testing.T) {
	if z := ZoneIdOf("Europe/Paris"); z.ToString() != "Europe/Paris" || z.GetId() != "Europe/Paris" {
		t.Errorf("Europe/Paris: %v", z.ToString())
	}
	for id, want := range map[string]string{
		"Europe/Nowhere":  "java.time.zone.ZoneRulesException: Unknown time-zone ID: Europe/Nowhere",
		"europe/paris":    "java.time.zone.ZoneRulesException: Unknown time-zone ID: europe/paris",
		"Europe/Par is":   "java.time.DateTimeException: Invalid ID for region-based ZoneId, invalid format: Europe/Par is",
		"SystemV/EST5":    "java.lang.UnsupportedOperationException: jago: the zone SystemV/EST5 is not in the runtime's tz database",
	} {
		func() {
			defer func() {
				r := recover()
				ex := Caught(r)
				if ex == nil || ex.ToString() != want {
					t.Errorf("ZoneIdOf(%q) panicked with %v, want %s", id, r, want)
				}
			}()
			ZoneIdOf(id)
		}()
	}
}
