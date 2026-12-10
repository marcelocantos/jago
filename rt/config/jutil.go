// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// Helpers that reproduce what the JDK and Spring's StringUtils do, where
// the Go equivalent differs in a way Boot's results depend on.

// javaHash is String.hashCode: over UTF-16 code units, 32-bit wrap-around.
func javaHash(s string) int32 {
	var h int32
	for _, u := range utf16.Encode([]rune(s)) {
		h = 31*h + int32(u)
	}
	return h
}

// javaSpread is HashMap.hash: the high bits folded into the low ones.
func javaSpread(h int32) uint32 {
	u := uint32(h)
	return u ^ (u >> 16)
}

// hashMapCapacity is the table size a java.util.HashMap ends with after
// n distinct insertions, starting from capacity (16 for new HashMap(); a
// pre-sized table for putAll into an empty map, see presizedCapacity).
func hashMapCapacity(n, capacity int) int {
	for n > capacity*3/4 {
		capacity *= 2
	}
	return capacity
}

// presizedCapacity is the table a HashMap allocates when putAll (or the
// copy constructor) adds n entries to an empty map.
func presizedCapacity(n int) int {
	t := int(float32(n)/0.75 + 1)
	c := 1
	for c < t {
		c *= 2
	}
	if c < 1 {
		c = 1
	}
	return c
}

// hashOrder is the iteration order of a java.util.HashMap or HashSet of
// strings inserted in the given order (duplicates ignored), starting from
// the given capacity: bucket by bucket, insertion order within a bucket.
// Tree bins (eight colliding keys in one bucket) are not modelled.
func hashOrder(keys []string, capacity int) []string {
	seen := map[string]bool{}
	var uniq []string
	for _, k := range keys {
		if !seen[k] {
			seen[k] = true
			uniq = append(uniq, k)
		}
	}
	capacity = hashMapCapacity(len(uniq), capacity)
	buckets := make([][]string, capacity)
	for _, k := range uniq {
		b := int(javaSpread(javaHash(k)) & uint32(capacity-1))
		buckets[b] = append(buckets[b], k)
	}
	out := make([]string, 0, len(uniq))
	for _, b := range buckets {
		out = append(out, b...)
	}
	return out
}

// javaTrim is String.trim: every char up to U+0020 is white space.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// javaIsWhitespace is Character.isWhitespace.
func javaIsWhitespace(r rune) bool {
	switch r {
	case ' ', ' ', ' ':
		return false
	case '\t', '\n', '\v', '\f', '\r', '\u001c', '\u001d', '\u001e', '\u001f':
		return true
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// hasText is StringUtils.hasText.
func hasText(s string) bool {
	for _, r := range s {
		if !javaIsWhitespace(r) {
			return true
		}
	}
	return false
}

// trimAllWhitespace is StringUtils.trimAllWhitespace.
func trimAllWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if javaIsWhitespace(r) {
			return -1
		}
		return r
	}, s)
}

// containsWhitespace is StringUtils.containsWhitespace.
func containsWhitespace(s string) bool {
	return strings.IndexFunc(s, javaIsWhitespace) >= 0
}

// delimitedList is StringUtils.delimitedListToStringArray with a
// non-empty delimiter: "" gives no elements, a trailing delimiter an
// empty last element.
func delimitedList(s, delim string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, delim)
}

// javaLetterOrDigit is Character.isLetterOrDigit.
func javaLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// javaLowerChar is Character.toLowerCase(char): per UTF-16 unit, so a
// supplementary character is left alone.
func javaLowerChar(r rune) rune {
	if r > 0xFFFF {
		return r
	}
	return unicode.ToLower(r)
}

// javaLower is String.toLowerCase(Locale.ROOT/ENGLISH): per character,
// with the two context rules that change a result: capital I with dot
// above becomes "i" and a combining dot, and a capital sigma that ends a
// word becomes a final sigma.
func javaLower(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case r == 'İ':
			b.WriteString("i̇")
		case r == 'Σ' && finalSigma(rs, i):
			b.WriteRune('ς')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func finalSigma(rs []rune, i int) bool {
	before := false
	for j := i - 1; j >= 0; j-- {
		if unicode.Is(unicode.Mn, rs[j]) {
			continue
		}
		before = unicode.IsLetter(rs[j])
		break
	}
	after := false
	for j := i + 1; j < len(rs); j++ {
		if unicode.Is(unicode.Mn, rs[j]) {
			continue
		}
		after = unicode.IsLetter(rs[j])
		break
	}
	return before && !after
}

// javaUpper is String.toUpperCase(Locale.ROOT/ENGLISH) for the names this
// package upper-cases: ASCII-heavy environment variable names. The
// special cases that expand one character into several are applied.
func javaUpper(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'ß':
			b.WriteString("SS")
		case 'ŉ':
			b.WriteString("ʼN")
		case 'ﬀ':
			b.WriteString("FF")
		case 'ﬁ':
			b.WriteString("FI")
		case 'ﬂ':
			b.WriteString("FL")
		case 'ﬃ':
			b.WriteString("FFI")
		case 'ﬄ':
			b.WriteString("FFL")
		case 'ﬅ', 'ﬆ':
			b.WriteString("ST")
		default:
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// cleanPath is StringUtils.cleanPath: "." and ".." elements resolved, a
// prefix up to the first ":" kept as it is, backslashes as slashes.
func cleanPath(p string) string {
	if p == "" {
		return p
	}
	normalized := strings.ReplaceAll(p, `\`, "/")
	pathToUse := normalized
	if !strings.Contains(pathToUse, ".") {
		return pathToUse
	}
	prefix := ""
	if prefixIndex := strings.Index(pathToUse, ":"); prefixIndex != -1 {
		prefix = pathToUse[:prefixIndex+1]
		if strings.Contains(prefix, "/") {
			prefix = ""
		} else {
			pathToUse = pathToUse[prefixIndex+1:]
		}
	}
	if strings.HasPrefix(pathToUse, "/") {
		prefix += "/"
		pathToUse = pathToUse[1:]
	}
	pathArray := delimitedList(pathToUse, "/")
	var elements []string // built back to front
	tops := 0
	for i := len(pathArray) - 1; i >= 0; i-- {
		switch element := pathArray[i]; {
		case element == ".":
		case element == "..":
			tops++
		case tops > 0:
			tops--
		default:
			elements = append([]string{element}, elements...)
		}
	}
	if len(pathArray) == len(elements) {
		return normalized
	}
	for ; tops > 0; tops-- {
		elements = append([]string{".."}, elements...)
	}
	if len(elements) == 1 && elements[0] == "" && !strings.HasSuffix(prefix, "/") {
		elements = append([]string{"."}, elements...)
	}
	return prefix + strings.Join(elements, "/")
}
