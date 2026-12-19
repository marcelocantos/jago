// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// A port of org.springframework.web.util.pattern.PathPattern as Spring
// Boot 3 configures it: case-sensitive, no optional trailing separator.

// segment is one element of a request path: a separator, or a decoded
// path segment with its matrix parameters removed.
type segment struct {
	sep   bool
	value string
}

// parsePath is PathContainer.parsePath. ok is false when the path has
// a malformed percent-escape.
func parsePath(raw string) ([]segment, bool) {
	var out []segment
	for i := 0; i < len(raw); {
		if raw[i] == '/' {
			out = append(out, segment{sep: true})
			i++
			continue
		}
		j := strings.IndexByte(raw[i:], '/')
		if j < 0 {
			j = len(raw) - i
		}
		seg := raw[i : i+j]
		i += j
		if k := strings.IndexByte(seg, ';'); k >= 0 {
			seg = seg[:k]
		}
		v, ok := percentDecode(seg)
		if !ok {
			return nil, false
		}
		out = append(out, segment{value: v})
	}
	return out, true
}

// percentDecode decodes %XX escapes and nothing else ('+' stays).
func percentDecode(s string) (string, bool) {
	if strings.IndexByte(s, '%') < 0 {
		return s, true
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", false
		}
		hi, ok1 := unhex(s[i+1])
		lo, ok2 := unhex(s[i+2])
		if !ok1 || !ok2 {
			return "", false
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), true
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

type elemKind uint8

const (
	elSeparator elemKind = iota
	elLiteral
	elSingleChar   // a literal with ? wildcards
	elWildcard     // *
	elWildcardRest // /**
	elCapture      // {name} or {name:regex}
	elCaptureRest  // /{*name}
	elRegex        // a segment mixing literals, *, ? and variables
)

type patternElem struct {
	kind  elemKind
	text  string         // literal text (with ? for elSingleChar)
	name  string         // variable name
	re    *regexp.Regexp // the constraint of a capture, or the whole elRegex segment
	names []string       // variables of an elRegex, in group order
	// for specificity
	length, captures, wildcards, score int
}

// PathPattern is a parsed pattern.
type PathPattern struct {
	text     string
	elems    []patternElem
	catchAll bool
	score    int
	length   int
	captures int
	hasVars  bool
}

func (p *PathPattern) String() string { return p.text }

// javaRegexp compiles a Java regular expression used in a path pattern,
// which Spring compiles with DOTALL. Go's
// syntax covers the constructs path patterns use; one it does not
// (look-around, back-references, possessive quantifiers) is an error.
func javaRegexp(expr string) (*regexp.Regexp, error) {
	if err := checkPaddedCounts(expr); err != nil {
		return nil, err
	}
	re, err := regexp.Compile(`^(?s:` + expr + `)$`)
	if err != nil {
		return nil, fmt.Errorf("regular expression %q uses syntax this pack does not implement: %v", expr, err)
	}
	return re, nil
}

// ParsePattern is PathPatternParser.parse.
func ParsePattern(text string) (*PathPattern, error) {
	p := &PathPattern{text: text}
	src := text
	if src != "" && src[0] != '/' {
		// Spring prepends a slash to a pattern that lacks one.
		src = "/" + src
		p.text = src
	}
	for i := 0; i < len(src); {
		if src[i] == '/' {
			rest := src[i+1:]
			if rest == "**" {
				p.elems = append(p.elems, patternElem{kind: elWildcardRest, length: 1, wildcards: 1})
				i = len(src)
				continue
			}
			if strings.HasPrefix(rest, "{*") && strings.HasSuffix(rest, "}") && !strings.Contains(rest, "/") {
				name := rest[2 : len(rest)-1]
				if err := checkVariableName(name); err != nil {
					return nil, fmt.Errorf("pattern %q: %v", text, err)
				}
				p.elems = append(p.elems, patternElem{kind: elCaptureRest, name: name, length: 1, captures: 1})
				i = len(src)
				continue
			}
			p.elems = append(p.elems, patternElem{kind: elSeparator, length: 1})
			i++
			continue
		}
		// A segment ends at the next '/' outside braces.
		depth := 0
		j := i
		for ; j < len(src); j++ {
			c := src[j]
			if c == '\\' && j+1 < len(src) {
				j++
				continue
			}
			if c == '{' {
				depth++
			} else if c == '}' {
				depth--
			} else if c == '/' && depth == 0 {
				break
			}
		}
		if depth != 0 {
			return nil, fmt.Errorf("pattern %q: unbalanced braces", text)
		}
		el, err := parseSegment(src[i:j])
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %v", text, err)
		}
		p.elems = append(p.elems, el)
		i = j
	}
	seen := map[string]bool{}
	for _, e := range p.elems {
		var names []string
		switch e.kind {
		case elCapture, elCaptureRest:
			names = []string{e.name}
		case elRegex:
			names = e.names
		}
		for _, n := range names {
			if seen[n] {
				return nil, fmt.Errorf("pattern %q: Not allowed to capture '%s' twice in the same pattern", text, n)
			}
			seen[n] = true
		}
	}
	for _, e := range p.elems {
		p.score += e.score
		p.length += e.length
		p.captures += e.captures
	}
	if n := len(p.elems); n > 0 {
		k := p.elems[n-1].kind
		p.catchAll = k == elWildcardRest || k == elCaptureRest
	}
	return p, nil
}

// javaIdentifierStart is Character.isJavaIdentifierStart.
func javaIdentifierStart(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Sc, r) || unicode.Is(unicode.Pc, r)
}

// javaIdentifierPart is Character.isJavaIdentifierPart.
func javaIdentifierPart(r rune) bool {
	return javaIdentifierStart(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) ||
		unicode.Is(unicode.Cf, r) || (r >= 0 && r <= 8) || (r >= 0xE && r <= 0x1B) || (r >= 0x7F && r <= 0x9F)
}

// checkVariableName is what PathPatternParser accepts as the name of a
// captured variable: a Java identifier, with hyphens allowed after the
// first character ("item-id" is a name; "a.b", "2y" and "-a" are not).
// The pattern is refused at startup otherwise.
func checkVariableName(name string) error {
	for i, r := range name {
		switch {
		case i == 0 && !javaIdentifierStart(r):
			return fmt.Errorf("Char '%c' not allowed at start of captured variable name", r)
		case i > 0 && r != '-' && !javaIdentifierPart(r):
			return fmt.Errorf("Char '%c' is not allowed in a captured variable name", r)
		}
	}
	return nil
}

func parseSegment(seg string) (patternElem, error) {
	if seg == "*" {
		return patternElem{kind: elWildcard, length: 1, wildcards: 1, score: 100}, nil
	}
	if strings.Contains(seg, "**") {
		return patternElem{}, fmt.Errorf("'**' is only allowed at the end of a pattern, as a whole segment")
	}
	hasBrace := strings.ContainsAny(seg, "{}")
	stars := strings.Count(seg, "*")
	questions := strings.Count(seg, "?")
	if !hasBrace && stars == 0 {
		if questions == 0 {
			return patternElem{kind: elLiteral, text: seg, length: len(seg)}, nil
		}
		return patternElem{kind: elSingleChar, text: seg, length: len(seg), wildcards: questions}, nil
	}
	// A single variable filling the segment.
	if seg[0] == '{' && seg[len(seg)-1] == '}' && strings.Count(seg, "{") == 1 && stars == 0 && questions == 0 || singleCapture(seg) {
		body := seg[1 : len(seg)-1]
		name, expr, constrained := strings.Cut(body, ":")
		el := patternElem{kind: elCapture, name: name, length: 1, captures: 1, score: 1}
		if err := checkVariableName(name); err != nil && !strings.HasPrefix(name, "*") {
			return patternElem{}, err
		}
		if strings.HasPrefix(name, "*") {
			return patternElem{}, fmt.Errorf("{*%s} is only allowed at the end of a pattern", name[1:])
		}
		if constrained {
			re, err := javaRegexp(expr)
			if err != nil {
				return patternElem{}, err
			}
			if re.NumSubexp() != 0 {
				return patternElem{}, fmt.Errorf("no capture groups allowed in the constraint regex: %s", expr)
			}
			el.re = re
		}
		return el, nil
	}
	// A mix: build one regular expression for the segment.
	var b strings.Builder
	var names []string
	for i := 0; i < len(seg); {
		c := seg[i]
		switch c {
		case '?':
			b.WriteByte('.')
			i++
		case '*':
			b.WriteString(".*")
			i++
		case '{':
			depth := 0
			j := i
			for ; j < len(seg); j++ {
				if seg[j] == '\\' && j+1 < len(seg) {
					j++
					continue
				}
				if seg[j] == '{' {
					depth++
				} else if seg[j] == '}' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			body := seg[i+1 : j]
			name, expr, constrained := strings.Cut(body, ":")
			if err := checkVariableName(name); err != nil {
				return patternElem{}, err
			}
			names = append(names, name)
			if constrained {
				b.WriteString("(" + expr + ")")
			} else {
				b.WriteString("(.*)")
			}
			i = j + 1
		default:
			j := i
			for j < len(seg) && seg[j] != '?' && seg[j] != '*' && seg[j] != '{' {
				j++
			}
			b.WriteString(regexp.QuoteMeta(seg[i:j]))
			i = j
		}
	}
	re, err := javaRegexp(b.String())
	if err != nil {
		return patternElem{}, err
	}
	if re.NumSubexp() != len(names) {
		return patternElem{}, fmt.Errorf("the number of capturing groups in %q does not match its %d variables", seg, len(names))
	}
	varsLength := 0
	for _, n := range names {
		varsLength += len(n)
	}
	return patternElem{kind: elRegex, re: re, names: names, text: seg,
		length: len(seg) - varsLength - len(names), captures: len(names), wildcards: stars,
		score: len(names) + stars*100}, nil
}

// singleCapture reports whether seg is exactly one {name:regex} whose
// regex itself contains braces.
func singleCapture(seg string) bool {
	if len(seg) < 2 || seg[0] != '{' {
		return false
	}
	depth := 0
	for i := 0; i < len(seg); i++ {
		switch seg[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i == len(seg)-1
			}
		}
	}
	return false
}

// literal reports the path a pattern without wildcards or variables
// matches exactly, for the direct-path lookup.
func (p *PathPattern) literal() (string, bool) {
	for _, e := range p.elems {
		if e.kind != elSeparator && e.kind != elLiteral {
			return "", false
		}
	}
	return p.text, true
}

// match is PathPattern.matchAndExtract.
func (p *PathPattern) match(path []segment) (map[string]string, bool) {
	var vars map[string]string
	set := func(name, value string) {
		if vars == nil {
			vars = map[string]string{}
		}
		vars[name] = value
	}
	var walk func(ei, pi int) bool
	walk = func(ei, pi int) bool {
		if ei == len(p.elems) {
			return pi == len(path)
		}
		e := &p.elems[ei]
		last := ei == len(p.elems)-1
		switch e.kind {
		case elSeparator:
			if pi >= len(path) || !path[pi].sep {
				return false
			}
			return walk(ei+1, pi+1)
		case elLiteral, elSingleChar:
			if pi >= len(path) || path[pi].sep {
				return false
			}
			v := path[pi].value
			if len(v) != len(e.text) {
				return false
			}
			for i := 0; i < len(v); i++ {
				if e.text[i] != v[i] && !(e.kind == elSingleChar && e.text[i] == '?') {
					return false
				}
			}
			return walk(ei+1, pi+1)
		case elWildcard:
			has := false
			v := ""
			if pi < len(path) {
				if path[pi].sep {
					return false
				}
				has = true
				v = path[pi].value
				pi++
			}
			if last {
				return pi == len(path)
			}
			if !has || v == "" {
				return false
			}
			return walk(ei+1, pi)
		case elWildcardRest:
			return pi >= len(path) || path[pi].sep
		case elCaptureRest:
			if pi < len(path) && !path[pi].sep {
				return false
			}
			var b strings.Builder
			for _, s := range path[pi:] {
				if s.sep {
					b.WriteByte('/')
				} else {
					b.WriteString(s.value)
				}
			}
			set(e.name, b.String())
			return true
		case elCapture:
			if pi >= len(path) || path[pi].sep {
				return false
			}
			v := path[pi].value
			if v == "" {
				return false
			}
			if e.re != nil && !e.re.MatchString(v) {
				return false
			}
			if !walk(ei+1, pi+1) {
				return false
			}
			set(e.name, v)
			return true
		case elRegex:
			if pi >= len(path) || path[pi].sep {
				return false
			}
			v := path[pi].value
			m := e.re.FindStringSubmatch(v)
			if m == nil {
				return false
			}
			if last {
				if pi+1 < len(path) || (len(e.names) > 0 && v == "") {
					return false
				}
			} else if !walk(ei+1, pi+1) {
				return false
			}
			for i, n := range e.names {
				set(n, m[i+1])
			}
			return true
		}
		return false
	}
	if !walk(0, 0) {
		return nil, false
	}
	return vars, true
}

// compareSpecificity is PathPattern.SPECIFICITY_COMPARATOR: negative
// when a is the more specific.
func compareSpecificity(a, b *PathPattern) int {
	ca, cb := 0, 0
	if a.catchAll {
		ca = 1
	}
	if b.catchAll {
		cb = 1
	}
	if ca != cb {
		return ca - cb
	}
	if a.catchAll {
		if d := b.length - a.length; d != 0 {
			return d
		}
	}
	if a.score != b.score {
		return a.score - b.score
	}
	return b.length - a.length
}
