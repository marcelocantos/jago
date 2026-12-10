// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
)

// The bit-twiddling, unsigned and decoding members of the boxes, and
// the Character classification that is by general category.

func IntHighestOneBit(i int32) int32 {
	if i == 0 {
		return 0
	}
	return int32(uint32(1) << uint(31-bits.LeadingZeros32(uint32(i))))
}

func IntLowestOneBit(i int32) int32          { return i & -i }
func IntNumberOfLeadingZeros(i int32) int32  { return int32(bits.LeadingZeros32(uint32(i))) }
func IntNumberOfTrailingZeros(i int32) int32 { return int32(bits.TrailingZeros32(uint32(i))) }
func IntReverse(i int32) int32               { return int32(bits.Reverse32(uint32(i))) }
func IntReverseBytes(i int32) int32          { return int32(bits.ReverseBytes32(uint32(i))) }
func IntRotateLeft(i, d int32) int32         { return int32(bits.RotateLeft32(uint32(i), int(d&31))) }
func IntRotateRight(i, d int32) int32        { return int32(bits.RotateLeft32(uint32(i), -int(d&31))) }
func IntToUnsignedLong(i int32) int64        { return int64(uint32(i)) }
func IntToUnsignedString(i int32) string     { return strconv.FormatUint(uint64(uint32(i)), 10) }

func IntCompareUnsigned(a, b int32) int32 {
	return IntCompare(a^math.MinInt32, b^math.MinInt32)
}

func IntDivideUnsigned(a, b int32) int32 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return int32(uint32(a) / uint32(b))
}

func IntRemainderUnsigned(a, b int32) int32 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return int32(uint32(a) % uint32(b))
}

func LongHighestOneBit(i int64) int64 {
	if i == 0 {
		return 0
	}
	return int64(uint64(1) << uint(63-bits.LeadingZeros64(uint64(i))))
}

func LongLowestOneBit(i int64) int64          { return i & -i }
func LongNumberOfLeadingZeros(i int64) int32  { return int32(bits.LeadingZeros64(uint64(i))) }
func LongNumberOfTrailingZeros(i int64) int32 { return int32(bits.TrailingZeros64(uint64(i))) }
func LongReverse(i int64) int64               { return int64(bits.Reverse64(uint64(i))) }
func LongReverseBytes(i int64) int64          { return int64(bits.ReverseBytes64(uint64(i))) }
func LongRotateLeft(i int64, d int32) int64   { return int64(bits.RotateLeft64(uint64(i), int(d&63))) }
func LongRotateRight(i int64, d int32) int64  { return int64(bits.RotateLeft64(uint64(i), -int(d&63))) }
func LongToUnsignedString(i int64) string     { return strconv.FormatUint(uint64(i), 10) }
func LongToOctalString(i int64) string        { return strconv.FormatUint(uint64(i), 8) }

func LongCompareUnsigned(a, b int64) int32 {
	return LongCompare(a^math.MinInt64, b^math.MinInt64)
}

func LongDivideUnsigned(a, b int64) int64 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return int64(uint64(a) / uint64(b))
}

func LongRemainderUnsigned(a, b int64) int64 {
	if b == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	return int64(uint64(a) % uint64(b))
}

func ShortReverseBytes(s int16) int16   { return int16(bits.ReverseBytes16(uint16(s))) }
func CharReverseBytes(c uint16) uint16  { return bits.ReverseBytes16(c) }
func ShortCompare(a, b int16) int32     { return int32(a) - int32(b) }
func ByteCompare(a, b int8) int32       { return int32(a) - int32(b) }
func ShortToUnsignedInt(s int16) int32  { return int32(uint16(s)) }
func ByteToUnsignedInt(b int8) int32    { return int32(uint8(b)) }
func ShortToUnsignedLong(s int16) int64 { return int64(uint16(s)) }
func ByteToUnsignedLong(b int8) int64   { return int64(uint8(b)) }

// ParseByteRadix is Byte.parseByte(String, int).
func ParseByteRadix(s string, radix int32) int8 {
	v := parseSigned(s, radix, math.MinInt32)
	if v < math.MinInt8 || v > math.MaxInt8 {
		panic(NewNumberFormatException("Value out of range. Value:\"" + s + "\" Radix:" + IntToString(radix)))
	}
	return int8(v)
}

// ParseShortRadix is Short.parseShort(String, int).
func ParseShortRadix(s string, radix int32) int16 {
	v := parseSigned(s, radix, math.MinInt32)
	if v < math.MinInt16 || v > math.MaxInt16 {
		panic(NewNumberFormatException("Value out of range. Value:\"" + s + "\" Radix:" + IntToString(radix)))
	}
	return int16(v)
}

// decode is Integer.decode and Long.decode: an optional sign, then
// "0x", "0X" or "#" for hexadecimal, a leading "0" for octal.
func decode(nm string, minimum int64) int64 {
	if nm == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.isEmpty()\" because \"nm\" is null"))
	}
	if nm == "" {
		panic(NewNumberFormatException("Zero length string"))
	}
	radix := int32(10)
	index := 0
	negative := false
	switch nm[0] {
	case '-':
		negative = true
		index++
	case '+':
		index++
	}
	rest := nm[index:]
	switch {
	case strings.HasPrefix(rest, "0x") || strings.HasPrefix(rest, "0X"):
		index += 2
		radix = 16
	case strings.HasPrefix(rest, "#"):
		index++
		radix = 16
	case strings.HasPrefix(rest, "0") && len(rest) > 1:
		index++
		radix = 8
	}
	rest = nm[index:]
	if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "+") {
		panic(NewNumberFormatException("Sign character in wrong position"))
	}
	if negative {
		return parseSigned("-"+rest, radix, minimum)
	}
	return parseSigned(rest, radix, minimum)
}

// IntegerDecode is Integer.decode.
func IntegerDecode(nm string) *int32 { return BoxInt(int32(decode(nm, math.MinInt32))) }

// LongDecode is Long.decode.
func LongDecode(nm string) *int64 { return BoxLong(decode(nm, math.MinInt64)) }

// ParseUnsignedInt is Integer.parseUnsignedInt(String).
func ParseUnsignedInt(s string) int32 {
	if s == NullString {
		panic(NewNumberFormatException("Cannot parse null string"))
	}
	if s == "" {
		panic(numberFormat(s, 10))
	}
	if s[0] == '-' {
		panic(NewNumberFormatException("Illegal leading minus sign on unsigned string " + s + "."))
	}
	v := parseSigned(s, 10, math.MinInt64)
	if v&^0xffffffff != 0 {
		panic(NewNumberFormatException("String value " + s + " exceeds range of unsigned int."))
	}
	return int32(uint32(v))
}

// ParseUnsignedLong is Long.parseUnsignedLong(String).
func ParseUnsignedLong(s string) int64 {
	if s == NullString {
		panic(NewNumberFormatException("Cannot parse null string"))
	}
	if s == "" {
		panic(numberFormat(s, 10))
	}
	if s[0] == '-' {
		panic(NewNumberFormatException("Illegal leading minus sign on unsigned string " + s + "."))
	}
	if len(s) <= 18 {
		return parseSigned(s, 10, math.MinInt64)
	}
	digits := strings.TrimPrefix(s, "+")
	v, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			panic(NewNumberFormatException("String value " + s + " exceeds range of unsigned long."))
		}
		panic(numberFormat(s, 10))
	}
	return int64(v)
}

// DoubleToHexString is Double.toHexString.
func DoubleToHexString(d float64) string {
	switch {
	case d != d:
		return "NaN"
	case math.IsInf(d, 1):
		return "Infinity"
	case math.IsInf(d, -1):
		return "-Infinity"
	}
	b := math.Float64bits(d)
	sign := ""
	if b>>63 != 0 {
		sign = "-"
	}
	exp := int((b >> 52) & 0x7ff)
	frac := b & (1<<52 - 1)
	if exp == 0 && frac == 0 {
		return sign + "0x0.0p0"
	}
	hex := strings.TrimRight(strconv.FormatUint(frac|1<<52, 16)[1:], "0")
	if hex == "" {
		hex = "0"
	}
	if exp == 0 {
		return sign + "0x0." + hex + "p-1022"
	}
	return sign + "0x1." + hex + "p" + strconv.Itoa(exp-1023)
}

// FloatValueOf is Float.valueOf(String).
func FloatValueOf(s string) *float32 { return BoxFloat(ParseFloat(s)) }

// CharacterGetType is Character.getType: the general category as the
// JDK numbers it.
func CharacterGetType(cp int32) int32 {
	r := rune(cp)
	if r >= 0xD800 && r <= 0xDFFF {
		return 19
	}
	for _, c := range []struct {
		t *unicode.RangeTable
		n int32
	}{
		{unicode.Lu, 1}, {unicode.Ll, 2}, {unicode.Lt, 3}, {unicode.Lm, 4}, {unicode.Lo, 5},
		{unicode.Mn, 6}, {unicode.Me, 7}, {unicode.Mc, 8}, {unicode.Nd, 9}, {unicode.Nl, 10}, {unicode.No, 11},
		{unicode.Zs, 12}, {unicode.Zl, 13}, {unicode.Zp, 14}, {unicode.Cc, 15}, {unicode.Cf, 16}, {unicode.Co, 18},
		{unicode.Pd, 20}, {unicode.Ps, 21}, {unicode.Pe, 22}, {unicode.Pc, 23}, {unicode.Po, 24},
		{unicode.Sm, 25}, {unicode.Sc, 26}, {unicode.Sk, 27}, {unicode.So, 28}, {unicode.Pi, 29}, {unicode.Pf, 30},
	} {
		if unicode.Is(c.t, r) {
			return c.n
		}
	}
	return 0
}

func CharacterIsDefined(cp int32) bool       { return CharacterGetType(cp) != 0 }
func CharacterIsTitleCase(cp int32) bool     { return unicode.Is(unicode.Lt, rune(cp)) }
func CharacterIsSurrogate(c uint16) bool     { return c >= 0xD800 && c <= 0xDFFF }
func CharacterIsISOControl(cp int32) bool    { return cp <= 0x9F && (cp >= 0x7F || cp>>5 == 0) && cp >= 0 }
func CharacterCharCount(cp int32) int32      { return 1 + boolInt(cp >= 0x10000) }
func CharacterIsHighSurrogate(c uint16) bool { return c >= 0xD800 && c <= 0xDBFF }
func CharacterIsLowSurrogate(c uint16) bool  { return c >= 0xDC00 && c <= 0xDFFF }

func boolInt(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// CharacterIsJavaIdentifierStart is Character.isJavaIdentifierStart.
func CharacterIsJavaIdentifierStart(cp int32) bool {
	r := rune(cp)
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Sc, r) || unicode.Is(unicode.Pc, r)
}

// CharacterIsJavaIdentifierPart is Character.isJavaIdentifierPart.
func CharacterIsJavaIdentifierPart(cp int32) bool {
	r := rune(cp)
	return CharacterIsJavaIdentifierStart(cp) || unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) ||
		r >= 0 && r <= 8 || r >= 0xE && r <= 0x1B || r >= 0x7F && r <= 0x9F || unicode.Is(unicode.Cf, r)
}

// CharacterToChars is Character.toChars(int).
func CharacterToChars(cp int32) []uint16 {
	if cp < 0 || cp > 0x10FFFF {
		panic(NewIllegalArgumentException("Not a valid Unicode code point: 0x" + StringToUpperCase(IntToHexString(cp))))
	}
	return units(fromCodePoint(cp))
}

// StringLines is String.lines(): the lines, without their
// terminators.
func StringLines(s string) *Stream {
	var out []any
	for len(s) > 0 {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			out = append(out, canonical(s))
			break
		}
		out = append(out, canonical(s[:i]))
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			i++
		}
		s = s[i+1:]
	}
	return streamOfSlice(out)
}

// StringStripIndent is String.stripIndent().
func StringStripIndent(s string) string {
	if s == "" {
		return s
	}
	last := s[len(s)-1]
	optOut := last == '\n' || last == '\r'
	var lines []string
	for rest := s; ; {
		i := strings.IndexAny(rest, "\r\n")
		if i < 0 {
			lines = append(lines, rest)
			break
		}
		lines = append(lines, rest[:i])
		if rest[i] == '\r' && i+1 < len(rest) && rest[i+1] == '\n' {
			i++
		}
		rest = rest[i+1:]
		if rest == "" {
			// The line after a final terminator is empty and counts.
			lines = append(lines, "")
			break
		}
	}
	indentOf := func(l string) int {
		n := 0
		for _, r := range l {
			if !IsWhitespaceCodePoint(r) {
				break
			}
			n += len(string(r))
		}
		return n
	}
	outdent := math.MaxInt
	for i, l := range lines {
		blank := strings.TrimFunc(l, IsWhitespaceCodePoint) == ""
		if blank && i != len(lines)-1 {
			continue
		}
		if n := indentOf(l); n < outdent {
			outdent = n
		}
	}
	if outdent == math.MaxInt {
		outdent = 0
	}
	if optOut {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		if len(l) >= outdent {
			l = l[outdent:]
		} else {
			l = ""
		}
		lines[i] = strings.TrimRightFunc(l, IsWhitespaceCodePoint)
	}
	out := strings.Join(lines, "\n")
	if optOut {
		out += "\n"
	}
	return canonical(out)
}

// StringTranslateEscapes is String.translateEscapes().
func StringTranslateEscapes(s string) string {
	if strings.IndexByte(s, '\\') < 0 {
		return s
	}
	in := units(s)
	out := make([]uint16, 0, len(in))
	for i := 0; i < len(in); i++ {
		c := in[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(in) {
			panic(NewIllegalArgumentException("Invalid escape sequence: \\%c \\\\u%04X"))
		}
		c = in[i]
		switch c {
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 's':
			out = append(out, ' ')
		case 't':
			out = append(out, '\t')
		case '\'', '"', '\\':
			out = append(out, c)
		case '0', '1', '2', '3', '4', '5', '6', '7':
			limit := 2
			if c > '3' {
				limit = 1
			}
			code := c - '0'
			for n := 0; n < limit && i+1 < len(in) && in[i+1] >= '0' && in[i+1] <= '7'; n++ {
				i++
				code = code<<3 | (in[i] - '0')
			}
			out = append(out, code)
		case '\n':
		case '\r':
			if i+1 < len(in) && in[i+1] == '\n' {
				i++
			}
		default:
			hex := StringToUpperCase(IntToHexString(int32(c)))
			for len(hex) < 4 {
				hex = "0" + hex
			}
			panic(NewIllegalArgumentException("Invalid escape sequence: \\" + CharToString(c) + " \\\\u" + hex))
		}
	}
	return fromUnits(out)
}

// MathCeilDiv is Math.ceilDiv(int, int).
func MathCeilDiv(x, y int32) int32 {
	if y == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	q := int32(int64(x) / int64(y))
	if (x^y) >= 0 && q*y != x {
		return q + 1
	}
	return q
}

// MathCeilDivLong is Math.ceilDiv(long, long).
func MathCeilDivLong(x, y int64) int64 {
	if y == 0 {
		panic(NewArithmeticException("/ by zero"))
	}
	if x == math.MinInt64 && y == -1 {
		return x
	}
	q := x / y
	if (x^y) >= 0 && q*y != x {
		return q + 1
	}
	return q
}

// MathToDegrees is Math.toDegrees.
func MathToDegrees(r float64) float64 { return r * (180 / math.Pi) }

// MathToRadians is Math.toRadians.
func MathToRadians(d float64) float64 { return d * (math.Pi / 180) }

// MathAbsExact is Math.absExact(int).
func MathAbsExact(a int32) int32 {
	if a == math.MinInt32 {
		panic(NewArithmeticException("Overflow to represent absolute value of Integer.MIN_VALUE"))
	}
	return MathAbsInt(a)
}

// MathAbsExactLong is Math.absExact(long).
func MathAbsExactLong(a int64) int64 {
	if a == math.MinInt64 {
		panic(NewArithmeticException("Overflow to represent absolute value of Long.MIN_VALUE"))
	}
	return MathAbsLong(a)
}

// MathMultiplyHigh is Math.multiplyHigh.
func MathMultiplyHigh(x, y int64) int64 {
	hi, _ := bits.Mul64(uint64(x), uint64(y))
	h := int64(hi)
	if x < 0 {
		h -= y
	}
	if y < 0 {
		h -= x
	}
	return h
}

// MathUlp is Math.ulp(double).
func MathUlp(d float64) float64 {
	if math.IsNaN(d) {
		return d
	}
	if math.IsInf(d, 0) {
		return math.Inf(1)
	}
	d = math.Abs(d)
	return math.Nextafter(d, math.Inf(1)) - d
}

// MathGetExponent is Math.getExponent(double).
func MathGetExponent(d float64) int32 {
	return int32((math.Float64bits(d)>>52)&0x7ff) - 1023
}

func MathClampInt(v int64, lo, hi int32) int32 {
	if lo > hi {
		panic(NewIllegalArgumentException(IntToString(lo) + " > " + IntToString(hi)))
	}
	return int32(min(int64(hi), max(v, int64(lo))))
}

func MathClampLong(v, lo, hi int64) int64 {
	if lo > hi {
		panic(NewIllegalArgumentException(LongToString(lo) + " > " + LongToString(hi)))
	}
	return min(hi, max(v, lo))
}

func MathClampDouble(v, lo, hi float64) float64 {
	if !(lo <= hi) {
		panic(NewIllegalArgumentException(DoubleToString(lo) + " > " + DoubleToString(hi)))
	}
	return MathMin(hi, MathMax(v, lo))
}
