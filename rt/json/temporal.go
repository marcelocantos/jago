// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// java.time, java.util.Date and Duration as jackson-datatype-jsr310 and
// jackson-databind write and read them.

// ---- text forms

func formatLocalTime(t TimeParts) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%02d:%02d:%02d", t.Hour, t.Minute, t.Second)
	if t.Nano > 0 {
		b.WriteByte('.')
		b.WriteString(strings.TrimRight(fmt.Sprintf("%09d", t.Nano), "0"))
	}
	return b.String()
}

func formatLocalDateTime(dt DateTimeParts) string {
	return formatLocalDate(dt.DateParts) + "T" + formatLocalTime(dt.TimeParts)
}

func formatOffset(off int) string {
	if off == 0 {
		return "Z"
	}
	var b strings.Builder
	_ = isoOffsetID.print(&b, &temporalValue{offset: off, hasOffset: true})
	return b.String()
}

// formatStdDate is Jackson's StdDateFormat: yyyy-MM-dd'T'HH:mm:ss.SSSXXX
// in the given zone, with the offset written as +00:00 even for UTC.
func formatStdDate(millis int64, loc *time.Location, zeroAsZ bool) string {
	sec := floorDiv(millis, 1000)
	ms := int(floorMod(millis, 1000))
	off := legacyOffsetAt(loc, sec)
	dt := calendarDateTime(sec, 0, off)
	var b strings.Builder
	y := dt.Year
	switch {
	case y == 0:
		// StdDateFormat writes 1 BCE as +0000 and earlier years negative.
		b.WriteString("+0000")
	case y < 0:
		fmt.Fprintf(&b, "-%04d", -y)
	case y > 9999:
		fmt.Fprintf(&b, "+%d", y)
	default:
		fmt.Fprintf(&b, "%04d", y)
	}
	fmt.Fprintf(&b, "-%02d-%02dT%02d:%02d:%02d.%03d", dt.Month, dt.Day, dt.Hour, dt.Minute, dt.Second, ms)
	if off == 0 && zeroAsZ {
		// Jackson 3's StdDateFormat.
		b.WriteByte('Z')
		return b.String()
	}
	sign := byte('+')
	if off < 0 {
		sign = '-'
		off = -off
	}
	fmt.Fprintf(&b, "%c%02d:%02d", sign, off/3600, off/60%60)
	return b.String()
}

// java.util.Date goes through GregorianCalendar, which is the Julian
// calendar before 15 October 1582.
const gregorianCutoverDay = -141427

func julianEpochDay(y, m, d int64) int64 {
	y += floorDiv(m-1, 12)
	m = floorMod(m-1, 12) + 1
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	jdn := d + floorDiv(153*mm+2, 5) + 365*yy + floorDiv(yy, 4) - 32083
	return jdn - 2440588
}

func julianDate(epochDay int64) DateParts {
	c := epochDay + 2440588 + 32082
	d := floorDiv(4*c+3, 1461)
	e := c - floorDiv(1461*d, 4)
	m := floorDiv(5*e+2, 153)
	return DateParts{Year: int(d - 4800 + m/10), Month: int(m + 3 - 12*(m/10)), Day: int(e - floorDiv(153*m+2, 5) + 1)}
}

// calendarDateTime is DateTimeOfEpochSecond on GregorianCalendar's
// hybrid calendar.
func calendarDateTime(sec int64, nano int, offset int) DateTimeParts {
	local := sec + int64(offset)
	day := floorDiv(local, 86400)
	dt := DateTimeOfEpochSecond(sec, nano, offset)
	if day < gregorianCutoverDay {
		dt.DateParts = julianDate(day)
	}
	return dt
}

// calendarEpochDay is the day a lenient GregorianCalendar gives year,
// month and day (which may be out of range and roll over).
func calendarEpochDay(year, month, day int64) int64 {
	y := year + floorDiv(month-1, 12)
	mo := floorMod(month-1, 12) + 1
	days := DateParts{Year: int(y), Month: int(mo), Day: 1}.EpochDay() + day - 1
	if days < gregorianCutoverDay {
		days = julianEpochDay(year, month, 1) + day - 1
	}
	return days
}

// legacyOffsetAt is java.util.TimeZone.getOffset: like the zone rules,
// except that before the zone's first transition (the period of local
// mean time) it reports the zone's present standard offset.
func legacyOffsetAt(loc *time.Location, sec int64) int {
	name, off := time.Unix(sec, 0).In(loc).Zone()
	if name != "LMT" {
		return off
	}
	jan := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	jul := time.Date(2024, 7, 1, 0, 0, 0, 0, loc)
	_, o1 := jan.Zone()
	_, o2 := jul.Zone()
	if jan.IsDST() {
		return o2
	}
	return o1
}

// formatDuration is Duration.toString.
func formatDuration(d DurationParts) string {
	if d.Seconds == 0 && d.Nanos == 0 {
		return "PT0S"
	}
	eff := d.Seconds
	if d.Seconds < 0 && d.Nanos > 0 {
		eff++
	}
	hours := eff / 3600
	minutes := int((eff % 3600) / 60)
	secs := int(eff % 60)
	var b strings.Builder
	b.WriteString("PT")
	if hours != 0 {
		b.WriteString(strconv.FormatInt(hours, 10))
		b.WriteByte('H')
	}
	if minutes != 0 {
		b.WriteString(strconv.Itoa(minutes))
		b.WriteByte('M')
	}
	if secs == 0 && d.Nanos == 0 && b.Len() > 2 {
		return b.String()
	}
	if d.Seconds < 0 && d.Nanos > 0 {
		if secs == 0 {
			b.WriteString("-0")
		} else {
			b.WriteString(strconv.Itoa(secs))
		}
	} else {
		b.WriteString(strconv.Itoa(secs))
	}
	if d.Nanos > 0 {
		pos := b.Len()
		if d.Seconds < 0 {
			b.WriteString(strconv.Itoa(2*1000000000 - d.Nanos))
		} else {
			b.WriteString(strconv.Itoa(d.Nanos + 1000000000))
		}
		s := strings.TrimRight(b.String(), "0")
		s = s[:pos] + "." + s[pos+1:]
		b.Reset()
		b.WriteString(s)
	}
	b.WriteByte('S')
	return b.String()
}

// parseDuration is Duration.parse.
func parseDuration(text string) (DurationParts, *DateTimeError) {
	bad := func(reason string) (DurationParts, *DateTimeError) {
		msg := "Text cannot be parsed to a Duration"
		if reason != "" {
			msg += ": " + reason
		}
		return DurationParts{}, &DateTimeError{Message: msg, Parse: true}
	}
	s := text
	negate := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		negate = s[0] == '-'
		s = s[1:]
	}
	if s == "" || (s[0] != 'P' && s[0] != 'p') {
		return bad("")
	}
	s = s[1:]
	// number reads a signed integer followed by the unit letter.
	number := func(unit byte) (v int64, neg, ok, found bool) {
		i := 0
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			neg = s[i] == '-'
			i++
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start || i >= len(s) || s[i]|0x20 != unit|0x20 {
			return 0, false, true, false
		}
		n, err := strconv.ParseInt(s[:i], 10, 64)
		if err != nil {
			return 0, false, false, true
		}
		s = s[i+1:]
		return n, neg, true, true
	}
	var total big.Int
	add := func(n int64, mult int64) {
		total.Add(&total, new(big.Int).Mul(big.NewInt(n), big.NewInt(mult)))
	}
	any := false
	if n, _, ok, found := number('D'); !ok {
		return bad("days")
	} else if found {
		add(n, 86400)
		any = true
	}
	nanos := int64(0)
	if s != "" {
		if s[0] != 'T' && s[0] != 't' {
			return bad("")
		}
		s = s[1:]
		if s == "" {
			return bad("")
		}
		if n, _, ok, found := number('H'); !ok {
			return bad("hours")
		} else if found {
			add(n, 3600)
			any = true
		}
		if n, _, ok, found := number('M'); !ok {
			return bad("minutes")
		} else if found {
			add(n, 60)
			any = true
		}
		if s != "" {
			// seconds with an optional fraction
			i := 0
			neg := false
			if s[i] == '+' || s[i] == '-' {
				neg = s[i] == '-'
				i++
			}
			start := i
			for i < len(s) && s[i] >= '0' && s[i] <= '9' {
				i++
			}
			if i == start {
				return bad("")
			}
			n, err := strconv.ParseInt(s[:i], 10, 64)
			if err != nil {
				return bad("seconds")
			}
			if i < len(s) && (s[i] == '.' || s[i] == ',') {
				i++
				fs := i
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					i++
				}
				frac := s[fs:i]
				if len(frac) > 9 {
					return bad("")
				}
				f, _ := strconv.ParseInt((frac + "000000000")[:9], 10, 64)
				if neg {
					f = -f
				}
				nanos = f
			}
			if i != len(s)-1 || s[i]|0x20 != 's' {
				return bad("")
			}
			add(n, 1)
			any = true
		}
	}
	if !any {
		return bad("")
	}
	if !total.IsInt64() {
		return bad("overflow")
	}
	secs := total.Int64()
	d := DurationParts{Seconds: secs + floorDiv(nanos, 1e9), Nanos: int(floorMod(nanos, 1e9))}
	if negate {
		// Duration.negated(): multipliedBy(-1)
		n := -(d.Seconds*1e9 + int64(d.Nanos))
		if d.Seconds > 9e9 || d.Seconds < -9e9 {
			return DurationParts{Seconds: -d.Seconds - 1 + boolInt(d.Nanos == 0), Nanos: int(floorMod(-int64(d.Nanos), 1e9))}, nil
		}
		d = DurationParts{Seconds: floorDiv(n, 1e9), Nanos: int(floorMod(n, 1e9))}
	}
	return d, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// decimalSeconds is DecimalUtils.toBigDecimal(seconds, nanos): the
// exact value seconds + nanos/10^9 at scale 9 (0.0 for zero).
func decimalSeconds(sec int64, nanos int) Decimal {
	if sec == 0 && nanos == 0 {
		return Decimal{Unscaled: new(big.Int), Scale: 1}
	}
	total := new(big.Int).Mul(big.NewInt(sec), big.NewInt(1e9))
	total.Add(total, big.NewInt(int64(nanos)))
	return Decimal{Unscaled: total, Scale: 9}
}

// secondsAndNanos is DecimalUtils.extractSecondsAndNanos: the integral
// part and the fraction scaled to nanoseconds, both truncated.
func secondsAndNanos(d Decimal) (int64, int64) {
	whole := d.BigInt()
	rest := Decimal{Unscaled: new(big.Int).Set(d.Unscaled), Scale: d.Scale}
	// rest = d - whole, then * 10^9
	w := Decimal{Unscaled: whole, Scale: 0}
	if d.Scale > 0 {
		scaled := new(big.Int).Mul(whole, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale)), nil))
		rest.Unscaled.Sub(rest.Unscaled, scaled)
	} else {
		rest = Decimal{Unscaled: new(big.Int), Scale: 0}
	}
	_ = w
	nanos := Decimal{Unscaled: rest.Unscaled, Scale: rest.Scale - 9}.BigInt()
	return bigLong(whole), nanos.Int64()
}

// bigLong is BigInteger.longValue: the low-order 64 bits.
func bigLong(v *big.Int) int64 {
	if v.IsInt64() {
		return v.Int64()
	}
	mod := new(big.Int).Lsh(big.NewInt(1), 64)
	low := new(big.Int).Mod(v, mod)
	return int64(low.Uint64())
}

// Instant.MIN and Instant.MAX, in seconds.
const (
	minInstantSecond = -31557014167219200
	maxInstantSecond = 31556889864403199
)

// ---- writing

func (w *writer) temporalError(e *DateTimeError) error {
	return &WriteError{Class: ClassMapping, Message: e.Message}
}

func (w *writer) temporal(t *Type, v any, f *Format) error {
	m := w.m
	jdk := m.jdk
	var formatter *Formatter
	timestamps := m.cfg.WriteDatesAsTimestamps
	if t.Kind == KindDuration {
		timestamps = m.cfg.WriteDurationsAsTimestamps
	}
	numericInt := false
	if f != nil {
		switch f.Shape {
		case ShapeString:
			timestamps = false
		case ShapeNumber, ShapeNumberInt, ShapeNumberFloat, ShapeArray:
			timestamps = true
			numericInt = f.Shape == ShapeNumberInt
		}
		if f.Pattern != "" && t.Kind != KindDuration {
			pf, err := compilePattern(f.Pattern, t.Kind == KindDate)
			if err != nil {
				return &WriteError{Class: ClassDefinition, NotImplemented: true, Message: "json: " + err.Error()}
			}
			formatter = pf
			if f.Shape == ShapeAny || f.Shape == ShapeString {
				timestamps = false
			}
		}
	}
	zoneOf := func() (*time.Location, bool) {
		if f != nil && f.TimeZone != "" {
			if loc, _, ok := resolveZone(f.TimeZone); ok {
				return loc, true
			}
			if loc, err := time.LoadLocation(f.TimeZone); err == nil {
				return loc, true
			}
		}
		return m.zone, m.cfg.ExplicitTimeZone
	}
	text := func(s string, err *DateTimeError) error {
		if err != nil {
			return w.temporalError(err)
		}
		w.quoted(s)
		return nil
	}
	ints := func(vals ...int) {
		pretty := m.cfg.IndentOutput
		w.buf = append(w.buf, '[')
		for i, n := range vals {
			if i > 0 {
				w.buf = append(w.buf, ',')
			}
			if pretty {
				w.buf = append(w.buf, ' ')
			}
			w.buf = strconv.AppendInt(w.buf, int64(n), 10)
		}
		if pretty {
			w.buf = append(w.buf, ' ')
		}
		w.buf = append(w.buf, ']')
	}
	timeInts := func(pre []int, tp TimeParts) {
		vals := append(pre, tp.Hour, tp.Minute)
		if tp.Second > 0 || tp.Nano > 0 {
			vals = append(vals, tp.Second)
			if tp.Nano > 0 {
				vals = append(vals, tp.Nano)
			}
		}
		ints(vals...)
	}
	switch t.Kind {
	case KindLocalDate:
		d := jdk.LocalDate.Parts(v)
		switch {
		case timestamps && numericInt:
			w.buf = strconv.AppendInt(w.buf, d.EpochDay(), 10)
		case timestamps:
			ints(d.Year, d.Month, d.Day)
		case formatter != nil:
			return text(formatter.format(&temporalValue{date: d, hasDate: true}))
		default:
			w.quoted(formatLocalDate(d))
		}
	case KindLocalTime:
		tp := jdk.LocalTime.Parts(v)
		switch {
		case timestamps:
			timeInts(nil, tp)
		case formatter != nil:
			return text(formatter.format(&temporalValue{time: tp, hasTime: true}))
		default:
			w.quoted(formatLocalTime(tp))
		}
	case KindLocalDateTime:
		dt := jdk.LocalDateTime.Parts(v)
		switch {
		case timestamps:
			timeInts([]int{dt.Year, dt.Month, dt.Day}, dt.TimeParts)
		case formatter != nil:
			return text(formatter.format(&temporalValue{date: dt.DateParts, time: dt.TimeParts, hasDate: true, hasTime: true}))
		default:
			w.quoted(formatLocalDateTime(dt))
		}
	case KindInstant:
		in := jdk.Instant.Parts(v)
		switch {
		case timestamps:
			return w.decimal(decimalSeconds(in.Seconds, in.Nanos))
		case formatter != nil:
			zone, explicit := zoneOf()
			val := &temporalValue{instant: in, hasInst: true}
			if explicit {
				formatter = formatter.WithZone(zone)
			}
			return text(formatter.format(val))
		default:
			w.quoted(formatInstant(in))
		}
	case KindOffsetDateTime, KindZonedDateTime:
		adapter := jdk.OffsetDateTime
		if t.Kind == KindZonedDateTime {
			adapter = jdk.ZonedDateTime
		}
		o := adapter.Parts(v)
		sec := o.EpochSecond(o.Offset)
		if timestamps {
			return w.decimal(decimalSeconds(sec, o.Nano))
		}
		val := &temporalValue{date: o.DateParts, time: o.TimeParts, hasDate: true, hasTime: true, offset: o.Offset, hasOffset: true,
			zone: o.Zone, instant: InstantParts{Seconds: sec, Nanos: o.Nano}, hasInst: true}
		fm := ISOOffsetDateTime
		if formatter != nil {
			fm = formatter
		}
		if zone, explicit := zoneOf(); explicit {
			fm = fm.WithZone(zone)
		}
		return text(fm.format(val))
	case KindDate:
		millis := jdk.Date.Parts(v)
		switch {
		case timestamps:
			w.buf = strconv.AppendInt(w.buf, millis, 10)
		case formatter != nil:
			zone, _ := zoneOf()
			return text(formatSimpleDate(formatter, millis, zone))
		case m.dateFormat != nil:
			return text(formatSimpleDate(m.dateFormat, millis, m.zone))
		default:
			w.quoted(formatStdDate(millis, m.zone, m.cfg.Jackson == 3))
		}
	case KindDuration:
		d := jdk.Duration.Parts(v)
		if timestamps {
			return w.decimal(decimalSeconds(d.Seconds, d.Nanos))
		}
		w.quoted(formatDuration(d))
	}
	return nil
}

// formatSimpleDate is SimpleDateFormat.format.
func formatSimpleDate(f *Formatter, millis int64, loc *time.Location) (string, *DateTimeError) {
	sec := floorDiv(millis, 1000)
	ms := int(floorMod(millis, 1000))
	off := legacyOffsetAt(loc, sec)
	dt := calendarDateTime(sec, ms*1e6, off)
	return f.format(&temporalValue{date: dt.DateParts, time: dt.TimeParts, hasDate: true, hasTime: true, offset: off, hasOffset: true, zone: loc.String()})
}

// ---- reading

// dateTimeFailure is JSR310DeserializerBase._handleDateTimeException.
func (r *reader) dateTimeFailure(t *Type, text string, e *DateTimeError) *Error {
	err := r.weirdString(t, text, fmt.Sprintf("Failed to deserialize %s: (%s) %s", t.Class, e.Class(), e.Message))
	err.RootClass, err.RootMessage = e.Class(), e.Message
	return err
}

// wrongToken is DeserializationContext.wrongTokenException.
func (r *reader) wrongToken(t *Type, expected tokenKind, msg string) *Error {
	return r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s), expected %s: %s", r.p.cur, expected, msg))
}

// nextInt is JsonParser.nextIntValue(-1).
func (r *reader) nextInt() (int32, *Error) {
	tok, err := r.p.nextToken()
	if err != nil {
		return 0, err
	}
	if tok == tkInt {
		return r.p.intValue()
	}
	return -1, nil
}

// intAccessor is JsonParser.getIntValue on whatever the current token
// is, with jackson-core's messages when it is not a number.
func (r *reader) intAccessor() (int32, *Error) {
	p := r.p
	switch p.cur {
	case tkInt, tkFloat:
		return p.intValue()
	case tkNone:
		return 0, p.errCur(ClassParse, "Internal error: _parseNumericValue called when parser instance closed")
	}
	return 0, p.errCur(ClassParse, fmt.Sprintf("Current token (%s) not numeric, can not use numeric value accessors", p.cur))
}

// javaTime is a DateTimeException raised outside a formatter (LocalDate.of
// in an array form): it propagates as is and gains only a path.
func javaTime(e *DateTimeError) *Error {
	return &Error{Class: ClassMapping, Original: e.Message, RootClass: e.Class(), RootMessage: e.Message, Raw: true}
}

func (r *reader) readTemporal(t *Type, f *Format) (any, *Error) {
	m := r.m
	p := r.p
	jdk := m.jdk
	var formatter *Formatter
	lenient := true
	if f != nil && f.Pattern != "" && t.Kind != KindDuration {
		pf, err := compilePattern(f.Pattern, t.Kind == KindDate)
		if err != nil {
			return nil, r.at(&Error{Class: ClassDefinition, NotImplemented: true, Original: "json: " + err.Error()})
		}
		formatter = pf
	}
	_ = lenient
	numericShape := f != nil && (f.Shape == ShapeNumberInt)
	str := func() (string, bool, *Error) {
		if p.cur != tkString {
			return "", false, nil
		}
		s, err := p.text()
		return s, true, err
	}
	switch t.Kind {
	case KindLocalDate:
		if text, ok, err := str(); err != nil {
			return nil, err
		} else if ok {
			s := javaTrim(text)
			if s == "" {
				return nil, nil
			}
			var res *Resolved
			var derr *DateTimeError
			switch {
			case formatter != nil:
				res, derr = formatter.Parse(s)
			case len(s) > 10 && s[10] == 'T':
				if strings.HasSuffix(s, "Z") {
					res, derr = ISOLocalDateTime.Parse(s[:len(s)-1])
				} else {
					res, derr = ISOLocalDateTime.Parse(s)
				}
			default:
				res, derr = ISOLocalDate.Parse(s)
			}
			if derr == nil && !res.HasDate {
				derr = unableToObtain("LocalDate", s)
			}
			if derr != nil {
				return nil, r.dateTimeFailure(t, s, derr)
			}
			return jdk.LocalDate.Make(res.Date), nil
		}
		switch p.cur {
		case tkStartArray:
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok == tkEndArray {
				return nil, nil
			}
			if tok != tkInt {
				return nil, r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s) within Array, expected VALUE_NUMBER_INT", tok))
			}
			year, err := p.intValue()
			if err != nil {
				return nil, err
			}
			month, err := r.nextInt()
			if err != nil {
				return nil, err
			}
			day, err := r.nextInt()
			if err != nil {
				return nil, err
			}
			if tok, err := p.nextToken(); err != nil {
				return nil, err
			} else if tok != tkEndArray {
				return nil, r.wrongToken(t, tkEndArray, "Expected array to end")
			}
			d, derr := NewDate(int64(year), int64(month), int64(day))
			if derr != nil {
				return nil, javaTime(derr)
			}
			return jdk.LocalDate.Make(d), nil
		case tkInt:
			v, err := p.longValue()
			if err != nil {
				return nil, err
			}
			_ = numericShape
			if v < -365243219162 || v > 365241780471 {
				return nil, javaTime(dtErr("Invalid value for EpochDay (valid values -365243219162 - 365241780471): %d", v))
			}
			return jdk.LocalDate.Make(DateOfEpochDay(v)), nil
		}
		return nil, r.mismatchMsg(t, "Expected array or string")
	case KindLocalTime:
		if text, ok, err := str(); err != nil {
			return nil, err
		} else if ok {
			s := javaTrim(text)
			if s == "" {
				return nil, nil
			}
			var res *Resolved
			var derr *DateTimeError
			switch {
			case formatter != nil:
				res, derr = formatter.Parse(s)
			case strings.Contains(s, "T"):
				res, derr = ISOLocalDateTime.Parse(s)
			default:
				res, derr = ISOLocalTime.Parse(s)
			}
			if derr == nil && !res.HasTime {
				derr = unableToObtain("LocalTime", s)
			}
			if derr != nil {
				return nil, r.dateTimeFailure(t, s, derr)
			}
			return jdk.LocalTime.Make(res.Time), nil
		}
		switch p.cur {
		case tkStartArray:
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok == tkEndArray {
				return nil, nil
			}
			if tok != tkInt {
				return nil, r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s) within Array, expected VALUE_NUMBER_INT", tok))
			}
			tp, err := r.timeArray()
			if err != nil {
				return nil, err
			}
			return jdk.LocalTime.Make(tp), nil
		case tkInt:
			return nil, r.mismatchMsg(t, fmt.Sprintf("raw timestamp (%s) not allowed for `%s`: need additional information such as an offset or time-zone (see class Javadocs)", integerText(p.num), t.Class))
		}
		return nil, r.mismatchMsg(t, "Expected array or string")
	case KindLocalDateTime:
		if text, ok, err := str(); err != nil {
			return nil, err
		} else if ok {
			s := javaTrim(text)
			if s == "" {
				return nil, nil
			}
			var res *Resolved
			var derr *DateTimeError
			switch {
			case formatter != nil:
				res, derr = formatter.Parse(s)
			case len(s) > 10 && s[10] == 'T' && strings.HasSuffix(s, "Z"):
				res, derr = ISOLocalDateTime.Parse(s[:len(s)-1])
			default:
				res, derr = ISOLocalDateTime.Parse(s)
			}
			if derr == nil && !(res.HasDate && res.HasTime) {
				derr = unableToObtain("LocalDateTime", s)
			}
			if derr != nil {
				return nil, r.dateTimeFailure(t, s, derr)
			}
			return jdk.LocalDateTime.Make(DateTimeParts{res.Date, res.Time}), nil
		}
		switch p.cur {
		case tkStartArray:
			tok, err := p.nextToken()
			if err != nil {
				return nil, err
			}
			if tok == tkEndArray {
				return nil, nil
			}
			if tok != tkInt {
				return nil, r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s) within Array, expected VALUE_NUMBER_INT", tok))
			}
			year, err := p.intValue()
			if err != nil {
				return nil, err
			}
			month, err := r.nextInt()
			if err != nil {
				return nil, err
			}
			day, err := r.nextInt()
			if err != nil {
				return nil, err
			}
			raw, err := r.timeArrayNext()
			if err != nil {
				return nil, err
			}
			// LocalDateTime.of builds the date, then the time.
			d, derr := NewDate(int64(year), int64(month), int64(day))
			if derr != nil {
				return nil, javaTime(derr)
			}
			tp, err := r.timeValidated(raw, nil)
			if err != nil {
				return nil, err
			}
			return jdk.LocalDateTime.Make(DateTimeParts{d, tp}), nil
		case tkInt:
			return nil, r.mismatchMsg(t, fmt.Sprintf("raw timestamp (%s) not allowed for `%s`: need additional information such as an offset or time-zone (see class Javadocs)", integerText(p.num), t.Class))
		}
		return nil, r.mismatchMsg(t, "Expected array or string")
	case KindInstant, KindOffsetDateTime, KindZonedDateTime:
		return r.readInstantLike(t, formatter, f)
	case KindDate:
		return r.readDate(t, formatter, f)
	case KindDuration:
		switch p.cur {
		case tkFloat:
			d, err := p.decimalValue()
			if err != nil {
				return nil, err
			}
			sec, nanos := secondsAndNanos(d)
			return jdk.Duration.Make(DurationParts{Seconds: sec + floorDiv(nanos, 1e9), Nanos: int(floorMod(nanos, 1e9))}), nil
		case tkInt:
			v, err := p.longValue()
			if err != nil {
				return nil, err
			}
			return jdk.Duration.Make(DurationParts{Seconds: v}), nil
		case tkString:
			text, err := p.text()
			if err != nil {
				return nil, err
			}
			s := javaTrim(text)
			if s == "" {
				return nil, nil
			}
			d, derr := parseDuration(s)
			if derr != nil {
				return nil, r.dateTimeFailure(t, s, derr)
			}
			return jdk.Duration.Make(d), nil
		case tkStartArray:
			return nil, r.unexpectedToken(t)
		}
		return nil, r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s), expected one of [VALUE_STRING, VALUE_NUMBER_INT, VALUE_NUMBER_FLOAT] for %s value", p.cur, t.Class))
	}
	return nil, r.unexpectedToken(t)
}

func unableToObtain(what, text string) *DateTimeError {
	return &DateTimeError{Parse: true, Message: fmt.Sprintf("Text '%s' could not be parsed: Unable to obtain %s from TemporalAccessor", abbreviate(text), what)}
}

// timeArray reads [hour, minute, second?, fraction?] with the current
// token at the hour.
func (r *reader) timeArray() (TimeParts, *Error) {
	p := r.p
	hour, err := p.intValue()
	if err != nil {
		return TimeParts{}, err
	}
	if _, err := p.nextToken(); err != nil {
		return TimeParts{}, err
	}
	minute, err := r.intAccessor()
	if err != nil {
		return TimeParts{}, err
	}
	return r.timeValidated(r.timeRest(hour, minute))
}

// timeValidated is LocalTime.of on what timeRest read.
func (r *reader) timeValidated(raw rawTime, err *Error) (TimeParts, *Error) {
	if err != nil {
		return TimeParts{}, err
	}
	tp, derr := NewTime(int64(raw.hour), int64(raw.minute), int64(raw.second), int64(raw.nano))
	if derr != nil {
		return TimeParts{}, javaTime(derr)
	}
	return tp, nil
}

// rawTime is the four numbers of a time array, before LocalTime.of.
type rawTime struct{ hour, minute, second, nano int32 }

// timeArrayNext reads hour and minute with nextIntValue, as
// LocalDateTimeDeserializer does after the date.
func (r *reader) timeArrayNext() (rawTime, *Error) {
	hour, err := r.nextInt()
	if err != nil {
		return rawTime{}, err
	}
	minute, err := r.nextInt()
	if err != nil {
		return rawTime{}, err
	}
	return r.timeRest(hour, minute)
}

func (r *reader) timeRest(hour, minute int32) (rawTime, *Error) {
	p := r.p
	second, nano := int32(0), int32(0)
	tok, err := p.nextToken()
	if err != nil {
		return rawTime{}, err
	}
	if tok != tkEndArray {
		if second, err = r.intAccessor(); err != nil {
			return rawTime{}, err
		}
		if tok, err = p.nextToken(); err != nil {
			return rawTime{}, err
		}
		if tok != tkEndArray {
			if nano, err = r.intAccessor(); err != nil {
				return rawTime{}, err
			}
			if tok, err = p.nextToken(); err != nil {
				return rawTime{}, err
			}
			if tok != tkEndArray {
				return rawTime{}, r.wrongToken(&Type{}, tkEndArray, "Expected array to end")
			}
		}
	}
	return rawTime{hour, minute, second, nano}, nil
}

func countPeriods(s string) int {
	n := 0
	start := 0
	if s != "" && (s[0] == '-' || s[0] == '+') {
		start = 1
	}
	for i := start; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			if c != '.' {
				return -1
			}
			n++
		}
	}
	return n
}

// zeroOffsetAsZ rewrites a trailing +00:00, +0000 or +00 as Z.
func zeroOffsetAsZ(s string) string {
	for _, suffix := range []string{"+00:00", "+0000", "+00"} {
		if strings.HasSuffix(s, suffix) {
			return s[:len(s)-len(suffix)] + "Z"
		}
	}
	return s
}

// colonInOffset inserts the colon into a trailing ±HHMM offset, before
// an optional [zone].
func colonInOffset(s string) string {
	end := len(s)
	if i := strings.IndexByte(s, '['); i >= 0 {
		end = i
	}
	if end >= 5 {
		o := s[end-5 : end]
		if (o[0] == '+' || o[0] == '-') && isDigits(o[1:]) {
			return s[:end-2] + ":" + s[end-2:]
		}
	}
	return s
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// readInstantLike is InstantDeserializer for Instant, OffsetDateTime
// and ZonedDateTime.
func (r *reader) readInstantLike(t *Type, formatter *Formatter, f *Format) (any, *Error) {
	m := r.m
	p := r.p
	jdk := m.jdk
	make := func(in InstantParts, offset int, zone string, adjust bool) (any, *DateTimeError) {
		switch t.Kind {
		case KindInstant:
			return jdk.Instant.Make(in), nil
		case KindOffsetDateTime:
			if adjust {
				// withOffsetSameInstant(zone.getRules().getOffset(value.toLocalDateTime()))
				local := DateTimeOfEpochSecond(in.Seconds, in.Nanos, offset)
				if err := checkLocalDateTime(local); err != nil {
					return nil, err
				}
				offset = zoneOffsetLocal(m.zone, local)
			}
			dt := DateTimeOfEpochSecond(in.Seconds, in.Nanos, offset)
			if err := checkLocalDateTime(dt); err != nil {
				return nil, err
			}
			return jdk.OffsetDateTime.Make(OffsetParts{DateTimeParts: dt, Offset: offset}), nil
		}
		if adjust {
			offset = zoneOffsetAt(m.zone, in.Seconds)
			zone = m.zone.String()
		}
		if zone == "" {
			zone = formatOffset(offset)
		}
		dt := DateTimeOfEpochSecond(in.Seconds, in.Nanos, offset)
		if err := checkLocalDateTime(dt); err != nil {
			return nil, err
		}
		return jdk.ZonedDateTime.Make(OffsetParts{DateTimeParts: dt, Offset: offset, Zone: zone}), nil
	}
	// A timestamp is expressed in the context zone.
	// what names the number for Jackson 3.1's wrapping of a failure
	// ("timestamp value 1" or "decimal value 1E+39"); "" outside it.
	fromEpoch := func(in InstantParts, what string) (any, *Error) {
		var failure *DateTimeError
		off := zoneOffsetAt(m.zone, in.Seconds)
		switch {
		case in.Seconds < minInstantSecond || in.Seconds > maxInstantSecond:
			failure = dtErr("Instant exceeds minimum or maximum instant")
		case t.Kind != KindInstant:
			// The local date of the offset date-time must exist (LocalDate's
			// epoch day range).
			day := floorDiv(in.Seconds+int64(off), 86400)
			if day < -365243219162 || day > 365241780471 {
				failure = dtErr("Invalid value for EpochDay (valid values -365243219162 - 365241780471): %d", day)
			}
		}
		if failure != nil {
			if m.cfg.Jackson31 && what != "" {
				// Jackson 3.1 wraps it, naming the type and the number.
				return nil, r.at(&Error{Class: ClassMapping, Original: fmt.Sprintf("Failed to deserialize %s from %s: %s", t.Class, what, failure.Message),
					RootClass: failure.Class(), RootMessage: failure.Message})
			}
			return nil, javaTime(failure)
		}
		v, derr := make(in, off, m.zone.String(), false)
		if derr != nil {
			return nil, javaTime(derr)
		}
		return v, nil
	}
	fromDecimal := func(d Decimal) (any, *Error) {
		sec, nanos := secondsAndNanos(d)
		if m.cfg.Jackson == 3 && !m.cfg.Jackson31 && nanos < 0 && sec != 0 {
			// Jackson 3 takes the fraction of a negative timestamp as a
			// positive adjustment: -1.5 is half a second before the epoch.
			nanos = -nanos
		}
		return fromEpoch(normInstant(sec, nanos), "decimal value "+d.String())
	}
	switch p.cur {
	case tkFloat:
		d, err := p.decimalValue()
		if err != nil {
			return nil, err
		}
		return fromDecimal(d)
	case tkInt:
		v, err := p.longValue()
		if err != nil {
			return nil, err
		}
		return fromEpoch(InstantParts{Seconds: v}, "timestamp value "+strconv.FormatInt(v, 10))
	case tkString:
		text, err := p.text()
		if err != nil {
			return nil, err
		}
		s := javaTrim(text)
		if s == "" {
			return nil, nil
		}
		fm := formatter
		if fm == nil {
			switch dots := countPeriods(s); dots {
			case 0:
				if v, ok := parseJavaInt(s, 64); ok {
					return fromEpoch(InstantParts{Seconds: v}, "timestamp value "+strconv.FormatInt(v, 10))
				}
			case 1:
				if d, ok := ParseDecimal(s); ok {
					return fromDecimal(d)
				}
			}
			switch t.Kind {
			case KindInstant:
				fm = ISOInstant
				s = zeroOffsetAsZ(s)
			case KindOffsetDateTime:
				fm = ISOOffsetDateTime
				s = colonInOffset(zeroOffsetAsZ(s))
			default:
				fm = ISOZonedDateTime
				s = colonInOffset(s)
			}
		} else if f != nil && f.TimeZone != "" {
			if loc, _, ok := resolveZone(f.TimeZone); ok {
				fm = fm.WithZone(loc)
			}
		}
		res, derr := fm.Parse(s)
		if derr == nil && !res.HasInst {
			derr = unableToObtain(t.Class[strings.LastIndexByte(t.Class, '.')+1:], s)
		}
		if derr != nil {
			return nil, r.dateTimeFailure(t, s, derr)
		}
		offset := res.Offset
		zone := res.Zone
		if !res.HasOffset {
			offset = 0
			if zone != "" {
				if loc, _, ok := resolveZone(zone); ok {
					offset = zoneOffsetAt(loc, res.Instant.Seconds)
				}
			} else if fm.zone != nil {
				offset = zoneOffsetAt(fm.zone, res.Instant.Seconds)
				zone = fm.zone.String()
			}
		} else if zone != "" {
			// A zoned value is expressed at the zone's own offset for the instant.
			if loc, _, ok := resolveZone(zone); ok {
				offset = zoneOffsetAt(loc, res.Instant.Seconds)
			}
		}
		v, derr := make(res.Instant, offset, zone, m.cfg.AdjustDatesToContextTimeZone)
		if derr != nil {
			return nil, r.dateTimeFailure(t, s, derr)
		}
		return v, nil
	case tkStartArray:
		return nil, r.unexpectedToken(t)
	}
	return nil, r.mismatchMsg(t, fmt.Sprintf("Unexpected token (%s), expected one of [VALUE_STRING, VALUE_NUMBER_INT, VALUE_NUMBER_FLOAT] for %s value", p.cur, t.Class))
}

// ---- java.util.Date

const stdDateForms = `"yyyy-MM-dd'T'HH:mm:ss.SSSX", "yyyy-MM-dd'T'HH:mm:ss.SSS", "EEE, dd MMM yyyy HH:mm:ss zzz", "yyyy-MM-dd"`

// lenientMillis is a lenient GregorianCalendar: out-of-range fields
// roll over. local is interpreted at a fixed offset, or in loc.
func lenientMillis(year, month, day, hour, minute, second, ms int64, offset *int, loc *time.Location) int64 {
	days := calendarEpochDay(year, month, day)
	localSec := days*86400 + hour*3600 + minute*60 + second
	var off int64
	if offset != nil {
		off = int64(*offset)
	} else {
		dt := DateTimeOfEpochSecond(localSec, 0, 0)
		off = int64(zoneOffsetLocal(loc, dt))
	}
	return (localSec-off)*1000 + ms
}

func digitsAt(s string, i, n int) int64 {
	v := int64(0)
	for k := 0; k < n; k++ {
		v = v*10 + int64(s[i+k]-'0')
	}
	return v
}

func allDigits(s string, positions ...int) bool {
	for _, i := range positions {
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// looksLikeISO8601 is StdDateFormat.looksLikeISO8601 of Jackson 2.21: a
// year of four digits followed by '-', or a signed year (an extended
// year, [databind#4535]) in a text of at least 11 characters that is
// not a signed number.
func looksLikeISO8601(s string) bool {
	if len(s) < 7 {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		rest := s[1:]
		digits := rest != ""
		for i := 0; i < len(rest); i++ {
			if rest[i] < '0' || rest[i] > '9' {
				digits = false
				break
			}
		}
		if digits {
			return false
		}
		return len(s) >= 11 && s[1] >= '0' && s[1] <= '9'
	}
	return allDigits(s, 0, 3, 5) && s[4] == '-'
}

// ErrExtendedYear reports a date text whose year is signed or longer than
// four digits and has more than six digits: Jackson parses it to an int
// and the calendar's arithmetic overflows in its own way, which this
// package does not reproduce.
var ErrExtendedYear = errors.New("json: not implemented: a date with a year of more than six digits")

// parseStdDate is StdDateFormat.parse. It returns the ParseException
// message on failure.
func parseStdDate(s string, loc *time.Location) (int64, string) {
	looksISO := looksLikeISO8601(s)
	if looksISO {
		zone := loc
		if s[len(s)-1] == 'Z' {
			zone = time.UTC
		}
		format := "yyyy-MM-dd"
		if len(s) <= 10 {
			if len(s) == 10 && allDigits(s, 0, 1, 2, 3, 5, 6, 8, 9) && s[4] == '-' && s[7] == '-' {
				return lenientMillis(digitsAt(s, 0, 4), digitsAt(s, 5, 2), digitsAt(s, 8, 2), 0, 0, 0, 0, nil, zone), ""
			}
		} else {
			format = "yyyy-MM-dd'T'HH:mm:ss.SSSX"
			if ms, ok, msg := parseISO8601Date(s, zone); msg != "" {
				return 0, msg
			} else if ok {
				return ms, ""
			}
		}
		return 0, fmt.Sprintf("Cannot parse date \"%s\": while it seems to fit format '%s', parsing fails (leniency? null)", s, format)
	}
	// A plain number is a timestamp.
	i := len(s)
	for i--; i >= 0; i-- {
		if c := s[i]; c < '0' || c > '9' {
			if i > 0 || c != '-' {
				break
			}
		}
	}
	if i < 0 && s != "" && (s[0] == '-' || inLongRange(s)) {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Sprintf("Timestamp value %s out of 64-bit value range", s)
		}
		return v, ""
	}
	if ms, ok := parseRFC1123(s); ok {
		return ms, ""
	}
	return 0, fmt.Sprintf("Cannot parse date \"%s\": not compatible with any of standard forms (%s)", s, stdDateForms)
}

func inLongRange(s string) bool {
	if len(s) < 19 {
		return true
	}
	if len(s) > 19 {
		return false
	}
	return s <= maxLongText
}

// parseISO8601Date matches yyyy-MM-ddTHH:mm[:ss][.fraction][Z|±HH[[:]mm]].
func parseISO8601Date(s string, zone *time.Location) (int64, bool, string) {
	// (?:[+-]?\d{4,})[-]\d\d[-]\d\d[T]\d\d[:]\d\d(?:[:]\d\d)?(\.\d+)?(Z|[+-]\d\d(?:[:]?\d\d)?)?
	y := 0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		y = 1
	}
	yearEnd := y
	for yearEnd < len(s) && s[yearEnd] >= '0' && s[yearEnd] <= '9' {
		yearEnd++
	}
	if yearEnd-y < 4 {
		return 0, false, ""
	}
	// The year is the text before the first '-' after any sign, which
	// is where the digits end when the pattern matches.
	o := yearEnd - 4
	if len(s) < 16+o || !allDigits(s, 5+o, 6+o, 8+o, 9+o, 11+o, 12+o, 14+o, 15+o) || s[yearEnd] != '-' || s[7+o] != '-' || s[10+o] != 'T' || s[13+o] != ':' {
		return 0, false, ""
	}
	if yearEnd-y > 6 {
		panic(ErrExtendedYear)
	}
	year := digitsAt(s, y, yearEnd-y)
	if s[0] == '-' {
		year = -year
	}
	i := 16 + o
	seconds := int64(0)
	if i < len(s) && s[i] == ':' {
		if !allDigits(s, i+1, i+2) {
			return 0, false, ""
		}
		seconds = digitsAt(s, i+1, 2)
		i += 3
	}
	ms := int64(0)
	if i < len(s) && s[i] == '.' {
		start := i + 1
		j := start
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		n := j - start
		if n == 0 {
			return 0, false, ""
		}
		if n > 9 {
			return 0, false, fmt.Sprintf("Cannot parse date \"%s\": invalid fractional seconds '%s'; can use at most 9 digits", s, s[start:j])
		}
		if n >= 3 {
			ms += int64(s[start+2] - '0')
		}
		if n >= 2 {
			ms += 10 * int64(s[start+1]-'0')
		}
		ms += 100 * int64(s[start]-'0')
		i = j
	}
	var offset *int
	if i < len(s) {
		rest := s[i:]
		switch {
		case rest == "Z":
		case (rest[0] == '+' || rest[0] == '-') && (len(rest) == 3 || len(rest) == 5 || len(rest) == 6):
			if !allDigits(rest, 1, 2) {
				return 0, false, ""
			}
			off := int(digitsAt(rest, 1, 2)) * 3600
			switch len(rest) {
			case 5:
				if !allDigits(rest, 3, 4) {
					return 0, false, ""
				}
				off += int(digitsAt(rest, 3, 2)) * 60
			case 6:
				if rest[3] != ':' || !allDigits(rest, 4, 5) {
					return 0, false, ""
				}
				off += int(digitsAt(rest, 4, 2)) * 60
			}
			if rest[0] == '-' {
				off = -off
			}
			offset = &off
		default:
			return 0, false, ""
		}
	}
	return lenientMillis(year, digitsAt(s, 5+o, 2), digitsAt(s, 8+o, 2), digitsAt(s, 11+o, 2), digitsAt(s, 14+o, 2), seconds, ms, offset, zone), true, ""
}

// parseRFC1123 reads "EEE, dd MMM yyyy HH:mm:ss zzz" with the zone
// forms that do not depend on the JVM's zone-name tables.
func parseRFC1123(s string) (int64, bool) {
	for _, layout := range []string{"Mon, 2 Jan 2006 15:04:05 MST", "Mon, 2 Jan 2006 15:04:05 -0700"} {
		t, err := time.Parse(layout, s)
		if err != nil {
			continue
		}
		if layout[len(layout)-3:] == "MST" {
			switch name, _ := t.Zone(); name {
			case "GMT", "UTC", "UT", "Z":
			default:
				return 0, false
			}
		}
		return t.UnixMilli(), true
	}
	return 0, false
}

func (r *reader) readDate(t *Type, formatter *Formatter, f *Format) (any, *Error) {
	m := r.m
	p := r.p
	jdk := m.jdk
	switch p.cur {
	case tkInt:
		v, err := p.longValue()
		if err != nil {
			return nil, r.weirdNumber(t, p.num, "not a valid 64-bit `long` for creating `java.util.Date`")
		}
		return jdk.Date.Make(v), nil
	case tkString:
	default:
		return nil, r.unexpectedToken(t)
	}
	text, err := p.text()
	if err != nil {
		return nil, err
	}
	s := javaTrim(text)
	if s == "" {
		return nil, nil
	}
	if formatter != nil {
		zone := m.zone
		if f != nil && f.TimeZone != "" {
			if loc, _, ok := resolveZone(f.TimeZone); ok {
				zone = loc
			}
		}
		ms, ok := parseSimpleDate(formatter, s, zone)
		if !ok {
			return nil, r.weirdString(t, s, fmt.Sprintf("expected format \"%s\"", f.Pattern))
		}
		return jdk.Date.Make(ms), nil
	}
	if s == "null" {
		return nil, nil
	}
	if m.dateFormat != nil {
		ms, ok := parseSimpleDate(m.dateFormat, s, m.zone)
		if !ok {
			return nil, r.weirdString(t, s, fmt.Sprintf("not a valid representation (error: Failed to parse Date value '%s': Unparseable date: \"%s\")", s, s))
		}
		return jdk.Date.Make(ms), nil
	}
	ms, msg := parseStdDate(s, m.zone)
	if msg != "" {
		return nil, r.weirdString(t, s, fmt.Sprintf("not a valid representation (error: Failed to parse Date value '%s': %s)", s, msg))
	}
	return jdk.Date.Make(ms), nil
}

// parseSimpleDate is SimpleDateFormat.parse(String): lenient, and
// content after the pattern is ignored.
func parseSimpleDate(f *Formatter, s string, loc *time.Location) (int64, bool) {
	p := &parsed{strict: false, caseSensitive: false}
	pos := 0
	for _, e := range f.elems {
		pos = e.parse(p, s, pos)
		if pos < 0 {
			return 0, false
		}
	}
	get := func(fl dtField, def int64) int64 {
		if p.has[fl] {
			return p.val[fl]
		}
		return def
	}
	for fl := dtField(0); fl < fCount; fl++ {
		if p.has[fl] && (p.val[fl] > math.MaxInt32 || p.val[fl] < math.MinInt32) {
			return 0, false
		}
	}
	year := get(fYearOfEra, get(fYear, 1970))
	hour := get(fHour, 0)
	if p.has[fClockHourAmPm] {
		hour = p.val[fClockHourAmPm] % 12
		if get(fAmPm, 0) == 1 {
			hour += 12
		}
	}
	var offset *int
	if p.has[fOffset] {
		o := int(p.val[fOffset])
		offset = &o
	}
	return lenientMillis(year, get(fMonth, 1), get(fDay, 1), hour, get(fMinute, 0), get(fSecond, 0), get(fMilli, 0), offset, loc), true
}
