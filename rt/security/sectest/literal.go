// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// Java string literals in the committed encoder inputs and recorded
// results: JSON string literals whose \uXXXX escapes are UTF-16 code
// units, so a lone surrogate survives (encoding/json would turn it into
// U+FFFD). The value is a Java String as rt/java stores it (WTF-8).

// ParseJavaLiteral reads one literal ("..." with JSON escapes); the
// literal null is java.NullString.
func ParseJavaLiteral(s string) (string, error) {
	if s == "null" {
		return java.NullString, nil
	}
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", fmt.Errorf("not a string literal: %.40q", s)
	}
	units := []uint16{}
	body := s[1 : len(s)-1]
	for i := 0; i < len(body); {
		c := body[i]
		if c != '\\' {
			r, n := decodeRune(body[i:])
			if r >= 0x10000 {
				units = append(units, uint16(0xD800+((r-0x10000)>>10)), uint16(0xDC00+((r-0x10000)&0x3FF)))
			} else {
				units = append(units, uint16(r))
			}
			i += n
			continue
		}
		if i+1 >= len(body) {
			return "", fmt.Errorf("dangling escape in %.40q", s)
		}
		switch e := body[i+1]; e {
		case 'n':
			units = append(units, '\n')
		case 't':
			units = append(units, '\t')
		case 'r':
			units = append(units, '\r')
		case 'b':
			units = append(units, '\b')
		case 'f':
			units = append(units, '\f')
		case '/', '"', '\\':
			units = append(units, uint16(e))
		case 'u':
			if i+6 > len(body) {
				return "", fmt.Errorf("short \\u escape in %.40q", s)
			}
			v, err := strconv.ParseUint(body[i+2:i+6], 16, 16)
			if err != nil {
				return "", fmt.Errorf("bad \\u escape in %.40q", s)
			}
			units = append(units, uint16(v))
			i += 4
		default:
			return "", fmt.Errorf("unknown escape \\%c in %.40q", e, s)
		}
		i += 2
	}
	return java.StringValueOfChars(units), nil
}

func decodeRune(s string) (rune, int) {
	for n := 1; n <= 4 && n <= len(s); n++ {
		if r := []rune(s[:n]); len(r) == 1 && r[0] != 0xFFFD {
			return r[0], n
		}
	}
	return rune(s[0]), 1
}

// QuoteJava writes a Java String as a literal ParseJavaLiteral reads:
// printable ASCII as itself, everything else as \u escapes of its code
// units; java.NullString as null.
func QuoteJava(s string) string {
	if s == java.NullString {
		return "null"
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range java.StringToCharArray(s) {
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(byte(c))
		case c < 0x20 || c > 0x7e:
			fmt.Fprintf(&b, "\\u%04x", c)
		default:
			b.WriteByte(byte(c))
		}
	}
	b.WriteByte('"')
	return b.String()
}

// SplitJavaLiterals splits a line of literals separated by spaces or
// tabs; a line that is empty or starts with '#' has none.
func SplitJavaLiterals(line string) ([]string, error) {
	var out []string
	if line == "" || line[0] == '#' {
		return nil, nil
	}
	for i := 0; i < len(line); {
		if line[i] == ' ' || line[i] == '\t' {
			i++
			continue
		}
		if strings.HasPrefix(line[i:], "null") {
			out = append(out, java.NullString)
			i += 4
			continue
		}
		if line[i] != '"' {
			return nil, fmt.Errorf("unexpected %q in %.60q", line[i], line)
		}
		j := i + 1
		for j < len(line) && line[j] != '"' {
			if line[j] == '\\' {
				j++
			}
			j++
		}
		if j >= len(line) {
			return nil, fmt.Errorf("unterminated literal in %.60q", line)
		}
		v, err := ParseJavaLiteral(line[i : j+1])
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		i = j + 1
	}
	return out, nil
}
