// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/bits"
)

// ChronoUnit, DayOfWeek, Month and the calendar helpers shared by the
// java.time types (🎯T36, D-time; sources in time.go).

func init() {
	// Estimated durations, from the Javadoc: a year is 365.2425 days
	// (31556952 s) and a month a twelfth of it; the time-based units
	// are exact; FOREVER is Long.MAX_VALUE seconds and 999999999 ns.
	type u struct {
		text string
		sec  int64
		ns   int32
	}
	const year = 31556952
	units := []u{
		{"Nanos", 0, 1}, {"Micros", 0, 1000}, {"Millis", 0, 1_000_000},
		{"Seconds", 1, 0}, {"Minutes", 60, 0}, {"Hours", 3600, 0},
		{"HalfDays", 43200, 0}, {"Days", 86400, 0}, {"Weeks", 7 * 86400, 0},
		{"Months", year / 12, 0}, {"Years", year, 0}, {"Decades", 10 * year, 0},
		{"Centuries", 100 * year, 0}, {"Millennia", 1000 * year, 0},
		{"Eras", 1_000_000_000 * year, 0}, {"Forever", math.MaxInt64, 999_999_999},
	}
	for i, c := range chronoUnits {
		c.text, c.durSeconds, c.durNanos = units[i].text, units[i].sec, units[i].ns
	}
}

// The ordinals of the units, for switches (a jump table, not a chain of
// comparisons with the constants).
const (
	unitNanos = iota
	unitMicros
	unitMillis
	unitSeconds
	unitMinutes
	unitHours
	unitHalfDays
	unitDays
	unitWeeks
	unitMonths
	unitYears
	unitDecades
	unitCenturies
	unitMillennia
	unitEras
	unitForever
)

// Class_ is Object.getClass.
func (u *ChronoUnit) Class_() *Class { return chronoUnitClass }

// ToString is ChronoUnit.toString: the unit's name in title case.
func (u *ChronoUnit) ToString() string { return u.text }

// ChronoUnitValues is ChronoUnit.values.
func ChronoUnitValues() []*ChronoUnit { return append([]*ChronoUnit{}, chronoUnits...) }

func (u *ChronoUnit) isTimeBased() bool { return u.ordinal < ChronoUnitDays.ordinal }
func (u *ChronoUnit) isDateBased() bool {
	return u.ordinal >= ChronoUnitDays.ordinal && u != ChronoUnitForever
}
func (u *ChronoUnit) isDurationEstimated() bool { return u.ordinal >= ChronoUnitDays.ordinal }

// durationNanos is the unit's duration in nanoseconds (time-based units).
func (u *ChronoUnit) durationNanos() int64 { return u.durSeconds*nanosPerSecond + int64(u.durNanos) }

func unsupportedUnit(u *ChronoUnit) Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Unsupported unit: "+u.text)
}

func needUnit(u *ChronoUnit) *ChronoUnit {
	if u == nil {
		nullPointer()
	}
	return u
}

//go:noinline
func nullPointer() { panic(NewNullPointerException(NullString)) }

// Between is ChronoUnit.between: a.until(b, this).
func (u *ChronoUnit) Between(a, b any) int64 { return temporalUntil(a, b, u) }

// temporalUntil is Temporal.until(Temporal, TemporalUnit) on a runtime
// temporal.
func temporalUntil(a, end any, u *ChronoUnit) int64 {
	switch x := a.(type) {
	case *LocalDate:
		return x.UntilTemporal(end, u)
	case *LocalTime:
		return x.UntilTemporal(end, u)
	case *LocalDateTime:
		return x.UntilTemporal(end, u)
	case *Instant:
		return x.UntilTemporal(end, u)
	case *OffsetDateTime:
		return x.UntilTemporal(end, u)
	case *ZonedDateTime:
		return x.UntilTemporal(end, u)
	}
	panic(NewUnsupportedOperationException("jago: Temporal.until on " + GetClass(a).GetName() + " is not modelled"))
}

// Integer helpers of the calendar.

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

// appendPad appends v in decimal, left-padded with zeros to n digits; a
// negative v keeps its sign in front.
func appendPad(b []byte, v int64, n int) []byte {
	if v < 0 {
		b = append(b, '-')
		v = -v
	}
	var tmp [20]byte
	i := len(tmp)
	for u := uint64(v); u > 0 || i == len(tmp); u /= 10 {
		i--
		tmp[i] = byte('0' + u%10)
	}
	for z := len(tmp) - i; z < n; z++ {
		b = append(b, '0')
	}
	return append(b, tmp[i:]...)
}

// pad is v in decimal, left-padded with zeros to n digits.
func pad(v int64, n int) string { return string(appendPad(nil, v, n)) }

// mulExact is Math.multiplyExact(long, long) with its message: the
// signed 128-bit product must be the sign extension of its low half.
func mulExact(a, b int64) int64 {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if int64(hi)-(a>>63&b)-(b>>63&a) != int64(lo)>>63 {
		longOverflow()
	}
	return int64(lo)
}

// longOverflow throws Math.*Exact's exception. It is a function of its
// own so that the checks around it stay small enough to be inlined.
//
//go:noinline
func longOverflow() { panic(NewArithmeticException("long overflow")) }

// subExact is Math.subtractExact(long, long) with its message.
func subExact(a, b int64) int64 {
	r := a - b
	if (a^b)&(a^r) < 0 {
		longOverflow()
	}
	return r
}

// addExact is Math.addExact(long, long) with its message.
func addExact(a, b int64) int64 {
	r := a + b
	if (a^r)&(b^r) < 0 {
		longOverflow()
	}
	return r
}

// isLeap is the proleptic Gregorian leap-year rule.
func isLeap(year int64) bool { return year&3 == 0 && (year%100 != 0 || year%400 == 0) }

// monthLength is the days in a month (1-12).
func monthLength(month int32, leap bool) int32 {
	switch month {
	case 2:
		if leap {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// daysBeforeMonth[m] is the days of a common year before month m+1.
var daysBeforeMonth = [12]int32{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}

// Both conversions count from a point a little over a billion years
// (a whole number of 400-year cycles) before 0000-03-01, so that every
// day in the range of the library, Instant.MIN included, is a
// non-negative count and plain division floors.
const (
	cycleShiftYears = 1_000_000_400
	cycleShiftDays  = cycleShiftYears / 400 * daysPerCycle
)

// The months counted from March: the day of the (March-based) year each
// starts on, and the month each day of that year is in.
var (
	marchMonthStart = [13]uint64{0, 31, 61, 92, 122, 153, 184, 214, 245, 275, 306, 337, 366}
	marchMonthOf    = func() (t [366]uint8) {
		for m := uint8(0); m < 12; m++ {
			for d := marchMonthStart[m]; d < marchMonthStart[m+1]; d++ {
				t[d] = m
			}
		}
		return
	}()
)

// isoCivilFromDays converts an epoch day to a proleptic Gregorian year,
// month and day without range checks. It counts from 1 March of year 0,
// so the leap day closes the year and each 400-year cycle is 146097
// days. The count is non-negative, so the divisions are unsigned.
func isoCivilFromDays(epochDay int64) (year int64, month, day int32) {
	z := uint64(epochDay + 719468 + cycleShiftDays) // days from the shifted 0000-03-01
	cycle := z / 146097
	dayOfCycle := z - cycle*146097
	yearOfCycle := (dayOfCycle - dayOfCycle/1460 + dayOfCycle/36524 - dayOfCycle/146096) / 365
	dayOfYear := dayOfCycle - (365*yearOfCycle + yearOfCycle/4 - yearOfCycle/100)
	mp := uint64(marchMonthOf[dayOfYear]) // month counted from March
	day = int32(dayOfYear - marchMonthStart[mp] + 1)
	year = int64(yearOfCycle+cycle*400) - cycleShiftYears
	if mp < 10 {
		month = int32(mp) + 3
	} else {
		month = int32(mp) - 9
		year++
	}
	return
}

// isoDaysFromCivil is the inverse of isoCivilFromDays: the days of the
// whole years before the March-based year, plus the day of that year.
func isoDaysFromCivil(year int64, month, day int32) int64 {
	m := uint64(month)
	if m > 2 {
		m -= 3
	} else {
		m += 9
		year--
	}
	y := uint64(year + cycleShiftYears)
	return int64(365*y+y/4-y/100+y/400+(153*m+2)/5) + int64(day) - 1 - 719468 - cycleShiftDays
}

// DayOfWeek.

// Class_ is Object.getClass.
func (d *DayOfWeek) Class_() *Class { return dayOfWeekClass }

// GetValue is DayOfWeek.getValue: 1 (Monday) to 7 (Sunday).
func (d *DayOfWeek) GetValue() int32 { return int32(d.ordinal) + 1 }

// Plus is DayOfWeek.plus.
func (d *DayOfWeek) Plus(n int64) *DayOfWeek {
	return daysOfWeek[floorMod(int64(d.ordinal)+n%7, 7)]
}

// Minus is DayOfWeek.minus.
func (d *DayOfWeek) Minus(n int64) *DayOfWeek { return d.Plus(-(n % 7)) }

// DayOfWeekOf is DayOfWeek.of(int).
func DayOfWeekOf(v int32) *DayOfWeek {
	if v < 1 || v > 7 {
		panic(NewDateTimeException("Invalid value for DayOfWeek: " + IntToString(v)))
	}
	return daysOfWeek[v-1]
}

// DayOfWeekValues is DayOfWeek.values.
func DayOfWeekValues() []*DayOfWeek { return append([]*DayOfWeek{}, daysOfWeek...) }

// DayOfWeekConst is the constant with the ordinal i.
func DayOfWeekConst(i int) *DayOfWeek { return daysOfWeek[i] }

// Month.

// Class_ is Object.getClass.
func (m *Month) Class_() *Class { return monthClass }

// GetValue is Month.getValue: 1 (January) to 12.
func (m *Month) GetValue() int32 { return int32(m.ordinal) + 1 }

// Plus is Month.plus.
func (m *Month) Plus(n int64) *Month { return months[floorMod(int64(m.ordinal)+n%12, 12)] }

// Minus is Month.minus.
func (m *Month) Minus(n int64) *Month { return m.Plus(-(n % 12)) }

// Length is Month.length.
func (m *Month) Length(leap bool) int32 { return monthLength(m.GetValue(), leap) }

// MaxLength is Month.maxLength.
func (m *Month) MaxLength() int32 { return monthLength(m.GetValue(), true) }

// FirstMonthOfQuarter is Month.firstMonthOfQuarter.
func (m *Month) FirstMonthOfQuarter() *Month { return months[m.ordinal/3*3] }

// firstDayOfYear is the day of the year of the month's first day.
func (m *Month) firstDayOfYear(leap bool) int32 {
	d := daysBeforeMonth[m.ordinal] + 1
	if leap && m.ordinal >= 2 {
		d++
	}
	return d
}

// MonthOf is Month.of(int).
func MonthOf(v int32) *Month {
	if v < 1 || v > 12 {
		panic(NewDateTimeException("Invalid value for MonthOfYear: " + IntToString(v)))
	}
	return months[v-1]
}

// MonthValues is Month.values.
func MonthValues() []*Month { return append([]*Month{}, months...) }

// MonthConst is the constant with the ordinal i.
func MonthConst(i int) *Month { return months[i] }
