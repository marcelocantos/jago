// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math/big"
	"strconv"
	"strings"
)

func bigInt(n int64) *big.Int { return big.NewInt(n) }

func newBigNanos(sec int64, nano int32) *big.Int {
	t := new(big.Int).Mul(big.NewInt(sec), big.NewInt(nanosPerSecond))
	return t.Add(t, big.NewInt(int64(nano)))
}

func durationOfBigNanos(t *big.Int) *Duration {
	q, r := new(big.Int).DivMod(t, big.NewInt(nanosPerSecond), new(big.Int))
	if !q.IsInt64() {
		panic(NewArithmeticException("Exceeds capacity of Duration: " + t.String()))
	}
	return &Duration{q.Int64(), int32(r.Int64())}
}

// DateTimeFormatter is java.time.format.DateTimeFormatter for
// patterns built from y M d H h m s S n a E and literals, in the
// English locale, and the ISO local formatters.
type DateTimeFormatter struct {
	pattern string
	fields  []fmtField
	iso     string // "date", "time", "datetime" for the ISO constants
}

type fmtField struct {
	letter byte // 0 for a literal
	count  int
	text   string
}

var dateTimeFormatterClass = jdkClass("java.time.format.DateTimeFormatter", KindClass)

func (f *DateTimeFormatter) Class_() *Class { return dateTimeFormatterClass }

// The ISO constants.
var (
	DateTimeFormatterISOLocalDate     = &DateTimeFormatter{iso: "date"}
	DateTimeFormatterISOLocalTime     = &DateTimeFormatter{iso: "time"}
	DateTimeFormatterISOLocalDateTime = &DateTimeFormatter{iso: "datetime"}
)

func needFormatter(f *DateTimeFormatter) *DateTimeFormatter {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f
}

// DateTimeFormatterOfPattern is DateTimeFormatter.ofPattern.
func DateTimeFormatterOfPattern(pattern string) *DateTimeFormatter {
	argString(pattern)
	f := &DateTimeFormatter{pattern: pattern}
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch {
		case c == '\'':
			j := i + 1
			var lit strings.Builder
			closed := false
			for j < len(pattern) {
				if pattern[j] == '\'' {
					if j+1 < len(pattern) && pattern[j+1] == '\'' {
						lit.WriteByte('\'')
						j += 2
						continue
					}
					closed = true
					break
				}
				lit.WriteByte(pattern[j])
				j++
			}
			if !closed {
				panic(NewIllegalArgumentException("Pattern ends with an incomplete string literal: " + pattern))
			}
			text := lit.String()
			if j == i+1 {
				text = "'"
			}
			f.fields = append(f.fields, fmtField{text: text})
			i = j + 1
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			j := i
			for j < len(pattern) && pattern[j] == c {
				j++
			}
			if strings.IndexByte("yuMdHhmsSnaELQqD", c) < 0 {
				panic(NewIllegalArgumentException("Unknown pattern letter: " + string(c)))
			}
			f.fields = append(f.fields, fmtField{letter: c, count: j - i})
			i = j
		default:
			f.fields = append(f.fields, fmtField{text: string(c)})
			i++
		}
	}
	return f
}

func (f *DateTimeFormatter) ToString() string {
	if f.iso != "" {
		return "ParseCaseSensitive(false)"
	}
	return f.pattern
}

var (
	monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	dayNames   = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
)

func unsupportedField(name string) Throwable {
	return New1((*UnsupportedTemporalTypeException).InitM, "Unsupported field: "+name)
}

// format prints a date and/or a time.
func (f *DateTimeFormatter) format(d *LocalDate, t *LocalTime) string {
	switch f.iso {
	case "date":
		if d == nil {
			panic(unsupportedField("Year"))
		}
		return d.ToString()
	case "time":
		if t == nil {
			panic(unsupportedField("HourOfDay"))
		}
		return isoTime(t)
	case "datetime":
		if d == nil {
			panic(unsupportedField("Year"))
		}
		if t == nil {
			panic(unsupportedField("HourOfDay"))
		}
		return d.ToString() + "T" + isoTime(t)
	}
	var b strings.Builder
	needDate := func(name string) *LocalDate {
		if d == nil {
			panic(unsupportedField(name))
		}
		return d
	}
	needTime := func(name string) *LocalTime {
		if t == nil {
			panic(unsupportedField(name))
		}
		return t
	}
	for _, fd := range f.fields {
		switch fd.letter {
		case 0:
			b.WriteString(fd.text)
		case 'y', 'u':
			y := int64(needDate("YearOfEra").year)
			if fd.count == 2 {
				b.WriteString(pad(floorMod(y, 100), 2))
			} else {
				b.WriteString(pad(y, fd.count))
			}
		case 'M', 'L':
			m := needDate("MonthOfYear").month
			switch {
			case fd.count >= 4:
				b.WriteString(monthNames[m-1])
			case fd.count == 3:
				b.WriteString(monthNames[m-1][:3])
			default:
				b.WriteString(pad(int64(m), fd.count))
			}
		case 'd':
			b.WriteString(pad(int64(needDate("DayOfMonth").day), fd.count))
		case 'D':
			b.WriteString(pad(int64(needDate("DayOfYear").GetDayOfYear()), fd.count))
		case 'Q', 'q':
			q := int64(needDate("QuarterOfYear").month-1)/3 + 1
			switch {
			case fd.count >= 4:
				b.WriteString([]string{"1st quarter", "2nd quarter", "3rd quarter", "4th quarter"}[q-1])
			case fd.count == 3:
				b.WriteString("Q" + strconv.FormatInt(q, 10))
			default:
				b.WriteString(pad(q, fd.count))
			}
		case 'E':
			dow := needDate("DayOfWeek").GetDayOfWeek().ordinal
			if fd.count >= 4 {
				b.WriteString(dayNames[dow])
			} else {
				b.WriteString(dayNames[dow][:3])
			}
		case 'H':
			b.WriteString(pad(int64(needTime("HourOfDay").hour), fd.count))
		case 'h':
			h := needTime("ClockHourOfAmPm").hour % 12
			if h == 0 {
				h = 12
			}
			b.WriteString(pad(int64(h), fd.count))
		case 'm':
			b.WriteString(pad(int64(needTime("MinuteOfHour").minute), fd.count))
		case 's':
			b.WriteString(pad(int64(needTime("SecondOfMinute").second), fd.count))
		case 'S':
			frac := pad(int64(needTime("NanoOfSecond").nano), 9)
			if fd.count <= 9 {
				frac = frac[:fd.count]
			}
			b.WriteString(frac)
		case 'n':
			b.WriteString(pad(int64(needTime("NanoOfSecond").nano), fd.count))
		case 'a':
			if needTime("AmPmOfDay").hour < 12 {
				b.WriteString("AM")
			} else {
				b.WriteString("PM")
			}
		}
	}
	return b.String()
}

// isoTime is ISO_LOCAL_TIME: seconds are always printed.
func isoTime(t *LocalTime) string {
	s := pad(int64(t.hour), 2) + ":" + pad(int64(t.minute), 2) + ":" + pad(int64(t.second), 2)
	if t.nano > 0 {
		s += "." + strings.TrimRight(pad(int64(t.nano), 9), "0")
	}
	return s
}

// Format is DateTimeFormatter.format(TemporalAccessor).
func (f *DateTimeFormatter) Format(temporal any) string {
	switch x := nonNullArg(temporal).(type) {
	case *LocalDate:
		return f.format(x, nil)
	case *LocalTime:
		return f.format(nil, x)
	case *LocalDateTime:
		return f.format(x.date, x.time)
	}
	panic(NewDateTimeException("Unsupported temporal"))
}

// parse reads text by the pattern into date and time fields.
func (f *DateTimeFormatter) parse(text string) (d *LocalDate, t *LocalTime, has map[byte]bool) {
	switch f.iso {
	case "date":
		return LocalDateParse(text), nil, map[byte]bool{'y': true, 'M': true, 'd': true}
	case "time":
		return nil, LocalTimeParse(text), map[byte]bool{'H': true}
	case "datetime":
		ldt := LocalDateTimeParse(text)
		return ldt.date, ldt.time, map[byte]bool{'y': true, 'M': true, 'd': true, 'H': true}
	}
	has = map[byte]bool{}
	var year, month, day, hour, minute, second, nano int64 = 0, 1, 1, 0, 0, 0, 0
	pm, hasAmPm := false, false
	i := 0
	for fi, fd := range f.fields {
		if fd.letter == 0 {
			if !strings.HasPrefix(text[i:], fd.text) {
				panic(parseFail(text, i))
			}
			i += len(fd.text)
			continue
		}
		// A numeric field is greedy unless the next field is numeric
		// too (adjacent value parsing), in which case it has its
		// pattern width.
		readNum := func(min, max int) int64 {
			adjacent := fi+1 < len(f.fields) && f.fields[fi+1].letter != 0 && strings.IndexByte("aEL", f.fields[fi+1].letter) < 0
			if adjacent {
				max = min
			}
			j := i
			for j < len(text) && j-i < max && text[j] >= '0' && text[j] <= '9' {
				j++
			}
			if j-i < min {
				panic(parseFail(text, i))
			}
			v, _ := strconv.ParseInt(text[i:j], 10, 64)
			i = j
			return v
		}
		has[fd.letter] = true
		switch fd.letter {
		case 'y', 'u':
			if fd.count == 2 {
				year = 2000 + readNum(2, 2)
			} else {
				year = readNum(fd.count, 10)
			}
			has['y'] = true
		case 'M', 'L':
			has['M'] = true
			if fd.count >= 3 {
				found := false
				for k, name := range monthNames {
					cand := name
					if fd.count == 3 {
						cand = name[:3]
					}
					if len(text)-i >= len(cand) && strings.EqualFold(text[i:i+len(cand)], cand) {
						month, found = int64(k+1), true
						i += len(cand)
						break
					}
				}
				if !found {
					panic(parseFail(text, i))
				}
			} else {
				month = readNum(fd.count, 2)
			}
		case 'd':
			day = readNum(fd.count, 2)
		case 'H':
			hour = readNum(fd.count, 2)
		case 'h':
			hour = readNum(fd.count, 2)
		case 'm':
			minute = readNum(fd.count, 2)
		case 's':
			second = readNum(fd.count, 2)
		case 'S':
			v := readNum(fd.count, fd.count)
			for k := fd.count; k < 9; k++ {
				v *= 10
			}
			nano = v
		case 'n':
			nano = readNum(fd.count, 9)
		case 'a':
			hasAmPm = true
			switch {
			case strings.HasPrefix(strings.ToUpper(text[i:]), "AM"):
			case strings.HasPrefix(strings.ToUpper(text[i:]), "PM"):
				pm = true
			default:
				panic(parseFail(text, i))
			}
			i += 2
		case 'E':
			found := false
			for _, name := range dayNames {
				cand := name
				if fd.count < 4 {
					cand = name[:3]
				}
				if len(text)-i >= len(cand) && strings.EqualFold(text[i:i+len(cand)], cand) {
					found = true
					i += len(cand)
					break
				}
			}
			if !found {
				panic(parseFail(text, i))
			}
		}
	}
	if i != len(text) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed, unparsed text found at index "+strconv.Itoa(i)))
	}
	if has['h'] && hasAmPm {
		hour %= 12
		if pm {
			hour += 12
		}
		has['H'] = true
	}
	fail := func() {
		if r := recover(); r != nil {
			if th := Caught(r); th != nil {
				panic(New2((*DateTimeParseException).InitMC, "Text '"+text+"' could not be parsed: "+th.GetMessage(), th).Self())
			}
			panic(r)
		}
	}
	func() {
		defer fail()
		if has['y'] && has['M'] && has['d'] {
			d = LocalDateOf(int32(year), int32(month), int32(day))
		}
		if has['H'] {
			t = LocalTimeOf(int32(hour), int32(minute), int32(second), int32(nano))
		}
	}()
	return d, t, has
}

func unableToObtain(what, text string) Throwable {
	return New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed: Unable to obtain "+what+" from TemporalAccessor")
}

// LocalDateParseWith is LocalDate.parse(CharSequence, formatter).
func LocalDateParseWith(cs any, f *DateTimeFormatter) *LocalDate {
	s := CharSequenceToString(nonNullArg(cs))
	d, _, _ := needFormatter(f).parse(s)
	if d == nil {
		panic(unableToObtain("LocalDate", s))
	}
	return d
}

// LocalTimeParseWith is LocalTime.parse(CharSequence, formatter).
func LocalTimeParseWith(cs any, f *DateTimeFormatter) *LocalTime {
	s := CharSequenceToString(nonNullArg(cs))
	_, t, _ := needFormatter(f).parse(s)
	if t == nil {
		panic(unableToObtain("LocalTime", s))
	}
	return t
}

// LocalDateTimeParseWith is LocalDateTime.parse(CharSequence,
// formatter).
func LocalDateTimeParseWith(cs any, f *DateTimeFormatter) *LocalDateTime {
	s := CharSequenceToString(nonNullArg(cs))
	d, t, _ := needFormatter(f).parse(s)
	if d == nil || t == nil {
		panic(unableToObtain("LocalDateTime", s))
	}
	return &LocalDateTime{d, t}
}
