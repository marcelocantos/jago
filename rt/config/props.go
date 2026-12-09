// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strconv"
	"strings"
)

// document is one document of a config file: its properties in file
// order, and the name Boot gives the property source.
type document struct {
	keys   []string
	values map[string]string
}

func newDocument() *document { return &document{values: map[string]string{}} }

func (d *document) put(k, v string) {
	if _, ok := d.values[k]; !ok {
		d.keys = append(d.keys, k)
	}
	d.values[k] = v
}

// parseProperties reads a .properties file as Boot does: java.util.Properties
// syntax, bytes read as ISO-8859-1 (so UTF-8 text in the file is
// misread exactly as Boot misreads it), and "#---" lines split the
// file into documents. Empty documents are dropped.
func parseProperties(data []byte) ([]*document, error) {
	text := make([]rune, len(data))
	for i, b := range data {
		text[i] = rune(b)
	}
	lines := splitLines(text)
	var docs []*document
	cur := newDocument()
	flush := func() {
		if len(cur.keys) > 0 {
			docs = append(docs, cur)
		}
		cur = newDocument()
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if isDocumentDivider(line) {
			flush()
			continue
		}
		trimmed := strings.TrimLeft(string(line), " \t\f")
		if trimmed == "" || trimmed[0] == '#' || trimmed[0] == '!' {
			continue
		}
		logical := []rune(trimmed)
		// A line ending in an odd number of backslashes continues.
		for endsWithContinuation(logical) && i+1 < len(lines) {
			logical = logical[:len(logical)-1]
			i++
			logical = append(logical, []rune(strings.TrimLeft(string(lines[i]), " \t\f"))...)
		}
		if endsWithContinuation(logical) {
			logical = logical[:len(logical)-1]
		}
		k, v, err := splitKeyValue(logical)
		if err != nil {
			return nil, err
		}
		cur.put(k, v)
	}
	flush()
	return docs, nil
}

func splitLines(text []rune) [][]rune {
	var lines [][]rune
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			lines = append(lines, text[start:i])
			start = i + 1
		case '\r':
			lines = append(lines, text[start:i])
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// isDocumentDivider reports whether line is "#---" in column 0 followed
// only by white space.
func isDocumentDivider(line []rune) bool {
	s := string(line)
	rest, ok := strings.CutPrefix(s, "#---")
	return ok && strings.Trim(rest, " \t\f") == ""
}

func endsWithContinuation(r []rune) bool {
	n := 0
	for i := len(r) - 1; i >= 0 && r[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func splitKeyValue(line []rune) (string, string, error) {
	i := 0
	var key []rune
	for i < len(line) {
		c := line[i]
		if c == '\\' {
			r, n, err := unescape(line, i)
			if err != nil {
				return "", "", err
			}
			key = append(key, r)
			i += n
			continue
		}
		if c == '=' || c == ':' || c == ' ' || c == '\t' || c == '\f' {
			break
		}
		key = append(key, c)
		i++
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == '\f') {
		i++
	}
	if i < len(line) && (line[i] == '=' || line[i] == ':') {
		i++
		for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == '\f') {
			i++
		}
	}
	var val []rune
	for i < len(line) {
		if line[i] == '\\' {
			r, n, err := unescape(line, i)
			if err != nil {
				return "", "", err
			}
			val = append(val, r)
			i += n
			continue
		}
		val = append(val, line[i])
		i++
	}
	return string(key), string(val), nil
}

// unescape reads the escape that starts at line[i] and returns the rune
// and the number of runes consumed.
func unescape(line []rune, i int) (rune, int, error) {
	if i+1 >= len(line) {
		return '\\', 1, nil
	}
	switch c := line[i+1]; c {
	case 't':
		return '\t', 2, nil
	case 'n':
		return '\n', 2, nil
	case 'r':
		return '\r', 2, nil
	case 'f':
		return '\f', 2, nil
	case 'u':
		if i+6 > len(line) {
			return 0, 0, fmt.Errorf("config: malformed \\uxxxx encoding in a properties file")
		}
		n, err := strconv.ParseUint(string(line[i+2:i+6]), 16, 32)
		if err != nil {
			return 0, 0, fmt.Errorf("config: malformed \\uxxxx encoding in a properties file")
		}
		return rune(n), 6, nil
	default:
		return c, 2, nil
	}
}
