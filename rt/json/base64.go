// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import "fmt"

// Base64 as jackson-core decodes it with its default variant
// (MIME-NO-LINEFEEDS: standard alphabet, padding required), including
// the messages for malformed content.

const (
	b64Invalid = -1
	b64Padding = -2
	b64Variant = "MIME-NO-LINEFEEDS"
)

func b64Char(c int) int {
	switch {
	case c >= 'A' && c <= 'Z':
		return c - 'A'
	case c >= 'a' && c <= 'z':
		return c - 'a' + 26
	case c >= '0' && c <= '9':
		return c - '0' + 52
	case c == '+':
		return 62
	case c == '/':
		return 63
	case c == '=':
		return b64Padding
	}
	return b64Invalid
}

// b64InvalidChar is Base64Variant._reportInvalidBase64.
func b64InvalidChar(ch, index int, msg string) string {
	var base string
	switch {
	case ch <= ' ':
		base = fmt.Sprintf("Illegal white space character (code 0x%x) as character #%d of 4-char base64 unit: can only used between units", ch, index+1)
	case ch == '=':
		base = fmt.Sprintf("Unexpected padding character ('=') as character #%d of 4-char base64 unit: padding only legal as 3rd or 4th character", index+1)
	case isISOControl(ch):
		base = fmt.Sprintf("Illegal character (code 0x%x) in base64 content", ch)
	default:
		base = fmt.Sprintf("Illegal character '%s' (code 0x%x) in base64 content", javaChar(ch), ch)
	}
	if msg != "" {
		base += ": " + msg
	}
	return base
}

const b64MissingPadding = "Unexpected end of base64-encoded String: base64 variant '" + b64Variant +
	"' expects padding (one or more '=' characters) at the end. This Base64Variant might have been incorrectly configured"

// binaryValue is JsonParser.getBinaryValue on the current string token,
// as ByteDeser uses it: on malformed base64 it returns the message and
// the text that remains unread (which is what Jackson then reports as
// the offending String).
func (p *parser) binaryValue() (data []byte, rest string, msg string, err *Error) {
	if !p.incomplete {
		// The text was already read; decode it as Base64Variant.decode does.
		raw, m := decodeBase64Text(p.str)
		return raw, p.str, m, nil
	}
	fail := func(m string) ([]byte, string, string, *Error) {
		r, e := p.finishString(false)
		if e != nil {
			return nil, "", "", e
		}
		p.str = r
		return nil, r, m, nil
	}
	const prefix = "Failed to decode VALUE_STRING as base64 (" + b64Variant + "): "
	next := func() (int, *Error) {
		if p.pos >= len(p.in) {
			return 0, p.eof(" in VALUE_STRING")
		}
		c := int(p.in[p.pos])
		p.pos++
		return c, nil
	}
	// decode handles a non-alphabet character: an escape, or an error.
	decode := func(ch, index int) (int, string, *Error) {
		if ch != '\\' {
			return 0, b64InvalidChar(ch, index, ""), nil
		}
		u, e := p.decodeEscaped()
		if e != nil {
			return 0, "", e
		}
		if u <= ' ' && index == 0 {
			return -1, "", nil
		}
		bits := b64Char(int(u))
		if bits == b64Invalid {
			return 0, b64InvalidChar(int(u), index, ""), nil
		}
		return bits, "", nil
	}
	var out []byte
	for {
		var ch int
		for {
			if ch, err = next(); err != nil {
				return nil, "", "", err
			}
			if ch > ' ' {
				break
			}
		}
		bits := b64Char(ch)
		if bits < 0 {
			if ch == '"' {
				p.incomplete = false
				p.str = ""
				if out == nil {
					out = []byte{}
				}
				return out, "", "", nil
			}
			var m string
			if bits, m, err = decode(ch, 0); err != nil {
				return nil, "", "", err
			} else if m != "" {
				return fail(prefix + m)
			}
			if bits < 0 {
				continue
			}
		}
		acc := bits
		if ch, err = next(); err != nil {
			return nil, "", "", err
		}
		if bits = b64Char(ch); bits < 0 {
			var m string
			if bits, m, err = decode(ch, 1); err != nil {
				return nil, "", "", err
			} else if m != "" {
				return fail(prefix + m)
			}
			if bits < 0 {
				return fail(prefix + b64InvalidChar(ch, 1, ""))
			}
		}
		acc = acc<<6 | bits
		if ch, err = next(); err != nil {
			return nil, "", "", err
		}
		bits = b64Char(ch)
		if bits < 0 {
			if bits != b64Padding {
				if ch == '"' {
					p.pos--
					return fail(b64MissingPadding)
				}
				var m string
				if bits, m, err = decode(ch, 2); err != nil {
					return nil, "", "", err
				} else if m != "" {
					return fail(prefix + m)
				}
			}
			if bits == b64Padding {
				if ch, err = next(); err != nil {
					return nil, "", "", err
				}
				if ch != '=' {
					if ch != '\\' {
						// decodeBase64Escape reports any character but a backslash
						// itself, without the padding hint.
						return fail(prefix + b64InvalidChar(ch, 3, ""))
					}
					return fail(prefix + b64InvalidChar(ch, 3, "expected padding character '='"))
				}
				out = append(out, byte(acc>>4))
				continue
			}
		}
		acc = acc<<6 | bits
		if ch, err = next(); err != nil {
			return nil, "", "", err
		}
		bits = b64Char(ch)
		if bits < 0 {
			if bits != b64Padding {
				if ch == '"' {
					p.pos--
					return fail(b64MissingPadding)
				}
				var m string
				if bits, m, err = decode(ch, 3); err != nil {
					return nil, "", "", err
				} else if m != "" {
					return fail(prefix + m)
				}
			}
			if bits == b64Padding {
				acc >>= 2
				out = append(out, byte(acc>>8), byte(acc))
				continue
			}
		}
		acc = acc<<6 | bits
		out = append(out, byte(acc>>16), byte(acc>>8), byte(acc))
	}
}

// decodeBase64Text is Base64Variant.decode(String); msg is the
// IllegalArgumentException message when it fails.
func decodeBase64Text(s string) (out []byte, msg string) {
	out = []byte{}
	ptr := 0
	for {
		var ch int
		for {
			if ptr >= len(s) {
				return out, ""
			}
			ch = int(s[ptr])
			ptr++
			if ch > ' ' {
				break
			}
		}
		bits := b64Char(ch)
		if bits < 0 {
			return nil, b64InvalidChar(ch, 0, "")
		}
		acc := bits
		if ptr >= len(s) {
			return nil, b64MissingPadding
		}
		ch = int(s[ptr])
		ptr++
		if bits = b64Char(ch); bits < 0 {
			return nil, b64InvalidChar(ch, 1, "")
		}
		acc = acc<<6 | bits
		if ptr >= len(s) {
			return nil, b64MissingPadding
		}
		ch = int(s[ptr])
		ptr++
		bits = b64Char(ch)
		if bits < 0 {
			if bits != b64Padding {
				return nil, b64InvalidChar(ch, 2, "")
			}
			if ptr >= len(s) {
				return nil, b64MissingPadding
			}
			ch = int(s[ptr])
			ptr++
			if ch != '=' {
				return nil, b64InvalidChar(ch, 3, "expected padding character '='")
			}
			out = append(out, byte(acc>>4))
			continue
		}
		acc = acc<<6 | bits
		if ptr >= len(s) {
			return nil, b64MissingPadding
		}
		ch = int(s[ptr])
		ptr++
		bits = b64Char(ch)
		if bits < 0 {
			if bits != b64Padding {
				return nil, b64InvalidChar(ch, 3, "")
			}
			acc >>= 2
			out = append(out, byte(acc>>8), byte(acc))
			continue
		}
		acc = acc<<6 | bits
		out = append(out, byte(acc>>16), byte(acc>>8), byte(acc))
	}
}
