// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package exercise

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

func accountGET(id, balance string) model.Exchange {
	return model.Exchange{
		Method: "GET", Path: "/accounts/" + id, Status: 200,
		Body: model.Body{Kind: "json", Value: map[string]any{
			"id": id, "balance": json.Number(balance), "updatedAt": "2026-12-16T00:00:01Z",
		}},
	}
}

func refusal(message string) model.Exchange {
	return model.Exchange{
		Method: "POST", Path: "/transfers", Status: 422,
		Body: model.Body{Kind: "json", Value: map[string]any{
			"error": "risk_rejected", "message": message,
		}},
	}
}

func covered() map[string]*model.Case {
	return map[string]*model.Case{
		"list": {HTTP: []model.Exchange{{
			Method: "GET", Path: "/accounts", Status: 200,
			Body: model.Body{Kind: "json", Value: []any{}},
		}}},
		"wide": {HTTP: []model.Exchange{
			accountGET("a2", "90071992547409.91"),
			accountGET("a2", "90071992547409.91"),
			accountGET("a1", "100.00"),
		}},
		"zero":   {HTTP: []model.Exchange{accountGET("a3", "0.00")}},
		"reason": {HTTP: []model.Exchange{refusal("transfer rejected by risk check: daily limit")}},
		"none":   {HTTP: []model.Exchange{refusal("transfer rejected by risk check: unspecified")}},
	}
}

func TestLedgerGapsNameEachMissingPartition(t *testing.T) {
	ok := Ledger(covered())
	if len(ok.Gaps) != 0 {
		t.Fatalf("covered recording has gaps: %s", ok.Summary())
	}
	if !strings.Contains(ok.Summary(), "a2×2 p16") || !strings.Contains(ok.Summary(), "a3×1 p1 zero") {
		t.Fatalf("summary: %s", ok.Summary())
	}

	wide := covered()
	wide["wide"].HTTP = []model.Exchange{accountGET("a2", "90071992547409.91"), accountGET("a1", "100.00"), accountGET("a1", "100.00")}
	if g := Ledger(wide); len(g.Gaps) != 1 || !strings.Contains(g.Gaps[0], "more than 12 significant digits") {
		t.Fatalf("one wide read, or two narrow reads, must be a gap: %v", g.Gaps)
	}

	zero := covered()
	zero["zero"].HTTP = nil
	if g := Ledger(zero); len(g.Gaps) != 1 || !strings.Contains(g.Gaps[0], "zero balance") {
		t.Fatalf("a missing zero balance must be a gap: %v", g.Gaps)
	}

	reason := covered()
	reason["none"].HTTP = nil
	if g := Ledger(reason); len(g.Gaps) != 1 || !strings.Contains(g.Gaps[0], "without a reason") {
		t.Fatalf("a refusal that always names a reason must be a gap: %v", g.Gaps)
	}
}

func TestDecimalPrecisionMatchesTheUnscaledDigitCount(t *testing.T) {
	cases := []struct {
		s    string
		prec int
		zero bool
	}{
		{"90071992547409.91", 16, false},
		{"100.00", 5, false},
		{"0.00", 1, true},
		{"0", 1, true},
		{"5.00", 3, false},
	}
	for _, c := range cases {
		prec, zero, ok := decimalPrecision(c.s)
		if !ok || prec != c.prec || zero != c.zero {
			t.Errorf("%s: prec %d zero %v ok %v, want prec %d zero %v", c.s, prec, zero, ok, c.prec, c.zero)
		}
	}
}
