// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"strconv"
)

// Duration.parse and Period.parse, as the JDK's: a match of the class's
// PATTERN (case-insensitive, matched whole) and its number parsing.
// The expressions can match only one way, so each optional group is
// matched greedily without backtracking.

// isoGroup is one matched group: the text from start to end, or absent.
type isoGroup struct{ start, end int }

var absent = isoGroup{-1, -1}

func (g isoGroup) ok() bool { return g.start >= 0 }

func upperASCII(c uint16) uint16 {
	if c >= 'a' && c <= 'z' {
		return c - 32
	}
	return c
}

// numberThen matches [-+]?[0-9]+ followed by the letter at u[p:].
func numberThen(u []uint16, p int, letter uint16) (isoGroup, int, bool) {
	q := p
	if q < len(u) && (u[q] == '+' || u[q] == '-') {
		q++
	}
	d := q
	for q < len(u) && u[q] >= '0' && u[q] <= '9' {
		q++
	}
	if q == d || q >= len(u) || upperASCII(u[q]) != letter {
		return absent, p, false
	}
	return isoGroup{p, q}, q + 1, true
}

// parseLongUnits is Long.parseLong over a group: false on
// NumberFormatException.
func parseLongUnits(u []uint16, g isoGroup) (int64, bool) {
	v, err := strconv.ParseInt(fromUnits(u[g.start:g.end]), 10, 64)
	return v, err == nil
}

func newDateTimeParseException(msg string, cause Throwable) Throwable {
	if cause == nil {
		return New1((*DateTimeParseException).InitM, msg)
	}
	return New2((*DateTimeParseException).InitMC, msg, cause)
}

// tryArithmetic runs f and returns the ArithmeticException it throws,
// or nil.
func tryArithmetic(f func()) (caught Throwable) {
	defer func() {
		if r := recover(); r != nil {
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			if _, ok := t.Self().(interface{ As_ArithmeticException() *ArithmeticException }); !ok {
				panic(r)
			}
			caught = t
		}
	}()
	f()
	return nil
}

// DurationParse is Duration.parse.
func DurationParse(cs any) *Duration {
	if cs == nil {
		panic(NewNullPointerException("text"))
	}
	u := units(CharSequenceToString(cs))
	fail := func() { panic(newDateTimeParseException("Text cannot be parsed to a Duration", nil)) }
	p := 0
	neg := absent
	if p < len(u) && (u[p] == '+' || u[p] == '-') {
		neg = isoGroup{p, p + 1}
		p++
	}
	if p >= len(u) || upperASCII(u[p]) != 'P' {
		fail()
	}
	p++
	day, p2, _ := numberThen(u, p, 'D')
	p = p2
	tGroup, hour, minute, second, frac := absent, absent, absent, absent, absent
	if p < len(u) && upperASCII(u[p]) == 'T' {
		tStart := p
		p++
		var ok bool
		if hour, p2, ok = numberThen(u, p, 'H'); ok {
			p = p2
		}
		if minute, p2, ok = numberThen(u, p, 'M'); ok {
			p = p2
		}
		// ([-+]?[0-9]+)(?:[.,]([0-9]{0,9}))?S
		q := p
		if q < len(u) && (u[q] == '+' || u[q] == '-') {
			q++
		}
		d := q
		for q < len(u) && u[q] >= '0' && u[q] <= '9' {
			q++
		}
		if q > d {
			sg := isoGroup{p, q}
			fg := absent
			r := q
			if r < len(u) && (u[r] == '.' || u[r] == ',') {
				f0 := r + 1
				f1 := f0
				for f1 < len(u) && f1-f0 < 9 && u[f1] >= '0' && u[f1] <= '9' {
					f1++
				}
				if f1 < len(u) && upperASCII(u[f1]) == 'S' {
					fg = isoGroup{f0, f1}
					r = f1
				}
			}
			if r < len(u) && upperASCII(u[r]) == 'S' {
				second, frac = sg, fg
				p = r + 1
			}
		}
		tGroup = isoGroup{tStart, p}
	}
	if p != len(u) {
		fail()
	}
	if tGroup.ok() && tGroup.end == tGroup.start+1 {
		fail()
	}
	if !day.ok() && !hour.ok() && !minute.ok() && !second.ok() {
		fail()
	}
	number := func(g isoGroup, mult int64, what string) int64 {
		if !g.ok() {
			return 0
		}
		v, ok := parseLongUnits(u, g)
		if !ok {
			panic(newDateTimeParseException("Text cannot be parsed to a Duration: "+what, NewNumberFormatException("For input string: \""+fromUnits(u[g.start:g.end])+"\"")))
		}
		var out int64
		if c := tryArithmetic(func() { out = MathMultiplyExactLong(v, mult) }); c != nil {
			panic(newDateTimeParseException("Text cannot be parsed to a Duration: "+what, c))
		}
		return out
	}
	days := number(day, secondsPerDay, "days")
	hours := number(hour, 3600, "hours")
	mins := number(minute, 60, "minutes")
	secs := number(second, 1, "seconds")
	negSecs := second.ok() && u[second.start] == '-'
	nanos := int64(0)
	if frac.ok() && frac.end > frac.start {
		f, _ := strconv.ParseInt(fromUnits(u[frac.start:frac.end]), 10, 32)
		for i := frac.end - frac.start; i < 9; i++ {
			f *= 10
		}
		if negSecs {
			f = -f
		}
		nanos = f
	}
	var out *Duration
	if c := tryArithmetic(func() {
		seconds := MathAddExactLong(days, MathAddExactLong(hours, MathAddExactLong(mins, secs)))
		out = DurationOfSecondsNanos(seconds, nanos)
		if neg.ok() && u[neg.start] == '-' {
			out = out.Negated()
		}
	}); c != nil {
		panic(newDateTimeParseException("Text cannot be parsed to a Duration: overflow", c))
	}
	return out
}

// PeriodParse is Period.parse.
func PeriodParse(cs any) *Period {
	if cs == nil {
		panic(NewNullPointerException("text"))
	}
	u := units(CharSequenceToString(cs))
	fail := func(cause Throwable) { panic(newDateTimeParseException("Text cannot be parsed to a Period", cause)) }
	p := 0
	negate := int32(1)
	if p < len(u) && (u[p] == '+' || u[p] == '-') {
		if u[p] == '-' {
			negate = -1
		}
		p++
	}
	if p >= len(u) || upperASCII(u[p]) != 'P' {
		fail(nil)
	}
	p++
	var groups [4]isoGroup
	for i, letter := range []uint16{'Y', 'M', 'W', 'D'} {
		g, p2, ok := numberThen(u, p, letter)
		groups[i] = g
		if ok {
			p = p2
		}
	}
	if p != len(u) || !groups[0].ok() && !groups[1].ok() && !groups[2].ok() && !groups[3].ok() {
		fail(nil)
	}
	var vals [4]int32
	for i, g := range groups {
		if !g.ok() {
			continue
		}
		v, err := strconv.ParseInt(fromUnits(u[g.start:g.end]), 10, 32)
		if err != nil || v < math.MinInt32 || v > math.MaxInt32 {
			fail(NewNumberFormatException("For input string: \"" + fromUnits(u[g.start:g.end]) + "\""))
		}
		if c := tryArithmetic(func() { vals[i] = MathMultiplyExact(int32(v), negate) }); c != nil {
			fail(c)
		}
	}
	days := MathAddExact(vals[3], MathMultiplyExact(vals[2], 7))
	return createPeriod(vals[0], vals[1], days)
}
