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
	// KindHousekeeping is driver or pool chatter: the settings drivers set
	// for themselves, SHOW, empty validation queries, catalogue lookups.
	// Recorded, not compared.
	KindHousekeeping Kind = "housekeeping"
)

// driverSettingRE matches SET statements drivers and pools issue for
// their own purposes, and transaction characteristics (recorded on the
// transaction instead).
var driverSettingRE = regexp.MustCompile(`(?i)^(set|reset)\s+(session\s+|local\s+)?(extra_float_digits|application_name|client_encoding|datestyle|intervalstyle|bytea_output|client_min_messages|session\s+characteristics|transaction)\b`)

var (
	lockRE      = regexp.MustCompile(`(?i)\bfor\s+(no\s+key\s+update|update|key\s+share|share)\b`)
	withWriteRE = regexp.MustCompile(`(?i)\b(insert|update|delete|merge)\b`)
	catalogueRE = regexp.MustCompile(`(?i)\b(pg_catalog|information_schema|pg_type|pg_namespace|pg_class|pg_attribute|pg_settings|pg_proc|pg_database|pg_roles|pg_index)\b|\b(version|current_schema|current_schemas|current_setting|current_database|txid_current|pg_backend_pid)\s*\(`)
	selectOneRE = regexp.MustCompile(`(?i)^select\s+1$`)
	commentRE   = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)
)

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
	if catalogueRE.MatchString(text) || selectOneRE.MatchString(Normalize(text)) {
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
