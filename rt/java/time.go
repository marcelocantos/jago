// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"strconv"
	"time"
)

// java.time, ported from the JDK 21 source (read in lib/src.zip):
// LocalDate, LocalTime, LocalDateTime, Instant, Duration, Period,
// DayOfWeek, Month, ChronoUnit and ZoneOffset, with the JDK's order of
// checks, its overflow rules (Math.*Exact where the JDK uses them,
// silent long arithmetic where it does not) and its messages. Fields,
// queries and from() are in time_fields.go; OffsetDateTime in
// time_offset.go; ZonedDateTime, region zones and Clock in zone.go;
// DateTimeFormatter in timefmt.go.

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

func init() {
	texts := []string{"Nanos", "Micros", "Millis", "Seconds", "Minutes", "Hours", "HalfDays", "Days", "Weeks", "Months", "Years", "Decades", "Centuries", "Millennia", "Eras", "Forever"}
	type dur struct {
		s int64
		n int32
	}
	durs := []dur{{0, 1}, {0, 1000}, {0, 1000_000}, {1, 0}, {60, 0}, {3600, 0}, {43200, 0}, {86400, 0}, {7 * 86400, 0},
		{31556952 / 12, 0}, {31556952, 0}, {31556952 * 10, 0}, {31556952 * 100, 0}, {31556952 * 1000, 0}, {31556952 * 1000_000_000, 0}, {math.MaxInt64, 999_999_999}}
	for i, u := range chronoUnits {
		u.text, u.durSeconds, u.durNanos = texts[i], durs[i].s, durs[i].n
	}
}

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

func (u *ChronoUnit) Class_() *Class   { return chronoUnitClass }
func (u *ChronoUnit) ToString() string { return u.text }

func (u *ChronoUnit) isTimeBased() bool { return u.ordinal < ChronoUnitDays.ordinal }
func (u *ChronoUnit) isDateBased() bool {
	return u.ordinal >= ChronoUnitDays.ordinal && u != ChronoUnitForever
}
func (u *ChronoUnit) isDurationEstimated() bool { return u.ordinal >= ChronoUnitDays.ordinal }

// durationNanos is getDuration().toNanos() for the units no longer
// than a day (the callers check that first).
func (u *ChronoUnit) durationNanos() int64 { return u.durSeconds*nanosPerSecond + int64(u.durNanos) }

// ChronoUnitValues is ChronoUnit.values().
func ChronoUnitValues() []*ChronoUnit { return append([]*ChronoUnit{}, chronoUnits...) }

func unsupportedUnit(u *ChronoUnit) Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Unsupported unit: "+u.text)
}

func needUnit(u *ChronoUnit) *ChronoUnit {
	if u == nil {
		panic(NewNullPointerException("unit"))
	}
	return u
}

// Between is ChronoUnit.between(Temporal, Temporal):
// temporal1.until(temporal2, this).
func (u *ChronoUnit) Between(a, b any) int64 {
	return temporalUntil(nonNullArg(a), b, u)
}

// temporalUntil is Temporal.until(end, unit) on a runtime temporal.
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

// DayOfWeek is java.time.DayOfWeek.
type DayOfWeek struct{ Enum }

var daysOfWeek = rtEnum[DayOfWeek]("MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY")

var dayOfWeekClass = jdkEnumClass("java.time.DayOfWeek", enumAnys(daysOfWeek))

func (d *DayOfWeek) Class_() *Class  { return dayOfWeekClass }
func (d *DayOfWeek) GetValue() int32 { return d.ordinal + 1 }

// Plus is DayOfWeek.plus: (int) (days % 7).
func (d *DayOfWeek) Plus(n int64) *DayOfWeek {
	amount := int32(n % 7)
	return daysOfWeek[(d.ordinal+(amount+7))%7]
}

// Minus is DayOfWeek.minus: plus(-(days % 7)).
func (d *DayOfWeek) Minus(n int64) *DayOfWeek { return d.Plus(-(n % 7)) }

// DayOfWeekOf is DayOfWeek.of(int).
func DayOfWeekOf(v int32) *DayOfWeek {
	if v < 1 || v > 7 {
		panic(NewDateTimeException("Invalid value for DayOfWeek: " + IntToString(v)))
	}
	return daysOfWeek[v-1]
}

// DayOfWeekValues is DayOfWeek.values().
func DayOfWeekValues() []*DayOfWeek { return append([]*DayOfWeek{}, daysOfWeek...) }

// DayOfWeekConst returns a DayOfWeek constant by ordinal.
func DayOfWeekConst(i int) *DayOfWeek { return daysOfWeek[i] }

// Month is java.time.Month.
type Month struct{ Enum }

var months = rtEnum[Month]("JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER")

var monthClass = jdkEnumClass("java.time.Month", enumAnys(months))

func (m *Month) Class_() *Class  { return monthClass }
func (m *Month) GetValue() int32 { return m.ordinal + 1 }

// Plus is Month.plus: (int) (months % 12).
func (m *Month) Plus(n int64) *Month {
	amount := int32(n % 12)
	return months[(m.ordinal+(amount+12))%12]
}

// Minus is Month.minus: plus(-(months % 12)).
func (m *Month) Minus(n int64) *Month { return m.Plus(-(n % 12)) }

func (m *Month) Length(leap bool) int32 { return monthLength(m.ordinal+1, leap) }
func (m *Month) MaxLength() int32       { return monthLength(m.ordinal+1, true) }

// FirstMonthOfQuarter is Month.firstMonthOfQuarter.
func (m *Month) FirstMonthOfQuarter() *Month { return months[(m.ordinal/3)*3] }

// firstDayOfYear is Month.firstDayOfYear.
func (m *Month) firstDayOfYear(leap bool) int32 {
	l := int32(0)
	if leap {
		l = 1
	}
	switch m.ordinal + 1 {
	case 1:
		return 1
	case 2:
		return 32
	case 3:
		return 60 + l
	case 4:
		return 91 + l
	case 5:
		return 121 + l
	case 6:
		return 152 + l
	case 7:
		return 182 + l
	case 8:
		return 213 + l
	case 9:
		return 244 + l
	case 10:
		return 274 + l
	case 11:
		return 305 + l
	}
	return 335 + l
}

// MonthOf is Month.of(int).
func MonthOf(v int32) *Month {
	if v < 1 || v > 12 {
		panic(NewDateTimeException("Invalid value for MonthOfYear: " + IntToString(v)))
	}
	return months[v-1]
}

// MonthValues is Month.values().
func MonthValues() []*Month { return append([]*Month{}, months...) }

// MonthConst returns a Month constant by ordinal.
func MonthConst(i int) *Month { return months[i] }

func isLeap(year int64) bool { return year&3 == 0 && (year%100 != 0 || year%400 == 0) }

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

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 { return a - floorDiv(a, b)*b }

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

func (d *LocalDate) Class_() *Class { return localDateClass }

// LocalDate's constants.
var (
	LocalDateEpoch = &LocalDate{1970, 1, 1}
	LocalDateMin   = &LocalDate{yearMin, 1, 1}
	LocalDateMax   = &LocalDate{yearMax, 12, 31}
)

// LocalDateOf is LocalDate.of(year, month, day).
func LocalDateOf(year, month, day int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	fieldMonthOfYear.checkValidValue(int64(month))
	fieldDayOfMonth.checkValidValue(int64(day))
	return createDate(year, month, day)
}

// createDate is LocalDate.create.
func createDate(year, month, day int32) *LocalDate {
	if day > 28 && day > monthLength(month, isLeap(int64(year))) {
		if day == 29 {
			panic(NewDateTimeException("Invalid date 'February 29' as '" + IntToString(year) + "' is not a leap year"))
		}
		panic(NewDateTimeException("Invalid date '" + months[month-1].name + " " + IntToString(day) + "'"))
	}
	return &LocalDate{year, month, day}
}

// resolvePreviousValid is LocalDate.resolvePreviousValid.
func resolvePreviousValid(year, month, day int32) *LocalDate {
	switch month {
	case 2:
		day = min(day, monthLength(2, isLeap(int64(year))))
	case 4, 6, 9, 11:
		day = min(day, 30)
	}
	return &LocalDate{year, month, day}
}

// LocalDateOfMonth is LocalDate.of(year, Month, day).
func LocalDateOfMonth(year int32, month *Month, day int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	if month == nil {
		panic(NewNullPointerException("month"))
	}
	fieldDayOfMonth.checkValidValue(int64(day))
	return createDate(year, month.GetValue(), day)
}

// LocalDateOfYearDay is LocalDate.ofYearDay.
func LocalDateOfYearDay(year, dayOfYear int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	fieldDayOfYear.checkValidValue(int64(dayOfYear))
	leap := isLeap(int64(year))
	if dayOfYear == 366 && !leap {
		panic(NewDateTimeException("Invalid date 'DayOfYear 366' as '" + IntToString(year) + "' is not a leap year"))
	}
	moy := MonthOf((dayOfYear-1)/31 + 1)
	monthEnd := moy.firstDayOfYear(leap) + moy.Length(leap) - 1
	if dayOfYear > monthEnd {
		moy = moy.Plus(1)
	}
	dom := dayOfYear - moy.firstDayOfYear(leap) + 1
	return &LocalDate{year, moy.GetValue(), dom}
}

// LocalDateOfEpochDay is LocalDate.ofEpochDay.
func LocalDateOfEpochDay(epochDay int64) *LocalDate {
	fieldEpochDay.checkValidValue(epochDay)
	zeroDay := epochDay + days0000To1970
	zeroDay -= 60
	adjust := int64(0)
	if zeroDay < 0 {
		adjustCycles := (zeroDay+1)/daysPerCycle - 1
		adjust = adjustCycles * 400
		zeroDay += -adjustCycles * daysPerCycle
	}
	yearEst := (400*zeroDay + 591) / daysPerCycle
	doyEst := zeroDay - (365*yearEst + yearEst/4 - yearEst/100 + yearEst/400)
	if doyEst < 0 {
		yearEst--
		doyEst = zeroDay - (365*yearEst + yearEst/4 - yearEst/100 + yearEst/400)
	}
	yearEst += adjust
	marchDoy0 := int32(doyEst)
	marchMonth0 := (marchDoy0*5 + 2) / 153
	month := marchMonth0 + 3
	if month > 12 {
		month -= 12
	}
	dom := marchDoy0 - (marchMonth0*306+5)/10 + 1
	if marchDoy0 >= 306 {
		yearEst++
	}
	return &LocalDate{int32(yearEst), month, dom}
}

// LocalDateNow is LocalDate.now(): the default zone.
func LocalDateNow() *LocalDate {
	nondeterministic("LocalDate.now")
	return LocalDateOfEpochDay(floorDiv(time.Now().Unix()+int64(DefaultZone().offsetSecondsAt(time.Now().Unix())), secondsPerDay))
}

// ToEpochDay is LocalDate.toEpochDay.
func (d *LocalDate) ToEpochDay() int64 {
	y, m := int64(d.year), int64(d.month)
	total := 365 * y
	if y >= 0 {
		total += (y+3)/4 - (y+99)/100 + (y+399)/400
	} else {
		total -= y/-4 - y/-100 + y/-400
	}
	total += (367*m - 362) / 12
	total += int64(d.day) - 1
	if m > 2 {
		total--
		if !isLeap(y) {
			total--
		}
	}
	return total - days0000To1970
}

func (d *LocalDate) GetYear() int32           { return d.year }
func (d *LocalDate) GetMonthValue() int32     { return d.month }
func (d *LocalDate) GetMonth() *Month         { return months[d.month-1] }
func (d *LocalDate) GetDayOfMonth() int32     { return d.day }
func (d *LocalDate) IsLeapYear() bool         { return isLeap(int64(d.year)) }
func (d *LocalDate) LengthOfMonth() int32     { return monthLength(d.month, d.IsLeapYear()) }
func (d *LocalDate) GetDayOfWeek() *DayOfWeek { return daysOfWeek[floorMod(d.ToEpochDay()+3, 7)] }
func (d *LocalDate) prolepticMonth() int64    { return int64(d.year)*12 + int64(d.month) - 1 }

func (d *LocalDate) LengthOfYear() int32 {
	if d.IsLeapYear() {
		return 366
	}
	return 365
}

func (d *LocalDate) GetDayOfYear() int32 {
	return d.GetMonth().firstDayOfYear(d.IsLeapYear()) + d.day - 1
}

// PlusDays is LocalDate.plusDays.
func (d *LocalDate) PlusDays(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	dom := int64(d.day) + n
	if dom > 0 {
		if dom <= 28 {
			return &LocalDate{d.year, d.month, int32(dom)}
		} else if dom <= 59 {
			monthLen := int64(d.LengthOfMonth())
			switch {
			case dom <= monthLen:
				return &LocalDate{d.year, d.month, int32(dom)}
			case d.month < 12:
				return &LocalDate{d.year, d.month + 1, int32(dom - monthLen)}
			default:
				fieldYear.checkValidValue(int64(d.year) + 1)
				return &LocalDate{d.year + 1, 1, int32(dom - monthLen)}
			}
		}
	}
	return LocalDateOfEpochDay(MathAddExactLong(d.ToEpochDay(), n))
}

// PlusWeeks is LocalDate.plusWeeks.
func (d *LocalDate) PlusWeeks(n int64) *LocalDate { return d.PlusDays(MathMultiplyExactLong(n, 7)) }

// PlusMonths is LocalDate.plusMonths.
func (d *LocalDate) PlusMonths(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	calcMonths := int64(d.year)*12 + int64(d.month-1) + n
	newYear := fieldYear.checkValidIntValue(floorDiv(calcMonths, 12))
	newMonth := int32(floorMod(calcMonths, 12)) + 1
	return resolvePreviousValid(newYear, newMonth, d.day)
}

// PlusYears is LocalDate.plusYears.
func (d *LocalDate) PlusYears(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	newYear := fieldYear.checkValidIntValue(int64(d.year) + n)
	return resolvePreviousValid(newYear, d.month, d.day)
}

func (d *LocalDate) MinusDays(n int64) *LocalDate {
	if n == math.MinInt64 {
		return d.PlusDays(math.MaxInt64).PlusDays(1)
	}
	return d.PlusDays(-n)
}
func (d *LocalDate) MinusWeeks(n int64) *LocalDate {
	if n == math.MinInt64 {
		return d.PlusWeeks(math.MaxInt64).PlusWeeks(1)
	}
	return d.PlusWeeks(-n)
}
func (d *LocalDate) MinusMonths(n int64) *LocalDate {
	if n == math.MinInt64 {
		return d.PlusMonths(math.MaxInt64).PlusMonths(1)
	}
	return d.PlusMonths(-n)
}
func (d *LocalDate) MinusYears(n int64) *LocalDate {
	if n == math.MinInt64 {
		return d.PlusYears(math.MaxInt64).PlusYears(1)
	}
	return d.PlusYears(-n)
}

// Plus is LocalDate.plus(long, TemporalUnit).
func (d *LocalDate) Plus(n int64, u *ChronoUnit) *LocalDate {
	switch needUnit(u) {
	case ChronoUnitDays:
		return d.PlusDays(n)
	case ChronoUnitWeeks:
		return d.PlusWeeks(n)
	case ChronoUnitMonths:
		return d.PlusMonths(n)
	case ChronoUnitYears:
		return d.PlusYears(n)
	case ChronoUnitDecades:
		return d.PlusYears(MathMultiplyExactLong(n, 10))
	case ChronoUnitCenturies:
		return d.PlusYears(MathMultiplyExactLong(n, 100))
	case ChronoUnitMillennia:
		return d.PlusYears(MathMultiplyExactLong(n, 1000))
	case ChronoUnitEras:
		return d.withEra(MathAddExactLong(d.era(), n))
	}
	panic(unsupportedUnit(u))
}

func (d *LocalDate) era() int64 {
	if d.year >= 1 {
		return 1
	}
	return 0
}

// withEra is LocalDate.with(ERA, newValue).
func (d *LocalDate) withEra(v int64) *LocalDate {
	fieldEra.checkValidValue(v)
	if d.era() == v {
		return d
	}
	return d.WithYear(1 - d.year)
}

// Minus is LocalDate.minus(long, TemporalUnit).
func (d *LocalDate) Minus(n int64, u *ChronoUnit) *LocalDate {
	if n == math.MinInt64 {
		return d.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return d.Plus(-n, u)
}

// PlusPeriod is LocalDate.plus(Period).
func (d *LocalDate) PlusPeriod(p *Period) *LocalDate {
	return d.PlusMonths(p.ToTotalMonths()).PlusDays(int64(p.days))
}

// MinusPeriod is LocalDate.minus(Period).
func (d *LocalDate) MinusPeriod(p *Period) *LocalDate {
	return d.MinusMonths(p.ToTotalMonths()).MinusDays(int64(p.days))
}

// PlusAmount is LocalDate.plus(TemporalAmount).
func (d *LocalDate) PlusAmount(a any) *LocalDate {
	if p, ok := a.(*Period); ok {
		return d.PlusPeriod(p)
	}
	if a == nil {
		panic(NewNullPointerException("amountToAdd"))
	}
	return amountAddTo(a, d).(*LocalDate)
}

// MinusAmount is LocalDate.minus(TemporalAmount).
func (d *LocalDate) MinusAmount(a any) *LocalDate {
	if p, ok := a.(*Period); ok {
		return d.MinusPeriod(p)
	}
	if a == nil {
		panic(NewNullPointerException("amountToSubtract"))
	}
	return amountSubtractFrom(a, d).(*LocalDate)
}

func (d *LocalDate) WithDayOfMonth(day int32) *LocalDate {
	if d.day == day {
		return d
	}
	return LocalDateOf(d.year, d.month, day)
}

func (d *LocalDate) WithMonth(month int32) *LocalDate {
	if d.month == month {
		return d
	}
	fieldMonthOfYear.checkValidValue(int64(month))
	return resolvePreviousValid(d.year, month, d.day)
}

func (d *LocalDate) WithYear(year int32) *LocalDate {
	if d.year == year {
		return d
	}
	fieldYear.checkValidValue(int64(year))
	return resolvePreviousValid(year, d.month, d.day)
}

func (d *LocalDate) WithDayOfYear(n int32) *LocalDate {
	if d.GetDayOfYear() == n {
		return d
	}
	return LocalDateOfYearDay(d.year, n)
}

// compare is LocalDate.compareTo0.
func (d *LocalDate) compare(o *LocalDate) int32 {
	cmp := d.year - o.year
	if cmp == 0 {
		cmp = d.month - o.month
		if cmp == 0 {
			cmp = d.day - o.day
		}
	}
	return cmp
}

func (d *LocalDate) CompareTo(other any) int32 { return d.compare(needLocalDate(other)) }
func (d *LocalDate) IsBefore(o any) bool       { return d.compare(needLocalDate(o)) < 0 }
func (d *LocalDate) IsAfter(o any) bool        { return d.compare(needLocalDate(o)) > 0 }
func (d *LocalDate) IsEqual(o any) bool        { return d.compare(needLocalDate(o)) == 0 }

func needLocalDate(o any) *LocalDate {
	switch x := nonNullArg(o).(type) {
	case *LocalDate:
		return x
	}
	panic(NewUnsupportedOperationException("jago: a ChronoLocalDate other than LocalDate is not modelled"))
}

func (d *LocalDate) Equals(other any) bool {
	o, ok := other.(*LocalDate)
	return ok && d.compare(o) == 0
}

func (d *LocalDate) HashCode() int32 {
	return (d.year & -2048) ^ ((d.year << 11) + (d.month << 6) + d.day)
}

func pad(v int64, n int) string {
	s := strconv.FormatInt(v, 10)
	for len(s) < n {
		s = "0" + s
	}
	return s
}

// ToString is LocalDate.toString.
func (d *LocalDate) ToString() string {
	y := d.year
	abs := y
	if abs < 0 {
		abs = -abs
	}
	var ys string
	switch {
	case abs < 1000 && y < 0:
		ys = "-" + pad(int64(abs), 4)
	case abs < 1000:
		ys = pad(int64(y), 4)
	case y > 9999:
		ys = "+" + IntToString(y)
	default:
		ys = IntToString(y)
	}
	return ys + "-" + pad(int64(d.month), 2) + "-" + pad(int64(d.day), 2)
}

func (d *LocalDate) monthsUntil(end *LocalDate) int64 {
	packed1 := d.prolepticMonth()*32 + int64(d.day)
	packed2 := end.prolepticMonth()*32 + int64(end.day)
	return (packed2 - packed1) / 32
}

func (d *LocalDate) daysUntil(end *LocalDate) int64 { return end.ToEpochDay() - d.ToEpochDay() }

// Until is LocalDate.until(end, unit) for a LocalDate end.
func (d *LocalDate) Until(end *LocalDate, u *ChronoUnit) int64 {
	switch needUnit(u) {
	case ChronoUnitDays:
		return d.daysUntil(end)
	case ChronoUnitWeeks:
		return d.daysUntil(end) / 7
	case ChronoUnitMonths:
		return d.monthsUntil(end)
	case ChronoUnitYears:
		return d.monthsUntil(end) / 12
	case ChronoUnitDecades:
		return d.monthsUntil(end) / 120
	case ChronoUnitCenturies:
		return d.monthsUntil(end) / 1200
	case ChronoUnitMillennia:
		return d.monthsUntil(end) / 12000
	case ChronoUnitEras:
		return end.era() - d.era()
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is LocalDate.until(Temporal, TemporalUnit).
func (d *LocalDate) UntilTemporal(end any, u *ChronoUnit) int64 {
	return d.Until(localDateFrom(end), u)
}

// UntilPeriod is LocalDate.until(ChronoLocalDate): a Period.
func (d *LocalDate) UntilPeriod(endAny any) *Period {
	end := localDateFrom(endAny)
	totalMonths := end.prolepticMonth() - d.prolepticMonth()
	days := end.day - d.day
	if totalMonths > 0 && days < 0 {
		totalMonths--
		calc := d.PlusMonths(totalMonths)
		days = int32(end.ToEpochDay() - calc.ToEpochDay())
	} else if totalMonths < 0 && days > 0 {
		totalMonths++
		days -= end.LengthOfMonth()
	}
	return PeriodOf(MathToIntExact(totalMonths/12), int32(totalMonths%12), days)
}

func (d *LocalDate) AtStartOfDay() *LocalDateTime { return &LocalDateTime{d, localMidnight} }
func (d *LocalDate) AtTime(hour, minute int32) *LocalDateTime {
	return LocalDateTimeOfParts(d, LocalTimeOf(hour, minute, 0, 0))
}
func (d *LocalDate) AtTimeSeconds(hour, minute, second int32) *LocalDateTime {
	return LocalDateTimeOfParts(d, LocalTimeOf(hour, minute, second, 0))
}
func (d *LocalDate) AtLocalTime(t *LocalTime) *LocalDateTime { return LocalDateTimeOfParts(d, t) }
func (d *LocalDate) Format(f *DateTimeFormatter) string      { return needFormatter(f).Format(d) }

// DatesUntil is LocalDate.datesUntil(endExclusive).
func (d *LocalDate) DatesUntil(end *LocalDate) *Stream {
	if end == nil {
		panic(NewNullPointerException(NullString))
	}
	e, s := end.ToEpochDay(), d.ToEpochDay()
	if e < s {
		panic(NewIllegalArgumentException(end.ToString() + " < " + d.ToString()))
	}
	out := make([]any, 0, e-s)
	for i := s; i < e; i++ {
		out = append(out, LocalDateOfEpochDay(i))
	}
	return streamOfSlice(out)
}

// Period is java.time.Period.
type Period struct{ years, months, days int32 }

func (p *Period) Class_() *Class { return periodClass }

// PeriodZero is Period.ZERO.
var PeriodZero = &Period{}

func createPeriod(y, m, d int32) *Period {
	if y|m|d == 0 {
		return PeriodZero
	}
	return &Period{y, m, d}
}

// PeriodOf is Period.of(years, months, days).
func PeriodOf(y, m, d int32) *Period { return createPeriod(y, m, d) }

// PeriodOfDays is Period.ofDays.
func PeriodOfDays(d int32) *Period { return createPeriod(0, 0, d) }

// PeriodOfMonths is Period.ofMonths.
func PeriodOfMonths(m int32) *Period { return createPeriod(0, m, 0) }

// PeriodOfYears is Period.ofYears.
func PeriodOfYears(y int32) *Period { return createPeriod(y, 0, 0) }

// PeriodOfWeeks is Period.ofWeeks.
func PeriodOfWeeks(w int32) *Period { return createPeriod(0, 0, MathMultiplyExact(w, 7)) }

// PeriodBetween is Period.between(start, end): start.until(end).
func PeriodBetween(start, end *LocalDate) *Period {
	if start == nil {
		panic(NewNullPointerException(NullString))
	}
	return start.UntilPeriod(end)
}

func (p *Period) GetYears() int32  { return p.years }
func (p *Period) GetMonths() int32 { return p.months }
func (p *Period) GetDays() int32   { return p.days }
func (p *Period) IsZero() bool     { return *p == Period{} }
func (p *Period) IsNegative() bool { return p.years < 0 || p.months < 0 || p.days < 0 }
func (p *Period) ToTotalMonths() int64 {
	return int64(p.years)*12 + int64(p.months)
}
func (p *Period) Equals(o any) bool {
	q, ok := o.(*Period)
	return ok && *q == *p
}
func (p *Period) HashCode() int32 {
	return p.years + int32(uint32(p.months)<<8|uint32(p.months)>>24) + int32(uint32(p.days)<<16|uint32(p.days)>>16)
}
func (p *Period) ToString() string {
	if p.IsZero() {
		return "P0D"
	}
	s := "P"
	if p.years != 0 {
		s += IntToString(p.years) + "Y"
	}
	if p.months != 0 {
		s += IntToString(p.months) + "M"
	}
	if p.days != 0 {
		s += IntToString(p.days) + "D"
	}
	return s
}

func (p *Period) PlusYears(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(MathToIntExact(MathAddExactLong(int64(p.years), n)), p.months, p.days)
}
func (p *Period) PlusMonths(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(p.years, MathToIntExact(MathAddExactLong(int64(p.months), n)), p.days)
}
func (p *Period) PlusDays(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(p.years, p.months, MathToIntExact(MathAddExactLong(int64(p.days), n)))
}
func (p *Period) MinusYears(n int64) *Period {
	if n == math.MinInt64 {
		return p.PlusYears(math.MaxInt64).PlusYears(1)
	}
	return p.PlusYears(-n)
}
func (p *Period) MinusMonths(n int64) *Period {
	if n == math.MinInt64 {
		return p.PlusMonths(math.MaxInt64).PlusMonths(1)
	}
	return p.PlusMonths(-n)
}
func (p *Period) MinusDays(n int64) *Period {
	if n == math.MinInt64 {
		return p.PlusDays(math.MaxInt64).PlusDays(1)
	}
	return p.PlusDays(-n)
}
func (p *Period) WithYears(n int32) *Period {
	if n == p.years {
		return p
	}
	return createPeriod(n, p.months, p.days)
}
func (p *Period) WithMonths(n int32) *Period {
	if n == p.months {
		return p
	}
	return createPeriod(p.years, n, p.days)
}
func (p *Period) WithDays(n int32) *Period {
	if n == p.days {
		return p
	}
	return createPeriod(p.years, p.months, n)
}

// MultipliedBy is Period.multipliedBy.
func (p *Period) MultipliedBy(n int32) *Period {
	if p.IsZero() || n == 1 {
		return p
	}
	return createPeriod(MathMultiplyExact(p.years, n), MathMultiplyExact(p.months, n), MathMultiplyExact(p.days, n))
}

// Normalized is Period.normalized(): years and months, not days.
func (p *Period) Normalized() *Period {
	total := p.ToTotalMonths()
	splitYears := total / 12
	splitMonths := int32(total % 12)
	if splitYears == int64(p.years) && splitMonths == p.months {
		return p
	}
	return createPeriod(MathToIntExact(splitYears), splitMonths, p.days)
}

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

// LocalTimeMidnight is LocalTime.MIDNIGHT (and MIN).
func LocalTimeMidnight() *LocalTime { return localMidnight }

// LocalTimeNoon is LocalTime.NOON.
func LocalTimeNoon() *LocalTime { return localNoon }

func (t *LocalTime) Class_() *Class { return localTimeClass }

// LocalTimeOf is LocalTime.of(hour, minute, second, nano).
func LocalTimeOf(hour, minute, second, nano int32) *LocalTime {
	fieldHourOfDay.checkValidValue(int64(hour))
	fieldMinuteOfHour.checkValidValue(int64(minute))
	fieldSecondOfMinute.checkValidValue(int64(second))
	fieldNanoOfSecond.checkValidValue(int64(nano))
	return &LocalTime{hour, minute, second, nano}
}

// localTimeOfNanoOfDay is LocalTime.ofNanoOfDay.
func localTimeOfNanoOfDay(n int64) *LocalTime {
	fieldNanoOfDay.checkValidValue(n)
	h := n / nanosPerHour
	n -= h * nanosPerHour
	m := n / nanosPerMinute
	n -= m * nanosPerMinute
	s := n / nanosPerSecond
	n -= s * nanosPerSecond
	return &LocalTime{int32(h), int32(m), int32(s), int32(n)}
}

// LocalTimeOfSecondOfDay is LocalTime.ofSecondOfDay.
func LocalTimeOfSecondOfDay(s int64) *LocalTime {
	fieldSecondOfDay.checkValidValue(s)
	h := s / 3600
	s -= h * 3600
	m := s / 60
	s -= m * 60
	return &LocalTime{int32(h), int32(m), int32(s), 0}
}

func (t *LocalTime) nanoOfDay() int64 {
	return int64(t.hour)*nanosPerHour + int64(t.minute)*nanosPerMinute + int64(t.second)*nanosPerSecond + int64(t.nano)
}

func (t *LocalTime) GetHour() int32       { return t.hour }
func (t *LocalTime) GetMinute() int32     { return t.minute }
func (t *LocalTime) GetSecond() int32     { return t.second }
func (t *LocalTime) GetNano() int32       { return t.nano }
func (t *LocalTime) ToSecondOfDay() int32 { return t.hour*3600 + t.minute*60 + t.second }
func (t *LocalTime) ToNanoOfDay() int64   { return t.nanoOfDay() }

func (t *LocalTime) PlusHours(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	newHour := (int32(n%24) + t.hour + 24) % 24
	return &LocalTime{newHour, t.minute, t.second, t.nano}
}

func (t *LocalTime) PlusMinutes(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	mofd := t.hour*60 + t.minute
	newMofd := (int32(n%minutesPerDay) + mofd + int32(minutesPerDay)) % int32(minutesPerDay)
	if mofd == newMofd {
		return t
	}
	return &LocalTime{newMofd / 60, newMofd % 60, t.second, t.nano}
}

func (t *LocalTime) PlusSeconds(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	sofd := t.ToSecondOfDay()
	newSofd := (int32(n%secondsPerDay) + sofd + int32(secondsPerDay)) % int32(secondsPerDay)
	if sofd == newSofd {
		return t
	}
	return &LocalTime{newSofd / 3600, (newSofd / 60) % 60, newSofd % 60, t.nano}
}

func (t *LocalTime) PlusNanos(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	nofd := t.nanoOfDay()
	newNofd := ((n % nanosPerDay) + nofd + nanosPerDay) % nanosPerDay
	if nofd == newNofd {
		return t
	}
	return &LocalTime{int32(newNofd / nanosPerHour), int32((newNofd / nanosPerMinute) % 60), int32((newNofd / nanosPerSecond) % 60), int32(newNofd % nanosPerSecond)}
}

func (t *LocalTime) MinusHours(n int64) *LocalTime   { return t.PlusHours(-(n % 24)) }
func (t *LocalTime) MinusMinutes(n int64) *LocalTime { return t.PlusMinutes(-(n % minutesPerDay)) }
func (t *LocalTime) MinusSeconds(n int64) *LocalTime { return t.PlusSeconds(-(n % secondsPerDay)) }
func (t *LocalTime) MinusNanos(n int64) *LocalTime   { return t.PlusNanos(-(n % nanosPerDay)) }

// Plus is LocalTime.plus(long, TemporalUnit).
func (t *LocalTime) Plus(n int64, u *ChronoUnit) *LocalTime {
	switch needUnit(u) {
	case ChronoUnitNanos:
		return t.PlusNanos(n)
	case ChronoUnitMicros:
		return t.PlusNanos((n % microsPerDay) * 1000)
	case ChronoUnitMillis:
		return t.PlusNanos((n % millisPerDay) * 1000_000)
	case ChronoUnitSeconds:
		return t.PlusSeconds(n)
	case ChronoUnitMinutes:
		return t.PlusMinutes(n)
	case ChronoUnitHours:
		return t.PlusHours(n)
	case ChronoUnitHalfDays:
		return t.PlusHours((n % 2) * 12)
	}
	panic(unsupportedUnit(u))
}

// Minus is LocalTime.minus(long, TemporalUnit).
func (t *LocalTime) Minus(n int64, u *ChronoUnit) *LocalTime {
	if n == math.MinInt64 {
		return t.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return t.Plus(-n, u)
}

func (t *LocalTime) WithHour(h int32) *LocalTime {
	if t.hour == h {
		return t
	}
	fieldHourOfDay.checkValidValue(int64(h))
	return &LocalTime{h, t.minute, t.second, t.nano}
}
func (t *LocalTime) WithMinute(m int32) *LocalTime {
	if t.minute == m {
		return t
	}
	fieldMinuteOfHour.checkValidValue(int64(m))
	return &LocalTime{t.hour, m, t.second, t.nano}
}
func (t *LocalTime) WithSecond(s int32) *LocalTime {
	if t.second == s {
		return t
	}
	fieldSecondOfMinute.checkValidValue(int64(s))
	return &LocalTime{t.hour, t.minute, s, t.nano}
}
func (t *LocalTime) WithNano(n int32) *LocalTime {
	if t.nano == n {
		return t
	}
	fieldNanoOfSecond.checkValidValue(int64(n))
	return &LocalTime{t.hour, t.minute, t.second, n}
}

// compare is LocalTime.compareTo.
func (t *LocalTime) compare(o *LocalTime) int32 {
	cmp := IntCompare(t.hour, o.hour)
	if cmp == 0 {
		cmp = IntCompare(t.minute, o.minute)
		if cmp == 0 {
			cmp = IntCompare(t.second, o.second)
			if cmp == 0 {
				cmp = IntCompare(t.nano, o.nano)
			}
		}
	}
	return cmp
}
func (t *LocalTime) CompareTo(other any) int32  { return t.compare(nonNullArg(other).(*LocalTime)) }
func (t *LocalTime) IsBefore(o *LocalTime) bool { return t.compare(nonNullLT(o)) < 0 }
func (t *LocalTime) IsAfter(o *LocalTime) bool  { return t.compare(nonNullLT(o)) > 0 }
func (t *LocalTime) Equals(other any) bool {
	o, ok := other.(*LocalTime)
	return ok && *o == *t
}
func (t *LocalTime) HashCode() int32 { return LongHashCode(t.nanoOfDay()) }

func nonNullLT(o *LocalTime) *LocalTime {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return o
}

// ToString is LocalTime.toString.
func (t *LocalTime) ToString() string {
	s := pad(int64(t.hour), 2) + ":" + pad(int64(t.minute), 2)
	if t.second > 0 || t.nano > 0 {
		s += ":" + pad(int64(t.second), 2)
		if t.nano > 0 {
			s += "." + fraction(t.nano)
		}
	}
	return s
}

// fraction prints nanoseconds in 3, 6 or 9 digits, as LocalTime does.
func fraction(nano int32) string {
	switch {
	case nano%1000000 == 0:
		return pad(int64(nano/1000000), 3)
	case nano%1000 == 0:
		return pad(int64(nano/1000), 6)
	}
	return pad(int64(nano), 9)
}

// truncationNanos is the unit's length for truncatedTo, with the JDK's
// checks.
func truncationNanos(u *ChronoUnit) int64 {
	if needUnit(u).durSeconds > secondsPerDay {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit is too large to be used for truncation"))
	}
	dur := u.durationNanos()
	if nanosPerDay%dur != 0 {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit must divide into a standard day without remainder"))
	}
	return dur
}

// TruncatedTo is LocalTime.truncatedTo.
func (t *LocalTime) TruncatedTo(u *ChronoUnit) *LocalTime {
	if u == ChronoUnitNanos {
		return t
	}
	dur := truncationNanos(u)
	return localTimeOfNanoOfDay(t.nanoOfDay() / dur * dur)
}

// Until is LocalTime.until(end, unit) for a LocalTime end.
func (t *LocalTime) Until(end *LocalTime, u *ChronoUnit) int64 {
	n := end.nanoOfDay() - t.nanoOfDay()
	switch needUnit(u) {
	case ChronoUnitNanos:
		return n
	case ChronoUnitMicros:
		return n / 1000
	case ChronoUnitMillis:
		return n / 1000_000
	case ChronoUnitSeconds:
		return n / nanosPerSecond
	case ChronoUnitMinutes:
		return n / nanosPerMinute
	case ChronoUnitHours:
		return n / nanosPerHour
	case ChronoUnitHalfDays:
		return n / (12 * nanosPerHour)
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is LocalTime.until(Temporal, TemporalUnit).
func (t *LocalTime) UntilTemporal(end any, u *ChronoUnit) int64 {
	return t.Until(localTimeFrom(end), u)
}

func (t *LocalTime) Format(f *DateTimeFormatter) string { return needFormatter(f).Format(t) }

// LocalDateTime is java.time.LocalDateTime.
type LocalDateTime struct {
	date *LocalDate
	time *LocalTime
}

func (d *LocalDateTime) Class_() *Class { return localDateTimeClass }

// LocalDateTimeOf is LocalDateTime.of(y, M, d, h, m, s, n).
func LocalDateTimeOf(year, month, day, hour, minute, second, nano int32) *LocalDateTime {
	return &LocalDateTime{LocalDateOf(year, month, day), LocalTimeOf(hour, minute, second, nano)}
}

// LocalDateTimeOfParts is LocalDateTime.of(LocalDate, LocalTime).
func LocalDateTimeOfParts(d *LocalDate, t *LocalTime) *LocalDateTime {
	if d == nil {
		panic(NewNullPointerException("date"))
	}
	if t == nil {
		panic(NewNullPointerException("time"))
	}
	return &LocalDateTime{d, t}
}

// LocalDateTimeOfEpochSecond is LocalDateTime.ofEpochSecond(second,
// nano, offset).
func LocalDateTimeOfEpochSecond(sec int64, nano int32, off *ZoneOffset) *LocalDateTime {
	needOffset(off)
	fieldNanoOfSecond.checkValidValue(int64(nano))
	local := sec + int64(off.seconds)
	return &LocalDateTime{LocalDateOfEpochDay(floorDiv(local, secondsPerDay)), localTimeOfNanoOfDay(floorMod(local, secondsPerDay)*nanosPerSecond + int64(nano))}
}

// LocalDateTimeOfInstant is LocalDateTime.ofInstant(instant, zone).
func LocalDateTimeOfInstant(i *Instant, zone *ZoneOffset) *LocalDateTime {
	if i == nil {
		panic(NewNullPointerException("instant"))
	}
	if zone == nil {
		panic(NewNullPointerException("zone"))
	}
	return LocalDateTimeOfEpochSecond(i.seconds, i.nanos, zone.offsetAt(i.seconds))
}

// LocalDateTimeNow is LocalDateTime.now(): the default zone.
func LocalDateTimeNow() *LocalDateTime {
	return LocalDateTimeOfInstant(InstantNow(), DefaultZone())
}

func (d *LocalDateTime) ToLocalDate() *LocalDate  { return d.date }
func (d *LocalDateTime) ToLocalTime() *LocalTime  { return d.time }
func (d *LocalDateTime) GetYear() int32           { return d.date.year }
func (d *LocalDateTime) GetMonthValue() int32     { return d.date.month }
func (d *LocalDateTime) GetMonth() *Month         { return d.date.GetMonth() }
func (d *LocalDateTime) GetDayOfMonth() int32     { return d.date.day }
func (d *LocalDateTime) GetDayOfWeek() *DayOfWeek { return d.date.GetDayOfWeek() }
func (d *LocalDateTime) GetDayOfYear() int32      { return d.date.GetDayOfYear() }
func (d *LocalDateTime) GetHour() int32           { return d.time.hour }
func (d *LocalDateTime) GetMinute() int32         { return d.time.minute }
func (d *LocalDateTime) GetSecond() int32         { return d.time.second }
func (d *LocalDateTime) GetNano() int32           { return d.time.nano }

func (d *LocalDateTime) with(date *LocalDate, t *LocalTime) *LocalDateTime {
	if d.date == date && d.time == t {
		return d
	}
	return &LocalDateTime{date, t}
}

// plusWithOverflow is LocalDateTime.plusWithOverflow.
func (d *LocalDateTime) plusWithOverflow(newDate *LocalDate, hours, minutes, seconds, nanos int64, sign int64) *LocalDateTime {
	if hours|minutes|seconds|nanos == 0 {
		return d.with(newDate, d.time)
	}
	totDays := nanos/nanosPerDay + seconds/secondsPerDay + minutes/minutesPerDay + hours/hoursPerDay
	totDays *= sign
	totNanos := nanos%nanosPerDay + (seconds%secondsPerDay)*nanosPerSecond + (minutes%minutesPerDay)*nanosPerMinute + (hours%hoursPerDay)*nanosPerHour
	curNoD := d.time.nanoOfDay()
	totNanos = totNanos*sign + curNoD
	totDays += floorDiv(totNanos, nanosPerDay)
	newNoD := floorMod(totNanos, nanosPerDay)
	newTime := d.time
	if newNoD != curNoD {
		newTime = localTimeOfNanoOfDay(newNoD)
	}
	return d.with(newDate.PlusDays(totDays), newTime)
}

func (d *LocalDateTime) PlusDays(n int64) *LocalDateTime  { return d.with(d.date.PlusDays(n), d.time) }
func (d *LocalDateTime) PlusWeeks(n int64) *LocalDateTime { return d.with(d.date.PlusWeeks(n), d.time) }
func (d *LocalDateTime) PlusMonths(n int64) *LocalDateTime {
	return d.with(d.date.PlusMonths(n), d.time)
}
func (d *LocalDateTime) PlusYears(n int64) *LocalDateTime { return d.with(d.date.PlusYears(n), d.time) }
func (d *LocalDateTime) PlusHours(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, n, 0, 0, 0, 1)
}
func (d *LocalDateTime) PlusMinutes(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, n, 0, 0, 1)
}
func (d *LocalDateTime) PlusSeconds(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, 0, n, 0, 1)
}
func (d *LocalDateTime) PlusNanos(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, 0, 0, n, 1)
}
func (d *LocalDateTime) MinusDays(n int64) *LocalDateTime {
	if n == math.MinInt64 {
		return d.PlusDays(math.MaxInt64).PlusDays(1)
	}
	return d.PlusDays(-n)
}
func (d *LocalDateTime) MinusWeeks(n int64) *LocalDateTime {
	if n == math.MinInt64 {
		return d.PlusWeeks(math.MaxInt64).PlusWeeks(1)
	}
	return d.PlusWeeks(-n)
}
func (d *LocalDateTime) MinusMonths(n int64) *LocalDateTime {
	if n == math.MinInt64 {
		return d.PlusMonths(math.MaxInt64).PlusMonths(1)
	}
	return d.PlusMonths(-n)
}
func (d *LocalDateTime) MinusYears(n int64) *LocalDateTime {
	if n == math.MinInt64 {
		return d.PlusYears(math.MaxInt64).PlusYears(1)
	}
	return d.PlusYears(-n)
}
func (d *LocalDateTime) MinusHours(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, n, 0, 0, 0, -1)
}
func (d *LocalDateTime) MinusMinutes(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, n, 0, 0, -1)
}
func (d *LocalDateTime) MinusSeconds(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, 0, n, 0, -1)
}
func (d *LocalDateTime) MinusNanos(n int64) *LocalDateTime {
	return d.plusWithOverflow(d.date, 0, 0, 0, n, -1)
}

// Plus is LocalDateTime.plus(long, TemporalUnit).
func (d *LocalDateTime) Plus(n int64, u *ChronoUnit) *LocalDateTime {
	switch needUnit(u) {
	case ChronoUnitNanos:
		return d.PlusNanos(n)
	case ChronoUnitMicros:
		return d.PlusDays(n / microsPerDay).PlusNanos((n % microsPerDay) * 1000)
	case ChronoUnitMillis:
		return d.PlusDays(n / millisPerDay).PlusNanos((n % millisPerDay) * 1000_000)
	case ChronoUnitSeconds:
		return d.PlusSeconds(n)
	case ChronoUnitMinutes:
		return d.PlusMinutes(n)
	case ChronoUnitHours:
		return d.PlusHours(n)
	case ChronoUnitHalfDays:
		return d.PlusDays(n / 256).PlusHours((n % 256) * 12)
	}
	return d.with(d.date.Plus(n, u), d.time)
}

// Minus is LocalDateTime.minus(long, TemporalUnit).
func (d *LocalDateTime) Minus(n int64, u *ChronoUnit) *LocalDateTime {
	if n == math.MinInt64 {
		return d.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return d.Plus(-n, u)
}

// PlusDuration is LocalDateTime.plus(Duration): Duration.addTo.
func (d *LocalDateTime) PlusDuration(x *Duration) *LocalDateTime {
	return amountAddTo(x, d).(*LocalDateTime)
}

// MinusDuration is LocalDateTime.minus(Duration).
func (d *LocalDateTime) MinusDuration(x *Duration) *LocalDateTime {
	return amountSubtractFrom(x, d).(*LocalDateTime)
}

func (d *LocalDateTime) WithHour(h int32) *LocalDateTime { return d.with(d.date, d.time.WithHour(h)) }
func (d *LocalDateTime) WithMinute(m int32) *LocalDateTime {
	return d.with(d.date, d.time.WithMinute(m))
}
func (d *LocalDateTime) WithSecond(s int32) *LocalDateTime {
	return d.with(d.date, d.time.WithSecond(s))
}
func (d *LocalDateTime) WithNano(n int32) *LocalDateTime { return d.with(d.date, d.time.WithNano(n)) }
func (d *LocalDateTime) WithDayOfMonth(v int32) *LocalDateTime {
	return d.with(d.date.WithDayOfMonth(v), d.time)
}
func (d *LocalDateTime) WithMonth(v int32) *LocalDateTime { return d.with(d.date.WithMonth(v), d.time) }
func (d *LocalDateTime) WithYear(v int32) *LocalDateTime  { return d.with(d.date.WithYear(v), d.time) }

// TruncatedTo is LocalDateTime.truncatedTo.
func (d *LocalDateTime) TruncatedTo(u *ChronoUnit) *LocalDateTime {
	return d.with(d.date, d.time.TruncatedTo(u))
}

// compare is LocalDateTime.compareTo0.
func (d *LocalDateTime) compare(o *LocalDateTime) int32 {
	cmp := d.date.compare(o.date)
	if cmp == 0 {
		cmp = d.time.compare(o.time)
	}
	return cmp
}
func (d *LocalDateTime) CompareTo(other any) int32 { return d.compare(needLocalDateTime(other)) }
func (d *LocalDateTime) IsBefore(o any) bool       { return d.compare(needLocalDateTime(o)) < 0 }
func (d *LocalDateTime) IsAfter(o any) bool        { return d.compare(needLocalDateTime(o)) > 0 }
func (d *LocalDateTime) IsEqual(o any) bool        { return d.compare(needLocalDateTime(o)) == 0 }

func needLocalDateTime(o any) *LocalDateTime {
	switch x := nonNullArg(o).(type) {
	case *LocalDateTime:
		return x
	}
	panic(NewUnsupportedOperationException("jago: a ChronoLocalDateTime other than LocalDateTime is not modelled"))
}

func (d *LocalDateTime) Equals(other any) bool {
	o, ok := other.(*LocalDateTime)
	return ok && *o.date == *d.date && *o.time == *d.time
}
func (d *LocalDateTime) HashCode() int32  { return d.date.HashCode() ^ d.time.HashCode() }
func (d *LocalDateTime) ToString() string { return d.date.ToString() + "T" + d.time.ToString() }

// ToEpochSecond is LocalDateTime.toEpochSecond(ZoneOffset).
func (d *LocalDateTime) ToEpochSecond(off *ZoneOffset) int64 {
	needOffset(off)
	return d.date.ToEpochDay()*secondsPerDay + int64(d.time.ToSecondOfDay()) - int64(off.seconds)
}

// ToInstant is LocalDateTime.toInstant(ZoneOffset).
func (d *LocalDateTime) ToInstant(off *ZoneOffset) *Instant {
	return InstantOfEpochSecondNanos(d.ToEpochSecond(off), int64(d.time.nano))
}

// Until is LocalDateTime.until(end, unit) for a LocalDateTime end.
func (d *LocalDateTime) Until(end *LocalDateTime, u *ChronoUnit) int64 {
	if needUnit(u).isTimeBased() {
		amount := d.date.daysUntil(end.date)
		if amount == 0 {
			return d.time.Until(end.time, u)
		}
		timePart := end.time.nanoOfDay() - d.time.nanoOfDay()
		if amount > 0 {
			amount--
			timePart += nanosPerDay
		} else {
			amount++
			timePart -= nanosPerDay
		}
		switch u {
		case ChronoUnitNanos:
			amount = MathMultiplyExactLong(amount, nanosPerDay)
		case ChronoUnitMicros:
			amount = MathMultiplyExactLong(amount, microsPerDay)
			timePart /= 1000
		case ChronoUnitMillis:
			amount = MathMultiplyExactLong(amount, millisPerDay)
			timePart /= 1_000_000
		case ChronoUnitSeconds:
			amount = MathMultiplyExactLong(amount, secondsPerDay)
			timePart /= nanosPerSecond
		case ChronoUnitMinutes:
			amount = MathMultiplyExactLong(amount, minutesPerDay)
			timePart /= nanosPerMinute
		case ChronoUnitHours:
			amount = MathMultiplyExactLong(amount, hoursPerDay)
			timePart /= nanosPerHour
		case ChronoUnitHalfDays:
			amount = MathMultiplyExactLong(amount, 2)
			timePart /= nanosPerHour * 12
		}
		return MathAddExactLong(amount, timePart)
	}
	endDate := end.date
	if endDate.compare(d.date) > 0 && end.time.compare(d.time) < 0 {
		endDate = endDate.MinusDays(1)
	} else if endDate.compare(d.date) < 0 && end.time.compare(d.time) > 0 {
		endDate = endDate.PlusDays(1)
	}
	return d.date.Until(endDate, u)
}

// UntilTemporal is LocalDateTime.until(Temporal, TemporalUnit).
func (d *LocalDateTime) UntilTemporal(end any, u *ChronoUnit) int64 {
	return d.Until(localDateTimeFrom(end), u)
}

func (d *LocalDateTime) Format(f *DateTimeFormatter) string { return needFormatter(f).Format(d) }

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

// ZoneOffsetUTC is ZoneOffset.UTC.
func ZoneOffsetUTC() *ZoneOffset { return zoneUTC }

// ZoneOffsetOfHours is ZoneOffset.ofHours.
func ZoneOffsetOfHours(h int32) *ZoneOffset { return zoneOffsetOfHMS(h, 0, 0) }

// ZoneOffsetOfHoursMinutes is ZoneOffset.ofHoursMinutes.
func ZoneOffsetOfHoursMinutes(h, m int32) *ZoneOffset { return zoneOffsetOfHMS(h, m, 0) }

// zoneOffsetOfHMS is ZoneOffset.ofHoursMinutesSeconds.
func zoneOffsetOfHMS(hours, minutes, seconds int32) *ZoneOffset {
	bad := func(msg string) { panic(NewDateTimeException(msg)) }
	if hours < -18 || hours > 18 {
		bad("Zone offset hours not in valid range: value " + IntToString(hours) + " is not in the range -18 to 18")
	}
	switch {
	case hours > 0:
		if minutes < 0 || seconds < 0 {
			bad("Zone offset minutes and seconds must be positive because hours is positive")
		}
	case hours < 0:
		if minutes > 0 || seconds > 0 {
			bad("Zone offset minutes and seconds must be negative because hours is negative")
		}
	case minutes > 0 && seconds < 0 || minutes < 0 && seconds > 0:
		bad("Zone offset minutes and seconds must have the same sign")
	}
	if minutes < -59 || minutes > 59 {
		bad("Zone offset minutes not in valid range: value " + IntToString(minutes) + " is not in the range -59 to 59")
	}
	if seconds < -59 || seconds > 59 {
		bad("Zone offset seconds not in valid range: value " + IntToString(seconds) + " is not in the range -59 to 59")
	}
	if (hours == 18 || hours == -18) && minutes|seconds != 0 {
		bad("Zone offset not in valid range: -18:00 to +18:00")
	}
	return ZoneOffsetOfTotalSeconds(hours*3600 + minutes*60 + seconds)
}

// ZoneOffsetOfTotalSeconds is ZoneOffset.ofTotalSeconds.
func ZoneOffsetOfTotalSeconds(s int32) *ZoneOffset {
	if s < -18*3600 || s > 18*3600 {
		panic(NewDateTimeException("Zone offset not in valid range: -18:00 to +18:00"))
	}
	if s == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: s}
}

func needOffset(o *ZoneOffset) *ZoneOffset {
	if o == nil {
		panic(NewNullPointerException("offset"))
	}
	return o
}

var (
	zoneOffsetClass = jdkClass("java.time.ZoneOffset", KindClass)
	zoneRegionClass = jdkClass("java.time.ZoneRegion", KindClass)
)

// Class_ is ZoneOffset for an offset and ZoneRegion for a region id.
func (o *ZoneOffset) Class_() *Class {
	if o.region != "" {
		return zoneRegionClass
	}
	return zoneOffsetClass
}

// isOffset is `zone instanceof ZoneOffset`.
func (o *ZoneOffset) isOffset() bool { return o.region == "" }

// plain is the offset of a fixed zone as a ZoneOffset.
func (o *ZoneOffset) plain() *ZoneOffset {
	if o.region == "" {
		return o
	}
	if o.seconds == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: o.seconds}
}

func (o *ZoneOffset) GetTotalSeconds() int32 { return o.seconds }
func (o *ZoneOffset) GetId() string          { return o.ToString() }
func (o *ZoneOffset) Equals(x any) bool {
	p, ok := x.(*ZoneOffset)
	return ok && p.region == o.region && (o.region != "" || p.seconds == o.seconds)
}
func (o *ZoneOffset) HashCode() int32 {
	if o.region != "" {
		return StringHashCode(o.region)
	}
	return o.seconds
}
func (o *ZoneOffset) ToString() string {
	if o.region != "" {
		return o.region
	}
	if o.seconds == 0 {
		return "Z"
	}
	abs := o.seconds
	sign := "+"
	if abs < 0 {
		sign, abs = "-", -abs
	}
	s := sign + pad(int64(abs/3600), 2) + ":" + pad(int64(abs/60%60), 2)
	if abs%60 != 0 {
		s += ":" + pad(int64(abs%60), 2)
	}
	return s
}

// Instant is java.time.Instant.
type Instant struct {
	seconds int64
	nanos   int32
}

var instantEpoch = &Instant{}

// InstantEpoch is Instant.EPOCH.
func InstantEpoch() *Instant { return instantEpoch }

func (i *Instant) Class_() *Class { return instantClass }

const (
	instantMin = -31557014167219200
	instantMax = 31556889864403199
)

// createInstant is Instant.create.
func createInstant(sec int64, nano int32) *Instant {
	if sec|int64(nano) == 0 {
		return instantEpoch
	}
	if sec < instantMin || sec > instantMax {
		panic(NewDateTimeException("Instant exceeds minimum or maximum instant"))
	}
	return &Instant{sec, nano}
}

// InstantOfEpochSecond is Instant.ofEpochSecond(long).
func InstantOfEpochSecond(sec int64) *Instant { return createInstant(sec, 0) }

// InstantOfEpochSecondNanos is Instant.ofEpochSecond(long, long).
func InstantOfEpochSecondNanos(sec, adj int64) *Instant {
	secs := MathAddExactLong(sec, floorDiv(adj, nanosPerSecond))
	return createInstant(secs, int32(floorMod(adj, nanosPerSecond)))
}

// InstantOfEpochMilli is Instant.ofEpochMilli.
func InstantOfEpochMilli(ms int64) *Instant {
	return createInstant(floorDiv(ms, 1000), int32(floorMod(ms, 1000))*1000_000)
}

// InstantNow is Instant.now().
func InstantNow() *Instant {
	nondeterministic("the system clock (Instant.now)")
	now := time.Now()
	return &Instant{now.Unix(), int32(now.Nanosecond())}
}

func (i *Instant) GetEpochSecond() int64 { return i.seconds }
func (i *Instant) GetNano() int32        { return i.nanos }

func (i *Instant) ToEpochMilli() int64 {
	if i.seconds < 0 && i.nanos > 0 {
		return MathAddExactLong(MathMultiplyExactLong(i.seconds+1, 1000), int64(i.nanos/1000000)-1000)
	}
	return MathAddExactLong(MathMultiplyExactLong(i.seconds, 1000), int64(i.nanos/1000000))
}

func (i *Instant) PlusSeconds(n int64) *Instant {
	if n == 0 {
		return i
	}
	return createInstant(MathAddExactLong(i.seconds, n), i.nanos)
}
func (i *Instant) PlusMillis(n int64) *Instant { return i.plus(n/1000, (n%1000)*1000_000) }
func (i *Instant) PlusNanos(n int64) *Instant  { return i.plus(0, n) }

func (i *Instant) plus(secondsToAdd, nanosToAdd int64) *Instant {
	if secondsToAdd|nanosToAdd == 0 {
		return i
	}
	epochSec := MathAddExactLong(i.seconds, secondsToAdd)
	epochSec = MathAddExactLong(epochSec, nanosToAdd/nanosPerSecond)
	nanosToAdd %= nanosPerSecond
	return InstantOfEpochSecondNanos(epochSec, int64(i.nanos)+nanosToAdd)
}

func (i *Instant) MinusSeconds(n int64) *Instant {
	if n == math.MinInt64 {
		return i.PlusSeconds(math.MaxInt64).PlusSeconds(1)
	}
	return i.PlusSeconds(-n)
}
func (i *Instant) MinusMillis(n int64) *Instant {
	if n == math.MinInt64 {
		return i.PlusMillis(math.MaxInt64).PlusMillis(1)
	}
	return i.PlusMillis(-n)
}
func (i *Instant) MinusNanos(n int64) *Instant {
	if n == math.MinInt64 {
		return i.PlusNanos(math.MaxInt64).PlusNanos(1)
	}
	return i.PlusNanos(-n)
}

// PlusDuration is Instant.plus(Duration): Duration.addTo.
func (i *Instant) PlusDuration(d *Duration) *Instant { return amountAddTo(d, i).(*Instant) }

// MinusDuration is Instant.minus(Duration).
func (i *Instant) MinusDuration(d *Duration) *Instant { return amountSubtractFrom(d, i).(*Instant) }

// Plus is Instant.plus(long, TemporalUnit).
func (i *Instant) Plus(n int64, u *ChronoUnit) *Instant {
	switch needUnit(u) {
	case ChronoUnitNanos:
		return i.PlusNanos(n)
	case ChronoUnitMicros:
		return i.plus(n/1000_000, (n%1000_000)*1000)
	case ChronoUnitMillis:
		return i.PlusMillis(n)
	case ChronoUnitSeconds:
		return i.PlusSeconds(n)
	case ChronoUnitMinutes:
		return i.PlusSeconds(MathMultiplyExactLong(n, 60))
	case ChronoUnitHours:
		return i.PlusSeconds(MathMultiplyExactLong(n, 3600))
	case ChronoUnitHalfDays:
		return i.PlusSeconds(MathMultiplyExactLong(n, secondsPerDay/2))
	case ChronoUnitDays:
		return i.PlusSeconds(MathMultiplyExactLong(n, secondsPerDay))
	}
	panic(unsupportedUnit(u))
}

// Minus is Instant.minus(long, TemporalUnit).
func (i *Instant) Minus(n int64, u *ChronoUnit) *Instant {
	if n == math.MinInt64 {
		return i.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return i.Plus(-n, u)
}

// Until is Instant.until(end, unit) for an Instant end.
func (i *Instant) Until(end *Instant, u *ChronoUnit) int64 {
	switch needUnit(u) {
	case ChronoUnitNanos:
		secsDiff := MathSubtractExactLong(end.seconds, i.seconds)
		return MathAddExactLong(MathMultiplyExactLong(secsDiff, nanosPerSecond), int64(end.nanos-i.nanos))
	case ChronoUnitMicros:
		return i.subUntil(end, 1000_000, 1_000)
	case ChronoUnitMillis:
		return i.subUntil(end, 1000, 1_000_000)
	case ChronoUnitSeconds:
		return i.secondsUntil(end)
	case ChronoUnitMinutes:
		return i.secondsUntil(end) / 60
	case ChronoUnitHours:
		return i.secondsUntil(end) / 3600
	case ChronoUnitHalfDays:
		return i.secondsUntil(end) / (12 * 3600)
	case ChronoUnitDays:
		return i.secondsUntil(end) / secondsPerDay
	}
	panic(unsupportedUnit(u))
}

// subUntil is Instant.microsUntil and millisUntil.
func (i *Instant) subUntil(end *Instant, perSecond int64, nanosPer int32) int64 {
	diff := MathMultiplyExactLong(end.seconds-i.seconds, perSecond)
	nanosDiff := end.nanos - i.nanos
	switch {
	case diff > 0 && nanosDiff < 0:
		return (diff - perSecond) + int64((nanosDiff+1_000_000_000)/nanosPer)
	case diff < 0 && nanosDiff > 0:
		return (diff + perSecond) + int64((nanosDiff-1_000_000_000)/nanosPer)
	}
	return MathAddExactLong(diff, int64(nanosDiff/nanosPer))
}

func (i *Instant) secondsUntil(end *Instant) int64 {
	secsDiff := MathSubtractExactLong(end.seconds, i.seconds)
	nanosDiff := end.nanos - i.nanos
	if secsDiff > 0 && nanosDiff < 0 {
		secsDiff--
	} else if secsDiff < 0 && nanosDiff > 0 {
		secsDiff++
	}
	return secsDiff
}

// UntilTemporal is Instant.until(Temporal, TemporalUnit).
func (i *Instant) UntilTemporal(end any, u *ChronoUnit) int64 {
	return i.Until(instantFrom(end), u)
}

// compare is Instant.compareTo.
func (i *Instant) compare(o *Instant) int32 {
	if c := LongCompare(i.seconds, o.seconds); c != 0 {
		return c
	}
	return i.nanos - o.nanos
}
func (i *Instant) CompareTo(other any) int32 { return i.compare(nonNullArg(other).(*Instant)) }
func (i *Instant) IsBefore(o *Instant) bool  { return i.compare(nonNullInstant(o)) < 0 }
func (i *Instant) IsAfter(o *Instant) bool   { return i.compare(nonNullInstant(o)) > 0 }
func (i *Instant) Equals(other any) bool {
	o, ok := other.(*Instant)
	return ok && *o == *i
}
func (i *Instant) HashCode() int32 { return LongHashCode(i.seconds) + 51*i.nanos }

func nonNullInstant(o *Instant) *Instant {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return o
}

// TruncatedTo is Instant.truncatedTo.
func (i *Instant) TruncatedTo(u *ChronoUnit) *Instant {
	if u == ChronoUnitNanos {
		return i
	}
	dur := truncationNanos(u)
	nod := (i.seconds%secondsPerDay)*nanosPerSecond + int64(i.nanos)
	result := floorDiv(nod, dur) * dur
	return i.PlusNanos(result - nod)
}

// ToString is Instant.toString: DateTimeFormatter.ISO_INSTANT.
func (i *Instant) ToString() string { return fromUnits(isoInstantPrint(nil, i.seconds, i.nanos)) }

// Duration is java.time.Duration.
type Duration struct {
	seconds int64
	nanos   int32
}

var durationZero = &Duration{}

// DurationZero is Duration.ZERO.
func DurationZero() *Duration { return durationZero }

func (d *Duration) Class_() *Class { return durationClass }

// createDuration is Duration.create(long, int).
func createDuration(sec int64, nanos int32) *Duration {
	if sec|int64(nanos) == 0 {
		return durationZero
	}
	return &Duration{sec, nanos}
}

// newDuration is Duration.ofSeconds(long, long).
func newDuration(sec, nano int64) *Duration { return DurationOfSecondsNanos(sec, nano) }

func DurationOfDays(n int64) *Duration {
	return createDuration(MathMultiplyExactLong(n, secondsPerDay), 0)
}
func DurationOfHours(n int64) *Duration   { return createDuration(MathMultiplyExactLong(n, 3600), 0) }
func DurationOfMinutes(n int64) *Duration { return createDuration(MathMultiplyExactLong(n, 60), 0) }
func DurationOfSeconds(n int64) *Duration { return createDuration(n, 0) }
func DurationOfSecondsNanos(n, adj int64) *Duration {
	secs := MathAddExactLong(n, floorDiv(adj, nanosPerSecond))
	return createDuration(secs, int32(floorMod(adj, nanosPerSecond)))
}
func DurationOfMillis(n int64) *Duration {
	secs := n / 1000
	mos := int32(n % 1000)
	if mos < 0 {
		mos += 1000
		secs--
	}
	return createDuration(secs, mos*1000_000)
}
func DurationOfNanos(n int64) *Duration {
	secs := n / nanosPerSecond
	nos := int32(n % nanosPerSecond)
	if nos < 0 {
		nos += int32(nanosPerSecond)
		secs--
	}
	return createDuration(secs, nos)
}

// DurationOf is Duration.of(long, TemporalUnit): ZERO.plus(n, unit).
func DurationOf(n int64, u *ChronoUnit) *Duration { return durationZero.PlusUnit(n, u) }

// PlusUnit is Duration.plus(long, TemporalUnit).
func (d *Duration) PlusUnit(n int64, u *ChronoUnit) *Duration {
	if u == nil {
		panic(NewNullPointerException("unit"))
	}
	if u == ChronoUnitDays {
		return d.plus(MathMultiplyExactLong(n, secondsPerDay), 0)
	}
	if u.isDurationEstimated() {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit must not have an estimated duration"))
	}
	if n == 0 {
		return d
	}
	switch u {
	case ChronoUnitNanos:
		return d.PlusNanos(n)
	case ChronoUnitMicros:
		return d.PlusSeconds((n / (1000_000 * 1000)) * 1000).PlusNanos((n % (1000_000 * 1000)) * 1000)
	case ChronoUnitMillis:
		return d.PlusMillis(n)
	case ChronoUnitSeconds:
		return d.PlusSeconds(n)
	}
	return d.PlusSeconds(MathMultiplyExactLong(u.durSeconds, n))
}

// DurationBetween is Duration.between(Temporal, Temporal).
func DurationBetween(a, b any) (out *Duration) {
	start := nonNullArg(a)
	func() {
		defer func() {
			if r := recover(); r != nil {
				t := Caught(r)
				if t == nil {
					panic(r)
				}
				_, isDT := t.Self().(interface{ As_DateTimeException() *DateTimeException })
				_, isArith := t.Self().(interface{ As_ArithmeticException() *ArithmeticException })
				if !isDT && !isArith {
					panic(r)
				}
				out = nil
			}
		}()
		out = DurationOfNanos(temporalUntil(start, b, ChronoUnitNanos))
	}()
	if out != nil {
		return out
	}
	secs := temporalUntil(start, b, ChronoUnitSeconds)
	var nanos int64
	func() {
		defer func() {
			if r := recover(); r != nil {
				t := Caught(r)
				if t == nil {
					panic(r)
				}
				if _, isDT := t.Self().(interface{ As_DateTimeException() *DateTimeException }); !isDT {
					panic(r)
				}
				nanos = 0
			}
		}()
		nanos = temporalGetLong(b, fieldNanoOfSecond) - temporalGetLong(start, fieldNanoOfSecond)
		if secs > 0 && nanos < 0 {
			secs++
		} else if secs < 0 && nanos > 0 {
			secs--
		}
	}()
	return DurationOfSecondsNanos(secs, nanos)
}

func (d *Duration) GetSeconds() int64 { return d.seconds }
func (d *Duration) ToSeconds() int64  { return d.seconds }
func (d *Duration) GetNano() int32    { return d.nanos }
func (d *Duration) ToDays() int64     { return d.seconds / 86400 }
func (d *Duration) ToHours() int64    { return d.seconds / 3600 }
func (d *Duration) ToMinutes() int64  { return d.seconds / 60 }
func (d *Duration) ToMillis() int64 {
	sec, nano := d.seconds, int64(d.nanos)
	if sec < 0 {
		sec++
		nano -= nanosPerSecond
	}
	return MathAddExactLong(MathMultiplyExactLong(sec, 1000), nano/1000000)
}
func (d *Duration) ToNanos() int64 {
	sec, nano := d.seconds, int64(d.nanos)
	if sec < 0 {
		sec++
		nano -= nanosPerSecond
	}
	return MathAddExactLong(MathMultiplyExactLong(sec, nanosPerSecond), nano)
}
func (d *Duration) ToHoursPart() int32   { return int32(d.ToHours() % 24) }
func (d *Duration) ToMinutesPart() int32 { return int32(d.ToMinutes() % 60) }
func (d *Duration) ToSecondsPart() int32 { return int32(d.seconds % 60) }
func (d *Duration) ToMillisPart() int32  { return d.nanos / 1000000 }
func (d *Duration) IsZero() bool         { return d.seconds == 0 && d.nanos == 0 }
func (d *Duration) IsNegative() bool     { return d.seconds < 0 }

// plus is Duration.plus(long, long).
func (d *Duration) plus(secondsToAdd, nanosToAdd int64) *Duration {
	if secondsToAdd|nanosToAdd == 0 {
		return d
	}
	epochSec := MathAddExactLong(d.seconds, secondsToAdd)
	epochSec = MathAddExactLong(epochSec, nanosToAdd/nanosPerSecond)
	nanosToAdd %= nanosPerSecond
	return DurationOfSecondsNanos(epochSec, int64(d.nanos)+nanosToAdd)
}

func (d *Duration) Plus(o *Duration) *Duration {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return d.plus(o.seconds, int64(o.nanos))
}
func (d *Duration) Minus(o *Duration) *Duration {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	if o.seconds == math.MinInt64 {
		return d.plus(math.MaxInt64, -int64(o.nanos)).plus(1, 0)
	}
	return d.plus(-o.seconds, -int64(o.nanos))
}
func (d *Duration) PlusDays(n int64) *Duration {
	return d.plus(MathMultiplyExactLong(n, secondsPerDay), 0)
}
func (d *Duration) PlusHours(n int64) *Duration   { return d.plus(MathMultiplyExactLong(n, 3600), 0) }
func (d *Duration) PlusMinutes(n int64) *Duration { return d.plus(MathMultiplyExactLong(n, 60), 0) }
func (d *Duration) PlusSeconds(n int64) *Duration { return d.plus(n, 0) }
func (d *Duration) PlusMillis(n int64) *Duration  { return d.plus(n/1000, (n%1000)*1000_000) }
func (d *Duration) PlusNanos(n int64) *Duration   { return d.plus(0, n) }
func (d *Duration) MinusDays(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusDays(math.MaxInt64).PlusDays(1)
	}
	return d.PlusDays(-n)
}
func (d *Duration) MinusHours(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusHours(math.MaxInt64).PlusHours(1)
	}
	return d.PlusHours(-n)
}
func (d *Duration) MinusMinutes(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusMinutes(math.MaxInt64).PlusMinutes(1)
	}
	return d.PlusMinutes(-n)
}
func (d *Duration) MinusSeconds(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusSeconds(math.MaxInt64).PlusSeconds(1)
	}
	return d.PlusSeconds(-n)
}
func (d *Duration) MinusMillis(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusMillis(math.MaxInt64).PlusMillis(1)
	}
	return d.PlusMillis(-n)
}
func (d *Duration) MinusNanos(n int64) *Duration {
	if n == math.MinInt64 {
		return d.PlusNanos(math.MaxInt64).PlusNanos(1)
	}
	return d.PlusNanos(-n)
}
func (d *Duration) Negated() *Duration { return d.MultipliedBy(-1) }
func (d *Duration) Abs() *Duration {
	if d.IsNegative() {
		return d.Negated()
	}
	return d
}

func bigNanos(sec int64, nano int32) *big.Int {
	t := new(big.Int).Mul(big.NewInt(sec), big.NewInt(nanosPerSecond))
	return t.Add(t, big.NewInt(int64(nano)))
}

// durationOfBigNanos is Duration.create(BigDecimal) on a whole number
// of nanoseconds.
func durationOfBigNanos(t *big.Int) *Duration {
	q, r := new(big.Int).QuoRem(t, big.NewInt(nanosPerSecond), new(big.Int))
	if q.BitLen() > 63 {
		panic(NewArithmeticException("Exceeds capacity of Duration: " + t.String()))
	}
	return DurationOfSecondsNanos(q.Int64(), r.Int64())
}

// MultipliedBy is Duration.multipliedBy.
func (d *Duration) MultipliedBy(n int64) *Duration {
	switch n {
	case 0:
		return durationZero
	case 1:
		return d
	}
	total := bigNanos(d.seconds, d.nanos)
	return durationOfBigNanos(total.Mul(total, big.NewInt(n)))
}

// DividedBy is Duration.dividedBy(long): rounded toward zero.
func (d *Duration) DividedBy(n int64) *Duration {
	if n == 0 {
		panic(NewArithmeticException("Cannot divide by zero"))
	}
	if n == 1 {
		return d
	}
	total := bigNanos(d.seconds, d.nanos)
	return durationOfBigNanos(total.Quo(total, big.NewInt(n)))
}

func (d *Duration) compare(o *Duration) int32 {
	if c := LongCompare(d.seconds, o.seconds); c != 0 {
		return c
	}
	return d.nanos - o.nanos
}
func (d *Duration) CompareTo(other any) int32 { return d.compare(nonNullArg(other).(*Duration)) }
func (d *Duration) Equals(other any) bool {
	o, ok := other.(*Duration)
	return ok && *o == *d
}
func (d *Duration) HashCode() int32 { return LongHashCode(d.seconds) + 51*d.nanos }

// ToString is Duration.toString: PTnHnMn.nS.
func (d *Duration) ToString() string {
	if d.IsZero() {
		return "PT0S"
	}
	eff := d.seconds
	if d.seconds < 0 && d.nanos > 0 {
		eff++
	}
	hours := eff / 3600
	minutes := int32(eff % 3600 / 60)
	secs := int32(eff % 60)
	b := []byte("PT")
	if hours != 0 {
		b = append(b, strconv.FormatInt(hours, 10)+"H"...)
	}
	if minutes != 0 {
		b = append(b, IntToString(minutes)+"M"...)
	}
	if secs == 0 && d.nanos == 0 && len(b) > 2 {
		return string(b)
	}
	if d.seconds < 0 && d.nanos > 0 && secs == 0 {
		b = append(b, "-0"...)
	} else {
		b = append(b, IntToString(secs)...)
	}
	if d.nanos > 0 {
		pos := len(b)
		if d.seconds < 0 {
			b = append(b, strconv.FormatInt(2*nanosPerSecond-int64(d.nanos), 10)...)
		} else {
			b = append(b, strconv.FormatInt(int64(d.nanos)+nanosPerSecond, 10)...)
		}
		for b[len(b)-1] == '0' {
			b = b[:len(b)-1]
		}
		b[pos] = '.'
	}
	b = append(b, 'S')
	return string(b)
}
