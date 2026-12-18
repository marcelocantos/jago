// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"testing"
)

// Benchmarks for the regex engine: what a Spring application does with
// java.util.regex (validation, tokenising, path matching, replacement).
// They run on any engine behind the same Pattern/Matcher API, so a
// replacement is measured against the one it replaces.

var rxBenchText = strings.Repeat("The quick brown fox jumps over the lazy dog, id=12345; mail bob.smith@example.com now. ", 400)

func rxBenchFindAll(b *testing.B, regex string, flags int32, text string) {
	p := PatternCompileFlags(regex, flags)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := p.Matcher(text)
		n := 0
		for m.Find() {
			n++
		}
		if n == 0 {
			b.Fatal("no match")
		}
	}
}

func BenchmarkRegexLiteral(b *testing.B) { rxBenchFindAll(b, `lazy dog`, 0, rxBenchText) }
func BenchmarkRegexDigits(b *testing.B)  { rxBenchFindAll(b, `\d+`, 0, rxBenchText) }
func BenchmarkRegexWords(b *testing.B)   { rxBenchFindAll(b, `\b\w+\b`, 0, rxBenchText) }
func BenchmarkRegexAlternation(b *testing.B) {
	rxBenchFindAll(b, `fox|dog|mail|jumps`, 0, rxBenchText)
}
func BenchmarkRegexEmail(b *testing.B) {
	rxBenchFindAll(b, `[\w.+-]+@[\w-]+\.[\w.-]+`, 0, rxBenchText)
}
func BenchmarkRegexFold(b *testing.B) {
	rxBenchFindAll(b, `QUICK|LAZY`, PatternCaseInsensitive, rxBenchText)
}
func BenchmarkRegexGroups(b *testing.B) {
	rxBenchFindAll(b, `(\w+)=(\d+)`, 0, rxBenchText)
}
func BenchmarkRegexLookaround(b *testing.B) {
	rxBenchFindAll(b, `(?<=id=)\d+(?=;)`, 0, rxBenchText)
}
func BenchmarkRegexLazy(b *testing.B) { rxBenchFindAll(b, `T.*?,`, 0, rxBenchText) }
func BenchmarkRegexUnicodeClass(b *testing.B) {
	rxBenchFindAll(b, `\p{Lu}\p{Ll}+`, 0, rxBenchText)
}

func BenchmarkRegexBacktrack(b *testing.B) {
	p := PatternCompile(`(a|aa)+b`)
	text := strings.Repeat("a", 22)
	for i := 0; i < b.N; i++ {
		if p.Matcher(text).Matches() {
			b.Fatal("matched")
		}
	}
}

func BenchmarkRegexMatchesShort(b *testing.B) {
	p := PatternCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$`)
	for i := 0; i < b.N; i++ {
		if !p.Matcher("bob.smith@example.com").Matches() {
			b.Fatal("no match")
		}
	}
}

func BenchmarkRegexCompile(b *testing.B) {
	for i := 0; i < b.N; i++ {
		PatternCompile(`^(?<user>[\w.+-]+)@(?<host>[\w-]+(?:\.[\w-]+)+)(?::(\d{1,5}))?(/.*)?$`)
	}
}

func BenchmarkRegexSplit(b *testing.B) {
	b.SetBytes(int64(len(rxBenchText)))
	for i := 0; i < b.N; i++ {
		StringSplitLimit(rxBenchText, `[,;.]\s*`, 0)
	}
}

func BenchmarkRegexReplaceAll(b *testing.B) {
	b.SetBytes(int64(len(rxBenchText)))
	for i := 0; i < b.N; i++ {
		StringReplaceAll(rxBenchText, `(\w+)=(\d+)`, "$2:$1")
	}
}
