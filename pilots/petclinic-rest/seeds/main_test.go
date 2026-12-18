// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests drive the real entry point with a fake oracle (a shell
// script that writes the report the test names and exits with the status
// the test names) over a tiny generated tree. What they pin is the exit
// status: evidence that does not pass must never exit 0 (the class of fault
// that let cv 5551 report success when 0 of 114 cases passed).

const (
	petRepo = "org/springframework/samples/petclinic/repository/jdbc/"
	opLabel = "GET /api/things"
)

// A fake tree: main.go and an app package whose files carry just the text
// the seeds edit, in a shape that still compiles after the edit.
func writeTree(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"go.mod":  "module fake\n\ngo 1.21\n",
		"main.go": "package main\n\nimport _ \"fake/app\"\n\nfunc main() {}\n",
		// The controller of the operation: a success status the status seed edits.
		"app/pkg__ThingsController.go": `package app

type webT struct{}

func (webT) HttpStatus(c int) int { return c }

var web webT

type ThingsController struct{}

func (this *ThingsController) list() int { return int(web.HttpStatus(200)) }
`,
		// Transaction attributes the commit-on-failure seeds edit.
		"app/jago_proxies.go": `package app

type attrs struct {
	Method        string
	NoRollbackFor []string
}

var rules = []attrs{
	{Method: "org.springframework.samples.petclinic.service.ClinicServiceImpl.saveOwner"},
	{Method: "org.springframework.samples.petclinic.service.ClinicServiceImpl.savePet"},
	{Method: "org.springframework.samples.petclinic.service.UserServiceImpl.saveUser"},
}
`,
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

type fixture struct {
	dir, tree, plan, suite, ref, oracle, out, work string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{dir: dir, tree: filepath.Join(dir, "tree"), plan: filepath.Join(dir, "plan.json"),
		suite: filepath.Join(dir, "suite.yaml"), ref: filepath.Join(dir, "ref"), oracle: filepath.Join(dir, "oracle.sh"),
		out: filepath.Join(dir, "out.json"), work: filepath.Join(dir, "work")}
	writeTree(t, f.tree)
	must(t, os.WriteFile(f.plan, []byte(`{"operations":[{"name":"GET /api/things","class":"pkg/ThingsController","method":"list()I","lane":"go"}]}`), 0o644))
	// One case per operation the seeds of the tests name.
	cases := map[string]string{
		"things-ok": "GET /petclinic/api/things",
		"owner-ok":  "POST /petclinic/api/owners",
		"pet-ok":    "POST /petclinic/api/owners/1/pets",
		"user-ok":   "POST /petclinic/api/users",
	}
	var names []string
	var suiteYAML strings.Builder
	suiteYAML.WriteString("cases:\n")
	must(t, os.MkdirAll(filepath.Join(f.ref, "cases"), 0o755))
	noise := map[string]any{}
	for name, op := range cases {
		names = append(names, name)
		suiteYAML.WriteString("  - {name: " + name + ", operation: " + op + "}\n")
		must(t, os.WriteFile(filepath.Join(f.ref, "cases", name+".json"), []byte(`{}`), 0o644))
		noise[name] = map[string]any{}
	}
	must(t, os.WriteFile(f.suite, []byte(suiteYAML.String()), 0o644))
	man, _ := json.Marshal(map[string]any{"suite": "x", "cases": names})
	must(t, os.WriteFile(filepath.Join(f.ref, "manifest.json"), man, 0o644))
	nz, _ := json.Marshal(map[string]any{"cases": noise})
	must(t, os.WriteFile(filepath.Join(f.ref, "noise.json"), nz, 0o644))
	// The fake oracle copies the report named by FAKE_REPORT to the path
	// after --report, and exits with FAKE_EXIT. FAKE_REPORT empty: writes none.
	must(t, os.WriteFile(f.oracle, []byte(`#!/bin/sh
while [ $# -gt 0 ]; do
  if [ "$1" = "--report" ]; then report="$2"; fi
  shift
done
if [ -n "$FAKE_REPORT" ]; then cp "$FAKE_REPORT" "$report"; fi
exit "${FAKE_EXIT:-0}"
`), 0o755))
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// reportFile writes a report with one case.
func (f *fixture) reportFile(t *testing.T, name, result string, diffChannels ...string) string {
	t.Helper()
	var diffs []map[string]any
	for _, ch := range diffChannels {
		diffs = append(diffs, map[string]any{"channel": ch, "step": "s", "index": 0, "path": "p"})
	}
	caseResult := result
	rep := map[string]any{"result": result, "cases": []map[string]any{{"case": "things-ok", "operation": "GET /petclinic/api/things", "result": caseResult, "differences": diffs}}}
	b, _ := json.Marshal(rep)
	p := filepath.Join(f.dir, name)
	must(t, os.WriteFile(p, b, 0o644))
	return p
}

// exec runs the driver and says its exit status.
func (f *fixture) exec(t *testing.T, fakeReport string, fakeExit string, args ...string) int {
	t.Helper()
	t.Setenv("FAKE_REPORT", fakeReport)
	t.Setenv("FAKE_EXIT", fakeExit)
	common := []string{"-tree", f.tree, "-plan", f.plan, "-suite", f.suite, "-ref", f.ref, "-oracle", f.oracle,
		"-work", f.work, "-out", f.out}
	return run(append(common, args...), io.Discard, io.Discard)
}

func (f *fixture) results(t *testing.T) []seedResult {
	t.Helper()
	b, err := os.ReadFile(f.out)
	if err != nil {
		t.Fatalf("no results file: %v", err)
	}
	var rs []seedResult
	must(t, json.Unmarshal(b, &rs))
	return rs
}

func TestBaselinePassExitsZero(t *testing.T) {
	f := newFixture(t)
	if got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "baseline"); got != 0 {
		t.Fatalf("a passing baseline exited %d", got)
	}
}

func TestBaselineFailingReportExitsNonZero(t *testing.T) {
	f := newFixture(t)
	// The oracle's own exit status is 1 for differences: the driver used to
	// print "baseline: fail" and exit 0.
	if got := f.exec(t, f.reportFile(t, "fail.json", "fail", "sql"), "1", "-mode", "baseline"); got == 0 {
		t.Fatal("a failing baseline exited 0")
	}
}

func TestBaselineErrorReportExitsNonZero(t *testing.T) {
	f := newFixture(t)
	if got := f.exec(t, f.reportFile(t, "err.json", "error"), "2", "-mode", "baseline"); got == 0 {
		t.Fatal("a baseline the oracle could not judge exited 0")
	}
}

func TestBaselineOracleCrashExitsNonZero(t *testing.T) {
	f := newFixture(t)
	// A report left over from an earlier run must not stand in for this one,
	// and an oracle that died (status 137) wrote no verdict of its own.
	must(t, os.MkdirAll(f.work, 0o755))
	stale := f.reportFile(t, "stale.json", "pass")
	b, _ := os.ReadFile(stale)
	must(t, os.WriteFile(f.out, b, 0o644))
	if got := f.exec(t, "", "137", "-mode", "baseline"); got == 0 {
		t.Fatal("an oracle that crashed, with a stale passing report in place, exited 0")
	}
}

func TestBaselineDisagreeingExitStatusExitsNonZero(t *testing.T) {
	f := newFixture(t)
	// The report says pass and the oracle says differences (or the reverse):
	// one of them is wrong, and neither is to be trusted.
	if got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "1", "-mode", "baseline"); got == 0 {
		t.Fatal("report pass with oracle status 1 exited 0")
	}
	f2 := newFixture(t)
	if got := f2.exec(t, f2.reportFile(t, "fail.json", "fail", "sql"), "0", "-mode", "baseline"); got == 0 {
		t.Fatal("report fail with oracle status 0 exited 0")
	}
}

func TestSeedsFailingBaselineExitsNonZero(t *testing.T) {
	f := newFixture(t)
	// A baseline that does not pass says nothing about what a seed changed.
	base := f.reportFile(t, "base.json", "fail", "sql")
	got := f.exec(t, f.reportFile(t, "any.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got == 0 {
		t.Fatal("seeds against a failing baseline exited 0")
	}
}

func TestSeedsErrorVerdictExitsNonZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	// The oracle could not judge the replay of the seed.
	got := f.exec(t, f.reportFile(t, "err.json", "error"), "2", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got == 0 {
		t.Fatal("a seed that ended in error exited 0")
	}
	rs := f.results(t)
	if len(rs) != 1 || rs[0].Verdict != "error" {
		t.Fatalf("results %+v, want one error", rs)
	}
}

func TestSeedsBuildErrorVerdictExitsNonZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	// A seed whose edit target is missing from the tree is an error, not
	// "not applicable": the generated tree changed under the seed.
	must(t, os.Remove(filepath.Join(f.tree, "app", "pkg__ThingsController.go")))
	got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got == 0 {
		t.Fatal("a seed whose edit failed exited 0")
	}
}

func TestSeedsMissedExitsNonZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got == 0 {
		t.Fatal("a missed seed exited 0")
	}
	if rs := f.results(t); len(rs) != 1 || rs[0].Verdict != "missed" {
		t.Fatalf("results %+v, want one missed", rs)
	}
}

func TestSeedsWrongChannelExitsNonZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	// The status seed is to show on the http channel; the fault is seen on sql.
	got := f.exec(t, f.reportFile(t, "fail.json", "fail", "sql"), "1", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got == 0 {
		t.Fatal("a seed caught on another channel than expected exited 0")
	}
	if rs := f.results(t); len(rs) != 1 || rs[0].Verdict != "caught on another channel" {
		t.Fatalf("results %+v, want one caught on another channel", rs)
	}
}

func TestSeedsCaughtOnExpectedChannelExitsZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	got := f.exec(t, f.reportFile(t, "fail.json", "fail", "http", "sql"), "1", "-mode", "seeds", "-baseline", base, "-only", "status-")
	if got != 0 {
		t.Fatalf("a seed caught on its channel exited %d", got)
	}
	if rs := f.results(t); len(rs) != 1 || rs[0].Verdict != "caught" {
		t.Fatalf("results %+v, want one caught", rs)
	}
}

func TestSeedsNotApplicableExitsZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	// The "missing" seed needs a 404 the fake controller does not have.
	got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "missing-")
	if got != 0 {
		t.Fatalf("a not applicable seed exited %d", got)
	}
	if rs := f.results(t); len(rs) != 1 || rs[0].Verdict != "not applicable" {
		t.Fatalf("results %+v, want one not applicable", rs)
	}
}

// A commit-on-failure seed whose transaction no request of the suite fails
// in cannot fire: "not applicable", with the reason, not "missed".
func TestUnreachableSeedIsNotApplicableWhenNothingFails(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "commit-on-failure-saveOwner")
	if got != 0 {
		t.Fatalf("an unreachable seed exited %d", got)
	}
	rs := f.results(t)
	if len(rs) != 1 || rs[0].Verdict != "not applicable" || !strings.Contains(rs[0].Detail, "validation answers 400 first") {
		t.Fatalf("results %+v, want one not applicable with its reason", rs)
	}
}

// ...but the declaration does not hide a fault the suite does reach: if
// a case later fails in that transaction and the seed is seen, it is caught.
func TestUnreachableSeedStillCountsWhenCaught(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	// The fake tree has no case that fails inside saveOwner, but if the oracle
	// reports a difference on the tx channel the seed is caught, whatever was
	// declared.
	got := f.exec(t, f.reportFile(t, "fail.json", "fail", "tx"), "1", "-mode", "seeds", "-baseline", base, "-only", "commit-on-failure-saveOwner")
	if got != 0 {
		t.Fatalf("exited %d", got)
	}
	if rs := f.results(t); len(rs) != 1 || rs[0].Verdict != "caught" {
		t.Fatalf("results %+v, want caught", rs)
	}
}

// A seed that is not declared unreachable and is missed stays a failure.
func TestReachableCommitSeedMissedExitsNonZero(t *testing.T) {
	f := newFixture(t)
	base := f.reportFile(t, "base.json", "pass")
	got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "seeds", "-baseline", base, "-only", "commit-on-failure-savePet")
	if got == 0 {
		t.Fatal("a missed reachable commit-on-failure seed exited 0")
	}
}

func TestUsageErrorsExitNonZero(t *testing.T) {
	if got := run([]string{"-mode", "seeds"}, io.Discard, io.Discard); got == 0 {
		t.Fatal("missing flags exited 0")
	}
	f := newFixture(t)
	if got := f.exec(t, "", "0", "-mode", "bogus"); got == 0 {
		t.Fatal("an unknown mode exited 0")
	}
	if got := f.exec(t, "", "0", "-mode", "seeds"); got == 0 {
		t.Fatal("seeds without -baseline exited 0")
	}
	// A variable the cvfile rule passes through and nobody set.
	if got := f.exec(t, "", "0", "-mode", "baseline", "-oracle", ""); got == 0 {
		t.Fatal("an empty -oracle exited 0")
	}
}

// A dropped role check shows on whichever channel the oracle reaches first;
// a wrong status does not show on sql.
func TestSettleChannels(t *testing.T) {
	for _, tc := range []struct {
		want     string
		channels []string
		verdict  string
	}{
		{wantAccess, []string{"tx"}, "caught"},
		{wantAccess, []string{"http", "tx"}, "caught"},
		{wantAccess, []string{"peer"}, verdictElsewhere},
		{"http", []string{"tx"}, verdictElsewhere},
		{"tx", []string{"tx"}, "caught"},
	} {
		res := seedResult{Verdict: "caught", Channels: tc.channels}
		settle(&res, seed{want: tc.want})
		if res.Verdict != tc.verdict {
			t.Errorf("want %q, saw %v: %q, want %q", tc.want, tc.channels, res.Verdict, tc.verdict)
		}
	}
}

// The baseline cut into shards: each shard is one run of the oracle, the
// merged report is the baseline, and one failing shard fails it.
func TestShardedBaseline(t *testing.T) {
	f := newFixture(t)
	must(t, os.WriteFile(f.plan, []byte(`{"operations":[
		{"name":"GET /api/things","class":"pkg/ThingsController","method":"list()I","lane":"go"},
		{"name":"POST /api/owners","class":"pkg/ThingsController","method":"list()I","lane":"go"}]}`), 0o644))
	if got := f.exec(t, f.reportFile(t, "pass.json", "pass"), "0", "-mode", "baseline", "-j", "2"); got != 0 {
		t.Fatalf("a passing sharded baseline exited %d", got)
	}
	var m map[string]any
	b, err := os.ReadFile(f.out)
	must(t, err)
	must(t, json.Unmarshal(b, &m))
	if m["shards"] != float64(2) || m["result"] != "pass" || m["passed"] != float64(2) {
		t.Fatalf("merged report %v, want 2 shards, pass, 2 passed", m)
	}
	g := newFixture(t)
	must(t, os.WriteFile(g.plan, []byte(`{"operations":[
		{"name":"GET /api/things","class":"pkg/ThingsController","method":"list()I","lane":"go"},
		{"name":"POST /api/owners","class":"pkg/ThingsController","method":"list()I","lane":"go"}]}`), 0o644))
	if got := g.exec(t, g.reportFile(t, "fail.json", "fail", "sql"), "1", "-mode", "baseline", "-j", "2"); got == 0 {
		t.Fatal("a failing sharded baseline exited 0")
	}
}

func TestMergeShardReportsDoesNotTrustAShardsPass(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.json")
	// The shard's own result says pass, one of its cases does not.
	must(t, os.WriteFile(a, []byte(`{"result":"pass","cases":[{"case":"x","result":"fail"}]}`), 0o644))
	out := filepath.Join(dir, "out.json")
	must(t, mergeShardReports([]string{a}, out))
	var r report
	must(t, readJSON(out, &r))
	if r.Result == "pass" {
		t.Fatal("a merged report with a failing case is a pass")
	}
}
