// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"strconv"
	"time"
)

// LocalDate and Period (🎯T36, D-time; sources in time.go).

// Class_ is Object.getClass.
func (d *LocalDate) Class_() *Class { return localDateClass }

// createDate is a LocalDate for fields known to be valid.
func createDate(year, month, day int32) *LocalDate { return &LocalDate{year, month, day} }

// LocalDateOf is LocalDate.of(int, int, int): the fields are checked in
// the order year, month, day, then the day against the month.
func LocalDateOf(year, month, day int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	fieldMonthOfYear.checkValidValue(int64(month))
	fieldDayOfMonth.checkValidValue(int64(day))
	if day > 28 && day > monthLength(month, isLeap(int64(year))) {
		if day == 29 {
			panic(NewDateTimeException("Invalid date 'February 29' as '" + IntToString(year) + "' is not a leap year"))
		}
		panic(NewDateTimeException("Invalid date '" + months[month-1].name + " " + IntToString(day) + "'"))
	}
	return createDate(year, month, day)
}

// resolvePreviousValid is the date in the month nearest the day, never
// past the month's last day.
func resolvePreviousValid(year, month, day int32) *LocalDate {
	if day > 28 {
		if last := monthLength(month, isLeap(int64(year))); day > last {
			day = last
		}
	}
	return createDate(year, month, day)
}

// LocalDateOfMonth is LocalDate.of(int, Month, int).
func LocalDateOfMonth(year int32, month *Month, day int32) *LocalDate {
	if month == nil {
		panic(NewNullPointerException("month"))
	}
	return LocalDateOf(year, month.GetValue(), day)
}

// LocalDateOfYearDay is LocalDate.ofYearDay.
func LocalDateOfYearDay(year, dayOfYear int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	fieldDayOfYear.checkValidValue(int64(dayOfYear))
	leap := isLeap(int64(year))
	if dayOfYear == 366 && !leap {
		panic(NewDateTimeException("Invalid date 'DayOfYear 366' as '" + IntToString(year) + "' is not a leap year"))
	}
	m := int32(1)
	for m < 12 && dayOfYear >= months[m].firstDayOfYear(leap) {
		m++
	}
	return createDate(year, m, dayOfYear-months[m-1].firstDayOfYear(leap)+1)
}

// The epoch days of LocalDate.MIN and LocalDate.MAX.
const (
	minEpochDay = -365243219162
	maxEpochDay = 365241780471
)

// LocalDateOfEpochDay is LocalDate.ofEpochDay.
func LocalDateOfEpochDay(epochDay int64) *LocalDate {
	if epochDay < minEpochDay || epochDay > maxEpochDay {
		fieldEpochDay.checkValidValue(epochDay)
	}
	// isoCivilFromDays, written out (it is the hottest path of the type).
	z := uint64(epochDay + 719468 + cycleShiftDays)
	cycle := z / 146097
	dayOfCycle := z - cycle*146097
	yearOfCycle := (dayOfCycle - dayOfCycle/1460 + dayOfCycle/36524 - dayOfCycle/146096) / 365
	dayOfYear := dayOfCycle - (365*yearOfCycle + yearOfCycle/4 - yearOfCycle/100)
	mp := uint64(marchMonthOf[dayOfYear])
	day := int32(dayOfYear - marchMonthStart[mp] + 1)
	year := int32(int64(yearOfCycle+cycle*400) - cycleShiftYears)
	if mp < 10 {
		return &LocalDate{year, int32(mp) + 3, day}
	}
	return &LocalDate{year + 1, int32(mp) - 9, day}
}

// LocalDateNow is LocalDate.now(): today in the default zone.
func LocalDateNow() *LocalDate {
	now := time.Now().Unix()
	return LocalDateOfEpochDay(floorDiv(now+int64(DefaultZone.offsetSecondsAt(now)), secondsPerDay))
}

// ToEpochDay is LocalDate.toEpochDay.
func (d *LocalDate) ToEpochDay() int64 { return isoDaysFromCivil(int64(d.year), d.month, d.day) }

// GetYear is LocalDate.getYear.
func (d *LocalDate) GetYear() int32 { return d.year }

// GetMonthValue is LocalDate.getMonthValue.
func (d *LocalDate) GetMonthValue() int32 { return d.month }

// GetMonth is LocalDate.getMonth.
func (d *LocalDate) GetMonth() *Month { return months[d.month-1] }

// GetDayOfMonth is LocalDate.getDayOfMonth.
func (d *LocalDate) GetDayOfMonth() int32 { return d.day }

// IsLeapYear is LocalDate.isLeapYear.
func (d *LocalDate) IsLeapYear() bool { return isLeap(int64(d.year)) }

// LengthOfMonth is LocalDate.lengthOfMonth.
func (d *LocalDate) LengthOfMonth() int32 { return monthLength(d.month, d.IsLeapYear()) }

// LengthOfYear is LocalDate.lengthOfYear.
func (d *LocalDate) LengthOfYear() int32 {
	if d.IsLeapYear() {
		return 366
	}
	return 365
}

// GetDayOfWeek is LocalDate.getDayOfWeek: 1970-01-01 was a Thursday.
func (d *LocalDate) GetDayOfWeek() *DayOfWeek {
	return daysOfWeek[floorMod(d.ToEpochDay()+3, 7)]
}

// GetDayOfYear is LocalDate.getDayOfYear.
func (d *LocalDate) GetDayOfYear() int32 {
	return months[d.month-1].firstDayOfYear(d.IsLeapYear()) + d.day - 1
}

// prolepticMonth counts months from year 0, January.
func (d *LocalDate) prolepticMonth() int64 { return int64(d.year)*12 + int64(d.month) - 1 }

// era is 1 for CE, 0 for BCE.
func (d *LocalDate) era() int64 {
	if d.year >= 1 {
		return 1
	}
	return 0
}

// withEra is with(ERA, v): the same date-of-year in the other era.
func (d *LocalDate) withEra(v int64) *LocalDate {
	fieldEra.checkValidValue(v)
	if v == d.era() {
		return d
	}
	return d.WithYear(1 - d.year)
}

// PlusDays is LocalDate.plusDays: the epoch day moves by exactly n; a
// move that stays within the month or into the adjacent one is checked
// against the year range, any other against the epoch-day range.
func (d *LocalDate) PlusDays(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	dom := int64(d.day) + n
	if dom > 0 && dom <= 59 {
		last := int64(d.LengthOfMonth())
		switch {
		case dom <= last:
			return createDate(d.year, d.month, int32(dom))
		case d.month < 12:
			return createDate(d.year, d.month+1, int32(dom-last))
		}
		fieldYear.checkValidValue(int64(d.year) + 1)
		return createDate(d.year+1, 1, int32(dom-last))
	}
	return LocalDateOfEpochDay(addExact(d.ToEpochDay(), n))
}

// PlusWeeks is LocalDate.plusWeeks.
func (d *LocalDate) PlusWeeks(n int64) *LocalDate { return d.PlusDays(mulExact(n, 7)) }

// PlusMonths is LocalDate.plusMonths: the day is clamped to the last
// of the resulting month; the month count wraps silently on overflow.
func (d *LocalDate) PlusMonths(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	total := d.prolepticMonth() + n
	y := fieldYear.checkValidIntValue(floorDiv(total, 12))
	return resolvePreviousValid(y, int32(floorMod(total, 12))+1, d.day)
}

// PlusYears is LocalDate.plusYears.
func (d *LocalDate) PlusYears(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	y := fieldYear.checkValidIntValue(int64(d.year) + n)
	return resolvePreviousValid(y, d.month, d.day)
}

// minusVia subtracts n with plus; Long.MIN_VALUE, which has no negation,
// goes as MAX_VALUE then 1.
func minusVia[T any](n int64, plus func(T, int64) T, x T) T {
	if n == math.MinInt64 {
		return plus(plus(x, math.MaxInt64), 1)
	}
	return plus(x, -n)
}

// MinusDays is LocalDate.minusDays.
func (d *LocalDate) MinusDays(n int64) *LocalDate {
	return minusVia(n, (*LocalDate).PlusDays, d)
}

// MinusWeeks is LocalDate.minusWeeks.
func (d *LocalDate) MinusWeeks(n int64) *LocalDate {
	return minusVia(n, (*LocalDate).PlusWeeks, d)
}

// MinusMonths is LocalDate.minusMonths.
func (d *LocalDate) MinusMonths(n int64) *LocalDate {
	return minusVia(n, (*LocalDate).PlusMonths, d)
}

// MinusYears is LocalDate.minusYears.
func (d *LocalDate) MinusYears(n int64) *LocalDate {
	return minusVia(n, (*LocalDate).PlusYears, d)
}

// Plus is LocalDate.plus(long, TemporalUnit).
func (d *LocalDate) Plus(n int64, u *ChronoUnit) *LocalDate {
	switch needUnit(u).ordinal {
	case unitDays:
		return d.PlusDays(n)
	case unitWeeks:
		return d.PlusWeeks(n)
	case unitMonths:
		return d.PlusMonths(n)
	case unitYears:
		return d.PlusYears(n)
	case unitDecades:
		return d.PlusYears(mulExact(n, 10))
	case unitCenturies:
		return d.PlusYears(mulExact(n, 100))
	case unitMillennia:
		return d.PlusYears(mulExact(n, 1000))
	case unitEras:
		return d.withEra(addExact(d.era(), n))
	}
	panic(unsupportedUnit(u))
}

// Minus is LocalDate.minus(long, TemporalUnit).
func (d *LocalDate) Minus(n int64, u *ChronoUnit) *LocalDate {
	if n == math.MinInt64 {
		return d.Plus(math.MaxInt64, u).Plus(1, u)
	}
	return d.Plus(-n, u)
}

// PlusPeriod is LocalDate.plus(Period): the total months, then the days.
func (d *LocalDate) PlusPeriod(p *Period) *LocalDate {
	if p == nil {
		panic(NewNullPointerException(NullString))
	}
	return d.PlusMonths(p.ToTotalMonths()).PlusDays(int64(p.days))
}

// MinusPeriod is LocalDate.minus(Period).
func (d *LocalDate) MinusPeriod(p *Period) *LocalDate {
	if p == nil {
		panic(NewNullPointerException(NullString))
	}
	return d.MinusMonths(p.ToTotalMonths()).MinusDays(int64(p.days))
}

// PlusAmount is LocalDate.plus(TemporalAmount).
func (d *LocalDate) PlusAmount(a any) *LocalDate {
	if p, ok := a.(*Period); ok {
		return d.PlusPeriod(p)
	}
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountAddTo(a, d).(*LocalDate)
}

// MinusAmount is LocalDate.minus(TemporalAmount).
func (d *LocalDate) MinusAmount(a any) *LocalDate {
	if p, ok := a.(*Period); ok {
		return d.MinusPeriod(p)
	}
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountSubtractFrom(a, d).(*LocalDate)
}

// WithDayOfMonth is LocalDate.withDayOfMonth.
func (d *LocalDate) WithDayOfMonth(day int32) *LocalDate {
	if d.day == day {
		return d
	}
	return LocalDateOf(d.year, d.month, day)
}

// WithMonth is LocalDate.withMonth: the day is clamped.
func (d *LocalDate) WithMonth(month int32) *LocalDate {
	fieldMonthOfYear.checkValidValue(int64(month))
	return resolvePreviousValid(d.year, month, d.day)
}

// WithYear is LocalDate.withYear: the day is clamped.
func (d *LocalDate) WithYear(year int32) *LocalDate {
	fieldYear.checkValidValue(int64(year))
	return resolvePreviousValid(year, d.month, d.day)
}

// WithDayOfYear is LocalDate.withDayOfYear.
func (d *LocalDate) WithDayOfYear(n int32) *LocalDate {
	if d.GetDayOfYear() == n {
		return d
	}
	return LocalDateOfYearDay(d.year, n)
}

// compare orders by year, then month, then day, as the differences.
func (d *LocalDate) compare(o *LocalDate) int32 {
	if c := d.year - o.year; c != 0 {
		return c
	}
	if c := d.month - o.month; c != 0 {
		return c
	}
	return d.day - o.day
}

func needLocalDate(o any) *LocalDate {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return o.(*LocalDate)
}

// CompareTo is LocalDate.compareTo.
func (d *LocalDate) CompareTo(other any) int32 { return d.compare(needLocalDate(other)) }

// IsBefore is LocalDate.isBefore.
func (d *LocalDate) IsBefore(o any) bool { return d.compare(needLocalDate(o)) < 0 }

// IsAfter is LocalDate.isAfter.
func (d *LocalDate) IsAfter(o any) bool { return d.compare(needLocalDate(o)) > 0 }

// IsEqual is LocalDate.isEqual.
func (d *LocalDate) IsEqual(o any) bool { return d.compare(needLocalDate(o)) == 0 }

// Equals is LocalDate.equals.
func (d *LocalDate) Equals(other any) bool {
	o, ok := other.(*LocalDate)
	return ok && (d == o || d.compare(o) == 0)
}

// HashCode is LocalDate.hashCode.
func (d *LocalDate) HashCode() int32 {
	return int32(uint32(d.year)&0xFFFFF800) ^ (d.year<<11 + d.month<<6 + d.day)
}

// appendYear appends the year as the ISO text form has it: at least
// four digits, a minus sign when negative, a plus sign past 9999.
func appendYear(b []byte, year int64) []byte {
	if year > 9999 {
		b = append(b, '+')
	}
	return appendPad(b, year, 4)
}

// appendDate appends uuuu-MM-dd.
func appendDate(b []byte, year int64, month, day int32) []byte {
	b = appendYear(b, year)
	b = append(b, '-')
	b = appendPad(b, int64(month), 2)
	b = append(b, '-')
	return appendPad(b, int64(day), 2)
}

// ToString is LocalDate.toString: uuuu-MM-dd.
func (d *LocalDate) ToString() string {
	var buf [16]byte
	return string(appendDate(buf[:0], int64(d.year), d.month, d.day))
}

// monthsUntil is the whole months from d to end: the month difference,
// less one when the end's day-of-month has not reached d's.
func (d *LocalDate) monthsUntil(end *LocalDate) int64 {
	m := end.prolepticMonth() - d.prolepticMonth()
	if m > 0 && end.day < d.day {
		m--
	} else if m < 0 && end.day > d.day {
		m++
	}
	return m
}

func (d *LocalDate) daysUntil(end *LocalDate) int64 { return end.ToEpochDay() - d.ToEpochDay() }

// Until is LocalDate.until(end, unit) for a LocalDate end.
func (d *LocalDate) Until(end *LocalDate, u *ChronoUnit) int64 {
	switch needUnit(u).ordinal {
	case unitDays:
		return d.daysUntil(end)
	case unitWeeks:
		return d.daysUntil(end) / 7
	case unitMonths:
		return d.monthsUntil(end)
	case unitYears:
		return d.monthsUntil(end) / 12
	case unitDecades:
		return d.monthsUntil(end) / 120
	case unitCenturies:
		return d.monthsUntil(end) / 1200
	case unitMillennia:
		return d.monthsUntil(end) / 12000
	case unitEras:
		return end.era() - d.era()
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is LocalDate.until(Temporal, TemporalUnit).
func (d *LocalDate) UntilTemporal(end any, u *ChronoUnit) int64 {
	return d.Until(localDateFrom(end), u)
}

// UntilPeriod is LocalDate.until(ChronoLocalDate): years, months and
// days, the months being those that fit before the end.
func (d *LocalDate) UntilPeriod(endAny any) *Period {
	end := localDateFrom(endAny)
	total := end.prolepticMonth() - d.prolepticMonth()
	days := int64(end.day - d.day)
	if total > 0 && days < 0 {
		total--
		days = end.ToEpochDay() - d.PlusMonths(total).ToEpochDay()
	} else if total < 0 && days > 0 {
		total++
		days -= int64(end.LengthOfMonth())
	}
	return PeriodOf(int32(total/12), int32(total%12), int32(days))
}

// AtStartOfDay is LocalDate.atStartOfDay.
func (d *LocalDate) AtStartOfDay() *LocalDateTime { return &LocalDateTime{d, localMidnight} }

// AtTime is LocalDate.atTime(int, int).
func (d *LocalDate) AtTime(hour, minute int32) *LocalDateTime {
	return &LocalDateTime{d, LocalTimeOf(hour, minute, 0, 0)}
}

// AtTimeSeconds is LocalDate.atTime(int, int, int).
func (d *LocalDate) AtTimeSeconds(hour, minute, second int32) *LocalDateTime {
	return &LocalDateTime{d, LocalTimeOf(hour, minute, second, 0)}
}

// AtLocalTime is LocalDate.atTime(LocalTime).
func (d *LocalDate) AtLocalTime(t *LocalTime) *LocalDateTime {
	if t == nil {
		panic(NewNullPointerException(NullString))
	}
	return &LocalDateTime{d, t}
}

// Format is LocalDate.format.
func (d *LocalDate) Format(f *DateTimeFormatter) string {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f.Format(d)
}

// DatesUntil is LocalDate.datesUntil: the dates from d up to, not
// including, end.
func (d *LocalDate) DatesUntil(end *LocalDate) *Stream {
	if end == nil {
		panic(NewNullPointerException("endExclusive"))
	}
	from, to := d.ToEpochDay(), end.ToEpochDay()
	if to < from {
		panic(NewIllegalArgumentException(end.ToString() + " < " + d.ToString()))
	}
	next := from
	return newStream(func() (any, bool) {
		if next >= to {
			return nil, false
		}
		next++
		return LocalDateOfEpochDay(next - 1), true
	}, to-from)
}

// Period.

// Class_ is Object.getClass.
func (p *Period) Class_() *Class { return periodClass }

func createPeriod(y, m, d int32) *Period {
	if y == 0 && m == 0 && d == 0 {
		return PeriodZero
	}
	return &Period{y, m, d}
}

// PeriodOf is Period.of.
func PeriodOf(y, m, d int32) *Period { return createPeriod(y, m, d) }

// PeriodOfDays is Period.ofDays.
func PeriodOfDays(d int32) *Period { return createPeriod(0, 0, d) }

// PeriodOfMonths is Period.ofMonths.
func PeriodOfMonths(m int32) *Period { return createPeriod(0, m, 0) }

// PeriodOfYears is Period.ofYears.
func PeriodOfYears(y int32) *Period { return createPeriod(y, 0, 0) }

// PeriodOfWeeks is Period.ofWeeks.
func PeriodOfWeeks(w int32) *Period { return createPeriod(0, 0, MathMultiplyExact(w, 7)) }

// PeriodBetween is Period.between.
func PeriodBetween(start, end *LocalDate) *Period {
	if start == nil {
		panic(NewNullPointerException(NullString))
	}
	return start.UntilPeriod(end)
}

// GetYears is Period.getYears.
func (p *Period) GetYears() int32 { return p.years }

// GetMonths is Period.getMonths.
func (p *Period) GetMonths() int32 { return p.months }

// GetDays is Period.getDays.
func (p *Period) GetDays() int32 { return p.days }

// IsZero is Period.isZero.
func (p *Period) IsZero() bool { return p.years == 0 && p.months == 0 && p.days == 0 }

// IsNegative is Period.isNegative.
func (p *Period) IsNegative() bool { return p.years < 0 || p.months < 0 || p.days < 0 }

// ToTotalMonths is Period.toTotalMonths.
func (p *Period) ToTotalMonths() int64 { return int64(p.years)*12 + int64(p.months) }

// Equals is Period.equals.
func (p *Period) Equals(o any) bool {
	q, ok := o.(*Period)
	return ok && *p == *q
}

func rotl32(v int32, n uint) int32 { return int32(uint32(v)<<n | uint32(v)>>(32-n)) }

// HashCode is Period.hashCode.
func (p *Period) HashCode() int32 { return p.years + rotl32(p.months, 8) + rotl32(p.days, 16) }

// ToString is Period.toString: ISO-8601, P0D for zero.
func (p *Period) ToString() string {
	if p.IsZero() {
		return "P0D"
	}
	var buf [40]byte
	b := append(buf[:0], 'P')
	if p.years != 0 {
		b = append(strconv.AppendInt(b, int64(p.years), 10), 'Y')
	}
	if p.months != 0 {
		b = append(strconv.AppendInt(b, int64(p.months), 10), 'M')
	}
	if p.days != 0 {
		b = append(strconv.AppendInt(b, int64(p.days), 10), 'D')
	}
	return string(b)
}

// plusPart adds n to one component, which must stay an int.
func plusPart(cur int32, n int64) int32 {
	return MathToIntExact(addExact(int64(cur), n))
}

// PlusYears is Period.plusYears.
func (p *Period) PlusYears(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(plusPart(p.years, n), p.months, p.days)
}

// PlusMonths is Period.plusMonths.
func (p *Period) PlusMonths(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(p.years, plusPart(p.months, n), p.days)
}

// PlusDays is Period.plusDays.
func (p *Period) PlusDays(n int64) *Period {
	if n == 0 {
		return p
	}
	return createPeriod(p.years, p.months, plusPart(p.days, n))
}

// MinusYears is Period.minusYears.
func (p *Period) MinusYears(n int64) *Period { return minusVia(n, (*Period).PlusYears, p) }

// MinusMonths is Period.minusMonths.
func (p *Period) MinusMonths(n int64) *Period { return minusVia(n, (*Period).PlusMonths, p) }

// MinusDays is Period.minusDays.
func (p *Period) MinusDays(n int64) *Period { return minusVia(n, (*Period).PlusDays, p) }

// WithYears is Period.withYears.
func (p *Period) WithYears(n int32) *Period { return createPeriod(n, p.months, p.days) }

// WithMonths is Period.withMonths.
func (p *Period) WithMonths(n int32) *Period { return createPeriod(p.years, n, p.days) }

// WithDays is Period.withDays.
func (p *Period) WithDays(n int32) *Period { return createPeriod(p.years, p.months, n) }

// MultipliedBy is Period.multipliedBy: each component, exactly.
func (p *Period) MultipliedBy(n int32) *Period {
	if p.IsZero() || n == 1 {
		return p
	}
	return createPeriod(MathMultiplyExact(p.years, n), MathMultiplyExact(p.months, n), MathMultiplyExact(p.days, n))
}

// Normalized is Period.normalized: the years and months folded so the
// months are within one year, keeping the sign of the total.
func (p *Period) Normalized() *Period {
	total := p.ToTotalMonths()
	years, rest := total/12, int32(total%12)
	if years == int64(p.years) && rest == p.months {
		return p
	}
	return createPeriod(MathToIntExact(years), rest, p.days)
}
