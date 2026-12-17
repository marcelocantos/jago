// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"os"
	"strings"
	"testing"
)

// TestLocaleCorpus checks every ?lang= value in the corpora against what
// Spring's parseLocale and the JDK's Locale answered for it
// (testdata/locale/record.sh): the Content-Language tag, the language
// that selects the message bundle, and the values the JVM refuses. The
// corpus is a fixed list plus a seeded random walk over the BCP 47 and
// constructor grammars, extensions, private use and legacy tags included.
// corpus.tsv is Spring 7.1 (Boot 4) and corpus-spring6.tsv Spring 6.2
// (Boot 3), both on JDK 21.
func TestLocaleCorpus(t *testing.T) {
	for _, file := range []string{"corpus.tsv", "corpus-spring6.tsv"} {
		t.Run(file, func(t *testing.T) { checkLocaleCorpus(t, "testdata/locale/"+file) })
	}
}

func checkLocaleCorpus(t *testing.T, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rows, failures := 0, 0
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		in := fields[0]
		rows++
		fail := func(format string, args ...any) {
			failures++
			if failures <= 40 {
				t.Errorf("%q: "+format, append([]any{in}, args...)...)
			}
		}
		switch fields[1] {
		case "!null":
			// Only the empty value, which the interceptor treats as a reset.
			if in != "" {
				fail("JVM answered null")
			}
			continue
		case "!error":
			if validLocaleValue(in) {
				fail("JVM refuses the value; runtime accepts it")
			}
			continue
		}
		if !validLocaleValue(in) {
			fail("runtime refuses a value the JVM accepts")
			continue
		}
		l := parseLocale(in)
		if l.tag() != fields[1] || l.language != fields[2] {
			fail("got %q %q, want %q %q", l.tag(), l.language, fields[1], fields[2])
		}
	}
	if rows < 3000 {
		t.Fatalf("corpus has %d rows", rows)
	}
	if failures > 0 {
		t.Fatalf("%d of %d rows differ from the JVM", failures, rows)
	}
}
