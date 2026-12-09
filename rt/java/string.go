// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// NullString is Java's null String. It is a one-byte string that is
// not valid UTF-8, so no text decoded from valid input can equal it.
const NullString = "\xff"

// A Java String is stored as a Go string holding WTF-8: ordinary UTF-8
// for valid text, with an unpaired surrogate kept as its three-byte
// encoding so UTF-16 operations recover the exact code unit. All
// indexing is in UTF-16 code units, as in Java. An all-ASCII string
// (the common case) is indexed directly.

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func decodeUnit(s string) (rune, int) {
	if len(s) >= 3 && s[0] == 0xED && s[1] >= 0xA0 && s[1] <= 0xBF && s[2]&0xC0 == 0x80 {
		return rune(s[0]&0x0F)<<12 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F), 3
	}
	return utf8.DecodeRuneInString(s)
}

// units returns the UTF-16 code units of s.
func units(s string) []uint16 {
	u := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		i += n
		if r >= 0x10000 {
			hi, lo := utf16.EncodeRune(r)
			u = append(u, uint16(hi), uint16(lo))
		} else {
			u = append(u, uint16(r))
		}
	}
	return u
}

func writeRune(b *strings.Builder, r rune) {
	if utf16.IsSurrogate(r) {
		b.WriteByte(0xED)
		b.WriteByte(0x80 | byte(r>>6)&0x3F)
		b.WriteByte(0x80 | byte(r)&0x3F)
		return
	}
	b.WriteRune(r)
}

// fromUnits builds a String from UTF-16 code units, pairing surrogates.
func fromUnits(u []uint16) string {
	var b strings.Builder
	b.Grow(len(u))
	for i := 0; i < len(u); i++ {
		c := rune(u[i])
		if utf16.IsSurrogate(c) && c < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
			b.WriteRune(utf16.DecodeRune(c, rune(u[i+1])))
			i++
			continue
		}
		writeRune(&b, c)
	}
	return b.String()
}

// canonical re-pairs surrogates that concatenation put side by side.
func canonical(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return fromUnits(units(s))
}

// FromGo converts text from outside (a Go string that may hold invalid
// UTF-8) to a Java String, replacing invalid bytes as a JVM decoder
// would.
func FromGo(s string) string { return strings.ToValidUTF8(s, "�") }

// Concat is string concatenation of already-converted operands.
func Concat(parts ...string) string {
	n := 0
	ascii := true
	for _, p := range parts {
		n += len(p)
	}
	var b strings.Builder
	b.Grow(n)
	for _, p := range parts {
		if p == NullString {
			p = "null"
		}
		if ascii && !isASCII(p) {
			ascii = false
		}
		b.WriteString(p)
	}
	if ascii {
		return b.String()
	}
	return canonical(b.String())
}

// StringLength is String.length().
func StringLength(s string) int32 {
	if isASCII(s) {
		return int32(len(s))
	}
	n := int32(0)
	for i := 0; i < len(s); {
		r, sz := decodeUnit(s[i:])
		i += sz
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func stringIndex(index, length int32) *IndexOutOfBoundsException {
	return newStringIndexOutOfBounds("Index " + IntToString(index) + " out of bounds for length " + IntToString(length))
}

// StringCharAt is String.charAt.
func StringCharAt(s string, i int32) uint16 {
	if isASCII(s) {
		if i < 0 || int(i) >= len(s) {
			panic(newStringIndexOutOfBounds("Index " + IntToString(i) + " out of bounds for length " + IntToString(int32(len(s)))))
		}
		return uint16(s[i])
	}
	u := units(s)
	if i < 0 || int(i) >= len(u) {
		panic(newStringIndexOutOfBounds("Index " + IntToString(i) + " out of bounds for length " + IntToString(int32(len(u)))))
	}
	return u[i]
}

// StringCodePointAt is String.codePointAt.
func StringCodePointAt(s string, i int32) int32 {
	u := units(s)
	if i < 0 || int(i) >= len(u) {
		panic(newStringIndexOutOfBounds("Index " + IntToString(i) + " out of bounds for length " + IntToString(int32(len(u)))))
	}
	c := rune(u[i])
	if c >= 0xD800 && c < 0xDC00 && int(i)+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
		return int32(utf16.DecodeRune(c, rune(u[i+1])))
	}
	return int32(c)
}

// StringSubstring is String.substring(begin, end).
func StringSubstring(s string, begin, end int32) string {
	if isASCII(s) {
		n := int32(len(s))
		if begin < 0 || end > n || begin > end {
			panic(newStringIndexOutOfBounds("begin " + IntToString(begin) + ", end " + IntToString(end) + ", length " + IntToString(n)))
		}
		return s[begin:end]
	}
	u := units(s)
	n := int32(len(u))
	if begin < 0 || end > n || begin > end {
		panic(newStringIndexOutOfBounds("begin " + IntToString(begin) + ", end " + IntToString(end) + ", length " + IntToString(n)))
	}
	return fromUnits(u[begin:end])
}

// StringSubstringFrom is String.substring(begin).
func StringSubstringFrom(s string, begin int32) string {
	n := StringLength(s)
	if begin < 0 || begin > n {
		// The JDK reports this form through the two-argument check.
		panic(newStringIndexOutOfBounds("begin " + IntToString(begin) + ", end " + IntToString(n) + ", length " + IntToString(n)))
	}
	return StringSubstring(s, begin, n)
}

func argString(s string) string {
	if s == NullString {
		panic(NewNullPointerException(NullString))
	}
	return s
}

// StringIndexOf is String.indexOf(String).
func StringIndexOf(s, sub string) int32 { return StringIndexOfFrom(s, sub, 0) }

// StringIndexOfFrom is String.indexOf(String, int).
func StringIndexOfFrom(s, sub string, from int32) int32 {
	argString(sub)
	if from < 0 {
		from = 0
	}
	if isASCII(s) {
		if int(from) > len(s) {
			if sub == "" {
				return int32(len(s))
			}
			return -1
		}
		i := strings.Index(s[from:], sub)
		if i < 0 {
			return -1
		}
		return from + int32(i)
	}
	u, v := units(s), units(sub)
	if len(v) == 0 {
		return min(from, int32(len(u)))
	}
	for i := int(from); i+len(v) <= len(u); i++ {
		if slices.Equal(u[i:i+len(v)], v) {
			return int32(i)
		}
	}
	return -1
}

// StringIndexOfChar is String.indexOf(int).
func StringIndexOfChar(s string, ch int32) int32 { return StringIndexOfCharFrom(s, ch, 0) }

// StringIndexOfCharFrom is String.indexOf(int, int).
func StringIndexOfCharFrom(s string, ch, from int32) int32 {
	if ch < 0 || ch > unicode.MaxRune {
		return -1
	}
	return StringIndexOfFrom(s, fromCodePoint(ch), from)
}

func fromCodePoint(ch int32) string {
	var b strings.Builder
	writeRune(&b, rune(ch))
	return b.String()
}

// StringLastIndexOf is String.lastIndexOf(String).
func StringLastIndexOf(s, sub string) int32 {
	return StringLastIndexOfFrom(s, sub, StringLength(s))
}

// StringLastIndexOfFrom is String.lastIndexOf(String, int).
func StringLastIndexOfFrom(s, sub string, from int32) int32 {
	argString(sub)
	u, v := units(s), units(sub)
	start := len(u) - len(v)
	if int(from) < start {
		start = int(from)
	}
	for i := start; i >= 0; i-- {
		if slices.Equal(u[i:i+len(v)], v) {
			return int32(i)
		}
	}
	return -1
}

// StringLastIndexOfChar is String.lastIndexOf(int).
func StringLastIndexOfChar(s string, ch int32) int32 {
	if ch < 0 || ch > unicode.MaxRune {
		return -1
	}
	return StringLastIndexOf(s, fromCodePoint(ch))
}

// StringLastIndexOfCharFrom is String.lastIndexOf(int, int).
func StringLastIndexOfCharFrom(s string, ch, from int32) int32 {
	if ch < 0 || ch > unicode.MaxRune {
		return -1
	}
	return StringLastIndexOfFrom(s, fromCodePoint(ch), from)
}

// StringContains is String.contains.
func StringContains(s string, sub any) bool {
	return strings.Contains(s, CharSequenceToString(nonNullArg(sub)))
}

// StringStartsWith is String.startsWith(String).
func StringStartsWith(s, prefix string) bool { return strings.HasPrefix(s, argString(prefix)) }

// StringStartsWithAt is String.startsWith(String, int).
func StringStartsWithAt(s, prefix string, offset int32) bool {
	argString(prefix)
	u, v := units(s), units(prefix)
	if offset < 0 || int(offset) > len(u)-len(v) {
		return false
	}
	return slices.Equal(u[offset:int(offset)+len(v)], v)
}

// StringEndsWith is String.endsWith.
func StringEndsWith(s, suffix string) bool { return strings.HasSuffix(s, argString(suffix)) }

// StringIsEmpty is String.isEmpty.
func StringIsEmpty(s string) bool { return s == "" }

// StringIsBlank is String.isBlank.
func StringIsBlank(s string) bool {
	for _, r := range s {
		if !IsWhitespaceCodePoint(r) {
			return false
		}
	}
	return true
}

// StringTrim is String.trim: removes code units <= U+0020 at both ends.
func StringTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// StringStrip is String.strip.
func StringStrip(s string) string { return strings.TrimFunc(s, IsWhitespaceCodePoint) }

// StringStripLeading is String.stripLeading.
func StringStripLeading(s string) string { return strings.TrimLeftFunc(s, IsWhitespaceCodePoint) }

// StringStripTrailing is String.stripTrailing.
func StringStripTrailing(s string) string { return strings.TrimRightFunc(s, IsWhitespaceCodePoint) }

// StringEquals is String.equals(Object).
func StringEquals(s string, other any) bool {
	o, ok := other.(string)
	return ok && o == s
}

// StringEqualsIgnoreCase is String.equalsIgnoreCase.
func StringEqualsIgnoreCase(s, other string) bool {
	if other == NullString {
		return false
	}
	u, v := units(s), units(other)
	if len(u) != len(v) {
		return false
	}
	for i := range u {
		if u[i] != v[i] && foldUnit(u[i]) != foldUnit(v[i]) {
			return false
		}
	}
	return true
}

// foldUnit is the per-char folding of String.regionMatches(ignoreCase):
// toLowerCase(toUpperCase(c)).
func foldUnit(c uint16) uint16 {
	return CharacterToLowerCase(CharacterToUpperCase(c))
}

// StringCompareTo is String.compareTo: by UTF-16 code unit.
func StringCompareTo(a, b string) int32 {
	argString(b)
	if isASCII(a) && isASCII(b) {
		n := min(len(a), len(b))
		for i := 0; i < n; i++ {
			if a[i] != b[i] {
				return int32(a[i]) - int32(b[i])
			}
		}
		return int32(len(a) - len(b))
	}
	u, v := units(a), units(b)
	for i := 0; i < len(u) && i < len(v); i++ {
		if u[i] != v[i] {
			return int32(u[i]) - int32(v[i])
		}
	}
	return int32(len(u) - len(v))
}

// StringCompareToIgnoreCase is String.compareToIgnoreCase.
func StringCompareToIgnoreCase(a, b string) int32 {
	argString(b)
	u, v := units(a), units(b)
	for i := 0; i < len(u) && i < len(v); i++ {
		if u[i] != v[i] {
			x, y := foldUnit(u[i]), foldUnit(v[i])
			if x != y {
				return int32(x) - int32(y)
			}
		}
	}
	return int32(len(u) - len(v))
}

// StringHashCode is String.hashCode: s[0]*31^(n-1) + ... over UTF-16
// code units.
func StringHashCode(s string) int32 {
	h := int32(0)
	if isASCII(s) {
		for i := 0; i < len(s); i++ {
			h = 31*h + int32(s[i])
		}
		return h
	}
	for _, c := range units(s) {
		h = 31*h + int32(c)
	}
	return h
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
		switch r {
		case 'ß':
			b.WriteString("SS")
		case 'ŉ':
			b.WriteString("ʼN")
		default:
			writeRune(&b, unicode.ToUpper(r))
		}
	}
	return b.String()
}

// StringToLowerCase is String.toLowerCase() in the root locale.
func StringToLowerCase(s string) string {
	if isASCII(s) {
		return strings.ToLower(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		i += n
		if r == 'İ' {
			b.WriteString("i̇")
			continue
		}
		writeRune(&b, unicode.ToLower(r))
	}
	return b.String()
}

// StringReplaceChar is String.replace(char, char).
func StringReplaceChar(s string, old, repl uint16) string {
	if old == repl {
		return s
	}
	u := units(s)
	for i := range u {
		if u[i] == old {
			u[i] = repl
		}
	}
	return fromUnits(u)
}

// StringReplace is String.replace(CharSequence, CharSequence).
func StringReplace(s string, target, repl any) string {
	t := CharSequenceToString(nonNullArg(target))
	r := CharSequenceToString(nonNullArg(repl))
	if isASCII(s) && isASCII(t) {
		return canonical(strings.ReplaceAll(s, t, r))
	}
	u, v, w := units(s), units(t), units(r)
	var out []uint16
	if len(v) == 0 {
		for _, c := range u {
			out = append(out, w...)
			out = append(out, c)
		}
		out = append(out, w...)
		return fromUnits(out)
	}
	for i := 0; i < len(u); {
		if i+len(v) <= len(u) && slices.Equal(u[i:i+len(v)], v) {
			out = append(out, w...)
			i += len(v)
			continue
		}
		out = append(out, u[i])
		i++
	}
	return fromUnits(out)
}

// StringToCharArray is String.toCharArray.
func StringToCharArray(s string) []uint16 { return units(s) }

// StringValueOfChars is String.valueOf(char[]) and new String(char[]).
func StringValueOfChars(u []uint16) string {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	return fromUnits(u)
}

// StringValueOfCharsRange is new String(char[], offset, count).
func StringValueOfCharsRange(u []uint16, offset, count int32) string {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if offset < 0 || count < 0 || int(offset) > len(u)-int(count) {
		panic(newStringIndexOutOfBounds("offset " + IntToString(offset) + ", count " + IntToString(count) + ", length " + IntToString(int32(len(u)))))
	}
	return fromUnits(u[offset : offset+count])
}

// StringRepeat is String.repeat.
func StringRepeat(s string, n int32) string {
	if n < 0 {
		panic(NewIllegalArgumentException("count is negative: " + IntToString(n)))
	}
	return canonical(strings.Repeat(s, int(n)))
}

// StringConcatMethod is String.concat.
func StringConcatMethod(s, other string) string { return canonical(s + argString(other)) }

// StringJoin is String.join(CharSequence, CharSequence...).
func StringJoin(delim any, parts []any) string {
	d := CharSequenceToString(nonNullArg(delim))
	if parts == nil {
		panic(NewNullPointerException(NullString))
	}
	strs := make([]string, len(parts))
	for i, p := range parts {
		strs[i] = Str(p)
	}
	return canonical(strings.Join(strs, d))
}

// StringJoinIterable is String.join(CharSequence, Iterable).
func StringJoinIterable(delim any, parts Iterable) string {
	d := CharSequenceToString(nonNullArg(delim))
	if parts == nil {
		panic(NewNullPointerException(NullString))
	}
	var strs []string
	for it := parts.Iterator(); it.HasNext(); {
		strs = append(strs, Str(it.Next()))
	}
	return canonical(strings.Join(strs, d))
}

// StringChars is String.chars().
func StringChars(s string) *IntStream {
	u := units(s)
	i := 0
	return newIntStream(func() (int32, bool) {
		if i >= len(u) {
			return 0, false
		}
		i++
		return int32(u[i-1]), true
	})
}

// StringIntern is String.intern: strings have no identity here.
func StringIntern(s string) string { return s }

// StringSplit is String.split(regex).
func StringSplit(s, regex string) []string { return StringSplitLimit(s, regex, 0) }

// StringSplitLimit is String.split(regex, limit). Only regexes that
// are a literal (after Java's fast path: one char that is not a regex
// metacharacter, or an escaped char) and those the pattern engine
// supports are handled.
func StringSplitLimit(s, regex string, limit int32) []string {
	argString(regex)
	lit, ok := literalRegex(regex)
	var parts []string
	if ok {
		if lit == "" {
			// Split between every code unit.
			for _, c := range units(s) {
				parts = append(parts, fromUnits([]uint16{c}))
			}
			if len(parts) == 0 {
				parts = []string{""}
			}
			if limit > 0 && int(limit) < len(parts) {
				rest := strings.Join(parts[limit-1:], "")
				parts = append(parts[:limit-1:limit-1], rest)
			}
			return parts
		}
		rest := s
		for limit <= 0 || int32(len(parts)) < limit-1 {
			i := strings.Index(rest, lit)
			if i < 0 {
				break
			}
			parts = append(parts, rest[:i])
			rest = rest[i+len(lit):]
		}
		parts = append(parts, rest)
	} else {
		p := PatternCompile(regex)
		parts = p.split(s, limit)
	}
	if len(parts) == 1 {
		return parts
	}
	if limit == 0 {
		for len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
	}
	if len(parts) == 0 {
		// Every piece was empty: Java returns an empty array unless
		// there was no match at all.
		return []string{}
	}
	return parts
}

// literalRegex reports whether regex matches exactly one literal
// string, and returns it.
func literalRegex(regex string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(regex); i++ {
		c := regex[i]
		switch {
		case c == '\\':
			if i+1 >= len(regex) {
				return "", false
			}
			n := regex[i+1]
			if (n >= '0' && n <= '9') || (n >= 'a' && n <= 'z') || (n >= 'A' && n <= 'Z') {
				return "", false
			}
			b.WriteByte(n)
			i++
		case strings.IndexByte(".$|()[{^?*+", c) >= 0:
			return "", false
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

// StringMatches is String.matches(regex).
func StringMatches(s, regex string) bool {
	return PatternCompile(argString(regex)).Matcher(s).Matches()
}

// StringReplaceAll is String.replaceAll(regex, replacement).
func StringReplaceAll(s, regex, repl string) string {
	return PatternCompile(argString(regex)).Matcher(s).ReplaceAll(argString(repl))
}

// StringReplaceFirst is String.replaceFirst(regex, replacement).
func StringReplaceFirst(s, regex, repl string) string {
	return PatternCompile(argString(regex)).Matcher(s).ReplaceFirst(argString(repl))
}

// CharSequenceToString is CharSequence.toString for the runtime's two
// kinds of CharSequence (a String, or an object with ToString).
func CharSequenceToString(cs any) string { return ToString(cs) }

// CharSequenceLength is CharSequence.length.
func CharSequenceLength(cs any) int32 {
	switch v := cs.(type) {
	case string:
		return StringLength(v)
	case interface{ Length() int32 }:
		return v.Length()
	}
	return StringLength(ToString(cs))
}

// CharSequenceCharAt is CharSequence.charAt.
func CharSequenceCharAt(cs any, i int32) uint16 {
	switch v := cs.(type) {
	case string:
		return StringCharAt(v, i)
	case interface{ CharAt(int32) uint16 }:
		return v.CharAt(i)
	}
	return StringCharAt(ToString(cs), i)
}

// CharSequenceIsEmpty is CharSequence.isEmpty.
func CharSequenceIsEmpty(cs any) bool { return CharSequenceLength(cs) == 0 }

// NewStringArray is `new String[n]`: every element is null.
func NewStringArray(n int32) []string {
	if n < 0 {
		panic(NewNegativeArraySizeException(IntToString(n)))
	}
	a := make([]string, n)
	for i := range a {
		a[i] = NullString
	}
	return a
}
