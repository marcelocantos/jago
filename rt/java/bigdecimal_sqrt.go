// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math/big"

// BigDecimal.sqrt(MathContext), written clean-room (🎯T36, D-bigdecimal)
// from the Javadoc (the preferred scale this.scale()/2, the precision of
// the context, the exceptions) and the integer square root of the unscaled
// value. The sources are those listed in bigdecimal_round.go.

// Sqrt is sqrt(MathContext). A negative value is an ArithmeticException; so
// is a root that does not fit when the context asks for an exact one (a
// precision of 0 or the UNNECESSARY mode).
func (d *BigDecimal) Sqrt(mc *MathContext) *BigDecimal {
	needMC(mc)
	switch d.unscaled.Sign() {
	case -1:
		panic(NewArithmeticException("Attempted square root of negative BigDecimal"))
	case 0:
		return &BigDecimal{new(big.Int), d.scale / 2}
	}
	pref := int64(d.scale / 2)
	u, s := d.unscaled, int64(d.scale)
	if s%2 != 0 {
		// Make the scale even so that the root's scale is whole.
		u = mulTen(u, 1)
		s++
	}
	p := int64(mc.precision)
	exactOnly := p == 0 || mc.mode == RoundingModeUnnecessary
	// Scale u by 100^k so that the root has at least p+2 digits (or, for an
	// exact root, whatever it has).
	var k int64
	if p > 0 {
		if k = (2*(p+2) - decimalDigits(u) + 1) / 2; k < 0 {
			k = 0
		}
	}
	n := mulTen(u, 2*k)
	root := new(big.Int).Sqrt(n)
	rem := new(big.Int).Sub(n, new(big.Int).Mul(root, root))
	scale := s/2 + k
	exact := rem.Sign() == 0
	if !exact {
		if exactOnly {
			panic(NewArithmeticException("Computed square root not exact."))
		}
		// The root lies between root and root+1: a digit below the last
		// stands for that, and no mode or tie can mistake it.
		root = mulTen(root, 1)
		root.Add(root, bigOne)
		scale++
	}
	r := &BigDecimal{root, checkedScale(scale, false)}
	if p == 0 {
		return r.stripTowards(pref)
	}
	if drop := decimalDigits(root) - p; drop > 0 && exact {
		// An exact root with more digits than the precision: rounding loses
		// them unless they are zeros.
		if new(big.Int).Rem(root, tenTo(drop)).Sign() != 0 {
			if mc.mode == RoundingModeUnnecessary {
				panic(NewArithmeticException("Computed square root not exact."))
			}
			exact = false
		}
	}
	return r.roundTo(p, mc.mode).stripTowards(pref)
}

// stripTowards removes trailing zeros while the scale is above pref.
func (d *BigDecimal) stripTowards(pref int64) *BigDecimal {
	if int64(d.scale) <= pref {
		return d
	}
	u, n := stripZeros(d.unscaled, int64(d.scale)-pref)
	if n == 0 {
		return d
	}
	return &BigDecimal{u, d.scale - int32(n)}
}
