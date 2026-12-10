// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"strconv"
	"strings"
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

// java.time.

var (
	LocalDateEpoch = &LocalDate{1970, 1, 1}
	LocalDateMin   = &LocalDate{-999999999, 1, 1}
	LocalDateMax   = &LocalDate{999999999, 12, 31}
	LocalTimeMax   = &LocalTime{23, 59, 59, 999999999}
	PeriodZero     = &Period{}
	// DateTimeFormatterBasicISODate is DateTimeFormatter.BASIC_ISO_DATE.
	DateTimeFormatterBasicISODate = DateTimeFormatterOfPattern("yyyyMMdd")
)

// LocalDateOfYearDay is LocalDate.ofYearDay.
func LocalDateOfYearDay(year, dayOfYear int32) *LocalDate {
	if dayOfYear < 1 || dayOfYear > 366 {
		panic(NewDateTimeException("Invalid value for DayOfYear (valid values 1 - 365/366): " + IntToString(dayOfYear)))
	}
	if dayOfYear == 366 && !isLeap(int64(year)) {
		panic(NewDateTimeException("Invalid date 'DayOfYear 366' as '" + IntToString(year) + "' is not a leap year"))
	}
	return LocalDateOf(year, 1, 1).PlusDays(int64(dayOfYear - 1))
}

// PlusAmount is LocalDate.plus(TemporalAmount).
func (d *LocalDate) PlusAmount(a any) *LocalDate {
	switch v := a.(type) {
	case *Period:
		return d.PlusPeriod(v)
	case *Duration:
		panic(unsupportedUnit(ChronoUnitSeconds))
	}
	panic(NewNullPointerException("amountToAdd"))
}

// MinusAmount is LocalDate.minus(TemporalAmount).
func (d *LocalDate) MinusAmount(a any) *LocalDate {
	switch v := a.(type) {
	case *Period:
		return d.PlusMonths(-v.ToTotalMonths()).PlusDays(-int64(v.days))
	case *Duration:
		panic(unsupportedUnit(ChronoUnitSeconds))
	}
	panic(NewNullPointerException("amountToSubtract"))
}

// MultipliedBy is Period.multipliedBy.
func (p *Period) MultipliedBy(n int32) *Period {
	return &Period{MathMultiplyExact(p.years, n), MathMultiplyExact(p.months, n), MathMultiplyExact(p.days, n)}
}

// Normalized is Period.normalized(): years and months, not days.
func (p *Period) Normalized() *Period {
	total := p.ToTotalMonths()
	return &Period{MathToIntExact(total / 12), int32(total % 12), p.days}
}

// PeriodParse is Period.parse: "P1Y2M3W4D", with optional signs.
func PeriodParse(cs any) *Period {
	text := CharSequenceToString(nonNullArg(cs))
	fail := func() {
		panic(New1((*DateTimeParseException).InitM, "Text cannot be parsed to a Period"))
	}
	s := strings.ToUpper(text)
	negate := int64(1)
	if strings.HasPrefix(s, "-") {
		negate, s = -1, s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") || len(s) < 3 {
		fail()
	}
	s = s[1:]
	var parts [4]int64
	order := "YMWD"
	next := 0
	for s != "" {
		i := 0
		if s[0] == '+' || s[0] == '-' {
			i++
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 || i >= len(s) {
			fail()
		}
		n, err := strconv.ParseInt(s[:i], 10, 32)
		k := strings.IndexByte(order[next:], s[i])
		if err != nil || k < 0 {
			fail()
		}
		parts[next+k] = n * negate
		next += k + 1
		s = s[i+1:]
	}
	return &Period{int32(parts[0]), int32(parts[1]), MathToIntExact(parts[2]*7 + parts[3])}
}

// DayOfWeekFrom is DayOfWeek.from(TemporalAccessor).
func DayOfWeekFrom(x any) *DayOfWeek {
	switch v := x.(type) {
	case *DayOfWeek:
		return v
	case *LocalDate:
		return v.GetDayOfWeek()
	case *LocalDateTime:
		return v.GetDayOfWeek()
	case *OffsetDateTime:
		return v.GetDayOfWeek()
	case nil:
		panic(NewNullPointerException("temporal"))
	}
	panic(NewDateTimeException("Unable to obtain DayOfWeek from TemporalAccessor: " + Str(x) + " of type " + GetClass(x).GetName()))
}

// FirstMonthOfQuarter is Month.firstMonthOfQuarter.
func (m *Month) FirstMonthOfQuarter() *Month { return months[(m.ordinal/3)*3] }

// Minus is Month.minus.
func (m *Month) Minus(n int64) *Month { return m.Plus(-(n % 12)) }

// DurationParse is Duration.parse: "PnDTnHnMn.nS".
func DurationParse(cs any) *Duration {
	text := CharSequenceToString(nonNullArg(cs))
	fail := func() {
		panic(New1((*DateTimeParseException).InitM, "Text cannot be parsed to a Duration"))
	}
	s := strings.ToUpper(text)
	negate := false
	if strings.HasPrefix(s, "-") {
		negate, s = true, s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") || len(s) < 3 {
		fail()
	}
	s = s[1:]
	var seconds, nanos int64
	inTime := false
	units := map[byte]int64{'D': 86400, 'H': 3600, 'M': 60, 'S': 1}
	seen := false
	for s != "" {
		if s[0] == 'T' {
			if inTime {
				fail()
			}
			inTime = true
			s = s[1:]
			continue
		}
		i := 0
		if s[0] == '+' || s[0] == '-' {
			i++
		}
		for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == ',') {
			i++
		}
		if i == 0 || i >= len(s) {
			fail()
		}
		unit, ok := units[s[i]]
		if !ok || (s[i] == 'D') == inTime {
			fail()
		}
		num := strings.Replace(s[:i], ",", ".", 1)
		whole, frac, hasFrac := strings.Cut(num, ".")
		if hasFrac && s[i] != 'S' {
			fail()
		}
		n, err := strconv.ParseInt(whole, 10, 64)
		if err != nil && !(hasFrac && (whole == "" || whole == "-" || whole == "+")) {
			fail()
		}
		seconds += n * unit
		if hasFrac {
			if len(frac) > 9 {
				fail()
			}
			f, err := strconv.ParseInt((frac + "000000000")[:9], 10, 64)
			if err != nil {
				fail()
			}
			if strings.HasPrefix(num, "-") {
				f = -f
			}
			nanos += f
		}
		seen = true
		s = s[i+1:]
	}
	if !seen {
		fail()
	}
	d := newDuration(seconds, nanos)
	if negate {
		return d.Negated()
	}
	return d
}

func (p *Period) PlusYears(n int64) *Period {
	return &Period{MathToIntExact(MathAddExactLong(int64(p.years), n)), p.months, p.days}
}
func (p *Period) PlusMonths(n int64) *Period {
	return &Period{p.years, MathToIntExact(MathAddExactLong(int64(p.months), n)), p.days}
}
func (p *Period) PlusDays(n int64) *Period {
	return &Period{p.years, p.months, MathToIntExact(MathAddExactLong(int64(p.days), n))}
}
func (p *Period) MinusYears(n int64) *Period  { return p.PlusYears(-n) }
func (p *Period) MinusMonths(n int64) *Period { return p.PlusMonths(-n) }
func (p *Period) MinusDays(n int64) *Period   { return p.PlusDays(-n) }
func (p *Period) WithYears(n int32) *Period   { return &Period{n, p.months, p.days} }
func (p *Period) WithMonths(n int32) *Period  { return &Period{p.years, n, p.days} }
func (p *Period) WithDays(n int32) *Period    { return &Period{p.years, p.months, n} }

// DatesUntil is LocalDate.datesUntil(endExclusive).
func (d *LocalDate) DatesUntil(end *LocalDate) *Stream {
	if end == nil {
		panic(NewNullPointerException(NullString))
	}
	n := end.ToEpochDay() - d.ToEpochDay()
	if n < 0 {
		panic(NewIllegalArgumentException(end.ToString() + " < " + d.ToString()))
	}
	out := make([]any, 0, n)
	for i := int64(0); i < n; i++ {
		out = append(out, d.PlusDays(i))
	}
	return streamOfSlice(out)
}
