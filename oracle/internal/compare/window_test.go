// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// locked is the fixture with a locking read 10ms before the instant is
// generated, as the ledger's transfer locks both accounts and then reads
// the clock.
func locked(id, ts string) *model.Case {
	c := fixture(id, ts)
	at, _ := time.Parse(time.RFC3339Nano, ts)
	lock := model.Statement{Seq: 2, Step: 0, Tx: 1, Kind: "lock", SQL: "SELECT * FROM accounts WHERE id = $1 FOR UPDATE",
		Params: []string{"text:a1"}, Tags: []string{"SELECT 1"}, At: at.Add(-10 * time.Millisecond).UTC().Format(time.RFC3339Nano)}
	var sqls []model.Statement
	for _, st := range c.SQL {
		if st.Seq >= 2 {
			st.Seq++
		}
		sqls = append(sqls, st)
	}
	c.SQL = append([]model.Statement{sqls[0], lock}, sqls[1:]...)
	c.Tx[0].Statements = []int{1, 2, 3, 4}
	c.Tx[1].Statements = []int{5}
	return c
}

func timeEntry(t *testing.T, n *model.CaseNoise, path string) model.NoiseEntry {
	t.Helper()
	for _, e := range n.Entries {
		if e.Class == project.ClassTime && e.Channel+e.Path == path {
			return e
		}
	}
	t.Fatalf("no instant at %s: %+v", path, n.Entries)
	return model.NoiseEntry{}
}

// TestInstantBoundedByPrecedingEvent: a locking read that merely happens
// before the clock is not a data dependency (D47). The request still is.
func TestInstantBoundedByPrecedingEvent(t *testing.T) {
	n, errs := DeriveNoise(locked(id1, us1), []*model.Case{locked(id2, us2), locked(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	e := timeEntry(t, n, "http/0/body/value/createdAt")
	if e.After != nil {
		t.Fatalf("a locking read is not a data dependency and must not bound the instant: %+v", e.After)
	}
	if rep := CompareCase(locked(id1, us1), locked(id4, us4), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("a faithful candidate fails: %+v", rep.Differences)
	}
	// 30ms early: after the step began, before the locking read.
	early := rewriteInstants(t, locked(id4, us4), us4, "2026-12-11T07:00:00.426789Z")
	if rep := CompareCase(locked(id1, us1), early, n, opts); rep.Result != model.ResultPass {
		t.Fatalf("an instant after the request and before the locking read must pass: %s %+v", rep.Result, rep.Differences)
	}
	// Before the request: the request is a real bound.
	before := rewriteInstants(t, locked(id4, us4), us4, "2026-12-11T07:00:00.396789Z")
	rep := CompareCase(locked(id1, us1), before, n, opts)
	if rep.Result != model.ResultFail || len(rep.Differences) == 0 || rep.Differences[0].Channel != model.ChanHTTP || !strings.Contains(rep.Differences[0].Note, "last event that preceded it") {
		t.Fatalf("an instant before the request must fail: %s %+v", rep.Result, rep.Differences)
	}
	// The same early candidate against a noise file with no event
	// recorded still passes: the bound is the step's start.
	old := *n
	old.Entries = append([]model.NoiseEntry(nil), n.Entries...)
	for i := range old.Entries {
		old.Entries[i].After = nil
	}
	if rep := CompareCase(locked(id1, us1), early, &old, opts); rep.Result != model.ResultPass {
		t.Fatalf("without the event the request window applies: %+v", rep.Differences)
	}
	// A candidate whose statement at the lock's position is different
	// SQL is reported on the SQL channel.
	other := locked(id4, us4)
	other.SQL[1].SQL = "SELECT * FROM accounts WHERE id = $1"
	other.SQL[1].Kind = "read"
	rep = CompareCase(locked(id1, us1), other, n, opts)
	if rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanSQL {
		t.Fatalf("a different event is reported on its own channel: %+v", rep.Differences)
	}
}

// clocked is locked plus a SELECT clock_timestamp() in the same
// transaction, before the insert that binds the instant.
func clocked(id, ts string, lead time.Duration) *model.Case {
	c := locked(id, ts)
	at, _ := time.Parse(time.RFC3339Nano, ts)
	clk := model.Statement{Seq: 2, Step: 0, Tx: 1, Kind: "read", SQL: "SELECT clock_timestamp()",
		Tags: []string{"SELECT 1"}, At: at.Add(-lead).UTC().Format(time.RFC3339Nano)}
	var sqls []model.Statement
	for _, st := range c.SQL {
		if st.Seq >= 2 {
			st.Seq++
		}
		sqls = append(sqls, st)
	}
	c.SQL = append([]model.Statement{sqls[0], clk}, sqls[1:]...)
	c.Tx[0].Statements = []int{1, 2, 3, 4, 5}
	c.Tx[1].Statements = []int{6}
	return c
}

// TestClockCallBoundsInstant: a clock call that led the value in every
// reference run is a lower bound. An untimed statement before it still
// takes an ordinal, so the clock is not ordinal 0.
func TestClockCallBoundsInstant(t *testing.T) {
	n, errs := DeriveNoise(clocked(id1, us1, 10*time.Millisecond), []*model.Case{clocked(id2, us2, 10*time.Millisecond), clocked(id3, us3, 10*time.Millisecond)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	e := timeEntry(t, n, "http/0/body/value/createdAt")
	if e.After == nil || !strings.Contains(e.After.Text, "clock_timestamp") || e.After.Ordinal == 0 {
		t.Fatalf("the clock call should bound the instant, after the untimed BEGIN: %+v", e.After)
	}
	if rep := CompareCase(clocked(id1, us1, 10*time.Millisecond), clocked(id4, us4, 10*time.Millisecond), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("a faithful candidate fails: %+v", rep.Differences)
	}
	// After the request, before the clock read.
	early := rewriteInstants(t, clocked(id4, us4, 10*time.Millisecond), us4, "2026-12-11T07:00:00.426789Z")
	rep := CompareCase(clocked(id1, us1, 10*time.Millisecond), early, n, opts)
	if rep.Result != model.ResultFail || len(rep.Differences) == 0 || !strings.Contains(rep.Differences[0].Note, "last event that preceded it") {
		t.Fatalf("an instant before the clock call that produced it must fail: %s %+v", rep.Result, rep.Differences)
	}
}

// TestEventMustLeadInEveryRun: an event that came before the value in
// two runs and after it in the third bounds nothing.
func TestEventMustLeadInEveryRun(t *testing.T) {
	third := clocked(id3, us3, 10*time.Millisecond)
	at, _ := time.Parse(time.RFC3339Nano, us3)
	third.SQL[1].At = at.Add(time.Millisecond).UTC().Format(time.RFC3339Nano)
	n, errs := DeriveNoise(clocked(id1, us1, 10*time.Millisecond), []*model.Case{clocked(id2, us2, 10*time.Millisecond), third}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if e := timeEntry(t, n, "http/0/body/value/createdAt"); e.After != nil {
		t.Fatalf("an event that did not lead in every run was kept: %+v", e.After)
	}
}

// TestSightingBeforeTheWindowIsNotUsed: the review's finding 8. The
// candidate ran an extra statement at start-up, so the position where the
// reference's insert stood holds an earlier item; its sighting must not
// invert the window and put a spurious instant first. The extra
// statement is what the report names.
func TestSightingBeforeTheWindowIsNotUsed(t *testing.T) {
	n := noiseUs(t)
	c := fixture(id4, us4)
	at, _ := time.Parse(time.RFC3339Nano, us4)
	c.SQL = append([]model.Statement{{Seq: 0, Step: -1, Tx: 9, Kind: "write", SQL: "CREATE TRIGGER tamper BEFORE INSERT ON things",
		Tags: []string{"CREATE TRIGGER"}, At: at.Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)}}, c.SQL...)
	c.SQL[0].Kind = "ddl"
	c.Tx = append(c.Tx, model.Tx{ID: 9, Step: -1, Implicit: true, Outcome: "commit", Statements: []int{0}})
	rep := CompareCase(fixture(id1, us1), c, n, opts)
	if rep.Result != model.ResultFail {
		t.Fatalf("want fail: %+v", rep)
	}
	for _, d := range rep.Differences {
		if d.Channel == model.ChanHTTP {
			t.Fatalf("a spurious instant difference is reported: %+v", rep.Differences)
		}
	}
	if rep.Differences[0].Channel != model.ChanSQL {
		t.Fatalf("the extra statement must be named first: %+v", rep.Differences)
	}
	sighted := false
	for _, l := range rep.Leniencies {
		if strings.HasPrefix(l.Residual, "window -") {
			t.Errorf("a negative window was used: %+v", l)
		}
		sighted = sighted || (l.Path == "/0/body/value/createdAt" && strings.Contains(l.Check, "first saw it on http/0"))
	}
	if !sighted {
		t.Errorf("the window must be bounded by a position that holds the value (http/0), not the shifted sql/0: %+v", rep.Leniencies)
	}
}

// A position holding the value bounds it even if the sighting precedes
// the request. A later HTTP response cannot erase the earlier sighting.
func TestEarlySightingOfTheValueStillBoundsIt(t *testing.T) {
	n := noiseUs(t)
	c := fixture(id4, us4)
	at, _ := time.Parse(time.RFC3339Nano, us4)
	c.SQL[1].At = stampOf(at.Add(-2 * time.Second))
	rep := CompareCase(fixture(id1, us1), c, n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Leniencies), "first saw it on sql/0") {
		t.Fatalf("the verified SQL sighting must bound the value: %s %+v", rep.Result, rep.Differences)
	}
}

// TestRequestDerivedUUIDFails: the third review's finding 3. A fresh
// version-4 id whose high 48 bits come from the request (the reviewer's
// uuid-derived-fresh) differs between the candidate's two runs, so the
// freshness check passes it; its random digits are not independent.
func TestRequestDerivedUUIDFails(t *testing.T) {
	n := noiseUs(t)
	var e model.NoiseEntry
	for _, x := range n.Entries {
		if x.Class == project.ClassUUID {
			e = x
		}
	}
	if !e.Random {
		t.Fatalf("the reference's version-4 ids should be marked random: %+v", e)
	}
	// The reviewer's two ids (results/uuid-derived-fresh-ids.json).
	a, b := "190442d2-6d4d-404d-9464-c68a0ba88fe4", "190442d2-6d4d-4f9e-8f8e-2e4bc4740752"
	ref := fixture(id1, us1)
	second := fixture(b, "2026-12-11T07:00:30.456789Z")
	rep := CompareCaseRepeat(ref, fixture(a, us4), second, n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Differences), "function of the request") {
		t.Fatalf("a partly derived id must fail: %s %+v", rep.Result, rep.Differences)
	}
	// Two random ids pass.
	if rep := CompareCaseRepeat(ref, fixture("6f1c3b2e-93d4-4e57-a0c9-1b7d2e4f5a60", us4),
		fixture("d2a9e7c4-1f38-4b06-9e5d-7c3a8b1f0e29", "2026-12-11T07:00:30.456789Z"), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("independent ids fail: %+v", rep.Differences)
	}
	if p := sharedTail(12); p > RandomAlpha {
		t.Errorf("12 shared digits (48 bits) must be beyond chance: p=%g", p)
	}
	if p := sharedTail(4); p < 0.01 {
		t.Errorf("4 shared digits are ordinary: p=%g", p)
	}
}

// TestShiftedPositionIsNotASighting: the fixture's
// stand-negative-hybrid-read.yaml ran one statement more at start-up, so
// every SQL position of the reference held the statement before it; the
// insert's position held the locking read, inside the window, and its
// sighting made the instant look late, named first on http. Only
// positions that hold the value are sightings of it.
func TestShiftedPositionIsNotASighting(t *testing.T) {
	n, errs := DeriveNoise(exact(locked(id1, us1)), []*model.Case{exact(locked(id2, us2)), exact(locked(id3, us3))}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	c := exact(locked(id4, us4))
	at, _ := time.Parse(time.RFC3339Nano, us4)
	c.SQL = append([]model.Statement{{Seq: 0, Step: -1, Tx: 9, Kind: "read", SQL: "select current_catalog, count(*) from accounts",
		Tags: []string{"SELECT 1"}, At: at.Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)}}, c.SQL...)
	c.Tx = append(c.Tx, model.Tx{ID: 9, Step: -1, Implicit: true, Outcome: "commit", Statements: []int{0}})
	rep := CompareCase(exact(locked(id1, us1)), c, n, opts)
	if rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanSQL {
		t.Fatalf("the extra statement must be named first: %s %+v", rep.Result, rep.Differences)
	}
	for _, d := range rep.Differences {
		if d.Channel == model.ChanHTTP {
			t.Fatalf("a spurious instant difference is reported: %+v", rep.Differences)
		}
	}
}

// TestValueSeenOnlyBeforeItsWindowFails: when every sighting precedes the
// window and nothing else differs, the case still fails.
func TestValueSeenOnlyBeforeItsWindowFails(t *testing.T) {
	n := noiseUs(t)
	c := fixture(id4, us4)
	at, _ := time.Parse(time.RFC3339Nano, us4)
	early := at.Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)
	c.HTTP[0].Received = early
	c.SQL[1].At = early
	c.Dumped = early
	rep := CompareCase(fixture(id1, us1), c, n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(rep.Differences[0].Note, "first saw it") {
		t.Fatalf("a value seen only before its window must not pass: %s %+v", rep.Result, rep.Differences)
	}
}

func TestRepeatRecordingErrorFailsCase(t *testing.T) {
	repeat := fixture(id5, us3)
	repeat.Error = "the implementation's build identity changed during the case"
	rep := CompareCaseRepeat(fixture(id1, us1), fixture(id4, us4), repeat, noiseUs(t), opts)
	if rep.Result != model.ResultError || !strings.Contains(rep.Error, repeat.Error) {
		t.Fatalf("a second recording with an error must be an error: %+v", rep)
	}
}

func TestUnrelatedEventsCannotBoundInstant(t *testing.T) {
	makeRun := func(id, ts string) *model.Case {
		c := exact(locked(id, ts))
		at, _ := time.Parse(time.RFC3339Nano, ts)
		c.SQL = append(c.SQL, model.Statement{Seq: 9, Step: 0, Tx: 9, Kind: "write",
			SQL: "UPDATE elsewhere SET n = n + 1", Tags: []string{"UPDATE 1"}, At: stampOf(at.Add(-time.Millisecond))})
		c.Tx = append(c.Tx, model.Tx{ID: 9, Step: 0, Statements: []int{9}})
		c.Messages[0].Timestamp = stampOf(at.Add(3 * time.Millisecond))
		return c
	}
	for _, group := range []bool{false, true} {
		ref, a, b := makeRun(id1, us1), makeRun(id2, us2), makeRun(id3, us3)
		if group {
			for _, c := range []*model.Case{ref, a, b} {
				c.Steps[0].Kind = "group"
			}
		}
		n, errs := DeriveNoise(ref, []*model.Case{a, b}, opts)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		got := timeEntry(t, n, "http/0/body/value/createdAt").After
		if got != nil {
			t.Errorf("group=%v: a locking read or an unrelated statement bounded the instant: %+v", group, got)
		}
		if got := timeEntry(t, n, "message/0/timestamp").After; got != nil {
			t.Errorf("group=%v: standalone broker timestamp has no transaction provenance: %+v", group, got)
		}
	}
}

func TestVerifiedBindOutranksInferredBound(t *testing.T) {
	c := locked(id4, us4)
	at, _ := time.Parse(time.RFC3339Nano, us4)
	c.SQL[1].At = stampOf(at.Add(-4 * time.Millisecond))
	c.SQL[2].At = stampOf(at.Add(-7 * time.Millisecond))
	c.Outbound[0].At = stampOf(at.Add(-4 * time.Millisecond))
	ref := locked(id1, us1)
	n, errs := DeriveNoise(ref, []*model.Case{locked(id2, us2), locked(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, legacy := range []bool{false, true} {
		if legacy {
			for i := range n.Entries {
				e := &n.Entries[i]
				if e.Class == project.ClassTime {
					e.After = &model.EventRef{Channel: model.ChanOutbound, Step: 0, Text: "POST /check"}
				}
			}
		}
		rep := CompareCase(ref, c, n, opts)
		if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Differences), "an instant in") {
			t.Errorf("legacy=%v: the instant is later than its verified SQL sighting: %s %+v", legacy, rep.Result, rep.Differences)
		}
	}
}

func TestPartialRecordingRequiresProofAgainstThisReference(t *testing.T) {
	ref, stopped := fixture(id1, us1), locked(id4, us4)
	step := 0
	stopped.TxStopStep = &step
	if rep := CompareCase(ref, stopped, nil, opts); rep.Result != model.ResultFail || rep.Differences[0].Path != "/firstEffect" {
		t.Fatalf("the transaction proof must be the verdict: %s %+v", rep.Result, rep.Differences)
	}
	if rep := CompareCaseRepeat(ref, fixture(id4, us4), stopped, nil, opts); rep.Result != model.ResultFail {
		t.Fatalf("the second run's transaction proof must reach the verdict: %s", rep.Result)
	}
	if rep := CompareCase(locked(id1, us1), stopped, nil, opts); rep.Result != model.ResultError {
		t.Fatalf("a partial recording cannot pass without the proof: %s", rep.Result)
	}
}
