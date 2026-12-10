// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "sort"

// java.lang.Character's properties, answered from the tables
// gen/chardata/Gen.java reads out of the JDK (chardata_data.go), so
// that they follow the JDK's Unicode version, not Go's.

func inRanges(t [][2]rune, cp int32) bool {
	i := sort.Search(len(t), func(i int) bool { return t[i][1] >= rune(cp) })
	return i < len(t) && t[i][0] <= rune(cp)
}

func runValue(t [][4]int32, cp int32) int32 {
	i := sort.Search(len(t), func(i int) bool { return t[i][1] >= cp })
	if i < len(t) && t[i][0] <= cp {
		return t[i][2] + t[i][3]*(cp-t[i][0])
	}
	return -1
}

// charType is Character.getType of a code point (0 outside the range).
func charType(cp int32) int32 {
	if cp < 0 || cp > 0x10FFFF {
		return 0
	}
	i := sort.Search(len(charTypeRuns), func(i int) bool { return charTypeRuns[i][0] > cp }) - 1
	return charTypeRuns[i][1]
}

func charIs(t [][2]rune, cp int32) bool { return cp >= 0 && cp <= 0x10FFFF && inRanges(t, cp) }

// The general categories Character names.
const (
	charUppercaseLetter    = 1
	charLowercaseLetter    = 2
	charTitlecaseLetter    = 3
	charModifierLetter     = 4
	charOtherLetter        = 5
	charNonSpacingMark     = 6
	charDecimalDigitNumber = 9
)

func charIsLetter(cp int32) bool {
	t := charType(cp)
	return t >= charUppercaseLetter && t <= charOtherLetter
}

func charIsDigit(cp int32) bool { return charType(cp) == charDecimalDigitNumber }

// CharacterGetType is Character.getType.
func CharacterGetType(cp int32) int32 { return charType(cp) }

// CharacterIsDefined is Character.isDefined.
func CharacterIsDefined(cp int32) bool { return charType(cp) != 0 }

// CharacterIsTitleCase is Character.isTitleCase.
func CharacterIsTitleCase(cp int32) bool { return charType(cp) == charTitlecaseLetter }

// CharacterIsDigit is Character.isDigit(char).
func CharacterIsDigit(c uint16) bool { return charIsDigit(int32(c)) }

// CharacterIsLetter is Character.isLetter(char).
func CharacterIsLetter(c uint16) bool { return charIsLetter(int32(c)) }

// CharacterIsLetterOrDigit is Character.isLetterOrDigit(char).
func CharacterIsLetterOrDigit(c uint16) bool { return charIsLetter(int32(c)) || charIsDigit(int32(c)) }

// CharacterIsAlphabetic is Character.isAlphabetic(int).
func CharacterIsAlphabetic(cp int32) bool { return charIs(charAlphabetic[:], cp) }

// CharacterIsUpperCase is Character.isUpperCase(char).
func CharacterIsUpperCase(c uint16) bool { return charIs(charUpperCase[:], int32(c)) }

// CharacterIsLowerCase is Character.isLowerCase(char).
func CharacterIsLowerCase(c uint16) bool { return charIs(charLowerCase[:], int32(c)) }

// CharacterIsWhitespace is Character.isWhitespace(char).
func CharacterIsWhitespace(c uint16) bool { return IsWhitespaceCodePoint(rune(c)) }

// IsWhitespaceCodePoint is Character.isWhitespace(int).
func IsWhitespaceCodePoint(r rune) bool { return charIs(charWhitespace[:], int32(r)) }

// CharacterIsSpaceChar is Character.isSpaceChar(char).
func CharacterIsSpaceChar(c uint16) bool { return charIs(charSpaceChar[:], int32(c)) }

// CharacterIsJavaIdentifierStart is Character.isJavaIdentifierStart.
func CharacterIsJavaIdentifierStart(cp int32) bool { return charIs(charJavaIdentifierStart[:], cp) }

// CharacterIsJavaIdentifierPart is Character.isJavaIdentifierPart.
func CharacterIsJavaIdentifierPart(cp int32) bool { return charIs(charJavaIdentifierPart[:], cp) }

// CharacterDigit is Character.digit(int, radix).
func CharacterDigit(c rune, radix int32) int32 {
	if radix < 2 || radix > 36 || c < 0 || c > 0x10FFFF {
		return -1
	}
	d := runValue(charDigitRuns[:], int32(c))
	if d >= radix {
		return -1
	}
	return d
}

// CharacterDigitChar is Character.digit(char, radix).
func CharacterDigitChar(c uint16, radix int32) int32 { return CharacterDigit(rune(c), radix) }

// CharacterGetNumericValue is Character.getNumericValue(char).
func CharacterGetNumericValue(c uint16) int32 { return CharacterGetNumericValueCP(int32(c)) }

// CharacterGetNumericValueCP is Character.getNumericValue(int).
func CharacterGetNumericValueCP(cp int32) int32 {
	if cp < 0 || cp > 0x10FFFF {
		return -1
	}
	return runValue(charNumericRuns[:], cp)
}

// The code point forms of the Character classifications.
func CharacterIsLetterCP(cp int32) bool        { return charIsLetter(cp) }
func CharacterIsDigitCP(cp int32) bool         { return charIsDigit(cp) }
func CharacterIsLetterOrDigitCP(cp int32) bool { return charIsLetter(cp) || charIsDigit(cp) }
func CharacterIsWhitespaceCP(cp int32) bool    { return IsWhitespaceCodePoint(rune(cp)) }
func CharacterIsUpperCaseCP(cp int32) bool     { return charIs(charUpperCase[:], cp) }
func CharacterIsLowerCaseCP(cp int32) bool     { return charIs(charLowerCase[:], cp) }
func CharacterToUpperCaseCP(cp int32) int32    { return int32(toUpperRune(rune(cp))) }
func CharacterToLowerCaseCP(cp int32) int32    { return int32(toLowerRune(rune(cp))) }
