// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

// A port of fdlibm 5.3, the C library java.lang.StrictMath is specified
// as, from Sun's original sources (https://netlib.org/fdlibm/, files
// e_exp.c e_log.c e_log10.c e_pow.c e_atan2.c e_asin.c e_acos.c
// e_hypot.c e_sinh.c e_cosh.c e_rem_pio2.c k_rem_pio2.c k_sin.c k_cos.c
// k_tan.c s_sin.c s_cos.c s_tan.c s_atan.c s_cbrt.c s_tanh.c s_expm1.c
// s_log1p.c s_scalbn.c), whose notice is:
//
//	Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
//	Developed at SunSoft, a Sun Microsystems, Inc. business.
//	Permission to use, copy, modify, and distribute this software is
//	freely granted, provided that this notice is preserved.
//
// The JDK's Math.exp, log, pow and the rest give StrictMath's bits on
// the HotSpot builds measured (gen/fdlibm/Measure.java: 200,000 inputs
// each, no difference but for sin and cos), and Go's math package does
// not: its algorithms differ, and on arm64 its compiler fuses
// multiply-adds. Every product that feeds a sum is therefore written
// mul(a, b), which Go's specification says rounds and so forbids
// fusion. TestFdlibmAgainstJDK compares each function with StrictMath
// on recorded inputs.

// mul is a*b with the product rounded before it meets a following
// addition. Go's compiler may fuse a multiply and an add (arm64 does,
// whatever the explicit conversions, wherever a product is added or
// subtracted); a call that is not inlined cannot be fused into. fdlibm's
// results depend on every product being rounded, as Java's strict
// arithmetic does.
//
//go:noinline
func mul(a, b float64) float64 { return a * b }

func hiWord(x float64) int32  { return int32(math.Float64bits(x) >> 32) }
func loWord(x float64) uint32 { return uint32(math.Float64bits(x)) }

func withHi(x float64, hi int32) float64 {
	return math.Float64frombits(uint64(uint32(hi))<<32 | math.Float64bits(x)&0xFFFFFFFF)
}

func withLo(x float64, lo uint32) float64 {
	return math.Float64frombits(math.Float64bits(x)&^0xFFFFFFFF | uint64(lo))
}

func fromWords(hi int32, lo uint32) float64 {
	return math.Float64frombits(uint64(uint32(hi))<<32 | uint64(lo))
}

// fdScalbn is s_scalbn.c.
func fdScalbn(x float64, n int32) float64 {
	const (
		two54  = 1.80143985094819840000e+16
		twom54 = 5.55111512312578270212e-17
		huge   = 1.0e+300
		tiny   = 1.0e-300
	)
	hx := hiWord(x)
	lx := int32(loWord(x))
	k := (hx & 0x7ff00000) >> 20
	if k == 0 {
		if (lx | (hx & 0x7fffffff)) == 0 {
			return x
		}
		x *= two54
		hx = hiWord(x)
		k = ((hx & 0x7ff00000) >> 20) - 54
		if n < -50000 {
			return tiny * x
		}
	}
	if k == 0x7ff {
		return x + x
	}
	k = k + n
	if k > 0x7fe {
		return huge * math.Copysign(huge, x)
	}
	if k > 0 {
		return withHi(x, (hx&-0x7ff00001)|(k<<20))
	}
	if k <= -54 {
		if n > 50000 {
			return huge * math.Copysign(huge, x)
		}
		return tiny * math.Copysign(tiny, x)
	}
	k += 54
	x = withHi(x, (hx&-0x7ff00001)|(k<<20))
	return x * twom54
}

// FdExp is StrictMath.exp (e_exp.c).
func FdExp(x float64) float64 {
	const (
		one        = 1.0
		huge       = 1.0e+300
		twom1000   = 9.33263618503218878990e-302
		oThreshold = 7.09782712893383973096e+02
		uThreshold = -7.45133219101941108420e+02
		ln2HI      = 6.93147180369123816490e-01
		ln2LO      = 1.90821492927058770002e-10
		invln2     = 1.44269504088896338700e+00
		p1         = 1.66666666666666019037e-01
		p2         = -2.77777777770155933842e-03
		p3         = 6.61375632143793436117e-05
		p4         = -1.65339022054652515390e-06
		p5         = 4.13813679705723846039e-08
	)
	var y, hi, lo, c, t float64
	var k int32
	hx := uint32(hiWord(x))
	xsb := int32(hx>>31) & 1
	hx &= 0x7fffffff
	if hx >= 0x40862E42 { // |x| >= 709.78...
		if hx >= 0x7ff00000 {
			if (hx&0xfffff)|loWord(x) != 0 {
				return x + x // NaN
			}
			if xsb == 0 {
				return x
			}
			return 0.0 // exp(-inf) = 0
		}
		if x > oThreshold {
			return math.Inf(1) // overflow
		}
		if x < uThreshold {
			return 0 // underflow
		}
	}
	if hx > 0x3fd62e42 { // |x| > 0.5 ln2
		if hx < 0x3FF0A2B2 { // and |x| < 1.5 ln2
			if xsb == 0 {
				hi = x - ln2HI
				lo = ln2LO
			} else {
				hi = x + ln2HI
				lo = -ln2LO
			}
			k = 1 - xsb - xsb
		} else {
			half := 0.5
			if xsb != 0 {
				half = -0.5
			}
			k = int32(mul(invln2, x) + half)
			t = float64(k)
			hi = x - mul(t, ln2HI)
			lo = mul(t, ln2LO)
		}
		x = hi - lo
	} else if hx < 0x3e300000 { // |x| < 2**-28
		return one + x
	} else {
		k = 0
	}
	t = mul(x, x)
	c = x - mul(t, (p1+mul(t, (p2+mul(t, (p3+mul(t, (p4+mul(t, p5)))))))))
	if k == 0 {
		return one - (mul(x, c)/(c-2.0) - x)
	}
	y = one - ((lo - mul(x, c)/(2.0-c)) - hi)
	if k >= -1021 {
		return withHi(y, hiWord(y)+(k<<20))
	}
	y = withHi(y, hiWord(y)+((k+1000)<<20))
	return y * twom1000
}

// FdLog is StrictMath.log (e_log.c).
func FdLog(x float64) float64 {
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		two54 = 1.80143985094819840000e+16
		lg1   = 6.666666666666735130e-01
		lg2   = 3.999999999940941908e-01
		lg3   = 2.857142874366239149e-01
		lg4   = 2.222219843214978396e-01
		lg5   = 1.818357216161805012e-01
		lg6   = 1.531383769920937332e-01
		lg7   = 1.479819860511658591e-01
	)
	hx := hiWord(x)
	lx := loWord(x)
	k := int32(0)
	if hx < 0x00100000 { // x < 2**-1022
		if uint32(hx&0x7fffffff)|lx == 0 {
			return math.Inf(-1) // log(+-0) = -inf
		}
		if hx < 0 {
			return canonicalNaN() // log(-#) = NaN
		}
		k -= 54
		x *= two54 // subnormal: scale up
		hx = hiWord(x)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000fffff
	i := (hx + 0x95f64) & 0x100000
	x = withHi(x, hx|(i^0x3ff00000)) // normalize x or x/2
	k += i >> 20
	f := x - 1.0
	if (0x000fffff & (2 + hx)) < 3 { // |f| < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			dk := float64(k)
			return mul(dk, ln2Hi) + mul(dk, ln2Lo)
		}
		r := mul(mul(f, f), (0.5 - mul(0.33333333333333333, f)))
		if k == 0 {
			return f - r
		}
		dk := float64(k)
		return mul(dk, ln2Hi) - ((r - mul(dk, ln2Lo)) - f)
	}
	s := f / (2.0 + f)
	dk := float64(k)
	z := mul(s, s)
	i = hx - 0x6147a
	w := mul(z, z)
	j := 0x6b851 - hx
	t1 := mul(w, (lg2 + mul(w, (lg4+mul(w, lg6)))))
	t2 := mul(z, (lg1 + mul(w, (lg3+mul(w, (lg5+mul(w, lg7)))))))
	i |= j
	r := t2 + t1
	if i > 0 {
		hfsq := mul(mul(0.5, f), f)
		if k == 0 {
			return f - (hfsq - mul(s, (hfsq+r)))
		}
		return mul(dk, ln2Hi) - ((hfsq - (mul(s, (hfsq+r)) + mul(dk, ln2Lo))) - f)
	}
	if k == 0 {
		return f - mul(s, (f-r))
	}
	return mul(dk, ln2Hi) - ((mul(s, (f-r)) - mul(dk, ln2Lo)) - f)
}

// FdLog10 is StrictMath.log10 (e_log10.c).
func FdLog10(x float64) float64 {
	const (
		two54    = 1.80143985094819840000e+16
		ivln10   = 4.34294481903251816668e-01
		log102hi = 3.01029995663611771306e-01
		log102lo = 3.69423907715893078616e-13
	)
	hx := hiWord(x)
	lx := loWord(x)
	k := int32(0)
	if hx < 0x00100000 {
		if uint32(hx&0x7fffffff)|lx == 0 {
			return math.Inf(-1)
		}
		if hx < 0 {
			return canonicalNaN()
		}
		k -= 54
		x *= two54
		hx = hiWord(x)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	i := int32((uint32(k) & 0x80000000) >> 31)
	hx = (hx & 0x000fffff) | ((0x3ff - i) << 20)
	y := float64(k + i)
	x = withHi(x, hx)
	z := mul(y, log102lo) + mul(ivln10, FdLog(x))
	return z + mul(y, log102hi)
}

// FdExpm1 is StrictMath.expm1 (s_expm1.c).
func FdExpm1(x float64) float64 {
	const (
		one        = 1.0
		huge       = 1.0e+300
		tiny       = 1.0e-300
		oThreshold = 7.09782712893383973096e+02
		ln2Hi      = 6.93147180369123816490e-01
		ln2Lo      = 1.90821492927058770002e-10
		invln2     = 1.44269504088896338700e+00
		q1         = -3.33333333333331316428e-02
		q2         = 1.58730158725481460165e-03
		q3         = -7.93650757867487942473e-05
		q4         = 4.00821782732936239552e-06
		q5         = -2.01099218183624371326e-07
	)
	var y, hi, lo, c, t, e, hxs, hfx, r1 float64
	var k int32
	hx := uint32(hiWord(x))
	xsb := hx & 0x80000000
	hx &= 0x7fffffff
	if hx >= 0x4043687A { // |x| >= 56*ln2
		if hx >= 0x40862E42 { // |x| >= 709.78...
			if hx >= 0x7ff00000 {
				if (hx&0xfffff)|loWord(x) != 0 {
					return x + x // NaN
				}
				if xsb == 0 {
					return x
				}
				return -1.0
			}
			if x > oThreshold {
				return math.Inf(1)
			}
		}
		if xsb != 0 { // x < -56*ln2, return -1.0 with inexact
			if x+tiny < 0.0 {
				return tiny - one
			}
		}
	}
	if hx > 0x3fd62e42 { // |x| > 0.5 ln2
		if hx < 0x3FF0A2B2 { // and |x| < 1.5 ln2
			if xsb == 0 {
				hi = x - ln2Hi
				lo = ln2Lo
				k = 1
			} else {
				hi = x + ln2Hi
				lo = -ln2Lo
				k = -1
			}
		} else {
			half := 0.5
			if xsb != 0 {
				half = -0.5
			}
			k = int32(mul(invln2, x) + half)
			t = float64(k)
			hi = x - mul(t, ln2Hi)
			lo = mul(t, ln2Lo)
		}
		x = hi - lo
		c = (hi - x) - lo
	} else if hx < 0x3c900000 { // |x| < 2**-54
		t = huge + x
		return x - (t - (huge + x))
	} else {
		k = 0
	}
	hfx = mul(0.5, x)
	hxs = mul(x, hfx)
	r1 = one + mul(hxs, (q1+mul(hxs, (q2+mul(hxs, (q3+mul(hxs, (q4+mul(hxs, q5)))))))))
	t = 3.0 - mul(r1, hfx)
	e = mul(hxs, ((r1 - t) / (6.0 - mul(x, t))))
	if k == 0 {
		return x - (mul(x, e) - hxs)
	}
	e = mul(x, e-c) - c
	e -= hxs
	if k == -1 {
		return mul(0.5, (x-e)) - 0.5
	}
	if k == 1 {
		if x < -0.25 {
			return mul(-2.0, e-(x+0.5))
		}
		return one + mul(2.0, (x-e))
	}
	if k <= -2 || k > 56 { // suffice to return exp(x)-1
		y = one - (e - x)
		y = withHi(y, hiWord(y)+(k<<20))
		return y - one
	}
	t = one
	if k < 20 {
		t = withHi(t, 0x3ff00000-(0x200000>>uint(k))) // t = 1-2^-k
		y = t - (e - x)
		y = withHi(y, hiWord(y)+(k<<20))
	} else {
		t = withHi(t, (0x3ff-k)<<20) // 2^-k
		y = x - (e + t)
		y += one
		y = withHi(y, hiWord(y)+(k<<20))
	}
	return y
}

// FdLog1p is StrictMath.log1p (s_log1p.c).
func FdLog1p(x float64) float64 {
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		two54 = 1.80143985094819840000e+16
		lp1   = 6.666666666666735130e-01
		lp2   = 3.999999999940941908e-01
		lp3   = 2.857142874366239149e-01
		lp4   = 2.222219843214978396e-01
		lp5   = 1.818357216161805012e-01
		lp6   = 1.531383769920937332e-01
		lp7   = 1.479819860511658591e-01
	)
	var hfsq, f, c, s, z, r, u float64
	var k, hu int32
	hx := hiWord(x)
	ax := hx & 0x7fffffff
	k = 1
	if hx < 0x3FDA827A { // x < 0.41422
		if ax >= 0x3ff00000 { // x <= -1.0
			if x == -1.0 {
				return math.Inf(-1) // log1p(-1) = -inf
			}
			return canonicalNaN() // log1p(x<-1) = NaN
		}
		if ax < 0x3e200000 { // |x| < 2**-29
			if two54+x > 0 && ax < 0x3c900000 { // |x| < 2**-54
				return x
			}
			return x - mul(mul(x, x), 0.5)
		}
		if hx > 0 || hx <= -0x402d413d { // sqrt(2)/2 <= 1+x < sqrt(2)  (0xbfd2bec3 as int32)
			k = 0
			f = x
			hu = 1
		}
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	if k != 0 {
		if hx < 0x43400000 {
			u = 1.0 + x
			hu = hiWord(u)
			k = (hu >> 20) - 1023
			if k > 0 {
				c = 1.0 - (u - x)
			} else {
				c = x - (u - 1.0)
			}
			c /= u
		} else {
			u = x
			hu = hiWord(u)
			k = (hu >> 20) - 1023
			c = 0
		}
		hu &= 0x000fffff
		if hu < 0x6a09e {
			u = withHi(u, hu|0x3ff00000) // normalize u
		} else {
			k += 1
			u = withHi(u, hu|0x3fe00000) // normalize u/2
			hu = (0x00100000 - hu) >> 2
		}
		f = u - 1.0
	}
	hfsq = mul(mul(0.5, f), f)
	if hu == 0 { // |f| < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			c += mul(float64(k), ln2Lo)
			return mul(float64(k), ln2Hi) + c
		}
		r = mul(hfsq, (1.0 - mul(0.66666666666666666, f)))
		if k == 0 {
			return f - r
		}
		return mul(float64(k), ln2Hi) - ((r - (mul(float64(k), ln2Lo) + c)) - f)
	}
	s = f / (2.0 + f)
	z = mul(s, s)
	r = mul(z, (lp1 + mul(z, (lp2+mul(z, (lp3+mul(z, (lp4+mul(z, (lp5+mul(z, (lp6+mul(z, lp7)))))))))))))
	if k == 0 {
		return f - (hfsq - mul(s, (hfsq+r)))
	}
	return mul(float64(k), ln2Hi) - ((hfsq - (mul(s, (hfsq+r)) + (mul(float64(k), ln2Lo) + c))) - f)
}

// FdAtan is StrictMath.atan (s_atan.c).
func FdAtan(x float64) float64 {
	atanhi := [...]float64{
		4.63647609000806093515e-01, // atan(0.5)hi
		7.85398163397448278999e-01, // atan(1.0)hi
		9.82793723247329054082e-01, // atan(1.5)hi
		1.57079632679489655800e+00, // atan(inf)hi
	}
	atanlo := [...]float64{
		2.26987774529616870924e-17, // atan(0.5)lo
		3.06161699786838301793e-17, // atan(1.0)lo
		1.39033110312309984516e-17, // atan(1.5)lo
		6.12323399573676603587e-17, // atan(inf)lo
	}
	aT := [...]float64{
		3.33333333333329318027e-01,
		-1.99999999998764832476e-01,
		1.42857142725034663711e-01,
		-1.11111104054623557880e-01,
		9.09088713343650656196e-02,
		-7.69187620504482999495e-02,
		6.66107313738753120669e-02,
		-5.83357013379057348645e-02,
		4.97687799461593236017e-02,
		-3.65315727442169155270e-02,
		1.62858201153657823623e-02,
	}
	const (
		one  = 1.0
		huge = 1.0e300
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	var id int
	if ix >= 0x44100000 { // if |x| >= 2^66
		if ix > 0x7ff00000 || (ix == 0x7ff00000 && loWord(x) != 0) {
			return x + x // NaN
		}
		if hx > 0 {
			return atanhi[3] + atanlo[3]
		}
		return -atanhi[3] - atanlo[3]
	}
	if ix < 0x3fdc0000 { // |x| < 0.4375
		if ix < 0x3e200000 { // |x| < 2^-29
			return x // x with inexact if x != 0
		}
		id = -1
	} else {
		x = math.Abs(x)
		if ix < 0x3ff30000 { // |x| < 1.1875
			if ix < 0x3fe60000 { // 7/16 <= |x| < 11/16
				id = 0
				x = (mul(2.0, x) - one) / (2.0 + x)
			} else { // 11/16 <= |x| < 19/16
				id = 1
				x = (x - one) / (x + one)
			}
		} else {
			if ix < 0x40038000 { // |x| < 2.4375
				id = 2
				x = (x - 1.5) / (one + mul(1.5, x))
			} else { // 2.4375 <= |x| < 2^66
				id = 3
				x = -1.0 / x
			}
		}
	}
	z := mul(x, x)
	w := mul(z, z)
	s1 := mul(z, aT[0]+mul(w, aT[2]+mul(w, aT[4]+mul(w, aT[6]+mul(w, aT[8]+mul(w, aT[10]))))))
	s2 := mul(w, aT[1]+mul(w, aT[3]+mul(w, aT[5]+mul(w, aT[7]+mul(w, aT[9])))))
	if id < 0 {
		return x - mul(x, s1+s2)
	}
	z = atanhi[id] - ((mul(x, s1+s2) - atanlo[id]) - x)
	if hx < 0 {
		return -z
	}
	return z
}

// FdAsin is StrictMath.asin (e_asin.c).
func FdAsin(x float64) float64 {
	const (
		one    = 1.0
		huge   = 1.000e+300
		pio2Hi = 1.57079632679489655800e+00
		pio2Lo = 6.12323399573676603587e-17
		pio4Hi = 7.85398163397448278999e-01
		ps0    = 1.66666666666666657415e-01
		ps1    = -3.25565818622400915405e-01
		ps2    = 2.01212532134862925881e-01
		ps3    = -4.00555345006794114027e-02
		ps4    = 7.91534994289814532176e-04
		ps5    = 3.47933107596021167570e-05
		qs1    = -2.40339491173441421878e+00
		qs2    = 2.02094576023350569471e+00
		qs3    = -6.88283971605453293030e-01
		qs4    = 7.70381505559019352791e-02
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 { // |x| >= 1
		if (uint32(ix-0x3ff00000) | loWord(x)) == 0 { // asin(1) = +-pi/2 with inexact
			return mul(x, pio2Hi) + mul(x, pio2Lo)
		}
		return (x - x) / (x - x) // asin(|x| > 1) is NaN; a NaN propagates
	} else if ix < 0x3fe00000 { // |x| < 0.5
		if ix < 0x3e400000 { // if |x| < 2**-27
			return x // return x with inexact if x != 0
		}
		t := mul(x, x)
		p := mul(t, ps0+mul(t, ps1+mul(t, ps2+mul(t, ps3+mul(t, ps4+mul(t, ps5))))))
		q := one + mul(t, qs1+mul(t, qs2+mul(t, qs3+mul(t, qs4))))
		w := p / q
		return x + mul(x, w)
	}
	// 1 > |x| >= 0.5
	w := one - math.Abs(x)
	t := mul(w, 0.5)
	p := mul(t, ps0+mul(t, ps1+mul(t, ps2+mul(t, ps3+mul(t, ps4+mul(t, ps5))))))
	q := one + mul(t, qs1+mul(t, qs2+mul(t, qs3+mul(t, qs4))))
	s := math.Sqrt(t)
	if ix >= 0x3FEF3333 { // if |x| > 0.975
		w = p / q
		t = pio2Hi - (mul(2.0, s+mul(s, w)) - pio2Lo)
	} else {
		w = withLo(s, 0)
		c := (t - mul(w, w)) / (s + w)
		r := p / q
		p = mul(mul(2.0, s), r) - (pio2Lo - mul(2.0, c))
		q = pio4Hi - mul(2.0, w)
		t = pio4Hi - (p - q)
	}
	if hx > 0 {
		return t
	}
	return -t
}

// FdAcos is StrictMath.acos (e_acos.c).
func FdAcos(x float64) float64 {
	const (
		one    = 1.0
		pi     = 3.14159265358979311600e+00
		pio2Hi = 1.57079632679489655800e+00
		pio2Lo = 6.12323399573676603587e-17
		ps0    = 1.66666666666666657415e-01
		ps1    = -3.25565818622400915405e-01
		ps2    = 2.01212532134862925881e-01
		ps3    = -4.00555345006794114027e-02
		ps4    = 7.91534994289814532176e-04
		ps5    = 3.47933107596021167570e-05
		qs1    = -2.40339491173441421878e+00
		qs2    = 2.02094576023350569471e+00
		qs3    = -6.88283971605453293030e-01
		qs4    = 7.70381505559019352791e-02
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 { // |x| >= 1
		if (uint32(ix-0x3ff00000) | loWord(x)) == 0 { // |x| == 1
			if hx > 0 {
				return 0.0 // acos(1) = 0
			}
			return pi + mul(2.0, pio2Lo) // acos(-1) = pi
		}
		return (x - x) / (x - x) // acos(|x| > 1) is NaN; a NaN propagates
	}
	if ix < 0x3fe00000 { // |x| < 0.5
		if ix <= 0x3c600000 {
			return pio2Hi + pio2Lo // if |x| < 2**-57
		}
		z := mul(x, x)
		p := mul(z, ps0+mul(z, ps1+mul(z, ps2+mul(z, ps3+mul(z, ps4+mul(z, ps5))))))
		q := one + mul(z, qs1+mul(z, qs2+mul(z, qs3+mul(z, qs4))))
		r := p / q
		return pio2Hi - (x - (pio2Lo - mul(x, r)))
	} else if hx < 0 { // x < -0.5
		z := mul(one+x, 0.5)
		p := mul(z, ps0+mul(z, ps1+mul(z, ps2+mul(z, ps3+mul(z, ps4+mul(z, ps5))))))
		q := one + mul(z, qs1+mul(z, qs2+mul(z, qs3+mul(z, qs4))))
		s := math.Sqrt(z)
		r := p / q
		w := mul(r, s) - pio2Lo
		return pi - mul(2.0, s+w)
	}
	// x > 0.5
	z := mul(one-x, 0.5)
	s := math.Sqrt(z)
	df := withLo(s, 0)
	c := (z - mul(df, df)) / (s + df)
	p := mul(z, ps0+mul(z, ps1+mul(z, ps2+mul(z, ps3+mul(z, ps4+mul(z, ps5))))))
	q := one + mul(z, qs1+mul(z, qs2+mul(z, qs3+mul(z, qs4))))
	r := p / q
	w := mul(r, s) + c
	return mul(2.0, df+w)
}

// FdAtan2 is StrictMath.atan2 (e_atan2.c).
func FdAtan2(y, x float64) float64 {
	const (
		tiny = 1.0e-300
		piO4 = 7.8539816339744827900e-01
		piO2 = 1.5707963267948965580e+00
		pi   = 3.1415926535897931160e+00
		piLo = 1.2246467991473531772e-16
	)
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	lx := loWord(x)
	hy := hiWord(y)
	iy := hy & 0x7fffffff
	ly := loWord(y)
	if uint32(ix)|((lx|-lx)>>31) > 0x7ff00000 || uint32(iy)|((ly|-ly)>>31) > 0x7ff00000 { // x or y is NaN
		return x + y
	}
	if uint32(hx-0x3ff00000)|lx == 0 { // x = 1.0
		return FdAtan(y)
	}
	m := ((hy >> 31) & 1) | ((hx >> 30) & 2) // 2*sign(x)+sign(y)
	// when y = 0
	if uint32(iy)|ly == 0 {
		switch m {
		case 0, 1:
			return y // atan(+-0, +anything) = +-0
		case 2:
			return pi + tiny // atan(+0, -anything) = pi
		case 3:
			return -pi - tiny // atan(-0, -anything) = -pi
		}
	}
	// when x = 0
	if uint32(ix)|lx == 0 {
		if hy < 0 {
			return -piO2 - tiny
		}
		return piO2 + tiny
	}
	// when x is INF
	if ix == 0x7ff00000 {
		if iy == 0x7ff00000 {
			switch m {
			case 0:
				return piO4 + tiny // atan(+INF, +INF)
			case 1:
				return -piO4 - tiny // atan(-INF, +INF)
			case 2:
				return mul(3.0, piO4) + tiny // atan(+INF, -INF)
			case 3:
				return -mul(3.0, piO4) - tiny // atan(-INF, -INF)
			}
		} else {
			switch m {
			case 0:
				return 0.0 // atan(+..., +INF)
			case 1:
				return math.Copysign(0, -1) // atan(-..., +INF)
			case 2:
				return pi + tiny // atan(+..., -INF)
			case 3:
				return -pi - tiny // atan(-..., -INF)
			}
		}
	}
	// when y is INF
	if iy == 0x7ff00000 {
		if hy < 0 {
			return -piO2 - tiny
		}
		return piO2 + tiny
	}
	// compute y/x
	k := (iy - ix) >> 20
	var z float64
	if k > 60 { // |y/x| > 2**60
		z = piO2 + mul(0.5, piLo)
	} else if hx < 0 && k < -60 { // 0 > |y|/x > -2**-60
		z = 0.0
	} else { // safe to do y/x
		z = FdAtan(math.Abs(y / x))
	}
	switch m {
	case 0:
		return z // atan(+,+)
	case 1:
		return withHi(z, hiWord(z)^-0x80000000) // atan(-,+)
	case 2:
		return pi - (z - piLo) // atan(+,-)
	}
	return (z - piLo) - pi // atan(-,-)
}

// FdHypot is StrictMath.hypot (e_hypot.c).
func FdHypot(x, y float64) float64 {
	var a, b, t1, t2, y1, y2, w float64
	var k int32
	ha := hiWord(x) & 0x7fffffff // high word of x
	hb := hiWord(y) & 0x7fffffff // high word of y
	if hb > ha {
		a, b = y, x
		ha, hb = hb, ha
	} else {
		a, b = x, y
	}
	a = withHi(a, ha) // a <- |a|
	b = withHi(b, hb) // b <- |b|
	if ha-hb > 0x3c00000 {
		return a + b // x/y > 2**60
	}
	if ha > 0x5f300000 { // a > 2**500
		if ha >= 0x7ff00000 { // Inf or NaN
			w = a + b // for sNaN
			if uint32(ha&0xfffff)|loWord(a) == 0 {
				w = a
			}
			if uint32(hb^0x7ff00000)|loWord(b) == 0 {
				w = b
			}
			return w
		}
		// scale a and b by 2**-600
		ha -= 0x25800000
		hb -= 0x25800000
		k += 600
		a = withHi(a, ha)
		b = withHi(b, hb)
	}
	if hb < 0x20b00000 { // b < 2**-500
		if hb <= 0x000fffff { // subnormal b or 0
			if uint32(hb)|loWord(b) == 0 {
				return a
			}
			t1 = withHi(0, 0x7fd00000) // t1 = 2^1022
			b *= t1
			a *= t1
			k -= 1022
		} else { // scale a and b by 2^600
			ha += 0x25800000 // a *= 2^600
			hb += 0x25800000 // b *= 2^600
			k -= 600
			a = withHi(a, ha)
			b = withHi(b, hb)
		}
	}
	// medium size a and b
	w = a - b
	if w > b {
		t1 = withHi(0, ha)
		t2 = a - t1
		w = math.Sqrt(mul(t1, t1) - (mul(b, -b) - mul(t2, a+t1)))
	} else {
		a = a + a
		y1 = withHi(0, hb)
		y2 = b - y1
		t1 = withHi(0, ha+0x00100000)
		t2 = a - t1
		w = math.Sqrt(mul(t1, y1) - (mul(w, -w) - (mul(t1, y2) + mul(t2, b))))
	}
	if k != 0 {
		t1 = 1.0
		t1 = withHi(t1, hiWord(t1)+(k<<20))
		return t1 * w
	}
	return w
}

// FdCbrt is StrictMath.cbrt (s_cbrt.c).
func FdCbrt(x float64) float64 {
	const (
		b1 = 715094163                   // (682-0.03306235651)*2**20
		b2 = 696219795                   // (664-0.03306235651)*2**20
		c  = 5.42857142857142815906e-01  // 19/35
		d  = -7.05306122448979611050e-01 // -864/1225
		e  = 1.41428571428571436819e+00  // 99/70
		f  = 1.60714285714285720630e+00  // 45/28
		g  = 3.57142857142857150787e-01  // 5/14
	)
	hx := uint32(hiWord(x)) // high word of x
	sign := hx & 0x80000000 // sign = sign(x)
	hx ^= sign
	if hx >= 0x7ff00000 {
		return x + x // cbrt(NaN, INF) is itself
	}
	if hx|loWord(x) == 0 {
		return x // cbrt(0) is itself
	}
	x = withHi(x, int32(hx)) // x <- |x|
	// rough cbrt to 5 bits
	var t float64
	if hx < 0x00100000 { // subnormal number
		t = withHi(0, 0x43500000) // set t = 2**54
		t *= x
		t = withHi(t, int32(uint32(hiWord(t))/3+b2))
	} else {
		t = withHi(0, int32(hx/3+b1))
	}
	// new cbrt to 23 bits
	r := mul(t, t) / x
	s := c + mul(r, t)
	t *= g + f/(s+e+d/s)
	// chop to 20 bits and make it larger than cbrt(x)
	t = withLo(t, 0)
	t = withHi(t, hiWord(t)+1)
	// one step newton iteration to 53 bits with error less than 0.667 ulps
	s = mul(t, t) // t*t is exact
	r = x / s
	w := t + t
	r = (r - t) / (w + r) // r-s is exact
	t = t + mul(t, r)
	// retore the sign bit
	return withHi(t, int32(uint32(hiWord(t))|sign))
}

// FdSinh is StrictMath.sinh (e_sinh.c).
func FdSinh(x float64) float64 {
	const (
		one   = 1.0
		shuge = 1.0e307
	)
	jx := hiWord(x)
	ix := jx & 0x7fffffff
	if ix >= 0x7ff00000 {
		return x + x // sinh of NaN or Inf is x+x
	}
	h := 0.5
	if jx < 0 {
		h = -h
	}
	if ix < 0x40360000 { // |x| < 22
		if ix < 0x3e300000 { // |x| < 2**-28
			return x // sinh(tiny) = tiny with inexact
		}
		t := FdExpm1(math.Abs(x))
		if ix < 0x3ff00000 {
			return mul(h, mul(2.0, t)-mul(t, t)/(t+one))
		}
		return mul(h, t+t/(t+one))
	}
	// |x| in [22, log(maxdouble)] return 0.5*exp(|x|)
	if ix < 0x40862E42 {
		return mul(h, FdExp(math.Abs(x)))
	}
	// |x| in [log(maxdouble), overflowthresold]
	lx := loWord(x)
	if ix < 0x408633CE || (ix == 0x408633ce && lx <= 0x8fb9f87d) {
		w := FdExp(mul(0.5, math.Abs(x)))
		t := mul(h, w)
		return mul(t, w)
	}
	// |x| > overflowthresold, sinh(x) overflow
	return mul(x, shuge)
}

// FdCosh is StrictMath.cosh (e_cosh.c).
func FdCosh(x float64) float64 {
	const (
		one  = 1.0
		half = 0.5
		huge = 1.0e300
	)
	ix := hiWord(x) & 0x7fffffff
	if ix >= 0x7ff00000 {
		return x * x // x is INF or NaN
	}
	// |x| in [0,0.5*ln2], return 1+expm1(|x|)^2/(2*exp(|x|))
	if ix < 0x3fd62e43 {
		t := FdExpm1(math.Abs(x))
		w := one + t
		if ix < 0x3c800000 {
			return w // cosh(tiny) = 1
		}
		return one + mul(t, t)/(w+w)
	}
	// |x| in [0.5*ln2,22], return (exp(|x|)+1/exp(|x|)/2
	if ix < 0x40360000 {
		t := FdExp(math.Abs(x))
		return mul(half, t) + half/t
	}
	// |x| in [22, log(maxdouble)] return half*exp(|x|)
	if ix < 0x40862E42 {
		return mul(half, FdExp(math.Abs(x)))
	}
	// |x| in [log(maxdouble), overflowthresold]
	lx := loWord(x)
	if ix < 0x408633CE || (ix == 0x408633ce && lx <= 0x8fb9f87d) {
		w := FdExp(mul(half, math.Abs(x)))
		t := mul(half, w)
		return mul(t, w)
	}
	// |x| > overflowthresold, cosh(x) overflow
	return math.Inf(1)
}

// FdTanh is StrictMath.tanh (s_tanh.c).
func FdTanh(x float64) float64 {
	const (
		one  = 1.0
		two  = 2.0
		tiny = 1.0e-300
	)
	var z float64
	jx := hiWord(x)
	ix := jx & 0x7fffffff
	// x is INF or NaN
	if ix >= 0x7ff00000 {
		if jx >= 0 {
			return one/x + one // tanh(+-inf)=+-1
		}
		return one/x - one // tanh(NaN) = NaN
	}
	if ix < 0x40360000 { // |x| < 22
		if ix < 0x3c800000 { // |x| < 2**-55
			return mul(x, one+x) // tanh(small) = small
		}
		if ix >= 0x3ff00000 { // |x| >= 1
			t := FdExpm1(mul(two, math.Abs(x)))
			z = one - two/(t+two)
		} else {
			t := FdExpm1(mul(-two, math.Abs(x)))
			z = -t / (t + two)
		}
	} else { // |x| > 22, return +-1
		z = one - tiny // raised inexact flag
	}
	if jx >= 0 {
		return z
	}
	return -z
}

// kernelSin is __kernel_sin (k_sin.c): sin on [-pi/4, pi/4], with the
// tail y of the argument; iy is 0 when y is 0.
func kernelSin(x, y float64, iy int32) float64 {
	const (
		half = 5.00000000000000000000e-01
		s1   = -1.66666666666666324348e-01
		s2   = 8.33333333332248946124e-03
		s3   = -1.98412698298579493134e-04
		s4   = 2.75573137070700676789e-06
		s5   = -2.50507602534068634195e-08
		s6   = 1.58969099521155010221e-10
	)
	ix := hiWord(x) & 0x7fffffff // high word of x
	if ix < 0x3e400000 {         // |x| < 2**-27
		if int32(x) == 0 {
			return x // generate inexact
		}
	}
	z := mul(x, x)
	v := mul(z, x)
	r := s2 + mul(z, s3+mul(z, s4+mul(z, s5+mul(z, s6))))
	if iy == 0 {
		return x + mul(v, s1+mul(z, r))
	}
	return x - ((mul(z, mul(half, y)-mul(v, r)) - y) - mul(v, s1))
}

// kernelCos is __kernel_cos (k_cos.c): cos on [-pi/4, pi/4].
func kernelCos(x, y float64) float64 {
	const (
		one = 1.00000000000000000000e+00
		c1  = 4.16666666666666019037e-02
		c2  = -1.38888888888741095749e-03
		c3  = 2.48015872894767294178e-05
		c4  = -2.75573143513906633035e-07
		c5  = 2.08757232129817482790e-09
		c6  = -1.13596475577881948265e-11
	)
	ix := hiWord(x) & 0x7fffffff // ix = |x|'s high word
	if ix < 0x3e400000 {         // if x < 2**27
		if int32(x) == 0 {
			return one // generate inexact
		}
	}
	z := mul(x, x)
	r := mul(z, c1+mul(z, c2+mul(z, c3+mul(z, c4+mul(z, c5+mul(z, c6))))))
	if ix < 0x3FD33333 { // if |x| < 0.3
		return one - (mul(0.5, z) - (mul(z, r) - mul(x, y)))
	}
	var qx float64
	if ix > 0x3fe90000 { // x > 0.78125
		qx = 0.28125
	} else {
		qx = fromWords(ix-0x00200000, 0) // x/4
	}
	hz := mul(0.5, z) - qx
	a := one - qx
	return a - (hz - (mul(z, r) - mul(x, y)))
}

// kernelTan is __kernel_tan (k_tan.c), the version with iy = +-1.
func kernelTan(x, y float64, iy int32) float64 {
	t := [...]float64{
		3.33333333333334091986e-01,  // 3FD55555, 55555563
		1.33333333333201242699e-01,  // 3FC11111, 1110FE7A
		5.39682539762260521377e-02,  // 3FABA1BA, 1BB341FE
		2.18694882948595424599e-02,  // 3F9664F4, 8406D637
		8.86323982359930005737e-03,  // 3F8226E3, E96E8493
		3.59207910759131235356e-03,  // 3F6D6D22, C9560328
		1.45620945432529025516e-03,  // 3F57DBC8, FEE08315
		5.88041240820264096874e-04,  // 3F4344D8, F2F26501
		2.46463134818469906812e-04,  // 3F3026F7, 1A8D1068
		7.81794442939557092300e-05,  // 3F147E88, A03792A6
		7.14072491382608190305e-05,  // 3F12B80F, 32F0A7E9
		-1.85586374855275456654e-05, // BEF375CB, DB605373
		2.59073051863633712884e-05,  // 3EFB2A70, 74BF7AD4
	}
	const (
		one    = 1.00000000000000000000e+00
		pio4   = 7.85398163397448278999e-01
		pio4lo = 3.06161699786838301793e-17
	)
	var z, r, v, w, s float64
	hx := hiWord(x)       // high word of x
	ix := hx & 0x7fffffff // high word of |x|
	if ix < 0x3e300000 {  // x < 2**-28
		if int32(x) == 0 { // generate inexact
			if (uint32(ix)|loWord(x))|uint32(iy+1) == 0 {
				return one / math.Abs(x)
			}
			if iy == 1 {
				return x
			}
			// compute -1 / (x+y) carefully
			w = x + y
			z = withLo(w, 0)
			v = y - (z - x)
			a := -one / w
			tt := withLo(a, 0)
			s = one + mul(tt, z)
			return tt + mul(a, s+mul(tt, v))
		}
	}
	if ix >= 0x3FE59428 { // |x| >= 0.6744
		if hx < 0 {
			x = -x
			y = -y
		}
		z = pio4 - x
		w = pio4lo - y
		x = z + w
		y = 0.0
	}
	z = mul(x, x)
	w = mul(z, z)
	// Break x^5*(T[1]+x^2*T[2]+...) into
	// x^5(T[1]+x^4*T[3]+...+x^20*T[11]) + x^5(x^2*(T[2]+x^4*T[4]+...+x^22*[T12]))
	r = t[1] + mul(w, t[3]+mul(w, t[5]+mul(w, t[7]+mul(w, t[9]+mul(w, t[11])))))
	v = mul(z, t[2]+mul(w, t[4]+mul(w, t[6]+mul(w, t[8]+mul(w, t[10]+mul(w, t[12]))))))
	s = mul(z, x)
	r = y + mul(z, mul(s, r+v)+y)
	r += mul(t[0], s)
	w = x + r
	if ix >= 0x3FE59428 {
		v = float64(iy)
		return mul(float64(1-((hx>>30)&2)), v-mul(2.0, x-(mul(w, w)/(w+v)-r)))
	}
	if iy == 1 {
		return w
	}
	// if allow error up to 2 ulp, simply return -1.0/(x+r) here
	// compute -1.0/(x+r) accurately
	z = withLo(w, 0)
	v = r - (z - x) // z+v = r+x
	a := -1.0 / w
	tt := withLo(a, 0)
	s = 1.0 + mul(tt, z)
	return tt + mul(a, s+mul(tt, v))
}

var twoOverPi = [...]int32{
	0xA2F983, 0x6E4E44, 0x1529FC, 0x2757D1, 0xF534DD, 0xC0DB62,
	0x95993C, 0x439041, 0xFE5163, 0xABDEBB, 0xC561B7, 0x246E3A,
	0x424DD2, 0xE00649, 0x2EEA09, 0xD1921C, 0xFE1DEB, 0x1CB129,
	0xA73EE8, 0x8235F5, 0x2EBB44, 0x84E99C, 0x7026B4, 0x5F7E41,
	0x3991D6, 0x398353, 0x39F49C, 0x845F8B, 0xBDF928, 0x3B1FF8,
	0x97FFDE, 0x05980F, 0xEF2F11, 0x8B5A0A, 0x6D1F6D, 0x367ECF,
	0x27CB09, 0xB74F46, 0x3F669E, 0x5FEA2D, 0x7527BA, 0xC7EBE5,
	0xF17B3D, 0x0739F7, 0x8A5292, 0xEA6BFB, 0x5FB11F, 0x8D5D08,
	0x560330, 0x46FC7B, 0x6BABF0, 0xCFBC20, 0x9AF436, 0x1DA9E3,
	0x91615E, 0xE61B08, 0x659985, 0x5F14A0, 0x68408D, 0xFFD880,
	0x4D7327, 0x310606, 0x1556CA, 0x73A8C9, 0x60E27B, 0xC08C6B,
}

var npio2hw = [...]int32{
	0x3FF921FB, 0x400921FB, 0x4012D97C, 0x401921FB, 0x401F6A7A, 0x4022D97C,
	0x4025FDBB, 0x402921FB, 0x402C463A, 0x402F6A7A, 0x4031475C, 0x4032D97C,
	0x40346B9C, 0x4035FDBB, 0x40378FDB, 0x403921FB, 0x403AB41B, 0x403C463A,
	0x403DD85A, 0x403F6A7A, 0x40407E4C, 0x4041475C, 0x4042106C, 0x4042D97C,
	0x4043A28C, 0x40446B9C, 0x404534AC, 0x4045FDBB, 0x4046C6CB, 0x40478FDB,
	0x404858EB, 0x404921FB,
}

// kernelRemPio2 is __kernel_rem_pio2 (k_rem_pio2.c) for prec = 2 (the
// double precision case remPio2 uses): x holds the argument in 24-bit
// chunks, e0 its exponent, nx the number of chunks.
func kernelRemPio2(x []float64, y []float64, e0 int32, nx int32, ipio2 []int32) int32 {
	piio2 := [...]float64{
		1.57079625129699707031e+00, // 0x3FF921FB, 0x40000000
		7.54978941586159635335e-08, // 0x3E74442D, 0x00000000
		5.39030252995776476554e-15, // 0x3CF84698, 0x80000000
		3.28200341580791294123e-22, // 0x3B78CC51, 0x60000000
		1.27065575308067607349e-29, // 0x39F01B83, 0x80000000
		1.22933308981111328932e-36, // 0x387A2520, 0x40000000
		2.73370053816464559624e-44, // 0x36E38222, 0x80000000
		2.16741683877804819444e-51, // 0x3569F31D, 0x00000000
	}
	const (
		zero   = 0.0
		one    = 1.0
		two24  = 1.67772160000000000000e+07
		twon24 = 5.96046447753906250000e-08
	)
	const prec = 2
	var iq [20]int32
	var f, fq, q [20]float64
	var fw, z float64
	var carry, n, ih int32
	jk := int32(6) // init_jk[prec = 2]
	jp := jk
	// determine jx, jv, q0, note that 3>q0
	jx := nx - 1
	jv := (e0 - 3) / 24
	if jv < 0 {
		jv = 0
	}
	q0 := e0 - 24*(jv+1)
	// set up f[0] to f[jx+jk] where f[jx+jk] = ipio2[jv+jk]
	j := jv - jx
	m := jx + jk
	for i := int32(0); i <= m; i, j = i+1, j+1 {
		if j < 0 {
			f[i] = zero
		} else {
			f[i] = float64(ipio2[j])
		}
	}
	// compute q[0],q[1],...q[jk]
	for i := int32(0); i <= jk; i++ {
		fw = 0.0
		for j = 0; j <= jx; j++ {
			fw += mul(x[j], f[jx+i-j])
		}
		q[i] = fw
	}
	jz := jk
recompute:
	// distill q[] into iq[] reversingly
	{
		i := int32(0)
		j = jz
		z = q[jz]
		for ; j > 0; i, j = i+1, j-1 {
			fw = float64(int32(mul(twon24, z)))
			iq[i] = int32(z - mul(two24, fw))
			z = q[j-1] + fw
		}
	}
	// compute n
	z = fdScalbn(z, q0)                      // actual value of z
	z -= mul(8.0, math.Floor(mul(z, 0.125))) // trim off integer >= 8
	n = int32(z)
	z -= float64(n)
	ih = 0
	if q0 > 0 { // need iq[jz-1] to determine n
		i := iq[jz-1] >> uint(24-q0)
		n += i
		iq[jz-1] -= i << uint(24-q0)
		ih = iq[jz-1] >> uint(23-q0)
	} else if q0 == 0 {
		ih = iq[jz-1] >> 23
	} else if z >= 0.5 {
		ih = 2
	}
	if ih > 0 { // q > 0.5
		n++
		carry = 0
		for i := int32(0); i < jz; i++ { // compute 1-q
			j := iq[i]
			if carry == 0 {
				if j != 0 {
					carry = 1
					iq[i] = 0x1000000 - j
				}
			} else {
				iq[i] = 0xffffff - j
			}
		}
		if q0 > 0 { // rare case: chance is 1 in 12
			switch q0 {
			case 1:
				iq[jz-1] &= 0x7fffff
			case 2:
				iq[jz-1] &= 0x3fffff
			}
		}
		if ih == 2 {
			z = one - z
			if carry != 0 {
				z -= fdScalbn(one, q0)
			}
		}
	}
	// check if recomputation is needed
	if z == zero {
		j = 0
		for i := jz - 1; i >= jk; i-- {
			j |= iq[i]
		}
		if j == 0 { // need recomputation
			k := int32(1)
			for ; iq[jk-k] == 0; k++ { // k = no. of terms needed
			}
			for i := jz + 1; i <= jz+k; i++ { // add q[jz+1] to q[jz+k]
				f[jx+i] = float64(ipio2[jv+i])
				fw = 0.0
				for j = 0; j <= jx; j++ {
					fw += mul(x[j], f[jx+i-j])
				}
				q[i] = fw
			}
			jz += k
			goto recompute
		}
	}
	// chop off zero terms
	if z == 0.0 {
		jz--
		q0 -= 24
		for iq[jz] == 0 {
			jz--
			q0 -= 24
		}
	} else { // break z into 24-bit if necessary
		z = fdScalbn(z, -q0)
		if z >= two24 {
			fw = float64(int32(mul(twon24, z)))
			iq[jz] = int32(z - mul(two24, fw))
			jz++
			q0 += 24
			iq[jz] = int32(fw)
		} else {
			iq[jz] = int32(z)
		}
	}
	// convert integer "bit" chunk to floating-point value
	fw = fdScalbn(one, q0)
	for i := jz; i >= 0; i-- {
		q[i] = mul(fw, float64(iq[i]))
		fw = mul(fw, twon24)
	}
	// compute PIo2[0,...,jp]*q[jz,...,0]
	for i := jz; i >= 0; i-- {
		fw = 0.0
		for k := int32(0); k <= jp && k <= jz-i; k++ {
			fw += mul(piio2[k], q[i+k])
		}
		fq[jz-i] = fw
	}
	// compress fq[] into y[] (prec == 2: double precision)
	fw = 0.0
	for i := jz; i >= 0; i-- {
		fw += fq[i]
	}
	if ih == 0 {
		y[0] = fw
	} else {
		y[0] = -fw
	}
	fw = fq[0] - fw
	for i := int32(1); i <= jz; i++ {
		fw += fq[i]
	}
	if ih == 0 {
		y[1] = fw
	} else {
		y[1] = -fw
	}
	_ = prec
	return n & 7
}

// remPio2 is __ieee754_rem_pio2 (e_rem_pio2.c): x mod pi/2 as y[0]+y[1],
// returning the quotient's low bits.
func remPio2(x float64, y []float64) int32 {
	const (
		zero    = 0.00000000000000000000e+00
		half    = 5.00000000000000000000e-01
		two24   = 1.67772160000000000000e+07
		invpio2 = 6.36619772367581382433e-01
		pio21   = 1.57079632673412561417e+00
		pio21t  = 6.07710050650619224932e-11
		pio22   = 6.07710050630396597660e-11
		pio22t  = 2.02226624879595063154e-21
		pio23   = 2.02226624871116645580e-21
		pio23t  = 8.47842766036889956997e-32
	)
	var z, w, t, r, fn float64
	var tx [3]float64
	hx := hiWord(x) // high word of x
	ix := hx & 0x7fffffff
	if ix <= 0x3fe921fb { // |x| ~<= pi/4, no need for reduction
		y[0] = x
		y[1] = 0
		return 0
	}
	if ix < 0x4002d97c { // |x| < 3pi/4, special case with n=+-1
		if hx > 0 {
			z = x - pio21
			if ix != 0x3ff921fb { // 33+53 bit pi is good enough
				y[0] = z - pio21t
				y[1] = (z - y[0]) - pio21t
			} else { // near pi/2, use 33+33+53 bit pi
				z -= pio22
				y[0] = z - pio22t
				y[1] = (z - y[0]) - pio22t
			}
			return 1
		}
		z = x + pio21
		if ix != 0x3ff921fb {
			y[0] = z + pio21t
			y[1] = (z - y[0]) + pio21t
		} else {
			z += pio22
			y[0] = z + pio22t
			y[1] = (z - y[0]) + pio22t
		}
		return -1
	}
	if ix <= 0x413921fb { // |x| ~<= 2^19*(pi/2), medium size
		t = math.Abs(x)
		n := int32(mul(t, invpio2) + half)
		fn = float64(n)
		r = t - mul(fn, pio21)
		w = mul(fn, pio21t) // 1st round good to 85 bit
		if n < 32 && ix != npio2hw[n-1] {
			y[0] = r - w // quick check no cancellation
		} else {
			j := ix >> 20
			y[0] = r - w
			i := j - ((hiWord(y[0]) >> 20) & 0x7ff)
			if i > 16 { // 2nd iteration needed, good to 118
				t = r
				w = mul(fn, pio22)
				r = t - w
				w = mul(fn, pio22t) - ((t - r) - w)
				y[0] = r - w
				i = j - ((hiWord(y[0]) >> 20) & 0x7ff)
				if i > 49 { // 3rd iteration need, 151 bits acc
					t = r // will cover all possible cases
					w = mul(fn, pio23)
					r = t - w
					w = mul(fn, pio23t) - ((t - r) - w)
					y[0] = r - w
				}
			}
		}
		y[1] = (r - y[0]) - w
		if hx < 0 {
			y[0] = -y[0]
			y[1] = -y[1]
			return -n
		}
		return n
	}
	// all other (large) arguments
	if ix >= 0x7ff00000 { // x is inf or NaN
		y[0] = x - x
		y[1] = y[0]
		return 0
	}
	// set z = scalbn(|x|,ilogb(x)-23)
	z = withLo(z, loWord(x))
	e0 := (ix >> 20) - 1046 // e0 = ilogb(z)-23
	z = withHi(z, ix-(e0<<20))
	for i := 0; i < 2; i++ {
		tx[i] = float64(int32(z))
		z = mul(z-tx[i], two24)
	}
	tx[2] = z
	nx := int32(3)
	for tx[nx-1] == zero {
		nx-- // skip zero term
	}
	n := kernelRemPio2(tx[:], y, e0, nx, twoOverPi[:])
	if hx < 0 {
		y[0] = -y[0]
		y[1] = -y[1]
		return -n
	}
	return n
}

// FdSin is StrictMath.sin (s_sin.c).
func FdSin(x float64) float64 {
	var y [2]float64
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb { // |x| ~< pi/4
		return kernelSin(x, 0, 0)
	}
	if ix >= 0x7ff00000 { // sin(Inf or NaN) is NaN
		return x - x
	}
	n := remPio2(x, y[:])
	switch n & 3 {
	case 0:
		return kernelSin(y[0], y[1], 1)
	case 1:
		return kernelCos(y[0], y[1])
	case 2:
		return -kernelSin(y[0], y[1], 1)
	}
	return -kernelCos(y[0], y[1])
}

// FdCos is StrictMath.cos (s_cos.c).
func FdCos(x float64) float64 {
	var y [2]float64
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb { // |x| ~< pi/4
		return kernelCos(x, 0)
	}
	if ix >= 0x7ff00000 { // cos(Inf or NaN) is NaN
		return x - x
	}
	n := remPio2(x, y[:])
	switch n & 3 {
	case 0:
		return kernelCos(y[0], y[1])
	case 1:
		return -kernelSin(y[0], y[1], 1)
	case 2:
		return -kernelCos(y[0], y[1])
	}
	return kernelSin(y[0], y[1], 1)
}

// FdTan is StrictMath.tan (s_tan.c).
func FdTan(x float64) float64 {
	var y [2]float64
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb { // |x| ~< pi/4
		return kernelTan(x, 0, 1)
	}
	if ix >= 0x7ff00000 { // tan(Inf or NaN) is NaN
		return x - x
	}
	n := remPio2(x, y[:])
	return kernelTan(y[0], y[1], 1-((n&1)<<1)) // 1 -- n even, -1 -- n odd
}

// FdPow is StrictMath.pow (e_pow.c).
func FdPow(x, y float64) float64 {
	bp := [...]float64{1.0, 1.5}
	dpH := [...]float64{0.0, 5.84962487220764160156e-01} // 0x3FE2B803, 0x40000000
	dpL := [...]float64{0.0, 1.35003920212974897128e-08} // 0x3E4CFDEB, 0x43CFD006
	const (
		zero  = 0.0
		one   = 1.0
		two   = 2.0
		two53 = 9007199254740992.0 // 0x43400000, 0x00000000
		huge  = 1.0e300
		tiny  = 1.0e-300
		// poly coefs for (3/2)*(log(x)-2s-2/3*s**3
		l1     = 5.99999999999994648725e-01
		l2     = 4.28571428578550184252e-01
		l3     = 3.33333329818377432918e-01
		l4     = 2.72728123808534006489e-01
		l5     = 2.30660745775561754067e-01
		l6     = 2.06975017800338417784e-01
		p1     = 1.66666666666666019037e-01
		p2     = -2.77777777770155933842e-03
		p3     = 6.61375632143793436117e-05
		p4     = -1.65339022054652515390e-06
		p5     = 4.13813679705723846039e-08
		lg2    = 6.93147180559945286227e-01
		lg2H   = 6.93147182464599609375e-01
		lg2L   = -1.90465429995776804525e-09
		ovt    = 8.0085662595372944372e-0017 // -(1024-log2(ovfl+.5ulp))
		cp     = 9.61796693925975554329e-01  // 2/(3ln2)
		cpH    = 9.61796700954437255859e-01
		cpL    = -7.02846165095275826516e-09
		ivln2  = 1.44269504088896338700e+00
		ivln2H = 1.44269502162933349609e+00
		ivln2L = 1.92596299112661746887e-08
	)
	var z, ax, zH, zL, pH, pL float64
	var y1, t1, t2, r, s, t, u, v, w float64
	var i, j, k, yisint, n int32
	hx := hiWord(x)
	lx := loWord(x)
	hy := hiWord(y)
	ly := loWord(y)
	ix := hx & 0x7fffffff
	iy := hy & 0x7fffffff
	// y==zero: x**0 = 1
	if uint32(iy)|ly == 0 {
		return one
	}
	// +-NaN return x+y
	if ix > 0x7ff00000 || (ix == 0x7ff00000 && lx != 0) || iy > 0x7ff00000 || (iy == 0x7ff00000 && ly != 0) {
		return x + y
	}
	// determine if y is an odd int when x < 0
	// yisint = 0 ... y is not an integer
	// yisint = 1 ... y is an odd int
	// yisint = 2 ... y is an even int
	yisint = 0
	if hx < 0 {
		if iy >= 0x43400000 {
			yisint = 2 // even integer y
		} else if iy >= 0x3ff00000 {
			k = (iy >> 20) - 0x3ff // exponent
			if k > 20 {
				j = int32(ly >> uint(52-k))
				if uint32(j)<<uint(52-k) == ly {
					yisint = 2 - (j & 1)
				}
			} else if ly == 0 {
				j = iy >> uint(20-k)
				if j<<uint(20-k) == iy {
					yisint = 2 - (j & 1)
				}
			}
		}
	}
	// special value of y
	if ly == 0 {
		if iy == 0x7ff00000 { // y is +-inf
			if uint32(ix-0x3ff00000)|lx == 0 {
				return y - y // inf**+-1 is NaN
			} else if ix >= 0x3ff00000 { // (|x|>1)**+-inf = inf,0
				if hy >= 0 {
					return y
				}
				return zero
			}
			// (|x|<1)**-,+inf = inf,0
			if hy < 0 {
				return -y
			}
			return zero
		}
		if iy == 0x3ff00000 { // y is +-1
			if hy < 0 {
				return one / x
			}
			return x
		}
		if hy == 0x40000000 {
			return mul(x, x) // y is 2
		}
		if hy == 0x3fe00000 { // y is 0.5
			if hx >= 0 { // x >= +0
				return math.Sqrt(x)
			}
		}
	}
	ax = math.Abs(x)
	// special value of x
	if lx == 0 {
		if ix == 0x7ff00000 || ix == 0 || ix == 0x3ff00000 {
			z = ax // x is +-0,+-inf,+-1
			if hy < 0 {
				z = one / z // z = (1/|x|)
			}
			if hx < 0 {
				if uint32(ix-0x3ff00000)|uint32(yisint) == 0 {
					z = (z - z) / (z - z) // (-1)**non-int is NaN
				} else if yisint == 1 {
					z = -z // (x<0)**odd = -(|x|**odd)
				}
			}
			return z
		}
	}
	n = (hx >> 31) + 1 // x is negative: n = 0
	// (x<0)**(non-int) is NaN
	if uint32(n)|uint32(yisint) == 0 {
		return (x - x) / (x - x)
	}
	s = one // s (sign of result -ve**odd) = -1 else = 1
	if uint32(n)|uint32(yisint-1) == 0 {
		s = -one // (-ve)**(odd int)
	}
	// |y| is huge
	if iy > 0x41e00000 { // if |y| > 2**31
		if iy > 0x43f00000 { // if |y| > 2**64, must o/uflow
			if ix <= 0x3fefffff {
				if hy < 0 {
					return math.Inf(1)
				}
				return 0
			}
			if ix >= 0x3ff00000 {
				if hy > 0 {
					return math.Inf(1)
				}
				return 0
			}
		}
		// over/underflow if x is not close to one
		if ix < 0x3fefffff {
			if hy < 0 {
				return mul(s, huge) * huge
			}
			return mul(s, tiny) * tiny
		}
		if ix > 0x3ff00000 {
			if hy > 0 {
				return mul(s, huge) * huge
			}
			return mul(s, tiny) * tiny
		}
		// now |1-x| is tiny <= 2**-20, suffice to compute log(x) by x-x^2/2+x^3/3-x^4/4
		t = ax - one // t has 20 trailing zeros
		w = mul(mul(t, t), 0.5-mul(t, 0.3333333333333333333333-mul(t, 0.25)))
		u = mul(ivln2H, t) // ivln2_h has 21 sig. bits
		v = mul(t, ivln2L) - mul(w, ivln2)
		t1 = u + v
		t1 = withLo(t1, 0)
		t2 = v - (t1 - u)
	} else {
		n = 0
		// take care subnormal number
		if ix < 0x00100000 {
			ax *= two53
			n -= 53
			ix = hiWord(ax)
		}
		n += (ix >> 20) - 0x3ff
		j = ix & 0x000fffff
		// determine interval
		ix = j | 0x3ff00000 // normalize ix
		if j <= 0x3988E {
			k = 0 // |x|<sqrt(3/2)
		} else if j < 0xBB67A {
			k = 1 // |x|<sqrt(3)
		} else {
			k = 0
			n += 1
			ix -= 0x00100000
		}
		ax = withHi(ax, ix)
		// compute ss = s_h+s_l = (x-1)/(x+1) or (x-1.5)/(x+1.5)
		u = ax - bp[k] // bp[0]=1.0, bp[1]=1.5
		v = one / (ax + bp[k])
		ss := mul(u, v)
		sH := withLo(ss, 0)
		// t_h=ax+bp[k] High
		tH := withHi(zero, ((ix>>1)|0x20000000)+0x00080000+(k<<18))
		tL := ax - (tH - bp[k])
		sL := mul(v, (u-mul(sH, tH))-mul(sH, tL))
		// compute log(ax)
		s2 := mul(ss, ss)
		r = mul(mul(s2, s2), l1+mul(s2, l2+mul(s2, l3+mul(s2, l4+mul(s2, l5+mul(s2, l6))))))
		r += mul(sL, sH+ss)
		s2 = mul(sH, sH)
		tH = 3.0 + s2 + r
		tH = withLo(tH, 0)
		tL = r - ((tH - 3.0) - s2)
		// u+v = ss*(1+...)
		u = mul(sH, tH)
		v = mul(sL, tH) + mul(tL, ss)
		// 2/(3log2)*(ss+...)
		pH = u + v
		pH = withLo(pH, 0)
		pL = v - (pH - u)
		zH = mul(cpH, pH) // cp_h+cp_l = 2/(3*log2)
		zL = mul(cpL, pH) + mul(pL, cp) + dpL[k]
		// log2(ax) = (ss+..)*2/(3*log2) = n + dp_h + z_h + z_l
		t = float64(n)
		t1 = ((zH + zL) + dpH[k]) + t
		t1 = withLo(t1, 0)
		t2 = zL - (((t1 - t) - dpH[k]) - zH)
	}
	// split up y into y1+y2 and compute (y1+y2)*(t1+t2)
	y1 = withLo(y, 0)
	pL = mul(y-y1, t1) + mul(y, t2)
	pH = mul(y1, t1)
	z = pL + pH
	j = hiWord(z)
	i = int32(loWord(z))
	if j >= 0x40900000 { // z >= 1024
		if uint32(j-0x40900000)|uint32(i) != 0 { // if z > 1024
			return mul(mul(s, huge), huge) // overflow
		}
		if pL+ovt > z-pH {
			return mul(mul(s, huge), huge) // overflow
		}
	} else if j&0x7fffffff >= 0x4090cc00 { // z <= -1075
		if uint32(j)-0xc090cc00|uint32(i) != 0 { // z < -1075
			return mul(mul(s, tiny), tiny) // underflow
		}
		if pL <= z-pH {
			return mul(mul(s, tiny), tiny) // underflow
		}
	}
	// compute 2**(p_h+p_l)
	i = j & 0x7fffffff
	k = (i >> 20) - 0x3ff
	n = 0
	if i > 0x3fe00000 { // if |z| > 0.5, set n = [z+0.5]
		n = j + (0x00100000 >> uint(k+1))
		k = ((n & 0x7fffffff) >> 20) - 0x3ff // new k for n
		t = withHi(zero, n&^(0x000fffff>>uint(k)))
		n = ((n & 0x000fffff) | 0x00100000) >> uint(20-k)
		if j < 0 {
			n = -n
		}
		pH -= t
	}
	t = pL + pH
	t = withLo(t, 0)
	u = mul(t, lg2H)
	v = mul(pL-(t-pH), lg2) + mul(t, lg2L)
	z = u + v
	w = v - (z - u)
	t = mul(z, z)
	t1 = z - mul(t, p1+mul(t, p2+mul(t, p3+mul(t, p4+mul(t, p5)))))
	r = mul(z, t1)/(t1-two) - (w + mul(z, w))
	z = one - (r - z)
	j = hiWord(z)
	j += n << 20
	if j>>20 <= 0 {
		z = fdScalbn(z, n) // subnormal output
	} else {
		z = withHi(z, hiWord(z)+(n<<20))
	}
	return mul(s, z)
}
