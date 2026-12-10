// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/java"
)

// Text as the JVM handles it. Spring compares, measures and folds
// Strings in UTF-16 code units and decodes bytes with the JDK's
// decoders; the helpers here do the same so that no comparison in this
// pack depends on Go's byte or rune view of a string.

const replacementChar = 0xFFFD

// decodeUTF8 is `new String(bytes, StandardCharsets.UTF_8)`: a port of
// the JDK's String.decodeUTF8_UTF16 with replacement, so that every
// malformed sequence becomes as many U+FFFD as the JVM makes of it
// (Go's strings.ToValidUTF8 makes one of a whole run, which would let
// two different byte strings decode to the same password).
func decodeUTF8(src []byte) string {
	u := make([]uint16, 0, len(src))
	sl := len(src)
	cont := func(b byte) bool { return b&0xc0 == 0x80 }
	for sp := 0; sp < sl; {
		b1 := src[sp]
		sp++
		switch {
		case b1 < 0x80:
			u = append(u, uint16(b1))

		case b1>>5 == 0x6 && b1&0x1e != 0: // 110xxxxx, not C0/C1
			if sp < sl {
				b2 := src[sp]
				sp++
				if !cont(b2) {
					u = append(u, replacementChar)
					sp--
				} else {
					u = append(u, uint16(b1&0x1f)<<6|uint16(b2&0x3f))
				}
				continue
			}
			u = append(u, replacementChar)
			sp = sl

		case b1>>4 == 0xe: // 1110xxxx
			if sp+1 < sl {
				b2, b3 := src[sp], src[sp+1]
				sp += 2
				if (b1 == 0xe0 && b2&0xe0 == 0x80) || !cont(b2) || !cont(b3) {
					u = append(u, replacementChar)
					sp -= 3
					// malformed3: one byte, or two when the second continues.
					if (b1 == 0xe0 && b2&0xe0 == 0x80) || !cont(b2) {
						sp++
					} else {
						sp += 2
					}
				} else {
					c := uint16(b1&0x0f)<<12 | uint16(b2&0x3f)<<6 | uint16(b3&0x3f)
					if c >= 0xd800 && c <= 0xdfff {
						u = append(u, replacementChar)
					} else {
						u = append(u, c)
					}
				}
				continue
			}
			if sp < sl && ((b1 == 0xe0 && src[sp]&0xe0 == 0x80) || !cont(src[sp])) {
				u = append(u, replacementChar)
				continue
			}
			u = append(u, replacementChar)
			sp = sl

		case b1>>3 == 0x1e: // 11110xxx (F0..F7)
			if sp+2 < sl {
				b2, b3, b4 := src[sp], src[sp+1], src[sp+2]
				sp += 3
				uc := rune(b1&0x07)<<18 | rune(b2&0x3f)<<12 | rune(b3&0x3f)<<6 | rune(b4&0x3f)
				if !cont(b2) || !cont(b3) || !cont(b4) || uc < 0x10000 || uc > 0x10ffff {
					u = append(u, replacementChar)
					sp -= 4
					// malformed4
					sp++
					switch {
					case b1 > 0xf4 || (b1 == 0xf0 && (b2 < 0x90 || b2 > 0xbf)) || (b1 == 0xf4 && b2&0xf0 != 0x80) || !cont(b2):
					case !cont(b3):
						sp++
					default:
						sp += 2
					}
				} else {
					hi, lo := utf16.EncodeRune(uc)
					u = append(u, uint16(hi), uint16(lo))
				}
				continue
			}
			if b1 > 0xf4 || (sp < sl && ((b1 == 0xf0 && (src[sp] < 0x90 || src[sp] > 0xbf)) || (b1 == 0xf4 && src[sp]&0xf0 != 0x80) || !cont(src[sp]))) {
				u = append(u, replacementChar)
				continue
			}
			sp++
			u = append(u, replacementChar)
			if sp < sl && !cont(src[sp]) {
				continue
			}
			sp = sl

		default:
			u = append(u, replacementChar)
		}
	}
	return java.StringValueOfChars(u)
}

// equalsIgnoreCase is String.equalsIgnoreCase.
func equalsIgnoreCase(a, b string) bool { return java.StringEqualsIgnoreCase(a, b) }

// startsWithIgnoreCase is Spring's StringUtils.startsWithIgnoreCase:
// str.regionMatches(true, 0, prefix, 0, prefix.length()).
func startsWithIgnoreCase(s, prefix string) bool {
	su, pu := java.StringToCharArray(s), java.StringToCharArray(prefix)
	if len(su) < len(pu) {
		return false
	}
	return java.StringEqualsIgnoreCase(java.StringValueOfChars(su[:len(pu)]), prefix)
}

// hasText is Spring's StringUtils.hasText: a char that is not
// Character.isWhitespace.
func hasText(s string) bool {
	if s == java.NullString {
		return false
	}
	for _, c := range java.StringToCharArray(s) {
		if !java.CharacterIsWhitespace(c) {
			return true
		}
	}
	return false
}

// utf8GetBytes is String.getBytes(StandardCharsets.UTF_8) (and what the
// JDK's PBKDF2 key does with a password): an unpaired surrogate becomes
// '?'. BCrypt and PBKDF2 hash these bytes.
func utf8GetBytes(s string) []byte {
	b := java.StringGetBytes(s, java.CharsetUTF8)
	out := make([]byte, len(b))
	for i, x := range b {
		out[i] = byte(x)
	}
	return out
}

// springUtf8Encode is Spring's org.springframework.security.crypto.codec.Utf8.encode:
// a CharsetEncoder that reports malformed input, so an unpaired
// surrogate is IllegalArgumentException("Encoding failed"). The digest
// encoders, scrypt and the LDAP encoder hash these bytes.
func springUtf8Encode(s string) []byte {
	units := java.StringToCharArray(s)
	for i := 0; i < len(units); i++ {
		c := units[i]
		switch {
		case c >= 0xD800 && c <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF:
			i++
		case c >= 0xD800 && c <= 0xDFFF:
			panic(illegalArgument("Encoding failed"))
		}
	}
	return []byte(s)
}

// bouncyCastleUTF8 is Bouncy Castle's Strings.toUTF8ByteArray(char[]),
// which Argon2 hashes: a surrogate takes the next char as its pair
// without checking it, and a low surrogate first, or a surrogate at the
// end, is IllegalStateException("invalid UTF-16 codepoint").
func bouncyCastleUTF8(s string) []byte {
	c := java.StringToCharArray(s)
	var out []byte
	for i := 0; i < len(c); i++ {
		ch := rune(c[i])
		switch {
		case ch < 0x80:
			out = append(out, byte(ch))
		case ch < 0x800:
			out = append(out, byte(0xC0|ch>>6), byte(0x80|ch&0x3F))
		case ch >= 0xD800 && ch <= 0xDFFF:
			if i+1 >= len(c) {
				panic(illegalState("invalid UTF-16 codepoint"))
			}
			w1 := ch
			i++
			w2 := rune(c[i])
			if w1 > 0xDBFF {
				panic(illegalState("invalid UTF-16 codepoint"))
			}
			cp := ((w1&0x3FF)<<10 | w2&0x3FF) + 0x10000
			out = append(out, byte(0xF0|cp>>18), byte(0x80|(cp>>12)&0x3F), byte(0x80|(cp>>6)&0x3F), byte(0x80|cp&0x3F))
		default:
			out = append(out, byte(0xE0|ch>>12), byte(0x80|(ch>>6)&0x3F), byte(0x80|ch&0x3F))
		}
	}
	return out
}
