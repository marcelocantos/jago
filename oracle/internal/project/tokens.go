// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package project

import (
	"regexp"
	"strings"
	"time"
)

// timestampPattern matches an ISO-8601 date or date-time as one token, so
// a clock reading is one value however many of its digits changed.
const timestampPattern = `\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}(?::?\d{2})?)?)?`

// Token classes.
const (
	ClassUUID = "uuid"
	ClassTime = "time"
	ClassNum  = "num"
	ClassWord = "word"
	ClassSep  = "sep"
)

// A run of letters, digits and underscores with a letter in it is one
// word, even when it starts with digits: a random id (a session cookie's
// hex) starts with a digit or a letter by chance, and splitting it there
// would make its token count a matter of chance too (J72). A number is a
// run of digits not followed by a letter.
var tokenRE = regexp.MustCompile(`(?i)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})|(` +
	timestampPattern + `)|([0-9_]*[A-Za-z_][A-Za-z0-9_]*)|(\d+(?:\.\d+)?)|([^A-Za-z0-9_])`)

// Token is one piece of a string leaf.
type Token struct {
	Text  string
	Class string
}

// Tokenize splits a string into UUIDs, timestamps, numbers, words and
// single separator characters. Noise is tracked per token, so a value
// that embeds a generated id ("/transfers/<uuid>") keeps the rest of
// its text under comparison.
func Tokenize(s string) []Token {
	var out []Token
	for _, m := range tokenRE.FindAllStringSubmatchIndex(s, -1) {
		cls := ClassSep
		switch {
		case m[2] >= 0:
			cls = ClassUUID
		case m[4] >= 0:
			cls = ClassTime
		case m[6] >= 0:
			cls = ClassWord
		case m[8] >= 0:
			cls = ClassNum
		}
		out = append(out, Token{Text: s[m[0]:m[1]], Class: cls})
	}
	// Characters the pattern does not cover (non-ASCII letters) would be
	// lost; keep the tokenisation lossless by falling back to one token.
	n := 0
	for _, t := range out {
		n += len(t.Text)
	}
	if n != len(s) {
		return []Token{{Text: s, Class: ClassWord}}
	}
	return out
}

// Segments splits a word into its runs of ASCII digits and runs of other
// characters: "100px" is "100" and "px" (D56).
func Segments(s string) []string {
	var out []string
	start := 0
	for i := 1; i <= len(s); i++ {
		if i == len(s) || IsDigit(s[i]) != IsDigit(s[i-1]) {
			out = append(out, s[start:i])
			start = i
		}
	}
	return out
}

// IsDigit reports whether c is an ASCII digit.
func IsDigit(c byte) bool { return c >= '0' && c <= '9' }

// NormalizeToken gives a token's identity for correlation: instants are
// rewritten in one UTC form and UUIDs in lower case, so two renderings of
// the same generated value are the same value.
func NormalizeToken(t Token) string {
	switch t.Class {
	case ClassUUID:
		return strings.ToLower(t.Text)
	case ClassTime:
		if ts, ok := parseInstant(t.Text); ok {
			return ts
		}
	}
	return t.Text
}

// NormalizeLeaf applies NormalizeToken to a leaf that is one token.
func NormalizeLeaf(s string) string {
	toks := Tokenize(s)
	if len(toks) == 1 {
		return NormalizeToken(toks[0])
	}
	return s
}

func parseInstant(s string) (string, bool) {
	s2 := strings.Replace(s, " ", "T", 1)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04:05.999999999-07", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s2); err == nil {
			return t.UTC().Format("2006-01-02T15:04:05.000000000Z"), true
		}
	}
	return "", false
}
