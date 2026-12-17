// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Placeholders for a value in a JSON layout.
const (
	layoutString = `"?"`
	layoutNumber = `0`
)

// JSONLayout is a JSON document's bytes with each value that the parsed
// body already compares replaced by a placeholder: a string value written
// in its plain form becomes "?" and a number 0. Everything else stays as
// it was sent: whitespace (a trailing newline), object keys and their
// order (a repeated key), separators, true, false, null, and a string
// value written in any other form (an escaped "<", "\/"). A body's layout
// and its parsed value together are its bytes (D54): equal layouts and
// equal values mean equal bytes, and a masked value is masked in the
// parsed body without hiding the bytes around it.
func JSONLayout(raw string) (string, error) {
	var b strings.Builder
	var stack []byte
	expectKey := false
	for i := 0; i < len(raw); {
		c := raw[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			b.WriteByte(c)
			i++
		case c == '{' || c == '[':
			stack = append(stack, c)
			expectKey = c == '{'
			b.WriteByte(c)
			i++
		case c == '}' || c == ']':
			if len(stack) == 0 {
				return "", fmt.Errorf("unbalanced %q at byte %d", c, i)
			}
			stack = stack[:len(stack)-1]
			expectKey = false
			b.WriteByte(c)
			i++
		case c == ',':
			expectKey = len(stack) > 0 && stack[len(stack)-1] == '{'
			b.WriteByte(c)
			i++
		case c == ':':
			expectKey = false
			b.WriteByte(c)
			i++
		case c == '"':
			j := i + 1
			for j < len(raw) && raw[j] != '"' {
				if raw[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(raw) {
				return "", fmt.Errorf("unterminated string at byte %d", i)
			}
			lit := raw[i : j+1]
			switch {
			case expectKey:
				b.WriteString(lit)
			case isPlainString(lit):
				b.WriteString(layoutString)
			default:
				b.WriteString(lit)
			}
			i = j + 1
		case c == '-' || (c >= '0' && c <= '9'):
			j := i
			for j < len(raw) && strings.IndexByte("+-.eE0123456789", raw[j]) >= 0 {
				j++
			}
			b.WriteString(layoutNumber)
			i = j
		case c >= 'a' && c <= 'z':
			j := i
			for j < len(raw) && raw[j] >= 'a' && raw[j] <= 'z' {
				j++
			}
			b.WriteString(raw[i:j])
			i = j
		default:
			return "", fmt.Errorf("unexpected %q at byte %d", c, i)
		}
	}
	return b.String(), nil
}

// isPlainString reports whether a JSON string literal is the plain
// encoding of its value: escapes only where JSON requires them (quote,
// backslash, control characters), nothing HTML-escaped.
func isPlainString(lit string) bool {
	var s string
	if err := json.Unmarshal([]byte(lit), &s); err != nil {
		return false
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return false
	}
	return strings.TrimSuffix(buf.String(), "\n") == lit
}
