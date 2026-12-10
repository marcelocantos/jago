// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"errors"
	"math"
	"math/big"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
)

// Boxing. A boxed primitive is a pointer to the primitive. The valueOf
// caches the JLS requires (and HotSpot's defaults for Long, Short and
// Character) are reproduced, so reference comparison of two boxed
// values gives Java's answer: equal inside the cache range, different
// outside it.

var (
	intCache   [256]int32
	longCache  [256]int64
	shortCache [256]int16
	byteCache  [256]int8
	charCache  [128]uint16
	boolTrue   = true
	boolFalse  = false
)

func init() {
	for i := range intCache {
		intCache[i] = int32(i - 128)
		longCache[i] = int64(i - 128)
		shortCache[i] = int16(i - 128)
		byteCache[i] = int8(i - 128)
	}
	for i := range charCache {
		charCache[i] = uint16(i)
	}
}

// BoxInt is Integer.valueOf(int).
func BoxInt(v int32) *int32 {
	if v >= -128 && v <= 127 {
		return &intCache[v+128]
	}
	return &v
}

// BoxLong is Long.valueOf(long).
func BoxLong(v int64) *int64 {
	if v >= -128 && v <= 127 {
		return &longCache[v+128]
	}
	return &v
}

// BoxShort is Short.valueOf(short).
func BoxShort(v int16) *int16 {
	if v >= -128 && v <= 127 {
		return &shortCache[v+128]
	}
	return &v
}

// BoxByte is Byte.valueOf(byte).
func BoxByte(v int8) *int8 { return &byteCache[int(v)+128] }

// BoxChar is Character.valueOf(char).
func BoxChar(v uint16) *uint16 {
	if v <= 127 {
		return &charCache[v]
	}
	return &v
}

// BoxBool is Boolean.valueOf(boolean).
func BoxBool(v bool) *bool {
	if v {
		return &boolTrue
	}
	return &boolFalse
}

// BoxDouble is Double.valueOf(double).
func BoxDouble(v float64) *float64 { return &v }

// BoxFloat is Float.valueOf(float).
func BoxFloat(v float32) *float32 { return &v }

// NewBox is the deprecated `new Integer(x)` family: always a new
// object.
func NewBox[T any](v T) *T { return &v }

// Unbox is the unboxing conversion; msg is the JVM's
// NullPointerException message for the site.
func Unbox[T any](p *T, msg string) T {
	if p == nil {
		panic(NewNullPointerException(msg))
	}
	return *p
}

// Number conversions (Number.intValue and friends) on a boxed value of
// any kind held in an interface.

// NumberInt is Number.intValue.
func NumberInt(n any) int32 {
	switch v := n.(type) {
	case *int32:
		return *v
	case *int64:
		return int32(*v)
	case *float64:
		return D2I(*v)
	case *float32:
		return D2I(float64(*v))
	case *int16:
		return int32(*v)
	case *int8:
		return int32(*v)
	case interface{ IntValue() int32 }:
		return v.IntValue()
	}
	panic(numberCast(n))
}

// NumberLong is Number.longValue.
func NumberLong(n any) int64 {
	switch v := n.(type) {
	case *int32:
		return int64(*v)
	case *int64:
		return *v
	case *float64:
		return D2L(*v)
	case *float32:
		return D2L(float64(*v))
	case *int16:
		return int64(*v)
	case *int8:
		return int64(*v)
	case interface{ LongValue() int64 }:
		return v.LongValue()
	}
	panic(numberCast(n))
}

// NumberDouble is Number.doubleValue.
func NumberDouble(n any) float64 {
	switch v := n.(type) {
	case *int32:
		return float64(*v)
	case *int64:
		return float64(*v)
	case *float64:
		return *v
	case *float32:
		return float64(*v)
	case *int16:
		return float64(*v)
	case *int8:
		return float64(*v)
	case interface{ DoubleValue() float64 }:
		return v.DoubleValue()
	}
	panic(numberCast(n))
}

// NumberFloat is Number.floatValue.
func NumberFloat(n any) float32 {
	switch v := n.(type) {
	case *int32:
		return float32(*v)
	case *int64:
		return float32(*v)
	case *float64:
		return float32(*v)
	case *float32:
		return *v
	case *int16:
		return float32(*v)
	case *int8:
		return float32(*v)
	case interface{ FloatValue() float32 }:
		return v.FloatValue()
	}
	panic(numberCast(n))
}

func numberCast(n any) Throwable {
	if n == nil {
		return NewNullPointerException(NullString)
	}
	return classCast(n, numberClass)
}

// D2I is the (int) cast of a double: toward zero, saturating, NaN is 0.
func D2I(d float64) int32 {
	switch {
	case d != d:
		return 0
	case d >= math.MaxInt32:
		return math.MaxInt32
	case d <= math.MinInt32:
		return math.MinInt32
	}
	return int32(d)
}

// D2L is the (long) cast of a double.
func D2L(d float64) int64 {
	switch {
	case d != d:
		return 0
	case d >= math.MaxInt64:
		return math.MaxInt64
	case d <= math.MinInt64:
		return math.MinInt64
	}
	return int64(d)
}

// Integer division and remainder with the JVM's ArithmeticException.
// Go's own operators have Java's results for every non-zero divisor,
// including MIN_VALUE / -1; these exist for the message and for
// divisors that are constant zero, which Go rejects at compile time.

// Div32 is int / int.
func Div32(a, b int32) int32 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return a / b
}

// Rem32 is int % int.
func Rem32(a, b int32) int32 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return a % b
}

// Div64 is long / long.
func Div64(a, b int64) int64 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return a / b
}

// Rem64 is long % long.
func Rem64(a, b int64) int64 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return a % b
}

// And is boolean & (both operands evaluated).
func And(a, b bool) bool { return a && b }

// Or is boolean | (both operands evaluated).
func Or(a, b bool) bool { return a || b }

// IntToString is Integer.toString(int).
func IntToString(i int32) string { return strconv.FormatInt(int64(i), 10) }

// LongToString is Long.toString(long).
func LongToString(i int64) string { return strconv.FormatInt(i, 10) }

// BooleanToString is Boolean.toString(boolean).
func BooleanToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// CharToString is Character.toString(char).
func CharToString(c uint16) string { return fromUnits([]uint16{c}) }

// IntToHexString is Integer.toHexString.
func IntToHexString(i int32) string { return strconv.FormatUint(uint64(uint32(i)), 16) }

// IntToBinaryString is Integer.toBinaryString.
func IntToBinaryString(i int32) string { return strconv.FormatUint(uint64(uint32(i)), 2) }

// IntToOctalString is Integer.toOctalString.
func IntToOctalString(i int32) string { return strconv.FormatUint(uint64(uint32(i)), 8) }

// LongToHexString is Long.toHexString.
func LongToHexString(i int64) string { return strconv.FormatUint(uint64(i), 16) }

// LongToBinaryString is Long.toBinaryString.
func LongToBinaryString(i int64) string { return strconv.FormatUint(uint64(i), 2) }

// IntToStringRadix is Integer.toString(int, radix).
func IntToStringRadix(i, radix int32) string {
	if radix < 2 || radix > 36 {
		radix = 10
	}
	return strconv.FormatInt(int64(i), int(radix))
}

// LongToStringRadix is Long.toString(long, radix).
func LongToStringRadix(i int64, radix int32) string {
	if radix < 2 || radix > 36 {
		radix = 10
	}
	return strconv.FormatInt(i, int(radix))
}

// DoubleToString is Double.toString (JDK 19 and later): the shortest
// decimal that rounds to the value, in plain form for magnitudes in
// [1e-3, 1e7) and computerised scientific notation otherwise.
func DoubleToString(d float64) string {
	switch {
	case d != d:
		return "NaN"
	case math.IsInf(d, 1):
		return "Infinity"
	case math.IsInf(d, -1):
		return "-Infinity"
	case d == 0:
		if math.Signbit(d) {
			return "-0.0"
		}
		return "0.0"
	}
	return layoutFloat(shortest(d, 64), math.Abs(d))
}

// FloatToString is Float.toString.
func FloatToString(f float32) string {
	d := float64(f)
	switch {
	case d != d:
		return "NaN"
	case math.IsInf(d, 1):
		return "Infinity"
	case math.IsInf(d, -1):
		return "-Infinity"
	case d == 0:
		if math.Signbit(d) {
			return "-0.0"
		}
		return "0.0"
	}
	return layoutFloat(shortest(d, 32), math.Abs(d))
}

// shortest returns the decimal Double.toString selects, in Go's 'e'
// format. Java takes the shortest decimals that round to the value,
// but when that length is 1 it considers two-digit decimals as well
// and picks the closest; Double.MIN_VALUE is "4.9E-324", not "5E-324".
func shortest(d float64, bitSize int) string {
	e := strconv.FormatFloat(d, 'e', -1, bitSize)
	mant, _, _ := strings.Cut(strings.TrimPrefix(e, "-"), "e")
	if len(mant) != 1 {
		return e
	}
	two := strconv.FormatFloat(d, 'e', 1, bitSize)
	back, err := strconv.ParseFloat(two, bitSize)
	if err != nil || back != d || strings.Contains(two, ".0e") {
		return e
	}
	return two
}

func layoutFloat(e string, abs float64) string {
	neg := strings.HasPrefix(e, "-")
	if neg {
		e = e[1:]
	}
	mant, expS, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expS)
	digits := strings.Replace(mant, ".", "", 1)
	var out string
	if abs >= 1e-3 && abs < 1e7 {
		point := exp + 1
		switch {
		case point <= 0:
			out = "0." + strings.Repeat("0", -point) + digits
		case point >= len(digits):
			out = digits + strings.Repeat("0", point-len(digits)) + ".0"
		default:
			out = digits[:point] + "." + digits[point:]
		}
	} else {
		frac := digits[1:]
		if frac == "" {
			frac = "0"
		}
		out = digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
	}
	if neg {
		return "-" + out
	}
	return out
}

// DoubleToLongBits is Double.doubleToLongBits: every NaN is the
// canonical NaN.
func DoubleToLongBits(d float64) int64 {
	if d != d {
		return 0x7ff8000000000000
	}
	return int64(math.Float64bits(d))
}

// DoubleToRawLongBits is Double.doubleToRawLongBits.
func DoubleToRawLongBits(d float64) int64 { return int64(math.Float64bits(d)) }

// LongBitsToDouble is Double.longBitsToDouble.
func LongBitsToDouble(b int64) float64 { return math.Float64frombits(uint64(b)) }

// FloatToIntBits is Float.floatToIntBits.
func FloatToIntBits(f float32) int32 {
	if f != f {
		return 0x7fc00000
	}
	return int32(math.Float32bits(f))
}

// IntBitsToFloat is Float.intBitsToFloat.
func IntBitsToFloat(b int32) float32 { return math.Float32frombits(uint32(b)) }

// DoubleHashCode is Double.hashCode.
func DoubleHashCode(d float64) int32 {
	b := DoubleToLongBits(d)
	return int32(b ^ int64(uint64(b)>>32))
}

// LongHashCode is Long.hashCode.
func LongHashCode(v int64) int32 { return int32(v ^ int64(uint64(v)>>32)) }

// BooleanHashCode is Boolean.hashCode.
func BooleanHashCode(b bool) int32 {
	if b {
		return 1231
	}
	return 1237
}

// IntCompare is Integer.compare.
func IntCompare(a, b int32) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// LongCompare is Long.compare.
func LongCompare(a, b int64) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// BooleanCompare is Boolean.compare.
func BooleanCompare(a, b bool) int32 {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// CharCompare is Character.compare.
func CharCompare(a, b uint16) int32 { return int32(a) - int32(b) }

// DoubleCompare is Double.compare: -0.0 < 0.0, NaN greatest and equal
// to itself.
func DoubleCompare(a, b float64) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	x, y := DoubleToLongBits(a), DoubleToLongBits(b)
	switch {
	case x == y:
		return 0
	case x < y:
		return -1
	}
	return 1
}

// FloatCompare is Float.compare.
func FloatCompare(a, b float32) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	x, y := FloatToIntBits(a), FloatToIntBits(b)
	switch {
	case x == y:
		return 0
	case x < y:
		return -1
	}
	return 1
}

// IntSignum is Integer.signum.
func IntSignum(i int32) int32 { return IntCompare(i, 0) }

// LongSignum is Long.signum.
func LongSignum(i int64) int32 { return LongCompare(i, 0) }

// IntBitCount is Integer.bitCount.
func IntBitCount(i int32) int32 { return int32(bits.OnesCount32(uint32(i))) }

// LongBitCount is Long.bitCount.
func LongBitCount(i int64) int32 { return int32(bits.OnesCount64(uint64(i))) }

// Parsing.

func numberFormat(input string, radix int32) Throwable {
	msg := "For input string: \"" + input + "\""
	if radix != 10 {
		msg += " under radix " + IntToString(radix)
	}
	return NewNumberFormatException(msg)
}

// parseSigned follows Integer.parseInt: it accumulates negatively so
// the minimum is representable.
func parseSigned(s string, radix int32, minimum int64) int64 {
	if s == NullString {
		panic(NewNumberFormatException("Cannot parse null string"))
	}
	if radix < 2 {
		panic(NewNumberFormatException("radix " + IntToString(radix) + " less than Character.MIN_RADIX"))
	}
	if radix > 36 {
		panic(NewNumberFormatException("radix " + IntToString(radix) + " greater than Character.MAX_RADIX"))
	}
	input := s
	if s == "" {
		panic(NewNumberFormatException("For input string: \"\"" + radixSuffix(radix)))
	}
	negative := s[0] == '-'
	limit := minimum + 1
	if negative {
		limit = minimum
	}
	if negative || s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		panic(numberFormat(input, radix))
	}
	base := int64(radix)
	multMin := limit / base
	var result int64
	for _, c := range s {
		digit := int64(CharacterDigit(c, radix))
		if digit < 0 || result < multMin {
			panic(numberFormat(input, radix))
		}
		result *= base
		if result < limit+digit {
			panic(numberFormat(input, radix))
		}
		result -= digit
	}
	if negative {
		return result
	}
	return -result
}

func radixSuffix(radix int32) string {
	if radix == 10 {
		return ""
	}
	return " under radix " + IntToString(radix)
}

// ParseInt is Integer.parseInt(String).
func ParseInt(s string) int32 { return int32(parseSigned(s, 10, math.MinInt32)) }

// ParseIntRadix is Integer.parseInt(String, int).
func ParseIntRadix(s string, radix int32) int32 { return int32(parseSigned(s, radix, math.MinInt32)) }

// ParseLong is Long.parseLong(String).
func ParseLong(s string) int64 { return parseSigned(s, 10, math.MinInt64) }

// ParseLongRadix is Long.parseLong(String, int).
func ParseLongRadix(s string, radix int32) int64 { return parseSigned(s, radix, math.MinInt64) }

// ParseShort is Short.parseShort.
func ParseShort(s string) int16 {
	v := parseSigned(s, 10, math.MinInt32)
	if v < math.MinInt16 || v > math.MaxInt16 {
		panic(NewNumberFormatException("Value out of range. Value:\"" + s + "\" Radix:10"))
	}
	return int16(v)
}

// ParseByte is Byte.parseByte.
func ParseByte(s string) int8 {
	v := parseSigned(s, 10, math.MinInt32)
	if v < math.MinInt8 || v > math.MaxInt8 {
		panic(NewNumberFormatException("Value out of range. Value:\"" + s + "\" Radix:10"))
	}
	return int8(v)
}

// ParseBoolean is Boolean.parseBoolean.
func ParseBoolean(s string) bool { return s != NullString && strings.EqualFold(s, "true") }

// ParseDouble is Double.parseDouble.
func ParseDouble(s string) float64 {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.trim()\" because \"in\" is null"))
	}
	return parseFloating(s, 64)
}

// ParseFloat is Float.parseFloat: the decimal rounded once to binary32.
func ParseFloat(s string) float32 {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.trim()\" because \"in\" is null"))
	}
	return float32(parseFloating(s, 32))
}

func parseFloating(s string, bitSize int) float64 {
	in := s
	s = StringTrim(s)
	if s == "" {
		panic(NewNumberFormatException("empty String"))
	}
	unsigned := s
	if s[0] == '+' || s[0] == '-' {
		unsigned = s[1:]
	}
	switch unsigned {
	case "NaN":
		return math.NaN()
	case "Infinity":
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	if unsigned != "" && (unsigned[0] >= '0' && unsigned[0] <= '9' || unsigned[0] == '.') && !strings.ContainsRune(s, '_') {
		literal := s
		switch s[len(s)-1] {
		case 'd', 'D', 'f', 'F':
			literal = s[:len(s)-1]
		}
		hex := strings.HasPrefix(unsigned, "0x") || strings.HasPrefix(unsigned, "0X")
		if !hex && strings.ContainsAny(literal, "pPxX") {
			panic(NewNumberFormatException("For input string: \"" + in + "\""))
		}
		if len(literal) > 64 {
			if v, ok := parseLongFloat(literal, bitSize); ok {
				return v
			}
		} else {
			v, err := strconv.ParseFloat(literal, bitSize)
			if err == nil || errors.Is(err, strconv.ErrRange) {
				return v
			}
		}
	}
	panic(NewNumberFormatException("For input string: \"" + in + "\""))
}

// parseLongFloat reads a long decimal exactly and rounds once; strconv
// truncates very long inputs on its slow path.
func parseLongFloat(literal string, bitSize int) (float64, bool) {
	r, ok := new(big.Rat).SetString(literal)
	if !ok {
		return 0, false
	}
	if bitSize == 32 {
		v, _ := r.Float32()
		return float64(v), true
	}
	v, _ := r.Float64()
	return v, true
}

// IntegerValueOf is Integer.valueOf(String).
func IntegerValueOf(s string) *int32 { return BoxInt(ParseInt(s)) }

// LongValueOf is Long.valueOf(String).
func LongValueOf(s string) *int64 { return BoxLong(ParseLong(s)) }

// DoubleValueOf is Double.valueOf(String).
func DoubleValueOf(s string) *float64 { return BoxDouble(ParseDouble(s)) }

// BooleanValueOf is Boolean.valueOf(String).
func BooleanValueOf(s string) *bool { return BoxBool(ParseBoolean(s)) }

// Math.

// MathRound is Math.round(double): floor(x + 0.5) with Java's edge
// cases.
func MathRound(d float64) int64 {
	if d != d {
		return 0
	}
	f := math.Floor(d)
	if d-f >= 0.5 {
		f++
	}
	return D2L(f)
}

// MathRoundF is Math.round(float).
func MathRoundF(f float32) int32 {
	if f != f {
		return 0
	}
	d := float64(f)
	fl := math.Floor(d)
	if d-fl >= 0.5 {
		fl++
	}
	return D2I(fl)
}

// MathMax is Math.max(double, double).
func MathMax(a, b float64) float64 {
	switch {
	case a != a || b != b:
		return math.NaN()
	case a == 0 && b == 0:
		if math.Signbit(a) {
			return b
		}
		return a
	case a > b:
		return a
	}
	return b
}

// MathMin is Math.min(double, double).
func MathMin(a, b float64) float64 {
	switch {
	case a != a || b != b:
		return math.NaN()
	case a == 0 && b == 0:
		if math.Signbit(a) {
			return a
		}
		return b
	case a < b:
		return a
	}
	return b
}

// MathAbsInt is Math.abs(int).
func MathAbsInt(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

// MathAbsLong is Math.abs(long).
func MathAbsLong(a int64) int64 {
	if a < 0 {
		return -a
	}
	return a
}

// MathAddExact is Math.addExact(int, int).
func MathAddExact(a, b int32) int32 {
	r := int64(a) + int64(b)
	if r != int64(int32(r)) {
		panic(NewArithmeticException("integer overflow"))
	}
	return int32(r)
}

// MathSubtractExact is Math.subtractExact(int, int).
func MathSubtractExact(a, b int32) int32 {
	r := int64(a) - int64(b)
	if r != int64(int32(r)) {
		panic(NewArithmeticException("integer overflow"))
	}
	return int32(r)
}

// MathMultiplyExact is Math.multiplyExact(int, int).
func MathMultiplyExact(a, b int32) int32 {
	r := int64(a) * int64(b)
	if r != int64(int32(r)) {
		panic(NewArithmeticException("integer overflow"))
	}
	return int32(r)
}

// MathAddExactLong is Math.addExact(long, long).
func MathAddExactLong(a, b int64) int64 {
	r := a + b
	if (a^r)&(b^r) < 0 {
		panic(NewArithmeticException("long overflow"))
	}
	return r
}

// MathSubtractExactLong is Math.subtractExact(long, long).
func MathSubtractExactLong(a, b int64) int64 {
	r := a - b
	if (a^b)&(a^r) < 0 {
		panic(NewArithmeticException("long overflow"))
	}
	return r
}

// MathMultiplyExactLong is Math.multiplyExact(long, long).
func MathMultiplyExactLong(a, b int64) int64 {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	r := int64(lo)
	neg := (a < 0) != (b < 0)
	_ = hi
	if a != 0 && (r/a != b || (a == -1 && b == math.MinInt64)) || neg && r > 0 || !neg && r < 0 {
		panic(NewArithmeticException("long overflow"))
	}
	return r
}

// MathToIntExact is Math.toIntExact.
func MathToIntExact(v int64) int32 {
	if v != int64(int32(v)) {
		panic(NewArithmeticException("integer overflow"))
	}
	return int32(v)
}

// MathFloorDiv is Math.floorDiv(int, int).
func MathFloorDiv(x, y int32) int32 {
	q := Div32(x, y)
	if (x%y != 0) && ((x < 0) != (y < 0)) {
		q--
	}
	return q
}

// MathFloorMod is Math.floorMod(int, int).
func MathFloorMod(x, y int32) int32 {
	m := Rem32(x, y)
	if m != 0 && ((m < 0) != (y < 0)) {
		m += y
	}
	return m
}

// MathFloorDivLong is Math.floorDiv(long, long).
func MathFloorDivLong(x, y int64) int64 {
	q := Div64(x, y)
	if (x%y != 0) && ((x < 0) != (y < 0)) {
		q--
	}
	return q
}

// MathFloorModLong is Math.floorMod(long, long).
func MathFloorModLong(x, y int64) int64 {
	m := Rem64(x, y)
	if m != 0 && ((m < 0) != (y < 0)) {
		m += y
	}
	return m
}

// MathSignum is Math.signum(double).
func MathSignum(d float64) float64 {
	switch {
	case d > 0:
		return 1
	case d < 0:
		return -1
	}
	return d
}

// MathPow is Math.pow.
func MathPow(a, b float64) float64 {
	// Java: pow(x, NaN) is NaN except pow(x, 0); pow(1, NaN) is NaN,
	// where C and Go give 1.
	if b != b || (a != a && b != 0) {
		return math.NaN()
	}
	if (a == 1 || a == -1) && math.IsInf(b, 0) {
		return math.NaN()
	}
	// A whole exponent: the power is computed exactly and rounded
	// once. Go's math.Pow squares repeatedly in double precision and
	// drifts by many units in the last place for large exponents,
	// where the JDK's result is within one.
	if b == math.Trunc(b) && math.Abs(b) <= 1<<20 && a != 0 && !math.IsInf(a, 0) && a == a {
		n := int64(math.Abs(b))
		base := new(big.Float).SetPrec(320).SetFloat64(a)
		r := new(big.Float).SetPrec(320).SetInt64(1)
		for ; n > 0; n >>= 1 {
			if n&1 == 1 {
				r.Mul(r, base)
			}
			base.Mul(base, base)
			if base.IsInf() || r.IsInf() {
				return math.Pow(a, b)
			}
		}
		if b < 0 {
			if r.Sign() == 0 {
				return math.Pow(a, b)
			}
			r.Quo(new(big.Float).SetPrec(320).SetInt64(1), r)
		}
		v, _ := r.Float64()
		return v
	}
	return math.Pow(a, b)
}

// MathRint is Math.rint.
func MathRint(d float64) float64 { return math.RoundToEven(d) }

// Character.

// CharacterIsDigit is Character.isDigit(char).
func CharacterIsDigit(c uint16) bool { return unicode.IsDigit(rune(c)) }

// CharacterIsLetter is Character.isLetter(char).
func CharacterIsLetter(c uint16) bool { return unicode.IsLetter(rune(c)) }

// CharacterIsLetterOrDigit is Character.isLetterOrDigit(char).
func CharacterIsLetterOrDigit(c uint16) bool {
	return unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

// CharacterIsAlphabetic is Character.isAlphabetic(int).
func CharacterIsAlphabetic(c int32) bool {
	return unicode.IsLetter(rune(c)) || unicode.Is(unicode.Nl, rune(c)) || unicode.Is(unicode.Other_Alphabetic, rune(c))
}

// CharacterIsUpperCase is Character.isUpperCase(char).
func CharacterIsUpperCase(c uint16) bool {
	return unicode.IsUpper(rune(c)) || unicode.Is(unicode.Other_Uppercase, rune(c))
}

// CharacterIsLowerCase is Character.isLowerCase(char).
func CharacterIsLowerCase(c uint16) bool {
	return unicode.IsLower(rune(c)) || unicode.Is(unicode.Other_Lowercase, rune(c))
}

// CharacterIsWhitespace is Character.isWhitespace(char).
func CharacterIsWhitespace(c uint16) bool { return IsWhitespaceCodePoint(rune(c)) }

// IsWhitespaceCodePoint is Character.isWhitespace(int): a Unicode
// space separator that is not a no-break space, or one of the ASCII
// control separators.
func IsWhitespaceCodePoint(r rune) bool {
	switch r {
	case '\t', '\n', 0x0B, '\f', '\r', 0x1C, 0x1D, 0x1E, 0x1F:
		return true
	case 0x00A0, 0x2007, 0x202F:
		return false
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// CharacterIsSpaceChar is Character.isSpaceChar(char).
func CharacterIsSpaceChar(c uint16) bool {
	return unicode.In(rune(c), unicode.Zs, unicode.Zl, unicode.Zp)
}

// CharacterToUpperCase is Character.toUpperCase(char).
func CharacterToUpperCase(c uint16) uint16 {
	r := unicode.ToUpper(rune(c))
	if r > 0xFFFF {
		return c
	}
	return uint16(r)
}

// CharacterToLowerCase is Character.toLowerCase(char).
func CharacterToLowerCase(c uint16) uint16 {
	r := unicode.ToLower(rune(c))
	if r > 0xFFFF {
		return c
	}
	return uint16(r)
}

// CharacterDigit is Character.digit(int, radix).
func CharacterDigit(c rune, radix int32) int32 {
	if radix < 2 || radix > 36 {
		return -1
	}
	d := int32(-1)
	switch {
	case c >= '0' && c <= '9':
		d = c - '0'
	case c >= 'a' && c <= 'z':
		d = c - 'a' + 10
	case c >= 'A' && c <= 'Z':
		d = c - 'A' + 10
	case c >= 'ａ' && c <= 'ｚ':
		d = c - 'ａ' + 10
	case c >= 'Ａ' && c <= 'Ｚ':
		d = c - 'Ａ' + 10
	case c > 127 && unicode.IsDigit(c):
		for _, r16 := range unicode.Nd.R16 {
			if uint16(c) >= r16.Lo && uint16(c) <= r16.Hi && c <= 0xFFFF {
				d = (c - rune(r16.Lo)) % 10
			}
		}
		if c > 0xFFFF {
			for _, r32 := range unicode.Nd.R32 {
				if uint32(c) >= r32.Lo && uint32(c) <= r32.Hi {
					d = (c - rune(r32.Lo)) % 10
				}
			}
		}
	}
	if d < 0 || d >= radix {
		return -1
	}
	return d
}

// CharacterDigitChar is Character.digit(char, radix).
func CharacterDigitChar(c uint16, radix int32) int32 { return CharacterDigit(rune(c), radix) }

// CharacterGetNumericValue is Character.getNumericValue(char).
func CharacterGetNumericValue(c uint16) int32 { return CharacterDigit(rune(c), 36) }

// CharacterForDigit is Character.forDigit.
func CharacterForDigit(digit, radix int32) uint16 {
	if radix < 2 || radix > 36 || digit < 0 || digit >= radix {
		return 0
	}
	if digit < 10 {
		return uint16('0' + digit)
	}
	return uint16('a' + digit - 10)
}

// CodePointToString is Character.toString(int).
func CodePointToString(cp int32) string {
	if cp < 0 || cp > 0x10FFFF {
		panic(NewIllegalArgumentException("Not a valid Unicode code point: 0x" + StringToUpperCase(IntToHexString(cp))))
	}
	return fromCodePoint(cp)
}
