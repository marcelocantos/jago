// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "testing"

// Benchmarks for BigDecimal's division, rounding and scale operations: what
// money and measurement code does (prices, rates, percentages). They use only
// the public API, so a replacement is measured against what it replaces
// (D-bigdecimal).

var (
	bdBenchA   = NewBigDecimalString("12345.6789")
	bdBenchB   = NewBigDecimalString("7.25")
	bdBenchBig = NewBigDecimalString("123456789012345678901234567890.123456789012345678901234567890")
	bdBenchSm  = NewBigDecimalString("3")
	bdBenchEx  = NewBigDecimalString("8")
	bdBenchOne = NewBigDecimalString("1")
	bdBenchTR  = NewBigDecimalString("1234.5000")
)

func bdBench(b *testing.B, f func() *BigDecimal) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if f() == nil {
			b.Fatal("nil")
		}
	}
}

func BenchmarkBigDecimalDivideContext(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.DivideContext(bdBenchB, MathContextDecimal64) })
}
func BenchmarkBigDecimalDivideContext128(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchOne.DivideContext(bdBenchSm, MathContextDecimal128) })
}
func BenchmarkBigDecimalDivideScale(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.DivideScale(bdBenchB, 2, RoundingModeHalfUp) })
}
func BenchmarkBigDecimalDivideExact(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchOne.Divide(bdBenchEx) })
}
func BenchmarkBigDecimalDivideBig(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchBig.DivideContext(bdBenchB, MathContextDecimal128) })
}
func BenchmarkBigDecimalDivideToIntegral(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.DivideToIntegralValue(bdBenchB) })
}
func BenchmarkBigDecimalRemainder(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.Remainder(bdBenchB) })
}
func BenchmarkBigDecimalSetScaleHalfEven(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.SetScaleMode(2, RoundingModeHalfEven) })
}
func BenchmarkBigDecimalSetScaleBig(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchBig.SetScaleMode(10, RoundingModeHalfUp) })
}
func BenchmarkBigDecimalSetScaleUp(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.SetScale(8) })
}
func BenchmarkBigDecimalRound(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.Round(MathContextDecimal32) })
}
func BenchmarkBigDecimalRoundBig(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchBig.Round(MathContextDecimal64) })
}
func BenchmarkBigDecimalStrip(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchTR.StripTrailingZeros() })
}
func BenchmarkBigDecimalAddContext(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.AddContext(bdBenchB, MathContextDecimal32) })
}
func BenchmarkBigDecimalMultiplyContext(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchA.MultiplyContext(bdBenchB, MathContextDecimal64) })
}
func BenchmarkBigDecimalPow(b *testing.B) {
	bdBench(b, func() *BigDecimal { return bdBenchB.Pow(10) })
}
func BenchmarkBigDecimalPercent(b *testing.B) {
	// price * rate / 100, rounded to cents: the commonest money line.
	bdBench(b, func() *BigDecimal {
		return bdBenchA.Multiply(bdBenchB).DivideScale(NewBigDecimalString("100"), 2, RoundingModeHalfEven)
	})
}
