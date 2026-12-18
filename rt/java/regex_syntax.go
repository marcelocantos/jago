// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"unicode/utf16"
)

// The syntax of java.util.regex patterns: a recursive-descent parser
// from the grammar in the Javadoc of java.util.regex.Pattern to a tree.
// Provenance is in regex_class.go.

type rxKind uint8

const (
	rxEmptyK   rxKind = iota
	rxLitK            // cp, fold
	rxDotK            // flags: dotall, unix lines
	rxSetK            // pred
	rxCatK            // kids
	rxAltK            // kids
	rxGroupK          // n = group number, kids[0]
	rxRepeatK         // min, max, mode, kids[0]
	rxBackrefK        // n, fold
	rxLookK           // behind, neg, kids[0]
	rxAtomicK         // kids[0]
	rxAssertK         // n = assertion kind, flags
	rxLineBrK         // \R
)

// Assertions.
const (
	asBol        = iota // ^ without MULTILINE
	asBolMulti          // ^ with MULTILINE
	asEol               // $ without MULTILINE
	asEolMulti          // $ with MULTILINE
	asBeginInput        // \A
	asEndInput          // \z
	asEndInputZ         // \Z
	asLastMatch         // \G
	asWordB             // \b
	asNonWordB          // \B
)

// Repetition modes.
const (
	modeGreedy = iota
	modeLazy
	modePossessive
)

const rxMaxReps = 0x7FFFFFFF

type rxNode struct {
	kind   rxKind
	cp     rune
	fold   int
	pred   rxPred
	kids   []*rxNode
	n      int
	min    int32
	max    int32
	mode   int
	flags  int32
	neg    bool
	behind bool
	cpMode bool // a look-behind that counts code points (see lookBehindCP)
	single bool // a repetition of one character-width atom (not a group)
}

type rxSyntaxError struct {
	desc  string
	index int
}

type rxParser struct {
	pat     string // the pattern as given
	cps     []rune // its code points
	cursor  int
	flags   int32
	ngroups int
	names   map[string]int
	hasRef  bool
	supp    bool // the pattern can see a surrogate or supplementary character
}

// rxPatternToCodePoints decodes the pattern's UTF-16 units into code
// points: pairs combine, lone surrogates stay.
func rxPatternToCodePoints(s string) []rune {
	u := units(s)
	out := make([]rune, 0, len(u))
	for i := 0; i < len(u); i++ {
		c := rune(u[i])
		if c >= 0xD800 && c < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			out = append(out, utf16.DecodeRune(c, rune(u[i+1])))
			i++
			continue
		}
		out = append(out, c)
	}
	return out
}

func (p *rxParser) fail(desc string, idx int) {
	panic(&rxSyntaxError{desc, idx})
}

// failHere reports an error at the cursor's predecessor.
func (p *rxParser) failHere(desc string) { p.fail(desc, p.cursor-1) }

func (p *rxParser) at(i int) rune {
	if i < 0 || i >= len(p.cps) {
		return 0
	}
	return p.cps[i]
}

func (p *rxParser) more() bool { return p.cursor < len(p.cps) }

func (p *rxParser) has(f int32) bool { return p.flags&f != 0 }

// skipComments steps over whitespace and #-comments under COMMENTS.
func (p *rxParser) skipComments() {
	if !p.has(PatternComments) {
		return
	}
	for p.more() {
		c := p.cps[p.cursor]
		if rxIsCommentSpace(c) {
			p.cursor++
		} else if c == '#' {
			for p.more() && !rxIsLineTerm(p.cps[p.cursor], p.has(PatternUnixLines)) {
				p.cursor++
			}
		} else {
			return
		}
	}
}

func rxIsCommentSpace(c rune) bool { return c == ' ' || c >= '\t' && c <= '\r' }

func (p *rxParser) foldMode() int {
	switch {
	case !p.has(PatternCaseInsensitive):
		return foldNone
	case p.has(PatternUnicodeCase):
		return foldUnicode
	}
	return foldASCII
}

// rxParse parses a pattern into a tree, its group count and its final
// flags (inline flags at the top level persist).
func rxParse(pat string, flags int32) (root *rxNode, groups int, finalFlags int32, names map[string]int, supp bool, serr *rxSyntaxError) {
	cps := rxPatternToCodePoints(pat)
	if flags&PatternLiteral == 0 {
		cps = rxRemoveQuoting(cps)
	}
	p := &rxParser{pat: pat, cps: cps, flags: flags, names: map[string]int{}}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*rxSyntaxError)
			if !ok {
				panic(r)
			}
			serr = e
		}
	}()
	if p.has(PatternUnicodeClass) {
		p.flags |= PatternUnicodeCase
	}
	if p.has(PatternLiteral) {
		root = p.literalAll()
	} else {
		root = p.expr()
		if p.more() {
			if p.cps[p.cursor] == ')' {
				p.failHere("Unmatched closing ')'")
			}
			p.fail("Unexpected character", p.cursor)
		}
	}
	return root, p.ngroups, p.flags, p.names, p.supp, nil
}

// noteCP records a literal that is a surrogate or a supplementary code
// point: such a pattern must not start a match in the middle of a pair.
func (p *rxParser) noteCP(c rune) {
	if c >= 0x10000 || c >= 0xD800 && c <= 0xDFFF {
		p.supp = true
	}
}

// noteLit records a literal outside a class: under Unicode case folding
// every literal can meet a supplementary letter.
func (p *rxParser) noteLit(c rune) {
	p.noteCP(c)
	if p.foldMode() == foldUnicode {
		p.supp = true
	}
}

func (p *rxParser) literalAll() *rxNode {
	var kids []*rxNode
	fold := p.foldMode()
	for _, c := range p.cps {
		p.noteLit(c)
		kids = append(kids, &rxNode{kind: rxLitK, cp: c, fold: fold})
	}
	return &rxNode{kind: rxCatK, kids: kids}
}

// expr is alternatives separated by '|'.
func (p *rxParser) expr() *rxNode {
	var alts []*rxNode
	for {
		alts = append(alts, p.sequence())
		p.skipComments()
		if p.more() && p.cps[p.cursor] == '|' {
			p.cursor++
			continue
		}
		break
	}
	if len(alts) == 1 {
		return alts[0]
	}
	return &rxNode{kind: rxAltK, kids: alts}
}

func (p *rxParser) sequence() *rxNode {
	var items []*rxNode
	for {
		p.skipComments()
		if !p.more() {
			break
		}
		c := p.cps[p.cursor]
		var node *rxNode
		switch c {
		case '|', ')':
			return rxSeq(items)
		case '(':
			node = p.group()
			if node == nil { // a flag group: no node, but the flags changed
				continue
			}
		case '[':
			p.cursor++
			node = p.class()
		case '\\':
			node = p.escape()
			if node == nil {
				continue
			}
		case '^':
			p.cursor++
			if p.has(PatternMultiline) {
				node = &rxNode{kind: rxAssertK, n: asBolMulti, flags: p.flags}
			} else {
				node = &rxNode{kind: rxAssertK, n: asBol, flags: p.flags}
			}
		case '$':
			p.cursor++
			if p.has(PatternMultiline) {
				node = &rxNode{kind: rxAssertK, n: asEolMulti, flags: p.flags}
			} else {
				node = &rxNode{kind: rxAssertK, n: asEol, flags: p.flags}
			}
		case '.':
			p.cursor++
			node = &rxNode{kind: rxDotK, flags: p.flags}
		case '*', '+', '?':
			p.cursor++
			p.skipComments()
			p.failHere("Dangling meta character '" + string(c) + "'")
		case '{':
			// A repetition range with nothing before it applies to the empty atom.
			node = &rxNode{kind: rxEmptyK}
		default:
			p.cursor++
			p.noteLit(c)
			node = &rxNode{kind: rxLitK, cp: c, fold: p.foldMode()}
		}
		node = p.closure(node)
		items = append(items, node)
	}
	return rxSeq(items)
}

func rxSeq(items []*rxNode) *rxNode {
	switch len(items) {
	case 0:
		return &rxNode{kind: rxEmptyK}
	case 1:
		return items[0]
	}
	return &rxNode{kind: rxCatK, kids: items}
}

func (p *rxParser) isSingleAtom(n *rxNode) bool {
	switch n.kind {
	case rxLitK, rxDotK, rxSetK:
		return true
	}
	return false
}

// closure applies a quantifier, if one follows.
func (p *rxParser) closure(atom *rxNode) *rxNode {
	for once := true; once; once = false {
		p.skipComments()
		if !p.more() {
			return atom
		}
		var min, max int32
		switch p.cps[p.cursor] {
		case '?':
			p.cursor++
			min, max = 0, 1
		case '*':
			p.cursor++
			min, max = 0, rxMaxReps
		case '+':
			p.cursor++
			min, max = 1, rxMaxReps
		case '{':
			ch := p.at(p.cursor + 1)
			if ch < '0' || ch > '9' {
				p.cursor += 2
				p.failHere("Illegal repetition")
			}
			p.cursor++ // past '{'
			var cmin, cmax int32
			for {
				ch = p.at(p.cursor)
				p.cursor++
				cmin = cmin*10 + int32(ch-'0')
				if cmin < 0 {
					p.failHere("Illegal repetition range")
				}
				if next := p.at(p.cursor); next < '0' || next > '9' {
					break
				}
			}
			ch = p.read()
			cmax = cmin
			if ch == ',' {
				ch = p.read()
				cmax = rxMaxReps
				if ch != '}' {
					cmax = 0
					for ch >= '0' && ch <= '9' {
						cmax = cmax*10 + int32(ch-'0')
						if cmax < 0 {
							p.failHere("Illegal repetition range")
						}
						ch = p.read()
					}
				}
			}
			if ch != '}' {
				p.failHere("Unclosed counted closure")
			}
			if cmax < cmin {
				p.failHere("Illegal repetition range")
			}
			min, max = cmin, cmax
		default:
			return atom
		}
		mode := modeGreedy
		p.skipComments()
		if p.more() {
			switch p.cps[p.cursor] {
			case '?':
				p.cursor++
				mode = modeLazy
			case '+':
				p.cursor++
				mode = modePossessive
			}
		}
		atom = &rxNode{kind: rxRepeatK, min: min, max: max, mode: mode, kids: []*rxNode{atom}, single: p.isSingleAtom(atom)}
	}
	return atom
}

// group parses '(' ... ')' of every kind. It returns nil for a flag
// group "(?i)" that has no body.
func (p *rxParser) group() *rxNode {
	p.cursor++ // '('
	saved := p.flags
	capture := false
	var kind rxKind
	var neg, behind bool
	gnum := 0
	start := p.cursor
	p.skipComments()
	if p.at(p.cursor) == '?' && p.more() {
		p.cursor++
		p.skipComments()
		c := p.at(p.cursor)
		p.cursor++
		switch c {
		case ':':
			kind = rxEmptyK
		case '=':
			kind = rxLookK
		case '!':
			kind = rxLookK
			neg = true
		case '>':
			kind = rxAtomicK
		case '<':
			c2 := p.at(p.cursor)
			p.cursor++
			if c2 == '=' || c2 == '!' {
				kind = rxLookK
				behind = true
				neg = c2 == '!'
			} else {
				p.cursor--
				name := p.groupName()
				if _, dup := p.names[name]; dup {
					p.failHere("Named capturing group <" + name + "> is already defined")
				}
				p.ngroups++
				gnum = p.ngroups
				p.names[name] = gnum
				capture = true
				kind = rxGroupK
			}
		default:
			p.cursor--
			return p.inlineFlags(saved)
		}
	} else {
		p.ngroups++
		gnum = p.ngroups
		capture = true
		kind = rxGroupK
	}
	body := p.expr()
	if kind == rxLookK && behind {
		var in rxInfo
		in.reset()
		rxStudy(body, &in)
		if !in.maxValid {
			p.failHere("Look-behind group does not have an obvious maximum length")
		}
	}
	if !p.more() || p.cps[p.cursor] != ')' {
		p.fail("Unclosed group", len(p.cps))
	}
	p.cursor++
	p.flags = saved
	switch {
	case capture:
		return &rxNode{kind: rxGroupK, n: gnum, kids: []*rxNode{body}}
	case kind == rxLookK:
		n := &rxNode{kind: rxLookK, neg: neg, behind: behind, kids: []*rxNode{body}}
		// The JVM measures a look-behind in code points when the pattern's
		// own text holds a surrogate or a supplementary character anywhere
		// from the look-behind to the end of the pattern (not before it, and
		// not in an escape).
		for _, c := range p.cps[start:] {
			if c >= 0x10000 || (c >= 0xD800 && c <= 0xDFFF) {
				n.cpMode = true
				break
			}
		}
		return n
	case kind == rxAtomicK:
		return &rxNode{kind: rxAtomicK, kids: []*rxNode{body}}
	}
	// A non-capturing group: its body, wrapped so that a quantifier
	// applies to all of it.
	if rxCurlyBody(body) || body.kind == rxCatK || body.kind == rxGroupK {
		return &rxNode{kind: rxCatK, n: 1, kids: []*rxNode{body}}
	}
	return body
}

func (p *rxParser) isNameStart(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func (p *rxParser) isNamePart(c rune) bool {
	return p.isNameStart(c) || c >= '0' && c <= '9'
}

// groupName reads "name>" after "(?<" (the cursor is on the first
// character of the name).
func (p *rxParser) groupName() string {
	var b strings.Builder
	c := p.at(p.cursor)
	p.cursor++
	if !p.isNameStart(c) {
		p.failHere("capturing group name does not start with a Latin letter")
	}
	for {
		b.WriteRune(c)
		c = p.at(p.cursor)
		p.cursor++
		if !p.isNamePart(c) {
			break
		}
	}
	if c != '>' {
		p.failHere("named capturing group is missing trailing '>'")
	}
	return b.String()
}

// inlineFlags handles "(?idmsuxU-idmsuxU)" and "(?flags:X)"; the cursor
// is on the first flag character.
func (p *rxParser) inlineFlags(saved int32) *rxNode {
	on := true
	for {
		c := p.at(p.cursor)
		p.cursor++
		var f int32
		switch c {
		case 'i':
			f = PatternCaseInsensitive
		case 'm':
			f = PatternMultiline
		case 's':
			f = PatternDotall
		case 'd':
			f = PatternUnixLines
		case 'u':
			f = PatternUnicodeCase
		case 'c':
			panic(&rxUnsupported{rxWhyCanon})
		case 'x':
			f = PatternComments
		case 'U':
			f = PatternUnicodeClass | PatternUnicodeCase
		case '-':
			if !on {
				p.failHere("Unknown inline modifier")
			}
			on = false
			continue
		case ')':
			return nil
		case ':':
			body := p.expr()
			if !p.more() || p.cps[p.cursor] != ')' {
				p.fail("Unclosed group", len(p.cps))
			}
			p.cursor++
			p.flags = saved
			if body.kind == rxLitK || body.kind == rxDotK || body.kind == rxSetK {
				return &rxNode{kind: rxCatK, kids: []*rxNode{body}}
			}
			return body
		default:
			p.failHere("Unknown inline modifier")
		}
		if on {
			p.flags |= f
		} else {
			p.flags &^= f
		}
	}
}
