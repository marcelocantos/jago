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

// The evidence gate (docs/design/generator.md, "Evidence covers the
// decision and the build"), tried with every way of cheating it found
// so far. The reports are written in jago-oracle's report format; each
// is a test input of the gate, not evidence about any application.
func TestRiskyDecisionNeedsCoveringReportOfThisBuildAndAnotherReviewer(t *testing.T) {
	const identity = "1111111111111111111111111111111111111111111111111111111111111111"
	const other = "2222222222222222222222222222222222222222222222222222222222222222"
	dir := t.TempDir()
	write := func(name, body string) (string, string) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		return name, hex.EncodeToString(sum[:])
	}
	covering, coveringSum := write("covering.json", `{"tool":"jago-oracle 0.1.0","suite":"x","candidate":"x-go","candidate_identity":"`+identity+`","result":"pass","passed":2,"failed":0,"errors":0,"cases":[{"candidate_identity":"`+identity+`","case":"x-create","operation":"POST /ctx/x","result":"pass"},{"candidate_identity":"`+identity+`","case":"x-read","operation":"GET /ctx/x/7","result":"pass"}]}`)
	recorded, recordedSum := write("recorded.json", `{"result":"pass","passed":1,"failed":0,"errors":0,"candidate_identity":"`+identity+`","cases":[{"candidate_identity":"`+identity+`","case":"x-create","operation":"POST /x","result":"pass"}]}`)
	recordedOther, recordedOtherSum := write("recorded-other.json", `{"result":"pass","passed":1,"failed":0,"errors":0,"candidate_identity":"`+other+`","cases":[{"candidate_identity":"`+other+`","case":"x-create","operation":"POST /x","result":"pass"}]}`)
	unrelated, unrelatedSum := write("unrelated.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"candidate_identity":"`+identity+`","case":"some-other-application","result":"pass"}]}`)
	otherOp, otherOpSum := write("other-op.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"candidate_identity":"`+identity+`","case":"x-read","operation":"GET /ctx/x/7","result":"pass"}]}`)
	otherApp, otherAppSum := write("other-app.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"candidate_identity":"`+identity+`","case":"y","operation":"POST /elsewhere/x","result":"pass"}]}`)
	missingCaseID, missingCaseIDSum := write("missing-case-id.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":1,"cases":[{"case":"x","operation":"POST /x","result":"pass"}]}`)
	wrongCaseID, wrongCaseIDSum := write("wrong-case-id.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":2,"cases":[{"case":"x","operation":"POST /x","result":"pass","candidate_identity":"`+identity+`"},{"case":"y","result":"pass","candidate_identity":"`+other+`"}]}`)
	caseError, caseErrorSum := write("case-error.json", `{"candidate_identity":"`+identity+`","result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"candidate_identity":"`+identity+`","case":"x","operation":"POST /x","result":"pass","error":"the implementation's build identity changed during the case"}]}`)
	fail, failSum := write("fail.json", `{"result":"fail","passed":1,"failed":1,"errors":0,"cases":[{"case":"x-create","operation":"POST /x","result":"pass"},{"case":"c1","operation":"GET /x/1","result":"fail","differences":[{"channel":"http"}]}]}`)
	empty, emptySum := write("empty.json", `{"result":"pass","passed":0,"failed":0,"errors":0,"cases":[]}`)
	lying, lyingSum := write("lying.json", `{"result":"pass","passed":2,"failed":0,"errors":0,"cases":[{"case":"x-create","operation":"POST /x","result":"pass"}]}`)
	notJSON, notJSONSum := write("not-json.json", `result: pass`)
	otherApp0, otherApp0Sum := write("unrecorded.json", `{"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"x-create","operation":"POST /x","result":"pass"}]}`)

	ev := func(report, sum, reviewer, id string) *Evidence {
		return &Evidence{OracleReport: report, ReportSHA256: sum, Reviewer: reviewer, BuildIdentity: id}
	}
	cases := []struct {
		name     string
		ev       *Evidence
		affects  []string
		honoured bool
		why      string
	}{
		{"no evidence", nil, []string{"POST /x"}, false, "no evidence"},
		{"author reviews own decision", ev(covering, coveringSum, "maker", identity), []string{"POST /x"}, false, "other than its author"},
		{"author reviews own decision, spelt differently", ev(covering, coveringSum, " Maker ", identity), []string{"POST /x"}, false, "other than its author"},
		{"no reviewer", ev(covering, coveringSum, "", identity), []string{"POST /x"}, false, "other than its author"},
		{"report changed after acceptance", ev(covering, failSum, "reviewer", identity), []string{"POST /x"}, false, "sha256"},
		{"oracle found differences", ev(fail, failSum, "reviewer", identity), []string{"POST /x"}, false, "differences"},
		{"missing report", ev("gone.json", coveringSum, "reviewer", identity), []string{"POST /x"}, false, "not readable"},
		{"not a report", ev(notJSON, notJSONSum, "reviewer", identity), []string{"POST /x"}, false, "not a jago-oracle report"},
		{"no cases", ev(empty, emptySum, "reviewer", identity), []string{"POST /x"}, false, "differences or errors"},
		{"counts disagree with cases", ev(lying, lyingSum, "reviewer", identity), []string{"POST /x"}, false, "differences or errors"},
		{"missing case identity", ev(missingCaseID, missingCaseIDSum, "reviewer", ""), []string{"POST /x"}, false, "identity for case"},
		{"conflicting case identity", ev(wrongCaseID, wrongCaseIDSum, "reviewer", ""), []string{"POST /x"}, false, "identity for case"},
		{"case says pass and carries an error", ev(caseError, caseErrorSum, "reviewer", ""), []string{"POST /x"}, false, "differences or errors"},

		{"no identity anywhere", ev(otherApp0, otherApp0Sum, "reviewer", ""), []string{"POST /x"}, false, "records no candidate build identity"},
		{"identity only stated by the reviewer", ev(otherApp0, otherApp0Sum, "reviewer", identity), []string{"POST /x"}, false, "is not enough"},
		{"identity of another build stated", ev(otherApp0, otherApp0Sum, "reviewer", other), []string{"POST /x"}, false, "not this build"},
		{"report records this build, evidence states another", ev(covering, coveringSum, "reviewer", other), []string{"POST /x"}, false, "the evidence states build"},
		{"report records another build", ev(recordedOther, recordedOtherSum, "reviewer", ""), []string{"POST /x"}, false, "not this build"},
		{"report records another build, evidence states this one", ev(recordedOther, recordedOtherSum, "reviewer", identity), []string{"POST /x"}, false, "not this build"},
		{"report and evidence disagree", ev(recorded, recordedSum, "reviewer", other), []string{"POST /x"}, false, "the evidence states build"},
		{"unrelated case, no operation", ev(unrelated, unrelatedSum, "reviewer", identity), []string{"POST /x"}, false, "no passed case for POST /x"},
		{"another operation only", ev(otherOp, otherOpSum, "reviewer", identity), []string{"POST /x"}, false, "no passed case for POST /x"},
		{"another application's path", ev(otherApp, otherAppSum, "reviewer", identity), []string{"POST /x"}, false, "no passed case for POST /x"},
		{"covers one affected operation of two", ev(recorded, recordedSum, "reviewer", ""), []string{"GET /x/{id}", "POST /x"}, false, "no passed case for GET /x/{id}"},
		{"affects nothing converted", ev(covering, coveringSum, "reviewer", identity), nil, false, "affects no converted operation"},
		{"covering report, identity recorded", ev(recorded, recordedSum, "reviewer", ""), []string{"POST /x"}, true, ""},
		{"covering report of two operations, identity recorded", ev(covering, coveringSum, "reviewer", ""), []string{"GET /x/{id}", "POST /x"}, true, ""},
	}
	for _, kind := range []string{KindReplacement, KindAssertion} {
		for _, c := range cases {
			f := &File{Decisions: []Decision{{ID: "op:POST /x", Kind: kind, Fingerprint: "aa", By: "maker", Evidence: c.ev}}}
			r := NewResolver(f, dir)
			r.Identity, r.ContextPaths = identity, []string{"/ctx"}
			q := question("aa", KindKeepOnJava, KindReplacement, KindAssertion)
			q.Affects = c.affects
			d := r.Ask(q)
			if (d != nil) != c.honoured {
				t.Errorf("%s, %s: honoured=%v, want %v (%+v)", kind, c.name, d != nil, c.honoured, r.Open)
				continue
			}
			if !c.honoured && !strings.Contains(r.Open[0].Refused, c.why) {
				t.Errorf("%s, %s: refusal %q does not mention %q", kind, c.name, r.Open[0].Refused, c.why)
			}
			// -provisional honours what the evidence does not cover, and
			// says why; it never honours a voided decision.
			r = NewResolver(f, dir)
			r.Identity, r.Provisional = identity, true
			if d := r.Ask(q); d == nil || (!c.honoured && r.ProvisionalHonoured[q.ID] == "") {
				t.Errorf("%s, %s: -provisional did not honour it and say why", kind, c.name)
			}
			q.Fingerprint = "changed"
			r = NewResolver(f, dir)
			r.Identity, r.Provisional = identity, true
			if d := r.Ask(q); d != nil {
				t.Errorf("%s, %s: -provisional honoured a voided decision", kind, c.name)
			}
		}
	}
}

// An empty fingerprint voids a decision like a wrong one.
func TestEmptyFingerprintVoids(t *testing.T) {
	f := &File{Decisions: []Decision{{ID: "key:a.b", Kind: KindConstrain, Fingerprint: "", By: "a"}}}
	r := NewResolver(f, "")
	if d := r.Ask(Question{ID: "key:a.b", Permitted: []string{KindConstrain}, Fingerprint: ""}); d != nil {
		t.Fatal("an empty fingerprint was honoured")
	}
}

// Evidence is not part of the build identity; everything else is.
func TestIdentityLeavesOutEvidenceOnly(t *testing.T) {
	base := &File{Schema: 1, Decisions: []Decision{{ID: "b", Kind: KindKeepOnJava, Fingerprint: "f", By: "a", Reason: "r"}, {ID: "a", Kind: KindAssertion, Fingerprint: "g", By: "a", Answer: map[string]any{"holds": true}}}}
	withEvidence := &File{Schema: 1, Decisions: []Decision{base.Decisions[0], base.Decisions[1]}}
	withEvidence.Decisions[1].Evidence = &Evidence{OracleReport: "r.json", ReportSHA256: "00", Reviewer: "z", BuildIdentity: "x"}
	reordered := &File{Schema: 1, Decisions: []Decision{base.Decisions[1], base.Decisions[0]}}
	changed := &File{Schema: 1, Decisions: []Decision{base.Decisions[0], base.Decisions[1]}}
	changed.Decisions[0].Reason = "another reason"
	if string(base.Identity()) != string(withEvidence.Identity()) || string(base.Identity()) != string(reordered.Identity()) {
		t.Error("evidence or order changed the identity")
	}
	if string(base.Identity()) == string(changed.Identity()) {
		t.Error("a changed reason did not change the identity")
	}
}

// A misspelt field is an error, not an absent one.
func TestUnknownFieldsAreRejected(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.yaml")
	os.WriteFile(p, []byte("schema: 1\ndecisions:\n  - {id: a, kind: assertion, evidnce: {reviewer: x}}\n"), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("an unknown field was accepted")
	}
}

func TestCoversMatchesTemplatesAndContextPaths(t *testing.T) {
	rep := &Report{Cases: []ReportCase{{Operation: "GET /petclinic/api/owners/7?x=1", Result: "pass"}, {Operation: "POST /petclinic/api/owners", Result: "fail"}}}
	for op, want := range map[string]bool{
		"GET /api/owners/{ownerId}": true,
		"GET /api/owners":           false,
		"POST /api/owners":          false, // the case failed
		"DELETE /api/owners/{id}":   false,
		"GET /api/owners/{a}/pets":  false,
	} {
		if got := rep.Covers(op, []string{"/petclinic"}); got != want {
			t.Errorf("%s: covered %v, want %v", op, got, want)
		}
	}
	if rep.Covers("GET /api/owners/{ownerId}", nil) {
		t.Error("a case under a context path covered an operation without one")
	}
	// A trailing slash is a segment (the suite's owner-create-trailing-slash,
	// relabelled POST /petclinic/api/owners/ in corpus commit 02cad250): it
	// covers no POST /api/owners, and an empty segment fills no placeholder.
	slash := &Report{Cases: []ReportCase{{Operation: "POST /petclinic/api/owners/", Result: "pass"}}}
	for op, want := range map[string]bool{
		"POST /api/owners":           false,
		"POST /api/owners/{ownerId}": false,
	} {
		if got := slash.Covers(op, []string{"/petclinic"}); got != want {
			t.Errorf("trailing slash, %s: covered %v, want %v", op, got, want)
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

// An assertion that a participant changes nothing the converted
// operations do is not accepted on reasoning (🎯T29.1: three of the
// sixteen petclinic assertions were refuted when the real JVM was run
// without the participant). It needs a present-versus-absent
// measurement: the oracle's replay of the suite against the real JVM
// with the participant's beans removed, every case the same.
func TestParticipantAssertionNeedsAMeasurementOfTheParticipantAbsent(t *testing.T) {
	const id = "participant:org.example.Config#thing"
	dir := t.TempDir()
	write := func(name, body string) (string, string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		return name, hex.EncodeToString(sum[:])
	}
	meas := func(participant, omitted string) string {
		return `"measurement":{"participant":"` + participant + `","omitted":[` + omitted + `]},`
	}
	good, goodSum := write("good.json", `{`+meas(id, `"thing"`)+`"result":"pass","passed":2,"failed":0,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"},{"case":"b","operation":"GET /ctx/x/7","result":"pass"}]}`)
	other, otherSum := write("other.json", `{`+meas("participant:org.example.Config#other", `"other"`)+`"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"}]}`)
	nothing, nothingSum := write("nothing.json", `{`+meas(id, ``)+`"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"}]}`)
	differs, differsSum := write("differs.json", `{`+meas(id, `"thing"`)+`"result":"fail","passed":2,"failed":1,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"},{"case":"b","operation":"GET /ctx/x/7","result":"pass"},{"case":"neg","operation":"GET /ctx/x/-1","result":"fail","differences":[{"channel":"http","step":"1:neg","request":"GET /ctx/x/-1"}]}]}`)
	untied, untiedSum := write("untied.json", `{`+meas(id, `"thing"`)+`"result":"fail","passed":2,"failed":1,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"},{"case":"b","operation":"GET /ctx/x/7","result":"pass"},{"case":"neg","operation":"GET /ctx/x/-1","result":"fail","differences":[{"channel":"sql","step":"1:neg"}]}]}`)
	outside, outsideSum := write("outside.json", `{`+meas(id, `"thing"`)+`"result":"fail","passed":2,"failed":1,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"},{"case":"b","operation":"GET /ctx/x/7","result":"pass"},{"case":"health","operation":"GET /ctx/x","result":"fail","differences":[{"channel":"http","step":"3:health","request":"GET /ctx/actuator/health"}]}]}`)
	aborts, abortsSum := write("aborts.json", `{`+meas(id, `"thing"`)+`"result":"error","passed":0,"failed":0,"errors":1,"cases":[]}`)
	root, rootSum := write("root.json", `{`+meas(id, `"thing"`)+`"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"root","operation":"GET /ctx/","result":"pass"}]}`)
	bare, bareSum := write("bare.json", `{"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"a","operation":"POST /ctx/x","result":"pass"}]}`)

	cases := []struct {
		name    string
		m       *Measurement
		affects []string
		why     string // "" when accepted
	}{
		{"accepted", &Measurement{Report: good, ReportSHA256: goodSum}, []string{"POST /x", "GET /x/{id}"}, ""},
		{"no measurement", nil, []string{"POST /x"}, "no present-versus-absent measurement"},
		{"report changed", &Measurement{Report: good, ReportSHA256: otherSum}, []string{"POST /x"}, "sha256"},
		{"missing report", &Measurement{Report: "gone.json", ReportSHA256: goodSum}, []string{"POST /x"}, "not readable"},
		{"measured another participant", &Measurement{Report: other, ReportSHA256: otherSum}, []string{"POST /x"}, "measures participant:org.example.Config#other"},
		{"a report of no omission", &Measurement{Report: bare, ReportSHA256: bareSum}, []string{"POST /x"}, "records no omission"},
		{"nothing omitted", &Measurement{Report: nothing, ReportSHA256: nothingSum}, []string{"POST /x"}, "omitted no bean"},
		{"the JVM answered differently on a converted operation's request", &Measurement{Report: differs, ReportSHA256: differsSum}, []string{"POST /x", "GET /x/{id}"}, "which converted operation GET /x/{id} serves"},
		{"a difference not tied to a request counts", &Measurement{Report: untied, ReportSHA256: untiedSum}, []string{"POST /x", "GET /x/{id}"}, "not tied to a request"},
		{"a difference at a request no converted operation serves does not", &Measurement{Report: outside, ReportSHA256: outsideSum}, []string{"POST /x", "GET /x/{id}"}, ""},
		{"the JVM did not start without it", &Measurement{Report: aborts, ReportSHA256: abortsSum}, []string{"POST /x"}, "differences or errors"},
		{"an operation that answers every method is covered by a case on one of them", &Measurement{Report: root, ReportSHA256: rootSum}, []string{"* /"}, ""},
		{"an operation the suite does not exercise", &Measurement{Report: good, ReportSHA256: goodSum}, []string{"DELETE /x/{id}"}, "no passed case for DELETE /x/{id}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := NewResolver(&File{}, dir)
			r.ContextPaths = []string{"/ctx"}
			got := r.MeasurementProblem(&Decision{ID: id, Kind: KindAssertion, Measurement: c.m}, c.affects)
			if c.why == "" && got != "" {
				t.Fatalf("refused: %s", got)
			}
			if c.why != "" && !strings.Contains(got, c.why) {
				t.Fatalf("got %q, want it to say %q", got, c.why)
			}
		})
	}
}

func TestMeasurementIsNotPartOfTheBuildIdentity(t *testing.T) {
	a := &File{Schema: 1, Decisions: []Decision{{ID: "participant:x", Kind: KindAssertion, Fingerprint: "f", By: "b", Reason: "r"}}}
	b := &File{Schema: 1, Decisions: []Decision{{ID: "participant:x", Kind: KindAssertion, Fingerprint: "f", By: "b", Reason: "r", Measurement: &Measurement{Report: "m.json", ReportSHA256: "00"}}}}
	if string(a.Identity()) != string(b.Identity()) {
		t.Error("recording a measurement changed the build identity")
	}
}
