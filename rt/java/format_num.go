// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
)

// Numbers for java.util.Formatter: %d %o %x of the integral types and
// BigInteger, %e %f %g %a of float, double and BigDecimal. Written from the
// Javadoc of Formatter and Double.toString and from measurements of JDK 21
// (see the header of format.go): a value prints from the decimal digits
// Double.toString gives it (the shortest that read back as the value, two
// digits when one would do), rounded half up at the precision, with zeros
// added where the digits run out.

// putNumber appends a number: the sign (or the parentheses of the '(' flag),
// the prefix ("0x"), zeros or spaces to the width, and the body (digits with
// their separators and exponent).
func (st *fstate) putNumber(sp *fspec, neg bool, prefix string, body []byte) {
	st.putNumberFill(sp, neg, prefix, body, 0, 0)
}

// putNumberFill is putNumber where fill zeros go into the body at fillAt.
// Zeros that pad to the width are counted without them (hexadecimal
// floating point pads before it adds the zeros a precision asks for); spaces
// count the whole.
func (st *fstate) putNumberFill(sp *fspec, neg bool, prefix string, body []byte, fillAt, fill int) {
	b := *st.bp
	var lead, trail byte
	switch {
	case neg && sp.flags&ffParen != 0:
		lead, trail = '(', ')'
	case neg:
		lead = '-'
	case sp.flags&ffPlus != 0:
		lead = '+'
	case sp.flags&ffSpace != 0:
		lead = ' '
	}
	n := len(prefix) + len(body)
	if lead != 0 {
		n++
	}
	if trail != 0 {
		n++
	}
	if sp.flags&ffZero == 0 {
		n += fill
	}
	pad := 0
	if sp.width >= 0 && int(sp.width) > n {
		pad = int(sp.width) - n
		checkFormatSize(len(b), n, pad+fill, sp.flags&ffLeft != 0)
	}
	if pad > 0 && sp.flags&(ffLeft|ffZero) == 0 {
		b = appendSpaces(b, pad)
	}
	if lead != 0 {
		b = append(b, lead)
	}
	b = append(b, prefix...)
	if pad > 0 && sp.flags&ffZero != 0 {
		for i := 0; i < pad; i++ {
			b = append(b, '0')
		}
	}
	b = append(b, body[:fillAt]...)
	for i := 0; i < fill; i++ {
		b = append(b, '0')
	}
	b = append(b, body[fillAt:]...)
	if trail != 0 {
		b = append(b, trail)
	}
	if pad > 0 && sp.flags&ffLeft != 0 {
		b = appendSpaces(b, pad)
	}
	*st.bp = b
}

// group inserts ',' between groups of three of the digits at the start of
// b (the integer part), and returns the result.
func groupDigits(dst, digits []byte) []byte {
	n := len(digits)
	for i, c := range digits {
		if i > 0 && (n-i)%3 == 0 {
			dst = append(dst, ',')
		}
		dst = append(dst, c)
	}
	return dst
}

func fmtUpperASCII(b []byte) {
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
}

// Integers.

func (st *fstate) printInteger(sp *fspec, arg any) {
	var u uint64
	var neg bool
	var bitsN uint
	switch v := arg.(type) {
	case nil:
		st.text(sp, "null")
		return
	case *int8:
		u, neg, bitsN = signedMagnitude(int64(*v)), *v < 0, 8
	case *int16:
		u, neg, bitsN = signedMagnitude(int64(*v)), *v < 0, 16
	case *int32:
		u, neg, bitsN = signedMagnitude(int64(*v)), *v < 0, 32
	case *int64:
		u, neg, bitsN = signedMagnitude(*v), *v < 0, 64
	case *BigInteger:
		st.printBigInteger(sp, v)
		return
	default:
		panic(sp.badArgument(arg))
	}
	if sp.conv != 'd' {
		if bad := sp.flags & (ffPlus | ffSpace | ffGroup | ffParen); bad != 0 {
			panic(sp.flagMismatch(bad))
		}
		// An unsigned reading of the value's own width.
		var v int64
		if neg {
			v = -int64(u)
			if u == 1<<63 {
				v = math.MinInt64
			}
		} else {
			v = int64(u)
		}
		u = uint64(v)
		if bitsN < 64 {
			u &= 1<<bitsN - 1
		}
		neg = false
	}
	var tmp [72]byte
	var digits []byte
	prefix := ""
	switch sp.conv {
	case 'd':
		digits = strconv.AppendUint(tmp[:0], u, 10)
		if sp.flags&ffGroup != 0 {
			var g [96]byte
			digits = groupDigits(g[:0], digits)
			st.putNumber(sp, neg, "", digits)
			return
		}
	case 'o':
		digits = strconv.AppendUint(tmp[:0], u, 8)
		if sp.flags&ffAlt != 0 {
			prefix = "0"
		}
	case 'x':
		digits = strconv.AppendUint(tmp[:0], u, 16)
		if sp.flags&ffAlt != 0 {
			prefix = "0x"
		}
		if sp.upper {
			fmtUpperASCII(digits)
			if prefix != "" {
				prefix = "0X"
			}
		}
	}
	st.putNumber(sp, neg, prefix, digits)
}

// signedMagnitude is |v| as an unsigned number.
func signedMagnitude(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

func (st *fstate) printBigInteger(sp *fspec, v *BigInteger) {
	neg := v.v.Sign() < 0
	var mag big.Int
	mag.Abs(v.v)
	base := 10
	prefix := ""
	switch sp.conv {
	case 'o':
		base = 8
		if sp.flags&ffAlt != 0 {
			prefix = "0"
		}
	case 'x':
		base = 16
		if sp.flags&ffAlt != 0 {
			prefix = "0x"
		}
	}
	if sp.conv != 'd' && sp.flags&ffGroup != 0 {
		panic(sp.flagMismatch(ffGroup))
	}
	digits := []byte(mag.Text(base))
	if sp.conv == 'x' && sp.upper {
		fmtUpperASCII(digits)
		if prefix != "" {
			prefix = "0X"
		}
	}
	if sp.conv == 'd' && sp.flags&ffGroup != 0 {
		digits = groupDigits(make([]byte, 0, len(digits)+len(digits)/3), digits)
	}
	st.putNumber(sp, neg, prefix, digits)
}

// Floating point.

func (st *fstate) printFloat(sp *fspec, arg any) {
	switch v := arg.(type) {
	case nil:
		st.text(sp, "null")
	case *float64:
		st.printDouble(sp, *v)
	case *float32:
		st.printDouble(sp, float64(*v))
	case *BigDecimal:
		if sp.conv == 'a' {
			panic(sp.badArgument(arg))
		}
		st.printBigDecimal(sp, v)
	default:
		panic(sp.badArgument(arg))
	}
}

// A decimal is a value as digits: d[0].d[1:] × 10^e, with no digit zero
// before the first unless the value is zero (digits "0", e 0).
type decimal struct {
	d []byte
	e int
}

// fpDigits is the decimal Double.toString gives |v|: the shortest digits
// that read back as v, or, where one digit would do, the closest two-digit
// decimal that reads back as v. (That differs from the one digit only for a
// subnormal, whose neighbours are so far apart that a second digit is
// not within a rounding error of the first.)
func fpDigits(v float64, buf []byte) decimal {
	if v == 0 {
		return decimal{append(buf, '0'), 0}
	}
	s := strconv.AppendFloat(buf[:0], v, 'e', -1, 64)
	if v < 0x1p-1022 && len(s) > 1 && s[1] == 'e' {
		var t [24]byte
		two := strconv.AppendFloat(t[:0], v, 'e', 1, 64)
		if w, err := strconv.ParseFloat(string(two), 64); err == nil && w == v {
			s = append(s[:0], two...)
		}
	}
	d := decimal{d: s[:0]}
	i := 0
	for ; i < len(s) && s[i] != 'e'; i++ {
		if s[i] != '.' {
			d.d = append(d.d, s[i])
		}
	}
	d.e, _ = strconv.Atoi(string(s[i+1:]))
	return d
}

// round rounds the decimal half up, keeping keep digits. keep may be
// zero (the first digit decides whether the result is 1 in the next place
// up) or negative (the result is zero).
func (x *decimal) round(keep int) {
	if keep >= len(x.d) {
		return
	}
	if keep < 0 || (len(x.d) == 1 && x.d[0] == '0') {
		x.d, x.e = x.d[:1], 0
		x.d[0] = '0'
		return
	}
	up := x.d[keep] >= '5'
	x.d = x.d[:keep]
	if keep == 0 {
		if up {
			x.d = append(x.d, '1')
			x.e++
		} else {
			x.d = append(x.d, '0')
			x.e = 0
		}
		return
	}
	if !up {
		return
	}
	i := keep - 1
	for ; i >= 0; i-- {
		if x.d[i] == '9' {
			x.d[i] = '0'
			continue
		}
		x.d[i]++
		break
	}
	if i < 0 {
		x.d[0] = '1'
		for j := 1; j < len(x.d); j++ {
			x.d[j] = '0'
		}
		x.d = append(x.d, '0')[:keep]
		x.e++
	}
}

func (x *decimal) digit(i int) byte {
	if i < 0 || i >= len(x.d) {
		return '0'
	}
	return x.d[i]
}

// fixed writes the decimal with prec digits after the point: the integer
// part (grouped when asked) and the fraction.
func (x *decimal) fixed(dst []byte, prec int, group, point bool) []byte {
	var ip [48]byte
	ints := ip[:0]
	if x.e >= 0 && !(len(x.d) == 1 && x.d[0] == '0') {
		for i := 0; i <= x.e; i++ {
			ints = append(ints, x.digit(i))
		}
	} else {
		ints = append(ints, '0')
	}
	if group {
		dst = groupDigits(dst, ints)
	} else {
		dst = append(dst, ints...)
	}
	if prec > 0 || point {
		dst = append(dst, '.')
	}
	for j := 1; j <= prec; j++ {
		dst = append(dst, x.digit(x.e+j))
	}
	return dst
}

// scientific writes d.ddd e±xx with prec digits after the point.
func (x *decimal) scientific(dst []byte, prec int, point, upper, short bool) []byte {
	dst = append(dst, x.digit(0))
	if prec > 0 || point {
		dst = append(dst, '.')
	}
	for j := 1; j <= prec; j++ {
		dst = append(dst, x.digit(j))
	}
	if upper {
		dst = append(dst, 'E')
	} else {
		dst = append(dst, 'e')
	}
	e := x.e
	if e < 0 {
		dst = append(dst, '-')
		e = -e
	} else {
		dst = append(dst, '+')
	}
	if e < 10 && !short {
		dst = append(dst, '0')
	}
	return strconv.AppendInt(dst, int64(e), 10)
}

// What %g does with a zero: BigDecimal.ZERO is fixed like a zero double,
// but another zero BigDecimal (0.00) is below 10^-4 and so scientific.
const (
	zeroNone = iota
	zeroFixed
	zeroSci
)

// layout formats x for conversion e, f or g into dst.
func (sp *fspec) layout(dst []byte, x *decimal, zero int, big bool) []byte {
	prec := 6
	if sp.prec >= 0 {
		prec = int(sp.prec)
	}
	point := sp.flags&ffAlt != 0
	group := sp.flags&ffGroup != 0
	switch sp.conv {
	case 'e':
		x.round(prec + 1)
		// A quirk of the JVM's BigDecimal: an exponent of 9 on a
		// mantissa of ten digits with no scale (1234567891 as %.9e) is
		// printed with one digit, e+9.
		return x.scientific(dst, prec, point, sp.upper, big && x.e == 9 && len(x.d) == 10)
	case 'f':
		x.round(x.e + 1 + prec)
		return x.fixed(dst, prec, group, point)
	}
	if prec == 0 {
		prec = 1
	}
	x.round(prec)
	if zero == zeroFixed || zero == zeroNone && x.e >= -4 && x.e < prec {
		return x.fixed(dst, prec-1-x.e, group, false)
	}
	return x.scientific(dst, prec-1, false, sp.upper, false)
}

func (st *fstate) printDouble(sp *fspec, v float64) {
	neg := math.Signbit(v)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		s := "NaN"
		if math.IsInf(v, 0) {
			s = "Infinity"
			switch {
			case neg && sp.flags&ffParen != 0:
				s = "(Infinity)"
			case neg:
				s = "-Infinity"
			case sp.flags&ffPlus != 0:
				s = "+Infinity"
			case sp.flags&ffSpace != 0:
				s = " Infinity"
			}
		}
		if sp.upper {
			s = StringToUpperCase(s)
		}
		st.justify(sp, s)
		return
	}
	if sp.conv == 'a' {
		var tmp [40]byte
		prefix, body, at, fill := hexFloat(tmp[:0], math.Abs(v), int(sp.prec), sp.upper)
		st.putNumberFill(sp, neg, prefix, body, at, fill)
		return
	}
	var dbuf [32]byte
	x := fpDigits(math.Abs(v), dbuf[:0])
	var out [64]byte
	zero := zeroNone
	if v == 0 {
		zero = zeroFixed
	}
	body := sp.layout(out[:0], &x, zero, false)
	st.putNumber(sp, neg, "", body)
}

// hexFloat is the %a form of a finite non-negative double: the prefix
// ("0x") and the digits and exponent. A precision rounds the significand
// half to even and normalises a subnormal; none gives every digit but
// trailing zeros.
func hexFloat(dst []byte, v float64, prec int, upper bool) (prefix string, body []byte, fillAt, fill int) {
	const hexd = "0123456789abcdef"
	b := math.Float64bits(v)
	exp := int(b>>52) & 0x7ff
	frac := b & (1<<52 - 1)
	lead := uint64(1)
	e := exp - 1023
	if exp == 0 {
		lead, e = 0, -1022
		if frac == 0 {
			e = 0
		}
	}
	if prec == 0 {
		prec = 1
	}
	if prec > 0 && prec < 13 && exp == 0 && frac != 0 {
		// A subnormal normalises before rounding.
		l := bits.Len64(frac)
		frac = (frac << (53 - uint(l))) & (1<<52 - 1)
		lead, e = 1, -1074+l-1
	}
	n := 13
	if prec > 0 && prec < 13 {
		shift := uint(52 - 4*prec)
		q := frac >> shift
		rem := frac & (1<<shift - 1)
		half := uint64(1) << (shift - 1)
		if rem > half || rem == half && q&1 == 1 {
			q++
		}
		if q == 1<<(4*uint(prec)) {
			q = 0
			lead++
			if lead == 2 {
				lead = 1
				e++
			}
		}
		frac, n = q, prec
	} else if prec < 0 {
		for n > 1 && frac&0xf == 0 {
			frac >>= 4
			n--
		}
	}
	dst = append(dst, '0'+byte(lead), '.')
	for i := n - 1; i >= 0; i-- {
		dst = append(dst, hexd[frac>>(4*uint(i))&0xf])
	}
	// Digits a precision asks for beyond these are zeros, added last.
	for n > 1 && dst[len(dst)-1] == '0' && prec > 0 {
		dst = dst[:len(dst)-1]
		n--
	}
	fillAt = len(dst)
	if n < prec {
		fill = prec - n
	}
	dst = append(dst, 'p')
	dst = strconv.AppendInt(dst, int64(e), 10)
	prefix = "0x"
	if upper {
		fmtUpperASCII(dst)
		prefix = "0X"
	}
	return prefix, dst, fillAt, fill
}

// BigDecimal.

func (st *fstate) printBigDecimal(sp *fspec, v *BigDecimal) {
	neg := v.unscaled.Sign() < 0
	var mag big.Int
	mag.Abs(v.unscaled)
	var x decimal
	zero := zeroNone
	if mag.Sign() == 0 {
		x.d = []byte{'0'}
		zero = zeroSci
		if v.scale == 0 {
			zero = zeroFixed
		}
	} else {
		x.d = []byte(mag.Text(10))
	}
	x.e = len(x.d) - 1 - int(v.scale)
	var out [64]byte
	body := sp.layout(out[:0], &x, zero, true)
	st.putNumber(sp, neg, "", body)
}
