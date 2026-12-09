// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package decisions

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func question(fp string, kinds ...string) Question {
	return Question{ID: "op:POST /x", Site: "operation POST /x", Observed: "first blocker: demo", Permitted: kinds, Fingerprint: fp}
}

func TestNoDecisionLeavesTheQuestionOpen(t *testing.T) {
	r := NewResolver(&File{}, "")
	if d := r.Ask(question("aa", KindKeepOnJava)); d != nil {
		t.Fatal("answered with no decision")
	}
	if len(r.Open) != 1 || r.Open[0].Site == "" || len(r.Open[0].Permitted) == 0 || r.Open[0].Observed == nil {
		t.Fatalf("the open question must name the site, what was observed and the permitted kinds: %+v", r.Open)
	}
}

func TestChangedCodeVoidsTheDecision(t *testing.T) {
	f := &File{Decisions: []Decision{{ID: "op:POST /x", Kind: KindKeepOnJava, Fingerprint: "aa", By: "a"}}}
	r := NewResolver(f, "")
	if d := r.Ask(question("aa", KindKeepOnJava)); d == nil {
		t.Fatal("matching fingerprint not honoured")
	}
	r = NewResolver(f, "")
	if d := r.Ask(question("bb", KindKeepOnJava)); d != nil {
		t.Fatal("decision honoured although the code changed")
	}
	if len(r.Open) != 1 || r.Open[0].Voided == nil {
		t.Fatalf("the question must return and name the voided decision: %+v", r.Open)
	}
}

func TestKindMustBePermitted(t *testing.T) {
	f := &File{Decisions: []Decision{{ID: "op:POST /x", Kind: KindConstrain, Fingerprint: "aa", By: "a"}}}
	r := NewResolver(f, "")
	if d := r.Ask(question("aa", KindKeepOnJava)); d != nil || r.Open[0].Refused == "" {
		t.Fatal("a kind that is not permitted was honoured")
	}
}

func TestRiskyDecisionNeedsPassedOracleAndAnotherReviewer(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) (string, string) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		return name, hex.EncodeToString(sum[:])
	}
	pass, passSum := write("pass.json", `{"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"c1","result":"pass"}]}`)
	fail, failSum := write("fail.json", `{"result":"fail","passed":0,"failed":1,"errors":0,"cases":[{"case":"c1","result":"fail","differences":[{"channel":"http"}]}]}`)

	cases := []struct {
		name     string
		ev       *Evidence
		honoured bool
		why      string
	}{
		{"no evidence", nil, false, "no evidence"},
		{"author reviews own decision", &Evidence{OracleReport: pass, ReportSHA256: passSum, Reviewer: "maker"}, false, "other than its author"},
		{"no reviewer", &Evidence{OracleReport: pass, ReportSHA256: passSum}, false, "other than its author"},
		{"report changed after acceptance", &Evidence{OracleReport: pass, ReportSHA256: failSum, Reviewer: "reviewer"}, false, "sha256"},
		{"oracle found differences", &Evidence{OracleReport: fail, ReportSHA256: failSum, Reviewer: "reviewer"}, false, "differences"},
		{"missing report", &Evidence{OracleReport: "gone.json", ReportSHA256: passSum, Reviewer: "reviewer"}, false, "not readable"},
		{"passed and accepted by another", &Evidence{OracleReport: pass, ReportSHA256: passSum, Reviewer: "reviewer"}, true, ""},
	}
	for _, kind := range []string{KindReplacement, KindAssertion} {
		for _, c := range cases {
			f := &File{Decisions: []Decision{{ID: "op:POST /x", Kind: kind, Fingerprint: "aa", By: "maker", Evidence: c.ev}}}
			r := NewResolver(f, dir)
			d := r.Ask(question("aa", KindKeepOnJava, KindReplacement, KindAssertion))
			if (d != nil) != c.honoured {
				t.Errorf("%s, %s: honoured=%v, want %v", kind, c.name, d != nil, c.honoured)
				continue
			}
			if !c.honoured && !strings.Contains(r.Open[0].Refused, c.why) {
				t.Errorf("%s, %s: refusal %q does not mention %q", kind, c.name, r.Open[0].Refused, c.why)
			}
		}
	}
}

func TestCountsByKindAndStale(t *testing.T) {
	f := &File{Decisions: []Decision{
		{ID: "op:POST /x", Kind: KindKeepOnJava, Fingerprint: "aa", By: "a"},
		{ID: "op:GET /gone", Kind: KindKeepOnJava, Fingerprint: "cc", By: "a"},
	}}
	r := NewResolver(f, "")
	r.Ask(question("aa", KindKeepOnJava))
	counts := r.Counts()
	if counts[KindKeepOnJava] != 1 || len(counts) != len(Kinds) {
		t.Errorf("counts by kind: %v", counts)
	}
	if stale := r.Stale(); len(stale) != 1 || stale[0].ID != "op:GET /gone" {
		t.Errorf("stale: %v", stale)
	}
}

func TestDuplicateDecisionsAreRejected(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.yaml")
	os.WriteFile(p, []byte("schema: 1\ndecisions:\n  - {id: a, kind: keep-on-java}\n  - {id: a, kind: keep-on-java}\n"), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("two decisions for one question were accepted")
	}
}
