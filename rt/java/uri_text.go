// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// Text rules shared by the java.net.URI code (uri.go, uri_parse.go): the
// character categories of RFC 2396 as amended by RFC 2732, percent-
// escapes, and the string comparisons and hashes that treat the two hex
// digits of an escape as case-insensitive.

// uriSet is a set of ASCII characters.
type uriSet struct{ lo, hi uint64 }

func uriSetOf(chars string) uriSet {
	var s uriSet
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		if c < 64 {
			s.lo |= 1 << c
		} else {
			s.hi |= 1 << (c - 64)
		}
	}
	return s
}

func (s uriSet) or(t uriSet) uriSet { return uriSet{s.lo | t.lo, s.hi | t.hi} }

func (s uriSet) has(c uint16) bool {
	if c < 64 {
		return s.lo>>c&1 != 0
	}
	if c < 128 {
		return s.hi>>(c-64)&1 != 0
	}
	return false
}

// The categories. "mark" is RFC 2396's name for the punctuation that is
// unreserved; reserved includes the brackets of RFC 2732.
var (
	uriDigit      = uriSetOf("0123456789")
	uriAlpha      = uriSetOf("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	uriAlnum      = uriAlpha.or(uriDigit)
	uriHex        = uriDigit.or(uriSetOf("abcdefABCDEF"))
	uriUnreserved = uriAlnum.or(uriSetOf("-_.!~*'()"))
	uriReserved   = uriSetOf(";/?:@&=+$,[]")

	uriSchemeChar   = uriAlnum.or(uriSetOf("+-."))
	uriUserInfoChar = uriUnreserved.or(uriSetOf(";:&=+$,"))
	uriRegNameChar  = uriUnreserved.or(uriSetOf("$,;:@&=+"))
	uriPathChar     = uriUnreserved.or(uriSetOf(":@&=+$,;/"))
	uriURIChar      = uriUnreserved.or(uriReserved)
	// What may appear anywhere in an authority before it is split into
	// user-info, host and port or taken whole as a registry name.
	uriAuthorityChar = uriRegNameChar.or(uriSetOf("[]"))
	uriHostNameChar  = uriAlnum.or(uriSetOf("-."))
	uriScopeChar     = uriAlnum.or(uriSetOf("._"))
)

// uriOther reports whether a UTF-16 unit is in the "other" category of
// the Javadoc: not ASCII, not an ISO control and not a space character.
// A lone surrogate is therefore legal, as it is in a Java string.
func uriOther(c uint16) bool {
	if c < 0xA0 {
		return false
	}
	switch {
	case c == 0xA0, c == 0x1680, c >= 0x2000 && c <= 0x200A, c == 0x2028, c == 0x2029, c == 0x202F, c == 0x205F, c == 0x3000:
		return false
	}
	return true
}

func uriIsHex(c uint16) bool { return c < 128 && uriHex.has(c) }

func uriHexValue(c uint16) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func uriLower(c uint16) uint16 {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

func uriUpper(c uint16) uint16 {
	if c >= 'a' && c <= 'z' {
		return c - 32
	}
	return c
}

// ---- strings: equality, ordering and hashing ------------------------------

// uriUnits is the UTF-16 code units of a defined string.
func uriUnits(s string) []uint16 { return units(s) }

// uriFold returns the unit at i of a string whose escapes compare
// without regard to the case of their hex digits: after a '%' the next
// two units are folded: to lower case when ordering, to upper case when
// hashing. left counts the units still to fold.
type uriFolder struct {
	left  int
	lower bool
}

func (f *uriFolder) next(c uint16) uint16 {
	if f.left > 0 {
		f.left--
		if f.lower {
			return uriLower(c)
		}
		return uriUpper(c)
	}
	if c == '%' {
		f.left = 2
	}
	return c
}

// uriCompare orders two defined strings by their UTF-16 units, the hex
// digits of escapes upper-cased, the result being the difference of the
// first units that differ, or of the lengths.
func uriCompare(s, t string) int32 {
	if s == t {
		return 0
	}
	if isASCII(s) && isASCII(t) {
		fs, ft := uriFolder{lower: true}, uriFolder{lower: true}
		n := min(len(s), len(t))
		for i := 0; i < n; i++ {
			a, b := fs.next(uint16(s[i])), ft.next(uint16(t[i]))
			if a != b {
				return int32(a) - int32(b)
			}
		}
		return int32(len(s) - len(t))
	}
	u, v := units(s), units(t)
	fs, ft := uriFolder{lower: true}, uriFolder{lower: true}
	n := min(len(u), len(v))
	for i := 0; i < n; i++ {
		a, b := fs.next(u[i]), ft.next(v[i])
		if a != b {
			return int32(a) - int32(b)
		}
	}
	return int32(len(u) - len(v))
}

// uriCompareFold orders two defined strings without regard to ASCII case.
func uriCompareFold(s, t string) int32 {
	if s == t {
		return 0
	}
	u, v := units(s), units(t)
	n := min(len(u), len(v))
	for i := 0; i < n; i++ {
		a, b := uriLower(u[i]), uriLower(v[i])
		if a != b {
			return int32(a) - int32(b)
		}
	}
	return int32(len(u) - len(v))
}

// uriCompareOpt orders components that may be undefined (NullString):
// undefined is less than defined.
func uriCompareOpt(s, t string) int32 {
	switch {
	case s == t:
		return 0
	case s == NullString:
		return -1
	case t == NullString:
		return 1
	}
	return uriCompare(s, t)
}

func uriCompareFoldOpt(s, t string) int32 {
	switch {
	case s == t:
		return 0
	case s == NullString:
		return -1
	case t == NullString:
		return 1
	}
	return uriCompareFold(s, t)
}

// uriEq compares two components that may be undefined, the hex digits
// of escapes without regard to case.
func uriEq(s, t string) bool {
	if s == t {
		return true
	}
	if s == NullString || t == NullString {
		return false
	}
	return uriCompare(s, t) == 0
}

func uriEqFold(s, t string) bool {
	if s == t {
		return true
	}
	if s == NullString || t == NullString {
		return false
	}
	return uriCompareFold(s, t) == 0
}

// uriHash folds a component into a running hash: 127 times the hash so
// far, plus the String hash of the component with the hex digits of
// its escapes upper-cased. An undefined component leaves h unchanged.
func uriHash(h int32, s string) int32 {
	if s == NullString {
		return h
	}
	var f uriFolder
	var r int32
	if isASCII(s) {
		for i := 0; i < len(s); i++ {
			r = 31*r + int32(f.next(uint16(s[i])))
		}
	} else {
		for _, c := range units(s) {
			r = 31*r + int32(f.next(c))
		}
	}
	return 127*h + r
}

// uriHashFold continues a hash over the units of s, ASCII case ignored:
// 31 times the hash so far plus each unit.
func uriHashFold(h int32, s string) int32 {
	if s == NullString {
		return h
	}
	if isASCII(s) {
		for i := 0; i < len(s); i++ {
			h = 31*h + int32(uriLower(uint16(s[i])))
		}
		return h
	}
	for _, c := range units(s) {
		h = 31*h + int32(uriLower(c))
	}
	return h
}

// ---- escaping and unescaping ---------------------------------------------

const uriHexDigits = "0123456789ABCDEF"

// uriEncodeASCII is toASCIIString: the string in Unicode normal form C
// with every non-ASCII character written as the escapes of its UTF-8
// bytes. A string that is already ASCII is returned as it is.
func uriEncodeASCII(s string) string {
	if isASCII(s) {
		return s
	}
	u := nfcUnits(units(s))
	var b strings.Builder
	b.Grow(len(s) + len(s)/2)
	for i := 0; i < len(u); i++ {
		c := u[i]
		if c < 0x80 {
			b.WriteByte(byte(c))
			continue
		}
		cp := rune(c)
		if c >= 0xD800 && c <= 0xDBFF && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			cp = 0x10000 + (rune(c)-0xD800)<<10 + (rune(u[i+1]) - 0xDC00)
			i++
		} else if c >= 0xD800 && c <= 0xDFFF {
			// The JDK's encoder fails on a lone surrogate and its caller
			// then dereferences the missing buffer.
			panic(NewNullPointerException("Cannot invoke \"java.nio.ByteBuffer.hasRemaining()\" because \"bb\" is null"))
		}
		var enc [4]byte
		for _, x := range appendUTF8(enc[:0], cp) {
			b.WriteByte('%')
			b.WriteByte(uriHexDigits[x>>4])
			b.WriteByte(uriHexDigits[x&15])
		}
	}
	return b.String()
}

// uriDecode turns the escapes of a component into the characters their
// UTF-8 bytes spell: a malformed sequence becomes U+FFFD. With
// skipBrackets, an escape between a '[' and the next ']' is kept as
// written, so the scope id of an IPv6 literal stays as the host had it.
func uriDecode(s string, skipBrackets bool) string {
	if s == NullString || strings.IndexByte(s, '%') < 0 {
		return s
	}
	u := units(s)
	out := make([]uint16, 0, len(u))
	inBrackets := false
	for i := 0; i < len(u); {
		c := u[i]
		if c == '[' && skipBrackets {
			inBrackets = true
		} else if c == ']' && skipBrackets && inBrackets {
			inBrackets = false
		}
		if c != '%' || inBrackets {
			out = append(out, c)
			i++
			continue
		}
		var raw []byte
		for i+2 < len(u) && u[i] == '%' {
			hi, lo := uriHexValue(u[i+1]), uriHexValue(u[i+2])
			if hi < 0 || lo < 0 {
				break
			}
			raw = append(raw, byte(hi<<4|lo))
			i += 3
		}
		if len(raw) == 0 {
			out = append(out, c)
			i++
			continue
		}
		out = append(out, decodeUTF8(raw)...)
	}
	return fromUnits(out)
}

// uriQuote escapes the characters of s that the set does not allow, as
// the escapes of their UTF-8 bytes. Non-ASCII characters are left alone
// unless they are controls or spaces.
func uriQuote(s string, set uriSet) string {
	var b strings.Builder
	for _, c := range units(s) {
		if c < 128 {
			if set.has(c) {
				b.WriteByte(byte(c))
				continue
			}
			b.WriteByte('%')
			b.WriteByte(uriHexDigits[c>>4])
			b.WriteByte(uriHexDigits[c&15])
			continue
		}
		if uriOther(c) {
			writeRune(&b, rune(c))
			continue
		}
		for _, x := range appendUTF8(nil, rune(c)) {
			b.WriteByte('%')
			b.WriteByte(uriHexDigits[x>>4])
			b.WriteByte(uriHexDigits[x&15])
		}
	}
	return b.String()
}
