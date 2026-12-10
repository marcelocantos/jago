// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// ChronoField and the get methods of LocalTime, LocalDate and
// LocalDateTime that take a field, Instant.MAX/MIN and
// Instant.plus(TemporalAmount).

// ChronoField is java.time.temporal.ChronoField.
type ChronoField struct {
	Enum
	text string
}

var chronoFields = rtEnum[ChronoField]("NANO_OF_SECOND", "NANO_OF_DAY", "MICRO_OF_SECOND", "MICRO_OF_DAY", "MILLI_OF_SECOND", "MILLI_OF_DAY",
	"SECOND_OF_MINUTE", "SECOND_OF_DAY", "MINUTE_OF_HOUR", "MINUTE_OF_DAY", "HOUR_OF_AMPM", "CLOCK_HOUR_OF_AMPM", "HOUR_OF_DAY", "CLOCK_HOUR_OF_DAY",
	"AMPM_OF_DAY", "DAY_OF_WEEK", "ALIGNED_DAY_OF_WEEK_IN_MONTH", "ALIGNED_DAY_OF_WEEK_IN_YEAR", "DAY_OF_MONTH", "DAY_OF_YEAR", "EPOCH_DAY",
	"ALIGNED_WEEK_OF_MONTH", "ALIGNED_WEEK_OF_YEAR", "MONTH_OF_YEAR", "PROLEPTIC_MONTH", "YEAR_OF_ERA", "YEAR", "ERA", "INSTANT_SECONDS", "OFFSET_SECONDS")

var chronoFieldClass = jdkEnumClass("java.time.temporal.ChronoField", enumAnys(chronoFields))

func init() {
	texts := []string{"NanoOfSecond", "NanoOfDay", "MicroOfSecond", "MicroOfDay", "MilliOfSecond", "MilliOfDay", "SecondOfMinute", "SecondOfDay",
		"MinuteOfHour", "MinuteOfDay", "HourOfAmPm", "ClockHourOfAmPm", "HourOfDay", "ClockHourOfDay", "AmPmOfDay", "DayOfWeek",
		"AlignedDayOfWeekInMonth", "AlignedDayOfWeekInYear", "DayOfMonth", "DayOfYear", "EpochDay", "AlignedWeekOfMonth", "AlignedWeekOfYear",
		"MonthOfYear", "ProlepticMonth", "YearOfEra", "Year", "Era", "InstantSeconds", "OffsetSeconds"}
	for i, f := range chronoFields {
		f.text = texts[i]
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
)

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

// getLong0 is LocalTime.getLong's time fields.
func (t *LocalTime) getLong0(f *ChronoField) int64 {
	switch f {
	case ChronoFieldNanoOfSecond:
		return int64(t.nano)
	case ChronoFieldNanoOfDay:
		return t.ToNanoOfDay()
	case ChronoFieldMicroOfSecond:
		return int64(t.nano / 1000)
	case ChronoFieldMicroOfDay:
		return t.ToNanoOfDay() / 1000
	case ChronoFieldMilliOfSecond:
		return int64(t.nano / 1000000)
	case ChronoFieldMilliOfDay:
		return t.ToNanoOfDay() / 1000000
	case ChronoFieldSecondOfMin:
		return int64(t.second)
	case ChronoFieldSecondOfDay:
		return int64(t.ToSecondOfDay())
	case ChronoFieldMinuteOfHour:
		return int64(t.minute)
	case ChronoFieldMinuteOfDay:
		return int64(t.hour*60 + t.minute)
	case ChronoFieldHourOfAmPm:
		return int64(t.hour % 12)
	case ChronoFieldClockHourAmPm:
		ham := t.hour % 12
		if ham%12 == 0 {
			return 12
		}
		return int64(ham)
	case ChronoFieldHourOfDay:
		return int64(t.hour)
	case ChronoFieldClockHourDay:
		if t.hour == 0 {
			return 24
		}
		return int64(t.hour)
	case ChronoFieldAmPmOfDay:
		return int64(t.hour / 12)
	}
	panic(f.unsupported())
}

// Get is LocalTime.get(TemporalField).
func (t *LocalTime) Get(f *ChronoField) int32 {
	needField(f)
	if f == ChronoFieldNanoOfDay || f == ChronoFieldMicroOfDay {
		panic(f.needGetLong())
	}
	return int32(t.getLong0(f))
}

// GetLong is LocalTime.getLong(TemporalField).
func (t *LocalTime) GetLong(f *ChronoField) int64 { return t.getLong0(needField(f)) }

func (d *LocalDate) getLong0(f *ChronoField) int64 {
	switch f {
	case ChronoFieldDayOfWeek:
		return int64(d.GetDayOfWeek().GetValue())
	case chronoFields[16]: // ALIGNED_DAY_OF_WEEK_IN_MONTH
		return int64((d.day-1)%7 + 1)
	case chronoFields[17]: // ALIGNED_DAY_OF_WEEK_IN_YEAR
		return int64((d.GetDayOfYear()-1)%7 + 1)
	case ChronoFieldDayOfMonth:
		return int64(d.day)
	case ChronoFieldDayOfYear:
		return int64(d.GetDayOfYear())
	case chronoFields[20]: // EPOCH_DAY
		return d.ToEpochDay()
	case chronoFields[21]: // ALIGNED_WEEK_OF_MONTH
		return int64((d.day-1)/7 + 1)
	case chronoFields[22]: // ALIGNED_WEEK_OF_YEAR
		return int64((d.GetDayOfYear()-1)/7 + 1)
	case ChronoFieldMonthOfYear:
		return int64(d.month)
	case chronoFields[24]: // PROLEPTIC_MONTH
		return int64(d.year)*12 + int64(d.month) - 1
	case chronoFields[25]: // YEAR_OF_ERA
		if d.year >= 1 {
			return int64(d.year)
		}
		return int64(1 - d.year)
	case ChronoFieldYear:
		return int64(d.year)
	case chronoFields[27]: // ERA
		if d.year >= 1 {
			return 1
		}
		return 0
	}
	panic(f.unsupported())
}

// Get is LocalDate.get(TemporalField).
func (d *LocalDate) Get(f *ChronoField) int32 {
	needField(f)
	if f == chronoFields[20] || f == chronoFields[24] {
		panic(f.needGetLong())
	}
	return int32(d.getLong0(f))
}

// GetLong is LocalDate.getLong(TemporalField).
func (d *LocalDate) GetLong(f *ChronoField) int64 { return d.getLong0(needField(f)) }

// Get is LocalDateTime.get(TemporalField).
func (d *LocalDateTime) Get(f *ChronoField) int32 {
	needField(f)
	if f.ordinal < 15 {
		return d.time.Get(f)
	}
	return d.date.Get(f)
}

// GetLong is LocalDateTime.getLong(TemporalField).
func (d *LocalDateTime) GetLong(f *ChronoField) int64 {
	needField(f)
	if f.ordinal < 15 {
		return d.time.GetLong(f)
	}
	return d.date.GetLong(f)
}

// InstantMax and InstantMin are Instant.MAX and Instant.MIN.
var (
	instantMaxV = &Instant{instantMax, 999999999}
	instantMinV = &Instant{instantMin, 0}
)

func InstantMAX() *Instant { return instantMaxV }
func InstantMIN() *Instant { return instantMinV }

// plusPeriod is Period.addTo (sign 1) and Period.subtractFrom (sign -1)
// of an Instant: the years or the total months, then the days, each
// added as a unit the instant may reject (Years and Months are not
// supported by an Instant).
func (i *Instant) plusPeriod(p *Period, sign int64) *Instant {
	r := i
	if p.months == 0 {
		if p.years != 0 {
			r = r.Plus(sign*int64(p.years), ChronoUnitYears)
		}
	} else if tm := int64(p.years)*12 + int64(p.months); tm != 0 {
		r = r.Plus(sign*tm, ChronoUnitMonths)
	}
	if p.days != 0 {
		r = r.Plus(sign*int64(p.days), ChronoUnitDays)
	}
	return r
}

// PlusAmount is Instant.plus(TemporalAmount) for a Duration or a Period.
func (i *Instant) PlusAmount(a any) *Instant {
	switch x := nonNullArg(a).(type) {
	case *Duration:
		return i.PlusDuration(x)
	case *Period:
		return i.plusPeriod(x, 1)
	}
	panic(NewUnsupportedOperationException("jago: Instant.plus of a TemporalAmount other than Duration and Period"))
}

// MinusAmount is Instant.minus(TemporalAmount).
func (i *Instant) MinusAmount(a any) *Instant {
	switch x := nonNullArg(a).(type) {
	case *Duration:
		return i.MinusDuration(x)
	case *Period:
		return i.plusPeriod(x, -1)
	}
	panic(NewUnsupportedOperationException("jago: Instant.minus of a TemporalAmount other than Duration and Period"))
}
