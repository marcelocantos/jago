// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"strconv"
)

// Members of BigDecimal, BigInteger, the streams and java.time that
// the wider corpus found missing.

// Ulp is BigDecimal.ulp(): one unit in the last place.
func (d *BigDecimal) Ulp() *BigDecimal { return newBigDecimal(big.NewInt(1), int64(d.scale)) }

// DivideAndRemainder is BigDecimal.divideAndRemainder.
func (d *BigDecimal) DivideAndRemainder(o *BigDecimal) []*BigDecimal {
	q := d.DivideToIntegralValue(o)
	return []*BigDecimal{q, d.Subtract(q.Multiply(o))}
}

// IsProbablePrime is BigInteger.isProbablePrime.
func (b *BigInteger) IsProbablePrime(certainty int32) bool {
	if certainty <= 0 {
		return true
	}
	return new(big.Int).Abs(b.v).ProbablyPrime(20)
}

// ModPow is BigInteger.modPow.
func (b *BigInteger) ModPow(e, m *BigInteger) *BigInteger {
	if m.v.Sign() <= 0 {
		panic(NewArithmeticException("BigInteger: modulus not positive"))
	}
	if e.v.Sign() < 0 {
		inv := new(big.Int).ModInverse(b.v, m.v)
		if inv == nil {
			panic(NewArithmeticException("BigInteger not invertible."))
		}
		return &BigInteger{new(big.Int).Exp(inv, new(big.Int).Neg(e.v), m.v)}
	}
	return &BigInteger{new(big.Int).Exp(new(big.Int).Mod(b.v, m.v), e.v, m.v)}
}

// ShiftLeft is BigInteger.shiftLeft; a negative distance shifts
// right.
func (b *BigInteger) ShiftLeft(n int32) *BigInteger {
	if n < 0 {
		return &BigInteger{new(big.Int).Rsh(b.v, uint(-int64(n)))}
	}
	return &BigInteger{new(big.Int).Lsh(b.v, uint(n))}
}

// ShiftRight is BigInteger.shiftRight: arithmetic.
func (b *BigInteger) ShiftRight(n int32) *BigInteger { return b.ShiftLeft(-n) }

// Sqrt is BigInteger.sqrt.
func (b *BigInteger) Sqrt() *BigInteger {
	if b.v.Sign() < 0 {
		panic(NewArithmeticException("Negative BigInteger"))
	}
	return &BigInteger{new(big.Int).Sqrt(b.v)}
}

// IntSummaryStatistics is java.util.IntSummaryStatistics.
type IntSummaryStatistics struct {
	count, sum int64
	min, max   int32
}

var intSummaryStatisticsClass = jdkClass("java.util.IntSummaryStatistics", KindClass)

// NewIntSummaryStatistics is `new IntSummaryStatistics()`.
func NewIntSummaryStatistics() *IntSummaryStatistics {
	return &IntSummaryStatistics{min: math.MaxInt32, max: math.MinInt32}
}

func (s *IntSummaryStatistics) Class_() *Class { return intSummaryStatisticsClass }

// Accept is accept(int).
func (s *IntSummaryStatistics) Accept(v int32) {
	s.count++
	s.sum += int64(v)
	s.min, s.max = min(s.min, v), max(s.max, v)
}

func (s *IntSummaryStatistics) GetCount() int64 { return s.count }
func (s *IntSummaryStatistics) GetSum() int64   { return s.sum }
func (s *IntSummaryStatistics) GetMin() int32   { return s.min }
func (s *IntSummaryStatistics) GetMax() int32   { return s.max }

func (s *IntSummaryStatistics) GetAverage() float64 {
	if s.count == 0 {
		return 0
	}
	return float64(s.sum) / float64(s.count)
}

func (s *IntSummaryStatistics) ToString() string {
	return "IntSummaryStatistics{count=" + LongToString(s.count) + ", sum=" + LongToString(s.sum) + ", min=" + IntToString(s.min) +
		", average=" + strconv.FormatFloat(s.GetAverage(), 'f', 6, 64) + ", max=" + IntToString(s.max) + "}"
}

// IntStreamSummaryStatistics is IntStream.summaryStatistics().
func IntStreamSummaryStatistics(s *IntStream) *IntSummaryStatistics {
	out := NewIntSummaryStatistics()
	s.ForEach(func(v int32) { out.Accept(v) })
	return out
}

// CollectorsSummarizingInt is Collectors.summarizingInt.
func CollectorsSummarizingInt(f ToIntFunction) *Collector {
	needFn(f == nil)
	return &Collector{
		supplier:    func() any { return NewIntSummaryStatistics() },
		accumulator: func(acc, e any) { acc.(*IntSummaryStatistics).Accept(f(e)) },
		finisher:    func(acc any) any { return acc },
	}
}

// IntStreamIterate is IntStream.iterate(seed, f).
func IntStreamIterate(seed int32, f IntUnaryOperator) *IntStream {
	needFn(f == nil)
	started := false
	cur := seed
	return newIntStream(func() (int32, bool) {
		if started {
			cur = f(cur)
		}
		started = true
		return cur, true
	})
}

// ReduceWith is Stream.reduce(identity, accumulator, combiner): on a
// sequential stream the combiner is not used.
func (s *Stream) ReduceWith(identity any, acc BiFunction, combiner BinaryOperator) any {
	needFn(acc == nil || combiner == nil)
	return s.Reduce(identity, acc)
}
