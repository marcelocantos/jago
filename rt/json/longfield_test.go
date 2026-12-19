// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"fmt"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
)

// A numeric field of more than 18 digits, as JDK 21 reads it: the value
// counts, and only a digit that would overflow a long is left unread.
func TestLongNumericFields(t *testing.T) {
	const z = "0000000000000000001"
	for _, c := range []struct{ pattern, text, want string }{
		{"uuuu-MM-dd", "+000000000000000001-01-01", "0001-01-01"},
		{"uuuu-MM-dd", "+" + z + "-01-01", "0001-01-01"},
		{"uuuu-MM-dd", "+0000000000000002024-02-29", "2024-02-29"},
		{"uuuu-MM-dd", "+00000000000000000001-01-01", "error"},
		{"uuuu-MM-dd", "-" + z + "-01-01", "-0001-01-01"},
		{"uuuu-MM-dd", "-0000000000000000000-01-01", "error"},
		{"uuuu-MM-dd", "+9223372036854775807-01-01", "error"},
		{"uuuu-MM-dd", "+9223372036854775808-01-01", "error"},
		{"uuuu-MM-dd", "+9999999999999999999-01-01", "error"},
		{"uuuu-MM-dd", "-9999999999999999999-01-01", "error"},
		{"uuuu-MM-dd", z + "-01-01", "error"},
		{"uuuu-MM-dd", "+000000000999999999-12-31", "+999999999-12-31"},
		{"uuuu-MM-dd", "+0000000001000000000-01-01", "error"},
		{"uuuuMMdd", "+" + z + "0101", "0001-01-01"},
		{"uuuuMMdd", "+99999999999999999990101", "error"},
		{"uuuuMMdd", "+000000000000000020240229", "error"},
		{"uuuu-M-d", "2024-" + z + "-1", "2024-01-01"},
		{"uuuu-M-d", "2024-1-" + z, "2024-01-01"},
		{"H:m", z + ":2", "01:02"},
		{"H:m", "0" + z + ":2", "error"},
		{"H:m", "1:0000000000000000059", "01:59"},
	} {
		f, err := json.CompilePattern(c.pattern)
		if err != nil {
			t.Fatal(err)
		}
		got := "error"
		if res, derr := f.Parse(c.text); derr == nil {
			switch {
			case res.HasDate:
				s, derr := json.ISOLocalDate.FormatDate(res.Date)
				if derr != nil {
					t.Fatal(derr)
				}
				got = s
			case res.HasTime:
				got = fmt.Sprintf("%02d:%02d", res.Time.Hour, res.Time.Minute)
			}
		}
		if got != c.want {
			t.Errorf("%s %q: %s, JDK %s", c.pattern, c.text, got, c.want)
		}
	}
}
