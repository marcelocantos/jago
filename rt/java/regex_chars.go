// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "sort"

// The character predicates of java.util.regex (Pattern.CharPredicate,
// CharPredicates, ASCII), ported from JDK 21. The java.lang.Character
// answers they read are the JDK's own tables (chardata_data.go,
// regex_data.go, unicase), not Go's unicode package.

// rxPred is Pattern.CharPredicate; bmp marks a BmpCharPredicate, which
// decides whether a class needs the supplementary-aware nodes.
type rxPred struct {
	is  func(ch int) bool
	bmp bool
}

func bmpPred(f func(int) bool) *rxPred { return &rxPred{is: f, bmp: true} }
func cpPred(f func(int) bool) *rxPred  { return &rxPred{is: f} }

// and, union and negate follow CharPredicate's and BmpCharPredicate's
// default methods: the result is a BmpCharPredicate only when every
// operand is and the receiver is.
func (p *rxPred) and(q *rxPred) *rxPred {
	a, b := p.is, q.is
	return &rxPred{is: func(ch int) bool { return a(ch) && b(ch) }, bmp: p.bmp && q.bmp}
}

func (p *rxPred) union(q *rxPred) *rxPred {
	a, b := p.is, q.is
	return &rxPred{is: func(ch int) bool { return a(ch) || b(ch) }, bmp: p.bmp && q.bmp}
}

func (p *rxPred) union2(q, r *rxPred) *rxPred {
	a, b, c := p.is, q.is, r.is
	return &rxPred{is: func(ch int) bool { return a(ch) || b(ch) || c(ch) }, bmp: p.bmp && q.bmp && r.bmp}
}

func (p *rxPred) negate() *rxPred {
	a := p.is
	return cpPred(func(ch int) bool { return !a(ch) })
}

// Character's general categories (Character.getType).
const (
	cUnassigned              = 0
	cUppercaseLetter         = 1
	cLowercaseLetter         = 2
	cTitlecaseLetter         = 3
	cModifierLetter          = 4
	cOtherLetter             = 5
	cNonSpacingMark          = 6
	cEnclosingMark           = 7
	cCombiningSpacingMark    = 8
	cDecimalDigitNumber      = 9
	cLetterNumber            = 10
	cOtherNumber             = 11
	cSpaceSeparator          = 12
	cLineSeparator           = 13
	cParagraphSeparator      = 14
	cControl                 = 15
	cFormat                  = 16
	cPrivateUse              = 18
	cSurrogate               = 19
	cDashPunctuation         = 20
	cStartPunctuation        = 21
	cEndPunctuation          = 22
	cConnectorPunctuation    = 23
	cOtherPunctuation        = 24
	cMathSymbol              = 25
	cCurrencySymbol          = 26
	cModifierSymbol          = 27
	cOtherSymbol             = 28
	cInitialQuotePunctuation = 29
	cFinalQuotePunctuation   = 30
)

func jType(ch int) int { return int(charType(int32(ch))) }

func jIsLetter(ch int) bool        { return charIsLetter(int32(ch)) }
func jIsDigit(ch int) bool         { return charIsDigit(int32(ch)) }
func jIsLetterOrDigit(ch int) bool { return jIsLetter(ch) || jIsDigit(ch) }
func jIsAlphabetic(ch int) bool    { return CharacterIsAlphabetic(int32(ch)) }
func jIsIdeographic(ch int) bool   { return charIs(charIdeographic[:], int32(ch)) }
func jIsLowerCase(ch int) bool     { return charIs(charLowerCase[:], int32(ch)) }
func jIsUpperCase(ch int) bool     { return charIs(charUpperCase[:], int32(ch)) }
func jIsTitleCase(ch int) bool     { return jType(ch) == cTitlecaseLetter }
func jIsDefined(ch int) bool       { return jType(ch) != cUnassigned }
func jIsSpaceChar(ch int) bool     { return charIs(charSpaceChar[:], int32(ch)) }
func jIsWhitespace(ch int) bool    { return charIs(charWhitespace[:], int32(ch)) }
func jIsMirrored(ch int) bool      { return charIs(charMirrored[:], int32(ch)) }
func jIsISOControl(ch int) bool    { return ch <= 0x9F && (ch >= 0x7F || ch>>5 == 0) && ch >= 0 }
func jToUpper(ch int) int          { return int(toUpperRune(rune(ch))) }
func jToLower(ch int) int          { return int(toLowerRune(rune(ch))) }

func typeMask(mask int) *rxPred {
	return cpPred(func(ch int) bool { return mask&(1<<jType(ch)) != 0 })
}

func rxRange(lower, upper int) *rxPred {
	return bmpPred(func(ch int) bool { return lower <= ch && ch <= upper })
}

func rxCtype(t int) *rxPred {
	return bmpPred(func(ch int) bool { return ch < 128 && asciiIsType(ch, t) })
}

// CharPredicates.
func rxALPHABETIC() *rxPred { return cpPred(jIsAlphabetic) }
func rxDIGIT() *rxPred      { return cpPred(jIsDigit) }
func rxLETTER() *rxPred     { return cpPred(jIsLetter) }
func rxIDEOGRAPHIC() *rxPred {
	return cpPred(jIsIdeographic)
}
func rxLOWERCASE() *rxPred { return cpPred(jIsLowerCase) }
func rxUPPERCASE() *rxPred { return cpPred(jIsUpperCase) }
func rxTITLECASE() *rxPred { return cpPred(jIsTitleCase) }
func rxWHITE_SPACE() *rxPred {
	return cpPred(func(ch int) bool {
		return ((1<<cSpaceSeparator|1<<cLineSeparator|1<<cParagraphSeparator)>>jType(ch))&1 != 0 ||
			(ch >= 0x9 && ch <= 0xd) || ch == 0x85
	})
}
func rxCONTROL() *rxPred { return cpPred(func(ch int) bool { return jType(ch) == cControl }) }
func rxPUNCTUATION() *rxPred {
	return cpPred(func(ch int) bool {
		return ((1<<cConnectorPunctuation|1<<cDashPunctuation|1<<cStartPunctuation|1<<cEndPunctuation|
			1<<cOtherPunctuation|1<<cInitialQuotePunctuation|1<<cFinalQuotePunctuation)>>jType(ch))&1 != 0
	})
}
func rxHEX_DIGIT() *rxPred {
	return rxDIGIT().union(cpPred(func(ch int) bool {
		return (ch >= 0x30 && ch <= 0x39) || (ch >= 0x41 && ch <= 0x46) || (ch >= 0x61 && ch <= 0x66) ||
			(ch >= 0xFF10 && ch <= 0xFF19) || (ch >= 0xFF21 && ch <= 0xFF26) || (ch >= 0xFF41 && ch <= 0xFF46)
	}))
}
func rxASSIGNED() *rxPred { return cpPred(func(ch int) bool { return jType(ch) != cUnassigned }) }
func rxNONCHARACTER_CODE_POINT() *rxPred {
	return cpPred(func(ch int) bool { return ch&0xfffe == 0xfffe || (ch >= 0xfdd0 && ch <= 0xfdef) })
}
func rxALNUM() *rxPred { return rxALPHABETIC().union(rxDIGIT()) }
func rxBLANK() *rxPred {
	return cpPred(func(ch int) bool { return jType(ch) == cSpaceSeparator || ch == 0x9 })
}
func rxGRAPH() *rxPred {
	return cpPred(func(ch int) bool {
		return ((1<<cSpaceSeparator|1<<cLineSeparator|1<<cParagraphSeparator|1<<cControl|1<<cSurrogate|1<<cUnassigned)>>jType(ch))&1 == 0
	})
}
func rxPRINT() *rxPred { return rxGRAPH().union(rxBLANK()).and(rxCONTROL().negate()) }
func rxJOIN_CONTROL() *rxPred {
	return cpPred(func(ch int) bool { return ch == 0x200C || ch == 0x200D })
}
func rxWORD() *rxPred {
	return rxALPHABETIC().union2(cpPred(func(ch int) bool {
		return ((1<<cNonSpacingMark|1<<cEnclosingMark|1<<cCombiningSpacingMark|1<<cDecimalDigitNumber|1<<cConnectorPunctuation)>>jType(ch))&1 != 0
	}), rxJOIN_CONTROL())
}
func rxASCII_DIGIT() *rxPred {
	return bmpPred(func(ch int) bool { return ch < 128 && asciiIsDigit(ch) })
}
func rxASCII_WORD() *rxPred { return bmpPred(func(ch int) bool { return ch < 128 && asciiIsWord(ch) }) }
func rxASCII_SPACE() *rxPred {
	return bmpPred(func(ch int) bool { return ch < 128 && asciiIsSpace(ch) })
}

func tableIs(t [][2]rune) func(int) bool {
	return func(ch int) bool { return charIs(t, int32(ch)) }
}

func rxPosixPredicate(name string, caseIns bool) *rxPred {
	switch name {
	case "ALPHA":
		return rxALPHABETIC()
	case "LOWER":
		if caseIns {
			return rxLOWERCASE().union2(rxUPPERCASE(), rxTITLECASE())
		}
		return rxLOWERCASE()
	case "UPPER":
		if caseIns {
			return rxUPPERCASE().union2(rxLOWERCASE(), rxTITLECASE())
		}
		return rxUPPERCASE()
	case "SPACE":
		return rxWHITE_SPACE()
	case "PUNCT":
		return rxPUNCTUATION()
	case "XDIGIT":
		return rxHEX_DIGIT()
	case "ALNUM":
		return rxALNUM()
	case "CNTRL":
		return rxCONTROL()
	case "DIGIT":
		return rxDIGIT()
	case "BLANK":
		return rxBLANK()
	case "GRAPH":
		return rxGRAPH()
	case "PRINT":
		return rxPRINT()
	}
	return nil
}

func rxUnicodePredicate(name string, caseIns bool) *rxPred {
	switch name {
	case "ALPHABETIC":
		return rxALPHABETIC()
	case "ASSIGNED":
		return rxASSIGNED()
	case "CONTROL":
		return rxCONTROL()
	case "EMOJI":
		return cpPred(tableIs(charEmoji[:]))
	case "EMOJI_PRESENTATION":
		return cpPred(tableIs(charEmojiPresentation[:]))
	case "EMOJI_MODIFIER":
		return cpPred(tableIs(charEmojiModifier[:]))
	case "EMOJI_MODIFIER_BASE":
		return cpPred(tableIs(charEmojiModifierBase[:]))
	case "EMOJI_COMPONENT":
		return cpPred(tableIs(charEmojiComponent[:]))
	case "EXTENDED_PICTOGRAPHIC":
		return cpPred(tableIs(charExtendedPictographic[:]))
	case "HEXDIGIT", "HEX_DIGIT":
		return rxHEX_DIGIT()
	case "IDEOGRAPHIC":
		return rxIDEOGRAPHIC()
	case "JOINCONTROL", "JOIN_CONTROL":
		return rxJOIN_CONTROL()
	case "LETTER":
		return rxLETTER()
	case "LOWERCASE":
		if caseIns {
			return rxLOWERCASE().union2(rxUPPERCASE(), rxTITLECASE())
		}
		return rxLOWERCASE()
	case "NONCHARACTERCODEPOINT", "NONCHARACTER_CODE_POINT":
		return rxNONCHARACTER_CODE_POINT()
	case "TITLECASE":
		if caseIns {
			return rxTITLECASE().union2(rxLOWERCASE(), rxUPPERCASE())
		}
		return rxTITLECASE()
	case "PUNCTUATION":
		return rxPUNCTUATION()
	case "UPPERCASE":
		if caseIns {
			return rxUPPERCASE().union2(rxLOWERCASE(), rxTITLECASE())
		}
		return rxUPPERCASE()
	case "WHITESPACE", "WHITE_SPACE":
		return rxWHITE_SPACE()
	case "WORD":
		return rxWORD()
	}
	return nil
}

func rxForUnicodeProperty(name string, caseIns bool) *rxPred {
	name = StringToUpperCase(name)
	if p := rxUnicodePredicate(name, caseIns); p != nil {
		return p
	}
	return rxPosixPredicate(name, caseIns)
}

func rxForPOSIXName(name string, caseIns bool) *rxPred {
	return rxPosixPredicate(StringToUpperCase(name), caseIns)
}

// scriptOf is Character.UnicodeScript.of, as an index in unicodeScripts.
func scriptOf(ch int) int32 {
	i := sort.Search(len(scriptRuns), func(i int) bool { return scriptRuns[i][0] > int32(ch) }) - 1
	return scriptRuns[i][1]
}

func blockOf(ch int) int32 {
	i := sort.Search(len(blockRuns), func(i int) bool { return blockRuns[i][0] > int32(ch) }) - 1
	return blockRuns[i][1]
}

func rxForUnicodeScript(name string) *rxPred {
	name = StringToUpperCase(name)
	s, ok := scriptAliases[name]
	if !ok {
		s = -1
		for i, n := range unicodeScripts {
			if n == name {
				s = i
			}
		}
		if s < 0 {
			return nil
		}
	}
	return cpPred(func(ch int) bool { return scriptOf(ch) == int32(s) })
}

func rxForUnicodeBlock(name string) *rxPred {
	b, ok := blockNames[StringToUpperCase(name)]
	if !ok {
		return nil
	}
	return cpPred(func(ch int) bool { return blockOf(ch) == int32(b) })
}

func rxForProperty(name string, caseIns bool) *rxPred {
	cased := 1<<cLowercaseLetter | 1<<cUppercaseLetter | 1<<cTitlecaseLetter
	switch name {
	case "Cn":
		return typeMask(1 << cUnassigned)
	case "Lu":
		if caseIns {
			return typeMask(cased)
		}
		return typeMask(1 << cUppercaseLetter)
	case "Ll":
		if caseIns {
			return typeMask(cased)
		}
		return typeMask(1 << cLowercaseLetter)
	case "Lt":
		if caseIns {
			return typeMask(cased)
		}
		return typeMask(1 << cTitlecaseLetter)
	case "Lm":
		return typeMask(1 << cModifierLetter)
	case "Lo":
		return typeMask(1 << cOtherLetter)
	case "Mn":
		return typeMask(1 << cNonSpacingMark)
	case "Me":
		return typeMask(1 << cEnclosingMark)
	case "Mc":
		return typeMask(1 << cCombiningSpacingMark)
	case "Nd":
		return typeMask(1 << cDecimalDigitNumber)
	case "Nl":
		return typeMask(1 << cLetterNumber)
	case "No":
		return typeMask(1 << cOtherNumber)
	case "Zs":
		return typeMask(1 << cSpaceSeparator)
	case "Zl":
		return typeMask(1 << cLineSeparator)
	case "Zp":
		return typeMask(1 << cParagraphSeparator)
	case "Cc":
		return typeMask(1 << cControl)
	case "Cf":
		return typeMask(1 << cFormat)
	case "Co":
		return typeMask(1 << cPrivateUse)
	case "Cs":
		return typeMask(1 << cSurrogate)
	case "Pd":
		return typeMask(1 << cDashPunctuation)
	case "Ps":
		return typeMask(1 << cStartPunctuation)
	case "Pe":
		return typeMask(1 << cEndPunctuation)
	case "Pc":
		return typeMask(1 << cConnectorPunctuation)
	case "Po":
		return typeMask(1 << cOtherPunctuation)
	case "Sm":
		return typeMask(1 << cMathSymbol)
	case "Sc":
		return typeMask(1 << cCurrencySymbol)
	case "Sk":
		return typeMask(1 << cModifierSymbol)
	case "So":
		return typeMask(1 << cOtherSymbol)
	case "Pi":
		return typeMask(1 << cInitialQuotePunctuation)
	case "Pf":
		return typeMask(1 << cFinalQuotePunctuation)
	case "L":
		return typeMask(cased | 1<<cModifierLetter | 1<<cOtherLetter)
	case "M":
		return typeMask(1<<cNonSpacingMark | 1<<cEnclosingMark | 1<<cCombiningSpacingMark)
	case "N":
		return typeMask(1<<cDecimalDigitNumber | 1<<cLetterNumber | 1<<cOtherNumber)
	case "Z":
		return typeMask(1<<cSpaceSeparator | 1<<cLineSeparator | 1<<cParagraphSeparator)
	case "C":
		return typeMask(1<<cControl | 1<<cFormat | 1<<cPrivateUse | 1<<cSurrogate | 1<<cUnassigned)
	case "P":
		return typeMask(1<<cDashPunctuation | 1<<cStartPunctuation | 1<<cEndPunctuation | 1<<cConnectorPunctuation |
			1<<cOtherPunctuation | 1<<cInitialQuotePunctuation | 1<<cFinalQuotePunctuation)
	case "S":
		return typeMask(1<<cMathSymbol | 1<<cCurrencySymbol | 1<<cModifierSymbol | 1<<cOtherSymbol)
	case "LC":
		return typeMask(cased)
	case "LD":
		return typeMask(cased | 1<<cModifierLetter | 1<<cOtherLetter | 1<<cDecimalDigitNumber)
	case "L1":
		return rxRange(0x00, 0xFF)
	case "all":
		return rxALL()
	case "ASCII":
		return rxRange(0x00, 0x7F)
	case "Alnum":
		return rxCtype(asciiALNUM)
	case "Alpha":
		return rxCtype(asciiALPHA)
	case "Blank":
		return rxCtype(asciiBLANK)
	case "Cntrl":
		return rxCtype(asciiCNTRL)
	case "Digit":
		return rxRange('0', '9')
	case "Graph":
		return rxCtype(asciiGRAPH)
	case "Lower":
		if caseIns {
			return rxCtype(asciiALPHA)
		}
		return rxRange('a', 'z')
	case "Print":
		return rxRange(0x20, 0x7E)
	case "Punct":
		return rxCtype(asciiPUNCT)
	case "Space":
		return rxCtype(asciiSPACE)
	case "Upper":
		if caseIns {
			return rxCtype(asciiALPHA)
		}
		return rxRange('A', 'Z')
	case "XDigit":
		return rxCtype(asciiXDIGIT)
	case "javaLowerCase":
		if caseIns {
			return cpPred(func(c int) bool { return jIsLowerCase(c) || jIsUpperCase(c) || jIsTitleCase(c) })
		}
		return cpPred(jIsLowerCase)
	case "javaUpperCase":
		if caseIns {
			return cpPred(func(c int) bool { return jIsUpperCase(c) || jIsLowerCase(c) || jIsTitleCase(c) })
		}
		return cpPred(jIsUpperCase)
	case "javaAlphabetic":
		return cpPred(jIsAlphabetic)
	case "javaIdeographic":
		return cpPred(jIsIdeographic)
	case "javaTitleCase":
		if caseIns {
			return cpPred(func(c int) bool { return jIsTitleCase(c) || jIsLowerCase(c) || jIsUpperCase(c) })
		}
		return cpPred(jIsTitleCase)
	case "javaDigit":
		return cpPred(jIsDigit)
	case "javaDefined":
		return cpPred(jIsDefined)
	case "javaLetter":
		return cpPred(jIsLetter)
	case "javaLetterOrDigit":
		return cpPred(jIsLetterOrDigit)
	case "javaJavaIdentifierStart":
		return cpPred(tableIs(charJavaIdentifierStart[:]))
	case "javaJavaIdentifierPart":
		return cpPred(tableIs(charJavaIdentifierPart[:]))
	case "javaUnicodeIdentifierStart":
		return cpPred(tableIs(charUnicodeIdentifierStart[:]))
	case "javaUnicodeIdentifierPart":
		return cpPred(tableIs(charUnicodeIdentifierPart[:]))
	case "javaIdentifierIgnorable":
		return cpPred(tableIs(charIdentifierIgnorable[:]))
	case "javaSpaceChar":
		return cpPred(jIsSpaceChar)
	case "javaWhitespace":
		return cpPred(jIsWhitespace)
	case "javaISOControl":
		return cpPred(jIsISOControl)
	case "javaMirrored":
		return cpPred(jIsMirrored)
	}
	return nil
}

// Pattern's own predicates.
func rxVertWS() *rxPred {
	return bmpPred(func(cp int) bool { return (cp >= 0x0A && cp <= 0x0D) || cp == 0x85 || cp == 0x2028 || cp == 0x2029 })
}

func rxHorizWS() *rxPred {
	return bmpPred(func(cp int) bool {
		return cp == 0x09 || cp == 0x20 || cp == 0xa0 || cp == 0x1680 || cp == 0x180e || cp >= 0x2000 && cp <= 0x200a ||
			cp == 0x202f || cp == 0x205f || cp == 0x3000
	})
}

func rxALL() *rxPred { return cpPred(func(int) bool { return true }) }
func rxDOT() *rxPred {
	return cpPred(func(ch int) bool { return ch != '\n' && ch != '\r' && ch|1 != 0x2029 && ch != 0x85 })
}
func rxUNIXDOT() *rxPred      { return cpPred(func(ch int) bool { return ch != '\n' }) }
func rxSingleS(c int) *rxPred { return cpPred(func(ch int) bool { return ch == c }) }
func rxSingle(c int) *rxPred  { return bmpPred(func(ch int) bool { return ch == c }) }
func rxSingleI(lower, upper int) *rxPred {
	return bmpPred(func(ch int) bool { return ch == lower || ch == upper })
}
func rxSingleU(lower int) *rxPred {
	return cpPred(func(ch int) bool { return lower == ch || lower == jToLower(jToUpper(ch)) })
}

func rxRangeP(lower, upper int) *rxPred {
	f := func(ch int) bool { return lower <= ch && ch <= upper }
	if upper < 0xD800 || lower > 0xDFFF && upper < 0x10000 {
		return bmpPred(f)
	}
	return cpPred(f)
}

func rxCIRange(lower, upper int) *rxPred {
	return cpPred(func(ch int) bool {
		in := func(c int) bool { return lower <= c && c <= upper }
		return in(ch) || asciiIsAscii(ch) && (in(asciiToUpper(ch)) || in(asciiToLower(ch)))
	})
}

func rxCIRangeU(lower, upper int) *rxPred {
	return cpPred(func(ch int) bool {
		if lower <= ch && ch <= upper {
			return true
		}
		up := jToUpper(ch)
		return lower <= up && up <= upper || lower <= jToLower(up) && jToLower(up) <= upper
	})
}

// ASCII is java.util.regex.ASCII.
const (
	asciiUPPER  = 0x100
	asciiLOWER  = 0x200
	asciiDIGIT  = 0x400
	asciiSPACE  = 0x800
	asciiPUNCT  = 0x1000
	asciiCNTRL  = 0x2000
	asciiBLANK  = 0x4000
	asciiHEX    = 0x8000
	asciiUNDER  = 0x10000
	asciiALPHA  = asciiUPPER | asciiLOWER
	asciiALNUM  = asciiUPPER | asciiLOWER | asciiDIGIT
	asciiGRAPH  = asciiPUNCT | asciiUPPER | asciiLOWER | asciiDIGIT
	asciiWORD   = asciiUPPER | asciiLOWER | asciiUNDER | asciiDIGIT
	asciiXDIGIT = asciiHEX
)

var asciiCtype = func() [128]int {
	var t [128]int
	for c := 0; c < 128; c++ {
		switch {
		case c == 9:
			t[c] = asciiSPACE | asciiCNTRL | asciiBLANK
		case c >= 10 && c <= 13:
			t[c] = asciiSPACE | asciiCNTRL
		case c < 32 || c == 127:
			t[c] = asciiCNTRL
		case c == 32:
			t[c] = asciiSPACE | asciiBLANK
		case c >= '0' && c <= '9':
			t[c] = asciiDIGIT | asciiHEX | (c - '0')
		case c >= 'A' && c <= 'Z':
			t[c] = asciiUPPER | (c - 'A' + 10)
			if c <= 'F' {
				t[c] |= asciiHEX
			}
		case c >= 'a' && c <= 'z':
			t[c] = asciiLOWER | (c - 'a' + 10)
			if c <= 'f' {
				t[c] |= asciiHEX
			}
		case c == '_':
			t[c] = asciiPUNCT | asciiUNDER
		default:
			t[c] = asciiPUNCT
		}
	}
	return t
}()

func asciiGetType(ch int) int {
	if ch&^0x7F == 0 {
		return asciiCtype[ch]
	}
	return 0
}
func asciiIsType(ch, t int) bool { return asciiGetType(ch)&t != 0 }
func asciiIsAscii(ch int) bool   { return ch&^0x7F == 0 }
func asciiIsAlpha(ch int) bool   { return asciiIsType(ch, asciiALPHA) }
func asciiIsDigit(ch int) bool   { return ch >= '0' && ch <= '9' }
func asciiIsAlnum(ch int) bool   { return asciiIsType(ch, asciiALNUM) }
func asciiIsSpace(ch int) bool   { return asciiIsType(ch, asciiSPACE) }
func asciiIsHexDigit(ch int) bool {
	return asciiIsType(ch, asciiHEX)
}
func asciiIsLower(ch int) bool { return ch >= 'a' && ch <= 'z' }
func asciiIsUpper(ch int) bool { return ch >= 'A' && ch <= 'Z' }
func asciiIsWord(ch int) bool  { return asciiIsType(ch, asciiWORD) }
func asciiToDigit(ch int) int  { return asciiCtype[ch&0x7F] & 0x3F }
func asciiToLower(ch int) int {
	if asciiIsUpper(ch) {
		return ch + 0x20
	}
	return ch
}
func asciiToUpper(ch int) int {
	if asciiIsLower(ch) {
		return ch - 0x20
	}
	return ch
}

// UTF-16 helpers over a []uint16 (Character.codePointAt and friends on a
// CharSequence: they read the whole text, not a matcher's region).
func isHighSurrogate(c uint16) bool { return c >= 0xD800 && c <= 0xDBFF }
func isLowSurrogate(c uint16) bool  { return c >= 0xDC00 && c <= 0xDFFF }

func cpAt(seq []uint16, i int) int {
	c := seq[i]
	if isHighSurrogate(c) && i+1 < len(seq) && isLowSurrogate(seq[i+1]) {
		return (int(c)-0xD800)<<10 + int(seq[i+1]) - 0xDC00 + 0x10000
	}
	return int(c)
}

func cpBefore(seq []uint16, i int) int {
	i--
	c := seq[i]
	if isLowSurrogate(c) && i > 0 && isHighSurrogate(seq[i-1]) {
		return (int(seq[i-1])-0xD800)<<10 + int(c) - 0xDC00 + 0x10000
	}
	return int(c)
}

func charCount(cp int) int {
	if cp >= 0x10000 {
		return 2
	}
	return 1
}

// countChars32 is countChars with Java's int for the length: its
// negation wraps (-Integer.MIN_VALUE is itself).
func countChars32(seq []uint16, index int, lengthInCodePoints int32) int {
	return countCharsN(seq, index, int64(lengthInCodePoints), func(n int64) int64 { return int64(-int32(n)) })
}

// countChars is Pattern.countChars.
func countChars(seq []uint16, index, lengthInCodePoints int) int {
	return countCharsN(seq, index, int64(lengthInCodePoints), func(n int64) int64 { return -n })
}

func countCharsN(seq []uint16, index int, lengthInCodePoints int64, neg func(int64) int64) int {
	if lengthInCodePoints == 1 && index >= 0 && index < len(seq) && !isHighSurrogate(seq[index]) {
		return 1
	}
	length := len(seq)
	x := index
	if lengthInCodePoints >= 0 {
		for i := int64(0); x < length && i < lengthInCodePoints; i++ {
			x++
			if isHighSurrogate(seq[x-1]) {
				if x < length && isLowSurrogate(seq[x]) {
					x++
				}
			}
		}
		return x - index
	}
	if index == 0 {
		return 0
	}
	n := neg(lengthInCodePoints)
	for i := int64(0); x > 0 && i < n; i++ {
		x--
		if isLowSurrogate(seq[x]) {
			if x > 0 && isHighSurrogate(seq[x-1]) {
				x--
			}
		}
	}
	return index - x
}
