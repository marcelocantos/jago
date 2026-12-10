// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
	"strings"
	"time"
)

// java.time: LocalDate, LocalTime, LocalDateTime, Instant, Duration,
// Period, DayOfWeek, Month, ChronoUnit, ZoneOffset and the common
// DateTimeFormatter patterns. Time zones other than fixed offsets are
// not implemented.

// ChronoUnit is java.time.temporal.ChronoUnit.
type ChronoUnit struct {
	Enum
	text  string
	nanos int64 // length in nanoseconds, 0 for date-based units
}

var chronoUnits = rtEnum[ChronoUnit]("NANOS", "MICROS", "MILLIS", "SECONDS", "MINUTES", "HOURS", "HALF_DAYS", "DAYS", "WEEKS", "MONTHS", "YEARS", "DECADES", "CENTURIES", "MILLENNIA", "ERAS", "FOREVER")

var chronoUnitClass = jdkEnumClass("java.time.temporal.ChronoUnit", enumAnys(chronoUnits))

const (
	nanosPerSecond = int64(1e9)
	nanosPerDay    = 86400 * nanosPerSecond
	secondsPerDay  = int64(86400)
)

func init() {
	texts := []string{"Nanos", "Micros", "Millis", "Seconds", "Minutes", "Hours", "HalfDays", "Days", "Weeks", "Months", "Years", "Decades", "Centuries", "Millennia", "Eras", "Forever"}
	nanos := []int64{1, 1e3, 1e6, 1e9, 60e9, 3600e9, 43200e9, nanosPerDay, 7 * nanosPerDay, 0, 0, 0, 0, 0, 0, 0}
	for i, u := range chronoUnits {
		u.text, u.nanos = texts[i], nanos[i]
	}
}

// The ChronoUnit constants.
var (
	ChronoUnitNanos    = chronoUnits[0]
	ChronoUnitMicros   = chronoUnits[1]
	ChronoUnitMillis   = chronoUnits[2]
	ChronoUnitSeconds  = chronoUnits[3]
	ChronoUnitMinutes  = chronoUnits[4]
	ChronoUnitHours    = chronoUnits[5]
	ChronoUnitHalfDays = chronoUnits[6]
	ChronoUnitDays     = chronoUnits[7]
	ChronoUnitWeeks    = chronoUnits[8]
	ChronoUnitMonths   = chronoUnits[9]
	ChronoUnitYears    = chronoUnits[10]
	ChronoUnitDecades  = chronoUnits[11]
)

func (u *ChronoUnit) Class_() *Class   { return chronoUnitClass }
func (u *ChronoUnit) ToString() string { return u.text }

// ChronoUnitValues is ChronoUnit.values().
func ChronoUnitValues() []*ChronoUnit { return append([]*ChronoUnit{}, chronoUnits...) }

func unsupportedUnit(u *ChronoUnit) Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Unsupported unit: "+u.text)
}

// Between is ChronoUnit.between(Temporal, Temporal).
func (u *ChronoUnit) Between(a, b any) int64 {
	switch x := nonNullArg(a).(type) {
	case *LocalDate:
		y := temporalDate(b)
		return x.Until(y, u)
	case *LocalDateTime:
		return x.Until(temporalDateTime(b), u)
	case *Instant:
		y, ok := b.(*Instant)
		if !ok {
			panic(NewDateTimeException("Unable to obtain Instant from TemporalAccessor"))
		}
		return x.Until(y, u)
	case *ZonedDateTime:
		return x.Until(temporalZoned(b), u)
	case *LocalTime:
		y, ok := b.(*LocalTime)
		if !ok {
			panic(NewDateTimeException("Unable to obtain LocalTime from TemporalAccessor"))
		}
		if u.nanos == 0 || u.nanos > nanosPerDay/2 {
			panic(unsupportedUnit(u))
		}
		return (y.nanoOfDay() - x.nanoOfDay()) / u.nanos
	}
	panic(NewDateTimeException("Unsupported temporal"))
}

func temporalDate(b any) *LocalDate {
	switch y := nonNullArg(b).(type) {
	case *LocalDate:
		return y
	case *LocalDateTime:
		return y.date
	}
	panic(NewDateTimeException("Unable to obtain LocalDate from TemporalAccessor"))
}

func temporalDateTime(b any) *LocalDateTime {
	if y, ok := nonNullArg(b).(*LocalDateTime); ok {
		return y
	}
	panic(NewDateTimeException("Unable to obtain LocalDateTime from TemporalAccessor"))
}

// DayOfWeek is java.time.DayOfWeek.
type DayOfWeek struct{ Enum }

var daysOfWeek = rtEnum[DayOfWeek]("MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY")

var dayOfWeekClass = jdkEnumClass("java.time.DayOfWeek", enumAnys(daysOfWeek))

func (d *DayOfWeek) Class_() *Class  { return dayOfWeekClass }
func (d *DayOfWeek) GetValue() int32 { return d.ordinal + 1 }
func (d *DayOfWeek) Plus(n int64) *DayOfWeek {
	return daysOfWeek[((int64(d.ordinal)+n)%7+7)%7]
}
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
func (m *Month) Plus(n int64) *Month {
	return months[((int64(m.ordinal)+n)%12+12)%12]
}
func (m *Month) Length(leap bool) int32 { return monthLength(m.ordinal+1, leap) }
func (m *Month) MaxLength() int32       { return monthLength(m.ordinal+1, true) }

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

func checkField(name string, v, lo, hi int64) {
	if v < lo || v > hi {
		valid := LongToString(lo) + " - " + LongToString(hi)
		// ValueRange prints a range whose maximum varies as
		// smallest/largest.
		switch name {
		case "DayOfMonth":
			valid = "1 - 28/31"
		case "DayOfYear":
			valid = "1 - 365/366"
		}
		panic(NewDateTimeException("Invalid value for " + name + " (valid values " + valid + "): " + LongToString(v)))
	}
}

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

// LocalDateOf is LocalDate.of(year, month, day).
func LocalDateOf(year, month, day int32) *LocalDate {
	checkField("Year", int64(year), -999999999, 999999999)
	checkField("MonthOfYear", int64(month), 1, 12)
	checkField("DayOfMonth", int64(day), 1, 31)
	if day > 28 && day > monthLength(month, isLeap(int64(year))) {
		if day == 29 {
			panic(NewDateTimeException("Invalid date 'February 29' as '" + IntToString(year) + "' is not a leap year"))
		}
		panic(NewDateTimeException("Invalid date '" + months[month-1].name + " " + IntToString(day) + "'"))
	}
	return &LocalDate{year, month, day}
}

// LocalDateOfMonth is LocalDate.of(year, Month, day).
func LocalDateOfMonth(year int32, month *Month, day int32) *LocalDate {
	if month == nil {
		panic(NewNullPointerException("month"))
	}
	return LocalDateOf(year, month.GetValue(), day)
}

// LocalDateOfEpochDay is LocalDate.ofEpochDay.
func LocalDateOfEpochDay(epochDay int64) *LocalDate {
	zeroDay := epochDay + 719528 - 60
	adjust := int64(0)
	if zeroDay < 0 {
		adjustCycles := (zeroDay+1)/146097 - 1
		adjust = adjustCycles * 400
		zeroDay += -adjustCycles * 146097
	}
	yearEst := (400*zeroDay + 591) / 146097
	doyEst := zeroDay - (365*yearEst + yearEst/4 - yearEst/100 + yearEst/400)
	if doyEst < 0 {
		yearEst--
		doyEst = zeroDay - (365*yearEst + yearEst/4 - yearEst/100 + yearEst/400)
	}
	yearEst += adjust
	marchDoy0 := doyEst
	marchMonth0 := (marchDoy0*5 + 2) / 153
	month := (marchMonth0+2)%12 + 1
	dom := marchDoy0 - (marchMonth0*306+5)/10 + 1
	yearEst += marchMonth0 / 10
	return &LocalDate{int32(yearEst), int32(month), int32(dom)}
}

// LocalDateNow is LocalDate.now() in UTC.
func LocalDateNow() *LocalDate {
	return LocalDateOfEpochDay(floorDiv(time.Now().Unix(), secondsPerDay))
}

func parseFail(text string, index int) Throwable {
	return New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed at index "+strconv.Itoa(index))
}

func digits(s string, i, n int) (int64, bool) {
	if i+n > len(s) {
		return 0, false
	}
	v := int64(0)
	for _, c := range s[i : i+n] {
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int64(c-'0')
	}
	return v, true
}

// parseISODate parses a date at the start of s and returns the index
// after it, or the index of the failure with ok false. The year is
// ISO_LOCAL_DATE's: appendValue(YEAR, 4, 10, SignStyle.EXCEEDS_PAD),
// strict. With no sign it is exactly four digits; a '-' takes four to
// ten; a '+' takes five to ten. A failure of the year is at the
// year's first digit (at the '+' when its four digits do not exceed
// the pad width), as the JDK reports it.
func parseISODate(s string) (d *LocalDate, next int, ok bool) {
	i := 0
	sign := byte(0)
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		sign = s[i]
		i++
	}
	start := i
	n := 0
	for n < 10 && i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		n++
	}
	switch {
	case n < 4:
		return nil, start, false
	case sign == '+' && n == 4:
		return nil, start - 1, false
	case sign == 0 && n > 4:
		return nil, start, false
	}
	y := int64(0)
	for _, c := range s[start:i] {
		y = y*10 + int64(c-'0')
	}
	if sign == '-' {
		y = -y
	}
	if i >= len(s) || s[i] != '-' {
		return nil, i, false
	}
	if y < -999999999 || y > 999999999 {
		panic(New1((*DateTimeParseException).InitM, "Text '"+s+"' could not be parsed: Invalid value for Year (valid values -999999999 - 999999999): "+strconv.FormatInt(y, 10)))
	}
	m, okM := digits(s, i+1, 2)
	if !okM {
		return nil, i + 1, false
	}
	if i+3 >= len(s) || s[i+3] != '-' {
		return nil, i + 3, false
	}
	dd, okD := digits(s, i+4, 2)
	if !okD {
		return nil, i + 4, false
	}
	return &LocalDate{int32(y), int32(m), int32(dd)}, i + 6, true
}

func (d *LocalDate) validated(text string) *LocalDate {
	defer func() {
		if r := recover(); r != nil {
			if t := Caught(r); t != nil {
				panic(New2((*DateTimeParseException).InitMC, "Text '"+text+"' could not be parsed: "+t.GetMessage(), t).Self())
			}
			panic(r)
		}
	}()
	return LocalDateOf(d.year, d.month, d.day)
}

// LocalDateParse is LocalDate.parse(CharSequence).
func LocalDateParse(cs any) *LocalDate {
	s := CharSequenceToString(nonNullArg(cs))
	d, next, ok := parseISODate(s)
	if !ok {
		panic(parseFail(s, next))
	}
	if next != len(s) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+s+"' could not be parsed, unparsed text found at index "+strconv.Itoa(next)))
	}
	return d.validated(s)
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
	return total - 719528
}

func (d *LocalDate) GetYear() int32           { return d.year }
func (d *LocalDate) GetMonthValue() int32     { return d.month }
func (d *LocalDate) GetMonth() *Month         { return months[d.month-1] }
func (d *LocalDate) GetDayOfMonth() int32     { return d.day }
func (d *LocalDate) IsLeapYear() bool         { return isLeap(int64(d.year)) }
func (d *LocalDate) LengthOfMonth() int32     { return monthLength(d.month, d.IsLeapYear()) }
func (d *LocalDate) GetDayOfWeek() *DayOfWeek { return daysOfWeek[floorMod(d.ToEpochDay()+3, 7)] }

func (d *LocalDate) LengthOfYear() int32 {
	if d.IsLeapYear() {
		return 366
	}
	return 365
}

func (d *LocalDate) GetDayOfYear() int32 {
	first := &LocalDate{d.year, 1, 1}
	return int32(d.ToEpochDay()-first.ToEpochDay()) + 1
}

func (d *LocalDate) PlusDays(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	return LocalDateOfEpochDay(d.ToEpochDay() + n)
}

func (d *LocalDate) PlusWeeks(n int64) *LocalDate { return d.PlusDays(n * 7) }

func resolvePrevious(year int64, month, day int32) *LocalDate {
	checkField("Year", year, -999999999, 999999999)
	if l := monthLength(month, isLeap(year)); day > l {
		day = l
	}
	return &LocalDate{int32(year), month, day}
}

func (d *LocalDate) PlusMonths(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	count := int64(d.year)*12 + int64(d.month-1) + n
	return resolvePrevious(floorDiv(count, 12), int32(floorMod(count, 12))+1, d.day)
}

func (d *LocalDate) PlusYears(n int64) *LocalDate {
	if n == 0 {
		return d
	}
	return resolvePrevious(int64(d.year)+n, d.month, d.day)
}

func (d *LocalDate) MinusDays(n int64) *LocalDate   { return d.PlusDays(-n) }
func (d *LocalDate) MinusWeeks(n int64) *LocalDate  { return d.PlusWeeks(-n) }
func (d *LocalDate) MinusMonths(n int64) *LocalDate { return d.PlusMonths(-n) }
func (d *LocalDate) MinusYears(n int64) *LocalDate  { return d.PlusYears(-n) }

// Plus is LocalDate.plus(long, TemporalUnit).
func (d *LocalDate) Plus(n int64, u *ChronoUnit) *LocalDate {
	switch u {
	case ChronoUnitDays:
		return d.PlusDays(n)
	case ChronoUnitWeeks:
		return d.PlusWeeks(n)
	case ChronoUnitMonths:
		return d.PlusMonths(n)
	case ChronoUnitYears:
		return d.PlusYears(n)
	case ChronoUnitDecades:
		return d.PlusYears(n * 10)
	}
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	panic(unsupportedUnit(u))
}

// Minus is LocalDate.minus(long, TemporalUnit).
func (d *LocalDate) Minus(n int64, u *ChronoUnit) *LocalDate { return d.Plus(-n, u) }

// PlusPeriod is LocalDate.plus(Period).
func (d *LocalDate) PlusPeriod(p *Period) *LocalDate {
	return d.PlusMonths(int64(p.years)*12 + int64(p.months)).PlusDays(int64(p.days))
}

// MinusPeriod is LocalDate.minus(Period).
func (d *LocalDate) MinusPeriod(p *Period) *LocalDate {
	return d.PlusMonths(-(int64(p.years)*12 + int64(p.months))).PlusDays(-int64(p.days))
}

func (d *LocalDate) WithDayOfMonth(day int32) *LocalDate { return LocalDateOf(d.year, d.month, day) }
func (d *LocalDate) WithMonth(month int32) *LocalDate {
	checkField("MonthOfYear", int64(month), 1, 12)
	return resolvePrevious(int64(d.year), month, d.day)
}
func (d *LocalDate) WithYear(year int32) *LocalDate {
	return resolvePrevious(int64(year), d.month, d.day)
}
func (d *LocalDate) WithDayOfYear(n int32) *LocalDate {
	checkField("DayOfYear", int64(n), 1, 366)
	if n == 366 && !d.IsLeapYear() {
		panic(NewDateTimeException("Invalid date 'DayOfYear 366' as '" + IntToString(d.year) + "' is not a leap year"))
	}
	first := &LocalDate{d.year, 1, 1}
	return LocalDateOfEpochDay(first.ToEpochDay() + int64(n) - 1)
}

func (d *LocalDate) compare(o *LocalDate) int32 {
	if c := d.year - o.year; c != 0 {
		return c
	}
	if c := d.month - o.month; c != 0 {
		return c
	}
	return d.day - o.day
}

func (d *LocalDate) CompareTo(other any) int32 { return d.compare(temporalDate(other)) }
func (d *LocalDate) IsBefore(o any) bool       { return d.compare(temporalDate(o)) < 0 }
func (d *LocalDate) IsAfter(o any) bool        { return d.compare(temporalDate(o)) > 0 }
func (d *LocalDate) IsEqual(o any) bool        { return d.compare(temporalDate(o)) == 0 }

func (d *LocalDate) Equals(other any) bool {
	o, ok := other.(*LocalDate)
	return ok && *o == *d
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

func (d *LocalDate) ToString() string {
	y := int64(d.year)
	var ys string
	switch {
	case y >= 0 && y <= 9999:
		ys = pad(y, 4)
	case y > 9999:
		ys = "+" + strconv.FormatInt(y, 10)
	default:
		ys = "-" + pad(-y, 4)
	}
	return ys + "-" + pad(int64(d.month), 2) + "-" + pad(int64(d.day), 2)
}

func (d *LocalDate) monthsUntil(end *LocalDate) int64 {
	packed1 := (int64(d.year)*12+int64(d.month-1))*32 + int64(d.day)
	packed2 := (int64(end.year)*12+int64(end.month-1))*32 + int64(end.day)
	return (packed2 - packed1) / 32
}

// Until is LocalDate.until(Temporal, TemporalUnit).
func (d *LocalDate) Until(end *LocalDate, u *ChronoUnit) int64 {
	switch u {
	case ChronoUnitDays:
		return end.ToEpochDay() - d.ToEpochDay()
	case ChronoUnitWeeks:
		return (end.ToEpochDay() - d.ToEpochDay()) / 7
	case ChronoUnitMonths:
		return d.monthsUntil(end)
	case ChronoUnitYears:
		return d.monthsUntil(end) / 12
	case ChronoUnitDecades:
		return d.monthsUntil(end) / 120
	}
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is until(Temporal, TemporalUnit) with the end as a
// Temporal.
func (d *LocalDate) UntilTemporal(end any, u *ChronoUnit) int64 {
	return d.Until(temporalDate(end), u)
}

// UntilPeriod is LocalDate.until(ChronoLocalDate): a Period.
func (d *LocalDate) UntilPeriod(end any) *Period { return PeriodBetween(d, temporalDate(end)) }

func (d *LocalDate) AtStartOfDay() *LocalDateTime { return &LocalDateTime{d, localMidnight} }
func (d *LocalDate) AtTime(hour, minute int32) *LocalDateTime {
	return &LocalDateTime{d, LocalTimeOf(hour, minute, 0, 0)}
}
func (d *LocalDate) AtTimeSeconds(hour, minute, second int32) *LocalDateTime {
	return &LocalDateTime{d, LocalTimeOf(hour, minute, second, 0)}
}
func (d *LocalDate) AtLocalTime(t *LocalTime) *LocalDateTime {
	if t == nil {
		panic(NewNullPointerException("time"))
	}
	return &LocalDateTime{d, t}
}
func (d *LocalDate) Format(f *DateTimeFormatter) string { return needFormatter(f).format(d, nil) }

// Period is java.time.Period.
type Period struct{ years, months, days int32 }

func (p *Period) Class_() *Class { return periodClass }

// PeriodOf is Period.of(years, months, days).
func PeriodOf(y, m, d int32) *Period { return &Period{y, m, d} }

// PeriodOfDays is Period.ofDays.
func PeriodOfDays(d int32) *Period { return &Period{0, 0, d} }

// PeriodOfMonths is Period.ofMonths.
func PeriodOfMonths(m int32) *Period { return &Period{0, m, 0} }

// PeriodOfYears is Period.ofYears.
func PeriodOfYears(y int32) *Period { return &Period{y, 0, 0} }

// PeriodOfWeeks is Period.ofWeeks.
func PeriodOfWeeks(w int32) *Period { return &Period{0, 0, w * 7} }

// PeriodBetween is Period.between(start, end).
func PeriodBetween(start, end *LocalDate) *Period {
	if start == nil || end == nil {
		panic(NewNullPointerException(NullString))
	}
	total := int64(end.year)*12 + int64(end.month-1) - (int64(start.year)*12 + int64(start.month-1))
	days := int64(end.day - start.day)
	if total > 0 && days < 0 {
		total--
		calc := start.PlusMonths(total)
		days = end.ToEpochDay() - calc.ToEpochDay()
	} else if total < 0 && days > 0 {
		total++
		days -= int64(end.LengthOfMonth())
	}
	return &Period{int32(total / 12), int32(total % 12), int32(days)}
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

// LocalTime is java.time.LocalTime.
type LocalTime struct {
	hour, minute, second int32
	nano                 int32
}

var (
	localMidnight = &LocalTime{}
	localNoon     = &LocalTime{hour: 12}
)

// LocalTimeMidnight is LocalTime.MIDNIGHT (and MIN).
func LocalTimeMidnight() *LocalTime { return localMidnight }

// LocalTimeNoon is LocalTime.NOON.
func LocalTimeNoon() *LocalTime { return localNoon }

func (t *LocalTime) Class_() *Class { return localTimeClass }

// LocalTimeOf is LocalTime.of(hour, minute, second, nano).
func LocalTimeOf(hour, minute, second, nano int32) *LocalTime {
	checkField("HourOfDay", int64(hour), 0, 23)
	checkField("MinuteOfHour", int64(minute), 0, 59)
	checkField("SecondOfMinute", int64(second), 0, 59)
	checkField("NanoOfSecond", int64(nano), 0, 999999999)
	return &LocalTime{hour, minute, second, nano}
}

func localTimeOfNanoOfDay(n int64) *LocalTime {
	h := n / (3600 * nanosPerSecond)
	n -= h * 3600 * nanosPerSecond
	m := n / (60 * nanosPerSecond)
	n -= m * 60 * nanosPerSecond
	s := n / nanosPerSecond
	n -= s * nanosPerSecond
	return &LocalTime{int32(h), int32(m), int32(s), int32(n)}
}

// LocalTimeOfSecondOfDay is LocalTime.ofSecondOfDay.
func LocalTimeOfSecondOfDay(s int64) *LocalTime {
	checkField("SecondOfDay", s, 0, 86399)
	return localTimeOfNanoOfDay(s * nanosPerSecond)
}

// parseISOTime parses HH:mm[:ss[.fraction]] starting at i.
func parseISOTime(s string, i int) (t *LocalTime, next int, ok bool) {
	h, okH := digits(s, i, 2)
	if !okH {
		return nil, i, false
	}
	if i+2 >= len(s) || s[i+2] != ':' {
		return nil, i + 2, false
	}
	m, okM := digits(s, i+3, 2)
	if !okM {
		return nil, i + 3, false
	}
	i += 5
	sec, nano := int64(0), int64(0)
	if i < len(s) && s[i] == ':' {
		v, okS := digits(s, i+1, 2)
		if !okS {
			return nil, i + 1, false
		}
		sec = v
		i += 3
		if i < len(s) && s[i] == '.' {
			j := i + 1
			n := 0
			for j < len(s) && s[j] >= '0' && s[j] <= '9' && n < 9 {
				nano = nano*10 + int64(s[j]-'0')
				j++
				n++
			}
			if n == 0 {
				return nil, i + 1, false
			}
			for ; n < 9; n++ {
				nano *= 10
			}
			i = j
		}
	}
	return &LocalTime{int32(h), int32(m), int32(sec), int32(nano)}, i, true
}

func (t *LocalTime) validated(text string) *LocalTime {
	defer func() {
		if r := recover(); r != nil {
			if th := Caught(r); th != nil {
				panic(New2((*DateTimeParseException).InitMC, "Text '"+text+"' could not be parsed: "+th.GetMessage(), th).Self())
			}
			panic(r)
		}
	}()
	return LocalTimeOf(t.hour, t.minute, t.second, t.nano)
}

// LocalTimeParse is LocalTime.parse(CharSequence).
func LocalTimeParse(cs any) *LocalTime {
	s := CharSequenceToString(nonNullArg(cs))
	t, next, ok := parseISOTime(s, 0)
	if !ok {
		panic(parseFail(s, next))
	}
	if next != len(s) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+s+"' could not be parsed, unparsed text found at index "+strconv.Itoa(next)))
	}
	return t.validated(s)
}

func (t *LocalTime) nanoOfDay() int64 {
	return (int64(t.hour)*3600+int64(t.minute)*60+int64(t.second))*nanosPerSecond + int64(t.nano)
}

func (t *LocalTime) GetHour() int32       { return t.hour }
func (t *LocalTime) GetMinute() int32     { return t.minute }
func (t *LocalTime) GetSecond() int32     { return t.second }
func (t *LocalTime) GetNano() int32       { return t.nano }
func (t *LocalTime) ToSecondOfDay() int32 { return t.hour*3600 + t.minute*60 + t.second }
func (t *LocalTime) ToNanoOfDay() int64   { return t.nanoOfDay() }
func (t *LocalTime) plusNanos(n int64) *LocalTime {
	return localTimeOfNanoOfDay(floorMod(t.nanoOfDay()+n%nanosPerDay, nanosPerDay))
}
func (t *LocalTime) PlusHours(n int64) *LocalTime {
	return t.plusNanos((n % 24) * 3600 * nanosPerSecond)
}
func (t *LocalTime) PlusMinutes(n int64) *LocalTime {
	return t.plusNanos((n % 1440) * 60 * nanosPerSecond)
}
func (t *LocalTime) PlusSeconds(n int64) *LocalTime {
	return t.plusNanos((n % secondsPerDay) * nanosPerSecond)
}
func (t *LocalTime) PlusNanos(n int64) *LocalTime    { return t.plusNanos(n) }
func (t *LocalTime) MinusHours(n int64) *LocalTime   { return t.PlusHours(-(n % 24)) }
func (t *LocalTime) MinusMinutes(n int64) *LocalTime { return t.PlusMinutes(-(n % 1440)) }
func (t *LocalTime) MinusSeconds(n int64) *LocalTime { return t.PlusSeconds(-(n % secondsPerDay)) }
func (t *LocalTime) WithHour(h int32) *LocalTime {
	return LocalTimeOf(h, t.minute, t.second, t.nano)
}
func (t *LocalTime) WithMinute(m int32) *LocalTime {
	return LocalTimeOf(t.hour, m, t.second, t.nano)
}
func (t *LocalTime) WithSecond(s int32) *LocalTime {
	return LocalTimeOf(t.hour, t.minute, s, t.nano)
}
func (t *LocalTime) WithNano(n int32) *LocalTime {
	return LocalTimeOf(t.hour, t.minute, t.second, n)
}

func (t *LocalTime) compare(o *LocalTime) int32 {
	return LongCompare(t.nanoOfDay(), o.nanoOfDay())
}
func (t *LocalTime) CompareTo(other any) int32  { return t.compare(nonNullArg(other).(*LocalTime)) }
func (t *LocalTime) IsBefore(o *LocalTime) bool { return t.compare(o) < 0 }
func (t *LocalTime) IsAfter(o *LocalTime) bool  { return t.compare(o) > 0 }
func (t *LocalTime) Equals(other any) bool {
	o, ok := other.(*LocalTime)
	return ok && *o == *t
}
func (t *LocalTime) HashCode() int32 { return LongHashCode(t.nanoOfDay()) }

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

// fraction prints nanoseconds in 3, 6 or 9 digits, as java.time does.
func fraction(nano int32) string {
	switch {
	case nano%1000000 == 0:
		return pad(int64(nano/1000000), 3)
	case nano%1000 == 0:
		return pad(int64(nano/1000), 6)
	}
	return pad(int64(nano), 9)
}

// TruncatedTo is LocalTime.truncatedTo.
func (t *LocalTime) TruncatedTo(u *ChronoUnit) *LocalTime {
	if u == ChronoUnitNanos {
		return t
	}
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos == 0 || u.nanos > nanosPerDay {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit is too large to be used for truncation"))
	}
	n := t.nanoOfDay()
	return localTimeOfNanoOfDay(n / u.nanos * u.nanos)
}

func (t *LocalTime) Format(f *DateTimeFormatter) string { return needFormatter(f).format(nil, t) }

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
	if d == nil || t == nil {
		panic(NewNullPointerException(NullString))
	}
	return &LocalDateTime{d, t}
}

// LocalDateTimeOfEpochSecond is LocalDateTime.ofEpochSecond(second,
// nano, offset).
func LocalDateTimeOfEpochSecond(sec int64, nano int32, off *ZoneOffset) *LocalDateTime {
	checkField("NanoOfSecond", int64(nano), 0, 999999999)
	local := sec + int64(needOffset(off).seconds)
	return &LocalDateTime{LocalDateOfEpochDay(floorDiv(local, secondsPerDay)), localTimeOfNanoOfDay(floorMod(local, secondsPerDay)*nanosPerSecond + int64(nano))}
}

// LocalDateTimeOfInstant is LocalDateTime.ofInstant(instant, zone)
// for a fixed offset.
func LocalDateTimeOfInstant(i *Instant, off *ZoneOffset) *LocalDateTime {
	if i == nil {
		panic(NewNullPointerException("instant"))
	}
	return LocalDateTimeOfEpochSecond(i.seconds, i.nanos, needOffset(off).offsetAt(i.seconds))
}

// LocalDateTimeNow is LocalDateTime.now() in UTC.
func LocalDateTimeNow() *LocalDateTime {
	now := time.Now().UTC()
	return LocalDateTimeOfEpochSecond(now.Unix(), int32(now.Nanosecond()), zoneUTC)
}

// LocalDateTimeParse is LocalDateTime.parse(CharSequence).
func LocalDateTimeParse(cs any) *LocalDateTime {
	s := CharSequenceToString(nonNullArg(cs))
	d, next, ok := parseISODate(s)
	if !ok {
		panic(parseFail(s, next))
	}
	if next >= len(s) || s[next] != 'T' {
		panic(parseFail(s, next))
	}
	t, end, ok := parseISOTime(s, next+1)
	if !ok {
		panic(parseFail(s, end))
	}
	if end != len(s) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+s+"' could not be parsed, unparsed text found at index "+strconv.Itoa(end)))
	}
	return &LocalDateTime{d.validated(s), t.validated(s)}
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

func (d *LocalDateTime) plusNanos(n int64) *LocalDateTime {
	total := d.time.nanoOfDay() + n%nanosPerDay
	days := n/nanosPerDay + floorDiv(total, nanosPerDay)
	return &LocalDateTime{d.date.PlusDays(days), localTimeOfNanoOfDay(floorMod(total, nanosPerDay))}
}

func (d *LocalDateTime) plusSeconds(n int64) *LocalDateTime {
	secOfDay := int64(d.time.ToSecondOfDay()) + n%secondsPerDay
	days := n/secondsPerDay + floorDiv(secOfDay, secondsPerDay)
	return &LocalDateTime{d.date.PlusDays(days), localTimeOfNanoOfDay(floorMod(secOfDay, secondsPerDay)*nanosPerSecond + int64(d.time.nano))}
}

func (d *LocalDateTime) PlusDays(n int64) *LocalDateTime {
	return &LocalDateTime{d.date.PlusDays(n), d.time}
}
func (d *LocalDateTime) PlusWeeks(n int64) *LocalDateTime {
	return &LocalDateTime{d.date.PlusWeeks(n), d.time}
}
func (d *LocalDateTime) PlusMonths(n int64) *LocalDateTime {
	return &LocalDateTime{d.date.PlusMonths(n), d.time}
}
func (d *LocalDateTime) PlusYears(n int64) *LocalDateTime {
	return &LocalDateTime{d.date.PlusYears(n), d.time}
}
func (d *LocalDateTime) PlusHours(n int64) *LocalDateTime {
	return d.plusSeconds(n % 24 * 3600).PlusDays(n / 24)
}
func (d *LocalDateTime) PlusMinutes(n int64) *LocalDateTime {
	return d.plusSeconds(n % 1440 * 60).PlusDays(n / 1440)
}
func (d *LocalDateTime) PlusSeconds(n int64) *LocalDateTime  { return d.plusSeconds(n) }
func (d *LocalDateTime) PlusNanos(n int64) *LocalDateTime    { return d.plusNanos(n) }
func (d *LocalDateTime) MinusDays(n int64) *LocalDateTime    { return d.PlusDays(-n) }
func (d *LocalDateTime) MinusWeeks(n int64) *LocalDateTime   { return d.PlusWeeks(-n) }
func (d *LocalDateTime) MinusMonths(n int64) *LocalDateTime  { return d.PlusMonths(-n) }
func (d *LocalDateTime) MinusYears(n int64) *LocalDateTime   { return d.PlusYears(-n) }
func (d *LocalDateTime) MinusHours(n int64) *LocalDateTime   { return d.PlusHours(-n) }
func (d *LocalDateTime) MinusMinutes(n int64) *LocalDateTime { return d.PlusMinutes(-n) }
func (d *LocalDateTime) MinusSeconds(n int64) *LocalDateTime { return d.PlusSeconds(-n) }

// Plus is LocalDateTime.plus(long, TemporalUnit).
func (d *LocalDateTime) Plus(n int64, u *ChronoUnit) *LocalDateTime {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos > 0 && u.nanos <= nanosPerDay/2 {
		switch u {
		case ChronoUnitNanos:
			return d.plusNanos(n)
		case ChronoUnitMicros:
			return d.PlusDays(n / 86400000000).plusNanos(n % 86400000000 * 1000)
		case ChronoUnitMillis:
			return d.PlusDays(n / 86400000).plusNanos(n % 86400000 * 1000000)
		case ChronoUnitSeconds:
			return d.PlusSeconds(n)
		case ChronoUnitMinutes:
			return d.PlusMinutes(n)
		case ChronoUnitHours:
			return d.PlusHours(n)
		}
		return d.PlusDays(n / 256).PlusHours(n % 256 * 12)
	}
	return &LocalDateTime{d.date.Plus(n, u), d.time}
}

// Minus is LocalDateTime.minus(long, TemporalUnit).
func (d *LocalDateTime) Minus(n int64, u *ChronoUnit) *LocalDateTime { return d.Plus(-n, u) }

// PlusDuration is LocalDateTime.plus(Duration).
func (d *LocalDateTime) PlusDuration(x *Duration) *LocalDateTime {
	return d.plusSeconds(x.seconds).plusNanos(int64(x.nanos))
}

// MinusDuration is LocalDateTime.minus(Duration).
func (d *LocalDateTime) MinusDuration(x *Duration) *LocalDateTime {
	return d.plusSeconds(-x.seconds).plusNanos(-int64(x.nanos))
}

func (d *LocalDateTime) WithHour(h int32) *LocalDateTime {
	return &LocalDateTime{d.date, d.time.WithHour(h)}
}
func (d *LocalDateTime) WithMinute(m int32) *LocalDateTime {
	return &LocalDateTime{d.date, d.time.WithMinute(m)}
}
func (d *LocalDateTime) WithSecond(s int32) *LocalDateTime {
	return &LocalDateTime{d.date, d.time.WithSecond(s)}
}
func (d *LocalDateTime) WithNano(n int32) *LocalDateTime {
	return &LocalDateTime{d.date, d.time.WithNano(n)}
}
func (d *LocalDateTime) WithDayOfMonth(v int32) *LocalDateTime {
	return &LocalDateTime{d.date.WithDayOfMonth(v), d.time}
}
func (d *LocalDateTime) WithMonth(v int32) *LocalDateTime {
	return &LocalDateTime{d.date.WithMonth(v), d.time}
}
func (d *LocalDateTime) WithYear(v int32) *LocalDateTime {
	return &LocalDateTime{d.date.WithYear(v), d.time}
}

// TruncatedTo is LocalDateTime.truncatedTo.
func (d *LocalDateTime) TruncatedTo(u *ChronoUnit) *LocalDateTime {
	return &LocalDateTime{d.date, d.time.TruncatedTo(u)}
}

func (d *LocalDateTime) compare(o *LocalDateTime) int32 {
	if c := d.date.compare(o.date); c != 0 {
		return c
	}
	return d.time.compare(o.time)
}
func (d *LocalDateTime) CompareTo(other any) int32 { return d.compare(temporalDateTime(other)) }
func (d *LocalDateTime) IsBefore(o any) bool       { return d.compare(temporalDateTime(o)) < 0 }
func (d *LocalDateTime) IsAfter(o any) bool        { return d.compare(temporalDateTime(o)) > 0 }
func (d *LocalDateTime) IsEqual(o any) bool        { return d.compare(temporalDateTime(o)) == 0 }
func (d *LocalDateTime) Equals(other any) bool {
	o, ok := other.(*LocalDateTime)
	return ok && *o.date == *d.date && *o.time == *d.time
}
func (d *LocalDateTime) HashCode() int32  { return d.date.HashCode() ^ d.time.HashCode() }
func (d *LocalDateTime) ToString() string { return d.date.ToString() + "T" + d.time.ToString() }

// ToEpochSecond is LocalDateTime.toEpochSecond(ZoneOffset).
func (d *LocalDateTime) ToEpochSecond(off *ZoneOffset) int64 {
	return d.date.ToEpochDay()*secondsPerDay + int64(d.time.ToSecondOfDay()) - int64(needOffset(off).seconds)
}

// ToInstant is LocalDateTime.toInstant(ZoneOffset).
func (d *LocalDateTime) ToInstant(off *ZoneOffset) *Instant {
	return &Instant{d.ToEpochSecond(off), d.time.nano}
}

// Until is LocalDateTime.until(Temporal, TemporalUnit).
func (d *LocalDateTime) Until(end *LocalDateTime, u *ChronoUnit) int64 {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos > 0 && u.nanos <= nanosPerDay/2 {
		days := end.date.ToEpochDay() - d.date.ToEpochDay()
		if days == 0 {
			return (end.time.nanoOfDay() - d.time.nanoOfDay()) / u.nanos
		}
		timePart := end.time.nanoOfDay() - d.time.nanoOfDay()
		if days > 0 {
			days--
			timePart += nanosPerDay
		} else {
			days++
			timePart -= nanosPerDay
		}
		perDay := nanosPerDay / u.nanos
		return days*perDay + timePart/u.nanos
	}
	endDate := end.date
	if endDate.compare(d.date) > 0 && end.time.compare(d.time) < 0 {
		endDate = endDate.PlusDays(-1)
	} else if endDate.compare(d.date) < 0 && end.time.compare(d.time) > 0 {
		endDate = endDate.PlusDays(1)
	}
	return d.date.Until(endDate, u)
}

// UntilTemporal is until with the end as a Temporal.
func (d *LocalDateTime) UntilTemporal(end any, u *ChronoUnit) int64 {
	return d.Until(temporalDateTime(end), u)
}

func (d *LocalDateTime) Format(f *DateTimeFormatter) string {
	return needFormatter(f).format(d.date, d.time)
}

// ZoneOffset is java.time.ZoneOffset: a fixed offset from UTC.
type ZoneOffset struct {
	seconds int32
	// region is set for a ZoneId that is a region with a fixed offset
	// ("UTC", "GMT+02:00"): it prints as its ID and is not equal to
	// the plain offset.
	region string
	// loc is set for a region zone with rules (Europe/Paris): the
	// offset is then a function of the instant, and seconds is unused.
	loc *time.Location
}

var zoneUTC = &ZoneOffset{}

// ZoneOffsetUTC is ZoneOffset.UTC.
func ZoneOffsetUTC() *ZoneOffset { return zoneUTC }

// ZoneOffsetOfHours is ZoneOffset.ofHours.
func ZoneOffsetOfHours(h int32) *ZoneOffset {
	if h < -18 || h > 18 {
		panic(NewDateTimeException("Zone offset hours not in valid range: value " + IntToString(h) + " is not in the range -18 to 18"))
	}
	if h == 0 {
		return zoneUTC
	}
	return &ZoneOffset{seconds: h * 3600}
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

// Class_ is ZoneOffset for an offset and ZoneRegion for a region id
// with a fixed offset ("UTC", "GMT+02:00").
func (o *ZoneOffset) Class_() *Class {
	if o.region != "" {
		return zoneRegionClass
	}
	return zoneOffsetClass
}

// plain is the offset of a zone as a ZoneOffset: what an
// OffsetDateTime made at that zone carries.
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
	return ok && p.seconds == o.seconds && p.region == o.region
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

func newInstant(sec int64, nano int64) *Instant {
	sec += floorDiv(nano, nanosPerSecond)
	nano = floorMod(nano, nanosPerSecond)
	if sec < instantMin || sec > instantMax {
		panic(NewDateTimeException("Instant exceeds minimum or maximum instant"))
	}
	return &Instant{sec, int32(nano)}
}

// InstantOfEpochSecond is Instant.ofEpochSecond(long).
func InstantOfEpochSecond(sec int64) *Instant { return newInstant(sec, 0) }

// InstantOfEpochSecondNanos is Instant.ofEpochSecond(long, long).
func InstantOfEpochSecondNanos(sec, adj int64) *Instant { return newInstant(sec, adj) }

// InstantOfEpochMilli is Instant.ofEpochMilli.
func InstantOfEpochMilli(ms int64) *Instant {
	return newInstant(floorDiv(ms, 1000), floorMod(ms, 1000)*1000000)
}

// InstantNow is Instant.now().
func InstantNow() *Instant {
	now := time.Now()
	return &Instant{now.Unix(), int32(now.Nanosecond())}
}

// InstantParse is Instant.parse: ISO-8601 in UTC ("...Z").
func InstantParse(cs any) *Instant {
	s := CharSequenceToString(nonNullArg(cs))
	d, next, ok := parseISODate(s)
	if !ok {
		panic(parseFail(s, next))
	}
	if next >= len(s) || s[next] != 'T' {
		panic(parseFail(s, next))
	}
	t, end, ok := parseISOTime(s, next+1)
	if !ok {
		panic(parseFail(s, end))
	}
	if end >= len(s) || s[end] != 'Z' || end+1 != len(s) {
		panic(parseFail(s, end))
	}
	ldt := &LocalDateTime{d.validated(s), t.validated(s)}
	return ldt.ToInstant(zoneUTC)
}

func (i *Instant) GetEpochSecond() int64 { return i.seconds }
func (i *Instant) GetNano() int32        { return i.nanos }

func (i *Instant) ToEpochMilli() int64 {
	if i.seconds < 0 && i.nanos > 0 {
		return MathAddExactLong(MathMultiplyExactLong(i.seconds+1, 1000), int64(i.nanos/1000000)-1000)
	}
	return MathAddExactLong(MathMultiplyExactLong(i.seconds, 1000), int64(i.nanos/1000000))
}

func (i *Instant) PlusSeconds(n int64) *Instant { return newInstant(i.seconds+n, int64(i.nanos)) }
func (i *Instant) PlusMillis(n int64) *Instant {
	return newInstant(i.seconds+n/1000, int64(i.nanos)+n%1000*1000000)
}
func (i *Instant) PlusNanos(n int64) *Instant {
	return newInstant(i.seconds+n/nanosPerSecond, int64(i.nanos)+n%nanosPerSecond)
}
func (i *Instant) MinusSeconds(n int64) *Instant { return i.PlusSeconds(-n) }
func (i *Instant) MinusMillis(n int64) *Instant  { return i.PlusMillis(-n) }
func (i *Instant) MinusNanos(n int64) *Instant   { return i.PlusNanos(-n) }

// PlusDuration is Instant.plus(Duration).
func (i *Instant) PlusDuration(d *Duration) *Instant {
	return newInstant(i.seconds+d.seconds, int64(i.nanos)+int64(d.nanos))
}

// MinusDuration is Instant.minus(Duration).
func (i *Instant) MinusDuration(d *Duration) *Instant {
	return newInstant(i.seconds-d.seconds, int64(i.nanos)-int64(d.nanos))
}

// Plus is Instant.plus(long, TemporalUnit).
func (i *Instant) Plus(n int64, u *ChronoUnit) *Instant {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos == 0 || u.nanos > nanosPerDay {
		panic(unsupportedUnit(u))
	}
	switch u {
	case ChronoUnitNanos:
		return i.PlusNanos(n)
	case ChronoUnitMicros:
		return newInstant(i.seconds+n/1000000, int64(i.nanos)+n%1000000*1000)
	case ChronoUnitMillis:
		return i.PlusMillis(n)
	}
	return i.PlusSeconds(MathMultiplyExactLong(n, u.nanos/nanosPerSecond))
}

// Minus is Instant.minus(long, TemporalUnit).
func (i *Instant) Minus(n int64, u *ChronoUnit) *Instant { return i.Plus(-n, u) }

// Until is Instant.until(Temporal, TemporalUnit).
func (i *Instant) Until(end *Instant, u *ChronoUnit) int64 {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos == 0 || u.nanos > nanosPerDay {
		panic(unsupportedUnit(u))
	}
	secs := end.seconds - i.seconds
	nanos := int64(end.nanos - i.nanos)
	if u.nanos >= nanosPerSecond {
		if secs > 0 && nanos < 0 {
			secs--
		} else if secs < 0 && nanos > 0 {
			secs++
		}
		return secs / (u.nanos / nanosPerSecond)
	}
	return (secs*nanosPerSecond + nanos) / u.nanos
}

func (i *Instant) compare(o *Instant) int32 {
	if c := LongCompare(i.seconds, o.seconds); c != 0 {
		return c
	}
	return i.nanos - o.nanos
}
func (i *Instant) CompareTo(other any) int32 { return i.compare(nonNullArg(other).(*Instant)) }
func (i *Instant) IsBefore(o *Instant) bool  { return i.compare(o) < 0 }
func (i *Instant) IsAfter(o *Instant) bool   { return i.compare(o) > 0 }
func (i *Instant) Equals(other any) bool {
	o, ok := other.(*Instant)
	return ok && *o == *i
}
func (i *Instant) HashCode() int32 { return LongHashCode(i.seconds) + 51*i.nanos }

// TruncatedTo is Instant.truncatedTo.
func (i *Instant) TruncatedTo(u *ChronoUnit) *Instant {
	if u == ChronoUnitNanos {
		return i
	}
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos == 0 || u.nanos > nanosPerDay {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit is too large to be used for truncation"))
	}
	nod := floorMod(i.seconds, secondsPerDay)*nanosPerSecond + int64(i.nanos)
	result := floorDiv(nod, u.nanos) * u.nanos
	return i.PlusNanos(result - nod)
}

// ToString is ISO-8601 in UTC, with the fraction in 3, 6 or 9 digits.
func (i *Instant) ToString() string {
	ldt := LocalDateTimeOfEpochSecond(i.seconds, 0, zoneUTC)
	s := ldt.date.ToString() + "T" + pad(int64(ldt.time.hour), 2) + ":" + pad(int64(ldt.time.minute), 2) + ":" + pad(int64(ldt.time.second), 2)
	if i.nanos != 0 {
		s += "." + fraction(i.nanos)
	}
	return s + "Z"
}

// Duration is java.time.Duration.
type Duration struct {
	seconds int64
	nanos   int32
}

var durationZero = &Duration{}

// DurationZero is Duration.ZERO.
func DurationZero() *Duration { return durationZero }

func (d *Duration) Class_() *Class { return durationClass }

func newDuration(sec, nano int64) *Duration {
	sec += floorDiv(nano, nanosPerSecond)
	return &Duration{sec, int32(floorMod(nano, nanosPerSecond))}
}

func DurationOfDays(n int64) *Duration    { return &Duration{MathMultiplyExactLong(n, 86400), 0} }
func DurationOfHours(n int64) *Duration   { return &Duration{MathMultiplyExactLong(n, 3600), 0} }
func DurationOfMinutes(n int64) *Duration { return &Duration{MathMultiplyExactLong(n, 60), 0} }
func DurationOfSeconds(n int64) *Duration { return &Duration{n, 0} }
func DurationOfSecondsNanos(n, adj int64) *Duration {
	return newDuration(n, adj)
}
func DurationOfMillis(n int64) *Duration {
	return newDuration(floorDiv(n, 1000), floorMod(n, 1000)*1000000)
}
func DurationOfNanos(n int64) *Duration { return newDuration(0, n) }

// DurationOf is Duration.of(long, TemporalUnit).
func DurationOf(n int64, u *ChronoUnit) *Duration {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	if u.nanos == 0 || u.nanos > nanosPerDay {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit must not have an estimated duration"))
	}
	if u.nanos >= nanosPerSecond {
		return &Duration{MathMultiplyExactLong(n, u.nanos/nanosPerSecond), 0}
	}
	return newDuration(n/(nanosPerSecond/u.nanos), n%(nanosPerSecond/u.nanos)*u.nanos)
}

// DurationBetween is Duration.between(Temporal, Temporal).
func DurationBetween(a, b any) *Duration {
	switch x := nonNullArg(a).(type) {
	case *Instant:
		y, ok := nonNullArg(b).(*Instant)
		if !ok {
			panic(NewDateTimeException("Unable to obtain Instant from TemporalAccessor"))
		}
		return newDuration(y.seconds-x.seconds, int64(y.nanos-x.nanos))
	case *LocalDateTime:
		y := temporalDateTime(b)
		days := y.date.ToEpochDay() - x.date.ToEpochDay()
		return newDuration(days*secondsPerDay, y.time.nanoOfDay()-x.time.nanoOfDay())
	case *LocalTime:
		y, ok := nonNullArg(b).(*LocalTime)
		if !ok {
			panic(NewDateTimeException("Unable to obtain LocalTime from TemporalAccessor"))
		}
		return newDuration(0, y.nanoOfDay()-x.nanoOfDay())
	case *LocalDate:
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unsupported unit: Seconds"))
	case *ZonedDateTime:
		y := temporalZoned(b)
		return newDuration(y.ToEpochSecond()-x.ToEpochSecond(), int64(y.ldt.time.nano-x.ldt.time.nano))
	}
	panic(NewDateTimeException("Unsupported temporal"))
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

func (d *Duration) Plus(o *Duration) *Duration {
	return newDuration(MathAddExactLong(d.seconds, o.seconds), int64(d.nanos)+int64(o.nanos))
}
func (d *Duration) Minus(o *Duration) *Duration {
	return newDuration(MathSubtractExactLong(d.seconds, o.seconds), int64(d.nanos)-int64(o.nanos))
}
func (d *Duration) PlusDays(n int64) *Duration    { return d.Plus(DurationOfDays(n)) }
func (d *Duration) PlusHours(n int64) *Duration   { return d.Plus(DurationOfHours(n)) }
func (d *Duration) PlusMinutes(n int64) *Duration { return d.Plus(DurationOfMinutes(n)) }
func (d *Duration) PlusSeconds(n int64) *Duration { return d.Plus(DurationOfSeconds(n)) }
func (d *Duration) PlusMillis(n int64) *Duration  { return d.Plus(DurationOfMillis(n)) }
func (d *Duration) PlusNanos(n int64) *Duration   { return d.Plus(DurationOfNanos(n)) }
func (d *Duration) MinusDays(n int64) *Duration   { return d.Minus(DurationOfDays(n)) }
func (d *Duration) MinusHours(n int64) *Duration  { return d.Minus(DurationOfHours(n)) }
func (d *Duration) MinusMinutes(n int64) *Duration {
	return d.Minus(DurationOfMinutes(n))
}
func (d *Duration) MinusSeconds(n int64) *Duration { return d.Minus(DurationOfSeconds(n)) }
func (d *Duration) MinusMillis(n int64) *Duration  { return d.Minus(DurationOfMillis(n)) }
func (d *Duration) Negated() *Duration             { return d.MultipliedBy(-1) }
func (d *Duration) Abs() *Duration {
	if d.IsNegative() {
		return d.Negated()
	}
	return d
}

// MultipliedBy is Duration.multipliedBy.
func (d *Duration) MultipliedBy(n int64) *Duration {
	switch n {
	case 0:
		return durationZero
	case 1:
		return d
	}
	total := newBigNanos(d.seconds, d.nanos)
	total.Mul(total, bigInt(n))
	return durationOfBigNanos(total)
}

// DividedBy is Duration.dividedBy(long).
func (d *Duration) DividedBy(n int64) *Duration {
	if n == 0 {
		panic(NewArithmeticException("Cannot divide by zero"))
	}
	if n == 1 {
		return d
	}
	total := newBigNanos(d.seconds, d.nanos)
	total.Quo(total, bigInt(n))
	return durationOfBigNanos(total)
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

// ToString is ISO-8601: PTnHnMn.nS.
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
	var b strings.Builder
	b.WriteString("PT")
	if hours != 0 {
		b.WriteString(LongToString(hours) + "H")
	}
	if minutes != 0 {
		b.WriteString(IntToString(minutes) + "M")
	}
	if secs == 0 && d.nanos == 0 && b.Len() > 2 {
		return b.String()
	}
	if d.seconds < 0 && d.nanos > 0 {
		if secs == 0 {
			b.WriteString("-0")
		} else {
			b.WriteString(IntToString(secs))
		}
	} else {
		b.WriteString(IntToString(secs))
	}
	if d.nanos > 0 {
		var frac string
		if d.seconds < 0 {
			frac = pad(2*nanosPerSecond-int64(d.nanos), 10)[1:]
		} else {
			frac = pad(int64(d.nanos)+nanosPerSecond, 10)[1:]
		}
		frac = strings.TrimRight(frac, "0")
		b.WriteString("." + frac)
	}
	b.WriteString("S")
	return b.String()
}
