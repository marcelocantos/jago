// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "strings"

// Character classes and properties for java.util.regex.
//
// Provenance (clean room, 🎯T36): written from the public Javadoc of
// java.util.regex.Pattern (the construct tables, the "Unicode support"
// equivalences for UNICODE_CHARACTER_CLASS, the property and script and
// block syntax), Unicode Technical Standard #18, and the observable
// behaviour of the JVM recorded by the differential generators
// (testdata/gen/regex and testdata/gen/regexb, whose property digests
// measure every property table). No JDK source and no earlier
// version of this runtime's regex files was read.

// rxPred is a set of code points.
type rxPred func(cp rune) bool

func rxRanges(t [][2]rune) rxPred {
	return func(cp rune) bool { return cp >= 0 && charIs(t, int32(cp)) }
}

func rxTypes(types ...int32) rxPred {
	var mask uint64
	for _, t := range types {
		mask |= 1 << uint(t)
	}
	return func(cp rune) bool {
		if cp < 0 || cp > 0x10FFFF {
			return false
		}
		return mask&(1<<uint(charType(int32(cp)))) != 0
	}
}

func rxNot(p rxPred) rxPred { return func(cp rune) bool { return !p(cp) } }

func rxOr(ps ...rxPred) rxPred {
	return func(cp rune) bool {
		for _, p := range ps {
			if p(cp) {
				return true
			}
		}
		return false
	}
}

func rxAnd(a, b rxPred) rxPred { return func(cp rune) bool { return a(cp) && b(cp) } }

// rxSetOf is the set of the given code points and ranges ([lo, hi] pairs).
func rxSetOf(cps ...rune) rxPred {
	return func(cp rune) bool {
		for i := 0; i+1 < len(cps); i += 2 {
			if cp >= cps[i] && cp <= cps[i+1] {
				return true
			}
		}
		return false
	}
}

// The line terminators: \n, \r, \u0085,   and   (only \n under
// UNIX_LINES).
func rxIsLineTerm(cp rune, unix bool) bool {
	if unix {
		return cp == '\n'
	}
	return cp == '\n' || cp == '\r' || cp == 0x85 || cp == 0x2028 || cp == 0x2029
}

func rxIsASCIIWord(cp rune) bool {
	return cp >= 'a' && cp <= 'z' || cp >= 'A' && cp <= 'Z' || cp >= '0' && cp <= '9' || cp == '_'
}

// The general categories, as java.lang.Character numbers them.
const (
	rxCn = 0
	rxLu = 1
	rxLl = 2
	rxLt = 3
	rxLm = 4
	rxLo = 5
	rxMn = 6
	rxMe = 7
	rxMc = 8
	rxNd = 9
	rxNl = 10
	rxNo = 11
	rxZs = 12
	rxZl = 13
	rxZp = 14
	rxCc = 15
	rxCf = 16
	rxCo = 18
	rxCs = 19
	rxPd = 20
	rxPs = 21
	rxPe = 22
	rxPc = 23
	rxPo = 24
	rxSm = 25
	rxSc = 26
	rxSk = 27
	rxSo = 28
	rxPi = 29
	rxPf = 30
)

var rxCategoryTypes = map[string][]int32{
	"L": {rxLu, rxLl, rxLt, rxLm, rxLo}, "LC": {rxLu, rxLl, rxLt},
	"Lu": {rxLu}, "Ll": {rxLl}, "Lt": {rxLt}, "Lm": {rxLm}, "Lo": {rxLo},
	"M": {rxMn, rxMe, rxMc}, "Mn": {rxMn}, "Me": {rxMe}, "Mc": {rxMc},
	"N": {rxNd, rxNl, rxNo}, "Nd": {rxNd}, "Nl": {rxNl}, "No": {rxNo},
	"P": {rxPd, rxPs, rxPe, rxPc, rxPo, rxPi, rxPf}, "Pd": {rxPd}, "Ps": {rxPs}, "Pe": {rxPe}, "Pc": {rxPc}, "Po": {rxPo}, "Pi": {rxPi}, "Pf": {rxPf},
	"S": {rxSm, rxSc, rxSk, rxSo}, "Sm": {rxSm}, "Sc": {rxSc}, "Sk": {rxSk}, "So": {rxSo},
	"Z": {rxZs, rxZl, rxZp}, "Zs": {rxZs}, "Zl": {rxZl}, "Zp": {rxZp},
	"C": {rxCc, rxCf, rxCo, rxCs, rxCn}, "Cc": {rxCc}, "Cf": {rxCf}, "Co": {rxCo}, "Cs": {rxCs}, "Cn": {rxCn},
}

// Unicode properties that Pattern spells \p{IsName}.
var (
	rxWhiteSpace = rxSetOf(9, 13, 0x20, 0x20, 0x85, 0x85, 0xA0, 0xA0, 0x1680, 0x1680, 0x2000, 0x200A, 0x2028, 0x2029, 0x202F, 0x202F, 0x205F, 0x205F, 0x3000, 0x3000)
	rxHexDigit   = rxSetOf('0', '9', 'A', 'F', 'a', 'f', 0xFF10, 0xFF19, 0xFF21, 0xFF26, 0xFF41, 0xFF46)
	rxJoinCtl    = rxSetOf(0x200C, 0x200D)
	rxDigitU     = rxTypes(rxNd)
	rxAlphabetic = rxRanges(charAlphabetic[:])
	rxLowerU     = rxRanges(charLowerCase[:])
	rxUpperU     = rxRanges(charUpperCase[:])
	rxPunctU     = rxTypes(rxPd, rxPs, rxPe, rxPc, rxPo, rxPi, rxPf)
	rxCntrlU     = rxTypes(rxCc)
	rxNoncharCP  = func(cp rune) bool {
		return cp >= 0xFDD0 && cp <= 0xFDEF || (cp >= 0 && cp <= 0x10FFFF && cp&0xFFFE == 0xFFFE)
	}
)

var rxBinaryProps = map[string]rxPred{
	"ALPHABETIC":              rxAlphabetic,
	"ASSIGNED":                func(cp rune) bool { return cp >= 0 && charType(int32(cp)) != rxCn },
	"CONTROL":                 rxCntrlU,
	"EMOJI":                   rxRanges(charEmoji[:]),
	"EMOJI_PRESENTATION":      rxRanges(charEmojiPresentation[:]),
	"EMOJI_MODIFIER":          rxRanges(charEmojiModifier[:]),
	"EMOJI_MODIFIER_BASE":     rxRanges(charEmojiModifierBase[:]),
	"EMOJI_COMPONENT":         rxRanges(charEmojiComponent[:]),
	"EXTENDED_PICTOGRAPHIC":   rxRanges(charExtendedPictographic[:]),
	"HEXDIGIT":                rxOr(rxDigitU, rxHexDigit),
	"HEX_DIGIT":               rxOr(rxDigitU, rxHexDigit),
	"IDEOGRAPHIC":             rxRanges(charIdeographic[:]),
	"JOINCONTROL":             rxJoinCtl,
	"JOIN_CONTROL":            rxJoinCtl,
	"LETTER":                  rxTypes(rxLu, rxLl, rxLt, rxLm, rxLo),
	"LOWERCASE":               rxLowerU,
	"NONCHARACTERCODEPOINT":   rxNoncharCP,
	"NONCHARACTER_CODE_POINT": rxNoncharCP,
	"TITLECASE":               rxTypes(rxLt),
	"PUNCTUATION":             rxPunctU,
	"UPPERCASE":               rxUpperU,
	"WHITESPACE":              rxWhiteSpace,
	"WHITE_SPACE":             rxWhiteSpace,
	"DIGIT":                   rxDigitU,
	"ALPHA":                   rxAlphabetic,
	"WORD":                    rxWordU,
	"ALNUM":                   rxOr(rxAlphabetic, rxDigitU),
	"BLANK":                   rxBlankU,
	"GRAPH":                   rxGraphU,
	"PRINT":                   rxPrintU,
	"LOWER":                   rxLowerU,
	"UPPER":                   rxUpperU,
	"PUNCT":                   rxPunctU,
	"SPACE":                   rxWhiteSpace,
	"XDIGIT":                  rxOr(rxDigitU, rxHexDigit),
	"CNTRL":                   rxCntrlU,
}

var (
	rxWordU = rxOr(rxAlphabetic, rxTypes(rxMn, rxMe, rxMc, rxNd, rxPc), rxJoinCtl)

	rxGraphU = func(cp rune) bool {
		if cp < 0 || cp > 0x10FFFF {
			return false
		}
		t := charType(int32(cp))
		return !rxWhiteSpace(cp) && t != rxCc && t != rxCs && t != rxCn
	}
	rxBlankU = func(cp rune) bool {
		if !rxWhiteSpace(cp) {
			return false
		}
		switch cp {
		case 0x0A, 0x0B, 0x0C, 0x0D, 0x85, 0x2028, 0x2029:
			return false
		}
		return true
	}
	rxPrintU = func(cp rune) bool {
		return (rxGraphU(cp) || rxBlankU(cp)) && !rxCntrlU(cp)
	}
)

// ASCII POSIX classes: \p{Lower} and the rest, as the Javadoc lists them.
var rxPosixASCII = map[string]rxPred{
	"Lower": func(c rune) bool { return c >= 'a' && c <= 'z' },
	"Upper": func(c rune) bool { return c >= 'A' && c <= 'Z' },
	"ASCII": func(c rune) bool { return c >= 0 && c < 0x80 },
	"Alpha": func(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' },
	"Digit": func(c rune) bool { return c >= '0' && c <= '9' },
	"Alnum": func(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' },
	"Punct": func(c rune) bool {
		return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
	},
	"Graph":  func(c rune) bool { return c >= '!' && c <= '~' },
	"Print":  func(c rune) bool { return c >= ' ' && c <= '~' },
	"Blank":  func(c rune) bool { return c == ' ' || c == '\t' },
	"Cntrl":  func(c rune) bool { return c >= 0 && c < 0x20 || c == 0x7F },
	"XDigit": func(c rune) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' },
	"Space":  func(c rune) bool { return c == ' ' || c >= '\t' && c <= '\r' },
}

// Unicode versions of the POSIX classes under UNICODE_CHARACTER_CLASS.
var rxPosixUnicode = map[string]rxPred{
	"Lower": rxLowerU, "Upper": rxUpperU, "ASCII": rxPosixASCII["ASCII"], "Alpha": rxAlphabetic, "Digit": rxDigitU,
	"Alnum": rxOr(rxAlphabetic, rxDigitU), "Punct": rxPunctU, "Graph": rxGraphU, "Print": rxPrintU, "Blank": rxBlankU,
	"Cntrl": rxCntrlU, "XDigit": rxOr(rxDigitU, rxHexDigit), "Space": rxWhiteSpace,
}

// java.lang.Character's own predicates, spelled \p{javaName}.
var rxJavaProps = map[string]rxPred{
	"javaLowerCase":              rxLowerU,
	"javaUpperCase":              rxUpperU,
	"javaWhitespace":             rxRanges(charWhitespace[:]),
	"javaMirrored":               rxRanges(charMirrored[:]),
	"javaLetter":                 rxTypes(rxLu, rxLl, rxLt, rxLm, rxLo),
	"javaDigit":                  rxDigitU,
	"javaLetterOrDigit":          rxTypes(rxLu, rxLl, rxLt, rxLm, rxLo, rxNd),
	"javaAlphabetic":             rxAlphabetic,
	"javaDefined":                func(cp rune) bool { return cp >= 0 && charType(int32(cp)) != rxCn },
	"javaIdentifierIgnorable":    rxRanges(charIdentifierIgnorable[:]),
	"javaIdeographic":            rxRanges(charIdeographic[:]),
	"javaISOControl":             func(cp rune) bool { return CharacterIsISOControl(int32(cp)) },
	"javaJavaIdentifierPart":     rxRanges(charJavaIdentifierPart[:]),
	"javaJavaIdentifierStart":    rxRanges(charJavaIdentifierStart[:]),
	"javaSpaceChar":              rxRanges(charSpaceChar[:]),
	"javaTitleCase":              rxTypes(rxLt),
	"javaUnicodeIdentifierPart":  rxRanges(charUnicodeIdentifierPart[:]),
	"javaUnicodeIdentifierStart": rxRanges(charUnicodeIdentifierStart[:]),
}

func rxScriptPred(idx int) rxPred {
	return func(cp rune) bool {
		if cp < 0 || cp > 0x10FFFF {
			return false
		}
		return rxRunIndex(scriptRuns[:], int32(cp)) == int32(idx)
	}
}

func rxBlockPred(idx int) rxPred {
	return func(cp rune) bool {
		if cp < 0 || cp > 0x10FFFF {
			return false
		}
		return rxRunIndex(blockRuns[:], int32(cp)) == int32(idx)
	}
}

// rxRunIndex finds the run that holds cp in a table of {first, value}.
func rxRunIndex(runs [][2]int32, cp int32) int32 {
	lo, hi := 0, len(runs)
	for lo < hi {
		m := (lo + hi) / 2
		if runs[m][0] <= cp {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == 0 {
		return -1
	}
	return runs[lo-1][1]
}

var rxScriptByName = func() map[string]int {
	m := map[string]int{}
	for i, n := range unicodeScripts {
		m[n] = i
	}
	return m
}()

// rxScript is Character.UnicodeScript.forName: upper-cased, an alias or
// a constant name.
func rxScript(name string) (rxPred, bool) {
	up := strings.ToUpper(name)
	if i, ok := scriptAliases[up]; ok {
		return rxScriptPred(i), true
	}
	if i, ok := rxScriptByName[up]; ok {
		return rxScriptPred(i), true
	}
	return nil, false
}

func rxBlock(name string) (rxPred, bool) {
	if i, ok := blockNames[strings.ToUpper(name)]; ok {
		return rxBlockPred(i), true
	}
	return nil, false
}

func rxCategory(name string) (rxPred, bool) {
	if ts, ok := rxCategoryTypes[name]; ok {
		return rxTypes(ts...), true
	}
	return nil, false
}

// rxProperty resolves the name inside \p{...} (without '=') as a class
// of code points: the second result is false for an unknown name.
func rxProperty(name string, ucc bool) (rxPred, bool) {
	switch {
	case strings.HasPrefix(name, "In"):
		return rxBlock(name[2:])
	case strings.HasPrefix(name, "Is"):
		rest := name[2:]
		if p, ok := rxBinaryProps[strings.ToUpper(rest)]; ok {
			return p, true
		}
		if p, ok := rxCategory(rest); ok {
			return p, true
		}
		if p, ok := rxPosixASCII[rest]; ok {
			if ucc {
				return rxPosixUnicode[rest], true
			}
			return p, true
		}
		return rxScript(rest)
	}
	if p, ok := rxCategory(name); ok {
		return p, true
	}
	if p, ok := rxPosixASCII[name]; ok {
		if ucc {
			return rxPosixUnicode[name], true
		}
		return p, true
	}
	p, ok := rxJavaProps[name]
	return p, ok
}

// rxKeyValue resolves \p{key=value}.
func rxKeyValue(key, val string) (rxPred, bool) {
	switch strings.ToLower(key) {
	case "sc", "script":
		return rxScript(val)
	case "blk", "block":
		return rxBlock(val)
	case "gc", "general_category":
		return rxCategory(val)
	}
	return nil, false
}

// Case folding: ASCII-only (CASE_INSENSITIVE) or Unicode (UNICODE_CASE).
func rxFoldASCII(c rune) rune {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

func rxFoldUnicode(c rune) rune { return toLowerRune(toUpperRune(c)) }

// Fold modes of a literal or class.
const (
	foldNone = iota
	foldASCII
	foldUnicode
)

func rxFoldOf(mode int, c rune) rune {
	switch mode {
	case foldASCII:
		return rxFoldASCII(c)
	case foldUnicode:
		return rxFoldUnicode(c)
	}
	return c
}

// rxLitMatch is whether input code point d matches the literal c in mode.
func rxLitMatch(mode int, c, d rune) bool {
	if c == d {
		return true
	}
	switch mode {
	case foldASCII:
		return d < 0x80 && c < 0x80 && rxFoldASCII(c) == rxFoldASCII(d)
	case foldUnicode:
		f := rxFoldUnicode(c)
		return d == f || rxFoldUnicode(d) == f
	}
	return false
}

func rxRangeMatch(mode int, lo, hi, d rune) bool {
	if d >= lo && d <= hi {
		return true
	}
	switch mode {
	case foldASCII:
		if d < 0x80 {
			u := d
			if d >= 'a' && d <= 'z' {
				u = d - 32
			}
			l := rxFoldASCII(d)
			return u >= lo && u <= hi || l >= lo && l <= hi
		}
	case foldUnicode:
		u := toUpperRune(d)
		if u >= lo && u <= hi {
			return true
		}
		l := toLowerRune(u)
		return l >= lo && l <= hi
	}
	return false
}

// Helpers shared with nfc.go and uri.go.

// cpAt is the code point at unit index i of a UTF-16 slice.
func cpAt(a []uint16, i int) int {
	u := a[i]
	if rxIsHigh(u) && i+1 < len(a) && rxIsLow(a[i+1]) {
		return (int(u)-0xD800)<<10 + (int(a[i+1]) - 0xDC00) + 0x10000
	}
	return int(u)
}

// charCount is the number of UTF-16 units of a code point.
func charCount(cp int) int {
	if cp >= 0x10000 {
		return 2
	}
	return 1
}

func jIsSpaceChar(ch int) bool { return charIs(charSpaceChar[:], int32(ch)) }

func jIsISOControl(ch int) bool { return ch <= 0x9F && (ch >= 0x7F || ch>>5 == 0) && ch >= 0 }
