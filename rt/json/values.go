// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
)

// Decimal is java.math.BigDecimal as data: an unscaled value and a
// scale, which is all Jackson reads or writes of one.
type Decimal struct {
	Unscaled *big.Int
	Scale    int32
}

// ParseDecimal is new BigDecimal(String): an optional sign, digits with
// an optional point, an optional exponent. It reports false where the
// constructor throws NumberFormatException.
func ParseDecimal(s string) (Decimal, bool) {
	i := 0
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var digits []byte
	scale := int64(0)
	seenPoint := false
	seenDigit := false
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
			seenDigit = true
			if seenPoint {
				scale++
			}
		case c == '.' && !seenPoint:
			seenPoint = true
		default:
			goto exponent
		}
	}
exponent:
	if !seenDigit {
		return Decimal{}, false
	}
	if i < len(s) {
		if s[i] != 'e' && s[i] != 'E' {
			return Decimal{}, false
		}
		i++
		expNeg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			expNeg = s[i] == '-'
			i++
		}
		if i >= len(s) || len(s)-i > 10 {
			return Decimal{}, false
		}
		exp := int64(0)
		for ; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return Decimal{}, false
			}
			exp = exp*10 + int64(s[i]-'0')
		}
		if expNeg {
			exp = -exp
		}
		scale -= exp
	}
	if scale > math.MaxInt32 || scale < math.MinInt32 {
		return Decimal{}, false
	}
	u, _ := new(big.Int).SetString(string(digits), 10)
	if neg {
		u.Neg(u)
	}
	return Decimal{Unscaled: u, Scale: int32(scale)}, true
}

// String is BigDecimal.toString: scientific notation when the scale is
// negative or the adjusted exponent is below -6.
func (d Decimal) String() string {
	coeff := new(big.Int).Abs(d.Unscaled).String()
	sign := ""
	if d.Unscaled.Sign() < 0 {
		sign = "-"
	}
	if d.Scale == 0 {
		return sign + coeff
	}
	adjusted := -int64(d.Scale) + int64(len(coeff)-1)
	if d.Scale > 0 && adjusted >= -6 {
		pad := int64(len(coeff)) - int64(d.Scale)
		if pad > 0 {
			return sign + coeff[:pad] + "." + coeff[pad:]
		}
		return sign + "0." + strings.Repeat("0", int(-pad)) + coeff
	}
	var b strings.Builder
	b.WriteString(sign)
	b.WriteByte(coeff[0])
	if len(coeff) > 1 {
		b.WriteByte('.')
		b.WriteString(coeff[1:])
	}
	if adjusted != 0 {
		b.WriteByte('E')
		if adjusted > 0 {
			b.WriteByte('+')
		}
		b.WriteString(strconv.FormatInt(adjusted, 10))
	}
	return b.String()
}

// PlainString is BigDecimal.toPlainString.
func (d Decimal) PlainString() string {
	coeff := new(big.Int).Abs(d.Unscaled).String()
	sign := ""
	if d.Unscaled.Sign() < 0 {
		sign = "-"
	}
	switch {
	case d.Scale == 0:
		return sign + coeff
	case d.Scale < 0:
		if d.Unscaled.Sign() == 0 {
			return "0"
		}
		return sign + coeff + strings.Repeat("0", int(-int64(d.Scale)))
	}
	pad := int64(len(coeff)) - int64(d.Scale)
	if pad > 0 {
		return sign + coeff[:pad] + "." + coeff[pad:]
	}
	return sign + "0." + strings.Repeat("0", int(-pad)) + coeff
}

// BigInt is BigDecimal.toBigInteger: the integral part, truncated.
func (d Decimal) BigInt() *big.Int {
	switch {
	case d.Scale == 0:
		return new(big.Int).Set(d.Unscaled)
	case d.Scale < 0:
		p := new(big.Int).Exp(big.NewInt(10), big.NewInt(-int64(d.Scale)), nil)
		return p.Mul(p, d.Unscaled)
	}
	// A scale far beyond the number of digits is zero without computing 10^scale.
	if int64(d.Scale) > int64(len(d.Unscaled.String()))+1 {
		return new(big.Int)
	}
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale)), nil)
	return new(big.Int).Quo(d.Unscaled, p)
}

// Cmp compares two decimals numerically (BigDecimal.compareTo).
func (d Decimal) Cmp(o Decimal) int {
	a, b := new(big.Int).Set(d.Unscaled), new(big.Int).Set(o.Unscaled)
	switch {
	case d.Scale < o.Scale:
		a.Mul(a, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(o.Scale)-int64(d.Scale)), nil))
	case d.Scale > o.Scale:
		b.Mul(b, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale)-int64(o.Scale)), nil))
	}
	return a.Cmp(b)
}

// FormatDouble is Double.toString as specified since JDK 19: the
// shortest decimal that rounds to the value, written plainly between
// 10^-3 and 10^7 and in computerised scientific notation outside.
func FormatDouble(f float64) string { return javaFloat(f, 64) }

// FormatFloat is Float.toString.
func FormatFloat(f float32) string { return javaFloat(float64(f), 32) }

func javaFloat(f float64, bits int) string {
	switch {
	case f != f:
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	sign := ""
	if f < 0 {
		sign = "-"
		f = -f
	}
	digits, exp := shortestDigits(f, -1, bits)
	if len(digits) == 1 {
		// When one digit suffices Java picks the closest two-digit
		// decimal instead (4.9E-324, not 5.0E-324).
		digits, exp = shortestDigits(f, 1, bits)
	}
	var b strings.Builder
	b.WriteString(sign)
	switch {
	case exp >= 0 && exp < 7:
		if len(digits) <= exp+1 {
			b.WriteString(digits)
			b.WriteString(strings.Repeat("0", exp+1-len(digits)))
			b.WriteString(".0")
		} else {
			b.WriteString(digits[:exp+1])
			b.WriteByte('.')
			b.WriteString(digits[exp+1:])
		}
	case exp < 0 && exp >= -3:
		b.WriteString("0.")
		b.WriteString(strings.Repeat("0", -exp-1))
		b.WriteString(digits)
	default:
		b.WriteByte(digits[0])
		b.WriteByte('.')
		if len(digits) > 1 {
			b.WriteString(digits[1:])
		} else {
			b.WriteByte('0')
		}
		b.WriteByte('E')
		b.WriteString(strconv.Itoa(exp))
	}
	return b.String()
}

// shortestDigits returns the significant digits of f (trailing zeros
// removed) and the decimal exponent of the first one.
func shortestDigits(f float64, prec, bits int) (string, int) {
	s := strconv.FormatFloat(f, 'e', prec, bits)
	mant, e, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(e)
	digits := strings.Replace(mant, ".", "", 1)
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		digits = "0"
	}
	return digits, exp
}

// ParseJavaDouble is Double.parseDouble (Float.parseFloat for bits 32).
func ParseJavaDouble(s string, bits int) (float64, bool) { return parseJavaDouble(s, bits) }

// parseJavaDouble is Double.parseDouble (and Float.parseFloat for
// bits == 32): Java's FloatingPointLiteral grammar with white space
// trimmed, an optional f, F, d or D suffix and hexadecimal forms.
func parseJavaDouble(s string, bits int) (float64, bool) {
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	if s == "" {
		return 0, false
	}
	body := s
	sign := ""
	if body[0] == '+' || body[0] == '-' {
		sign = body[:1]
		body = body[1:]
	}
	switch body {
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		if sign == "-" {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case "":
		return 0, false
	}
	if last := body[len(body)-1]; last == 'f' || last == 'F' || last == 'd' || last == 'D' {
		// In a hexadecimal literal d and f are digits unless they follow the exponent.
		if !isHexLiteral(body) || strings.ContainsAny(body, "pP") {
			body = body[:len(body)-1]
		}
	}
	if isHexLiteral(body) {
		if !validHexFloat(body[2:]) {
			return 0, false
		}
	} else if !validDecimalFloat(body) {
		return 0, false
	}
	f, err := strconv.ParseFloat(sign+body, bits)
	if err != nil && !math.IsInf(f, 0) && f != 0 {
		return 0, false
	}
	return f, true
}

func isHexLiteral(s string) bool {
	return len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X')
}

func validDecimalFloat(s string) bool {
	i, n := 0, 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		n++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			n++
		}
	}
	if n == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		e := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			e++
		}
		if e == 0 {
			return false
		}
	}
	return i == len(s)
}

func validHexFloat(s string) bool {
	isHex := func(c byte) bool {
		return (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'f')
	}
	i, n := 0, 0
	for i < len(s) && isHex(s[i]) {
		i++
		n++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && isHex(s[i]) {
			i++
			n++
		}
	}
	if n == 0 || i >= len(s) || (s[i] != 'p' && s[i] != 'P') {
		return false
	}
	i++
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	e := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		e++
	}
	return e > 0 && i == len(s)
}

// parseJavaInt is Integer.parseInt / Long.parseLong restricted to ASCII
// digits: an optional sign and at least one digit.
func parseJavaInt(s string, bits int) (int64, bool) {
	if s == "" {
		return 0, false
	}
	body := s
	if body[0] == '+' || body[0] == '-' {
		body = body[1:]
	}
	if body == "" {
		return 0, false
	}
	ascii := true
	for i := 0; i < len(body); i++ {
		if body[i] < '0' || body[i] > '9' {
			ascii = false
			break
		}
	}
	if !ascii {
		// Character.digit accepts the decimal digits of every script.
		var b strings.Builder
		b.WriteString(s[:len(s)-len(body)])
		for _, r := range body {
			d := javaDigit(r)
			if d < 0 {
				return 0, false
			}
			b.WriteByte(byte('0' + d))
		}
		s = b.String()
	}
	v, err := strconv.ParseInt(s, 10, bits)
	if err != nil {
		return 0, false
	}
	return v, true
}

// javaDigit is Character.digit(c, 10): the value of a decimal digit of
// any script, or -1.
func javaDigit(r rune) int {
	if r >= '0' && r <= '9' {
		return int(r - '0')
	}
	// Java reads a String as UTF-16 units: a digit outside the Basic
	// Multilingual Plane is two surrogates, and neither is a digit.
	if r < 0x80 || r > 0xFFFF || !unicode.IsDigit(r) {
		return -1
	}
	// The Nd characters come in runs of ten, zero first.
	for _, rg := range unicode.Nd.R16 {
		if rune(rg.Lo) <= r && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) % 10
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if rune(rg.Lo) <= r && r <= rune(rg.Hi) {
			return int(r-rune(rg.Lo)) % 10
		}
	}
	return -1
}
