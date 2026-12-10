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
// patterns built from G-less letters u y D M L d Q q E a h K k H m s S
// n and literals, in the English locale, and the ISO constants. A
// formatter made from a pattern resolves in ResolverStyle.SMART, as
// ofPattern does; the ISO constants and BASIC_ISO_DATE are STRICT.
// Pattern letters the JDK has and this runtime has not (zones,
// offsets, week fields, eras, optional sections) throw
// UnsupportedOperationException when the pattern is built.
type DateTimeFormatter struct {
	pattern string
	fields  []fmtField
	iso     string // "date", "time", "datetime", "isodate", "basic" for the constants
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
	// DateTimeFormatterISODate is DateTimeFormatter.ISO_DATE: the local
	// date with an optional offset.
	DateTimeFormatterISODate = &DateTimeFormatter{iso: "isodate"}
)

func needFormatter(f *DateTimeFormatter) *DateTimeFormatter {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f
}

// patternLetters are the letters the JDK defines, and the subset this
// runtime implements.
const (
	jdkPatternLetters = "GuyDMLdQqYwWEecFaBhKkHmsSAnNVvzOXxZp"
	patternLetters    = "uyDMLdQqEahKkHmsSn"
)

// DateTimeFormatterOfPattern is DateTimeFormatter.ofPattern.
func DateTimeFormatterOfPattern(pattern string) *DateTimeFormatter {
	argString(pattern)
	needEnglishDefault("DateTimeFormatter.ofPattern")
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
			if strings.IndexByte(jdkPatternLetters, c) < 0 {
				panic(NewIllegalArgumentException("Unknown pattern letter: " + string(c)))
			}
			if strings.IndexByte(patternLetters, c) < 0 {
				panic(NewUnsupportedOperationException("DateTimeFormatter pattern letter '" + string(c) + "' is not supported by this runtime"))
			}
			count := j - i
			tooMany := func() {
				panic(NewIllegalArgumentException("Too many pattern letters: " + string(c)))
			}
			switch c {
			case 'd', 'h', 'K', 'k', 'H', 'm', 's':
				if count > 2 {
					tooMany()
				}
			case 'a':
				if count > 1 {
					tooMany()
				}
			case 'M', 'L', 'Q', 'q':
				if count > 5 {
					tooMany()
				}
			case 'E':
				if count > 5 {
					tooMany()
				}
			case 'D':
				if count > 3 {
					tooMany()
				}
			case 'S':
				if count > 9 {
					panic(NewIllegalArgumentException("Invalid pattern \"" + strings.Repeat("S", count) + "\""))
				}
			}
			f.fields = append(f.fields, fmtField{letter: c, count: count})
			i = j
		case c == '[' || c == ']':
			panic(NewUnsupportedOperationException("DateTimeFormatter optional sections are not supported by this runtime"))
		case c == '{' || c == '}' || c == '#':
			panic(NewIllegalArgumentException("Pattern includes reserved character: '" + string(c) + "'"))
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

// format prints a date and/or a time, and an offset when the temporal
// has one.
func (f *DateTimeFormatter) format(d *LocalDate, t *LocalTime) string { return f.formatOff(d, t, nil) }

func (f *DateTimeFormatter) formatOff(d *LocalDate, t *LocalTime, off *ZoneOffset) string {
	switch f.iso {
	case "date":
		if d == nil {
			panic(unsupportedField("Year"))
		}
		return d.ToString()
	case "isodate":
		if d == nil {
			panic(unsupportedField("Year"))
		}
		s := d.ToString()
		if off != nil {
			s += off.ToString()
		}
		return s
	case "basic":
		if d == nil {
			panic(unsupportedField("Year"))
		}
		if d.year < 0 || d.year > 9999 {
			panic(NewDateTimeException("Field Year cannot be printed as the value " + IntToString(d.year) + " exceeds the maximum print width of 4"))
		}
		s := pad(int64(d.year), 4) + pad(int64(d.month), 2) + pad(int64(d.day), 2)
		if off != nil {
			s += basicOffset(off)
		}
		return s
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
		case 'y':
			y := int64(needDate("YearOfEra").year)
			if y < 1 {
				y = 1 - y
			}
			switch {
			case fd.count == 2:
				b.WriteString(pad(floorMod(y, 100), 2))
			case fd.count >= 4:
				if y > tenPow(fd.count)-1 {
					b.WriteString("+")
				}
				b.WriteString(pad(y, fd.count))
			default:
				b.WriteString(pad(y, fd.count))
			}
		case 'u':
			y := int64(needDate("Year").year)
			switch {
			case fd.count == 2:
				b.WriteString(pad(floorMod(y, 100), 2))
			case fd.count >= 4:
				switch {
				case y < 0:
					b.WriteString("-" + pad(-y, fd.count))
				case y > tenPow(fd.count)-1:
					b.WriteString("+" + pad(y, fd.count))
				default:
					b.WriteString(pad(y, fd.count))
				}
			default:
				b.WriteString(pad(y, fd.count))
			}
		case 'M', 'L':
			m := needDate("MonthOfYear").month
			switch {
			case fd.count >= 5:
				b.WriteString(monthNames[m-1][:1])
			case fd.count == 4:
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
			case fd.count >= 5:
				b.WriteString(strconv.FormatInt(q, 10))
			case fd.count == 4:
				b.WriteString([]string{"1st quarter", "2nd quarter", "3rd quarter", "4th quarter"}[q-1])
			case fd.count == 3:
				b.WriteString("Q" + strconv.FormatInt(q, 10))
			default:
				b.WriteString(pad(q, fd.count))
			}
		case 'E':
			dow := needDate("DayOfWeek").GetDayOfWeek().ordinal
			switch {
			case fd.count >= 5:
				b.WriteString(dayNames[dow][:1])
			case fd.count == 4:
				b.WriteString(dayNames[dow])
			default:
				b.WriteString(dayNames[dow][:3])
			}
		case 'H':
			b.WriteString(pad(int64(needTime("HourOfDay").hour), fd.count))
		case 'k':
			h := needTime("ClockHourOfDay").hour
			if h == 0 {
				h = 24
			}
			b.WriteString(pad(int64(h), fd.count))
		case 'K':
			b.WriteString(pad(int64(needTime("HourOfAmPm").hour%12), fd.count))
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
			b.WriteString(frac[:fd.count])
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

func tenPow(n int) int64 {
	v := int64(1)
	for i := 0; i < n; i++ {
		v *= 10
	}
	return v
}

// basicOffset is the offset as BASIC_ISO_DATE prints it: "Z" or +HHMM
// with seconds only when not zero.
func basicOffset(off *ZoneOffset) string {
	total := off.seconds
	if total == 0 {
		return "Z"
	}
	sign := "+"
	if total < 0 {
		sign, total = "-", -total
	}
	s := sign + pad(int64(total/3600), 2) + pad(int64(total/60%60), 2)
	if total%60 != 0 {
		s += pad(int64(total%60), 2)
	}
	return s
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
		return f.formatOff(x, nil, nil)
	case *LocalTime:
		return f.formatOff(nil, x, nil)
	case *LocalDateTime:
		return f.formatOff(x.date, x.time, nil)
	case *OffsetDateTime:
		return f.formatOff(x.ldt.date, x.ldt.time, x.off)
	}
	panic(NewDateTimeException("Unsupported temporal"))
}

// parsed is the result of parsing and resolving text: Parsed in the
// JDK.
type parsed struct {
	date   *LocalDate
	time   *LocalTime
	offset *ZoneOffset
	left   []string // unresolved fields, "Name=value", for the error text
}

func (p *parsed) String() string {
	var b strings.Builder
	b.WriteString("{" + strings.Join(p.left, ", ") + "},ISO")
	if p.date != nil || p.time != nil {
		b.WriteString(" resolved to ")
		if p.date != nil {
			b.WriteString(p.date.ToString())
			if p.time != nil {
				b.WriteString("T" + p.time.ToString())
			}
		} else {
			b.WriteString(p.time.ToString())
		}
	}
	return b.String()
}

// parseFields is the stage before resolution: the fields the text
// gives, by ChronoField name, in the order they were parsed.
type parseFields struct {
	text  string
	vals  map[string]int64
	order []string
}

func (p *parseFields) set(name string, v int64, start int) {
	if old, ok := p.vals[name]; ok {
		if old != v {
			panic(parseFail(p.text, start))
		}
		return
	}
	p.vals[name] = v
	p.order = append(p.order, name)
}

// numeric is how a pattern letter's number is written: its width
// limits and sign style.
type numeric struct {
	min, max int
	exceeds  bool // SignStyle.EXCEEDS_PAD; else NORMAL for a variable width, NOT_NEGATIVE for a fixed one
}

func (n numeric) fixed() bool { return n.min == n.max }

func numericOf(letter byte, count int) numeric {
	switch letter {
	case 'y', 'u':
		switch {
		case count == 2:
			return numeric{2, 2, false}
		case count < 4:
			return numeric{count, 19, false}
		}
		return numeric{count, 19, true}
	case 'M', 'L', 'Q', 'q':
		if count == 1 {
			return numeric{1, 19, false}
		}
		return numeric{2, 2, false}
	case 'D':
		switch count {
		case 1:
			return numeric{1, 19, false}
		case 2:
			return numeric{2, 3, false}
		}
		return numeric{3, 3, false}
	case 'n':
		return numeric{count, 19, false}
	case 'S':
		return numeric{count, count, false}
	}
	if count == 1 {
		return numeric{1, 19, false}
	}
	return numeric{2, 2, false}
}

func (fd fmtField) isNumber() bool {
	switch fd.letter {
	case 'y', 'u', 'D', 'd', 'H', 'h', 'K', 'k', 'm', 's', 'S', 'n':
		return true
	case 'M', 'L', 'Q', 'q':
		return fd.count <= 2
	}
	return false
}

// textField reads one of the candidate texts at i, case-sensitively,
// longest first.
func textAt(text string, i int, cands []string) (int, int) {
	best, bestLen := -1, 0
	for k, c := range cands {
		if strings.HasPrefix(text[i:], c) && len(c) > bestLen {
			best, bestLen = k, len(c)
		}
	}
	return best, bestLen
}

func shortNames(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n[:3]
	}
	return out
}

func firstLetters(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n[:1]
	}
	return out
}

// parseFields reads text by the pattern.
func (f *DateTimeFormatter) parseFields(text string) *parseFields {
	p := &parseFields{text: text, vals: map[string]int64{}}
	i := 0
	for fi, fd := range f.fields {
		start := i
		if fd.letter == 0 {
			if !strings.HasPrefix(text[i:], fd.text) {
				panic(parseFail(text, i))
			}
			i += len(fd.text)
			continue
		}
		if fd.isNumber() {
			num := numericOf(fd.letter, fd.count)
			if fd.letter == 'y' && fd.count == 2 || fd.letter == 'u' && fd.count == 2 {
				// A reduced two-digit year, base 2000.
				v := readDigits(text, &i, 2, 2)
				name := "YearOfEra"
				if fd.letter == 'u' {
					name = "Year"
				}
				p.set(name, 2000+v, start)
				continue
			}
			// Adjacent value parsing: a variable-width number followed
			// directly by fixed-width ones leaves them their digits.
			subsequent := 0
			if !num.fixed() {
				for _, nx := range f.fields[fi+1:] {
					if nx.letter == 0 || !nx.isNumber() {
						break
					}
					if nn := numericOf(nx.letter, nx.count); nn.fixed() {
						subsequent += nn.min
					} else {
						break
					}
				}
			}
			var v int64
			if fd.letter == 'S' {
				v = readDigits(text, &i, fd.count, fd.count)
				for k := fd.count; k < 9; k++ {
					v *= 10
				}
			} else {
				v = readNumber(text, &i, num, subsequent)
			}
			p.set(fieldName(fd), v, start)
			continue
		}
		switch fd.letter {
		case 'M', 'L':
			cands := monthNames
			switch fd.count {
			case 3:
				cands = shortNames(monthNames)
			case 5:
				cands = firstLetters(monthNames)
			}
			k, n := textAt(text, i, cands)
			if k < 0 {
				panic(parseFail(text, i))
			}
			i += n
			p.set("MonthOfYear", int64(k+1), start)
		case 'E':
			cands := dayNames
			switch {
			case fd.count < 4:
				cands = shortNames(dayNames)
			case fd.count == 5:
				cands = firstLetters(dayNames)
			}
			k, n := textAt(text, i, cands)
			if k < 0 {
				panic(parseFail(text, i))
			}
			i += n
			p.set("DayOfWeek", int64(k+1), start)
		case 'a':
			k, n := textAt(text, i, []string{"AM", "PM"})
			if k < 0 {
				panic(parseFail(text, i))
			}
			i += n
			p.set("AmPmOfDay", int64(k), start)
		case 'Q', 'q':
			panic(NewUnsupportedOperationException("parsing a quarter of the year is not supported by this runtime"))
		}
	}
	if i != len(text) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed, unparsed text found at index "+strconv.Itoa(i)))
	}
	return p
}

func fieldName(fd fmtField) string {
	switch fd.letter {
	case 'y':
		return "YearOfEra"
	case 'u':
		return "Year"
	case 'M', 'L':
		return "MonthOfYear"
	case 'd':
		return "DayOfMonth"
	case 'D':
		return "DayOfYear"
	case 'H':
		return "HourOfDay"
	case 'k':
		return "ClockHourOfDay"
	case 'K':
		return "HourOfAmPm"
	case 'h':
		return "ClockHourOfAmPm"
	case 'm':
		return "MinuteOfHour"
	case 's':
		return "SecondOfMinute"
	}
	return "NanoOfSecond"
}

// readDigits reads min to max digits at *i, or fails at *i.
func readDigits(text string, i *int, min, max int) int64 {
	j := *i
	for j < len(text) && j-*i < max && text[j] >= '0' && text[j] <= '9' {
		j++
	}
	if j-*i < min {
		panic(parseFail(text, *i))
	}
	v, _ := strconv.ParseInt(text[*i:j], 10, 64)
	*i = j
	return v
}

// readNumber is NumberPrinterParser.parse in strict mode.
func readNumber(text string, i *int, n numeric, subsequent int) int64 {
	start := *i
	pos := start
	negative, positive := false, false
	if pos < len(text) && (text[pos] == '-' || text[pos] == '+') {
		if text[pos] == '-' {
			negative = true
		} else {
			positive = true
		}
		// NORMAL accepts only '-' when strict; EXCEEDS_PAD both; a
		// fixed width none.
		if n.fixed() || (positive && !n.exceeds) {
			panic(parseFail(text, start))
		}
		pos++
	} else if n.exceeds {
		// No sign: checked against the width below.
	}
	digitsStart := pos
	effMin, effMax := n.min, n.max+subsequent
	end := digitsStart
	for end < len(text) && end-digitsStart < effMax && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if subsequent > 0 {
		parseLen := end - digitsStart
		eff := max(effMin, parseLen-subsequent)
		end = digitsStart
		for end < len(text) && end-digitsStart < eff && text[end] >= '0' && text[end] <= '9' {
			end++
		}
	}
	if end-digitsStart < effMin {
		panic(parseFail(text, start))
	}
	if n.exceeds {
		parseLen := end - digitsStart
		if positive {
			if parseLen <= n.min {
				panic(parseFail(text, start))
			}
		} else if !negative && parseLen > n.min {
			panic(parseFail(text, start))
		}
	}
	v, err := strconv.ParseInt(text[digitsStart:end], 10, 64)
	if err != nil {
		panic(parseFail(text, start))
	}
	if negative {
		if v == 0 {
			panic(parseFail(text, start))
		}
		v = -v
	}
	*i = end
	return v
}

// fieldRange is the message of a ChronoField's checkValidValue.
func fieldRange(name, valid string, v int64) Throwable {
	return NewDateTimeException("Invalid value for " + name + " (valid values " + valid + "): " + strconv.FormatInt(v, 10))
}

func checkRange(name, valid string, v, lo, hi int64) int64 {
	if v < lo || v > hi {
		panic(fieldRange(name, valid, v))
	}
	return v
}

// resolve is Parsed.resolve for the ISO chronology.
func (p *parseFields) resolve(strict bool) *parsed {
	out := &parsed{}
	take := func(name string) (int64, bool) {
		v, ok := p.vals[name]
		if ok {
			delete(p.vals, name)
		}
		return v, ok
	}
	has := func(name string) bool { _, ok := p.vals[name]; return ok }
	conflict := func(name string, old, nv int64) {
		panic(NewDateTimeException("Conflict found: " + name + " " + strconv.FormatInt(old, 10) + " differs from " + name + " " + strconv.FormatInt(nv, 10) + " while resolving  YearOfEra"))
	}
	// Dates: year of era, then year, month, day (or day of year).
	if yoe, ok := p.vals["YearOfEra"]; ok && !strict {
		delete(p.vals, "YearOfEra")
		checkRange("YearOfEra", "1 - 999999999/1000000000", yoe, 1, 1000000000)
		if y, ok := p.vals["Year"]; ok {
			if y != yoe {
				conflict("Year", y, yoe)
			}
		} else {
			p.vals["Year"] = yoe
		}
	}
	if has("Year") {
		switch {
		case has("MonthOfYear") && has("DayOfMonth"):
			y, _ := take("Year")
			checkRange("Year", "-999999999 - 999999999", y, -999999999, 999999999)
			m, _ := take("MonthOfYear")
			checkRange("MonthOfYear", "1 - 12", m, 1, 12)
			d, _ := take("DayOfMonth")
			checkRange("DayOfMonth", "1 - 28/31", d, 1, 31)
			if !strict {
				switch m {
				case 4, 6, 9, 11:
					d = min(d, 30)
				case 2:
					d = min(d, int64(monthLength(int32(m), isLeap(y))))
				}
			}
			out.date = LocalDateOf(int32(y), int32(m), int32(d))
		case has("DayOfYear"):
			y, _ := take("Year")
			checkRange("Year", "-999999999 - 999999999", y, -999999999, 999999999)
			d, _ := take("DayOfYear")
			checkRange("DayOfYear", "1 - 365/366", d, 1, 366)
			out.date = LocalDateOfYearDay(int32(y), int32(d))
		}
	}
	// Time fields.
	if ch, ok := take("ClockHourOfDay"); ok {
		if strict || ch != 0 {
			checkRange("ClockHourOfDay", "1 - 24", ch, 1, 24)
		}
		if ch == 24 {
			ch = 0
		}
		p.vals["HourOfDay"] = ch
		p.order = append(p.order, "HourOfDay")
	}
	if ch, ok := take("ClockHourOfAmPm"); ok {
		if strict || ch != 0 {
			checkRange("ClockHourOfAmPm", "1 - 12", ch, 1, 12)
		}
		if ch == 12 {
			ch = 0
		}
		p.vals["HourOfAmPm"] = ch
		p.order = append(p.order, "HourOfAmPm")
	}
	var ampm int64 = -1
	if has("AmPmOfDay") && has("HourOfAmPm") {
		ap, _ := take("AmPmOfDay")
		hap, _ := take("HourOfAmPm")
		checkRange("AmPmOfDay", "0 - 1", ap, 0, 1)
		checkRange("HourOfAmPm", "0 - 11", hap, 0, 11)
		ampm = ap
		p.vals["HourOfDay"] = ap*12 + hap
		p.order = append(p.order, "HourOfDay")
	}
	if nos, ok := p.vals["NanoOfSecond"]; ok {
		checkRange("NanoOfSecond", "0 - 999999999", nos, 0, 999999999)
	}
	if hod, ok := p.vals["HourOfDay"]; ok {
		moh, hasM := p.vals["MinuteOfHour"]
		som, hasS := p.vals["SecondOfMinute"]
		nos, hasN := p.vals["NanoOfSecond"]
		if !(!hasM && (hasS || hasN)) && !(hasM && !hasS && hasN) {
			checkRange("MinuteOfHour", "0 - 59", moh, 0, 59)
			checkRange("NanoOfSecond", "0 - 999999999", nos, 0, 999999999)
			excess := false
			if !strict && hod == 24 && moh == 0 && som == 0 && nos == 0 {
				excess = true
				out.time = LocalTimeOf(0, 0, 0, 0)
			} else {
				checkRange("HourOfDay", "0 - 23", hod, 0, 23)
				checkRange("SecondOfMinute", "0 - 59", som, 0, 59)
				out.time = LocalTimeOf(int32(hod), int32(moh), int32(som), int32(nos))
			}
			for _, n := range []string{"HourOfDay", "MinuteOfHour", "SecondOfMinute", "NanoOfSecond"} {
				delete(p.vals, n)
			}
			if excess && out.date != nil {
				out.date = out.date.PlusDays(1)
			}
		}
	}
	// Cross-checks against what resolved.
	if dow, ok := p.vals["DayOfWeek"]; ok && out.date != nil {
		delete(p.vals, "DayOfWeek")
		if got := int64(out.date.GetDayOfWeek().ordinal) + 1; got != dow {
			panic(NewDateTimeException("Conflict found: Field DayOfWeek " + strconv.FormatInt(dow, 10) + " differs from DayOfWeek " + strconv.FormatInt(got, 10) + " derived from " + out.date.ToString()))
		}
	}
	if ap, ok := p.vals["AmPmOfDay"]; ok && out.time != nil {
		delete(p.vals, "AmPmOfDay")
		if got := int64(out.time.hour / 12); got != ap {
			panic(NewDateTimeException("Conflict found: Field AmPmOfDay " + strconv.FormatInt(ap, 10) + " differs from AmPmOfDay " + strconv.FormatInt(got, 10) + " derived from " + out.time.ToString()))
		}
	}
	_ = ampm
	for _, name := range p.order {
		if v, ok := p.vals[name]; ok {
			out.left = append(out.left, name+"="+strconv.FormatInt(v, 10))
			delete(p.vals, name)
		}
	}
	return out
}

// parse reads text into the date and time it gives. Failures are
// DateTimeParseExceptions with the JDK's texts.
func (f *DateTimeFormatter) parse(text string) *parsed {
	switch f.iso {
	case "date":
		return &parsed{date: LocalDateParse(text)}
	case "time":
		return &parsed{time: LocalTimeParse(text)}
	case "datetime":
		ldt := LocalDateTimeParse(text)
		return &parsed{date: ldt.date, time: ldt.time}
	case "isodate":
		d, next, ok := parseISODate(text)
		if !ok {
			panic(parseFail(text, next))
		}
		var off *ZoneOffset
		if next < len(text) {
			if o, n, ok := parseIDOffset(text, next); ok {
				off, next = o, n
			}
		}
		if next != len(text) {
			panic(New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed, unparsed text found at index "+strconv.Itoa(next)))
		}
		return &parsed{date: d.validated(text), offset: off}
	case "basic":
		p := &parseFields{text: text, vals: map[string]int64{}}
		i := 0
		p.set("Year", readDigits(text, &i, 4, 4), 0)
		p.set("MonthOfYear", readDigits(text, &i, 2, 2), 4)
		p.set("DayOfMonth", readDigits(text, &i, 2, 2), 6)
		var off *ZoneOffset
		if i < len(text) {
			if o, n, ok := parseBasicOffset(text, i); ok {
				off, i = o, n
			}
		}
		if i != len(text) {
			panic(New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed, unparsed text found at index "+strconv.Itoa(i)))
		}
		r := f.resolveText(text, p, true)
		r.offset = off
		return r
	}
	return f.resolveText(text, f.parseFields(text), false)
}

// resolveText resolves parsed fields, wrapping a resolution failure as
// the DateTimeParseException the JDK throws.
func (f *DateTimeFormatter) resolveText(text string, p *parseFields, strict bool) (r *parsed) {
	defer func() {
		if x := recover(); x != nil {
			if th := Caught(x); th != nil {
				if _, isParse := th.Self().(interface {
					As_DateTimeParseException() *DateTimeParseException
				}); !isParse {
					panic(New2((*DateTimeParseException).InitMC, "Text '"+text+"' could not be parsed: "+th.GetMessage(), th).Self())
				}
			}
			panic(x)
		}
	}()
	return p.resolve(strict)
}

// parseIDOffset reads "Z" or +HH:MM[:SS] at i (the ISO offset id).
func parseIDOffset(text string, i int) (*ZoneOffset, int, bool) {
	if i < len(text) && text[i] == 'Z' {
		return ZoneOffsetOfTotalSeconds(0), i + 1, true
	}
	if i >= len(text) || (text[i] != '+' && text[i] != '-') {
		return nil, i, false
	}
	sign := int32(1)
	if text[i] == '-' {
		sign = -1
	}
	j := i + 1
	h, ok1 := digits(text, j, 2)
	if !ok1 || j+2 >= len(text) || text[j+2] != ':' {
		return nil, i, false
	}
	m, ok2 := digits(text, j+3, 2)
	if !ok2 {
		return nil, i, false
	}
	j += 5
	var s int64
	if j < len(text) && text[j] == ':' {
		if v, ok := digits(text, j+1, 2); ok {
			s = v
			j += 3
		}
	}
	total := int32(h)*3600 + int32(m)*60 + int32(s)
	if h > 18 || m > 59 || s > 59 || total > 18*3600 {
		return nil, i, false
	}
	return ZoneOffsetOfTotalSeconds(sign * total), j, true
}

// parseBasicOffset reads "Z" or +HHMM[SS] at i.
func parseBasicOffset(text string, i int) (*ZoneOffset, int, bool) {
	if i < len(text) && text[i] == 'Z' {
		return ZoneOffsetOfTotalSeconds(0), i + 1, true
	}
	if i >= len(text) || (text[i] != '+' && text[i] != '-') {
		return nil, i, false
	}
	sign := int32(1)
	if text[i] == '-' {
		sign = -1
	}
	h, ok1 := digits(text, i+1, 2)
	m, ok2 := digits(text, i+3, 2)
	if !ok1 || !ok2 {
		return nil, i, false
	}
	j := i + 5
	var s int64
	if v, ok := digits(text, j, 2); ok {
		s = v
		j += 2
	}
	total := int32(h)*3600 + int32(m)*60 + int32(s)
	if h > 18 || m > 59 || s > 59 || total > 18*3600 {
		return nil, i, false
	}
	return ZoneOffsetOfTotalSeconds(sign * total), j, true
}

func unableToObtain(what, text string, r *parsed) Throwable {
	return New1((*DateTimeParseException).InitM, "Text '"+text+"' could not be parsed: Unable to obtain "+what+" from TemporalAccessor: "+r.String()+" of type java.time.format.Parsed")
}

// LocalDateParseWith is LocalDate.parse(CharSequence, formatter).
func LocalDateParseWith(cs any, f *DateTimeFormatter) *LocalDate {
	s := CharSequenceToString(nonNullArg(cs))
	r := needFormatter(f).parse(s)
	if r.date == nil {
		panic(unableToObtain("LocalDate", s, r))
	}
	return r.date
}

// LocalTimeParseWith is LocalTime.parse(CharSequence, formatter).
func LocalTimeParseWith(cs any, f *DateTimeFormatter) *LocalTime {
	s := CharSequenceToString(nonNullArg(cs))
	r := needFormatter(f).parse(s)
	if r.time == nil {
		panic(unableToObtain("LocalTime", s, r))
	}
	return r.time
}

// LocalDateTimeParseWith is LocalDateTime.parse(CharSequence,
// formatter).
func LocalDateTimeParseWith(cs any, f *DateTimeFormatter) *LocalDateTime {
	s := CharSequenceToString(nonNullArg(cs))
	r := needFormatter(f).parse(s)
	if r.date == nil || r.time == nil {
		panic(unableToObtain("LocalDateTime", s, r))
	}
	return &LocalDateTime{r.date, r.time}
}

// DateTimePatternUnsupported says why DateTimeFormatter.ofPattern of a
// constant pattern would throw UnsupportedOperationException in this
// runtime (a letter or section it does not implement), or "" when it
// builds or throws what the JDK throws: the translator refuses such a
// constant where it is written.
func DateTimePatternUnsupported(pattern string) (why string) {
	defer func() {
		if p := recover(); p != nil {
			if u, ok := p.(*UnsupportedOperationException); ok {
				why = u.GetMessage()
			}
		}
	}()
	DateTimeFormatterOfPattern(pattern)
	return ""
}
