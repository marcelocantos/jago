// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
)

func TestLifecycleRequiresRecordedJarIdentity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	jar, facts := filepath.Join(dir, "app.jar"), filepath.Join(dir, "boot.json")
	if err := os.WriteFile(jar, []byte("jar input"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(facts, []byte(`{"lifecycle":{"callbacks":[],"problems":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := witnessedBeans([]string{facts}, jar, false); err == nil || !strings.Contains(err.Error(), "no jar SHA-256") {
		t.Fatalf("missing jar identity: %v", err)
	}
	if _, err := witnessedBeans([]string{facts}, jar, true); err != nil {
		t.Fatalf("explicit cross-build comparison: %v", err)
	}
}

func TestLifecycleSummaryAndExit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	facts := filepath.Join(dir, "legacy.json")
	out := filepath.Join(dir, "summary.json")
	if err := os.WriteFile(facts, []byte(`{"config":"legacy","beans":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-summary", "-facts", facts, "-o", out, dir}
	if err := runSweep(append([]string{"-strict-lifecycle"}, args...)); err == nil || !strings.Contains(err.Error(), "1 problems") {
		t.Fatalf("expected failure for missing lifecycle data, got %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var summary sweep.Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(summary.Lifecycle, []sweep.LifecycleSummary{{Config: "legacy", Problems: 1}}) {
		t.Fatalf("summary hid legacy facts: %+v", summary)
	}
	if err := runSweep(args); err != nil {
		t.Fatalf("ordinary report should still be readable: %v", err)
	}
	if err := runSweep(append([]string{"-strict-scheduled"}, args...)); err == nil || !strings.Contains(err.Error(), "scheduled legacy") {
		t.Fatalf("expected missing schedule evidence to fail, got %v", err)
	}
}

// TestLifecycleBoot uses the reviewer's independent dispatch trace from
// round 16. Run through cv sweep-lifecycle with the frozen census jars.
func TestLifecycleBoot(t *testing.T) {
	inputs := os.Getenv("JAGO_LIFECYCLE_INPUTS")
	if inputs == "" {
		t.Skip("cv sweep-lifecycle supplies the census inputs")
	}
	f, err := os.Open("../../docs/reviews/T4-round16/life-called.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	rows, err := r.ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("reading dispatch trace: %v (%d rows)", err, len(rows))
	}
	for _, tc := range []struct {
		name, jar, sha256 string
		args              []string
	}{
		// docs/reviews/T4-round16/witness-boots.tsv and T4-round15/commands.md.
		{"rest", "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar",
			"9b833ca58dba1f837d93133ffcfd3d35d4ba482d2b39e8caf3e52b8814186324", nil},
		{"shenyu", "shenyu/src/shenyu-admin/target/shenyu-admin.jar",
			"e36beca87aeba00c3b507b02f389dd4e646b03b2e9dd75dcb8c169df8317d0b4", []string{
				"--spring.profiles.active=h2", "--spring.datasource.url=jdbc:h2:mem:review;DB_CLOSE_DELAY=-1;MODE=MySQL;",
				"--shenyu.register.props.probeMode=local",
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("JAVA_TOOL_OPTIONS", "-XX:ActiveProcessorCount=2 -Xmx1200m -Duser.home="+dir+" -Djava.io.tmpdir="+dir)
			if tc.name == "shenyu" {
				t.Setenv("SHENYU_JWT_SECRETKEY", rand.Text()+rand.Text()+rand.Text()+rand.Text())
			}
			jar := filepath.Join(inputs, tc.jar)
			sum, err := witness.JarSHA256(jar)
			if err != nil || sum != tc.sha256 {
				t.Fatalf("frozen jar SHA-256 %s, got %s (%v)", tc.sha256, sum, err)
			}
			t.Logf("frozen jar SHA-256 %s", sum)
			facts := filepath.Join(dir, "boot.json")
			args := []string{"-work", dir, "-o", facts, "-config", tc.name, jar, "--server.address=127.0.0.1", "--server.port=0"}
			if err := runWitness(append(args, tc.args...)); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "sweep.json")
			if err := runSweep([]string{"-facts", facts, "-o", out, jar}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			repeat := filepath.Join(dir, "repeat.json")
			if err := runSweep([]string{"-facts", facts, "-o", repeat, jar}); err != nil {
				t.Fatal(err)
			}
			again, err := os.ReadFile(repeat)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, again) {
				t.Fatal("two sweeps of the same jar and recording differed")
			}
			var report struct {
				Summary   sweep.Summary               `json:"summary"`
				Lifecycle []sweep.LifecycleComparison `json:"lifecycle"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Lifecycle) != 1 || report.Lifecycle[0].Config != tc.name {
				t.Fatalf("wrong boots: %+v", report.Lifecycle)
			}
			life := report.Lifecycle[0]
			if len(life.Problems) > 0 || life.OutsideScope == 0 {
				t.Fatalf("missing container observations: %+v", life)
			}
			var got, want []string
			for _, c := range life.Observed {
				if c.Status != "matched" {
					t.Errorf("unexplained registration: %+v", c)
				}
				got = append(got, c.Class+"."+c.Method)
			}
			for _, row := range rows[1:] {
				if row[0] == tc.name {
					want = append(want, row[1]+"."+row[3])
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("registrations %v differ from round 16 dispatches %v", got, want)
			}
			t.Logf("lifecycle counts %+v", report.Summary.Lifecycle)
			if len(report.Summary.Scheduled) != 1 || report.Summary.Scheduled[0].Config != tc.name {
				t.Fatalf("missing scheduled comparison: %+v", report.Summary.Scheduled)
			}
			t.Logf("scheduled counts %+v", report.Summary.Scheduled)
		})
	}
}
