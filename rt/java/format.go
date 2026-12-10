// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"strconv"
	"strings"
)

// The java.util.Formatter exceptions.

type IllegalFormatException struct{ IllegalArgumentException }

var illegalFormatExceptionClass = jdkClass("java.util.IllegalFormatException", KindClass)

func (e *IllegalFormatException) As_IllegalFormatException() *IllegalFormatException { return e }
func (e *IllegalFormatException) Class_() *Class                                     { return illegalFormatExceptionClass }

type formatError struct {
	IllegalFormatException
	class *Class
}

func (e *formatError) Class_() *Class { return e.class }

var (
	missingFormatArgumentClass    = jdkClass("java.util.MissingFormatArgumentException", KindClass)
	unknownFormatConversionClass  = jdkClass("java.util.UnknownFormatConversionException", KindClass)
	illegalFormatConversionClass  = jdkClass("java.util.IllegalFormatConversionException", KindClass)
	illegalFormatPrecisionClass   = jdkClass("java.util.IllegalFormatPrecisionException", KindClass)
	formatFlagsMismatchClass      = jdkClass("java.util.FormatFlagsConversionMismatchException", KindClass)
	illegalFormatFlagsClass       = jdkClass("java.util.IllegalFormatFlagsException", KindClass)
	illegalFormatWidthClass       = jdkClass("java.util.IllegalFormatWidthException", KindClass)
	missingFormatWidthClass       = jdkClass("java.util.MissingFormatWidthException", KindClass)
	illegalFormatArgumentIdxClass = jdkClass("java.util.IllegalFormatArgumentIndexException", KindClass)
)

func newFormatError(class *Class, msg string) Throwable {
	e := &formatError{class: class}
	e.SetSelf(e)
	e.InitM(msg)
	return e
}

// StringFormat is String.format(format, args...) and
// String.formatted. It supports the conversions d x X o f e E g s S c
// b B h n and %, argument indexes (n$ and <), the flags - # + space 0
// , ( , width and precision, in the root locale.
//
// Floating-point conversions follow Java, not C: the value's shortest
// decimal digits (the ones Double.toString prints) are rounded
// half-up to the precision.
func StringFormat(format string, args []any) string {
	if format == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"s\" is null"))
	}
	var b strings.Builder
	next := 0
	last := -1
	for i := 0; i < len(format); {
		c := format[i]
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		start := i
		var sp spec
		j := i + 1
		k := j
		for k < len(format) && format[k] >= '0' && format[k] <= '9' {
			k++
		}
		if k > j && k < len(format) && format[k] == '$' {
			n, err := strconv.ParseInt(format[j:k], 10, 32)
			if err != nil || n == 0 {
				panic(newFormatError(illegalFormatArgumentIdxClass, "Illegal format argument index = "+format[j:k]))
			}
			sp.argIndex = int(n)
			j = k + 1
		} else if j < len(format) && format[j] == '<' {
			sp.relative = true
			j++
		}
		for j < len(format) && strings.IndexByte("-#+ 0,(", format[j]) >= 0 {
			sp.flags += string(format[j])
			j++
		}
		k = j
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
		}
		sp.width = -1
		if j > k {
			sp.width, _ = strconv.Atoi(format[k:j])
		}
		sp.prec = -1
		if j < len(format) && format[j] == '.' {
			j++
			k = j
			for j < len(format) && format[j] >= '0' && format[j] <= '9' {
				j++
			}
			if j == k {
				panic(newFormatError(unknownFormatConversionClass, "Conversion = '.'"))
			}
			sp.prec, _ = strconv.Atoi(format[k:j])
		}
		if j >= len(format) {
			panic(newFormatError(unknownFormatConversionClass, "Conversion = '%'"))
		}
		sp.conv = format[j]
		i = j + 1
		if sp.conv == 't' || sp.conv == 'T' {
			if i >= len(format) {
				panic(newFormatError(unknownFormatConversionClass, "Conversion = '"+string(sp.conv)+"'"))
			}
			sp.dt = format[i]
			i++
		}
		sp.text = format[start:i]
		if strings.IndexByte("dxXofeEgGaAsScCbBhHtT%n", sp.conv) < 0 {
			panic(newFormatError(unknownFormatConversionClass, "Conversion = '"+string(sp.conv)+"'"))
		}
		sp.check()
		switch sp.conv {
		case '%':
			b.WriteString(sp.justify("%"))
			continue
		case 'n':
			b.WriteString("\n")
			continue
		}
		var arg any
		switch {
		case sp.relative:
			if last < 0 || last >= len(args) {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+sp.text+"'"))
			}
			arg = args[last]
		case sp.argIndex > 0:
			if sp.argIndex > len(args) {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+sp.text+"'"))
			}
			last = sp.argIndex - 1
			arg = args[last]
		default:
			if next >= len(args) {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+sp.text+"'"))
			}
			last = next
			arg = args[next]
			next++
		}
		if sp.conv == 't' || sp.conv == 'T' {
			if arg == nil {
				b.WriteString(sp.caseOf(sp.justify("null")))
			} else {
				b.WriteString(sp.temporal(arg))
			}
			continue
		}
		b.WriteString(sp.format(arg))
	}
	return canonical(b.String())
}

type spec struct {
	argIndex int
	relative bool
	flags    string
	width    int
	prec     int
	conv     byte
	dt       byte // the date/time conversion after t or T
	text     string
}

// check refuses the combinations of flags, width and precision that
// java.util.Formatter refuses for the conversion, with its
// exceptions.
func (sp *spec) check() {
	bad := func(flags string) {
		for i := 0; i < len(flags); i++ {
			if sp.has(flags[i]) {
				panic(newFormatError(formatFlagsMismatchClass, "Conversion = "+string(sp.conv)+", Flags = "+string(flags[i])))
			}
		}
	}
	needWidth := func(flags string) {
		if sp.width < 0 {
			for i := 0; i < len(flags); i++ {
				if sp.has(flags[i]) {
					panic(newFormatError(missingFormatWidthClass, sp.text))
				}
			}
		}
	}
	noPrecision := func() {
		if sp.prec >= 0 {
			panic(newFormatError(illegalFormatPrecisionClass, strconv.Itoa(sp.prec)))
		}
	}
	numeric := func() {
		needWidth("-0")
		if sp.has('+') && sp.has(' ') || sp.has('-') && sp.has('0') {
			panic(newFormatError(illegalFormatFlagsClass, "Flags = '"+sp.flags+"'"))
		}
	}
	switch sp.conv {
	case 's', 'S', 'b', 'B', 'h', 'H':
		if sp.conv != 's' && sp.conv != 'S' {
			bad("#")
		}
		needWidth("-")
		bad("+ 0,(")
	case 'c', 'C':
		noPrecision()
		bad("#+ 0,(")
		needWidth("-")
	case 'd':
		noPrecision()
		bad("#")
		numeric()
	case 'o', 'x', 'X':
		noPrecision()
		bad(",")
		numeric()
	case 'e', 'E':
		bad(",")
		numeric()
	case 'g', 'G':
		bad("#")
		numeric()
	case 'f':
		numeric()
	case 'a', 'A':
		bad("(,")
		numeric()
	case 't', 'T':
		noPrecision()
		bad("#+ 0,(")
		needWidth("-")
	case '%':
		noPrecision()
		needWidth("-")
		bad("#+ 0,(")
	case 'n':
		noPrecision()
		if sp.width >= 0 {
			panic(newFormatError(illegalFormatWidthClass, strconv.Itoa(sp.width)))
		}
		if sp.flags != "" {
			panic(newFormatError(illegalFormatFlagsClass, "Flags = '"+sp.flags+"'"))
		}
	}
}

// temporal is the date and time conversions (%tY, %tH, %tF and the
// rest) for java.time values.
func (sp *spec) temporal(arg any) string {
	var date *LocalDate
	var tm *LocalTime
	switch v := arg.(type) {
	case *LocalDate:
		date = v
	case *LocalTime:
		tm = v
	case *LocalDateTime:
		date, tm = v.date, v.time
	case *OffsetDateTime:
		date, tm = v.ldt.date, v.ldt.time
	default:
		panic(newFormatError(illegalFormatConversionClass, string(sp.dt)+" != "+GetClass(arg).GetName()))
	}
	d := func(field string) *LocalDate {
		if date == nil {
			panic(New1((*UnsupportedTemporalTypeException).InitM, "Unsupported field: "+field))
		}
		return date
	}
	t := func(field string) *LocalTime {
		if tm == nil {
			panic(New1((*UnsupportedTemporalTypeException).InitM, "Unsupported field: "+field))
		}
		return tm
	}
	two := func(n int32) string { return pad(int64(n), 2) }
	hour12 := func() int32 {
		h := t("ClockHourOfAmPm").hour % 12
		if h == 0 {
			h = 12
		}
		return h
	}
	ampm := func() string {
		if t("AmPmOfDay").hour < 12 {
			return "am"
		}
		return "pm"
	}
	var out string
	switch sp.dt {
	case 'Y':
		out = pad(int64(d("YearOfEra").year), 4)
	case 'y':
		out = two(floorMod32(d("YearOfEra").year, 100))
	case 'C':
		out = two(d("YearOfEra").year / 100)
	case 'm':
		out = two(d("MonthOfYear").month)
	case 'd':
		out = two(d("DayOfMonth").day)
	case 'e':
		out = IntToString(d("DayOfMonth").day)
	case 'B':
		out = monthNames[d("MonthOfYear").month-1]
	case 'b', 'h':
		out = monthNames[d("MonthOfYear").month-1][:3]
	case 'A':
		out = dayNames[d("DayOfWeek").GetDayOfWeek().ordinal]
	case 'a':
		out = dayNames[d("DayOfWeek").GetDayOfWeek().ordinal][:3]
	case 'j':
		out = pad(int64(d("DayOfYear").GetDayOfYear()), 3)
	case 'H':
		out = two(t("HourOfDay").hour)
	case 'k':
		out = IntToString(t("HourOfDay").hour)
	case 'I':
		out = two(hour12())
	case 'l':
		out = IntToString(hour12())
	case 'M':
		out = two(t("MinuteOfHour").minute)
	case 'S':
		out = two(t("SecondOfMinute").second)
	case 'L':
		out = pad(int64(t("MilliOfSecond").nano/1e6), 3)
	case 'N':
		out = pad(int64(t("NanoOfSecond").nano), 9)
	case 'p':
		out = ampm()
	case 'F':
		out = pad(int64(d("YearOfEra").year), 4) + "-" + two(date.month) + "-" + two(date.day)
	case 'D':
		out = two(d("MonthOfYear").month) + "/" + two(date.day) + "/" + two(floorMod32(date.year, 100))
	case 'T':
		out = two(t("HourOfDay").hour) + ":" + two(tm.minute) + ":" + two(tm.second)
	case 'R':
		out = two(t("HourOfDay").hour) + ":" + two(tm.minute)
	case 'r':
		out = two(hour12()) + ":" + two(tm.minute) + ":" + two(tm.second) + " " + strings.ToUpper(ampm())
	default:
		panic(newFormatError(unknownFormatConversionClass, "Conversion = 't'"))
	}
	if sp.conv == 'T' {
		out = strings.ToUpper(out)
	}
	return sp.justify(out)
}

func floorMod32(a, b int32) int32 {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

func (sp *spec) has(f byte) bool { return strings.IndexByte(sp.flags, f) >= 0 }

func (sp *spec) justify(s string) string {
	n := int(StringLength(s))
	if n >= sp.width {
		return s
	}
	pad := strings.Repeat(" ", sp.width-n)
	if sp.has('-') {
		return s + pad
	}
	return pad + s
}

// hexFloat is %a and %A: Formatter's HEXADECIMAL_FLOAT. The significand
// is rounded half-even to the precision (a precision of 0 is 1, and
// none or 13 or more is Double.toHexString's digits, padded with zeros
// to the precision); a subnormal is normalised first, as the JDK does.
func (sp *spec) hexFloat(d float64) string {
	upper := sp.conv == 'A'
	nan, inf := "NaN", "Infinity"
	if upper {
		nan, inf = "NAN", "INFINITY"
	}
	if d != d {
		return sp.justify(nan)
	}
	neg := math.Signbit(d)
	abs := math.Abs(d)
	lead := ""
	switch {
	case neg && sp.has('('):
		lead = "("
	case neg:
		lead = "-"
	case sp.has('+'):
		lead = "+"
	case sp.has(' '):
		lead = " "
	}
	trail := ""
	if neg && sp.has('(') {
		trail = ")"
	}
	if math.IsInf(abs, 0) {
		return sp.justify(lead + inf + trail)
	}
	prec := sp.prec
	switch {
	case prec == -1:
		prec = 0
	case prec == 0:
		prec = 1
	}
	s := hexDouble(abs, prec)
	var b strings.Builder
	b.WriteString(lead)
	if upper {
		b.WriteString("0X")
	} else {
		b.WriteString("0x")
	}
	if sp.has('0') {
		leading := 2
		if sp.has(' ') || sp.has('+') || neg {
			leading = 3
		}
		b.WriteString(strings.Repeat("0", max(0, sp.width-len(s)-leading)))
	}
	i := strings.IndexByte(s, 'p')
	mant, exp := s[:i], s[i+1:]
	if prec != 0 {
		if dot := strings.IndexByte(mant, '.'); dot >= 0 {
			if n := prec - (len(mant) - dot - 1); n > 0 {
				mant += strings.Repeat("0", n)
			}
		}
	}
	if upper {
		mant = strings.ToUpper(mant)
		b.WriteString(mant + "P" + exp)
	} else {
		b.WriteString(mant + "p" + exp)
	}
	b.WriteString(trail)
	return sp.justify(b.String())
}

// hexDouble is Formatter.hexDouble: the text of a non-negative finite
// double after "0x", rounded to prec hexadecimal digits when prec is
// from 1 to 12.
func hexDouble(d float64, prec int) string {
	if d == 0 || prec == 0 || prec >= 13 {
		return DoubleToHexString(d)[2:]
	}
	bits := math.Float64bits(d)
	scaled := 0
	if bits>>52 == 0 {
		// Subnormal: normalise (by 2^54, as the JDK does).
		bits = math.Float64bits(d * (1 << 54))
		scaled = 54
	}
	shift := uint(52 - 4*prec)
	keep := (bits & 0x7fffffffffffffff) >> shift
	rounding := bits & (1<<shift - 1)
	leastZero := keep&1 == 0
	round := rounding&(1<<(shift-1)) != 0
	sticky := shift > 1 && rounding&^(1<<(shift-1)) != 0
	if (leastZero && round && sticky) || (!leastZero && round) {
		keep++
	}
	exp := int(keep>>(4*uint(prec))) - 1023 - scaled
	frac := keep & (1<<(4*uint(prec)) - 1)
	h := strconv.FormatUint(frac, 16)
	digits := strings.TrimRight(strings.Repeat("0", prec-len(h))+h, "0")
	if digits == "" {
		digits = "0"
	}
	return "1." + digits + "p" + strconv.Itoa(exp)
}

// number lays out a magnitude with its sign, grouping and zero
// padding.
func (sp *spec) number(neg bool, mag string, group bool) string {
	if group && sp.has(',') {
		intPart, frac, hasFrac := strings.Cut(mag, ".")
		mag = groupThousands(intPart)
		if hasFrac {
			mag += "." + frac
		}
	}
	prefix, suffix := "", ""
	switch {
	case neg && sp.has('('):
		prefix, suffix = "(", ")"
	case neg:
		prefix = "-"
	case sp.has('+'):
		prefix = "+"
	case sp.has(' '):
		prefix = " "
	}
	if sp.has('0') && !sp.has('-') {
		if n := sp.width - len(prefix) - len(mag) - len(suffix); n > 0 {
			mag = strings.Repeat("0", n) + mag
		}
	}
	return sp.justify(prefix + mag + suffix)
}

func groupThousands(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	first := len(digits) % 3
	if first > 0 {
		b.WriteString(digits[:first])
	}
	for i := first; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

func (sp *spec) mismatch(arg any) Throwable {
	return newFormatError(illegalFormatConversionClass, string(sp.conv)+" != "+GetClass(arg).GetName())
}

func (sp *spec) format(arg any) string {
	if arg == nil {
		switch sp.conv {
		case 'b', 'B':
			return sp.caseOf(sp.justify(sp.truncate("false")))
		}
		return sp.caseOf(sp.justify(sp.truncate("null")))
	}
	switch sp.conv {
	case 'd':
		if bi, ok := arg.(*BigInteger); ok {
			return sp.number(bi.Signum() < 0, bi.Abs().ToString(), true)
		}
		v, ok := formatInt(arg)
		if !ok {
			panic(sp.mismatch(arg))
		}
		u := uint64(v)
		if v < 0 {
			u = uint64(-(v + 1)) + 1
		}
		return sp.number(v < 0, strconv.FormatUint(u, 10), true)
	case 'x', 'X', 'o':
		u, ok := formatUint(arg)
		if !ok {
			panic(sp.mismatch(arg))
		}
		base := 16
		if sp.conv == 'o' {
			base = 8
		}
		s := strconv.FormatUint(u, base)
		if sp.has('#') {
			if base == 16 {
				s = "0x" + s
			} else {
				s = "0" + s
			}
		}
		if sp.has('0') && !sp.has('-') && len(s) < sp.width {
			if strings.HasPrefix(s, "0x") {
				s = "0x" + strings.Repeat("0", sp.width-len(s)) + s[2:]
			} else {
				s = strings.Repeat("0", sp.width-len(s)) + s
			}
		}
		return sp.caseOf(sp.justify(s))
	case 'a', 'A':
		d, ok := formatFloat(arg)
		if !ok {
			panic(sp.mismatch(arg))
		}
		return sp.hexFloat(d)
	case 'f', 'e', 'E', 'g', 'G':
		if bd, ok := arg.(*BigDecimal); ok && sp.conv == 'f' {
			prec := sp.prec
			if prec < 0 {
				prec = 6
			}
			r := bd.SetScaleMode(int32(prec), RoundingModeHalfUp)
			return sp.number(r.Signum() < 0, r.Abs().ToPlainString(), true)
		}
		d, ok := formatFloat(arg)
		if !ok {
			panic(sp.mismatch(arg))
		}
		// The upper-case conversions (%E, %G, %A) print the words in
		// upper case too.
		nan, inf := "NaN", "Infinity"
		if sp.conv == 'E' || sp.conv == 'G' || sp.conv == 'A' {
			nan, inf = "NAN", "INFINITY"
		}
		switch {
		case d != d:
			return sp.justify(nan)
		case math.IsInf(d, 0):
			s := inf
			switch {
			case d < 0 && sp.has('('):
				s = "(" + inf + ")"
			case d < 0:
				s = "-" + inf
			case sp.has('+'):
				s = "+" + inf
			case sp.has(' '):
				s = " " + inf
			}
			return sp.justify(s)
		}
		prec := sp.prec
		if prec < 0 {
			prec = 6
		}
		neg := math.Signbit(d)
		abs := math.Abs(d)
		switch sp.conv {
		case 'f':
			return sp.number(neg, javaFixed(abs, prec, sp.has('#')), true)
		case 'g', 'G':
			if prec == 0 {
				prec = 1
			}
			// %g: fixed for 10^-4 <= x < 10^precision (after
			// rounding), scientific otherwise.
			if abs == 0 || (roundedAtLeast(abs, prec, 1e-4) && !roundedAtLeast(abs, prec, math.Pow(10, float64(prec)))) {
				digits, exp := shortestDigits(abs)
				if abs == 0 {
					digits, exp = "0", 0
				}
				_ = digits
				fprec := prec - (exp + 1)
				if r, carry := roundHalfUp(digits, prec); carry && r != "" {
					fprec--
				}
				if fprec < 0 {
					fprec = 0
				}
				return sp.caseOf(sp.number(neg, javaFixed(abs, fprec, false), true))
			}
			return sp.caseOf(sp.number(neg, javaScientific(abs, prec-1, false), false))
		}
		return sp.caseOf(sp.number(neg, javaScientific(abs, prec, sp.has('#')), false))
	case 's', 'S':
		return sp.caseOf(sp.justify(sp.truncate(Str(arg))))
	case 'c', 'C':
		var cp int32
		switch v := arg.(type) {
		case *uint16:
			cp = int32(*v)
		case *int32:
			cp = *v
		case *int8:
			cp = int32(*v)
		case *int16:
			cp = int32(*v)
		default:
			panic(sp.mismatch(arg))
		}
		return sp.justify(sp.caseOf(fromCodePoint(cp)))
	case 'b', 'B':
		v, ok := arg.(*bool)
		return sp.caseOf(sp.justify(sp.truncate(BooleanToString(!ok || *v))))
	case 'h', 'H':
		return sp.caseOf(sp.justify(sp.truncate(IntToHexString(HashCode(arg)))))
	}
	panic(newFormatError(unknownFormatConversionClass, "Conversion = '"+string(sp.conv)+"'"))
}

// roundedAtLeast reports whether d, rounded half-up to prec
// significant digits, is >= bound.
func roundedAtLeast(d float64, prec int, bound float64) bool {
	digits, exp := shortestDigits(d)
	r, carry := roundHalfUp(digits, prec)
	if carry {
		exp++
		r = r[:len(r)-1]
	}
	if r == "" {
		return d >= bound
	}
	v, err := strconv.ParseFloat(r[:1]+"."+r[1:]+"e"+strconv.Itoa(exp), 64)
	if err != nil {
		return d >= bound
	}
	return v >= bound
}

func (sp *spec) caseOf(s string) string {
	switch sp.conv {
	case 'S', 'C', 'X', 'E', 'G', 'B', 'H':
		return StringToUpperCase(s)
	}
	return s
}

func (sp *spec) truncate(s string) string {
	if sp.prec >= 0 && int(StringLength(s)) > sp.prec {
		return StringSubstring(s, 0, int32(sp.prec))
	}
	return s
}

func shortestDigits(d float64) (string, int) {
	e := shortest(d, 64)
	mant, expS, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expS)
	return strings.Replace(mant, ".", "", 1), exp
}

// roundHalfUp rounds a digit string to keep digits and reports a
// carry into a new leading digit.
func roundHalfUp(digits string, keep int) (string, bool) {
	if keep >= len(digits) {
		return digits + strings.Repeat("0", keep-len(digits)), false
	}
	if keep < 0 {
		return "", false
	}
	up := digits[keep] >= '5'
	out := []byte(digits[:keep])
	if !up {
		return string(out), false
	}
	for i := len(out) - 1; i >= 0; i-- {
		if out[i] < '9' {
			out[i]++
			return string(out), false
		}
		out[i] = '0'
	}
	return "1" + string(out), true
}

// javaFixed is the %f layout of a non-negative value.
func javaFixed(d float64, prec int, alt bool) string {
	digits, exp := shortestDigits(d)
	if d == 0 {
		digits, exp = "0", 0
	}
	point := exp + 1
	if point < 0 {
		digits = strings.Repeat("0", -point) + digits
		point = 0
	}
	r, carry := roundHalfUp(digits, point+prec)
	if carry {
		point++
	}
	if len(r) < point {
		r += strings.Repeat("0", point-len(r))
	}
	intPart, frac := r[:point], r[point:]
	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	if prec == 0 {
		if alt {
			return intPart + "."
		}
		return intPart
	}
	return intPart + "." + frac
}

// javaScientific is the %e layout of a non-negative value.
func javaScientific(d float64, prec int, alt bool) string {
	digits, exp := shortestDigits(d)
	if d == 0 {
		digits, exp = "0", 0
	}
	r, carry := roundHalfUp(digits, prec+1)
	if carry {
		r = r[:prec+1]
		exp++
	}
	mant := r[:1]
	if prec > 0 {
		mant += "." + r[1:]
	} else if alt {
		mant += "."
	}
	sign := "+"
	if exp < 0 {
		sign = "-"
		exp = -exp
	}
	e := strconv.Itoa(exp)
	if len(e) < 2 {
		e = "0" + e
	}
	return mant + "e" + sign + e
}

func formatInt(v any) (int64, bool) {
	switch x := v.(type) {
	case *int32:
		return int64(*x), true
	case *int64:
		return *x, true
	case *int16:
		return int64(*x), true
	case *int8:
		return int64(*x), true
	}
	return 0, false
}

// formatUint is the two's-complement magnitude %x and %o print, at
// the argument's own width.
func formatUint(v any) (uint64, bool) {
	switch x := v.(type) {
	case *int32:
		return uint64(uint32(*x)), true
	case *int64:
		return uint64(*x), true
	case *int16:
		return uint64(uint16(*x)), true
	case *int8:
		return uint64(uint8(*x)), true
	}
	return 0, false
}

func formatFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case *float64:
		return *x, true
	case *float32:
		// Formatter widens a Float to double: %.10f of 0.1f is
		// 0.1000000015, not 0.1000000000.
		return float64(*x), true
	}
	return 0, false
}
