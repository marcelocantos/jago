// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"maps"
)

// astralSample stands for every character outside the BMP in a witnessed
// escape table: Jackson writes them all raw or all as surrogate escapes.
const astralSample = "\U0001F600"

const astralEscape = `\uD83D\uDE00`

// jsonStrings writes values as the app's Jackson mapper does: compact,
// with no trailing newline, object keys in sorted order, and strings
// escaped from the table the witness measured.
type jsonStrings struct {
	escapes map[rune]string
	astral  bool // write astral characters as surrogate escapes
}

// CheckJSONEscapes accepts only a table whose entries are JSON escapes of
// single characters, that escapes the quote and the backslash, and whose
// astral entry, if any, is the sample's surrogate escape.
func CheckJSONEscapes(table map[string]string) error {
	if table[`"`] != `\"` || table[`\`] != `\\` {
		return fmt.Errorf("unmeasured JSON string writing: regenerate the witness with this compiler")
	}
	for _, from := range slices.Sorted(maps.Keys(table)) {
		to := table[from]
		r, n := utf8.DecodeRuneInString(from)
		if n != len(from) || r == utf8.RuneError {
			return fmt.Errorf("invalid JSON escape key %q", from)
		}
		if r >= 0x10000 {
			if from != astralSample || to != astralEscape {
				return fmt.Errorf("unsupported JSON escape of %q", from)
			}
			continue
		}
		switch {
		case len(to) == 2 && to[0] == '\\' && slices.Contains([]byte(`"\/bfnrt`), to[1]):
		case len(to) == 6 && to[:2] == `\u`:
			if v, err := strconv.ParseUint(to[2:], 16, 16); err != nil || rune(v) != r {
				return fmt.Errorf("invalid JSON escape of %q: %q", from, to)
			}
		default:
			return fmt.Errorf("invalid JSON escape of %q: %q", from, to)
		}
	}
	return nil
}

func newJSONStrings(table map[string]string) (*jsonStrings, error) {
	if err := CheckJSONEscapes(table); err != nil {
		return nil, err
	}
	j := &jsonStrings{escapes: map[rune]string{}}
	for from, to := range table {
		if from == astralSample {
			j.astral = true
			continue
		}
		r, _ := utf8.DecodeRuneInString(from)
		j.escapes[r] = to
	}
	return j, nil
}

const hexUpper = "0123456789ABCDEF"

func (j *jsonStrings) appendString(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == utf8.RuneError && n == 1:
			// PostgreSQL text is valid UTF-8; a Java string never is not.
			panic("jpa: invalid UTF-8 in a JSON string")
		case r >= 0x10000 && j.astral:
			r -= 0x10000
			for _, u := range []rune{0xD800 + r>>10, 0xDC00 + r&0x3FF} {
				b = append(b, '\\', 'u', hexUpper[u>>12&0xF], hexUpper[u>>8&0xF], hexUpper[u>>4&0xF], hexUpper[u&0xF])
			}
		default:
			if to, ok := j.escapes[r]; ok {
				b = append(b, to...)
			} else {
				b = utf8.AppendRune(b, r)
			}
		}
	}
	return append(b, '"')
}

// appendValue writes the value kinds the read lane builds. Any other kind
// is a compiler fault, reported rather than guessed at.
func (j *jsonStrings) appendValue(b []byte, v any) []byte {
	switch v := v.(type) {
	case nil:
		return append(b, "null"...)
	case bool:
		return strconv.AppendBool(b, v)
	case string:
		return j.appendString(b, v)
	case int:
		return strconv.AppendInt(b, int64(v), 10)
	case int32:
		return strconv.AppendInt(b, int64(v), 10)
	case int64:
		return strconv.AppendInt(b, v, 10)
	case object:
		return j.appendObject(b, v)
	case map[string]any:
		return j.appendObject(b, v)
	case []object:
		b = append(b, '[')
		for i, e := range v {
			if i > 0 {
				b = append(b, ',')
			}
			b = j.appendObject(b, e)
		}
		return append(b, ']')
	case []any:
		b = append(b, '[')
		for i, e := range v {
			if i > 0 {
				b = append(b, ',')
			}
			b = j.appendValue(b, e)
		}
		return append(b, ']')
	default:
		panic(fmt.Sprintf("jpa: unresolved JSON value %T", v))
	}
}

func (j *jsonStrings) appendObject(b []byte, o map[string]any) []byte {
	b = append(b, '{')
	for i, k := range slices.Sorted(maps.Keys(o)) {
		if i > 0 {
			b = append(b, ',')
		}
		b = j.appendString(b, k)
		b = append(b, ':')
		b = j.appendValue(b, o[k])
	}
	return append(b, '}')
}
