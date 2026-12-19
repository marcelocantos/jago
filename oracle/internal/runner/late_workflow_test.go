// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func TestLateWorkflowStartIsRecorded(t *testing.T) {
	rec := recordLatestart(t, "")
	if rec.Error != "" {
		t.Fatalf("late start: %s", rec.Error)
	}
	if len(rec.Workflow) == 0 {
		t.Fatal("late workflow start was not recorded")
	}
	if rec.Workflow[0].WorkflowID != "late" {
		t.Fatalf("recorded %s, want late", rec.Workflow[0].WorkflowID)
	}
}

func TestTemporalCaseWithNoWorkflowNotes(t *testing.T) {
	rec := recordLatestart(t, "-none")
	if rec.Error != "" {
		t.Fatalf("a Temporal case with no execution: error %q", rec.Error)
	}
	if len(rec.Workflow) != 0 {
		t.Fatalf("recorded %d executions, want none", len(rec.Workflow))
	}
	found := false
	for _, n := range rec.Notes {
		if strings.Contains(n, "no workflow recorded") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a Temporal case with no execution omitted the note: %v", rec.Notes)
	}
}

func TestWorkflowStartedOnStopFails(t *testing.T) {
	rec := recordLatestart(t, "-on-stop")
	if rec.Error == "" || !strings.Contains(rec.Error, "after the final read") {
		t.Fatalf("a workflow started on stop: error %q", rec.Error)
	}
}

func recordLatestart(t *testing.T, extra string) *model.Case {
	t.Helper()
	root := runnerRoot(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "latestart")
	build := child.Test(t, "go", "build", "-o", bin, "./oracle/internal/runner/testdata/latestart")
	build.Dir = root
	build.Env = append(os.Environ(), "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build latestart: %v\n%s", err, out)
	}
	suitePath := filepath.Join(dir, "suite.yaml")
	standPath := filepath.Join(dir, "stand.yaml")
	if err := os.WriteFile(suitePath, []byte(`name: latestart
temporal: {}
requestTimeout: 10s
timeouts:
  temporalStart: 90s
  workflowClose: 15s
  settleQuiet: 1500ms
  settleMax: 8s
cases:
  - name: start
    operation: GET /start
    steps:
      - request:
          name: start
          method: GET
          path: /start
          expect: {status: 200}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := "  - " + bin + "\n  - --port=${HTTP_PORT}\n  - --temporal=${TEMPORAL_TARGET}\n  - --namespace=${TEMPORAL_NAMESPACE}\n"
	if extra != "" {
		cmd += "  - " + extra + "\n"
	}
	if err := os.WriteFile(standPath, []byte("name: latestart\ncommand:\n"+cmd+`ready:
  http: /jago-ready
  timeout: 10s
stop:
  timeout: 5s
`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := suite.LoadSuite(suitePath)
	if err != nil {
		t.Fatal(err)
	}
	st, err := suite.LoadStand(standPath)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "rec")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := Record(ctx, &Args{Suite: s, Stand: st, Out: out, Log: os.Stderr}); err != nil {
		t.Fatal(err)
	}
	var rec model.Case
	if err := model.ReadJSON(model.CasePath(out, "start"), &rec); err != nil {
		t.Fatal(err)
	}
	return &rec
}

func runnerRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(dir, "..", "..", ".."))
}
