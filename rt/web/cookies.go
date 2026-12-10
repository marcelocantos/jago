// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"unicode/utf8"
)

// Tomcat reads the Cookie header with org.apache.tomcat.util.http.parser.Cookie
// (RFC 6265, with its own leniency), not with Go's parser: a value may hold
// bytes of 0x80 and above (read as UTF-8 text), an invalid pair is
// skipped to the next semicolon, a name without an equals sign is a cookie
// with an empty value, and a quoted value loses its quotes.

type requestCookie struct{ name, value string }

var (
	cookieOctet [256]bool
	tokenByte   [128]bool
)

func init() {
	for i := 0; i < 256; i++ {
		// %x21 / %x23-2B / %x2D-3A / %x3C-5B / %x5D-7E, and %x80 to %xFF.
		cookieOctet[i] = !(i < 0x21 || i == '"' || i == ',' || i == ';' || i == '\\' || i == 0x7f)
	}
	for _, c := range "!#$%&'*+-.^_`|~" {
		tokenByte[c] = true
	}
	for c := '0'; c <= '9'; c++ {
		tokenByte[c] = true
	}
	for c := 'a'; c <= 'z'; c++ {
		tokenByte[c] = true
		tokenByte[c-'a'+'A'] = true
	}
}

// parseCookieHeader is Cookie.parseCookie of one Cookie header line.
func parseCookieHeader(line string) []requestCookie {
	b := []byte(line)
	pos := 0
	has := func() bool { return pos < len(b) }
	skipLWS := func() {
		for has() && (b[pos] == '\t' || b[pos] == ' ') {
			pos++
		}
	}
	skipToSemicolon := func() {
		for has() {
			c := b[pos]
			pos++
			if c == ';' {
				break
			}
		}
	}
	var out []requestCookie
	more := true
	for more {
		skipLWS()
		start := pos
		for has() && b[pos] < 128 && tokenByte[b[pos]] {
			pos++
		}
		name := string(b[start:pos])
		var value string
		haveValue := false
		skipLWS()
		if has() && b[pos] == '=' {
			pos++
			skipLWS()
			// readCookieValueRfc6265
			quoted := false
			if has() && b[pos] == '"' {
				quoted = true
				pos++
			}
			vs := pos
			end := len(b)
			valid := true
			for has() {
				c := b[pos]
				pos++
				if cookieOctet[c] {
					continue
				}
				if c == ';' || c == ' ' || c == '\t' {
					end = pos - 1
					pos = end
					break
				}
				if quoted && c == '"' {
					end = pos - 1
					break
				}
				valid = false
				break
			}
			if !valid {
				skipToSemicolon()
				continue
			}
			value, haveValue = validUTF8(string(b[vs:end])), true
			skipLWS()
		}
		switch {
		case !has():
			more = false
		case b[pos] == ';':
			pos++
		default:
			// Not a separator: an invalid cookie, skipped.
			skipToSemicolon()
			continue
		}
		if name != "" {
			// A name without an equals sign is a cookie with no value
			// (CookiesWithoutEquals.NAME, the default).
			_ = haveValue
			out = append(out, requestCookie{name, value})
		}
	}
	return out
}

// latin1String is the text Tomcat makes of header bytes (a cookie it reads as UTF-8): each byte a
// character (ISO-8859-1), so the UTF-8 bytes of a header value are
// several characters.
func latin1String(s string) string {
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
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

// cookies is request.getCookies(): every Cookie header line, in order.
func cookiesOf(h http.Header) []requestCookie {
	var out []requestCookie
	for _, line := range h.Values("Cookie") {
		out = append(out, parseCookieHeader(line)...)
	}
	return out
}

// cookie is WebUtils.getCookie: the first cookie of the name.
func (c *Ctx) cookie(name string) (string, bool) {
	for _, ck := range cookiesOf(c.Request.Header) {
		if ck.name == name {
			return ck.value, true
		}
	}
	return "", false
}

// validUTF8 is the text of bytes decoded as UTF-8 (Tomcat decodes a cookie
// as UTF-8), each malformed byte a replacement character.
func validUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return string([]rune(s))
}
