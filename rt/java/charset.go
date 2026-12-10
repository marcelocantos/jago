// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "unicode/utf16"

// Charset is java.nio.charset.Charset, for the standard charsets.
type Charset struct {
	Object
	name string
}

var charsetClass = jdkClass("java.nio.charset.Charset", KindClass)

func newCharset(name string) *Charset {
	c := &Charset{name: name}
	c.SetSelf(c)
	return c
}

// The StandardCharsets constants.
var (
	CharsetUTF8    = newCharset("UTF-8")
	CharsetLatin1  = newCharset("ISO-8859-1")
	CharsetASCII   = newCharset("US-ASCII")
	CharsetUTF16   = newCharset("UTF-16")
	CharsetUTF16BE = newCharset("UTF-16BE")
	CharsetUTF16LE = newCharset("UTF-16LE")
)

func (c *Charset) Class_() *Class        { return charsetClass }
func (c *Charset) Name() string          { return c.name }
func (c *Charset) ToString() string      { return c.name }
func (c *Charset) DisplayName() string   { return c.name }
func (c *Charset) Equals(o any) bool     { x, ok := o.(*Charset); return ok && x.name == c.name }
func (c *Charset) HashCode() int32       { return StringHashCode(c.name) }
func (c *Charset) CompareTo(o any) int32 { return StringCompareToIgnoreCase(c.name, o.(*Charset).name) }

// CharsetDefault is Charset.defaultCharset(): UTF-8.
func CharsetDefault() *Charset { return CharsetUTF8 }

// StringGetBytes is String.getBytes(Charset): an unmappable character
// (an unpaired surrogate, a character the charset lacks) becomes '?'.
func StringGetBytes(s string, cs *Charset) []int8 {
	if cs == nil {
		panic(NewNullPointerException(NullString))
	}
	u := units(s)
	var out []byte
	switch cs.name {
	case "UTF-8":
		for i := 0; i < len(u); i++ {
			c := rune(u[i])
			switch {
			case c >= 0xD800 && c <= 0xDBFF && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF:
				c = utf16.DecodeRune(c, rune(u[i+1]))
				i++
			case c >= 0xD800 && c <= 0xDFFF:
				c = '?'
			}
			out = appendUTF8(out, c)
		}
	case "ISO-8859-1", "US-ASCII":
		limit := uint16(0xFF)
		if cs.name == "US-ASCII" {
			limit = 0x7F
		}
		for i := 0; i < len(u); i++ {
			c := u[i]
			if c >= 0xD800 && c <= 0xDBFF && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
				i++
				c = '?'
			} else if c > limit {
				c = '?'
			}
			out = append(out, byte(c))
		}
	default:
		little := cs.name == "UTF-16LE"
		if cs.name == "UTF-16" {
			out = append(out, 0xFE, 0xFF)
		}
		for _, c := range u {
			if little {
				out = append(out, byte(c), byte(c>>8))
			} else {
				out = append(out, byte(c>>8), byte(c))
			}
		}
	}
	res := make([]int8, len(out))
	for i, b := range out {
		res[i] = int8(b)
	}
	return res
}

func appendUTF8(out []byte, c rune) []byte {
	switch {
	case c < 0x80:
		return append(out, byte(c))
	case c < 0x800:
		return append(out, byte(0xC0|c>>6), byte(0x80|c&0x3F))
	case c < 0x10000:
		return append(out, byte(0xE0|c>>12), byte(0x80|(c>>6)&0x3F), byte(0x80|c&0x3F))
	}
	return append(out, byte(0xF0|c>>18), byte(0x80|(c>>12)&0x3F), byte(0x80|(c>>6)&0x3F), byte(0x80|c&0x3F))
}

// StringFromBytes is `new String(byte[], Charset)`: malformed input
// becomes U+FFFD.
func StringFromBytes(b []int8, cs *Charset) string {
	if b == nil || cs == nil {
		panic(NewNullPointerException(NullString))
	}
	raw := make([]byte, len(b))
	for i, x := range b {
		raw[i] = byte(x)
	}
	switch cs.name {
	case "UTF-8":
		return FromGo(string(raw))
	case "ISO-8859-1", "US-ASCII":
		u := make([]uint16, len(raw))
		for i, x := range raw {
			u[i] = uint16(x)
			if cs.name == "US-ASCII" && x > 0x7F {
				u[i] = 0xFFFD
			}
		}
		return fromUnits(u)
	}
	little := cs.name == "UTF-16LE"
	if cs.name == "UTF-16" && len(raw) >= 2 {
		switch {
		case raw[0] == 0xFE && raw[1] == 0xFF:
			raw = raw[2:]
		case raw[0] == 0xFF && raw[1] == 0xFE:
			raw, little = raw[2:], true
		}
	}
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		if little {
			u = append(u, uint16(raw[i])|uint16(raw[i+1])<<8)
		} else {
			u = append(u, uint16(raw[i])<<8|uint16(raw[i+1]))
		}
	}
	if len(raw)%2 == 1 {
		u = append(u, 0xFFFD)
	}
	return fromUnits(u)
}
