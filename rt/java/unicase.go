// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sort"
	"strings"
	"unicode"
)

// Case mapping as the JDK does it. The tables are measured on the JDK
// by gen/unicase/Gen.java (unicase_data.go): Go's unicode package can
// be a Unicode version apart from the JDK's, and it lacks the
// context-dependent final sigma, which the JDK decides with a word
// break iterator.

func lookupRune(t [][2]rune, r rune) rune {
	i := sort.Search(len(t), func(i int) bool { return t[i][0] >= r })
	if i < len(t) && t[i][0] == r {
		return t[i][1]
	}
	return r
}

// toUpperRune is Character.toUpperCase(int).
func toUpperRune(r rune) rune {
	if r < 0x80 {
		if r >= 'a' && r <= 'z' {
			return r - 32
		}
		return r
	}
	return lookupRune(simpleUpper[:], r)
}

// toLowerRune is Character.toLowerCase(int).
func toLowerRune(r rune) rune {
	if r < 0x80 {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}
	return lookupRune(simpleLower[:], r)
}

func isCasedRune(r rune) bool {
	i := sort.Search(len(casedRanges), func(i int) bool { return casedRanges[i][1] >= r })
	return i < len(casedRanges) && casedRanges[i][0] <= r
}

func fullUpperOf(r rune) (string, bool) {
	i := sort.Search(len(fullUpper), func(i int) bool { return fullUpper[i].r >= r })
	if i < len(fullUpper) && fullUpper[i].r == r {
		return fullUpper[i].s, true
	}
	return "", false
}

func fullLowerOf(r rune) (string, bool) {
	for _, e := range fullLower {
		if e.r == r {
			return e.s, true
		}
	}
	return "", false
}

// StringToUpperCase is String.toUpperCase() in the root locale.
func StringToUpperCase(s string) string {
	if isASCII(s) {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		i += n
		if r >= 0x80 {
			if full, ok := fullUpperOf(r); ok {
				b.WriteString(full)
				continue
			}
		}
		writeRune(&b, toUpperRune(r))
	}
	return b.String()
}

// StringToLowerCase is String.toLowerCase() in the root locale.
func StringToLowerCase(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	var runes []rune
	sigma, supplementary := false, false
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		i += n
		runes = append(runes, r)
		sigma = sigma || r == 0x3A3
		supplementary = supplementary || r >= 0x10000
	}
	if sigma && supplementary {
		// The JDK decides a final sigma with its word break iterator,
		// which treats supplementary characters in ways no rule set
		// reproduces (the answer depends on where in the text the
		// character is). Refuse rather than guess.
		panic(NewUnsupportedOperationException("String.toLowerCase of a string with both a capital sigma and a supplementary character is not supported by this runtime: the JDK's word-break rules for it are not reproduced"))
	}
	var b strings.Builder
	var bounds []bool // word breaks, computed when a sigma needs them
	for i, r := range runes {
		switch {
		case r == 0x3A3:
			if bounds == nil {
				bounds = wordBreaks(runes)
			}
			if isFinalCased(runes, bounds, i) {
				b.WriteString("ς")
			} else {
				b.WriteString("σ")
			}
		default:
			if full, ok := fullLowerOf(r); ok {
				b.WriteString(full)
				continue
			}
			writeRune(&b, toLowerRune(r))
		}
	}
	return b.String()
}

// isFinalCased is ConditionalSpecialCasing.isFinalCased: a cased
// letter before the sigma within its word and none after it.
func isFinalCased(r []rune, bounds []bool, index int) bool {
	for i := index; i >= 0 && !bounds[i]; i-- {
		if isCasedRune(r[i-1]) {
			for j := index + 1; j < len(r) && !bounds[j]; j++ {
				if isCasedRune(r[j]) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// wordBreaks reports, for every index 0..len(r), whether
// BreakIterator.getWordInstance's isBoundary is true there. The rules
// are those of the JDK's legacy word iterator, written down from its
// behaviour (gen/unicase/Gen.java records the iterator's answers and
// TestWordBreaksAgainstJDK compares them): a word is letters and
// digits, with a dash, apostrophe, quotation mark, period, underscore
// or soft hyphen allowed between letters and an apostrophe, quotation
// mark, comma or period between digits; a number may begin with a
// currency sign, period or number sign and end with a percent sign or
// the like; a danda may end a word; runs of white space, of kanji,
// katakana and hiragana each make one token; marks that case mapping
// ignores attach to the character before them.
func wordBreaks(all []rune) []bool {
	// Format characters (Cf) are transparent to the iterator (measured:
	// "ab\u200bcd" is one word, "\u200ba" one token): the rules run
	// over the text without them, and none has a boundary before it.
	// The soft hyphen, also Cf, is not: it joins words (MidWord) and
	// stands alone otherwise.
	format := func(c rune) bool { return c != 0xAD && unicode.Is(unicode.Cf, c) }
	var r []rune
	var at []int // at[k]: index in r of the first non-format char from k on
	for _, c := range all {
		at = append(at, len(r))
		if !format(c) {
			r = append(r, c)
		}
	}
	inner := wordBreaksPlain(r)
	bounds := make([]bool, len(all)+1)
	bounds[0], bounds[len(all)] = true, true
	for k := 1; k < len(all); k++ {
		bounds[k] = !format(all[k]) && at[k] > 0 && inner[at[k]]
	}
	return bounds
}

func wordBreaksPlain(r []rune) []bool {
	n := len(r)
	bounds := make([]bool, n+1)
	bounds[0], bounds[n] = true, true
	isMark := func(c rune) bool { return unicode.In(c, unicode.Mn, unicode.Me) }
	// ignorable characters never take a tail of their own.
	isIgnorable := func(c rune) bool { return unicode.In(c, unicode.Mn, unicode.Me, unicode.Cf) }
	// skip passes the marks that attach at i.
	skip := func(i int) int {
		for i < n && isMark(r[i]) {
			i++
		}
		return i
	}
	isKanji := func(c rune) bool { return c == 0x3005 || (c >= 0x4E00 && c <= 0x9FA5) || (c >= 0xF900 && c <= 0xFA2D) }
	isKata := func(c rune) bool { return c >= 0x30A1 && c <= 0x30FA }
	isHira := func(c rune) bool { return c >= 0x3041 && c <= 0x3094 }
	isDiacrit := func(c rune) bool {
		return (c >= 0x3099 && c <= 0x309C) || c == 0x30FC || c == 0xFF70 || c == 0xFF9E || c == 0xFF9F
	}
	isLet := func(c rune) bool {
		return (unicode.IsLetter(c) || unicode.Is(unicode.Mc, c)) && !isKanji(c) && !isKata(c) && !isHira(c) && !isDiacrit(c)
	}
	isDgt := func(c rune) bool { return unicode.Is(unicode.N, c) }
	isMidWord := func(c rune) bool {
		return unicode.In(c, unicode.Pd, unicode.Pc) || c == 0xAD || c == 0x2027 || c == '"' || c == '\'' || c == '.'
	}
	isMidNum := func(c rune) bool { return c == '"' || c == '\'' || c == ',' || c == 0x66B || c == '.' }
	isPreNum := func(c rune) bool { return (unicode.Is(unicode.Sc, c) && c != 0xA2) || c == '#' || c == '.' }
	isPostNum := func(c rune) bool {
		return c == '%' || c == '&' || c == 0xA2 || c == 0x66A || c == 0x2030 || c == 0x2031
	}
	isLS := func(c rune) bool { return c == '\n' || c == '\f' || c == 0x2028 || c == 0x2029 }
	isWS := func(c rune) bool { return unicode.Is(unicode.Zs, c) || c == '\t' }
	isDanda := func(c rune) bool { return c == 0x964 || c == 0x965 }
	// run reads characters satisfying pred, each with its marks.
	run := func(i int, pred func(rune) bool) int {
		for i < n && pred(r[i]) {
			i = skip(i + 1)
		}
		return i
	}
	// bare reads a run of characters satisfying pred with no marks; a
	// run of one is an ordinary character and takes its marks.
	bare := func(i int, pred func(rune) bool) int {
		j := i
		for j < n && pred(r[j]) {
			j++
		}
		if j == i+1 {
			return skip(j)
		}
		return j
	}
	// alnum reads the word or number that starts at i, or returns i.
	alnum := func(i int) int {
		j := i
		if isPreNum(r[j]) {
			// A sign, period or number sign starts a number when a digit
			// follows at once.
			if j+1 < n && isDgt(r[j+1]) {
				j++
			} else {
				return i
			}
		}
		scan := func(j int) int {
			for j < n && (isLet(r[j]) || isDgt(r[j])) {
				j = skip(j + 1)
			}
			return j
		}
		j = scan(j)
		if j == i {
			return i
		}
		lastOf := func() rune {
			last := r[j-1]
			for k := j - 1; k > i && isMark(last); k-- {
				last = r[k-1]
			}
			return last
		}
		for {
			last := lastOf()
			// The joining punctuation takes no marks of its own.
			if j+1 < n && isLet(last) && isMidWord(r[j]) && isLet(r[j+1]) {
				j = scan(j + 1)
				continue
			}
			if j+1 < n && isDgt(last) && isMidNum(r[j]) && isDgt(r[j+1]) {
				j = scan(j + 1)
				continue
			}
			if j+1 < n && isLet(last) && isDanda(r[j]) && isDgt(r[j+1]) {
				// A word goes on into digits after its danda.
				j = scan(j + 1)
				continue
			}
			break
		}
		last := lastOf()
		if j < n && isDgt(last) && isPostNum(r[j]) {
			return j + 1
		}
		if j < n && isLet(last) && isDanda(r[j]) {
			return j + 1
		}
		return j
	}
	for i := 0; i < n; {
		var j int
		switch c := r[i]; {
		case isLet(c) || isDgt(c) || isPreNum(c):
			if j = alnum(i); j == i {
				j = skip(i + 1)
			}
		case isKanji(c):
			j = bare(i, isKanji)
		case isKata(c) || isDiacrit(c):
			j = bare(i, func(c rune) bool { return isKata(c) || isDiacrit(c) })
		case isHira(c):
			j = bare(i, func(c rune) bool { return isHira(c) || isDiacrit(c) })
		case isWS(c):
			j = run(i, isWS)
			if j < n && isLS(r[j]) {
				j++
			}
		case isLS(c), isIgnorable(c):
			j = i + 1
		default:
			j = skip(i + 1)
		}
		bounds[i] = true
		for k := i + 1; k < j; k++ {
			bounds[k] = false
		}
		i = j
	}
	return bounds
}
