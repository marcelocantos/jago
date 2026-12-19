// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The expression of @Pattern (and of @Email) is compiled by Hibernate
// Validator with the annotation's flags alone, which this pack refuses,
// and matched against the whole value. exactRegexp rewrites one into Go
// only when every construct in it means the same in both, checked over
// every code point against JDK 21:
//
//   - literal characters, and escaped ASCII punctuation
//   - "." , which in Java takes no line terminator (\n \r U+0085 U+2028
//     U+2029)
//   - \d \D \w \W (ASCII in both), \s \S (Java's \s takes U+000B, Go's
//     does not), \t \n \r \f
//   - classes of characters, ranges and those escapes
//   - (...), (?:...), "|", "*", "+", "?", {n}, {n,}, {n,m}, lazy or not
//   - "^" first and "$" last
//
// Nothing is copied through in the spelling it was parsed from where Go
// could read that spelling otherwise: a count is written from its value,
// since Go reads {01} as five literal characters.
//
// Everything else is outside the subset: Unicode classes (the two
// runtimes carry different Unicode versions), \b, flags, look-around,
// back-references, possessive quantifiers, class intersection and union,
// and the forms Go reads where Java throws.
const (
	javaSpace    = `\t-\r\x20`
	javaNonSpace = `\x00-\x08\x0E-\x1F\x21-\x{10FFFF}`
	javaDot      = `[^\n\r\x{85}\x{2028}\x{2029}]`
)

// constraintRegexp compiles a constraint's expression. exact reports
// that it is within the subset above; one outside it is compiled as Go
// reads it, with Java's default flags, unless it holds a padded count.
func constraintRegexp(expr string) (re *regexp.Regexp, exact bool, err error) {
	if out, ok := exactRegexp(expr); ok {
		if re, err := regexp.Compile(out); err == nil {
			return re, true, nil
		}
	}
	if err := checkPaddedCounts(expr); err != nil {
		return nil, false, err
	}
	re, err = regexp.Compile(`^(?:` + expr + `)$`)
	if err != nil {
		return nil, false, fmt.Errorf("regular expression %q uses syntax this pack does not implement: %v", expr, err)
	}
	return re, false, nil
}

// exactRegexp is the Go expression matching what expr matches in Java,
// anchored; ok is false outside the subset.
func exactRegexp(expr string) (out string, ok bool) {
	if !utf8.ValidString(expr) || strings.ContainsRune(expr, utf8.RuneError) {
		return "", false
	}
	s := []rune(strings.TrimPrefix(expr, "^"))
	// A final "$" is the anchor unless a backslash escapes it.
	if n := len(s); n > 0 && s[n-1] == '$' {
		slashes := 0
		for slashes < n-1 && s[n-2-slashes] == '\\' {
			slashes++
		}
		if slashes%2 == 0 {
			s = s[:n-1]
		}
	}
	var b strings.Builder
	b.WriteString(`^(?:`)
	depth, atom := 0, false // atom: a quantifier may follow
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '.':
			b.WriteString(javaDot)
			atom = true
		case '\\':
			if i++; i == len(s) {
				return "", false
			}
			switch e := s[i]; {
			case strings.ContainsRune("dDwWtnrf", e):
				b.WriteString(`\` + string(e))
			case e == 's':
				b.WriteString(`[` + javaSpace + `]`)
			case e == 'S':
				b.WriteString(`[` + javaNonSpace + `]`)
			case asciiPunct(e):
				b.WriteString(regexp.QuoteMeta(string(e)))
			default:
				return "", false
			}
			atom = true
		case '[':
			end, ok := exactClass(&b, s, i)
			if !ok {
				return "", false
			}
			i, atom = end, true
		case '(':
			depth++
			b.WriteRune(c)
			if i+1 < len(s) && s[i+1] == '?' {
				if i+2 >= len(s) || s[i+2] != ':' {
					return "", false
				}
				b.WriteString("?:")
				i += 2
			}
			atom = false
		case ')':
			if depth--; depth < 0 {
				return "", false
			}
			b.WriteRune(c)
			atom = true
		case '|':
			b.WriteRune(c)
			atom = false
		case '*', '+', '?', '{':
			if !atom {
				return "", false
			}
			if c == '{' {
				end, count, ok := repetition(s, i)
				if !ok {
					return "", false
				}
				b.WriteString(count)
				i = end
			} else {
				b.WriteRune(c)
			}
			if i+1 < len(s) && s[i+1] == '?' {
				b.WriteRune('?')
				i++
			}
			atom = false
		case ']', '}', '^', '$':
			return "", false
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
			atom = true
		}
	}
	if depth != 0 {
		return "", false
	}
	b.WriteString(`)$`)
	return b.String(), true
}

func asciiPunct(r rune) bool {
	return r > ' ' && r < 0x7F && !('0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z')
}

// repetition reads {n}, {n,} or {n,m} at s[i], returning the index of
// its brace and the count as Go reads it. Go takes at most 1000.
func repetition(s []rune, i int) (end int, count string, ok bool) {
	for end = i + 1; end < len(s) && s[end] != '}'; end++ {
	}
	if end == len(s) {
		return 0, "", false
	}
	lo, hi, comma := strings.Cut(string(s[i+1:end]), ",")
	number := func(t string) (int, bool) {
		n, err := strconv.Atoi(t)
		return n, err == nil && n <= 1000 && strings.Trim(t, "0123456789") == ""
	}
	n, ok := number(lo)
	count = "{" + strconv.Itoa(n)
	if ok && comma {
		count += ","
		if hi != "" {
			m, good := number(hi)
			ok = good && n <= m
			count += strconv.Itoa(m)
		}
	}
	return end, count + "}", ok
}

// paddedCount is a count whose bound has a leading zero.
var paddedCount = regexp.MustCompile(`^\{(?:\d+,)?0\d`)

// checkPaddedCounts refuses an expression that Go is to read as written
// and that holds a count Java reads as a number and Go as literal text.
// Braces inside an escape (\x{…}, \p{…}, \Q…\E) or a character class
// are not counts.
func checkPaddedCounts(expr string) error {
	inClass := false
	for i := 0; i < len(expr); i++ {
		switch expr[i] {
		case '\\':
			if i+1 >= len(expr) {
				return nil
			}
			switch expr[i+1] {
			case 'Q':
				i += 2
				for i < len(expr) {
					if expr[i] == '\\' && i+1 < len(expr) && expr[i+1] == 'E' {
						i++
						break
					}
					i++
				}
			case 'x', 'p', 'P':
				i += 2
				if i < len(expr) && expr[i] == '{' {
					for i < len(expr) && expr[i] != '}' {
						i++
					}
				} else {
					i--
				}
			default:
				i++
			}
		case '[':
			if !inClass {
				inClass = true
				if i+1 < len(expr) && expr[i+1] == '^' {
					i++
				}
				if i+1 < len(expr) && expr[i+1] == ']' {
					i++
				}
			}
		case ']':
			inClass = false
		case '{':
			if !inClass && paddedCount.MatchString(expr[i:]) {
				return fmt.Errorf("regular expression %q uses syntax this pack does not implement: a repetition count with a leading zero", expr)
			}
		}
	}
	return nil
}

// exactClass writes the class opening at s[i] and returns the index of
// its closing bracket. Every character is written as \x{...}, so that
// none is read as Go syntax of its own.
func exactClass(b *strings.Builder, s []rune, i int) (end int, ok bool) {
	b.WriteByte('[')
	i++
	if i < len(s) && s[i] == '^' {
		b.WriteByte('^')
		i++
	}
	first := i
	// char reads one character at s[i]; set reports a class escape, which
	// is written here and cannot bound a range.
	char := func() (r rune, set, ok bool) {
		switch r = s[i]; r {
		case '[', ']':
			return 0, false, false
		case '&':
			return r, false, !(i+1 < len(s) && s[i+1] == '&')
		case '\\':
			if i++; i == len(s) {
				return 0, false, false
			}
			switch e := s[i]; {
			case strings.ContainsRune("dDwW", e):
				b.WriteString(`\` + string(e))
				return 0, true, true
			case e == 's':
				b.WriteString(javaSpace)
				return 0, true, true
			case e == 'S':
				b.WriteString(javaNonSpace)
				return 0, true, true
			case e == 't':
				return '\t', false, true
			case e == 'n':
				return '\n', false, true
			case e == 'r':
				return '\r', false, true
			case e == 'f':
				return '\f', false, true
			case asciiPunct(e):
				return e, false, true
			}
			return 0, false, false
		}
		return r, false, true
	}
	for ; i < len(s) && s[i] != ']'; i++ {
		// A bare "-" is itself only first or last, and bounds no range.
		bare := s[i] == '-'
		if bare && i != first && !(i+1 < len(s) && s[i+1] == ']') {
			return 0, false
		}
		lo, set, ok := char()
		if !ok {
			return 0, false
		}
		ranged := i+2 < len(s) && s[i+1] == '-' && s[i+2] != ']'
		if ranged && (bare || s[i+2] == '-') {
			return 0, false
		}
		if set {
			if ranged {
				return 0, false
			}
			continue
		}
		fmt.Fprintf(b, `\x{%X}`, lo)
		if ranged {
			i += 2
			hi, set, ok := char()
			if !ok || set || hi < lo {
				return 0, false
			}
			fmt.Fprintf(b, `-\x{%X}`, hi)
		}
	}
	if i >= len(s) || i == first {
		return 0, false
	}
	b.WriteByte(']')
	return i, true
}
