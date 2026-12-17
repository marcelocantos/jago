// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

var opts = project.Options{ContractHeaders: suite.DefaultContractHeaders, OutboundHeaders: suite.DefaultOutboundHeaders,
	CompareStartup: true, ClockToleranceMs: 2000}

// fixture builds a recording of a create-then-read case whose generated
// id and timestamp are id and ts; its steps ran around ts.
func fixture(id, ts string) *model.Case {
	ptr := func(s string) *string { return &s }
	at, _ := time.Parse(time.RFC3339Nano, ts)
	stamp := func(d time.Duration) string { return at.Add(d).UTC().Format(time.RFC3339Nano) }
	return &model.Case{
		Case: "create", Operation: "POST /things", SQLMode: suite.SQLWrites,
		Steps: []model.StepInfo{
			{Index: 0, Kind: "request", Name: "create", Start: stamp(-50 * time.Millisecond), End: stamp(100 * time.Millisecond)},
			{Index: 1, Kind: "request", Name: "read", Start: stamp(100 * time.Millisecond), End: stamp(400 * time.Millisecond)},
		},
		HTTP: []model.Exchange{
			{Step: 0, Name: "create", Method: "POST", Path: "/things", RequestBody: model.Body{Kind: "empty"}, Status: 201,
				Sent: stamp(-49 * time.Millisecond), Received: stamp(90 * time.Millisecond),
				Headers: map[string]string{"Location": "/things/" + id, "Content-Type": "application/json", "Date": ts},
				Body:    model.Body{Kind: "json", Value: map[string]any{"id": id, "createdAt": ts, "amount": json.Number("30.00")}}},
			{Step: 1, Name: "read", Method: "GET", Path: "/things/" + id, RequestBody: model.Body{Kind: "empty"}, Status: 200,
				Sent: stamp(101 * time.Millisecond), Received: stamp(390 * time.Millisecond),
				Body: model.Body{Kind: "json", Value: map[string]any{"id": id}}},
		},
		SQL: []model.Statement{
			{Seq: 1, Step: 0, Tx: 1, Kind: "tx", SQL: "BEGIN", Tags: []string{"BEGIN"}},
			{Seq: 2, Step: 0, Tx: 1, Kind: "write", SQL: "INSERT INTO things VALUES ($1, $2, $3)",
				Params: []string{"uuid:" + id, "num:30", "tstz:" + ts}, Tags: []string{"INSERT 0 1"}, At: stamp(2 * time.Millisecond)},
			{Seq: 3, Step: 0, Tx: 1, Kind: "tx", SQL: "COMMIT", Tags: []string{"COMMIT"}},
			{Seq: 4, Step: 1, Tx: 2, Kind: "read", SQL: "SELECT * FROM things WHERE id = $1", Params: []string{"uuid:" + id}, Tags: []string{"SELECT 1"},
				At: stamp(150 * time.Millisecond)},
		},
		Tx: []model.Tx{
			{ID: 1, Step: 0, Outcome: "commit", Isolation: "read committed", Statements: []int{1, 2, 3}},
			{ID: 2, Step: 1, Implicit: true, Outcome: "commit", Isolation: "read committed", Statements: []int{4}},
		},
		Started: stamp(-3 * time.Second), Dumped: stamp(900 * time.Millisecond),
		Clock: &model.Clock{Service: "host: test", DBOffsetNs: 0, DBUncertaintyNs: 100000, DBSamples: 10},
		Messages: []model.Message{{Topic: "things", Partition: 1, Key: ptr(id), Seen: stamp(300 * time.Millisecond),
			Value: model.Body{Kind: "json", Value: map[string]any{"id": id, "amount": json.Number("30")}}}},
		Outbound: []model.OutboundCall{{Stub: "risk", Step: 0, Method: "POST", Path: "/check",
			Headers: map[string]string{"Content-Type": "application/json", "User-Agent": "x"},
			Body:    model.Body{Kind: "json", Value: map[string]any{"amount": json.Number("30")}}, Status: 200}},
		State: map[string]*model.Table{"things": {Columns: []string{"id", "amount", "created_at"}, PrimaryKey: []string{"id"},
			Rows: []map[string]string{{"id": "uuid:" + id, "amount": "num:30", "created_at": "tstz:" + ts}}}},
		Peer: []model.PeerObservation{{Step: 0, Name: "before", At: "before-commit", Fired: true, Rows: [][]string{{"int:0"}}}},
	}
}

const (
	id1, id2, id3, id4, id5 = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222",
		"33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444", "55555555-5555-4555-8555-555555555555"
	ts1, ts2, ts3, ts4 = "2026-12-10T01:00:00.1Z", "2026-12-10T01:00:05.2Z", "2026-12-10T01:00:09.3Z", "2026-12-11T07:00:00.4Z"
)

func noise(t *testing.T) *model.CaseNoise {
	t.Helper()
	n, errs := DeriveNoise(fixture(id1, ts1), []*model.Case{fixture(id2, ts2), fixture(id3, ts3)}, opts)
	if len(errs) > 0 {
		t.Fatalf("unexpected structural differences: %v", errs)
	}
	return n
}

func TestNoiseCorrelatesAcrossChannels(t *testing.T) {
	n := noise(t)
	groups := map[int]map[string]bool{}
	for _, e := range n.Entries {
		if e.Kind != model.NoiseCorrelate {
			continue
		}
		if groups[e.Group] == nil {
			groups[e.Group] = map[string]bool{}
		}
		groups[e.Group][e.Channel] = true
	}
	// The id appears on every channel except tx and peer; one group must
	// span them.
	found := false
	for _, chans := range groups {
		if chans[model.ChanHTTP] && chans[model.ChanSQL] && chans[model.ChanMessage] && chans[model.ChanState] {
			found = true
		}
	}
	if !found {
		t.Fatalf("no correlated group spans http, sql, message and state: %+v", n.Entries)
	}
}

func TestIdenticalImplementationPasses(t *testing.T) {
	cand := fixture(id4, ts4)
	cand.HTTP[0].Headers["Server"] = "something else"
	rep := CompareCase(fixture(id1, ts1), cand, noise(t), opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("want pass, got %s: %+v", rep.Result, rep.Differences)
	}
	// A header outside the contract set is information only.
	if len(rep.Info) != 1 || rep.Info[0].Path != "/headers/Server" {
		t.Errorf("expected the Server header as information, got %+v", rep.Info)
	}
}

func TestBrokenCorrelationFails(t *testing.T) {
	c := fixture(id4, ts4)
	c.SQL[1].Params[0] = "uuid:" + id5 // the row's id is not the one returned
	rep := CompareCase(fixture(id1, ts1), c, noise(t), opts)
	if rep.Result != model.ResultFail || len(rep.Differences) == 0 || rep.Differences[0].Channel != model.ChanSQL {
		t.Fatalf("want a SQL difference, got %s %+v", rep.Result, rep.Differences)
	}
	if !strings.Contains(rep.Differences[0].Note, "must equal") {
		t.Errorf("note should explain the correlation: %q", rep.Differences[0].Note)
	}
}

func TestConflatedValuesFail(t *testing.T) {
	// The candidate uses its id where the reference had a timestamp-like
	// generated value of another group: shape check.
	c := fixture(id4, ts4)
	c.HTTP[0].Body.Value.(map[string]any)["createdAt"] = id4
	rep := CompareCase(fixture(id1, ts1), c, noise(t), opts)
	if rep.Result != model.ResultFail {
		t.Fatalf("want fail, got %s", rep.Result)
	}
}

// TestEveryChannelNoticed changes one thing per channel and expects that
// channel, with the item index, to be reported.
func TestEveryChannelNoticed(t *testing.T) {
	n := noise(t)
	cases := []struct {
		channel string
		index   int
		change  func(c *model.Case)
	}{
		{model.ChanHTTP, 0, func(c *model.Case) { c.HTTP[0].Status = 200 }},
		{model.ChanHTTP, 1, func(c *model.Case) { c.HTTP[1].Body.Value = map[string]any{"id": id4, "extra": true} }},
		{model.ChanHTTP, 0, func(c *model.Case) { c.HTTP[0].Headers["Content-Type"] = "text/plain" }},
		{model.ChanSQL, 0, func(c *model.Case) { c.SQL[1].Params[1] = "num:31" }},
		{model.ChanSQL, 2, func(c *model.Case) { c.SQL = c.SQL[:3]; c.Tx[1].Statements = nil }}, // read budget
		{model.ChanTx, 0, func(c *model.Case) { c.Tx[0].Outcome = "rollback" }},
		{model.ChanTx, 0, func(c *model.Case) { c.Tx[0].Implicit = true }},
		{model.ChanMessage, 0, func(c *model.Case) { c.Messages[0].Partition = 2 }},
		{model.ChanMessage, 1, func(c *model.Case) { c.Messages = append(c.Messages, c.Messages[0]) }},
		{model.ChanOutbound, 0, func(c *model.Case) {
			c.Outbound[0].Body.Value = map[string]any{"amount": json.Number("31")}
		}},
		{model.ChanOutbound, 0, func(c *model.Case) { c.Outbound[0].Headers["X-Tenant-Id"] = "t2" }},
		{model.ChanState, 1, func(c *model.Case) { c.State["things"].Rows[0]["amount"] = "num:29" }},
		{model.ChanPeer, 0, func(c *model.Case) { c.Peer[0].Rows = [][]string{{"int:1"}} }},
		{model.ChanPeer, 0, func(c *model.Case) { c.Peer[0].Fired = false }},
	}
	for i, tc := range cases {
		c := fixture(id4, ts4)
		tc.change(c)
		rep := CompareCase(fixture(id1, ts1), c, n, opts)
		var got *model.Difference
		for k := range rep.Differences {
			if rep.Differences[k].Channel == tc.channel {
				got = &rep.Differences[k]
			}
		}
		if rep.Result != model.ResultFail || got == nil {
			t.Errorf("change %d: want a %s difference, got %s %+v", i, tc.channel, rep.Result, rep.Differences)
			continue
		}
		if got.Index != tc.index {
			t.Errorf("change %d: %s difference at item %d, want %d (%+v)", i, tc.channel, got.Index, tc.index, *got)
		}
	}
}

func TestOutboundHeadersOutsideTheSetIgnored(t *testing.T) {
	c := fixture(id4, ts4)
	c.Outbound[0].Headers["User-Agent"] = "Go-http-client/1.1"
	if rep := CompareCase(fixture(id1, ts1), c, noise(t), opts); rep.Result != model.ResultPass {
		t.Fatalf("User-Agent is not compared, got %+v", rep.Differences)
	}
}

func TestErrorsAreNotPasses(t *testing.T) {
	c := fixture(id4, ts4)
	c.Error = "the implementation did not start"
	if rep := CompareCase(fixture(id1, ts1), c, noise(t), opts); rep.Result != model.ResultError {
		t.Fatalf("want error, got %s", rep.Result)
	}
	ref := fixture(id1, ts1)
	ref.Anomalies = []string{"COPY is not recorded"}
	if rep := CompareCase(ref, fixture(id4, ts4), noise(t), opts); rep.Result != model.ResultError {
		t.Fatalf("want error for an anomalous reference, got %s", rep.Result)
	}
	if rep := CompareCase(fixture(id1, ts1), nil, noise(t), opts); rep.Result != model.ResultError {
		t.Fatalf("want error for a missing candidate case, got %s", rep.Result)
	}
}

// twoParallel is a case whose one step ran two transfers concurrently.
func twoParallel(firstAmount, secondAmount string) *model.Case {
	return &model.Case{
		Case: "pair", Operation: "POST /x", SQLMode: suite.SQLWrites,
		Steps: []model.StepInfo{{Index: 0, Kind: "group", Name: "g", Parallel: true}},
		HTTP: []model.Exchange{
			{Step: 0, Name: "first", Method: "POST", Path: "/x", RequestBody: model.Body{Kind: "empty"}, Status: 204, Body: model.Body{Kind: "empty"}},
			{Step: 0, Name: "second", Method: "POST", Path: "/x", RequestBody: model.Body{Kind: "empty"}, Status: 204, Body: model.Body{Kind: "empty"}},
		},
		SQL: []model.Statement{
			{Seq: 1, Step: 0, Tx: 1, Kind: "write", SQL: "UPDATE a SET v = v - $1", Params: []string{"num:" + firstAmount}, Tags: []string{"UPDATE 1"}},
			{Seq: 2, Step: 0, Tx: 2, Kind: "write", SQL: "UPDATE a SET v = v - $1", Params: []string{"num:" + secondAmount}, Tags: []string{"UPDATE 1"}},
		},
		Tx: []model.Tx{
			{ID: 1, Step: 0, Outcome: "commit", Statements: []int{1}},
			{ID: 2, Step: 0, Outcome: "commit", Statements: []int{2}},
		},
		State: map[string]*model.Table{},
	}
}

func TestParallelStepsCompareAsMultisets(t *testing.T) {
	ref := twoParallel("30", "40")
	n, errs := DeriveNoise(ref, []*model.Case{twoParallel("40", "30")}, opts)
	if len(errs) != 0 || len(n.Entries) != 0 {
		t.Fatalf("order within a parallel step should not be noise: %+v", n.Entries)
	}
	if rep := CompareCase(ref, twoParallel("40", "30"), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("swapped order should pass: %+v", rep.Differences)
	}
	if rep := CompareCase(ref, twoParallel("40", "40"), n, opts); rep.Result != model.ResultFail {
		t.Fatal("a changed amount should fail")
	}
}

// TestStructuralDifferenceIsNotNoise: a message present in one run and
// absent in another, or a status that differs, means the reference is
// not reproducible; noise derivation fails and names case and channel.
func TestStructuralDifferenceIsNotNoise(t *testing.T) {
	ref := fixture(id1, ts1)
	ctl := fixture(id2, ts2)
	ctl.Messages = nil
	if _, errs := DeriveNoise(ref, []*model.Case{ctl}, opts); len(errs) == 0 || !strings.HasPrefix(errs[0], "message/0") {
		t.Fatalf("a missing message must fail noise derivation on the message channel, got %v", errs)
	}
	ctl = fixture(id2, ts2)
	ctl.HTTP[0].Status = 503
	if _, errs := DeriveNoise(ref, []*model.Case{ctl}, opts); len(errs) == 0 || !strings.Contains(errs[0], "status") {
		t.Fatalf("a differing status must fail noise derivation, got %v", errs)
	}
	ctl = fixture(id2, ts2)
	ctl.Tx[0].Outcome = "rollback"
	if _, errs := DeriveNoise(ref, []*model.Case{ctl}, opts); len(errs) == 0 {
		t.Fatal("a differing transaction outcome must fail noise derivation")
	}
}

// TestLegacyUnstableNoiseIsAnError: an old noise file that switched a
// channel off cannot make a dropped message pass.
func TestLegacyUnstableNoiseIsAnError(t *testing.T) {
	n := noise(t)
	n.Entries = append(n.Entries, model.NoiseEntry{Channel: model.ChanMessage, Path: "", Token: -1, Kind: model.NoiseUnstable})
	c := fixture(id4, ts4)
	c.Messages = nil
	if rep := CompareCase(fixture(id1, ts1), c, n, opts); rep.Result != model.ResultError {
		t.Fatalf("want error, got %s", rep.Result)
	}
}

// TestConstantClockFails: one constant instant on every generated
// timestamp (the review's clock attack) is outside the candidate's own
// step window.
func TestConstantClockFails(t *testing.T) {
	c := fixture(id4, ts4)
	b, _ := json.Marshal(c)
	b = []byte(strings.ReplaceAll(string(b), ts4, "2020-01-01T00:00:00Z"))
	var cand model.Case
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&cand); err != nil {
		t.Fatal(err)
	}
	cand.Steps = c.Steps // the candidate's own clock still ran
	rep := CompareCase(fixture(id1, ts1), &cand, noise(t), opts)
	if rep.Result != model.ResultFail || !strings.Contains(rep.Differences[0].Note, "instant") {
		t.Fatalf("want a clock difference, got %s %+v", rep.Result, rep.Differences)
	}
}

// TestInstantsMustKeepTheirOrder: two generated instants the reference
// always wrote in order may not collapse onto one value.
func TestInstantsMustKeepTheirOrder(t *testing.T) {
	two := func(id, ts string, later time.Duration) *model.Case {
		c := fixture(id, ts)
		at, _ := time.Parse(time.RFC3339Nano, ts)
		c.HTTP[1].Body.Value = map[string]any{"id": id, "readAt": at.Add(later).UTC().Format(time.RFC3339Nano)}
		return c
	}
	n, errs := DeriveNoise(two(id1, ts1, 150*time.Millisecond), []*model.Case{two(id2, ts2, 160*time.Millisecond), two(id3, ts3, 170*time.Millisecond)}, opts)
	if len(errs) > 0 || len(n.Order) == 0 {
		t.Fatalf("want orderings, got %v %v", n.Order, errs)
	}
	if rep := CompareCase(two(id1, ts1, 150*time.Millisecond), two(id4, ts4, 155*time.Millisecond), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("a faithful candidate fails: %+v", rep.Differences)
	}
	if rep := CompareCase(two(id1, ts1, 150*time.Millisecond), two(id4, ts4, -10*time.Millisecond), n, opts); rep.Result != model.ResultFail {
		t.Fatal("instants out of their reference order must fail")
	}
}

func TestUUIDVersionAndReuseAcrossCases(t *testing.T) {
	n := noise(t)
	bad := fixture("44444444-4444-1444-8444-444444444444", ts4) // version 1 where the reference used 4
	if rep := CompareCase(fixture(id1, ts1), bad, n, opts); rep.Result != model.ResultFail {
		t.Fatal("a UUID of another version must fail")
	}
	// The same candidate id in two cases where the reference generated
	// two different ones.
	refA, refB := fixture(id1, ts1), fixture(id2, ts2)
	refA.Case, refB.Case = "a", "b"
	candA, candB := fixture(id4, ts4), fixture(id4, ts4)
	candA.Case, candB.Case = "a", "b"
	rep := Compare(&CompareArgs{Ref: map[string]*model.Case{"a": refA, "b": refB}, RefOrder: []string{"a", "b"},
		Cand:  map[string]*model.Case{"a": candA, "b": candB},
		Noise: &model.Noise{Cases: map[string]*model.CaseNoise{"a": n, "b": n}}, Options: opts})
	if rep.Result != model.ResultFail || rep.Cases[1].Result != model.ResultFail {
		t.Fatalf("one UUID reused across cases must fail: %+v", rep.Cases)
	}
}

// TestScaleIsCompared: 30.00 and 30 differ unless the suite opts out.
func TestScaleIsCompared(t *testing.T) {
	n := noise(t)
	c := fixture(id4, ts4)
	c.HTTP[0].Body.Value.(map[string]any)["amount"] = json.Number("30")
	if rep := CompareCase(fixture(id1, ts1), c, n, opts); rep.Result != model.ResultFail {
		t.Fatal("30 for 30.00 in a JSON body must fail")
	}
	c = fixture(id4, ts4)
	c.SQL[1].Params[1] = "num:30.0"
	ref := fixture(id1, ts1)
	ref.SQL[1].Params[1] = "num:30.00"
	if rep := CompareCase(ref, c, n, opts); rep.Result != model.ResultFail {
		t.Fatal("a numeric bind with another scale must fail")
	}
	loose := opts
	loose.NumbersByValue = true
	rep := CompareCase(ref, c, n, loose)
	if rep.Result != model.ResultPass {
		t.Fatalf("numbers: value must accept another scale: %+v", rep.Differences)
	}
	found := false
	for _, l := range rep.Lenient {
		if strings.Contains(l, "numbers: value") {
			found = true
		}
	}
	if !found {
		t.Errorf("the report must say numbers were compared by value: %v", rep.Lenient)
	}
}

// TestReadPredicateIsCompared: in the default (exact) mode a read whose
// text lost a predicate fails; in writes mode the report says reads were
// not compared.
func TestReadPredicateIsCompared(t *testing.T) {
	ref, cand := fixture(id1, ts1), fixture(id4, ts4)
	ref.SQLMode, cand.SQLMode = suite.SQLExact, suite.SQLExact
	cand.SQL[3].SQL = "SELECT * FROM things"
	n, errs := DeriveNoise(ref, []*model.Case{func() *model.Case { c := fixture(id2, ts2); c.SQLMode = suite.SQLExact; return c }()}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if rep := CompareCase(ref, cand, n, opts); rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanSQL {
		t.Fatalf("a read without its predicate must fail on sql: %+v", rep)
	}
}

// TestStartupSQLIsCompared: a write before the first step is compared.
func TestStartupSQLIsCompared(t *testing.T) {
	n := noise(t)
	c := fixture(id4, ts4)
	c.SQL = append(c.SQL, model.Statement{Seq: 99, Step: -1, Tx: 9, Kind: "write", SQL: "UPDATE things SET hidden = 1", Tags: []string{"UPDATE 3"}})
	c.Tx = append(c.Tx, model.Tx{ID: 9, Step: -1, Implicit: true, Outcome: "commit", Statements: []int{99}})
	if rep := CompareCase(fixture(id1, ts1), c, n, opts); rep.Result != model.ResultFail {
		t.Fatal("a write at start-up must be compared")
	}
}

// legacy strips the timings a recording made before 10 December 2026
// (second review) lacked.
func legacy(c *model.Case) *model.Case {
	for i := range c.HTTP {
		c.HTTP[i].Sent, c.HTTP[i].Received = "", ""
	}
	for i := range c.SQL {
		c.SQL[i].At = ""
	}
	for i := range c.Messages {
		c.Messages[i].Seen = ""
	}
	c.Started, c.Dumped, c.Clock = "", "", nil
	return c
}

// shift moves every generated instant of a recording by d (the review's
// one-second-late clock), or truncates them when trunc is set.
func rewriteInstants(t *testing.T, c *model.Case, ts string, to string) *model.Case {
	t.Helper()
	b, _ := json.Marshal(c)
	b = []byte(strings.ReplaceAll(string(b), ts, to))
	var out model.Case
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatal(err)
	}
	out.Steps, out.HTTP[0].Sent, out.HTTP[0].Received = c.Steps, c.HTTP[0].Sent, c.HTTP[0].Received
	return &out
}

const (
	us1, us2, us3, us4 = "2026-12-10T01:00:00.123456Z", "2026-12-10T01:00:05.234567Z", "2026-12-10T01:00:09.345678Z", "2026-12-11T07:00:00.456789Z"
)

func noiseUs(t *testing.T) *model.CaseNoise {
	t.Helper()
	n, errs := DeriveNoise(fixture(id1, us1), []*model.Case{fixture(id2, us2), fixture(id3, us3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return n
}

// TestInstantWindowIsRequestToFirstSighting: the window is the
// candidate's own request-to-first-sighting interval, not seconds of
// tolerance. One second late fails; a faithful clock passes; the report
// states the window's width.
func TestInstantWindowIsRequestToFirstSighting(t *testing.T) {
	n := noiseUs(t)
	var e model.NoiseEntry
	for _, x := range n.Entries {
		if x.Class == project.ClassTime {
			e = x
		}
	}
	if e.Rule != RuleSeen || e.Digits != 6 {
		t.Fatalf("instant entry not bounded by sightings: %+v", e)
	}
	rep := CompareCase(fixture(id1, us1), fixture(id4, us4), n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("a faithful candidate fails: %+v", rep.Differences)
	}
	found := false
	for _, l := range rep.Leniencies {
		if strings.Contains(l.What, "instant") && strings.Contains(l.Residual, "window") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the report must state each instant's window: %+v", rep.Leniencies)
	}
	late := rewriteInstants(t, fixture(id4, us4), us4, "2026-12-11T07:00:01.456789Z")
	if rep := CompareCase(fixture(id1, us1), late, n, opts); rep.Result != model.ResultFail || !strings.Contains(rep.Differences[0].Note, "first saw") {
		t.Fatalf("an instant one second late must fail: %s %+v", rep.Result, rep.Differences)
	}
	// 30ms late is still after the statement that carried it arrived.
	late = rewriteInstants(t, fixture(id4, us4), us4, "2026-12-11T07:00:00.486789Z")
	if rep := CompareCase(fixture(id1, us1), late, n, opts); rep.Result != model.ResultFail {
		t.Fatalf("an instant later than the statement that carried it must fail: %+v", rep.Differences)
	}
	// Legacy recordings keep the old rule (step window ± tolerance).
	ln, errs := DeriveNoise(legacy(fixture(id1, us1)), []*model.Case{legacy(fixture(id2, us2)), legacy(fixture(id3, us3))}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, x := range ln.Entries {
		if x.Class == project.ClassTime && (x.Rule != "" || x.Lo == nil) {
			t.Fatalf("legacy entry: %+v", x)
		}
	}
}

// TestTruncatedInstants: whole seconds lose six digits each; the
// replay-wide precision test reports them, a faithful candidate does not.
func TestTruncatedInstants(t *testing.T) {
	n := noiseUs(t)
	refA, refB := fixture(id1, us1), fixture(id2, us2)
	refA.Case, refB.Case = "a", "b"
	mk := func(id, ts, to string, name string) *model.Case {
		c := rewriteInstants(t, fixture(id, ts), ts, to)
		c.Case = name
		return c
	}
	// The candidate's own steps ran around a whole second, so the window
	// alone cannot tell.
	candA := mk(id4, "2026-12-11T07:00:00.000001Z", "2026-12-11T07:00:00Z", "a")
	candB := mk(id5, "2026-12-11T07:00:00.000001Z", "2026-12-11T07:00:00Z", "b")
	rep := Compare(&CompareArgs{Ref: map[string]*model.Case{"a": refA, "b": refB}, RefOrder: []string{"a", "b"},
		Cand:  map[string]*model.Case{"a": candA, "b": candB},
		Noise: &model.Noise{Cases: map[string]*model.CaseNoise{"a": n, "b": n}}, Options: opts})
	if rep.Result != model.ResultFail || !strings.Contains(rep.Cases[0].Differences[0].Note, "coarser") {
		t.Fatalf("whole-second instants must fail the precision test: %s %+v (%s)", rep.Result, rep.Cases, rep.Precision)
	}
	good := Compare(&CompareArgs{Ref: map[string]*model.Case{"a": refA, "b": refB}, RefOrder: []string{"a", "b"},
		Cand:  map[string]*model.Case{"a": mk(id4, us4, us4, "a"), "b": mk(id5, "2026-12-11T07:00:00.456780Z", "2026-12-11T07:00:00.456780Z", "b")},
		Noise: &model.Noise{Cases: map[string]*model.CaseNoise{"a": n, "b": n}}, Options: opts})
	if good.Result != model.ResultPass {
		t.Fatalf("a faithful candidate (one trailing zero) fails: %+v (%s)", good.Cases, good.Precision)
	}
}

func TestPrecisionTestProbabilities(t *testing.T) {
	p, loss, n := precisionTest([]precisionObs{{refDigits: 6, digits: 0}})
	if loss != 6 || n != 1 || p < 0.9e-6 || p > 1.1e-6 {
		t.Fatalf("one whole-second value: p=%g loss=%d n=%d", p, loss, n)
	}
	p, _, _ = precisionTest([]precisionObs{{refDigits: 6, digits: 0}, {refDigits: 3, digits: 3}})
	if p > PrecisionAlpha {
		t.Fatalf("one whole-second value beside a millisecond one must be reported: p=%g", p)
	}
	p, _, _ = precisionTest([]precisionObs{{refDigits: 6, digits: 5}, {refDigits: 6, digits: 6}})
	if p < 0.1 {
		t.Fatalf("one trailing zero is ordinary: p=%g", p)
	}
	p, _, _ = precisionTest([]precisionObs{{refDigits: 6, digits: 3}})
	if p < 0.9e-3 || p > 1.1e-3 {
		t.Fatalf("one value truncated to milliseconds: p=%g, want 1e-3 (below the test's power)", p)
	}
	var many []precisionObs
	for i := 0; i < 10; i++ {
		many = append(many, precisionObs{refDigits: 6, digits: 3})
	}
	if p, _, _ = precisionTest(many); p > PrecisionAlpha {
		t.Fatalf("ten values truncated to milliseconds must be reported: p=%g", p)
	}
}

// TestFixedSeparationKept: an expiry an hour after a creation in every
// reference run must stay an hour after it.
func TestFixedSeparationKept(t *testing.T) {
	two := func(id, ts string, gap time.Duration) *model.Case {
		c := fixture(id, ts)
		at, _ := time.Parse(time.RFC3339Nano, ts)
		c.HTTP[0].Body.Value.(map[string]any)["expiresAt"] = at.Add(gap).UTC().Format(time.RFC3339Nano)
		return c
	}
	n, errs := DeriveNoise(two(id1, us1, time.Hour), []*model.Case{two(id2, us2, time.Hour), two(id3, us3, time.Hour)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	fixed := false
	for _, r := range n.Order {
		if r.Rel == "+" && (r.DeltaNs == int64(time.Hour) || r.DeltaNs == -int64(time.Hour)) {
			fixed = true
		}
	}
	if !fixed {
		t.Fatalf("no fixed separation recorded: %+v", n.Order)
	}
	// The expiry is outside every window (an hour ahead), so judge the
	// relation alone: drop the window bound of the expiry entry.
	for i := range n.Entries {
		if strings.HasSuffix(n.Entries[i].Path, "expiresAt") {
			n.Entries[i].HiNs = ptr64(int64(2 * time.Hour))
		}
	}
	if rep := CompareCase(two(id1, us1, time.Hour), two(id4, us4, time.Hour), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("a faithful candidate fails: %+v", rep.Differences)
	}
	rep := CompareCase(two(id1, us1, time.Hour), two(id4, us4, 59*time.Minute), n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Differences), "same amount") {
		t.Fatalf("a separation of 59 minutes must fail: %+v", rep.Differences)
	}
}

func ptr64(v int64) *int64 { return &v }

// TestRepeatRunMustGenerateFreshValues: one constant UUID passes a single
// case (the review's finding 3); a second run of the candidate shows it.
func TestRepeatRunMustGenerateFreshValues(t *testing.T) {
	n := noiseUs(t)
	ref := fixture(id1, us1)
	fixedA, fixedB := fixture(id4, us4), fixture(id4, "2026-12-11T07:00:30.456789Z")
	fixedB.Steps[0].Start = "2026-12-11T07:00:30.406789Z"
	fixedB.Steps[1].Start = "2026-12-11T07:00:30.556789Z"
	if rep := CompareCase(ref, fixedA, n, opts); rep.Result != model.ResultPass {
		t.Fatalf("one run alone: %+v", rep.Differences)
	}
	rep := CompareCaseRepeat(ref, fixedA, fixedB, n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Differences), "two runs of the candidate generated the same one") {
		t.Fatalf("a UUID repeated between two candidate runs must fail: %+v", rep.Differences)
	}
	fresh := fixture(id5, "2026-12-11T07:00:30.456789Z")
	if rep := CompareCaseRepeat(ref, fixedA, fresh, n, opts); rep.Result != model.ResultPass {
		t.Fatalf("fresh values in the second run: %+v", rep.Differences)
	}
	for _, l := range CompareCase(ref, fixedA, n, opts).Leniencies {
		if strings.HasPrefix(l.Check, "a UUID") && !strings.Contains(l.Check, "NOT checked against a second candidate run") {
			t.Fatalf("without a second run the report must say so: %+v", l)
		}
	}
}

// TestLeniencesListEveryVaryingPosition: the report lists every masked or
// correlated position and the case-wide leniencies.
func TestLeniencesListEveryVaryingPosition(t *testing.T) {
	n := noiseUs(t)
	rep := CompareCase(fixture(id1, us1), fixture(id4, us4), n, opts)
	at := map[string]bool{}
	for _, l := range rep.Leniencies {
		at[l.Channel+l.Path] = true
		if l.Check == "" {
			t.Errorf("leniency without its check: %+v", l)
		}
	}
	for _, e := range n.Entries {
		if !at[e.Channel+e.Path] {
			t.Errorf("varying position %s%s missing from the report's leniencies", e.Channel, e.Path)
		}
	}
	for _, want := range []string{"state", "*"} {
		if !at[want] {
			t.Errorf("no case-wide leniency on %s: %+v", want, rep.Leniencies)
		}
	}
}

// TestEqualInstantsStayEqual: the reference wrote one instant into the
// answer, the insert and the row; a candidate whose row carries another
// instant, even a microsecond apart, fails.
func TestEqualInstantsStayEqual(t *testing.T) {
	n := noiseUs(t)
	c := fixture(id4, us4)
	c.State["things"].Rows[0]["created_at"] = "tstz:2026-12-11T07:00:00.456790Z"
	rep := CompareCase(fixture(id1, us1), c, n, opts)
	if rep.Result != model.ResultFail || !strings.Contains(fmt.Sprint(rep.Differences), "must equal") {
		t.Fatalf("an instant split from its group must fail: %+v", rep.Differences)
	}
}

// TestMislabelledOperationIsAnError: a case labelled GET /api/owners that
// only requests /status covers nothing; its report is an error naming
// the operation, whatever its channels compared (D27, from the second
// build-pipeline review, finding 5).
func TestMislabelledOperationIsAnError(t *testing.T) {
	mk := func() *model.Case {
		return &model.Case{
			Case: "owners", Operation: "GET /api/owners",
			Steps: []model.StepInfo{{Index: 0, Kind: "request", Name: "status"}},
			HTTP: []model.Exchange{{Step: 0, Name: "status", Method: "GET", Path: "/status", RequestBody: model.Body{Kind: "empty"},
				Status: 200, Body: model.Body{Kind: "empty"}}},
			State: map[string]*model.Table{},
		}
	}
	rep := CompareCase(mk(), mk(), &model.CaseNoise{}, opts)
	if rep.Result != model.ResultError || !strings.Contains(rep.Error, "declares operation GET /api/owners") || len(rep.Covered) != 0 {
		t.Fatalf("a mislabelled case must be an error naming its operation: %+v", rep)
	}
	if fmt.Sprint(rep.Dispatched) != "[GET /status]" {
		t.Errorf("dispatched requests: %v", rep.Dispatched)
	}
	// The same case, labelled for what it sends, passes and lists its coverage.
	ok := mk()
	ok.Operation = "GET /status"
	rep = CompareCase(ok, ok, &model.CaseNoise{}, opts)
	if rep.Result != model.ResultPass || fmt.Sprint(rep.Covered) != "[GET /status]" {
		t.Fatalf("a correctly labelled case: %+v", rep)
	}
	// A placeholder matches one segment; a request the oracle did not send
	// (a missing capture) is not coverage.
	tpl := mk()
	tpl.Operation = "GET /api/owners/{id}"
	tpl.HTTP[0].Path = "/api/owners/7?x=1"
	if _, cov := Coverage(tpl); fmt.Sprint(cov) != "[GET /api/owners/7]" {
		t.Errorf("template coverage: %v", cov)
	}
	tpl.HTTP[0].TransportError = "not sent: no captured value \"id\""
	if _, cov := Coverage(tpl); len(cov) != 0 {
		t.Errorf("an unsent request covered: %v", cov)
	}
}

// TestSelfCheckNoticesADroppedOnlyRequest: dropping a case's only request
// leaves it covering nothing (an error), and the missing exchange must
// still be named on the http channel, so the self-check counts it.
func TestSelfCheckNoticesADroppedOnlyRequest(t *testing.T) {
	one := func() *model.Case {
		return &model.Case{
			Case: "one", Operation: "GET /status", SQLMode: suite.SQLExact,
			Steps: []model.StepInfo{{Index: 0, Kind: "request", Name: "status"}},
			HTTP: []model.Exchange{{Step: 0, Name: "status", Method: "GET", Path: "/status", RequestBody: model.Body{Kind: "empty"},
				Status: 200, Body: model.Body{Kind: "json", Value: map[string]any{"ok": true}}}},
			State: map[string]*model.Table{},
		}
	}
	ms := SelfCheck(map[string]*model.Case{"one": one()}, []string{"one"}, &model.Noise{Cases: map[string]*model.CaseNoise{"one": {}}}, opts)
	for _, m := range ms {
		ok := m.Noticed
		if m.Channel == "*" {
			ok = !m.Noticed
		}
		if !ok && !m.NA {
			t.Errorf("missed: %+v", m)
		}
	}
	cand := one()
	cand.HTTP = nil
	rep := CompareCase(one(), cand, &model.CaseNoise{}, opts)
	if rep.Result != model.ResultError || len(rep.Differences) == 0 || rep.Differences[0].Channel != model.ChanHTTP {
		t.Fatalf("want an error that still names the missing exchange: %+v", rep)
	}
}

// TestRecordTimestampProducedBeforeItsSighting: a broker record produced
// late in step 0 and first seen during step 1 is bounded below by the
// service's start, not by the step it was seen in. Anchored to that step
// (as briefly on 11 December), a record produced earlier within step 0
// than in any reference run failed: a false difference on a loaded
// machine (D23).
func TestRecordTimestampProducedBeforeItsSighting(t *testing.T) {
	mk := func(ts string, produced time.Duration) *model.Case {
		c := fixture(id1, ts)
		at, _ := time.Parse(time.RFC3339Nano, ts)
		c.Messages[0].Timestamp = at.Add(produced).UTC().Format(time.RFC3339Nano)
		c.Messages[0].Seen = at.Add(120 * time.Millisecond).UTC().Format(time.RFC3339Nano) // step 1 began at +100ms
		return c
	}
	n, errs := DeriveNoise(mk(us1, 95*time.Millisecond), []*model.Case{mk(us2, 97*time.Millisecond), mk(us3, 96*time.Millisecond)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	rep := CompareCase(mk(us1, 95*time.Millisecond), mk(us4, 60*time.Millisecond), n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("a record produced earlier in step 0 and seen in step 1 must pass: %+v", rep.Differences)
	}
}

func TestSelfCheckStartup(t *testing.T) {
	c := fixture("7", "2026-12-17T00:00:00Z")
	c.SQLMode = suite.SQLExact
	c.SQL = []model.Statement{{Seq: 1, Step: -1, Conn: 1, Tx: 1, Kind: "read", SQL: "select $1", Params: []string{"int:1"}}}
	c.Tx = []model.Tx{{ID: 1, Step: -1, Conn: 1, Implicit: true, Outcome: "commit", Statements: []int{1}}}
	for _, ch := range []string{model.ChanSQL, model.ChanTx} {
		items := project.Project(c, opts)[ch]
		altered, what, ok := mutate(c, ch, "leaf", items, indexNoise(&model.CaseNoise{}))
		if !ok || CompareCase(c, altered, &model.CaseNoise{}, opts).Result != model.ResultFail {
			t.Errorf("missed startup %s: %s", ch, what)
		}
	}
}
