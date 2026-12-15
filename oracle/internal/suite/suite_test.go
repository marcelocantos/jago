// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureSuiteAndStandsLoad(t *testing.T) {
	s, err := LoadSuite("../../fixture/ledger/suite.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "ledger" || len(s.Cases) < 20 || s.Kafka == nil || s.Postgres == nil {
		t.Fatalf("unexpected suite: %s, %d cases", s.Name, len(s.Cases))
	}
	if len(s.Warnings) > 0 {
		t.Fatalf("the fixture suite must label every case with an operation it sends: %v", s.Warnings)
	}
	for _, f := range []string{"stand-jvm.yaml", "stand-negative.yaml"} {
		if _, err := LoadStand(filepath.Join("../../fixture/ledger", f)); err != nil {
			t.Error(err)
		}
	}
	// The suite exercises every kind of step and failure the oracle has.
	var kinds = map[string]bool{}
	for _, c := range s.Cases {
		for _, st := range c.Steps {
			switch {
			case st.Group != nil && st.Group.Schedule.Parallel:
				kinds["parallel"] = true
			case st.Group != nil:
				kinds["schedule"] = true
			case st.Peer != nil:
				kinds["peer"] = true
			case st.Request != nil:
				for _, d := range st.Request.During {
					kinds["during "+d.At] = true
				}
				if f := st.Request.Fail; f != nil {
					switch {
					case f.Commit != "":
						kinds[f.Commit] = true
					case f.StubDown != "":
						kinds["stub-down"] = true
					case f.BrokerDown:
						kinds["broker-down"] = true
					}
				}
			}
		}
	}
	for _, k := range []string{"parallel", "schedule", "peer", "during before-commit", "during after-end",
		FailDropBeforeCommit, FailDropCommitAck, "stub-down", "broker-down"} {
		if !kinds[k] {
			t.Errorf("the fixture suite never uses %s", k)
		}
	}
}

func TestBrokerDownWithoutDownAfterLoads(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "suite.yaml")
	src := `name: x
kafka: {}
cases:
  - name: a
    operation: POST /t
    steps:
      - request: {name: r, method: POST, path: /t, fail: {brokerDown: true}}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSuite(p)
	if err != nil {
		t.Fatal(err)
	}
	f := s.Cases[0].Steps[0].Request.Fail
	if f == nil || !f.BrokerDown || f.DownAfter != 0 {
		t.Fatalf("brokerDown without a fixed window: %+v", f)
	}
}

func TestLedgerSuiteExercisesValuePartitions(t *testing.T) {
	s, err := LoadSuite("../../fixture/ledger/suite.yaml")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Case{}
	for _, c := range s.Cases {
		byName[c.Name] = c
	}
	wide := byName["cache-high-precision"]
	if wide == nil {
		t.Fatal("cache-high-precision is missing")
	}
	var wideGets int
	for _, st := range wide.Steps {
		if st.Request != nil && st.Request.Method == "GET" && st.Request.Path == "/accounts/a2" {
			wideGets++
		}
	}
	joined := strings.Join(wide.Setup, " ")
	if wideGets < 2 || !strings.Contains(joined, "90071992547409.91") {
		t.Fatalf("a balance wider than 12 significant digits must be read twice, setup %q gets %d", joined, wideGets)
	}
	exact := byName["transfer-exact-balance"]
	if exact == nil {
		t.Fatal("transfer-exact-balance is missing")
	}
	var readBack bool
	for _, st := range exact.Steps {
		if st.Request != nil && st.Request.Method == "GET" && st.Request.Path == "/accounts/a3" {
			readBack = true
		}
	}
	if !readBack {
		t.Fatal("the account emptied by transfer-exact-balance must be read back")
	}
	noReason := byName["transfer-risk-no-reason"]
	if noReason == nil || noReason.Stubs["risk"] == nil || len(noReason.Stubs["risk"].Routes) == 0 {
		t.Fatal("transfer-risk-no-reason must stub the risk check")
	}
	body, ok := noReason.Stubs["risk"].Routes[0].JSON.(map[string]any)
	if !ok {
		t.Fatalf("risk stub json: %T", noReason.Stubs["risk"].Routes[0].JSON)
	}
	approved, _ := body["approved"].(bool)
	if _, present := body["reason"]; present || approved {
		t.Fatalf("the refusal must send approved false and no reason: %#v", body)
	}
	down := byName["broker-down"]
	if down == nil || down.Steps[0].Request == nil || down.Steps[0].Request.Fail == nil {
		t.Fatal("broker-down is missing")
	}
	if fail := down.Steps[0].Request.Fail; !fail.BrokerDown || fail.DownAfter != 0 {
		t.Fatalf("broker-down must detect the give-up, not sleep a fixed window: %+v", fail)
	}
}

func TestExpand(t *testing.T) {
	vars := map[string]string{"HTTP_PORT": "8080"}
	if got, err := Expand("--server.port=${HTTP_PORT}", vars); err != nil || got != "--server.port=8080" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := Expand("${NOPE}", vars); err == nil {
		t.Error("an unknown placeholder must be an error")
	}
	os.Setenv("JAGO_ORACLE_TEST_VAR", "x")
	if got, err := Expand("${env:JAGO_ORACLE_TEST_VAR}/bin", vars); err != nil || got != "x/bin" {
		t.Errorf("env: %q %v", got, err)
	}
	if _, err := Expand("${env:JAGO_ORACLE_SURELY_UNSET}", vars); err == nil {
		t.Error("an unset environment variable must be an error")
	}
	if StubVar("risk-check") != "STUB_RISK_CHECK_URL" {
		t.Error(StubVar("risk-check"))
	}
}

func TestSuiteValidation(t *testing.T) {
	bad := map[string]string{
		"no operation": `name: x
cases:
  - name: a
    steps: [{request: {name: r, method: GET, path: /}}]`,
		"unknown field": `name: x
cases:
  - name: a
    operation: GET /
    stpes: []`,
		"two step kinds": `name: x
cases:
  - name: a
    operation: GET /
    steps: [{request: {name: r, method: GET, path: /}, pause: 1s}]`,
		"await before start": `name: x
postgres: {}
cases:
  - name: a
    operation: GET /
    steps:
      - group:
          name: g
          requests: [{name: p, method: GET, path: /}, {name: q, method: GET, path: /}]
          schedule: [{await: p}, {start: p}, {start: q}]`,
		"fail names two failures": `name: x
stubs: {s: {}}
kafka: {}
cases:
  - name: a
    operation: GET /
    steps: [{request: {name: r, method: GET, path: /, fail: {stubDown: s, brokerDown: true}}}]`,
	}
	dir := t.TempDir()
	for name, y := range bad {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".yaml")
		if err := os.WriteFile(p, []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSuite(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestMislabelledOperationWarns: a case whose declared operation none of
// its requests is loads with a warning naming it (the comparison makes it
// an error, D27).
func TestMislabelledOperationWarns(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "suite.yaml")
	src := "name: s\ncases:\n  - name: owners\n    operation: GET /api/owners\n    steps:\n      - request: {name: status, method: GET, path: /status}\n" +
		"  - name: one\n    operation: GET /api/owners/{id}\n    steps:\n      - request: {name: get, method: GET, path: \"/api/owners/${id}\"}\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSuite(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "case owners: declares operation GET /api/owners") {
		t.Fatalf("want one warning naming case owners: %v", s.Warnings)
	}
}
