// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package route

import "testing"

func TestMatch(t *testing.T) {
	op, err := Parse("GET /accounts/{id}")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/accounts/a1", true},
		{"get", "/accounts/a1?x=1", true},
		{"GET", "/accounts", false},
		{"GET", "/accounts/a1/extra", false},
		{"GET", "/accounts/", false},
		{"POST", "/accounts/a1", false},
		{"GET", "/status", false},
	} {
		if got := op.Matches(c.method, c.path); got != c.want {
			t.Errorf("%s %s: got %v", c.method, c.path, got)
		}
	}
	if !op.MatchesTemplate("GET", "/accounts/${accountId}") {
		t.Error("a capture must match a placeholder")
	}
	for _, bad := range []string{"GET accounts", "get /a", "/a", "GET /a/x{id}", "GET /a b"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
