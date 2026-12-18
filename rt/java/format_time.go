// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
)

// Dates and times for java.util.Formatter: %t and %T with a suffix, of a
// Long or Date (milliseconds since the epoch, read as a
// GregorianCalendar in the default time zone, with the Julian calendar
// before 15 October 1582) or of a java.time value (read through its
// fields). The suffix table is in the Javadoc of Formatter; which field
// each suffix reads, what is thrown when it is not supported, and the
// calendar's edges were measured on JDK 21 (see the header of format.go).

const dateSuffixes = "HIklMSLNpzZsQBbhAaCYyjmdeRTrDFc"

func dateSuffixValid(dt uint16) bool {
	if dt >= 0x80 {
		return false
	}
	for i := 0; i < len(dateSuffixes); i++ {
		if uint16(dateSuffixes[i]) == dt {
			return true
		}
	}
	return false
}

// calFields are the fields of a GregorianCalendar for a millisecond count.
type calFields struct {
	ms     int64
	year   int64 // the year within its era
	month  int64 // 1 to 12
	day    int64
	doy    int64
	dow    int64 // 1 for Monday to 7 for Sunday
	hour   int64
	minute int64
	second int64
	milli  int64
	off    int32 // seconds east of UTC
}

// gregorianCutover is the epoch day of 15 October 1582, the first day of
// the Gregorian calendar in a GregorianCalendar.
const gregorianCutover = -141427

// civilFromDays gives the year (astronomical, year 0 is 1 BC), month and
// day of an epoch day in the calendar a GregorianCalendar uses for it.
func civilFromDays(days int64) (y, m, d int64) {
	jdn := days + 2440588
	f := jdn + 1401
	if days >= gregorianCutover {
		f += (floorDiv(4*jdn+274277, 146097)*3)/4 - 38
	}
	e := 4*f + 3
	g := floorMod(e, 1461) / 4
	h := 5*g + 2
	d = floorMod(h, 153)/5 + 1
	m = (floorDiv(h, 153)+2)%12 + 1
	y = floorDiv(e, 1461) - 4716 + (12+2-m)/12
	return
}

// firstDayOfYear is the epoch day of 1 January of year y (astronomical) in
// the calendar in use that year.
func firstDayOfYear(y int64) int64 {
	const a = 1 // January: (14-1)/12
	yy := y + 4800 - a
	const m = 1 + 12*a - 3
	jdn := 1 + (153*m+2)/5 + 365*yy + floorDiv(yy, 4)
	if y > 1582 {
		jdn += -floorDiv(yy, 100) + floorDiv(yy, 400) - 32045
	} else {
		jdn += -32083
	}
	return jdn - 2440588
}

// calendarOf reads ms in the default time zone.
func calendarOf(ms int64) *calFields {
	c := &calFields{ms: ms}
	c.off = DefaultZone.offsetSecondsAt(floorDiv(ms, 1000))
	local := ms + int64(c.off)*1000
	days := floorDiv(local, 86400000)
	rem := local - days*86400000
	y, m, d := civilFromDays(days)
	c.month, c.day = m, d
	if y <= 0 {
		c.year = 1 - y
	} else {
		c.year = y
	}
	c.doy = days - firstDayOfYear(y) + 1
	c.dow = floorMod(days+3, 7) + 1
	c.hour = rem / 3600000
	c.minute = rem / 60000 % 60
	c.second = rem / 1000 % 60
	c.milli = rem % 1000
	return c
}

// field answers what a ChronoField would for the calendar.
func (c *calFields) field(f *ChronoField) (int64, bool) {
	switch f {
	case fieldHourOfDay:
		return c.hour, true
	case fieldClockHourAmPm:
		if h := c.hour % 12; h != 0 {
			return h, true
		}
		return 12, true
	case fieldMinuteOfHour:
		return c.minute, true
	case fieldSecondOfMinute:
		return c.second, true
	case fieldMilliOfSecond:
		return c.milli, true
	case fieldNanoOfSecond:
		return c.milli * 1000000, true
	case fieldAmPmOfDay:
		return c.hour / 12, true
	case fieldMonthOfYear:
		return c.month, true
	case fieldDayOfMonth:
		return c.day, true
	case fieldDayOfYear:
		return c.doy, true
	case fieldDayOfWeek:
		return c.dow, true
	case fieldYearOfEra:
		return c.year, true
	case fieldOffsetSeconds:
		return int64(c.off), true
	case fieldInstantSeconds:
		return c.ms / 1000, true
	}
	return 0, false
}

// timeSource is what a date-time conversion reads: a calendar or a
// java.time value.
type timeSource struct {
	cal *calFields
	t   any
}

func (s *timeSource) get(f *ChronoField) (int64, bool) {
	if s.cal != nil {
		return s.cal.field(f)
	}
	if !temporalSupports(s.t, f) {
		return 0, false
	}
	return temporalGetLong(s.t, f), true
}

func isTemporalArg(arg any) bool {
	switch arg.(type) {
	case *LocalDate, *LocalTime, *LocalDateTime, *Instant, *OffsetDateTime, *ZonedDateTime, *ZoneOffset, *DayOfWeek, *Month:
		return true
	}
	return false
}

func (st *fstate) printDateTime(sp *fspec, arg any) {
	if arg == nil {
		st.text(sp, "null")
		return
	}
	var src timeSource
	switch v := arg.(type) {
	case *int64:
		src.cal = calendarOf(*v)
	case *Date:
		src.cal = calendarOf(v.ms)
	default:
		if !isTemporalArg(arg) {
			panic(newFormatError(illegalFormatConversionClass, fromUnits([]uint16{sp.dt})+" != "+GetClass(arg).GetName()))
		}
		src.t = arg
	}
	var tmp [64]byte
	out, bad := src.format(tmp[:0], byte(sp.dt))
	if bad != 0 {
		panic(newFormatError(illegalFormatConversionClass, string(rune(bad))+" != "+GetClass(arg).GetName()))
	}
	s := string(out)
	if sp.upper {
		s = StringToUpperCase(s)
	}
	st.justify(sp, s)
}

func appendPadded(dst []byte, v int64, width int) []byte {
	var t [24]byte
	n := strconv.AppendInt(t[:0], v, 10)
	for i := len(n); i < width; i++ {
		dst = append(dst, '0')
	}
	return append(dst, n...)
}

// format appends the date or time for suffix c. It reports the suffix of
// the first field the source does not have.
func (s *timeSource) format(dst []byte, c byte) ([]byte, byte) {
	one := func(f *ChronoField) (int64, bool) { return s.get(f) }
	var bad byte
	sub := func(cs string) bool {
		for i := 0; i < len(cs); i++ {
			if dst, bad = s.format(dst, cs[i]); bad != 0 {
				return false
			}
		}
		return true
	}
	lit := func(b byte) { dst = append(dst, b) }
	num := func(f *ChronoField, pad int, adjust func(int64) int64) ([]byte, byte) {
		v, ok := one(f)
		if !ok {
			return dst, c
		}
		if adjust != nil {
			v = adjust(v)
		}
		return appendPadded(dst, v, pad), 0
	}
	switch c {
	case 'H':
		return num(fieldHourOfDay, 2, nil)
	case 'k':
		return num(fieldHourOfDay, 1, nil)
	case 'I':
		return num(fieldClockHourAmPm, 2, nil)
	case 'l':
		return num(fieldClockHourAmPm, 1, nil)
	case 'M':
		return num(fieldMinuteOfHour, 2, nil)
	case 'S':
		return num(fieldSecondOfMinute, 2, nil)
	case 'L':
		return num(fieldMilliOfSecond, 3, nil)
	case 'N':
		return num(fieldNanoOfSecond, 9, nil)
	case 'p':
		v, ok := one(fieldAmPmOfDay)
		if !ok {
			return dst, c
		}
		if v == 0 {
			return append(dst, "am"...), 0
		}
		return append(dst, "pm"...), 0
	case 'z':
		v, ok := one(fieldOffsetSeconds)
		if !ok {
			return dst, c
		}
		if v < 0 {
			dst = append(dst, '-')
			v = -v
		} else {
			dst = append(dst, '+')
		}
		dst = appendPadded(dst, v/3600, 2)
		return appendPadded(dst, v/60%60, 2), 0
	case 'Z':
		name, ok := s.zoneName()
		if !ok {
			return dst, c
		}
		return append(dst, name...), 0
	case 's':
		return num(fieldInstantSeconds, 1, nil)
	case 'Q':
		if s.cal != nil {
			return strconv.AppendInt(dst, s.cal.ms, 10), 0
		}
		sec, ok1 := one(fieldInstantSeconds)
		ms, ok2 := one(fieldMilliOfSecond)
		if !ok1 || !ok2 {
			return dst, c
		}
		return strconv.AppendInt(dst, sec*1000+ms, 10), 0
	case 'B', 'b', 'h':
		v, ok := one(fieldMonthOfYear)
		if !ok {
			return dst, c
		}
		n := monthNames[v-1]
		if c != 'B' {
			n = n[:3]
		}
		return append(dst, n...), 0
	case 'A', 'a':
		v, ok := one(fieldDayOfWeek)
		if !ok {
			return dst, c
		}
		n := dayNames[v-1]
		if c == 'a' {
			n = n[:3]
		}
		return append(dst, n...), 0
	case 'C':
		return num(fieldYearOfEra, 2, func(y int64) int64 { return y / 100 })
	case 'Y':
		return num(fieldYearOfEra, 4, nil)
	case 'y':
		return num(fieldYearOfEra, 2, func(y int64) int64 { return y % 100 })
	case 'j':
		return num(fieldDayOfYear, 3, nil)
	case 'm':
		return num(fieldMonthOfYear, 2, nil)
	case 'd':
		return num(fieldDayOfMonth, 2, nil)
	case 'e':
		return num(fieldDayOfMonth, 1, nil)
	case 'R':
		if sub("H") {
			lit(':')
			sub("M")
		}
	case 'T':
		if sub("H") {
			lit(':')
			if sub("M") {
				lit(':')
				sub("S")
			}
		}
	case 'r':
		if sub("I") {
			lit(':')
			if sub("M") {
				lit(':')
				if sub("S") {
					lit(' ')
					start := len(dst)
					if sub("p") {
						fmtUpperASCII(dst[start:])
					}
				}
			}
		}
	case 'D':
		if sub("m") {
			lit('/')
			if sub("d") {
				lit('/')
				sub("y")
			}
		}
	case 'F':
		if sub("Y") {
			lit('-')
			if sub("m") {
				lit('-')
				sub("d")
			}
		}
	case 'c':
		for i, part := range []string{"a", " ", "b", " ", "d", " ", "T", " ", "Z", " ", "Y"} {
			_ = i
			if part == " " {
				lit(' ')
			} else if !sub(part) {
				break
			}
		}
	}
	return dst, bad
}

// zoneName is the text of %tZ.
func (s *timeSource) zoneName() (string, bool) {
	var zone *ZoneOffset
	switch {
	case s.cal != nil:
		zone = DefaultZone
	default:
		switch v := s.t.(type) {
		case *OffsetDateTime:
			zone = v.off
		case *ZonedDateTime:
			zone = v.zone
		default:
			return "", false
		}
	}
	if zone.isOffset() {
		return zone.ToString(), true
	}
	switch zone.GetId() {
	case "UTC", "Etc/UTC", "UCT", "Etc/UCT", "Zulu", "Etc/Zulu", "Universal", "Etc/Universal":
		return "UTC", true
	case "GMT", "Etc/GMT", "Greenwich", "Etc/Greenwich", "GMT0", "Etc/GMT0":
		return "GMT", true
	}
	panic(NewUnsupportedOperationException("jago: the display name of the time zone " + zone.GetId() + " (%tZ) comes from the JDK's time-zone names, which jago does not carry"))
}
