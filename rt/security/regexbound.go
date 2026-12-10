// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/java"
)

// Spring bounds the work of a path regex: from Spring Framework 6.2.19,
// 7.0.8 and 7.1.0, AntPathMatcher matches each segment's regex over a
// MaxAttemptsCharSequence, and from 7.1.0 so do PathPattern's
// RegexPathElement and CaptureVariablePathElement (with a constraint).
// It counts charAt calls and throws IllegalStateException ("Too many
// character access attempts encountered during pattern matching") at
// the 1,000,000th, which fails the request. The java.util.regex engine
// this pack matches with (rt/java's) is a different backtracking engine:
// it does not make the same charAt calls, so it cannot reproduce where
// Spring stops (DECISIONS.md S16, S28).
//
// Instead a regex segment whose matching could reach the bound on an
// input the container admits is refused by name when the pattern is
// built, on a Framework version that has the bound. A segment that
// cannot reach it (literal text, '?', at most one run-matching element
// that can fail, and few elements) is matched as before: there Spring
// never throws, so it decides as this pack does. Which shapes cannot
// reach it is measured by the differential path generator
// (pathdiff_test.go), which counts Spring's charAt calls on the
// longest inputs.

// maxAttempts is MaxAttemptsCharSequence.MAX_ATTEMPTS.
const maxAttempts = 1_000_000

// frameworkBound says which of Spring's path matchers carry the bound,
// from the Spring Framework version.
type frameworkBound struct {
	version     string
	ant         bool // AntPathMatcher (CORS mappings, AntPathRequestMatcher)
	pathPattern bool // PathPattern's regex elements
}

var framework atomic.Pointer[frameworkBound]

// UseFrameworkVersion selects, from the version of spring-core on the
// original application's class path (for example "7.0.10"), whether
// Spring's path matchers bound their regex work. The generated main
// calls it beside UseVersion. Until it is called both matchers are
// taken to carry the bound, so the shapes that could reach it are
// refused: a version is said to lack the bound only where its jars were
// examined (6.2.18 and 7.0.7 lack it in AntPathMatcher, 6.2.19, 7.0.8
// and 7.1.0 have it; PathPattern has it from 7.1.0, not in 7.0.10).
func UseFrameworkVersion(springFrameworkVersion string) error {
	parts := strings.Split(springFrameworkVersion, ".")
	if len(parts) < 3 {
		return fmt.Errorf("security: %q is not a Spring Framework version", springFrameworkVersion)
	}
	var v [3]int
	for i := range v {
		n, err := strconv.Atoi(strings.SplitN(parts[i], "-", 2)[0])
		if err != nil {
			return fmt.Errorf("security: %q is not a Spring Framework version", springFrameworkVersion)
		}
		v[i] = n
	}
	at := func(major, minor, patch int) bool {
		return v[0] > major || v[0] == major && (v[1] > minor || v[1] == minor && v[2] >= patch)
	}
	b := &frameworkBound{version: springFrameworkVersion, ant: true, pathPattern: true}
	switch {
	case v[0] == 6 && v[1] == 2:
		// Examined: 6.2.10, .14, .16, .17, .18 lack it; 6.2.19 has it in
		// AntPathMatcher only. A later 6.2 patch is not known to keep
		// PathPattern unbounded.
		b.ant = at(6, 2, 19)
		b.pathPattern = at(6, 2, 20)
	case v[0] == 7 && v[1] == 0:
		// 7.0.3 to 7.0.7 lack it; 7.0.8, 7.0.9, 7.0.10 have it in
		// AntPathMatcher; 7.0.3 and 7.0.10 lack it in PathPattern.
		b.ant = at(7, 0, 8)
		b.pathPattern = at(7, 0, 11)
	case v[0] < 6 || v[0] == 6 && v[1] < 2:
		// Before Spring Security 6.5's own requirement: no line of this
		// pack runs on it; nothing is known, so both are taken as bounded.
	}
	framework.Store(b)
	return nil
}

func currentBound() *frameworkBound {
	if b := framework.Load(); b != nil {
		return b
	}
	return &frameworkBound{version: "unknown (UseFrameworkVersion was not called)", ant: true, pathPattern: true}
}

// maxRequestLine is the longest request line the container admits, in
// bytes: Spring Boot's server.max-http-request-header-size, 8 KB by
// default. A path segment cannot be longer.
var maxRequestLine atomic.Int64

func init() { maxRequestLine.Store(8 * 1024) }

// setMaxRequestLine takes server.max-http-request-header-size (a Spring
// DataSize: "8KB", "16384", "1MB").
func setMaxRequestLine(value string) error {
	v := strings.TrimSpace(value)
	unit := int64(1)
	upper := strings.ToUpper(v)
	for _, u := range []struct {
		suffix string
		n      int64
	}{{"KB", 1 << 10}, {"MB", 1 << 20}, {"GB", 1 << 30}, {"TB", 1 << 40}, {"B", 1}} {
		if strings.HasSuffix(upper, u.suffix) {
			unit, v = u.n, strings.TrimSpace(v[:len(v)-len(u.suffix)])
			break
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fmt.Errorf("security: server.max-http-request-header-size=%s is not a size this pack reads", value)
	}
	maxRequestLine.Store(n * unit)
	return nil
}

// regexAtom is one element of a segment's regex, as far as the cost of
// backtracking over it goes.
type regexAtom struct {
	unbounded bool // matches a run (X* or X+, a glob '*', a {name})
	any       bool // matches every char (DOTALL '.', a glob), so a run of it never fails
}

// errNotLinear is a segment regex outside the shapes whose matching is
// known to stay under the bound.
type errNotLinear struct{ why string }

func (e *errNotLinear) Error() string { return e.why }

// constraintAtoms reads a {name:regex} constraint, accepting only
// sequences of single-character atoms (a literal, an escaped
// punctuation character, \d \w \s and their negations, '.', a class
// [...] without nesting, intersection or properties), each with no
// quantifier, '*', '+' or an exact {n} (n at most 16). Anything else
// (groups, alternation, anchors, '?', ranges of repetition, lazy or
// possessive forms, flags, back references) is not analysed.
func constraintAtoms(re string) ([]regexAtom, error) {
	var atoms []regexAtom
	rs := []rune(re)
	for i := 0; i < len(rs); {
		any := false
		switch c := rs[i]; {
		case c == '\\':
			if i+1 >= len(rs) {
				return nil, &errNotLinear{"a trailing '\\'"}
			}
			e := rs[i+1]
			switch {
			case strings.ContainsRune("dDwWsS", e):
			case e < 128 && !isASCIIAlnum(e):
			default:
				return nil, &errNotLinear{"the escape \\" + string(e)}
			}
			i += 2
		case c == '.':
			any = true
			i++
		case c == '[':
			j := i + 1
			if j < len(rs) && rs[j] == '^' {
				j++
			}
			if j < len(rs) && rs[j] == ']' {
				return nil, &errNotLinear{"a class that starts with ']'"}
			}
			closed := false
			for j < len(rs) {
				switch rs[j] {
				case '\\':
					if j+1 >= len(rs) {
						return nil, &errNotLinear{"a trailing '\\'"}
					}
					e := rs[j+1]
					if !strings.ContainsRune("dDwWsS", e) && !(e < 128 && !isASCIIAlnum(e)) {
						return nil, &errNotLinear{"the escape \\" + string(e) + " in a class"}
					}
					j += 2
					continue
				case '[':
					return nil, &errNotLinear{"a nested class"}
				case '&':
					if j+1 < len(rs) && rs[j+1] == '&' {
						return nil, &errNotLinear{"a class intersection"}
					}
				case ']':
					closed = true
				}
				if closed {
					break
				}
				j++
			}
			if !closed {
				return nil, &errNotLinear{"an unclosed class"}
			}
			i = j + 1
		case strings.ContainsRune("()|^$*+?{}", c):
			return nil, &errNotLinear{"'" + string(c) + "'"}
		default:
			i++
		}
		// The quantifier, if any.
		a := regexAtom{any: any}
		n := 1
		if i < len(rs) {
			switch rs[i] {
			case '*', '+':
				a.unbounded = true
				i++
			case '?':
				return nil, &errNotLinear{"the quantifier '?'"}
			case '{':
				j := i + 1
				for j < len(rs) && rs[j] != '}' {
					j++
				}
				if j >= len(rs) {
					return nil, &errNotLinear{"an unclosed '{'"}
				}
				body := string(rs[i+1 : j])
				k, err := strconv.Atoi(body)
				if err != nil || k < 0 || k > 16 {
					return nil, &errNotLinear{"the quantifier {" + body + "}"}
				}
				n = k
				i = j + 1
			}
			if i < len(rs) && (rs[i] == '?' || rs[i] == '+') {
				return nil, &errNotLinear{"a lazy or possessive quantifier"}
			}
		}
		if !a.unbounded {
			a.any = false
		}
		for k := 0; k < n; k++ {
			atoms = append(atoms, a)
		}
	}
	return atoms, nil
}

func isASCIIAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// segmentAtoms reads a pattern segment as AntPathStringMatcher and
// RegexPathElement build its regex: literal text, '?' (one char), '*'
// and {name} (a run of anything), {name:regex} (the constraint).
func segmentAtoms(segment string) ([]regexAtom, error) {
	var atoms []regexAtom
	literal := func(s string) {
		for range utf16.Encode([]rune(s)) {
			atoms = append(atoms, regexAtom{})
		}
	}
	m := globPattern.Matcher(segment)
	end := int32(0)
	for m.Find() {
		literal(java.StringSubstring(segment, end, m.Start()))
		match := m.Group()
		switch {
		case match == "?":
			atoms = append(atoms, regexAtom{})
		case match == "*":
			atoms = append(atoms, regexAtom{unbounded: true, any: true})
		default:
			colon := java.StringIndexOf(match, ":")
			if colon == -1 {
				atoms = append(atoms, regexAtom{unbounded: true, any: true})
				break
			}
			c, err := constraintAtoms(java.StringSubstring(match, colon+1, java.StringLength(match)-1))
			if err != nil {
				return nil, err
			}
			atoms = append(atoms, c...)
		}
		end = m.End()
	}
	literal(java.StringSubstring(segment, end, java.StringLength(segment)))
	return atoms, nil
}

// boundRisk says why a segment's regex could reach Spring's bound on a
// segment as long as the container admits, or "" when it cannot.
//
// With at most one run that can fail, java.util.regex's matches()
// backtracks that run once: it reads each char of the segment while the
// run consumes it and again (Character.codePointBefore) while it gives
// it back, and at each position tries the elements after it; a trailing
// run of anything never fails, so it is read once. Each read of a
// surrogate pair is two charAt calls. That bounds the calls by
// 2·n·(k+3) for n chars and k elements; two runs that can fail
// multiply (n² and worse) and are refused.
func boundRisk(segment string) string {
	atoms, err := segmentAtoms(segment)
	if err != nil {
		return "its regex is outside the shapes analysed (" + err.Error() + ")"
	}
	failing := 0
	for i, a := range atoms {
		if a.unbounded && !(a.any && i == len(atoms)-1) {
			failing++
		}
	}
	if failing >= 2 {
		return fmt.Sprintf("it has %d runs that can fail (its matching is not linear in the segment's length)", failing)
	}
	n := maxRequestLine.Load()
	if cost := 2 * n * int64(len(atoms)+3); cost >= maxAttempts {
		return fmt.Sprintf("its %d elements over a segment of up to %d chars could take %d character accesses", len(atoms), n, cost)
	}
	return ""
}

// checkAntBound refuses, by name, an Ant pattern a segment of which
// could reach AntPathMatcher's bound (when the Framework version has
// it). what names the member that took the pattern.
func checkAntBound(what, pattern string) {
	b := currentBound()
	if !b.ant {
		return
	}
	for _, seg := range antTokens(pattern) {
		if seg == "**" {
			continue
		}
		if _, _, found := buildGlobRegex(seg, "((?s).*)"); !found {
			continue
		}
		if why := boundRisk(seg); why != "" {
			refuse(fmt.Sprintf("%s(%q): Spring Framework %s bounds AntPathMatcher's regex work at %d character accesses and its segment %q could reach the bound: %s; "+
				"this pack's regex engine cannot reproduce where Spring stops (S28)", what, pattern, b.version, maxAttempts, seg, why))
		}
	}
}

// checkPathPatternBound refuses, by name, a PathPattern regex element
// (a segment mixing text and wildcards or variables, or a variable with
// a constraint) that could reach the bound (when the Framework version
// has it).
func checkPathPatternBound(pattern string, element []uint16) {
	b := currentBound()
	if !b.pathPattern {
		return
	}
	seg := java.StringValueOfChars(element)
	if why := boundRisk(seg); why != "" {
		refuse(fmt.Sprintf("the path pattern %q: Spring Framework %s bounds PathPattern's regex work at %d character accesses and its element %q could reach the bound: %s; "+
			"this pack's regex engine cannot reproduce where Spring stops (S28)", pattern, b.version, maxAttempts, seg, why))
	}
}
