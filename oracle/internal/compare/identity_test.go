// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

const (
	build1 = "1111111111111111111111111111111111111111111111111111111111111111"
	build2 = "2222222222222222222222222222222222222222222222222222222222222222"
)

func identityReplay(t *testing.T, a, b, repeatB string) *model.Report {
	t.Helper()
	n := noiseUs(t)
	refA, refB := fixture(id1, us1), fixture(id2, us2)
	refA.Case, refB.Case = "a", "b"
	candA, candB := fixture(id4, us4), fixture(id5, "2026-12-11T07:00:00.456780Z")
	candA.Case, candB.Case = "a", "b"
	candA.CandidateIdentity, candB.CandidateIdentity = a, b
	args := &CompareArgs{Ref: map[string]*model.Case{"a": refA, "b": refB}, RefOrder: []string{"a", "b"},
		Cand: map[string]*model.Case{"a": candA, "b": candB}, Noise: &model.Noise{Cases: map[string]*model.CaseNoise{"a": n, "b": n}}, Options: opts}
	if repeatB != "" {
		r := fixture("66666666-6666-4666-8666-666666666666", "2026-12-11T07:00:30.456780Z")
		r.Case, r.CandidateIdentity = "b", repeatB
		args.Repeat = map[string]*model.Case{"b": r}
	}
	return Compare(args)
}

// TestEveryResponseHeaderIsCompared: the seeded err-extra-response-header
// (an X-Error-Code on a 404) passed as information under the contract
// set. Under responseHeaders: all (the default) it fails; the transport's
// own headers and the suite's ignore list are listed and not compared.
func TestEveryResponseHeaderIsCompared(t *testing.T) {
	all := opts
	all.AllResponseHeaders, all.IgnoredHeaders = true, []string{"Date", "Content-Length", "Keep-Alive", "Connection", "Transfer-Encoding", "X-Trace"}
	n, errs := DeriveNoise(fixture(id1, ts1), []*model.Case{fixture(id2, ts2), fixture(id3, ts3)}, all)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	extra := fixture(id4, ts4)
	extra.HTTP[1].Headers = map[string]string{"X-Error-Code": "account_not_found"}
	rep := CompareCase(fixture(id1, ts1), extra, n, all)
	if rep.Result != model.ResultFail || rep.Differences[0].Path != "/headers/X-Error-Code" {
		t.Fatalf("an added header must fail: %s %+v", rep.Result, rep.Differences)
	}
	quiet := fixture(id4, ts4)
	quiet.HTTP[1].Headers = map[string]string{"X-Trace": "abc", "Connection": "close"}
	rep = CompareCase(fixture(id1, ts1), quiet, n, all)
	if rep.Result != model.ResultPass {
		t.Fatalf("ignored and transport headers are not compared: %+v", rep.Differences)
	}
	listed := false
	for _, l := range rep.Leniencies {
		listed = listed || (l.What == "response headers not compared" && strings.Contains(l.Residual, "X-Trace") && strings.Contains(l.Residual, "Date"))
	}
	if !listed {
		t.Errorf("the headers not compared must be listed: %+v", rep.Leniencies)
	}
	// The opt-out keeps the contract set and says so.
	if rep := CompareCase(fixture(id1, ts1), extra, noise(t), opts); rep.Result != model.ResultPass {
		t.Fatalf("responseHeaders: contract: %+v", rep.Differences)
	} else if !strings.Contains(strings.Join(func() []string {
		var w []string
		for _, l := range rep.Leniencies {
			w = append(w, l.Check)
		}
		return w
	}(), "|"), "responseHeaders: contract") {
		t.Errorf("the opt-out must be named: %+v", rep.Leniencies)
	}
}

// TestReportRecordsTheCandidatesIdentity: a replay whose candidate gave
// one identity in every case records it, per case and for the report;
// two identities, or one missing, leave the report without one and make
// every case an error naming them.
func TestReportRecordsTheCandidatesIdentity(t *testing.T) {
	rep := identityReplay(t, build1, build1, build1)
	if rep.Result != model.ResultPass || rep.CandidateIdentity != build1 || rep.Cases[0].CandidateIdentity != build1 || rep.Cases[1].CandidateIdentity != build1 {
		t.Fatalf("want a pass of build %s: %s %q %+v", build1, rep.Result, rep.CandidateIdentity, rep.Cases)
	}
	if rep := identityReplay(t, "", "", ""); rep.CandidateIdentity != "" || rep.Result != model.ResultPass {
		t.Fatalf("a stand without an identity command: %s %q", rep.Result, rep.CandidateIdentity)
	}
	for _, c := range []struct{ a, b, rb string }{
		{build1, build2, ""},
		{build1, "", ""},
		{build1, build1, build2},
	} {
		rep := identityReplay(t, c.a, c.b, c.rb)
		if rep.CandidateIdentity != "" || rep.Result != model.ResultError || rep.Errors != 2 {
			t.Errorf("%+v: want no identity and two errors: %s %q", c, rep.Result, rep.CandidateIdentity)
			continue
		}
		if !strings.Contains(rep.Cases[1].Error, "cannot be attributed to one build") {
			t.Errorf("%+v: %q", c, rep.Cases[1].Error)
		}
	}
}
