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

// TestNFCMatchesJDK replays testdata/nfc/vectors.txt, the NFC of JDK
// 21's java.text.Normalizer over every code point NFC changes, every
// canonical decomposition and random strings of marks, composites and
// jamo (gen/nfc/Gen.java). JAGO_NFC_VECTORS names a larger file made
// the same way.
func TestNFCMatchesJDK(t *testing.T) {
	path := os.Getenv("JAGO_NFC_VECTORS")
	if path == "" {
		path = "testdata/nfc/vectors.txt"
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	parse := func(s string) []uint16 {
		var u []uint16
		for _, h := range strings.Fields(s) {
			v, err := strconv.ParseUint(h, 16, 16)
			if err != nil {
				t.Fatalf("bad unit %q", h)
			}
			u = append(u, uint16(v))
		}
		return u
	}
	sc := bufio.NewScanner(f)
	n, bad := 0, 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		in, want, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("bad line %q", line)
		}
		n++
		got := nfcUnits(parse(in))
		if w := parse(want); !equalUnits(got, w) {
			if bad++; bad <= 20 {
				t.Errorf("NFC(%s) = %x, the JDK's %s", in, got, want)
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if bad > 0 {
		t.Fatalf("%d of %d strings differ", bad, n)
	}
	t.Logf("%d strings agree", n)
}

func equalUnits(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
