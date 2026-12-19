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
