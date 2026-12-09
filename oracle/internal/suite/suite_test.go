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
