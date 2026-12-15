// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// The checks below are the round-3 reproductions (review cv 4302). Each
// one states the verdict a reader of the report should see. On 2e78d357
// they fail: a missing or unreadable value was skipped and the case
// sealed as a pass, or a clock read before a locking statement was
// rejected.

func TestReviewNewFinding_RepeatCheckFailOpenOnBrokenRepeat(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := fixture(id4, us4)
	repeat := fixture(id4, us4)
	repeat.HTTP[0].Status = 500
	repeat.HTTP[0].Body = model.Body{Kind: "json", Value: map[string]any{"error": "internal server error"}}
	repeat.SQL = nil
	repeat.Tx = nil
	repeat.Messages = nil
	repeat.State = map[string]*model.Table{}

	rep := CompareCaseRepeat(ref, cand, repeat, n, opts)
	if rep.Result == model.ResultPass {
		t.Fatalf("a second run that dropped the generated values sealed as pass: %+v", rep.Leniencies)
	}
}

func TestReviewNewFinding_InvalidTimestampPassesAllChecks(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, badTS := range []string{"2026-99-99T99:99:99.000000Z", "2026-02-31T12:00:00Z"} {
		cand := fixture(id4, us4)
		cand.HTTP[0].Body.Value.(map[string]any)["createdAt"] = badTS
		cand.SQL[1].Params[2] = "tstz:" + badTS
		cand.State["things"].Rows[0]["created_at"] = "tstz:" + badTS
		rep := CompareCase(ref, cand, n, opts)
		if rep.Result == model.ResultPass {
			t.Errorf("%s sealed as pass", badTS)
		}
	}
}

func TestReviewNewFinding_MissingTimingsFailOpenToPass(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := fixture(id4, "2000-01-01T00:00:00.000000Z")
	cand.Started = ""
	cand.Steps[0].Start = ""
	cand.Steps[0].End = ""

	rep := CompareCase(ref, cand, n, opts)
	if rep.Result == model.ResultPass {
		t.Fatalf("a year-2000 instant with no step time sealed as pass: %+v", rep.Leniencies)
	}
	if rep.Result != model.ResultError && rep.Result != model.ResultFail {
		t.Fatalf("missing timings must not pass: %s %+v", rep.Result, rep)
	}

	// A noise entry classed as time with no bound is the same hole.
	bare := *n
	bare.Entries = append([]model.NoiseEntry(nil), n.Entries...)
	for i := range bare.Entries {
		if bare.Entries[i].Class != project.ClassTime {
			continue
		}
		bare.Entries[i].Rule = ""
		bare.Entries[i].Lo, bare.Entries[i].Hi = nil, nil
		bare.Entries[i].LoNs, bare.Entries[i].HiNs = nil, nil
		bare.Entries[i].After = nil
	}
	if rep := CompareCase(ref, fixture(id4, us4), &bare, opts); rep.Result == model.ResultPass {
		t.Fatal("a time with no bound sealed as pass")
	}
}

func TestReviewQuestion3_LegitimateEarlyClockReadBeforeSelectForUpdateRejected(t *testing.T) {
	ref := locked(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{locked(id2, us2), locked(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := locked(id4, us4)
	base, err := time.Parse(time.RFC3339Nano, cand.Steps[0].Start)
	if err != nil {
		t.Fatal(err)
	}
	earlyValid := stampOf(base.Add(500 * time.Microsecond))
	cand.SQL[1].At = stampOf(base.Add(2 * time.Millisecond))
	cand.SQL[2].At = stampOf(base.Add(5 * time.Millisecond))
	cand.HTTP[0].Received = stampOf(base.Add(10 * time.Millisecond))
	cand.HTTP[0].Body.Value.(map[string]any)["createdAt"] = earlyValid
	cand.SQL[2].Params[2] = "tstz:" + earlyValid
	cand.State["things"].Rows[0]["created_at"] = "tstz:" + earlyValid

	rep := CompareCase(ref, cand, n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("a clock read 500µs after the request, before SELECT FOR UPDATE, must pass: %s %+v", rep.Result, rep.Differences)
	}
}

func TestReviewNewFinding_EmptyCompareReturnsPass(t *testing.T) {
	rep := Compare(&CompareArgs{
		Suite:     "empty",
		Reference: "ref",
		Candidate: "cand",
		Ref:       map[string]*model.Case{},
		Cand:      map[string]*model.Case{},
	})
	if rep.Result == model.ResultPass || rep.Passed != 0 {
		t.Fatalf("zero reference cases sealed as pass: %+v", rep)
	}
}

// TestSkipOnNotOKCannotPass is the rule, not one more case: an expectation
// left undecided because a check returned on !ok cannot seal as a pass.
func TestSkipOnNotOKCannotPass(t *testing.T) {
	rep := model.CaseReport{
		Result:       model.ResultPass,
		Expectations: 1,
		Checks: []model.Check{{
			Name:    "example",
			Outcome: model.CheckUndecidable,
			Note:    "skip on !ok",
		}},
	}
	rep.Seal()
	if rep.Result == model.ResultPass {
		t.Fatal("a check that skipped on !ok sealed as pass")
	}
	if rep.Error == "" {
		t.Fatal("the refusal must say why")
	}
	if !strings.Contains(rep.Error, "skip on !ok") {
		t.Fatal(rep.Error)
	}
}

// TestFallThroughCannotConfirm pins the rule the repeat check broke:
// settle cannot confirm, and confirm with no evidence cannot either.
// Only confirm with the evidence it checked seals as a pass.
func TestFallThroughCannotConfirm(t *testing.T) {
	seal := func(cc *caseCheck) model.CaseReport {
		t.Helper()
		rep := model.CaseReport{Result: model.ResultPass, Expectations: len(cc.checks), Checks: cc.checks}
		rep.Seal()
		return rep
	}
	fell := &caseCheck{}
	fell.open("example")
	fell.settle("example", model.CheckConfirmed, "")
	if rep := seal(fell); rep.Result == model.ResultPass || !strings.Contains(rep.Error, "confirmed without evidence") {
		t.Fatalf("settling confirmed with no evidence sealed as pass: %s %s", rep.Result, rep.Error)
	}
	empty := &caseCheck{}
	empty.open("example")
	empty.confirm("example", "  ")
	if rep := seal(empty); rep.Result == model.ResultPass {
		t.Fatal("confirming without evidence sealed as pass")
	}
	held := &caseCheck{}
	held.open("example")
	held.confirm("example", "both runs are version-4 UUIDs and share 0 of 30 random digits")
	if rep := seal(held); rep.Result != model.ResultPass {
		t.Fatalf("evidence should confirm: %s %s", rep.Result, rep.Error)
	}
}

func TestReviewR3_RepeatCheckNullValueSkipsRandomCheckAndPasses(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := fixture(id4, us4)
	repeat := fixture(id5, "2026-12-11T07:00:30.456789Z")
	repeat.HTTP[0].Body.Value.(map[string]any)["id"] = nil
	repeat.HTTP[0].Body.Value.(map[string]any)["createdAt"] = nil
	rep := CompareCaseRepeat(ref, cand, repeat, n, opts)
	if rep.Result == model.ResultPass {
		t.Fatalf("a repeat body of nulls sealed as pass: %+v", rep.Checks)
	}
}

func TestReviewR3_RepeatCheckGarbageValuesBypassRandomAndClassChecks(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := fixture(id4, us4)
	repeat := fixture(id5, "2026-12-11T07:00:30.456789Z")
	body := repeat.HTTP[0].Body.Value.(map[string]any)
	body["id"] = "not-a-uuid-at-all"
	body["createdAt"] = "2026-99-99T99:99:99.000000Z"
	rep := CompareCaseRepeat(ref, cand, repeat, n, opts)
	if rep.Result == model.ResultPass {
		t.Fatalf("a repeat body of garbage sealed as pass: %+v", rep.Checks)
	}
}

// updated is locked, with the earlier statement an UPDATE that sets a
// column from now() and returns nothing.
func updated(id, ts string) *model.Case {
	c := locked(id, ts)
	c.SQL[1].SQL = "UPDATE accounts SET balance = balance - 10, updated_at = now() WHERE id = $1"
	c.SQL[1].Kind = "write"
	c.SQL[1].Tags = []string{"UPDATE 1"}
	return c
}

func TestReviewR3_NonReturningUpdateNowFalselyBoundsClientTimestamp(t *testing.T) {
	ref := updated(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{updated(id2, us2), updated(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if e := timeEntry(t, n, "http/0/body/value/createdAt"); e.After != nil {
		t.Fatalf("UPDATE now() without RETURNING must not bound the instant: %+v", e.After)
	}
	cand := updated(id4, us4)
	base, err := time.Parse(time.RFC3339Nano, cand.Steps[0].Start)
	if err != nil {
		t.Fatal(err)
	}
	earlyValid := stampOf(base.Add(500 * time.Microsecond))
	cand.SQL[1].At = stampOf(base.Add(2 * time.Millisecond))
	cand.SQL[2].At = stampOf(base.Add(5 * time.Millisecond))
	cand.HTTP[0].Received = stampOf(base.Add(10 * time.Millisecond))
	cand.HTTP[0].Body.Value.(map[string]any)["createdAt"] = earlyValid
	cand.SQL[2].Params[2] = "tstz:" + earlyValid
	cand.State["things"].Rows[0]["created_at"] = "tstz:" + earlyValid
	rep := CompareCase(ref, cand, n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("a clock read before an UPDATE that returns nothing must pass: %s %+v", rep.Result, rep.Differences)
	}
}

// TestUnparseableStatementTimeIsNotAPass: a non-empty statement time that
// is not an instant is missing evidence, including on BEGIN, which is not
// on the compared SQL channel.
func TestUnparseableStatementTimeIsNotAPass(t *testing.T) {
	ref := fixture(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cand := fixture(id4, us4)
	cand.SQL[0].At = "2026-99-99T99:99:99.000000Z"
	rep := CompareCase(ref, cand, n, opts)
	if rep.Result == model.ResultPass {
		t.Fatal("an unreadable statement time sealed as pass")
	}
	if rep.Result != model.ResultError {
		t.Fatalf("missing statement time is an error, got %s %+v", rep.Result, rep.Differences)
	}
}
