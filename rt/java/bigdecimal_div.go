// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
)

// BigDecimal's divisions and the operations that take a MathContext, written
// clean-room (🎯T36, D-bigdecimal). The sources are those listed in
// bigdecimal_round.go.

// zeroDivisor panics unless o can divide d: a zero divisor is an
// ArithmeticException, "Division undefined" for 0/0.
func (d *BigDecimal) checkDivisor(o *BigDecimal) {
	if o.unscaled.Sign() == 0 {
		if d.unscaled.Sign() == 0 {
			panic(NewArithmeticException("Division undefined"))
		}
		panic(NewArithmeticException("Division by zero"))
	}
}

// legacyMode is the RoundingMode of an int constant given to a BigDecimal
// method.
func legacyMode(mode int32) *RoundingMode {
	if mode < 0 || int(mode) >= len(roundingModes) {
		panic(NewIllegalArgumentException("Invalid rounding mode"))
	}
	return roundingModes[mode]
}

// zeroDivisorInArithmetic is the exception of dividing by zero when the
// operation has no check of its own: the division itself fails, and its
// message says in which arithmetic. The JVM divides long by long when the
// dividend (multiplied by a power of ten if the scales need it) and the
// divisor (multiplied if they need that) are longs, and BigInteger by
// BigInteger otherwise.
func (d *BigDecimal) zeroDivisorInArithmetic(o *BigDecimal, scale int64) Throwable {
	e := scale + int64(o.scale) - int64(d.scale)
	dividendLong := isLong(d.unscaled)
	divisorLong := true
	switch {
	case e > 0:
		dividendLong = dividendLong && e <= 18 && isLong(mulTen(d.unscaled, e))
	case e < 0:
		divisorLong = -e <= 18
	}
	if dividendLong && divisorLong {
		return NewArithmeticException("/ by zero")
	}
	return NewArithmeticException("BigInteger divide by zero")
}

// isLong reports whether v is a long other than the minimum, the values
// the JVM keeps in a primitive.
func isLong(v *big.Int) bool {
	return v.IsInt64() && v.Int64() != math.MinInt64
}

func (d *BigDecimal) preferredScale(o *BigDecimal) int64 {
	return int64(d.scale) - int64(o.scale)
}

// quotientAt is the integer round(d / o × 10^scale) as an unscaled value:
// d/o at the given scale. The divisor is not zero. A scale so far from the
// operands' that the quotient is below a tenth of the last place is
// rounded without forming the power of ten.
func (d *BigDecimal) quotientAt(o *BigDecimal, scale int64, mode *RoundingMode) (*big.Int, bool) {
	// d/o × 10^scale = (d.u / o.u) × 10^(scale + o.scale - d.scale).
	e := scale + int64(o.scale) - int64(d.scale)
	num, den := d.unscaled, o.unscaled
	if e >= 0 {
		return quoRound(mulTen(num, e), den, mode)
	}
	if -e > decimalDigits(num)-decimalDigits(den)+1 {
		sign := num.Sign() * den.Sign()
		q, exact := quoRoundTiny(new(big.Int).SetInt64(int64(sign)), mode)
		return q, exact
	}
	return quoRound(num, mulTen(den, -e), mode)
}

// DivideScale is divide(BigDecimal, int, RoundingMode).
func (d *BigDecimal) DivideScale(o *BigDecimal, scale int32, mode *RoundingMode) *BigDecimal {
	need(o)
	nonNullMode(mode)
	if o.unscaled.Sign() == 0 {
		panic(d.zeroDivisorInArithmetic(o, int64(scale)))
	}
	if d.unscaled.Sign() == 0 {
		return &BigDecimal{new(big.Int), scale}
	}
	q, _ := d.quotientAt(o, int64(scale), mode)
	return &BigDecimal{q, scale}
}

// DivideMode is divide(BigDecimal, RoundingMode): the scale is d's.
func (d *BigDecimal) DivideMode(o *BigDecimal, mode *RoundingMode) *BigDecimal {
	return d.DivideScale(o, d.scale, mode)
}

// DivideScaleInt is divide(BigDecimal, int, int) with a legacy constant.
func (d *BigDecimal) DivideScaleInt(o *BigDecimal, scale, mode int32) *BigDecimal {
	return d.DivideScale(o, scale, legacyMode(mode))
}

// DivideInt is divide(BigDecimal, int) with a legacy constant.
func (d *BigDecimal) DivideInt(o *BigDecimal, mode int32) *BigDecimal {
	return d.DivideScale(o, d.scale, legacyMode(mode))
}

// Divide is divide(BigDecimal): the exact quotient, at the smallest scale
// not below d.scale - o.scale that shows it. An infinite expansion is an
// ArithmeticException, and so is any other failure of the division at the
// precision an exact quotient could need, which is reported the same way.
func (d *BigDecimal) Divide(o *BigDecimal) *BigDecimal {
	need(o)
	d.checkDivisor(o)
	// An exact quotient has at most as many digits as the dividend plus
	// 10/3 of the divisor's (each factor of 2 or 5 of the divisor adds at
	// most log2(10) bits of expansion to the digits).
	prec := decimalDigits(d.unscaled) + (10*decimalDigits(o.unscaled)+2)/3
	if prec > math.MaxInt32 {
		prec = math.MaxInt32
	}
	return d.divideExact(o, &MathContext{int32(prec), RoundingModeUnnecessary})
}

func (d *BigDecimal) divideExact(o *BigDecimal, mc *MathContext) (r *BigDecimal) {
	defer func() {
		if e := recover(); e != nil {
			if _, ok := e.(*ArithmeticException); ok {
				panic(NewArithmeticException("Non-terminating decimal expansion; no exact representable decimal result."))
			}
			panic(e)
		}
	}()
	return d.DivideContext(o, mc)
}

var bigOne = big.NewInt(1)

// DivideContext is divide(BigDecimal, MathContext): the quotient rounded
// to the context's precision, and if it is exact, shown at the smallest
// scale not below the preferred one.
func (d *BigDecimal) DivideContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	need(o)
	needMC(mc)
	if mc.precision == 0 {
		return d.Divide(o)
	}
	d.checkDivisor(o)
	pref := d.preferredScale(o)
	if d.unscaled.Sign() == 0 {
		return &BigDecimal{new(big.Int), checkedScale(pref, true)}
	}
	p := int64(mc.precision)
	la, lb := decimalDigits(d.unscaled), decimalDigits(o.unscaled)
	// The quotient has la-lb or la-lb+1 digits before the point (as a ratio
	// of the unscaled values): the second if |a| ≥ |b| × 10^(la-lb).
	var ge bool
	if la >= lb {
		ge = d.unscaled.CmpAbs(mulTen(o.unscaled, la-lb)) >= 0
	} else {
		ge = mulTen(d.unscaled, lb-la).CmpAbs(o.unscaled) >= 0
	}
	shift := p - (la - lb)
	if ge {
		shift--
	}
	// The scale of the quotient is checked before it is rounded.
	checkQuotientScale(pref, pref+shift)
	// q has p digits, or p+1 when rounding carried (it is then 10^p).
	var q *big.Int
	var exact bool
	if shift >= 0 {
		q, exact = quoRound(mulTen(d.unscaled, shift), o.unscaled, mc.mode)
	} else {
		q, exact = quoRound(d.unscaled, mulTen(o.unscaled, -shift), mc.mode)
	}
	if decimalDigits(q) > p {
		q.Quo(q, bigTen)
		shift--
	}
	scale := pref + shift
	checkQuotientScale(pref, scale)
	if exact && scale > pref {
		var n int64
		q, n = stripZeros(q, scale-pref)
		scale -= n
	}
	return &BigDecimal{q, int32(scale)}
}

// checkQuotientScale checks the scale of a quotient (pref is the preferred
// scale, scale the one the digits will have). A scale outside the int range
// is "Overflow" above it and "Underflow" below, as for any rounding; but
// measured on the JVM, one four billion or more away (beyond ±2^32) reports
// the other, and a preferred scale outside the range (which the JVM
// saturates) is an "Underflow" even when the quotient's scale is in range.
func checkQuotientScale(pref, scale int64) {
	switch {
	case scale > math.MaxInt32:
		if scale < 1<<32 {
			panic(scaleOverflow())
		}
		panic(scaleUnderflow())
	case scale < math.MinInt32:
		if scale >= -(1 << 32) {
			panic(scaleUnderflow())
		}
		panic(scaleOverflow())
	case pref < math.MinInt32 || pref > math.MaxInt32:
		panic(scaleUnderflow())
	}
}

// MultiplyContext is multiply(BigDecimal, MathContext).
func (d *BigDecimal) MultiplyContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	needMC(mc)
	r := d.Multiply(o)
	if mc.precision == 0 {
		return r
	}
	return r.roundTo(int64(mc.precision), mc.mode)
}

// SubtractContext is subtract(BigDecimal, MathContext).
func (d *BigDecimal) SubtractContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	return d.AddContext(need(o).Negate(), needMC(mc))
}

// AddContext is add(BigDecimal, MathContext): the exact sum rounded to the
// precision. When one operand is zero the other is rounded and then shown
// at the larger scale if the precision allows.
func (d *BigDecimal) AddContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	need(o)
	needMC(mc)
	if mc.precision == 0 {
		return d.Add(o)
	}
	p := int64(mc.precision)
	dz, oz := d.unscaled.Sign() == 0, o.unscaled.Sign() == 0
	if dz || oz {
		pref := int64(d.scale)
		if o.scale > d.scale {
			pref = int64(o.scale)
		}
		if dz && oz {
			return &BigDecimal{new(big.Int), int32(pref)}
		}
		r := o
		if oz {
			r = d
		}
		r = r.roundTo(p, mc.mode)
		switch {
		case int64(r.scale) == pref:
			return r
		case int64(r.scale) > pref:
			u, n := stripZeros(r.unscaled, int64(r.scale)-pref)
			return &BigDecimal{u, r.scale - int32(n)}
		}
		// Pad with zeros while the precision has room.
		room := p - decimalDigits(r.unscaled)
		want := pref - int64(r.scale)
		if room < want {
			want = room
		}
		return r.setScaleTo(r.scale+int32(want), RoundingModeUnnecessary)
	}
	// If one operand lies wholly below the digits the result keeps, only
	// that it is not zero and its sign can matter: stand in a unit below
	// every rounding boundary for it, so no power of ten larger than the
	// precision is formed. The unit must be below a tenth of the larger
	// operand's last digit and below a thousandth of the rounding unit.
	hi, lo := d, o
	if o.adjusted() > d.adjusted() {
		hi, lo = o, d
	}
	t := -int64(hi.scale) - 1
	if u := hi.adjusted() - p - 3; u < t {
		t = u
	}
	if lo.adjusted() <= t {
		ws := -t
		x := mulTen(hi.unscaled, ws-int64(hi.scale))
		x.Add(x, big.NewInt(int64(lo.unscaled.Sign())))
		return (&BigDecimal{x, checkedScale(ws, false)}).roundTo(p, mc.mode)
	}
	return d.Add(o).roundTo(p, mc.mode)
}

func needMC(mc *MathContext) *MathContext {
	if mc == nil {
		panic(NewNullPointerException(NullString))
	}
	return mc
}

// adjusted is the exponent of d's leading digit plus one: |d| < 10^adjusted.
func (d *BigDecimal) adjusted() int64 {
	return decimalDigits(d.unscaled) - int64(d.scale)
}

// DivideToIntegralValue is divideToIntegralValue: the integer part of the
// quotient, at the preferred scale d.scale - o.scale if that can show it.
func (d *BigDecimal) DivideToIntegralValue(o *BigDecimal) *BigDecimal {
	need(o)
	d.checkDivisor(o)
	pref := d.preferredScale(o)
	if d.unscaled.Sign() == 0 {
		return &BigDecimal{new(big.Int), checkedScale(pref, true)}
	}
	// d/o = (a/b) × 10^t with t = o.scale - d.scale.
	t := -pref
	var q *big.Int
	switch {
	case t >= 0:
		q = new(big.Int).Quo(mulTen(d.unscaled, t), o.unscaled)
	case -t > decimalDigits(d.unscaled)-decimalDigits(o.unscaled)+1:
		q = new(big.Int)
	default:
		q = new(big.Int).Quo(d.unscaled, mulTen(o.unscaled, -t))
	}
	if q.Sign() == 0 {
		return &BigDecimal{q, checkedScale(pref, true)}
	}
	if pref > 0 {
		return &BigDecimal{mulTen(q, pref), checkedScale(pref, false)}
	}
	u, n := stripZeros(q, -pref)
	return &BigDecimal{u, int32(-n)}
}

// Remainder is remainder: d - d.divideToIntegralValue(o) × o.
func (d *BigDecimal) Remainder(o *BigDecimal) *BigDecimal {
	q := d.DivideToIntegralValue(o)
	return d.Subtract(q.Multiply(o))
}
