// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// java.net.URI and URISyntaxException, written from the public Javadoc
// of both classes, RFC 2396 as amended by RFC 2732 (the grammar the
// Javadoc cites), and the behaviour of JDK 21 observed by running it
// (D89).
//
// Sources used: the public Javadoc of java.net.URI and
// java.net.URISyntaxException; RFC 2396 and RFC 2732; Unicode Normalizer
// behaviour as already in nfc.go; and JDK 21 run as a program, through
// the uri differential generator and the probe harness in
// scripts/uriprobe. Sources not opened: any OpenJDK source (src.zip or a
// file, local or online), any GPL fork, the earlier file of this name
// (a port of the JDK's, D81) beyond its exported signatures and callers,
// and Apache Harmony.
//
// The parser (uri_parse.go) reads the grammar; the text rules (uri_text.go)
// give the character categories, the escape-insensitive comparison and
// hash, and the UTF-8 escaping; this file holds the URI value, its
// components, equality, ordering, resolve and normalize. Hash codes,
// ordering and the exact reason and index of each syntax error are not
// fixed by the Javadoc: they were fitted to the JVM's traces (the uri
// differential generator) and to probes under scripts/uriprobe.
//
// A URI keeps its components in raw (still escaped) form; a component
// that is undefined is NullString, and an opaque URI is one whose path is
// undefined. A URI that was parsed remembers its text; one that resolve
// or normalize built writes its text from its components.

// URI is java.net.URI.
type URI struct {
	Object
	scheme, fragment, authority, userInfo, host string
	port                                        int32
	path, query, ssp                            string
	str                                         string // toString(), NullString until known
	hash                                        int32
	hashed                                      bool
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

// InitIR is `new URISyntaxException(input, reason)`: no index.
func (e *URISyntaxException) InitIR(input, reason string) { e.InitIRI(input, reason, -1) }

// InitIRI is `new URISyntaxException(input, reason, index)`. The message
// is the reason, " at index N" when there is an index, then ": " and the
// input.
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

func (u *URI) Class_() *Class { return uriClass }

func newURIObject() *URI {
	u := &URI{scheme: NullString, fragment: NullString, authority: NullString, userInfo: NullString, host: NullString,
		port: -1, path: NullString, query: NullString, ssp: NullString, str: NullString}
	u.SetSelf(u)
	return u
}

// NewURI is `new URI(String)`.
func NewURI(s string) *URI {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"this.input\" is null"))
	}
	parts, fault := uriParse(s)
	if fault != nil {
		panic(New3((*URISyntaxException).InitIRI, s, fault.reason, int32(fault.index)))
	}
	u := newURIObject()
	u.scheme, u.ssp, u.authority, u.userInfo, u.host, u.port = parts.scheme, parts.ssp, parts.authority, parts.userInfo, parts.host, parts.port
	u.path, u.query, u.fragment = parts.path, parts.query, parts.fragment
	u.str = s
	return u
}

// URICreate is URI.create: a syntax error becomes an
// IllegalArgumentException carrying it as its cause.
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

// ---- components -----------------------------------------------------------

func (u *URI) GetScheme() string { return u.scheme }
func (u *URI) IsAbsolute() bool  { return u.scheme != NullString }
func (u *URI) IsOpaque() bool    { return u.path == NullString }

func (u *URI) GetRawAuthority() string { return u.authority }
func (u *URI) GetRawUserInfo() string  { return u.userInfo }
func (u *URI) GetHost() string         { return u.host }
func (u *URI) GetPort() int32          { return u.port }
func (u *URI) GetRawPath() string      { return u.path }
func (u *URI) GetRawQuery() string     { return u.query }
func (u *URI) GetRawFragment() string  { return u.fragment }

func (u *URI) GetAuthority() string { return uriDecode(u.authority, true) }
func (u *URI) GetUserInfo() string  { return uriDecode(u.userInfo, true) }
func (u *URI) GetPath() string      { return uriDecode(u.path, true) }
func (u *URI) GetQuery() string     { return uriDecode(u.query, false) }
func (u *URI) GetFragment() string  { return uriDecode(u.fragment, false) }

func (u *URI) GetSchemeSpecificPart() string { return uriDecode(u.GetRawSchemeSpecificPart(), true) }

// GetRawSchemeSpecificPart is what lies between "scheme:" and "#fragment".
// A parsed URI has it; a built one writes it from its components.
func (u *URI) GetRawSchemeSpecificPart() string {
	if u.ssp == NullString {
		// Built from the components, each decoded and escaped afresh
		// (so an escape of a legal character reads as the character).
		var b strings.Builder
		if u.host != NullString {
			b.WriteString("//")
			if u.userInfo != NullString {
				b.WriteString(uriQuote(u.GetUserInfo(), uriUserInfoChar))
				b.WriteByte('@')
			}
			b.WriteString(u.host)
			if u.port != -1 {
				b.WriteByte(':')
				b.WriteString(IntToString(u.port))
			}
		} else if u.authority != NullString {
			b.WriteString("//")
			b.WriteString(uriQuote(u.GetAuthority(), uriAuthorityChar))
		}
		if u.path != NullString {
			b.WriteString(uriQuote(u.GetPath(), uriPathChar))
		}
		if u.query != NullString {
			b.WriteByte('?')
			b.WriteString(uriQuote(u.GetQuery(), uriURIChar))
		}
		u.ssp = b.String()
	}
	return u.ssp
}

func (u *URI) writeHierarchicalPart(b *strings.Builder) {
	if u.host != NullString {
		b.WriteString("//")
		if u.userInfo != NullString {
			b.WriteString(u.userInfo)
			b.WriteByte('@')
		}
		b.WriteString(u.host)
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

// ToString is the URI's text: the string it was parsed from, or for a
// built URI the text of its components.
func (u *URI) ToString() string {
	if u.str == NullString {
		var b strings.Builder
		if u.scheme != NullString {
			b.WriteString(u.scheme)
			b.WriteByte(':')
		}
		if u.path == NullString {
			b.WriteString(u.GetRawSchemeSpecificPart())
		} else {
			u.writeHierarchicalPart(&b)
		}
		if u.fragment != NullString {
			b.WriteByte('#')
			b.WriteString(u.fragment)
		}
		u.str = b.String()
	}
	return u.str
}

func (u *URI) ToASCIIString() string { return uriEncodeASCII(u.ToString()) }

// ---- equality, hashing, ordering ------------------------------------------

func (u *URI) Equals(o any) bool {
	that, ok := o.(*URI)
	if !ok || that == nil {
		return false
	}
	if u == that {
		return true
	}
	if u.IsOpaque() != that.IsOpaque() || !uriEqFold(u.scheme, that.scheme) || !uriEq(u.fragment, that.fragment) {
		return false
	}
	if u.IsOpaque() {
		return uriEq(u.GetRawSchemeSpecificPart(), that.GetRawSchemeSpecificPart())
	}
	if !uriEq(u.path, that.path) || !uriEq(u.query, that.query) {
		return false
	}
	switch {
	case u.host != NullString:
		return that.host != NullString && uriEq(u.userInfo, that.userInfo) && uriEqFold(u.host, that.host) && u.port == that.port
	case u.authority != NullString:
		return that.host == NullString && uriEq(u.authority, that.authority)
	}
	return that.authority == NullString
}

// HashCode folds in the scheme (case-insensitively), the fragment, then
// the scheme-specific part: for an opaque URI the part, for a
// hierarchical one the path and query, and the authority as user-info,
// host (case-insensitively) and port when server-based, as written when
// registry-based.
func (u *URI) HashCode() int32 {
	if u.hashed {
		return u.hash
	}
	h := uriHashFold(0, u.scheme)
	h = uriHash(h, u.fragment)
	if u.IsOpaque() {
		h = uriHash(h, u.GetRawSchemeSpecificPart())
	} else {
		h = uriHash(h, u.path)
		h = uriHash(h, u.query)
		if u.host != NullString {
			h = uriHash(h, u.userInfo)
			h = uriHashFold(h, u.host)
			h += 1949 * u.port
		} else {
			h = uriHash(h, u.authority)
		}
	}
	u.hash, u.hashed = h, true
	return h
}

// CompareTo orders URIs by scheme (ignoring case), then a hierarchical
// URI before an opaque one; opaque URIs by scheme-specific part and
// fragment; hierarchical ones by authority (user-info, host ignoring
// case and port when both are server-based), path, query and fragment.
// An undefined component is less than a defined one. The result is the
// difference of the first two characters (or lengths) that differ.
func (u *URI) CompareTo(o any) int32 {
	that, ok := o.(*URI)
	if o == nil || ok && that == nil {
		panic(NewNullPointerException("Cannot read field \"scheme\" because \"that\" is null"))
	}
	if !ok {
		panic(New1((*ClassCastException).InitM, "class "+GetClass(o).GetName()+" cannot be cast to class java.net.URI"))
	}
	if c := uriCompareFoldOpt(u.scheme, that.scheme); c != 0 {
		return c
	}
	if u.IsOpaque() {
		if !that.IsOpaque() {
			return 1
		}
		if c := uriCompareOpt(u.GetRawSchemeSpecificPart(), that.GetRawSchemeSpecificPart()); c != 0 {
			return c
		}
		return uriCompareOpt(u.fragment, that.fragment)
	}
	if that.IsOpaque() {
		return -1
	}
	if u.host != NullString && that.host != NullString {
		if c := uriCompareOpt(u.userInfo, that.userInfo); c != 0 {
			return c
		}
		if c := uriCompareFold(u.host, that.host); c != 0 {
			return c
		}
		if c := u.port - that.port; c != 0 {
			return c
		}
	} else if c := uriCompareOpt(u.authority, that.authority); c != 0 {
		return c
	}
	if c := uriCompareOpt(u.path, that.path); c != 0 {
		return c
	}
	if c := uriCompareOpt(u.query, that.query); c != 0 {
		return c
	}
	return uriCompareOpt(u.fragment, that.fragment)
}

// ---- resolve and normalize ------------------------------------------------

// Resolve is resolve(URI), as the Javadoc describes it.
func (u *URI) Resolve(child *URI) *URI {
	if child == nil {
		panic(NewNullPointerException("Cannot invoke \"java.net.URI.isAbsolute()\" because \"uri\" is null"))
	}
	if child.IsAbsolute() || u.IsOpaque() {
		return child
	}
	r := newURIObject()
	if child.scheme == NullString && child.authority == NullString && child.path == "" && child.fragment != NullString && child.query == NullString {
		// A bare fragment reference: this URI with another fragment.
		if u.fragment == child.fragment {
			return u
		}
		r.scheme, r.authority, r.userInfo, r.host, r.port = u.scheme, u.authority, u.userInfo, u.host, u.port
		r.path, r.query, r.fragment = u.path, u.query, child.fragment
		return r
	}
	r.scheme = u.scheme
	r.query, r.fragment = child.query, child.fragment
	if child.authority != NullString {
		r.authority, r.userInfo, r.host, r.port = child.authority, child.userInfo, child.host, child.port
		r.path = child.path
		return r
	}
	r.authority, r.userInfo, r.host, r.port = u.authority, u.userInfo, u.host, u.port
	if strings.HasPrefix(child.path, "/") {
		r.path = child.path
		return r
	}
	// A relative path replaces the last segment of this URI's path.
	p := child.path
	if i := strings.LastIndexByte(u.path, '/'); i >= 0 {
		p = u.path[:i+1] + child.path
	}
	if u.scheme != NullString && p != "" && p[0] != '/' {
		p = "/" + p
	}
	r.path = uriNormalizePath(p)
	return r
}

// ResolveString is resolve(String): the string is URI.create'd.
func (u *URI) ResolveString(s string) *URI { return u.Resolve(URICreate(s)) }

// Normalize removes "." segments, cancels "name/.." pairs and redundant
// slashes from the path. An opaque URI, or one whose path is normal
// already, is returned as it is.
func (u *URI) Normalize() *URI {
	if u.IsOpaque() || u.path == "" {
		return u
	}
	np := uriNormalizePath(u.path)
	if np == u.path {
		return u
	}
	r := newURIObject()
	r.scheme, r.authority, r.userInfo, r.host, r.port = u.scheme, u.authority, u.userInfo, u.host, u.port
	r.path, r.query, r.fragment = np, u.query, u.fragment
	return r
}

// uriNormalizePath: the segments of the path are taken between slashes,
// empty ones dropped; "." is dropped; ".." cancels the segment before it
// unless that is itself ".." or there is none (an absolute path keeps a
// leading "..", as the Javadoc has it). The result keeps a leading slash
// and, when the path ended in a slash or its last segment was dropped,
// a trailing one if anything remains. A relative result whose first
// segment holds a colon gets a "." segment first so it cannot be read
// as a scheme.
func uriNormalizePath(p string) string {
	absolute := strings.HasPrefix(p, "/")
	var stack []string
	dropped := false
	for rest := p; ; {
		seg := rest
		i := strings.IndexByte(rest, '/')
		if i >= 0 {
			seg, rest = rest[:i], rest[i+1:]
		}
		switch seg {
		case "":
		case ".":
			dropped = true
		case "..":
			if n := len(stack); n > 0 && stack[n-1] != ".." {
				stack = stack[:n-1]
				dropped = true
			} else {
				stack = append(stack, "..")
				dropped = false
			}
		default:
			stack = append(stack, seg)
			dropped = false
		}
		if i < 0 {
			break
		}
	}
	var b strings.Builder
	if absolute {
		b.WriteByte('/')
	} else if len(stack) > 0 && strings.IndexByte(stack[0], ':') >= 0 {
		b.WriteString("./")
	}
	for i, s := range stack {
		if i > 0 {
			b.WriteByte('/')
		}
		b.WriteString(s)
	}
	if len(stack) > 0 && (dropped || strings.HasSuffix(p, "/")) {
		b.WriteByte('/')
	}
	return b.String()
}
