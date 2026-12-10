// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"sync"
	"unicode"
)

// Pattern is java.util.regex.Pattern. See regex_parse.go for the
// syntax; this file is the backtracking matcher and the Matcher API.
type Pattern struct {
	source string
	flags  int32
	root   *reNode
	groups int
	names  map[string]int
}

var (
	patternClass = jdkClass("java.util.regex.Pattern", KindClass)
	matcherClass = jdkClass("java.util.regex.Matcher", KindClass)
	patternCache sync.Map
)

func (p *Pattern) Class_() *Class { return patternClass }

// PatternCompile is Pattern.compile(regex).
func PatternCompile(regex string) *Pattern { return PatternCompileFlags(regex, 0) }

// PatternCompileFlags is Pattern.compile(regex, flags).
func PatternCompileFlags(regex string, flags int32) *Pattern {
	if regex == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"this.pattern\" is null"))
	}
	type key struct {
		re    string
		flags int32
	}
	k := key{regex, flags}
	if p, ok := patternCache.Load(k); ok {
		return p.(*Pattern)
	}
	if flags&PatternCanonEq != 0 {
		panic(NewUnsupportedOperationException("jago: java.util.regex.Pattern.CANON_EQ is not supported"))
	}
	p := &Pattern{source: regex, flags: flags}
	if flags&PatternLiteral != 0 {
		seq := &reNode{kind: reSeq}
		for _, r := range codePoints(regex) {
			seq.subs = append(seq.subs, &reNode{kind: reChar, r: r, flags: flags})
		}
		p.root = seq
		p.names = map[string]int{}
	} else {
		ps := &reParser{src: codePoints(regex), text: regex, flags: flags, names: map[string]int{}}
		p.root = ps.parseAlt()
		if ps.more() {
			if ps.peek() == ')' {
				ps.fail("Unmatched closing ')'", ps.pos-1)
			}
			ps.fail("Unexpected internal error", ps.pos)
		}
		p.groups, p.names = ps.groups, ps.names
	}
	patternCache.Store(k, p)
	return p
}

// codePoints decodes a String to code points, pairing surrogates.
func codePoints(s string) []rune {
	if isASCII(s) {
		out := make([]rune, len(s))
		for i := 0; i < len(s); i++ {
			out[i] = rune(s[i])
		}
		return out
	}
	var out []rune
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		out = append(out, r)
		i += n
	}
	return out
}

func stringOfCodePoints(rs []rune) string {
	var b strings.Builder
	for _, r := range rs {
		writeRune(&b, r)
	}
	return canonical(b.String())
}

// PatternQuote is Pattern.quote.
func PatternQuote(s string) string {
	argString(s)
	if !strings.Contains(s, `\E`) {
		return `\Q` + s + `\E`
	}
	return `\Q` + strings.ReplaceAll(s, `\E`, `\E\\E\Q`) + `\E`
}

// PatternMatches is Pattern.matches(regex, input).
func PatternMatches(regex string, input any) bool {
	return PatternCompile(regex).Matcher(input).Matches()
}

func (p *Pattern) PatternString() string { return p.source }
func (p *Pattern) ToString() string      { return p.source }
func (p *Pattern) Flags() int32          { return p.flags }

// Matcher is Pattern.matcher(CharSequence).
func (p *Pattern) Matcher(input any) *Matcher {
	if input == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"this.text\" is null"))
	}
	m := &Matcher{p: p}
	m.setInput(CharSequenceToString(input))
	return m
}

// Split is Pattern.split(CharSequence).
func (p *Pattern) Split(input any) []string { return p.SplitLimit(input, 0) }

// SplitLimit is Pattern.split(CharSequence, int).
func (p *Pattern) SplitLimit(input any, limit int32) []string {
	s := CharSequenceToString(nonNullArg(input))
	return p.split(s, limit)
}

// split is Pattern.split: a zero-width match at the start yields no
// leading empty string, and with limit 0 trailing empty strings are
// dropped.
func (p *Pattern) split(s string, limit int32) []string {
	m := p.Matcher(s)
	var parts []string
	index := 0
	limited := limit > 0
	for m.Find() {
		if limited && int32(len(parts)) >= limit-1 {
			break
		}
		if index == 0 && m.first == 0 && m.last == 0 {
			continue
		}
		parts = append(parts, stringOfCodePoints(m.in[index:m.first]))
		index = m.last
	}
	if index == 0 && len(parts) == 0 {
		return []string{s}
	}
	if !limited || int32(len(parts)) < limit {
		parts = append(parts, stringOfCodePoints(m.in[index:]))
	}
	if limit == 0 {
		for len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
	}
	if parts == nil {
		parts = []string{}
	}
	return parts
}

// AsPredicate is Pattern.asPredicate: find.
func (p *Pattern) AsPredicate() Predicate {
	return func(x any) bool { return p.Matcher(x).Find() }
}

// AsMatchPredicate is Pattern.asMatchPredicate: matches.
func (p *Pattern) AsMatchPredicate() Predicate {
	return func(x any) bool { return p.Matcher(x).Matches() }
}

// Matcher is java.util.regex.Matcher.
type Matcher struct {
	p     *Pattern
	text  string
	in    []rune  // the input as code points
	off   []int32 // UTF-16 offset of each code point, plus the end
	caps  []int   // 2 per group (start, end), -1 when unset
	first int     // start of the last match, -1 when none
	last  int
	// from and to bound the region; anchorEnd requires the match to
	// end at `to` (matches()).
	from, to  int
	appendPos int
	lastEnd   int // end of the previous match, for \G
	hitEnd    bool
}

func (m *Matcher) Class_() *Class { return matcherClass }

func (m *Matcher) setInput(s string) {
	m.text = s
	m.in = codePoints(s)
	m.off = make([]int32, len(m.in)+1)
	u := int32(0)
	for i, r := range m.in {
		m.off[i] = u
		if r >= 0x10000 {
			u += 2
		} else {
			u++
		}
	}
	m.off[len(m.in)] = u
	m.caps = make([]int, 2*(m.p.groups+1))
	m.Reset()
}

// Reset is Matcher.reset().
func (m *Matcher) Reset() *Matcher {
	m.first, m.last, m.appendPos, m.lastEnd = -1, 0, 0, 0
	m.from, m.to = 0, len(m.in)
	for i := range m.caps {
		m.caps[i] = -1
	}
	return m
}

// ResetInput is Matcher.reset(CharSequence).
func (m *Matcher) ResetInput(input any) *Matcher {
	m.setInput(CharSequenceToString(nonNullArg(input)))
	return m
}

// cpIndex converts a UTF-16 index to a code point index.
func (m *Matcher) cpIndex(u int32) int {
	lo, hi := 0, len(m.in)
	for lo < hi {
		mid := (lo + hi) / 2
		if m.off[mid] < u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// Region is Matcher.region(start, end).
func (m *Matcher) Region(start, end int32) *Matcher {
	if start < 0 || start > m.off[len(m.in)] {
		panic(NewIndexOutOfBoundsException("start"))
	}
	if end < 0 || end > m.off[len(m.in)] {
		panic(NewIndexOutOfBoundsException("end"))
	}
	if start > end {
		panic(NewIndexOutOfBoundsException("start > end"))
	}
	m.Reset()
	m.from, m.to = m.cpIndex(start), m.cpIndex(end)
	m.last = m.from
	return m
}

type matchRun struct {
	m         *Matcher
	anchorEnd bool
}

func isLineTerm(r rune, unix bool) bool {
	if unix {
		return r == '\n'
	}
	switch r {
	case '\n', '\r', 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

func foldEq(a, b rune, flags int32) bool {
	if a == b {
		return true
	}
	if flags&PatternCaseInsensitive == 0 {
		return false
	}
	if flags&PatternUnicodeCase != 0 {
		return unicode.ToLower(unicode.ToUpper(a)) == unicode.ToLower(unicode.ToUpper(b))
	}
	if a < 128 && b < 128 {
		if a >= 'A' && a <= 'Z' {
			a += 32
		}
		if b >= 'A' && b <= 'Z' {
			b += 32
		}
		return a == b
	}
	return false
}

func (r *matchRun) setHas(n *reNode, c rune) bool {
	if n.set.has(c) {
		return true
	}
	if n.flags&PatternCaseInsensitive != 0 {
		if n.flags&PatternUnicodeCase != 0 {
			for f := unicode.SimpleFold(c); f != c; f = unicode.SimpleFold(f) {
				if n.set.has(f) {
					return true
				}
			}
			return false
		}
		if c >= 'a' && c <= 'z' {
			return n.set.has(c - 32)
		}
		if c >= 'A' && c <= 'Z' {
			return n.set.has(c + 32)
		}
	}
	return false
}

// match tries node n at position i and, on success, calls k with the
// position after it; k returning false asks for the next alternative.
func (r *matchRun) match(n *reNode, i int, k func(int) bool) bool {
	m := r.m
	in := m.in
	switch n.kind {
	case reEmpty:
		return k(i)
	case reChar:
		if i >= m.to {
			m.hitEnd = true
			return false
		}
		if !foldEq(in[i], n.r, n.flags) {
			return false
		}
		return k(i + 1)
	case reAny:
		if i >= m.to {
			m.hitEnd = true
			return false
		}
		if n.flags&PatternDotall == 0 && isLineTerm(in[i], n.flags&PatternUnixLines != 0) {
			return false
		}
		return k(i + 1)
	case reClass:
		if i >= m.to {
			m.hitEnd = true
			return false
		}
		if !r.setHas(n, in[i]) {
			return false
		}
		return k(i + 1)
	case reSeq:
		return r.seq(n.subs, i, k)
	case reAlt:
		for _, alt := range n.subs {
			if r.match(alt, i, k) {
				return true
			}
		}
		return false
	case reGroup:
		oldS, oldE := m.caps[2*n.group], m.caps[2*n.group+1]
		if r.match(n.subs[0], i, func(j int) bool {
			ps, pe := m.caps[2*n.group], m.caps[2*n.group+1]
			m.caps[2*n.group], m.caps[2*n.group+1] = i, j
			if k(j) {
				return true
			}
			m.caps[2*n.group], m.caps[2*n.group+1] = ps, pe
			return false
		}) {
			return true
		}
		m.caps[2*n.group], m.caps[2*n.group+1] = oldS, oldE
		return false
	case reAtomic:
		end := -1
		saved := append([]int(nil), m.caps...)
		if !r.match(n.subs[0], i, func(j int) bool { end = j; return true }) {
			return false
		}
		if k(end) {
			return true
		}
		copy(m.caps, saved)
		return false
	case reLook:
		saved := append([]int(nil), m.caps...)
		var ok bool
		if n.ahead {
			// Lookahead sees past the region's end only as far as the
			// input goes (transparent bounds are not modelled).
			ok = r.match(n.subs[0], i, func(int) bool { return true })
		} else {
			lo, hi := reWidth(n.subs[0])
			for s := i - lo; s >= m.from && (hi < 0 || i-s <= hi); s-- {
				if r.match(n.subs[0], s, func(e int) bool { return e == i }) {
					ok = true
					break
				}
			}
		}
		if ok == n.neg {
			copy(m.caps, saved)
			return false
		}
		if n.neg {
			copy(m.caps, saved)
		}
		if k(i) {
			return true
		}
		copy(m.caps, saved)
		return false
	case reBackref:
		if 2*n.group+1 >= len(m.caps) {
			return false
		}
		s, e := m.caps[2*n.group], m.caps[2*n.group+1]
		if s < 0 {
			return false
		}
		l := e - s
		if i+l > m.to {
			m.hitEnd = true
			return false
		}
		for x := 0; x < l; x++ {
			if !foldEq(in[s+x], in[i+x], n.flags) {
				return false
			}
		}
		return k(i + l)
	case reRepeat:
		return r.repeat(n, i, 0, k)
	case reBegin:
		if i == m.from {
			return k(i)
		}
		if n.flags&PatternMultiline != 0 && i < m.to {
			unix := n.flags&PatternUnixLines != 0
			prev := in[i-1]
			if isLineTerm(prev, unix) && !(prev == '\r' && in[i] == '\n' && !unix) {
				return k(i)
			}
		}
		return false
	case reEnd, reEndInZ:
		unix := n.flags&PatternUnixLines != 0
		if i == m.to {
			m.hitEnd = true
			return k(i)
		}
		multi := n.kind == reEnd && n.flags&PatternMultiline != 0
		if isLineTerm(in[i], unix) {
			// Before a final line terminator; under MULTILINE before
			// any. Not between \r and \n.
			if i > m.from && in[i-1] == '\r' && in[i] == '\n' && !unix {
				return false
			}
			if multi {
				return k(i)
			}
			rest := m.to - i
			if rest == 1 || (rest == 2 && in[i] == '\r' && in[i+1] == '\n' && !unix) {
				return k(i)
			}
		}
		return false
	case reBeginIn:
		if i == m.from {
			return k(i)
		}
		return false
	case reEndIn:
		if i == m.to {
			m.hitEnd = true
			return k(i)
		}
		return false
	case reWordB, reNotWordB:
		uni := n.flags&PatternUnicodeClass != 0
		// Pattern.Bound: a non-spacing mark counts as a word character
		// when a letter or digit precedes it through marks.
		before := i > m.from && (isWordChar(in[i-1], uni) || charType(int32(in[i-1])) == charNonSpacingMark && m.hasBaseCharacter(i-1, in[i-1] > 0xFFFF))
		after := i < m.to && (isWordChar(in[i], uni) || charType(int32(in[i])) == charNonSpacingMark && m.hasBaseCharacter(i, false))
		if (before != after) == (n.kind == reWordB) {
			return k(i)
		}
		return false
	case reLastEnd:
		if i == m.lastEnd {
			return k(i)
		}
		return false
	case reLinebreak:
		if i >= m.to {
			m.hitEnd = true
			return false
		}
		if in[i] == '\r' && i+1 < m.to && in[i+1] == '\n' {
			if k(i + 2) {
				return true
			}
			return false
		}
		switch in[i] {
		case '\n', 0x0B, '\f', '\r', 0x85, 0x2028, 0x2029:
			return k(i + 1)
		}
		return false
	}
	return false
}

func (r *matchRun) seq(subs []*reNode, i int, k func(int) bool) bool {
	if len(subs) == 0 {
		return k(i)
	}
	return r.match(subs[0], i, func(j int) bool { return r.seq(subs[1:], j, k) })
}

// repeat matches n.subs[0] between n.min and n.max times.
func (r *matchRun) repeat(n *reNode, i, count int, k func(int) bool) bool {
	body := n.subs[0]
	switch n.mode {
	case 'p':
		// Possessive: take as many as possible, then never give back.
		saved := append([]int(nil), r.m.caps...)
		pos := i
		c := 0
		for n.max < 0 || c < n.max {
			next := -1
			if !r.match(body, pos, func(j int) bool { next = j; return true }) {
				break
			}
			c++
			if next == pos {
				break
			}
			pos = next
		}
		if c < n.min {
			copy(r.m.caps, saved)
			return false
		}
		if k(pos) {
			return true
		}
		copy(r.m.caps, saved)
		return false
	case 'l':
		if count >= n.min && k(i) {
			return true
		}
		if n.max >= 0 && count >= n.max {
			return false
		}
		return r.match(body, i, func(j int) bool {
			if j == i && count >= n.min {
				return false // an empty iteration makes no progress
			}
			return r.repeat(n, j, count+1, k)
		})
	}
	// Greedy.
	if n.max < 0 || count < n.max {
		if r.match(body, i, func(j int) bool {
			if j == i && count >= n.min {
				return false
			}
			return r.repeat(n, j, count+1, k)
		}) {
			return true
		}
	}
	if count >= n.min {
		return k(i)
	}
	return false
}

// run attempts a match starting exactly at position i.
func (m *Matcher) run(i int, anchorEnd bool) bool {
	for x := range m.caps {
		m.caps[x] = -1
	}
	r := &matchRun{m: m, anchorEnd: anchorEnd}
	end := -1
	ok := r.match(m.p.root, i, func(j int) bool {
		if anchorEnd && j != m.to {
			return false
		}
		end = j
		return true
	})
	if !ok {
		return false
	}
	m.caps[0], m.caps[1] = i, end
	m.first, m.last = i, end
	return true
}

// Matches is Matcher.matches: the whole region.
func (m *Matcher) Matches() bool {
	m.hitEnd = false
	if m.run(m.from, true) {
		m.lastEnd = m.last
		return true
	}
	m.first = -1
	return false
}

// LookingAt is Matcher.lookingAt: a prefix of the region.
func (m *Matcher) LookingAt() bool {
	m.hitEnd = false
	if m.run(m.from, false) {
		m.lastEnd = m.last
		return true
	}
	m.first = -1
	return false
}

// Find is Matcher.find().
func (m *Matcher) Find() bool {
	start := m.last
	if m.first >= 0 && m.last == m.first {
		start++ // the previous match was empty
	}
	if m.first < 0 && m.last < m.from {
		start = m.from
	}
	m.hitEnd = false
	for i := start; i <= m.to; i++ {
		if m.run(i, false) {
			m.lastEnd = m.last
			return true
		}
	}
	m.first = -1
	m.last = m.to + 1
	return false
}

// FindFrom is Matcher.find(int): resets, then searches from an index.
func (m *Matcher) FindFrom(start int32) bool {
	if start < 0 || start > m.off[len(m.in)] {
		panic(NewIndexOutOfBoundsException("Illegal start index"))
	}
	m.Reset()
	m.last = m.cpIndex(start)
	m.first = -1
	for i := m.last; i <= m.to; i++ {
		if m.run(i, false) {
			m.lastEnd = m.last
			return true
		}
	}
	return false
}

// HitEnd is Matcher.hitEnd.
func (m *Matcher) HitEnd() bool { return m.hitEnd }

func (m *Matcher) need() {
	if m.first < 0 {
		panic(NewIllegalStateException("No match found"))
	}
}

func (m *Matcher) groupIndex(i int32) int {
	if i < 0 || int(i) > m.p.groups {
		panic(NewIndexOutOfBoundsException("No group " + IntToString(i)))
	}
	return int(i)
}

func (m *Matcher) nameIndex(name string) int {
	if name == NullString {
		panic(NewNullPointerException("Group name"))
	}
	i, ok := m.p.names[name]
	if !ok {
		panic(NewIllegalArgumentException("No group with name <" + name + ">"))
	}
	return i
}

func (m *Matcher) groupText(g int) string {
	s, e := m.caps[2*g], m.caps[2*g+1]
	if s < 0 {
		return NullString
	}
	return stringOfCodePoints(m.in[s:e])
}

func (m *Matcher) Group() string { m.need(); return m.groupText(0) }

func (m *Matcher) GroupN(i int32) string {
	m.need()
	return m.groupText(m.groupIndex(i))
}

func (m *Matcher) GroupName(name string) string {
	g := m.nameIndex(name)
	m.need()
	return m.groupText(g)
}

func (m *Matcher) GroupCount() int32 { return int32(m.p.groups) }

func (m *Matcher) pos(g, which int) int32 {
	v := m.caps[2*g+which]
	if v < 0 {
		return -1
	}
	return m.off[v]
}

func (m *Matcher) Start() int32         { m.need(); return m.pos(0, 0) }
func (m *Matcher) End() int32           { m.need(); return m.pos(0, 1) }
func (m *Matcher) StartN(i int32) int32 { m.need(); return m.pos(m.groupIndex(i), 0) }
func (m *Matcher) EndN(i int32) int32   { m.need(); return m.pos(m.groupIndex(i), 1) }
func (m *Matcher) StartName(n string) int32 {
	g := m.nameIndex(n)
	m.need()
	return m.pos(g, 0)
}
func (m *Matcher) EndName(n string) int32 {
	g := m.nameIndex(n)
	m.need()
	return m.pos(g, 1)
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
				name := repl[i+1 : i+end]
				g, ok := m.p.names[name]
				if !ok {
					panic(NewIllegalArgumentException("No group with name {" + name + "}"))
				}
				if t := m.groupText(g); t != NullString {
					b.WriteString(t)
				}
				i += end
				continue
			}
			if repl[i] < '0' || repl[i] > '9' {
				panic(NewIllegalArgumentException("Illegal group reference"))
			}
			n := int(repl[i] - '0')
			if n > m.p.groups {
				panic(NewIndexOutOfBoundsException("No group " + IntToString(int32(n))))
			}
			for i+1 < len(repl) && repl[i+1] >= '0' && repl[i+1] <= '9' {
				next := n*10 + int(repl[i+1]-'0')
				if next > m.p.groups {
					break
				}
				n = next
				i++
			}
			if t := m.groupText(n); t != NullString {
				b.WriteString(t)
			}
		default:
			b.WriteByte(c)
		}
	}
}

func (m *Matcher) replace(repl func(*strings.Builder), all bool) string {
	m.Reset()
	var b strings.Builder
	last := 0
	for m.Find() {
		b.WriteString(stringOfCodePoints(m.in[last:m.first]))
		repl(&b)
		last = m.last
		if !all {
			break
		}
	}
	b.WriteString(stringOfCodePoints(m.in[last:]))
	return canonical(b.String())
}

func (m *Matcher) ReplaceAll(repl string) string {
	if repl == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"replacement\" is null"))
	}
	return m.replace(func(b *strings.Builder) { m.expand(b, repl) }, true)
}

func (m *Matcher) ReplaceFirst(repl string) string {
	if repl == NullString {
		panic(NewNullPointerException("replacement"))
	}
	return m.replace(func(b *strings.Builder) { m.expand(b, repl) }, false)
}

// ReplaceAllWith is Matcher.replaceAll(Function<MatchResult,String>).
func (m *Matcher) ReplaceAllWith(f Function) string {
	needFn(f == nil)
	return m.replace(func(b *strings.Builder) { m.expand(b, AStr(f(m))) }, true)
}

// AppendReplacement is Matcher.appendReplacement(StringBuilder,
// String).
func (m *Matcher) AppendReplacement(sb *StringBuilder, repl string) *Matcher {
	m.need()
	var b strings.Builder
	b.WriteString(stringOfCodePoints(m.in[m.appendPos:m.first]))
	m.expand(&b, argString(repl))
	sb.appendText(b.String())
	m.appendPos = m.last
	return m
}

// AppendTail is Matcher.appendTail(StringBuilder).
func (m *Matcher) AppendTail(sb *StringBuilder) *StringBuilder {
	sb.appendText(stringOfCodePoints(m.in[m.appendPos:]))
	return sb
}

// MatcherQuoteReplacement is Matcher.quoteReplacement.
func MatcherQuoteReplacement(s string) string {
	argString(s)
	return strings.NewReplacer(`\`, `\\`, `$`, `\$`).Replace(s)
}

// hasBaseCharacter is Pattern.hasBaseCharacter, which walks back one
// UTF-16 unit at a time: reaching the low surrogate of a supplementary
// character (atLow) ends the walk, as codePointAt there gives the lone
// surrogate.
func (m *Matcher) hasBaseCharacter(x int, atLow bool) bool {
	in := m.in
	for x >= m.from {
		if atLow {
			return false
		}
		r := int32(in[x])
		if CharacterIsLetterOrDigitCP(r) {
			return true
		}
		if charType(r) != charNonSpacingMark {
			return false
		}
		x--
		atLow = x >= 0 && in[x] > 0xFFFF
	}
	return false
}
