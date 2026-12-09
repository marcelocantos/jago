// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Command is the kind of statement pgjdbc's parser recognised. It
// decides whether RETURNING may be appended for generated keys.
type Command int

const (
	CommandBlank Command = iota
	CommandInsert
	CommandUpdate
	CommandDelete
	CommandSelect
	CommandWith
	CommandCreate
	CommandAlter
	CommandMove
)

// Native is one statement as it is sent to the server: `?` rewritten to
// `$n`, split from its neighbours at top-level semicolons.
type Native struct {
	SQL string
	// BindPositions are the offsets of each `$n` in SQL, in UTF-16
	// units as pgjdbc counts them. Only their number and order matter
	// here.
	BindPositions []int
	Command       Command
	Returning     bool
}

// NumParams is the number of bind parameters.
func (n *Native) NumParams() int { return len(n.BindPositions) }

// Literal renders the statement with parameter literals in place of the
// binds, as pgjdbc does for the message of a failed batch entry.
func (n *Native) Literal(params []Param) string {
	if len(n.BindPositions) == 0 {
		return n.SQL
	}
	units := utf16.Encode([]rune(n.SQL))
	var out []uint16
	prev := 0
	for i, pos := range n.BindPositions {
		out = append(out, units[prev:pos]...)
		lit := "?"
		if i < len(params) {
			lit = params[i].Literal
		}
		out = append(out, utf16.Encode([]rune(lit))...)
		prev = pos + len(bindName(i+1))
	}
	out = append(out, units[prev:]...)
	return string(utf16.Decode(out))
}

func bindName(i int) string { return "$" + strconv.Itoa(i) }

// ParseJDBC is pgjdbc's Parser.parseJdbcSql with standard-conforming
// strings on and batch rewriting off: it rewrites `?` placeholders to
// `$n` (when withParameters), splits the text at top-level semicolons,
// and appends RETURNING to a data-modifying statement when generated
// keys were asked for. returning is nil when they were not, {"*"} for
// Statement.RETURN_GENERATED_KEYS, or the column names.
//
// The text is handled in UTF-16 code units, as the Java original does.
func ParseJDBC(query string, withParameters bool, returning []string) []Native {
	a := utf16.Encode([]rune(query))
	var natives []Native
	var native []uint16
	var binds []int
	fragmentStart := 0
	inParen := 0
	isReturningPresent, isReturningPresentPrev := false, false
	isBeginPresent, isBeginAtomicPresent := false, false
	current, prev := CommandBlank, CommandBlank
	numberOfStatements := 0
	whitespaceOnly := true
	keywordStart, keywordEnd := -1, -1
	isInsertPresent := false

	addReturning := func() bool {
		if isReturningPresent || len(returning) == 0 {
			return false
		}
		if current != CommandInsert && current != CommandUpdate && current != CommandDelete && current != CommandWith {
			return false
		}
		text := "\nRETURNING "
		if len(returning) == 1 && strings.HasPrefix(returning[0], "*") {
			text += "*"
		} else {
			for i, col := range returning {
				if i > 0 {
					text += ", "
				}
				text += EscapeIdentifier(col)
			}
		}
		native = append(native, utf16.Encode([]rune(text))...)
		return true
	}
	emit := func() Native {
		return Native{SQL: string(utf16.Decode(native)), BindPositions: append([]int(nil), binds...), Command: current, Returning: isReturningPresent}
	}

	for i := 0; i < len(a); i++ {
		c := a[i]
		isKeyWordChar := false
		whitespaceOnly = whitespaceOnly && (c == ';' || isJavaWhitespace(c))
		keywordEnd = i
		switch c {
		case '\'':
			i = parseSingleQuotes(a, i)
		case '"':
			i = parseDoubleQuotes(a, i)
		case '-':
			i = parseLineComment(a, i)
		case '/':
			i = parseBlockComment(a, i)
		case '$':
			i = parseDollarQuotes(a, i)
		case ')':
			inParen--
		case '?':
			native = append(native, a[fragmentStart:i]...)
			if i+1 < len(a) && a[i+1] == '?' {
				native = append(native, '?')
				i++
			} else if !withParameters {
				native = append(native, '?')
			} else {
				binds = append(binds, len(native))
				native = append(native, utf16.Encode([]rune(bindName(len(binds))))...)
			}
			fragmentStart = i + 1
		case ';':
			if !isBeginAtomicPresent && inParen == 0 {
				if !whitespaceOnly {
					numberOfStatements++
					native = append(native, a[fragmentStart:i]...)
					whitespaceOnly = true
				}
				fragmentStart = i + 1
				if len(native) > 0 {
					if addReturning() {
						isReturningPresent = true
					}
					natives = append(natives, emit())
				}
				prev = current
				isReturningPresentPrev = isReturningPresent
				current = CommandBlank
				isReturningPresent = false
				binds = nil
				native = nil
			}
		default:
			if keywordStart >= 0 {
				isKeyWordChar = isIdentifierCont(c)
			} else {
				isKeyWordChar = isIdentifierStart(c)
				if isKeyWordChar {
					keywordStart = i
				}
			}
		}
		if keywordStart >= 0 && (i == len(a)-1 || !isKeyWordChar) {
			end := keywordEnd
			if isKeyWordChar {
				end = i + 1
			}
			word := ""
			if end > keywordStart && end <= len(a) {
				word = strings.ToLower(string(utf16.Decode(a[keywordStart:end])))
			}
			if current == CommandBlank {
				switch word {
				case "create":
					current = CommandCreate
				case "alter":
					current = CommandAlter
				case "update":
					current = CommandUpdate
				case "delete":
					current = CommandDelete
				case "move":
					current = CommandMove
				case "select":
					current = CommandSelect
				case "with":
					current = CommandWith
				case "insert":
					if !isInsertPresent && len(natives) == 0 {
						isInsertPresent = true
						current = CommandInsert
					}
				}
			} else if current == CommandWith && inParen == 0 {
				if cmd, ok := withCommand(a, i, word); ok {
					current = cmd
				}
			} else if current == CommandCreate {
				if word == "begin" {
					isBeginPresent = true
				} else if isBeginPresent {
					if word == "atomic" {
						isBeginAtomicPresent = true
					}
					isBeginPresent = false
				}
			}
			if inParen != 0 || c == ')' {
				// RETURNING cannot be present in parentheses.
			} else if word == "returning" {
				isReturningPresent = true
			}
			keywordStart = -1
		}
		if c == '(' {
			inParen++
		}
	}

	if fragmentStart < len(a) && !whitespaceOnly {
		native = append(native, a[fragmentStart:]...)
	} else if numberOfStatements > 1 {
		isReturningPresent = false
		current = CommandBlank
	} else if numberOfStatements == 1 {
		isReturningPresent = isReturningPresentPrev
		current = prev
	}
	if len(native) == 0 {
		return natives
	}
	if addReturning() {
		isReturningPresent = true
	}
	last := emit()
	if natives == nil {
		return []Native{last}
	}
	if !whitespaceOnly {
		natives = append(natives, last)
	}
	return natives
}

// withCommand is Parser.parseWithCommandType: inside WITH, a DML
// keyword that is not followed by AS names the statement's command.
func withCommand(a []uint16, i int, word string) (Command, bool) {
	var cmd Command
	switch word {
	case "update":
		cmd = CommandUpdate
	case "delete":
		cmd = CommandDelete
	case "insert":
		cmd = CommandInsert
	case "select":
		cmd = CommandSelect
	default:
		return 0, false
	}
	next := i
	for ; next < len(a); next++ {
		c := a[next]
		if c == '-' {
			next = parseLineComment(a, next)
		} else if c == '/' {
			next = parseBlockComment(a, next)
		} else if !isJavaWhitespace(c) {
			break
		}
	}
	if next+2 >= len(a) {
		return cmd, true
	}
	isAs := (a[next] == 'a' || a[next] == 'A') && (a[next+1] == 's' || a[next+1] == 'S')
	if !isAs || isIdentifierCont(a[next+2]) {
		return cmd, true
	}
	return 0, false
}

func parseSingleQuotes(q []uint16, offset int) int {
	// E'...' strings take backslash escapes.
	escapes := offset >= 2 && (q[offset-1] == 'e' || q[offset-1] == 'E') && charTerminatesIdentifier(q[offset-2])
	for offset++; offset < len(q); offset++ {
		switch {
		case escapes && q[offset] == '\\':
			offset++
		case q[offset] == '\'':
			return offset
		}
	}
	return len(q)
}

func charTerminatesIdentifier(c uint16) bool {
	return c == '"' || isSpace(c) || isOperatorChar(c)
}

func isSpace(c uint16) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isOperatorChar(c uint16) bool {
	return c < 128 && strings.IndexByte(",()[].;:+-*/%^<>=~!@#&|`?", byte(c)) >= 0
}

func parseDoubleQuotes(q []uint16, offset int) int {
	for offset++; offset < len(q) && q[offset] != '"'; offset++ {
	}
	return offset
}

func parseLineComment(q []uint16, offset int) int {
	if offset+1 < len(q) && q[offset+1] == '-' {
		for offset+1 < len(q) {
			offset++
			if q[offset] == '\r' || q[offset] == '\n' {
				break
			}
		}
	}
	return offset
}

func parseBlockComment(q []uint16, offset int) int {
	if offset+1 < len(q) && q[offset+1] == '*' {
		level := 1
		for offset += 2; offset < len(q); offset++ {
			switch q[offset-1] {
			case '*':
				if q[offset] == '/' {
					level--
					offset++
				}
			case '/':
				if q[offset] == '*' {
					level++
					offset++
				}
			}
			if level == 0 {
				offset--
				break
			}
		}
	}
	return offset
}

func parseDollarQuotes(q []uint16, offset int) int {
	if offset+1 < len(q) && (offset == 0 || !isIdentifierCont(q[offset-1])) {
		endIdx := -1
		if q[offset+1] == '$' {
			endIdx = offset + 1
		} else if q[offset+1] != '$' && isIdentifierStart(q[offset+1]) {
			for d := offset + 2; d < len(q); d++ {
				if q[d] == '$' {
					endIdx = d
					break
				} else if !isIdentifierCont(q[d]) {
					break
				}
			}
		}
		if endIdx > 0 {
			tagIdx := offset
			tagLen := endIdx - offset + 1
			offset = endIdx
			for offset++; offset < len(q); offset++ {
				if q[offset] == '$' && subArraysEqual(q, tagIdx, offset, tagLen) {
					offset += tagLen - 1
					break
				}
			}
		}
	}
	return offset
}

func subArraysEqual(q []uint16, a, b, n int) bool {
	if a < 0 || b < 0 || a >= len(q) || b >= len(q) || a+n > len(q) || b+n > len(q) {
		return false
	}
	for i := 0; i < n; i++ {
		if q[a+i] != q[b+i] {
			return false
		}
	}
	return true
}

// isIdentifierStart is Character.isJavaIdentifierStart for one UTF-16
// unit: a letter, a currency symbol or a connecting punctuation.
func isIdentifierStart(c uint16) bool {
	r := rune(c)
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Sc, r) || unicode.Is(unicode.Pc, r)
}

// isIdentifierCont is Character.isJavaIdentifierPart for one UTF-16
// unit.
func isIdentifierCont(c uint16) bool {
	r := rune(c)
	return isIdentifierStart(c) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) ||
		(r <= 8) || (r >= 0x0e && r <= 0x1b) || (r >= 0x7f && r <= 0x9f) || unicode.Is(unicode.Cf, r)
}

// isJavaWhitespace is Character.isWhitespace for one UTF-16 unit.
func isJavaWhitespace(c uint16) bool {
	r := rune(c)
	switch r {
	case '\t', '\n', 0x0b, '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f:
		return true
	case 0x00a0, 0x2007, 0x202f:
		return false
	}
	return unicode.Is(unicode.Zs, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
}

// EscapeIdentifier is pgjdbc's Utils.escapeIdentifier: the name in
// double quotes, with embedded quotes doubled.
func EscapeIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// EscapeLiteral is pgjdbc's Utils.escapeLiteral with
// standard-conforming strings: quotes doubled.
func EscapeLiteral(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// HasJDBCEscape reports whether the text has a `{` outside quotes,
// comments and dollar quotes: JDBC escape syntax ({fn ...}, {d ...},
// {call ...}), which pgjdbc rewrites and this pack does not implement.
func HasJDBCEscape(query string) bool {
	a := utf16.Encode([]rune(query))
	for i := 0; i < len(a); i++ {
		switch a[i] {
		case '\'':
			i = parseSingleQuotes(a, i)
		case '"':
			i = parseDoubleQuotes(a, i)
		case '-':
			i = parseLineComment(a, i)
		case '/':
			i = parseBlockComment(a, i)
		case '$':
			i = parseDollarQuotes(a, i)
		case '{':
			return true
		}
	}
	return false
}
