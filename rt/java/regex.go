// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// java.util.regex: Pattern, Matcher and PatternSyntaxException.
//
// Provenance (clean room, 🎯T36). This engine was written from the public
// Javadoc of java.util.regex.Pattern, Matcher, MatchResult and
// PatternSyntaxException, Unicode Technical Standard #18 (Unicode
// Regular Expressions), and general backtracking-matcher literature (the
// continuation of choice points on an explicit stack, as in Thompson's
// and Pike's machines extended with backtracking). Where the Javadoc
// does not say what the JVM does (error descriptions and indexes,
// hitEnd, the order a look-behind tries lengths, the quirks of
// quantified groups), the behaviour was read off the real JVM through
// the differential generators testdata/gen/regex and testdata/gen/regexb. No OpenJDK
// source, and no earlier version of this runtime's regex files, was read
// to write it.
//
// What is refused (D80 and D86): \N{name}, \X, \b{g} and CANON_EQ.

var (
	patternClass                = jdkClass("java.util.regex.Pattern", KindClass)
	matcherClass                = jdkClass("java.util.regex.Matcher", KindClass)
	patternSyntaxExceptionClass = jdkClass("java.util.regex.PatternSyntaxException", KindClass)
)

// The flags Pattern.compile accepts.
const (
	PatternUnixLines       int32 = 0x01
	PatternCaseInsensitive int32 = 0x02
	PatternComments        int32 = 0x04
	PatternMultiline       int32 = 0x08
	PatternLiteral         int32 = 0x10
	PatternDotall          int32 = 0x20
	PatternUnicodeCase     int32 = 0x40
	PatternCanonEq         int32 = 0x80
	PatternUnicodeClass    int32 = 0x100
	patternAllFlags        int32 = 0x1FF
)

// PatternSyntaxException is java.util.regex.PatternSyntaxException.
type PatternSyntaxException struct {
	IllegalArgumentException
	desc    string
	pattern string
	index   int32
}

// PatternSyntaxError is the Go type of an expression whose static type is
// PatternSyntaxException.
type PatternSyntaxError interface {
	Throwable
	As_PatternSyntaxException() *PatternSyntaxException
	GetDescription() string
	GetPattern() string
	GetIndex() int32
}

func (e *PatternSyntaxException) As_PatternSyntaxException() *PatternSyntaxException { return e }
func (e *PatternSyntaxException) Class_() *Class                                     { return patternSyntaxExceptionClass }
func (e *PatternSyntaxException) GetDescription() string                             { return e.desc }
func (e *PatternSyntaxException) GetPattern() string                                 { return e.pattern }
func (e *PatternSyntaxException) GetIndex() int32                                    { return e.index }

// initDPI is `new PatternSyntaxException(desc, regex, index)`: the
// message is the description, the index, the pattern and a caret under
// the index.
func (e *PatternSyntaxException) initDPI(desc, regex string, index int32) {
	e.desc, e.pattern, e.index = desc, regex, index
	var b strings.Builder
	b.WriteString(desc)
	if index >= 0 {
		b.WriteString(" near index ")
		b.WriteString(strconv.Itoa(int(index)))
	}
	b.WriteString("\n")
	b.WriteString(regex)
	if index >= 0 && regex != NullString && int(index) < len(units(regex)) {
		b.WriteString("\n")
		b.WriteString(strings.Repeat(" ", int(index)))
		b.WriteString("^")
	}
	e.InitM(b.String())
}

// Pattern is java.util.regex.Pattern.
type Pattern struct {
	Object
	pattern string
	flags   int32
	prog    *rxProg
	names   map[string]int
	ngroups int
	supp    bool // the pattern names a surrogate, a supplementary character or a property
}

func (p *Pattern) Class_() *Class { return patternClass }

// rxUnsupported is a construct the runtime refuses.
type rxUnsupported struct{ why string }

const (
	rxWhyName     = "jago: java.util.regex \\N{name} (Unicode character names) is not modelled"
	rxWhyGrapheme = "jago: java.util.regex \\X (grapheme cluster) is not modelled"
	rxWhyBoundary = "jago: java.util.regex \\b{g} (grapheme cluster boundary) is not modelled"
	rxWhyCanon    = "jago: java.util.regex CANON_EQ (canonical equivalence) is not modelled"
)

// rxCompilePattern compiles, returning either the pattern or why not.
func rxCompilePattern(regex string, flags int32) (p *Pattern, syn *rxSyntaxError, why string) {
	if flags&^patternAllFlags != 0 {
		panic(NewIllegalArgumentException("Unknown flag 0x" + strconv.FormatInt(int64(flags), 16)))
	}
	p = &Pattern{pattern: regex}
	p.SetSelf(p)
	if flags&PatternUnicodeClass != 0 {
		flags |= PatternUnicodeCase
	}
	if flags&PatternCanonEq != 0 {
		return nil, nil, rxWhyCanon
	}
	if regex == "" {
		p.flags = flags
		p.prog = rxCompile(&rxNode{kind: rxEmptyK}, 0)
		p.names = map[string]int{}
		return p, nil, ""
	}
	var root *rxNode
	func() {
		defer func() {
			if r := recover(); r != nil {
				if u, ok := r.(*rxUnsupported); ok {
					why = u.why
					return
				}
				panic(r)
			}
		}()
		var groups int
		var final int32
		var supp bool
		root, groups, final, p.names, supp, syn = rxParse(regex, flags)
		p.ngroups = groups
		p.flags = final
		p.supp = supp
	}()
	if syn != nil || why != "" {
		return nil, syn, why
	}
	p.prog = rxCompile(root, p.ngroups)
	for _, c := range rxPatternToCodePoints(regex) {
		if c >= 0x10000 || (c >= 0xD800 && c <= 0xDFFF) {
			p.prog.cpBehind = true // judged on the pattern's own text, not on escapes
			break
		}
	}
	return p, nil, ""
}

// PatternCompile is Pattern.compile(regex).
func PatternCompile(regex string) *Pattern { return PatternCompileFlags(regex, 0) }

// rxCache shares the compiled program of equal (pattern, flags): a program
// is never modified after compilation and all match state is the Matcher's.
// Each compile still returns a new Pattern, as the JDK's does. The cache
// stops growing at rxCacheMax entries, so patterns built from data cannot
// make it a leak.
var (
	rxCache     sync.Map // rxKey -> *Pattern (the template)
	rxCacheSize atomic.Int32
)

const rxCacheMax = 2048

type rxKey struct {
	re    string
	flags int32
}

// PatternCompileFlags is Pattern.compile(regex, flags).
func PatternCompileFlags(regex string, flags int32) *Pattern {
	argNamed(regex, "Cannot invoke \"String.isEmpty()\" because \"this.pattern\" is null")
	k := rxKey{regex, flags}
	if v, ok := rxCache.Load(k); ok {
		cp := *v.(*Pattern)
		return &cp
	}
	p, syn, why := rxCompilePattern(regex, flags)
	if why != "" {
		panic(NewUnsupportedOperationException(why))
	}
	if syn != nil {
		panic(rxSyntaxException(regex, syn))
	}
	if rxCacheSize.Load() < rxCacheMax {
		tmpl := *p
		rxCache.Store(k, &tmpl)
		rxCacheSize.Add(1)
	}
	return p
}

func rxSyntaxException(regex string, e *rxSyntaxError) *PatternSyntaxException {
	x := &PatternSyntaxException{}
	x.SetSelf(x)
	x.initDPI(e.desc, regex, int32(e.index))
	return x
}

// RegexUnsupported reports why the runtime refuses to compile a pattern
// (D80: \N{name}, \X, \b{g}, CANON_EQ), or "" when it compiles it or
// throws the JDK's own PatternSyntaxException. The translator calls it on
// a constant pattern to refuse the call where it is written.
func RegexUnsupported(regex string, flags int32) (why string) {
	if flags&^patternAllFlags != 0 {
		return ""
	}
	_, _, why = rxCompilePattern(regex, flags)
	return why
}

// PatternQuote is Pattern.quote.
func PatternQuote(s string) string {
	s = argNamed(s, "Cannot invoke \"String.indexOf(String)\" because \"s\" is null")
	if !strings.Contains(s, "\\E") {
		return "\\Q" + s + "\\E"
	}
	var b strings.Builder
	b.WriteString("\\Q")
	for {
		i := strings.Index(s, "\\E")
		if i < 0 {
			break
		}
		b.WriteString(s[:i])
		s = s[i+2:]
		b.WriteString("\\E\\\\E\\Q")
	}
	b.WriteString(s)
	b.WriteString("\\E")
	return b.String()
}

// PatternMatches is Pattern.matches(regex, input).
func PatternMatches(regex string, input any) bool {
	return PatternCompile(regex).Matcher(input).Matches()
}

func (p *Pattern) PatternString() string { return p.pattern }
func (p *Pattern) ToString() string      { return p.pattern }
func (p *Pattern) Flags() int32          { return p.flags }

// Matcher is Pattern.matcher(CharSequence).
func (p *Pattern) Matcher(input any) *Matcher {
	m := &Matcher{pat: p}
	m.SetSelf(m)
	m.setText(input)
	m.mach = &rxMachine{prog: p.prog, regs: make([]int32, p.prog.nregs)}
	m.groups = make([]int32, 2*(p.ngroups+1))
	m.Reset()
	return m
}

func charSequenceText(input any) string {
	if input == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"this.text\" is null"))
	}
	if s, ok := input.(string); ok && s == NullString {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"this.text\" is null"))
	}
	return CharSequenceToString(input)
}

func (p *Pattern) split(input string, limit int32) []string {
	m := p.Matcher(input)
	index := 0
	limited := limit > 0
	var list []string
	for m.Find() {
		if !limited || int32(len(list)) < limit-1 {
			if index == 0 && m.first == 0 && m.first == m.last {
				continue
			}
			list = append(list, fromUnits(m.text[index:m.first]))
			index = m.last
		} else if int32(len(list)) == limit-1 {
			list = append(list, fromUnits(m.text[index:]))
			index = m.last
		}
	}
	if index == 0 {
		return []string{input}
	}
	if !limited || int32(len(list)) < limit {
		list = append(list, fromUnits(m.text[index:]))
	}
	n := len(list)
	if limit == 0 {
		for n > 0 && list[n-1] == "" {
			n--
		}
	}
	out := make([]string, n)
	copy(out, list[:n])
	return out
}

// Split is Pattern.split(CharSequence).
func (p *Pattern) Split(input any) []string { return p.SplitLimit(input, 0) }

// SplitLimit is Pattern.split(CharSequence, int).
func (p *Pattern) SplitLimit(input any, limit int32) []string {
	if input == nil {
		panic(NewNullPointerException("Cannot invoke \"java.lang.CharSequence.toString()\" because \"input\" is null"))
	}
	return ownArray(p.split(CharSequenceToString(input), limit))
}

// AsPredicate is Pattern.asPredicate: find.
func (p *Pattern) AsPredicate() Predicate {
	return func(s any) bool { return p.Matcher(s).Find() }
}

// AsMatchPredicate is Pattern.asMatchPredicate: matches.
func (p *Pattern) AsMatchPredicate() Predicate {
	return func(s any) bool { return p.Matcher(s).Matches() }
}

// Matcher is java.util.regex.Matcher. The CharSequence is read when the
// matcher is made or reset with it (D80: a StringBuilder changed later is
// not seen).
type Matcher struct {
	Object
	pat        *Pattern
	text       []uint16
	from, to   int
	first      int
	last       int
	oldLast    int
	appendPos  int
	groups     []int32
	hitEnd     bool
	requireEnd bool
	modCount   int
	mach       *rxMachine
}

func (m *Matcher) Class_() *Class { return matcherClass }

func (m *Matcher) setText(input any) {
	m.text = units(charSequenceText(input))
	m.mach = nil
}

func (m *Matcher) clearGroups() {
	for i := range m.groups {
		m.groups[i] = -1
	}
}

// Reset is Matcher.reset().
func (m *Matcher) Reset() *Matcher {
	m.first = -1
	m.last = 0
	m.oldLast = -1
	m.clearGroups()
	m.appendPos = 0
	m.from = 0
	m.to = len(m.text)
	m.modCount++
	return m
}

// ResetInput is Matcher.reset(CharSequence).
func (m *Matcher) ResetInput(input any) *Matcher {
	m.setText(input)
	m.mach = &rxMachine{prog: m.pat.prog, regs: make([]int32, m.pat.prog.nregs)}
	return m.Reset()
}

// Region is Matcher.region(start, end).
func (m *Matcher) Region(start, end int32) *Matcher {
	if start < 0 || int(start) > len(m.text) {
		panic(NewIndexOutOfBoundsException("start"))
	}
	if end < 0 || int(end) > len(m.text) {
		panic(NewIndexOutOfBoundsException("end"))
	}
	if start > end {
		panic(NewIndexOutOfBoundsException("start > end"))
	}
	m.Reset()
	m.from, m.to = int(start), int(end)
	return m
}

func (m *Matcher) RegionStart() int32 { return int32(m.from) }
func (m *Matcher) RegionEnd() int32   { return int32(m.to) }
func (m *Matcher) HitEnd() bool       { return m.hitEnd }
func (m *Matcher) RequireEnd() bool   { return m.requireEnd }
func (m *Matcher) GroupCount() int32  { return int32(m.pat.ngroups) }

// match is one anchored attempt at the region start.
func (m *Matcher) match(anchorEnd bool) bool {
	m.hitEnd, m.requireEnd = false, false
	m.first = m.from
	if m.oldLast < 0 {
		m.oldLast = m.from
	}
	m.clearGroups()
	mc := m.mach
	mc.text, mc.from, mc.to = m.text, m.from, m.to
	mc.hitEnd, mc.requireEnd = false, false
	mc.oldLast = m.oldLast
	mc.acceptEnd = anchorEnd
	mc.resetRegs()
	end, ok := mc.attempt(m.from)
	m.hitEnd, m.requireEnd = mc.hitEnd, mc.requireEnd
	if ok {
		m.finish(m.from, end)
	} else {
		m.first = -1
	}
	m.oldLast = m.last
	m.modCount++
	return ok
}

func (m *Matcher) finish(start, end int) {
	copy(m.groups, m.mach.regs[:len(m.groups)])
	m.groups[0], m.groups[1] = int32(start), int32(end)
	m.first, m.last = start, end
}

// search looks for a match starting at from or later in the region.
func (m *Matcher) search(from int) bool {
	m.hitEnd, m.requireEnd = false, false
	if from < 0 {
		from = 0
	}
	m.first = from
	if m.oldLast < 0 {
		m.oldLast = from
	}
	m.clearGroups()
	mc := m.mach
	mc.text, mc.from, mc.to = m.text, m.from, m.to
	mc.hitEnd, mc.requireEnd = false, false
	mc.oldLast = m.oldLast
	mc.acceptEnd = false
	mc.resetRegs()
	ok := false
	last := m.to - int(m.pat.prog.minLen)
	if m.pat.prog.anchored {
		last = from
	}
	first := m.pat.prog.first
	for i := from; i <= last; i++ {
		if first != nil {
			for i <= last && i < m.to {
				u := m.text[i]
				if u < 128 && !first.ascii[u] || u >= 128 && !first.nonASCII {
					i++
					continue
				}
				break
			}
			if i > last {
				break
			}
		}
		if end, matched := mc.attempt(i); matched {
			m.finish(i, end)
			ok = true
			break
		}
		// The next start is the next code point, never the middle of a pair.
		if m.pat.supp && i < m.to-1 && rxIsHigh(m.text[i]) && rxIsLow(m.text[i+1]) {
			i++
		}
	}
	if !ok {
		if !m.pat.prog.anchored {
			mc.hitEnd = true
		}
		m.first = -1
	}
	m.hitEnd, m.requireEnd = mc.hitEnd, mc.requireEnd
	m.oldLast = m.last
	m.modCount++
	return ok
}

// Matches is Matcher.matches().
func (m *Matcher) Matches() bool { return m.match(true) }

// LookingAt is Matcher.lookingAt().
func (m *Matcher) LookingAt() bool { return m.match(false) }

// Find is Matcher.find().
func (m *Matcher) Find() bool {
	next := m.last
	if next == m.first {
		next++
	}
	if next < m.from {
		next = m.from
	}
	if next > m.to {
		m.clearGroups()
		return false
	}
	return m.search(next)
}

// FindFrom is Matcher.find(int).
func (m *Matcher) FindFrom(start int32) bool {
	if start < 0 || int(start) > len(m.text) {
		panic(NewIndexOutOfBoundsException("Illegal start index"))
	}
	m.Reset()
	return m.search(int(start))
}

func (m *Matcher) checkMatch() {
	if m.first < 0 {
		panic(NewIllegalStateException("No match found"))
	}
}

func (m *Matcher) checkAvail() {
	if m.first < 0 {
		panic(NewIllegalStateException("No match available"))
	}
}

func (m *Matcher) checkGroup(g int32) {
	if g < 0 || int(g) > m.pat.ngroups {
		panic(NewIndexOutOfBoundsException("No group " + IntToString(g)))
	}
}

func (m *Matcher) sub(s, e int32) string {
	if s == -1 || e == -1 {
		return NullString
	}
	return fromUnits(m.text[s:e])
}

// Group is Matcher.group().
func (m *Matcher) Group() string { return m.GroupN(0) }

// GroupN is Matcher.group(int).
func (m *Matcher) GroupN(group int32) string {
	m.checkMatch()
	m.checkGroup(group)
	return m.sub(m.groups[2*group], m.groups[2*group+1])
}

func (m *Matcher) groupIndex(name string) int32 {
	if name == NullString {
		panic(NewNullPointerException("Group name"))
	}
	if m.first < 0 {
		panic(NewIllegalStateException("No match found"))
	}
	i, ok := m.pat.names[name]
	if !ok {
		panic(NewIllegalArgumentException("No group with name <" + name + ">"))
	}
	return int32(i)
}

// GroupName is Matcher.group(String).
func (m *Matcher) GroupName(name string) string {
	g := m.groupIndex(name)
	return m.sub(m.groups[2*g], m.groups[2*g+1])
}

// Start is Matcher.start().
func (m *Matcher) Start() int32 {
	m.checkAvail()
	return int32(m.first)
}

// End is Matcher.end().
func (m *Matcher) End() int32 {
	m.checkAvail()
	return int32(m.last)
}

// StartN is Matcher.start(int).
func (m *Matcher) StartN(group int32) int32 {
	m.checkMatch()
	m.checkGroup(group)
	return m.groups[2*group]
}

// EndN is Matcher.end(int).
func (m *Matcher) EndN(group int32) int32 {
	m.checkMatch()
	m.checkGroup(group)
	return m.groups[2*group+1]
}

// StartName is Matcher.start(String).
func (m *Matcher) StartName(name string) int32 { return m.groups[2*m.groupIndex(name)] }

// EndName is Matcher.end(String).
func (m *Matcher) EndName(name string) int32 { return m.groups[2*m.groupIndex(name)+1] }

// appendExpanded expands the references of a replacement string.
func (m *Matcher) appendExpanded(replacement string, out *[]uint16) {
	r := units(replacement)
	cursor := 0
	for cursor < len(r) {
		c := r[cursor]
		switch c {
		case '\\':
			cursor++
			if cursor == len(r) {
				panic(NewIllegalArgumentException("character to be escaped is missing"))
			}
			*out = append(*out, r[cursor])
			cursor++
		case '$':
			cursor++
			if cursor == len(r) {
				panic(NewIllegalArgumentException("Illegal group reference: group index is missing"))
			}
			c = r[cursor]
			refNum := int32(-1)
			if c == '{' {
				cursor++
				var name []uint16
				for cursor < len(r) {
					c = r[cursor]
					if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
						name = append(name, c)
						cursor++
					} else {
						break
					}
				}
				if len(name) == 0 {
					panic(NewIllegalArgumentException("named capturing group has 0 length name"))
				}
				if c != '}' || cursor >= len(r) {
					panic(NewIllegalArgumentException("named capturing group is missing trailing '}'"))
				}
				gname := fromUnits(name)
				if name[0] >= '0' && name[0] <= '9' {
					panic(NewIllegalArgumentException("capturing group name {" + gname + "} starts with digit character"))
				}
				idx, ok := m.pat.names[gname]
				if !ok {
					panic(NewIllegalArgumentException("No group with name {" + gname + "}"))
				}
				refNum = int32(idx)
				cursor++
			} else {
				refNum = int32(c) - '0'
				if refNum < 0 || refNum > 9 {
					panic(NewIllegalArgumentException("Illegal group reference"))
				}
				cursor++
				for cursor < len(r) {
					d := int32(r[cursor]) - '0'
					if d < 0 || d > 9 {
						break
					}
					n := refNum*10 + d
					if int32(m.pat.ngroups) < n {
						break
					}
					refNum = n
					cursor++
				}
			}
			s, e := m.StartN(refNum), m.EndN(refNum)
			if s != -1 && e != -1 {
				*out = append(*out, m.text[s:e]...)
			}
		default:
			*out = append(*out, c)
			cursor++
		}
	}
}

// AppendReplacement is Matcher.appendReplacement(StringBuilder, String).
func (m *Matcher) AppendReplacement(sb *StringBuilder, replacement string) *Matcher {
	if m.first < 0 {
		panic(NewIllegalStateException("No match available"))
	}
	if replacement == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"replacement\" is null"))
	}
	var result []uint16
	m.appendExpanded(replacement, &result)
	sb.u = append(sb.u, m.text[m.appendPos:m.first]...)
	sb.u = append(sb.u, result...)
	m.appendPos = m.last
	m.modCount++
	return m
}

// AppendTail is Matcher.appendTail(StringBuilder).
func (m *Matcher) AppendTail(sb *StringBuilder) *StringBuilder {
	sb.u = append(sb.u, m.text[m.appendPos:]...)
	return sb
}

func (m *Matcher) textString() string { return fromUnits(m.text) }

// ReplaceAll is Matcher.replaceAll(String).
func (m *Matcher) ReplaceAll(replacement string) string {
	m.Reset()
	if !m.Find() {
		return m.textString()
	}
	sb := &StringBuilder{}
	for ok := true; ok; ok = m.Find() {
		m.AppendReplacement(sb, replacement)
	}
	m.AppendTail(sb)
	return sb.ToString()
}

// ReplaceAllWith is Matcher.replaceAll(Function<MatchResult,String>).
func (m *Matcher) ReplaceAllWith(f Function) string {
	if f == nil {
		panic(NewNullPointerException(NullString))
	}
	m.Reset()
	if !m.Find() {
		return m.textString()
	}
	sb := &StringBuilder{}
	for ok := true; ok; ok = m.Find() {
		ec := m.modCount
		repl := f(m)
		if ec != m.modCount {
			panic(New0((*ConcurrentModificationException).Init0))
		}
		m.AppendReplacement(sb, ToString(repl))
	}
	m.AppendTail(sb)
	return sb.ToString()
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
	sb := &StringBuilder{}
	m.AppendReplacement(sb, replacement)
	m.AppendTail(sb)
	return sb.ToString()
}

// ToString is Matcher.toString().
func (m *Matcher) ToString() string {
	last := ""
	if m.first >= 0 && m.groups[0] != -1 {
		last = m.Group()
	}
	return "java.util.regex.Matcher[pattern=" + m.pat.pattern + " region=" + strconv.Itoa(m.from) + "," + strconv.Itoa(m.to) + " lastmatch=" + last + "]"
}

// MatcherQuoteReplacement is Matcher.quoteReplacement.
func MatcherQuoteReplacement(s string) string {
	s = argNamed(s, "Cannot invoke \"String.indexOf(int)\" because \"s\" is null")
	if !strings.ContainsAny(s, "\\$") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '$' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
