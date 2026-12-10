// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import "strings"

// mark is a position in the stream: SnakeYAML's Mark without the snippet.
type mark struct {
	index, line, column int
}

// raise carries an error through the parser's stack as a panic; ComposeAll
// recovers it. It is the translation of SnakeYAML's exceptions.
type raise struct{ err *Error }

func throw(e *Error) { panic(raise{e}) }

func yamlException(problem string) *Error {
	return &Error{Class: "YAMLException", Problem: problem}
}

// markedError builds a MarkedYAMLException subclass. context and contextMark
// may be absent.
func markedError(class, context string, ctx *mark, problem string, at mark) *Error {
	e := &Error{Class: class, Context: context, Problem: problem, HasProblemMark: true, Line: at.line, Column: at.column}
	if ctx != nil {
		e.HasContextMark = true
		e.ContextLine, e.ContextColumn = ctx.line, ctx.column
	}
	return e
}

func scannerError(context string, ctx *mark, problem string, at mark) *Error {
	return markedError("ScannerException", context, ctx, problem, at)
}

// Character classes of scanner.Constant.

func isLinebr(c rune) bool       { return c == '\n' || c == 0x85 || c == 0x2028 || c == 0x2029 }
func isNullOrLinebr(c rune) bool { return c == 0 || c == '\r' || isLinebr(c) }
func isNullBlLinebr(c rune) bool { return c == ' ' || isNullOrLinebr(c) }
func isNullBlTLinebr(c rune) bool {
	return c == '\t' || isNullBlLinebr(c)
}
func isAlpha(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}
func isURIChar(c rune) bool {
	return isAlpha(c) || c < 128 && strings.IndexByte("-;/?:@&=+$,_.!~*'()[]%", byte(c)) >= 0
}

// has is Constant.has(c, additional): membership in a set plus extra chars.
func hasExtra(in bool, c rune, additional string) bool {
	return in || strings.ContainsRune(additional, c)
}

// isPrintable is StreamReader.isPrintable(int).
func isPrintable(c rune) bool {
	return c >= 0x20 && c <= 0x7E || c == 0x9 || c == 0xA || c == 0xD || c == 0x85 ||
		c >= 0xA0 && c <= 0xD7FF || c >= 0xE000 && c <= 0xFFFD || c >= 0x10000 && c <= 0x10FFFF
}

// reader is StreamReader. data is the window of loaded, not yet dropped code
// points; when chunks are loaded decides which error SnakeYAML reports first
// (see update), so loading is reproduced.
type reader struct {
	dec           *byteDecoder
	data          []rune
	base          int // code points dropped from the front of data
	pointer       int
	eof           bool
	index         int
	documentIndex int
	line          int
	column        int
}

func newReader(data []byte) *reader {
	return &reader{dec: newByteDecoder(data)}
}

func (r *reader) mark() mark { return mark{r.index, r.line, r.column} }

// ensureEnoughData is StreamReader.ensureEnoughData(size): one chunk is
// loaded if the window does not reach pointer+size, and the answer is given
// after that single attempt.
func (r *reader) ensureEnoughData(size int) bool {
	if !r.eof && r.pointer+size >= len(r.data) {
		r.update()
	}
	return r.pointer+size < len(r.data)
}

func (r *reader) update() {
	cps, eof, malformed := r.dec.readChunk()
	if malformed > 0 {
		throw(yamlException(javaMalformedMessage(malformed)))
	}
	if eof {
		r.eof = true
		return
	}
	for i, cp := range cps {
		if !isPrintable(cp) {
			throw(&Error{
				Class:     "ReaderException",
				Problem:   "special characters are not allowed",
				CodePoint: int(cp),
				Position:  r.base + len(r.data) + i,
			})
		}
	}
	if r.pointer > 8192 && r.pointer >= len(r.data)/2 {
		// Drop what has been consumed (into a new slice: earlier prefix
		// results stay valid), amortised against the consumed characters.
		nd := make([]rune, 0, len(r.data)-r.pointer+len(cps)+readChunkChars)
		r.data = append(nd, r.data[r.pointer:]...)
		r.base += r.pointer
		r.pointer = 0
	}
	r.data = append(r.data, cps...)
}

func (r *reader) forward1() { r.forward(1) }

func (r *reader) forward(length int) {
	for i := 0; i < length && r.ensureEnoughData(0); i++ {
		c := r.data[r.pointer]
		r.pointer++
		r.index++
		r.documentIndex++
		if isLinebr(c) || c == '\r' && r.ensureEnoughData(0) && r.data[r.pointer] != '\n' {
			r.line++
			r.column = 0
		} else if c != 0xFEFF {
			r.column++
		}
	}
}

func (r *reader) peek() rune {
	if r.ensureEnoughData(0) {
		return r.data[r.pointer]
	}
	return 0
}

func (r *reader) peekAt(index int) rune {
	if r.ensureEnoughData(index) {
		return r.data[r.pointer+index]
	}
	return 0
}

// prefix is StreamReader.prefix(length). The result aliases the reader's
// storage and must not be modified.
func (r *reader) prefix(length int) []rune {
	if length == 0 {
		return nil
	}
	if r.ensureEnoughData(length) {
		return r.data[r.pointer : r.pointer+length]
	}
	n := len(r.data) - r.pointer
	if n > length {
		n = length
	}
	if n < 0 {
		n = 0
	}
	return r.data[r.pointer : r.pointer+n]
}

// prefixIs reports prefix(len(s)) equals s (one prefix call, like Java's
// "---".equals(reader.prefix(3))).
func (r *reader) prefixIs(s string) bool { return runesEq(r.prefix(len(s)), s) }

func runesEq(p []rune, s string) bool {
	if len(p) != len(s) {
		return false
	}
	for i := range p {
		if p[i] != rune(s[i]) {
			return false
		}
	}
	return true
}

// prefixForward is StreamReader.prefixForward(length).
func (r *reader) prefixForward(length int) []rune {
	p := r.prefix(length)
	r.pointer += length
	r.index += length
	r.documentIndex += length
	r.column += length
	return p
}
