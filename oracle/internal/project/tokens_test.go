// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package project

import "testing"

func TestTokenize(t *testing.T) {
	toks := Tokenize("/transfers/5C03E3C3-2321-4351-94aa-04a66f59ff5e?at=2026-12-10T10:00:00.5+11:00&n=42")
	var classes []string
	for _, tk := range toks {
		classes = append(classes, tk.Class)
	}
	want := []string{"sep", "word", "sep", "uuid", "sep", "word", "sep", "time", "sep", "word", "sep", "num"}
	if len(classes) != len(want) {
		t.Fatalf("tokens %v", toks)
	}
	for i := range want {
		if classes[i] != want[i] {
			t.Fatalf("token %d: %v", i, toks)
		}
	}
}

func TestNormalizeTokenUnifiesInstantRenderings(t *testing.T) {
	a := NormalizeLeaf("2026-12-09T21:56:48.495420Z")   // Jackson keeps the zero
	toks := Tokenize("tstz:2026-12-09T21:56:48.49542Z") // a canonical bind value
	if got := NormalizeToken(toks[2]); got != a {
		t.Errorf("%s != %s", got, a)
	}
	if NormalizeLeaf("2026-12-10T10:00:00+11:00") != NormalizeLeaf("2026-12-09T23:00:00Z") {
		t.Error("the same instant in two zones must normalise to one value")
	}
}

func TestBlankKeepsStructure(t *testing.T) {
	if got := Blank(`{"id":"5c03e3c3-2321-4351-94aa-04a66f59ff5e","at":"2026-12-10T10:00:00Z","n":1}`); got != `{"id":"~","at":"~","n":1}` {
		t.Errorf("Blank: %s", got)
	}
}
