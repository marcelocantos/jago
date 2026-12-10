// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"unicode/utf8"
)

// URI is java.net.URI: an RFC 2396 URI reference, parsed as the JDK
// parses it (same components, same errors for illegal characters).
type URI struct {
	Object
	input string // as given; toString returns it

	scheme, ssp, authority, userInfo, host, path, query, fragment        string
	hasScheme, hasAuthority, hasUserInfo, hasHost, hasQuery, hasFragment bool
	port                                                                 int32
	opaque                                                               bool
}

var (
	uriClass                = jdkClass("java.net.URI", KindClass)
	uriSyntaxExceptionClass = jdkClass("java.net.URISyntaxException", KindClass)
)

// URISyntaxException is java.net.URISyntaxException.
type URISyntaxException struct {
	Exception
	input, reason string
	index         int32
}

func (e *URISyntaxException) As_URISyntaxException() *URISyntaxException { return e }
func (e *URISyntaxException) Class_() *Class                             { return uriSyntaxExceptionClass }

// InitIR is `new URISyntaxException(input, reason)`.
func (e *URISyntaxException) InitIR(input, reason string) { e.InitIRI(input, reason, -1) }

// InitIRI is `new URISyntaxException(input, reason, index)`.
func (e *URISyntaxException) InitIRI(input, reason string, index int32) {
	if input == NullString || reason == NullString {
		panic(NewNullPointerException(NullString))
	}
	if index < -1 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	e.input, e.reason, e.index = input, reason, index
	msg := reason
	if index > -1 {
		msg += " at index " + IntToString(index)
	}
	e.InitM(msg + ": " + input)
}

func (e *URISyntaxException) GetInput() string  { return e.input }
func (e *URISyntaxException) GetReason() string { return e.reason }
func (e *URISyntaxException) GetIndex() int32   { return e.index }

func uriFail(input, reason string, index int) {
	panic(New3((*URISyntaxException).InitIRI, input, reason, int32(index)))
}

const (
	uriAlpha  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	uriDigit  = "0123456789"
	uriMark   = "-_.!~*'()"
	uriUnres  = uriAlpha + uriDigit + uriMark
	uriPchar  = uriUnres + ":@&=+$,"
	uriPath   = uriPchar + ";/"
	uriUric   = uriUnres + ";/?:@&=+$,[]"
	uriReg    = uriUnres + "$,;:@&=+"
	uriUser   = uriUnres + ";:&=+$,"
	uriScheme = uriAlpha + uriDigit + "+-."
)

// uriScan checks s[from:to] against the characters a component
// allows: the set, escape pairs, and non-ASCII characters that are not
// spaces or controls.
func uriScan(input string, from, to int, allowed, what string) {
	for i := from; i < to; {
		c := input[i]
		switch {
		case c == '%':
			if i+2 >= to || !isHexDigit(input[i+1]) || !isHexDigit(input[i+2]) {
				uriFail(input, "Malformed escape pair", unitIndex(input, i))
			}
			i += 3
		case c < 0x80:
			if strings.IndexByte(allowed, c) < 0 {
				uriFail(input, "Illegal character in "+what, unitIndex(input, i))
			}
			i++
		default:
			r, size := decodeRune(input[i:])
			if isSpaceOrControl(r) {
				uriFail(input, "Illegal character in "+what, unitIndex(input, i))
			}
			i += size
		}
	}
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isSpaceOrControl(r rune) bool {
	return r < 0x20 || r >= 0x7f && r < 0xa0 || r == 0xa0 || r == 0x1680 || r >= 0x2000 && r <= 0x200a || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000
}

// unitIndex is the UTF-16 index of byte offset i, which is what the
// JDK reports.
func unitIndex(s string, i int) int { return int(StringLength(s[:i])) }

func decodeRune(s string) (rune, int) { return utf8.DecodeRuneInString(s) }

// NewURI is `new URI(String)`.
func NewURI(s string) *URI {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"this.input\" is null"))
	}
	u := &URI{input: s, port: -1}
	u.SetSelf(u)
	u.parse()
	return u
}

// URICreate is URI.create: a syntax error is an
// IllegalArgumentException.
func URICreate(s string) *URI {
	var u *URI
	if x := try(func() { u = NewURI(s) }); x != nil {
		if _, syntax := x.Self().(interface {
			As_URISyntaxException() *URISyntaxException
		}); syntax {
			panic(New2((*IllegalArgumentException).InitMC, x.GetMessage(), x))
		}
		panic(x.Self())
	}
	return u
}

func (u *URI) parse() {
	s := u.input
	n := len(s)
	// The scheme ends at the first ':' that comes before any '/', '?'
	// or '#'.
	p := strings.IndexAny(s, "/?#:")
	rest := 0
	if p >= 0 && s[p] == ':' {
		if p == 0 {
			uriFail(s, "Expected scheme name", 0)
		}
		if strings.IndexByte(uriAlpha, s[0]) < 0 {
			uriFail(s, "Illegal character in scheme name", 0)
		}
		uriScan(s, 1, p, uriScheme, "scheme name")
		u.scheme, u.hasScheme = s[:p], true
		rest = p + 1
		if rest >= n {
			uriFail(s, "Expected scheme-specific part", unitIndex(s, rest))
		}
		if s[rest] != '/' {
			// Opaque: everything up to the fragment.
			end := strings.IndexByte(s[rest:], '#')
			if end < 0 {
				end = n
			} else {
				end += rest
			}
			if end == rest {
				uriFail(s, "Expected scheme-specific part", unitIndex(s, rest))
			}
			uriScan(s, rest, end, uriUric, "opaque part")
			u.opaque, u.ssp = true, s[rest:end]
			u.parseFragment(end)
			return
		}
	}
	sspStart := rest
	if strings.HasPrefix(s[rest:], "//") {
		rest += 2
		end := rest
		for end < n && strings.IndexByte("/?#", s[end]) < 0 {
			end++
		}
		if end > rest {
			u.parseAuthority(rest, end)
		} else if end >= n || s[end] != '/' && s[end] != '?' && s[end] != '#' {
			uriFail(s, "Expected authority", unitIndex(s, rest))
		}
		rest = end
	}
	end := rest
	for end < n && s[end] != '?' && s[end] != '#' {
		end++
	}
	uriScan(s, rest, end, uriPath, "path")
	u.path = s[rest:end]
	rest = end
	if rest < n && s[rest] == '?' {
		end = rest + 1
		for end < n && s[end] != '#' {
			end++
		}
		uriScan(s, rest+1, end, uriUric, "query")
		u.query, u.hasQuery = s[rest+1:end], true
		rest = end
	}
	u.ssp = s[sspStart:rest]
	u.parseFragment(rest)
}

func (u *URI) parseFragment(at int) {
	s := u.input
	if at < len(s) && s[at] == '#' {
		uriScan(s, at+1, len(s), uriUric, "fragment")
		u.fragment, u.hasFragment = s[at+1:], true
	}
}

// parseAuthority reads [userinfo@]host[:port]; an authority that is
// not of that form is kept whole, with no host (a registry-based
// authority).
func (u *URI) parseAuthority(from, to int) {
	s := u.input
	u.authority, u.hasAuthority = s[from:to], true
	a := s[from:to]
	hostStart := 0
	userInfo, hasUser := "", false
	if at := strings.LastIndexByte(a, '@'); at >= 0 {
		userInfo, hasUser = a[:at], true
		hostStart = at + 1
	}
	hostPort := a[hostStart:]
	host, port := hostPort, int32(-1)
	server := true
	if strings.HasPrefix(hostPort, "[") {
		close := strings.IndexByte(hostPort, ']')
		if close < 0 {
			uriFail(s, "Expected closing bracket for IPv6 address", unitIndex(s, to))
		}
		host = hostPort[:close+1]
		tail := hostPort[close+1:]
		if tail != "" {
			if tail[0] != ':' {
				server = false
			} else if p, ok := parsePort(tail[1:]); ok {
				port = p
			} else {
				server = false
			}
		}
	} else if colon := strings.LastIndexByte(hostPort, ':'); colon >= 0 {
		host = hostPort[:colon]
		if p, ok := parsePort(hostPort[colon+1:]); ok {
			port = p
		} else {
			server = false
		}
	}
	if server && !strings.HasPrefix(host, "[") {
		server = validHostname(host)
	}
	if server && hasUser {
		for i := 0; i < len(userInfo); i++ {
			c := userInfo[i]
			if c < 0x80 && c != '%' && strings.IndexByte(uriUser, c) < 0 {
				server = false
			}
		}
	}
	if !server {
		// Registry-based: only the characters are checked.
		uriScan(s, from, to, uriReg+"[]", "authority")
		return
	}
	uriScan(s, from, from+len(userInfo), uriUser, "user info")
	u.host, u.hasHost, u.port = host, true, port
	u.userInfo, u.hasUserInfo = userInfo, hasUser
}

func parsePort(p string) (int32, bool) {
	if p == "" {
		return -1, true
	}
	var v int64
	for i := 0; i < len(p); i++ {
		if p[i] < '0' || p[i] > '9' {
			return 0, false
		}
		if v = v*10 + int64(p[i]-'0'); v > 1<<31-1 {
			return 0, false
		}
	}
	return int32(v), true
}

// validHostname accepts an IPv4 address or a domain name: labels of
// letters, digits and inner hyphens, the last starting with a letter.
func validHostname(h string) bool {
	if h == "" {
		return false
	}
	labels := strings.Split(strings.TrimSuffix(h, "."), ".")
	allDigits := true
	for _, l := range labels {
		if l == "" {
			return false
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			alnum := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
			if !alnum && !(c == '-' && i > 0 && i < len(l)-1) {
				return false
			}
			if c < '0' || c > '9' {
				allDigits = false
			}
		}
	}
	if allDigits {
		return len(labels) == 4
	}
	last := labels[len(labels)-1]
	return last[0] < '0' || last[0] > '9'
}

func (u *URI) Class_() *Class { return uriClass }

func orNull(s string, has bool) string {
	if !has {
		return NullString
	}
	return canonical(s)
}

// uriDecode undoes percent-escapes (UTF-8).
func uriDecode(s string, has bool) string {
	if !has {
		return NullString
	}
	if strings.IndexByte(s, '%') < 0 {
		return canonical(s)
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			b = append(b, hexVal(s[i+1])<<4|hexVal(s[i+2]))
			i += 2
			continue
		}
		b = append(b, s[i])
	}
	return FromGo(string(b))
}

func hexVal(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

func (u *URI) GetScheme() string                { return orNull(u.scheme, u.hasScheme) }
func (u *URI) GetRawSchemeSpecificPart() string { return canonical(u.ssp) }
func (u *URI) GetSchemeSpecificPart() string    { return uriDecode(u.ssp, true) }
func (u *URI) GetRawAuthority() string          { return orNull(u.authority, u.hasAuthority) }
func (u *URI) GetAuthority() string             { return uriDecode(u.authority, u.hasAuthority) }
func (u *URI) GetRawUserInfo() string           { return orNull(u.userInfo, u.hasUserInfo) }
func (u *URI) GetUserInfo() string              { return uriDecode(u.userInfo, u.hasUserInfo) }
func (u *URI) GetHost() string                  { return orNull(u.host, u.hasHost) }
func (u *URI) GetPort() int32                   { return u.port }
func (u *URI) GetRawPath() string               { return orNull(u.path, !u.opaque) }
func (u *URI) GetPath() string                  { return uriDecode(u.path, !u.opaque) }
func (u *URI) GetRawQuery() string              { return orNull(u.query, u.hasQuery) }
func (u *URI) GetQuery() string                 { return uriDecode(u.query, u.hasQuery) }
func (u *URI) GetRawFragment() string           { return orNull(u.fragment, u.hasFragment) }
func (u *URI) GetFragment() string              { return uriDecode(u.fragment, u.hasFragment) }
func (u *URI) IsAbsolute() bool                 { return u.hasScheme }
func (u *URI) IsOpaque() bool                   { return u.opaque }
func (u *URI) ToString() string                 { return canonical(u.input) }

// ToASCIIString is toASCIIString: other characters are escaped as
// UTF-8.
func (u *URI) ToASCIIString() string {
	if isASCII(u.input) {
		return u.input
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(u.input); i++ {
		c := u.input[i]
		if c < 0x80 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

// build assembles a URI from components, as the JDK's resolve does.
func uriBuild(scheme string, hasScheme bool, authority string, hasAuthority bool, path, query string, hasQuery bool, fragment string, hasFragment bool) *URI {
	var b strings.Builder
	if hasScheme {
		b.WriteString(scheme + ":")
	}
	if hasAuthority {
		b.WriteString("//" + authority)
	}
	b.WriteString(path)
	if hasQuery {
		b.WriteString("?" + query)
	}
	if hasFragment {
		b.WriteString("#" + fragment)
	}
	return NewURI(b.String())
}

// Resolve is resolve(URI) (RFC 2396 5.2).
func (u *URI) Resolve(r *URI) *URI {
	if r == nil {
		panic(NewNullPointerException(NullString))
	}
	if r.opaque || u.opaque {
		return r
	}
	// A reference to this document: only a fragment.
	if !r.hasScheme && !r.hasAuthority && r.path == "" && r.hasFragment && !r.hasQuery {
		if u.hasFragment && u.fragment == r.fragment {
			return u
		}
		return uriBuild(u.scheme, u.hasScheme, u.authority, u.hasAuthority, u.path, u.query, u.hasQuery, r.fragment, true)
	}
	if r.hasScheme {
		return r
	}
	if r.hasAuthority {
		return uriBuild(u.scheme, u.hasScheme, r.authority, true, r.path, r.query, r.hasQuery, r.fragment, r.hasFragment)
	}
	path := r.path
	if !strings.HasPrefix(path, "/") {
		base := u.path
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			path = base[:i+1] + path
		}
		path = uriNormalizePath(path)
	}
	return uriBuild(u.scheme, u.hasScheme, u.authority, u.hasAuthority, path, r.query, r.hasQuery, r.fragment, r.hasFragment)
}

// ResolveString is resolve(String).
func (u *URI) ResolveString(s string) *URI { return u.Resolve(URICreate(s)) }

// Normalize is normalize().
func (u *URI) Normalize() *URI {
	if u.opaque || u.path == "" {
		return u
	}
	p := uriNormalizePath(u.path)
	if p == u.path {
		return u
	}
	return uriBuild(u.scheme, u.hasScheme, u.authority, u.hasAuthority, p, u.query, u.hasQuery, u.fragment, u.hasFragment)
}

// uriNormalizePath removes "." segments and "segment/.." pairs.
func uriNormalizePath(p string) string {
	if p == "" {
		return p
	}
	abs := strings.HasPrefix(p, "/")
	segs := strings.Split(p, "/")
	trailing := false
	var out []string
	for i, s := range segs {
		last := i == len(segs)-1
		switch {
		case s == ".":
			trailing = last
		case s == "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
				trailing = last
			} else if !abs {
				out = append(out, s)
			} else {
				out = append(out, s)
			}
		case s == "" && !last:
			// The empty segment before a leading '/' or between slashes.
			if i != 0 {
				continue
			}
		case s == "" && last:
			trailing = true
		default:
			out = append(out, s)
			trailing = false
		}
	}
	res := strings.Join(out, "/")
	if abs {
		res = "/" + res
	}
	if trailing && res != "" && !strings.HasSuffix(res, "/") {
		res += "/"
	}
	// A first segment containing ':' would read as a scheme.
	if !abs && len(out) > 0 && strings.Contains(out[0], ":") {
		res = "./" + res
	}
	return res
}

func lowerASCII(s string) string { return strings.ToLower(s) }

// Equals is URI.equals: schemes and hosts compare without case.
func (u *URI) Equals(o any) bool {
	v, ok := o.(*URI)
	if !ok || v == nil {
		return false
	}
	if u == v {
		return true
	}
	if u.opaque != v.opaque || u.hasFragment != v.hasFragment || u.fragment != v.fragment {
		return false
	}
	if u.hasScheme != v.hasScheme || lowerASCII(u.scheme) != lowerASCII(v.scheme) {
		return false
	}
	if u.opaque {
		return u.ssp == v.ssp
	}
	if u.path != v.path || u.hasQuery != v.hasQuery || u.query != v.query || u.hasAuthority != v.hasAuthority {
		return false
	}
	if u.hasHost && v.hasHost {
		return u.hasUserInfo == v.hasUserInfo && u.userInfo == v.userInfo && lowerASCII(u.host) == lowerASCII(v.host) && u.port == v.port
	}
	return u.authority == v.authority
}

// HashCode is URI.hashCode.
func (u *URI) HashCode() int32 {
	hash := func(h int32, s string, has bool) int32 {
		if !has {
			return h
		}
		return h*127 + StringHashCode(s)
	}
	ignoreCase := func(h int32, s string, has bool) int32 {
		if !has {
			return h
		}
		for _, c := range units(s) {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			h = 31*h + int32(c)
		}
		return h
	}
	h := ignoreCase(0, u.scheme, u.hasScheme)
	h = hash(h, u.fragment, u.hasFragment)
	if u.opaque {
		return hash(h, u.ssp, true)
	}
	h = hash(h, u.path, true)
	h = hash(h, u.query, u.hasQuery)
	if u.hasHost {
		h = hash(h, u.userInfo, u.hasUserInfo)
		h = ignoreCase(h, u.host, true)
		h += 1949 * u.port
	} else {
		h = hash(h, u.authority, u.hasAuthority)
	}
	return h
}

// CompareTo is URI.compareTo, by the string form.
func (u *URI) CompareTo(o any) int32 {
	v, _ := o.(*URI)
	if v == nil {
		panic(NewNullPointerException(NullString))
	}
	return StringCompareTo(u.input, v.input)
}
