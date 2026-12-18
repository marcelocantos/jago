// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"math/bits"
	"sync/atomic"
)

// BigDecimal's rounding, scale and precision, written clean-room
// (🎯T36, D-bigdecimal).
//
// Sources: the public Javadoc of java.math.BigDecimal, MathContext and
// RoundingMode (what each operation returns, its preferred scale, the
// rounding modes and the exceptions); the General Decimal Arithmetic
// specification (Cowlishaw, IBM), whose rounding algorithms and ideal
// exponents the class follows; textbook division with remainder; and the
// observable behaviour of JDK 21, read by running it through the
// differential generators (testdata/gen/bignum, bignumb). Not opened: any
// OpenJDK source (lib/src.zip or any file, local or online), any GPL fork,
// Apache Harmony, and the bodies of the earlier version of these functions
// (divide, round, setScale, stripTrailingZeros, remainder, the scale
// checks), which were derived from the JDK's source. While the functions
// were being cut out of bigdecimal.go the author saw the six-line body of
// the old checkScale once, by accident of a line range; what it does
// (a scale outside an int is an ArithmeticException unless the value is
// zero) was measured again on the JVM before it was used.
//
// The layout: bigdecimal_round.go has the digit counts, one rounding
// division that every mode goes through, and setScale, round and
// stripTrailingZeros; bigdecimal_div.go has the divisions and the
// operations with a MathContext; bigdecimal_sqrt.go has sqrt.

// A BigDecimal holds an unscaled big.Int and an int scale; scales are
// computed in int64 and checked before they are stored.

// scaleOverflow and scaleUnderflow are the ArithmeticExceptions of a scale
// that does not fit an int.
func scaleOverflow() Throwable  { return NewArithmeticException("Overflow") }
func scaleUnderflow() Throwable { return NewArithmeticException("Underflow") }

// precisionScale is v as the scale of a result of rounding to a precision.
// Measured on the JVM, such a result reports the opposite exception to
// checkedScale for a scale outside the int range: a scale above it is
// "Overflow", below it "Underflow".
func precisionScale(v int64) int32 {
	if v >= math.MinInt32 && v <= math.MaxInt32 {
		return int32(v)
	}
	if v > 0 {
		panic(scaleOverflow())
	}
	panic(scaleUnderflow())
}

// checkedScale is v as the scale of a result whose unscaled value is zero
// or not. A scale outside the int range is an error, except that a zero
// has no digits to lose and takes the nearest scale.
func checkedScale(v int64, zero bool) int32 {
	if v >= math.MinInt32 && v <= math.MaxInt32 {
		return int32(v)
	}
	if zero {
		if v > 0 {
			return math.MaxInt32
		}
		return math.MinInt32
	}
	// A scale above the int range is a value too small to place, below it a
	// value too large.
	if v > 0 {
		panic(scaleUnderflow())
	}
	panic(scaleOverflow())
}

func (d *BigDecimal) checkScale(v int64) int32 {
	return checkedScale(v, d.unscaled.Sign() == 0)
}

// Powers of ten.

var pow10Small = [20]uint64{
	1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000,
	1000000000, 10000000000, 100000000000, 1000000000000, 10000000000000,
	100000000000000, 1000000000000000, 10000000000000000,
	100000000000000000, 1000000000000000000, 10000000000000000000,
}

var tenCache [1024]atomic.Pointer[big.Int]

// tenTo is 10^n, shared for small n: the caller must not change it.
func tenTo(n int64) *big.Int {
	if n < int64(len(tenCache)) {
		if p := tenCache[n].Load(); p != nil {
			return p
		}
		p := new(big.Int).Exp(bigTen, big.NewInt(n), nil)
		tenCache[n].Store(p)
		return p
	}
	return powTen(n)
}

// maxTenPower is the largest n for which the JVM forms 10^n; above it
// BigInteger.pow throws before it computes (measured: 536870919 computes,
// 536870920 throws).
const maxTenPower = 536870919

// powTen is a fresh 10^n; one too large for a BigInteger is the
// ArithmeticException the JVM throws before it computes.
func powTen(n int64) *big.Int {
	if n > maxTenPower {
		panic(NewArithmeticException("BigInteger would overflow supported range"))
	}
	return new(big.Int).Exp(bigTen, big.NewInt(n), nil)
}

// mulTen is u × 10^n (n ≥ 0), a new value.
func mulTen(u *big.Int, n int64) *big.Int {
	if n == 0 {
		return new(big.Int).Set(u)
	}
	if u.IsInt64() && n < 19 {
		x := u.Int64()
		if x == 0 {
			return new(big.Int)
		}
		p := int64(pow10Small[n])
		if r := x * p; r/p == x && !(x == -1 && p == math.MinInt64) {
			return big.NewInt(r)
		}
	}
	return new(big.Int).Mul(u, tenTo(n))
}

// decimalDigits is the number of decimal digits of |u|, 1 for zero.
func decimalDigits(u *big.Int) int64 {
	if u.IsInt64() || u.IsUint64() {
		var x uint64
		if u.IsInt64() {
			v := u.Int64()
			if v < 0 {
				x = uint64(-v)
			} else {
				x = uint64(v)
			}
		} else {
			x = u.Uint64()
		}
		return digits64(x)
	}
	if u.Sign() < 0 {
		u = new(big.Int).Neg(u)
	}
	// |u| ≥ 2^(bl-1), so it has at least floor((bl-1)·log10 2)+1 digits and
	// at most one more.
	n := int64((u.BitLen()-1)*1233>>12) + 1
	for u.Cmp(tenTo(n)) >= 0 {
		n++
	}
	return n
}

func digits64(x uint64) int64 {
	if x == 0 {
		return 1
	}
	t := int64(bits.Len64(x)*1233) >> 12
	if t < 20 && x >= pow10Small[t] {
		t++
	}
	return t
}

// Rounding.

// roundIncrement says whether the truncated quotient moves one away from
// zero. sign is the sign of the exact quotient (±1), odd whether the
// truncated quotient is odd, half the comparison of twice the remainder
// with the divisor (both magnitudes). The remainder is not zero.
func roundIncrement(mode *RoundingMode, sign int, odd bool, half int) bool {
	switch mode {
	case RoundingModeUp:
		return true
	case RoundingModeDown:
		return false
	case RoundingModeCeiling:
		return sign > 0
	case RoundingModeFloor:
		return sign < 0
	case RoundingModeHalfUp:
		return half >= 0
	case RoundingModeHalfDown:
		return half > 0
	case RoundingModeHalfEven:
		return half > 0 || (half == 0 && odd)
	}
	panic(NewArithmeticException("Rounding necessary"))
}

// quoRound is n/d rounded to an integer by mode (d is not zero) and
// whether the division was exact. An inexact result in UNNECESSARY mode is
// the ArithmeticException "Rounding necessary".
func quoRound(n, d *big.Int, mode *RoundingMode) (*big.Int, bool) {
	if n.IsInt64() && d.IsInt64() {
		a, b := n.Int64(), d.Int64()
		if a != math.MinInt64 && b != math.MinInt64 {
			q, r := a/b, a%b
			if r == 0 {
				return big.NewInt(q), true
			}
			sign := 1
			if (a < 0) != (b < 0) {
				sign = -1
			}
			half := 0
			if r < 0 {
				r = -r
			}
			if b < 0 {
				b = -b
			}
			// 2r cannot overflow: r < b ≤ 2^63-1 and the comparison is
			// done without doubling.
			switch {
			case r > b-r:
				half = 1
			case r < b-r:
				half = -1
			}
			if roundIncrement(mode, sign, q&1 != 0, half) {
				q += int64(sign)
			}
			return big.NewInt(q), false
		}
	}
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Sign() == 0 {
		return q, true
	}
	sign := n.Sign() * d.Sign()
	r.Abs(r)
	half := r.Lsh(r, 1).CmpAbs(d)
	if roundIncrement(mode, sign, q.Bit(0) != 0, half) {
		q.Add(q, big.NewInt(int64(sign)))
	}
	return q, false
}

// dropDigits is u with its last n digits (n > 0) rounded away.
func dropDigits(u *big.Int, n int64, mode *RoundingMode) (*big.Int, bool) {
	if n > decimalDigits(u) {
		// Everything is the remainder, below half of the divisor.
		return quoRoundTiny(u, mode)
	}
	return quoRound(u, tenTo(n), mode)
}

// quoRoundTiny rounds a non-zero u that is smaller than a tenth of the
// divisor: the quotient is 0 or ±1.
func quoRoundTiny(u *big.Int, mode *RoundingMode) (*big.Int, bool) {
	if u.Sign() == 0 {
		return new(big.Int), true
	}
	if roundIncrement(mode, u.Sign(), false, -1) {
		return big.NewInt(int64(u.Sign())), false
	}
	return new(big.Int), false
}

// SetScale.

// setScaleTo is d at newScale: more digits are zeros, fewer are rounded.
func (d *BigDecimal) setScaleTo(newScale int32, mode *RoundingMode) *BigDecimal {
	if newScale == d.scale {
		return d
	}
	if d.unscaled.Sign() == 0 {
		return &BigDecimal{new(big.Int), newScale}
	}
	diff := int64(newScale) - int64(d.scale)
	if diff > 0 {
		return &BigDecimal{mulTen(d.unscaled, scaleGap(diff)), newScale}
	}
	q, _ := dropDigits(d.unscaled, -diff, mode)
	return &BigDecimal{q, newScale}
}

// SetScaleMode is setScale(int, RoundingMode).
func (d *BigDecimal) SetScaleMode(scale int32, mode *RoundingMode) *BigDecimal {
	return d.setScaleTo(scale, nonNullMode(mode))
}

// SetScale is setScale(int): the value must stay exact.
func (d *BigDecimal) SetScale(scale int32) *BigDecimal {
	return d.setScaleTo(scale, RoundingModeUnnecessary)
}

// SetScaleInt is setScale(int, int) with a legacy rounding constant.
func (d *BigDecimal) SetScaleInt(scale, mode int32) *BigDecimal {
	return d.setScaleTo(scale, legacyMode(mode))
}

func nonNullMode(m *RoundingMode) *RoundingMode {
	if m == nil {
		panic(NewNullPointerException(NullString))
	}
	return m
}

// Round.

// roundTo is d rounded to prec significant digits (prec > 0) by mode.
func (d *BigDecimal) roundTo(prec int64, mode *RoundingMode) *BigDecimal {
	n := decimalDigits(d.unscaled)
	if n <= prec {
		return d
	}
	drop := n - prec
	// The new scale is checked before the digits are rounded.
	precisionScale(int64(d.scale) - drop)
	q, _ := quoRound(d.unscaled, tenTo(drop), mode)
	scale := int64(d.scale) - drop
	if decimalDigits(q) > prec {
		// The rounding carried into a new digit: 999 → 1000.
		q.Quo(q, bigTen)
		scale--
	}
	return &BigDecimal{q, precisionScale(scale)}
}

// Round is round(MathContext).
func (d *BigDecimal) Round(mc *MathContext) *BigDecimal {
	if needMC(mc).precision == 0 {
		return d
	}
	return d.roundTo(int64(mc.precision), mc.mode)
}

// StripTrailingZeros is stripTrailingZeros(): zero is 0 at scale 0.
func (d *BigDecimal) StripTrailingZeros() *BigDecimal {
	if d.unscaled.Sign() == 0 {
		return BigDecimalZero
	}
	u, n := stripZeros(d.unscaled, math.MaxInt64)
	if n == 0 {
		return d
	}
	return &BigDecimal{u, checkedScale(int64(d.scale)-n, false)}
}

// stripZeros removes up to max trailing decimal zeros from the non-zero u:
// the stripped value and how many were removed.
func stripZeros(u *big.Int, max int64) (*big.Int, int64) {
	var n int64
	cur := u
	if cur.IsInt64() {
		x := cur.Int64()
		for max-n > 0 && x%10 == 0 {
			x /= 10
			n++
		}
		if n == 0 {
			return u, 0
		}
		return big.NewInt(x), n
	}
	// Strip in chunks of nine zeros, then singly.
	r := new(big.Int)
	q := new(big.Int)
	own := false
	for _, step := range []int64{18, 9, 1} {
		div := tenTo(step)
		for max-n >= step {
			q.QuoRem(cur, div, r)
			if r.Sign() != 0 {
				break
			}
			if !own {
				cur = new(big.Int).Set(q)
				own = true
			} else {
				cur.Set(q)
			}
			n += step
			if cur.IsInt64() {
				break
			}
		}
	}
	if n == 0 {
		return u, 0
	}
	if cur.IsInt64() && max-n > 0 {
		x := cur.Int64()
		for max-n > 0 && x%10 == 0 {
			x /= 10
			n++
		}
		return big.NewInt(x), n
	}
	return cur, n
}

// Magnitude comparison.

// compareMagnitude compares |d| with |o| (-1, 0 or 1) without scaling one
// value by a power of ten larger than the digits they hold.
func (d *BigDecimal) compareMagnitude(o *BigDecimal) int32 {
	ds, os := d.unscaled.Sign(), o.unscaled.Sign()
	if ds == 0 || os == 0 {
		switch {
		case ds == os:
			return 0
		case ds == 0:
			return -1
		}
		return 1
	}
	// The adjusted exponents (digits - scale) say which is larger unless
	// they are equal.
	de := decimalDigits(d.unscaled) - int64(d.scale)
	oe := decimalDigits(o.unscaled) - int64(o.scale)
	if de != oe {
		if de > oe {
			return 1
		}
		return -1
	}
	diff := int64(d.scale) - int64(o.scale)
	x, y := d.unscaled, o.unscaled
	switch {
	case diff > 0:
		y = mulTen(y, diff)
	case diff < 0:
		x = mulTen(x, -diff)
	}
	return int32(x.CmpAbs(y))
}

// lowBits is the low 64 bits of v in two's complement.
func lowBits(v *big.Int) int64 {
	if v.IsInt64() {
		return v.Int64()
	}
	m := new(big.Int).And(v, new(big.Int).SetUint64(math.MaxUint64))
	return int64(m.Uint64())
}

// isCompact reports whether v fits a long.
func isCompact(v *big.Int) bool { return v.IsInt64() }
