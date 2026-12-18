// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"time"
)

// java.time's core types, written clean-room (🎯T36, D-time).
//
// Sources used: the java.time Javadoc (ranges, overflow and rounding
// rules, the documented text forms); the ISO 8601 proleptic Gregorian
// calendar, with the epoch-day conversion derived here from the 400-year
// cycle of 146097 days counted from 1 March; JDK 21's behaviour observed
// by running it (the time generator's traces and the timeb edge
// generator's). Not opened: any OpenJDK source, any GPL fork, and the
// previous version of this file (cut out unread). Fields, queries and
// from() are in time_fields.go; OffsetDateTime in time_offset.go;
// ZonedDateTime, region zones and Clock in zone.go; DateTimeFormatter in
// timefmt.go. The files of this family: time.go (types, units, calendar
// helpers), time_date.go (LocalDate, Period), time_clock.go (LocalTime,
// LocalDateTime), time_instant.go (ZoneOffset, Instant, Duration).

// ChronoUnit is java.time.temporal.ChronoUnit.
type ChronoUnit struct {
	Enum
	text string
	// The unit's estimated duration (getDuration).
	durSeconds int64
	durNanos   int32
}

var chronoUnits = rtEnum[ChronoUnit]("NANOS", "MICROS", "MILLIS", "SECONDS", "MINUTES", "HOURS", "HALF_DAYS", "DAYS", "WEEKS", "MONTHS", "YEARS", "DECADES", "CENTURIES", "MILLENNIA", "ERAS", "FOREVER")

var chronoUnitClass = jdkEnumClass("java.time.temporal.ChronoUnit", enumAnys(chronoUnits))

const (
	nanosPerSecond = int64(1e9)
	nanosPerMinute = 60 * nanosPerSecond
	nanosPerHour   = 3600 * nanosPerSecond
	nanosPerDay    = 86400 * nanosPerSecond
	secondsPerDay  = int64(86400)
	microsPerDay   = int64(86400_000_000)
	millisPerDay   = int64(86400_000)
	minutesPerDay  = int64(1440)
	hoursPerDay    = int64(24)
	// days0000To1970 is LocalDate's DAYS_0000_TO_1970.
	days0000To1970 = int64(146097*5) - (30*365 + 7)
	daysPerCycle   = int64(146097)
	yearMin        = -999_999_999
	yearMax        = 999_999_999
)

// The ChronoUnit constants.
var (
	ChronoUnitNanos     = chronoUnits[0]
	ChronoUnitMicros    = chronoUnits[1]
	ChronoUnitMillis    = chronoUnits[2]
	ChronoUnitSeconds   = chronoUnits[3]
	ChronoUnitMinutes   = chronoUnits[4]
	ChronoUnitHours     = chronoUnits[5]
	ChronoUnitHalfDays  = chronoUnits[6]
	ChronoUnitDays      = chronoUnits[7]
	ChronoUnitWeeks     = chronoUnits[8]
	ChronoUnitMonths    = chronoUnits[9]
	ChronoUnitYears     = chronoUnits[10]
	ChronoUnitDecades   = chronoUnits[11]
	ChronoUnitCenturies = chronoUnits[12]
	ChronoUnitMillennia = chronoUnits[13]
	ChronoUnitEras      = chronoUnits[14]
	ChronoUnitForever   = chronoUnits[15]
)

// DayOfWeek is java.time.DayOfWeek.
type DayOfWeek struct{ Enum }

var daysOfWeek = rtEnum[DayOfWeek]("MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY")

var dayOfWeekClass = jdkEnumClass("java.time.DayOfWeek", enumAnys(daysOfWeek))

// Month is java.time.Month.
type Month struct{ Enum }

var months = rtEnum[Month]("JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER")

var monthClass = jdkEnumClass("java.time.Month", enumAnys(months))

var (
	localDateClass     = jdkClass("java.time.LocalDate", KindClass)
	localTimeClass     = jdkClass("java.time.LocalTime", KindClass)
	localDateTimeClass = jdkClass("java.time.LocalDateTime", KindClass)
	instantClass       = jdkClass("java.time.Instant", KindClass)
	durationClass      = jdkClass("java.time.Duration", KindClass)
	periodClass        = jdkClass("java.time.Period", KindClass)
)

// LocalDate is java.time.LocalDate.
type LocalDate struct {
	year       int32
	month, day int32
}

// LocalDate's constants.
var (
	LocalDateEpoch = &LocalDate{1970, 1, 1}
	LocalDateMin   = &LocalDate{yearMin, 1, 1}
	LocalDateMax   = &LocalDate{yearMax, 12, 31}
)

// Period is java.time.Period.
type Period struct{ years, months, days int32 }

// PeriodZero is Period.ZERO.
var PeriodZero = &Period{}

// LocalTime is java.time.LocalTime.
type LocalTime struct {
	hour, minute, second int32
	nano                 int32
}

var (
	localMidnight = &LocalTime{}
	localNoon     = &LocalTime{hour: 12}
	// LocalTimeMax is LocalTime.MAX.
	LocalTimeMax = &LocalTime{23, 59, 59, 999999999}
)

// LocalDateTime is java.time.LocalDateTime.
type LocalDateTime struct {
	date *LocalDate
	time *LocalTime
}

// ZoneOffset is java.time.ZoneOffset: a fixed offset from UTC; with
// region set, a ZoneRegion ("UTC", "GMT+02:00", "Europe/Paris").
type ZoneOffset struct {
	seconds int32
	// region is set for a ZoneId that is a region: it prints as its ID
	// and is not equal to the plain offset.
	region string
	// loc is set for a region zone with rules (Europe/Paris): the
	// offset is then a function of the instant, and seconds is unused.
	loc *time.Location
}

var zoneUTC = &ZoneOffset{}

var (
	zoneOffsetClass = jdkClass("java.time.ZoneOffset", KindClass)
	zoneRegionClass = jdkClass("java.time.ZoneRegion", KindClass)
)

// Instant is java.time.Instant.
type Instant struct {
	seconds int64
	nanos   int32
}

var instantEpoch = &Instant{}

const (
	instantMin = -31557014167219200
	instantMax = 31556889864403199
)

// Duration is java.time.Duration.
type Duration struct {
	seconds int64
	nanos   int32
}

var durationZero = &Duration{}
