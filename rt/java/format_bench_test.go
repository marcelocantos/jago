// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "testing"

// Benchmarks for String.format: what a Spring application does with
// java.util.Formatter (log lines, messages, numbers, money, dates). They
// run on any implementation behind StringFormat, so a replacement is
// measured against the one it replaces (D89).

func fmtBench(b *testing.B, format string, args ...any) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if StringFormat(format, args) == "" {
			b.Fatal("empty")
		}
	}
}

func BenchmarkFormatString(b *testing.B) { fmtBench(b, "%s", "hello") }
func BenchmarkFormatInt(b *testing.B)    { fmtBench(b, "%d", BoxInt(12345)) }
func BenchmarkFormatIntPadGroup(b *testing.B) {
	fmtBench(b, "%,12d|%08d", BoxLong(1234567890123), BoxInt(-4567))
}
func BenchmarkFormatMixed(b *testing.B) {
	fmtBench(b, "%s=%d (%.1f%%)\n", "name", BoxInt(42), BoxDouble(99.54))
}
func BenchmarkFormatFixed2(b *testing.B)    { fmtBench(b, "%.2f", BoxDouble(1234.5678)) }
func BenchmarkFormatFixedWide(b *testing.B) { fmtBench(b, "%12.3f", BoxDouble(-0.0012345)) }
func BenchmarkFormatFixedHuge(b *testing.B) { fmtBench(b, "%.4f", BoxDouble(1.2345e22)) }
func BenchmarkFormatExp(b *testing.B)       { fmtBench(b, "%.3e", BoxDouble(123456.789)) }
func BenchmarkFormatGeneral(b *testing.B)   { fmtBench(b, "%g|%.10g", BoxDouble(0.000123456), BoxDouble(1e11/3)) }
func BenchmarkFormatHex(b *testing.B)       { fmtBench(b, "%08X|%x", BoxInt(0xBEEF), BoxLong(-1)) }
func BenchmarkFormatHexFloat(b *testing.B)  { fmtBench(b, "%a", BoxDouble(3.14159)) }
func BenchmarkFormatLeft(b *testing.B)      { fmtBench(b, "%-20s|%10s", "left", "right") }
func BenchmarkFormatBoolCharHash(b *testing.B) {
	fmtBench(b, "%b %c %h %S", BoxBool(true), BoxChar('x'), "abc", "shout")
}
func BenchmarkFormatBigDecimal(b *testing.B) {
	fmtBench(b, "%,.2f", NewBigDecimalString("1234567.891"))
}
func BenchmarkFormatBigInteger(b *testing.B) {
	fmtBench(b, "%d|%x", NewBigIntegerString("123456789012345678901234567890"), NewBigIntegerString("-255"))
}
func BenchmarkFormatDate(b *testing.B) {
	fmtBench(b, "%1$tY-%1$tm-%1$td", LocalDateOf(2026, 12, 18))
}
func BenchmarkFormatDateTime(b *testing.B) {
	fmtBench(b, "%tF %<tT|%tB %<td", LocalDateOf(2026, 12, 18).AtStartOfDay(), LocalDateOf(2026, 12, 18))
}
func BenchmarkFormatLogLine(b *testing.B) {
	fmtBench(b, "%s [%-5s] %s - %s took %d ms (%.2f%%) %n", "2026-12-18", "INFO", "OrderService", "processed", BoxLong(1532), BoxDouble(12.3456))
}
