// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// URI is java.net.URI, ported from JDK 21 (D81): the parser (RFC 2396 as
// the JDK reads it, with its messages and indexes), the components and
// their decoding, equals, hashCode and compareTo with percent-escapes
// compared without regard to hex case, normalize, resolve and
// toASCIIString. toASCIIString of text NFC could change is refused
// (the runtime has no Unicode normaliser): UnsupportedOperationException.
type URI struct {
	Object
	scheme, fragment, authority, userInfo, host string
	port                                        int32
	path, query, schemeSpecificPart             string
	str                                         string // toString(); NullString until defined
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

func newURIObject() *URI {
	u := &URI{scheme: NullString, fragment: NullString, authority: NullString, userInfo: NullString, host: NullString,
		port: -1, path: NullString, query: NullString, schemeSpecificPart: NullString, str: NullString}
	u.SetSelf(u)
	return u
}

// NewURI is `new URI(String)`.
func NewURI(s string) *URI {
	u := newURIObject()
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"this.input\" is null"))
	}
	p := &uriParser{u: u, input: units(s), inputStr: s}
	u.str = s
	p.parse(false)
	return u
}

// URICreate is URI.create: a syntax error is an IllegalArgumentException.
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

func (u *URI) Class_() *Class { return uriClass }

func (u *URI) GetScheme() string { return u.scheme }
func (u *URI) IsAbsolute() bool  { return u.scheme != NullString }
func (u *URI) IsOpaque() bool    { return u.path == NullString }
func (u *URI) GetRawAuthority() string {
	return u.authority
}
func (u *URI) GetRawUserInfo() string { return u.userInfo }
func (u *URI) GetHost() string        { return u.host }
func (u *URI) GetPort() int32         { return u.port }
func (u *URI) GetRawPath() string     { return u.path }
func (u *URI) GetRawQuery() string    { return u.query }
func (u *URI) GetRawFragment() string { return u.fragment }
func (u *URI) GetAuthority() string   { return uriDecode(u.authority, true) }
func (u *URI) GetUserInfo() string    { return uriDecode(u.userInfo, true) }
func (u *URI) GetPath() string        { return uriDecode(u.path, true) }
func (u *URI) GetQuery() string       { return uriDecode(u.query, false) }
func (u *URI) GetFragment() string    { return uriDecode(u.fragment, false) }
func (u *URI) GetSchemeSpecificPart() string {
	return uriDecode(u.GetRawSchemeSpecificPart(), true)
}

func (u *URI) GetRawSchemeSpecificPart() string {
	if u.schemeSpecificPart != NullString {
		return u.schemeSpecificPart
	}
	var part string
	if s := u.str; s != NullString {
		su := units(s)
		start, end := 0, len(su)
		if u.scheme != NullString {
			start = int(StringLength(u.scheme)) + 1
		}
		if u.fragment != NullString {
			end -= int(StringLength(u.fragment)) + 1
		}
		if u.path != NullString && int(StringLength(u.path)) == end-start {
			part = u.path
		} else {
			part = fromUnits(su[start:end])
		}
	} else {
		var b strings.Builder
		u.appendSchemeSpecificPart(&b, u.GetAuthority(), u.GetUserInfo(), u.host, u.port, u.GetPath(), u.GetQuery())
		part = canonical(b.String())
	}
	u.schemeSpecificPart = part
	return part
}

// appendSchemeSpecificPart is the JDK's for an opaquePart of null, which
// is the only form getRawSchemeSpecificPart reaches.
func (u *URI) appendSchemeSpecificPart(b *strings.Builder, authority, userInfo, host string, port int32, path, query string) {
	if host != NullString {
		b.WriteString("//")
		if userInfo != NullString {
			b.WriteString(uriQuote(userInfo, lUSERINFO, hUSERINFO))
			b.WriteByte('@')
		}
		needBrackets := strings.Contains(host, ":") && !strings.HasPrefix(host, "[") && !strings.HasSuffix(host, "]")
		if needBrackets {
			b.WriteByte('[')
		}
		b.WriteString(host)
		if needBrackets {
			b.WriteByte(']')
		}
		if port != -1 {
			b.WriteByte(':')
			b.WriteString(IntToString(port))
		}
	} else if authority != NullString {
		b.WriteString("//")
		if strings.HasPrefix(authority, "[") {
			end := strings.IndexByte(authority, ']')
			doquote := authority
			if end != -1 && strings.Contains(authority, ":") {
				b.WriteString(authority[:end+1])
				doquote = authority[end+1:]
			}
			b.WriteString(uriQuote(doquote, lREG_NAME|lSERVER, hREG_NAME|hSERVER))
		} else {
			b.WriteString(uriQuote(authority, lREG_NAME|lSERVER, hREG_NAME|hSERVER))
		}
	}
	if path != NullString {
		b.WriteString(uriQuote(path, lPATH, hPATH))
	}
	if query != NullString {
		b.WriteByte('?')
		b.WriteString(uriQuote(query, lURIC, hURIC))
	}
}

// ToString is URI.toString (defineString when not parsed from a string).
func (u *URI) ToString() string {
	if u.str != NullString {
		return u.str
	}
	var b strings.Builder
	if u.scheme != NullString {
		b.WriteString(u.scheme)
		b.WriteByte(':')
	}
	if u.IsOpaque() {
		b.WriteString(u.schemeSpecificPart)
	} else {
		if u.host != NullString {
			b.WriteString("//")
			if u.userInfo != NullString {
				b.WriteString(u.userInfo)
				b.WriteByte('@')
			}
			needBrackets := strings.Contains(u.host, ":") && !strings.HasPrefix(u.host, "[") && !strings.HasSuffix(u.host, "]")
			if needBrackets {
				b.WriteByte('[')
			}
			b.WriteString(u.host)
			if needBrackets {
				b.WriteByte(']')
			}
			if u.port != -1 {
				b.WriteByte(':')
				b.WriteString(IntToString(u.port))
			}
		} else if u.authority != NullString {
			b.WriteString("//")
			b.WriteString(u.authority)
		}
		if u.path != NullString {
			b.WriteString(u.path)
		}
		if u.query != NullString {
			b.WriteByte('?')
			b.WriteString(u.query)
		}
	}
	if u.fragment != NullString {
		b.WriteByte('#')
		b.WriteString(u.fragment)
	}
	u.str = canonical(b.String())
	return u.str
}

// ToASCIIString is URI.toASCIIString.
func (u *URI) ToASCIIString() string { return uriEncode(u.ToString()) }

func uriToLower(c uint16) int {
	if c >= 'A' && c <= 'Z' {
		return int(c) + ('a' - 'A')
	}
	return int(c)
}

func uriToUpper(c uint16) int {
	if c >= 'a' && c <= 'z' {
		return int(c) - ('a' - 'A')
	}
	return int(c)
}

func uriEqual(s, t string) bool { return uriPercentCompare(s, t, true) == 0 }

func uriEqualIgnoringCase(s, t string) bool {
	if s == t {
		return true
	}
	if s != NullString && t != NullString {
		a, b := units(s), units(t)
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if uriToLower(a[i]) != uriToLower(b[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func uriHash(hash int32, s string) int32 {
	if s == NullString {
		return hash
	}
	if !strings.Contains(s, "%") {
		return hash*127 + StringHashCode(s)
	}
	h := int32(0)
	a := units(s)
	for index := 0; index < len(a); index++ {
		ch := a[index]
		h = 31*h + int32(ch)
		if ch == '%' {
			for i := index + 1; i < index+3; i++ {
				h = 31*h + int32(uriToUpper(a[i]))
			}
			index += 2
		}
	}
	return hash*127 + h
}

func uriHashIgnoringCase(hash int32, s string) int32 {
	if s == NullString {
		return hash
	}
	h := hash
	for _, c := range units(s) {
		h = 31*h + int32(uriToLower(c))
	}
	return h
}

func uriPercentCompare(s, t string, testForEquality bool) int32 {
	if s == t {
		return 0
	}
	if s == NullString {
		return -1
	}
	if t == NullString {
		return 1
	}
	if !strings.Contains(s, "%") {
		return StringCompareTo(s, t)
	}
	a, b := units(s), units(t)
	sn, tn := len(a), len(b)
	if sn != tn && testForEquality {
		return int32(sn - tn)
	}
	n := min(sn, tn)
	for i := 0; i < n; {
		c, d := a[i], b[i]
		val := int32(c) - int32(d)
		if c != '%' {
			if val != 0 {
				return val
			}
			i++
			continue
		}
		if d != '%' && val != 0 {
			return val
		}
		i++
		if i >= sn || i >= tn {
			panic(stringIndex(int32(i), int32(min(sn, tn))))
		}
		if v := int32(uriToLower(a[i]) - uriToLower(b[i])); v != 0 {
			return v
		}
		i++
		if i >= sn || i >= tn {
			panic(stringIndex(int32(i), int32(min(sn, tn))))
		}
		if v := int32(uriToLower(a[i]) - uriToLower(b[i])); v != 0 {
			return v
		}
		i++
	}
	return int32(sn - tn)
}

func uriCompareIgnoringCase(s, t string) int32 {
	if s == t {
		return 0
	}
	if s == NullString {
		return -1
	}
	if t == NullString {
		return 1
	}
	a, b := units(s), units(t)
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if c := uriToLower(a[i]) - uriToLower(b[i]); c != 0 {
			return int32(c)
		}
	}
	return int32(len(a) - len(b))
}

// Equals is URI.equals.
func (u *URI) Equals(o any) bool {
	if o == any(u) {
		return true
	}
	that, ok := o.(*URI)
	if !ok {
		return false
	}
	if u.IsOpaque() != that.IsOpaque() {
		return false
	}
	if !uriEqualIgnoringCase(u.scheme, that.scheme) {
		return false
	}
	if !uriEqual(u.fragment, that.fragment) {
		return false
	}
	if u.IsOpaque() {
		return uriEqual(u.schemeSpecificPart, that.schemeSpecificPart)
	}
	if !uriEqual(u.path, that.path) {
		return false
	}
	if !uriEqual(u.query, that.query) {
		return false
	}
	if u.authority == that.authority {
		return true
	}
	if u.host != NullString {
		if !uriEqual(u.userInfo, that.userInfo) {
			return false
		}
		if !uriEqualIgnoringCase(u.host, that.host) {
			return false
		}
		if u.port != that.port {
			return false
		}
	} else if u.authority != NullString {
		if !uriEqual(u.authority, that.authority) {
			return false
		}
	} else if u.authority != that.authority {
		return false
	}
	return true
}

// HashCode is URI.hashCode.
func (u *URI) HashCode() int32 {
	h := uriHashIgnoringCase(0, u.scheme)
	h = uriHash(h, u.fragment)
	if u.IsOpaque() {
		h = uriHash(h, u.schemeSpecificPart)
	} else {
		h = uriHash(h, u.path)
		h = uriHash(h, u.query)
		if u.host != NullString {
			h = uriHash(h, u.userInfo)
			h = uriHashIgnoringCase(h, u.host)
			h += 1949 * u.port
		} else {
			h = uriHash(h, u.authority)
		}
	}
	return h
}

// CompareTo is URI.compareTo.
func (u *URI) CompareTo(o any) int32 {
	that := o.(*URI)
	if that == nil {
		panic(NewNullPointerException("Cannot read field \"scheme\" because \"that\" is null"))
	}
	if c := uriCompareIgnoringCase(u.scheme, that.scheme); c != 0 {
		return c
	}
	if u.IsOpaque() {
		if that.IsOpaque() {
			if c := uriPercentCompare(u.schemeSpecificPart, that.schemeSpecificPart, false); c != 0 {
				return c
			}
			return uriPercentCompare(u.fragment, that.fragment, false)
		}
		return 1
	} else if that.IsOpaque() {
		return -1
	}
	if u.host != NullString && that.host != NullString {
		if c := uriPercentCompare(u.userInfo, that.userInfo, false); c != 0 {
			return c
		}
		if c := uriCompareIgnoringCase(u.host, that.host); c != 0 {
			return c
		}
		if c := u.port - that.port; c != 0 {
			return c
		}
	} else {
		if c := uriPercentCompare(u.authority, that.authority, false); c != 0 {
			return c
		}
	}
	if c := uriPercentCompare(u.path, that.path, false); c != 0 {
		return c
	}
	if c := uriPercentCompare(u.query, that.query, false); c != 0 {
		return c
	}
	return uriPercentCompare(u.fragment, that.fragment, false)
}

// Resolve is URI.resolve(URI).
func (u *URI) Resolve(child *URI) *URI {
	if child == nil {
		panic(NewNullPointerException("Cannot invoke \"java.net.URI.isOpaque()\" because \"child\" is null"))
	}
	base := u
	if child.IsOpaque() || base.IsOpaque() {
		return child
	}
	if child.scheme == NullString && child.authority == NullString && child.path == "" && child.fragment != NullString && child.query == NullString {
		if base.fragment != NullString && child.fragment == base.fragment {
			return base
		}
		ru := newURIObject()
		ru.scheme, ru.authority, ru.userInfo, ru.host, ru.port = base.scheme, base.authority, base.userInfo, base.host, base.port
		ru.path, ru.fragment, ru.query = base.path, child.fragment, base.query
		return ru
	}
	if child.scheme != NullString {
		return child
	}
	ru := newURIObject()
	ru.scheme = base.scheme
	ru.query = child.query
	ru.fragment = child.fragment
	if child.authority == NullString {
		ru.authority, ru.host, ru.userInfo, ru.port = base.authority, base.host, base.userInfo, base.port
		cp := child.path
		if cp != "" && cp[0] == '/' {
			ru.path = child.path
		} else {
			ru.path = uriResolvePath(base.path, cp, base.IsAbsolute())
		}
	} else {
		ru.authority, ru.host, ru.userInfo, ru.port, ru.path = child.authority, child.host, child.userInfo, child.port, child.path
	}
	return ru
}

// ResolveString is URI.resolve(String).
func (u *URI) ResolveString(s string) *URI { return u.Resolve(URICreate(s)) }

func uriResolvePath(base, child string, absolute bool) string {
	i := strings.LastIndexByte(base, '/')
	path := ""
	if child == "" {
		if i >= 0 {
			path = base[:i+1]
		}
	} else if i >= 0 || !absolute {
		path = base[:i+1] + child
	} else {
		path = "/" + child
	}
	return uriNormalizePath(path)
}

// Normalize is URI.normalize.
func (u *URI) Normalize() *URI {
	if u.IsOpaque() || u.path == NullString || u.path == "" {
		return u
	}
	np := uriNormalizePath(u.path)
	if np == u.path {
		return u
	}
	v := newURIObject()
	v.scheme, v.fragment, v.authority, v.userInfo, v.host, v.port = u.scheme, u.fragment, u.authority, u.userInfo, u.host, u.port
	v.path, v.query = np, u.query
	return v
}

// uriNormalizePath is URI.normalize(String): needsNormalization, split,
// removeDots, maybeAddLeadingDot and join over the path's code units.
func uriNormalizePath(ps string) string {
	pu := units(ps)
	ns := uriNeedsNormalization(pu)
	if ns < 0 {
		return ps
	}
	path := append([]uint16{}, pu...)
	segs := make([]int, ns)
	uriSplit(path, segs)
	uriRemoveDots(path, segs)
	uriMaybeAddLeadingDot(path, segs)
	s := fromUnits(path[:uriJoin(path, segs)])
	if s == ps {
		return ps
	}
	return s
}

func uriNeedsNormalization(path []uint16) int {
	normal := true
	ns := 0
	end := len(path) - 1
	p := 0
	for p <= end {
		if path[p] != '/' {
			break
		}
		p++
	}
	if p > 1 {
		normal = false
	}
	for p <= end {
		if path[p] == '.' && (p == end || path[p+1] == '/' || (path[p+1] == '.' && (p+1 == end || path[p+2] == '/'))) {
			normal = false
		}
		ns++
		for p <= end {
			p++
			if path[p-1] != '/' {
				continue
			}
			for p <= end {
				if path[p] != '/' {
					break
				}
				normal = false
				p++
			}
			break
		}
	}
	if normal {
		return -1
	}
	return ns
}

func uriSplit(path []uint16, segs []int) {
	end := len(path) - 1
	p, i := 0, 0
	for p <= end {
		if path[p] != '/' {
			break
		}
		path[p] = 0
		p++
	}
	for p <= end {
		segs[i] = p
		i++
		p++
		for p <= end {
			p++
			if path[p-1] != '/' {
				continue
			}
			path[p-1] = 0
			for p <= end {
				if path[p] != '/' {
					break
				}
				path[p] = 0
				p++
			}
			break
		}
	}
	if i != len(segs) {
		panic("jago: java.net.URI internal assertion")
	}
}

func uriJoin(path []uint16, segs []int) int {
	end := len(path) - 1
	p := 0
	if path[p] == 0 {
		path[p] = '/'
		p++
	}
	for _, q := range segs {
		if q == -1 {
			continue
		}
		if p == q {
			for p <= end && path[p] != 0 {
				p++
			}
			if p <= end {
				path[p] = '/'
				p++
			}
		} else if p < q {
			for q <= end && path[q] != 0 {
				path[p] = path[q]
				p++
				q++
			}
			if q <= end {
				path[p] = '/'
				p++
			}
		} else {
			panic("jago: java.net.URI internal assertion")
		}
	}
	return p
}

func uriRemoveDots(path []uint16, segs []int) {
	ns := len(segs)
	end := len(path) - 1
	for i := 0; i < ns; i++ {
		dots := 0
		for {
			p := segs[i]
			if path[p] == '.' {
				if p == end {
					dots = 1
					break
				} else if path[p+1] == 0 {
					dots = 1
					break
				} else if path[p+1] == '.' && (p+1 == end || path[p+2] == 0) {
					dots = 2
					break
				}
			}
			i++
			if i >= ns {
				break
			}
		}
		if i > ns || dots == 0 {
			break
		}
		if dots == 1 {
			segs[i] = -1
		} else {
			j := i - 1
			for ; j >= 0; j-- {
				if segs[j] != -1 {
					break
				}
			}
			if j >= 0 {
				q := segs[j]
				if !(path[q] == '.' && path[q+1] == '.' && path[q+2] == 0) {
					segs[i] = -1
					segs[j] = -1
				}
			}
		}
	}
}

func uriMaybeAddLeadingDot(path []uint16, segs []int) {
	if path[0] == 0 {
		return
	}
	ns := len(segs)
	f := 0
	for f < ns {
		if segs[f] >= 0 {
			break
		}
		f++
	}
	if f >= ns || f == 0 {
		return
	}
	p := segs[f]
	for p < len(path) && path[p] != ':' && path[p] != 0 {
		p++
	}
	if p >= len(path) || path[p] == 0 {
		return
	}
	path[0] = '.'
	path[1] = 0
	segs[0] = 0
}

// The character classes of the URI grammar as the JDK's masks.
const (
	lDIGIT          uint64 = 0x3FF000000000000
	hDIGIT          uint64 = 0
	hUPALPHA        uint64 = 0x7FFFFFE
	hLOWALPHA       uint64 = 0x7FFFFFE00000000
	lALPHA          uint64 = 0
	hALPHA                 = hLOWALPHA | hUPALPHA
	lALPHANUM              = lDIGIT | lALPHA
	hALPHANUM              = hDIGIT | hALPHA
	lHEX                   = lDIGIT
	hHEX            uint64 = 0x7E0000007E
	lMARK           uint64 = 0x678200000000
	hMARK           uint64 = 0x4000000080000000
	lUNRESERVED            = lALPHANUM | lMARK
	hUNRESERVED            = hALPHANUM | hMARK
	lRESERVED       uint64 = 0xAC00985000000000
	hRESERVED       uint64 = 0x28000001
	lESCAPED        uint64 = 1
	hESCAPED        uint64 = 0
	lURIC                  = lRESERVED | lUNRESERVED | lESCAPED
	hURIC                  = hRESERVED | hUNRESERVED | hESCAPED
	lPCHAR                 = lUNRESERVED | lESCAPED | 0x2400185000000000
	hPCHAR                 = hUNRESERVED | hESCAPED | 0x1
	lPATH                  = lPCHAR | 0x800800000000000
	hPATH                  = hPCHAR
	lDASH           uint64 = 0x200000000000
	hDASH           uint64 = 0
	lDOT            uint64 = 0x400000000000
	hDOT            uint64 = 0
	lUSERINFO              = lUNRESERVED | lESCAPED | 0x2C00185000000000
	hUSERINFO              = hUNRESERVED | hESCAPED
	lREG_NAME              = lUNRESERVED | lESCAPED | 0x2C00185000000000
	hREG_NAME              = hUNRESERVED | hESCAPED | 0x1
	lSERVER                = lUSERINFO | lALPHANUM | lDASH | 0x400400000000000
	hSERVER                = hUSERINFO | hALPHANUM | hDASH | 0x28000001
	lSERVER_PERCENT        = lSERVER | 0x2000000000
	hSERVER_PERCENT        = hSERVER
	lSCHEME                = lALPHA | lDIGIT | 0x680000000000
	hSCHEME                = hALPHA | hDIGIT
	lSCOPE_ID              = lALPHANUM | 0x400000000000
	hSCOPE_ID              = hALPHANUM | 0x80000000
)

func uriMatch(c uint16, lowMask, highMask uint64) bool {
	if c == 0 {
		return false
	}
	if c < 64 {
		return (uint64(1)<<c)&lowMask != 0
	}
	if c < 128 {
		return (uint64(1)<<(c-64))&highMask != 0
	}
	return false
}

const uriHexDigits = "0123456789ABCDEF"

func uriAppendEscape(b *strings.Builder, x byte) {
	b.WriteByte('%')
	b.WriteByte(uriHexDigits[x>>4&0x0f])
	b.WriteByte(uriHexDigits[x&0x0f])
}

// uriQuote is URI.quote.
func uriQuote(s string, lowMask, highMask uint64) string {
	a := units(s)
	var b *strings.Builder
	allowNonASCII := lowMask&lESCAPED != 0
	start := func(i int) {
		if b == nil {
			b = &strings.Builder{}
			b.WriteString(fromUnits(a[:i]))
		}
	}
	for i, c := range a {
		if c < 0x80 {
			if !uriMatch(c, lowMask, highMask) {
				start(i)
				uriAppendEscape(b, byte(c))
			} else if b != nil {
				b.WriteByte(byte(c))
			}
		} else if allowNonASCII && (jIsSpaceChar(int(c)) || jIsISOControl(int(c))) {
			start(i)
			for _, x := range appendUTF8(nil, rune(c)) {
				uriAppendEscape(b, x)
			}
		} else if b != nil {
			b.WriteString(fromUnits([]uint16{c}))
		}
	}
	if b == nil {
		return s
	}
	return canonical(b.String())
}

// uriEncode is URI.encode: NFC, then UTF-8 with the bytes past ASCII
// escaped. Text NFC could change is refused (the runtime has no Unicode
// normaliser). A lone surrogate is a malformed input to the JDK's
// encoder, whose exception the JDK swallows, leaving its buffer null.
func uriEncode(s string) string {
	a := units(s)
	need := false
	for _, c := range a {
		if c >= 0x80 {
			need = true
			break
		}
	}
	if !need {
		return s
	}
	for i := 0; i < len(a); {
		cp := cpAt(a, i)
		if charIs(nfcUnstable[:], int32(cp)) {
			panic(NewUnsupportedOperationException("jago: java.net.URI.toASCIIString of text Unicode normalization (NFC) could change is not modelled"))
		}
		i += charCount(cp)
	}
	var out []byte
	for i := 0; i < len(a); {
		cp := cpAt(a, i)
		if cp >= 0xD800 && cp <= 0xDFFF {
			panic(NewNullPointerException("Cannot invoke \"java.nio.ByteBuffer.hasRemaining()\" because \"bb\" is null"))
		}
		out = appendUTF8(out, rune(cp))
		i += charCount(cp)
	}
	var b strings.Builder
	for _, x := range out {
		if x >= 0x80 {
			uriAppendEscape(&b, x)
		} else {
			b.WriteByte(x)
		}
	}
	return b.String()
}

func uriHexVal(c uint16) int {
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

// uriDecode is URI.decode: each run of escapes is UTF-8, decoded with
// replacement.
func uriDecode(s string, ignorePercentInBrackets bool) string {
	if s == NullString || s == "" || !strings.Contains(s, "%") {
		return s
	}
	a := units(s)
	n := len(a)
	var out []uint16
	c := a[0]
	betweenBrackets := false
	for i := 0; i < n; {
		if c == '[' {
			betweenBrackets = true
		} else if betweenBrackets && c == ']' {
			betweenBrackets = false
		}
		if c != '%' || (betweenBrackets && ignorePercentInBrackets) {
			out = append(out, c)
			i++
			if i >= n {
				break
			}
			c = a[i]
			continue
		}
		var bb []byte
		for {
			if i+2 >= n {
				panic(stringIndex(int32(min(i+2, n)), int32(n)))
			}
			bb = append(bb, byte((uriHexVal(a[i+1])&0xf)<<4|(uriHexVal(a[i+2])&0xf)))
			i += 3
			if i >= n {
				break
			}
			c = a[i]
			if c != '%' {
				break
			}
		}
		out = append(out, decodeUTF8(bb)...)
	}
	return fromUnits(out)
}

// uriParser is URI.Parser.
type uriParser struct {
	u                      *URI
	input                  []uint16
	inputStr               string
	requireServerAuthority bool
	ipv6byteCount          int
}

func (p *uriParser) fail(reason string, at int) {
	panic(New3((*URISyntaxException).InitIRI, p.inputStr, reason, int32(at)))
}

func (p *uriParser) failNoIndex(reason string) {
	panic(New2((*URISyntaxException).InitIR, p.inputStr, reason))
}

func (p *uriParser) failExpecting(expected string, at int) { p.fail("Expected "+expected, at) }

func (p *uriParser) sub(a, b int) string { return fromUnits(p.input[a:b]) }

func (p *uriParser) at(start, end int, c uint16) bool {
	return start < end && p.input[start] == c
}

func (p *uriParser) atStr(start, end int, s string) bool {
	q := start
	if len(s) > end-q {
		return false
	}
	i := 0
	for i < len(s) {
		if p.input[q] != uint16(s[i]) {
			break
		}
		q++
		i++
	}
	return i == len(s)
}

func (p *uriParser) scanChar(start, end int, c uint16) int {
	if start < end && p.input[start] == c {
		return start + 1
	}
	return start
}

func (p *uriParser) scanErrStop(start, end int, err, stop string) int {
	q := start
	for q < end {
		c := p.input[q]
		if c < 0x80 && strings.IndexByte(err, byte(c)) >= 0 {
			return -1
		}
		if c < 0x80 && strings.IndexByte(stop, byte(c)) >= 0 {
			break
		}
		q++
	}
	return q
}

func (p *uriParser) scanStop(start, end int, stop string) int {
	q := start
	for q < end {
		c := p.input[q]
		if c < 0x80 && strings.IndexByte(stop, byte(c)) >= 0 {
			break
		}
		q++
	}
	return q
}

func (p *uriParser) scanEscape(start, n int, first uint16) int {
	q := start
	c := first
	if c == '%' {
		if q+3 <= n && uriMatch(p.input[q+1], lHEX, hHEX) && uriMatch(p.input[q+2], lHEX, hHEX) {
			return q + 3
		}
		p.fail("Malformed escape pair", q)
	} else if c > 128 && !jIsSpaceChar(int(c)) && !jIsISOControl(int(c)) {
		return q + 1
	}
	return q
}

func (p *uriParser) scanMask(start, n int, lowMask, highMask uint64) int {
	q := start
	for q < n {
		c := p.input[q]
		if uriMatch(c, lowMask, highMask) {
			q++
			continue
		}
		if lowMask&lESCAPED != 0 {
			r := p.scanEscape(q, n, c)
			if r > q {
				q = r
				continue
			}
		}
		break
	}
	return q
}

func (p *uriParser) checkChars(start, end int, lowMask, highMask uint64, what string) {
	if q := p.scanMask(start, end, lowMask, highMask); q < end {
		p.fail("Illegal character in "+what, q)
	}
}

func (p *uriParser) checkChar(q int, lowMask, highMask uint64, what string) {
	p.checkChars(q, q+1, lowMask, highMask, what)
}

func (p *uriParser) parse(rsa bool) {
	p.requireServerAuthority = rsa
	n := len(p.input)
	q := p.scanErrStop(0, n, "/?#", ":")
	u := p.u
	if q >= 0 && p.at(q, n, ':') {
		if q == 0 {
			p.failExpecting("scheme name", 0)
		}
		p.checkChar(0, lALPHA, hALPHA, "scheme name")
		p.checkChars(1, q, lSCHEME, hSCHEME, "scheme name")
		u.scheme = p.sub(0, q)
		q++
		if p.at(q, n, '/') {
			q = p.parseHierarchical(q, n)
		} else {
			r := p.scanStop(q, n, "#")
			if r <= q {
				p.failExpecting("scheme-specific part", q)
			}
			p.checkChars(q, r, lURIC, hURIC, "opaque part")
			u.schemeSpecificPart = p.sub(q, r)
			q = r
		}
	} else {
		q = p.parseHierarchical(0, n)
	}
	if p.at(q, n, '#') {
		p.checkChars(q+1, n, lURIC, hURIC, "fragment")
		u.fragment = p.sub(q+1, n)
		q = n
	}
	if q < n {
		p.fail("end of URI", q)
	}
}

func (p *uriParser) parseHierarchical(start, n int) int {
	q := start
	if p.at(q, n, '/') && p.at(q+1, n, '/') {
		q += 2
		r := p.scanStop(q, n, "/?#")
		if r > q {
			q = p.parseAuthority(q, r)
		} else if r < n {
			// DEVIATION: allow empty authority prior to non-empty path, query component or fragment identifier
		} else {
			p.failExpecting("authority", q)
		}
	}
	r := p.scanStop(q, n, "?#")
	p.checkChars(q, r, lPATH, hPATH, "path")
	p.u.path = p.sub(q, r)
	q = r
	if p.at(q, n, '?') {
		q++
		r = p.scanStop(q, n, "#")
		p.checkChars(q, r, lURIC, hURIC, "query")
		p.u.query = p.sub(q, r)
		q = r
	}
	return q
}

func (p *uriParser) parseAuthority(start, n int) int {
	u := p.u
	q := start
	r := q
	var ex Throwable
	var serverChars bool
	if p.scanStop(q, n, "]") > q {
		serverChars = p.scanMask(q, n, lSERVER_PERCENT, hSERVER_PERCENT) == n
	} else {
		serverChars = p.scanMask(q, n, lSERVER, hSERVER) == n
	}
	qreg := p.scanMask(q, n, lREG_NAME, hREG_NAME)
	regChars := qreg == n
	if regChars && !serverChars {
		u.authority = p.sub(q, n)
		return n
	}
	skipParseException := !p.requireServerAuthority && regChars
	if serverChars {
		x := try(func() {
			r = p.parseServer(q, n, skipParseException)
			if r < n {
				if skipParseException {
					u.userInfo, u.host, u.port = NullString, NullString, -1
					r = q
				} else {
					p.failExpecting("end of authority", r)
				}
			} else {
				u.authority = p.sub(q, n)
			}
		})
		if x != nil {
			if _, syntax := x.Self().(*URISyntaxException); !syntax {
				panic(x.Self())
			}
			u.userInfo, u.host, u.port = NullString, NullString, -1
			if p.requireServerAuthority {
				panic(x.Self())
			}
			ex = x
			r = q
		}
	}
	if r < n {
		if regChars {
			u.authority = p.sub(q, n)
		} else if ex != nil {
			panic(ex.Self())
		} else if serverChars {
			p.fail("Illegal character in authority", r)
		} else {
			p.fail("Illegal character in authority", qreg)
		}
	}
	return n
}

func (p *uriParser) parseServer(start, n int, skipParseException bool) int {
	u := p.u
	q := start
	r := p.scanErrStop(q, n, "/?#", "@")
	if r >= q && p.at(r, n, '@') {
		p.checkChars(q, r, lUSERINFO, hUSERINFO, "user info")
		u.userInfo = p.sub(q, r)
		q = r + 1
	}
	if p.at(q, n, '[') {
		q++
		r = p.scanErrStop(q, n, "/?#", "]")
		if r > q && p.at(r, n, ']') {
			s := p.scanStop(q, r, "%")
			if s > q {
				p.parseIPv6Reference(q, s)
				if s+1 == r {
					p.failNoIndex("scope id expected")
				}
				p.checkChars(s+1, r, lSCOPE_ID, hSCOPE_ID, "scope id")
			} else {
				p.parseIPv6Reference(q, r)
			}
			u.host = p.sub(q-1, r+1)
			q = r + 1
		} else {
			p.failExpecting("closing bracket for IPv6 address", r)
		}
	} else {
		r = p.parseIPv4Address(q, n)
		if r <= q {
			r = p.parseHostname(q, n, skipParseException)
		}
		q = r
	}
	if p.at(q, n, ':') {
		q++
		r = p.scanStop(q, n, "/")
		if r > q {
			p.checkChars(q, r, lDIGIT, hDIGIT, "port number")
			v, ok := uriParseInt(p.input[q:r])
			if !ok {
				p.fail("Malformed port number", q)
			}
			u.port = v
			q = r
		}
	} else if q < n && skipParseException {
		return q
	}
	if q < n {
		p.failExpecting("port number", q)
	}
	return q
}

// uriParseInt is Integer.parseInt over decimal digits: false when the
// value is past Integer.MAX_VALUE.
func uriParseInt(d []uint16) (int32, bool) {
	v := int64(0)
	for _, c := range d {
		v = v*10 + int64(c-'0')
		if v > 0x7FFFFFFF {
			return 0, false
		}
	}
	return int32(v), true
}

func (p *uriParser) scanByte(start, n int) int {
	q := start
	r := p.scanMask(q, n, lDIGIT, hDIGIT)
	if r <= q {
		return r
	}
	i := q
	for {
		j := p.scanChar(i, r, '0')
		if j <= i {
			break
		}
		i = j
	}
	significant := r - i
	if significant < 3 {
		return r
	}
	if significant > 3 {
		return q
	}
	if v, _ := uriParseInt(p.input[q:r]); v > 255 {
		return q
	}
	return r
}

func (p *uriParser) scanIPv4Address(start, n int, strict bool) int {
	q := start
	var r int
	m := p.scanMask(q, n, lDIGIT|lDOT, hDIGIT|hDOT)
	if m <= q || (strict && m != n) {
		return -1
	}
	for {
		if r = p.scanByte(q, m); r <= q {
			break
		}
		q = r
		if r = p.scanChar(q, m, '.'); r <= q {
			break
		}
		q = r
		if r = p.scanByte(q, m); r <= q {
			break
		}
		q = r
		if r = p.scanChar(q, m, '.'); r <= q {
			break
		}
		q = r
		if r = p.scanByte(q, m); r <= q {
			break
		}
		q = r
		if r = p.scanChar(q, m, '.'); r <= q {
			break
		}
		q = r
		if r = p.scanByte(q, m); r <= q {
			break
		}
		q = r
		if r < m {
			break
		}
		return r
	}
	if strict {
		p.fail("Malformed IPv4 address", r)
	}
	return -1
}

func (p *uriParser) takeIPv4Address(start, n int, expected string) int {
	q := p.scanIPv4Address(start, n, true)
	if q <= start {
		p.failExpecting(expected, start)
	}
	return q
}

func (p *uriParser) parseIPv4Address(start, n int) int {
	var q int
	if x := try(func() { q = p.scanIPv4Address(start, n, false) }); x != nil {
		return -1
	}
	if q == -1 {
		return q
	}
	if q > start && q < n && p.input[q] != ':' {
		return -1
	}
	if q > start {
		p.u.host = p.sub(start, q)
	}
	return q
}

func (p *uriParser) parseHostname(start, n int, skipParseException bool) int {
	q := start
	l := -1
	for {
		r := p.scanMask(q, n, lALPHANUM, hALPHANUM)
		if r <= q {
			break
		}
		l = q
		q = r
		r = p.scanMask(q, n, lALPHANUM|lDASH, hALPHANUM|hDASH)
		if r > q {
			if p.input[r-1] == '-' {
				p.fail("Illegal character in hostname", r-1)
			}
			q = r
		}
		r = p.scanChar(q, n, '.')
		if r <= q {
			break
		}
		q = r
		if q >= n {
			break
		}
	}
	if q < n && !p.at(q, n, ':') {
		if skipParseException {
			return q
		}
		p.fail("Illegal character in hostname", q)
	}
	if l < 0 {
		p.failExpecting("hostname", start)
	}
	if l > start && !uriMatch(p.input[l], lALPHA, hALPHA) {
		p.fail("Illegal character in hostname", l)
	}
	p.u.host = p.sub(start, q)
	return q
}

func (p *uriParser) parseIPv6Reference(start, n int) int {
	q := start
	compressedZeros := false
	r := p.scanHexSeq(q, n)
	if r > q {
		q = r
		if p.atStr(q, n, "::") {
			compressedZeros = true
			q = p.scanHexPost(q+2, n)
		} else if p.at(q, n, ':') {
			q = p.takeIPv4Address(q+1, n, "IPv4 address")
			p.ipv6byteCount += 4
		}
	} else if p.atStr(q, n, "::") {
		compressedZeros = true
		q = p.scanHexPost(q+2, n)
	}
	if q < n {
		p.fail("Malformed IPv6 address", start)
	}
	if p.ipv6byteCount > 16 {
		p.fail("IPv6 address too long", start)
	}
	if !compressedZeros && p.ipv6byteCount < 16 {
		p.fail("IPv6 address too short", start)
	}
	if compressedZeros && p.ipv6byteCount == 16 {
		p.fail("Malformed IPv6 address", start)
	}
	return q
}

func (p *uriParser) scanHexPost(start, n int) int {
	q := start
	if q == n {
		return q
	}
	r := p.scanHexSeq(q, n)
	if r > q {
		q = r
		if p.at(q, n, ':') {
			q++
			q = p.takeIPv4Address(q, n, "hex digits or IPv4 address")
			p.ipv6byteCount += 4
		}
	} else {
		q = p.takeIPv4Address(q, n, "hex digits or IPv4 address")
		p.ipv6byteCount += 4
	}
	return q
}

func (p *uriParser) scanHexSeq(start, n int) int {
	q := start
	r := p.scanMask(q, n, lHEX, hHEX)
	if r <= q {
		return -1
	}
	if p.at(r, n, '.') {
		return -1
	}
	if r > q+4 {
		p.fail("IPv6 hexadecimal digit sequence too long", q)
	}
	p.ipv6byteCount += 2
	q = r
	for q < n {
		if !p.at(q, n, ':') {
			break
		}
		if p.at(q+1, n, ':') {
			break
		}
		q++
		r = p.scanMask(q, n, lHEX, hHEX)
		if r <= q {
			p.failExpecting("digits for an IPv6 address", q)
		}
		if p.at(r, n, '.') {
			q--
			break
		}
		if r > q+4 {
			p.fail("IPv6 hexadecimal digit sequence too long", q)
		}
		p.ipv6byteCount += 2
		q = r
	}
	return q
}
