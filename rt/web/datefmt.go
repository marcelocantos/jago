// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
	"time"
)

// A request's date header (If-Modified-Since, If-Unmodified-Since) is
// parsed by Tomcat's FastHttpDateFormat with lenient
// java.text.SimpleDateFormat patterns, and, for what that cannot parse,
// by Spring's own SimpleDateFormat patterns after a semicolon. The
// subset of SimpleDateFormat these patterns need is here: text fields
// matched by prefix and ignoring case (the longest name wins), numbers
// of any length in any script's digits, spaces and tabs skipped before a
// field, leniency (a day of 40 rolls into the next month), trailing text
// ignored, and the time zone forms of "z".

type dateField int

const (
	fWeekday   dateField = iota // E: a day name, full or abbreviated
	fDay                        // d, dd
	fMonthName                  // MMM, MMMM: a month name, full or abbreviated
	fYear                       // yy, yyyy
	fHour                       // HH
	fMinute                     // mm
	fSecond                     // ss
	fZone                       // z, zzz
	fLiteral
)

type datePart struct {
	field dateField
	lit   byte
	count int // pattern letters of a year (2 or 4)
}

func parts(p ...datePart) []datePart { return p }

func lit(c byte) datePart { return datePart{field: fLiteral, lit: c} }

var (
	dayNames   = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

	// Tomcat's FastHttpDateFormat.
	tomcatDateFormats = [][]datePart{
		// EEE, dd MMM yyyy HH:mm:ss z
		parts(datePart{field: fWeekday}, lit(','), lit(' '), datePart{field: fDay}, lit(' '), datePart{field: fMonthName}, lit(' '), datePart{field: fYear, count: 4}, lit(' '),
			datePart{field: fHour}, lit(':'), datePart{field: fMinute}, lit(':'), datePart{field: fSecond}, lit(' '), datePart{field: fZone}),
		// EEEEEE, dd-MMM-yy HH:mm:ss zzz
		parts(datePart{field: fWeekday}, lit(','), lit(' '), datePart{field: fDay}, lit('-'), datePart{field: fMonthName}, lit('-'), datePart{field: fYear, count: 2}, lit(' '),
			datePart{field: fHour}, lit(':'), datePart{field: fMinute}, lit(':'), datePart{field: fSecond}, lit(' '), datePart{field: fZone}),
		// EEE MMMM d HH:mm:ss yyyy, in GMT
		parts(datePart{field: fWeekday}, lit(' '), datePart{field: fMonthName}, lit(' '), datePart{field: fDay}, lit(' '),
			datePart{field: fHour}, lit(':'), datePart{field: fMinute}, lit(':'), datePart{field: fSecond}, lit(' '), datePart{field: fYear, count: 4}),
	}
	// Spring's ServletWebRequest.DATE_FORMATS.
	springDateFormats = [][]datePart{
		// EEE, dd MMM yyyy HH:mm:ss zzz
		tomcatDateFormats[0],
		// EEE, dd-MMM-yy HH:mm:ss zzz
		tomcatDateFormats[1],
		// EEE MMM dd HH:mm:ss yyyy
		tomcatDateFormats[2],
	}
)

// parseTomcatDate is FastHttpDateFormat.parseDate: the first of three
// formats that parses, in milliseconds, or -1.
func parseTomcatDate(value string) int64 {
	for _, f := range tomcatDateFormats {
		if ms, ok := parseSimpleDate(f, value); ok {
			return ms
		}
	}
	return -1
}

// parseSpringDateValue is ServletWebRequest.parseDateValue: values
// shorter than three characters are never dates.
func parseSpringDateValue(value string) int64 {
	if value == "" || len([]rune(value)) < 3 {
		return -1
	}
	for _, f := range springDateFormats {
		if ms, ok := parseSimpleDate(f, value); ok {
			return ms
		}
	}
	return -1
}

// parseSimpleDate is SimpleDateFormat.parse(String) of the pattern, in
// GMT with the Gregorian calendar, lenient.
func parseSimpleDate(pattern []datePart, text string) (int64, bool) {
	// Java indexes UTF-16 units; the text of a header is mostly ASCII, and
	// the fields below only look at ASCII letters, spaces and digits of
	// any script, so runes serve.
	in := []rune(text)
	i := 0
	var year, day, hour, minute, second int64
	month := int64(0)
	haveYear, haveDay, haveMonth := false, false, false
	zoneOffset := int64(0)
	for _, p := range pattern {
		if p.field == fLiteral {
			if i >= len(in) || in[i] != rune(p.lit) {
				return 0, false
			}
			i++
			continue
		}
		// subParse skips spaces and tabs before a field.
		for i < len(in) && (in[i] == ' ' || in[i] == '\t') {
			i++
		}
		if i >= len(in) {
			return 0, false
		}
		switch p.field {
		case fWeekday:
			n := matchName(in, i, dayNames)
			if n < 0 {
				return 0, false
			}
			i = n
		case fMonthName:
			n, idx := matchNameIndex(in, i, monthNames)
			if n < 0 {
				return 0, false
			}
			i, month, haveMonth = n, int64(idx), true
		case fZone:
			off, n, ok := parseZone(in, i)
			if !ok {
				return 0, false
			}
			i, zoneOffset = n, off
		default:
			v, n, digits, ok := parseNumber(in, i)
			if !ok {
				return 0, false
			}
			start := i
			i = n
			switch p.field {
			case fDay:
				day, haveDay = v, true
			case fYear:
				if p.count <= 2 && digits == 2 && isDigitRune(in[start]) && isDigitRune(in[start+1]) {
					// A two-digit year is the one within 80 years before and
					// 20 after the formatter's creation (its default century).
					v = twoDigitYear(v)
				}
				year, haveYear = v, true
			case fHour:
				hour = v
			case fMinute:
				minute = v
			case fSecond:
				second = v
			}
		}
	}
	if !haveYear || !haveDay || !haveMonth {
		return 0, false
	}
	// Lenient: an out-of-range field rolls into the next.
	t := time.Date(int(year), time.Month(month+1), int(day), int(hour), int(minute), int(second), 0, time.UTC)
	return t.UnixMilli() - zoneOffset*1000, true
}

func isDigitRune(r rune) bool { _, ok := javaDigit(r); return ok }

// parseNumber is DecimalFormat.parse of an integer: an optional minus
// sign, then digits of any script. Not grouped, not fractional.
func parseNumber(in []rune, i int) (v int64, next, digits int, ok bool) {
	neg := false
	j := i
	if j < len(in) && in[j] == '-' {
		neg = true
		j++
	}
	n := 0
	for j < len(in) {
		d, isDigit := javaDigit(in[j])
		if !isDigit {
			break
		}
		if v < 1<<53 {
			v = v*10 + int64(d)
		}
		j++
		n++
	}
	if n == 0 {
		return 0, 0, 0, false
	}
	if neg {
		v = -v
	}
	return v, j, n, true
}

// twoDigitYear is SimpleDateFormat's default century: the date 80 years
// before the formatter was created starts it. The recordings were made in
// 2026, and a header names a date near the present.
func twoDigitYear(v int64) int64 {
	now := time.Now().UTC()
	start := now.Year() - 80
	century := start - start%100
	year := century + int(v)
	if year < start {
		year += 100
	}
	return int64(year)
}

func matchName(in []rune, i int, names []string) int {
	n, _ := matchNameIndex(in, i, names)
	return n
}

// matchNameIndex is SimpleDateFormat.matchString for a text field: the
// longest of the full and the three-letter names that starts the text,
// ignoring case.
func matchNameIndex(in []rune, i int, names []string) (next, index int) {
	best, bestLen := -1, 0
	for idx, full := range names {
		for _, name := range []string{full, full[:3]} {
			if len(name) > bestLen && hasPrefixFold(in, i, name) {
				best, bestLen = idx, len(name)
			}
		}
	}
	if best < 0 {
		return -1, 0
	}
	return i + bestLen, best
}

func hasPrefixFold(in []rune, i int, name string) bool {
	if i+len(name) > len(in) {
		return false
	}
	return strings.EqualFold(string(in[i:i+len(name)]), name)
}

// zoneNames are the zone names the "z" pattern reads in the US locale
// that a header could plausibly carry, with their offsets in seconds.
var zoneNames = map[string]int64{
	"GMT": 0, "UTC": 0, "UT": 0,
	"EST": -5 * 3600, "EDT": -4 * 3600, "CST": -6 * 3600, "CDT": -5 * 3600,
	"MST": -7 * 3600, "MDT": -6 * 3600, "PST": -8 * 3600, "PDT": -7 * 3600,
}

// parseZone is the "z" field of SimpleDateFormat.subParse: GMT with an
// optional offset, a signed offset (+hhmm, +hh:mm, +hh), or a zone
// name. Names beyond zoneNames are not read (they stay unparsed, so the
// whole date is rejected).
func parseZone(in []rune, i int) (offset int64, next int, ok bool) {
	c := in[i]
	sign := int64(0)
	if c == '+' {
		sign = 1
	} else if c == '-' {
		sign = -1
	}
	if sign == 0 {
		if len(in)-i >= 3 && strings.EqualFold(string(in[i:i+3]), "GMT") {
			j := i + 3
			if j < len(in) && (in[j] == '+' || in[j] == '-') {
				s := int64(1)
				if in[j] == '-' {
					s = -1
				}
				if off, n, ok := parseNumericZone(in, j+1, s, true); ok {
					return off, n, true
				}
			}
			return 0, j, true
		}
		for name, off := range zoneNames {
			if len(name) > 0 && hasPrefixFold(in, i, name) {
				// Prefer the longest name (UTC before UT).
				best := name
				for other := range zoneNames {
					if len(other) > len(best) && hasPrefixFold(in, i, other) {
						best = other
					}
				}
				return zoneNames[best], i + len(best), func() bool { _ = off; return true }()
			}
		}
		return 0, 0, false
	}
	if off, n, ok := parseNumericZone(in, i+1, sign, false); ok {
		return off, n, true
	}
	return 0, 0, false
}

// parseNumericZone is SimpleDateFormat.subParseNumericZone: hh, hhmm or
// hh:mm after a sign (with a colon required after GMT).
func parseNumericZone(in []rune, i int, sign int64, colonRequired bool) (int64, int, bool) {
	digit := func(k int) (int64, bool) {
		if k >= len(in) {
			return 0, false
		}
		d, ok := javaDigit(in[k])
		return int64(d), ok
	}
	h1, ok1 := digit(i)
	if !ok1 {
		return 0, 0, false
	}
	hours := h1
	j := i + 1
	if h2, ok := digit(j); ok {
		hours = hours*10 + h2
		j++
	}
	if hours > 23 {
		return 0, 0, false
	}
	minutes := int64(0)
	if j < len(in) && in[j] == ':' {
		m1, ok1 := digit(j + 1)
		m2, ok2 := digit(j + 2)
		if !ok1 || !ok2 {
			return 0, 0, false
		}
		minutes = m1*10 + m2
		j += 3
	} else {
		if colonRequired {
			return sign * hours * 3600, j, true
		}
		m1, ok1 := digit(j)
		m2, ok2 := digit(j + 1)
		if ok1 && ok2 {
			minutes = m1*10 + m2
			j += 2
		}
	}
	if minutes > 59 {
		return 0, 0, false
	}
	return sign * (hours*3600 + minutes*60), j, true
}
