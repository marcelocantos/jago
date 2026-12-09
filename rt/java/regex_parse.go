// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
	"strings"
	"unicode"
)

// A backtracking regular-expression engine with java.util.regex's
// syntax and semantics: possessive and lazy quantifiers, atomic
// groups, lookahead and lookbehind, back-references, named groups,
// character-class union and intersection, POSIX and Unicode classes,
// inline flags. Go's regexp (RE2) has none of the backtracking
// constructs and different semantics for alternation, so it cannot
// stand in.

// Pattern flags, as in java.util.regex.Pattern.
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
)

type reKind int

const (
	reChar      reKind = iota // one code point
	reAny                     // .
	reClass                   // a character class
	reSeq                     // concatenation
	reAlt                     // alternation
	reGroup                   // capturing group
	reAtomic                  // (?>X)
	reLook                    // lookahead / lookbehind
	reBackref                 // \n, \k<name>
	reRepeat                  // X{min,max} greedy, lazy or possessive
	reBegin                   // ^
	reEnd                     // $
	reBeginIn                 // \A
	reEndIn                   // \z
	reEndInZ                  // \Z
	reWordB                   // \b
	reNotWordB                // \B
	reLastEnd                 // \G
	reLinebreak               // \R
	reEmpty
)

type reNode struct {
	kind  reKind
	r     rune
	set   *reSet
	subs  []*reNode
	group int   // capture index for reGroup and reBackref
	flags int32 // flags in force at this node
	min   int
	max   int  // -1 for unbounded
	mode  byte // 'g' greedy, 'l' lazy, 'p' possessive
	ahead bool // lookahead (else lookbehind)
	neg   bool // negative lookaround
}

// reSet is a character class: a predicate on a code point.
type reSet struct {
	test func(r rune) bool
}

func (s *reSet) has(r rune) bool { return s.test(r) }

var patternSyntaxClass = jdkClass("java.util.regex.PatternSyntaxException", KindClass)

// PatternSyntaxException is java.util.regex.PatternSyntaxException.
type PatternSyntaxException struct {
	IllegalArgumentException
	desc    string
	pattern string
	index   int32
}

func (e *PatternSyntaxException) As_PatternSyntaxException() *PatternSyntaxException { return e }
func (e *PatternSyntaxException) Class_() *Class                                     { return patternSyntaxClass }
func (e *PatternSyntaxException) GetDescription() string                             { return e.desc }
func (e *PatternSyntaxException) GetPattern() string                                 { return e.pattern }
func (e *PatternSyntaxException) GetIndex() int32                                    { return e.index }

// PatternSyntaxError is the Go type of an expression whose static
// type is PatternSyntaxException.
type PatternSyntaxError interface {
	Throwable
	As_PatternSyntaxException() *PatternSyntaxException
	GetDescription() string
	GetPattern() string
	GetIndex() int32
}

func newPatternSyntax(desc, pattern string, index int) Throwable {
	e := &PatternSyntaxException{desc: desc, pattern: pattern, index: int32(index)}
	e.SetSelf(e)
	msg := desc
	if index >= 0 {
		msg += " near index " + strconv.Itoa(index)
	}
	msg += "\n" + pattern
	if index >= 0 && index < int(StringLength(pattern)) {
		msg += "\n" + strings.Repeat(" ", index) + "^"
	}
	e.InitM(msg)
	return e
}

type reParser struct {
	src    []rune
	text   string
	pos    int
	flags  int32
	groups int
	names  map[string]int
}

func (p *reParser) fail(desc string, at int) {
	// The index is in UTF-16 units of the pattern.
	idx := 0
	for i := 0; i < at && i < len(p.src); i++ {
		if p.src[i] >= 0x10000 {
			idx += 2
		} else {
			idx++
		}
	}
	panic(newPatternSyntax(desc, p.text, idx))
}

func (p *reParser) more() bool { return p.pos < len(p.src) }

func (p *reParser) peek() rune {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return -1
}

func (p *reParser) has(f int32) bool { return p.flags&f != 0 }

// skipComments skips whitespace and #-comments under COMMENTS.
func (p *reParser) skipComments() {
	if !p.has(PatternComments) {
		return
	}
	for p.more() {
		c := p.src[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == 0x0B:
			p.pos++
		case c == '#':
			for p.more() && p.src[p.pos] != '\n' && p.src[p.pos] != '\r' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *reParser) parseAlt() *reNode {
	alts := []*reNode{p.parseSeq()}
	for p.more() && p.peek() == '|' {
		p.pos++
		alts = append(alts, p.parseSeq())
	}
	if len(alts) == 1 {
		return alts[0]
	}
	return &reNode{kind: reAlt, subs: alts}
}

func (p *reParser) parseSeq() *reNode {
	seq := &reNode{kind: reSeq}
	for {
		p.skipComments()
		if !p.more() || p.peek() == '|' || p.peek() == ')' {
			break
		}
		atom := p.parseAtom()
		if atom == nil {
			continue
		}
		atom = p.parseQuantifier(atom)
		seq.subs = append(seq.subs, atom)
	}
	if len(seq.subs) == 1 {
		return seq.subs[0]
	}
	return seq
}

func (p *reParser) parseQuantifier(atom *reNode) *reNode {
	p.skipComments()
	if !p.more() {
		return atom
	}
	min, max := 0, -1
	start := p.pos
	switch p.peek() {
	case '*':
		p.pos++
	case '+':
		min = 1
		p.pos++
	case '?':
		max = 1
		p.pos++
	case '{':
		j := p.pos + 1
		n := 0
		digits := 0
		for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
			n = n*10 + int(p.src[j]-'0')
			j++
			digits++
		}
		if digits == 0 {
			p.fail("Illegal repetition", p.pos)
		}
		min, max = n, n
		if j < len(p.src) && p.src[j] == ',' {
			j++
			max = -1
			if j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
				m := 0
				for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
					m = m*10 + int(p.src[j]-'0')
					j++
				}
				max = m
				if max < min {
					p.fail("Illegal repetition range", j)
				}
			}
		}
		if j >= len(p.src) || p.src[j] != '}' {
			p.fail("Unclosed counted closure", j)
		}
		p.pos = j + 1
	default:
		return atom
	}
	_ = start
	mode := byte('g')
	if p.more() {
		switch p.peek() {
		case '?':
			mode = 'l'
			p.pos++
		case '+':
			mode = 'p'
			p.pos++
		}
	}
	rep := &reNode{kind: reRepeat, subs: []*reNode{atom}, min: min, max: max, mode: mode}
	// A quantifier cannot follow a quantifier.
	p.skipComments()
	if p.more() && (p.peek() == '*' || p.peek() == '+' || p.peek() == '?') {
		p.fail("Dangling meta character '"+string(p.peek())+"'", p.pos)
	}
	return rep
}

func (p *reParser) parseAtom() *reNode {
	c := p.src[p.pos]
	fl := p.flags
	switch c {
	case '(':
		return p.parseGroup()
	case '[':
		p.pos++
		set := p.parseClass()
		return &reNode{kind: reClass, set: set, flags: fl}
	case '.':
		p.pos++
		return &reNode{kind: reAny, flags: fl}
	case '^':
		p.pos++
		return &reNode{kind: reBegin, flags: fl}
	case '$':
		p.pos++
		return &reNode{kind: reEnd, flags: fl}
	case '*', '+', '?':
		p.fail("Dangling meta character '"+string(c)+"'", p.pos)
	case '\\':
		return p.parseEscape()
	}
	p.pos++
	return &reNode{kind: reChar, r: c, flags: fl}
}

func (p *reParser) parseGroup() *reNode {
	open := p.pos
	p.pos++ // (
	saved := p.flags
	var node *reNode
	if p.more() && p.peek() == '?' {
		p.pos++
		if !p.more() {
			p.fail("Unknown inline modifier", p.pos-1)
		}
		switch c := p.peek(); c {
		case ':':
			p.pos++
			node = p.parseAlt()
		case '>':
			p.pos++
			node = &reNode{kind: reAtomic, subs: []*reNode{p.parseAlt()}}
		case '=', '!':
			p.pos++
			node = &reNode{kind: reLook, ahead: true, neg: c == '!', subs: []*reNode{p.parseAlt()}}
		case '<':
			p.pos++
			if p.more() && (p.peek() == '=' || p.peek() == '!') {
				neg := p.peek() == '!'
				p.pos++
				// The JDK accepts an unbounded look-behind since Java 9;
				// the matcher tries every start.
				body := p.parseAlt()
				node = &reNode{kind: reLook, ahead: false, neg: neg, subs: []*reNode{body}}
				break
			}
			start := p.pos
			for p.more() && p.peek() != '>' {
				ch := p.peek()
				if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' && p.pos > start) {
					p.fail("named capturing group is missing trailing '>'", p.pos)
				}
				p.pos++
			}
			if !p.more() || p.pos == start {
				p.fail("named capturing group has 0 length name", p.pos)
			}
			name := string(p.src[start:p.pos])
			p.pos++
			if _, dup := p.names[name]; dup {
				p.fail("Named capturing group <"+name+"> is already defined", p.pos-1)
			}
			p.groups++
			idx := p.groups
			p.names[name] = idx
			node = &reNode{kind: reGroup, group: idx, subs: []*reNode{p.parseAlt()}}
		default:
			// Inline flags: (?imsx-imsx) or (?imsx-imsx:X).
			on := true
			flags := p.flags
			for p.more() && p.peek() != ')' && p.peek() != ':' {
				var bit int32
				switch p.peek() {
				case 'i':
					bit = PatternCaseInsensitive
				case 'm':
					bit = PatternMultiline
				case 's':
					bit = PatternDotall
				case 'x':
					bit = PatternComments
				case 'd':
					bit = PatternUnixLines
				case 'u':
					bit = PatternUnicodeCase
				case 'U':
					bit = PatternUnicodeClass | PatternUnicodeCase
				case '-':
					on = false
					p.pos++
					continue
				default:
					p.fail("Unknown inline modifier", p.pos)
				}
				if on {
					flags |= bit
				} else {
					flags &^= bit
				}
				p.pos++
			}
			if !p.more() {
				p.fail("Unclosed group", p.pos)
			}
			if p.peek() == ')' {
				// The flags apply to the rest of the enclosing group.
				p.pos++
				p.flags = flags
				return nil
			}
			p.pos++ // :
			p.flags = flags
			node = p.parseAlt()
		}
	} else {
		p.groups++
		idx := p.groups
		node = &reNode{kind: reGroup, group: idx, subs: []*reNode{p.parseAlt()}}
	}
	if !p.more() || p.peek() != ')' {
		p.fail("Unclosed group", p.pos)
	}
	p.pos++
	p.flags = saved
	_ = open
	return node
}

// reWidth returns the minimum and maximum match length of a node in
// code points; max is -1 when unbounded.
func reWidth(n *reNode) (int, int) {
	switch n.kind {
	case reChar, reAny, reClass:
		return 1, 1
	case reLinebreak:
		return 1, 2
	case reSeq:
		lo, hi := 0, 0
		for _, s := range n.subs {
			a, b := reWidth(s)
			lo += a
			if hi >= 0 && b >= 0 {
				hi += b
			} else {
				hi = -1
			}
		}
		return lo, hi
	case reAlt:
		lo, hi := -1, 0
		for _, s := range n.subs {
			a, b := reWidth(s)
			if lo < 0 || a < lo {
				lo = a
			}
			if b < 0 || hi < 0 {
				hi = -1
			} else if b > hi {
				hi = b
			}
		}
		return max(lo, 0), hi
	case reGroup, reAtomic:
		return reWidth(n.subs[0])
	case reRepeat:
		a, b := reWidth(n.subs[0])
		if n.max < 0 || b < 0 {
			if n.max == 0 {
				return 0, 0
			}
			return a * n.min, -1
		}
		return a * n.min, b * n.max
	case reBackref:
		return 0, -1
	}
	return 0, 0
}

func (p *reParser) hex(n int) rune {
	if p.pos+n > len(p.src) {
		p.fail("Illegal hexadecimal escape sequence", p.pos)
	}
	v, err := strconv.ParseInt(string(p.src[p.pos:p.pos+n]), 16, 32)
	if err != nil {
		p.fail("Illegal hexadecimal escape sequence", p.pos)
	}
	p.pos += n
	return rune(v)
}

// parseEscapeChar parses an escape that denotes one code point, or
// returns ok false when the escape is something else.
func (p *reParser) escapeChar(c rune) (rune, bool) {
	switch c {
	case 't':
		return '\t', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 'f':
		return '\f', true
	case 'a':
		return 0x07, true
	case 'e':
		return 0x1B, true
	case '0':
		v := rune(0)
		n := 0
		for p.more() && n < 3 && p.peek() >= '0' && p.peek() <= '7' {
			if n == 2 && v > 037 {
				break
			}
			v = v*8 + p.peek() - '0'
			p.pos++
			n++
		}
		if n == 0 {
			p.fail("Illegal octal escape sequence", p.pos)
		}
		return v, true
	case 'x':
		if p.more() && p.peek() == '{' {
			p.pos++
			start := p.pos
			for p.more() && p.peek() != '}' {
				p.pos++
			}
			if !p.more() {
				p.fail("Unclosed hexadecimal escape sequence", p.pos)
			}
			v, err := strconv.ParseInt(string(p.src[start:p.pos]), 16, 32)
			if err != nil || v > unicode.MaxRune {
				p.fail("Hexadecimal codepoint is too big", p.pos)
			}
			p.pos++
			return rune(v), true
		}
		return p.hex(2), true
	case 'u':
		v := p.hex(4)
		// A surrogate pair written as two \u escapes.
		if v >= 0xD800 && v <= 0xDBFF && p.pos+6 <= len(p.src) && p.src[p.pos] == '\\' && p.src[p.pos+1] == 'u' {
			save := p.pos
			p.pos += 2
			lo := p.hex(4)
			if lo >= 0xDC00 && lo <= 0xDFFF {
				return 0x10000 + (v-0xD800)<<10 + (lo - 0xDC00), true
			}
			p.pos = save
		}
		return v, true
	case 'c':
		if !p.more() {
			p.fail("Illegal control escape sequence", p.pos)
		}
		v := p.peek() ^ 64
		p.pos++
		return v, true
	}
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
		return 0, false
	}
	return c, true
}

func (p *reParser) parseEscape() *reNode {
	at := p.pos
	p.pos++ // backslash
	if !p.more() {
		p.fail("Unescaped trailing backslash", p.pos)
	}
	c := p.src[p.pos]
	p.pos++
	fl := p.flags
	switch c {
	case 'A':
		return &reNode{kind: reBeginIn}
	case 'z':
		return &reNode{kind: reEndIn}
	case 'Z':
		return &reNode{kind: reEndInZ, flags: fl}
	case 'b':
		return &reNode{kind: reWordB, flags: fl}
	case 'B':
		return &reNode{kind: reNotWordB, flags: fl}
	case 'G':
		return &reNode{kind: reLastEnd}
	case 'R':
		return &reNode{kind: reLinebreak}
	case 'Q':
		seq := &reNode{kind: reSeq}
		for p.more() {
			if p.peek() == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == 'E' {
				p.pos += 2
				break
			}
			seq.subs = append(seq.subs, &reNode{kind: reChar, r: p.peek(), flags: fl})
			p.pos++
		}
		if len(seq.subs) == 0 {
			return nil
		}
		return seq
	case 'E':
		return nil
	case 'k':
		if !p.more() || p.peek() != '<' {
			p.fail("\\k is not followed by '<' for named capturing group", p.pos)
		}
		p.pos++
		start := p.pos
		for p.more() && p.peek() != '>' {
			p.pos++
		}
		if !p.more() {
			p.fail("named capturing group is missing trailing '>'", p.pos)
		}
		name := string(p.src[start:p.pos])
		p.pos++
		idx, ok := p.names[name]
		if !ok {
			p.fail("named capturing group <"+name+"> does not exist", p.pos-1)
		}
		return &reNode{kind: reBackref, group: idx, flags: fl}
	}
	if c >= '1' && c <= '9' {
		// A back-reference: as many digits as still name a group.
		n := int(c - '0')
		for p.more() && p.peek() >= '0' && p.peek() <= '9' {
			next := n*10 + int(p.peek()-'0')
			if next > p.groups {
				break
			}
			n = next
			p.pos++
		}
		return &reNode{kind: reBackref, group: n, flags: fl}
	}
	if set := p.classEscape(c, at); set != nil {
		return &reNode{kind: reClass, set: set, flags: fl}
	}
	r, ok := p.escapeChar(c)
	if !ok {
		p.fail("Illegal/unsupported escape sequence", p.pos-1)
	}
	return &reNode{kind: reChar, r: r, flags: fl}
}

func setOf(test func(rune) bool) *reSet { return &reSet{test: test} }

func setNot(s *reSet) *reSet { return setOf(func(r rune) bool { return !s.has(r) }) }

func isWordChar(r rune, uni bool) bool {
	if r < 128 {
		return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	if !uni {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Other_Alphabetic, r) || unicode.Is(unicode.Join_Control, r)
}

// classEscape parses \d \w \s \h \v and \p{...} (and their negations).
func (p *reParser) classEscape(c rune, at int) *reSet {
	uni := p.has(PatternUnicodeClass)
	var s *reSet
	switch unicode.ToLower(c) {
	case 'd':
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsDigit(r)
			}
			return r >= '0' && r <= '9'
		})
	case 'w':
		s = setOf(func(r rune) bool { return isWordChar(r, uni) })
	case 's':
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsSpace(r) || unicode.Is(unicode.White_Space, r)
			}
			return r == ' ' || r == '\t' || r == '\n' || r == 0x0B || r == '\f' || r == '\r'
		})
	case 'h':
		s = setOf(func(r rune) bool {
			switch r {
			case ' ', '\t', 0xA0, 0x1680, 0x180e, 0x202f, 0x205f, 0x3000:
				return true
			}
			return r >= 0x2000 && r <= 0x200a
		})
	case 'v':
		s = setOf(func(r rune) bool {
			switch r {
			case '\n', 0x0B, '\f', '\r', 0x85, 0x2028, 0x2029:
				return true
			}
			return false
		})
	case 'p':
		var name string
		if p.more() && p.peek() == '{' {
			p.pos++
			start := p.pos
			for p.more() && p.peek() != '}' {
				p.pos++
			}
			if !p.more() {
				p.fail("Unclosed character family", p.pos)
			}
			name = string(p.src[start:p.pos])
			p.pos++
		} else if p.more() {
			name = string(p.peek())
			p.pos++
		} else {
			p.fail("Illegal character family", p.pos)
		}
		s = p.property(name, at)
	default:
		return nil
	}
	if unicode.IsUpper(c) {
		return setNot(s)
	}
	return s
}

func rangeSet(lo, hi rune) *reSet { return setOf(func(r rune) bool { return r >= lo && r <= hi }) }

func tableSet(t *unicode.RangeTable) *reSet {
	return setOf(func(r rune) bool { return unicode.Is(t, r) })
}

// property resolves the name inside \p{...}.
func (p *reParser) property(name string, at int) *reSet {
	neg := false
	if strings.HasPrefix(name, "^") {
		neg = true
		name = name[1:]
	}
	uni := p.has(PatternUnicodeClass)
	var s *reSet
	switch name {
	case "Lower":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsLower(r)
			}
			return r >= 'a' && r <= 'z'
		})
	case "Upper":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsUpper(r)
			}
			return r >= 'A' && r <= 'Z'
		})
	case "ASCII":
		s = rangeSet(0, 0x7F)
	case "Alpha":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsLetter(r)
			}
			return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		})
	case "Digit":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsDigit(r)
			}
			return r >= '0' && r <= '9'
		})
	case "Alnum":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsLetter(r) || unicode.IsDigit(r)
			}
			return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		})
	case "Punct":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsPunct(r)
			}
			return r >= '!' && r <= '/' || r >= ':' && r <= '@' || r >= '[' && r <= '`' || r >= '{' && r <= '~'
		})
	case "Graph":
		s = rangeSet('!', '~')
	case "Print":
		s = rangeSet(' ', '~')
	case "Blank":
		s = setOf(func(r rune) bool { return r == ' ' || r == '\t' })
	case "Cntrl":
		s = setOf(func(r rune) bool { return r < 0x20 || r == 0x7F })
	case "XDigit":
		s = setOf(func(r rune) bool { return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' })
	case "Space":
		s = setOf(func(r rune) bool {
			if uni {
				return unicode.IsSpace(r)
			}
			return r == ' ' || r >= '\t' && r <= '\r'
		})
	case "javaLowerCase":
		s = setOf(unicode.IsLower)
	case "javaUpperCase":
		s = setOf(unicode.IsUpper)
	case "javaWhitespace":
		s = setOf(IsWhitespaceCodePoint)
	case "javaLetter", "javaAlphabetic":
		s = setOf(unicode.IsLetter)
	case "javaDigit":
		s = setOf(unicode.IsDigit)
	case "javaLetterOrDigit":
		s = setOf(func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
	case "IsAlphabetic":
		s = setOf(func(r rune) bool { return CharacterIsAlphabetic(int32(r)) })
	case "IsLetter":
		s = setOf(unicode.IsLetter)
	case "IsDigit":
		s = setOf(unicode.IsDigit)
	case "IsUppercase":
		s = setOf(unicode.IsUpper)
	case "IsLowercase":
		s = setOf(unicode.IsLower)
	case "IsWhite_Space", "IsWhiteSpace":
		s = tableSet(unicode.White_Space)
	case "IsPunctuation":
		s = setOf(unicode.IsPunct)
	case "L", "LC":
		s = setOf(unicode.IsLetter)
		if name == "LC" {
			s = setOf(func(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) })
		}
	}
	if s == nil {
		key := name
		for _, pre := range []string{"Is", "general_category=", "gc=", "script=", "sc="} {
			if strings.HasPrefix(key, pre) {
				key = strings.TrimPrefix(key, pre)
				break
			}
		}
		if t, ok := unicode.Categories[key]; ok {
			s = tableSet(t)
		} else if t, ok := unicode.Scripts[key]; ok {
			s = tableSet(t)
		} else {
			// A script name in any case ("LATIN", "latin").
			for sn, t := range unicode.Scripts {
				if strings.EqualFold(sn, key) {
					s = tableSet(t)
				}
			}
		}
	}
	if s == nil {
		if strings.HasPrefix(name, "In") || strings.HasPrefix(name, "block=") || strings.HasPrefix(name, "blk=") {
			panic(NewUnsupportedOperationException("jago: java.util.regex Unicode block \\p{" + name + "} is not supported"))
		}
		p.fail("Unknown character property name {"+name+"}", p.pos-1)
	}
	if neg {
		return setNot(s)
	}
	return s
}

// parseClass parses a bracketed class; the opening '[' is consumed.
func (p *reParser) parseClass() *reSet {
	neg := false
	if p.more() && p.peek() == '^' {
		neg = true
		p.pos++
	}
	var cur *reSet // union of the items so far
	union := func(s *reSet) {
		if cur == nil {
			cur = s
			return
		}
		a := cur
		cur = setOf(func(r rune) bool { return a.has(r) || s.has(r) })
	}
	first := true
	for {
		if !p.more() {
			p.fail("Unclosed character class", len(p.src)-1)
		}
		c := p.peek()
		if c == ']' && !first {
			p.pos++
			break
		}
		first = false
		switch {
		case c == '[':
			p.pos++
			union(p.parseClass())
			continue
		case c == '&' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '&':
			p.pos += 2
			// Intersection with everything that follows up to ']'.
			var right *reSet
			if p.more() && p.peek() == '[' {
				p.pos++
				right = p.parseClass()
				// More items after the nested class join the right side.
				if p.more() && p.peek() != ']' {
					rest := p.parseClassRest()
					a := right
					right = setOf(func(r rune) bool { return a.has(r) || rest.has(r) })
				} else if p.more() {
					p.pos++
				}
			} else {
				right = p.parseClassRest()
			}
			left := cur
			if left == nil {
				left = setOf(func(rune) bool { return false })
			}
			cur = setOf(func(r rune) bool { return left.has(r) && right.has(r) })
			if neg {
				return setNot(cur)
			}
			return cur
		}
		lo, set := p.classAtom()
		if set != nil {
			union(set)
			continue
		}
		// A range?
		if p.pos+1 < len(p.src) && p.peek() == '-' && p.src[p.pos+1] != ']' && p.src[p.pos+1] != '[' {
			p.pos++
			at := p.pos
			hi, hset := p.classAtom()
			if hset != nil || hi < lo {
				p.fail("Illegal character range", at)
			}
			union(p.caseRange(lo, hi))
			continue
		}
		union(p.caseRange(lo, lo))
	}
	if cur == nil {
		cur = setOf(func(rune) bool { return false })
	}
	if neg {
		return setNot(cur)
	}
	return cur
}

// parseClassRest parses class items up to and including the closing
// ']' (the right-hand side of an intersection).
func (p *reParser) parseClassRest() *reSet {
	save := p.pos
	_ = save
	// Reuse parseClass by treating the rest as a class body.
	return p.parseClassBody()
}

func (p *reParser) parseClassBody() *reSet {
	var cur *reSet
	union := func(s *reSet) {
		if cur == nil {
			cur = s
			return
		}
		a := cur
		cur = setOf(func(r rune) bool { return a.has(r) || s.has(r) })
	}
	for {
		if !p.more() {
			p.fail("Unclosed character class", len(p.src)-1)
		}
		c := p.peek()
		if c == ']' {
			p.pos++
			break
		}
		if c == '[' {
			p.pos++
			union(p.parseClass())
			continue
		}
		if c == '&' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '&' {
			p.pos += 2
			right := p.parseClassBody()
			left := cur
			if left == nil {
				left = setOf(func(rune) bool { return false })
			}
			return setOf(func(r rune) bool { return left.has(r) && right.has(r) })
		}
		lo, set := p.classAtom()
		if set != nil {
			union(set)
			continue
		}
		if p.pos+1 < len(p.src) && p.peek() == '-' && p.src[p.pos+1] != ']' && p.src[p.pos+1] != '[' {
			p.pos++
			at := p.pos
			hi, hset := p.classAtom()
			if hset != nil || hi < lo {
				p.fail("Illegal character range", at)
			}
			union(p.caseRange(lo, hi))
			continue
		}
		union(p.caseRange(lo, lo))
	}
	if cur == nil {
		cur = setOf(func(rune) bool { return false })
	}
	return cur
}

// classAtom parses one class item: a code point, or a class escape.
func (p *reParser) classAtom() (rune, *reSet) {
	c := p.peek()
	p.pos++
	if c != '\\' {
		return c, nil
	}
	if !p.more() {
		p.fail("Illegal/unsupported escape sequence", p.pos)
	}
	e := p.peek()
	p.pos++
	if e == 'Q' {
		// A quoted run inside a class.
		var cur *reSet
		for p.more() {
			if p.peek() == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == 'E' {
				p.pos += 2
				break
			}
			r := p.peek()
			p.pos++
			s := p.caseRange(r, r)
			if cur == nil {
				cur = s
			} else {
				a := cur
				cur = setOf(func(x rune) bool { return a.has(x) || s.has(x) })
			}
		}
		if cur == nil {
			cur = setOf(func(rune) bool { return false })
		}
		return 0, cur
	}
	if set := p.classEscape(e, p.pos-2); set != nil {
		return 0, set
	}
	r, ok := p.escapeChar(e)
	if !ok {
		p.fail("Illegal/unsupported escape sequence", p.pos-1)
	}
	return r, nil
}

// caseRange is the set [lo-hi], widened by case folding under
// CASE_INSENSITIVE.
func (p *reParser) caseRange(lo, hi rune) *reSet {
	if !p.has(PatternCaseInsensitive) {
		return rangeSet(lo, hi)
	}
	uni := p.has(PatternUnicodeCase)
	return setOf(func(r rune) bool {
		if r >= lo && r <= hi {
			return true
		}
		if uni {
			for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
				if f >= lo && f <= hi {
					return true
				}
			}
			return false
		}
		if r < 128 {
			switch {
			case r >= 'a' && r <= 'z':
				u := r - 32
				return u >= lo && u <= hi
			case r >= 'A' && r <= 'Z':
				l := r + 32
				return l >= lo && l <= hi
			}
		}
		return false
	})
}
