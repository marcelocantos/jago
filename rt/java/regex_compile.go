// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
	"strings"
)

// The parser of java.util.regex.Pattern, ported from JDK 21 (D80):
// Pattern.compile, expr, sequence, atom, escape, clazz, range, family,
// group0, closure and their helpers, with the JDK's error messages and
// cursor positions. What the runtime cannot reproduce is refused with
// UnsupportedOperationException when the pattern is compiled: CANON_EQ
// (Unicode normalisation), \X and \b{g} (grapheme clusters) and \N{name}
// (the Unicode name table).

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

	patternAllFlags = PatternCaseInsensitive | PatternMultiline | PatternDotall | PatternUnicodeCase | PatternCanonEq |
		PatternUnixLines | PatternLiteral | PatternUnicodeClass | PatternComments
)

// PatternSyntaxException is java.util.regex.PatternSyntaxException.
type PatternSyntaxException struct {
	IllegalArgumentException
	desc    string
	pattern string
	index   int32
}

var patternSyntaxClass = jdkClass("java.util.regex.PatternSyntaxException", KindClass)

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

// newPatternSyntax is PatternSyntaxException(desc, regex, index) with
// getMessage's text.
func newPatternSyntax(desc, pattern string, index int) Throwable {
	e := &PatternSyntaxException{desc: desc, pattern: pattern, index: int32(index)}
	e.SetSelf(e)
	msg := desc
	if index >= 0 {
		msg += " near index " + strconv.Itoa(index)
	}
	msg += "\n" + pattern
	if index >= 0 && pattern != NullString && index < int(StringLength(pattern)) {
		msg += "\n" + strings.Repeat(" ", index) + "^"
	}
	e.InitM(msg)
	return e
}

func regexRefused(what string) Throwable {
	return NewUnsupportedOperationException("jago: java.util.regex " + what + " is not modelled")
}

// rxParser is the compile-time state Pattern keeps in its fields.
type rxParser struct {
	normalizedPattern   string
	flags0              int32
	temp                []int
	cursor              int
	patternLength       int
	buffer              []int
	predicate           *rxPred
	root                rxNode
	topClosureNodes     []rxNode
	localCount          int
	capturingGroupCount int
	localTCNCount       int
	hasGroupRef         bool
	hasSupplementary    bool
	namedGroups         map[string]int
}

// rxCompiled is what Pattern.compile leaves: the two roots, the counts a
// Matcher sizes its arrays by, the group names and the flags.
type rxCompiled struct {
	root, matchRoot     rxNode
	capturingGroupCount int
	localCount          int
	localTCNCount       int
	namedGroups         map[string]int
	flags0              int32
}

func isSupplementaryCh(ch int) bool { return ch >= 0x10000 || (ch >= 0xD800 && ch <= 0xDFFF) }

func (p *rxParser) has(f int32) bool { return p.flags0&f != 0 }

func (p *rxParser) error(s string) Throwable {
	return newPatternSyntax(s, p.normalizedPattern, p.cursor-1)
}

func (p *rxParser) accept(ch int, s string) {
	testChar := p.temp[p.cursor]
	p.cursor++
	if p.has(PatternComments) {
		testChar = p.parsePastWhitespace(testChar)
	}
	if ch != testChar {
		panic(p.error(s))
	}
}

func (p *rxParser) mark(c int) { p.temp[p.patternLength] = c }

func (p *rxParser) peek() int {
	ch := p.temp[p.cursor]
	if p.has(PatternComments) {
		ch = p.peekPastWhitespace(ch)
	}
	return ch
}

func (p *rxParser) read() int {
	ch := p.temp[p.cursor]
	p.cursor++
	if p.has(PatternComments) {
		ch = p.parsePastWhitespace(ch)
	}
	return ch
}

func (p *rxParser) next() int {
	p.cursor++
	ch := p.temp[p.cursor]
	if p.has(PatternComments) {
		ch = p.peekPastWhitespace(ch)
	}
	return ch
}

func (p *rxParser) nextEscaped() int {
	p.cursor++
	return p.temp[p.cursor]
}

func (p *rxParser) peekPastWhitespace(ch int) int {
	for asciiIsSpace(ch) || ch == '#' {
		for asciiIsSpace(ch) {
			p.cursor++
			ch = p.temp[p.cursor]
		}
		if ch == '#' {
			ch = p.peekPastLine()
		}
	}
	return ch
}

func (p *rxParser) parsePastWhitespace(ch int) int {
	for asciiIsSpace(ch) || ch == '#' {
		for asciiIsSpace(ch) {
			ch = p.temp[p.cursor]
			p.cursor++
		}
		if ch == '#' {
			ch = p.parsePastLine()
		}
	}
	return ch
}

func (p *rxParser) parsePastLine() int {
	ch := p.temp[p.cursor]
	p.cursor++
	for ch != 0 && !p.isLineSeparator(ch) {
		ch = p.temp[p.cursor]
		p.cursor++
	}
	if ch == 0 && p.cursor > p.patternLength {
		p.cursor = p.patternLength
		ch = p.temp[p.cursor]
		p.cursor++
	}
	return ch
}

func (p *rxParser) peekPastLine() int {
	p.cursor++
	ch := p.temp[p.cursor]
	for ch != 0 && !p.isLineSeparator(ch) {
		p.cursor++
		ch = p.temp[p.cursor]
	}
	if ch == 0 && p.cursor > p.patternLength {
		p.cursor = p.patternLength
		ch = p.temp[p.cursor]
	}
	return ch
}

func (p *rxParser) isLineSeparator(ch int) bool {
	if p.has(PatternUnixLines) {
		return ch == '\n'
	}
	return ch == '\n' || ch == '\r' || ch|1 == 0x2029 || ch == 0x85
}

func (p *rxParser) skip() int {
	i := p.cursor
	ch := p.temp[i+1]
	p.cursor = i + 2
	return ch
}

func (p *rxParser) unread() { p.cursor-- }

func (p *rxParser) findSupplementary(start, end int) bool {
	for i := start; i < end; i++ {
		if isSupplementaryCh(p.temp[i]) {
			return true
		}
	}
	return false
}

// rxCompile is Pattern's constructor and compile().
func rxCompile(pattern string, flags int32) (*rxCompiled, int32) {
	if flags&^patternAllFlags != 0 {
		panic(NewIllegalArgumentException("Unknown flag 0x" + strconv.FormatInt(int64(uint32(flags)), 16)))
	}
	if flags&PatternUnicodeClass != 0 {
		flags |= PatternUnicodeCase
	}
	p := &rxParser{flags0: flags, capturingGroupCount: 1}
	c := &rxCompiled{}
	if pattern == "" {
		c.root = newStart(rxLastAccept, false)
		c.matchRoot = rxLastAccept
		c.capturingGroupCount, c.flags0 = 1, flags
		c.namedGroups = map[string]int{}
		return c, flags
	}
	if p.has(PatternCanonEq) && !p.has(PatternLiteral) {
		panic(regexRefused("CANON_EQ (canonical equivalence)"))
	}
	p.normalizedPattern = pattern
	u := units(pattern)
	p.temp = make([]int, 0, len(u)+2)
	for x := 0; x < len(u); {
		cp := cpAt(u, x)
		if isSupplementaryCh(cp) {
			p.hasSupplementary = true
		}
		p.temp = append(p.temp, cp)
		x += charCount(cp)
	}
	p.patternLength = len(p.temp)
	p.temp = append(p.temp, 0, 0)
	if !p.has(PatternLiteral) {
		p.removeQEQuoting()
	}
	p.buffer = make([]int, 32)
	if p.has(PatternLiteral) {
		c.matchRoot = p.newSlice(p.temp, p.patternLength, p.hasSupplementary)
		c.matchRoot.link().next = rxLastAccept
	} else {
		c.matchRoot = p.expr(rxLastAccept)
		if p.patternLength != p.cursor {
			if p.peek() == ')' {
				panic(p.error("Unmatched closing ')'"))
			} else if p.cursor == p.patternLength+1 && p.temp[p.patternLength-1] == '\\' {
				panic(p.error("Unescaped trailing backslash"))
			} else {
				panic(p.error("Unexpected internal error"))
			}
		}
	}
	switch mr := c.matchRoot.(type) {
	case *rxSlice:
		if mr.isSlice() {
			c.root = bnmOptimize(c.matchRoot)
			if c.root == c.matchRoot {
				c.root = newStart(c.matchRoot, p.hasSupplementary)
			}
		} else {
			c.root = newStart(c.matchRoot, p.hasSupplementary)
		}
	case *rxBegin:
		c.root = c.matchRoot
	default:
		c.root = newStart(c.matchRoot, p.hasSupplementary)
	}
	if !p.hasGroupRef {
		for _, node := range p.topClosureNodes {
			if l, ok := node.(*rxLoop); ok && !l.lazy {
				l.posIndex = p.localTCNCount
				p.localTCNCount++
			}
		}
	}
	c.capturingGroupCount = p.capturingGroupCount
	c.localCount = p.localCount
	c.localTCNCount = p.localTCNCount
	c.namedGroups = p.namedGroups
	if c.namedGroups == nil {
		c.namedGroups = map[string]int{}
	}
	c.flags0 = p.flags0
	return c, p.flags0
}

func (p *rxParser) namedGroupsMap() map[string]int {
	if p.namedGroups == nil {
		p.namedGroups = map[string]int{}
	}
	return p.namedGroups
}

// removeQEQuoting is Pattern.RemoveQEQuoting.
func (p *rxParser) removeQEQuoting() {
	pLen := p.patternLength
	i := 0
	for i < pLen-1 {
		if p.temp[i] != '\\' {
			i++
		} else if p.temp[i+1] != 'Q' {
			i += 2
		} else {
			break
		}
	}
	if i >= pLen-1 {
		return
	}
	j := i
	i += 2
	newtemp := make([]int, j+2+3*(pLen-i))
	copy(newtemp, p.temp[:j])
	inQuote, beginQuote := true, true
	for i < pLen {
		c := p.temp[i]
		i++
		if !asciiIsAscii(c) || asciiIsAlpha(c) {
			newtemp[j] = c
			j++
		} else if asciiIsDigit(c) {
			if beginQuote {
				newtemp[j], newtemp[j+1], newtemp[j+2] = '\\', 'x', '3'
				j += 3
			}
			newtemp[j] = c
			j++
		} else if c != '\\' {
			if inQuote {
				newtemp[j] = '\\'
				j++
			}
			newtemp[j] = c
			j++
		} else if inQuote {
			if p.temp[i] == 'E' {
				i++
				inQuote = false
			} else {
				newtemp[j], newtemp[j+1] = '\\', '\\'
				j += 2
			}
		} else {
			if p.temp[i] == 'Q' {
				i++
				inQuote, beginQuote = true, true
				continue
			}
			newtemp[j] = c
			j++
			if i != pLen {
				newtemp[j] = p.temp[i]
				j++
				i++
			}
		}
		beginQuote = false
	}
	p.patternLength = j
	p.temp = append(newtemp[:j:j], 0, 0)
}

func (p *rxParser) expr(end rxNode) rxNode {
	var prev, firstTail, branchConn rxNode
	var branch *rxBranch
	for {
		node := p.sequence(end)
		nodeTail := p.root
		if prev == nil {
			prev = node
			firstTail = nodeTail
		} else {
			if branchConn == nil {
				branchConn = &rxBranchConn{rxLink{next: end}}
			}
			if node == end {
				node = nil
			} else {
				nodeTail.link().next = branchConn
			}
			if branch != nil && prev == rxNode(branch) {
				branch.atoms = append(branch.atoms, node)
			} else {
				if prev == end {
					prev = nil
				} else {
					firstTail.link().next = branchConn
				}
				branch = newBranch(prev, node, branchConn)
				prev = branch
			}
		}
		if p.peek() != '|' {
			return prev
		}
		p.next()
	}
}

func (p *rxParser) sequence(end rxNode) rxNode {
	var head, tail, node rxNode
loop:
	for {
		ch := p.peek()
		switch ch {
		case '(':
			node = p.group0()
			if node == nil {
				continue
			}
			if head == nil {
				head = node
			} else {
				tail.link().next = node
			}
			tail = p.root
			continue
		case '[':
			node = p.newCharProperty(p.clazz(true))
		case '\\':
			ch = p.nextEscaped()
			if ch == 'p' || ch == 'P' {
				oneLetter := true
				comp := ch == 'P'
				ch = p.next()
				if ch != '{' {
					p.unread()
				} else {
					oneLetter = false
				}
				node = p.newCharProperty(p.family(oneLetter, comp))
			} else {
				p.unread()
				node = p.atom()
			}
		case '^':
			p.next()
			if p.has(PatternMultiline) {
				node = &rxCaret{rxLink: newLink(), unix: p.has(PatternUnixLines)}
			} else {
				node = &rxBegin{newLink()}
			}
		case '$':
			p.next()
			if p.has(PatternUnixLines) {
				node = &rxUnixDollar{newLink(), p.has(PatternMultiline)}
			} else {
				node = &rxDollar{newLink(), p.has(PatternMultiline)}
			}
		case '.':
			p.next()
			switch {
			case p.has(PatternDotall):
				node = &rxCharProperty{rxLink: newLink(), pred: rxALL()}
			case p.has(PatternUnixLines):
				node = &rxCharProperty{rxLink: newLink(), pred: rxUNIXDOT()}
			default:
				node = &rxCharProperty{rxLink: newLink(), pred: rxDOT()}
			}
		case '|', ')':
			break loop
		case ']', '}':
			node = p.atom()
		case '?', '*', '+':
			p.next()
			panic(p.error("Dangling meta character '" + string(rune(ch)) + "'"))
		case 0:
			if p.cursor >= p.patternLength {
				break loop
			}
			node = p.atom()
		default:
			node = p.atom()
		}
		node = p.closure(node)
		if head == nil {
			head = node
			tail = node
		} else {
			tail.link().next = node
			tail = node
		}
	}
	if head == nil {
		return end
	}
	tail.link().next = end
	p.root = tail
	return head
}

func (p *rxParser) atom() rxNode {
	first := 0
	prev := -1
	hasSupplementary := false
	ch := p.peek()
	for {
		brk := false
		switch ch {
		case '*', '+', '?', '{':
			if first > 1 {
				p.cursor = prev
				first--
			}
			brk = true
		case '$', '.', '^', '(', '[', '|', ')':
			brk = true
		case '\\':
			ch = p.nextEscaped()
			if ch == 'p' || ch == 'P' {
				if first > 0 {
					p.unread()
					brk = true
					break
				}
				comp := ch == 'P'
				oneLetter := true
				ch = p.next()
				if ch != '{' {
					p.unread()
				} else {
					oneLetter = false
				}
				return p.newCharProperty(p.family(oneLetter, comp))
			}
			p.unread()
			prev = p.cursor
			ch = p.escape(false, first == 0, false)
			if ch >= 0 {
				p.append(ch, first)
				first++
				if isSupplementaryCh(ch) {
					hasSupplementary = true
				}
				ch = p.peek()
				continue
			} else if first == 0 {
				return p.root
			}
			p.cursor = prev
			brk = true
		case 0:
			if p.cursor >= p.patternLength {
				brk = true
				break
			}
			fallthrough
		default:
			prev = p.cursor
			p.append(ch, first)
			first++
			if isSupplementaryCh(ch) {
				hasSupplementary = true
			}
			ch = p.next()
			continue
		}
		if brk {
			break
		}
	}
	if first == 1 {
		return p.newCharProperty(p.single(p.buffer[0]))
	}
	return p.newSlice(p.buffer, first, hasSupplementary)
}

func (p *rxParser) append(ch, index int) {
	for index >= len(p.buffer) {
		p.buffer = append(p.buffer, make([]int, len(p.buffer))...)
	}
	p.buffer[index] = ch
}

func (p *rxParser) ref(refNum int) rxNode {
	for done := false; !done; {
		ch := p.peek()
		if ch >= '0' && ch <= '9' {
			newRefNum := refNum*10 + (ch - '0')
			if p.capturingGroupCount-1 < newRefNum {
				done = true
				break
			}
			refNum = newRefNum
			p.read()
		} else {
			done = true
		}
	}
	p.hasGroupRef = true
	return &rxBackRef{rxLink: newLink(), groupIndex: refNum + refNum, ci: p.has(PatternCaseInsensitive), doUnicodeCase: p.has(PatternUnicodeCase)}
}

func (p *rxParser) escape(inclass, create, isrange bool) int {
	ch := p.skip()
	uword := p.has(PatternUnicodeClass)
	setPred := func(pr *rxPred) int {
		if create {
			p.predicate = pr
			if !inclass {
				p.root = p.newCharProperty(pr)
			}
		}
		return -1
	}
	switch ch {
	case '0':
		return p.o()
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		if inclass {
			break
		}
		if create {
			p.root = p.ref(ch - '0')
		}
		return -1
	case 'A':
		if inclass {
			break
		}
		if create {
			p.root = &rxBegin{newLink()}
		}
		return -1
	case 'B':
		if inclass {
			break
		}
		if create {
			p.root = &rxBound{rxLink: newLink(), typ: boundNone, useUWORD: uword}
		}
		return -1
	case 'D':
		if create {
			pr := rxASCII_DIGIT()
			if uword {
				pr = rxDIGIT()
			}
			return setPred(pr.negate())
		}
		return -1
	case 'G':
		if inclass {
			break
		}
		if create {
			p.root = &rxLastMatch{newLink()}
		}
		return -1
	case 'H':
		if create {
			return setPred(rxHorizWS().negate())
		}
		return -1
	case 'N':
		return p.namedChar()
	case 'R':
		if inclass {
			break
		}
		if create {
			p.root = &rxLineEnding{newLink()}
		}
		return -1
	case 'S':
		if create {
			pr := rxASCII_SPACE()
			if uword {
				pr = rxWHITE_SPACE()
			}
			return setPred(pr.negate())
		}
		return -1
	case 'V':
		if create {
			return setPred(rxVertWS().negate())
		}
		return -1
	case 'W':
		if create {
			pr := rxASCII_WORD()
			if uword {
				pr = rxWORD()
			}
			return setPred(pr.negate())
		}
		return -1
	case 'X':
		if inclass {
			break
		}
		if create {
			panic(regexRefused("\\X (grapheme cluster)"))
		}
		return -1
	case 'Z':
		if inclass {
			break
		}
		if create {
			if p.has(PatternUnixLines) {
				p.root = &rxUnixDollar{newLink(), false}
			} else {
				p.root = &rxDollar{newLink(), false}
			}
		}
		return -1
	case 'a':
		return 0x07
	case 'b':
		if inclass {
			break
		}
		if create {
			if p.peek() == '{' {
				if p.skip() == 'g' {
					if p.read() == '}' {
						panic(regexRefused("\\b{g} (grapheme cluster boundary)"))
					}
					break
				}
				p.unread()
				p.unread()
			}
			p.root = &rxBound{rxLink: newLink(), typ: boundBoth, useUWORD: uword}
		}
		return -1
	case 'c':
		return p.c()
	case 'd':
		if create {
			pr := rxASCII_DIGIT()
			if uword {
				pr = rxDIGIT()
			}
			return setPred(pr)
		}
		return -1
	case 'e':
		return 0x1B
	case 'f':
		return '\f'
	case 'h':
		if create {
			return setPred(rxHorizWS())
		}
		return -1
	case 'k':
		if inclass {
			break
		}
		if p.read() != '<' {
			panic(p.error("\\k is not followed by '<' for named capturing group"))
		}
		name := p.groupname(p.read())
		number, ok := p.namedGroupsMap()[name]
		if !ok {
			panic(p.error("named capturing group <" + name + "> does not exist"))
		}
		if create {
			p.hasGroupRef = true
			p.root = &rxBackRef{rxLink: newLink(), groupIndex: number + number, ci: p.has(PatternCaseInsensitive), doUnicodeCase: p.has(PatternUnicodeCase)}
		}
		return -1
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 's':
		if create {
			pr := rxASCII_SPACE()
			if uword {
				pr = rxWHITE_SPACE()
			}
			return setPred(pr)
		}
		return -1
	case 't':
		return '\t'
	case 'u':
		return p.u()
	case 'v':
		if isrange {
			return 0x0B
		}
		if create {
			return setPred(rxVertWS())
		}
		return -1
	case 'w':
		if create {
			pr := rxASCII_WORD()
			if uword {
				pr = rxWORD()
			}
			return setPred(pr)
		}
		return -1
	case 'x':
		return p.x()
	case 'z':
		if inclass {
			break
		}
		if create {
			p.root = &rxEnd{newLink()}
		}
		return -1
	case 'C', 'E', 'F', 'I', 'J', 'K', 'L', 'M', 'O', 'P', 'Q', 'T', 'U', 'Y', 'g', 'i', 'j', 'l', 'm', 'o', 'p', 'q', 'y':
	default:
		return ch
	}
	panic(p.error("Illegal/unsupported escape sequence"))
}

// bitClass is Pattern.BitClass.
func newBitClass() (*rxPred, *[256]bool) {
	bits := &[256]bool{}
	return bmpPred(func(ch int) bool { return ch < 256 && ch >= 0 && bits[ch] }), bits
}

func (p *rxParser) bitsAdd(bits *[256]bool, c int, flags int32) {
	if flags&PatternCaseInsensitive != 0 {
		if asciiIsAscii(c) {
			bits[asciiToUpper(c)] = true
			bits[asciiToLower(c)] = true
		} else if flags&PatternUnicodeCase != 0 {
			bits[jToLower(c)] = true
			bits[jToUpper(c)] = true
		}
	}
	bits[c] = true
}

func (p *rxParser) clazz(consume bool) *rxPred {
	var prev, curr *rxPred
	bits, bitArr := newBitClass()
	isNeg := false
	hasBits := false
	ch := p.next()
	if ch == '^' && p.temp[p.cursor-1] == '[' {
		ch = p.next()
		isNeg = true
	}
	for {
		switch ch {
		case '[':
			curr = p.clazz(true)
			if prev == nil {
				prev = curr
			} else {
				prev = prev.union(curr)
			}
			ch = p.peek()
			continue
		case '&':
			ch = p.next()
			if ch == '&' {
				ch = p.next()
				var right *rxPred
				for ch != ']' && ch != '&' {
					if ch == '[' {
						if right == nil {
							right = p.clazz(true)
						} else {
							right = right.union(p.clazz(true))
						}
					} else {
						p.unread()
						if right == nil {
							right = p.clazz(false)
						} else {
							right = right.union(p.clazz(false))
						}
					}
					ch = p.peek()
				}
				if hasBits {
					if prev == nil {
						prev = bits
						curr = bits
					} else {
						prev = prev.union(bits)
					}
					hasBits = false
				}
				if right != nil {
					curr = right
				}
				if prev == nil {
					if right == nil {
						panic(p.error("Bad class syntax"))
					}
					prev = right
				} else {
					if curr == nil {
						panic(p.error("Bad intersection syntax"))
					}
					prev = prev.and(curr)
				}
			} else {
				p.unread()
				goto rangeStep
			}
			continue
		case 0:
			if p.cursor >= p.patternLength {
				panic(p.error("Unclosed character class"))
			}
		case ']':
			if prev != nil || hasBits {
				if consume {
					p.next()
				}
				if prev == nil {
					prev = bits
				} else if hasBits {
					prev = prev.union(bits)
				}
				if isNeg {
					return prev.negate()
				}
				return prev
			}
		}
	rangeStep:
		curr = p.rangeP(bitArr)
		if curr == nil {
			hasBits = true
		} else {
			if prev == nil {
				prev = curr
			} else if prev != curr {
				prev = prev.union(curr)
			}
		}
		ch = p.peek()
	}
}

func (p *rxParser) bitsOrSingle(bits *[256]bool, ch int) *rxPred {
	if ch < 256 && !(p.has(PatternCaseInsensitive) && p.has(PatternUnicodeCase) &&
		(ch == 0xff || ch == 0xb5 || ch == 0x49 || ch == 0x69 || ch == 0x53 || ch == 0x73 || ch == 0x4b || ch == 0x6b || ch == 0xc5 || ch == 0xe5)) {
		p.bitsAdd(bits, ch, p.flags0)
		return nil
	}
	return p.single(ch)
}

func (p *rxParser) single(ch int) *rxPred {
	if p.has(PatternCaseInsensitive) {
		if p.has(PatternUnicodeCase) {
			upper := jToUpper(ch)
			lower := jToLower(upper)
			if upper != lower {
				return rxSingleU(lower)
			}
		} else if asciiIsAscii(ch) {
			lower := asciiToLower(ch)
			upper := asciiToUpper(ch)
			if lower != upper {
				return rxSingleI(lower, upper)
			}
		}
	}
	if isSupplementaryCh(ch) {
		return rxSingleS(ch)
	}
	return rxSingle(ch)
}

func (p *rxParser) rangeP(bits *[256]bool) *rxPred {
	ch := p.peek()
	if ch == '\\' {
		ch = p.nextEscaped()
		if ch == 'p' || ch == 'P' {
			comp := ch == 'P'
			oneLetter := true
			ch = p.next()
			if ch != '{' {
				p.unread()
			} else {
				oneLetter = false
			}
			return p.family(oneLetter, comp)
		}
		isrange := p.temp[p.cursor+1] == '-'
		p.unread()
		ch = p.escape(true, true, isrange)
		if ch == -1 {
			return p.predicate
		}
	} else {
		p.next()
	}
	if ch >= 0 {
		if p.peek() == '-' {
			endRange := p.temp[p.cursor+1]
			if endRange == '[' {
				return p.bitsOrSingle(bits, ch)
			}
			if endRange != ']' {
				p.next()
				m := p.peek()
				if m == '\\' {
					m = p.escape(true, false, true)
				} else {
					p.next()
				}
				if m < ch {
					panic(p.error("Illegal character range"))
				}
				if p.has(PatternCaseInsensitive) {
					if p.has(PatternUnicodeCase) {
						return rxCIRangeU(ch, m)
					}
					return rxCIRange(ch, m)
				}
				return rxRangeP(ch, m)
			}
		}
		return p.bitsOrSingle(bits, ch)
	}
	panic(p.error("Unexpected character '" + string(rune(ch)) + "'"))
}

func (p *rxParser) family(singleLetter, isComplement bool) *rxPred {
	p.next()
	var name string
	if singleLetter {
		c := p.temp[p.cursor]
		name = jString([]int{c})
		p.read()
	} else {
		i := p.cursor
		p.mark('}')
		for p.read() != '}' {
		}
		p.mark(0)
		j := p.cursor
		if j > p.patternLength {
			panic(p.error("Unclosed character family"))
		}
		if i+1 >= j {
			panic(p.error("Empty character family"))
		}
		name = jString(p.temp[i : j-1])
	}
	var pr *rxPred
	if i := strings.IndexByte(name, '='); i != -1 {
		value := name[i+1:]
		name = StringToLowerCase(name[:i])
		switch name {
		case "sc", "script":
			pr = rxForUnicodeScript(value)
		case "blk", "block":
			pr = rxForUnicodeBlock(value)
		case "gc", "general_category":
			pr = rxForProperty(value, p.has(PatternCaseInsensitive))
		}
		if pr == nil {
			panic(p.error("Unknown Unicode property {name=<" + name + ">, value=<" + value + ">}"))
		}
	} else {
		if strings.HasPrefix(name, "In") {
			pr = rxForUnicodeBlock(name[2:])
		} else if strings.HasPrefix(name, "Is") {
			shortName := name[2:]
			pr = rxForUnicodeProperty(shortName, p.has(PatternCaseInsensitive))
			if pr == nil {
				pr = rxForProperty(shortName, p.has(PatternCaseInsensitive))
			}
			if pr == nil {
				pr = rxForUnicodeScript(shortName)
			}
		} else {
			if p.has(PatternUnicodeClass) {
				pr = rxForPOSIXName(name, p.has(PatternCaseInsensitive))
			}
			if pr == nil {
				pr = rxForProperty(name, p.has(PatternCaseInsensitive))
			}
		}
		if pr == nil {
			panic(p.error("Unknown character property name {" + name + "}"))
		}
	}
	if isComplement {
		p.hasSupplementary = true
		pr = pr.negate()
	}
	return pr
}

// jString makes a String of code points (new String(int[], ...)).
func jString(cps []int) string {
	var u []uint16
	for _, c := range cps {
		if c >= 0x10000 {
			c -= 0x10000
			u = append(u, uint16(0xD800+c>>10), uint16(0xDC00+c&0x3FF))
		} else {
			u = append(u, uint16(c))
		}
	}
	return fromUnits(u)
}

func (p *rxParser) newCharProperty(pr *rxPred) rxNode {
	if pr == nil {
		return nil
	}
	if pr.bmp {
		return &rxCharProperty{rxLink: newLink(), pred: pr, bmp: true}
	}
	p.hasSupplementary = true
	return &rxCharProperty{rxLink: newLink(), pred: pr}
}

func (p *rxParser) groupname(ch int) string {
	var b []int
	if !asciiIsAlpha(ch) {
		panic(p.error("capturing group name does not start with a Latin letter"))
	}
	for {
		b = append(b, ch)
		ch = p.read()
		if !asciiIsAlnum(ch) {
			break
		}
	}
	if ch != '>' {
		panic(p.error("named capturing group is missing trailing '>'"))
	}
	return jString(b)
}

func (p *rxParser) group0() rxNode {
	capturingGroup := false
	var head, tail rxNode
	save := p.flags0
	saveTCNCount := len(p.topClosureNodes)
	p.root = nil
	ch := p.next()
	if ch == '?' {
		ch = p.skip()
		switch ch {
		case ':':
			head = p.createGroup(true)
			tail = p.root
			head.link().next = p.expr(tail)
		case '=', '!':
			head = p.createGroup(true)
			tail = p.root
			head.link().next = p.expr(tail)
			pos := &rxPos{rxLink: newLink(), cond: head, neg: ch == '!'}
			head, tail = pos, pos
		case '>':
			head = p.createGroup(true)
			tail = p.root
			head.link().next = p.expr(tail)
			q := &rxQues{rxLink: newLink(), atom: head, typ: qIndependent}
			head, tail = q, q
		case '<':
			ch = p.read()
			if ch != '=' && ch != '!' {
				name := p.groupname(ch)
				if _, dup := p.namedGroupsMap()[name]; dup {
					panic(p.error("Named capturing group <" + name + "> is already defined"))
				}
				capturingGroup = true
				head = p.createGroup(false)
				tail = p.root
				p.namedGroupsMap()[name] = p.capturingGroupCount - 1
				head.link().next = p.expr(tail)
				break
			}
			start := p.cursor
			head = p.createGroup(true)
			tail = p.root
			head.link().next = p.expr(tail)
			tail.link().next = rxLookBehindEndNode
			info := newTreeInfo()
			head.study(info)
			if !info.maxValid {
				panic(p.error("Look-behind group does not have an obvious maximum length"))
			}
			hasSupplementary := p.findSupplementary(start, p.patternLength)
			b := &rxBehind{rxLink: newLink(), cond: head, rmax: info.maxLength, rmin: info.minLength, s: hasSupplementary, not: ch == '!'}
			head, tail = b, b
			if saveTCNCount < len(p.topClosureNodes) {
				p.topClosureNodes = p.topClosureNodes[:saveTCNCount]
			}
		case '$', '@':
			panic(p.error("Unknown group type"))
		default:
			p.unread()
			p.addFlag()
			ch = p.read()
			if ch == ')' {
				return nil
			}
			if ch != ':' {
				panic(p.error("Unknown inline modifier"))
			}
			head = p.createGroup(true)
			tail = p.root
			head.link().next = p.expr(tail)
		}
	} else {
		capturingGroup = true
		head = p.createGroup(false)
		tail = p.root
		head.link().next = p.expr(tail)
	}
	p.accept(')', "Unclosed group")
	p.flags0 = save
	node := p.closure(head)
	if node == head {
		p.root = tail
		return node
	}
	if head == tail {
		p.root = node
		return node
	}
	if saveTCNCount < len(p.topClosureNodes) {
		p.topClosureNodes = p.topClosureNodes[:saveTCNCount]
	}
	switch q := node.(type) {
	case *rxQues:
		if q.typ == qPossessive {
			p.root = node
			return node
		}
		conn := &rxBranchConn{newLink()}
		tail.link().next = conn
		tail = conn
		if q.typ == qGreedy {
			head = newBranch(head, nil, tail)
		} else {
			head = newBranch(nil, head, tail)
		}
		p.root = tail
		return head
	case *rxCurly:
		if q.typ == qPossessive {
			p.root = node
			return node
		}
		info := newTreeInfo()
		if head.study(info) {
			gt := tail.(*rxGroupTail)
			gc := &rxGroupCurly{rxLink: newLink(), atom: head.link().next, cmin: q.cmin, cmax: q.cmax, typ: q.typ,
				localIndex: gt.localIndex, groupIndex: gt.groupIndex, capture: capturingGroup}
			p.root = gc
			return gc
		}
		temp := head.(*rxGroupHead).localIndex
		loop := &rxLoop{rxLink: newLink(), countIndex: p.localCount, beginIndex: temp, posIndex: -1, lazy: q.typ != qGreedy}
		if q.typ == qGreedy && q.cmax == rxMaxReps {
			p.topClosureNodes = append(p.topClosureNodes, loop)
		}
		prolog := &rxProlog{rxLink: newLink(), loop: loop}
		p.localCount++
		loop.cmin = q.cmin
		loop.cmax = q.cmax
		loop.body = head
		tail.link().next = loop
		p.root = loop
		return prolog
	}
	panic(p.error("Internal logic error"))
}

func (p *rxParser) createGroup(anonymous bool) rxNode {
	localIndex := p.localCount
	p.localCount++
	groupIndex := 0
	if !anonymous {
		groupIndex = p.capturingGroupCount
		p.capturingGroupCount++
	}
	head := &rxGroupHead{rxLink: newLink(), localIndex: localIndex}
	t := &rxGroupTail{rxLink: newLink(), localIndex: localIndex, groupIndex: groupIndex + groupIndex}
	p.root = t
	head.tail = t
	return head
}

func (p *rxParser) addFlag() {
	ch := p.peek()
	for {
		switch ch {
		case 'i':
			p.flags0 |= PatternCaseInsensitive
		case 'm':
			p.flags0 |= PatternMultiline
		case 's':
			p.flags0 |= PatternDotall
		case 'd':
			p.flags0 |= PatternUnixLines
		case 'u':
			p.flags0 |= PatternUnicodeCase
		case 'c':
			// CANON_EQ changes how classes match (NFCCharProperty).
			panic(regexRefused("CANON_EQ (canonical equivalence)"))
		case 'x':
			p.flags0 |= PatternComments
		case 'U':
			p.flags0 |= PatternUnicodeClass | PatternUnicodeCase
		case '-':
			ch = p.next()
			p.subFlag()
			return
		default:
			return
		}
		ch = p.next()
	}
}

func (p *rxParser) subFlag() {
	ch := p.peek()
	for {
		switch ch {
		case 'i':
			p.flags0 &^= PatternCaseInsensitive
		case 'm':
			p.flags0 &^= PatternMultiline
		case 's':
			p.flags0 &^= PatternDotall
		case 'd':
			p.flags0 &^= PatternUnixLines
		case 'u':
			p.flags0 &^= PatternUnicodeCase
		case 'c':
			p.flags0 &^= PatternCanonEq
		case 'x':
			p.flags0 &^= PatternComments
		case 'U':
			p.flags0 &^= PatternUnicodeClass | PatternUnicodeCase
		default:
			return
		}
		ch = p.next()
	}
}

func (p *rxParser) qtype() rxQtype {
	ch := p.next()
	if ch == '?' {
		p.next()
		return qLazy
	} else if ch == '+' {
		p.next()
		return qPossessive
	}
	return qGreedy
}

func (p *rxParser) curly(prev rxNode, cmin int) rxNode {
	qt := p.qtype()
	if qt == qGreedy {
		if cp, ok := prev.(*rxCharProperty); ok {
			return &rxCharPropertyGreedy{rxLink: newLink(), pred: cp.pred, cmin: cmin, bmp: cp.bmp}
		}
	}
	return &rxCurly{rxLink: newLink(), atom: prev, cmin: cmin, cmax: rxMaxReps, typ: qt}
}

func (p *rxParser) closure(prev rxNode) rxNode {
	ch := p.peek()
	switch ch {
	case '?':
		return &rxQues{rxLink: newLink(), atom: prev, typ: p.qtype()}
	case '*':
		return p.curly(prev, 0)
	case '+':
		return p.curly(prev, 1)
	case '{':
		ch = p.skip()
		if asciiIsDigit(ch) {
			cmin, cmax := 0, 0
			overflow := false
			addDigit := func(v, d int) int {
				r := int64(v)*10 + int64(d)
				if r > 0x7FFFFFFF {
					overflow = true
				}
				return int(r)
			}
			for {
				cmin = addDigit(cmin, ch-'0')
				if overflow {
					break
				}
				ch = p.read()
				if !asciiIsDigit(ch) {
					break
				}
			}
			if !overflow {
				if ch == ',' {
					ch = p.read()
					if ch == '}' {
						p.unread()
						return p.curly(prev, cmin)
					}
					cmax = 0
					for asciiIsDigit(ch) {
						cmax = addDigit(cmax, ch-'0')
						if overflow {
							break
						}
						ch = p.read()
					}
				} else {
					cmax = cmin
				}
			}
			if overflow {
				panic(p.error("Illegal repetition range"))
			}
			if ch != '}' {
				panic(p.error("Unclosed counted closure"))
			}
			if cmax < cmin {
				panic(p.error("Illegal repetition range"))
			}
			p.unread()
			if cmin == 0 && cmax == 1 {
				return &rxQues{rxLink: newLink(), atom: prev, typ: p.qtype()}
			}
			return &rxCurly{rxLink: newLink(), atom: prev, cmin: cmin, cmax: cmax, typ: p.qtype()}
		}
		panic(p.error("Illegal repetition"))
	}
	return prev
}

func (p *rxParser) c() int {
	if p.cursor < p.patternLength {
		return p.read() ^ 64
	}
	panic(p.error("Illegal control escape sequence"))
}

func (p *rxParser) o() int {
	n := p.read()
	if (n-'0')|('7'-n) >= 0 {
		m := p.read()
		if (m-'0')|('7'-m) >= 0 {
			o := p.read()
			if (o-'0')|('7'-o) >= 0 && (n-'0')|('3'-n) >= 0 {
				return (n-'0')*64 + (m-'0')*8 + (o - '0')
			}
			p.unread()
			return (n-'0')*8 + (m - '0')
		}
		p.unread()
		return n - '0'
	}
	panic(p.error("Illegal octal escape sequence"))
}

func (p *rxParser) x() int {
	n := p.read()
	if asciiIsHexDigit(n) {
		m := p.read()
		if asciiIsHexDigit(m) {
			return asciiToDigit(n)*16 + asciiToDigit(m)
		}
	} else if n == '{' && asciiIsHexDigit(p.peek()) {
		ch := 0
		for {
			n = p.read()
			if !asciiIsHexDigit(n) {
				break
			}
			ch = ch<<4 + asciiToDigit(n)
			if ch > 0x10FFFF {
				panic(p.error("Hexadecimal codepoint is too big"))
			}
		}
		if n != '}' {
			panic(p.error("Unclosed hexadecimal escape sequence"))
		}
		return ch
	}
	panic(p.error("Illegal hexadecimal escape sequence"))
}

func (p *rxParser) uxxxx() int {
	n := 0
	for i := 0; i < 4; i++ {
		ch := p.read()
		if !asciiIsHexDigit(ch) {
			panic(p.error("Illegal Unicode escape sequence"))
		}
		n = n*16 + asciiToDigit(ch)
	}
	return n
}

func (p *rxParser) u() int {
	n := p.uxxxx()
	if n >= 0xD800 && n <= 0xDBFF {
		cur := p.cursor
		if p.read() == '\\' && p.read() == 'u' {
			n2 := p.uxxxx()
			if n2 >= 0xDC00 && n2 <= 0xDFFF {
				return (n-0xD800)<<10 + n2 - 0xDC00 + 0x10000
			}
		}
		p.cursor = cur
	}
	return n
}

// namedChar is \N{name}: Character.codePointOf needs the Unicode name
// table, which the runtime does not carry, so a well-formed one is
// refused; the malformed ones fail as on the JVM.
func (p *rxParser) namedChar() int {
	if p.read() == '{' {
		for p.read() != '}' {
			if p.cursor >= p.patternLength {
				panic(p.error("Unclosed character name escape sequence"))
			}
		}
		panic(regexRefused("\\N{name} (Unicode character names)"))
	}
	panic(p.error("Illegal character name escape sequence"))
}

func (p *rxParser) newSlice(buf []int, count int, hasSupplementary bool) rxNode {
	tmp := make([]int, count)
	kind := byte('p')
	if p.has(PatternCaseInsensitive) {
		if p.has(PatternUnicodeCase) {
			for i := 0; i < count; i++ {
				tmp[i] = jToLower(jToUpper(buf[i]))
			}
			kind = 'u'
		} else {
			for i := 0; i < count; i++ {
				tmp[i] = asciiToLower(buf[i])
			}
			kind = 'i'
		}
	} else {
		copy(tmp, buf[:count])
	}
	if hasSupplementary {
		kind -= 'a' - 'A'
	}
	return &rxSlice{rxLink: newLink(), buffer: tmp, kind: kind}
}
