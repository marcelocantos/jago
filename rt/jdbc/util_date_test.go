// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"testing"

	"github.com/marcelocantos/jago/rt/jdbc"
)

// TestUtilDateOfSqlTypes: a java.sql.Date, Time or Timestamp widened to
// java.util.Date keeps its milliseconds, and a null stays null (the
// values the JVM prints for testdata/modelled/sql_date_widening in
// internal/translate).
func TestUtilDateOfSqlTypes(t *testing.T) {
	const ms = 86_400_000*400 + 3_723_000
	if got := jdbc.DateToUtil(jdbc.NewDate(ms)).GetTime(); got != ms {
		t.Errorf("DateToUtil: %d, want %d", got, ms)
	}
	if got := jdbc.TimeToUtil(jdbc.NewTime(ms)).GetTime(); got != ms {
		t.Errorf("TimeToUtil: %d, want %d", got, ms)
	}
	if got := jdbc.TimestampToUtil(jdbc.NewTimestamp(ms)).GetTime(); got != ms {
		t.Errorf("TimestampToUtil: %d, want %d", got, ms)
	}
	if jdbc.DateToUtil(nil) != nil || jdbc.TimeToUtil(nil) != nil || jdbc.TimestampToUtil(nil) != nil {
		t.Error("a null did not stay null")
	}
}
