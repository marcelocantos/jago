// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package decisions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A measurement is accepted only if it is the full replay of this
// build's suite against this build's jar with every bean the participant
// contributes removed (🎯T29.1, review of 53f3ff08: a report with the
// wrong suite, the wrong jar, one passing case per operation and a
// decoy bean was accepted).

const measuredID = "participant:org.example.Config#thing"

// The build's own view of what the replay must be.
var buildReplay = &Replay{JarSHA256: "abc123", Suite: "petclinic", Cases: []string{"create", "read", "delete", "denied"}}

// mcase is one case of a measurement report.
type mcase struct {
	name, op string
	result   string // "pass" (default) or "fail"
	diffAt   string // the request a difference was found at, "" for none
	untied   bool   // a difference with no request
}

// mreport is a measurement report the tests write.
type mreport struct {
	suite, jar             string
	omitted                []string
	participant            string
	result                 string
	passed, failed, errors int
	cases                  []mcase
	noMeasurement          bool
}

// goodReport is the replay the build expects, every case passed.
func goodReport() mreport {
	return mreport{
		suite: "petclinic", jar: "abc123", omitted: []string{"thing"}, participant: measuredID, result: "pass", passed: 4,
		cases: []mcase{
			{name: "create", op: "POST /ctx/x"},
			{name: "read", op: "GET /ctx/x/7"},
			{name: "delete", op: "DELETE /ctx/x/7"},
			{name: "denied", op: "GET /ctx/x"},
		},
	}
}

func (m mreport) write(t *testing.T, dir, name string) (string, string) {
	t.Helper()
	cases := []map[string]any{}
	for _, c := range m.cases {
		res := c.result
		if res == "" {
			res = "pass"
		}
		e := map[string]any{"case": c.name, "operation": c.op, "result": res}
		switch {
		case c.diffAt != "":
			e["differences"] = []map[string]any{{"channel": "http", "step": "1:x", "request": c.diffAt}}
		case c.untied:
			e["differences"] = []map[string]any{{"channel": "sql", "step": "1:x"}}
		}
		cases = append(cases, e)
	}
	doc := map[string]any{"suite": m.suite, "result": m.result, "passed": m.passed, "failed": m.failed, "errors": m.errors, "cases": cases}
	if !m.noMeasurement {
		doc["measurement"] = map[string]any{"participant": m.participant, "omitted": m.omitted, "jar_sha256": m.jar, "stand": "stand-omit.yaml"}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return name, hex.EncodeToString(sum[:])
}

func TestMeasurementIsTheFullReplayOfThisBuildsSuiteAgainstThisBuildsJar(t *testing.T) {
	// One run of the replay: every case passed except a health request no
	// converted operation serves.
	outside := goodReport()
	outside.result, outside.passed, outside.failed = "fail", 3, 1
	outside.cases[3] = mcase{name: "denied", op: "GET /ctx/x", result: "fail", diffAt: "GET /ctx/actuator/health"}

	// The report the review of 53f3ff08 passed through the gate: the
	// wrong suite, the wrong jar, a failed run, one passing case for
	// each converted operation and a decoy bean.
	decoy := mreport{
		suite: "not-the-suite", jar: "deadbeef", omitted: []string{"decoyBean"}, participant: measuredID,
		result: "fail", passed: 2, failed: 9,
		cases: []mcase{{name: "create", op: "POST /ctx/x"}, {name: "read", op: "GET /ctx/x/7"}},
	}
	withBeans := func(beans ...string) mreport { m := goodReport(); m.omitted = beans; return m }
	wrongSuite := goodReport()
	wrongSuite.suite = "another"
	wrongJar := goodReport()
	wrongJar.jar = "feedface"
	noJar := goodReport()
	noJar.jar = ""
	dropped := goodReport()
	dropped.cases, dropped.passed = dropped.cases[:3], 3 // the case that failed is gone
	extra := goodReport()
	extra.cases, extra.passed = append(extra.cases, mcase{name: "added", op: "GET /ctx/x"}), 5
	twice := goodReport() // the right count, the wrong set
	twice.cases[3].name = "create"
	passedNotCounted := goodReport()
	passedNotCounted.passed = 3
	failedUncounted := goodReport()
	failedUncounted.cases[3].result = "fail"
	failedUncounted.cases[3].diffAt = "GET /ctx/actuator/health" // a failed case the totals do not count
	passButFailed := goodReport()
	passButFailed.failed = 1
	failButNone := goodReport()
	failButNone.result = "fail"
	errored := goodReport()
	errored.result, errored.errors = "error", 1
	aborts := mreport{suite: "petclinic", jar: "abc123", omitted: []string{"thing"}, participant: measuredID, result: "error", errors: 1}
	differs := goodReport()
	differs.result, differs.passed, differs.failed = "fail", 3, 1
	differs.cases[0] = mcase{name: "create", op: "POST /ctx/x", result: "fail", diffAt: "POST /ctx/x"}
	untied := goodReport()
	untied.result, untied.passed, untied.failed = "fail", 3, 1
	untied.cases[3] = mcase{name: "denied", op: "GET /ctx/x", result: "fail", untied: true}
	bare := goodReport()
	bare.noMeasurement = true
	other := goodReport()
	other.participant = "participant:org.example.Config#other"
	downgraded := withBeans("thing -> org.example.Plainer")

	cases := []struct {
		name    string
		report  mreport
		affects []string
		beans   []string // what the build says the participant contributes
		why     string   // "" when accepted
	}{
		{"the full replay", goodReport(), []string{"POST /x", "GET /x/{id}"}, []string{"thing"}, ""},
		{"a difference at a request no converted operation serves", outside, []string{"POST /x", "GET /x/{id}"}, []string{"thing"}, ""},
		{"a bean replaced by a plainer one is an omission", downgraded, []string{"POST /x"}, []string{"thing"}, ""},
		{"more beans omitted than the build names", withBeans("thing", "also"), []string{"POST /x"}, []string{"thing"}, ""},
		{"every one of several beans", withBeans("a", "b", "c"), []string{"POST /x"}, []string{"a", "b", "c"}, ""},

		{"the report the review passed through the gate", decoy, []string{"POST /x", "GET /x/{id}"}, []string{"thing"}, "suite"},
		{"another suite", wrongSuite, []string{"POST /x"}, []string{"thing"}, `suite "another"`},
		{"another jar", wrongJar, []string{"POST /x"}, []string{"thing"}, "jar"},
		{"no jar recorded", noJar, []string{"POST /x"}, []string{"thing"}, "jar"},
		{"a case of the suite is missing", dropped, []string{"POST /x"}, []string{"thing"}, `no case "denied"`},
		{"a case the suite does not have", extra, []string{"POST /x"}, []string{"thing"}, `case "added"`},
		{"a case twice and another not at all", twice, []string{"POST /x"}, []string{"thing"}, "twice"},
		{"passed does not count the cases that passed", passedNotCounted, []string{"POST /x"}, []string{"thing"}, "passed"},
		{"a failed case the totals do not count", failedUncounted, []string{"POST /x"}, []string{"thing"}, "cases passed"},
		{"result pass with failed cases counted", passButFailed, []string{"POST /x"}, []string{"thing"}, "failed"},
		{"result fail with no failed case", failButNone, []string{"POST /x"}, []string{"thing"}, "result"},
		{"an errored replay", errored, []string{"POST /x"}, []string{"thing"}, "error"},
		{"the JVM did not start without it", aborts, []string{"POST /x"}, []string{"thing"}, "error"},
		{"the JVM answered differently on a converted operation's request", differs, []string{"POST /x", "GET /x/{id}"}, []string{"thing"}, "which converted operation POST /x serves"},
		{"a difference not tied to a request counts", untied, []string{"POST /x", "GET /x/{id}"}, []string{"thing"}, "not tied to a request"},
		{"a decoy bean in place of the participant's", withBeans("decoyBean"), []string{"POST /x"}, []string{"thing"}, `does not omit "thing"`},
		{"one of the participant's beans omitted, not all", withBeans("a"), []string{"POST /x"}, []string{"a", "b"}, `does not omit "b"`},
		{"no omission recorded", bare, []string{"POST /x"}, []string{"thing"}, "records no omission"},
		{"another participant measured", other, []string{"POST /x"}, []string{"thing"}, "measures participant:org.example.Config#other"},
		{"nothing omitted", withBeans(), []string{"POST /x"}, []string{"thing"}, "omitted no bean"},
		{"an operation the suite does not exercise", goodReport(), []string{"PATCH /x/{id}"}, []string{"thing"}, "no passed case for PATCH /x/{id}"},
		{"the build names no bean for the participant", goodReport(), []string{"POST /x"}, nil, "names no bean"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			name, sum := c.report.write(t, dir, "m.json")
			r := NewResolver(&File{}, dir)
			r.ContextPaths = []string{"/ctx"}
			r.Replay = buildReplay
			got := r.MeasurementProblem(&Decision{ID: measuredID, Kind: KindAssertion, Measurement: &Measurement{Report: name, ReportSHA256: sum}}, c.affects, c.beans)
			if c.why == "" && got != "" {
				t.Fatalf("refused: %s", got)
			}
			if c.why != "" && !strings.Contains(got, c.why) {
				t.Fatalf("got %q, want it to say %q", got, c.why)
			}
		})
	}
}

func TestMeasurementNeedsTheBuildsReplayExpectation(t *testing.T) {
	dir := t.TempDir()
	name, sum := goodReport().write(t, dir, "m.json")
	r := NewResolver(&File{}, dir)
	r.ContextPaths = []string{"/ctx"}
	if got := r.MeasurementProblem(&Decision{ID: measuredID, Kind: KindAssertion, Measurement: &Measurement{Report: name, ReportSHA256: sum}}, []string{"POST /x"}, []string{"thing"}); !strings.Contains(got, "suite") {
		t.Fatalf("a build that cannot say which suite and jar a measurement must replay accepted one: %q", got)
	}
}

func TestMeasurementPinsAndPresence(t *testing.T) {
	dir := t.TempDir()
	name, sum := goodReport().write(t, dir, "m.json")
	other, otherSum := goodReport().write(t, dir, "other.json")
	_ = other
	r := NewResolver(&File{}, dir)
	r.ContextPaths = []string{"/ctx"}
	r.Replay = buildReplay
	ask := func(m *Measurement) string {
		return r.MeasurementProblem(&Decision{ID: measuredID, Kind: KindAssertion, Measurement: m}, []string{"POST /x"}, []string{"thing"})
	}
	if got := ask(nil); !strings.Contains(got, "no present-versus-absent measurement") {
		t.Errorf("no measurement: %q", got)
	}
	if got := ask(&Measurement{Report: name, ReportSHA256: "00" + otherSum[2:]}); !strings.Contains(got, "sha256") {
		t.Errorf("a changed report: %q", got)
	}
	if got := ask(&Measurement{Report: "gone.json", ReportSHA256: sum}); !strings.Contains(got, "not readable") {
		t.Errorf("a missing report: %q", got)
	}
	if got := ask(&Measurement{Report: name, ReportSHA256: sum}); got != "" {
		t.Errorf("the pinned replay: %q", got)
	}
}

func TestAWildcardMethodOperationIsCoveredByACaseOnAnyMethod(t *testing.T) {
	dir := t.TempDir()
	m := goodReport()
	m.cases = []mcase{{name: "create", op: "GET /ctx/"}, {name: "read", op: "GET /ctx/x"}, {name: "delete", op: "GET /ctx/y"}, {name: "denied", op: "GET /ctx/z"}}
	name, sum := m.write(t, dir, "m.json")
	r := NewResolver(&File{}, dir)
	r.ContextPaths = []string{"/ctx"}
	r.Replay = buildReplay
	if got := r.MeasurementProblem(&Decision{ID: measuredID, Kind: KindAssertion, Measurement: &Measurement{Report: name, ReportSHA256: sum}}, []string{"* /"}, []string{"thing"}); got != "" {
		t.Fatalf("refused: %s", got)
	}
}
