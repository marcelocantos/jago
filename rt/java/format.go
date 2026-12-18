// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"strconv"
	"strings"
)

// java.util.Formatter, ported from the JDK 21 source: the parser
// (Formatter.parse and its FORMAT_SPECIFIER expression), the checks
// FormatSpecifier makes as it is built, and the print methods for each
// argument type, with FormattedFPDecimal for the floating-point
// conversions and BigDecimalLayout for BigDecimal. The format locale is
// the default locale, which jago models only for English
// (needEnglishDefault), where the zero digit is '0', the separators are
// '.' and ',' and groups have three digits.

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
	duplicateFormatFlagsClass     = jdkClass("java.util.DuplicateFormatFlagsException", KindClass)
	illegalFormatCodePointClass   = jdkClass("java.util.IllegalFormatCodePointException", KindClass)
	formatterClass                = jdkClass("java.util.Formatter", KindClass)
)

func newFormatError(class *Class, msg string) Throwable {
	e := &formatError{class: class}
	e.SetSelf(e)
	e.InitM(msg)
	return e
}

func unknownConversion(s string) Throwable {
	return newFormatError(unknownFormatConversionClass, "Conversion = '"+s+"'")
}

// Formattable is java.util.Formattable: %s and %S hand the formatter,
// the flags (Formatter's own bits, which FormattableFlags names), the
// width and the precision to formatTo.
type Formattable interface {
	FormatTo(f *Formatter, flags, width, precision int32)
}

// Formatter is java.util.Formatter writing to a StringBuilder (new
// Formatter()), or to the PrintStream or PrintWriter whose printf made
// it. Its locale is the default locale.
type Formatter struct {
	Object
	sb  *strings.Builder
	out func(string)
}

func (f *Formatter) Class_() *Class { return formatterClass }

// NewFormatter is new Formatter().
func NewFormatter() *Formatter {
	needEnglishDefault("new Formatter()")
	sb := &strings.Builder{}
	return &Formatter{sb: sb, out: func(s string) { sb.WriteString(s) }}
}

// Format is Formatter.format(String, Object...).
func (f *Formatter) Format(format string, args []any) *Formatter {
	f.format(format, args)
	return f
}

// ToString is Formatter.toString: the destination's text.
func (f *Formatter) ToString() string {
	if f.sb == nil {
		return GetClass(f).GetName() + "@" + IntToHexString(identityHash(f))
	}
	return canonical(f.sb.String())
}

// StringFormat is String.format(format, args...) and String.formatted
// in the English default locale.
func StringFormat(format string, args []any) string {
	sb := &strings.Builder{}
	f := &Formatter{sb: sb, out: func(s string) { sb.WriteString(s) }}
	f.format(format, args)
	return canonical(sb.String())
}

// Flags (java.util.Formatter.Flags).
const (
	fmtLeft     = 1 << 0 // '-'
	fmtUpper    = 1 << 1 // '^'
	fmtAlt      = 1 << 2 // '#'
	fmtPlus     = 1 << 3 // '+'
	fmtSpace    = 1 << 4 // ' '
	fmtZero     = 1 << 5 // '0'
	fmtGroup    = 1 << 6 // ','
	fmtParen    = 1 << 7 // '('
	fmtPrevious = 1 << 8 // '<'
)

const fmtFlagChars = "-^#+ 0,(<"

func fmtFlagsString(f int) string {
	var b strings.Builder
	for i := 0; i < len(fmtFlagChars); i++ {
		if f&(1<<i) != 0 {
			b.WriteByte(fmtFlagChars[i])
		}
	}
	return b.String()
}

func fmtFlag(c uint16) int {
	switch c {
	case '-':
		return fmtLeft
	case '#':
		return fmtAlt
	case '+':
		return fmtPlus
	case ' ':
		return fmtSpace
	case '0':
		return fmtZero
	case ',':
		return fmtGroup
	case '(':
		return fmtParen
	case '<':
		return fmtPrevious
	}
	return 0
}

// fmtConversionValid is Conversion.isValid.
func fmtConversionValid(c uint16) bool {
	return c < 0x80 && strings.IndexByte("bBsShHcCdoxXeEgGfaAn%", byte(c)) >= 0
}

// fmtDateTimeValid is DateTime.isValid.
func fmtDateTimeValid(c uint16) bool {
	return c < 0x80 && strings.IndexByte("HIklMNLQpsSTzZaAbBCdehjmyYrRcDF", byte(c)) >= 0
}

func isDigitUnit(c uint16) bool { return c >= '0' && c <= '9' }

func isLetterOrPercent(c uint16) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '%'
}

// fmtSpec is a FormatSpecifier, or a FixedString when fixed is set.
type fmtSpec struct {
	fixed     string
	isFixed   bool
	index     int // -2 fixed or text, -1 relative, 0 ordinary, n explicit
	flags     int
	width     int
	precision int
	dt        bool
	c         uint16
}

// parseInt is Integer.parseInt over decimal digits: false when the
// value does not fit an int.
func parseIntUnits(u []uint16) (int, bool) {
	v := int64(0)
	for _, c := range u {
		v = v*10 + int64(c-'0')
		if v > math.MaxInt32 {
			return 0, false
		}
	}
	return int(v), true
}

// fmtParse is Formatter.parse.
func fmtParse(s string) []*fmtSpec {
	u := units(s)
	var al []*fmtSpec
	fixed := func(from, to int) {
		al = append(al, &fmtSpec{isFixed: true, index: -2, fixed: fromUnits(u[from:to])})
	}
	i, max := 0, len(u)
	for i < max {
		n := -1
		for k := i; k < max; k++ {
			if u[k] == '%' {
				n = k
				break
			}
		}
		if n < 0 {
			fixed(i, max)
			break
		}
		if i != n {
			fixed(i, n)
		}
		i = n + 1
		if i >= max {
			panic(unknownConversion("%"))
		}
		c := u[i]
		if fmtConversionValid(c) {
			al = append(al, newFmtSpecChar(c))
			i++
			continue
		}
		sp, end := matchFmtSpec(u, n)
		if sp == nil {
			panic(unknownConversion(fromUnits(u[i : i+1])))
		}
		al = append(al, sp)
		i = end
	}
	return al
}

func newFmtSpecChar(c uint16) *fmtSpec {
	sp := &fmtSpec{width: -1, precision: -1, c: c}
	if c >= 'A' && c <= 'Z' {
		sp.flags = fmtUpper
		sp.c = c + 'a' - 'A'
	}
	if c == 'n' || c == '%' {
		sp.index = -2
	}
	return sp
}

// matchFmtSpec matches FORMAT_SPECIFIER,
// %(\d+\$)?([-#+ 0,(\<]*)?(\d+)?(\.\d+)?([tT])?([a-zA-Z%]), at n, and
// builds the specifier as FormatSpecifier(String, Matcher) does. The
// expression matches at most one way, so it is matched greedily
// without backtracking. A nil result is no match.
func matchFmtSpec(u []uint16, n int) (*fmtSpec, int) {
	max := len(u)
	p := n + 1
	idxFrom, idxTo := -1, -1
	q := p
	for q < max && isDigitUnit(u[q]) {
		q++
	}
	if q > p && q < max && u[q] == '$' {
		idxFrom, idxTo = p, q
		p = q + 1
	}
	flagsFrom := p
	for p < max && fmtFlag(u[p]) != 0 {
		p++
	}
	flagsTo := p
	widthFrom := p
	for p < max && isDigitUnit(u[p]) {
		p++
	}
	widthTo := p
	precFrom, precTo := -1, -1
	if p+1 < max && u[p] == '.' && isDigitUnit(u[p+1]) {
		precFrom = p + 1
		p++
		for p < max && isDigitUnit(u[p]) {
			p++
		}
		precTo = p
	}
	tT := uint16(0)
	if p+1 < max && (u[p] == 't' || u[p] == 'T') && isLetterOrPercent(u[p+1]) {
		tT = u[p]
		p++
	}
	if p >= max || !isLetterOrPercent(u[p]) {
		return nil, 0
	}
	conv := u[p]
	p++

	sp := &fmtSpec{width: -1, precision: -1}
	if idxFrom >= 0 {
		v, ok := parseIntUnits(u[idxFrom:idxTo])
		if !ok {
			panic(newFormatError(illegalFormatArgumentIdxClass, "Format argument index: (not representable as int)"))
		}
		if v <= 0 {
			panic(newFormatError(illegalFormatArgumentIdxClass, "Illegal format argument index = "+strconv.Itoa(v)))
		}
		sp.index = v
	}
	for k := flagsFrom; k < flagsTo; k++ {
		v := fmtFlag(u[k])
		if sp.flags&v != 0 {
			panic(newFormatError(duplicateFormatFlagsClass, "Flags = '"+fmtFlagsString(v)+"'"))
		}
		sp.flags |= v
	}
	if sp.flags&fmtPrevious != 0 {
		sp.index = -1
	}
	if widthTo > widthFrom {
		v, ok := parseIntUnits(u[widthFrom:widthTo])
		if !ok {
			panic(newFormatError(illegalFormatWidthClass, strconv.Itoa(math.MinInt32)))
		}
		sp.width = v
	}
	if precFrom >= 0 {
		v, ok := parseIntUnits(u[precFrom:precTo])
		if !ok {
			panic(newFormatError(illegalFormatPrecisionClass, strconv.Itoa(math.MinInt32)))
		}
		sp.precision = v
	}
	if tT != 0 {
		sp.dt = true
		if tT == 'T' {
			sp.flags |= fmtUpper
		}
	}
	sp.c = conv
	if !sp.dt {
		if !fmtConversionValid(conv) {
			panic(unknownConversion(fromUnits([]uint16{conv})))
		}
		if conv >= 'A' && conv <= 'Z' {
			sp.flags |= fmtUpper
			sp.c = conv + 'a' - 'A'
		}
		if sp.c == 'n' || sp.c == '%' {
			sp.index = -2
		}
	}
	switch {
	case sp.dt:
		sp.checkDateTime()
	case strings.IndexByte("bsh", byte(sp.c)) >= 0:
		sp.checkGeneral()
	case sp.c == 'c':
		sp.checkCharacter()
	case strings.IndexByte("dox", byte(sp.c)) >= 0:
		sp.checkInteger()
	case strings.IndexByte("egfa", byte(sp.c)) >= 0:
		sp.checkFloat()
	default:
		sp.checkText()
	}
	return sp, p
}

// String is FormatSpecifier.toString, which the exceptions quote.
func (sp *fmtSpec) String() string {
	if sp.isFixed {
		return sp.fixed
	}
	var b strings.Builder
	b.WriteByte('%')
	b.WriteString(fmtFlagsString(sp.flags &^ fmtUpper))
	if sp.index > 0 {
		b.WriteString(strconv.Itoa(sp.index))
		b.WriteByte('$')
	}
	if sp.width != -1 {
		b.WriteString(strconv.Itoa(sp.width))
	}
	if sp.precision != -1 {
		b.WriteByte('.')
		b.WriteString(strconv.Itoa(sp.precision))
	}
	upper := sp.flags&fmtUpper != 0
	if sp.dt {
		if upper {
			b.WriteByte('T')
		} else {
			b.WriteByte('t')
		}
	}
	c := sp.c
	if upper && c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}
	b.WriteString(fromUnits([]uint16{c}))
	return b.String()
}

func (sp *fmtSpec) conv() string { return fromUnits([]uint16{sp.c}) }

func (sp *fmtSpec) failMismatch(f int) {
	panic(newFormatError(formatFlagsMismatchClass, "Conversion = "+sp.conv()+", Flags = "+fmtFlagsString(f)))
}

func (sp *fmtSpec) failConversion(arg any) {
	panic(newFormatError(illegalFormatConversionClass, sp.conv()+" != "+GetClass(arg).GetName()))
}

func (sp *fmtSpec) checkBadFlags(bad int) {
	if sp.flags&bad != 0 {
		sp.failMismatch(sp.flags & bad)
	}
}

func (sp *fmtSpec) missingWidthIfLeft() {
	if sp.width == -1 && sp.flags&fmtLeft != 0 {
		panic(newFormatError(missingFormatWidthClass, sp.String()))
	}
}

func (sp *fmtSpec) noPrecision() {
	if sp.precision != -1 {
		panic(newFormatError(illegalFormatPrecisionClass, strconv.Itoa(sp.precision)))
	}
}

func (sp *fmtSpec) checkGeneral() {
	if (sp.c == 'b' || sp.c == 'h') && sp.flags&fmtAlt != 0 {
		sp.failMismatch(fmtAlt)
	}
	sp.missingWidthIfLeft()
	sp.checkBadFlags(fmtPlus | fmtSpace | fmtZero | fmtGroup | fmtParen)
}

func (sp *fmtSpec) checkDateTime() {
	sp.noPrecision()
	if !fmtDateTimeValid(sp.c) {
		panic(unknownConversion("t" + sp.conv()))
	}
	sp.checkBadFlags(fmtAlt | fmtPlus | fmtSpace | fmtZero | fmtGroup | fmtParen)
	sp.missingWidthIfLeft()
}

func (sp *fmtSpec) checkCharacter() {
	sp.noPrecision()
	sp.checkBadFlags(fmtAlt | fmtPlus | fmtSpace | fmtZero | fmtGroup | fmtParen)
	sp.missingWidthIfLeft()
}

func (sp *fmtSpec) checkInteger() {
	sp.checkNumeric()
	sp.noPrecision()
	if sp.c == 'd' {
		sp.checkBadFlags(fmtAlt)
	} else {
		sp.checkBadFlags(fmtGroup)
	}
}

func (sp *fmtSpec) checkFloat() {
	sp.checkNumeric()
	switch sp.c {
	case 'a':
		sp.checkBadFlags(fmtParen | fmtGroup)
	case 'e':
		sp.checkBadFlags(fmtGroup)
	case 'g':
		sp.checkBadFlags(fmtAlt)
	}
}

func (sp *fmtSpec) checkNumeric() {
	if sp.width == -1 && sp.flags&(fmtLeft|fmtZero) != 0 {
		panic(newFormatError(missingFormatWidthClass, sp.String()))
	}
	if sp.flags&(fmtPlus|fmtSpace) == fmtPlus|fmtSpace || sp.flags&(fmtLeft|fmtZero) == fmtLeft|fmtZero {
		panic(newFormatError(illegalFormatFlagsClass, "Flags = '"+fmtFlagsString(sp.flags)+"'"))
	}
}

func (sp *fmtSpec) checkText() {
	sp.noPrecision()
	switch sp.c {
	case '%':
		if sp.flags != fmtLeft && sp.flags != 0 {
			panic(newFormatError(illegalFormatFlagsClass, "Flags = '"+fmtFlagsString(sp.flags)+"'"))
		}
		sp.missingWidthIfLeft()
	case 'n':
		if sp.width != -1 {
			panic(newFormatError(illegalFormatWidthClass, strconv.Itoa(sp.width)))
		}
		if sp.flags != 0 {
			panic(newFormatError(illegalFormatFlagsClass, "Flags = '"+fmtFlagsString(sp.flags)+"'"))
		}
	}
}

// format is Formatter.format(Locale, String, Object...): the whole
// format is parsed first, then each part is written to the
// destination in turn, so a printf that fails part-way has written the
// parts before the failure.
func (f *Formatter) format(format string, args []any) {
	if format == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.length()\" because \"s\" is null"))
	}
	last, lasto := -1, -1
	for _, fs := range fmtParse(format) {
		switch index := fs.index; index {
		case -2:
			f.print(fs, nil)
		case -1:
			if last < 0 || last > len(args)-1 {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+fs.String()+"'"))
			}
			f.print(fs, args[last])
		case 0:
			lasto++
			last = lasto
			if lasto > len(args)-1 {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+fs.String()+"'"))
			}
			f.print(fs, args[lasto])
		default:
			last = index - 1
			if last > len(args)-1 {
				panic(newFormatError(missingFormatArgumentClass, "Format specifier '"+fs.String()+"'"))
			}
			f.print(fs, args[last])
		}
	}
}

func (f *Formatter) print(sp *fmtSpec, arg any) {
	if sp.isFixed {
		f.out(sp.fixed)
		return
	}
	if sp.dt {
		f.printDateTime(sp, arg)
		return
	}
	switch sp.c {
	case 'd', 'o', 'x':
		f.printInteger(sp, arg)
	case 'e', 'g', 'f', 'a':
		f.printFloat(sp, arg)
	case 'c':
		f.printCharacter(sp, arg)
	case 'b':
		s := "false"
		if arg != nil {
			s = "true"
			if v, ok := arg.(*bool); ok {
				s = BooleanToString(*v)
			}
		}
		f.printString(sp, s)
	case 's':
		if fa, ok := arg.(Formattable); ok {
			fa.FormatTo(f, int32(sp.flags), int32(sp.width), int32(sp.precision))
			return
		}
		if sp.flags&fmtAlt != 0 {
			sp.failMismatch(fmtAlt)
		}
		if arg == nil {
			f.printString(sp, "null")
		} else {
			f.printString(sp, ToString(arg))
		}
	case 'h':
		if arg == nil {
			f.printString(sp, "null")
		} else {
			f.printString(sp, IntToHexString(HashCode(arg)))
		}
	case 'n':
		f.out("\n")
	case '%':
		f.printString(sp, "%")
	}
}

// printString is print(Formatter, String, Locale): the precision cuts,
// %S upper-cases, the width pads.
func (f *Formatter) printString(sp *fmtSpec, s string) {
	if sp.precision != -1 && int32(sp.precision) < StringLength(s) {
		s = StringSubstring(s, 0, int32(sp.precision))
	}
	if sp.flags&fmtUpper != 0 {
		s = StringToUpperCase(s)
	}
	f.appendJustified(sp, s)
}

func (f *Formatter) appendJustified(sp *fmtSpec, s string) {
	if sp.width == -1 {
		f.out(s)
		return
	}
	n := sp.width - int(StringLength(s))
	if n <= 0 {
		f.out(s)
		return
	}
	pad := strings.Repeat(" ", n)
	if sp.flags&fmtLeft != 0 {
		f.out(s + pad)
	} else {
		f.out(pad + s)
	}
}

func (f *Formatter) printCharacter(sp *fmtSpec, arg any) {
	if arg == nil {
		f.printString(sp, "null")
		return
	}
	var cp int32
	switch v := arg.(type) {
	case *uint16:
		f.printString(sp, CharToString(*v))
		return
	case *int8:
		cp = int32(*v)
	case *int16:
		cp = int32(*v)
	case *int32:
		cp = *v
	default:
		sp.failConversion(arg)
	}
	if cp < 0 || cp > 0x10FFFF {
		panic(newFormatError(illegalFormatCodePointClass, "Code point = 0x"+IntToHexString(cp)))
	}
	f.printString(sp, fromCodePoint(cp))
}

func (f *Formatter) printInteger(sp *fmtSpec, arg any) {
	var v int64
	var bits uint
	switch x := arg.(type) {
	case nil:
		f.printString(sp, "null")
		return
	case *int8:
		v, bits = int64(*x), 8
	case *int16:
		v, bits = int64(*x), 16
	case *int32:
		v, bits = int64(*x), 32
	case *int64:
		v, bits = *x, 64
	case *BigInteger:
		f.printBigInteger(sp, x)
		return
	default:
		sp.failConversion(arg)
	}
	if v < 0 && bits < 64 && (sp.c == 'o' || sp.c == 'x') {
		v += 1 << bits
	}
	f.printLong(sp, v)
}

func (sp *fmtSpec) leadingSign(sb []byte, neg bool) []byte {
	switch {
	case !neg && sp.flags&fmtPlus != 0:
		return append(sb, '+')
	case !neg && sp.flags&fmtSpace != 0:
		return append(sb, ' ')
	case neg && sp.flags&fmtParen != 0:
		return append(sb, '(')
	case neg:
		return append(sb, '-')
	}
	return sb
}

func (sp *fmtSpec) trailingSign(sb []byte, neg bool) []byte {
	if neg && sp.flags&fmtParen != 0 {
		return append(sb, ')')
	}
	return sb
}

func trailingZeros(sb []byte, n int) []byte {
	for ; n > 0; n-- {
		sb = append(sb, '0')
	}
	return sb
}

func adjustWidth(width, flags int, neg bool) int {
	if width != -1 && neg && flags&fmtParen != 0 {
		return width - 1
	}
	return width
}

func (f *Formatter) printLong(sp *fmtSpec, value int64) {
	var sb []byte
	switch sp.c {
	case 'd':
		neg := value < 0
		s := strconv.FormatInt(value, 10)
		sb = sp.leadingSign(sb, neg)
		offset := 0
		if neg {
			offset = 1
		}
		sb = localizedMagnitude(sb, s, offset, sp.flags, adjustWidth(sp.width, sp.flags, neg))
		sb = sp.trailingSign(sb, neg)
	case 'o', 'x':
		sp.checkBadFlags(fmtParen | fmtSpace | fmtPlus)
		s := strconv.FormatUint(uint64(value), 8)
		prefix := "0"
		if sp.c == 'x' {
			s = strconv.FormatUint(uint64(value), 16)
			prefix = "0x"
			if sp.flags&fmtUpper != 0 {
				prefix = "0X"
			}
		}
		n := len(s)
		if sp.flags&fmtAlt != 0 {
			n += len(prefix)
			sb = append(sb, prefix...)
		}
		if sp.flags&fmtZero != 0 {
			sb = trailingZeros(sb, sp.width-n)
		}
		if sp.flags&fmtUpper != 0 {
			s = strings.ToUpper(s)
		}
		sb = append(sb, s...)
	}
	f.appendJustified(sp, string(sb))
}

func (f *Formatter) printBigInteger(sp *fmtSpec, value *BigInteger) {
	var sb []byte
	neg := value.Signum() == -1
	v := value.Abs()
	sb = sp.leadingSign(sb, neg)
	switch sp.c {
	case 'd':
		sb = localizedMagnitude(sb, v.ToString(), 0, sp.flags, adjustWidth(sp.width, sp.flags, neg))
	case 'o', 'x':
		s := v.ToStringRadix(8)
		prefix := "0"
		if sp.c == 'x' {
			s = v.ToStringRadix(16)
			prefix = "0x"
			if sp.flags&fmtUpper != 0 {
				prefix = "0X"
			}
		}
		n := len(s) + len(sb)
		if neg && sp.flags&fmtParen != 0 {
			n++
		}
		if sp.flags&fmtAlt != 0 {
			n += len(prefix)
			sb = append(sb, prefix...)
		}
		if sp.flags&fmtZero != 0 {
			sb = trailingZeros(sb, sp.width-n)
		}
		if sp.flags&fmtUpper != 0 {
			s = strings.ToUpper(s)
		}
		sb = append(sb, s...)
	}
	sb = sp.trailingSign(sb, neg)
	f.appendJustified(sp, string(sb))
}

// localizedMagnitude appends the digits of value from offset, grouped
// when the flags ask, and inserts zeros after the text sb held on entry
// until sb is width long when they ask for zero padding.
func localizedMagnitude(sb []byte, value string, offset, flags, width int) []byte {
	begin := len(sb)
	dot := len(value)
	for j := offset; j < len(value); j++ {
		if value[j] == '.' {
			dot = j
			break
		}
	}
	group := flags&fmtGroup != 0
	for j := offset; j < len(value); j++ {
		if j == dot {
			sb = append(sb, '.')
			group = false
			continue
		}
		sb = append(sb, value[j])
		if group && j != dot-1 && (dot-j)%3 == 1 {
			sb = append(sb, ',')
		}
	}
	if width > len(sb) && flags&fmtZero != 0 {
		zeros := strings.Repeat("0", width-len(sb))
		sb = append(sb[:begin], append([]byte(zeros), sb[begin:]...)...)
	}
	return sb
}

func (f *Formatter) printFloat(sp *fmtSpec, arg any) {
	switch x := arg.(type) {
	case nil:
		f.printString(sp, "null")
	case *float32:
		f.printDouble(sp, float64(*x))
	case *float64:
		f.printDouble(sp, *x)
	case *BigDecimal:
		f.printBigDecimal(sp, x)
	default:
		sp.failConversion(arg)
	}
}

func (f *Formatter) printDouble(sp *fmtSpec, value float64) {
	var sb []byte
	upper := sp.flags&fmtUpper != 0
	if value != value {
		if upper {
			sb = append(sb, "NAN"...)
		} else {
			sb = append(sb, "NaN"...)
		}
	} else {
		neg := value < 0 || value == 0 && math.Signbit(value)
		v := math.Abs(value)
		sb = sp.leadingSign(sb, neg)
		if math.IsInf(v, 0) {
			if upper {
				sb = append(sb, "INFINITY"...)
			} else {
				sb = append(sb, "Infinity"...)
			}
		} else {
			sb = sp.printFinite(sb, v, neg)
		}
		sb = sp.trailingSign(sb, neg)
	}
	f.appendJustified(sp, string(sb))
}

func (sp *fmtSpec) expChar() byte {
	if sp.flags&fmtUpper != 0 {
		return 'E'
	}
	return 'e'
}

func (sp *fmtSpec) printFinite(sb []byte, value float64, neg bool) []byte {
	switch sp.c {
	case 'e':
		prec := sp.precision
		if prec == -1 {
			prec = 6
		}
		fd := fpDecimalOf(value, prec, 'e')
		mant := addZeros(fd.digits, prec)
		if sp.flags&fmtAlt != 0 && prec == 0 {
			mant = append(mant, '.')
		}
		exp := fd.exp
		if value == 0 {
			exp = []byte("+00")
		}
		newW := sp.width
		if sp.width != -1 {
			newW = adjustWidth(sp.width-len(exp)-1, sp.flags, neg)
		}
		sb = localizedMagnitude(sb, string(mant), 0, sp.flags, newW)
		sb = append(sb, sp.expChar())
		return append(sb, exp...)
	case 'f':
		prec := sp.precision
		if prec == -1 {
			prec = 6
		}
		fd := fpDecimalOf(value, prec, 'f')
		mant := addZeros(fd.digits, prec)
		if sp.flags&fmtAlt != 0 && prec == 0 {
			mant = append(mant, '.')
		}
		newW := sp.width
		if sp.width != -1 {
			newW = adjustWidth(sp.width, sp.flags, neg)
		}
		return localizedMagnitude(sb, string(mant), 0, sp.flags, newW)
	case 'g':
		prec := sp.precision
		switch prec {
		case -1:
			prec = 6
		case 0:
			prec = 1
		}
		var exp, mant []byte
		expRounded := 0
		if value == 0 {
			mant = []byte("0")
		} else {
			fd := fpDecimalOf(value, prec, 'g')
			exp = fd.exp
			mant = append(mant, fd.digits...)
			expRounded = fd.n + fd.e - 1
		}
		if exp != nil {
			prec--
		} else {
			prec -= expRounded + 1
		}
		mant = addZeros(mant, prec)
		if sp.flags&fmtAlt != 0 && prec == 0 {
			mant = append(mant, '.')
		}
		newW := sp.width
		if sp.width != -1 {
			if exp != nil {
				newW = adjustWidth(sp.width-len(exp)-1, sp.flags, neg)
			} else {
				newW = adjustWidth(sp.width, sp.flags, neg)
			}
		}
		sb = localizedMagnitude(sb, string(mant), 0, sp.flags, newW)
		if exp != nil {
			sb = append(sb, sp.expChar())
			sb = append(sb, exp...)
		}
		return sb
	}
	// 'a'
	prec := sp.precision
	switch prec {
	case -1:
		prec = 0
	case 0:
		prec = 1
	}
	s := fmtHexDouble(value, prec)
	upper := sp.flags&fmtUpper != 0
	if upper {
		sb = append(sb, "0X"...)
	} else {
		sb = append(sb, "0x"...)
	}
	if sp.flags&fmtZero != 0 {
		leading := 2
		if sp.flags&(fmtSpace|fmtPlus) != 0 || neg {
			leading = 3
		}
		sb = trailingZeros(sb, sp.width-len(s)-leading)
	}
	idx := strings.IndexByte(s, 'p')
	va := []byte(s[:idx])
	if upper {
		va = []byte(strings.ToUpper(s[:idx]))
	}
	if prec != 0 {
		va = addZeros(va, prec)
	}
	sb = append(sb, va...)
	if upper {
		sb = append(sb, 'P')
	} else {
		sb = append(sb, 'p')
	}
	return append(sb, s[idx+1:]...)
}

// addZeros pads the fraction of a mantissa with zeros to prec digits,
// adding the point when there is none.
func addZeros(sb []byte, prec int) []byte {
	i := 0
	for i < len(sb) && sb[i] != '.' {
		i++
	}
	needDot := i == len(sb)
	outPrec := len(sb) - i
	if !needDot {
		outPrec--
	}
	if outPrec == prec {
		return sb
	}
	if needDot {
		sb = append(sb, '.')
	}
	return trailingZeros(sb, prec-outPrec)
}

// fmtHexDouble is FormatSpecifier.hexDouble: the text after "0x" of a
// non-negative double, its significand rounded half-even to prec
// hexadecimal digits when prec is from 1 to 12.
func fmtHexDouble(d float64, prec int) string {
	if math.IsInf(d, 0) || d != d || d == 0 || prec == 0 || prec >= 13 {
		return DoubleToHexString(d)[2:]
	}
	subnormal := math.Float64bits(d)>>52&0x7ff == 0
	if subnormal {
		d *= 1 << 54
	}
	shift := uint(53 - (1 + prec*4))
	doppel := math.Float64bits(d)
	newSignif := (doppel & 0x7fffffffffffffff) >> shift
	roundingBits := doppel & ^(^uint64(0) << shift)
	leastZero := newSignif&1 == 0
	round := (uint64(1)<<(shift-1))&roundingBits != 0
	sticky := shift > 1 && ^(uint64(1)<<(shift-1))&roundingBits != 0
	if (leastZero && round && sticky) || (!leastZero && round) {
		newSignif++
	}
	result := math.Float64frombits(doppel&(1<<63) | newSignif<<shift)
	if math.IsInf(result, 0) {
		return "1.0p1024"
	}
	res := DoubleToHexString(result)[2:]
	if !subnormal {
		return res
	}
	idx := strings.IndexByte(res, 'p')
	exp, _ := strconv.Atoi(res[idx+1:])
	return res[:idx] + "p" + strconv.Itoa(exp-54)
}

// fpDecimal is jdk.internal.math.FormattedFPDecimal: the shortest
// decimal f×10^e (n digits) of a double, as Double.toString chooses
// it, rounded half-up for %e, %f and %g.
type fpDecimal struct {
	f      int64
	e, n   int
	digits []byte
	exp    []byte
}

var pow10s = func() [19]int64 {
	var p [19]int64
	p[0] = 1
	for i := 1; i < len(p); i++ {
		p[i] = p[i-1] * 10
	}
	return p
}()

func fpDecimalOf(v float64, prec int, form byte) *fpDecimal {
	fd := &fpDecimal{}
	if v != 0 {
		s := shortest(v, 64)
		mant, ex, _ := strings.Cut(s, "e")
		digits := strings.Replace(mant, ".", "", 1)
		exp, _ := strconv.Atoi(ex)
		fd.f, _ = strconv.ParseInt(digits, 10, 64)
		fd.n = len(digits)
		fd.e = exp - (fd.n - 1)
	}
	switch form {
	case 'e':
		fd.round(int64(prec) + 1)
		fd.scientificChars(prec)
	case 'f':
		fd.round(int64(fd.n+fd.e) + int64(prec))
		fd.plainChars()
	default:
		fd.round(int64(prec))
		if er := fd.n + fd.e - 1; -4 <= er && er < prec {
			fd.plainChars()
		} else {
			fd.scientificChars(prec - 1)
		}
	}
	return fd
}

func (fd *fpDecimal) round(pp int64) {
	if fd.n == 0 || pp < 0 {
		fd.f, fd.e, fd.n = 0, 0, 1
		return
	}
	if pp >= int64(fd.n) {
		return
	}
	p := int(pp)
	fd.e += fd.n - p
	pow10 := pow10s[fd.n-p]
	fd.f = (fd.f + pow10>>1) / pow10
	if p == 0 {
		fd.n = 1
		if fd.f == 0 {
			fd.e = 0
		}
		return
	}
	fd.n = p
	if fd.f == pow10s[p] {
		fd.f /= 10
		fd.e++
	}
}

func (fd *fpDecimal) fill(x int64, from, to int) int64 {
	for to > from {
		q := x / 10
		to--
		fd.digits[to] = byte('0' + x - q*10)
		x = q
	}
	return x
}

func (fd *fpDecimal) plainChars() {
	n, e := fd.n, fd.e
	switch {
	case e >= 0:
		fd.digits = make([]byte, n+e)
		for i := n; i < n+e; i++ {
			fd.digits[i] = '0'
		}
		fd.fill(fd.f, 0, n)
	case n+e > 0:
		fd.digits = make([]byte, n+1)
		x := fd.fill(fd.f, n+1+e, n+1)
		fd.digits[n+e] = '.'
		fd.fill(x, 0, n+e)
	default:
		fd.digits = make([]byte, 2-e)
		fd.fill(fd.f, 2-e-n, 2-e)
		for i := 0; i < 2-e-n; i++ {
			fd.digits[i] = '0'
		}
		fd.digits[1] = '.'
	}
}

func (fd *fpDecimal) scientificChars(prec int) {
	if prec != 0 {
		fd.digits = make([]byte, 1+fd.n)
		x := fd.fill(fd.f, 2, 1+fd.n)
		fd.digits[1] = '.'
		fd.digits[0] = byte('0' + x)
	} else {
		fd.digits = []byte{byte('0' + fd.f)}
	}
	er := fd.n + fd.e - 1
	aer := er
	if aer < 0 {
		aer = -aer
	}
	sign := byte('+')
	if er < 0 {
		sign = '-'
	}
	s := strconv.Itoa(aer)
	if len(s) < 2 {
		s = "0" + s
	}
	fd.exp = append([]byte{sign}, s...)
}

func (f *Formatter) printBigDecimal(sp *fmtSpec, value *BigDecimal) {
	if sp.c == 'a' {
		sp.failConversion(value)
	}
	var sb []byte
	neg := value.Signum() == -1
	sb = sp.leadingSign(sb, neg)
	sb = sp.printBD(sb, value.Abs(), sp.c, sp.precision, neg)
	sb = sp.trailingSign(sb, neg)
	f.appendJustified(sp, string(sb))
}

func (sp *fmtSpec) printBD(sb []byte, value *BigDecimal, c uint16, precision int, neg bool) []byte {
	switch c {
	case 'e':
		prec := precision
		if prec == -1 {
			prec = 6
		}
		scale := value.Scale()
		origPrec := int(value.Precision())
		nzeros := 0
		var compPrec int
		if prec > origPrec-1 {
			compPrec = origPrec
			nzeros = prec - (origPrec - 1)
		} else {
			compPrec = prec + 1
		}
		v := NewBigDecimalBigIntegerScale(value.UnscaledValue(), scale).Round(NewMathContext(int32(compPrec)))
		mant, exp, dot, _ := bigDecimalLayout(v.UnscaledValue(), v.Scale(), 'e')
		if (origPrec == 1 || !dot) && (nzeros > 0 || sp.flags&fmtAlt != 0) {
			mant = append(mant, '.')
		}
		mant = trailingZeros(mant, nzeros)
		newW := sp.width
		if sp.width != -1 {
			newW = adjustWidth(sp.width-len(exp)-1, sp.flags, neg)
		}
		sb = localizedMagnitude(sb, string(mant), 0, sp.flags, newW)
		sb = append(sb, sp.expChar())
		sb = append(sb, exp[0])
		return localizedMagnitude(sb, string(exp), 1, sp.flags&^fmtGroup, -1)
	case 'f':
		prec := precision
		if prec == -1 {
			prec = 6
		}
		scale := int(value.Scale())
		if scale > prec {
			compPrec := int(value.Precision())
			if compPrec <= scale {
				value = value.SetScaleMode(int32(prec), RoundingModeHalfUp)
			} else {
				compPrec -= scale - prec
				value = NewBigDecimalBigIntegerScale(value.UnscaledValue(), int32(scale)).Round(NewMathContext(int32(compPrec)))
			}
		}
		mant, _, _, bscale := bigDecimalLayout(value.UnscaledValue(), value.Scale(), 'f')
		nzeros := 0
		if bscale < prec {
			nzeros = prec - bscale
		}
		if bscale == 0 && (sp.flags&fmtAlt != 0 || nzeros > 0) {
			mant = append(mant, '.')
		}
		mant = trailingZeros(mant, nzeros)
		return localizedMagnitude(sb, string(mant), 0, sp.flags, adjustWidth(sp.width, sp.flags, neg))
	}
	// 'g'
	prec := precision
	switch prec {
	case -1:
		prec = 6
	case 0:
		prec = 1
	}
	value = value.Round(NewMathContext(int32(prec)))
	isZero := value.Signum() == 0 && value.Scale() == 0
	if isZero || (value.CompareTo(BigDecimalValueOfScale(1, 4)) != -1 && value.CompareTo(BigDecimalValueOfScale(1, int32(-prec))) == -1) {
		e := -int(value.Scale()) + (len(value.UnscaledValue().ToString()) - 1)
		return sp.printBD(sb, value, 'f', prec-e-1, neg)
	}
	return sp.printBD(sb, value, 'e', prec-1, neg)
}

// bigDecimalLayout is Formatter's BigDecimalLayout: the mantissa and,
// for 'e', the exponent of a non-negative unscaled value and scale, and
// the scale the mantissa ends up with.
func bigDecimalLayout(intVal *BigInteger, scale int32, form byte) (mant, exp []byte, dot bool, outScale int) {
	coeff := intVal.ToString()
	outScale = int(scale)
	n := len(coeff)
	switch {
	case scale == 0:
		if n > 1 {
			mant = append(mant, coeff[0])
			if form == 'e' {
				mant = append(mant, '.')
				dot = true
				mant = append(mant, coeff[1:]...)
				exp = []byte("+")
				if n < 10 {
					exp = append(exp, '0')
				}
				exp = append(exp, strconv.Itoa(n-1)...)
			} else {
				mant = append(mant, coeff[1:]...)
			}
		} else {
			mant = append(mant, coeff...)
			if form == 'e' {
				exp = []byte("+00")
			}
		}
	case form == 'f':
		switch {
		case int(scale) >= n:
			mant = append(mant, "0."...)
			dot = true
			mant = trailingZeros(mant, int(scale)-n)
			mant = append(mant, coeff...)
		case scale > 0:
			pad := n - int(scale)
			mant = append(mant, coeff[:pad]...)
			mant = append(mant, '.')
			dot = true
			mant = append(mant, coeff[pad:]...)
		default:
			mant = append(mant, coeff...)
			if intVal.Signum() != 0 {
				mant = trailingZeros(mant, -int(scale))
			}
			outScale = 0
		}
	default:
		mant = append(mant, coeff[0])
		if n > 1 {
			mant = append(mant, '.')
			dot = true
			mant = append(mant, coeff[1:]...)
		}
		adjusted := -int64(scale) + int64(n-1)
		if adjusted != 0 {
			abs := adjusted
			if abs < 0 {
				abs = -abs
				exp = append(exp, '-')
			} else {
				exp = append(exp, '+')
			}
			if abs < 10 {
				exp = append(exp, '0')
			}
			exp = append(exp, strconv.FormatInt(abs, 10)...)
		} else {
			exp = []byte("+00")
		}
	}
	return mant, exp, dot, outScale
}

// printDateTime is %t and %T: a TemporalAccessor through its fields, a
// Long or a Date through a GregorianCalendar in the default zone.
func (f *Formatter) printDateTime(sp *fmtSpec, arg any) {
	if arg == nil {
		f.printString(sp, "null")
		return
	}
	var t fmtTime
	switch v := arg.(type) {
	case *int64:
		t = calendarOf(*v)
	case *Date:
		t = calendarOf(v.ms)
	default:
		ta, ok := temporalOf(arg)
		if !ok {
			sp.failConversion(arg)
		}
		t = ta
	}
	s := string(sp.printTime(nil, t, sp.c))
	if sp.flags&fmtUpper != 0 {
		s = StringToUpperCase(s)
	}
	f.appendJustified(sp, s)
}

// The temporal fields Formatter reads.
const (
	tfHourOfDay = iota
	tfClockHourOfAmPm
	tfMinuteOfHour
	tfSecondOfMinute
	tfNanoOfSecond
	tfMilliOfSecond
	tfAmPmOfDay
	tfOffsetSeconds
	tfInstantSeconds
	tfDayOfWeek // 1 (Monday) to 7
	tfMonthOfYear
	tfYearOfEra
	tfDayOfMonth
	tfDayOfYear
)

// fmtTime is what the date and time conversions read: a
// TemporalAccessor, whose unsupported fields are an
// IllegalFormatConversionException, or a GregorianCalendar.
type fmtTime interface {
	field(sp *fmtSpec, c uint16, f int) int64
	class() *Class
}

// temporalAccessor is a java.time value's fields.
type temporalAccessor struct {
	arg   any
	date  *LocalDate
	time  *LocalTime
	off   *ZoneOffset // the offset, when the value has one
	zone  *ZoneOffset // the zone query's answer
	inst  *Instant
	dow   int32 // a DayOfWeek's value
	month int32 // a Month's value
}

func (t *temporalAccessor) class() *Class { return GetClass(t.arg) }

func temporalOf(arg any) (*temporalAccessor, bool) {
	t := &temporalAccessor{arg: arg}
	switch v := arg.(type) {
	case *LocalDate:
		t.date = v
	case *LocalTime:
		t.time = v
	case *LocalDateTime:
		t.date, t.time = v.date, v.time
	case *OffsetDateTime:
		t.date, t.time, t.off, t.zone = v.ldt.date, v.ldt.time, v.off, v.off
	case *ZonedDateTime:
		t.date, t.time, t.off, t.zone = v.ldt.date, v.ldt.time, v.off, v.zone
	case *Instant:
		t.inst = v
	case *ZoneOffset:
		if v.region != "" || v.loc != nil {
			return nil, false // a ZoneRegion is no TemporalAccessor
		}
		t.off, t.zone = v, v
	case *DayOfWeek:
		t.dow = v.ordinal + 1
	case *Month:
		t.month = v.ordinal + 1
	default:
		return nil, false
	}
	return t, true
}

func (t *temporalAccessor) field(sp *fmtSpec, c uint16, f int) int64 {
	bad := func() int64 {
		panic(newFormatError(illegalFormatConversionClass, fromUnits([]uint16{c})+" != "+t.class().GetName()))
	}
	switch f {
	case tfHourOfDay, tfClockHourOfAmPm, tfMinuteOfHour, tfSecondOfMinute, tfAmPmOfDay:
		if t.time == nil {
			return bad()
		}
		h := int64(t.time.hour)
		switch f {
		case tfHourOfDay:
			return h
		case tfClockHourOfAmPm:
			if h%12 == 0 {
				return 12
			}
			return h % 12
		case tfMinuteOfHour:
			return int64(t.time.minute)
		case tfSecondOfMinute:
			return int64(t.time.second)
		}
		return h / 12
	case tfNanoOfSecond, tfMilliOfSecond:
		var nano int64
		switch {
		case t.time != nil:
			nano = int64(t.time.nano)
		case t.inst != nil:
			nano = int64(t.inst.nanos)
		default:
			return bad()
		}
		if f == tfMilliOfSecond {
			return nano / 1_000_000
		}
		return nano
	case tfOffsetSeconds:
		if t.off == nil {
			return bad()
		}
		return int64(t.off.seconds)
	case tfInstantSeconds:
		switch {
		case t.inst != nil:
			return t.inst.seconds
		case t.date != nil && t.time != nil && t.off != nil:
			return t.date.ToEpochDay()*86400 + int64(t.time.ToSecondOfDay()) - int64(t.off.seconds)
		}
		return bad()
	case tfDayOfWeek:
		switch {
		case t.date != nil:
			return int64(t.date.GetDayOfWeek().ordinal + 1)
		case t.dow != 0:
			return int64(t.dow)
		}
		return bad()
	case tfMonthOfYear:
		switch {
		case t.date != nil:
			return int64(t.date.month)
		case t.month != 0:
			return int64(t.month)
		}
		return bad()
	}
	if t.date == nil {
		return bad()
	}
	switch f {
	case tfYearOfEra:
		if t.date.year >= 1 {
			return int64(t.date.year)
		}
		return 1 - int64(t.date.year)
	case tfDayOfMonth:
		return int64(t.date.day)
	}
	return int64(t.date.GetDayOfYear())
}

// gregorianCalendar is the fields of a GregorianCalendar in the
// default zone, a fixed offset: Julian before 15 October 1582.
type gregorianCalendar struct {
	millis                      int64
	year, month, day, dayOfYear int64 // year of era
	dow                         int64 // 1 (Monday) to 7
	hour, minute, second, milli int64
	offsetSeconds               int64
}

func (g *gregorianCalendar) class() *Class { return longClass }

// The epoch day of the Gregorian cutover, 1582-10-15, and of the
// Julian 1 January 1582.
const (
	gregorianCutoverDay = -141427
	julianJan1582       = -141704
)

func calendarOf(millis int64) *gregorianCalendar {
	g := &gregorianCalendar{millis: millis, offsetSeconds: int64(DefaultZone().seconds)}
	local := millis + g.offsetSeconds*1000
	epochDay := floorDiv(local, 86_400_000)
	ms := floorMod(local, 86_400_000)
	g.hour, g.minute, g.second, g.milli = ms/3_600_000, ms/60_000%60, ms/1000%60, ms%1000
	g.dow = floorMod(epochDay+3, 7) + 1
	var y int64
	if epochDay >= gregorianCutoverDay {
		d := LocalDateOfEpochDay(epochDay)
		y, g.month, g.day = int64(d.year), int64(d.month), int64(d.day)
		g.dayOfYear = int64(d.GetDayOfYear())
		if y == 1582 {
			g.dayOfYear = epochDay - julianJan1582 + 1
		}
	} else {
		// The Julian calendar, counted from 1 March of year 0
		// (epoch day -719470) in four-year cycles.
		z := epochDay + 719470
		era := floorDiv(z, 1461)
		doe := z - era*1461
		yoe := min(doe/365, 3)
		doy := doe - 365*yoe
		mp := (5*doy + 2) / 153
		g.day = doy - (153*mp+2)/5 + 1
		if mp < 10 {
			g.month = mp + 3
		} else {
			g.month = mp - 9
		}
		y = yoe + era*4
		if g.month <= 2 {
			y++
		}
		jan1 := 365*(y-1) + floorDiv(y-1, 4) + 306 - 719470
		g.dayOfYear = epochDay - jan1 + 1
	}
	g.year = y
	if y < 1 {
		g.year = 1 - y
	}
	return g
}

func (g *gregorianCalendar) field(sp *fmtSpec, c uint16, f int) int64 {
	switch f {
	case tfHourOfDay:
		return g.hour
	case tfClockHourOfAmPm:
		if g.hour%12 == 0 {
			return 12
		}
		return g.hour % 12
	case tfMinuteOfHour:
		return g.minute
	case tfSecondOfMinute:
		return g.second
	case tfNanoOfSecond:
		return g.milli * 1_000_000
	case tfMilliOfSecond:
		return g.milli
	case tfAmPmOfDay:
		return g.hour / 12
	case tfOffsetSeconds:
		return g.offsetSeconds
	case tfDayOfWeek:
		return g.dow
	case tfMonthOfYear:
		return g.month
	case tfYearOfEra:
		return g.year
	case tfDayOfMonth:
		return g.day
	case tfDayOfYear:
		return g.dayOfYear
	}
	panic("unreachable")
}

func zeroPadded(sb []byte, v int64, width int) []byte {
	return append(sb, localizedMagnitude(nil, strconv.FormatInt(v, 10), 0, fmtZero, width)...)
}

func (sp *fmtSpec) printTime(sb []byte, t fmtTime, c uint16) []byte {
	cal, isCal := t.(*gregorianCalendar)
	get := func(f int) int64 { return t.field(sp, c, f) }
	switch c {
	case 'H':
		return zeroPadded(sb, get(tfHourOfDay), 2)
	case 'k':
		return append(sb, strconv.FormatInt(get(tfHourOfDay), 10)...)
	case 'I':
		return zeroPadded(sb, get(tfClockHourOfAmPm), 2)
	case 'l':
		return append(sb, strconv.FormatInt(get(tfClockHourOfAmPm), 10)...)
	case 'M':
		return zeroPadded(sb, get(tfMinuteOfHour), 2)
	case 'N':
		if ta, ok := t.(*temporalAccessor); ok && ta.time == nil && ta.inst == nil {
			// NANO_OF_SECOND, then MILLI_OF_SECOND: both unsupported.
			return zeroPadded(sb, get(tfMilliOfSecond)*1_000_000, 9)
		}
		return zeroPadded(sb, get(tfNanoOfSecond), 9)
	case 'L':
		return zeroPadded(sb, get(tfMilliOfSecond), 3)
	case 'Q':
		if isCal {
			return append(sb, strconv.FormatInt(cal.millis, 10)...)
		}
		return append(sb, strconv.FormatInt(get(tfInstantSeconds)*1000+get(tfMilliOfSecond), 10)...)
	case 'p':
		if get(tfAmPmOfDay) == 0 {
			return append(sb, "am"...)
		}
		return append(sb, "pm"...)
	case 's':
		if isCal {
			return append(sb, strconv.FormatInt(cal.millis/1000, 10)...)
		}
		return append(sb, strconv.FormatInt(get(tfInstantSeconds), 10)...)
	case 'S':
		return zeroPadded(sb, get(tfSecondOfMinute), 2)
	case 'z':
		i := get(tfOffsetSeconds)
		if i < 0 {
			sb = append(sb, '-')
			i = -i
		} else {
			sb = append(sb, '+')
		}
		mins := i / 60
		return zeroPadded(sb, (mins/60)*100+mins%60, 4)
	case 'Z':
		return append(sb, sp.zoneName(t, c)...)
	case 'a', 'A':
		i := get(tfDayOfWeek) // Monday is 1
		name := dayNames[i-1]
		if c == 'a' {
			name = name[:3]
		}
		return append(sb, name...)
	case 'b', 'h', 'B':
		name := monthNames[get(tfMonthOfYear)-1]
		if c != 'B' {
			name = name[:3]
		}
		return append(sb, name...)
	case 'C', 'y', 'Y':
		i := get(tfYearOfEra)
		size := 2
		switch c {
		case 'C':
			i /= 100
		case 'y':
			i %= 100
		default:
			size = 4
		}
		return zeroPadded(sb, i, size)
	case 'd':
		return zeroPadded(sb, get(tfDayOfMonth), 2)
	case 'e':
		return append(sb, strconv.FormatInt(get(tfDayOfMonth), 10)...)
	case 'j':
		return zeroPadded(sb, get(tfDayOfYear), 3)
	case 'm':
		return zeroPadded(sb, get(tfMonthOfYear), 2)
	case 'T', 'R':
		sb = append(sp.printTime(sb, t, 'H'), ':')
		sb = sp.printTime(sb, t, 'M')
		if c == 'T' {
			sb = append(sb, ':')
			sb = sp.printTime(sb, t, 'S')
		}
		return sb
	case 'r':
		sb = append(sp.printTime(sb, t, 'I'), ':')
		sb = append(sp.printTime(sb, t, 'M'), ':')
		sb = append(sp.printTime(sb, t, 'S'), ' ')
		return append(sb, strings.ToUpper(string(sp.printTime(nil, t, 'p')))...)
	case 'c':
		sb = append(sp.printTime(sb, t, 'a'), ' ')
		sb = append(sp.printTime(sb, t, 'b'), ' ')
		sb = append(sp.printTime(sb, t, 'd'), ' ')
		sb = append(sp.printTime(sb, t, 'T'), ' ')
		sb = append(sp.printTime(sb, t, 'Z'), ' ')
		return sp.printTime(sb, t, 'Y')
	case 'D':
		sb = append(sp.printTime(sb, t, 'm'), '/')
		sb = append(sp.printTime(sb, t, 'd'), '/')
		return sp.printTime(sb, t, 'y')
	case 'F':
		sb = append(sp.printTime(sb, t, 'Y'), '-')
		sb = append(sp.printTime(sb, t, 'm'), '-')
		return sp.printTime(sb, t, 'd')
	}
	panic("unreachable")
}

// zoneName is %tZ: a zone offset's id, or the short display name of a
// region zone or of the calendar's zone. jago names only UTC and GMT.
func (sp *fmtSpec) zoneName(t fmtTime, c uint16) string {
	var zone *ZoneOffset
	switch v := t.(type) {
	case *gregorianCalendar:
		zone = DefaultZone()
		if zone.region == "" && zone.loc == nil && zone.seconds == 0 {
			return "UTC"
		}
	case *temporalAccessor:
		zone = v.zone
		if zone == nil {
			panic(newFormatError(illegalFormatConversionClass, fromUnits([]uint16{c})+" != "+t.class().GetName()))
		}
		if zone.region == "" && zone.loc == nil {
			return zone.ToString()
		}
		if v.date == nil || v.time == nil || v.off == nil {
			return zone.ToString()
		}
	}
	switch zone.region {
	case "UTC", "GMT":
		return zone.region
	}
	panic(NewUnsupportedOperationException("jago: Formatter %tZ of the zone " + zone.ToString() + " (a TimeZone display name) is not modelled"))
}
