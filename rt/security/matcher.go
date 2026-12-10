// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// RequestMatcher is org.springframework.security.web.util.matcher.RequestMatcher.
type RequestMatcher interface {
	Matches(request HttpServletRequest) bool
}

// RequestMatcherFunc adapts a function (a lambda) to RequestMatcher.
type RequestMatcherFunc func(request HttpServletRequest) bool

func (f RequestMatcherFunc) Matches(request HttpServletRequest) bool { return f(request) }

type anyRequestMatcher struct{}

func (anyRequestMatcher) Matches(HttpServletRequest) bool { return true }

// AnyRequest is AnyRequestMatcher.INSTANCE.
func AnyRequest() RequestMatcher { return anyRequestMatcher{} }

// requestPath is the path within the application as Spring MVC parses
// it: the request URI without the context path.
func requestPath(request HttpServletRequest) string {
	uri := request.GetRequestURI()
	if cp := orEmpty(request.GetContextPath()); cp != "" && strings.HasPrefix(uri, cp) {
		uri = uri[len(cp):]
	}
	return uri
}

// servletLookupPath is the path AntPathRequestMatcher and
// UrlPathHelper match on: servlet path plus path info, decoded by the
// container.
func servletLookupPath(request HttpServletRequest) string {
	return orEmpty(request.GetServletPath()) + orEmpty(request.GetPathInfo())
}

// pathPatternMatcher is what requestMatchers(String...) builds when
// Spring MVC is present and uses PathPattern parsing (Spring Boot 3
// and 4): MvcRequestMatcher over the handler mapping's parser, or
// PathPatternRequestMatcher.
type pathPatternMatcher struct {
	method  string // "" for any
	pattern *pathPattern
}

func (m *pathPatternMatcher) Matches(request HttpServletRequest) bool {
	if m.method != "" && m.method != request.GetMethod() {
		return false
	}
	return m.pattern.matches(parsePath(requestPath(request)))
}

// NewPathPatternMatcher builds the matcher for a pattern and an
// optional HTTP method ("" for any). The pattern gets a leading slash
// if it has none, as Spring MVC gives it.
func NewPathPatternMatcher(method, pattern string) (RequestMatcher, error) {
	if pattern != "" && !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	p, err := parsePathPattern(pattern)
	if err != nil {
		return nil, err
	}
	return &pathPatternMatcher{method: method, pattern: p}, nil
}

// antPathRequestMatcher is AntPathRequestMatcher (antMatchers, and the
// method-only matcher), case-sensitive.
type antPathRequestMatcher struct {
	method    string
	pattern   string
	all       bool   // "/**" or "**"
	isSubpath bool   // "/x/**" with no other wildcard
	subpath   string // its prefix, "/x"
}

// NewAntPathRequestMatcher is new AntPathRequestMatcher(pattern, method).
func NewAntPathRequestMatcher(method, pattern string) (RequestMatcher, error) {
	if err := antPatternError(pattern); err != nil {
		return nil, err
	}
	checkAntBound("AntPathRequestMatcher", pattern)
	m := &antPathRequestMatcher{method: method, pattern: pattern}
	switch {
	case pattern == "/**" || pattern == "**":
		m.all = true
	case strings.HasSuffix(pattern, "/**") && !strings.ContainsAny(pattern[:len(pattern)-3], "?{}*"):
		m.isSubpath, m.subpath = true, pattern[:len(pattern)-3]
	}
	return m, nil
}

func (m *antPathRequestMatcher) Matches(request HttpServletRequest) bool {
	if m.method != "" && m.method != request.GetMethod() {
		return false
	}
	if m.all {
		return true
	}
	path := servletLookupPath(request)
	if m.isSubpath {
		return strings.HasPrefix(path, m.subpath) && (len(path) == len(m.subpath) || path[len(m.subpath)] == '/')
	}
	return antMatch(m.pattern, path)
}

// mvcAntMatcher is MvcRequestMatcher under Spring MVC 5.3 (Spring
// Boot 2): PathPattern parsing with the optional trailing separator,
// which makes "/admin" also match "/admin/".
type trailingSlashMatcher struct {
	inner *pathPatternMatcher
}

func (m *trailingSlashMatcher) Matches(request HttpServletRequest) bool {
	if m.inner.Matches(request) {
		return true
	}
	if m.inner.method != "" && m.inner.method != request.GetMethod() {
		return false
	}
	path := requestPath(request)
	if len(path) > 1 && strings.HasSuffix(path, "/") && !strings.HasSuffix(m.inner.pattern.source, "/") {
		return m.inner.pattern.matches(parsePath(path[:len(path)-1]))
	}
	return false
}

// OrMatcher is OrRequestMatcher.
func OrMatcher(matchers []RequestMatcher) RequestMatcher {
	return RequestMatcherFunc(func(r HttpServletRequest) bool {
		for _, m := range matchers {
			if m.Matches(r) {
				return true
			}
		}
		return false
	})
}

// AndMatcher is AndRequestMatcher.
func AndMatcher(matchers []RequestMatcher) RequestMatcher {
	return RequestMatcherFunc(func(r HttpServletRequest) bool {
		for _, m := range matchers {
			if !m.Matches(r) {
				return false
			}
		}
		return true
	})
}

// NotMatcher is NegatedRequestMatcher.
func NotMatcher(m RequestMatcher) RequestMatcher {
	return RequestMatcherFunc(func(r HttpServletRequest) bool { return !m.Matches(r) })
}

// headerMatcher is RequestHeaderRequestMatcher(name, value).
func headerMatcher(name, value string) RequestMatcher {
	return RequestMatcherFunc(func(r HttpServletRequest) bool {
		v, ok := header(r, name)
		return ok && v == value
	})
}

var xRequestedWith = headerMatcher("X-Requested-With", "XMLHttpRequest")

// mediaType is a parsed media type without parameters.
type mediaType struct{ typ, subtype string }

func parseMediaTypes(accept string) []mediaType {
	var out []mediaType
	for _, part := range strings.Split(accept, ",") {
		part, _, _ = strings.Cut(part, ";")
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "*" {
			part = "*/*"
		}
		t, s, ok := strings.Cut(part, "/")
		if !ok {
			continue
		}
		out = append(out, mediaType{java.StringToLowerCase(t), java.StringToLowerCase(s)})
	}
	return out
}

var mediaAll = mediaType{"*", "*"}

// compatible is MimeType.isCompatibleWith.
func (m mediaType) compatible(o mediaType) bool {
	if m.typ == "*" || o.typ == "*" {
		return true
	}
	if m.typ != o.typ {
		return false
	}
	if m.subtype == o.subtype {
		return true
	}
	if strings.HasPrefix(m.subtype, "*") || strings.HasPrefix(o.subtype, "*") {
		mi, oi := strings.LastIndexByte(m.subtype, '+'), strings.LastIndexByte(o.subtype, '+')
		if mi == -1 && oi == -1 {
			return true
		}
		if mi != -1 && oi != -1 {
			mNoSuffix, oNoSuffix := m.subtype[:mi], o.subtype[:oi]
			if m.subtype[mi+1:] == o.subtype[oi+1:] && (mNoSuffix == "*" || oNoSuffix == "*") {
				return true
			}
		}
	}
	return false
}

// mediaTypeMatcher is MediaTypeRequestMatcher over the Accept header
// (HeaderContentNegotiationStrategy: no header means */*).
type mediaTypeMatcher struct {
	matching  []mediaType
	useEquals bool
	ignoreAll bool
}

func (m *mediaTypeMatcher) Matches(r HttpServletRequest) bool {
	accept, ok := header(r, "Accept")
	types := []mediaType{mediaAll}
	if ok {
		types = parseMediaTypes(accept)
		if len(types) == 0 {
			types = []mediaType{mediaAll}
		}
	}
	for _, t := range types {
		if m.ignoreAll && t == mediaAll {
			continue
		}
		if m.useEquals {
			for _, want := range m.matching {
				if t == want {
					return true
				}
			}
			return false
		}
		for _, want := range m.matching {
			if t.compatible(want) {
				return true
			}
		}
	}
	return false
}

func mt(s string) mediaType {
	t, sub, _ := strings.Cut(s, "/")
	return mediaType{t, sub}
}

// httpMethodName turns an org.springframework.http.HttpMethod, as the
// web pack represents it, into its name; nil is "any method".
func httpMethodName(method any) string {
	switch v := method.(type) {
	case nil:
		return ""
	case string:
		if v == java.NullString {
			return ""
		}
		return v
	case interface{ Name() string }:
		return v.Name()
	case interface{ ToString() string }:
		return v.ToString()
	}
	panic(illegalArgument("security: an HttpMethod was expected, got " + java.GetClass(method).GetName()))
}

// PathPatternRequestMatcherBuilder is PathPatternRequestMatcher.Builder
// (PathPatternRequestMatcher.withDefaults()): matchers over Spring's
// default PathPatternParser.
type PathPatternRequestMatcherBuilder struct {
	java.Object
	basePath string
}

// PathPatternRequestMatcherWithDefaults is PathPatternRequestMatcher.withDefaults().
func PathPatternRequestMatcherWithDefaults() *PathPatternRequestMatcherBuilder {
	b := &PathPatternRequestMatcherBuilder{}
	b.SetSelf(b)
	return b
}

// BasePath is basePath(String).
func (b *PathPatternRequestMatcherBuilder) BasePath(path string) *PathPatternRequestMatcherBuilder {
	refuse("PathPatternRequestMatcher.Builder.basePath")
	return b
}

// Matcher is matcher(String).
func (b *PathPatternRequestMatcherBuilder) Matcher(pattern string) RequestMatcher {
	return b.MatcherMethod(nil, pattern)
}

// MatcherMethod is matcher(HttpMethod, String).
func (b *PathPatternRequestMatcherBuilder) MatcherMethod(method any, pattern string) RequestMatcher {
	if pattern == java.NullString {
		panic(illegalArgument("pattern cannot be null"))
	}
	if !strings.HasPrefix(pattern, "/") {
		panic(illegalArgument("pattern must start with a /"))
	}
	m, err := NewPathPatternMatcher(httpMethodName(method), pattern)
	if err != nil {
		panic(illegalArgument(err.Error()))
	}
	return m
}
