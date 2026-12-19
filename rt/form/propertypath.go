// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form

import "strings"

// maxNestedPathDepth is DataBinder's default.
const maxNestedPathDepth = 100

// propertyPath is Spring 7.1's PropertyPath.parse(name).canonicalName():
// dot-separated names, each with any number of [keys], a key written
// plain or quoted. ok is false where Spring throws
// InvalidPropertyPathException, which the data binder answers by dropping
// the field without recording it.
func propertyPath(name string) (canonical string, ok bool) {
	if name == "" {
		return "", true
	}
	var (
		out, keys strings.Builder
		segments  int
		start, i  int
		// end is where the segment's name ends: at its first '['.
		end = -1
	)
	segment := func() bool {
		if segments > maxNestedPathDepth {
			return false
		}
		if start == end && keys.Len() == 0 {
			return false
		}
		if segments > 0 {
			out.WriteByte('.')
		}
		segments++
		out.WriteString(name[start:end])
		out.WriteString(keys.String())
		keys.Reset()
		end = -1
		return true
	}
	key := func(k string) {
		keys.WriteByte('[')
		if q := canonicalQuote(k); q != 0 {
			keys.WriteByte(q)
			keys.WriteString(k)
			keys.WriteByte(q)
		} else {
			keys.WriteString(k)
		}
		keys.WriteByte(']')
	}
	const (
		inName = iota
		indexOpen
		rawKey
		quotedKey
		quoteClosed
		afterIndex
	)
	state, keyStart, depth, quote := inName, 0, 0, byte(0)
	// Every delimiter is ASCII, so bytes serve for Java's chars.
	for ; i < len(name); i++ {
		c := name[i]
		switch state {
		case inName:
			switch c {
			case '.':
				end = i
				if !segment() {
					return "", false
				}
				start = i + 1
			case '[':
				end, state = i, indexOpen
			case ']':
				return "", false
			}
		case indexOpen:
			switch c {
			case ']':
				key("")
				state = afterIndex
			case '\'', '"':
				quote, keyStart, state = c, i+1, quotedKey
			default:
				keyStart, depth, state = i, 0, rawKey
				if c == '[' {
					depth = 1
				}
			}
		case rawKey:
			switch c {
			case '[':
				depth++
			case ']':
				if depth == 0 {
					key(name[keyStart:i])
					state = afterIndex
				} else {
					depth--
				}
			case '\'', '"':
				return "", false
			}
		case quotedKey:
			if c == quote {
				key(name[keyStart:i])
				state = quoteClosed
			}
		case quoteClosed:
			if c != ']' {
				return "", false
			}
			state = afterIndex
		case afterIndex:
			switch c {
			case '.':
				if !segment() {
					return "", false
				}
				start, state = i+1, inName
			case '[':
				state = indexOpen
			default:
				return "", false
			}
		}
	}
	switch state {
	case inName:
		end = len(name)
	case afterIndex:
	default:
		return "", false // an unclosed index
	}
	if !segment() {
		return "", false
	}
	return out.String(), true
}

// canonicalQuote is the quote a key keeps in its canonical form: none,
// unless the key holds a quote or unbalanced brackets.
func canonicalQuote(key string) byte {
	depth, balanced := 0, true
	for i := range len(key) {
		switch key[i] {
		case '[':
			depth++
		case ']':
			if depth--; depth < 0 {
				balanced = false
			}
		}
	}
	single, double := strings.ContainsRune(key, '\''), strings.ContainsRune(key, '"')
	switch {
	case balanced && depth == 0 && !single && !double:
		return 0
	case single && !double:
		return '"'
	}
	return '\''
}

// canonicalName is PropertyPath.canonicalNameOrOriginal, which Spring
// applies to the allowed-fields list.
func canonicalName(name string) string {
	if c, ok := propertyPath(name); ok {
		return c
	}
	return name
}
