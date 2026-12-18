// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strconv"
)

// java.util.Formatter, written clean-room (🎯T36, D89).
//
// Sources: the public Javadoc of java.util.Formatter, Formattable,
// FormattableFlags and the IllegalFormatException family; the Javadoc of
// Double.toString, Double.toHexString, BigDecimal and BigInteger; the
// observable behaviour of JDK 21 (what each specifier, flag, width and
// precision does, the order in which a specifier is checked, the exception
// class and message of each failure), read by running the JVM through the
// differential generators (testdata/gen/format, formatb) and the probe
// scripts/fmtprobe. Not opened: any OpenJDK source (lib/src.zip or any
// file, local or online), any GPL fork, and the earlier version of this
// file and its helpers, which were derived from the JDK's source. Apache
// Harmony's Formatter was not opened either.
//
// Layout. A format string is parsed whole into specifiers before anything
// prints (fmtParse, format_spec.go checks each as it is built); the
// specifiers then print one by one, each part leaving the Formatter as soon
// as it is formatted (a printf that fails midway has printed the parts
// before). Integers, floating point, BigDecimal and hexadecimal floating
// point are in format_num.go, dates and times in format_time.go. The
// format locale is the default locale, which jago models only for English
// (needEnglishDefault): the zero digit is '0', the separators '.' and ',',
// groups of three digits.

// The java.util.Formatter exceptions.

type IllegalFormatException struct{ IllegalArgumentException }

var illegalFormatExceptionClass = jdkClass("java.util.IllegalFormatException", KindClass)

func (e *IllegalFormatException) As_IllegalFormatException() *IllegalFormatException { return e }
func (e *IllegalFormatException) Class_() *Class                                     { return illegalFormatExceptionClass }

// formatError is any of the specific exceptions below: they differ in class
// and message only.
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
	e := New1((*formatError).InitM, msg)
	e.class = class
	return e
}

// Formattable is java.util.Formattable: %s and %S hand the formatter,
// the flags (Formatter's own bits, which FormattableFlags names), the width
// and the precision to formatTo.
type Formattable interface {
	FormatTo(f *Formatter, flags, width, precision int32)
}

// Formatter is java.util.Formatter writing to a StringBuilder (new
// Formatter()), or to the PrintStream or PrintWriter whose printf made it.
// Its locale is the default locale.
type Formatter struct {
	Object
	buf []byte
	out func(string)
}

func (f *Formatter) Class_() *Class { return formatterClass }

// NewFormatter is `new Formatter()`.
func NewFormatter() *Formatter { return &Formatter{} }

// Format is Formatter.format(String, Object...).
func (f *Formatter) Format(format string, args []any) *Formatter {
	f.format(format, args)
	return f
}

// ToString is Formatter.toString: what has been formatted so far.
func (f *Formatter) ToString() string { return string(f.buf) }

// StringFormat is String.format(String, Object...) for the default locale.
func StringFormat(format string, args []any) string {
	var scratch [160]byte
	var out []byte
	st := fstate{bp: &out, args: args}
	out = scratch[:0]
	st.run(format)
	return string(out)
}

// format runs format over args, appending to the formatter (or handing
// each part to out).
func (f *Formatter) format(format string, args []any) {
	st := fstate{bp: &f.buf, args: args, fm: f, out: f.out}
	if f.out != nil {
		var scratch [160]byte
		part := scratch[:0]
		st.bp = &part
	}
	st.run(format)
}

// fstate is one call of format: the output so far, the arguments and the
// argument cursor.
type fstate struct {
	bp   *[]byte
	args []any
	fm   *Formatter // the Formatter to hand a Formattable; made on demand
	out  func(string)
	ord  int // ordinary index: arguments taken by specifiers without an index
	last int // the argument the last specifier used (for '<'), 0 for none
}

// flush hands the part just formatted to the sink of a printf.
func (st *fstate) flush() {
	if st.out != nil {
		if len(*st.bp) > 0 {
			st.out(string(*st.bp))
			*st.bp = (*st.bp)[:0]
		}
	}
}

func (st *fstate) run(format string) {
	var arr [6]fspec
	specs, tail := fmtParse(format, arr[:0])
	for i := range specs {
		sp := &specs[i]
		if sp.pre != "" {
			*st.bp = append(*st.bp, sp.pre...)
			st.flush()
		}
		st.print(sp)
		st.flush()
	}
	if tail != "" {
		*st.bp = append(*st.bp, tail...)
		st.flush()
	}
}

// argument returns the argument a specifier selects, and whether it has one.
func (st *fstate) argument(sp *fspec) (any, bool) {
	var n int
	switch {
	case sp.idx > 0:
		n = int(sp.idx)
	case sp.idx < 0:
		n = st.last
		if n == 0 {
			panic(sp.missingArgument())
		}
	default:
		st.ord++
		n = st.ord
	}
	if n > len(st.args) {
		panic(sp.missingArgument())
	}
	st.last = n
	return st.args[n-1], true
}

func (st *fstate) print(sp *fspec) {
	switch sp.conv {
	case 'n':
		*st.bp = append(*st.bp, '\n')
		return
	case '%':
		st.justifyASCII(sp, "%")
		return
	}
	arg, _ := st.argument(sp)
	switch sp.conv {
	case 'b':
		st.printBool(sp, arg)
	case 'h':
		st.printHash(sp, arg)
	case 's':
		st.printStringArg(sp, arg)
	case 'c':
		st.printChar(sp, arg)
	case 'd', 'o', 'x':
		st.printInteger(sp, arg)
	case 'e', 'f', 'g', 'a':
		st.printFloat(sp, arg)
	case 't':
		st.printDateTime(sp, arg)
	}
}

// The text of general conversions: justified to the width, left or right.

// jlen is the length of s in UTF-16 units.
func jlen(s string) int {
	if isASCII(s) {
		return len(s)
	}
	n := 0
	for i := 0; i < len(s); {
		r, k := decodeUnit(s[i:])
		i += k
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

// justify appends s padded with spaces to the specifier's width.
func (st *fstate) justify(sp *fspec, s string) {
	b := *st.bp
	if sp.width < 0 {
		*st.bp = append(b, s...)
		return
	}
	pad := int(sp.width) - jlen(s)
	if pad <= 0 {
		*st.bp = append(b, s...)
		return
	}
	checkFormatSize(len(b), jlen(s), pad, sp.flags&ffLeft != 0)
	if sp.flags&ffLeft != 0 {
		b = append(b, s...)
		b = appendSpaces(b, pad)
	} else {
		b = appendSpaces(b, pad)
		b = append(b, s...)
	}
	*st.bp = b
}

func (st *fstate) justifyASCII(sp *fspec, s string) { st.justify(sp, s) }

func appendSpaces(b []byte, n int) []byte {
	for ; n > 0; n-- {
		b = append(b, ' ')
	}
	return b
}

// checkFormatSize refuses a width the JVM could not allocate. The JVM's
// limit is its heap; this is a fixed limit of a quarter of a gigabyte of
// output. Past the array limit the JVM names one of two messages, and what
// was measured is that it names "Required length exceeds implementation
// limit" when the padding goes in front and the argument's text (n units)
// is at least two longer than what the output already holds, and
// "Requested array size exceeds VM limit" otherwise.
func checkFormatSize(have, n, pad int, left bool) {
	if have+n+pad > 1<<28 {
		if have+n+pad >= 1<<31-8 {
			if !left && n >= have+2 {
				panic(NewOutOfMemoryError("Required length exceeds implementation limit"))
			}
			panic(NewOutOfMemoryError("Requested array size exceeds VM limit"))
		}
		panic(NewOutOfMemoryError("Java heap space"))
	}
}

// cutUnits is s cut to at most n UTF-16 units.
func cutUnits(s string, n int) string {
	if isASCII(s) {
		if n < len(s) {
			return s[:n]
		}
		return s
	}
	u := units(s)
	if n >= len(u) {
		return s
	}
	return fromUnits(u[:n])
}

// text finishes a general conversion: precision, case, justification.
func (st *fstate) text(sp *fspec, s string) {
	if sp.prec >= 0 {
		s = cutUnits(s, int(sp.prec))
	}
	if sp.upper {
		s = StringToUpperCase(s)
	}
	st.justify(sp, s)
}

func (st *fstate) printBool(sp *fspec, arg any) {
	s := "true"
	switch v := arg.(type) {
	case nil:
		s = "false"
	case *bool:
		if !*v {
			s = "false"
		}
	}
	st.text(sp, s)
}

func (st *fstate) printHash(sp *fspec, arg any) {
	if arg == nil {
		st.text(sp, "null")
		return
	}
	st.text(sp, IntToHexString(HashCode(arg)))
}

func (st *fstate) printStringArg(sp *fspec, arg any) {
	if fa, ok := arg.(Formattable); ok {
		st.formattable(sp, fa)
		return
	}
	if sp.flags&ffAlt != 0 {
		panic(sp.flagMismatch(ffAlt))
	}
	if arg == nil {
		st.text(sp, "null")
		return
	}
	st.text(sp, ToString(arg))
}

// The flag bits Formattable.formatTo receives (FormattableFlags, and the
// Formatter's own bit for '<').
const (
	fmtableLeft  = 1
	fmtableUpper = 2
	fmtableAlt   = 4
	fmtablePrev  = 256
)

func (st *fstate) formattable(sp *fspec, fa Formattable) {
	var fl int32
	if sp.flags&ffLeft != 0 {
		fl |= fmtableLeft
	}
	if sp.upper {
		fl |= fmtableUpper
	}
	if sp.flags&ffAlt != 0 {
		fl |= fmtableAlt
	}
	if sp.flags&ffPrev != 0 {
		fl |= fmtablePrev
	}
	if st.fm != nil {
		fa.FormatTo(st.fm, fl, sp.width, sp.prec)
		return
	}
	fm := &Formatter{}
	fa.FormatTo(fm, fl, sp.width, sp.prec)
	*st.bp = append(*st.bp, fm.buf...)
}

func (st *fstate) printChar(sp *fspec, arg any) {
	var cp int32
	switch v := arg.(type) {
	case nil:
		st.text(sp, "null")
		return
	case *uint16:
		cp = int32(*v)
	case *int32:
		cp = *v
	case *int16:
		cp = int32(*v)
	case *int8:
		cp = int32(*v)
	default:
		panic(sp.badArgument(arg))
	}
	if cp < 0 || cp > 0x10FFFF {
		panic(newFormatError(illegalFormatCodePointClass, "Code point = 0x"+IntToHexString(cp)))
	}
	if sp.upper {
		st.justify(sp, StringToUpperCase(fromCodePoint(cp)))
		return
	}
	st.justify(sp, fromCodePoint(cp))
}

// itoa is strconv.Itoa for messages.
func itoa(n int) string { return strconv.Itoa(n) }
