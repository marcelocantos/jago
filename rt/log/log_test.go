// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// The cases are slf4j 2.0's MessageFormatter behaviour as its own tests
// state it (recalled, not recorded: logging is not compared by the
// oracle and this package is a stand-in).
func TestFormat(t *testing.T) {
	ex := java.NewIllegalStateException("boom")
	for _, c := range []struct {
		pattern string
		args    []any
		want    string
		thrown  bool
	}{
		{"Hello {}", []any{"world"}, "Hello world", false},
		{"{} and {}", []any{"a", "b"}, "a and b", false},
		{"no anchors", []any{"x"}, "no anchors", false},
		{"too few {} {}", []any{"x"}, "too few x {}", false},
		{"escaped \\{} {}", []any{"x"}, "escaped {} x", false},
		{"backslash \\\\{}", []any{"x"}, "backslash \\x", false},
		{"null {}", []any{nil}, "null null", false},
		{"box {}", []any{java.BoxInt(3)}, "box 3", false},
		{"failed {}", []any{"x", ex}, "failed x", true},
		{"all {}", []any{ex}, "all java.lang.IllegalStateException: boom", false},
		{"array {}", []any{[]any{"a", java.BoxInt(1)}}, "array [a, 1]", false},
	} {
		got, thrown := Format(c.pattern, c.args)
		if got != c.want || (thrown != nil) != c.thrown {
			t.Errorf("Format(%q, %v) = %q, thrown %v; want %q, thrown %v", c.pattern, c.args, got, thrown != nil, c.want, c.thrown)
		}
	}
}

func TestAbbreviate(t *testing.T) {
	for in, want := range map[string]string{
		"seed.web.GreetingController": "seed.web.GreetingController",
		"org.springframework.samples.petclinic.rest.advice.ExceptionControllerAdvice": "o.s.s.p.r.a.ExceptionControllerAdvice",
	} {
		if got := Abbreviate(in, 39); got != want {
			t.Errorf("Abbreviate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLevelsAndPattern(t *testing.T) {
	var out bytes.Buffer
	at := time.Date(2026, 12, 10, 3, 4, 5, 6_000_000, time.UTC)
	if err := Configure(&Config{Levels: map[string]string{"root": "warn", "seed.web": "debug"}, Application: "seed", Out: &out, Now: func() time.Time { return at }}); err != nil {
		t.Fatal(err)
	}
	defer Configure(&Config{})
	GetLogger("seed.service.X").Log(Info, "hidden", nil)
	GetLogger("seed.web.Y").Log(Debug, "shown {}", []any{"here"})
	line := out.String()
	if strings.Contains(line, "hidden") || !strings.Contains(line, "shown here") {
		t.Fatalf("levels not applied: %q", line)
	}
	if !strings.HasPrefix(line, "2026-12-10T03:04:05.006Z DEBUG ") || !strings.Contains(line, " --- [seed] [") || !strings.Contains(line, "seed.web.Y                               : shown here") {
		t.Fatalf("not Boot's console pattern: %q", line)
	}
	if err := Configure(&Config{Levels: map[string]string{"root": "loud"}}); err == nil {
		t.Fatal("a level that is not one was accepted")
	}
}
