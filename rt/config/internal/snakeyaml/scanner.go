// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"fmt"
	"strings"
)

type tokenID int

const (
	tokAlias tokenID = iota
	tokAnchor
	tokBlockEnd
	tokBlockEntry
	tokBlockMappingStart
	tokBlockSequenceStart
	tokDirective
	tokDocumentEnd
	tokDocumentStart
	tokFlowEntry
	tokFlowMappingEnd
	tokFlowMappingStart
	tokFlowSequenceEnd
	tokFlowSequenceStart
	tokKey
	tokScalar
	tokStreamEnd
	tokStreamStart
	tokTag
	tokValue
)

// tokenDescription is Token.ID.toString(), which parser errors quote.
var tokenDescription = [...]string{
	tokAlias:              "<alias>",
	tokAnchor:             "<anchor>",
	tokBlockEnd:           "<block end>",
	tokBlockEntry:         "-",
	tokBlockMappingStart:  "<block mapping start>",
	tokBlockSequenceStart: "<block sequence start>",
	tokDirective:          "<directive>",
	tokDocumentEnd:        "<document end>",
	tokDocumentStart:      "<document start>",
	tokFlowEntry:          ",",
	tokFlowMappingEnd:     "}",
	tokFlowMappingStart:   "{",
	tokFlowSequenceEnd:    "]",
	tokFlowSequenceStart:  "[",
	tokKey:                "?",
	tokScalar:             "<scalar>",
	tokStreamEnd:          "<stream end>",
	tokStreamStart:        "<stream start>",
	tokTag:                "<tag>",
	tokValue:              ":",
}

type token struct {
	id         tokenID
	start, end mark

	value string // alias/anchor name, scalar text, directive name

	plain bool // scalar: plain
	style byte // scalar style character; 0 for plain

	handle    string // tag handle; hasHandle false means null
	hasHandle bool
	suffix    string // tag suffix

	major, minor         int    // YAML directive
	tagHandle, tagPrefix string // TAG directive
}

// simpleKey is SimpleKey, linked into insertion order.
type simpleKey struct {
	tokenNumber int
	required    bool
	index, line int
	column      int
	mark        mark
	level       int
	prev, next  *simpleKey
}

// simpleKeys is the LinkedHashMap<Integer, SimpleKey> of possible simple keys.
// Keys enter in stream order, so those that have gone stale (a new line, or
// more than 1024 characters) always form a prefix of the list; checking only
// the head keeps the scanner linear where SnakeYAML scans every key per token.
type simpleKeys struct {
	head, tail *simpleKey
	byLevel    map[int]*simpleKey
}

func (s *simpleKeys) first() *simpleKey { return s.head }

func (s *simpleKeys) remove(level int) *simpleKey {
	k := s.byLevel[level]
	if k == nil {
		return nil
	}
	delete(s.byLevel, level)
	s.unlink(k)
	return k
}

func (s *simpleKeys) unlink(k *simpleKey) {
	if k.prev != nil {
		k.prev.next = k.next
	} else {
		s.head = k.next
	}
	if k.next != nil {
		k.next.prev = k.prev
	} else {
		s.tail = k.prev
	}
	k.prev, k.next = nil, nil
}

func (s *simpleKeys) put(level int, k *simpleKey) {
	k.level = level
	if s.byLevel == nil {
		s.byLevel = map[int]*simpleKey{}
	}
	s.byLevel[level] = k
	k.prev = s.tail
	if s.tail != nil {
		s.tail.next = k
	} else {
		s.head = k
	}
	s.tail = k
}

func (s *simpleKeys) clear() {
	s.head, s.tail = nil, nil
	s.byLevel = nil
}

// scanner is ScannerImpl with comment handling dropped (processComments is
// false in every configuration this package supports, so no comment token is
// ever produced).
type scanner struct {
	r              *reader
	codePointLimit int

	done            bool
	flowLevel       int
	tokens          []*token
	head            int
	tokensTaken     int
	indent          int
	indents         []int
	allowSimpleKey  bool
	possibleSimples simpleKeys
}

func newScanner(r *reader, codePointLimit int) *scanner {
	s := &scanner{r: r, codePointLimit: codePointLimit, indent: -1, allowSimpleKey: true}
	s.fetchStreamStart()
	return s
}

func (s *scanner) queued() int { return len(s.tokens) - s.head }

func (s *scanner) checkToken(choices ...tokenID) bool {
	for s.needMoreTokens() {
		s.fetchMoreTokens()
	}
	if s.queued() > 0 {
		first := s.tokens[s.head].id
		for _, c := range choices {
			if first == c {
				return true
			}
		}
	}
	return false
}

func (s *scanner) peekToken() *token {
	for s.needMoreTokens() {
		s.fetchMoreTokens()
	}
	return s.tokens[s.head]
}

func (s *scanner) getToken() *token {
	s.tokensTaken++
	t := s.tokens[s.head]
	s.tokens[s.head] = nil
	s.head++
	if s.head > 64 && s.head*2 > len(s.tokens) {
		n := copy(s.tokens, s.tokens[s.head:])
		for i := n; i < len(s.tokens); i++ {
			s.tokens[i] = nil
		}
		s.tokens = s.tokens[:n]
		s.head = 0
	}
	return t
}

func (s *scanner) addToken(t *token) { s.tokens = append(s.tokens, t) }

func (s *scanner) insertToken(index int, t *token) {
	pos := s.head + index
	s.tokens = append(s.tokens, nil)
	copy(s.tokens[pos+1:], s.tokens[pos:])
	s.tokens[pos] = t
}

func (s *scanner) needMoreTokens() bool {
	if s.done {
		return false
	}
	if s.queued() == 0 {
		return true
	}
	s.stalePossibleSimpleKeys()
	return s.nextPossibleSimpleKey() == s.tokensTaken
}

func (s *scanner) fetchMoreTokens() {
	if s.r.documentIndex > s.codePointLimit {
		throw(yamlException(fmt.Sprintf("The incoming YAML document exceeds the limit: %d code points.", s.codePointLimit)))
	}
	s.scanToNextToken()
	s.stalePossibleSimpleKeys()
	s.unwindIndent(s.r.column)
	c := s.r.peek()
	switch c {
	case 0:
		s.fetchStreamEnd()
		return
	case '%':
		if s.checkDirective() {
			s.fetchDirective()
			return
		}
	case '-':
		if s.checkDocumentStart() {
			s.fetchDocumentIndicator(true)
			return
		} else if s.checkBlockEntry() {
			s.fetchBlockEntry()
			return
		}
	case '.':
		if s.checkDocumentEnd() {
			s.fetchDocumentIndicator(false)
			return
		}
	case '[':
		s.fetchFlowCollectionStart(tokFlowSequenceStart)
		return
	case '{':
		s.fetchFlowCollectionStart(tokFlowMappingStart)
		return
	case ']':
		s.fetchFlowCollectionEnd(tokFlowSequenceEnd)
		return
	case '}':
		s.fetchFlowCollectionEnd(tokFlowMappingEnd)
		return
	case ',':
		s.fetchFlowEntry()
		return
	case '?':
		if s.checkKey() {
			s.fetchKey()
			return
		}
	case ':':
		if s.checkValue() {
			s.fetchValue()
			return
		}
	case '*':
		s.fetchAnchorOrAlias(false)
		return
	case '&':
		s.fetchAnchorOrAlias(true)
		return
	case '!':
		s.fetchTag()
		return
	case '|':
		if s.flowLevel == 0 {
			s.fetchBlockScalar('|')
			return
		}
	case '>':
		if s.flowLevel == 0 {
			s.fetchBlockScalar('>')
			return
		}
	case '\'':
		s.fetchFlowScalar('\'')
		return
	case '"':
		s.fetchFlowScalar('"')
		return
	}
	if s.checkPlain() {
		s.fetchPlain()
		return
	}
	rep := escapeChar(c)
	if c == '\t' {
		rep += "(TAB)"
	}
	text := fmt.Sprintf("found character '%s' that cannot start any token. (Do not use %s for indentation)", rep, rep)
	throw(scannerError("while scanning for the next token", nil, text, s.r.mark()))
}

// escapeChar renders c as its escape sequence when ESCAPE_REPLACEMENTS has
// one (a backwards use of that map), otherwise as itself.
func escapeChar(c rune) string {
	switch c {
	case 0:
		return "\\0"
	case 7:
		return "\\a"
	case 8:
		return "\\b"
	case 9:
		return "\\t"
	case '\n':
		return "\\n"
	case 0x0B:
		return "\\v"
	case 0x0C:
		return "\\f"
	case '\r':
		return "\\r"
	case 0x1B:
		return "\\e"
	case ' ':
		return "\\ "
	case '"':
		return "\\\""
	case '\\':
		return "\\\\"
	case 0x85:
		return "\\N"
	case 0xA0:
		return "\\_"
	case 0x2028:
		return "\\L"
	case 0x2029:
		return "\\P"
	}
	return string(c)
}

// Simple keys.

func (s *scanner) nextPossibleSimpleKey() int {
	if k := s.possibleSimples.first(); k != nil {
		return k.tokenNumber
	}
	return -1
}

func (s *scanner) stalePossibleSimpleKeys() {
	for {
		key := s.possibleSimples.first()
		if key == nil {
			return
		}
		if key.line == s.r.line && s.r.index-key.index <= 1024 {
			return
		}
		if key.required {
			throw(scannerError("while scanning a simple key", &key.mark, "could not find expected ':'", s.r.mark()))
		}
		s.possibleSimples.remove(key.level)
	}
}

func (s *scanner) savePossibleSimpleKey() {
	required := s.flowLevel == 0 && s.indent == s.r.column
	if !s.allowSimpleKey && required {
		throw(yamlException("A simple key is required only if it is the first token in the current line"))
	}
	if s.allowSimpleKey {
		s.removePossibleSimpleKey()
		s.possibleSimples.put(s.flowLevel, &simpleKey{
			tokenNumber: s.tokensTaken + s.queued(),
			required:    required,
			index:       s.r.index,
			line:        s.r.line,
			column:      s.r.column,
			mark:        s.r.mark(),
		})
	}
}

func (s *scanner) removePossibleSimpleKey() {
	key := s.possibleSimples.remove(s.flowLevel)
	if key != nil && key.required {
		throw(scannerError("while scanning a simple key", &key.mark, "could not find expected ':'", s.r.mark()))
	}
}

// Indentation.

func (s *scanner) unwindIndent(col int) {
	if s.flowLevel != 0 {
		return
	}
	for s.indent > col {
		m := s.r.mark()
		s.indent = s.indents[len(s.indents)-1]
		s.indents = s.indents[:len(s.indents)-1]
		s.addToken(&token{id: tokBlockEnd, start: m, end: m})
	}
}

func (s *scanner) addIndent(column int) bool {
	if s.indent < column {
		s.indents = append(s.indents, s.indent)
		s.indent = column
		return true
	}
	return false
}

// Fetchers.

func (s *scanner) fetchStreamStart() {
	m := s.r.mark()
	s.addToken(&token{id: tokStreamStart, start: m, end: m})
}

func (s *scanner) fetchStreamEnd() {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	s.possibleSimples.clear()
	m := s.r.mark()
	s.addToken(&token{id: tokStreamEnd, start: m, end: m})
	s.done = true
}

func (s *scanner) fetchDirective() {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	s.addToken(s.scanDirective())
}

func (s *scanner) fetchDocumentIndicator(isStart bool) {
	s.unwindIndent(-1)
	s.removePossibleSimpleKey()
	s.allowSimpleKey = false
	start := s.r.mark()
	s.r.forward(3)
	end := s.r.mark()
	id := tokDocumentEnd
	if isStart {
		id = tokDocumentStart
	}
	s.addToken(&token{id: id, start: start, end: end})
}

func (s *scanner) fetchFlowCollectionStart(id tokenID) {
	s.savePossibleSimpleKey()
	s.flowLevel++
	s.allowSimpleKey = true
	start := s.r.mark()
	s.r.forward(1)
	s.addToken(&token{id: id, start: start, end: s.r.mark()})
}

func (s *scanner) fetchFlowCollectionEnd(id tokenID) {
	s.removePossibleSimpleKey()
	s.flowLevel--
	s.allowSimpleKey = false
	start := s.r.mark()
	s.r.forward1()
	s.addToken(&token{id: id, start: start, end: s.r.mark()})
}

func (s *scanner) fetchFlowEntry() {
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	start := s.r.mark()
	s.r.forward1()
	s.addToken(&token{id: tokFlowEntry, start: start, end: s.r.mark()})
}

func (s *scanner) fetchBlockEntry() {
	if s.flowLevel == 0 {
		if !s.allowSimpleKey {
			throw(scannerError("", nil, "sequence entries are not allowed here", s.r.mark()))
		}
		if s.addIndent(s.r.column) {
			m := s.r.mark()
			s.addToken(&token{id: tokBlockSequenceStart, start: m, end: m})
		}
	}
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	start := s.r.mark()
	s.r.forward1()
	s.addToken(&token{id: tokBlockEntry, start: start, end: s.r.mark()})
}

func (s *scanner) fetchKey() {
	if s.flowLevel == 0 {
		if !s.allowSimpleKey {
			throw(scannerError("", nil, "mapping keys are not allowed here", s.r.mark()))
		}
		if s.addIndent(s.r.column) {
			m := s.r.mark()
			s.addToken(&token{id: tokBlockMappingStart, start: m, end: m})
		}
	}
	s.allowSimpleKey = s.flowLevel == 0
	s.removePossibleSimpleKey()
	start := s.r.mark()
	s.r.forward1()
	s.addToken(&token{id: tokKey, start: start, end: s.r.mark()})
}

func (s *scanner) fetchValue() {
	key := s.possibleSimples.remove(s.flowLevel)
	if key != nil {
		s.insertToken(key.tokenNumber-s.tokensTaken, &token{id: tokKey, start: key.mark, end: key.mark})
		if s.flowLevel == 0 {
			if s.addIndent(key.column) {
				s.insertToken(key.tokenNumber-s.tokensTaken, &token{id: tokBlockMappingStart, start: key.mark, end: key.mark})
			}
		}
		s.allowSimpleKey = false
	} else {
		if s.flowLevel == 0 {
			if !s.allowSimpleKey {
				throw(scannerError("", nil, "mapping values are not allowed here", s.r.mark()))
			}
		}
		if s.flowLevel == 0 {
			if s.addIndent(s.r.column) {
				m := s.r.mark()
				s.addToken(&token{id: tokBlockMappingStart, start: m, end: m})
			}
		}
		s.allowSimpleKey = s.flowLevel == 0
		s.removePossibleSimpleKey()
	}
	start := s.r.mark()
	s.r.forward1()
	s.addToken(&token{id: tokValue, start: start, end: s.r.mark()})
}

func (s *scanner) fetchAnchorOrAlias(isAnchor bool) {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	s.addToken(s.scanAnchor(isAnchor))
}

func (s *scanner) fetchTag() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	s.addToken(s.scanTag())
}

func (s *scanner) fetchBlockScalar(style byte) {
	s.allowSimpleKey = true
	s.removePossibleSimpleKey()
	s.addToken(s.scanBlockScalar(style))
}

func (s *scanner) fetchFlowScalar(style byte) {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	s.addToken(s.scanFlowScalar(style))
}

func (s *scanner) fetchPlain() {
	s.savePossibleSimpleKey()
	s.allowSimpleKey = false
	s.addToken(s.scanPlain())
}

// Checkers.

func (s *scanner) checkDirective() bool { return s.r.column == 0 }

func (s *scanner) checkDocumentStart() bool {
	if s.r.column == 0 {
		return s.r.prefixIs("---") && isNullBlTLinebr(s.r.peekAt(3))
	}
	return false
}

func (s *scanner) checkDocumentEnd() bool {
	if s.r.column == 0 {
		return s.r.prefixIs("...") && isNullBlTLinebr(s.r.peekAt(3))
	}
	return false
}

func (s *scanner) checkBlockEntry() bool { return isNullBlTLinebr(s.r.peekAt(1)) }

func (s *scanner) checkKey() bool {
	if s.flowLevel != 0 {
		return true
	}
	return isNullBlTLinebr(s.r.peekAt(1))
}

func (s *scanner) checkValue() bool {
	if s.flowLevel != 0 {
		return true
	}
	return isNullBlTLinebr(s.r.peekAt(1))
}

func (s *scanner) checkPlain() bool {
	c := s.r.peek()
	return !hasExtra(isNullBlTLinebr(c), c, "-?:,[]{}#&*!|>'\"%@`") ||
		(!isNullBlTLinebr(s.r.peekAt(1)) && (c == '-' || (s.flowLevel == 0 && (c == '?' || c == ':'))))
}

// Scanners.

func (s *scanner) scanToNextToken() {
	r := s.r
	if r.index == 0 && r.peek() == 0xFEFF {
		r.forward1()
	}
	for {
		ff := 0
		for r.peekAt(ff) == ' ' {
			ff++
		}
		for r.peekAt(ff) == '\t' && s.flowLevel > 0 {
			ff++
		}
		if ff > 0 {
			r.forward(ff)
		}
		if r.peek() == '#' {
			s.scanComment()
		}
		if len(s.scanLineBreak()) > 0 {
			if s.flowLevel == 0 {
				s.allowSimpleKey = true
			}
		} else {
			return
		}
	}
}

// scanComment skips a comment (no token is produced).
func (s *scanner) scanComment() {
	r := s.r
	r.forward1()
	length := 0
	for !isNullOrLinebr(r.peekAt(length)) {
		length++
	}
	r.prefixForward(length)
}

func (s *scanner) scanDirective() *token {
	r := s.r
	startMark := r.mark()
	r.forward1()
	name := s.scanDirectiveName(startMark)
	tok := &token{id: tokDirective, value: name, start: startMark}
	switch name {
	case "YAML":
		tok.major, tok.minor = s.scanYamlDirectiveValue(startMark)
		tok.end = r.mark()
	case "TAG":
		tok.tagHandle, tok.tagPrefix = s.scanTagDirectiveValue(startMark)
		tok.end = r.mark()
	default:
		tok.end = r.mark()
		ff := 0
		for !isNullOrLinebr(r.peekAt(ff)) {
			ff++
		}
		if ff > 0 {
			r.forward(ff)
		}
	}
	s.scanDirectiveIgnoredLine(startMark)
	return tok
}

func (s *scanner) scanDirectiveName(startMark mark) string {
	r := s.r
	length := 0
	c := r.peekAt(length)
	for isAlpha(c) {
		length++
		c = r.peekAt(length)
	}
	if length == 0 {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected alphabetic or numeric character, but found %s(%d)", string(c), c), r.mark()))
	}
	value := string(r.prefixForward(length))
	c = r.peek()
	if !isNullBlLinebr(c) {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected alphabetic or numeric character, but found %s(%d)", string(c), c), r.mark()))
	}
	return value
}

func (s *scanner) scanYamlDirectiveValue(startMark mark) (major, minor int) {
	r := s.r
	for r.peek() == ' ' {
		r.forward1()
	}
	major = s.scanYamlDirectiveNumber(startMark)
	c := r.peek()
	if c != '.' {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected a digit or '.', but found %s(%d)", string(c), c), r.mark()))
	}
	r.forward1()
	minor = s.scanYamlDirectiveNumber(startMark)
	c = r.peek()
	if !isNullBlLinebr(c) {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected a digit or ' ', but found %s(%d)", string(c), c), r.mark()))
	}
	return major, minor
}

func (s *scanner) scanYamlDirectiveNumber(startMark mark) int {
	r := s.r
	c := r.peek()
	if !javaIsDigit(c) {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected a digit, but found %s(%d)", string(c), c), r.mark()))
	}
	length := 0
	for javaIsDigit(r.peekAt(length)) {
		length++
	}
	number := r.prefixForward(length)
	if length > 3 {
		throw(scannerError("while scanning a YAML directive", &startMark,
			"found a number which cannot represent a valid version: "+string(number), r.mark()))
	}
	v, ok := javaParseInt(number, 10)
	if !ok {
		// A supplementary digit: Integer.parseInt throws, uncaught.
		throw(&Error{Class: "NumberFormatException", Problem: `For input string: "` + string(number) + `"`})
	}
	return v
}

func (s *scanner) scanTagDirectiveValue(startMark mark) (handle, prefix string) {
	r := s.r
	for r.peek() == ' ' {
		r.forward1()
	}
	handle = s.scanTagDirectiveHandle(startMark)
	for r.peek() == ' ' {
		r.forward1()
	}
	prefix = s.scanTagDirectivePrefix(startMark)
	return handle, prefix
}

func (s *scanner) scanTagDirectiveHandle(startMark mark) string {
	r := s.r
	value := s.scanTagHandle("directive", startMark)
	c := r.peek()
	if c != ' ' {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected ' ', but found %s(%d)", string(c), c), r.mark()))
	}
	return value
}

func (s *scanner) scanTagDirectivePrefix(startMark mark) string {
	r := s.r
	value := s.scanTagURI("directive", startMark)
	c := r.peek()
	if !isNullBlLinebr(c) {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected ' ', but found %s(%d)", string(c), c), r.mark()))
	}
	return value
}

func (s *scanner) scanDirectiveIgnoredLine(startMark mark) {
	r := s.r
	for r.peek() == ' ' {
		r.forward1()
	}
	if r.peek() == '#' {
		s.scanComment()
	}
	c := r.peek()
	lineBreak := s.scanLineBreak()
	if len(lineBreak) == 0 && c != 0 {
		throw(scannerError("while scanning a directive", &startMark,
			fmt.Sprintf("expected a comment or a line break, but found %s(%d)", string(c), c), r.mark()))
	}
}

func (s *scanner) scanAnchor(isAnchor bool) *token {
	r := s.r
	startMark := r.mark()
	indicator := r.peek()
	name := "anchor"
	if indicator == '*' {
		name = "alias"
	}
	r.forward1()
	length := 0
	c := r.peekAt(length)
	for !hasExtra(isNullBlTLinebr(c), c, ":,[]{}/.*&") {
		length++
		c = r.peekAt(length)
	}
	if length == 0 {
		throw(scannerError("while scanning an "+name, &startMark,
			fmt.Sprintf("unexpected character found %s(%d)", string(c), c), r.mark()))
	}
	value := string(r.prefixForward(length))
	c = r.peek()
	if !hasExtra(isNullBlTLinebr(c), c, "?:,]}%@`") {
		throw(scannerError("while scanning an "+name, &startMark,
			fmt.Sprintf("unexpected character found %s(%d)", string(c), c), r.mark()))
	}
	id := tokAlias
	if isAnchor {
		id = tokAnchor
	}
	return &token{id: id, value: value, start: startMark, end: r.mark()}
}

func (s *scanner) scanTag() *token {
	r := s.r
	startMark := r.mark()
	c := r.peekAt(1)
	var handle, suffix string
	hasHandle := false
	if c == '<' {
		r.forward(2)
		suffix = s.scanTagURI("tag", startMark)
		c = r.peek()
		if c != '>' {
			throw(scannerError("while scanning a tag", &startMark,
				fmt.Sprintf("expected '>', but found '%s' (%d)", string(c), c), r.mark()))
		}
		r.forward1()
	} else if isNullBlTLinebr(c) {
		suffix = "!"
		r.forward1()
	} else {
		length := 1
		useHandle := false
		for !isNullBlLinebr(c) {
			if c == '!' {
				useHandle = true
				break
			}
			length++
			c = r.peekAt(length)
		}
		hasHandle = true
		if useHandle {
			handle = s.scanTagHandle("tag", startMark)
		} else {
			handle = "!"
			r.forward1()
		}
		suffix = s.scanTagURI("tag", startMark)
	}
	c = r.peek()
	if !isNullBlLinebr(c) {
		throw(scannerError("while scanning a tag", &startMark,
			fmt.Sprintf("expected ' ', but found '%s' (%d)", string(c), c), r.mark()))
	}
	return &token{id: tokTag, handle: handle, hasHandle: hasHandle, suffix: suffix, start: startMark, end: r.mark()}
}

// chomping is the block scalar header's chomping indicator: nil, '+', or '-'.
type chomping struct {
	set       bool
	keep      bool
	increment int
}

func (c chomping) tailIsNotFalse() bool { return !c.set || c.keep }
func (c chomping) tailIsTrue() bool     { return c.set && c.keep }

func (s *scanner) scanBlockScalar(style byte) *token {
	r := s.r
	folded := style == '>'
	var chunks runeBuf
	startMark := r.mark()
	r.forward1()
	chompi := s.scanBlockScalarIndicators(startMark)
	increment := chompi.increment
	s.scanBlockScalarIgnoredLine(startMark)

	minIndent := s.indent + 1
	if minIndent < 1 {
		minIndent = 1
	}
	var breaks runeBuf
	var maxIndent, indent int
	var endMark mark
	if increment == -1 {
		breaks, maxIndent, endMark = s.scanBlockScalarIndentation()
		indent = minIndent
		if maxIndent > indent {
			indent = maxIndent
		}
	} else {
		indent = minIndent + increment - 1
		breaks, endMark = s.scanBlockScalarBreaks(indent)
	}
	var lineBreak runeBuf
	for r.column == indent && r.peek() != 0 {
		chunks = append(chunks, breaks...)
		leadingNonSpace := r.peek() != ' ' && r.peek() != '\t'
		length := 0
		for !isNullOrLinebr(r.peekAt(length)) {
			length++
		}
		chunks = append(chunks, r.prefixForward(length)...)
		lineBreak = s.scanLineBreak()
		breaks, endMark = s.scanBlockScalarBreaks(indent)
		if r.column == indent && r.peek() != 0 {
			if folded && len(lineBreak) == 1 && lineBreak[0] == '\n' && leadingNonSpace &&
				r.peek() != ' ' && r.peek() != '\t' {
				if len(breaks) == 0 {
					chunks = append(chunks, ' ')
				}
			} else {
				chunks = append(chunks, lineBreak...)
			}
		} else {
			break
		}
	}
	if chompi.tailIsNotFalse() {
		chunks = append(chunks, lineBreak...)
	}
	if chompi.tailIsTrue() {
		chunks = append(chunks, breaks...)
	}
	return &token{id: tokScalar, value: chunks.String(), plain: false, style: style, start: startMark, end: endMark}
}

func (s *scanner) scanBlockScalarIndicators(startMark mark) chomping {
	r := s.r
	var ch chomping
	ch.increment = -1
	c := r.peek()
	indicator := func(c rune) {
		ch.set = true
		ch.keep = c == '+'
	}
	// increment is Integer.parseInt(String.valueOf(Character.toChars(c))).
	increment := func(c rune) int {
		v, ok := javaParseInt([]rune{c}, 10)
		if !ok {
			throw(&Error{Class: "NumberFormatException", Problem: `For input string: "` + string(c) + `"`})
		}
		return v
	}
	zero := func() {
		throw(scannerError("while scanning a block scalar", &startMark,
			"expected indentation indicator in the range 1-9, but found 0", r.mark()))
	}
	if c == '-' || c == '+' {
		indicator(c)
		r.forward1()
		c = r.peek()
		if javaIsDigit(c) {
			ch.increment = increment(c)
			if ch.increment == 0 {
				zero()
			}
			r.forward1()
		}
	} else if javaIsDigit(c) {
		ch.increment = increment(c)
		if ch.increment == 0 {
			zero()
		}
		r.forward1()
		c = r.peek()
		if c == '-' || c == '+' {
			indicator(c)
			r.forward1()
		}
	}
	c = r.peek()
	if !isNullBlLinebr(c) {
		throw(scannerError("while scanning a block scalar", &startMark,
			fmt.Sprintf("expected chomping or indentation indicators, but found %s(%d)", string(c), c), r.mark()))
	}
	return ch
}

func (s *scanner) scanBlockScalarIgnoredLine(startMark mark) {
	r := s.r
	for r.peek() == ' ' {
		r.forward1()
	}
	if r.peek() == '#' {
		s.scanComment()
	}
	c := r.peek()
	lineBreak := s.scanLineBreak()
	if len(lineBreak) == 0 && c != 0 {
		throw(scannerError("while scanning a block scalar", &startMark,
			fmt.Sprintf("expected a comment or a line break, but found %s(%d)", string(c), c), r.mark()))
	}
}

func (s *scanner) scanBlockScalarIndentation() (chunks runeBuf, maxIndent int, endMark mark) {
	r := s.r
	endMark = r.mark()
	for {
		c := r.peek()
		if !(isLinebr(c) || c == ' ' || c == '\r') {
			break
		}
		if c != ' ' {
			chunks = append(chunks, s.scanLineBreak()...)
			endMark = r.mark()
		} else {
			r.forward1()
			if r.column > maxIndent {
				maxIndent = r.column
			}
		}
	}
	return chunks, maxIndent, endMark
}

func (s *scanner) scanBlockScalarBreaks(indent int) (chunks runeBuf, endMark mark) {
	r := s.r
	endMark = r.mark()
	col := r.column
	for col < indent && r.peek() == ' ' {
		r.forward1()
		col++
	}
	for {
		lineBreak := s.scanLineBreak()
		if len(lineBreak) == 0 {
			break
		}
		chunks = append(chunks, lineBreak...)
		endMark = r.mark()
		col = r.column
		for col < indent && r.peek() == ' ' {
			r.forward1()
			col++
		}
	}
	return chunks, endMark
}

func (s *scanner) scanFlowScalar(style byte) *token {
	r := s.r
	double := style == '"'
	var chunks runeBuf
	startMark := r.mark()
	quote := r.peek()
	r.forward1()
	s.scanFlowScalarNonSpaces(double, startMark, &chunks)
	for r.peek() != quote {
		s.scanFlowScalarSpaces(startMark, &chunks)
		s.scanFlowScalarNonSpaces(double, startMark, &chunks)
	}
	r.forward1()
	return &token{id: tokScalar, value: chunks.String(), plain: false, style: style, start: startMark, end: r.mark()}
}

func (s *scanner) scanFlowScalarNonSpaces(doubleQuoted bool, startMark mark, chunks *runeBuf) {
	r := s.r
	for {
		length := 0
		for {
			c := r.peekAt(length)
			if hasExtra(isNullBlTLinebr(c), c, "'\"\\") {
				break
			}
			length++
		}
		if length != 0 {
			*chunks = append(*chunks, r.prefixForward(length)...)
		}
		c := r.peek()
		switch {
		case !doubleQuoted && c == '\'' && r.peekAt(1) == '\'':
			*chunks = append(*chunks, '\'')
			r.forward(2)
		case doubleQuoted && c == '\'' || !doubleQuoted && (c == '"' || c == '\\'):
			*chunks = append(*chunks, c)
			r.forward1()
		case doubleQuoted && c == '\\':
			r.forward1()
			c = r.peek()
			if rep, ok := escapeReplacement(c); ok {
				*chunks = append(*chunks, rep)
				r.forward1()
			} else if n := escapeCodeLength(c); n > 0 {
				length = n
				r.forward1()
				hex := r.prefix(length)
				for _, h := range hex {
					if !(h >= '0' && h <= '9' || h >= 'A' && h <= 'F' || h >= 'a' && h <= 'f') {
						throw(scannerError("while scanning a double-quoted scalar", &startMark,
							fmt.Sprintf("expected escape sequence of %d hexadecimal numbers, but found: %s", length, string(hex)), r.mark()))
					}
				}
				decimal, ok := javaParseInt(hex, 16)
				if !ok {
					// Integer.parseInt throws a NumberFormatException, which
					// SnakeYAML does not catch here.
					throw(&Error{Class: "NumberFormatException", Problem: `For input string: "` + string(hex) + `" under radix 16`})
				}
				if decimal > 0x10FFFF {
					throw(scannerError("while scanning a double-quoted scalar", &startMark,
						"found unknown escape character "+string(hex), r.mark()))
				}
				*chunks = append(*chunks, rune(decimal))
				r.forward(length)
			} else if lb := s.scanLineBreak(); len(lb) > 0 {
				*chunks = append(*chunks, s.scanFlowScalarBreaks(startMark)...)
			} else {
				throw(scannerError("while scanning a double-quoted scalar", &startMark,
					fmt.Sprintf("found unknown escape character %s(%d)", string(c), c), r.mark()))
			}
		default:
			return
		}
	}
}

// escapeReplacement is ESCAPE_REPLACEMENTS.
func escapeReplacement(c rune) (rune, bool) {
	switch c {
	case '0':
		return 0, true
	case 'a':
		return 7, true
	case 'b':
		return 8, true
	case 't':
		return 9, true
	case 'n':
		return '\n', true
	case 'v':
		return 0x0B, true
	case 'f':
		return 0x0C, true
	case 'r':
		return '\r', true
	case 'e':
		return 0x1B, true
	case ' ':
		return ' ', true
	case '"':
		return '"', true
	case '\\':
		return '\\', true
	case 'N':
		return 0x85, true
	case '_':
		return 0xA0, true
	case 'L':
		return 0x2028, true
	case 'P':
		return 0x2029, true
	}
	return 0, false
}

// escapeCodeLength is ESCAPE_CODES; 0 means not a hex escape.
func escapeCodeLength(c rune) int {
	switch c {
	case 'x':
		return 2
	case 'u':
		return 4
	case 'U':
		return 8
	}
	return 0
}

func (s *scanner) scanFlowScalarSpaces(startMark mark, chunks *runeBuf) {
	r := s.r
	length := 0
	for c := r.peekAt(length); c == ' ' || c == '\t'; c = r.peekAt(length) {
		length++
	}
	whitespaces := r.prefixForward(length)
	c := r.peek()
	if c == 0 {
		throw(scannerError("while scanning a quoted scalar", &startMark, "found unexpected end of stream", r.mark()))
	}
	lineBreak := s.scanLineBreak()
	if len(lineBreak) > 0 {
		breaks := s.scanFlowScalarBreaks(startMark)
		if !(len(lineBreak) == 1 && lineBreak[0] == '\n') {
			*chunks = append(*chunks, lineBreak...)
		} else if len(breaks) == 0 {
			*chunks = append(*chunks, ' ')
		}
		*chunks = append(*chunks, breaks...)
	} else {
		*chunks = append(*chunks, whitespaces...)
	}
}

func (s *scanner) scanFlowScalarBreaks(startMark mark) runeBuf {
	r := s.r
	var chunks runeBuf
	for {
		prefix := r.prefix(3)
		if (runesEq(prefix, "---") || runesEq(prefix, "...")) && isNullBlTLinebr(r.peekAt(3)) {
			throw(scannerError("while scanning a quoted scalar", &startMark, "found unexpected document separator", r.mark()))
		}
		for c := r.peek(); c == ' ' || c == '\t'; c = r.peek() {
			r.forward1()
		}
		lineBreak := s.scanLineBreak()
		if len(lineBreak) > 0 {
			chunks = append(chunks, lineBreak...)
		} else {
			return chunks
		}
	}
}

func (s *scanner) scanPlain() *token {
	r := s.r
	var chunks runeBuf
	startMark := r.mark()
	endMark := startMark
	indent := s.indent + 1
	var spaces runeBuf
	for {
		length := 0
		if r.peek() == '#' {
			break
		}
		for {
			c := r.peekAt(length)
			if isNullBlTLinebr(c) {
				break
			}
			if c == ':' {
				extra := ""
				if s.flowLevel != 0 {
					extra = ",[]{}"
				}
				c2 := r.peekAt(length + 1)
				if hasExtra(isNullBlTLinebr(c2), c2, extra) {
					break
				}
			}
			if s.flowLevel != 0 && strings.ContainsRune(",?[]{}", c) {
				break
			}
			length++
		}
		if length == 0 {
			break
		}
		s.allowSimpleKey = false
		chunks = append(chunks, spaces...)
		chunks = append(chunks, r.prefixForward(length)...)
		endMark = r.mark()
		spaces = s.scanPlainSpaces()
		if len(spaces) == 0 || r.peek() == '#' || s.flowLevel == 0 && r.column < indent {
			break
		}
	}
	return &token{id: tokScalar, value: chunks.String(), plain: true, start: startMark, end: endMark}
}

func (s *scanner) scanPlainSpaces() runeBuf {
	r := s.r
	length := 0
	for r.peekAt(length) == ' ' || r.peekAt(length) == '\t' {
		length++
	}
	whitespaces := r.prefixForward(length)
	lineBreak := s.scanLineBreak()
	if len(lineBreak) > 0 {
		s.allowSimpleKey = true
		prefix := r.prefix(3)
		if runesEq(prefix, "---") || runesEq(prefix, "...") && isNullBlTLinebr(r.peekAt(3)) {
			return nil
		}
		var breaks runeBuf
		for {
			if r.peek() == ' ' {
				r.forward1()
			} else {
				lb := s.scanLineBreak()
				if len(lb) > 0 {
					breaks = append(breaks, lb...)
					prefix = r.prefix(3)
					if runesEq(prefix, "---") || runesEq(prefix, "...") && isNullBlTLinebr(r.peekAt(3)) {
						return nil
					}
				} else {
					break
				}
			}
		}
		if !(len(lineBreak) == 1 && lineBreak[0] == '\n') {
			return append(runeBuf(append([]rune(nil), lineBreak...)), breaks...)
		} else if len(breaks) == 0 {
			return runeBuf{' '}
		}
		return breaks
	}
	return append(runeBuf(nil), whitespaces...)
}

func (s *scanner) scanTagHandle(name string, startMark mark) string {
	r := s.r
	c := r.peek()
	if c != '!' {
		throw(scannerError("while scanning a "+name, &startMark,
			fmt.Sprintf("expected '!', but found %s(%d)", string(c), c), r.mark()))
	}
	length := 1
	c = r.peekAt(length)
	if c != ' ' {
		for isAlpha(c) {
			length++
			c = r.peekAt(length)
		}
		if c != '!' {
			r.forward(length)
			throw(scannerError("while scanning a "+name, &startMark,
				fmt.Sprintf("expected '!', but found %s(%d)", string(c), c), r.mark()))
		}
		length++
	}
	return string(r.prefixForward(length))
}

func (s *scanner) scanTagURI(name string, startMark mark) string {
	r := s.r
	var chunks runeBuf
	length := 0
	c := r.peekAt(length)
	for isURIChar(c) {
		if c == '%' {
			chunks = append(chunks, r.prefixForward(length)...)
			length = 0
			chunks = append(chunks, s.scanURIEscapes(name, startMark)...)
		} else {
			length++
		}
		c = r.peekAt(length)
	}
	if length != 0 {
		chunks = append(chunks, r.prefixForward(length)...)
	}
	if len(chunks) == 0 {
		throw(scannerError("while scanning a "+name, &startMark,
			fmt.Sprintf("expected URI, but found %s(%d)", string(c), c), r.mark()))
	}
	return chunks.String()
}

func (s *scanner) scanURIEscapes(name string, startMark mark) []rune {
	r := s.r
	length := 1
	for r.peekAt(length*3) == '%' {
		length++
	}
	beginningMark := r.mark()
	buf := make([]byte, 0, length)
	for r.peek() == '%' {
		r.forward1()
		code, ok := javaParseInt(r.prefix(2), 16)
		if !ok {
			c1 := r.peek()
			c2 := r.peekAt(1)
			throw(scannerError("while scanning a "+name, &startMark,
				fmt.Sprintf("expected URI escape sequence of 2 hexadecimal numbers, but found %s(%d) and %s(%d)", string(c1), c1, string(c2), c2), r.mark()))
		}
		buf = append(buf, byte(code))
		r.forward(2)
	}
	str, msg := decodeUTF8Strict(buf)
	if msg != "" {
		throw(scannerError("while scanning a "+name, &startMark, "expected URI in UTF-8: "+msg, beginningMark))
	}
	return []rune(str)
}

// scanLineBreak returns the normalised line break, or nil.
func (s *scanner) scanLineBreak() runeBuf {
	r := s.r
	c := r.peek()
	if c == '\r' || c == '\n' || c == 0x85 {
		if c == '\r' && r.peekAt(1) == '\n' {
			r.forward(2)
		} else {
			r.forward1()
		}
		return runeBuf{'\n'}
	} else if c == 0x2028 || c == 0x2029 {
		r.forward1()
		return runeBuf{c}
	}
	return nil
}
