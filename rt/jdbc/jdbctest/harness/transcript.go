// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package harness

import (
	"regexp"
	"strings"
)

// logLine is one line of PostgreSQL's jsonlog.
type logLine struct {
	PID         int    `json:"pid"`
	Severity    string `json:"error_severity"`
	StateCode   string `json:"state_code"`
	Message     string `json:"message"`
	Detail      string `json:"detail"`
	Application string `json:"application_name"`
	Backend     string `json:"backend_type"`
}

// Entry is one thing the server logged for a connection: a statement
// it executed, with its parameters as the server renders them, or an
// error it raised.
type Entry struct {
	// Conn numbers connections in order of first appearance in the
	// scenario, from 1.
	Conn int `json:"conn"`
	// SQL is the statement text as the server received it.
	SQL string `json:"sql,omitempty"`
	// Parameters is the server's rendering of the bind values
	// ("$1 = '10', $2 = NULL"), empty when there are none.
	Parameters string `json:"parameters,omitempty"`
	// Simple marks a statement sent with the simple query protocol
	// (pgjdbc sends BEGIN that way); the rest use the extended one.
	Simple bool `json:"simple,omitempty"`
	// Error and SQLState are set for an error the server raised.
	Error    string `json:"error,omitempty"`
	SQLState string `json:"sql_state,omitempty"`
	// Raw is the log message as written, with the protocol and the
	// prepared-statement name. Not compared.
	Raw string `json:"raw,omitempty"`
}

// Transcript is what the server saw during one scenario.
type Transcript struct {
	// Entries are compared between Spring and the packs.
	Entries []Entry `json:"entries"`
	// Housekeeping is driver traffic that is not the application's:
	// session setup, connection validation and catalogue lookups (type
	// names, column metadata), whose text carries object ids that
	// differ between databases. Recorded, not compared.
	Housekeeping []Entry `json:"housekeeping,omitempty"`
}

var (
	executePrefix = regexp.MustCompile(`^execute [^:]*: `)
	// Statements a driver issues for itself: session setup when it
	// opens a connection, the empty validation query, and pgjdbc's
	// type-name and result-column catalogue lookups (cached per
	// connection, so whether one is sent depends on the connection's
	// history). Each is matched by its fixed beginning, so that the
	// metadata queries an application asks for (DatabaseMetaData
	// getTables and getColumns, which SimpleJdbcInsert uses) stay in
	// the compared transcript.
	housekeeping = regexp.MustCompile(`(?s)^(` + strings.Join([]string{
		``,
		`SET extra_float_digits = 3`,
		`SET application_name = '[^']*'`,
		// PgConnection.getCatalog, asked once per connection.
		`select current_catalog`,
		`SELECT c\.oid, a\.attnum, a\.attname, c\.relname, n\.nspname, a\.attnotnull OR .*`,
		`SELECT n\.nspname = ANY\(current_schemas\(true\)\), n\.nspname, t\.typname\b.*`,
		`SELECT typinput='pg_catalog\.array_in'::regproc as is_array, typtype, typname, pg_type\.oid .*`,
		`SELECT pg_type\.oid, typname .*FROM pg_catalog\.pg_type .*`,
		`SELECT e\.typdelim FROM pg_catalog\.pg_type t, pg_catalog\.pg_type e .*`,
		`SELECT e\.oid, n\.nspname = ANY\(current_schemas\(true\)\), n\.nspname, e\.typname FROM pg_catalog\.pg_type t .*`,
		`SELECT t\.typarray, arr\.typname .*`,
	}, "|") + `)$`)
)

func buildTranscript(lines []logLine) *Transcript {
	t := &Transcript{Entries: []Entry{}}
	conns := map[int]int{}
	for _, l := range lines {
		if l.Application == AdminApp || l.Application == PeerApp || l.Backend != "client backend" {
			continue
		}
		e := Entry{Raw: l.Message}
		switch {
		case l.Severity == "LOG" && strings.HasPrefix(l.Message, "statement: "):
			e.SQL = strings.TrimPrefix(l.Message, "statement: ")
			e.Simple = true
		case l.Severity == "LOG" && executePrefix.MatchString(l.Message):
			e.SQL = executePrefix.ReplaceAllString(l.Message, "")
			e.Parameters = strings.TrimPrefix(l.Detail, "parameters: ")
		case l.Severity == "ERROR" || l.Severity == "FATAL":
			e.Error = l.Message
			e.SQLState = l.StateCode
		default:
			continue
		}
		if e.Error == "" && housekeeping.MatchString(e.SQL) {
			e.Conn = -l.PID
			t.Housekeeping = append(t.Housekeeping, e)
			continue
		}
		if _, ok := conns[l.PID]; !ok {
			conns[l.PID] = len(conns) + 1
		}
		e.Conn = conns[l.PID]
		t.Entries = append(t.Entries, e)
	}
	for i := range t.Housekeeping {
		// A housekeeping entry names its connection only if the
		// scenario also used it.
		t.Housekeeping[i].Conn = conns[-t.Housekeeping[i].Conn]
	}
	return t
}
