// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
	"testing"
)

// Go reads {01} as five literal characters where Java reads one
// repetition. Where an expression is compiled as Go reads it, a padded
// count is refused by name rather than matched as something else.
func TestPaddedRepetitionRefused(t *testing.T) {
	for _, expr := range []string{`\p{L}{01}`, `\ba{1,02}`, `(a{0100}){0100}`, `(?i)a{00,}`, `a{0,01}+`} {
		con := &Constraint{Annotation: constraintsPkg + "Pattern", Message: "m", Attrs: map[string]any{"regexp": expr}}
		if err := con.check(); err == nil || !strings.Contains(err.Error(), "leading zero") {
			t.Errorf("@Pattern %q: %v", expr, err)
		}
		// A path constraint may hold no capture group.
		path := strings.Replace(expr, "(a{", "(?:a{", 1)
		if _, err := ParsePattern("/{x:" + path + "}"); err == nil || !strings.Contains(err.Error(), "leading zero") {
			t.Errorf("path pattern %q: %v", expr, err)
		}
	}
	for _, expr := range []string{`\p{L}{1}`, `\ba{1,20}`, `a{0}`, `(?i)a{0,10}`, `\p{L}\{01}`} {
		con := &Constraint{Annotation: constraintsPkg + "Pattern", Message: "m", Attrs: map[string]any{"regexp": expr}}
		if err := con.check(); err != nil {
			t.Errorf("@Pattern %q: %v", expr, err)
		}
	}
	// Within the proven subset the count is rewritten, not refused.
	con := &Constraint{Annotation: constraintsPkg + "Pattern", Message: "m", Attrs: map[string]any{"regexp": `[0-9]{010}`}}
	if err := con.check(); err != nil || !con.ExactPattern() || !con.pattern.MatchString("0123456789") {
		t.Errorf("[0-9]{010}: %v", err)
	}
}

// {01} inside \x{…}, a character class or \Q…\E is not a repetition.
// Spring compiles those expressions; refusing them drops valid routes.
func TestPaddedCountIgnoresEscapesAndClasses(t *testing.T) {
	for _, c := range []struct{ pattern, path string }{
		{`/{x:\x{0041}+}`, "/A"},
		{`/{x:[{01}]+}`, "/{01}"},
		{`/{x:\Q{01}\E}`, "/{01}"},
	} {
		p, err := ParsePattern(c.pattern)
		if err != nil {
			t.Errorf("%s: %v", c.pattern, err)
			continue
		}
		path, ok := parsePath(c.path)
		if !ok {
			t.Errorf("parsePath %s", c.path)
			continue
		}
		if _, matched := p.match(path); !matched {
			t.Errorf("%s did not match %s", c.pattern, c.path)
		}
	}
	if _, err := ParsePattern(`/{x:a{01}}`); err == nil || !strings.Contains(err.Error(), "leading zero") {
		t.Errorf("a real padded quantifier: %v", err)
	}
}
