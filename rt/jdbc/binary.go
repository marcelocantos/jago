// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// Once a statement has been executed prepareThreshold times, pgjdbc
// asks for numeric, float4 and float8 in binary and the getters format
// those bytes the way the binary readers do (PgResultSet.readLongValue,
// getBoolean, getString, getBigDecimal). This pack still receives the
// server's text. Result.Binary says the execution is one pgjdbc would
// have read in binary, and these functions reproduce that formatting
// from the text. Fixture: jdbc/number-edges.

const millisPerDay = 86_400_000

// The long range pgjdbc accepts from a binary float before it stops
// truncating and MessageFormats the float instead. The float bounds
// are nextDown((float) Long.MAX_VALUE) and nextUp((float) Long.MIN_VALUE):
// nextDown's float overload wins, so the argument is narrowed first.
// The double bounds are nextDown/nextUp of the widened long.
var (
	longMaxFloat  = float64(math.Nextafter32(float32(math.MaxInt64), float32(math.Inf(-1))))
	longMinFloat  = float64(math.Nextafter32(float32(math.MinInt64), float32(math.Inf(1))))
	longMaxDouble = math.Nextafter(float64(math.MaxInt64), math.Inf(-1))
	longMinDouble = math.Nextafter(float64(math.MinInt64), math.Inf(1))
)

// binaryFloat is 32 or 64 when this column is a float pgjdbc would
// have received in binary, or 0.
func (rs *ResultSet) binaryFloat(index int32) int {
	if rs.res == nil || !rs.res.Binary {
		return 0
	}
	switch rs.oid(index) {
	case oidFloat4:
		return 32
	case oidFloat8:
		return 64
	}
	return 0
}

func (rs *ResultSet) binaryNumeric(index int32) bool {
	return rs.res != nil && rs.res.Binary && rs.oid(index) == oidNumeric
}

// binaryString is getString for a value pgjdbc read in binary.
// ok is false when the text form stands.
func (rs *ResultSet) binaryString(index int32, text string) (string, bool) {
	switch rs.binaryFloat(index) {
	case 64:
		return java.DoubleToString(parseFloat(trimMoney(text), "double", 64)), true
	case 32:
		return java.FloatToString(float32(parseFloat(trimMoney(text), "float", 32))), true
	}
	if rs.binaryNumeric(index) {
		s := strings.TrimSpace(text)
		if s == "NaN" {
			// ByteConverter.numeric returns Double.NaN, and
			// Double.toString prints it.
			return "NaN", true
		}
		return java.NewBigDecimalString(s).ToString(), true
	}
	if rs.res != nil && rs.res.Binary && rs.oid(index) == oidTimestamptz && text != "infinity" && text != "-infinity" {
		// Binary timestamptz getString prints the instant in the
		// client's zone (TimestampUtils.toString), not the session
		// offset the server wrote. Infinity stays the word.
		return rs.con.postgresTimestamptz(rs.con.parseTimestamp(text)), true
	}
	return "", false
}

// binaryBool is getBoolean of a binary float or numeric: true only
// for a double value of exactly 1, false for exactly 0 (including a
// signed zero and an underflow such as 1e-400), otherwise the
// Double.toString of the value.
func (rs *ResultSet) binaryBool(index int32, text string) (bool, bool) {
	var f float64
	switch rs.binaryFloat(index) {
	case 64:
		f = parseFloat(trimMoney(text), "double", 64)
	case 32:
		f = float64(float32(parseFloat(trimMoney(text), "float", 32)))
	default:
		if !rs.binaryNumeric(index) {
			return false, false
		}
		s := strings.TrimSpace(text)
		if s == "NaN" {
			f = math.NaN()
		} else {
			f = java.NewBigDecimalString(s).DoubleValue()
		}
	}
	if f == 1 {
		return true, true
	}
	if f == 0 {
		return false, true
	}
	psql("Cannot cast to boolean: \""+java.DoubleToString(f)+"\"", "42846")
	return false, true
}

// binaryIntegral is getByte/getShort/getInt/getLong of a binary float
// or numeric. ok is false when the text form stands.
func (rs *ResultSet) binaryIntegral(index int32, text, typ string, min, max int64) (int64, bool) {
	if bits := rs.binaryFloat(index); bits != 0 {
		return binaryFloatIntegral(parseFloat(trimMoney(text), typName(bits), bits), bits, typ, min, max), true
	}
	if !rs.binaryNumeric(index) {
		return 0, false
	}
	s := strings.TrimSpace(text)
	if s == "NaN" {
		// The numeric is a Double, and the cast to BigDecimal throws
		// before any PSQLException is built.
		throwJava(java.New1((*java.ClassCastException).InitM,
			"class java.lang.Double cannot be cast to class java.math.BigDecimal (java.lang.Double and java.math.BigDecimal are in module java.base of loader 'bootstrap')"))
	}
	n := java.NewBigDecimalString(s)
	whole := bigIntegerPart(n)
	if !whole.IsInt64() {
		// Every integral getter names the type "long" once the
		// BigDecimal does not fit in one.
		badValue("long", formatGrouped(whole.String()))
	}
	v := whole.Int64()
	if v < min || v > max {
		badValue(typ, pgwire.FormatInt(v))
	}
	return v, true
}

func typName(bits int) string {
	if bits == 32 {
		return "float"
	}
	return "double"
}

func binaryFloatIntegral(f float64, bits int, typ string, min, max int64) int64 {
	var lo, hi float64
	var printed string
	if bits == 32 {
		f32 := float32(f)
		f = float64(f32)
		lo, hi = longMinFloat, longMaxFloat
		printed = java.FloatToString(f32)
	} else {
		lo, hi = longMinDouble, longMaxDouble
		printed = java.DoubleToString(f)
	}
	if math.IsNaN(f) || f > hi || f < lo {
		badValue(typ, messageFormatJava(printed))
	}
	n := int64(f) // f is inside the long range, so this truncates toward zero
	if n < min || n > max {
		badValue(typ, pgwire.FormatInt(n))
	}
	return n
}

// binaryDouble is getDouble of a binary float4: the float widened to
// double, which is not the float64 parse of the same text.
func (rs *ResultSet) binaryDouble(index int32, text string) (float64, bool) {
	if rs.binaryFloat(index) != 32 {
		return 0, false
	}
	return float64(float32(parseFloat(trimMoney(text), "float", 32))), true
}

// binaryDecimal is getBigDecimal of a binary float: new BigDecimal of
// the Java toString. A non-finite float stays on the text path, which
// raises the same Bad value the driver does. ok is false otherwise.
func (rs *ResultSet) binaryDecimal(index int32, text string) (*java.BigDecimal, bool) {
	switch rs.binaryFloat(index) {
	case 64:
		f := parseFloat(trimMoney(text), "double", 64)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return java.NewBigDecimalString(java.DoubleToString(f)), true
	case 32:
		f := float32(parseFloat(trimMoney(text), "float", 32))
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			return nil, false
		}
		return java.NewBigDecimalString(java.FloatToString(f)), true
	}
	return nil, false
}

// binaryTime is getTime of a binary timestamp or timestamptz.
// A timestamptz is the epoch millis modulo one day (truncating).
// A timestamp is convertToTime: the same clock time on 1970-01-01.
func (rs *ResultSet) binaryTime(index int32, text string) (*Time, bool) {
	if rs.res == nil || !rs.res.Binary {
		return nil, false
	}
	oid := rs.oid(index)
	if oid != oidTimestamp && oid != oidTimestamptz {
		return nil, false
	}
	ts := rs.con.parseTimestamp(text)
	if oid == oidTimestamptz {
		return NewTime(ts.GetTime() % millisPerDay), true
	}
	in := inZone(time.Unix(ts.sec, int64(ts.nanos)), rs.con.ds.zone)
	ms := wallTime(1970, 1, 1, in.Hour(), in.Minute(), in.Second(), 0, rs.con.ds.zone).UnixMilli()
	return NewTime(ms + int64(in.Nanosecond()/1_000_000)), true
}

// postgresTimestamptz is the text pgjdbc prints for a binary
// timestamptz: the civil time in the connection's zone, with the era.
func (c *Connection) postgresTimestamptz(ts *Timestamp) string {
	at := inZone(time.Unix(ts.sec, int64(ts.nanos)), c.ds.zone)
	date, bc := pgDate(at.year, at.month, at.day)
	s := date + " " + pgTime(at.hour, at.minute, at.second, at.nanos) + pgOffset(at.offset)
	if bc {
		s += " BC"
	}
	return s
}

// bigIntegerPart is BigDecimal.toBigInteger: the integer part toward zero.
func bigIntegerPart(d *java.BigDecimal) *big.Int {
	s := d.ToPlainString()
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if s == "" || s == "-" {
		return big.NewInt(0)
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		badValue("long", s)
	}
	return n
}

// messageFormatJava is java.text.MessageFormat of a number whose
// Double.toString or Float.toString is s. Infinity is ∞. A finite
// value is that decimal expanded and grouped; the formatter builds the
// digits from the Java string, so a short significand is padded with
// zeros rather than printed as the exact binary integer.
func messageFormatJava(s string) string {
	switch s {
	case "Infinity":
		return "∞"
	case "-Infinity":
		return "-∞"
	case "NaN":
		return "NaN"
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	exp := 0
	if i := strings.IndexByte(s, 'E'); i >= 0 {
		n, err := strconv.Atoi(s[i+1:])
		if err != nil {
			return sign + s
		}
		exp = n
		s = s[:i]
	}
	point := strings.IndexByte(s, '.')
	digits := strings.ReplaceAll(s, ".", "")
	if point < 0 {
		point = len(digits)
	}
	decimalAt := point + exp
	var integer string
	switch {
	case decimalAt <= 0:
		integer = "0"
	case decimalAt >= len(digits):
		integer = digits + strings.Repeat("0", decimalAt-len(digits))
	default:
		integer = digits[:decimalAt]
	}
	integer = strings.TrimLeft(integer, "0")
	if integer == "" {
		integer = "0"
		sign = ""
	}
	return sign + formatGrouped(integer)
}

// formatGrouped inserts a comma every three digits from the right.
func formatGrouped(digits string) string {
	var b strings.Builder
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}

// foldDecimalDigits maps Unicode decimal digits to ASCII the way
// new BigDecimal(String) does (Character.digit, radix 10). Other
// characters stay, so a failure still quotes the original text.
func foldDecimalDigits(s string) string {
	if s == "" {
		return s
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return foldDecimalDigitsSlow(s)
		}
	}
	return s
}

func foldDecimalDigitsSlow(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if d, ok := decimalDigit(r); ok {
			b.WriteByte('0' + d)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decimalDigit is Character.digit(r, 10) for a decimal digit, else ok false.
func decimalDigit(r rune) (byte, bool) {
	if r >= '0' && r <= '9' {
		return byte(r - '0'), true
	}
	for _, block := range decimalDigitBlocks {
		if r >= block && r < block+10 {
			return byte(r - block), true
		}
	}
	return 0, false
}

// decimalDigitBlocks are the Unicode Nd blocks of ten digits Character.digit
// accepts at radix 10. The fixtures use fullwidth and Arabic-Indic.
var decimalDigitBlocks = []rune{
	0x0660, 0x06F0, 0x07C0, 0x0966, 0x09E6, 0x0A66, 0x0AE6, 0x0B66, 0x0BE6,
	0x0C66, 0x0CE6, 0x0D66, 0x0DE6, 0x0E50, 0x0ED0, 0x0F20, 0x1040, 0x1090,
	0x17E0, 0x1810, 0x1946, 0x19D0, 0x1A80, 0x1A90, 0x1B50, 0x1BB0, 0x1C40,
	0x1C50, 0xA620, 0xA8D0, 0xA900, 0xA9D0, 0xA9F0, 0xAA50, 0xABF0, 0xFF10,
	0x104A0, 0x10D30, 0x11066, 0x110F0, 0x11136, 0x111D0, 0x112F0, 0x11450,
	0x114D0, 0x11650, 0x116C0, 0x11730, 0x118E0, 0x11950, 0x11C50, 0x11D50,
	0x11DA0, 0x16A60, 0x16AC0, 0x16B50, 0x1E140, 0x1E2F0, 0x1E950, 0x1FBF0,
}
