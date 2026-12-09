// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// RoundingMode is java.math.RoundingMode.
type RoundingMode struct{ Enum }

var roundingModes = rtEnum[RoundingMode]("UP", "DOWN", "CEILING", "FLOOR", "HALF_UP", "HALF_DOWN", "HALF_EVEN", "UNNECESSARY")

var roundingModeClass = jdkEnumClass("java.math.RoundingMode", enumAnys(roundingModes))

// The RoundingMode constants.
var (
	RoundingModeUp          = roundingModes[0]
	RoundingModeDown        = roundingModes[1]
	RoundingModeCeiling     = roundingModes[2]
	RoundingModeFloor       = roundingModes[3]
	RoundingModeHalfUp      = roundingModes[4]
	RoundingModeHalfDown    = roundingModes[5]
	RoundingModeHalfEven    = roundingModes[6]
	RoundingModeUnnecessary = roundingModes[7]
)

func (m *RoundingMode) Class_() *Class { return roundingModeClass }

// RoundingModeValues is RoundingMode.values().
func RoundingModeValues() []*RoundingMode { return append([]*RoundingMode{}, roundingModes...) }

// RoundingModeValueOf is RoundingMode.valueOf(String).
func RoundingModeValueOf(name string) *RoundingMode {
	return EnumValueOf(roundingModeClass, name).(*RoundingMode)
}

// RoundingModeOfInt is RoundingMode.valueOf(int): the legacy
// BigDecimal.ROUND_* constants.
func RoundingModeOfInt(mode int32) *RoundingMode {
	if mode < 0 || int(mode) >= len(roundingModes) {
		panic(NewIllegalArgumentException("argument out of range"))
	}
	return roundingModes[mode]
}

// MathContext is java.math.MathContext.
type MathContext struct {
	precision int32
	mode      *RoundingMode
}

// The MathContext constants.
var (
	MathContextUnlimited  = &MathContext{0, RoundingModeHalfUp}
	MathContextDecimal32  = &MathContext{7, RoundingModeHalfEven}
	MathContextDecimal64  = &MathContext{16, RoundingModeHalfEven}
	MathContextDecimal128 = &MathContext{34, RoundingModeHalfEven}
)

// NewMathContext is `new MathContext(precision)`.
func NewMathContext(precision int32) *MathContext {
	return NewMathContextMode(precision, RoundingModeHalfUp)
}

// NewMathContextMode is `new MathContext(precision, roundingMode)`.
func NewMathContextMode(precision int32, mode *RoundingMode) *MathContext {
	if precision < 0 {
		panic(NewIllegalArgumentException("Digits < 0"))
	}
	if mode == nil {
		panic(NewNullPointerException(NullString))
	}
	return &MathContext{precision, mode}
}

func (c *MathContext) GetPrecision() int32            { return c.precision }
func (c *MathContext) GetRoundingMode() *RoundingMode { return c.mode }
func (c *MathContext) ToString() string {
	return "precision=" + IntToString(c.precision) + " roundingMode=" + c.mode.name
}
func (c *MathContext) Equals(o any) bool {
	other, ok := o.(*MathContext)
	return ok && other.precision == c.precision && other.mode == c.mode
}
func (c *MathContext) HashCode() int32 { return c.precision + c.mode.HashCode()*59 }

var (
	bigDecimalClass = jdkClass("java.math.BigDecimal", KindClass)
	bigIntegerClass = jdkClass("java.math.BigInteger", KindClass)
	bigTen          = big.NewInt(10)
)

// BigDecimal is java.math.BigDecimal: unscaled × 10^-scale. Values
// are immutable.
type BigDecimal struct {
	unscaled *big.Int
	scale    int32
}

// The BigDecimal constants.
var (
	BigDecimalZero = &BigDecimal{big.NewInt(0), 0}
	BigDecimalOne  = &BigDecimal{big.NewInt(1), 0}
	BigDecimalTwo  = &BigDecimal{big.NewInt(2), 0}
	BigDecimalTen  = &BigDecimal{big.NewInt(10), 0}
)

func newBigDecimal(u *big.Int, scale int64) *BigDecimal {
	if scale > math.MaxInt32 || scale < math.MinInt32 {
		if scale > 0 {
			panic(NewArithmeticException("Underflow"))
		}
		panic(NewArithmeticException("Overflow"))
	}
	return &BigDecimal{u, int32(scale)}
}

func (d *BigDecimal) Class_() *Class { return bigDecimalClass }

// BigDecimalValueOf is BigDecimal.valueOf(long).
func BigDecimalValueOf(v int64) *BigDecimal {
	switch v {
	case 0:
		return BigDecimalZero
	case 1:
		return BigDecimalOne
	case 10:
		return BigDecimalTen
	}
	return &BigDecimal{big.NewInt(v), 0}
}

// BigDecimalValueOfScale is BigDecimal.valueOf(long, int).
func BigDecimalValueOfScale(v int64, scale int32) *BigDecimal {
	return &BigDecimal{big.NewInt(v), scale}
}

// BigDecimalValueOfDouble is BigDecimal.valueOf(double): the decimal
// Double.toString prints.
func BigDecimalValueOfDouble(v float64) *BigDecimal {
	if v != v || math.IsInf(v, 0) {
		panic(NewNumberFormatException(DoubleToString(v)))
	}
	return NewBigDecimalString(DoubleToString(v))
}

// NewBigDecimalInt is `new BigDecimal(int)`.
func NewBigDecimalInt(v int32) *BigDecimal { return &BigDecimal{big.NewInt(int64(v)), 0} }

// NewBigDecimalLong is `new BigDecimal(long)`.
func NewBigDecimalLong(v int64) *BigDecimal { return &BigDecimal{big.NewInt(v), 0} }

// NewBigDecimalBigInteger is `new BigDecimal(BigInteger)`.
func NewBigDecimalBigInteger(v *BigInteger) *BigDecimal {
	if v == nil {
		panic(NewNullPointerException(NullString))
	}
	return &BigDecimal{new(big.Int).Set(v.v), 0}
}

// NewBigDecimalBigIntegerScale is `new BigDecimal(BigInteger, int)`.
func NewBigDecimalBigIntegerScale(v *BigInteger, scale int32) *BigDecimal {
	if v == nil {
		panic(NewNullPointerException(NullString))
	}
	return &BigDecimal{new(big.Int).Set(v.v), scale}
}

// NewBigDecimalDouble is `new BigDecimal(double)`: the exact binary
// value.
func NewBigDecimalDouble(v float64) *BigDecimal {
	if v != v || math.IsInf(v, 0) {
		panic(NewNumberFormatException("Infinite or NaN"))
	}
	if v == 0 {
		return &BigDecimal{big.NewInt(0), 0}
	}
	bitsV := math.Float64bits(v)
	exp := int((bitsV >> 52) & 0x7ff)
	mant := bitsV & (1<<52 - 1)
	if exp == 0 {
		exp++
	} else {
		mant |= 1 << 52
	}
	exp -= 1075
	for mant&1 == 0 {
		mant >>= 1
		exp++
	}
	u := new(big.Int).SetUint64(mant)
	if v < 0 {
		u.Neg(u)
	}
	if exp >= 0 {
		return &BigDecimal{u.Lsh(u, uint(exp)), 0}
	}
	// mant × 2^exp = mant × 5^-exp × 10^exp
	u.Mul(u, new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(-exp)), nil))
	return &BigDecimal{u, int32(-exp)}
}

// NewBigDecimalString is `new BigDecimal(String)`.
func NewBigDecimalString(s string) *BigDecimal {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.toCharArray()\" because \"val\" is null"))
	}
	bad := func() Throwable {
		switch {
		case s == "":
			return NewNumberFormatException(NullString)
		case strings.Count(s, ".") > 1:
			return NewNumberFormatException("Character array contains more than one decimal point.")
		}
		for _, c := range s {
			if !(c >= '0' && c <= '9') && c != '.' && c != '-' && c != '+' && c != 'e' && c != 'E' {
				return NewNumberFormatException("Character " + string(c) + " is neither a decimal digit number, decimal point, nor \"e\" notation exponential mark.")
			}
		}
		return NewNumberFormatException("No digits found.")
	}
	body := s
	exp := int64(0)
	if i := strings.IndexAny(body, "eE"); i >= 0 {
		e := body[i+1:]
		e = strings.TrimPrefix(e, "+")
		v, err := strconv.ParseInt(e, 10, 64)
		if err != nil || e == "" || strings.HasPrefix(body[i+1:], "+-") {
			panic(NewNumberFormatException(NullString))
		}
		exp = v
		body = body[:i]
	}
	neg := false
	if body != "" && (body[0] == '-' || body[0] == '+') {
		neg = body[0] == '-'
		body = body[1:]
	}
	intPart, frac, _ := strings.Cut(body, ".")
	digits := intPart + frac
	if digits == "" || strings.Count(body, ".") > 1 {
		panic(bad())
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			panic(bad())
		}
	}
	u, _ := new(big.Int).SetString(digits, 10)
	if neg {
		u.Neg(u)
	}
	return newBigDecimal(u, int64(len(frac))-exp)
}

func pow10(n int64) *big.Int {
	return new(big.Int).Exp(bigTen, big.NewInt(n), nil)
}

func need(d *BigDecimal) *BigDecimal {
	if d == nil {
		panic(NewNullPointerException(NullString))
	}
	return d
}

// align returns both unscaled values at the larger scale.
func align(a, b *BigDecimal) (*big.Int, *big.Int, int32) {
	switch {
	case a.scale == b.scale:
		return a.unscaled, b.unscaled, a.scale
	case a.scale > b.scale:
		return a.unscaled, new(big.Int).Mul(b.unscaled, pow10(int64(a.scale)-int64(b.scale))), a.scale
	}
	return new(big.Int).Mul(a.unscaled, pow10(int64(b.scale)-int64(a.scale))), b.unscaled, b.scale
}

func (d *BigDecimal) Add(o *BigDecimal) *BigDecimal {
	x, y, s := align(d, need(o))
	return &BigDecimal{new(big.Int).Add(x, y), s}
}

func (d *BigDecimal) Subtract(o *BigDecimal) *BigDecimal {
	x, y, s := align(d, need(o))
	return &BigDecimal{new(big.Int).Sub(x, y), s}
}

func (d *BigDecimal) Multiply(o *BigDecimal) *BigDecimal {
	need(o)
	return newBigDecimal(new(big.Int).Mul(d.unscaled, o.unscaled), int64(d.scale)+int64(o.scale))
}

func (d *BigDecimal) Negate() *BigDecimal { return &BigDecimal{new(big.Int).Neg(d.unscaled), d.scale} }

func (d *BigDecimal) Abs() *BigDecimal {
	if d.unscaled.Sign() >= 0 {
		return d
	}
	return d.Negate()
}

func (d *BigDecimal) Plus() *BigDecimal          { return d }
func (d *BigDecimal) Signum() int32              { return int32(d.unscaled.Sign()) }
func (d *BigDecimal) Scale() int32               { return d.scale }
func (d *BigDecimal) UnscaledValue() *BigInteger { return &BigInteger{new(big.Int).Set(d.unscaled)} }

// Precision is the number of digits in the unscaled value (1 for 0).
func (d *BigDecimal) Precision() int32 { return digitCount(d.unscaled) }

func digitCount(u *big.Int) int32 {
	if u.Sign() == 0 {
		return 1
	}
	return int32(len(new(big.Int).Abs(u).String()))
}

// divRound divides num by den (den != 0) and rounds the quotient to an
// integer under mode.
func divRound(num, den *big.Int, mode *RoundingMode) *big.Int {
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if r.Sign() == 0 {
		return q
	}
	sign := num.Sign() * den.Sign()
	// cmp compares 2|r| with |den|.
	cmp := new(big.Int).Abs(r)
	cmp.Lsh(cmp, 1)
	half := cmp.Cmp(new(big.Int).Abs(den))
	up := false
	switch mode {
	case RoundingModeUnnecessary:
		panic(NewArithmeticException("Rounding necessary"))
	case RoundingModeUp:
		up = true
	case RoundingModeDown:
	case RoundingModeCeiling:
		up = sign > 0
	case RoundingModeFloor:
		up = sign < 0
	case RoundingModeHalfUp:
		up = half >= 0
	case RoundingModeHalfDown:
		up = half > 0
	case RoundingModeHalfEven:
		up = half > 0 || half == 0 && q.Bit(0) == 1
	default:
		panic(NewNullPointerException(NullString))
	}
	if up {
		q.Add(q, big.NewInt(int64(sign)))
	}
	return q
}

// SetScaleMode is setScale(int, RoundingMode).
func (d *BigDecimal) SetScaleMode(scale int32, mode *RoundingMode) *BigDecimal {
	if mode == nil {
		panic(NewNullPointerException(NullString))
	}
	switch {
	case scale == d.scale:
		return d
	case scale > d.scale:
		return &BigDecimal{new(big.Int).Mul(d.unscaled, pow10(int64(scale)-int64(d.scale))), scale}
	}
	return &BigDecimal{divRound(d.unscaled, pow10(int64(d.scale)-int64(scale)), mode), scale}
}

// SetScale is setScale(int): rounding must not be needed.
func (d *BigDecimal) SetScale(scale int32) *BigDecimal {
	return d.SetScaleMode(scale, RoundingModeUnnecessary)
}

// SetScaleInt is setScale(int, int) with a legacy ROUND_* constant.
func (d *BigDecimal) SetScaleInt(scale, mode int32) *BigDecimal {
	if mode < 0 || mode > 7 {
		panic(NewIllegalArgumentException("Invalid rounding mode"))
	}
	return d.SetScaleMode(scale, roundingModes[mode])
}

func divisionByZero(d *BigDecimal) Throwable {
	if d.unscaled.Sign() == 0 {
		return NewArithmeticException("Division undefined")
	}
	return NewArithmeticException("Division by zero")
}

// DivideScale is divide(divisor, scale, roundingMode).
func (d *BigDecimal) DivideScale(o *BigDecimal, scale int32, mode *RoundingMode) *BigDecimal {
	need(o)
	if mode == nil {
		panic(NewNullPointerException(NullString))
	}
	if o.unscaled.Sign() == 0 {
		// The scaled forms divide the unscaled values directly.
		panic(NewArithmeticException("/ by zero"))
	}
	// d/o × 10^scale = (ud × 10^(scale - sd + so)) / uo
	num, den := new(big.Int).Set(d.unscaled), new(big.Int).Set(o.unscaled)
	shift := int64(scale) - int64(d.scale) + int64(o.scale)
	if shift >= 0 {
		num.Mul(num, pow10(shift))
	} else {
		den.Mul(den, pow10(-shift))
	}
	return &BigDecimal{divRound(num, den, mode), scale}
}

// DivideMode is divide(divisor, roundingMode): the dividend's scale.
func (d *BigDecimal) DivideMode(o *BigDecimal, mode *RoundingMode) *BigDecimal {
	return d.DivideScale(o, d.scale, mode)
}

// DivideScaleInt is divide(divisor, scale, int roundingMode).
func (d *BigDecimal) DivideScaleInt(o *BigDecimal, scale, mode int32) *BigDecimal {
	if mode < 0 || mode > 7 {
		panic(NewIllegalArgumentException("Invalid rounding mode"))
	}
	return d.DivideScale(o, scale, roundingModes[mode])
}

// DivideInt is divide(divisor, int roundingMode).
func (d *BigDecimal) DivideInt(o *BigDecimal, mode int32) *BigDecimal {
	return d.DivideScaleInt(o, d.scale, mode)
}

// Divide is divide(divisor): the exact quotient, or an
// ArithmeticException when its decimal expansion does not terminate.
func (d *BigDecimal) Divide(o *BigDecimal) *BigDecimal {
	need(o)
	if o.unscaled.Sign() == 0 {
		panic(divisionByZero(d))
	}
	preferred := int64(d.scale) - int64(o.scale)
	if d.unscaled.Sign() == 0 {
		return newBigDecimal(big.NewInt(0), max(min(preferred, math.MaxInt32), math.MinInt32))
	}
	// Reduce ud/uo; the quotient terminates only if the reduced
	// denominator is 2^a × 5^b.
	g := new(big.Int).GCD(nil, nil, new(big.Int).Abs(d.unscaled), new(big.Int).Abs(o.unscaled))
	num := new(big.Int).Quo(d.unscaled, g)
	den := new(big.Int).Quo(o.unscaled, g)
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	twos, fives := 0, 0
	rest := new(big.Int).Set(den)
	two, five, m := big.NewInt(2), big.NewInt(5), new(big.Int)
	for {
		q, r := new(big.Int).QuoRem(rest, two, m)
		if r.Sign() != 0 {
			break
		}
		rest = q
		twos++
	}
	for {
		q, r := new(big.Int).QuoRem(rest, five, m)
		if r.Sign() != 0 {
			break
		}
		rest = q
		fives++
	}
	if rest.Cmp(big.NewInt(1)) != 0 {
		panic(NewArithmeticException("Non-terminating decimal expansion; no exact representable decimal result."))
	}
	// num/den = num × 2^(k-twos) × 5^(k-fives) / 10^k with k = max.
	k := max(twos, fives)
	u := new(big.Int).Set(num)
	u.Mul(u, new(big.Int).Exp(two, big.NewInt(int64(k-twos)), nil))
	u.Mul(u, new(big.Int).Exp(five, big.NewInt(int64(k-fives)), nil))
	scale := preferred + int64(k)
	// Strip zeros down to the preferred scale.
	for scale > preferred {
		q, r := new(big.Int).QuoRem(u, bigTen, m)
		if r.Sign() != 0 {
			break
		}
		u = q
		scale--
	}
	return newBigDecimal(u, scale)
}

// roundPrecision rounds to mc's precision (0 is unlimited).
func (d *BigDecimal) roundPrecision(mc *MathContext) *BigDecimal {
	if mc.precision == 0 {
		return d
	}
	drop := int64(d.Precision()) - int64(mc.precision)
	if drop <= 0 {
		return d
	}
	u := divRound(d.unscaled, pow10(drop), mc.mode)
	r := newBigDecimal(u, int64(d.scale)-drop)
	// Rounding can carry into one more digit (999 -> 1000).
	if r.Precision() > mc.precision {
		return r.roundPrecision(mc)
	}
	return r
}

// Round is round(MathContext).
func (d *BigDecimal) Round(mc *MathContext) *BigDecimal {
	if mc == nil {
		panic(NewNullPointerException(NullString))
	}
	return d.roundPrecision(mc)
}

// DivideContext is divide(divisor, MathContext).
func (d *BigDecimal) DivideContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	need(o)
	if mc == nil {
		panic(NewNullPointerException(NullString))
	}
	if mc.precision == 0 {
		return d.Divide(o)
	}
	if o.unscaled.Sign() == 0 {
		panic(divisionByZero(d))
	}
	preferred := int64(d.scale) - int64(o.scale)
	if d.unscaled.Sign() == 0 {
		return newBigDecimal(big.NewInt(0), max(min(preferred, math.MaxInt32), math.MinInt32))
	}
	// Compute with enough extra digits that one rounding is exact:
	// scale the dividend so the integer quotient has at least
	// precision+3 digits, and fold the remainder into a sticky digit.
	extra := int64(mc.precision) + 3 + int64(o.Precision()) - int64(d.Precision())
	if extra < 0 {
		extra = 0
	}
	num := new(big.Int).Mul(d.unscaled, pow10(extra))
	q, r := new(big.Int).QuoRem(num, o.unscaled, new(big.Int))
	scale := preferred + extra
	exact := r.Sign() == 0
	if !exact {
		// A sticky digit keeps the rounding direction correct.
		q.Mul(q, bigTen)
		q.Add(q, big.NewInt(int64(num.Sign()*o.unscaled.Sign())))
		scale++
	}
	res := newBigDecimal(q, scale).roundPrecision(mc)
	if exact || res.unscaled.Sign() != 0 {
		// Strip trailing zeros down to the preferred scale.
		u, s, m := res.unscaled, int64(res.scale), new(big.Int)
		for s > preferred {
			nq, nr := new(big.Int).QuoRem(u, bigTen, m)
			if nr.Sign() != 0 {
				break
			}
			u, s = nq, s-1
		}
		if !exact {
			// An inexact quotient keeps the digits it was rounded
			// to: the JDK strips only an exact result.
			return res
		}
		return newBigDecimal(u, s)
	}
	return res
}

// MultiplyContext is multiply(BigDecimal, MathContext).
func (d *BigDecimal) MultiplyContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	return d.Multiply(o).Round(mc)
}

// AddContext is add(BigDecimal, MathContext).
func (d *BigDecimal) AddContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	return d.Add(o).Round(mc)
}

// SubtractContext is subtract(BigDecimal, MathContext).
func (d *BigDecimal) SubtractContext(o *BigDecimal, mc *MathContext) *BigDecimal {
	return d.Subtract(o).Round(mc)
}

// DivideToIntegralValue is divideToIntegralValue(divisor).
func (d *BigDecimal) DivideToIntegralValue(o *BigDecimal) *BigDecimal {
	need(o)
	if o.unscaled.Sign() == 0 {
		panic(divisionByZero(d))
	}
	preferred := int64(d.scale) - int64(o.scale)
	x, y, _ := align(d, o)
	q := new(big.Int).Quo(x, y)
	// The integer quotient at scale 0, then moved toward the preferred
	// scale: up by padding zeros, down by stripping them.
	scale := int64(0)
	if preferred > 0 {
		q.Mul(q, pow10(preferred))
		scale = preferred
	} else {
		m := new(big.Int)
		for scale > preferred && q.Sign() != 0 {
			nq, nr := new(big.Int).QuoRem(q, bigTen, m)
			if nr.Sign() != 0 {
				break
			}
			q, scale = nq, scale-1
		}
		if q.Sign() == 0 {
			scale = preferred
		}
	}
	return newBigDecimal(q, scale)
}

// Remainder is remainder(divisor).
func (d *BigDecimal) Remainder(o *BigDecimal) *BigDecimal {
	need(o)
	if o.unscaled.Sign() == 0 {
		panic(divisionByZero(d))
	}
	x, y, s := align(d, o)
	return &BigDecimal{new(big.Int).Rem(x, y), s}
}

// Pow is pow(int).
func (d *BigDecimal) Pow(n int32) *BigDecimal {
	if n < 0 || n > 999999999 {
		panic(NewArithmeticException("Invalid operation"))
	}
	return newBigDecimal(new(big.Int).Exp(d.unscaled, big.NewInt(int64(n)), nil), int64(d.scale)*int64(n))
}

func (d *BigDecimal) CompareTo(other any) int32 {
	o, ok := nonNullArg(other).(*BigDecimal)
	if !ok {
		panic(classCast(other, bigDecimalClass))
	}
	x, y, _ := align(d, o)
	return int32(x.Cmp(y))
}

func (d *BigDecimal) Equals(other any) bool {
	o, ok := other.(*BigDecimal)
	return ok && o.scale == d.scale && o.unscaled.Cmp(d.unscaled) == 0
}

func (d *BigDecimal) HashCode() int32 { return 31*bigIntHash(d.unscaled) + d.scale }

// bigIntHash is BigInteger.hashCode: over the magnitude's 32-bit
// words, most significant first, times the sign.
func bigIntHash(v *big.Int) int32 {
	h := int32(0)
	mag := new(big.Int).Abs(v).Bytes()
	for len(mag)%4 != 0 {
		mag = append([]byte{0}, mag...)
	}
	for i := 0; i < len(mag); i += 4 {
		w := uint32(mag[i])<<24 | uint32(mag[i+1])<<16 | uint32(mag[i+2])<<8 | uint32(mag[i+3])
		h = int32(uint32(31*h) + w)
	}
	return h * int32(v.Sign())
}

func (d *BigDecimal) Max(o *BigDecimal) *BigDecimal {
	if d.CompareTo(need(o)) >= 0 {
		return d
	}
	return o
}

func (d *BigDecimal) Min(o *BigDecimal) *BigDecimal {
	if d.CompareTo(need(o)) <= 0 {
		return d
	}
	return o
}

func (d *BigDecimal) MovePointLeft(n int32) *BigDecimal {
	if n == 0 {
		return d
	}
	r := newBigDecimal(d.unscaled, int64(d.scale)+int64(n))
	if r.scale < 0 {
		return r.SetScale(0)
	}
	return r
}

func (d *BigDecimal) MovePointRight(n int32) *BigDecimal {
	if n == 0 {
		return d
	}
	r := newBigDecimal(d.unscaled, int64(d.scale)-int64(n))
	if r.scale < 0 {
		return r.SetScale(0)
	}
	return r
}

func (d *BigDecimal) ScaleByPowerOfTen(n int32) *BigDecimal {
	return newBigDecimal(d.unscaled, int64(d.scale)-int64(n))
}

func (d *BigDecimal) StripTrailingZeros() *BigDecimal {
	if d.unscaled.Sign() == 0 {
		return BigDecimalZero
	}
	u, s, m := d.unscaled, int64(d.scale), new(big.Int)
	for {
		q, r := new(big.Int).QuoRem(u, bigTen, m)
		if r.Sign() != 0 {
			break
		}
		u, s = q, s-1
	}
	return newBigDecimal(u, s)
}

// ToString is BigDecimal.toString: scientific notation when the
// scale is negative or the adjusted exponent is below -6.
func (d *BigDecimal) ToString() string {
	digits := new(big.Int).Abs(d.unscaled).String()
	sign := ""
	if d.unscaled.Sign() < 0 {
		sign = "-"
	}
	if d.scale == 0 {
		return sign + digits
	}
	adjusted := -int64(d.scale) + int64(len(digits)-1)
	if d.scale >= 0 && adjusted >= -6 {
		pad := int(d.scale) - len(digits)
		if pad >= 0 {
			return sign + "0." + strings.Repeat("0", pad) + digits
		}
		return sign + digits[:-pad] + "." + digits[-pad:]
	}
	out := sign + digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	if adjusted != 0 {
		out += "E"
		if adjusted > 0 {
			out += "+"
		}
		out += strconv.FormatInt(adjusted, 10)
	}
	return out
}

// ToPlainString is BigDecimal.toPlainString.
func (d *BigDecimal) ToPlainString() string {
	digits := new(big.Int).Abs(d.unscaled).String()
	sign := ""
	if d.unscaled.Sign() < 0 {
		sign = "-"
	}
	switch {
	case d.scale == 0:
		return sign + digits
	case d.scale < 0:
		if d.unscaled.Sign() == 0 {
			return "0"
		}
		return sign + digits + strings.Repeat("0", int(-d.scale))
	}
	pad := int(d.scale) - len(digits)
	if pad >= 0 {
		return sign + "0." + strings.Repeat("0", pad) + digits
	}
	return sign + digits[:-pad] + "." + digits[-pad:]
}

// ToEngineeringString is BigDecimal.toEngineeringString.
func (d *BigDecimal) ToEngineeringString() string {
	digits := new(big.Int).Abs(d.unscaled).String()
	sign := ""
	if d.unscaled.Sign() < 0 {
		sign = "-"
	}
	adjusted := -int64(d.scale) + int64(len(digits)-1)
	if d.scale >= 0 && adjusted >= -6 {
		return d.ToString()
	}
	sig := int(adjusted % 3)
	if sig < 0 {
		sig += 3
	}
	adjusted -= int64(sig)
	sig++
	if d.unscaled.Sign() == 0 {
		switch sig {
		case 2:
			digits, adjusted = "0.00", adjusted+3
		case 3:
			digits, adjusted = "0.0", adjusted+3
		}
	} else if sig >= len(digits) {
		digits += strings.Repeat("0", sig-len(digits))
	} else {
		digits = digits[:sig] + "." + digits[sig:]
	}
	out := sign + digits
	if adjusted != 0 {
		out += "E"
		if adjusted > 0 {
			out += "+"
		}
		out += strconv.FormatInt(adjusted, 10)
	}
	return out
}

// toBig is the value truncated to an integer.
func (d *BigDecimal) toBig() *big.Int {
	if d.scale <= 0 {
		return new(big.Int).Mul(d.unscaled, pow10(-int64(d.scale)))
	}
	return new(big.Int).Quo(d.unscaled, pow10(int64(d.scale)))
}

func (d *BigDecimal) ToBigInteger() *BigInteger { return &BigInteger{d.toBig()} }

// LongValue is longValue: the low 64 bits of the integer part.
func (d *BigDecimal) LongValue() int64 { return lowBits(d.toBig()) }

func lowBits(v *big.Int) int64 {
	m := new(big.Int).And(v, new(big.Int).SetUint64(math.MaxUint64))
	return int64(m.Uint64())
}

func (d *BigDecimal) IntValue() int32 { return int32(d.LongValue()) }

func (d *BigDecimal) LongValueExact() int64 {
	if d.unscaled.Sign() == 0 {
		return 0
	}
	r := d.SetScale(0)
	if !r.unscaled.IsInt64() {
		panic(NewArithmeticException("Overflow"))
	}
	return r.unscaled.Int64()
}

func (d *BigDecimal) IntValueExact() int32 {
	v := d.LongValueExact()
	if v != int64(int32(v)) {
		panic(NewArithmeticException("Overflow"))
	}
	return int32(v)
}

func (d *BigDecimal) DoubleValue() float64 {
	f, _ := new(big.Rat).SetFrac(d.unscaled, big.NewInt(1)).Float64()
	if d.scale == 0 {
		return f
	}
	r := new(big.Rat).SetInt(d.unscaled)
	if d.scale > 0 {
		r.Quo(r, new(big.Rat).SetInt(pow10(int64(d.scale))))
	} else {
		r.Mul(r, new(big.Rat).SetInt(pow10(-int64(d.scale))))
	}
	f, _ = r.Float64()
	return f
}

func (d *BigDecimal) FloatValue() float32 {
	r := new(big.Rat).SetInt(d.unscaled)
	if d.scale > 0 {
		r.Quo(r, new(big.Rat).SetInt(pow10(int64(d.scale))))
	} else if d.scale < 0 {
		r.Mul(r, new(big.Rat).SetInt(pow10(-int64(d.scale))))
	}
	f, _ := r.Float32()
	return f
}

// BigInteger is java.math.BigInteger. Values are immutable.
type BigInteger struct{ v *big.Int }

// The BigInteger constants.
var (
	BigIntegerZero = &BigInteger{big.NewInt(0)}
	BigIntegerOne  = &BigInteger{big.NewInt(1)}
	BigIntegerTwo  = &BigInteger{big.NewInt(2)}
	BigIntegerTen  = &BigInteger{big.NewInt(10)}
)

func (b *BigInteger) Class_() *Class { return bigIntegerClass }

// BigIntegerValueOf is BigInteger.valueOf(long).
func BigIntegerValueOf(v int64) *BigInteger { return &BigInteger{big.NewInt(v)} }

// NewBigIntegerString is `new BigInteger(String)`.
func NewBigIntegerString(s string) *BigInteger { return NewBigIntegerRadix(s, 10) }

// NewBigIntegerRadix is `new BigInteger(String, int)`.
func NewBigIntegerRadix(s string, radix int32) *BigInteger {
	if s == NullString {
		panic(NewNullPointerException(NullString))
	}
	body := strings.TrimPrefix(s, "+")
	if body == "" || strings.HasPrefix(body, "+") || strings.HasPrefix(body, "_") || strings.ContainsAny(body, "_ ") {
		if s == "" {
			panic(NewNumberFormatException("Zero length BigInteger"))
		}
		panic(NewNumberFormatException("For input string: \"" + s + "\""))
	}
	v, ok := new(big.Int).SetString(body, int(radix))
	if !ok {
		panic(NewNumberFormatException("For input string: \"" + s + "\""))
	}
	return &BigInteger{v}
}

func needBI(b *BigInteger) *BigInteger {
	if b == nil {
		panic(NewNullPointerException(NullString))
	}
	return b
}

func (b *BigInteger) Add(o *BigInteger) *BigInteger {
	return &BigInteger{new(big.Int).Add(b.v, needBI(o).v)}
}
func (b *BigInteger) Subtract(o *BigInteger) *BigInteger {
	return &BigInteger{new(big.Int).Sub(b.v, needBI(o).v)}
}
func (b *BigInteger) Multiply(o *BigInteger) *BigInteger {
	return &BigInteger{new(big.Int).Mul(b.v, needBI(o).v)}
}
func (b *BigInteger) Divide(o *BigInteger) *BigInteger {
	if needBI(o).v.Sign() == 0 {
		panic(NewArithmeticException("BigInteger divide by zero"))
	}
	return &BigInteger{new(big.Int).Quo(b.v, o.v)}
}
func (b *BigInteger) Remainder(o *BigInteger) *BigInteger {
	if needBI(o).v.Sign() == 0 {
		panic(NewArithmeticException("BigInteger divide by zero"))
	}
	return &BigInteger{new(big.Int).Rem(b.v, o.v)}
}
func (b *BigInteger) Mod(o *BigInteger) *BigInteger {
	if needBI(o).v.Sign() <= 0 {
		panic(NewArithmeticException("BigInteger: modulus not positive"))
	}
	return &BigInteger{new(big.Int).Mod(b.v, o.v)}
}
func (b *BigInteger) Pow(n int32) *BigInteger {
	if n < 0 {
		panic(NewArithmeticException("Negative exponent"))
	}
	return &BigInteger{new(big.Int).Exp(b.v, big.NewInt(int64(n)), nil)}
}
func (b *BigInteger) Negate() *BigInteger { return &BigInteger{new(big.Int).Neg(b.v)} }
func (b *BigInteger) Abs() *BigInteger    { return &BigInteger{new(big.Int).Abs(b.v)} }
func (b *BigInteger) Signum() int32       { return int32(b.v.Sign()) }
func (b *BigInteger) Gcd(o *BigInteger) *BigInteger {
	return &BigInteger{new(big.Int).GCD(nil, nil, new(big.Int).Abs(b.v), new(big.Int).Abs(needBI(o).v))}
}
func (b *BigInteger) Max(o *BigInteger) *BigInteger {
	if b.v.Cmp(needBI(o).v) >= 0 {
		return b
	}
	return o
}
func (b *BigInteger) Min(o *BigInteger) *BigInteger {
	if b.v.Cmp(needBI(o).v) <= 0 {
		return b
	}
	return o
}
func (b *BigInteger) CompareTo(other any) int32 {
	o, ok := nonNullArg(other).(*BigInteger)
	if !ok {
		panic(classCast(other, bigIntegerClass))
	}
	return int32(b.v.Cmp(o.v))
}
func (b *BigInteger) Equals(other any) bool {
	o, ok := other.(*BigInteger)
	return ok && o.v.Cmp(b.v) == 0
}
func (b *BigInteger) HashCode() int32              { return bigIntHash(b.v) }
func (b *BigInteger) ToString() string             { return b.v.String() }
func (b *BigInteger) ToStringRadix(r int32) string { return b.v.Text(int(r)) }
func (b *BigInteger) LongValue() int64             { return lowBits(b.v) }
func (b *BigInteger) IntValue() int32              { return int32(lowBits(b.v)) }
func (b *BigInteger) DoubleValue() float64 {
	f, _ := new(big.Float).SetInt(b.v).Float64()
	return f
}
func (b *BigInteger) FloatValue() float32 {
	f, _ := new(big.Float).SetInt(b.v).Float32()
	return f
}
func (b *BigInteger) BitLength() int32 {
	if b.v.Sign() < 0 {
		return int32(new(big.Int).Not(b.v).BitLen())
	}
	return int32(b.v.BitLen())
}
func (b *BigInteger) LongValueExact() int64 {
	if !b.v.IsInt64() {
		panic(NewArithmeticException("BigInteger out of long range"))
	}
	return b.v.Int64()
}
func (b *BigInteger) IntValueExact() int32 {
	if !b.v.IsInt64() || b.v.Int64() != int64(int32(b.v.Int64())) {
		panic(NewArithmeticException("BigInteger out of int range"))
	}
	return int32(b.v.Int64())
}
