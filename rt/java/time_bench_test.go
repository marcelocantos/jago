// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
	"testing"
)

// Benchmarks for java.time's core types: what application code does with
// dates, times, instants and durations. They use only the public API, so a
// replacement is measured against what it replaces (D-time).

var (
	tbDateV, tbDate2V *LocalDate
	tbTimeV           *LocalTime
	tbLdtV, tbLdt2V   *LocalDateTime
	tbInstV, tbInst2V *Instant
	tbDurV            *Duration
	tbPeriodV         *Period
	tbOnce            sync.Once
)

// tbSetup builds the operands once the package's own initialisation (the
// field tables) has run.
func tbSetup() {
	tbOnce.Do(func() {
		tbDateV, tbDate2V = LocalDateOf(2024, 1, 31), LocalDateOf(2031, 11, 3)
		tbTimeV = LocalTimeOf(13, 45, 12, 123456789)
		tbLdtV, tbLdt2V = LocalDateTimeOf(2024, 2, 29, 23, 59, 59, 999999999), LocalDateTimeOf(2026, 12, 18, 6, 5, 4, 3)
		tbInstV, tbInst2V = InstantOfEpochSecondNanos(1_700_000_000, 123456789), InstantOfEpochSecondNanos(1_800_000_000, 5)
		tbDurV = DurationOfSecondsNanos(93784, 500_000_000)
		tbPeriodV = PeriodOf(1, 14, 40)
	})
}

func tbBench(b *testing.B, f func() any) {
	tbSetup()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if f() == nil {
			b.Fatal("nil")
		}
	}
}

func BenchmarkTimeDateOf(b *testing.B) {
	tbBench(b, func() any { return LocalDateOf(2024, 2, 29) })
}
func BenchmarkTimeDateOfEpochDay(b *testing.B) {
	tbBench(b, func() any { return LocalDateOfEpochDay(19_800) })
}
func BenchmarkTimeDateToEpochDay(b *testing.B) {
	tbBench(b, func() any { return tbDateV.ToEpochDay() + 1 })
}
func BenchmarkTimeDatePlusDays(b *testing.B) {
	tbBench(b, func() any { return tbDateV.PlusDays(1000) })
}
func BenchmarkTimeDatePlusMonths(b *testing.B) {
	tbBench(b, func() any { return tbDateV.PlusMonths(13) })
}
func BenchmarkTimeDatePlusYears(b *testing.B) {
	tbBench(b, func() any { return tbDateV.PlusYears(3) })
}
func BenchmarkTimeDateUntilPeriod(b *testing.B) {
	tbBench(b, func() any { return tbDateV.UntilPeriod(tbDate2V) })
}
func BenchmarkTimeDateUntilDays(b *testing.B) {
	tbBench(b, func() any { return tbDateV.Until(tbDate2V, ChronoUnitDays) + 1 })
}
func BenchmarkTimeDateToString(b *testing.B) {
	tbBench(b, func() any { return tbDateV.ToString() })
}
func BenchmarkTimeDateDayOfWeek(b *testing.B) {
	tbBench(b, func() any { return tbDateV.GetDayOfWeek() })
}
func BenchmarkTimeDateCompare(b *testing.B) {
	tbBench(b, func() any { return tbDateV.CompareTo(tbDate2V) + 1 })
}
func BenchmarkTimeTimePlusMinutes(b *testing.B) {
	tbBench(b, func() any { return tbTimeV.PlusMinutes(1000) })
}
func BenchmarkTimeTimeTruncatedTo(b *testing.B) {
	tbBench(b, func() any { return tbTimeV.TruncatedTo(ChronoUnitMinutes) })
}
func BenchmarkTimeTimeToString(b *testing.B) {
	tbBench(b, func() any { return tbTimeV.ToString() })
}
func BenchmarkTimeLdtOf(b *testing.B) {
	tbBench(b, func() any { return LocalDateTimeOf(2024, 2, 29, 12, 30, 15, 99) })
}
func BenchmarkTimeLdtPlusHours(b *testing.B) {
	tbBench(b, func() any { return tbLdtV.PlusHours(50) })
}
func BenchmarkTimeLdtPlusMonths(b *testing.B) {
	tbBench(b, func() any { return tbLdtV.PlusMonths(12) })
}
func BenchmarkTimeLdtUntilHours(b *testing.B) {
	tbBench(b, func() any { return tbLdtV.Until(tbLdt2V, ChronoUnitHours) + 1 })
}
func BenchmarkTimeLdtUntilMonths(b *testing.B) {
	tbBench(b, func() any { return tbLdtV.Until(tbLdt2V, ChronoUnitMonths) + 1 })
}
func BenchmarkTimeLdtToString(b *testing.B) {
	tbBench(b, func() any { return tbLdtV.ToString() })
}
func BenchmarkTimeLdtOfEpochSecond(b *testing.B) {
	tbBench(b, func() any { return LocalDateTimeOfEpochSecond(1_700_000_000, 5, ZoneOffsetUTC()) })
}
func BenchmarkTimeInstantPlusSeconds(b *testing.B) {
	tbBench(b, func() any { return tbInstV.PlusSeconds(86_401) })
}
func BenchmarkTimeInstantPlusMillis(b *testing.B) {
	tbBench(b, func() any { return tbInstV.PlusMillis(-86_401_123) })
}
func BenchmarkTimeInstantUntilMillis(b *testing.B) {
	tbBench(b, func() any { return tbInstV.Until(tbInst2V, ChronoUnitMillis) + 1 })
}
func BenchmarkTimeInstantToEpochMilli(b *testing.B) {
	tbBench(b, func() any { return tbInstV.ToEpochMilli() + 1 })
}
func BenchmarkTimeInstantToString(b *testing.B) {
	tbBench(b, func() any { return tbInstV.ToString() })
}
func BenchmarkTimeInstantTruncatedTo(b *testing.B) {
	tbBench(b, func() any { return tbInstV.TruncatedTo(ChronoUnitHours) })
}
func BenchmarkTimeDurationPlus(b *testing.B) {
	tbBench(b, func() any { return tbDurV.Plus(tbDurV) })
}
func BenchmarkTimeDurationOfMillis(b *testing.B) {
	tbBench(b, func() any { return DurationOfMillis(-123_456_789) })
}
func BenchmarkTimeDurationMultipliedBy(b *testing.B) {
	tbBench(b, func() any { return tbDurV.MultipliedBy(7) })
}
func BenchmarkTimeDurationDividedBy(b *testing.B) {
	tbBench(b, func() any { return tbDurV.DividedBy(7) })
}
func BenchmarkTimeDurationToString(b *testing.B) {
	tbBench(b, func() any { return tbDurV.ToString() })
}
func BenchmarkTimeDurationBetween(b *testing.B) {
	tbBench(b, func() any { return DurationBetween(tbInstV, tbInst2V) })
}
func BenchmarkTimeDurationToMillis(b *testing.B) {
	tbBench(b, func() any { return tbDurV.ToMillis() + 1 })
}
func BenchmarkTimePeriodNormalized(b *testing.B) {
	tbBench(b, func() any { return tbPeriodV.Normalized() })
}
func BenchmarkTimePeriodPlusDate(b *testing.B) {
	tbBench(b, func() any { return tbDateV.PlusPeriod(tbPeriodV) })
}
func BenchmarkTimePeriodToString(b *testing.B) {
	tbBench(b, func() any { return tbPeriodV.ToString() })
}
