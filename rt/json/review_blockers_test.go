// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
)

func readJSON(t *testing.T, kind json.Kind, class, pattern, text string) (v any, err error) {
	t.Helper()
	jdk := jsontest.JDK()
	// rt/java's LocalDateOf panics on a year outside LocalDate's range;
	// the stand-in stores the parts, so the same check is applied here.
	if kind == json.KindOffsetDateTime {
		inner := jdk.OffsetDateTime.Make
		jdk.OffsetDateTime.Make = func(p json.OffsetParts) any {
			if p.Year < -999999999 || p.Year > 999999999 {
				panic(fmt.Sprintf("Invalid value for Year (valid values -999999999 - 999999999): %d", p.Year))
			}
			return inner(p)
		}
	}
	m, nerr := json.NewMapper(json.BootDefaults(jdk))
	if nerr != nil {
		t.Fatal(nerr)
	}
	typ := &json.Type{Kind: kind, Boxed: true, Java: class, Class: class, Format: &json.Format{Pattern: pattern}}
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("%s %q: panic %v", class, text, p)
		}
	}()
	return m.Read(typ, []byte(`"`+text+`"`))
}

func parseInstant(t *testing.T, pattern, text string) (sec int64, err error) {
	t.Helper()
	f, cerr := json.CompilePattern(pattern)
	if cerr != nil {
		t.Fatal(cerr)
	}
	res, derr := f.Parse(text)
	if derr != nil {
		return 0, derr
	}
	if !res.HasInst {
		return 0, fmt.Errorf("no instant")
	}
	return res.Instant.Seconds, nil
}

// OffsetDateTime with a context-zone adjustment that lands outside
// LocalDate's year range is a conversion error, as Jackson reports it,
// not a panic in LocalDateOf.
func TestOffsetDateTimeAdjustOutOfRange(t *testing.T) {
	for _, c := range []struct{ pattern, text string }{
		{"uuuu-MM-dd h:mm a XXX", "+999999999-12-31 0:00 PM -18:00"},
		{"uuuu-MM-dd h:mm a XXX", "-999999999-01-01 0:00 AM +18:00"},
		{"uuuu-MM-dd HH:mm XXX", "+999999999-12-31 12:00 -18:00"},
		{"uuuu-MM-dd HH:mm XXX", "-999999999-01-01 00:00 +18:00"},
	} {
		v, err := readJSON(t, json.KindOffsetDateTime, "java.time.OffsetDateTime", c.pattern, c.text)
		if err == nil {
			t.Errorf("%s %q: got %#v, Jackson InvalidFormatException", c.pattern, c.text, v)
			continue
		}
		if !strings.Contains(err.Error(), "OffsetDateTime") && !strings.Contains(err.Error(), "Year") && !strings.Contains(err.Error(), "EpochDay") {
			t.Errorf("%s %q: %v", c.pattern, c.text, err)
		}
	}
}

// A region zone with a clock hour or AM/PM, a repeated year, or a year
// before 1 is refused: Go's zone rules are not shown to match the JDK
// at those points.
func TestRegionZoneUnresolvedRefused(t *testing.T) {
	for _, c := range []struct{ pattern, text string }{
		{"uuuu-MM-dd h:mm a VV", "2024-04-26 0:30 AM Africa/Cairo"},
		{"yyyy yy-MM-dd HH:mm VV", "2024 24-01-01 00:00 Europe/Paris"},
		{"uuuu-MM-dd a VV", "0000-01-01 AM Europe/Paris"},
		{"uuuu-MM-dd HH:mm VV", "0000-01-01 00:00 Europe/Paris"},
	} {
		if _, err := parseInstant(t, c.pattern, c.text); err == nil {
			t.Errorf("%s %q: parsed, want a conversion error", c.pattern, c.text)
		}
		v, err := readJSON(t, json.KindInstant, "java.time.Instant", c.pattern, c.text)
		if err == nil {
			t.Errorf("Instant %s %q: got %#v, want a conversion error", c.pattern, c.text, v)
		}
	}
}

// java.util.Date refuses a numeric field wider than this pack reads,
// rather than truncating it to a wrong millisecond value.
func TestDateWideNumericFieldRefused(t *testing.T) {
	v, err := readJSON(t, json.KindDate, "java.util.Date", "yyyy yy-MM-dd HH:mm:ss.SSS", "2024 24-01-01 00:00:00.4294967297")
	if err == nil {
		t.Errorf("wide millis: got %#v, the base refused this text", v)
	}
	ok, err := readJSON(t, json.KindDate, "java.util.Date", "yyyy yy-MM-dd HH:mm:ss.SSS", "2024 24-01-01 00:00:00.429")
	if err != nil {
		t.Errorf("yyyy yy with three-digit millis: %v", err)
	} else if d, is := ok.(*jsontest.Date); !is || d.Millis != 1704067200429 {
		t.Errorf("yyyy yy with three-digit millis: %#v, Java 1704067200429", ok)
	}
}
