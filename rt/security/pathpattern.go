// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// Spring's two path-matching dialects, as Spring Security's request
// matchers use them.
//
// pathPattern is org.springframework.web.util.pattern.PathPattern as
// Spring MVC 6 and 7 configure it (case-sensitive, '/' separator): a
// port of InternalPathPatternParser and of the PathElement classes,
// element for element. Text is handled as Java handles it: lengths and
// '?' are in UTF-16 code units (a '?' matches one char, so "qé" has
// two and "q😀" three), and the regex elements are java.util.regex
// patterns (rt/java's engine) built by the same string operations
// Spring uses, with the same flags.
//
// antMatch is org.springframework.util.AntPathMatcher.match with the
// default settings Spring Security uses (no token trimming), its
// segments matched by a port of AntPathStringMatcher.

type pathElementKind int

const (
	elemSeparator        pathElementKind = iota // SeparatorPathElement
	elemLiteral                                 // LiteralPathElement
	elemWildcard                                // WildcardPathElement: *
	elemSingleChar                              // SingleCharWildcardedPathElement: text with ?
	elemRegex                                   // RegexPathElement: a segment mixing text, *, ? and {captures}
	elemCapture                                 // CaptureVariablePathElement: {name} or {name:regex}
	elemWildcardSegments                        // WildcardSegmentsPathElement: /** at the start or the end
	elemCaptureSegments                         // CaptureSegmentsPathElement: /{*name} at the start or the end
)

type pathElement struct {
	kind pathElementKind
	// text is a literal element's text.
	text string
	// chars is a single-char-wildcarded element's text in UTF-16 code units.
	chars []uint16
	// pattern is a regex element's pattern, or a capture's constraint.
	pattern *java.Pattern
	// variables is the number of variables a regex element captures.
	variables  int
	prev, next *pathElement
}

type pathPattern struct {
	source string
	head   *pathElement
}

// pathPart is one element of a parsed request path: a separator, or a
// decoded segment (PathContainer.Separator / PathSegment.valueToMatch).
type pathPart struct {
	separator bool
	value     string
}

// parsePath is PathContainer.parsePath for an HTTP path: segments are
// percent-decoded as StringUtils.uriDecode decodes them (the bytes as
// UTF-8, a malformed sequence becoming U+FFFD as the JDK's decoder
// replaces it), and what follows a ';' in a segment is a parameter,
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
				parts = append(parts, pathPart{value: uriDecode(seg)})
			}
			if i < len(raw) {
				parts = append(parts, pathPart{separator: true})
			}
			start = i + 1
		}
	}
	return parts
}

// uriDecode is StringUtils.uriDecode(source, UTF_8). A malformed escape
// leaves the segment as it is: the servlet container refuses such a
// request before any filter runs, and Spring would throw.
func uriDecode(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '%' {
			out = append(out, c)
			continue
		}
		if i+2 >= len(s) || hexValue(s[i+1]) < 0 || hexValue(s[i+2]) < 0 {
			return s
		}
		out = append(out, byte(hexValue(s[i+1])<<4|hexValue(s[i+2])))
		i += 2
	}
	return decodeUTF8(out)
}

func hexValue(c byte) int {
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

type patternError struct{ pattern, what string }

func (e *patternError) Error() string {
	return "security: path pattern " + e.pattern + ": " + e.what
}

// parsePathPattern is PathPatternParser.parse. A pattern Spring refuses
// (PatternParseException) is an error naming the reason.
func parsePathPattern(pattern string) (p *pathPattern, err error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		switch v := r.(type) {
		case *patternError:
			p, err = nil, v
			return
		}
		if t := java.Caught(r); t != nil {
			p, err = nil, &patternError{pattern: pattern, what: java.GetClass(t).GetName() + ": " + java.Str(java.SAny(t.GetMessage()))}
			return
		}
		panic(r)
	}()
	ps := &pathPatternParser{source: pattern, data: java.StringToCharArray(pattern), elemStart: -1, captureStart: -1}
	ps.parse()
	return &pathPattern{source: pattern, head: ps.head}, nil
}

// pathPatternParser is InternalPathPatternParser.
type pathPatternParser struct {
	source string
	data   []uint16
	pos    int
	head   *pathElement
	cur    *pathElement

	elemStart        int // pathElementStart
	singleCharCount  int // singleCharWildcardCount
	insideCapture    bool
	captureStart     int
	captureCount     int
	wildcard         bool
	captureSegments  bool // isCaptureSegmentsVariable
	hasMultiSegments bool // hasMultipleSegmentsElement
	captured         []string
}

func (ps *pathPatternParser) fail(what string) {
	panic(&patternError{pattern: ps.source, what: what})
}

func (ps *pathPatternParser) reset() {
	ps.elemStart = -1
	ps.singleCharCount = 0
	ps.insideCapture = false
	ps.captureCount = 0
	ps.wildcard = false
	ps.captureSegments = false
	ps.captureStart = -1
}

func (ps *pathPatternParser) parse() {
	n := len(ps.data)
	for ps.pos < n {
		ch := ps.data[ps.pos]
		if ch == '/' {
			if ps.elemStart != -1 {
				ps.push(ps.createElement())
			}
			ps.push(&pathElement{kind: elemSeparator})
		} else {
			if ps.elemStart == -1 {
				ps.elemStart = ps.pos
			}
			switch {
			case ch == '?':
				ps.singleCharCount++
			case ch == '{':
				if ps.insideCapture {
					ps.fail("Not allowed to nest variable captures")
				}
				ps.insideCapture = true
				ps.captureStart = ps.pos
			case ch == '}':
				if !ps.insideCapture {
					ps.fail("Missing preceding open capture character before variable name '{'")
				}
				ps.insideCapture = false
				ps.captureCount++
			case ch == ':':
				if ps.insideCapture && !ps.captureSegments {
					ps.skipCaptureRegex()
					ps.insideCapture = false
					ps.captureCount++
				}
			case ps.isDoubleWildcard():
				ps.checkMultipleSegments(ps.pos, ps.pos+1)
				ps.push(&pathElement{kind: elemWildcardSegments})
				ps.hasMultiSegments = true
				ps.pos++
			case ch == '*':
				if ps.insideCapture && ps.captureStart == ps.pos-1 {
					ps.captureSegments = true
				}
				ps.wildcard = true
			}
			// Variable names are Java identifiers (and '-').
			if ps.insideCapture {
				first := ps.captureStart + 1
				if ps.captureSegments {
					first++
				}
				switch {
				case first == ps.pos && !java.CharacterIsJavaIdentifierStart(int32(ch)):
					ps.fail("Char '" + java.StringValueOfChars([]uint16{ch}) + "' not allowed at start of captured variable name")
				case ps.pos > first && !java.CharacterIsJavaIdentifierPart(int32(ch)) && ch != '-':
					ps.fail("Char '" + java.StringValueOfChars([]uint16{ch}) + "' is not allowed in a captured variable name")
				}
			}
		}
		ps.pos++
	}
	if ps.elemStart != -1 {
		ps.push(ps.createElement())
	}
}

// skipCaptureRegex jumps over the constraint of a capture: from the
// ':' to the '}' that closes it, nested braces and escapes allowed.
func (ps *pathPatternParser) skipCaptureRegex() {
	ps.pos++
	regexStart := ps.pos
	depth := 0
	previousBackslash := false
	for ps.pos < len(ps.data) {
		ch := ps.data[ps.pos]
		if ch == '\\' && !previousBackslash {
			ps.pos++
			previousBackslash = true
			continue
		}
		if ch == '{' && !previousBackslash {
			depth++
		} else if ch == '}' && !previousBackslash {
			if depth == 0 {
				if regexStart == ps.pos {
					ps.fail("Missing regex constraint on capture")
				}
				return
			}
			depth--
		}
		if ch == '/' && !previousBackslash {
			ps.fail("Expected close capture character after variable name '}'")
		}
		ps.pos++
		previousBackslash = false
	}
	ps.fail("Expected close capture character after variable name '}'")
}

func (ps *pathPatternParser) isDoubleWildcard() bool {
	n := len(ps.data)
	if ps.pos+1 >= n {
		return false
	}
	if ps.data[ps.pos] != '*' || ps.data[ps.pos+1] != '*' {
		return false
	}
	if ps.pos-1 >= 0 && ps.data[ps.pos-1] != '/' {
		return false
	}
	if ps.pos+2 < n && ps.data[ps.pos+2] != '/' {
		return false
	}
	return true
}

func (ps *pathPatternParser) checkMultipleSegments(start, end int) {
	if ps.hasMultiSegments {
		ps.fail("Multiple '{*...}' or '**' pattern elements are not allowed")
	}
	if start > 1 && end != len(ps.data)-1 {
		ps.fail("'{*...}' or '**' pattern elements should be placed at the start or end of the pattern")
	}
}

func (ps *pathPatternParser) push(e *pathElement) {
	if e.kind == elemCaptureSegments || e.kind == elemWildcardSegments {
		// It takes the place of the separator before it.
		switch {
		case ps.cur == nil:
			ps.head, ps.cur = e, e
		case ps.cur.kind == elemSeparator:
			before := ps.cur.prev
			if before == nil {
				ps.head = e
				e.prev = nil
			} else {
				before.next = e
				e.prev = before
			}
			ps.cur = e
		default:
			panic(illegalState("Expected SeparatorPathElement before a multi-segment element"))
		}
	} else {
		if ps.head == nil {
			ps.head, ps.cur = e, e
		} else if ps.cur != nil {
			ps.cur.next = e
			e.prev = ps.cur
			ps.cur = e
		}
	}
	ps.reset()
}

func (ps *pathPatternParser) elementText() []uint16 {
	return append([]uint16(nil), ps.data[ps.elemStart:ps.pos]...)
}

func (ps *pathPatternParser) record(name string) {
	for _, c := range ps.captured {
		if c == name {
			ps.fail("Not allowed to capture '" + name + "' twice in the same pattern")
		}
	}
	ps.captured = append(ps.captured, name)
}

func (ps *pathPatternParser) createElement() *pathElement {
	if ps.insideCapture {
		ps.fail("Expected close capture character after variable name '}'")
	}
	text := ps.elementText()
	switch {
	case ps.captureCount > 0:
		if ps.captureCount == 1 && ps.elemStart == ps.captureStart && ps.data[ps.pos-1] == '}' {
			if ps.captureSegments {
				ps.checkMultipleSegments(ps.elemStart, ps.pos-1)
				ps.hasMultiSegments = true
				return &pathElement{kind: elemCaptureSegments}
			}
			if java.StringIndexOf(java.StringValueOfChars(text), ":") >= 0 {
				checkPathPatternBound(ps.source, text)
			}
			e, name := newCaptureElement(text)
			ps.record(name)
			return e
		}
		if ps.captureSegments {
			ps.fail("'{*...}' can only be preceded by a path separator")
		}
		checkPathPatternBound(ps.source, text)
		e, names := newRegexElement(text)
		for _, name := range names {
			ps.record(name)
		}
		return e
	case ps.wildcard:
		if ps.pos-1 == ps.elemStart {
			return &pathElement{kind: elemWildcard}
		}
		checkPathPatternBound(ps.source, text)
		e, _ := newRegexElement(text)
		return e
	case ps.singleCharCount != 0:
		return &pathElement{kind: elemSingleChar, chars: text}
	}
	return &pathElement{kind: elemLiteral, text: java.StringValueOfChars(text)}
}

// newCaptureElement is CaptureVariablePathElement's constructor: the
// constraint is a java.util.regex pattern compiled with DOTALL.
func newCaptureElement(descriptor []uint16) (*pathElement, string) {
	colon := -1
	for i, c := range descriptor {
		if c == ':' {
			colon = i
			break
		}
	}
	e := &pathElement{kind: elemCapture}
	if colon == -1 {
		return e, java.StringValueOfChars(descriptor[1 : len(descriptor)-1])
	}
	e.pattern = java.PatternCompileFlags(java.StringValueOfChars(descriptor[colon+1:len(descriptor)-1]), java.PatternDotall)
	return e, java.StringValueOfChars(descriptor[1:colon])
}

// globPattern is the GLOB_PATTERN of RegexPathElement and of
// AntPathStringMatcher (with '/' as the separator).
var globPattern = java.PatternCompile(`\?|\*|\{((?:\{[^/]+?\}|[^/{}]|\\[{}])+?)\}`)

// buildGlobRegex is RegexPathElement.buildPattern and the constructor
// of AntPathStringMatcher, which build the same regex from a segment:
// literal text quoted, ? as '.', * as ".*", {name} as the default
// variable pattern, {name:regex} as (regex). It returns the regex, the
// names of the variables, and whether a glob was found at all.
func buildGlobRegex(text, defaultVariable string) (string, []string, bool) {
	var b strings.Builder
	var names []string
	m := globPattern.Matcher(text)
	end := int32(0)
	found := false
	quote := func(start, end int32) {
		if start != end {
			b.WriteString(java.PatternQuote(java.StringSubstring(text, start, end)))
		}
	}
	for m.Find() {
		found = true
		quote(end, m.Start())
		match := m.Group()
		switch {
		case match == "?":
			b.WriteByte('.')
		case match == "*":
			b.WriteString(".*")
		case strings.HasPrefix(match, "{") && strings.HasSuffix(match, "}"):
			colon := java.StringIndexOf(match, ":")
			if colon == -1 {
				b.WriteString(defaultVariable)
				names = append(names, m.GroupN(1))
			} else {
				b.WriteByte('(')
				b.WriteString(java.StringSubstring(match, colon+1, java.StringLength(match)-1))
				b.WriteByte(')')
				names = append(names, java.StringSubstring(match, 1, colon))
			}
		}
		end = m.End()
	}
	quote(end, java.StringLength(text))
	return b.String(), names, found
}

// newRegexElement is RegexPathElement's constructor.
func newRegexElement(text []uint16) (*pathElement, []string) {
	regex, names, _ := buildGlobRegex(java.StringValueOfChars(text), "(.*)")
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			panic(&patternError{pattern: java.StringValueOfChars(text), what: "Not allowed to capture '" + n + "' twice in the same pattern"})
		}
		seen[n] = true
	}
	return &pathElement{kind: elemRegex, pattern: java.PatternCompileFlags(regex, java.PatternDotall), variables: len(names)}, names
}

// matches is PathPattern.matches(PathContainer).
func (p *pathPattern) matches(path []pathPart) bool {
	if p.head == nil {
		return len(path) == 0
	}
	if len(path) == 0 && p.head.kind != elemWildcardSegments && p.head.kind != elemCaptureSegments {
		return false
	}
	return p.head.matches(0, path)
}

// elementValue is MatchingContext.pathElementValue: the decoded value
// of a segment, "" for a separator or past the end.
func elementValue(path []pathPart, i int) string {
	if i < len(path) && !path[i].separator {
		return path[i].value
	}
	return ""
}

// matches is PathElement.matches(pathIndex, matchingContext) of each
// element class.
func (e *pathElement) matches(i int, path []pathPart) bool {
	n := len(path)
	last := e.next == nil
	switch e.kind {
	case elemSeparator:
		if i < n && path[i].separator {
			if last {
				return i+1 == n
			}
			return e.next.matches(i+1, path)
		}
		return false

	case elemLiteral:
		if i >= n || path[i].separator {
			return false
		}
		if path[i].value != e.text {
			return false
		}
		if last {
			return i+1 == n
		}
		return e.next.matches(i+1, path)

	case elemSingleChar:
		if i >= n || path[i].separator {
			return false
		}
		value := java.StringToCharArray(path[i].value)
		if len(value) != len(e.chars) {
			return false
		}
		for k, ch := range e.chars {
			if ch != '?' && ch != value[k] {
				return false
			}
		}
		if last {
			return i+1 == n
		}
		return e.next.matches(i+1, path)

	case elemWildcard:
		segment, has := "", false
		if i < n {
			if path[i].separator {
				return false
			}
			segment, has = path[i].value, true
			i++
		}
		if last {
			return i == n
		}
		if !has || segment == "" {
			return false
		}
		return e.next.matches(i, path)

	case elemCapture:
		if i >= n {
			return false
		}
		candidate := elementValue(path, i)
		if candidate == "" {
			return false
		}
		if e.pattern != nil {
			m := e.pattern.Matcher(candidate)
			if m.GroupCount() != 0 {
				panic(illegalArgument("No capture groups allowed in the constraint regex: " + e.pattern.PatternString()))
			}
			if !m.Matches() {
				return false
			}
		}
		if last {
			return i+1 == n
		}
		return e.next.matches(i+1, path)

	case elemRegex:
		text := elementValue(path, i)
		if !e.pattern.Matcher(text).Matches() {
			return false
		}
		if last {
			return i+1 >= n && (e.variables == 0 || text != "")
		}
		return e.next.matches(i+1, path)

	case elemWildcardSegments, elemCaptureSegments:
		if i == 0 && e.next != nil {
			for end := i; end < n; end++ {
				if e.next.matches(end, path) {
					return true
				}
			}
			return false
		}
		if i < n && !path[i].separator {
			return false
		}
		return true
	}
	return false
}

// endsWithSeparator reports whether the pattern's source ends with '/'.
func (p *pathPattern) endsWithSeparator() bool { return strings.HasSuffix(p.source, "/") }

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

// antMatchSegment is AntPathStringMatcher.matchStrings: an exact
// comparison when the segment has no glob, else the java.util.regex
// pattern Spring builds from it (? one char, * any run, {name} any
// run, {name:regex} the regex), compiled with DOTALL.
func antMatchSegment(pattern, s string) bool {
	regex, _, found := buildGlobRegex(pattern, "((?s).*)")
	if !found {
		return pattern == s
	}
	return java.PatternCompileFlags(regex, java.PatternDotall).Matcher(s).Matches()
}

// antPatternError reports an Ant pattern whose embedded regular
// expression java.util.regex refuses; checked when a matcher is built
// (Spring compiles it on the first request and fails every one).
func antPatternError(pattern string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			err = &patternError{pattern: pattern, what: java.Str(java.SAny(t.GetMessage()))}
		}
	}()
	for _, seg := range antTokens(pattern) {
		if regex, _, found := buildGlobRegex(seg, "((?s).*)"); found {
			java.PatternCompileFlags(regex, java.PatternDotall)
		}
	}
	return nil
}
