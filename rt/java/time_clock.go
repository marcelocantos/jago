// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

// LocalTime and LocalDateTime (🎯T36, D-time; sources in time.go).

// LocalTimeMidnight is LocalTime.MIDNIGHT.
func LocalTimeMidnight() *LocalTime { return localMidnight }

// LocalTimeNoon is LocalTime.NOON.
func LocalTimeNoon() *LocalTime { return localNoon }

// Class_ is Object.getClass.
func (t *LocalTime) Class_() *Class { return localTimeClass }

// LocalTimeOf is LocalTime.of(int, int, int, int): each field is checked
// against its range, in order.
func LocalTimeOf(hour, minute, second, nano int32) *LocalTime {
	fieldHourOfDay.checkValidValue(int64(hour))
	fieldMinuteOfHour.checkValidValue(int64(minute))
	fieldSecondOfMinute.checkValidValue(int64(second))
	fieldNanoOfSecond.checkValidValue(int64(nano))
	return &LocalTime{hour, minute, second, nano}
}

// localTimeOfNanoOfDay is LocalTime.ofNanoOfDay.
func localTimeOfNanoOfDay(n int64) *LocalTime {
	if n < 0 || n >= nanosPerDay {
		fieldNanoOfDay.checkValidValue(n)
	}
	secs := n / nanosPerSecond
	h := secs / 3600
	rem := secs - h*3600
	m := rem / 60
	return &LocalTime{int32(h), int32(m), int32(rem - m*60), int32(n - secs*nanosPerSecond)}
}

// LocalTimeOfSecondOfDay is LocalTime.ofSecondOfDay.
func LocalTimeOfSecondOfDay(s int64) *LocalTime {
	fieldSecondOfDay.checkValidValue(s)
	return &LocalTime{int32(s / 3600), int32(s % 3600 / 60), int32(s % 60), 0}
}

func (t *LocalTime) nanoOfDay() int64 {
	return int64(t.hour)*nanosPerHour + int64(t.minute)*nanosPerMinute + int64(t.second)*nanosPerSecond + int64(t.nano)
}

// GetHour is LocalTime.getHour.
func (t *LocalTime) GetHour() int32 { return t.hour }

// GetMinute is LocalTime.getMinute.
func (t *LocalTime) GetMinute() int32 { return t.minute }

// GetSecond is LocalTime.getSecond.
func (t *LocalTime) GetSecond() int32 { return t.second }

// GetNano is LocalTime.getNano.
func (t *LocalTime) GetNano() int32 { return t.nano }

// ToSecondOfDay is LocalTime.toSecondOfDay.
func (t *LocalTime) ToSecondOfDay() int32 { return t.hour*3600 + t.minute*60 + t.second }

// ToNanoOfDay is LocalTime.toNanoOfDay.
func (t *LocalTime) ToNanoOfDay() int64 { return t.nanoOfDay() }

// PlusHours is LocalTime.plusHours.
func (t *LocalTime) PlusHours(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	h := (int32(n%hoursPerDay) + t.hour + 24) % 24
	return &LocalTime{h, t.minute, t.second, t.nano}
}

// PlusMinutes is LocalTime.plusMinutes.
func (t *LocalTime) PlusMinutes(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	m := (int32(n%minutesPerDay) + t.hour*60 + t.minute + 1440) % 1440
	return &LocalTime{m / 60, m % 60, t.second, t.nano}
}

// PlusSeconds is LocalTime.plusSeconds.
func (t *LocalTime) PlusSeconds(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	s := (int32(n%secondsPerDay) + t.ToSecondOfDay() + 86400) % 86400
	return &LocalTime{s / 3600, s % 3600 / 60, s % 60, t.nano}
}

// PlusNanos is LocalTime.plusNanos: the day wraps.
func (t *LocalTime) PlusNanos(n int64) *LocalTime {
	if n == 0 {
		return t
	}
	return localTimeOfNanoOfDay((n%nanosPerDay + t.nanoOfDay() + nanosPerDay) % nanosPerDay)
}

// MinusHours is LocalTime.minusHours.
func (t *LocalTime) MinusHours(n int64) *LocalTime { return t.PlusHours(-(n % hoursPerDay)) }

// MinusMinutes is LocalTime.minusMinutes.
func (t *LocalTime) MinusMinutes(n int64) *LocalTime { return t.PlusMinutes(-(n % minutesPerDay)) }

// MinusSeconds is LocalTime.minusSeconds.
func (t *LocalTime) MinusSeconds(n int64) *LocalTime { return t.PlusSeconds(-(n % secondsPerDay)) }

// MinusNanos is LocalTime.minusNanos.
func (t *LocalTime) MinusNanos(n int64) *LocalTime { return t.PlusNanos(-(n % nanosPerDay)) }

// Plus is LocalTime.plus(long, TemporalUnit): time-based units only.
func (t *LocalTime) Plus(n int64, u *ChronoUnit) *LocalTime {
	switch needUnit(u).ordinal {
	case unitNanos:
		return t.PlusNanos(n)
	case unitMicros:
		return t.PlusNanos(n % microsPerDay * 1000)
	case unitMillis:
		return t.PlusNanos(n % millisPerDay * 1_000_000)
	case unitSeconds:
		return t.PlusSeconds(n)
	case unitMinutes:
		return t.PlusMinutes(n)
	case unitHours:
		return t.PlusHours(n)
	case unitHalfDays:
		return t.PlusHours(n % 2 * 12)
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

// WithHour is LocalTime.withHour.
func (t *LocalTime) WithHour(h int32) *LocalTime {
	fieldHourOfDay.checkValidValue(int64(h))
	return &LocalTime{h, t.minute, t.second, t.nano}
}

// WithMinute is LocalTime.withMinute.
func (t *LocalTime) WithMinute(m int32) *LocalTime {
	fieldMinuteOfHour.checkValidValue(int64(m))
	return &LocalTime{t.hour, m, t.second, t.nano}
}

// WithSecond is LocalTime.withSecond.
func (t *LocalTime) WithSecond(s int32) *LocalTime {
	fieldSecondOfMinute.checkValidValue(int64(s))
	return &LocalTime{t.hour, t.minute, s, t.nano}
}

// WithNano is LocalTime.withNano.
func (t *LocalTime) WithNano(n int32) *LocalTime {
	fieldNanoOfSecond.checkValidValue(int64(n))
	return &LocalTime{t.hour, t.minute, t.second, n}
}

func sign64(v int64) int32 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func (t *LocalTime) compare(o *LocalTime) int32 { return sign64(t.nanoOfDay() - o.nanoOfDay()) }

// CompareTo is LocalTime.compareTo.
func (t *LocalTime) CompareTo(other any) int32 {
	o, ok := other.(*LocalTime)
	if !ok {
		panic(NewNullPointerException(NullString))
	}
	return t.compare(o)
}

func nonNullLT(o *LocalTime) *LocalTime {
	if o == nil {
		panic(NewNullPointerException("other"))
	}
	return o
}

// IsBefore is LocalTime.isBefore.
func (t *LocalTime) IsBefore(o *LocalTime) bool { return t.compare(nonNullLT(o)) < 0 }

// IsAfter is LocalTime.isAfter.
func (t *LocalTime) IsAfter(o *LocalTime) bool { return t.compare(nonNullLT(o)) > 0 }

// Equals is LocalTime.equals.
func (t *LocalTime) Equals(other any) bool {
	o, ok := other.(*LocalTime)
	return ok && *t == *o
}

// HashCode is LocalTime.hashCode.
func (t *LocalTime) HashCode() int32 { return LongHashCode(t.nanoOfDay()) }

// appendFraction appends the digits after the point of a second's
// fraction: three, six or nine, whichever is the fewest that holds it.
func appendFraction(b []byte, nano int32) []byte {
	switch {
	case nano%1_000_000 == 0:
		return appendPad(b, int64(nano/1_000_000), 3)
	case nano%1000 == 0:
		return appendPad(b, int64(nano/1000), 6)
	}
	return appendPad(b, int64(nano), 9)
}

// appendTime appends HH:mm, then :ss and the fraction when they are
// not zero.
func appendTime(b []byte, hour, minute, second, nano int32) []byte {
	b = appendPad(b, int64(hour), 2)
	b = append(b, ':')
	b = appendPad(b, int64(minute), 2)
	if second > 0 || nano > 0 {
		b = append(b, ':')
		b = appendPad(b, int64(second), 2)
		if nano > 0 {
			b = append(b, '.')
			b = appendFraction(b, nano)
		}
	}
	return b
}

// ToString is LocalTime.toString.
func (t *LocalTime) ToString() string {
	var buf [18]byte
	return string(appendTime(buf[:0], t.hour, t.minute, t.second, t.nano))
}

// truncationNanos is the unit's length in nanoseconds when it can
// truncate a time of day.
func truncationNanos(u *ChronoUnit) int64 {
	if u.durSeconds > secondsPerDay {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit is too large to be used for truncation"))
	}
	n := u.durationNanos()
	if nanosPerDay%n != 0 {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Unit must divide into a standard day without remainder"))
	}
	return n
}

// TruncatedTo is LocalTime.truncatedTo.
func (t *LocalTime) TruncatedTo(u *ChronoUnit) *LocalTime {
	if needUnit(u) == ChronoUnitNanos {
		return t
	}
	n := truncationNanos(u)
	return localTimeOfNanoOfDay(t.nanoOfDay() / n * n)
}

// Until is LocalTime.until(end, unit) for a LocalTime end.
func (t *LocalTime) Until(end *LocalTime, u *ChronoUnit) int64 {
	diff := end.nanoOfDay() - t.nanoOfDay()
	switch needUnit(u).ordinal {
	case unitNanos:
		return diff
	case unitMicros:
		return diff / 1000
	case unitMillis:
		return diff / 1_000_000
	case unitSeconds:
		return diff / nanosPerSecond
	case unitMinutes:
		return diff / nanosPerMinute
	case unitHours:
		return diff / nanosPerHour
	case unitHalfDays:
		return diff / (12 * nanosPerHour)
	}
	panic(unsupportedUnit(u))
}

// UntilTemporal is LocalTime.until(Temporal, TemporalUnit).
func (t *LocalTime) UntilTemporal(end any, u *ChronoUnit) int64 {
	return t.Until(localTimeFrom(end), u)
}

// Format is LocalTime.format.
func (t *LocalTime) Format(f *DateTimeFormatter) string {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f.Format(t)
}

// LocalDateTime.

// Class_ is Object.getClass.
func (d *LocalDateTime) Class_() *Class { return localDateTimeClass }

// LocalDateTimeOf is LocalDateTime.of(int x 7): the date is made and
// checked before the time.
func LocalDateTimeOf(year, month, day, hour, minute, second, nano int32) *LocalDateTime {
	date := LocalDateOf(year, month, day)
	return &LocalDateTime{date, LocalTimeOf(hour, minute, second, nano)}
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

// LocalDateTimeOfEpochSecond is LocalDateTime.ofEpochSecond.
func LocalDateTimeOfEpochSecond(sec int64, nano int32, off *ZoneOffset) *LocalDateTime {
	fieldNanoOfSecond.checkValidValue(int64(nano))
	if off == nil {
		panic(NewNullPointerException("offset"))
	}
	local := sec + int64(off.seconds)
	date := LocalDateOfEpochDay(floorDiv(local, secondsPerDay))
	return &LocalDateTime{date, localTimeOfNanoOfDay(floorMod(local, secondsPerDay)*nanosPerSecond + int64(nano))}
}

// LocalDateTimeOfInstant is LocalDateTime.ofInstant.
func LocalDateTimeOfInstant(i *Instant, zone *ZoneOffset) *LocalDateTime {
	if i == nil {
		panic(NewNullPointerException("instant"))
	}
	if zone == nil {
		panic(NewNullPointerException("zone"))
	}
	return LocalDateTimeOfEpochSecond(i.seconds, i.nanos, zone.offsetAt(i.seconds))
}

// LocalDateTimeNow is LocalDateTime.now().
func LocalDateTimeNow() *LocalDateTime { return LocalDateTimeOfInstant(InstantNow(), DefaultZone) }

// ToLocalDate is LocalDateTime.toLocalDate.
func (d *LocalDateTime) ToLocalDate() *LocalDate { return d.date }

// ToLocalTime is LocalDateTime.toLocalTime.
func (d *LocalDateTime) ToLocalTime() *LocalTime { return d.time }

// GetYear is LocalDateTime.getYear.
func (d *LocalDateTime) GetYear() int32 { return d.date.year }

// GetMonthValue is LocalDateTime.getMonthValue.
func (d *LocalDateTime) GetMonthValue() int32 { return d.date.month }

// GetMonth is LocalDateTime.getMonth.
func (d *LocalDateTime) GetMonth() *Month { return d.date.GetMonth() }

// GetDayOfMonth is LocalDateTime.getDayOfMonth.
func (d *LocalDateTime) GetDayOfMonth() int32 { return d.date.day }

// GetDayOfWeek is LocalDateTime.getDayOfWeek.
func (d *LocalDateTime) GetDayOfWeek() *DayOfWeek { return d.date.GetDayOfWeek() }

// GetDayOfYear is LocalDateTime.getDayOfYear.
func (d *LocalDateTime) GetDayOfYear() int32 { return d.date.GetDayOfYear() }

// GetHour is LocalDateTime.getHour.
func (d *LocalDateTime) GetHour() int32 { return d.time.hour }

// GetMinute is LocalDateTime.getMinute.
func (d *LocalDateTime) GetMinute() int32 { return d.time.minute }

// GetSecond is LocalDateTime.getSecond.
func (d *LocalDateTime) GetSecond() int32 { return d.time.second }

// GetNano is LocalDateTime.getNano.
func (d *LocalDateTime) GetNano() int32 { return d.time.nano }

func (d *LocalDateTime) with(date *LocalDate, t *LocalTime) *LocalDateTime {
	if d.date == date && d.time == t {
		return d
	}
	return &LocalDateTime{date, t}
}

// shift moves the date-time by days whole days and then by nanos
// nanoseconds (under a day, either sign): the time of day wraps, and the
// day it carries joins the date, which is moved last.
func (d *LocalDateTime) shift(days, nanos int64) *LocalDateTime {
	if days|nanos == 0 {
		return d
	}
	cur := d.time.nanoOfDay()
	total := nanos + cur
	days += floorDiv(total, nanosPerDay)
	t := d.time
	if now := floorMod(total, nanosPerDay); now != cur {
		t = localTimeOfNanoOfDay(now)
	}
	return d.with(d.date.PlusDays(days), t)
}

// PlusDays is LocalDateTime.plusDays.
func (d *LocalDateTime) PlusDays(n int64) *LocalDateTime { return d.with(d.date.PlusDays(n), d.time) }

// PlusWeeks is LocalDateTime.plusWeeks.
func (d *LocalDateTime) PlusWeeks(n int64) *LocalDateTime {
	return d.with(d.date.PlusWeeks(n), d.time)
}

// PlusMonths is LocalDateTime.plusMonths.
func (d *LocalDateTime) PlusMonths(n int64) *LocalDateTime {
	return d.with(d.date.PlusMonths(n), d.time)
}

// PlusYears is LocalDateTime.plusYears.
func (d *LocalDateTime) PlusYears(n int64) *LocalDateTime {
	return d.with(d.date.PlusYears(n), d.time)
}

// PlusHours is LocalDateTime.plusHours.
func (d *LocalDateTime) PlusHours(n int64) *LocalDateTime {
	return d.shift(n/hoursPerDay, n%hoursPerDay*nanosPerHour)
}

// PlusMinutes is LocalDateTime.plusMinutes.
func (d *LocalDateTime) PlusMinutes(n int64) *LocalDateTime {
	return d.shift(n/minutesPerDay, n%minutesPerDay*nanosPerMinute)
}

// PlusSeconds is LocalDateTime.plusSeconds.
func (d *LocalDateTime) PlusSeconds(n int64) *LocalDateTime {
	return d.shift(n/secondsPerDay, n%secondsPerDay*nanosPerSecond)
}

// PlusNanos is LocalDateTime.plusNanos.
func (d *LocalDateTime) PlusNanos(n int64) *LocalDateTime {
	return d.shift(n/nanosPerDay, n%nanosPerDay)
}

// MinusDays is LocalDateTime.minusDays.
func (d *LocalDateTime) MinusDays(n int64) *LocalDateTime {
	return minusVia(n, (*LocalDateTime).PlusDays, d)
}

// MinusWeeks is LocalDateTime.minusWeeks.
func (d *LocalDateTime) MinusWeeks(n int64) *LocalDateTime {
	return minusVia(n, (*LocalDateTime).PlusWeeks, d)
}

// MinusMonths is LocalDateTime.minusMonths.
func (d *LocalDateTime) MinusMonths(n int64) *LocalDateTime {
	return minusVia(n, (*LocalDateTime).PlusMonths, d)
}

// MinusYears is LocalDateTime.minusYears.
func (d *LocalDateTime) MinusYears(n int64) *LocalDateTime {
	return minusVia(n, (*LocalDateTime).PlusYears, d)
}

// MinusHours is LocalDateTime.minusHours.
func (d *LocalDateTime) MinusHours(n int64) *LocalDateTime {
	return d.shift(-(n / hoursPerDay), -(n % hoursPerDay * nanosPerHour))
}

// MinusMinutes is LocalDateTime.minusMinutes.
func (d *LocalDateTime) MinusMinutes(n int64) *LocalDateTime {
	return d.shift(-(n / minutesPerDay), -(n % minutesPerDay * nanosPerMinute))
}

// MinusSeconds is LocalDateTime.minusSeconds.
func (d *LocalDateTime) MinusSeconds(n int64) *LocalDateTime {
	return d.shift(-(n / secondsPerDay), -(n % secondsPerDay * nanosPerSecond))
}

// MinusNanos is LocalDateTime.minusNanos.
func (d *LocalDateTime) MinusNanos(n int64) *LocalDateTime {
	return d.shift(-(n / nanosPerDay), -(n % nanosPerDay))
}

// Plus is LocalDateTime.plus(long, TemporalUnit): time-based units move
// the time, the others the date.
func (d *LocalDateTime) Plus(n int64, u *ChronoUnit) *LocalDateTime {
	switch needUnit(u).ordinal {
	case unitNanos:
		return d.PlusNanos(n)
	case unitMicros:
		return d.PlusDays(n / microsPerDay).PlusNanos(n % microsPerDay * 1000)
	case unitMillis:
		return d.PlusDays(n / millisPerDay).PlusNanos(n % millisPerDay * 1_000_000)
	case unitSeconds:
		return d.PlusSeconds(n)
	case unitMinutes:
		return d.PlusMinutes(n)
	case unitHours:
		return d.PlusHours(n)
	case unitHalfDays:
		return d.PlusDays(n / 256).PlusHours(n % 256 * 12)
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

// PlusDuration is LocalDateTime.plus(Duration): seconds, then nanos.
func (d *LocalDateTime) PlusDuration(x *Duration) *LocalDateTime {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountAddTo(x, d).(*LocalDateTime)
}

// MinusDuration is LocalDateTime.minus(Duration).
func (d *LocalDateTime) MinusDuration(x *Duration) *LocalDateTime {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountSubtractFrom(x, d).(*LocalDateTime)
}

// PlusAmount is LocalDateTime.plus(TemporalAmount): a Period moves the
// date, a Duration the time.
func (d *LocalDateTime) PlusAmount(a any) *LocalDateTime {
	if p, ok := a.(*Period); ok {
		return d.with(d.date.PlusPeriod(p), d.time)
	}
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountAddTo(a, d).(*LocalDateTime)
}

// MinusAmount is LocalDateTime.minus(TemporalAmount).
func (d *LocalDateTime) MinusAmount(a any) *LocalDateTime {
	if p, ok := a.(*Period); ok {
		return d.with(d.date.MinusPeriod(p), d.time)
	}
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountSubtractFrom(a, d).(*LocalDateTime)
}

// WithHour is LocalDateTime.withHour.
func (d *LocalDateTime) WithHour(h int32) *LocalDateTime { return d.with(d.date, d.time.WithHour(h)) }

// WithMinute is LocalDateTime.withMinute.
func (d *LocalDateTime) WithMinute(m int32) *LocalDateTime {
	return d.with(d.date, d.time.WithMinute(m))
}

// WithSecond is LocalDateTime.withSecond.
func (d *LocalDateTime) WithSecond(s int32) *LocalDateTime {
	return d.with(d.date, d.time.WithSecond(s))
}

// WithNano is LocalDateTime.withNano.
func (d *LocalDateTime) WithNano(n int32) *LocalDateTime { return d.with(d.date, d.time.WithNano(n)) }

// WithDayOfMonth is LocalDateTime.withDayOfMonth.
func (d *LocalDateTime) WithDayOfMonth(v int32) *LocalDateTime {
	return d.with(d.date.WithDayOfMonth(v), d.time)
}

// WithMonth is LocalDateTime.withMonth.
func (d *LocalDateTime) WithMonth(v int32) *LocalDateTime { return d.with(d.date.WithMonth(v), d.time) }

// WithYear is LocalDateTime.withYear.
func (d *LocalDateTime) WithYear(v int32) *LocalDateTime { return d.with(d.date.WithYear(v), d.time) }

// TruncatedTo is LocalDateTime.truncatedTo.
func (d *LocalDateTime) TruncatedTo(u *ChronoUnit) *LocalDateTime {
	return d.with(d.date, d.time.TruncatedTo(u))
}

func (d *LocalDateTime) compare(o *LocalDateTime) int32 {
	if c := d.date.compare(o.date); c != 0 {
		return c
	}
	return d.time.compare(o.time)
}

func needLocalDateTime(o any) *LocalDateTime {
	if o == nil {
		panic(NewNullPointerException(NullString))
	}
	return o.(*LocalDateTime)
}

// CompareTo is LocalDateTime.compareTo.
func (d *LocalDateTime) CompareTo(other any) int32 { return d.compare(needLocalDateTime(other)) }

// IsBefore is LocalDateTime.isBefore.
func (d *LocalDateTime) IsBefore(o any) bool { return d.compare(needLocalDateTime(o)) < 0 }

// IsAfter is LocalDateTime.isAfter.
func (d *LocalDateTime) IsAfter(o any) bool { return d.compare(needLocalDateTime(o)) > 0 }

// IsEqual is LocalDateTime.isEqual.
func (d *LocalDateTime) IsEqual(o any) bool { return d.compare(needLocalDateTime(o)) == 0 }

// Equals is LocalDateTime.equals.
func (d *LocalDateTime) Equals(other any) bool {
	o, ok := other.(*LocalDateTime)
	return ok && d.compare(o) == 0
}

// HashCode is LocalDateTime.hashCode.
func (d *LocalDateTime) HashCode() int32 { return d.date.HashCode() ^ d.time.HashCode() }

// ToString is LocalDateTime.toString: the date, T, the time.
func (d *LocalDateTime) ToString() string {
	var buf [40]byte
	b := appendDate(buf[:0], int64(d.date.year), d.date.month, d.date.day)
	b = append(b, 'T')
	t := d.time
	return string(appendTime(b, t.hour, t.minute, t.second, t.nano))
}

// ToEpochSecond is LocalDateTime.toEpochSecond.
func (d *LocalDateTime) ToEpochSecond(off *ZoneOffset) int64 {
	return d.date.ToEpochDay()*secondsPerDay + int64(d.time.ToSecondOfDay()) - int64(needOffset(off).seconds)
}

// ToInstant is LocalDateTime.toInstant.
func (d *LocalDateTime) ToInstant(off *ZoneOffset) *Instant {
	return InstantOfEpochSecond(d.ToEpochSecond(off)).withNanos(d.time.nano)
}

// Until is LocalDateTime.until(end, unit) for a LocalDateTime end. A
// time-based unit counts whole units of elapsed time (the days between,
// less one when the end's time of day has not reached ours); any other
// unit counts whole units of date, the end date pulled back or pushed
// forward a day when its time of day falls short.
func (d *LocalDateTime) Until(end *LocalDateTime, u *ChronoUnit) int64 {
	if needUnit(u).isTimeBased() {
		days := d.date.daysUntil(end.date)
		if days == 0 {
			return d.time.Until(end.time, u)
		}
		rem := end.time.nanoOfDay() - d.time.nanoOfDay()
		if days > 0 {
			days--
			rem += nanosPerDay
		} else {
			days++
			rem -= nanosPerDay
		}
		switch u.ordinal {
		case unitNanos:
			return addExact(mulExact(days, nanosPerDay), rem)
		case unitMicros:
			return addExact(mulExact(days, microsPerDay), rem/1000)
		case unitMillis:
			return addExact(mulExact(days, millisPerDay), rem/1_000_000)
		case unitSeconds:
			return addExact(mulExact(days, secondsPerDay), rem/nanosPerSecond)
		case unitMinutes:
			return addExact(mulExact(days, minutesPerDay), rem/nanosPerMinute)
		case unitHours:
			return addExact(mulExact(days, hoursPerDay), rem/nanosPerHour)
		}
		return addExact(mulExact(days, 2), rem/(12*nanosPerHour))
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

// Format is LocalDateTime.format.
func (d *LocalDateTime) Format(f *DateTimeFormatter) string {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f.Format(d)
}
