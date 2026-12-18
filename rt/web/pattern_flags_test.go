// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import "testing"

// Hibernate Validator 9.1.6 compiles @Pattern with the annotation's
// flags alone, so "." does not take a line terminator and \s takes
// U+000B; Spring compiles a path pattern's constraint with DOTALL.
func TestConstraintPatternFlags(t *testing.T) {
	for _, c := range []struct {
		expr, value string
		valid       bool
	}{
		{".+", "ab", true},
		{".+", "a\nb", false},
		{".+", "a\rb", false},
		{".+", "a\u2028b", false},
		{`\s+`, "\v", true},
		{"(?i).+", "a\nb", false}, // not in the proven subset
	} {
		con := &Constraint{Annotation: constraintsPkg + "Pattern", Message: "m", Attrs: map[string]any{"regexp": c.expr}}
		if err := con.check(); err != nil {
			t.Fatal(err)
		}
		if got := con.pattern.MatchString(c.value); got != c.valid {
			t.Errorf("%q on %q: valid %v, Hibernate %v", c.expr, c.value, got, c.valid)
		}
	}
	p, err := ParsePattern("/{x:.+}")
	if err != nil {
		t.Fatal(err)
	}
	path, _ := parsePath("/a%0Ab")
	if _, ok := p.match(path); !ok {
		t.Error("a path constraint no longer takes a newline, as Spring's DOTALL does")
	}
}
