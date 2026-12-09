// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"regexp"
	"strings"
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
	// KindHousekeeping is driver or pool chatter: session SET/SHOW/RESET,
	// empty validation queries, catalogue lookups. Recorded, not compared.
	KindHousekeeping Kind = "housekeeping"
)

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
	text := strings.TrimSpace(commentRE.ReplaceAllString(sql, " "))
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
	case "SET", "RESET", "SHOW", "DISCARD", "DEALLOCATE", "LISTEN", "UNLISTEN":
		return KindHousekeeping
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
