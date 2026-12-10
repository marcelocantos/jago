// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// unescape reverses gen/unicase/Gen.java's escape and returns the
// text as a Java String (WTF-8).
func unescape(t *testing.T, s string) string {
	t.Helper()
	var u []uint16
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			r, n := decodeUnit(s[i:])
			i += n
			if r >= 0x10000 {
				hi, lo := utf16.EncodeRune(r)
				u = append(u, uint16(hi), uint16(lo))
			} else {
				u = append(u, uint16(r))
			}
			continue
		}
		switch s[i+1] {
		case 'n':
			u = append(u, '\n')
			i += 2
		case 't':
			u = append(u, '\t')
			i += 2
		case '\\':
			u = append(u, '\\')
			i += 2
		case 'u':
			v, err := strconv.ParseUint(s[i+2:i+6], 16, 16)
			if err != nil {
				t.Fatalf("bad escape in %q", s)
			}
			u = append(u, uint16(v))
			i += 6
		default:
			t.Fatalf("bad escape in %q", s)
		}
	}
	return fromUnits(u)
}

func readVectors(t *testing.T, name string, fn func(fields []string)) int {
	t.Helper()
	f, err := os.Open("testdata/unicase/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		fn(strings.Split(line, "\t"))
		n++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestCaseMappingAgainstJDK compares String.toLowerCase and
// toUpperCase with what the JDK gave for the same strings (written by
// gen/unicase/Gen.java), the final sigma included.
func TestCaseMappingAgainstJDK(t *testing.T) {
	bad := 0
	n := readVectors(t, "vectors.txt", func(f []string) {
		s, lo, up := unescape(t, f[0]), unescape(t, f[1]), unescape(t, f[2])
		if strings.ContainsRune(s, 0x3A3) && strings.IndexFunc(s, func(r rune) bool { return r >= 0x10000 }) >= 0 {
			// Refused, not guessed.
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("toLowerCase(%q) did not refuse a sigma beside a supplementary character", f[0])
					}
				}()
				StringToLowerCase(s)
			}()
			if got := StringToUpperCase(s); got != up && bad < 20 {
				bad++
				t.Errorf("toUpperCase(%q) = %q, the JDK's %q", f[0], escapeUnits(got), f[2])
			}
			return
		}
		if got := StringToLowerCase(s); got != lo && bad < 20 {
			bad++
			t.Errorf("toLowerCase(%q) = %q, the JDK's %q", f[0], escapeUnits(got), f[1])
		}
		if got := StringToUpperCase(s); got != up && bad < 20 {
			bad++
			t.Errorf("toUpperCase(%q) = %q, the JDK's %q", f[0], escapeUnits(got), f[2])
		}
	})
	t.Logf("%d strings", n)
}

func escapeUnits(s string) string {
	var b strings.Builder
	for _, c := range units(s) {
		if c < 0x20 || c > 0x7E {
			b.WriteString("\\u" + strings.ToUpper(strconv.FormatUint(uint64(c)+0x10000, 16)[1:]))
		} else {
			b.WriteByte(byte(c))
		}
	}
	return b.String()
}

// TestWordBreaksAgainstJDK compares the word-break positions the final
// sigma depends on with BreakIterator's.
func TestWordBreaksAgainstJDK(t *testing.T) {
	bad := 0
	n := readVectors(t, "boundaries.txt", func(f []string) {
		s := unescape(t, f[0])
		var runes []rune
		var starts []int // UTF-16 index of each rune
		pos := 0
		for i := 0; i < len(s); {
			r, k := decodeUnit(s[i:])
			i += k
			starts = append(starts, pos)
			runes = append(runes, r)
			if r >= 0x10000 {
				pos += 2
			} else {
				pos++
			}
		}
		starts = append(starts, pos)
		bounds := wordBreaks(runes)
		var got []string
		for i, b := range bounds {
			if b {
				got = append(got, strconv.Itoa(starts[i]))
			}
		}
		if want := f[1]; strings.Join(got, ",") != want && bad < 30 {
			bad++
			t.Errorf("breaks of %q = %s, the JDK's %s", f[0], strings.Join(got, ","), want)
		}
	})
	t.Logf("%d strings", n)
}
