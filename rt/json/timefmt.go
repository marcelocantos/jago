// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// A small port of java.time.format.DateTimeFormatter: the ISO
// formatters Jackson and Spring use by default, and formatters built
// from a pattern. Parsing follows DateTimeFormatterBuilder's
// printer-parsers closely enough to fail at the same index with the
// same message, because that message reaches clients.

// DateTimeError is a java.time.DateTimeException (or its subclass
// DateTimeParseException): Message is getMessage().
type DateTimeError struct {
	Message string
	// Parse is set for a DateTimeParseException.
	Parse bool
}

func (e *DateTimeError) Error() string { return e.Message }

// Class is the exception's class name.
func (e *DateTimeError) Class() string {
	if e.Parse {
		return "java.time.format.DateTimeParseException"
	}
	return "java.time.DateTimeException"
}

func dtErr(format string, args ...any) *DateTimeError {
	return &DateTimeError{Message: fmt.Sprintf(format, args...)}
}

// ---- calendar arithmetic (proleptic ISO calendar, any year)

const (
	minYear = -999999999
	maxYear = 999999999
	// LocalDate's EPOCH_DAY range (MIN.toEpochDay, MAX.toEpochDay).
	minEpochDay = -365243219162
	maxEpochDay = 365241780471
)

func isLeapYear(y int64) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

func monthLength(y int64, m int) int {
	switch m {
	case 2:
		if isLeapYear(y) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// EpochDay is LocalDate.toEpochDay.
func (d DateParts) EpochDay() int64 {
	y := int64(d.Year)
	m := int64(d.Month)
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + int64(d.Day) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// DateOfEpochDay is LocalDate.ofEpochDay.
func DateOfEpochDay(z int64) DateParts {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return DateParts{Year: int(y), Month: int(m), Day: int(d)}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 { return a - floorDiv(a, b)*b }

var monthNames = [...]string{"", "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
var dayNames = [...]string{"", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// NewDate is LocalDate.of: it validates as Java does, with Java's messages.
func NewDate(year int64, month, day int64) (DateParts, *DateTimeError) {
	if year < minYear || year > maxYear {
		return DateParts{}, dtErr("Invalid value for Year (valid values -999999999 - 999999999): %d", year)
	}
	if month < 1 || month > 12 {
		return DateParts{}, dtErr("Invalid value for MonthOfYear (valid values 1 - 12): %d", month)
	}
	if day < 1 || day > 31 {
		return DateParts{}, dtErr("Invalid value for DayOfMonth (valid values 1 - 28/31): %d", day)
	}
	if day > 28 && int(day) > monthLength(year, int(month)) {
		if day == 29 {
			return DateParts{}, dtErr("Invalid date 'February 29' as '%d' is not a leap year", year)
		}
		return DateParts{}, dtErr("Invalid date '%s %d'", strings.ToUpper(monthNames[month]), day)
	}
	return DateParts{Year: int(year), Month: int(month), Day: int(day)}, nil
}

// NewTime is LocalTime.of.
func NewTime(hour, minute, second, nano int64) (TimeParts, *DateTimeError) {
	switch {
	case hour < 0 || hour > 23:
		return TimeParts{}, dtErr("Invalid value for HourOfDay (valid values 0 - 23): %d", hour)
	case minute < 0 || minute > 59:
		return TimeParts{}, dtErr("Invalid value for MinuteOfHour (valid values 0 - 59): %d", minute)
	case second < 0 || second > 59:
		return TimeParts{}, dtErr("Invalid value for SecondOfMinute (valid values 0 - 59): %d", second)
	case nano < 0 || nano > 999999999:
		return TimeParts{}, dtErr("Invalid value for NanoOfSecond (valid values 0 - 999999999): %d", nano)
	}
	return TimeParts{Hour: int(hour), Minute: int(minute), Second: int(second), Nano: int(nano)}, nil
}

// EpochSecond is LocalDateTime.toEpochSecond(offset).
func (dt DateTimeParts) EpochSecond(offset int) int64 {
	return dt.DateParts.EpochDay()*86400 + int64(dt.Hour*3600+dt.Minute*60+dt.Second) - int64(offset)
}

// DateTimeOfEpochSecond is LocalDateTime.ofEpochSecond.
func DateTimeOfEpochSecond(sec int64, nano int, offset int) DateTimeParts {
	local := sec + int64(offset)
	day := floorDiv(local, 86400)
	s := int(floorMod(local, 86400))
	return DateTimeParts{DateOfEpochDay(day), TimeParts{Hour: s / 3600, Minute: s % 3600 / 60, Second: s % 60, Nano: nano}}
}

// checkLocalDateTime reports a local date-time LocalDate.of would throw
// on: a year or epoch day outside LocalDate's range. Offset adjustment
// can land here from a date that itself was in range.
func checkLocalDateTime(dt DateTimeParts) *DateTimeError {
	if y := int64(dt.Year); y < minYear || y > maxYear {
		return dtErr("Invalid value for Year (valid values -999999999 - 999999999): %d", y)
	}
	if day := dt.EpochDay(); day < minEpochDay || day > maxEpochDay {
		return dtErr("Invalid value for EpochDay (valid values -365243219162 - 365241780471): %d", day)
	}
	return nil
}

// normInstant is Instant.ofEpochSecond(seconds, nanoAdjustment).
func normInstant(sec, nanoAdj int64) InstantParts {
	return InstantParts{Seconds: sec + floorDiv(nanoAdj, 1e9), Nanos: int(floorMod(nanoAdj, 1e9))}
}

// zoneOffsetAt is ZoneRules.getOffset(Instant).
func zoneOffsetAt(loc *time.Location, sec int64) int {
	_, off := time.Unix(sec, 0).In(loc).Zone()
	return off
}

// zoneOffsetLocal is ZoneRules.getOffset(LocalDateTime): the offset in
// force at a local date-time (the earlier one in an overlap).
func zoneOffsetLocal(loc *time.Location, dt DateTimeParts) int {
	// Go's time cannot represent every year java.time can; outside its
	// range the rules are those of the nearest representable year.
	y := dt.Year
	if y < 1 || y > 9999 {
		y = 2000
	}
	t := time.Date(y, time.Month(dt.Month), dt.Day, dt.Hour, dt.Minute, dt.Second, 0, loc)
	_, off := t.Zone()
	// time.Date picks the later offset in an overlap; Java the earlier.
	earlier := t.Add(-time.Hour)
	if _, o2 := earlier.Zone(); o2 != off {
		alt := time.Date(y, time.Month(dt.Month), dt.Day, dt.Hour, dt.Minute, dt.Second, 0, time.FixedZone("", o2))
		if _, o3 := alt.In(loc).Zone(); o3 == o2 {
			return o2
		}
	}
	return off
}

// ---- fields

type dtField uint8

const (
	fYear dtField = iota
	fYearOfEra
	fMonth
	fDay
	fHour
	fClockHourAmPm
	fAmPm
	fMinute
	fSecond
	fNano
	fMilli
	fOffset
	fInstant
	fDayOfWeek
	// fHourAmPm is made in resolution; no pattern letter parses it here.
	fHourAmPm
	fCount
)

var fieldNames = [...]string{"Year", "YearOfEra", "MonthOfYear", "DayOfMonth", "HourOfDay", "ClockHourOfAmPm", "AmPmOfDay",
	"MinuteOfHour", "SecondOfMinute", "NanoOfSecond", "MilliOfSecond", "OffsetSeconds", "InstantSeconds", "DayOfWeek", "HourOfAmPm"}

type signStyle uint8

const (
	signNormal signStyle = iota
	signAlways
	signNever
	signNotNegative
	signExceedsPad
)

// parsed is what a formatter extracted from text, before resolution.
type parsed struct {
	has  [fCount]bool
	val  [fCount]int64
	zone string
	// strict is the parse mode (parseStrict / parseLenient), not the
	// resolver style; caseSensitive likewise follows the builder.
	strict        bool
	caseSensitive bool
}

func (p *parsed) set(f dtField, v int64, errPos, okPos int) int {
	if p.has[f] && p.val[f] != v {
		return ^errPos
	}
	p.has[f] = true
	p.val[f] = v
	return okPos
}

// temporalValue is what a formatter prints from.
type temporalValue struct {
	date      DateParts
	time      TimeParts
	hasDate   bool
	hasTime   bool
	offset    int
	hasOffset bool
	zone      string
	instant   InstantParts
	hasInst   bool
}

func (v *temporalValue) field(f dtField) (int64, *DateTimeError) {
	unsupported := func() (int64, *DateTimeError) {
		return 0, dtErr("Unsupported field: %s", fieldNames[f])
	}
	switch f {
	case fYear, fYearOfEra, fMonth, fDay, fDayOfWeek:
		if !v.hasDate {
			return unsupported()
		}
		switch f {
		case fYear:
			return int64(v.date.Year), nil
		case fYearOfEra:
			if v.date.Year >= 1 {
				return int64(v.date.Year), nil
			}
			return 1 - int64(v.date.Year), nil
		case fMonth:
			return int64(v.date.Month), nil
		case fDay:
			return int64(v.date.Day), nil
		}
		return floorMod(v.date.EpochDay()+3, 7) + 1, nil
	case fHour, fClockHourAmPm, fAmPm, fMinute, fSecond, fNano, fMilli:
		if !v.hasTime {
			return unsupported()
		}
		switch f {
		case fHour:
			return int64(v.time.Hour), nil
		case fClockHourAmPm:
			h := v.time.Hour % 12
			if h == 0 {
				h = 12
			}
			return int64(h), nil
		case fAmPm:
			return int64(v.time.Hour / 12), nil
		case fMinute:
			return int64(v.time.Minute), nil
		case fSecond:
			return int64(v.time.Second), nil
		case fMilli:
			return int64(v.time.Nano / 1e6), nil
		}
		return int64(v.time.Nano), nil
	case fOffset:
		if !v.hasOffset {
			return unsupported()
		}
		return int64(v.offset), nil
	}
	return unsupported()
}

// ---- printer-parsers

type dtElem interface {
	print(b *strings.Builder, v *temporalValue) *DateTimeError
	// parse returns the new position, or ^errorIndex.
	parse(p *parsed, text string, pos int) int
}

type numberElem struct {
	field      dtField
	min, max   int
	sign       signStyle
	subsequent int  // width of adjacent fixed-width values that follow
	fixed      bool // made fixed-width by adjacent value parsing
}

func (e *numberElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	val, err := v.field(e.field)
	if err != nil {
		return err
	}
	abs := val
	if abs < 0 {
		abs = -abs
	}
	digits := strconv.FormatInt(abs, 10)
	if len(digits) > e.max {
		return dtErr("Field %s cannot be printed as the value %d exceeds the maximum print width of %d", fieldNames[e.field], val, e.max)
	}
	if val >= 0 {
		switch e.sign {
		case signExceedsPad:
			if e.min < 19 && len(digits) > e.min {
				b.WriteByte('+')
			}
		case signAlways:
			b.WriteByte('+')
		}
	} else {
		switch e.sign {
		case signNormal, signExceedsPad, signAlways:
			b.WriteByte('-')
		case signNotNegative:
			return dtErr("Field %s cannot be printed as the value %d cannot be negative according to the SignStyle", fieldNames[e.field], val)
		}
	}
	for i := len(digits); i < e.min; i++ {
		b.WriteByte('0')
	}
	b.WriteString(digits)
	return nil
}

func (s signStyle) accepts(positive, strict, fixedWidth bool) bool {
	switch s {
	case signNormal:
		return !positive || !strict
	case signAlways, signExceedsPad:
		return true
	}
	return !strict && !fixedWidth
}

func (e *numberElem) parse(p *parsed, text string, position int) int {
	length := len(text)
	if position == length {
		return ^position
	}
	negative, positive := false, false
	switch text[position] {
	case '+':
		if !e.sign.accepts(true, p.strict, e.min == e.max) {
			return ^position
		}
		positive = true
		position++
	case '-':
		if !e.sign.accepts(false, p.strict, e.min == e.max) {
			return ^position
		}
		negative = true
		position++
	default:
		if e.sign == signAlways && p.strict {
			return ^position
		}
	}
	effMin, effMax := 1, 9
	if p.strict || e.fixed {
		effMin, effMax = e.min, e.max
	}
	minEnd := position + effMin
	if minEnd > length {
		return ^position
	}
	effMax += e.subsequent
	// The magnitude: a pass that is kept reads at most 19 digits, which a
	// uint64 holds; the first pass of adjacent fields is thrown away.
	var total uint64
	pos := position
	for pass := 0; pass < 2; pass++ {
		maxEnd := pos + effMax
		if maxEnd > length {
			maxEnd = length
		}
		for pos < maxEnd {
			ch := text[pos]
			pos++
			if ch < '0' || ch > '9' {
				pos--
				if pos < minEnd {
					return ^position
				}
				break
			}
			total = total*10 + uint64(ch-'0')
		}
		if e.subsequent > 0 && pass == 0 {
			parseLen := pos - position
			effMax = parseLen - e.subsequent
			if effMax < effMin {
				effMax = effMin
			}
			pos = position
			total = 0
		} else {
			break
		}
	}
	limit := uint64(math.MaxInt64)
	if negative {
		if total == 0 && p.strict {
			return ^(position - 1)
		}
		limit++
	} else if e.sign == signExceedsPad && p.strict {
		parseLen := pos - position
		if positive {
			if parseLen <= e.min {
				return ^(position - 1)
			}
		} else if parseLen > e.min {
			return ^position
		}
	}
	// Beyond a long's range java.time leaves the last digit unread.
	if total > limit {
		total /= 10
		pos--
	}
	// SimpleDateFormat reads a whole number; this pack's lenient cap is
	// nine digits. A longer run is a field Calendar stores as an int,
	// which this pack does not emulate, so the parse is refused.
	if !p.strict && pos < length && text[pos] >= '0' && text[pos] <= '9' {
		return ^position
	}
	value := int64(total)
	if negative {
		value = -value
	}
	return p.set(e.field, value, position, pos)
}

// reducedElem is appendValueReduced(field, 2, 2, 2000): a two-digit year.
type reducedElem struct{ field dtField }

func (e *reducedElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	val, err := v.field(e.field)
	if err != nil {
		return err
	}
	if val < 0 {
		val = -val
	}
	fmt.Fprintf(b, "%02d", val%100)
	return nil
}

func (e *reducedElem) parse(p *parsed, text string, position int) int {
	n := &numberElem{field: e.field, min: 2, max: 2, sign: signNotNegative, fixed: true}
	tmp := *p
	// The two digits are not the year, so one already parsed is no conflict.
	tmp.has[e.field] = false
	pos := n.parse(&tmp, text, position)
	if pos < 0 {
		return pos
	}
	return p.set(e.field, 2000+tmp.val[e.field], position, pos)
}

type fractionElem struct {
	field    dtField
	min, max int
	point    bool
}

func (e *fractionElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	val, err := v.field(fNano)
	if err != nil {
		return err
	}
	digits := fmt.Sprintf("%09d", val)
	n := len(strings.TrimRight(digits, "0"))
	if n < e.min {
		n = e.min
	}
	if n > e.max {
		n = e.max
	}
	if n == 0 {
		return nil
	}
	if e.point {
		b.WriteByte('.')
	}
	b.WriteString(digits[:n])
	return nil
}

func (e *fractionElem) parse(p *parsed, text string, position int) int {
	effMin, effMax := 0, 9
	if p.strict {
		effMin, effMax = e.min, e.max
	}
	length := len(text)
	optional := func() int {
		if effMin > 0 {
			return ^position
		}
		return position
	}
	if position == length {
		return optional()
	}
	if e.point {
		if text[position] != '.' {
			return optional()
		}
		position++
	}
	minEnd := position + effMin
	if minEnd > length {
		return ^position
	}
	maxEnd := position + effMax
	if maxEnd > length {
		maxEnd = length
	}
	total := int64(0)
	pos := position
	for pos < maxEnd {
		ch := text[pos]
		pos++
		if ch < '0' || ch > '9' {
			if pos <= minEnd {
				return ^position
			}
			pos--
			break
		}
		total = total*10 + int64(ch-'0')
	}
	for i := pos - position; i < 9; i++ {
		total *= 10
	}
	return p.set(fNano, total, position, pos)
}

type literalElem struct{ text string }

func (e *literalElem) print(b *strings.Builder, _ *temporalValue) *DateTimeError {
	b.WriteString(e.text)
	return nil
}

func (e *literalElem) parse(p *parsed, text string, position int) int {
	if position > len(text) || position+len(e.text) > len(text) {
		return ^position
	}
	got := text[position : position+len(e.text)]
	if got != e.text && (p.caseSensitive || !strings.EqualFold(got, e.text)) {
		return ^position
	}
	return position + len(e.text)
}

// offsetElem is appendOffset(pattern, noOffsetText). colon and seconds
// describe the pattern: "+HH:MM:ss" is colon, minutes mandatory,
// seconds optional.
type offsetElem struct {
	noOffset string // "Z" or "+00:00" style text for zero
	colon    bool
	// minutes: 0 none, 1 optional, 2 mandatory; seconds likewise.
	minutes, seconds int
}

func (e *offsetElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	off, err := v.field(fOffset)
	if err != nil {
		return err
	}
	if off == 0 {
		b.WriteString(e.noOffset)
		return nil
	}
	abs := off
	sign := byte('+')
	if abs < 0 {
		abs = -abs
		sign = '-'
	}
	h, m, s := abs/3600, abs/60%60, abs%60
	b.WriteByte(sign)
	fmt.Fprintf(b, "%02d", h)
	if e.minutes == 2 || (e.minutes == 1 && m > 0) || (e.seconds > 0 && s > 0) {
		if e.colon {
			b.WriteByte(':')
		}
		fmt.Fprintf(b, "%02d", m)
		if e.seconds == 2 || (e.seconds == 1 && s > 0) {
			if e.colon {
				b.WriteByte(':')
			}
			fmt.Fprintf(b, "%02d", s)
		}
	}
	return nil
}

func (e *offsetElem) parse(p *parsed, text string, position int) int {
	length := len(text)
	if e.noOffset == "" {
		if position == length {
			return p.set(fOffset, 0, position, position)
		}
	} else {
		if position == length {
			return ^position
		}
		end := position + len(e.noOffset)
		if end <= length {
			got := text[position:end]
			if got == e.noOffset || (!p.caseSensitive && strings.EqualFold(got, e.noOffset)) {
				return p.set(fOffset, 0, position, end)
			}
		}
	}
	sign := text[position]
	if sign == '+' || sign == '-' {
		pos := position + 1
		two := func(colon bool) (int64, bool) {
			q := pos
			if colon {
				if q+1 > length || text[q] != ':' {
					return 0, false
				}
				q++
			}
			if q+2 > length {
				return 0, false
			}
			a, b := text[q], text[q+1]
			if a < '0' || a > '9' || b < '0' || b > '9' {
				return 0, false
			}
			v := int64(a-'0')*10 + int64(b-'0')
			if v > 59 {
				return 0, false
			}
			pos = q + 2
			return v, true
		}
		h, ok := two(false)
		var m, s int64
		if ok {
			minutes, seconds := e.minutes, e.seconds
			colon := e.colon
			if !p.strict {
				// Lenient parsing accepts any of the forms with the
				// pattern's separator: hours, then optional minutes
				// and seconds.
				minutes, seconds = 1, 1
			}
			if minutes > 0 {
				var got bool
				m, got = two(colon)
				if !got && minutes == 2 {
					ok = false
				}
				if got && seconds > 0 {
					s, got = two(colon)
					if !got && seconds == 2 {
						ok = false
					}
				}
			}
		}
		if ok {
			if h > 23 {
				return ^position
			}
			total := h*3600 + m*60 + s
			if sign == '-' {
				total = -total
			}
			return p.set(fOffset, total, position, pos)
		}
	}
	if e.noOffset == "" {
		return p.set(fOffset, 0, position, position)
	}
	return ^position
}

// zoneElem is appendZoneRegionId / appendZoneId.
type zoneElem struct{}

func (zoneElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	if v.zone == "" {
		return dtErr("Unable to extract ZoneId from temporal")
	}
	b.WriteString(v.zone)
	return nil
}

func (zoneElem) parse(p *parsed, text string, position int) int {
	end := position
	for end < len(text) {
		c := text[end]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '/' || c == '_' || c == '-' || c == '+' || c == ':' || c == '.' || c == '~') {
			break
		}
		end++
	}
	id := text[position:end]
	if id == "" {
		return ^position
	}
	if _, _, ok := resolveZone(id); !ok {
		return ^position
	}
	p.zone = id
	return end
}

// resolveZone interprets a ZoneId: a region, or a fixed offset.
func resolveZone(id string) (loc *time.Location, fixed bool, ok bool) {
	switch id {
	case "Z", "UTC", "GMT", "UT":
		return time.UTC, true, true
	}
	for _, prefix := range []string{"UTC", "GMT", "UT", ""} {
		if rest, found := strings.CutPrefix(id, prefix); found && len(rest) > 0 && (rest[0] == '+' || rest[0] == '-') {
			p := &parsed{strict: false, caseSensitive: true}
			e := &offsetElem{noOffset: "Z", colon: strings.Contains(rest, ":"), minutes: 1, seconds: 1}
			// A ZoneOffset is within 18 hours.
			if end := e.parse(p, rest, 0); end == len(rest) && p.val[fOffset] >= -64800 && p.val[fOffset] <= 64800 {
				return time.FixedZone(id, int(p.val[fOffset])), true, true
			}
			return nil, false, false
		}
	}
	if !strings.Contains(id, "/") || !zoneIDCase(id) {
		return nil, false, false
	}
	l, err := time.LoadLocation(id)
	if err != nil {
		return nil, false, false
	}
	return l, false, true
}

// zoneIDCase reports whether id is spelled as the zone database spells
// it. Zone ids are case-sensitive in Java; a case-insensitive file
// system would otherwise let time.LoadLocation accept any spelling.
func zoneIDCase(id string) bool {
	for _, root := range []string{"/usr/share/zoneinfo", "/usr/lib/zoneinfo", "/usr/share/lib/zoneinfo", "/etc/zoneinfo"} {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		dir := root
		for _, seg := range strings.Split(id, "/") {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return false
			}
			found := false
			for _, e := range entries {
				if e.Name() == seg {
					found = true
					break
				}
			}
			if !found {
				return false
			}
			dir += "/" + seg
		}
		return true
	}
	// No zone directory to consult (an embedded database): accept.
	return true
}

type optionalElem struct{ elems []dtElem }

func (e *optionalElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	mark := b.Len()
	for _, x := range e.elems {
		if err := x.print(b, v); err != nil {
			// An optional section whose field is unavailable prints nothing.
			s := b.String()[:mark]
			b.Reset()
			b.WriteString(s)
			return nil
		}
	}
	return nil
}

func (e *optionalElem) parse(p *parsed, text string, position int) int {
	saved := *p
	pos := position
	for _, x := range e.elems {
		pos = x.parse(p, text, pos)
		if pos < 0 {
			*p = saved
			return position
		}
	}
	return pos
}

// modeElem is parseStrict / parseLenient / parseCaseSensitive /
// parseCaseInsensitive: it changes how what follows is parsed.
type modeElem struct {
	strict, lenient, sensitive, insensitive bool
}

func (modeElem) print(*strings.Builder, *temporalValue) *DateTimeError { return nil }

func (e modeElem) parse(p *parsed, _ string, position int) int {
	switch {
	case e.strict:
		p.strict = true
	case e.lenient:
		p.strict = false
	case e.sensitive:
		p.caseSensitive = true
	case e.insensitive:
		p.caseSensitive = false
	}
	return position
}

// textElem is appendText for the fields with English names.
type textElem struct {
	field dtField
	full  bool
}

func (e *textElem) names() []string {
	var src []string
	switch e.field {
	case fMonth:
		src = monthNames[1:]
	case fDayOfWeek:
		src = dayNames[1:]
	case fAmPm:
		return []string{"AM", "PM"}
	}
	if e.full {
		return src
	}
	out := make([]string, len(src))
	for i, s := range src {
		out[i] = s[:3]
	}
	return out
}

func (e *textElem) base() int64 {
	if e.field == fAmPm {
		return 0
	}
	return 1
}

func (e *textElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	val, err := v.field(e.field)
	if err != nil {
		return err
	}
	b.WriteString(e.names()[val-e.base()])
	return nil
}

func (e *textElem) parse(p *parsed, text string, position int) int {
	best := -1
	bestLen := 0
	for i, n := range e.names() {
		if position+len(n) > len(text) || len(n) <= bestLen {
			continue
		}
		got := text[position : position+len(n)]
		if got == n || (!p.caseSensitive && strings.EqualFold(got, n)) {
			best, bestLen = i, len(n)
		}
	}
	if best < 0 {
		return ^position
	}
	return p.set(e.field, int64(best)+e.base(), position, position+bestLen)
}

// instantElem is appendInstant(): ISO_INSTANT.
type instantElem struct{}

func (instantElem) print(b *strings.Builder, v *temporalValue) *DateTimeError {
	if !v.hasInst {
		return dtErr("Unsupported field: InstantSeconds")
	}
	b.WriteString(formatInstant(v.instant))
	return nil
}

var instantInner = []dtElem{
	&numberElem{field: fYear, min: 4, max: 10, sign: signExceedsPad}, &literalElem{"-"},
	&numberElem{field: fMonth, min: 2, max: 2, sign: signNotNegative}, &literalElem{"-"},
	&numberElem{field: fDay, min: 2, max: 2, sign: signNotNegative}, &literalElem{"T"},
	&numberElem{field: fHour, min: 2, max: 2, sign: signNotNegative}, &literalElem{":"},
	&numberElem{field: fMinute, min: 2, max: 2, sign: signNotNegative}, &literalElem{":"},
	&numberElem{field: fSecond, min: 2, max: 2, sign: signNotNegative},
	&fractionElem{field: fNano, min: 0, max: 9, point: true},
	&offsetElem{noOffset: "Z", colon: true, minutes: 2, seconds: 1},
}

func (instantElem) parse(p *parsed, text string, position int) int {
	inner := &parsed{strict: p.strict, caseSensitive: p.caseSensitive}
	pos := position
	for _, e := range instantInner {
		pos = e.parse(inner, text, pos)
		if pos < 0 {
			return pos
		}
	}
	year, hour, min := inner.val[fYear], inner.val[fHour], inner.val[fMinute]
	sec, nano := inner.val[fSecond], inner.val[fNano]
	days := int64(0)
	if hour == 24 && min == 0 && sec == 0 && nano == 0 {
		hour = 0
		days = 1
	} else if hour == 23 && min == 59 && sec == 60 {
		sec = 59
	}
	// java.time resolves the year modulo 10000 and adds the rest as
	// whole 10000-year cycles.
	y := year % 10000
	d, err := NewDate(y, inner.val[fMonth], inner.val[fDay])
	if err != nil {
		return ^position
	}
	t, err := NewTime(hour, min, sec, 0)
	if err != nil {
		return ^position
	}
	if off := inner.val[fOffset]; off < -64800 || off > 64800 {
		return ^position
	}
	const secondsPer10000Years = 146097 * 25 * 86400
	secs := DateTimeParts{d, t}.EpochSecond(0) + days*86400 + (year/10000)*secondsPer10000Years
	ok := p.set(fInstant, secs-inner.val[fOffset], position, pos)
	if ok < 0 {
		return ok
	}
	return p.set(fNano, nano, position, pos)
}

// formatInstant is ISO_INSTANT: the fraction in groups of three digits.
func formatInstant(i InstantParts) string {
	const secondsPer10000Years = 146097 * 25 * 86400
	const secs0000To1970 = (146097*5 - (30*365 + 7)) * 86400
	var b strings.Builder
	in := i.Seconds
	if in >= -secs0000To1970 {
		zeroSecs := in - secondsPer10000Years + secs0000To1970
		hi := floorDiv(zeroSecs, secondsPer10000Years) + 1
		lo := floorMod(zeroSecs, secondsPer10000Years)
		ldt := DateTimeOfEpochSecond(lo-secs0000To1970, 0, 0)
		if hi > 0 {
			b.WriteByte('+')
			b.WriteString(strconv.FormatInt(hi, 10))
		}
		writeISODateTime(&b, ldt, true)
	} else {
		zeroSecs := in + secs0000To1970
		hi := zeroSecs / secondsPer10000Years
		lo := zeroSecs % secondsPer10000Years
		ldt := DateTimeOfEpochSecond(lo-secs0000To1970, 0, 0)
		pos := b.Len()
		writeISODateTime(&b, ldt, true)
		if hi < 0 {
			s := b.String()
			b.Reset()
			if ldt.Year == -10000 {
				b.WriteString(s[:pos])
				b.WriteString(strconv.FormatInt(hi-1, 10))
				b.WriteString(s[pos+2:])
			} else if lo == 0 {
				b.WriteString(s[:pos])
				b.WriteString(strconv.FormatInt(hi, 10))
				b.WriteString(s[pos:])
			} else {
				b.WriteString(s[:pos+1])
				b.WriteString(strconv.FormatInt(-hi, 10))
				b.WriteString(s[pos+1:])
			}
		}
	}
	if n := i.Nanos; n > 0 {
		b.WriteByte('.')
		switch {
		case n%1000000 == 0:
			fmt.Fprintf(&b, "%03d", n/1000000)
		case n%1000 == 0:
			fmt.Fprintf(&b, "%06d", n/1000)
		default:
			fmt.Fprintf(&b, "%09d", n)
		}
	}
	b.WriteByte('Z')
	return b.String()
}

// writeISODateTime writes yyyy-MM-ddTHH:mm:ss (seconds always) with the
// ISO year rules.
func writeISODateTime(b *strings.Builder, dt DateTimeParts, seconds bool) {
	b.WriteString(formatLocalDate(dt.DateParts))
	fmt.Fprintf(b, "T%02d:%02d", dt.Hour, dt.Minute)
	if seconds {
		fmt.Fprintf(b, ":%02d", dt.Second)
	}
}

// ---- formatters

// resolver styles
const (
	resolveStrict = iota
	resolveSmart
)

// Formatter is a java.time.format.DateTimeFormatter.
type Formatter struct {
	elems []dtElem
	style int
	// zone is the override zone (withZone).
	zone *time.Location
}

func seq(elems ...dtElem) []dtElem { return elems }

var (
	isoDateElems = seq(
		&numberElem{field: fYear, min: 4, max: 10, sign: signExceedsPad}, &literalElem{"-"},
		&numberElem{field: fMonth, min: 2, max: 2, sign: signNotNegative}, &literalElem{"-"},
		&numberElem{field: fDay, min: 2, max: 2, sign: signNotNegative})
	isoTimeElems = seq(
		&numberElem{field: fHour, min: 2, max: 2, sign: signNotNegative}, &literalElem{":"},
		&numberElem{field: fMinute, min: 2, max: 2, sign: signNotNegative},
		&optionalElem{seq(&literalElem{":"}, &numberElem{field: fSecond, min: 2, max: 2, sign: signNotNegative},
			&optionalElem{seq(&fractionElem{field: fNano, min: 0, max: 9, point: true})})})
	isoOffsetID = &offsetElem{noOffset: "Z", colon: true, minutes: 2, seconds: 1}

	// ISOLocalDate and the rest are the constants of DateTimeFormatter.
	ISOLocalDate      = &Formatter{elems: isoDateElems}
	ISOLocalTime      = &Formatter{elems: isoTimeElems}
	ISOLocalDateTime  = &Formatter{elems: concat(seq(modeElem{insensitive: true}), isoDateElems, seq(&literalElem{"T"}), isoTimeElems)}
	ISOOffsetDateTime = &Formatter{elems: concat(seq(modeElem{insensitive: true}), isoDateElems, seq(&literalElem{"T"}), isoTimeElems,
		seq(modeElem{lenient: true}, isoOffsetID, modeElem{strict: true}))}
	ISOZonedDateTime = &Formatter{elems: concat(ISOOffsetDateTime.elems,
		seq(&optionalElem{seq(&literalElem{"["}, modeElem{sensitive: true}, zoneElem{}, &literalElem{"]"})}))}
	ISOInstant = &Formatter{elems: seq(modeElem{insensitive: true}, instantElem{})}
	// ISODate and ISOTime and ISODateTime are the forms Spring's
	// @DateTimeFormat(iso = ...) uses: an optional offset or zone follows.
	ISODate = &Formatter{elems: concat(seq(modeElem{insensitive: true}), isoDateElems,
		seq(&optionalElem{seq(isoOffsetID)}))}
	ISOTime = &Formatter{elems: concat(seq(modeElem{insensitive: true}), isoTimeElems,
		seq(&optionalElem{seq(isoOffsetID)}))}
	ISODateTime = &Formatter{elems: concat(ISOLocalDateTime.elems,
		seq(&optionalElem{seq(isoOffsetID, &optionalElem{seq(&literalElem{"["}, modeElem{sensitive: true}, zoneElem{}, &literalElem{"]"})})}))}
)

func concat(parts ...[]dtElem) []dtElem {
	var out []dtElem
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Strict is withResolverStyle(ResolverStyle.STRICT).
func (f *Formatter) Strict() *Formatter {
	c := *f
	c.style = resolveStrict
	return &c
}

// WithZone is DateTimeFormatter.withZone.
func (f *Formatter) WithZone(loc *time.Location) *Formatter {
	c := *f
	c.zone = loc
	return &c
}

// Resolved is what a formatter produced from text.
type Resolved struct {
	Date      DateParts
	Time      TimeParts
	HasDate   bool
	HasTime   bool
	Offset    int
	HasOffset bool
	Zone      string
	Instant   InstantParts
	HasInst   bool
}

func abbreviate(text string) string {
	// DateTimeParseException abbreviates the text at 64 UTF-16 units;
	// for the ASCII and BMP text that occurs in practice bytes and
	// units agree closely enough only for ASCII, so count runes.
	r := []rune(text)
	if len(r) > 64 {
		return string(r[:64]) + "..."
	}
	return text
}

// Parse is DateTimeFormatter.parse followed by resolution.
func (f *Formatter) Parse(text string) (*Resolved, *DateTimeError) {
	p := &parsed{strict: true, caseSensitive: true}
	pos := 0
	for _, e := range f.elems {
		pos = e.parse(p, text, pos)
		if pos < 0 {
			break
		}
	}
	if pos < 0 {
		return nil, &DateTimeError{Parse: true, Message: fmt.Sprintf("Text '%s' could not be parsed at index %d", abbreviate(text), ^pos)}
	}
	if pos < len(text) {
		return nil, &DateTimeError{Parse: true, Message: fmt.Sprintf("Text '%s' could not be parsed, unparsed text found at index %d", abbreviate(text), pos)}
	}
	r, err := f.resolve(p)
	if err != nil {
		return nil, &DateTimeError{Parse: true, Message: fmt.Sprintf("Text '%s' could not be parsed: %s", abbreviate(text), err.Message)}
	}
	return r, nil
}

func checkField(f dtField, v, lo, hi int64, rangeDesc string) *DateTimeError {
	if v < lo || v > hi {
		return dtErr("Invalid value for %s (valid values %s): %d", fieldNames[f], rangeDesc, v)
	}
	return nil
}

// fieldRanges are ChronoField's ranges of the fields that resolution
// checks.
var fieldRanges = [fCount]struct {
	lo, hi int64
	desc   string
}{
	fYear:          {minYear, maxYear, "-999999999 - 999999999"},
	fYearOfEra:     {1, maxYear + 1, "1 - 999999999/1000000000"},
	fMonth:         {1, 12, "1 - 12"},
	fDay:           {1, 31, "1 - 28/31"},
	fHour:          {0, 23, "0 - 23"},
	fClockHourAmPm: {1, 12, "1 - 12"},
	fHourAmPm:      {0, 11, "0 - 11"},
	fAmPm:          {0, 1, "0 - 1"},
	fMinute:        {0, 59, "0 - 59"},
	fSecond:        {0, 59, "0 - 59"},
	fNano:          {0, 999999999, "0 - 999999999"},
	fMilli:         {0, 999, "0 - 999"},
	fDayOfWeek:     {1, 7, "1 - 7"},
}

func check(f dtField, v int64) *DateTimeError {
	return checkField(f, v, fieldRanges[f].lo, fieldRanges[f].hi, fieldRanges[f].desc)
}

// merge is Parsed.addFieldValue: a field two parts of the text give
// must agree.
func (p *parsed) merge(f dtField, v int64) *DateTimeError {
	if p.has[f] && p.val[f] != v {
		return dtErr("Conflict found: %s %d differs from %s %d", fieldNames[f], p.val[f], fieldNames[f], v)
	}
	p.has[f], p.val[f] = true, v
	return nil
}

// mergeFrom is Parsed.updateCheckConflict: the same for a field made
// from another, which the message names.
func (p *parsed) mergeFrom(from, f dtField, v int64) *DateTimeError {
	err := p.merge(f, v)
	if err != nil {
		err.Message += " while resolving  " + fieldNames[from]
	}
	return err
}

// take removes a field, as resolution does with one it has used.
func (p *parsed) take(f dtField, def int64) int64 {
	if !p.has[f] {
		return def
	}
	p.has[f] = false
	return p.val[f]
}

// resolve is java.time.format.Parsed.resolve under the STRICT and SMART
// styles, for the fields this package parses, in the JDK's order of
// checks. Every field a text gives is used, checked or compared, as the
// JDK does it; NewDate and NewTime are the only ways to a date and time.
func (f *Formatter) resolve(parsedFields *parsed) (*Resolved, *DateTimeError) {
	c := *parsedFields // resolution consumes fields
	p := &c
	r := &Resolved{Zone: p.zone}
	smart := f.style == resolveSmart
	if p.has[fInstant] {
		if sec := p.val[fInstant]; sec < minInstantSecond || sec > maxInstantSecond {
			return nil, dtErr("Instant exceeds minimum or maximum instant")
		}
	}

	// Dates. A year-of-era without an era is the year, or counts back
	// from a year that is not positive; STRICT leaves one alone.
	if p.has[fYearOfEra] {
		yoe := p.val[fYearOfEra]
		if err := check(fYearOfEra, yoe); err != nil {
			return nil, err
		}
		if smart || p.has[fYear] {
			p.has[fYearOfEra] = false
			if p.has[fYear] && p.val[fYear] <= 0 {
				yoe = 1 - yoe
			}
			if err := p.merge(fYear, yoe); err != nil {
				return nil, err
			}
		}
	}
	if p.has[fYear] && p.has[fMonth] && p.has[fDay] {
		y, m, d := p.take(fYear, 0), p.take(fMonth, 0), p.take(fDay, 0)
		for _, v := range []struct {
			f dtField
			v int64
		}{{fYear, y}, {fMonth, m}, {fDay, d}} {
			if err := check(v.f, v.v); err != nil {
				return nil, err
			}
		}
		if smart {
			d = min(d, int64(monthLength(y, int(m))))
		}
		date, err := NewDate(y, m, d)
		if err != nil {
			return nil, err
		}
		r.Date, r.HasDate = date, true
	}

	// Times. An hour of the half-day and AM/PM make an hour of the day.
	if p.has[fClockHourAmPm] {
		ch := p.take(fClockHourAmPm, 0)
		if !smart || ch != 0 {
			if err := check(fClockHourAmPm, ch); err != nil {
				return nil, err
			}
		}
		if ch == 12 {
			ch = 0
		}
		p.has[fHourAmPm], p.val[fHourAmPm] = true, ch
	}
	if p.has[fAmPm] && p.has[fHourAmPm] {
		ap, hour := p.take(fAmPm, 0), p.take(fHourAmPm, 0)
		if err := check(fAmPm, ap); err != nil {
			return nil, err
		}
		if err := check(fHourAmPm, hour); err != nil {
			return nil, err
		}
		if err := p.mergeFrom(fAmPm, fHour, ap*12+hour); err != nil {
			return nil, err
		}
	}
	if p.has[fNano] {
		if err := check(fNano, p.val[fNano]); err != nil {
			return nil, err
		}
		if p.has[fMilli] {
			ms := p.take(fMilli, 0)
			if err := check(fMilli, ms); err != nil {
				return nil, err
			}
			if err := p.mergeFrom(fMilli, fNano, ms*1e6+p.val[fNano]%1e6); err != nil {
				return nil, err
			}
		}
	}
	excessDays := false
	clock := func(h, m, s, n int64) *DateTimeError {
		if err := check(fMinute, m); err != nil {
			return err
		}
		if err := check(fNano, n); err != nil {
			return err
		}
		if smart && h == 24 && m == 0 && s == 0 && n == 0 {
			h, excessDays = 0, true
		}
		t, err := NewTime(h, m, s, n)
		if err != nil {
			return err
		}
		r.Time, r.HasTime = t, true
		return nil
	}
	if p.has[fHour] && p.has[fMinute] && p.has[fSecond] && p.has[fNano] {
		if err := clock(p.take(fHour, 0), p.take(fMinute, 0), p.take(fSecond, 0), p.take(fNano, 0)); err != nil {
			return nil, err
		}
	}
	// What is left makes a time from what it can; a time-of-day with a
	// gap (an hour and a second, a minute and a nanosecond) makes none,
	// and the JDK then checks no further.
	gap := false
	if !r.HasTime {
		if p.has[fMilli] {
			p.has[fNano], p.val[fNano] = true, p.take(fMilli, 0)*1e6
		}
		if !p.has[fHour] && !p.has[fMinute] && !p.has[fSecond] && !p.has[fNano] && smart && p.has[fAmPm] {
			ap := p.take(fAmPm, 0)
			if err := check(fAmPm, ap); err != nil {
				return nil, err
			}
			if err := clock(ap*12+6, 0, 0, 0); err != nil {
				return nil, err
			}
		}
		if p.has[fHour] {
			gap = !p.has[fMinute] && (p.has[fSecond] || p.has[fNano]) || p.has[fMinute] && !p.has[fSecond] && p.has[fNano]
			if !gap {
				if err := clock(p.take(fHour, 0), p.take(fMinute, 0), p.take(fSecond, 0), p.take(fNano, 0)); err != nil {
					return nil, err
				}
			}
		}
	}
	if !gap {
		for _, field := range []dtField{fNano, fSecond, fMinute, fHourAmPm, fHour, fAmPm} {
			if p.has[field] {
				if err := check(field, p.val[field]); err != nil {
					return nil, err
				}
			}
		}
	}

	// Cross-check what was not used to make the date or the time.
	conflict := func(field dtField, derived int64, from string) *DateTimeError {
		if p.has[field] && p.val[field] != derived {
			return dtErr("Conflict found: Field %s %d differs from %s %d derived from %s",
				fieldNames[field], derived, fieldNames[field], p.val[field], from)
		}
		return nil
	}
	if r.HasDate {
		if err := conflict(fDayOfWeek, floorMod(r.Date.EpochDay()+3, 7)+1, formatLocalDate(r.Date)); err != nil {
			return nil, err
		}
	}
	if r.HasTime {
		h, from := int64(r.Time.Hour), localTimeString(r.Time)
		for _, v := range []struct {
			f dtField
			v int64
		}{{fHour, h}, {fMinute, int64(r.Time.Minute)}, {fSecond, int64(r.Time.Second)}, {fNano, int64(r.Time.Nano)},
			{fHourAmPm, h % 12}, {fAmPm, h / 12}} {
			if err := conflict(v.f, v.v, from); err != nil {
				return nil, err
			}
		}
	}

	if excessDays && r.HasDate {
		next := DateOfEpochDay(r.Date.EpochDay() + 1)
		if err := check(fYear, int64(next.Year)); err != nil {
			return nil, err
		}
		r.Date = next
	}
	// An offset is only asked to be one where something is made of it.
	offset, inRange := p.val[fOffset], p.val[fOffset] >= -64800 && p.val[fOffset] <= 64800
	if p.has[fOffset] && inRange {
		r.Offset, r.HasOffset = int(offset), true
	}
	switch {
	case p.has[fInstant]:
		r.Instant, r.HasInst = InstantParts{Seconds: p.val[fInstant], Nanos: int(p.val[fNano])}, true
	case r.HasDate && r.HasTime && p.has[fOffset]:
		if !inRange {
			return nil, dtErr("Zone offset not in valid range: -18:00 to +18:00")
		}
		r.Instant, r.HasInst = InstantParts{Seconds: DateTimeParts{r.Date, r.Time}.EpochSecond(r.Offset), Nanos: r.Time.Nano}, true
	case r.HasDate && r.HasTime && (r.Zone != "" || f.zone != nil):
		if regionZone(r.Zone, f.zone) && (f.clockHourOrAmPm() || f.repeatedYear() || r.Date.Year < 1 || r.Date.Year > 9999) {
			// Go's zone rules are not shown to match the JDK for a
			// clock hour or AM/PM (gap and overlap), a repeated year,
			// or a year outside 1–9999. Refuse rather than guess.
			return nil, dtErr("Unable to obtain Instant from TemporalAccessor")
		}
		loc := f.zone
		if r.Zone != "" {
			loc, _, _ = resolveZone(r.Zone)
		}
		off := zoneOffsetLocal(loc, DateTimeParts{r.Date, r.Time})
		r.Instant, r.HasInst = InstantParts{Seconds: DateTimeParts{r.Date, r.Time}.EpochSecond(off), Nanos: r.Time.Nano}, true
	}
	return r, nil
}

// localTimeString is LocalTime.toString: seconds and the fraction only
// where they are not zero.
func localTimeString(t TimeParts) string {
	s := fmt.Sprintf("%02d:%02d", t.Hour, t.Minute)
	if t.Second > 0 || t.Nano > 0 {
		s += fmt.Sprintf(":%02d", t.Second)
	}
	switch n := t.Nano; {
	case n == 0:
	case n%1000000 == 0:
		s += fmt.Sprintf(".%03d", n/1000000)
	case n%1000 == 0:
		s += fmt.Sprintf(".%06d", n/1000)
	default:
		s += fmt.Sprintf(".%09d", n)
	}
	return s
}

// format prints a value.
func (f *Formatter) format(v *temporalValue) (string, *DateTimeError) {
	if f.zone != nil && v.hasInst {
		// An override zone re-expresses an instant in that zone.
		off := zoneOffsetAt(f.zone, v.instant.Seconds)
		dt := DateTimeOfEpochSecond(v.instant.Seconds, v.instant.Nanos, off)
		c := *v
		c.date, c.time, c.hasDate, c.hasTime = dt.DateParts, dt.TimeParts, true, true
		c.offset, c.hasOffset = off, true
		c.zone = f.zone.String()
		v = &c
	}
	var b strings.Builder
	for _, e := range f.elems {
		if err := e.print(&b, v); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

// FormatDate formats a LocalDate.
func (f *Formatter) FormatDate(d DateParts) (string, *DateTimeError) {
	return f.format(&temporalValue{date: d, hasDate: true})
}

// formatLocalDate is LocalDate.toString (and ISO_LOCAL_DATE).
func formatLocalDate(d DateParts) string {
	var b strings.Builder
	y := d.Year
	abs := y
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs < 1000 && y < 0:
		fmt.Fprintf(&b, "-%04d", abs)
	case abs < 1000:
		fmt.Fprintf(&b, "%04d", abs)
	case y > 9999:
		fmt.Fprintf(&b, "+%d", y)
	default:
		b.WriteString(strconv.Itoa(y))
	}
	fmt.Fprintf(&b, "-%02d-%02d", d.Month, d.Day)
	return b.String()
}

func walkElems(elems []dtElem, fn func(dtElem)) {
	for _, e := range elems {
		fn(e)
		if o, ok := e.(*optionalElem); ok {
			walkElems(o.elems, fn)
		}
	}
}

func (f *Formatter) clockHourOrAmPm() bool {
	found := false
	walkElems(f.elems, func(e dtElem) {
		switch x := e.(type) {
		case *numberElem:
			if x.field == fClockHourAmPm {
				found = true
			}
		case *textElem:
			if x.field == fAmPm {
				found = true
			}
		}
	})
	return found
}

func (f *Formatter) repeatedYear() bool {
	full, reduced := false, false
	walkElems(f.elems, func(e dtElem) {
		switch x := e.(type) {
		case *reducedElem:
			reduced = true
		case *numberElem:
			if x.field == fYear || x.field == fYearOfEra {
				full = true
			}
		}
	})
	return full && reduced
}

// regionZone reports a named TZDB region, whose gap, overlap and
// local-mean-time rules this pack does not claim to match.
func regionZone(id string, override *time.Location) bool {
	if id != "" {
		_, fixed, ok := resolveZone(id)
		return ok && !fixed
	}
	if override == nil {
		return false
	}
	name := override.String()
	_, fixed, ok := resolveZone(name)
	if ok {
		return !fixed
	}
	return strings.Contains(name, "/")
}

// CompilePattern is DateTimeFormatter.ofPattern for the pattern letters
// this package implements; any other letter is an error naming it.
func CompilePattern(pattern string) (*Formatter, error) {
	return compilePattern(pattern, false)
}

// CompileAnyPattern compiles a DateTimeFormatter pattern or, with simple
// set, a java.text.SimpleDateFormat pattern.
func CompileAnyPattern(pattern string, simple bool) (*Formatter, error) {
	return compilePattern(pattern, simple)
}

// compilePattern builds a formatter from a DateTimeFormatter pattern or,
// with simple set, from a java.text.SimpleDateFormat pattern (whose
// letters mean slightly different things and which parses leniently).
func compilePattern(pattern string, simple bool) (*Formatter, error) {
	elems, rest, err := compileSection(pattern, simple, false)
	if err != nil {
		return nil, err
	}
	if rest != "" {
		return nil, fmt.Errorf("pattern %q: unbalanced ']'", pattern)
	}
	f := &Formatter{elems: elems, style: resolveSmart}
	return f, nil
}

func compileSection(pattern string, simple, nested bool) ([]dtElem, string, error) {
	var out []dtElem
	// active is the value parser adjacent fixed-width values extend.
	var active *numberElem
	add := func(e dtElem) {
		if n, ok := e.(*numberElem); ok {
			if active != nil {
				if n.min == n.max && n.sign == signNotNegative {
					active.subsequent += n.max
					n.fixed = true
				} else {
					active.fixed = true
					active = n
				}
			} else {
				active = n
			}
		} else {
			active = nil
		}
		out = append(out, e)
	}
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch {
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			n := 1
			for i+n < len(pattern) && pattern[i+n] == c {
				n++
			}
			e, err := patternLetter(c, n, simple)
			if err != nil {
				return nil, "", fmt.Errorf("pattern %q: %v", pattern, err)
			}
			add(e)
			i += n
		case c == '\'':
			end := i + 1
			var lit strings.Builder
			for {
				if end >= len(pattern) {
					return nil, "", fmt.Errorf("pattern %q: unterminated quote", pattern)
				}
				if pattern[end] == '\'' {
					if end+1 < len(pattern) && pattern[end+1] == '\'' {
						lit.WriteByte('\'')
						end += 2
						continue
					}
					break
				}
				lit.WriteByte(pattern[end])
				end++
			}
			if lit.Len() == 0 {
				lit.WriteByte('\'')
			}
			add(&literalElem{lit.String()})
			i = end + 1
		case c == '[' && !simple:
			inner, rest, err := compileSection(pattern[i+1:], simple, true)
			if err != nil {
				return nil, "", err
			}
			add(&optionalElem{inner})
			pattern = rest
			i = 0
		case c == ']' && !simple:
			if !nested {
				return nil, "", fmt.Errorf("pattern %q: unbalanced ']'", pattern)
			}
			return out, pattern[i+1:], nil
		case (c == '{' || c == '}' || c == '#') && !simple:
			return nil, "", fmt.Errorf("pattern %q: reserved character %q", pattern, c)
		default:
			add(&literalElem{string(c)})
			i++
		}
	}
	if nested {
		return nil, "", fmt.Errorf("pattern %q: unterminated '['", pattern)
	}
	return out, "", nil
}

func patternLetter(c byte, n int, simple bool) (dtElem, error) {
	value := func(f dtField) (dtElem, error) {
		switch {
		case simple:
			// SimpleDateFormat pads to the letter count and parses any
			// number of digits.
			return &numberElem{field: f, min: n, max: 19, sign: signNotNegative}, nil
		case n == 1:
			return &numberElem{field: f, min: 1, max: 19, sign: signNormal}, nil
		case n == 2:
			return &numberElem{field: f, min: 2, max: 2, sign: signNotNegative}, nil
		}
		return nil, fmt.Errorf("too many pattern letters: %c", c)
	}
	// appendValue takes a minimum width of 19, appendFraction of 9.
	if !simple && (n > 19 || c == 'S' && n > 9) {
		return nil, fmt.Errorf("too many pattern letters: %c", c)
	}
	switch c {
	case 'y', 'u':
		f := fYearOfEra
		if c == 'u' {
			f = fYear
		}
		switch {
		case n == 2:
			return &reducedElem{field: f}, nil
		case simple:
			return &numberElem{field: f, min: n, max: 19, sign: signNotNegative}, nil
		case n < 4:
			return &numberElem{field: f, min: n, max: 19, sign: signNormal}, nil
		}
		return &numberElem{field: f, min: n, max: 19, sign: signExceedsPad}, nil
	case 'M', 'L':
		switch {
		case n <= 2:
			return value(fMonth)
		case n == 3:
			return &textElem{field: fMonth}, nil
		case n == 4:
			return &textElem{field: fMonth, full: true}, nil
		}
	case 'd':
		return value(fDay)
	case 'H':
		return value(fHour)
	case 'h':
		return value(fClockHourAmPm)
	case 'm':
		return value(fMinute)
	case 's':
		return value(fSecond)
	case 'S':
		if simple {
			return &numberElem{field: fMilli, min: n, max: 19, sign: signNotNegative}, nil
		}
		return &fractionElem{field: fNano, min: n, max: n}, nil
	case 'n':
		if !simple {
			return &numberElem{field: fNano, min: n, max: 19, sign: signNotNegative}, nil
		}
	case 'a':
		if n == 1 || simple {
			return &textElem{field: fAmPm}, nil
		}
	case 'E':
		if n <= 3 {
			return &textElem{field: fDayOfWeek}, nil
		}
		if n == 4 {
			return &textElem{field: fDayOfWeek, full: true}, nil
		}
	case 'X', 'x':
		zero := "Z"
		if c == 'x' {
			zero = map[int]string{1: "+00", 2: "+0000", 3: "+00:00", 4: "+0000", 5: "+00:00"}[n]
		}
		switch n {
		case 1:
			return &offsetElem{noOffset: zero, minutes: 1}, nil
		case 2:
			return &offsetElem{noOffset: zero, minutes: 2}, nil
		case 3:
			return &offsetElem{noOffset: zero, colon: true, minutes: 2}, nil
		case 4:
			return &offsetElem{noOffset: zero, minutes: 2, seconds: 1}, nil
		case 5:
			return &offsetElem{noOffset: zero, colon: true, minutes: 2, seconds: 1}, nil
		}
	case 'Z':
		switch {
		case n <= 3:
			return &offsetElem{noOffset: "+0000", minutes: 2}, nil
		case n == 5 && !simple:
			return &offsetElem{noOffset: "Z", colon: true, minutes: 2, seconds: 1}, nil
		}
	case 'V':
		if n == 2 && !simple {
			return zoneElem{}, nil
		}
	}
	return nil, fmt.Errorf("pattern letter %q (count %d) is not implemented", c, n)
}
