// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
)

// The JVM runner waits for both triggers and a composed schedule.
// The CLI must retain those three handles without confirming a disabled
// sibling, an overload or the same class under a different profile.
func TestLifecycleScheduledCLI(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fixture := &scheduledSeed
	fixture.build(t, "scheduled")
	dir := t.TempDir()
	cli := filepath.Join(dir, "jago")
	if log, err := child.Command("go", "build", "-o", cli, "../../cmd/jago").CombinedOutput(); err != nil {
		t.Fatalf("build jago: %v\n%s", err, log)
	}
	boot := func(profile string) string {
		t.Helper()
		facts := filepath.Join(dir, profile+".json")
		cmd := child.Command(cli, "witness", "-work", filepath.Join(dir, profile), "-config", profile,
			"-o", facts, fixture.jar, "--server.address=127.0.0.1", "--server.port=0", "--spring.profiles.active="+profile)
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("witness %s: %v\n%s", profile, err, log)
		}
		return facts
	}
	jobs := boot("jobs")
	defaults := filepath.Join(fixture.facts, "default.json")
	run := func() []byte {
		t.Helper()
		cmd := child.Command(cli, "sweep", "-strict-scheduled", "-facts", jobs, "-facts", defaults, fixture.jar)
		cmd.Stderr = os.Stderr
		data, err := cmd.Output()
		if err != nil {
			var partial struct{ Scheduled []sweep.ScheduledComparison }
			if decodeErr := json.Unmarshal(data, &partial); decodeErr != nil {
				t.Fatalf("sweep: %v, reading report: %v", err, decodeErr)
			}
			t.Fatalf("sweep: %v, scheduled %+v", err, partial.Scheduled)
		}
		return data
	}
	data := run()
	if !bytes.Equal(data, run()) {
		t.Fatal("sweep with scheduled callbacks was not deterministic")
	}
	var report sweep.Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	method := func(name string) witness.ScheduledMethod {
		return witness.ScheduledMethod{Class: "seed/ScheduledConfig$Jobs", Method: name, Descriptor: "()V"}
	}
	all := []witness.ScheduledMethod{method("composed"), method("disabled"), method("repeated")}
	if !slices.Equal(report.ScheduledMethods, all) || len(report.Scheduled) != 2 {
		t.Fatalf("static methods %v, boots %+v", report.ScheduledMethods, report.Scheduled)
	}
	want := []sweep.ScheduledSummary{
		{Config: "default", Holders: 1, Unconfirmed: 3},
		{Config: "jobs", Holders: 1, Matched: 3, Unconfirmed: 1},
	}
	if !slices.Equal(report.Summary.Scheduled, want) || !slices.Equal(report.Scheduled[0].Unconfirmed, all) ||
		!slices.Equal(report.Scheduled[1].Unconfirmed, []witness.ScheduledMethod{method("disabled")}) {
		t.Fatalf("configuration leak or hidden method: %+v", report.Scheduled)
	}
	var got []witness.ScheduledMethod
	for _, row := range report.Scheduled[1].Observed {
		got = append(got, row.ScheduledMethod)
	}
	if !slices.Equal(got, []witness.ScheduledMethod{method("composed"), method("repeated"), method("repeated")}) {
		t.Fatalf("wrong registrations: %v", got)
	}
	t.Logf("scheduled JVM dispatch and CLI agree on %v, counts %+v", got, report.Summary.Scheduled)

	// A registrar copies interval tasks. Both named delegates must
	// survive every tracker. Neither application runnable names a method.
	delegates := boot("delegate")
	log, err := child.Command(cli, "sweep", "-strict-scheduled", "-facts", delegates, fixture.jar).CombinedOutput()
	if err != nil {
		t.Fatalf("delegate sweep: %v: %.2000s", err, log)
	}
	var delegated sweep.Report
	if err := json.Unmarshal(log, &delegated); err != nil {
		t.Fatal(err)
	}
	wantDelegate := sweep.ScheduledSummary{Config: "delegate", Holders: 2, Matched: 5, Runnables: 2}
	if !slices.Equal(delegated.Summary.Scheduled, []sweep.ScheduledSummary{wantDelegate}) {
		t.Fatalf("wrong delegate summary: %+v", delegated.Scheduled)
	}
	var registered []witness.ScheduledTask
	for _, row := range delegated.Scheduled[0].Observed {
		if row.Holder == "registrar" {
			registered = append(registered, row.ScheduledTask)
		}
	}
	interval := witness.ScheduledTask{Holder: "registrar", ScheduledMethod: method("disabled")}
	if !slices.Equal(registered, []witness.ScheduledTask{
		interval, interval, {Holder: "registrar", Kind: "anonymous-runnable"}, {Holder: "registrar", Kind: "synthetic-runnable"},
	}) {
		t.Fatalf("wrong interval or runnable evidence: %+v", registered)
	}
	t.Logf("scheduled delegate JVM and CLI: %+v, registrations %+v", wantDelegate, registered)

	out := filepath.Join(dir, "opaque-summary.json")
	cmd := child.Command(cli, "sweep", "-summary", "-strict-scheduled", "-o", out, "-facts", boot("opaque"), fixture.jar)
	if log, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(log), "scheduled opaque") {
		t.Fatalf("expected strict refusal for application task holder, got %v: %s", err, log)
	}
	data, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var summary sweep.Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(summary.Scheduled, []sweep.ScheduledSummary{{Config: "opaque", Holders: 2, Problems: 1, Unconfirmed: 3}}) {
		t.Fatalf("unexpected partial evidence: %+v", summary.Scheduled)
	}
	t.Logf("scheduled strict refusal %+v", summary.Scheduled)
}
