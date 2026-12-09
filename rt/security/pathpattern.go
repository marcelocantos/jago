// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"net/url"
	"regexp"
	"strings"
)

// Spring's two path-matching dialects, as Spring Security's request
// matchers use them.
//
// pathPattern is org.springframework.web.util.pattern.PathPattern as
// Spring MVC 6 configures it: case-sensitive, no optional trailing
// separator, "/**" only at the end. The request path is split into
// separators and decoded segments and the pattern's elements are
// matched one by one, each element deciding what "no more pattern"
// and "no more path" mean, as PathElement.matches does.
//
// antMatch is org.springframework.util.AntPathMatcher.match with the
// default settings Spring Security uses (no token trimming).

type pathElementKind int

const (
	elemSeparator pathElementKind = iota
	elemLiteral
	elemWildcard     // *
	elemWildcardRest // /** at the end
	elemSingleChar   // literal text with ?
	elemRegex        // a segment mixing text, * and {captures}
	elemCapture      // {name} or {name:regex}
	elemCaptureRest  // /{*name} at the end
)

type pathElement struct {
	kind       pathElementKind
	text       string         // literal, single-char pattern
	re         *regexp.Regexp // regex, or the constraint of a capture
	hasCapture bool           // a regex element that binds variables
}

type pathPattern struct {
	source string
	elems  []pathElement
}

// pathPart is one element of a parsed request path: a separator, or a
// decoded segment.
type pathPart struct {
	separator bool
	value     string
}

// parsePath is PathContainer.parsePath for an HTTP path: segments are
// percent-decoded, and what follows a ';' in a segment is a parameter,
// not part of the value.
func parsePath(raw string) []pathPart {
	var parts []pathPart
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == '/' {
			if i > start {
				seg := raw[start:i]
				if j := strings.IndexByte(seg, ';'); j >= 0 {
					seg = seg[:j]
				}
				if dec, err := url.PathUnescape(seg); err == nil {
					seg = dec
				}
				parts = append(parts, pathPart{value: seg})
			}
			if i < len(raw) {
				parts = append(parts, pathPart{separator: true})
			}
			start = i + 1
		}
	}
	return parts
}

// parsePathPattern is PathPatternParser.parse. A pattern it cannot
// represent is an error naming the construct.
func parsePathPattern(pattern string) (*pathPattern, error) {
	p := &pathPattern{source: pattern}
	rest := pattern
	for len(rest) > 0 {
		if rest[0] == '/' {
			switch {
			case rest == "/**":
				p.elems = append(p.elems, pathElement{kind: elemWildcardRest})
				return p, nil
			case strings.HasPrefix(rest, "/{*") && strings.HasSuffix(rest, "}") && !strings.Contains(rest[1:], "/"):
				p.elems = append(p.elems, pathElement{kind: elemCaptureRest})
				return p, nil
			}
			p.elems = append(p.elems, pathElement{kind: elemSeparator})
			rest = rest[1:]
			continue
		}
		end := segmentEnd(rest)
		seg := rest[:end]
		rest = rest[end:]
		elem, err := parseSegment(pattern, seg)
		if err != nil {
			return nil, err
		}
		p.elems = append(p.elems, elem)
	}
	return p, nil
}

// segmentEnd finds the end of a pattern segment: the next '/' outside
// braces.
func segmentEnd(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case '\\':
			i++
		case '/':
			if depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

func parseSegment(pattern, seg string) (pathElement, error) {
	fail := func(what string) (pathElement, error) {
		return pathElement{}, &patternError{pattern: pattern, what: what}
	}
	if strings.Contains(seg, "**") {
		return fail("No more pattern data allowed after {*...} or ** pattern element")
	}
	if strings.HasPrefix(seg, "{*") {
		return fail("No more pattern data allowed after {*...} or ** pattern element")
	}
	hasBrace := strings.ContainsAny(seg, "{}")
	hasStar := strings.Contains(seg, "*")
	hasQuestion := strings.Contains(seg, "?")
	switch {
	case seg == "*":
		return pathElement{kind: elemWildcard}, nil
	case !hasBrace && !hasStar && !hasQuestion:
		return pathElement{kind: elemLiteral, text: seg}, nil
	case !hasBrace && !hasStar:
		return pathElement{kind: elemSingleChar, text: seg}, nil
	}
	// A single capture is its own element; anything else is a regex.
	if seg[0] == '{' && closingBrace(seg) == len(seg)-1 {
		name, constraint, _ := strings.Cut(seg[1:len(seg)-1], ":")
		if name == "" {
			return fail("Missing variable name in a capture")
		}
		elem := pathElement{kind: elemCapture}
		if constraint != "" {
			re, err := regexp.Compile(`\A(?:` + constraint + `)\z`)
			if err != nil {
				return fail("a capture constraint Go's regular expressions cannot express: " + constraint)
			}
			elem.re = re
		}
		return elem, nil
	}
	var b strings.Builder
	b.WriteString(`\A`)
	elem := pathElement{kind: elemRegex}
	for i := 0; i < len(seg); {
		switch c := seg[i]; c {
		case '*':
			b.WriteString(".*")
			i++
		case '?':
			b.WriteString(".")
			i++
		case '{':
			end := i + closingBrace(seg[i:])
			if end < i {
				return fail("Missing closing brace in a capture")
			}
			_, constraint, has := strings.Cut(seg[i+1:end], ":")
			if has {
				if _, err := regexp.Compile(constraint); err != nil {
					return fail("a capture constraint Go's regular expressions cannot express: " + constraint)
				}
				b.WriteString("(" + constraint + ")")
			} else {
				b.WriteString("(.*)")
			}
			elem.hasCapture = true
			i = end + 1
		case '}':
			return fail("Unexpected closing brace")
		default:
			j := i
			for j < len(seg) && !strings.ContainsRune("*?{}", rune(seg[j])) {
				j++
			}
			b.WriteString(regexp.QuoteMeta(seg[i:j]))
			i = j
		}
	}
	b.WriteString(`\z`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return fail("a segment Go's regular expressions cannot express: " + seg)
	}
	elem.re = re
	return elem, nil
}

// closingBrace returns the index of the brace that closes the one at
// s[0], or -1.
func closingBrace(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

type patternError struct{ pattern, what string }

func (e *patternError) Error() string {
	return "security: path pattern " + e.pattern + ": " + e.what
}

// matches is PathPattern.matches.
func (p *pathPattern) matches(path []pathPart) bool {
	if len(p.elems) == 0 {
		return len(path) == 0
	}
	return p.matchFrom(0, path, 0)
}

func (p *pathPattern) matchFrom(ei int, path []pathPart, pi int) bool {
	e := &p.elems[ei]
	last := ei == len(p.elems)-1
	next := func(pi int) bool { return p.matchFrom(ei+1, path, pi) }
	segment := func() (string, bool) {
		if pi < len(path) && !path[pi].separator {
			return path[pi].value, true
		}
		return "", false
	}
	switch e.kind {
	case elemSeparator:
		if pi < len(path) && path[pi].separator {
			if last {
				return pi+1 == len(path)
			}
			return next(pi + 1)
		}
		return false
	case elemLiteral, elemSingleChar:
		value, ok := segment()
		if !ok || len(value) != len(e.text) {
			return false
		}
		if e.kind == elemLiteral {
			if value != e.text {
				return false
			}
		} else {
			for i := 0; i < len(value); i++ {
				if e.text[i] != '?' && e.text[i] != value[i] {
					return false
				}
			}
		}
		if last {
			return pi+1 == len(path)
		}
		return next(pi + 1)
	case elemWildcard:
		value, has := "", false
		if pi < len(path) {
			if path[pi].separator {
				return false
			}
			value, has = path[pi].value, true
			pi++
		}
		if last {
			return pi == len(path)
		}
		if !has || value == "" {
			return false
		}
		return next(pi)
	case elemWildcardRest, elemCaptureRest:
		return pi >= len(path) || path[pi].separator
	case elemCapture:
		if pi >= len(path) {
			return false
		}
		value, _ := segment()
		if value == "" {
			return false
		}
		if e.re != nil && !e.re.MatchString(value) {
			return false
		}
		if last {
			return pi+1 == len(path)
		}
		return next(pi + 1)
	case elemRegex:
		value, _ := segment()
		if !e.re.MatchString(value) {
			return false
		}
		if last {
			return pi+1 >= len(path) && (!e.hasCapture || value != "")
		}
		return next(pi + 1)
	}
	return false
}

// antMatch is AntPathMatcher.match(pattern, path).
func antMatch(pattern, path string) bool {
	if strings.HasPrefix(path, "/") != strings.HasPrefix(pattern, "/") {
		return false
	}
	patt := antTokens(pattern)
	paths := antTokens(path)
	pattStart, pattEnd := 0, len(patt)-1
	pathStart, pathEnd := 0, len(paths)-1

	for pattStart <= pattEnd && pathStart <= pathEnd {
		if patt[pattStart] == "**" {
			break
		}
		if !antMatchSegment(patt[pattStart], paths[pathStart]) {
			return false
		}
		pattStart++
		pathStart++
	}
	if pathStart > pathEnd {
		// The path is exhausted.
		if pattStart > pattEnd {
			return strings.HasSuffix(pattern, "/") == strings.HasSuffix(path, "/")
		}
		if pattStart == pattEnd && patt[pattStart] == "*" && strings.HasSuffix(path, "/") {
			return true
		}
		for i := pattStart; i <= pattEnd; i++ {
			if patt[i] != "**" {
				return false
			}
		}
		return true
	} else if pattStart > pattEnd {
		return false
	}

	for pattStart <= pattEnd && pathStart <= pathEnd {
		if patt[pattEnd] == "**" {
			break
		}
		if !antMatchSegment(patt[pattEnd], paths[pathEnd]) {
			return false
		}
		if pattEnd == len(patt)-1 && strings.HasSuffix(pattern, "/") != strings.HasSuffix(path, "/") {
			return false
		}
		pattEnd--
		pathEnd--
	}
	if pathStart > pathEnd {
		for i := pattStart; i <= pattEnd; i++ {
			if patt[i] != "**" {
				return false
			}
		}
		return true
	}

	for pattStart != pattEnd && pathStart <= pathEnd {
		patIdxTmp := -1
		for i := pattStart + 1; i <= pattEnd; i++ {
			if patt[i] == "**" {
				patIdxTmp = i
				break
			}
		}
		if patIdxTmp == pattStart+1 {
			// "**/**": skip one.
			pattStart++
			continue
		}
		patLength := patIdxTmp - pattStart - 1
		strLength := pathEnd - pathStart + 1
		foundIdx := -1
	search:
		for i := 0; i <= strLength-patLength; i++ {
			for j := 0; j < patLength; j++ {
				if !antMatchSegment(patt[pattStart+j+1], paths[pathStart+i+j]) {
					continue search
				}
			}
			foundIdx = pathStart + i
			break
		}
		if foundIdx == -1 {
			return false
		}
		pattStart = patIdxTmp
		pathStart = foundIdx + patLength
	}
	for i := pattStart; i <= pattEnd; i++ {
		if patt[i] != "**" {
			return false
		}
	}
	return true
}

func antTokens(s string) []string {
	var out []string
	for _, t := range strings.Split(s, "/") {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// antMatchSegment is AntPathStringMatcher: ? one character, * any
// run, {name} any run, {name:regex} the regex.
func antMatchSegment(pattern, s string) bool {
	if !strings.ContainsAny(pattern, "*?{") {
		return pattern == s
	}
	var b strings.Builder
	b.WriteString(`(?s)\A`)
	for i := 0; i < len(pattern); {
		switch c := pattern[i]; c {
		case '?':
			b.WriteString(".")
			i++
		case '*':
			b.WriteString(".*")
			i++
		case '{':
			end := i + closingBrace(pattern[i:])
			if end < i {
				b.WriteString(regexp.QuoteMeta(pattern[i:]))
				i = len(pattern)
				continue
			}
			if _, constraint, has := strings.Cut(pattern[i+1:end], ":"); has {
				b.WriteString("(" + constraint + ")")
			} else {
				b.WriteString("((?s).*)")
			}
			i = end + 1
		default:
			j := i
			for j < len(pattern) && !strings.ContainsRune("*?{", rune(pattern[j])) {
				j++
			}
			b.WriteString(regexp.QuoteMeta(pattern[i:j]))
			i = j
		}
	}
	b.WriteString(`\z`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return false
	}
	return re.MatchString(s)
}

// antPatternError reports an Ant pattern whose embedded regular
// expression Go cannot compile; checked when a matcher is built.
func antPatternError(pattern string) error {
	for _, seg := range antTokens(pattern) {
		for i := 0; i < len(seg); i++ {
			if seg[i] != '{' {
				continue
			}
			end := i + closingBrace(seg[i:])
			if end < i {
				break
			}
			if _, constraint, has := strings.Cut(seg[i+1:end], ":"); has {
				if _, err := regexp.Compile(constraint); err != nil {
					return &patternError{pattern: pattern, what: "a variable constraint Go's regular expressions cannot express: " + constraint}
				}
			}
			i = end
		}
	}
	return nil
}
