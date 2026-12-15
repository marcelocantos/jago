// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import "testing"

func TestClockProducesOnlyReturnedValues(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT clock_timestamp()", true},
		{"select now()", true},
		{"SELECT NOW ()", true},
		{"SELECT current_timestamp", true},
		{"SELECT id FROM t WHERE created_at > now()", false},
		{"SELECT 'now()' AS label", false},
		{"SELECT know()", false},
		{"SELECT \"now()\"", false},
		{"UPDATE accounts SET balance = balance - 10, updated_at = now() WHERE id = $1", false},
		{"UPDATE accounts SET updated_at = now() WHERE id = $1 RETURNING updated_at", true},
		{"UPDATE accounts SET a = 1 WHERE ts > now() RETURNING a", false},
		{"UPDATE t SET a = 1 WHERE id = 1 RETURNING now()", true},
		{"INSERT INTO t (ts) VALUES (now())", false},
		{"INSERT INTO t (ts) VALUES (now()) RETURNING ts", true},
		{"VALUES (now())", true},
		{"WITH c AS (SELECT now()) UPDATE t SET a = 1", false},
		{"WITH c AS (SELECT 1) SELECT now()", true},
		{"SELECT clock_timestamp() -- now() is a comment", true},
		{"SELECT $$now()$$", false},
	}
	for _, tc := range cases {
		if got := clockProduces(tc.sql); got != tc.want {
			t.Errorf("clockProduces(%q) = %v, want %v", tc.sql, got, tc.want)
		}
	}
}

// TestReviewR4_MaskSQLAndClockProducesEdges is the confirming review's
// edge list: an E-string's backslash, a clock call after FROM, and
// AS [NOT] MATERIALIZED.
func TestReviewR4_MaskSQLAndClockProducesEdges(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT E'it\\'s', now()", true},
		{"SELECT E'a\\' || now() || \\'b'", false},
		{"SELECT a.id FROM accounts a JOIN holds h ON h.account_id = a.id AND h.expires_at > now()", false},
		{"SELECT id FROM (SELECT id FROM accounts WHERE expires_at > now()) sub", false},
		{"SELECT id FROM t WHERE(created_at > now())", false},
		{"UPDATE t SET a = 1 WHERE(ts > now()) RETURNING a", false},
		{"WITH c AS MATERIALIZED (SELECT 1) SELECT now()", true},
		{"WITH c AS NOT MATERIALIZED (SELECT 1) SELECT now()", true},
		{"SELECT now() FROM t", true},
	}
	for _, tc := range cases {
		if got := clockProduces(tc.sql); got != tc.want {
			t.Errorf("clockProduces(%q) = %v, want %v", tc.sql, got, tc.want)
		}
	}
}
