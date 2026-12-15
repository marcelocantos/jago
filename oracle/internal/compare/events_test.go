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
