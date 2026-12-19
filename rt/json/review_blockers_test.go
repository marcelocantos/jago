// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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
				panic(&json.DateTimeError{Message: fmt.Sprintf("Invalid value for Year (valid values -999999999 - 999999999): %d", p.Year)})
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
	return parseInstantZone(t, pattern, "", text)
}

func parseInstantZone(t *testing.T, pattern, zone, text string) (sec int64, err error) {
	t.Helper()
	f, cerr := json.CompilePattern(pattern)
	if cerr != nil {
		t.Fatal(cerr)
	}
	if zone != "" {
		loc, lerr := time.LoadLocation(zone)
		if lerr != nil {
			t.Fatal(lerr)
		}
		f = f.WithZone(loc)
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

// A region zone with a repeated year, or a year outside 1–9999, is
// refused: Go's zone rules are not shown to match the JDK at those
// points.
func TestRegionZoneUnresolvedRefused(t *testing.T) {
	for _, c := range []struct{ pattern, text string }{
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

// A region zone's gap and overlap take the offset before the
// transition, as JDK 21's ZoneRules.getOffset(LocalDateTime) does.
func TestRegionZoneGapOverlapMatchesJDK(t *testing.T) {
	for _, c := range []struct {
		pattern, zone, text string
		want                int64
	}{
		{"yyyy-MM-dd HH:mm VV", "", "2025-03-30 02:30 Europe/Paris", 1743298200},
		{"yyyy-MM-dd HH:mm VV", "", "2025-10-26 02:30 Europe/Paris", 1761438600},
		{"yyyy-MM-dd HH:mm VV", "", "2025-10-05 02:30 Australia/Sydney", 1759595400},
		{"yyyy-MM-dd HH:mm VV", "", "2025-04-06 02:30 Australia/Sydney", 1743867000},
		{"yyyy-MM-dd HH:mm VV", "", "2025-03-30 02:30 Antarctica/Troll", 1743301800},
		{"yyyy-MM-dd HH:mm", "Europe/Paris", "2025-03-30 02:30", 1743298200},
		{"yyyy-MM-dd HH:mm", "Europe/Paris", "2025-10-26 02:30", 1761438600},
	} {
		sec, err := parseInstantZone(t, c.pattern, c.zone, c.text)
		if err != nil {
			t.Errorf("%s zone=%s %q: %v, JDK %d", c.pattern, c.zone, c.text, err, c.want)
			continue
		}
		if sec != c.want {
			t.Errorf("%s zone=%s %q: %d, JDK %d", c.pattern, c.zone, c.text, sec, c.want)
		}
	}
}

// A clock hour with AM/PM in a region zone resolves, including in a
// gap and an overlap, as JDK 21 does.
func TestRegionZoneAmPmMatchesJDK(t *testing.T) {
	for _, c := range []struct {
		pattern, zone, text string
		want                int64
	}{
		{"MM/dd/yyyy hh:mm a", "America/New_York", "06/15/2025 02:30 PM", 1750012200},
		{"uuuu-MM-dd h:mm a VV", "", "2024-04-26 0:30 AM Africa/Cairo", 1714084200},
		{"yyyy-MM-dd h:mm a VV", "", "2025-03-30 2:30 AM Europe/Paris", 1743298200},
		{"yyyy-MM-dd h:mm a VV", "", "2025-10-26 2:30 AM Europe/Paris", 1761438600},
		{"yyyy-MM-dd h:mm a", "Europe/Paris", "2025-03-30 2:30 AM", 1743298200},
		{"yyyy-MM-dd h:mm a", "Europe/Paris", "2025-10-26 2:30 AM", 1761438600},
	} {
		sec, err := parseInstantZone(t, c.pattern, c.zone, c.text)
		if err != nil {
			t.Errorf("%s zone=%s %q: %v, JDK %d", c.pattern, c.zone, c.text, err, c.want)
			continue
		}
		if sec != c.want {
			t.Errorf("%s zone=%s %q: %d, JDK %d", c.pattern, c.zone, c.text, sec, c.want)
		}
		v, rerr := readJSONZone(t, json.KindInstant, "java.time.Instant", c.pattern, c.zone, c.text)
		if rerr != nil {
			t.Errorf("Instant %s zone=%s %q: %v, JDK %d", c.pattern, c.zone, c.text, rerr, c.want)
			continue
		}
		in, ok := v.(*jsontest.Instant)
		if !ok || in.Seconds != c.want {
			t.Errorf("Instant %s zone=%s %q: %#v, JDK %d", c.pattern, c.zone, c.text, v, c.want)
		}
	}
}

func readJSONZone(t *testing.T, kind json.Kind, class, pattern, zone, text string) (any, error) {
	t.Helper()
	m, nerr := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if nerr != nil {
		t.Fatal(nerr)
	}
	fmtz := &json.Format{Pattern: pattern, TimeZone: zone}
	typ := &json.Type{Kind: kind, Boxed: true, Java: class, Class: class, Format: fmtz}
	return m.Read(typ, []byte(`"`+text+`"`))
}

// A panic that is not one of Read's own refusals is a bug and must
// leave Read, not become a conversion error naming DateTimeException.
func TestReadBugPanicEscapes(t *testing.T) {
	jdk := jsontest.JDK()
	jdk.OffsetDateTime.Make = func(p json.OffsetParts) any {
		panic(errors.New("runtime bug: nil deref stand-in"))
	}
	m, nerr := json.NewMapper(json.BootDefaults(jdk))
	if nerr != nil {
		t.Fatal(nerr)
	}
	defer func() {
		p := recover()
		if p == nil {
			t.Fatal("Read swallowed a runtime panic")
		}
		err, ok := p.(error)
		if !ok || err.Error() != "runtime bug: nil deref stand-in" {
			t.Fatalf("panic %v, want the original runtime bug", p)
		}
	}()
	v, err := m.Read(&json.Type{Kind: json.KindOffsetDateTime, Boxed: true, Java: "java.time.OffsetDateTime", Class: "java.time.OffsetDateTime"}, []byte(`"2025-03-30T02:30:00Z"`))
	t.Errorf("Read returned %#v %v, want the panic", v, err)
}
