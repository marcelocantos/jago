// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/witness"
)

// The tests of target T9's acceptance criteria, on the seeded
// application under testdata/seedapp: a tiny Spring Boot 4.0 service
// with an operation that converts (GET /greeting), one that does not
// (GET /env reads Spring's Environment, which no pack models), and a
// bean behind a condition class of its own (an open decision point of
// kind assertion). The jar is built with Gradle and the facts recorded
// by a real witness boot; both need a JDK 21 and fail without one.

var seed struct {
	once                sync.Once
	err                 error
	dir                 string
	jar, changedJar, cp string
	facts               string
	envFP, conditionFP  string
}

func scratchDir() string {
	if out, err := exec.Command("scratch-root").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" {
			return d
		}
	}
	return os.TempDir()
}

func TestMain(m *testing.M) {
	code := m.Run()
	if seed.dir != "" {
		os.RemoveAll(seed.dir)
	}
	os.Exit(code)
}

func java21() (string, error) {
	if h := os.Getenv("JAGO_JAVA_HOME"); h != "" {
		return h, nil
	}
	out, err := exec.Command("/usr/libexec/java_home", "-v", "21").Output()
	if err != nil {
		return "", fmt.Errorf("the seeded application needs a JDK 21 (set JAGO_JAVA_HOME): %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// seedApp builds the seeded application (both variants) and records its
// witness facts, once per test binary, under the scratch root.
func seedApp(t *testing.T) {
	t.Helper()
	seed.once.Do(func() {
		seed.err = func() error {
			home, err := java21()
			if err != nil {
				return err
			}
			dir, err := os.MkdirTemp(scratchDir(), "jago-gen-buildtest-")
			if err != nil {
				return err
			}
			seed.dir = dir
			src, _ := filepath.Abs(filepath.Join("testdata", "seedapp"))
			gradle := func(variant, out string) error {
				args := []string{"-q", "--no-daemon", "-p", src, "bootJar", "printClasspath", "-PseedBuildDir=" + out,
					"--project-cache-dir", filepath.Join(dir, "gradle-project-"+variant), "-g", filepath.Join(dir, "gradle-home")}
				if variant != "" {
					args = append(args, "-Pvariant="+variant)
				}
				cmd := exec.Command("gradle", args...)
				cmd.Env = append(os.Environ(), "JAVA_HOME="+home)
				if data, err := cmd.CombinedOutput(); err != nil {
					return fmt.Errorf("gradle %s: %v\n%s", variant, err, data)
				}
				return nil
			}
			if err := gradle("", filepath.Join(dir, "build")); err != nil {
				return err
			}
			if err := gradle("changed", filepath.Join(dir, "build-changed")); err != nil {
				return err
			}
			seed.jar = filepath.Join(dir, "build", "libs", "seedapp-1.0.jar")
			seed.changedJar = filepath.Join(dir, "build-changed", "libs", "seedapp-1.0.jar")
			seed.cp = filepath.Join(dir, "build", "classpath.txt")
			os.Setenv("JAGO_JAVA_HOME", home)
			facts, err := witness.Boot(context.Background(), &witness.Args{Jar: seed.jar, WorkDir: filepath.Join(dir, "witness"), AppArgs: []string{"--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
			if err != nil {
				return err
			}
			seed.facts = filepath.Join(dir, "facts")
			if err := os.MkdirAll(seed.facts, 0o755); err != nil {
				return err
			}
			data, _ := json.MarshalIndent(facts, "", " ")
			return os.WriteFile(filepath.Join(seed.facts, "default.json"), data, 0o644)
		}()
	})
	if seed.err != nil {
		t.Fatal(seed.err)
	}
}

// manifest writes a manifest for the seeded application and returns
// it loaded.
func manifest(t *testing.T, jar string, decisionsYAML string) (*Manifest, string) {
	t.Helper()
	dir := t.TempDir()
	src, _ := filepath.Abs(filepath.Join("testdata", "seedapp", "src", "main", "java"))
	yaml := fmt.Sprintf(`name: seed
jar: %s
source_roots: [%s]
classpath_file: %s
release: "17"
external_code: [none]
reference_configs:
  - name: default
decisions: decisions.yaml
output: out
go_module: example.com/seed
facts: %s
`, jar, src, seed.cp, seed.facts)
	if err := os.WriteFile(filepath.Join(dir, "jago.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if decisionsYAML != "" {
		if err := os.WriteFile(filepath.Join(dir, "decisions.yaml"), []byte(decisionsYAML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := LoadManifest(filepath.Join(dir, "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func questionByID(qs []decisions.Question, id string) *decisions.Question {
	for i := range qs {
		if qs[i].ID == id {
			return &qs[i]
		}
	}
	return nil
}

// fingerprints asks the build for its questions with no decisions and
// keeps the fingerprints for the decision files the other tests write.
func fingerprints(t *testing.T) {
	t.Helper()
	if seed.envFP != "" {
		return
	}
	m, _ := manifest(t, seed.jar, "")
	_, err := Build(m, &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("want open questions, got %v", err)
	}
	seed.envFP = questionByID(qe.Questions, "op:GET /env").Fingerprint
	seed.conditionFP = questionByID(qe.Questions, "condition:seed.config.ExclaimCondition").Fingerprint
}

func decisionsFile(assertion string) string {
	return fmt.Sprintf(`schema: 1
decisions:
  - id: "op:GET /env"
    kind: keep-on-java
    fingerprint: %s
    by: build_test
    reason: reads Spring's Environment, which no pack models
  - id: condition:seed.config.ExclaimCondition
    kind: assertion
    fingerprint: %s
    answer: {holds: true}
    by: build_test
    reason: the witness saw the bean exclaim registered
%s`, seed.envFP, seed.conditionFP, assertion)
}

// T9 criterion 1: with an open decision point and no matching decision,
// the build stops with a structured question naming the site, what was
// observed there and the permitted kinds of answer, and writes no Go.
func TestT9StopsWithStructuredQuestion(t *testing.T) {
	seedApp(t)
	m, dir := manifest(t, seed.jar, "")
	res, err := Build(m, &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("want a QuestionsError, got %v", err)
	}
	if res == nil || res.State == nil || len(res.State.Plan.Questions) != len(qe.Questions) {
		t.Fatal("the plan does not carry the questions")
	}
	for _, id := range []string{"op:GET /env", "condition:seed.config.ExclaimCondition"} {
		q := questionByID(qe.Questions, id)
		if q == nil {
			t.Fatalf("no question %s among %v", id, qe.Questions)
		}
		if q.Site == "" || q.Observed == nil || len(q.Permitted) == 0 || q.Fingerprint == "" {
			t.Errorf("question %s is not structured: %+v", id, q)
		}
	}
	env := questionByID(qe.Questions, "op:GET /env")
	obs, _ := json.Marshal(env.Observed)
	if !strings.Contains(string(obs), "org/springframework/core/env/Environment") {
		t.Errorf("the question does not name the blocker it observed: %s", obs)
	}
	cond := questionByID(qe.Questions, "condition:seed.config.ExclaimCondition")
	obs, _ = json.Marshal(cond.Observed)
	if !strings.Contains(string(obs), `"bean_registered":true`) {
		t.Errorf("the condition question is not pre-filled with what the witness observed: %s", obs)
	}
	if fmt.Sprint(cond.Permitted) != "[assertion keep-on-java]" {
		t.Errorf("permitted kinds %v", cond.Permitted)
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); !os.IsNotExist(err) {
		t.Errorf("a build with open questions wrote output")
	}
}

// T9 criterion 2: each decision records its kind and the fingerprint of
// the code it concerns; changing that code voids the decision and the
// question returns.
func TestT9FingerprintVoidsDecision(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	dec := decisionsFile("")
	m, _ := manifest(t, seed.jar, dec)
	st, err := MakePlan(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	if q := questionByID(st.Plan.Questions, "op:GET /env"); q != nil {
		t.Fatalf("the decision does not answer the question on the original jar: %+v", q)
	}
	// The changed jar: EnvironmentController.env() has another default.
	m, _ = manifest(t, seed.changedJar, dec)
	st, err = MakePlan(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	q := questionByID(st.Plan.Questions, "op:GET /env")
	if q == nil {
		t.Fatal("changing the operation's code did not bring its question back")
	}
	if q.Voided == nil || q.Voided.Kind != decisions.KindKeepOnJava || q.Fingerprint == seed.envFP {
		t.Fatalf("the question does not show the voided decision: %+v", q)
	}
	if fmt.Sprint(st.Plan.Decisions.Voided) != "[op:GET /env]" {
		t.Errorf("voided %v", st.Plan.Decisions.Voided)
	}
}

func walk(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if strings.HasPrefix(rel, "bin"+string(filepath.Separator)) {
			return nil
		}
		data, err := os.ReadFile(p)
		out[rel] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// T9 criterion 3: two builds from the same application, reference
// configurations, decisions file and transpiler version produce
// byte-identical Go. The first build is compiled (stage 6).
func TestT9ByteIdenticalBuilds(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	m, dir := manifest(t, seed.jar, decisionsFile(""))
	a, err := Build(m, &Options{Version: "test", Provisional: true, Output: filepath.Join(dir, "a")})
	if err != nil {
		t.Fatal(err)
	}
	if a.Binary == "" {
		t.Fatal("the first build was not compiled")
	}
	b, err := Build(m, &Options{Version: "test", Provisional: true, Output: filepath.Join(dir, "b"), NoCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest != b.Digest {
		t.Errorf("digests differ: %s %s", a.Digest, b.Digest)
	}
	fa, fb := walk(t, a.Dir), walk(t, b.Dir)
	if len(fa) != len(fb) || len(fa) == 0 {
		t.Fatalf("%d files against %d", len(fa), len(fb))
	}
	for p, data := range fa {
		if !bytes.Equal(data, fb[p]) {
			t.Errorf("%s differs between the two builds", p)
		}
	}
	if !strings.Contains(string(fa[filepath.Join("app", "jago_wiring.go")]), "wiring.Guard{") {
		t.Error("the wiring has no guards although the region is not one point")
	}
}

// T9 criterion 4: a replacement or assertion decision is not honoured
// until an oracle run that covers it has passed and a reviewer other
// than its author has accepted it. The oracle report here is a
// synthetic file in the shape jago-oracle writes, made by this test to
// exercise the gate; it is not evidence about the seeded application.
func TestT9AssertionNeedsEvidenceAndAnotherReviewer(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	// No evidence: refused, and the build stops.
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	_, err := Build(m, &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("an assertion without evidence was honoured: %v", err)
	}
	q := questionByID(qe.Questions, "condition:seed.config.ExclaimCondition")
	if q == nil || !strings.Contains(q.Refused, "no evidence") {
		t.Fatalf("want the assertion refused for want of evidence, got %+v", q)
	}

	report := []byte(`{"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"greeting","result":"pass"}]}`)
	failing := []byte(`{"result":"fail","passed":0,"failed":1,"errors":0,"cases":[{"case":"greeting","result":"fail"}]}`)
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	withEvidence := func(file string, data []byte, reviewer string) (*Manifest, string) {
		dec := strings.Replace(decisionsFile(""), "    reason: the witness saw the bean exclaim registered\n",
			fmt.Sprintf("    reason: the witness saw the bean exclaim registered\n    evidence: {oracle_report: %s, report_sha256: %s, reviewer: %s}\n", file, sum(data), reviewer), 1)
		m, dir := manifest(t, seed.jar, dec)
		if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
		return m, dir
	}
	// A passing report, but its author reviewed it: refused.
	m, _ = withEvidence("report.json", report, "build_test")
	_, err = Build(m, &Options{Version: "test", NoCheck: true})
	if !errors.As(err, &qe) || !strings.Contains(questionByID(qe.Questions, "condition:seed.config.ExclaimCondition").Refused, "reviewer other than its author") {
		t.Fatalf("an assertion its author reviewed was honoured: %v", err)
	}
	// A failing report: refused.
	m, _ = withEvidence("report.json", failing, "another-reviewer")
	_, err = Build(m, &Options{Version: "test", NoCheck: true})
	if !errors.As(err, &qe) || !strings.Contains(questionByID(qe.Questions, "condition:seed.config.ExclaimCondition").Refused, "records differences or errors") {
		t.Fatalf("an assertion with a failing report was honoured: %v", err)
	}
	// A passing report and another reviewer: honoured, and the build
	// completes without -provisional.
	m, dir := withEvidence("report.json", report, "another-reviewer")
	res, err := Build(m, &Options{Version: "test", NoCheck: true})
	if err != nil {
		t.Fatalf("an assertion with accepted evidence was not honoured: %v", err)
	}
	region, _ := os.ReadFile(filepath.Join(dir, "out", "REGION.md"))
	if !strings.Contains(string(region), "condition `seed.config.ExclaimCondition` holds: true") || strings.Contains(string(region), "PROVISIONAL") {
		t.Errorf("REGION.md does not state the assertion in force:\n%s", region)
	}
	if res.State.Plan.Decisions.ByKind[decisions.KindAssertion] != 1 {
		t.Errorf("decision counts %v", res.State.Plan.Decisions.ByKind)
	}
}

// T9 criterion 5: the build reports the decision count by kind.
func TestT9DecisionCountsByKind(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	m, dir := manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", Provisional: true, NoCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	got := res.State.Plan.Decisions
	want := map[string]int{decisions.KindConstrain: 0, decisions.KindLowerLane: 0, decisions.KindKeepOnJava: 1, decisions.KindReplacement: 0, decisions.KindAssertion: 1}
	if fmt.Sprint(got.ByKind) != fmt.Sprint(want) || got.Total != 2 || got.RiskFree != 1 {
		t.Fatalf("decision counts %+v, want %v total 2 risk-free 1", got, want)
	}
	region, _ := os.ReadFile(filepath.Join(dir, "out", "REGION.md"))
	for _, line := range []string{"| assertion | 1 |", "| keep-on-java | 1 |", "| **total** | 2 |", "PROVISIONAL"} {
		if !strings.Contains(string(region), line) {
			t.Errorf("REGION.md lacks %q", line)
		}
	}
	lanes := map[string]string{}
	for _, op := range res.State.Plan.Operations {
		lanes[op.Name] = op.Lane
	}
	if lanes["GET /greeting"] != "go" || lanes["GET /env"] != "java" {
		t.Errorf("lanes %v", lanes)
	}
}
