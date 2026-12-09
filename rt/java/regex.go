// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"regexp"
	"strings"
	"sync"
)

// Pattern is java.util.regex.Pattern over Go's regexp (RE2). The
// syntax the two share covers ordinary patterns; a Java construct RE2
// lacks (a back-reference, lookaround, a possessive quantifier, an
// atomic group) is refused when the pattern is compiled, naming the
// construct, never matched differently.
type Pattern struct {
	source string
	flags  int32
	re     *regexp.Regexp
	full   *regexp.Regexp
}

// Pattern flag values, as in java.util.regex.Pattern.
const (
	PatternCaseInsensitive int32 = 0x02
	PatternMultiline       int32 = 0x08
	PatternDotall          int32 = 0x20
)

var patternCache sync.Map

// PatternCompile is Pattern.compile(regex).
func PatternCompile(regex string) *Pattern { return PatternCompileFlags(regex, 0) }

// PatternCompileFlags is Pattern.compile(regex, flags).
func PatternCompileFlags(regex string, flags int32) *Pattern {
	argString(regex)
	key := regex + "\x00" + IntToString(flags)
	if p, ok := patternCache.Load(key); ok {
		return p.(*Pattern)
	}
	if bad := unsupportedRegex(regex); bad != "" {
		panic(NewUnsupportedOperationException("jago: java.util.regex construct not supported: " + bad + " in " + regex))
	}
	prefix := ""
	if flags&PatternCaseInsensitive != 0 {
		prefix += "i"
	}
	if flags&PatternMultiline != 0 {
		prefix += "m"
	}
	if flags&PatternDotall != 0 {
		prefix += "s"
	}
	if flags&^(PatternCaseInsensitive|PatternMultiline|PatternDotall) != 0 {
		panic(NewUnsupportedOperationException("jago: java.util.regex flags not supported: " + IntToString(flags)))
	}
	if prefix != "" {
		prefix = "(?" + prefix + ")"
	}
	re, err := regexp.Compile(prefix + regex)
	if err != nil {
		panic(New1((*IllegalArgumentException).InitM, "PatternSyntaxException: "+err.Error()))
	}
	full := regexp.MustCompile(prefix + `\A(?:` + regex + `)\z`)
	p := &Pattern{source: regex, flags: flags, re: re, full: full}
	patternCache.Store(key, p)
	return p
}

// unsupportedRegex names the first Java-only construct in a pattern.
func unsupportedRegex(re string) string {
	inClass := false
	for i := 0; i < len(re); i++ {
		c := re[i]
		switch {
		case c == '\\' && i+1 < len(re):
			n := re[i+1]
			if !inClass && n >= '1' && n <= '9' {
				return "back-reference"
			}
			if n == 'k' || n == 'G' || n == 'R' || n == 'X' || n == 'h' || n == 'v' || n == 'Z' {
				return `\` + string(n)
			}
			i++
		case inClass:
			if c == ']' {
				inClass = false
			} else if c == '&' && i+1 < len(re) && re[i+1] == '&' {
				return "character class intersection"
			}
		case c == '[':
			inClass = true
		case c == '(' && strings.HasPrefix(re[i:], "(?="), c == '(' && strings.HasPrefix(re[i:], "(?!"),
			c == '(' && strings.HasPrefix(re[i:], "(?<="), c == '(' && strings.HasPrefix(re[i:], "(?<!"):
			return "lookaround"
		case c == '(' && strings.HasPrefix(re[i:], "(?>"):
			return "atomic group"
		case (c == '+') && i > 0 && strings.IndexByte("*+?}", re[i-1]) >= 0 && (i < 2 || re[i-2] != '\\'):
			return "possessive quantifier"
		}
	}
	return ""
}

// PatternQuote is Pattern.quote.
func PatternQuote(s string) string { return regexp.QuoteMeta(argString(s)) }

// PatternMatches is Pattern.matches(regex, input).
func PatternMatches(regex string, input any) bool {
	return PatternCompile(regex).Matcher(input).Matches()
}

func (p *Pattern) PatternString() string { return p.source }
func (p *Pattern) ToString() string      { return p.source }
func (p *Pattern) Flags() int32          { return p.flags }

// Matcher is Pattern.matcher(CharSequence).
func (p *Pattern) Matcher(input any) *Matcher {
	return &Matcher{p: p, input: CharSequenceToString(nonNullArg(input))}
}

// Split is Pattern.split(CharSequence).
func (p *Pattern) Split(input any) []string {
	return StringSplitLimit(CharSequenceToString(nonNullArg(input)), p.source, 0)
}

// split cuts s at each match, as Pattern.split with a limit; trailing
// empty strings are removed by the caller.
func (p *Pattern) split(s string, limit int32) []string {
	var parts []string
	last := 0
	for _, loc := range p.re.FindAllStringIndex(s, -1) {
		if limit > 0 && int32(len(parts)) >= limit-1 {
			break
		}
		if loc[1] == 0 {
			continue // no empty leading substring for a zero-width match at 0
		}
		if loc[0] == loc[1] && loc[0] == len(s) {
			continue
		}
		parts = append(parts, s[last:loc[0]])
		last = loc[1]
	}
	if len(parts) == 0 {
		return []string{s}
	}
	return append(parts, s[last:])
}

// AsPredicate is Pattern.asPredicate.
func (p *Pattern) AsPredicate() Predicate {
	return func(x any) bool { return p.Matcher(x).Find() }
}

// Matcher is java.util.regex.Matcher.
type Matcher struct {
	p     *Pattern
	input string
	loc   []int // submatch byte offsets of the current match, or nil
	pos   int   // where the next find starts
}

func (m *Matcher) Matches() bool {
	m.loc = m.p.full.FindStringSubmatchIndex(m.input)
	return m.loc != nil
}

func (m *Matcher) LookingAt() bool {
	loc := m.p.re.FindStringSubmatchIndex(m.input)
	if loc == nil || loc[0] != 0 {
		m.loc = nil
		return false
	}
	m.loc = loc
	return true
}

func (m *Matcher) Find() bool {
	if m.pos > len(m.input) {
		m.loc = nil
		return false
	}
	loc := m.p.re.FindStringSubmatchIndex(m.input[m.pos:])
	if loc == nil {
		m.loc = nil
		return false
	}
	for i := range loc {
		if loc[i] >= 0 {
			loc[i] += m.pos
		}
	}
	m.loc = loc
	if loc[1] == loc[0] {
		m.pos = loc[1] + 1
	} else {
		m.pos = loc[1]
	}
	return true
}

func (m *Matcher) Reset() *Matcher {
	m.loc, m.pos = nil, 0
	return m
}

func (m *Matcher) need() {
	if m.loc == nil {
		panic(NewIllegalStateException("No match found"))
	}
}

func (m *Matcher) group(i int) string {
	m.need()
	if i < 0 || 2*i+1 >= len(m.loc) {
		panic(NewIndexOutOfBoundsException("No group " + IntToString(int32(i))))
	}
	if m.loc[2*i] < 0 {
		return NullString
	}
	return m.input[m.loc[2*i]:m.loc[2*i+1]]
}

func (m *Matcher) Group() string         { return m.group(0) }
func (m *Matcher) GroupN(i int32) string { return m.group(int(i)) }
func (m *Matcher) GroupCount() int32     { return int32(m.p.re.NumSubexp()) }

func (m *Matcher) GroupName(name string) string {
	i := m.p.re.SubexpIndex(argString(name))
	if i < 0 {
		panic(NewIllegalArgumentException("No group with name <" + name + ">"))
	}
	return m.group(i)
}

func (m *Matcher) utf16Offset(b int) int32 { return StringLength(m.input[:b]) }

func (m *Matcher) Start() int32 { m.need(); return m.utf16Offset(m.loc[0]) }
func (m *Matcher) End() int32   { m.need(); return m.utf16Offset(m.loc[1]) }

func (m *Matcher) StartN(i int32) int32 {
	m.need()
	if m.loc[2*i] < 0 {
		return -1
	}
	return m.utf16Offset(m.loc[2*i])
}

func (m *Matcher) EndN(i int32) int32 {
	m.need()
	if m.loc[2*i+1] < 0 {
		return -1
	}
	return m.utf16Offset(m.loc[2*i+1])
}

// expand applies Java's replacement syntax: $n, ${name}, \x.
func (m *Matcher) expand(b *strings.Builder, repl string) {
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		switch {
		case c == '\\':
			i++
			if i >= len(repl) {
				panic(NewIllegalArgumentException("character to be escaped is missing"))
			}
			b.WriteByte(repl[i])
		case c == '$':
			i++
			if i >= len(repl) {
				panic(NewIllegalArgumentException("Illegal group reference: group index is missing"))
			}
			if repl[i] == '{' {
				end := strings.IndexByte(repl[i:], '}')
				if end < 0 {
					panic(NewIllegalArgumentException("named capturing group is missing trailing '}'"))
				}
				if g := m.GroupName(repl[i+1 : i+end]); g != NullString {
					b.WriteString(g)
				}
				i += end
				continue
			}
			if repl[i] < '0' || repl[i] > '9' {
				panic(NewIllegalArgumentException("Illegal group reference"))
			}
			n := int(repl[i] - '0')
			if n > m.p.re.NumSubexp() {
				panic(NewIndexOutOfBoundsException("No group " + IntToString(int32(n))))
			}
			for i+1 < len(repl) && repl[i+1] >= '0' && repl[i+1] <= '9' {
				next := n*10 + int(repl[i+1]-'0')
				if next > m.p.re.NumSubexp() {
					break
				}
				n = next
				i++
			}
			if g := m.group(n); g != NullString {
				b.WriteString(g)
			}
		default:
			b.WriteByte(c)
		}
	}
}

func (m *Matcher) replace(repl string, all bool) string {
	argString(repl)
	m.Reset()
	var b strings.Builder
	last := 0
	for m.Find() {
		b.WriteString(m.input[last:m.loc[0]])
		m.expand(&b, repl)
		last = m.loc[1]
		if !all {
			break
		}
	}
	b.WriteString(m.input[last:])
	return canonical(b.String())
}

func (m *Matcher) ReplaceAll(repl string) string   { return m.replace(repl, true) }
func (m *Matcher) ReplaceFirst(repl string) string { return m.replace(repl, false) }

// MatcherQuoteReplacement is Matcher.quoteReplacement.
func MatcherQuoteReplacement(s string) string {
	argString(s)
	return strings.NewReplacer(`\`, `\\`, `$`, `\$`).Replace(s)
}
