// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"sync"
)

// java.util.regex.Pattern and Matcher, ported from JDK 21 (D80): the
// node graph is regex_nodes.go, the parser regex_compile.go, the
// character predicates regex_chars.go. This file is the public API.

// Pattern is java.util.regex.Pattern.
type Pattern struct {
	pattern string
	flags0  int32
	c       *rxCompiled
}

var (
	patternClass = jdkClass("java.util.regex.Pattern", KindClass)
	matcherClass = jdkClass("java.util.regex.Matcher", KindClass)
	// compiledCache shares the compiled graphs of equal (pattern, flags):
	// they are not modified after compilation and all match state is the
	// Matcher's. Each compile still returns a new Pattern, as the JDK's.
	compiledCache sync.Map
)

type rxKey struct {
	re    string
	flags int32
}

type rxCached struct {
	c      *rxCompiled
	flags0 int32
}

func (p *Pattern) Class_() *Class { return patternClass }

// PatternCompile is Pattern.compile(regex).
func PatternCompile(regex string) *Pattern { return PatternCompileFlags(regex, 0) }

// PatternCompileFlags is Pattern.compile(regex, flags).
func PatternCompileFlags(regex string, flags int32) *Pattern {
	if flags&^patternAllFlags != 0 {
		rxCompile(regex, flags) // throws the JDK's IllegalArgumentException
	}
	if regex == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.isEmpty()\" because \"this.pattern\" is null"))
	}
	k := rxKey{regex, flags}
	if v, ok := compiledCache.Load(k); ok {
		cc := v.(*rxCached)
		return &Pattern{pattern: regex, flags0: cc.flags0, c: cc.c}
	}
	c, f0 := rxCompile(regex, flags)
	compiledCache.Store(k, &rxCached{c, f0})
	return &Pattern{pattern: regex, flags0: f0, c: c}
}

// codePoints decodes a String to code points, pairing surrogates.
func codePoints(s string) []rune {
	u := units(s)
	out := make([]rune, 0, len(u))
	for i := 0; i < len(u); {
		c := cpAt(u, i)
		out = append(out, rune(c))
		i += charCount(c)
	}
	return out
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

func (p *Pattern) PatternString() string { return p.pattern }
func (p *Pattern) ToString() string      { return p.pattern }
func (p *Pattern) Flags() int32          { return p.flags0 }

// Matcher is Pattern.matcher(CharSequence).
func (p *Pattern) Matcher(input any) *Matcher {
	if input == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"this.text\" is null"))
	}
	c := p.c
	m := &Matcher{p: p}
	n := max(c.capturingGroupCount, 10)
	m.groups = make([]int, n*2)
	m.locals = make([]int, c.localCount)
	m.localsPos = make([]*intHashSet, c.localTCNCount)
	m.setText(input)
	m.Reset()
	return m
}

// Split is Pattern.split(CharSequence).
func (p *Pattern) Split(input any) []string { return p.SplitLimit(input, 0) }

// SplitLimit is Pattern.split(CharSequence, int).
func (p *Pattern) SplitLimit(input any, limit int32) []string {
	return p.split(input, limit)
}

func (p *Pattern) split(input any, limit int32) []string {
	matchCount := int32(0)
	index := 0
	matchLimited := limit > 0
	var matchList []string
	m := p.Matcher(input)
	for m.Find() {
		if !matchLimited || matchCount < limit-1 {
			if index == 0 && index == m.first && m.first == m.last {
				continue
			}
			matchList = append(matchList, fromUnits(m.text[index:m.first]))
			index = m.last
			matchCount++
		} else if matchCount == limit-1 {
			matchList = append(matchList, fromUnits(m.text[index:]))
			index = m.last
			matchCount++
		}
	}
	if index == 0 {
		return []string{m.textString()}
	}
	if !matchLimited || matchCount < limit {
		matchList = append(matchList, fromUnits(m.text[index:]))
	}
	resultSize := len(matchList)
	if limit == 0 {
		for resultSize > 0 && matchList[resultSize-1] == "" {
			resultSize--
		}
	}
	return append([]string{}, matchList[:resultSize]...)
}

// AsPredicate is Pattern.asPredicate: find.
func (p *Pattern) AsPredicate() Predicate {
	return func(x any) bool { return p.Matcher(x).Find() }
}

// AsMatchPredicate is Pattern.asMatchPredicate: matches.
func (p *Pattern) AsMatchPredicate() Predicate {
	return func(x any) bool { return p.Matcher(x).Matches() }
}

const (
	rxNoAnchor  = 0
	rxEndAnchor = 1
)

// Matcher is java.util.regex.Matcher. The CharSequence is read when the
// matcher is made or reset with it (D80: a StringBuilder changed later is
// not seen).
type Matcher struct {
	p                  *Pattern
	text               []uint16
	str                string // text.toString()
	groups             []int
	from, to           int
	lookbehindTo       int
	acceptMode         int
	first, last        int
	oldLast            int
	lastAppendPosition int
	locals             []int
	localsPos          []*intHashSet
	hitEnd, requireEnd bool
	transparentBounds  bool
	anchoringBounds    bool
	modCount           int
}

func (m *Matcher) Class_() *Class { return matcherClass }

func (m *Matcher) setText(input any) {
	m.str = CharSequenceToString(input)
	m.text = units(m.str)
	m.anchoringBounds = true
}

func (m *Matcher) textString() string { return m.str }

// Reset is Matcher.reset().
func (m *Matcher) Reset() *Matcher {
	m.first = -1
	m.last = 0
	m.oldLast = -1
	for i := range m.groups {
		m.groups[i] = -1
	}
	for i := range m.locals {
		m.locals[i] = -1
	}
	for _, s := range m.localsPos {
		if s != nil {
			s.clear()
		}
	}
	m.lastAppendPosition = 0
	m.from = 0
	m.to = len(m.text)
	m.modCount++
	return m
}

// ResetInput is Matcher.reset(CharSequence).
func (m *Matcher) ResetInput(input any) *Matcher {
	if input == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"this.text\" is null"))
	}
	m.setText(input)
	return m.Reset()
}

// Region is Matcher.region(start, end).
func (m *Matcher) Region(start, end int32) *Matcher {
	n := int32(len(m.text))
	if start < 0 || start > n {
		panic(NewIndexOutOfBoundsException("start"))
	}
	if end < 0 || end > n {
		panic(NewIndexOutOfBoundsException("end"))
	}
	if start > end {
		panic(NewIndexOutOfBoundsException("start > end"))
	}
	m.Reset()
	m.from = int(start)
	m.to = int(end)
	return m
}

func (m *Matcher) RegionStart() int32 { return int32(m.from) }
func (m *Matcher) RegionEnd() int32   { return int32(m.to) }

func (m *Matcher) search(from int) bool {
	m.hitEnd = false
	m.requireEnd = false
	if from < 0 {
		from = 0
	}
	m.first = from
	if m.oldLast < 0 {
		m.oldLast = from
	}
	for i := range m.groups {
		m.groups[i] = -1
	}
	for _, s := range m.localsPos {
		if s != nil {
			s.clear()
		}
	}
	m.acceptMode = rxNoAnchor
	result := m.p.c.root.match(m, from, m.text)
	if !result {
		m.first = -1
	}
	m.oldLast = m.last
	m.modCount++
	return result
}

func (m *Matcher) matchAt(from, anchor int) bool {
	m.hitEnd = false
	m.requireEnd = false
	if from < 0 {
		from = 0
	}
	m.first = from
	if m.oldLast < 0 {
		m.oldLast = from
	}
	for i := range m.groups {
		m.groups[i] = -1
	}
	for _, s := range m.localsPos {
		if s != nil {
			s.clear()
		}
	}
	m.acceptMode = anchor
	result := m.p.c.matchRoot.match(m, from, m.text)
	if !result {
		m.first = -1
	}
	m.oldLast = m.last
	m.modCount++
	return result
}

func (m *Matcher) Matches() bool   { return m.matchAt(m.from, rxEndAnchor) }
func (m *Matcher) LookingAt() bool { return m.matchAt(m.from, rxNoAnchor) }

// Find is Matcher.find().
func (m *Matcher) Find() bool {
	nextSearchIndex := m.last
	if nextSearchIndex == m.first {
		nextSearchIndex++
	}
	if nextSearchIndex < m.from {
		nextSearchIndex = m.from
	}
	if nextSearchIndex > m.to {
		for i := range m.groups {
			m.groups[i] = -1
		}
		return false
	}
	return m.search(nextSearchIndex)
}

// FindFrom is Matcher.find(int).
func (m *Matcher) FindFrom(start int32) bool {
	if start < 0 || int(start) > len(m.text) {
		panic(NewIndexOutOfBoundsException("Illegal start index"))
	}
	m.Reset()
	return m.search(int(start))
}

func (m *Matcher) HitEnd() bool     { return m.hitEnd }
func (m *Matcher) RequireEnd() bool { return m.requireEnd }

func (m *Matcher) checkMatch() {
	if m.first < 0 {
		panic(NewIllegalStateException("No match found"))
	}
}

func (m *Matcher) checkGroup(group int32) {
	if group < 0 || group > m.GroupCount() {
		panic(NewIndexOutOfBoundsException("No group " + IntToString(group)))
	}
}

// need is checkMatch, kept for callers.
func (m *Matcher) need() { m.checkMatch() }

func (m *Matcher) getMatchedGroupIndex(name string) int {
	if name == NullString {
		panic(NewNullPointerException("Group name"))
	}
	m.checkMatch()
	g, ok := m.p.c.namedGroups[name]
	if !ok {
		panic(NewIllegalArgumentException("No group with name <" + name + ">"))
	}
	return g
}

func (m *Matcher) GroupCount() int32 { return int32(m.p.c.capturingGroupCount - 1) }

func (m *Matcher) groupText(g int) string {
	if m.groups[g*2] == -1 || m.groups[g*2+1] == -1 {
		return NullString
	}
	return fromUnits(m.text[m.groups[g*2]:m.groups[g*2+1]])
}

func (m *Matcher) Group() string { return m.GroupN(0) }

func (m *Matcher) GroupN(group int32) string {
	m.checkMatch()
	m.checkGroup(group)
	return m.groupText(int(group))
}

func (m *Matcher) GroupName(name string) string {
	return m.groupText(m.getMatchedGroupIndex(name))
}

func (m *Matcher) Start() int32 { m.checkMatch(); return int32(m.first) }
func (m *Matcher) End() int32   { m.checkMatch(); return int32(m.last) }

func (m *Matcher) StartN(group int32) int32 {
	m.checkMatch()
	m.checkGroup(group)
	return int32(m.groups[group*2])
}

func (m *Matcher) EndN(group int32) int32 {
	m.checkMatch()
	m.checkGroup(group)
	return int32(m.groups[group*2+1])
}

func (m *Matcher) StartName(name string) int32 {
	return int32(m.groups[m.getMatchedGroupIndex(name)*2])
}

func (m *Matcher) EndName(name string) int32 {
	return int32(m.groups[m.getMatchedGroupIndex(name)*2+1])
}

// appendExpandedReplacement is Matcher.appendExpandedReplacement.
func (m *Matcher) appendExpandedReplacement(app *[]uint16, replacement string) {
	r := units(replacement)
	cursor := 0
	for cursor < len(r) {
		nextChar := r[cursor]
		if nextChar == '\\' {
			cursor++
			if cursor == len(r) {
				panic(NewIllegalArgumentException("character to be escaped is missing"))
			}
			*app = append(*app, r[cursor])
			cursor++
		} else if nextChar == '$' {
			cursor++
			if cursor == len(r) {
				panic(NewIllegalArgumentException("Illegal group reference: group index is missing"))
			}
			nextChar = r[cursor]
			refNum := -1
			if nextChar == '{' {
				cursor++
				begin := cursor
				for cursor < len(r) {
					nextChar = r[cursor]
					if asciiIsLower(int(nextChar)) || asciiIsUpper(int(nextChar)) || asciiIsDigit(int(nextChar)) {
						cursor++
					} else {
						break
					}
				}
				if begin == cursor {
					panic(NewIllegalArgumentException("named capturing group has 0 length name"))
				}
				if nextChar != '}' {
					panic(NewIllegalArgumentException("named capturing group is missing trailing '}'"))
				}
				gname := fromUnits(r[begin:cursor])
				if asciiIsDigit(int(r[begin])) {
					panic(NewIllegalArgumentException("capturing group name {" + gname + "} starts with digit character"))
				}
				number, ok := m.p.c.namedGroups[gname]
				if !ok {
					panic(NewIllegalArgumentException("No group with name {" + gname + "}"))
				}
				refNum = number
				cursor++
			} else {
				refNum = int(nextChar) - '0'
				if refNum < 0 || refNum > 9 {
					panic(NewIllegalArgumentException("Illegal group reference"))
				}
				cursor++
				for done := false; !done; {
					if cursor >= len(r) {
						break
					}
					nextDigit := int(r[cursor]) - '0'
					if nextDigit < 0 || nextDigit > 9 {
						break
					}
					newRefNum := refNum*10 + nextDigit
					if int(m.GroupCount()) < newRefNum {
						done = true
					} else {
						refNum = newRefNum
						cursor++
					}
				}
			}
			if s, e := m.StartN(int32(refNum)), m.EndN(int32(refNum)); s != -1 && e != -1 {
				*app = append(*app, m.text[s:e]...)
			}
		} else {
			*app = append(*app, nextChar)
			cursor++
		}
	}
}

// AppendReplacement is Matcher.appendReplacement(StringBuilder, String).
func (m *Matcher) AppendReplacement(sb *StringBuilder, replacement string) *Matcher {
	m.checkMatch()
	if sb == nil {
		panic(NewNullPointerException(NullString))
	}
	curLen := len(sb.u)
	func() {
		defer func() {
			if r := recover(); r != nil {
				if t := Caught(r); t != nil && isIllegalArgument(t) {
					sb.u = sb.u[:curLen]
				}
				panic(r)
			}
		}()
		sb.u = append(sb.u, m.text[m.lastAppendPosition:m.first]...)
		argString(replacement)
		m.appendExpandedReplacement(&sb.u, replacement)
	}()
	m.lastAppendPosition = m.last
	m.modCount++
	return m
}

func isIllegalArgument(t Throwable) bool {
	_, ok := t.(interface {
		As_IllegalArgumentException() *IllegalArgumentException
	})
	return ok
}

// AppendTail is Matcher.appendTail(StringBuilder).
func (m *Matcher) AppendTail(sb *StringBuilder) *StringBuilder {
	if sb == nil {
		panic(NewNullPointerException(NullString))
	}
	sb.u = append(sb.u, m.text[m.lastAppendPosition:]...)
	return sb
}

// ReplaceAll is Matcher.replaceAll(String).
func (m *Matcher) ReplaceAll(replacement string) string {
	m.Reset()
	if m.Find() {
		sb := NewStringBuilder()
		for {
			m.AppendReplacement(sb, replacement)
			if !m.Find() {
				break
			}
		}
		m.AppendTail(sb)
		return sb.ToString()
	}
	return m.textString()
}

// ReplaceAllWith is Matcher.replaceAll(Function<MatchResult,String>).
func (m *Matcher) ReplaceAllWith(f Function) string {
	needFn(f == nil)
	m.Reset()
	if m.Find() {
		sb := NewStringBuilder()
		for {
			ec := m.modCount
			replacement := AStr(f(m))
			if ec != m.modCount {
				panic(newConcurrentModification())
			}
			m.AppendReplacement(sb, replacement)
			if !m.Find() {
				break
			}
		}
		m.AppendTail(sb)
		return sb.ToString()
	}
	return m.textString()
}

// ReplaceFirst is Matcher.replaceFirst(String).
func (m *Matcher) ReplaceFirst(replacement string) string {
	if replacement == NullString {
		panic(NewNullPointerException("replacement"))
	}
	m.Reset()
	if !m.Find() {
		return m.textString()
	}
	sb := NewStringBuilder()
	m.AppendReplacement(sb, replacement)
	m.AppendTail(sb)
	return sb.ToString()
}

// ToString is Matcher.toString().
func (m *Matcher) ToString() string {
	s := "java.util.regex.Matcher[pattern=" + m.p.pattern + " region=" + IntToString(int32(m.from)) + "," + IntToString(int32(m.to)) + " lastmatch="
	if m.first >= 0 {
		if g := m.Group(); g != NullString {
			s += g
		}
	}
	return canonical(s + "]")
}

// MatcherQuoteReplacement is Matcher.quoteReplacement.
func MatcherQuoteReplacement(s string) string {
	argString(s)
	if !strings.ContainsAny(s, `\$`) {
		return s
	}
	return strings.NewReplacer(`\`, `\\`, `$`, `\$`).Replace(s)
}

// RegexUnsupported reports why the runtime refuses to compile a pattern
// (D80: \N{name}, \X, \b{g}, CANON_EQ), or "" when it compiles it or
// throws the JDK's own PatternSyntaxException. The translator calls it on
// a constant pattern to refuse the call where it is written.
func RegexUnsupported(regex string, flags int32) (why string) {
	defer func() {
		if r := recover(); r != nil {
			if t, ok := r.(*UnsupportedOperationException); ok {
				why = t.GetMessage()
				return
			}
			why = ""
		}
	}()
	rxCompile(regex, flags)
	return ""
}
