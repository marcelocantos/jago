// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

// ChronoField with the JDK's value ranges, the TemporalAccessor side of
// the java.time values (get, getLong, isSupported, the TemporalQueries
// and the from() methods built on them), and TemporalAmount.addTo for
// Duration and Period.

// ChronoField is java.time.temporal.ChronoField.
type ChronoField struct {
	Enum
	text string
	// The ValueRange: smallest and largest minimum and maximum.
	minS, minL, maxS, maxL int64
}

var chronoFields = rtEnum[ChronoField]("NANO_OF_SECOND", "NANO_OF_DAY", "MICRO_OF_SECOND", "MICRO_OF_DAY", "MILLI_OF_SECOND", "MILLI_OF_DAY",
	"SECOND_OF_MINUTE", "SECOND_OF_DAY", "MINUTE_OF_HOUR", "MINUTE_OF_DAY", "HOUR_OF_AMPM", "CLOCK_HOUR_OF_AMPM", "HOUR_OF_DAY", "CLOCK_HOUR_OF_DAY",
	"AMPM_OF_DAY", "DAY_OF_WEEK", "ALIGNED_DAY_OF_WEEK_IN_MONTH", "ALIGNED_DAY_OF_WEEK_IN_YEAR", "DAY_OF_MONTH", "DAY_OF_YEAR", "EPOCH_DAY",
	"ALIGNED_WEEK_OF_MONTH", "ALIGNED_WEEK_OF_YEAR", "MONTH_OF_YEAR", "PROLEPTIC_MONTH", "YEAR_OF_ERA", "YEAR", "ERA", "INSTANT_SECONDS", "OFFSET_SECONDS")

var chronoFieldClass = jdkEnumClass("java.time.temporal.ChronoField", enumAnys(chronoFields))

func init() {
	type r struct {
		text                   string
		minS, minL, maxS, maxL int64
	}
	ranges := []r{
		{"NanoOfSecond", 0, 0, 999_999_999, 999_999_999},
		{"NanoOfDay", 0, 0, 86400*1000_000_000 - 1, 86400*1000_000_000 - 1},
		{"MicroOfSecond", 0, 0, 999_999, 999_999},
		{"MicroOfDay", 0, 0, 86400*1000_000 - 1, 86400*1000_000 - 1},
		{"MilliOfSecond", 0, 0, 999, 999},
		{"MilliOfDay", 0, 0, 86400*1000 - 1, 86400*1000 - 1},
		{"SecondOfMinute", 0, 0, 59, 59},
		{"SecondOfDay", 0, 0, 86400 - 1, 86400 - 1},
		{"MinuteOfHour", 0, 0, 59, 59},
		{"MinuteOfDay", 0, 0, 24*60 - 1, 24*60 - 1},
		{"HourOfAmPm", 0, 0, 11, 11},
		{"ClockHourOfAmPm", 1, 1, 12, 12},
		{"HourOfDay", 0, 0, 23, 23},
		{"ClockHourOfDay", 1, 1, 24, 24},
		{"AmPmOfDay", 0, 0, 1, 1},
		{"DayOfWeek", 1, 1, 7, 7},
		{"AlignedDayOfWeekInMonth", 1, 1, 7, 7},
		{"AlignedDayOfWeekInYear", 1, 1, 7, 7},
		{"DayOfMonth", 1, 1, 28, 31},
		{"DayOfYear", 1, 1, 365, 366},
		{"EpochDay", -365243219162, -365243219162, 365241780471, 365241780471},
		{"AlignedWeekOfMonth", 1, 1, 4, 5},
		{"AlignedWeekOfYear", 1, 1, 53, 53},
		{"MonthOfYear", 1, 1, 12, 12},
		{"ProlepticMonth", yearMin * 12, yearMin * 12, yearMax*12 + 11, yearMax*12 + 11},
		{"YearOfEra", 1, 1, yearMax, yearMax + 1},
		{"Year", yearMin, yearMin, yearMax, yearMax},
		{"Era", 0, 0, 1, 1},
		{"InstantSeconds", math.MinInt64, math.MinInt64, math.MaxInt64, math.MaxInt64},
		{"OffsetSeconds", -18 * 3600, -18 * 3600, 18 * 3600, 18 * 3600},
	}
	for i, f := range chronoFields {
		x := ranges[i]
		f.text, f.minS, f.minL, f.maxS, f.maxL = x.text, x.minS, x.minL, x.maxS, x.maxL
	}
}

func (f *ChronoField) Class_() *Class { return chronoFieldClass }

// ToString is ChronoField.toString: the display name, "HourOfDay".
func (f *ChronoField) ToString() string { return f.text }

// ChronoFieldValues is ChronoField.values().
func ChronoFieldValues() []*ChronoField { return append([]*ChronoField{}, chronoFields...) }

// The constants of ChronoField.
var (
	ChronoFieldNanoOfSecond  = chronoFields[0]
	ChronoFieldNanoOfDay     = chronoFields[1]
	ChronoFieldMicroOfSecond = chronoFields[2]
	ChronoFieldMicroOfDay    = chronoFields[3]
	ChronoFieldMilliOfSecond = chronoFields[4]
	ChronoFieldMilliOfDay    = chronoFields[5]
	ChronoFieldSecondOfMin   = chronoFields[6]
	ChronoFieldSecondOfDay   = chronoFields[7]
	ChronoFieldMinuteOfHour  = chronoFields[8]
	ChronoFieldMinuteOfDay   = chronoFields[9]
	ChronoFieldHourOfAmPm    = chronoFields[10]
	ChronoFieldClockHourAmPm = chronoFields[11]
	ChronoFieldHourOfDay     = chronoFields[12]
	ChronoFieldClockHourDay  = chronoFields[13]
	ChronoFieldAmPmOfDay     = chronoFields[14]
	ChronoFieldDayOfWeek     = chronoFields[15]
	ChronoFieldDayOfMonth    = chronoFields[18]
	ChronoFieldDayOfYear     = chronoFields[19]
	ChronoFieldMonthOfYear   = chronoFields[23]
	ChronoFieldYear          = chronoFields[26]

	fieldNanoOfSecond   = chronoFields[0]
	fieldNanoOfDay      = chronoFields[1]
	fieldMicroOfSecond  = chronoFields[2]
	fieldMicroOfDay     = chronoFields[3]
	fieldMilliOfSecond  = chronoFields[4]
	fieldMilliOfDay     = chronoFields[5]
	fieldSecondOfMinute = chronoFields[6]
	fieldSecondOfDay    = chronoFields[7]
	fieldMinuteOfHour   = chronoFields[8]
	fieldMinuteOfDay    = chronoFields[9]
	fieldHourOfAmPm     = chronoFields[10]
	fieldClockHourAmPm  = chronoFields[11]
	fieldHourOfDay      = chronoFields[12]
	fieldClockHourDay   = chronoFields[13]
	fieldAmPmOfDay      = chronoFields[14]
	fieldDayOfWeek      = chronoFields[15]
	fieldAlignedDoWM    = chronoFields[16]
	fieldAlignedDoWY    = chronoFields[17]
	fieldDayOfMonth     = chronoFields[18]
	fieldDayOfYear      = chronoFields[19]
	fieldEpochDay       = chronoFields[20]
	fieldAlignedWoM     = chronoFields[21]
	fieldAlignedWoY     = chronoFields[22]
	fieldMonthOfYear    = chronoFields[23]
	fieldProlepticMonth = chronoFields[24]
	fieldYearOfEra      = chronoFields[25]
	fieldYear           = chronoFields[26]
	fieldEra            = chronoFields[27]
	fieldInstantSeconds = chronoFields[28]
	fieldOffsetSeconds  = chronoFields[29]
)

func (f *ChronoField) isTimeBased() bool {
	return f != fieldQuarterOfYear && f.ordinal < fieldDayOfWeek.ordinal
}
func (f *ChronoField) isDateBased() bool {
	return f == fieldQuarterOfYear || f.ordinal >= fieldDayOfWeek.ordinal && f.ordinal <= fieldEra.ordinal
}

// rangeString is ValueRange.toString.
func (f *ChronoField) rangeString() string {
	s := LongToString(f.minS)
	if f.minS != f.minL {
		s += "/" + LongToString(f.minL)
	}
	s += " - " + LongToString(f.maxS)
	if f.maxS != f.maxL {
		s += "/" + LongToString(f.maxL)
	}
	return s
}

func (f *ChronoField) invalid(v int64) Throwable {
	return NewDateTimeException("Invalid value for " + f.text + " (valid values " + f.rangeString() + "): " + LongToString(v))
}

// checkValidValue is ChronoField.checkValidValue: the field's own
// range.
func (f *ChronoField) checkValidValue(v int64) int64 {
	if v < f.minS || v > f.maxL {
		panic(f.invalid(v))
	}
	return v
}

// checkValidIntValue is ChronoField.checkValidIntValue.
func (f *ChronoField) checkValidIntValue(v int64) int32 {
	isInt := f.minS >= math.MinInt32 && f.maxL <= math.MaxInt32
	if !isInt || v < f.minS || v > f.maxL {
		panic(f.invalid(v))
	}
	return int32(v)
}

func (f *ChronoField) unsupported() Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Unsupported field: "+f.text)
}

func (f *ChronoField) needGetLong() Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Invalid field '"+f.text+"' for get() method, use getLong() instead")
}

func needField(f *ChronoField) *ChronoField {
	if f == nil {
		panic(NewNullPointerException("field"))
	}
	return f
}

// get0 is LocalTime.get0.
func (t *LocalTime) get0(f *ChronoField) int32 {
	switch f {
	case fieldNanoOfSecond:
		return t.nano
	case fieldNanoOfDay, fieldMicroOfDay:
		panic(f.needGetLong())
	case fieldMicroOfSecond:
		return t.nano / 1000
	case fieldMilliOfSecond:
		return t.nano / 1000_000
	case fieldMilliOfDay:
		return int32(t.nanoOfDay() / 1000_000)
	case fieldSecondOfMinute:
		return t.second
	case fieldSecondOfDay:
		return t.ToSecondOfDay()
	case fieldMinuteOfHour:
		return t.minute
	case fieldMinuteOfDay:
		return t.hour*60 + t.minute
	case fieldHourOfAmPm:
		return t.hour % 12
	case fieldClockHourAmPm:
		ham := t.hour % 12
		if ham%12 == 0 {
			return 12
		}
		return ham
	case fieldHourOfDay:
		return t.hour
	case fieldClockHourDay:
		if t.hour == 0 {
			return 24
		}
		return t.hour
	case fieldAmPmOfDay:
		return t.hour / 12
	}
	panic(f.unsupported())
}

// Get is LocalTime.get(TemporalField).
func (t *LocalTime) Get(f *ChronoField) int32 { return t.get0(needField(f)) }

// GetLong is LocalTime.getLong(TemporalField).
func (t *LocalTime) GetLong(f *ChronoField) int64 {
	switch needField(f) {
	case fieldNanoOfDay:
		return t.nanoOfDay()
	case fieldMicroOfDay:
		return t.nanoOfDay() / 1000
	}
	return int64(t.get0(f))
}

// get0 is LocalDate.get0.
func (d *LocalDate) get0(f *ChronoField) int32 {
	switch f {
	case fieldDayOfWeek:
		return d.GetDayOfWeek().GetValue()
	case fieldAlignedDoWM:
		return (d.day-1)%7 + 1
	case fieldAlignedDoWY:
		return (d.GetDayOfYear()-1)%7 + 1
	case fieldDayOfMonth:
		return d.day
	case fieldDayOfYear:
		return d.GetDayOfYear()
	case fieldEpochDay, fieldProlepticMonth:
		panic(f.needGetLong())
	case fieldAlignedWoM:
		return (d.day-1)/7 + 1
	case fieldAlignedWoY:
		return (d.GetDayOfYear()-1)/7 + 1
	case fieldMonthOfYear:
		return d.month
	case fieldYearOfEra:
		if d.year >= 1 {
			return d.year
		}
		return 1 - d.year
	case fieldYear:
		return d.year
	case fieldEra:
		return int32(d.era())
	}
	panic(f.unsupported())
}

// Get is LocalDate.get(TemporalField).
func (d *LocalDate) Get(f *ChronoField) int32 { return d.get0(needField(f)) }

// GetLong is LocalDate.getLong(TemporalField).
func (d *LocalDate) GetLong(f *ChronoField) int64 {
	switch needField(f) {
	case fieldEpochDay:
		return d.ToEpochDay()
	case fieldProlepticMonth:
		return d.prolepticMonth()
	}
	return int64(d.get0(f))
}

// Get is LocalDateTime.get(TemporalField).
func (d *LocalDateTime) Get(f *ChronoField) int32 {
	if needField(f).isTimeBased() {
		return d.time.Get(f)
	}
	return d.date.Get(f)
}

// GetLong is LocalDateTime.getLong(TemporalField).
func (d *LocalDateTime) GetLong(f *ChronoField) int64 {
	if needField(f).isTimeBased() {
		return d.time.GetLong(f)
	}
	return d.date.GetLong(f)
}

// Get is Instant.get(TemporalField).
func (i *Instant) Get(f *ChronoField) int32 {
	switch needField(f) {
	case fieldNanoOfSecond:
		return i.nanos
	case fieldMicroOfSecond:
		return i.nanos / 1000
	case fieldMilliOfSecond:
		return i.nanos / 1000_000
	}
	panic(f.unsupported())
}

// GetLong is Instant.getLong(TemporalField).
func (i *Instant) GetLong(f *ChronoField) int64 {
	if needField(f) == fieldInstantSeconds {
		return i.seconds
	}
	return int64(i.Get(f))
}

// Get is OffsetDateTime.get(TemporalField).
func (o *OffsetDateTime) Get(f *ChronoField) int32 {
	switch needField(f) {
	case fieldInstantSeconds:
		panic(f.needGetLong())
	case fieldOffsetSeconds:
		return o.off.seconds
	}
	return o.ldt.Get(f)
}

// GetLong is OffsetDateTime.getLong(TemporalField).
func (o *OffsetDateTime) GetLong(f *ChronoField) int64 {
	switch needField(f) {
	case fieldInstantSeconds:
		return o.ToEpochSecond()
	case fieldOffsetSeconds:
		return int64(o.off.seconds)
	}
	return o.ldt.GetLong(f)
}

// Get is ZonedDateTime.get(TemporalField).
func (z *ZonedDateTime) Get(f *ChronoField) int32 {
	switch needField(f) {
	case fieldInstantSeconds:
		panic(f.needGetLong())
	case fieldOffsetSeconds:
		return z.off.seconds
	}
	return z.ldt.Get(f)
}

// GetLong is ZonedDateTime.getLong(TemporalField).
func (z *ZonedDateTime) GetLong(f *ChronoField) int64 {
	switch needField(f) {
	case fieldInstantSeconds:
		return z.ToEpochSecond()
	case fieldOffsetSeconds:
		return int64(z.off.seconds)
	}
	return z.ldt.GetLong(f)
}

// temporalGetLong is TemporalAccessor.getLong on a runtime temporal.
func temporalGetLong(t any, f *ChronoField) int64 {
	switch x := t.(type) {
	case *LocalDate:
		return x.GetLong(f)
	case *LocalTime:
		return x.GetLong(f)
	case *LocalDateTime:
		return x.GetLong(f)
	case *Instant:
		return x.GetLong(f)
	case *OffsetDateTime:
		return x.GetLong(f)
	case *ZonedDateTime:
		return x.GetLong(f)
	case *ZoneOffset:
		if x.isOffset() {
			if f == fieldOffsetSeconds {
				return int64(x.seconds)
			}
			panic(f.unsupported())
		}
	case *DayOfWeek:
		if f == fieldDayOfWeek {
			return int64(x.GetValue())
		}
		panic(f.unsupported())
	case *Month:
		if f == fieldMonthOfYear {
			return int64(x.GetValue())
		}
		panic(f.unsupported())
	case *parsed:
		return x.getLong(f)
	}
	panic(NewUnsupportedOperationException("jago: TemporalAccessor.getLong on " + GetClass(t).GetName() + " is not modelled"))
}

// temporalGet is TemporalAccessor.get on a runtime temporal.
func temporalGet(t any, f *ChronoField) int32 {
	switch x := t.(type) {
	case *LocalDate:
		return x.Get(f)
	case *LocalTime:
		return x.Get(f)
	case *LocalDateTime:
		return x.Get(f)
	case *Instant:
		return x.Get(f)
	case *OffsetDateTime:
		return x.Get(f)
	case *ZonedDateTime:
		return x.Get(f)
	}
	return int32(temporalGetLong(t, f))
}

// temporalSupports is TemporalAccessor.isSupported(field).
func temporalSupports(t any, f *ChronoField) bool {
	switch x := t.(type) {
	case *LocalDate:
		return f.isDateBased()
	case *LocalTime:
		return f.isTimeBased()
	case *LocalDateTime:
		return f.isDateBased() || f.isTimeBased()
	case *Instant:
		return f == fieldInstantSeconds || f == fieldNanoOfSecond || f == fieldMicroOfSecond || f == fieldMilliOfSecond
	case *OffsetDateTime, *ZonedDateTime:
		return true
	case *ZoneOffset:
		return x.isOffset() && f == fieldOffsetSeconds
	case *DayOfWeek:
		return f == fieldDayOfWeek
	case *Month:
		return f == fieldMonthOfYear
	case *parsed:
		return x.isSupported(f)
	}
	return false
}

// The TemporalQueries.
func queryLocalDate(t any) *LocalDate {
	switch x := t.(type) {
	case *LocalDate:
		return x
	case *LocalDateTime:
		return x.date
	case *OffsetDateTime:
		return x.ldt.date
	case *ZonedDateTime:
		return x.ldt.date
	case *parsed:
		return x.date
	}
	return nil
}

func queryLocalTime(t any) *LocalTime {
	switch x := t.(type) {
	case *LocalTime:
		return x
	case *LocalDateTime:
		return x.time
	case *OffsetDateTime:
		return x.ldt.time
	case *ZonedDateTime:
		return x.ldt.time
	case *parsed:
		return x.time
	}
	return nil
}

// queryOffset is TemporalQueries.offset().
func queryOffset(t any) *ZoneOffset {
	switch x := t.(type) {
	case *OffsetDateTime:
		return x.off
	case *ZonedDateTime:
		return x.off
	case *ZoneOffset:
		if x.isOffset() {
			return x
		}
	case *parsed:
		if x.isSupported(fieldOffsetSeconds) {
			return ZoneOffsetOfTotalSeconds(int32(x.getLong(fieldOffsetSeconds)))
		}
		if x.zone != nil && x.zone.isOffset() {
			return x.zone
		}
	}
	return nil
}

// queryZone is TemporalQueries.zone(): the zone id, else the offset.
func queryZone(t any) *ZoneOffset {
	switch x := t.(type) {
	case *ZonedDateTime:
		return x.zone
	case *parsed:
		if x.zone != nil {
			return x.zone
		}
	}
	return queryOffset(t)
}

func unableToObtain(what string, t any) string {
	return "Unable to obtain " + what + " from TemporalAccessor: " + Str(t) + " of type " + GetClass(t).GetName()
}

func newDateTimeExceptionCause(msg string, cause Throwable) Throwable {
	return New2((*DateTimeException).InitMC, msg, cause)
}

// catchDateTime runs f and wraps a DateTimeException it throws as the
// DateTimeException wrap makes of it.
func catchDateTime(f func(), wrap func(Throwable) Throwable) {
	defer func() {
		if r := recover(); r != nil {
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			if _, ok := t.Self().(interface{ As_DateTimeException() *DateTimeException }); !ok {
				panic(r)
			}
			panic(wrap(t))
		}
	}()
	f()
}

// tryDateTime runs f and returns the DateTimeException it throws, or
// nil; any other throw goes on.
func tryDateTime(f func()) (caught Throwable) {
	defer func() {
		if r := recover(); r != nil {
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			if _, ok := t.Self().(interface{ As_DateTimeException() *DateTimeException }); !ok {
				panic(r)
			}
			caught = t
		}
	}()
	f()
	return nil
}

// localDateFrom is LocalDate.from(TemporalAccessor).
func localDateFrom(t any) *LocalDate {
	d := queryLocalDate(nonNullArgNamed(t, "temporal"))
	if d == nil {
		panic(NewDateTimeException(unableToObtain("LocalDate", t)))
	}
	return d
}

// localTimeFrom is LocalTime.from(TemporalAccessor).
func localTimeFrom(t any) *LocalTime {
	lt := queryLocalTime(nonNullArgNamed(t, "temporal"))
	if lt == nil {
		panic(NewDateTimeException(unableToObtain("LocalTime", t)))
	}
	return lt
}

// localDateTimeFrom is LocalDateTime.from(TemporalAccessor).
func localDateTimeFrom(t any) (out *LocalDateTime) {
	switch x := nonNullArg(t).(type) {
	case *LocalDateTime:
		return x
	case *ZonedDateTime:
		return x.ldt
	case *OffsetDateTime:
		return x.ldt
	}
	catchDateTime(func() {
		out = &LocalDateTime{localDateFrom(t), localTimeFrom(t)}
	}, func(c Throwable) Throwable { return newDateTimeExceptionCause(unableToObtain("LocalDateTime", t), c) })
	return out
}

// instantFrom is Instant.from(TemporalAccessor).
func instantFrom(t any) (out *Instant) {
	if i, ok := t.(*Instant); ok {
		return i
	}
	nonNullArgNamed(t, "temporal")
	catchDateTime(func() {
		secs := temporalGetLong(t, fieldInstantSeconds)
		nos := temporalGet(t, fieldNanoOfSecond)
		out = InstantOfEpochSecondNanos(secs, int64(nos))
	}, func(c Throwable) Throwable { return newDateTimeExceptionCause(unableToObtain("Instant", t), c) })
	return out
}

// zoneOffsetFrom is ZoneOffset.from(TemporalAccessor).
func zoneOffsetFrom(t any) *ZoneOffset {
	o := queryOffset(nonNullArgNamed(t, "temporal"))
	if o == nil {
		panic(NewDateTimeException(unableToObtain("ZoneOffset", t)))
	}
	return o
}

// zoneIdFrom is ZoneId.from(TemporalAccessor).
func zoneIdFrom(t any) *ZoneOffset {
	z := queryZone(nonNullArgNamed(t, "temporal"))
	if z == nil {
		panic(NewDateTimeException(unableToObtain("ZoneId", t)))
	}
	return z
}

// offsetDateTimeFrom is OffsetDateTime.from(TemporalAccessor).
func offsetDateTimeFrom(t any) (out *OffsetDateTime) {
	if o, ok := t.(*OffsetDateTime); ok {
		return o
	}
	nonNullArg(t)
	catchDateTime(func() {
		off := zoneOffsetFrom(t)
		d, lt := queryLocalDate(t), queryLocalTime(t)
		if d != nil && lt != nil {
			out = &OffsetDateTime{&LocalDateTime{d, lt}, off}
			return
		}
		out = OffsetDateTimeOfInstant(instantFrom(t), off)
	}, func(c Throwable) Throwable { return newDateTimeExceptionCause(unableToObtain("OffsetDateTime", t), c) })
	return out
}

// zonedDateTimeFrom is ZonedDateTime.from(TemporalAccessor).
func zonedDateTimeFrom(t any) (out *ZonedDateTime) {
	if z, ok := t.(*ZonedDateTime); ok {
		return z
	}
	nonNullArg(t)
	catchDateTime(func() {
		zone := zoneIdFrom(t)
		if temporalSupports(t, fieldInstantSeconds) {
			secs := temporalGetLong(t, fieldInstantSeconds)
			nos := temporalGet(t, fieldNanoOfSecond)
			out = zonedCreate(secs, nos, zone)
			return
		}
		out = ZonedDateTimeOfParts(localDateFrom(t), localTimeFrom(t), zone)
	}, func(c Throwable) Throwable { return newDateTimeExceptionCause(unableToObtain("ZonedDateTime", t), c) })
	return out
}

func nonNullArgNamed(x any, name string) any {
	if x == nil {
		panic(NewNullPointerException(name))
	}
	return x
}

// DayOfWeekFrom is DayOfWeek.from(TemporalAccessor).
func DayOfWeekFrom(t any) (out *DayOfWeek) {
	if d, ok := t.(*DayOfWeek); ok {
		return d
	}
	nonNullArgNamed(t, "temporal")
	catchDateTime(func() {
		out = DayOfWeekOf(temporalGet(t, fieldDayOfWeek))
	}, func(c Throwable) Throwable { return newDateTimeExceptionCause(unableToObtain("DayOfWeek", t), c) })
	return out
}

// temporalPlus is Temporal.plus(long, TemporalUnit) on a runtime
// temporal.
func temporalPlus(t any, n int64, u *ChronoUnit) any {
	switch x := t.(type) {
	case *LocalDate:
		return x.Plus(n, u)
	case *LocalTime:
		return x.Plus(n, u)
	case *LocalDateTime:
		return x.Plus(n, u)
	case *Instant:
		return x.Plus(n, u)
	case *OffsetDateTime:
		return x.Plus(n, u)
	case *ZonedDateTime:
		return x.Plus(n, u)
	}
	panic(NewUnsupportedOperationException("jago: Temporal.plus on " + GetClass(t).GetName() + " is not modelled"))
}

// temporalMinus is Temporal.minus(long, TemporalUnit).
func temporalMinus(t any, n int64, u *ChronoUnit) any {
	switch x := t.(type) {
	case *LocalDate:
		return x.Minus(n, u)
	case *LocalTime:
		return x.Minus(n, u)
	case *LocalDateTime:
		return x.Minus(n, u)
	case *Instant:
		return x.Minus(n, u)
	case *OffsetDateTime:
		return x.Minus(n, u)
	case *ZonedDateTime:
		return x.Minus(n, u)
	}
	panic(NewUnsupportedOperationException("jago: Temporal.minus on " + GetClass(t).GetName() + " is not modelled"))
}

// amountAddTo is TemporalAmount.addTo for a Duration or a Period.
func amountAddTo(a, t any) any {
	switch x := a.(type) {
	case *Duration:
		if x.seconds != 0 {
			t = temporalPlus(t, x.seconds, ChronoUnitSeconds)
		}
		if x.nanos != 0 {
			t = temporalPlus(t, int64(x.nanos), ChronoUnitNanos)
		}
		return t
	case *Period:
		nonNullArgNamed(t, "temporal")
		if x.months == 0 {
			if x.years != 0 {
				t = temporalPlus(t, int64(x.years), ChronoUnitYears)
			}
		} else if tm := x.ToTotalMonths(); tm != 0 {
			t = temporalPlus(t, tm, ChronoUnitMonths)
		}
		if x.days != 0 {
			t = temporalPlus(t, int64(x.days), ChronoUnitDays)
		}
		return t
	}
	panic(NewUnsupportedOperationException("jago: a TemporalAmount other than Duration and Period is not modelled"))
}

// amountSubtractFrom is TemporalAmount.subtractFrom.
func amountSubtractFrom(a, t any) any {
	switch x := a.(type) {
	case *Duration:
		if x.seconds != 0 {
			t = temporalMinus(t, x.seconds, ChronoUnitSeconds)
		}
		if x.nanos != 0 {
			t = temporalMinus(t, int64(x.nanos), ChronoUnitNanos)
		}
		return t
	case *Period:
		nonNullArgNamed(t, "temporal")
		if x.months == 0 {
			if x.years != 0 {
				t = temporalMinus(t, int64(x.years), ChronoUnitYears)
			}
		} else if tm := x.ToTotalMonths(); tm != 0 {
			t = temporalMinus(t, tm, ChronoUnitMonths)
		}
		if x.days != 0 {
			t = temporalMinus(t, int64(x.days), ChronoUnitDays)
		}
		return t
	}
	panic(NewUnsupportedOperationException("jago: a TemporalAmount other than Duration and Period is not modelled"))
}

// InstantMAX and InstantMIN are Instant.MAX and Instant.MIN.
var (
	instantMaxV = &Instant{instantMax, 999999999}
	instantMinV = &Instant{instantMin, 0}
)

func InstantMAX() *Instant { return instantMaxV }
func InstantMIN() *Instant { return instantMinV }

// PlusAmount is Instant.plus(TemporalAmount).
func (i *Instant) PlusAmount(a any) *Instant {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountAddTo(a, i).(*Instant)
}

// MinusAmount is Instant.minus(TemporalAmount).
func (i *Instant) MinusAmount(a any) *Instant {
	if a == nil {
		panic(NewNullPointerException(NullString))
	}
	return amountSubtractFrom(a, i).(*Instant)
}
