// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strconv"
	"unicode/utf8"
)

// This file is Boot's OriginTrackedPropertiesLoader: its own reading of
// the .properties syntax (not java.util.Properties), "#---" and "!---"
// document dividers, and "key[]=a,b" lists.

// document is one document of a config file: its keys in order and the
// values (a LinkedHashMap: a repeated key keeps its first position).
type document struct {
	keys []string
	vals map[string]pval
}

func newDocument() *document { return &document{vals: map[string]pval{}} }

func (d *document) put(k string, v pval) {
	if _, ok := d.vals[k]; !ok {
		d.keys = append(d.keys, k)
	}
	d.vals[k] = v
}

// decode reads bytes as a Java InputStreamReader would in the charset:
// ISO-8859-1 maps bytes to characters; UTF-8 replaces malformed input;
// US-ASCII replaces every byte above 0x7F.
func decode(data []byte, charset string) []rune {
	switch charset {
	case "UTF-8":
		out := make([]rune, 0, len(data))
		for len(data) > 0 {
			r, n := utf8.DecodeRune(data)
			out = append(out, r)
			data = data[n:]
		}
		return out
	case "US-ASCII":
		out := make([]rune, len(data))
		for i, b := range data {
			if b > 0x7F {
				out[i] = utf8.RuneError
			} else {
				out[i] = rune(b)
			}
		}
		return out
	}
	out := make([]rune, len(data))
	for i, b := range data {
		out[i] = rune(b)
	}
	return out
}

// propsReader is CharacterReader over a LineNumberReader: "\r\n" and "\r"
// read as "\n".
type propsReader struct {
	text        []rune
	pos         int
	column      int
	escaped     bool
	char        rune // -1 at end of input
	lastComment rune // lastLineCommentPrefixCharacter
}

func (r *propsReader) next() rune {
	if r.pos >= len(r.text) {
		return -1
	}
	c := r.text[r.pos]
	r.pos++
	if c == '\r' {
		if r.pos < len(r.text) && r.text[r.pos] == '\n' {
			r.pos++
		}
		return '\n'
	}
	return c
}

func (r *propsReader) read(readEscaped bool) (bool, error) {
	r.escaped = false
	r.char = r.next()
	r.column++
	if r.column == 0 {
		r.skipWhitespace()
	}
	if readEscaped && r.char == '\\' {
		r.escaped = true
		if err := r.readEscaped(); err != nil {
			return false, err
		}
	} else if r.char == '\n' {
		r.column = -1
	}
	return r.char != -1, nil
}

func (r *propsReader) skipWhitespace() {
	for r.isWhiteSpace() {
		r.char = r.next()
		r.column++
	}
}

func (r *propsReader) skipComment() {
	for r.char != '\n' && r.char != -1 {
		r.char = r.next()
	}
	r.column = -1
}

func (r *propsReader) readEscaped() error {
	r.char = r.next()
	switch r.char {
	case 't':
		r.char = '\t'
	case 'r':
		r.char = '\r'
	case 'n':
		r.char = '\n'
	case 'f':
		r.char = '\f'
	case '\n':
		r.column = -1
		_, err := r.read(true)
		return err
	case 'u':
		var v rune
		for i := 0; i < 4; i++ {
			d := r.next()
			switch {
			case d >= '0' && d <= '9':
				v = v<<4 + d - '0'
			case d >= 'a' && d <= 'f':
				v = v<<4 + d - 'a' + 10
			case d >= 'A' && d <= 'F':
				v = v<<4 + d - 'A' + 10
			default:
				return errorf("Malformed \\uxxxx encoding.")
			}
		}
		r.char = v
	}
	return nil
}

func (r *propsReader) isWhiteSpace() bool {
	return !r.escaped && (r.char == ' ' || r.char == '\t' || r.char == '\f')
}
func (r *propsReader) isEndOfLine() bool     { return r.char == -1 || (!r.escaped && r.char == '\n') }
func (r *propsReader) isListDelimiter() bool { return !r.escaped && r.char == ',' }
func (r *propsReader) isPropertyDelimiter() bool {
	return !r.escaped && (r.char == '=' || r.char == ':')
}
func (r *propsReader) isCommentPrefix() bool { return !r.escaped && (r.char == '#' || r.char == '!') }

// parseProperties loads the documents of a .properties file.
func parseProperties(data []byte, charset string) ([]*document, error) {
	if charset == "" {
		charset = "ISO-8859-1"
	}
	r := &propsReader{text: decode(data, charset), column: -1}
	var docs []*document
	doc := newDocument()
	contains := func(d *document) bool {
		for _, o := range docs {
			if o == d {
				return true
			}
		}
		return false
	}
	for {
		more, err := r.read(true)
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
		if r.isCommentPrefix() {
			prefix := r.char
			if r.isNewDocument() {
				if len(doc.keys) > 0 {
					docs = append(docs, doc)
				}
				doc = newDocument()
			} else {
				if len(doc.keys) == 0 && len(docs) > 0 {
					doc = docs[len(docs)-1]
					docs = docs[:len(docs)-1]
				}
				r.lastComment = prefix
				r.skipComment()
			}
		} else {
			r.lastComment = -1
			if err := r.loadKeyAndValue(doc); err != nil {
				return nil, err
			}
		}
	}
	if len(doc.keys) > 0 && !contains(doc) {
		docs = append(docs, doc)
	}
	return docs, nil
}

func (r *propsReader) loadKeyAndValue(doc *document) error {
	key, err := r.loadKey()
	if err != nil {
		return err
	}
	key = javaTrim(key)
	putKey := func(k string, v string) {
		if k != "" {
			doc.put(k, str(v))
		}
	}
	if len(key) >= 2 && key[len(key)-2:] == "[]" {
		key = key[:len(key)-2]
		for index := 0; ; index++ {
			v, err := r.loadValue(true)
			if err != nil {
				return err
			}
			putKey(key+"["+strconv.Itoa(index)+"]", v)
			if !r.isEndOfLine() {
				if _, err := r.read(true); err != nil {
					return err
				}
			}
			if r.isEndOfLine() {
				return nil
			}
		}
	}
	v, err := r.loadValue(false)
	if err != nil {
		return err
	}
	putKey(key, v)
	return nil
}

func (r *propsReader) loadKey() (string, error) {
	var buf []rune
	previousWhitespace := false
	for !r.isEndOfLine() {
		if r.isPropertyDelimiter() {
			_, err := r.read(true)
			return javaString(buf), err
		}
		if !r.isWhiteSpace() && previousWhitespace {
			return javaString(buf), nil
		}
		previousWhitespace = r.isWhiteSpace()
		buf = append(buf, r.char)
		if _, err := r.read(true); err != nil {
			return "", err
		}
	}
	return javaString(buf), nil
}

func (r *propsReader) loadValue(splitLists bool) (string, error) {
	var buf []rune
	for r.isWhiteSpace() && !r.isEndOfLine() {
		if _, err := r.read(true); err != nil {
			return "", err
		}
	}
	for !r.isEndOfLine() && !(splitLists && r.isListDelimiter()) {
		buf = append(buf, r.char)
		if _, err := r.read(true); err != nil {
			return "", err
		}
	}
	return javaString(buf), nil
}

// isNewDocument reads the rest of a comment line that may be a divider:
// "#---" or "!---" in column 0, followed by white space only, and not
// right after a comment line with the same prefix.
func (r *propsReader) isNewDocument() bool {
	if r.lastComment == r.char {
		return false
	}
	result := r.column == 0
	for i := 0; i < 3 && result; i++ {
		r.read(false)
		result = r.char == '-'
	}
	if !r.isEndOfLine() {
		r.read(false)
		for r.isWhiteSpace() {
			r.read(false)
		}
	}
	return result && r.isEndOfLine()
}

// javaString is new String(chars): UTF-16 code units, surrogate pairs
// joined; a lone surrogate (only \u escapes make one) becomes U+FFFD.
func javaString(units []rune) string {
	out := make([]rune, 0, len(units))
	for i := 0; i < len(units); i++ {
		c := units[i]
		if c >= 0xD800 && c <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
			out = append(out, 0x10000+(c-0xD800)<<10+(units[i+1]-0xDC00))
			i++
			continue
		}
		if c >= 0xD800 && c <= 0xDFFF {
			c = utf8.RuneError
		}
		out = append(out, c)
	}
	return string(out)
}
