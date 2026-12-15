// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/pgval"
)

// Kind classifies a statement for comparison.
type Kind string

const (
	// KindWrite changes data: INSERT, UPDATE, DELETE, MERGE, COPY,
	// TRUNCATE, CALL, DO, or a WITH that contains one of these.
	KindWrite Kind = "write"
	// KindLock reads with a row lock (SELECT … FOR UPDATE/SHARE). Locks
	// decide behaviour under concurrency, so they compare like writes.
	KindLock Kind = "lock"
	// KindRead reads without locking.
	KindRead Kind = "read"
	// KindDDL changes the schema.
	KindDDL Kind = "ddl"
	// KindTx is a transaction boundary or savepoint.
	KindTx Kind = "tx"
	// KindSession changes session settings that change results
	// (search_path, TIME ZONE, statement_timeout, role, …). Compared.
	KindSession Kind = "session"
	// KindHousekeeping is driver or pool chatter that can neither read nor
	// change the application's data: the settings drivers set for
	// themselves, SHOW, empty validation queries, a SELECT of constants and
	// session facts with no FROM (SELECT 1, select current_catalog, select
	// version()), and reads of the system catalogue alone. Recorded, not
	// compared (D35).
	KindHousekeeping Kind = "housekeeping"
)

// driverSettingRE matches SET statements drivers and pools issue for
// their own purposes, and transaction characteristics (recorded on the
// transaction instead).
var driverSettingRE = regexp.MustCompile(`(?i)^(set|reset)\s+(session\s+|local\s+)?(extra_float_digits|application_name|client_encoding|datestyle|intervalstyle|bytea_output|client_min_messages|session\s+characteristics|transaction)\b`)

var (
	lockRE      = regexp.MustCompile(`(?i)\bfor\s+(no\s+key\s+update|update|key\s+share|share)\b`)
	withWriteRE = regexp.MustCompile(`(?i)\b(insert|update|delete|merge)\b`)
	commentRE   = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)
	// sideEffectRE names built-in functions that change state although
	// they are called from a SELECT: such a statement is never
	// housekeeping, whatever it reads.
	sideEffectRE = regexp.MustCompile(`(?i)\b(nextval|setval|set_config|pg_advisory\w*|pg_try_advisory\w*|pg_notify|lo_\w+|dblink\w*|pg_sleep\w*)\s*\(`)
)

// sessionFuncs return facts about the session or the server, never the
// application's data.
var sessionFuncs = map[string]bool{
	"version": true, "current_schema": true, "current_schemas": true, "current_setting": true,
	"current_database": true, "txid_current": true, "pg_backend_pid": true,
}

// sessionWords are the SQL keywords of the same kind (no parentheses).
// current_catalog is pgjdbc's getCatalog(): the database the connection
// was opened with (J46, D35).
var sessionWords = map[string]bool{"current_catalog": true, "current_schema": true}

// Classify decides a statement's kind from its text and, when known, the
// command tag the server returned.
func Classify(sql, tag string) Kind {
	text := strings.TrimSpace(commentRE.ReplaceAllString(stripLiterals(sql), " "))
	text = strings.TrimRight(text, "; \t\n")
	if text == "" {
		return KindHousekeeping
	}
	word := strings.ToUpper(firstWord(text))
	switch word {
	case "BEGIN", "START", "COMMIT", "END", "ROLLBACK", "ABORT", "SAVEPOINT", "RELEASE":
		return KindTx
	case "PREPARE":
		if strings.HasPrefix(strings.ToUpper(Normalize(text)), "PREPARE TRANSACTION") {
			return KindTx
		}
	case "SET", "RESET":
		if driverSettingRE.MatchString(Normalize(text)) {
			return KindHousekeeping
		}
		return KindSession
	case "SHOW", "DISCARD", "DEALLOCATE":
		return KindHousekeeping
	case "LISTEN", "UNLISTEN", "NOTIFY":
		return KindWrite
	}
	if readsNothing(text) {
		return KindHousekeeping
	}
	verb := strings.ToUpper(firstWord(tag))
	if verb == "" {
		verb = word
	}
	switch verb {
	case "INSERT", "UPDATE", "DELETE", "MERGE", "COPY", "TRUNCATE", "CALL", "DO":
		return KindWrite
	case "CREATE", "ALTER", "DROP", "COMMENT", "GRANT", "REVOKE":
		return KindDDL
	}
	if word == "WITH" && withWriteRE.MatchString(text) {
		return KindWrite
	}
	if lockRE.MatchString(text) {
		return KindLock
	}
	return KindRead
}

// readsNothing reports whether a statement (literals emptied, comments
// removed) can neither read nor change the application's data, so a
// second implementation may send it more or fewer times without that
// being a difference: a SELECT with no FROM of constants, casts and
// session facts, or a SELECT whose every relation is in the system
// catalogue. Anything it cannot positively recognise is compared: an
// application relation anywhere, any other function without a FROM, a
// state-changing built-in, SELECT … INTO, a row lock (D35).
func readsNothing(text string) bool {
	toks := lexSQL(text)
	if len(toks) == 0 {
		return true
	}
	first := strings.ToLower(toks[0])
	if first != "select" && first != "with" {
		return false
	}
	if sideEffectRE.MatchString(text) || lockRE.MatchString(text) {
		return false
	}
	lower := make([]string, len(toks))
	for i, t := range toks {
		lower[i] = strings.ToLower(t)
		if lower[i] == "into" {
			return false
		}
	}
	ctes := map[string]bool{}
	if first == "with" {
		for i := 1; i+1 < len(lower); i++ {
			// name [ (columns) ] AS [ [NOT] MATERIALIZED ] (
			if !isIdentTok(toks[i]) {
				continue
			}
			j := i + 1
			if lower[j] == "(" {
				j = skipParens(lower, j)
			}
			if j < len(lower) && lower[j] == "as" {
				j++
				for j < len(lower) && (lower[j] == "not" || lower[j] == "materialized") {
					j++
				}
				if j < len(lower) && lower[j] == "(" {
					ctes[unquote(lower[i])] = true
				}
			}
		}
	}
	sawFrom := false
	for i := 0; i < len(lower); i++ {
		if lower[i] != "from" && lower[i] != "join" {
			continue
		}
		sawFrom = true
		j := i + 1
		for j < len(lower) && (lower[j] == "only" || lower[j] == "lateral") {
			j++
		}
		for j < len(lower) {
			if lower[j] == "(" {
				break // a subquery or VALUES: its own FROMs are checked in turn
			}
			if !isIdentTok(toks[j]) {
				return false
			}
			parts := []string{unquote(lower[j])}
			j++
			for j+1 < len(lower) && lower[j] == "." && isIdentTok(toks[j+1]) {
				parts = append(parts, unquote(lower[j+1]))
				j += 2
			}
			name := parts[len(parts)-1]
			if j < len(lower) && lower[j] == "(" {
				if !catalogueName(parts) && !sessionFuncs[name] && name != "unnest" && name != "generate_series" {
					return false
				}
				j = skipParens(lower, j)
			} else if !catalogueName(parts) && !(len(parts) == 1 && ctes[name]) {
				return false
			}
			if j < len(lower) && lower[j] == "as" {
				j += 2
			} else if j < len(lower) && isIdentTok(toks[j]) && !fromKeywords[lower[j]] {
				j++
			}
			if j < len(lower) && lower[j] == "(" {
				j = skipParens(lower, j) // alias column list
			}
			if j < len(lower) && lower[j] == "," {
				j++
				continue
			}
			break
		}
	}
	if sawFrom {
		return true
	}
	if first != "select" {
		return false
	}
	for i := 1; i < len(lower); i++ {
		t := lower[i]
		switch {
		case t == "(" || t == ")" || t == "," || t == "''" || t == "true" || t == "false" || t == "null":
		case isNumberTok(t) || strings.HasPrefix(t, "$"):
		case t == "::" && i+1 < len(lower) && isIdentTok(toks[i+1]):
			i++ // a cast's type name
		case t == "as" && i+1 < len(lower) && isIdentTok(toks[i+1]):
			i++ // a column alias
		case sessionWords[t] && (i+1 >= len(lower) || lower[i+1] != "("):
		case sessionFuncs[t] && i+1 < len(lower) && lower[i+1] == "(":
		default:
			return false
		}
	}
	return true
}

// fromKeywords end a relation in a FROM list where an alias could stand.
var fromKeywords = map[string]bool{
	"where": true, "join": true, "on": true, "using": true, "left": true, "right": true, "inner": true,
	"outer": true, "full": true, "cross": true, "natural": true, "group": true, "order": true, "limit": true,
	"offset": true, "having": true, "union": true, "except": true, "intersect": true, "window": true,
	"for": true, "fetch": true, "lateral": true, "tablesample": true, "returning": true,
}

// catalogueName reports whether a qualified name is in the system
// catalogue: schema pg_catalog or information_schema, or an unqualified
// pg_ name (pg_catalog comes first on every search path).
func catalogueName(parts []string) bool {
	if len(parts) >= 2 {
		s := parts[len(parts)-2]
		return s == "pg_catalog" || s == "information_schema"
	}
	return strings.HasPrefix(parts[0], "pg_")
}

// lexSQL splits a statement into identifiers (quoted ones keep their
// quotes), numbers, emptied string literals (”), parameters ($1), the
// cast operator (::) and single punctuation characters.
func lexSQL(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				j = len(s) - i - 1
			}
			out = append(out, "''")
			i += j + 2
		case c == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				j = len(s) - i - 1
			}
			out = append(out, s[i:min(len(s), i+j+2)])
			i += j + 2
		case c == ':' && i+1 < len(s) && s[i+1] == ':':
			out = append(out, "::")
			i += 2
		case c == '$' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			out = append(out, s[i:j])
			i = j
		case isIdent(c):
			j := i
			for j < len(s) && (isIdent(s[j]) || s[j] == '$') {
				j++
			}
			if j < len(s) && s[j] == '\'' && j-i == 1 && (c == 'E' || c == 'e' || c == 'B' || c == 'b' || c == 'X' || c == 'x' || c == 'U' || c == 'u') {
				i = j // a prefixed literal: E'…', B'…', X'…'
				continue
			}
			out = append(out, s[i:j])
			i = j
		default:
			out = append(out, string(c))
			i++
		}
	}
	return out
}

func isIdentTok(t string) bool {
	if t == "" {
		return false
	}
	if t[0] == '"' {
		return true
	}
	return t[0] == '_' || (t[0] >= 'a' && t[0] <= 'z') || (t[0] >= 'A' && t[0] <= 'Z')
}

func isNumberTok(t string) bool {
	return t != "" && t[0] >= '0' && t[0] <= '9'
}

func unquote(t string) string {
	if len(t) >= 2 && t[0] == '"' && t[len(t)-1] == '"' {
		return t[1 : len(t)-1]
	}
	return t
}

// skipParens returns the index after the parenthesis group opening at i.
func skipParens(toks []string, i int) int {
	depth := 0
	for ; i < len(toks); i++ {
		switch toks[i] {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return i
}

// stripLiterals empties single-quoted string literals, so their contents
// cannot look like keywords.
func stripLiterals(sql string) string {
	var b strings.Builder
	in := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if ch == '\'' {
			if in && i+1 < len(sql) && sql[i+1] == '\'' {
				i++ // doubled quote inside a literal
				continue
			}
			in = !in
			b.WriteByte(ch)
			continue
		}
		if !in {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// Normalize collapses runs of white space outside quoted text and strips
// a trailing semicolon, so formatting differences do not count.
func Normalize(sql string) string {
	var b strings.Builder
	space := false
	var quote byte
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if quote != 0 {
			b.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			quote = ch
			b.WriteByte(ch)
		case ' ', '\t', '\n', '\r', '\f':
			space = true
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteByte(ch)
		}
	}
	return strings.TrimRight(strings.TrimSpace(b.String()), "; ")
}

// Describer returns the server's parameter types for a statement, given
// the types the driver declared (0 where it declared none). It returns
// nil when the statement cannot be described.
type Describer func(sql string, declared []uint32) []uint32

// CanonicalParams gives a statement's bind values in canonical form. A
// parameter the driver sent without a type (pgjdbc does this for
// timestamps and setObject) takes the type the server infers. A value
// that cannot be canonicalised is an error naming its type.
func CanonicalParams(st *Statement, describe Describer, cat pgval.Catalog) ([]string, error) {
	if len(st.Params) == 0 {
		return nil, nil
	}
	oids := st.ParamOIDs
	for _, o := range oids {
		if o == 0 && describe != nil && st.SQL != "" {
			if d := describe(st.SQL, oids); len(d) == len(oids) {
				oids = d
			}
			break
		}
	}
	out := make([]string, len(st.Params))
	for i, p := range st.Params {
		var oid uint32
		if i < len(oids) {
			oid = oids[i]
		}
		v, err := pgval.Decode(cat, oid, p.Format, p.Data, p.Null)
		if err != nil {
			return nil, fmt.Errorf("parameter $%d of %q: %w", i+1, Normalize(st.SQL), err)
		}
		out[i] = v
	}
	return out, nil
}

// SplitStatements splits a simple-query string into its statements, the
// way the server does: on semicolons outside quotes ('…' with ”
// escapes, E'…' with backslash escapes, "…" identifiers, $tag$…$tag$
// bodies) and comments (-- and nested /* */). Parts that hold only white
// space or comments are dropped; the server answers nothing for them.
func SplitStatements(sql string) []string {
	var out []string
	start := 0
	emit := func(end int) {
		part := strings.TrimSpace(sql[start:end])
		if strings.TrimSpace(commentRE.ReplaceAllString(part, " ")) != "" {
			out = append(out, part)
		}
	}
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case c == '\'':
			escapes := i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isIdent(sql[i-2]))
			i++
			for i < len(sql) {
				if escapes && sql[i] == '\\' {
					i += 2
					continue
				}
				if sql[i] == '\'' {
					if i+1 < len(sql) && sql[i+1] == '\'' {
						i += 2
						continue
					}
					break
				}
				i++
			}
		case c == '"':
			i++
			for i < len(sql) && sql[i] != '"' {
				i++
			}
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			depth := 0
			for i < len(sql) {
				if i+1 < len(sql) && sql[i] == '/' && sql[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if i+1 < len(sql) && sql[i] == '*' && sql[i+1] == '/' {
					depth--
					i += 2
					if depth == 0 {
						i--
						break
					}
					continue
				}
				i++
			}
		case c == '$' && (i == 0 || !isIdent(sql[i-1])):
			j := i + 1
			for j < len(sql) && isIdent(sql[j]) && !(sql[j] >= '0' && sql[j] <= '9' && j == i+1) {
				j++
			}
			if j < len(sql) && sql[j] == '$' {
				tag := sql[i : j+1]
				if k := strings.Index(sql[j+1:], tag); k >= 0 {
					i = j + 1 + k + len(tag) - 1
				} else {
					i = len(sql)
				}
			}
		case c == ';':
			emit(i)
			start = i + 1
		}
	}
	if start < len(sql) {
		emit(len(sql))
	}
	return out
}

func isIdent(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
