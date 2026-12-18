// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// Escapes and character classes (see regex_class.go for provenance).

func (p *rxParser) read() rune {
	c := p.at(p.cursor)
	p.cursor++
	return c
}

func rxIsHex(c rune) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func rxHexVal(c rune) rune {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}

func rxIsOctal(c rune) bool { return c >= '0' && c <= '7' }

func rxIsAlpha(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// rxRemoveQuoting replaces each \Q...\E with the characters it quotes,
// each non-alphanumeric ASCII one escaped by a backslash. Error indexes
// are positions in this normalised pattern.
func rxRemoveQuoting(cps []rune) []rune {
	has := false
	for i := 0; i+1 < len(cps); i++ {
		if cps[i] == '\\' && cps[i+1] == 'Q' {
			has = true
			break
		}
	}
	if !has {
		return cps
	}
	out := make([]rune, 0, len(cps)*2)
	for i := 0; i < len(cps); i++ {
		c := cps[i]
		if c != '\\' || i+1 >= len(cps) {
			out = append(out, c)
			continue
		}
		if cps[i+1] != 'Q' {
			out = append(out, c, cps[i+1])
			i++
			continue
		}
		i += 2
		for ; i < len(cps); i++ {
			q := cps[i]
			if q == '\\' && i+1 < len(cps) && cps[i+1] == 'E' {
				i++
				break
			}
			if q < 0x80 && !(q >= 'a' && q <= 'z' || q >= 'A' && q <= 'Z' || q >= '0' && q <= '9') {
				out = append(out, '\\')
			}
			out = append(out, q)
		}
	}
	return out
}

// octal reads the digits of \0n, \0nn or \0mnn (m up to 3).
func (p *rxParser) octal() rune {
	n := p.read()
	if rxIsOctal(n) {
		m := p.at(p.cursor)
		if rxIsOctal(m) {
			p.cursor++
			o := p.at(p.cursor)
			if n <= '3' && rxIsOctal(o) {
				p.cursor++
				return (n-'0')<<6 + (m-'0')<<3 + (o - '0')
			}
			return (n-'0')<<3 + (m - '0')
		}
		return n - '0'
	}
	p.failHere("Illegal octal escape sequence")
	return 0
}

func (p *rxParser) hexEscape() rune {
	n := p.read()
	if rxIsHex(n) {
		m := p.read()
		if rxIsHex(m) {
			return rxHexVal(n)*16 + rxHexVal(m)
		}
	} else if n == '{' && rxIsHex(p.at(p.cursor)) {
		var ch rune
		for {
			n = p.read()
			if !rxIsHex(n) {
				break
			}
			ch = ch<<4 + rxHexVal(n)
			if ch > 0x10FFFF {
				p.failHere("Hexadecimal codepoint is too big")
			}
		}
		if n != '}' {
			p.failHere("Unclosed hexadecimal escape sequence")
		}
		return ch
	}
	p.failHere("Illegal hexadecimal escape sequence")
	return 0
}

func (p *rxParser) unicodeUnit() rune {
	var v rune
	for i := 0; i < 4; i++ {
		c := p.read()
		if !rxIsHex(c) {
			p.failHere("Illegal Unicode escape sequence")
		}
		v = v<<4 + rxHexVal(c)
	}
	return v
}

func (p *rxParser) unicodeEscape() rune {
	n := p.unicodeUnit()
	if n >= 0xD800 && n < 0xDC00 {
		save := p.cursor
		if p.read() == '\\' && p.read() == 'u' {
			n2 := p.unicodeUnit()
			if n2 >= 0xDC00 && n2 <= 0xDFFF {
				return (n-0xD800)<<10 + (n2 - 0xDC00) + 0x10000
			}
		}
		p.cursor = save
	}
	return n
}

// charEscape reads the character an escape stands for. The cursor is on
// the character after the backslash. ok is false for an alphabetic
// escape that names nothing.
func (p *rxParser) charEscape(inClass bool) (rune, bool) {
	c := p.read()
	switch c {
	case '0':
		return p.octal(), true
	case 't':
		return '\t', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 'f':
		return '\f', true
	case 'a':
		return 7, true
	case 'e':
		return 27, true
	case 'x':
		return p.hexEscape(), true
	case 'u':
		return p.unicodeEscape(), true
	case 'c':
		if !p.more() {
			p.failHere("Illegal control escape sequence")
		}
		return p.read() ^ 64, true
	}
	if rxIsAlpha(c) || c >= '0' && c <= '9' {
		return 0, false
	}
	return c, true
}

// predefined handles the escapes that stand for a class: \d \D \s \S \w
// \W \h \H \v \V \p \P. c has been read.
func (p *rxParser) predefined(c rune) rxPred {
	ucc := p.has(PatternUnicodeClass)
	switch c {
	case 'd':
		if ucc {
			p.supp = true
			return rxDigitU
		}
		return rxSetOf('0', '9')
	case 'D':
		p.supp = true
		return rxNot(p.predefinedOf('d'))
	case 's':
		if ucc {
			p.supp = true
			return rxWhiteSpace
		}
		return rxSetOf(' ', ' ', '\t', '\r')
	case 'S':
		p.supp = true
		return rxNot(p.predefinedOf('s'))
	case 'w':
		if ucc {
			p.supp = true
			return rxWordU
		}
		return rxIsASCIIWord
	case 'W':
		p.supp = true
		return rxNot(p.predefinedOf('w'))
	case 'h':
		return rxHorizSpace
	case 'H':
		p.supp = true
		return rxNot(rxHorizSpace)
	case 'v':
		return rxVertSpace
	case 'V':
		p.supp = true
		return rxNot(rxVertSpace)
	case 'p':
		return p.property(false)
	case 'P':
		return p.property(true)
	}
	return nil
}

func (p *rxParser) predefinedOf(c rune) rxPred { return p.predefined(c) }

var (
	rxHorizSpace = rxSetOf(' ', ' ', '\t', '\t', 0xA0, 0xA0, 0x1680, 0x1680, 0x180E, 0x180E, 0x2000, 0x200A, 0x202F, 0x202F, 0x205F, 0x205F, 0x3000, 0x3000)
	rxVertSpace  = rxSetOf('\n', '\r', 0x85, 0x85, 0x2028, 0x2029)
)

// property reads what follows \p or \P.
func (p *rxParser) property(negate bool) rxPred {
	var name string
	c := p.read()
	if c == '{' {
		start := p.cursor
		for p.more() && p.cps[p.cursor] != '}' {
			p.cursor++
		}
		if !p.more() {
			p.cursor = len(p.cps) + 1
			p.failHere("Unclosed character family")
		}
		name = string(p.cps[start:p.cursor])
		p.cursor++
		if name == "" {
			p.failHere("Empty character family")
		}
	} else {
		name = string(c)
	}
	var pred rxPred
	var ok bool
	if eq := indexRune(name, '='); eq >= 0 {
		key, val := name[:eq], name[eq+1:]
		pred, ok = rxKeyValue(key, val)
		if !ok {
			p.failHere("Unknown Unicode property {name=<" + key + ">, value=<" + val + ">}")
		}
	} else {
		pred, ok = rxProperty(name, p.has(PatternUnicodeClass))
		if !ok {
			p.failHere("Unknown character property name {" + name + "}")
		}
	}
	pred = p.caseProperty(name, pred)
	// Only a property that is plain ASCII keeps a search from starting in
	// the middle of a surrogate pair.
	if negate || !rxASCIIProperty(name, p.has(PatternUnicodeClass)) {
		p.supp = true
	}
	if negate {
		return rxNot(pred)
	}
	return pred
}

func rxASCIIProperty(name string, ucc bool) bool {
	if name == "ASCII" || name == "IsASCII" {
		return true
	}
	if ucc {
		return false
	}
	if _, ok := rxPosixASCII[name]; ok {
		return true
	}
	if strings.HasPrefix(name, "Is") {
		_, ok := rxPosixASCII[name[2:]]
		return ok
	}
	return false
}

func indexRune(s string, r rune) int {
	for i, c := range s {
		if c == r {
			return i
		}
	}
	return -1
}

// Case-insensitive matching widens the properties that name one case:
// they come to mean "cased" (any of the three). Which cased set depends on
// how the property is defined: by general category, by the Unicode
// property, or (the POSIX Upper and Lower) by ASCII unless the pattern
// uses Unicode classes.
const (
	caseNone = iota
	caseCategory
	caseProp
	casePosix
)

func rxCaseKind(name string) int {
	if eq := indexRune(name, '='); eq >= 0 {
		switch strings.ToLower(name[:eq]) {
		case "gc", "general_category":
			switch name[eq+1:] {
			case "Lu", "Ll", "Lt":
				return caseCategory
			}
		}
		return caseNone
	}
	if strings.HasPrefix(name, "In") {
		return caseNone
	}
	rest := name
	if strings.HasPrefix(name, "Is") {
		rest = name[2:]
		switch strings.ToUpper(rest) {
		case "UPPERCASE", "LOWERCASE", "TITLECASE", "UPPER", "LOWER":
			return caseProp
		}
	}
	switch rest {
	case "Lu", "Ll", "Lt":
		return caseCategory
	case "javaUpperCase", "javaLowerCase", "javaTitleCase":
		if rest == name {
			return caseProp
		}
	case "Upper", "Lower":
		if rest == name {
			return casePosix
		}
	}
	return caseNone
}

// caseProperty widens the cased properties under CASE_INSENSITIVE.
func (p *rxParser) caseProperty(name string, pred rxPred) rxPred {
	if !p.has(PatternCaseInsensitive) {
		return pred
	}
	switch rxCaseKind(name) {
	case caseCategory:
		return rxOr(rxOr(rxCategoryMust("Lu"), rxCategoryMust("Ll")), rxCategoryMust("Lt"))
	case caseProp:
		return rxCasedProp
	case casePosix:
		if p.has(PatternUnicodeClass) {
			return rxCasedProp
		}
		return func(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
	}
	return pred
}

func rxCategoryMust(n string) rxPred {
	p, _ := rxCategory(n)
	return p
}

// rxCasedProp is the Unicode Uppercase, Lowercase or Titlecase property.
func rxCasedProp(c rune) bool {
	return rxJavaProps["javaUpperCase"](c) || rxJavaProps["javaLowerCase"](c) || rxJavaProps["javaTitleCase"](c)
}

// backref reads the digits after \1..\9: more digits are taken while the
// number stays within the groups opened so far.
func (p *rxParser) backref(first int) *rxNode {
	ref := first
	for {
		c := p.at(p.cursor)
		if c < '0' || c > '9' {
			break
		}
		n := ref*10 + int(c-'0')
		if n > p.ngroups {
			break
		}
		ref = n
		p.cursor++
	}
	p.hasRef = true
	return &rxNode{kind: rxBackrefK, n: ref, fold: p.foldMode()}
}

// escape parses a backslash outside a class.
func (p *rxParser) escape() *rxNode {
	p.cursor++ // '\\'
	if !p.more() {
		p.fail("Unescaped trailing backslash", p.cursor)
	}
	c := p.at(p.cursor)
	switch c {
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		p.cursor++
		return p.backref(int(c - '0'))
	case 'A':
		p.cursor++
		return &rxNode{kind: rxAssertK, n: asBeginInput, flags: p.flags}
	case 'B':
		p.cursor++
		return &rxNode{kind: rxAssertK, n: asNonWordB, flags: p.flags}
	case 'b':
		p.cursor++
		if p.at(p.cursor) == '{' && p.at(p.cursor+1) == 'g' && p.at(p.cursor+2) == '}' {
			panic(&rxUnsupported{rxWhyBoundary})
		}
		return &rxNode{kind: rxAssertK, n: asWordB, flags: p.flags}
	case 'G':
		p.cursor++
		return &rxNode{kind: rxAssertK, n: asLastMatch, flags: p.flags}
	case 'Z':
		p.cursor++
		return &rxNode{kind: rxAssertK, n: asEndInputZ, flags: p.flags}
	case 'z':
		p.cursor++
		return &rxNode{kind: rxAssertK, n: asEndInput, flags: p.flags}
	case 'R':
		p.cursor++
		return &rxNode{kind: rxLineBrK}
	case 'X':
		p.cursor++
		panic(&rxUnsupported{rxWhyGrapheme})
	case 'N':
		p.cursor++
		if p.at(p.cursor) == '{' {
			panic(&rxUnsupported{rxWhyName})
		}
		p.failHere("Illegal/unsupported escape sequence")
	case 'k':
		p.cursor++
		if p.at(p.cursor) != '<' {
			p.failHere("\\k is not followed by '<' for named capturing group")
		}
		p.cursor++
		name := p.groupName()
		idx, ok := p.names[name]
		if !ok {
			p.failHere("named capturing group <" + name + "> does not exist")
		}
		p.hasRef = true
		return &rxNode{kind: rxBackrefK, n: idx, fold: p.foldMode()}
	}
	save := p.cursor
	p.cursor++
	if pr := p.predefined(c); pr != nil {
		return &rxNode{kind: rxSetK, pred: pr}
	}
	p.cursor = save
	cp, ok := p.charEscape(false)
	if !ok {
		p.failHere("Illegal/unsupported escape sequence")
	}
	return p.litNode(cp)
}

func (p *rxParser) litNode(cp rune) *rxNode {
	p.noteLit(cp)
	return &rxNode{kind: rxLitK, cp: cp, fold: p.foldMode()}
}

// class parses a bracketed class; the cursor is past '['.
func (p *rxParser) class() *rxNode {
	return &rxNode{kind: rxSetK, pred: p.classBody()}
}

func (p *rxParser) classFail() {
	p.fail("Unclosed character class", len(p.cps)-1)
}

// classBody parses the inside of a class up to and including ']'.
func (p *rxParser) classBody() rxPred {
	neg := false
	if p.at(p.cursor) == '^' && p.more() {
		neg = true
		p.supp = true
		p.cursor++
	}
	var operands []rxPred
	var cur []rxPred
	flush := func() {
		if len(cur) > 0 {
			operands = append(operands, rxOr(cur...))
		}
		cur = nil
	}
	first := true
	for {
		p.skipComments()
		if !p.more() {
			p.classFail()
		}
		c := p.cps[p.cursor]
		if c == ']' && !first {
			p.cursor++
			break
		}
		first = false
		switch {
		case c == '[':
			p.cursor++
			cur = append(cur, p.classBody())
		case c == '&' && p.at(p.cursor+1) == '&':
			p.cursor += 2
			flush()
			// An empty operand is ignored.
		default:
			cur = append(cur, p.classItem())
		}
	}
	flush()
	var pred rxPred
	switch len(operands) {
	case 0:
		p.fail("Bad class syntax", p.cursor-2)
	case 1:
		pred = operands[0]
	default:
		pred = operands[0]
		for _, o := range operands[1:] {
			pred = rxAnd(pred, o)
		}
	}
	if neg {
		return rxNot(pred)
	}
	return pred
}

// classChar reads one character of a class (a literal or an escape that
// stands for one character); pred is non-nil instead for an escape that
// stands for a class.
func (p *rxParser) classChar() (cp rune, pred rxPred) {
	c := p.cps[p.cursor]
	if c != '\\' {
		p.cursor++
		p.noteCP(c)
		return c, nil
	}
	p.cursor++
	if !p.more() {
		p.fail("Unescaped trailing backslash", p.cursor)
	}
	e := p.at(p.cursor)
	p.cursor++
	if pr := p.predefined(e); pr != nil {
		return 0, pr
	}
	p.cursor--
	cp, ok := p.charEscape(true)
	if !ok {
		p.failHere("Illegal/unsupported escape sequence")
	}
	p.noteCP(cp)
	return cp, nil
}

// classItem reads one union member: a character, a range or a class
// escape.
func (p *rxParser) classItem() rxPred {
	lo, pred := p.classChar()
	if pred != nil {
		return pred
	}
	mode := p.foldMode()
	p.skipComments()
	if p.at(p.cursor) == '-' && p.more() {
		next := p.at(p.cursor + 1)
		if p.cursor+1 >= len(p.cps) {
			p.fail("Illegal character range", len(p.cps))
		}
		if next != ']' {
			p.cursor++
			p.skipComments()
			if !p.more() {
				p.fail("Illegal character range", len(p.cps))
			}
			hi, hp := p.classChar()
			if mode != foldNone {
				p.supp = true // a case-insensitive range is no plain BMP set
			}
			if hp != nil {
				p.failHere("Illegal character range")
			}
			if hi < lo {
				p.failHere("Illegal character range")
			}
			return func(d rune) bool { return rxRangeMatch(mode, lo, hi, d) }
		}
	}
	return func(d rune) bool { return rxLitMatch(mode, lo, d) }
}
