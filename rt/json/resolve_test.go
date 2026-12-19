// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"fmt"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
)

// Every field a text gives is range-checked and cross-checked as JDK 21's
// Parsed.resolve does it, so that no parsed value is dropped or passed
// on to a constructor that would throw.
func TestResolveAsJDK(t *testing.T) {
	constants := map[string]*json.Formatter{
		"ISO_INSTANT": json.ISOInstant, "ISO_LOCAL_TIME": json.ISOLocalTime, "ISO_LOCAL_DATE_TIME": json.ISOLocalDateTime,
	}
	for _, c := range jdkParses {
		f := constants[c.pattern]
		if f == nil {
			var err error
			if f, err = json.CompilePattern(c.pattern); err != nil {
				t.Fatal(err)
			}
			if c.strict {
				f = f.Strict()
			}
		}
		var date, tm, ins string
		if res, derr := f.Parse(c.text); derr == nil {
			if res.HasDate {
				date = fmt.Sprintf("%d-%d-%d", res.Date.Year, res.Date.Month, res.Date.Day)
			}
			if res.HasTime {
				tm = fmt.Sprintf("%d:%d:%d.%d", res.Time.Hour, res.Time.Minute, res.Time.Second, res.Time.Nano)
			}
			if res.HasInst {
				ins = fmt.Sprintf("%ds%d", res.Instant.Seconds, res.Instant.Nanos)
			}
		}
		if date != c.date || tm != c.time || ins != c.ins {
			t.Errorf("%s (strict %v) %q: date %q time %q instant %q, JDK %q %q %q",
				c.pattern, c.strict, c.text, date, tm, ins, c.date, c.time, c.ins)
		}
	}
}

// The message reaches clients, so it is the JDK 21's.
func TestResolveMessagesAsJDK(t *testing.T) {
	for _, c := range []struct{ pattern, text, want string }{
		{"H-a", "0-PM", "Conflict found: Field AmPmOfDay 0 differs from AmPmOfDay 1 derived from 00:00"},
		{"HH:mm:ss.SSS h", "13:05:09.120 2", "Conflict found: Field HourOfAmPm 1 differs from HourOfAmPm 2 derived from 13:05:09.120"},
		{"ss-h.a-HH", "01-1.AM-00", "Conflict found: HourOfDay 0 differs from HourOfDay 1 while resolving  AmPmOfDay"},
		{"uuuu yyyy", "2024 2023", "Conflict found: Year 2024 differs from Year 2023"},
		{"E uuuu-MM-dd", "Sun 2024-01-01", "Conflict found: Field DayOfWeek 1 differs from DayOfWeek 7 derived from 2024-01-01"},
		{"HH:mm:ss.n", "01:02:03.1000000000", "Invalid value for NanoOfSecond (valid values 0 - 999999999): 1000000000"},
	} {
		f, err := json.CompilePattern(c.pattern)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("Text '%s' could not be parsed: %s", c.text, c.want)
		if _, derr := f.Parse(c.text); derr == nil || derr.Message != want {
			t.Errorf("%s %q: %v, JDK %q", c.pattern, c.text, derr, want)
		}
	}
}

// A pattern JDK 21 refuses with IllegalArgumentException is refused.
func TestPatternWidthsAsJDK(t *testing.T) {
	for _, p := range []string{"SSSSSSSSSS", "nnnnnnnnnnnnnnnnnnnn", "uuuuuuuuuuuuuuuuuuuu"} {
		if _, err := json.CompilePattern(p); err == nil {
			t.Errorf("%q compiled", p)
		}
	}
}

// A zone given as an offset is within the JDK's 18 hours.
func TestZoneOffsetRange(t *testing.T) {
	f, err := json.CompilePattern("uuuu-MM-dd HH:mm VV")
	if err != nil {
		t.Fatal(err)
	}
	for text, ok := range map[string]bool{
		"2024-01-01 00:00 +18:00": true, "2024-01-01 00:00 +18:01": false,
		"2024-01-01 00:00 +19:00": false, "2024-01-01 00:00 UTC-19:00": false,
	} {
		if _, derr := f.Parse(text); (derr == nil) != ok {
			t.Errorf("%q: %v, JDK parses it: %v", text, derr, ok)
		}
	}
}
