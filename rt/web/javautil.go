// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
	"unicode"
)

// The routines of the JDK and of Spring's utility classes that this
// package needs where Go's own would differ. README, "Where Go's library
// stands in for Java's", lists every site and how it is matched.

// javaWhitespace is Character.isWhitespace: a Unicode space, line or
// paragraph separator that is not a no-break space, or one of the
// ASCII controls \t \n \u000B \f \r and \u001C to \u001F.
func javaWhitespace(r rune) bool {
	switch r {
	case ' ', ' ', ' ':
		return false
	case '\t', '\n', '\u000B', '\f', '\r', '\u001C', '\u001D', '\u001E', '\u001F':
		return true
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// javaDigit is Character.digit(r, 10): the value of a decimal digit of
// any script (category Nd), and false for anything else.
func javaDigit(r rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	// A UTF-16 unit: a digit outside the Basic Multilingual Plane is two
	// surrogates, and neither is a digit.
	if r < 0x80 || r > 0xFFFF || !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	// The decimal digits of a script are ten consecutive code points
	// starting at its zero.
	if r <= 0xFFFF {
		for _, rg := range unicode.Nd.R16 {
			if uint16(r) >= rg.Lo && uint16(r) <= rg.Hi {
				return int(uint16(r)-rg.Lo) % 10, true
			}
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if uint32(r) >= rg.Lo && uint32(r) <= rg.Hi {
			return int(uint32(r)-rg.Lo) % 10, true
		}
	}
	return 0, false
}

// trimAllWhitespace is StringUtils.trimAllWhitespace: every
// Character.isWhitespace character removed, not only the ends.
func trimAllWhitespace(s string) string {
	if !strings.ContainsFunc(s, javaWhitespace) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if !javaWhitespace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// hasText is StringUtils.hasText: a character that is not whitespace.
func hasText(s string) bool {
	for _, r := range s {
		if !javaWhitespace(r) {
			return true
		}
	}
	return false
}

// javaTrim is String.trim: characters up to and including the space.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// asciiDigits writes the decimal digits of other scripts as ASCII, as
// BigDecimal's parser reads them (Character.digit); a digit outside the
// Basic Multilingual Plane is two surrogates in Java and no digit.
func asciiDigits(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if r > 0xFFFF {
			b.WriteRune(r)
			continue
		}
		if d, ok := javaDigit(r); ok {
			b.WriteByte(byte('0' + d))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
