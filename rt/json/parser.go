// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
)

// The tokenizer follows jackson-core's UTF8StreamJsonParser step for
// step, because where and when Jackson notices a problem is observable:
// a string value is scanned lazily, the first token of a property's
// value is scanned together with its name, and each error site reports
// either the current position, the position before it, or the start of
// the token. Each of those shows up in the message Spring surfaces.

type tokenKind uint8

const (
	tkNone tokenKind = iota // no token: before the first, or after the end of input
	tkStartObject
	tkEndObject
	tkStartArray
	tkEndArray
	tkFieldName
	tkString
	tkInt
	tkFloat
	tkTrue
	tkFalse
	tkNull
)

var tokenNames = [...]string{"null", "START_OBJECT", "END_OBJECT", "START_ARRAY", "END_ARRAY", "FIELD_NAME",
	"VALUE_STRING", "VALUE_NUMBER_INT", "VALUE_NUMBER_FLOAT", "VALUE_TRUE", "VALUE_FALSE", "VALUE_NULL"}

func (t tokenKind) String() string { return tokenNames[t] }

func (t tokenKind) scalar() bool { return t >= tkString }

// shape is the description DeserializationContext uses for the token
// in "Cannot deserialize value of type X from <shape>".
func (t tokenKind) shape() string {
	switch t {
	case tkStartObject, tkEndObject, tkFieldName:
		return "Object value"
	case tkStartArray, tkEndArray:
		return "Array value"
	case tkTrue, tkFalse:
		return "Boolean value"
	case tkFloat:
		return "Floating-point value"
	case tkInt:
		return "Integer value"
	case tkString:
		return "String value"
	case tkNull:
		return "Null value"
	}
	return "[Unavailable value]"
}

// Limits jackson-core applies to its input (StreamReadConstraints).
type readLimits struct {
	maxDepth, maxNumber, maxString, maxName int
}

var defaultLimits = readLimits{maxDepth: 1000, maxNumber: 1000, maxString: 20000000, maxName: 50000}

type frame struct {
	array    bool
	root     bool
	row, col int // where the scope started
	index    int // JsonReadContext._index: -1 before the first entry
}

func (f *frame) typeDesc() string {
	switch {
	case f.root:
		return "root"
	case f.array:
		return "Array"
	}
	return "Object"
}

type parser struct {
	in       []byte
	pos      int
	row      int // 1-based
	rowStart int
	limits   readLimits

	cur     tokenKind
	pending tokenKind // the value token scanned along with a field name
	tokRow  int
	tokCol  int
	// offsets is set in Jackson 3 mode: errors locate by byte offset.
	offsets    *offsets
	nameRow    int
	nameCol    int
	incomplete bool // the current (or pending) string value has not been scanned
	name       string
	str        string
	num        string // text of the current number token
	stack      []frame
}

func newParser(in []byte, limits readLimits) *parser {
	p := &parser{in: in, row: 1, limits: limits}
	// ByteSourceJsonBootstrapper skips a UTF-8 byte order mark; other
	// encodings are detected there too and are not supported here.
	if len(in) >= 3 && in[0] == 0xEF && in[1] == 0xBB && in[2] == 0xBF {
		p.pos = 3
		p.rowStart = 0 // Jackson counts the BOM bytes in the column
	}
	p.stack = append(p.stack, frame{root: true, index: -1})
	return p
}

// utf16Input reports whether Jackson's encoding detection would decode
// the input as UTF-16 or UTF-32 rather than UTF-8.
func utf16Input(in []byte) bool {
	if len(in) >= 2 {
		if (in[0] == 0xFE && in[1] == 0xFF) || (in[0] == 0xFF && in[1] == 0xFE) {
			return true
		}
		if in[0] == 0 || in[1] == 0 {
			return true
		}
	}
	return false
}

func (p *parser) top() *frame { return &p.stack[len(p.stack)-1] }

// ---- errors

func (p *parser) errCur(class, msg string) *Error {
	return &Error{Class: class, Original: msg, Line: p.row, Column: p.pos - p.rowStart + 1, offsets: p.offsets}
}

// errPrev reports at the character just consumed (Jackson's
// _currentLocationMinusOne).
func (p *parser) errPrev(class, msg string) *Error {
	return &Error{Class: class, Original: msg, Line: p.row, Column: p.pos - p.rowStart, offsets: p.offsets}
}

// errTok reports at the start of the token being scanned.
func (p *parser) errTok(class, msg string) *Error {
	return &Error{Class: class, Original: msg, Line: p.tokRow, Column: p.tokCol, offsets: p.offsets}
}

// markerDesc describes where an open array or object started. Jackson
// 3 keeps no offset for it.
func (p *parser) markerDesc(row, col int) string {
	if p.offsets != nil {
		return unknownOffset
	}
	return locationDesc(row, col)
}

// tokenLocation is JsonParser.currentTokenLocation().
func (p *parser) tokenLocation() (int, int) {
	if p.cur == tkFieldName {
		return p.nameRow, p.nameCol
	}
	return p.tokRow, p.tokCol
}

func (p *parser) eof(suffix string) *Error {
	return p.errCur(ClassEOF, "Unexpected end-of-input"+suffix)
}

func isISOControl(c int) bool { return c <= 0x1F || (c >= 0x7F && c <= 0x9F) }

// charDesc is ParserMinimalBase._getCharDesc.
func charDesc(ch int) string {
	c := ch & 0xFFFF
	if isISOControl(c) {
		return "(CTRL-CHAR, code " + strconv.Itoa(ch) + ")"
	}
	if ch > 255 {
		return "'" + javaChar(c) + "' (code " + strconv.Itoa(ch) + " / 0x" + strconv.FormatInt(int64(ch), 16) + ")"
	}
	return "'" + javaChar(c) + "' (code " + strconv.Itoa(ch) + ")"
}

// javaChar renders one UTF-16 code unit as Go text (WTF-8 for a lone surrogate).
func javaChar(c int) string {
	var b unitBuilder
	b.unit(uint16(c))
	return b.String()
}

func (p *parser) unexpectedChar(ch int, comment string) *Error {
	return p.errPrev(ClassParse, "Unexpected character ("+charDesc(ch)+"): "+comment)
}

func (p *parser) unexpectedNumberChar(ch int, comment string) *Error {
	return p.errPrev(ClassParse, "Unexpected character ("+charDesc(ch)+") in numeric value: "+comment)
}

func hex(c int) string { return strconv.FormatInt(int64(c), 16) }

// decodeCharForError is UTF8StreamJsonParser._decodeCharForError: the
// character a byte starts, for use in a message. It consumes the
// continuation bytes.
func (p *parser) decodeCharForError(first int) (int, *Error) {
	c := first & 0xFF
	if c <= 0x7F {
		return c, nil
	}
	var needed int
	switch {
	case c&0xE0 == 0xC0:
		c &= 0x1F
		needed = 1
	case c&0xF0 == 0xE0:
		c &= 0x0F
		needed = 2
	case c&0xF8 == 0xF0:
		c &= 0x07
		needed = 3
	default:
		return 0, p.errCur(ClassParse, "Invalid UTF-8 start byte 0x"+hex(c))
	}
	for i := 0; i < needed; i++ {
		if p.pos >= len(p.in) {
			return 0, p.eof(" in " + p.cur.String())
		}
		d := int(p.in[p.pos])
		p.pos++
		if d&0xC0 != 0x80 {
			return 0, p.errCur(ClassParse, "Invalid UTF-8 middle byte 0x"+hex(d))
		}
		c = c<<6 | d&0x3F
	}
	return c, nil
}

// Java's Character.isJavaIdentifierStart and isJavaIdentifierPart, on a
// UTF-16 code unit.
func javaIdentStart(c int) bool {
	r := rune(c & 0xFFFF)
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Sc, r) || unicode.Is(unicode.Pc, r)
}

func javaIdentPart(c int) bool {
	r := rune(c & 0xFFFF)
	if javaIdentStart(c) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Cf, r) {
		return true
	}
	return r <= 0x08 || (r >= 0x0E && r <= 0x1B) || (r >= 0x7F && r <= 0x9F)
}

const validJSONTokens = "(JSON String, Number, Array, Object or token 'null', 'true' or 'false')"

// maxErrorTokenLength is ErrorReportConfiguration's default.
const maxErrorTokenLength = 256

func (p *parser) invalidToken(matched string) *Error {
	var sb unitBuilder
	sb.WriteString(matched)
	n := len([]rune(matched))
	for p.pos < len(p.in) {
		i := int(p.in[p.pos])
		p.pos++
		c, err := p.decodeCharForError(i)
		if err != nil {
			return err
		}
		if !javaIdentPart(c) {
			break
		}
		sb.unit(uint16(c))
		n++
		if n >= maxErrorTokenLength {
			sb.WriteString("...")
			break
		}
	}
	return p.errTok(ClassParse, "Unrecognized token '"+sb.String()+"': was expecting "+validJSONTokens)
}

// ---- white space and structure

func (p *parser) newline() {
	p.row++
	p.rowStart = p.pos
	if p.offsets != nil {
		p.offsets.rowStarts = append(p.offsets.rowStarts, p.rowStart)
	}
}

// skipSpace consumes white space and returns the next byte (consumed),
// or -1 at the end of input.
func (p *parser) skipSpace() (int, *Error) {
	for p.pos < len(p.in) {
		c := int(p.in[p.pos])
		p.pos++
		if c > ' ' {
			if c == '/' {
				return 0, p.unexpectedChar(c, "maybe a (non-standard) comment? (not recognized as one since Feature 'ALLOW_COMMENTS' not enabled for parser)")
			}
			return c, nil
		}
		switch c {
		case ' ', '\t':
		case '\n':
			p.newline()
		case '\r':
			if p.pos < len(p.in) && p.in[p.pos] == '\n' {
				p.pos++
			}
			p.newline()
		default:
			return 0, p.errCur(ClassParse, "Illegal character ("+charDesc(c)+"): only regular white space (\\r, \\n, \\t) is allowed between tokens")
		}
	}
	return -1, nil
}

// skipWSOrEnd is _skipWSOrEnd: end of input is an error unless at the root.
func (p *parser) skipWSOrEnd() (int, *Error) {
	c, err := p.skipSpace()
	if err != nil {
		return 0, err
	}
	if c < 0 {
		if f := p.top(); !f.root {
			marker := "Object"
			if f.array {
				marker = "Array"
			}
			return 0, p.eof(": expected close marker for " + marker + " (start marker at " + p.markerDesc(f.row, f.col) + ")")
		}
	}
	return c, nil
}

// skipWS is _skipWS: a character must follow.
func (p *parser) skipWS() (int, *Error) {
	c, err := p.skipSpace()
	if err != nil {
		return 0, err
	}
	if c < 0 {
		return 0, p.errCur(ClassParse, "Unexpected end-of-input within/between "+p.top().typeDesc()+" entries")
	}
	return c, nil
}

func (p *parser) skipColon() (int, *Error) {
	c, err := p.skipSpace()
	if err != nil {
		return 0, err
	}
	if c < 0 {
		return 0, p.eof(" within/between " + p.top().typeDesc() + " entries")
	}
	if c != ':' {
		return 0, p.unexpectedChar(c, "was expecting a colon to separate field name and value")
	}
	c, err = p.skipSpace()
	if err != nil {
		return 0, err
	}
	if c < 0 {
		return 0, p.eof(" within/between " + p.top().typeDesc() + " entries")
	}
	return c, nil
}

func (p *parser) updateLocation() {
	p.tokRow = p.row
	p.tokCol = p.pos - p.rowStart
}

func (p *parser) push(array bool) *Error {
	if len(p.stack) > p.limits.maxDepth {
		return p.errCur(ClassStreamConstrain, fmt.Sprintf("Document nesting depth (%d) exceeds the maximum allowed (%d, from `StreamReadConstraints.getMaxNestingDepth()`)", len(p.stack), p.limits.maxDepth))
	}
	p.stack = append(p.stack, frame{array: array, row: p.tokRow, col: p.tokCol, index: -1})
	return nil
}

func (p *parser) mismatchedEnd(act byte, exp byte) *Error {
	f := p.top()
	if f.root {
		kind := "Object"
		if act == ']' {
			kind = "Array"
		}
		return p.errPrev(ClassParse, fmt.Sprintf("Unexpected close marker '%c': no open %s to close", act, kind))
	}
	return p.errPrev(ClassParse, fmt.Sprintf("Unexpected close marker '%c': expected '%c' (for %s starting at %s)", act, exp, f.typeDesc(), p.markerDesc(f.row, f.col)))
}

// nextToken is UTF8StreamJsonParser.nextToken.
func (p *parser) nextToken() (tokenKind, *Error) {
	if p.cur == tkFieldName {
		return p.nextAfterName()
	}
	if p.incomplete {
		if _, err := p.finishString(true); err != nil {
			return 0, err
		}
	}
	c, err := p.skipWSOrEnd()
	if err != nil {
		return 0, err
	}
	if c < 0 {
		p.cur = tkNone
		return tkNone, nil
	}
	if c == ']' {
		p.updateLocation()
		if f := p.top(); !f.array || f.root {
			return 0, p.mismatchedEnd(']', '}')
		}
		p.stack = p.stack[:len(p.stack)-1]
		p.cur = tkEndArray
		return p.cur, nil
	}
	if c == '}' {
		p.updateLocation()
		if f := p.top(); f.array || f.root {
			return 0, p.mismatchedEnd('}', ']')
		}
		p.stack = p.stack[:len(p.stack)-1]
		p.cur = tkEndObject
		return p.cur, nil
	}
	f := p.top()
	ix := f.index
	f.index++
	if !f.root && ix >= 0 {
		if c != ',' {
			return 0, p.unexpectedChar(c, "was expecting comma to separate "+f.typeDesc()+" entries")
		}
		if c, err = p.skipWS(); err != nil {
			return 0, err
		}
	}
	if f.root || f.array {
		p.updateLocation()
		t, err := p.valueStart(c)
		if err != nil {
			return 0, err
		}
		if t == tkStartArray || t == tkStartObject {
			if err := p.push(t == tkStartArray); err != nil {
				return 0, err
			}
		}
		p.cur = t
		return t, nil
	}
	p.nameRow, p.nameCol = p.row, p.pos-p.rowStart
	name, err := p.parseName(c)
	if err != nil {
		return 0, err
	}
	p.name = name
	p.cur = tkFieldName
	if c, err = p.skipColon(); err != nil {
		return 0, err
	}
	p.updateLocation()
	t, err := p.valueStart(c)
	if err != nil {
		return 0, err
	}
	p.pending = t
	return tkFieldName, nil
}

func (p *parser) nextAfterName() (tokenKind, *Error) {
	t := p.pending
	p.pending = tkNone
	if t == tkStartArray || t == tkStartObject {
		if err := p.push(t == tkStartArray); err != nil {
			return 0, err
		}
	}
	p.cur = t
	return t, nil
}

// valueStart scans the first token of a value whose first byte c has
// been consumed.
func (p *parser) valueStart(c int) (tokenKind, *Error) {
	switch {
	case c == '"':
		p.incomplete = true
		return tkString, nil
	case c == '[':
		return tkStartArray, nil
	case c == '{':
		return tkStartObject, nil
	case c == 't':
		return tkTrue, p.matchToken("true", 1)
	case c == 'f':
		return tkFalse, p.matchToken("false", 1)
	case c == 'n':
		return tkNull, p.matchToken("null", 1)
	case c == '-':
		return p.signedNumber()
	case c >= '0' && c <= '9':
		return p.unsignedNumber(c, p.pos-1)
	}
	return p.unexpectedValue(c)
}

func (p *parser) matchToken(s string, i int) *Error {
	for ; i < len(s); i++ {
		if p.pos >= len(p.in) || p.in[p.pos] != s[i] {
			return p.invalidToken(s[:i])
		}
		p.pos++
	}
	if p.pos < len(p.in) {
		ch := int(p.in[p.pos])
		if ch >= '0' && ch != ']' && ch != '}' {
			c, err := p.decodeCharForError(ch)
			if err != nil {
				return err
			}
			if javaIdentPart(c) {
				return p.invalidToken(s)
			}
		}
	}
	return nil
}

func (p *parser) unexpectedValue(c int) (tokenKind, *Error) {
	const nonStd = "Non-standard token '%s': enable `JsonReadFeature.ALLOW_NON_NUMERIC_NUMBERS` to allow"
	switch c {
	case ']':
		if !p.top().array {
			break
		}
		return 0, p.unexpectedChar(c, "expected a value")
	case ',', '}':
		return 0, p.unexpectedChar(c, "expected a value")
	case 'N':
		if err := p.matchToken("NaN", 1); err != nil {
			return 0, err
		}
		return 0, p.errCur(ClassParse, fmt.Sprintf(nonStd, "NaN"))
	case 'I':
		if err := p.matchToken("Infinity", 1); err != nil {
			return 0, err
		}
		return 0, p.errCur(ClassParse, fmt.Sprintf(nonStd, "Infinity"))
	case '+':
		if p.pos >= len(p.in) {
			return 0, p.eof(" in a Number value")
		}
		ch := int(p.in[p.pos])
		p.pos++
		return 0, p.invalidNumberStart(ch, false, true)
	}
	if javaIdentStart(c) {
		return 0, p.invalidToken(javaChar(c))
	}
	return 0, p.unexpectedChar(c, "expected a valid value "+validJSONTokens)
}

// ---- numbers

func (p *parser) invalidNumberStart(ch int, neg, hasSign bool) *Error {
	const nonStd = "Non-standard token '%s': enable `JsonReadFeature.ALLOW_NON_NUMERIC_NUMBERS` to allow"
	if ch == 'I' {
		if p.pos >= len(p.in) {
			return p.eof(" in a Number value")
		}
		ch = int(p.in[p.pos])
		p.pos++
		match := ""
		switch {
		case ch == 'N' && neg:
			match = "-INF"
		case ch == 'N':
			match = "+INF"
		case ch == 'n' && neg:
			match = "-Infinity"
		case ch == 'n':
			match = "+Infinity"
		}
		if match != "" {
			if err := p.matchToken(match, 3); err != nil {
				return err
			}
			return p.errCur(ClassParse, fmt.Sprintf(nonStd, match))
		}
	}
	if hasSign && !neg {
		return p.unexpectedNumberChar('+', "JSON spec does not allow numbers to have plus signs: enable `JsonReadFeature.ALLOW_LEADING_PLUS_SIGN_FOR_NUMBERS` to allow")
	}
	if neg {
		return p.unexpectedNumberChar(ch, "expected digit (0-9) to follow minus sign, for valid numeric value")
	}
	return p.unexpectedNumberChar(ch, "expected digit (0-9) for valid numeric value")
}

func (p *parser) signedNumber() (tokenKind, *Error) {
	start := p.pos - 1
	if p.pos >= len(p.in) {
		return 0, p.eof(" in " + p.cur.String())
	}
	c := int(p.in[p.pos])
	p.pos++
	if c <= '0' {
		if c != '0' {
			if c == '.' {
				return p.unexpectedValue('.')
			}
			return 0, p.invalidNumberStart(c, true, true)
		}
	} else if c > '9' {
		return 0, p.invalidNumberStart(c, true, true)
	}
	return p.unsignedNumber(c, start)
}

// unsignedNumber scans the rest of a number whose first digit c has
// been consumed; start is the offset of the token's first byte.
func (p *parser) unsignedNumber(c int, start int) (tokenKind, *Error) {
	if c == '0' && p.pos < len(p.in) && p.in[p.pos] >= '0' && p.in[p.pos] <= '9' {
		return 0, p.errCur(ClassParse, "Invalid numeric value: Leading zeroes not allowed")
	}
	atEnd := false
	for {
		if p.pos >= len(p.in) {
			atEnd = true
			break
		}
		c = int(p.in[p.pos])
		p.pos++
		if c < '0' || c > '9' {
			break
		}
	}
	if !atEnd && (c == '.' || c|0x20 == 'e') {
		return p.float(c, start)
	}
	if !atEnd {
		p.pos--
	}
	p.num = string(p.in[start:p.pos])
	if !atEnd && p.top().root {
		if err := p.verifyRootSpace(c); err != nil {
			return 0, err
		}
	}
	return tkInt, nil
}

func (p *parser) float(c int, start int) (tokenKind, *Error) {
	eof := false
	if c == '.' {
		fract := 0
		for {
			if p.pos >= len(p.in) {
				eof = true
				break
			}
			c = int(p.in[p.pos])
			p.pos++
			if c < '0' || c > '9' {
				break
			}
			fract++
		}
		if fract == 0 {
			return 0, p.unexpectedNumberChar(c, "Decimal point not followed by a digit")
		}
	}
	if !eof && (c == 'e' || c == 'E') {
		if p.pos >= len(p.in) {
			return 0, p.eof(" in " + p.cur.String())
		}
		c = int(p.in[p.pos])
		p.pos++
		if c == '-' || c == '+' {
			if p.pos >= len(p.in) {
				return 0, p.eof(" in " + p.cur.String())
			}
			c = int(p.in[p.pos])
			p.pos++
		}
		exp := 0
		for c >= '0' && c <= '9' {
			exp++
			if p.pos >= len(p.in) {
				eof = true
				break
			}
			c = int(p.in[p.pos])
			p.pos++
		}
		if exp == 0 {
			return 0, p.unexpectedNumberChar(c, "Exponent indicator not followed by a digit")
		}
	}
	if !eof {
		p.pos--
	}
	p.num = string(p.in[start:p.pos])
	if !eof && p.top().root {
		if err := p.verifyRootSpace(c); err != nil {
			return 0, err
		}
	}
	return tkFloat, nil
}

// verifyRootSpace is _verifyRootSpace: a root-level number must be
// followed by white space. The byte is consumed either way.
func (p *parser) verifyRootSpace(c int) *Error {
	p.pos++
	switch c {
	case '\t', ' ':
		return nil
	case '\r':
		p.pos--
		return nil
	case '\n':
		p.newline()
		return nil
	}
	return p.unexpectedChar(c, "Expected space separating root-level values")
}

// ---- names and strings

// unitBuilder builds a Go string from UTF-16 code units, pairing
// surrogates as Java does and keeping an unpaired one in WTF-8, the
// representation rt/java uses for String.
type unitBuilder struct {
	strings.Builder
	high uint16 // a high surrogate waiting for its partner
}

func (b *unitBuilder) flush() {
	if b.high != 0 {
		h := b.high
		b.high = 0
		b.WriteByte(0xED)
		b.WriteByte(0x80 | byte(h>>6)&0x3F)
		b.WriteByte(0x80 | byte(h)&0x3F)
	}
}

func (b *unitBuilder) unit(u uint16) {
	switch {
	case u >= 0xD800 && u <= 0xDBFF:
		b.flush()
		b.high = u
	case u >= 0xDC00 && u <= 0xDFFF:
		if b.high != 0 {
			r := 0x10000 + (rune(b.high)-0xD800)<<10 + (rune(u) - 0xDC00)
			b.high = 0
			b.WriteRune(r)
			return
		}
		b.WriteByte(0xED)
		b.WriteByte(0x80 | byte(u>>6)&0x3F)
		b.WriteByte(0x80 | byte(u)&0x3F)
	default:
		b.flush()
		b.WriteRune(rune(u))
	}
}

func (b *unitBuilder) ascii(c byte) {
	b.flush()
	b.WriteByte(c)
}

func (b *unitBuilder) String() string {
	b.flush()
	return b.Builder.String()
}

func (p *parser) parseName(c int) (string, *Error) {
	if c != '"' {
		ch, err := p.decodeCharForError(c)
		if err != nil {
			return "", err
		}
		return "", p.unexpectedChar(ch, "was expecting double-quote to start field name")
	}
	if p.pos >= len(p.in) {
		return "", p.eof(": was expecting closing '\"' for name")
	}
	// The common case: plain ASCII up to the closing quote.
	start := p.pos
	for i := p.pos; i < len(p.in); i++ {
		b := p.in[i]
		if b == '"' {
			p.pos = i + 1
			return p.checkName(string(p.in[start:i]))
		}
		if b == '\\' || b < 0x20 || b >= 0x80 {
			break
		}
	}
	s, err := p.scanText(" in field name", "name")
	if err != nil {
		return "", err
	}
	return p.checkName(s)
}

func (p *parser) checkName(s string) (string, *Error) {
	if len(s) > p.limits.maxName {
		return "", p.errCur(ClassStreamConstrain, fmt.Sprintf("Name length (%d) exceeds the maximum allowed (%d, from `StreamReadConstraints.getMaxNameLength()`)", len(s), p.limits.maxName))
	}
	return s, nil
}

// finishString scans the string value whose opening quote has been
// consumed. Jackson does this lazily: when the text is asked for, or
// when the token is skipped.
func (p *parser) finishString(skip bool) (string, *Error) {
	p.incomplete = false
	start := p.pos
	for i := p.pos; i < len(p.in); i++ {
		b := p.in[i]
		if b == '"' {
			p.pos = i + 1
			if skip {
				return "", nil
			}
			return p.checkString(string(p.in[start:i]))
		}
		if b == '\\' || b < 0x20 || b >= 0x80 {
			break
		}
	}
	s, err := p.scanText(" in VALUE_STRING", "string value")
	if err != nil {
		return "", err
	}
	if skip {
		return "", nil
	}
	return p.checkString(s)
}

func (p *parser) checkString(s string) (string, *Error) {
	if len(s) > p.limits.maxString {
		return "", p.errCur(ClassStreamConstrain, fmt.Sprintf("String value length (%d) exceeds the maximum allowed (%d, from `StreamReadConstraints.getMaxStringLength()`)", len(s), p.limits.maxString))
	}
	return s, nil
}

// scanText reads up to the closing quote, decoding escapes and UTF-8
// the way jackson-core does: it checks continuation bytes but accepts
// overlong forms and encoded surrogates.
func (p *parser) scanText(eofSuffix, what string) (string, *Error) {
	var b unitBuilder
	next := func() (int, *Error) {
		if p.pos >= len(p.in) {
			return 0, p.eof(eofSuffix)
		}
		d := int(p.in[p.pos])
		p.pos++
		if d&0xC0 != 0x80 {
			if what == "name" {
				panic(ErrInvalidMemberName)
			}
			return 0, p.errCur(ClassParse, "Invalid UTF-8 middle byte 0x"+hex(d))
		}
		return d, nil
	}
	for {
		if p.pos >= len(p.in) {
			return "", p.eof(eofSuffix)
		}
		c := int(p.in[p.pos])
		p.pos++
		switch {
		case c == '"':
			return b.String(), nil
		case c == '\\':
			u, err := p.decodeEscaped()
			if err != nil {
				return "", err
			}
			b.unit(u)
		case c < 0x20:
			return "", p.errPrev(ClassParse, "Illegal unquoted character ("+charDesc(c)+"): has to be escaped using backslash to be included in "+what)
		case c < 0x80:
			b.ascii(byte(c))
		case c&0xE0 == 0xC0:
			d, err := next()
			if err != nil {
				return "", err
			}
			b.unit(uint16((c&0x1F)<<6 | d&0x3F))
		case c&0xF0 == 0xE0:
			d, err := next()
			if err != nil {
				return "", err
			}
			e, err := next()
			if err != nil {
				return "", err
			}
			u := (c&0x0F)<<12 | (d&0x3F)<<6 | e&0x3F
			if u >= 0xD800 && u <= 0xDFFF {
				return "", p.errCur(ClassParse, "Invalid UTF-8: Illegal surrogate character 0x"+hex(u))
			}
			b.unit(uint16(u))
		case c&0xF8 == 0xF0:
			d, err := next()
			if err != nil {
				return "", err
			}
			e, err := next()
			if err != nil {
				return "", err
			}
			f, err := next()
			if err != nil {
				return "", err
			}
			v := ((c&0x07)<<18 | (d&0x3F)<<12 | (e&0x3F)<<6 | f&0x3F) - 0x10000
			b.unit(uint16(0xD800 | v>>10))
			b.unit(uint16(0xDC00 | v&0x3FF))
		default:
			if what == "name" {
				panic(ErrInvalidMemberName)
			}
			return "", p.errCur(ClassParse, "Invalid UTF-8 start byte 0x"+hex(c))
		}
	}
}

func (p *parser) decodeEscaped() (uint16, *Error) {
	const eofMsg = " in character escape sequence"
	if p.pos >= len(p.in) {
		return 0, p.eof(eofMsg)
	}
	c := int(p.in[p.pos])
	p.pos++
	switch c {
	case 'b':
		return '\b', nil
	case 't':
		return '\t', nil
	case 'n':
		return '\n', nil
	case 'f':
		return '\f', nil
	case 'r':
		return '\r', nil
	case '"', '/', '\\':
		return uint16(c), nil
	case 'u':
	default:
		ch, err := p.decodeCharForError(c)
		if err != nil {
			return 0, err
		}
		return 0, p.errPrev(ClassParse, "Unrecognized character escape "+charDesc(ch&0xFFFF))
	}
	v := 0
	for i := 0; i < 4; i++ {
		if p.pos >= len(p.in) {
			return 0, p.eof(eofMsg)
		}
		ch := int(p.in[p.pos])
		p.pos++
		var d int
		switch {
		case ch >= '0' && ch <= '9':
			d = ch - '0'
		case ch >= 'a' && ch <= 'f':
			d = ch - 'a' + 10
		case ch >= 'A' && ch <= 'F':
			d = ch - 'A' + 10
		default:
			return 0, p.unexpectedChar(ch, "expected a hex-digit for character escape sequence")
		}
		v = v<<4 | d
	}
	return uint16(v), nil
}

// text is JsonParser.getText for the current token.
func (p *parser) text() (string, *Error) {
	switch p.cur {
	case tkString:
		if p.incomplete {
			s, err := p.finishString(false)
			if err != nil {
				return "", err
			}
			p.str = s
		}
		return p.str, nil
	case tkFieldName:
		return p.name, nil
	case tkInt, tkFloat:
		return p.num, nil
	case tkTrue:
		return "true", nil
	case tkFalse:
		return "false", nil
	case tkNull:
		return "null", nil
	case tkStartObject:
		return "{", nil
	case tkStartArray:
		return "[", nil
	case tkEndObject:
		return "}", nil
	case tkEndArray:
		return "]", nil
	}
	return "", nil
}

// skipChildren is JsonParser.skipChildren.
func (p *parser) skipChildren() *Error {
	if p.cur != tkStartObject && p.cur != tkStartArray {
		return nil
	}
	open := 1
	for {
		t, err := p.nextToken()
		if err != nil {
			return err
		}
		switch t {
		case tkNone:
			return nil
		case tkStartObject, tkStartArray:
			open++
		case tkEndObject, tkEndArray:
			open--
			if open == 0 {
				return nil
			}
		}
	}
}

// ---- lazily converted numbers

type numberType uint8

const (
	numInt numberType = iota
	numLong
	numBigInteger
	numDouble
)

const (
	minLongText = "9223372036854775808"
	maxLongText = "9223372036854775807"
)

// numberType is JsonParser.getNumberType for the current number token.
func (p *parser) numberType() numberType {
	if p.cur == tkFloat {
		return numDouble
	}
	digits := p.num
	neg := false
	if digits[0] == '-' {
		neg = true
		digits = digits[1:]
	}
	switch {
	case len(digits) <= 9:
		return numInt
	case len(digits) <= 18:
		v, _ := strconv.ParseInt(p.num, 10, 64)
		if v >= math.MinInt32 && v <= math.MaxInt32 {
			return numInt
		}
		return numLong
	case len(digits) == 19:
		limit := maxLongText
		if neg {
			limit = minLongText
		}
		if digits <= limit {
			return numLong
		}
	}
	return numBigInteger
}

// longIntegerDesc is ParserBase._longIntegerDesc.
func longIntegerDesc(raw string) string {
	n := len(raw)
	if n < 1000 {
		return raw
	}
	if raw[0] == '-' {
		n--
	}
	return fmt.Sprintf("[Integer with %d digits]", n)
}

func (p *parser) checkNumberLength() *Error {
	n := len(p.num)
	if p.cur == tkInt && p.num[0] == '-' {
		n--
	}
	if n > p.limits.maxNumber {
		return p.errCur(ClassStreamConstrain, fmt.Sprintf("Number value length (%d) exceeds the maximum allowed (%d, from `StreamReadConstraints.getMaxNumberLength()`)", n, p.limits.maxNumber))
	}
	return nil
}

func (p *parser) overflow(kind, lo, hi string) *Error {
	return p.errCur(ClassInputCoercion, fmt.Sprintf("Numeric value (%s) out of range of %s (%s - %s)", longIntegerDesc(p.num), kind, lo, hi))
}

func (p *parser) overflowInt() *Error {
	return p.overflow("int", "-2147483648", "2147483647")
}

func (p *parser) overflowLong() *Error {
	return p.overflow("long", "-9223372036854775808", "9223372036854775807")
}

// doubleValue is JsonParser.getDoubleValue for a number token.
func (p *parser) doubleValue() (float64, *Error) {
	if err := p.checkNumberLength(); err != nil {
		return 0, err
	}
	if p.cur == tkInt && p.numberType() != numBigInteger {
		// An integer token converts from its integral value, so -0 is 0.0.
		v, _ := strconv.ParseInt(p.num, 10, 64)
		return float64(v), nil
	}
	f, _ := strconv.ParseFloat(p.num, 64)
	return f, nil
}

// floatValue is JsonParser.getFloatValue: a float token is parsed as a
// float directly, an integer token is converted from its integral value.
func (p *parser) floatValue() (float32, *Error) {
	if err := p.checkNumberLength(); err != nil {
		return 0, err
	}
	if p.cur == tkInt && p.numberType() != numBigInteger {
		v, _ := strconv.ParseInt(p.num, 10, 64)
		return float32(v), nil
	}
	f, _ := strconv.ParseFloat(p.num, 32)
	return float32(f), nil
}

// intValue is JsonParser.getIntValue for a number token.
func (p *parser) intValue() (int32, *Error) {
	if p.cur == tkFloat {
		d, err := p.doubleValue()
		if err != nil {
			return 0, err
		}
		if d < math.MinInt32 || d > math.MaxInt32 {
			return 0, p.overflowInt()
		}
		return int32(d), nil
	}
	if p.numberType() != numInt {
		return 0, p.overflowInt()
	}
	v, _ := strconv.ParseInt(p.num, 10, 32)
	return int32(v), nil
}

// longValue is JsonParser.getLongValue for a number token.
func (p *parser) longValue() (int64, *Error) {
	if p.cur == tkFloat {
		d, err := p.doubleValue()
		if err != nil {
			return 0, err
		}
		// The bounds are (double) Long.MIN_VALUE and (double) Long.MAX_VALUE.
		if d < -9223372036854775808.0 || d > 9223372036854775808.0 {
			return 0, p.overflowLong()
		}
		return javaD2L(d), nil
	}
	if p.numberType() == numBigInteger {
		return 0, p.overflowLong()
	}
	v, _ := strconv.ParseInt(p.num, 10, 64)
	return v, nil
}

// javaD2L is Java's (long) cast of a double.
func javaD2L(d float64) int64 {
	switch {
	case d != d:
		return 0
	case d >= 9223372036854775807.0:
		return math.MaxInt64
	case d <= -9223372036854775808.0:
		return math.MinInt64
	}
	return int64(d)
}

// bigIntegerValue is JsonParser.getBigIntegerValue: a float token is
// read as a BigDecimal and truncated.
func (p *parser) bigIntegerValue() (*big.Int, *Error) {
	if err := p.checkNumberLength(); err != nil {
		return nil, err
	}
	if p.cur == tkInt {
		v, _ := new(big.Int).SetString(p.num, 10)
		return v, nil
	}
	d, ok := ParseDecimal(p.num)
	if !ok {
		return nil, p.errCur(ClassParse, "Malformed numeric value ("+longIntegerDesc(p.num)+"): not a valid representation")
	}
	return d.BigInt(), nil
}

// decimalValue is JsonParser.getDecimalValue.
func (p *parser) decimalValue() (Decimal, *Error) {
	if err := p.checkNumberLength(); err != nil {
		return Decimal{}, err
	}
	d, ok := ParseDecimal(p.num)
	if !ok {
		return Decimal{}, p.errCur(ClassParse, "Malformed numeric value ("+longIntegerDesc(p.num)+"): not a valid representation")
	}
	return d, nil
}
