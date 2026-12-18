// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// The java.net.URI parser: the grammar of RFC 2396 as amended by RFC
// 2732 (bracketed IPv6 references), with the reason and index of a
// syntax error as the JDK reports them. A URI is
//
//	[scheme:] scheme-specific-part [# fragment]
//
// and a scheme-specific part is either opaque (the URI has a scheme and
// the part does not begin with '/') or hierarchical:
//
//	[// authority] path [? query]
//
// An authority is first read as server-based, [user-info@]host[:port];
// when that fails and the text is a legal registry name it is taken as
// registry-based, and when it is neither, the server-based failure is
// the one reported.

// uriFault is a syntax error: its reason and the index it is reported at
// (-1 for none).
type uriFault struct {
	reason string
	index  int
}

// uriParts is what a parse produces. Undefined components are NullString.
type uriParts struct {
	scheme, ssp, authority, userInfo, host, path, query, fragment string
	port                                                          int32
}

type uriParser struct {
	s     string   // the input
	u     []uint16 // its UTF-16 units when it is not ASCII
	n     int
	fault uriFault
	out   uriParts
}

func (p *uriParser) at(i int) uint16 {
	if p.u != nil {
		return p.u[i]
	}
	return uint16(p.s[i])
}

func (p *uriParser) sub(a, b int) string {
	if p.u == nil {
		return p.s[a:b]
	}
	return fromUnits(p.u[a:b])
}

func (p *uriParser) fail(reason string, index int) bool {
	p.fault = uriFault{reason, index}
	return false
}

// indexOf finds the first unit c in [a, b), or -1.
func (p *uriParser) indexOf(c uint16, a, b int) int {
	for i := a; i < b; i++ {
		if p.at(i) == c {
			return i
		}
	}
	return -1
}

// uriParse parses s. A nil result carries the fault.
func uriParse(s string) (uriParts, *uriFault) {
	p := &uriParser{s: s, n: len(s)}
	if !isASCII(s) {
		p.u = units(s)
		p.n = len(p.u)
	}
	p.out = uriParts{scheme: NullString, ssp: NullString, authority: NullString, userInfo: NullString,
		host: NullString, path: NullString, query: NullString, fragment: NullString, port: -1}
	if !p.parse() {
		f := p.fault
		return uriParts{}, &f
	}
	return p.out, nil
}

func (p *uriParser) parse() bool {
	n := p.n
	// The fragment starts at the first '#'.
	f := p.indexOf('#', 0, n)
	if f < 0 {
		f = n
	}
	start := 0
	// A scheme ends at the first ':' that comes before any '/', '?' or '#'.
	for i := 0; i < f; i++ {
		c := p.at(i)
		if c == '/' || c == '?' {
			break
		}
		if c != ':' {
			continue
		}
		if i == 0 {
			return p.fail("Expected scheme name", 0)
		}
		if !p.checkScheme(i) {
			return false
		}
		p.out.scheme = p.sub(0, i)
		start = i + 1
		if start == f {
			return p.fail("Expected scheme-specific part", start)
		}
		break
	}
	p.out.ssp = p.sub(start, f)
	if p.out.scheme != NullString && p.at(start) != '/' {
		if !p.checkText(start, f, uriURIChar, "Illegal character in opaque part") {
			return false
		}
	} else if !p.hierarchical(start, f) {
		return false
	}
	if f < n {
		if !p.checkText(f+1, n, uriURIChar, "Illegal character in fragment") {
			return false
		}
		p.out.fragment = p.sub(f+1, n)
	}
	return true
}

func (p *uriParser) checkScheme(end int) bool {
	for i := 0; i < end; i++ {
		c := p.at(i)
		if i == 0 && !(c < 128 && uriAlpha.has(c)) || i > 0 && !(c < 128 && uriSchemeChar.has(c)) {
			return p.fail("Illegal character in scheme name", i)
		}
	}
	return true
}

// checkText checks that [a, b) is made of characters of the set, legal
// escapes and "other" characters.
func (p *uriParser) checkText(a, b int, set uriSet, what string) bool {
	for i := a; i < b; i++ {
		c := p.at(i)
		switch {
		case c < 128:
			if c == '%' {
				if i+2 >= b || !uriIsHex(p.at(i+1)) || !uriIsHex(p.at(i+2)) {
					return p.fail("Malformed escape pair", i)
				}
				i += 2
			} else if !set.has(c) {
				return p.fail(what, i)
			}
		case !uriOther(c):
			return p.fail(what, i)
		}
	}
	return true
}

// hierarchical parses [a, f) as [//authority] path [?query].
func (p *uriParser) hierarchical(a, f int) bool {
	q := a
	if q+1 < f && p.at(q) == '/' && p.at(q+1) == '/' {
		if q+2 == p.n {
			return p.fail("Expected authority", q+2)
		}
		e := q + 2
		for e < f && p.at(e) != '/' && p.at(e) != '?' {
			e++
		}
		if e > q+2 && !p.authority(q+2, e) {
			return false
		}
		q = e
	}
	pe := p.indexOf('?', q, f)
	if pe < 0 {
		pe = f
	}
	if !p.checkText(q, pe, uriPathChar, "Illegal character in path") {
		return false
	}
	p.out.path = p.sub(q, pe)
	if pe < f {
		if !p.checkText(pe+1, f, uriURIChar, "Illegal character in query") {
			return false
		}
		p.out.query = p.sub(pe+1, f)
	}
	return true
}

// authority parses [a, b) as server-based or, failing that, registry-based.
// Two scans come first. The server scan accepts the characters of a
// user-info, host and port and the brackets of an IPv6 reference; when the
// authority has a '[' or a ']' after its first character a '%' is an
// ordinary character (the start of a scope id), otherwise it must begin a
// well-formed escape. The registry scan accepts registry-name characters
// and escapes, and stops at the first other character; a bad escape before
// that is an error. Text the server scan rejects is an illegal authority,
// reported where the registry scan stops. Otherwise the server parse is
// tried, and registry-based taken if it fails and the registry scan
// reached the end.
func (p *uriParser) authority(a, b int) bool {
	rawPercent := a < b && p.at(a) != ']' && (p.indexOf('[', a, b) >= 0 || p.indexOf(']', a+1, b) >= 0)
	serverOK := true
	for i := a; i < b && serverOK; i++ {
		c := p.at(i)
		switch {
		case c == '%':
			if !rawPercent {
				if i+2 >= b || !uriIsHex(p.at(i+1)) || !uriIsHex(p.at(i+2)) {
					return p.fail("Malformed escape pair", i)
				}
				i += 2
			}
		case c < 128:
			serverOK = uriAuthorityChar.has(c)
		default:
			serverOK = uriOther(c)
		}
	}
	regStop := a
	for regStop < b {
		c := p.at(regStop)
		if c == '%' {
			if regStop+2 >= b || !uriIsHex(p.at(regStop+1)) || !uriIsHex(p.at(regStop+2)) {
				return p.fail("Malformed escape pair", regStop)
			}
			regStop += 3
			continue
		}
		if c < 128 && !uriRegNameChar.has(c) || c >= 128 && !uriOther(c) {
			break
		}
		regStop++
	}
	if !serverOK {
		return p.fail("Illegal character in authority", regStop)
	}
	if p.server(a, b) {
		p.out.authority = p.sub(a, b)
		return true
	}
	if regStop == b {
		p.out.authority = p.sub(a, b)
		p.out.userInfo, p.out.host, p.out.port = NullString, NullString, -1
		return true
	}
	return false
}

// server parses [a, b) as [user-info@]host[:port] into the result.
func (p *uriParser) server(a, b int) bool {
	q := a
	if at := p.indexOf('@', a, b); at >= 0 {
		if !p.checkText(a, at, uriUserInfoChar, "Illegal character in user info") {
			return false
		}
		p.out.userInfo = p.sub(a, at)
		q = at + 1
	}
	if q < b && p.at(q) == '[' {
		close := p.indexOf(']', q+1, b)
		if close < 0 {
			return p.fail("Expected closing bracket for IPv6 address", b)
		}
		if !p.ipv6(q+1, close) {
			return false
		}
		p.out.host = p.sub(q, close+1)
		q = close + 1
		if q < b && p.at(q) != ':' {
			return p.fail("Expected port number", q)
		}
	} else {
		e := p.scanHost(q, b)
		if e < 0 {
			return false
		}
		p.out.host = p.sub(q, e)
		q = e
	}
	if q < b { // at ':'
		q++
		if q < b {
			port := int64(0)
			for i := q; i < b; i++ {
				c := p.at(i)
				if c < '0' || c > '9' {
					return p.fail("Illegal character in port number", i)
				}
				if port <= 1<<31 {
					port = port*10 + int64(c-'0')
				}
			}
			if port > 1<<31-1 {
				return p.fail("Malformed port number", q)
			}
			p.out.port = int32(port)
		}
	}
	return true
}

// scanHost reads the host name or IPv4 address at q, ending at b or at a
// ':', and returns where it ends, or -1 with the fault set. A host name is
// labels of letters, digits and '-' (not starting or ending with '-')
// separated by single dots, with one dot allowed at the end; when there are
// several labels the last starts with a letter, unless the whole is an IPv4
// address. A label error is reported where it is found, before a stray
// character after the name is.
func (p *uriParser) scanHost(q, b int) int {
	const bad = "Illegal character in hostname"
	labelStart, lastDone, e := q, -1, q
	for e < b {
		c := p.at(e)
		if c >= 128 || !uriHostNameChar.has(c) {
			break
		}
		switch c {
		case '.':
			if e == labelStart {
				return p.failAt(bad, e)
			}
			if p.at(e-1) == '-' {
				return p.failAt(bad, e-1)
			}
			lastDone, labelStart = labelStart, e+1
		case '-':
			if e == labelStart {
				return p.failAt(bad, e)
			}
		}
		e++
	}
	if e == q {
		if e == b || p.at(e) == ':' {
			return p.failAt("Expected hostname", q)
		}
		return p.failAt(bad, e)
	}
	if e > labelStart && p.at(e-1) == '-' {
		return p.failAt(bad, e-1)
	}
	if e < b && p.at(e) != ':' {
		return p.failAt(bad, e)
	}
	top := labelStart
	if labelStart == e {
		top = lastDone
	}
	if top > q && !uriAlpha.has(p.at(top)) {
		if ok, _ := p.ipv4Check(q, e); !ok {
			return p.failAt(bad, top)
		}
	}
	return e
}

// failAt is fail, answering -1 for the callers that return an index.
func (p *uriParser) failAt(reason string, index int) int {
	p.fail(reason, index)
	return -1
}

// ipv4 checks dotted-quad decimal text in [a, b): four numbers of any
// number of digits whose values do not exceed 255. A failure is reported
// where a number could not be read, or where the text goes on past the
// fourth number; a number that is too large is reported where it starts.
func (p *uriParser) ipv4(a, b int) bool {
	ok, at := p.ipv4Check(a, b)
	if !ok {
		return p.fail("Malformed IPv4 address", at)
	}
	return true
}

// ipv4Check is ipv4 without setting a fault: whether, and where it fails.
func (p *uriParser) ipv4Check(a, b int) (bool, int) {
	k := a
	for count := 1; ; count++ {
		st, val := k, 0
		for k < b && p.at(k) >= '0' && p.at(k) <= '9' {
			if val <= 255 {
				val = val*10 + int(p.at(k)-'0')
			}
			k++
		}
		if k == st {
			return false, k
		}
		if val > 255 {
			return false, st
		}
		if count == 4 {
			return k == b, k
		}
		if k >= b || p.at(k) != '.' {
			return false, k
		}
		k++
	}
}

// ipv4Text reports whether [a, b) is dotted-quad decimal and nothing else
// (the quad's own check is ipv4).
func (p *uriParser) ipv4Shape(a, b int) bool {
	for i := a; i < b; i++ {
		if c := p.at(i); c != '.' && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// ipv6 checks the text of an IPv6 reference between its brackets, [a, b),
// an optional "%scope" after the address.
//
// The address is groups of one to four hex digits separated by ':', with
// at most one "::" standing for the groups left out (so it is complete
// when it has eight groups and no "::", or fewer than eight with one),
// and may end in an IPv4 address in place of the last two groups. What
// the error says depends on where the text goes wrong: a first group
// that is not hex digits or is followed by something else is a
// malformed address; after a ':' a missing group is "expected digits"
// (or, once a "::" has been seen, "hex digits or an IPv4 address"); a
// second "::" or text after "::" that is not a group is "expected hex
// digits or IPv4 address"; a group that holds a '.' must be the last and
// all decimal, or it is an expected-IPv4 error.
func (p *uriParser) ipv6(a, b int) bool {
	if a == b {
		return p.fail("Expected closing bracket for IPv6 address", a)
	}
	n := b
	scope := p.indexOf('%', a, b)
	if scope >= 0 {
		n = scope
	}
	if n == a {
		return p.fail("Malformed IPv6 address", a)
	}
	const (
		first = iota // at the first group
		colon        // after a single ':'
		after        // after "::"
	)
	i, groups, compressed, ctx := a, 0, false, first
	if n-a >= 2 && p.at(a) == ':' && p.at(a+1) == ':' {
		compressed, i, ctx = true, a+2, after
	} else if n > a && p.at(a) == ':' {
		return p.fail("Malformed IPv6 address", a)
	}
	for i < n {
		c := p.at(i)
		// A group holding a '.' is an IPv4 address, and must reach the end.
		dotted := false
		for r := i; r < n && uriIsHex(p.at(r)) || r < n && p.at(r) == '.'; r++ {
			if p.at(r) == '.' {
				dotted = true
				break
			}
		}
		switch ctx {
		case first:
			if !uriIsHex(c) || dotted {
				return p.fail("Malformed IPv6 address", a)
			}
		case colon:
			if !uriIsHex(c) {
				return p.fail("Expected digits for an IPv6 address", i)
			}
		case after:
			if !uriIsHex(c) && c != '.' {
				return p.fail("Expected hex digits or IPv4 address", i)
			}
		}
		if dotted && ctx != first {
			if !p.ipv4Shape(i, n) {
				if ctx == colon && !compressed {
					return p.fail("Expected IPv4 address", i)
				}
				return p.fail("Expected hex digits or IPv4 address", i)
			}
			if !p.ipv4(i, n) {
				return false
			}
			groups += 2
			i = n
			break
		}
		j := i
		for j < n && uriIsHex(p.at(j)) {
			j++
		}
		if j-i > 4 {
			return p.fail("IPv6 hexadecimal digit sequence too long", i)
		}
		groups++
		i = j
		if i == n {
			break
		}
		if p.at(i) != ':' {
			return p.fail("Malformed IPv6 address", a)
		}
		i++
		if i < n && p.at(i) == ':' {
			if compressed {
				return p.fail("Expected hex digits or IPv4 address", i)
			}
			compressed = true
			i++
			ctx = after
		} else {
			if i == n {
				return p.fail("Expected digits for an IPv6 address", i)
			}
			ctx = colon
		}
	}
	switch {
	case groups > 8:
		return p.fail("IPv6 address too long", a)
	case compressed && groups > 7:
		return p.fail("Malformed IPv6 address", a)
	case !compressed && groups < 8:
		return p.fail("IPv6 address too short", a)
	}
	if scope >= 0 {
		if scope+1 == b {
			return p.fail("scope id expected", -1)
		}
		for i := scope + 1; i < b; i++ {
			if c := p.at(i); c >= 128 || !uriScopeChar.has(c) {
				return p.fail("Illegal character in scope id", i)
			}
		}
	}
	return true
}
