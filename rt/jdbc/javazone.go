// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"sync"
	"time"
)

// java.sql.Timestamp, Date and Time, and pgjdbc's reading and writing
// of them, convert between instants and wall-clock time through
// java.util.TimeZone and java.util.GregorianCalendar, which answer
// differently from Go's time package in four places (fixtures:
// jdbc/time-edges, jdbc/review-timestamps-dst-epoch-future,
// jdbc/review-localdate-pre1582):
//
//   - a wall-clock time skipped by a daylight-saving change is read as
//     if the change had not happened yet (02:30 becomes 03:30), where
//     time.Date goes back an hour;
//   - a wall-clock time that occurs twice is the later instant, the
//     one in standard time;
//   - before the zone's first recorded transition Java uses the zone's
//     present standard offset, not the local mean time Go uses;
//   - dates before 15 October 1582 are in the Julian calendar, and the
//     ten days that calendar change skipped run on from 4 October.
//
// java.time (LocalDateTime, OffsetDateTime, Instant) has none of these
// and is left to rt/java.

type javaZone struct {
	loc *time.Location
	// fixed says the zone has no transitions.
	fixed bool
	// first is the zone's first transition, in Unix seconds.
	first int64
	// raw is TimeZone.getRawOffset: the standard offset now, seconds.
	raw int
}

var javaZones sync.Map

func javaZoneOf(loc *time.Location) *javaZone {
	named := loc.String() != ""
	if named {
		if z, ok := javaZones.Load(loc); ok {
			return z.(*javaZone)
		}
	}
	z := &javaZone{loc: loc}
	probe := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).In(loc)
	_, end := probe.ZoneBounds()
	if end.IsZero() {
		z.fixed = true
		_, z.raw = probe.Zone()
	} else {
		z.first = end.Unix()
		for _, month := range []time.Month{time.January, time.July} {
			at := time.Date(2100, month, 1, 0, 0, 0, 0, time.UTC).In(loc)
			if !at.IsDST() {
				_, z.raw = at.Zone()
			}
		}
	}
	if named {
		// A fixed offset made for one value is not kept.
		javaZones.Store(loc, z)
	}
	return z
}

// positiveInfinitySecond is the Unix second of pgjdbc's +infinity
// timestamp (292278994-08-16). From that second, JDK 21's
// GregorianCalendar.getOffset returns the zone's raw offset; Go's
// Location would keep the daylight-saving rule and print 19:00 where
// Java prints 18:00. The year is past what time.Date can build, so the
// cutoff is the second itself. Fixture: jdbc/time-edges.
const positiveInfinitySecond int64 = 9223372036825200

// offsetAt is TimeZone.getOffset(instant), in seconds.
func (z *javaZone) offsetAt(unix int64) int {
	if z.fixed || unix < z.first || unix >= positiveInfinitySecond {
		return z.raw
	}
	_, off := time.Unix(unix, 0).In(z.loc).Zone()
	return off
}

// offsetByWall is ZoneInfo.getOffsetsByWall: the offset for a
// wall-clock time, given as the Unix seconds it would be in UTC. A
// transition counts as having happened once the wall clock reaches the
// time it shows just after the change.
func (z *javaZone) offsetByWall(wall int64) int {
	if z.fixed {
		return z.raw
	}
	const window = 2 * 86400
	from := wall - window
	offset := z.offsetAt(from)
	at := time.Unix(from, 0).In(z.loc)
	// Two days hold at most a few transitions; the bound also stops
	// the walk where Go's rule arithmetic stops advancing (years far
	// past 2037, jdbc/r3-binary-matrix-timestamp).
	for i := 0; i < 8; i++ {
		_, end := at.ZoneBounds()
		if end.IsZero() || end.Unix() > wall+window || !end.After(at) {
			break
		}
		_, after := end.In(z.loc).Zone()
		if wall >= end.Unix()+int64(after) {
			offset = after
		}
		at = end
	}
	return offset
}

// civil is a wall-clock reading in java.util.Date's calendar. Its
// methods are named as time.Time's, so code that prints either reads
// the same. The year is astronomical: 0 is 1 BC.
type civil struct {
	year, month, day            int
	hour, minute, second, nanos int
	offset                      int
}

func (c civil) Year() int           { return c.year }
func (c civil) Month() time.Month   { return time.Month(c.month) }
func (c civil) Day() int            { return c.day }
func (c civil) Hour() int           { return c.hour }
func (c civil) Minute() int         { return c.minute }
func (c civil) Second() int         { return c.second }
func (c civil) Nanosecond() int     { return c.nanos }
func (c civil) Zone() (string, int) { return "", c.offset }

// eraYear is the year as java.util.Date.getYear counts it (plus 1900):
// the year of the era, so 44 BC is 44.
func (c civil) eraYear() int {
	if c.year <= 0 {
		return 1 - c.year
	}
	return c.year
}

// clock is what the printing helpers need of a time.Time or a civil.
type clock interface {
	Year() int
	Month() time.Month
	Day() int
	Hour() int
	Minute() int
	Second() int
	Nanosecond() int
}

// gregorianCutoverDay is 15 October 1582 in days since 1 January 1970.
const gregorianCutoverDay = -141427

// julianDay is the day number (days since 1 January 1970) of a date in
// the Julian calendar.
func julianDay(year, month, day int) int64 {
	a := (14 - month) / 12
	y := int64(year) + 4800 - int64(a)
	m := int64(month) + 12*int64(a) - 3
	jdn := int64(day) + (153*m+2)/5 + 365*y + floorDiv(y, 4) - 32083
	return jdn - 2440588
}

// julianDate is the Julian calendar date of a day number.
func julianDate(days int64) (year, month, day int) {
	c := days + 2440588 + 32082
	d := floorDiv(4*c+3, 1461)
	e := c - floorDiv(1461*d, 4)
	m := (5*e + 2) / 153
	return int(d - 4800 + m/10), int(m + 3 - 12*(m/10)), int(e - (153*m+2)/5 + 1)
}

// inZone is an instant's wall-clock time in loc as java.util.Date has
// it.
func inZone(t time.Time, loc *time.Location) civil {
	offset := javaZoneOf(loc).offsetAt(t.Unix())
	local := t.Unix() + int64(offset)
	days := floorDiv(local, 86400)
	rest := int(local - days*86400)
	c := civil{hour: rest / 3600, minute: rest / 60 % 60, second: rest % 60, nanos: t.Nanosecond(), offset: offset}
	if days < gregorianCutoverDay {
		c.year, c.month, c.day = julianDate(days)
	} else {
		at := time.Unix(days*86400, 0).UTC()
		c.year, c.month, c.day = at.Year(), int(at.Month()), at.Day()
	}
	return c
}

// wallTime is the instant java.util.Calendar gives a wall-clock time
// in loc. It is lenient as Java's is where that matters here: a date
// in the days the calendar change skipped counts on from the Julian
// calendar, and a time of day past the end of the day rolls over.
func wallTime(year int, month time.Month, day, hour, min, sec, nsec int, loc *time.Location) time.Time {
	var days int64
	if year < 1582 || (year == 1582 && (month < time.October || (month == time.October && day < 15))) {
		days = julianDay(year, int(month), day)
	} else {
		days = floorDiv(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix(), 86400)
	}
	wall := days*86400 + int64(hour)*3600 + int64(min)*60 + int64(sec)
	offset := javaZoneOf(loc).offsetByWall(wall)
	return time.Unix(wall-int64(offset), int64(nsec)).In(time.FixedZone("", offset))
}
