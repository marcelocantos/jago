// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// This file holds the small pieces of the Java runtime whose exact behaviour
// SnakeYAML depends on.

// javaDigit is Character.digit(codePoint, radix) for radix 10 and 16.
func javaDigit(r rune, radix int) int {
	v := -1
	switch {
	case javaIsDigit(r):
		v = javaDigitValue(r)
	case r >= 'a' && r <= 'z':
		v = int(r-'a') + 10
	case r >= 'A' && r <= 'Z':
		v = int(r-'A') + 10
	case r >= 0xFF21 && r <= 0xFF3A:
		v = int(r-0xFF21) + 10
	case r >= 0xFF41 && r <= 0xFF5A:
		v = int(r-0xFF41) + 10
	}
	if v >= radix {
		return -1
	}
	return v
}

// javaIsDigit is Character.isDigit(codePoint) on the JDK the oracle ran on
// (the table is generated; Go's own tables follow a newer Unicode).
func javaIsDigit(r rune) bool {
	_, ok := javaDigitRun(r)
	return ok
}

func javaDigitRun(r rune) (first rune, ok bool) {
	i := sort.Search(len(javaDigitRuns), func(i int) bool { return javaDigitRuns[i][1] >= r })
	if i < len(javaDigitRuns) && javaDigitRuns[i][0] <= r {
		return javaDigitRuns[i][0], true
	}
	return 0, false
}

// javaDigitValue is Character.digit(r, 10) for a digit r.
func javaDigitValue(r rune) int {
	first, _ := javaDigitRun(r)
	return int(r-first) % 10
}

// javaParseInt is Integer.parseInt(s, radix). ok is false where Java throws
// NumberFormatException. Java reads the string a UTF-16 unit at a time, so a
// supplementary character is never a digit to it, whatever Character.isDigit
// says of its code point.
func javaParseInt(s []rune, radix int) (v int, ok bool) {
	if len(s) == 0 {
		return 0, false
	}
	i := 0
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		i++
		if len(s) == 1 {
			return 0, false
		}
	}
	for ; i < len(s); i++ {
		if s[i] >= 0x10000 {
			return 0, false
		}
		d := javaDigit(s[i], radix)
		if d < 0 {
			return 0, false
		}
		v = v*radix + d
		if v > 1<<31 {
			return 0, false
		}
	}
	if neg {
		v = -v
	}
	if v > 1<<31-1 || v < -1<<31 {
		return 0, false
	}
	return v, true
}

// utf16Len is String.length() of the Java string for s.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// javaTrimChanges reports whether String.trim() would change s (it strips
// every leading and trailing character at or below U+0020).
func javaTrimChanges(s string) bool {
	return strings.TrimFunc(s, func(r rune) bool { return r <= 0x20 }) != s
}

const upperHex = "0123456789ABCDEF"

// uriEncode is UriEncoder.encode: PercentEscaper over the safe characters
// "-_.!~*'()@:$&,;=[]/" plus alphanumerics, space as %20, UTF-8 bytes.
func uriEncode(s string) string {
	safe := func(b byte) bool {
		switch {
		case b >= '0' && b <= '9', b >= 'A' && b <= 'Z', b >= 'a' && b <= 'z':
			return true
		}
		return strings.IndexByte("-_.!~*'()@:$&,;=[]/", b) >= 0
	}
	clean := true
	for i := 0; i < len(s); i++ {
		if !safe(s[i]) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var sb strings.Builder
	var buf [4]byte
	for _, r := range s {
		if r < 0x80 && safe(byte(r)) {
			sb.WriteByte(byte(r))
			continue
		}
		n := utf8.EncodeRune(buf[:], r)
		for _, b := range buf[:n] {
			sb.WriteByte('%')
			sb.WriteByte(upperHex[b>>4])
			sb.WriteByte(upperHex[b&15])
		}
	}
	return sb.String()
}

// runeBuf accumulates the code units of a Java StringBuilder. It may hold
// surrogate values (from \u escapes); String pairs adjacent high and low
// surrogates as Java's UTF-16 string would, and turns lone ones into U+FFFD.
type runeBuf []rune

func (b runeBuf) String() string {
	var sb strings.Builder
	sb.Grow(len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c >= 0xD800 && c <= 0xDBFF && i+1 < len(b) && b[i+1] >= 0xDC00 && b[i+1] <= 0xDFFF:
			sb.WriteRune(0x10000 + (c-0xD800)<<10 + (b[i+1] - 0xDC00))
			i++
		case c >= 0xD800 && c <= 0xDFFF:
			sb.WriteRune(utf8.RuneError)
		default:
			sb.WriteRune(c)
		}
	}
	return sb.String()
}
