// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package pgwire reproduces, on PostgreSQL's wire protocol, what a
// Spring service's JDBC stack sends and expects: pgjdbc's statement
// text and transaction commands, and HikariCP's connection pool. It
// knows nothing of Java values or Spring; rt/jdbc builds those on top.
package pgwire

import (
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

// Java class names of the exceptions the driver and the pool raise.
const (
	ClassPSQLException          = "org.postgresql.util.PSQLException"
	ClassSQLException           = "java.sql.SQLException"
	ClassBatchUpdateException   = "java.sql.BatchUpdateException"
	ClassTransientConnection    = "java.sql.SQLTransientConnectionException"
	ClassPoolInitialization     = "com.zaxxer.hikari.pool.HikariPool$PoolInitializationException"
	ClassNumberFormatException  = "java.lang.NumberFormatException"
	ClassSQLFeatureNotSupported = "java.sql.SQLFeatureNotSupportedException"
)

// SQLError is a java.sql.SQLException as pgjdbc or HikariCP would raise
// it: its class, message and SQL state, and its cause. rt/jdbc turns it
// into the Java throwable.
type SQLError struct {
	Class   string
	Message string
	// SQLState is "" when Java's getSQLState() is null.
	SQLState string
	Cause    *SQLError
	// UpdateCounts is set on a BatchUpdateException.
	UpdateCounts []int32
	// Next is getNextException().
	Next *SQLError
	// Runtime marks an exception that is not an SQLException (the
	// pool's initialisation failure, a NumberFormatException cause).
	Runtime bool
}

func (e *SQLError) Error() string { return e.Class + ": " + e.Message }

// PSQL makes a driver-raised PSQLException.
func PSQL(message, state string) *SQLError {
	return &SQLError{Class: ClassPSQLException, Message: message, SQLState: state}
}

// serverError turns an ErrorResponse into the PSQLException pgjdbc
// builds from it (ServerErrorMessage.toString at the default log
// level).
func serverError(m *pgproto3.ErrorResponse) *SQLError {
	var b strings.Builder
	if m.Severity != "" {
		b.WriteString(m.Severity)
		b.WriteString(": ")
	}
	b.WriteString(m.Message)
	if m.Detail != "" {
		b.WriteString("\n  Detail: " + m.Detail)
	}
	if m.Hint != "" {
		b.WriteString("\n  Hint: " + m.Hint)
	}
	if m.Position != 0 {
		b.WriteString("\n  Position: " + itoa(int(m.Position)))
	}
	if m.Where != "" {
		b.WriteString("\n  Where: " + m.Where)
	}
	return PSQL(b.String(), m.Code)
}

func pgError(e *pgconn.PgError) *SQLError {
	return serverError(&pgproto3.ErrorResponse{Severity: e.Severity, Code: e.Code, Message: e.Message, Detail: e.Detail,
		Hint: e.Hint, Position: e.Position, Where: e.Where})
}

// FormatInt prints an integer as pgjdbc's messages do. They are
// java.text.MessageFormat patterns, which group the digits of a number
// in threes ("Unsupported Types value: 2,013").
func FormatInt(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}
