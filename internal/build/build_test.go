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
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/gradletest"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/config"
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
	flag.Parse()
	// Fixtures boot before any test runs. A serial test that calls
	// t.Setenv (TestLifecycleProxyAndPrivateInit sets
	// SPRING_AOP_PROXY_TARGET_CLASS=false) would otherwise leak into a
	// witness boot still running in the background, and
	// TestT9UnmodelledParticipantIsAQuestion would then accept a
	// registrar measurement that omitted only stampFilter.
	if fullRun() {
		prebuildFixtures()
	}
	code := m.Run()
	if seed.dir != "" {
		os.RemoveAll(seed.dir)
	}
	os.Exit(code)
}

// fatalT is what a fixture builder needs of its caller: a test, or the
// prebuild below, which records the failure for the first test that
// asks (the builders keep their error in their sync.Once).
type fatalT interface {
	Helper()
	Fatal(args ...any)
}

type prebuildT struct{}

func (prebuildT) Helper()      {}
func (prebuildT) Fatal(...any) {}

// fullRun is a run that selects every test, as the gate does. Only then
// are the fixtures built before a test asks for them.
func fullRun() bool {
	for _, name := range []string{"test.run", "test.list", "test.skip"} {
		if f := flag.Lookup(name); f != nil && f.Value.String() != "" {
			return false
		}
	}
	if f := flag.Lookup("test.short"); f != nil && f.Value.String() == "true" {
		return false
	}
	return os.Getenv("JAGO_TEST_NO_PREBUILD") == ""
}

// prebuildFixtures builds the gradle fixtures before the tests. Each is
// a gradle run and a booted JVM (several seconds, and a quarter of a
// minute under load), and the tests used to wait for them one at a
// time as each first needed one: about nine of them end to end. They
// share nothing but the seed's scratch directory, and each has its own
// project cache. They run one at a time, and before m.Run, so a
// witness boot cannot inherit a serial test's t.Setenv.
func prebuildFixtures() {
	var t prebuildT
	seedApp(t)
	if seed.err != nil {
		return
	}
	sem := make(chan struct{}, 1)
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			f()
		}()
	}
	run(func() { registrarApp(t) })
	run(func() { multiModule(t) })
	for _, v := range []struct {
		seed    *seedVariant
		variant string
	}{
		{&bootstrapSeed, "bootstrap"}, {&independentSeed, "independent"}, {&backgroundSeed, "background"},
		{&adviceSeed, "advice"}, {&jacksonSeed, "jackson2"}, {&scheduledSeed, "scheduled"},
	} {
		run(func() { v.seed.build(t, v.variant) })
	}
	wg.Wait()
}

var jacksonSeed, scheduledSeed seedVariant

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

// fixtureBuildMu keeps gradle and the witness boot of one fixture from
// overlapping another's when a filtered run builds them on demand.
var fixtureBuildMu sync.Mutex

// seedApp builds the seeded application (both variants) and records its
// witness facts, once per test binary, under the scratch root.
func seedApp(t fatalT) {
	t.Helper()
	seed.once.Do(func() {
		fixtureBuildMu.Lock()
		defer fixtureBuildMu.Unlock()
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
				args := []string{"-q", "-p", src, "bootJar", "printClasspath", "-PseedBuildDir=" + out,
					"--project-cache-dir", filepath.Join(dir, "gradle-project-"+variant)}
				if variant != "" {
					args = append(args, "-Pvariant="+variant)
				}
				if _, err := gradletest.Run(home, args...); err != nil {
					return fmt.Errorf("gradle %s: %v", variant, err)
				}
				return nil
			}
			// The plain and the changed jar are independent builds.
			changed := make(chan error, 1)
			go func() { changed <- gradle("changed", filepath.Join(dir, "build-changed")) }()
			if err := gradle("", filepath.Join(dir, "build")); err != nil {
				<-changed
				return err
			}
			if err := <-changed; err != nil {
				return err
			}
			seed.jar = filepath.Join(dir, "build", "libs", "seedapp-1.0.jar")
			seed.changedJar = filepath.Join(dir, "build-changed", "libs", "seedapp-1.0.jar")
			seed.cp = filepath.Join(dir, "build", "classpath.txt")
			os.Setenv("JAGO_JAVA_HOME", home)
			facts, err := witness.Boot(context.Background(), &witness.Args{Jar: seed.jar, WorkDir: filepath.Join(dir, "witness"), AppArgs: []string{testServerAddress, "--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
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
    args: [--server.address=127.0.0.1, --server.port=0]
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
	fingerprintsOnce.Do(func() {
		m, _ := manifest(t, seed.jar, "")
		_, err := Build(m, &Options{Version: "test", NoCheck: true})
		var qe *QuestionsError
		if !errors.As(err, &qe) {
			fingerprintsErr = fmt.Errorf("want open questions, got %v", err)
			return
		}
		seed.envFP = questionByID(qe.Questions, "op:GET /env").Fingerprint
		seed.conditionFP = questionByID(qe.Questions, "condition:seed.config.ExclaimCondition").Fingerprint
	})
	if fingerprintsErr != nil {
		t.Fatal(fingerprintsErr)
	}
}

var (
	fingerprintsOnce sync.Once
	fingerprintsErr  error
)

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
	t.Parallel()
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
	// The keys the condition reads, derived from its code
	// (ExclaimCondition reads seed.quiet).
	if !strings.Contains(string(obs), `"keys":["seed.quiet"]`) || !strings.Contains(string(obs), `"derived":true`) {
		t.Errorf("the condition question does not name the keys its code reads: %s", obs)
	}
	// An operation question offers only what the build honours, says
	// why, and lists every blocker.
	if fmt.Sprint(env.Permitted) != "[keep-on-java]" || !strings.Contains(env.Offered, "no lower lane") {
		t.Errorf("operation question offers %v (%q)", env.Permitted, env.Offered)
	}
	obs, _ = json.Marshal(env.Observed)
	if !strings.Contains(string(obs), `"blockers":[`) {
		t.Errorf("the operation question does not list its blockers: %s", obs)
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); !os.IsNotExist(err) {
		t.Errorf("a build with open questions wrote output")
	}
}

// T9 criterion 2: each decision records its kind and the fingerprint of
// the code it concerns; changing that code voids the decision and the
// question returns.
func TestT9FingerprintVoidsDecision(t *testing.T) {
	t.Parallel()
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
// byte-identical output, the compiled binary included, from another
// directory and another HOME and TMPDIR.
func TestT9ByteIdenticalBuilds(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	// This serial test must exercise the real loader independently in
	// each environment, including parsing the archive from scratch.
	previous := loadApp
	loadApp = appjar.Load
	t.Cleanup(func() { loadApp = previous })
	m, dir := manifest(t, seed.jar, decisionsFile(""))
	a, err := Build(m, &Options{Version: "test", Provisional: true, Output: filepath.Join(dir, "a")})
	if err != nil {
		t.Fatal(err)
	}
	if a.Binary == "" {
		t.Fatal("the first build was not compiled")
	}
	// The second build in another directory, with another HOME and
	// TMPDIR (the caches pinned where they are, as a fresh HOME would
	// otherwise move them).
	for _, k := range []string{"GOCACHE", "GOMODCACHE"} {
		out, err := exec.Command("go", "env", k).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(k, strings.TrimSpace(string(out)))
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	b, err := Build(m, &Options{Version: "test", Provisional: true, Output: filepath.Join(dir, "b")})
	if err != nil {
		t.Fatal(err)
	}
	// The binary too (finding F-binary).
	ba, _ := os.ReadFile(a.Binary)
	bb, _ := os.ReadFile(b.Binary)
	if len(ba) == 0 || !bytes.Equal(ba, bb) {
		t.Errorf("the compiled binaries differ (%d and %d bytes)", len(ba), len(bb))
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

// identity is the build identity of a manifest, as the build states it.
func identity(t *testing.T, m *Manifest) string {
	t.Helper()
	res, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	if err != nil {
		t.Fatalf("a provisional build stopped: %v", err)
	}
	return res.Identity
}

// withEvidence writes the seed's decisions with evidence on the
// ExclaimCondition assertion and the report beside them.
func withEvidence(t *testing.T, assertion string, report []byte, reviewer, buildIdentity string) (*Manifest, string) {
	t.Helper()
	sum := sha256.Sum256(report)
	dec := strings.Replace(decisionsFile(assertion), "    reason: the witness saw the bean exclaim registered\n",
		fmt.Sprintf("    reason: the witness saw the bean exclaim registered\n    evidence: {oracle_report: report.json, report_sha256: %s, reviewer: %q, build_identity: %q}\n", hex.EncodeToString(sum[:]), reviewer, buildIdentity), 1)
	m, dir := manifest(t, seed.jar, dec)
	if err := os.WriteFile(filepath.Join(dir, "report.json"), report, 0o644); err != nil {
		t.Fatal(err)
	}
	return m, dir
}

// oracleReport is a report in jago-oracle's format with the given
// cases ("operation=result").
func oracleReport(candidateIdentity string, cases ...string) []byte {
	type c struct {
		Case      string `json:"case"`
		Operation string `json:"operation,omitempty"`
		Result    string `json:"result"`
		Identity  string `json:"candidate_identity,omitempty"`
	}
	rep := map[string]any{"tool": "jago-oracle 0.1.0", "suite": "seed", "candidate": "seed-go", "errors": 0}
	var cs []c
	passed, failed := 0, 0
	for i, x := range cases {
		op, res, _ := strings.Cut(x, "=")
		cs = append(cs, c{Case: fmt.Sprintf("case-%d", i), Operation: op, Result: res, Identity: candidateIdentity})
		if res == "pass" {
			passed++
		} else {
			failed++
		}
	}
	rep["cases"], rep["passed"], rep["failed"] = cs, passed, failed
	rep["result"] = "pass"
	if failed > 0 {
		rep["result"] = "fail"
	}
	if candidateIdentity != "" {
		rep["candidate_identity"] = candidateIdentity
	}
	data, _ := json.Marshal(rep)
	return data
}

// T9 criterion 4: a replacement or assertion decision is honoured only
// with a passed oracle report of this build that covers it, accepted
// by a reviewer other than its author. Each case below is a way to
// cheat the gate (the review's and others); the reports are inputs of
// the gate in jago-oracle's format, not evidence about the seed. The
// assertion is about ExclaimCondition, which guards the wiring of the
// converted GET /greeting, so a covering report needs a passed case
// for GET /greeting.
func TestT9AssertionNeedsEvidenceThatCoversThisBuild(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	id := identity(t, m)
	// Evidence is not part of the identity.
	if m2, _ := withEvidence(t, "", oracleReport(""), "x", "y"); identity(t, m2) != id {
		t.Fatal("adding evidence changed the build identity")
	}
	const elsewhere = "0000000000000000000000000000000000000000000000000000000000000000"
	cheats := []struct {
		name     string
		report   []byte
		reviewer string
		identity string
		why      string
	}{
		{"the author reviews it", oracleReport(id, "GET /greeting=pass"), "build_test", id, "reviewer other than its author"},
		{"a failing report", oracleReport(id, "GET /greeting=pass", "GET /env=fail"), "another-reviewer", id, "records differences or errors"},
		{"a case unrelated to the decision (the review's some-other-application)", oracleReport(id, "=pass"), "another-reviewer", id, "no passed case for GET /greeting"},
		{"a case for another operation only", oracleReport(id, "GET /env=pass"), "another-reviewer", id, "no passed case for GET /greeting"},
		{"another application's path", oracleReport(id, "GET /other/greeting=pass"), "another-reviewer", id, "no passed case for GET /greeting"},
		{"no identity stated or recorded", oracleReport("", "GET /greeting=pass"), "another-reviewer", "", "records no candidate build identity"},
		{"the right identity, stated by the reviewer only", oracleReport("", "GET /greeting=pass"), "another-reviewer", id, "is not enough"},
		{"the identity of another build stated", oracleReport("", "GET /greeting=pass"), "another-reviewer", elsewhere, "not this build"},
		{"the report records another build", oracleReport(elsewhere, "GET /greeting=pass"), "another-reviewer", id, "not this build"},
	}
	for _, c := range cheats {
		m, _ := withEvidence(t, "", c.report, c.reviewer, c.identity)
		_, err := Build(m, &Options{Version: "test", WiringOnly: true})
		var qe *QuestionsError
		if !errors.As(err, &qe) {
			t.Errorf("%s: honoured (%v)", c.name, err)
			continue
		}
		q := questionByID(qe.Questions, "condition:seed.config.ExclaimCondition")
		if q == nil || !strings.Contains(q.Refused, c.why) {
			t.Errorf("%s: want a refusal mentioning %q, got %+v", c.name, c.why, q)
		}
	}
	// The report of an earlier build: the same report and identity,
	// after a change to another decision (a reason) changed the build.
	m, _ = withEvidence(t, "", oracleReport(id, "GET /greeting=pass"), "another-reviewer", "")
	dec, _ := os.ReadFile(m.Path(m.Decisions))
	os.WriteFile(m.Path(m.Decisions), []byte(strings.Replace(string(dec), "reads Spring's Environment, which no pack models", "reads the Environment", 1)), 0o644)
	if _, err := Build(m, &Options{Version: "test", WiringOnly: true}); err == nil {
		t.Error("a report of an earlier build was honoured")
	}

	// A covering report that records this build's identity, accepted by
	// another reviewer: honoured without -provisional.
	m, dir := withEvidence(t, "", oracleReport(id, "GET /greeting=pass", "GET /env=pass"), "another-reviewer", "")
	res, err := Build(m, &Options{Version: "test", NoCheck: true})
	if err != nil {
		t.Fatalf("an assertion with covering evidence was not honoured: %v", err)
	}
	region, _ := os.ReadFile(filepath.Join(dir, "out", "REGION.md"))
	for _, want := range []string{"condition `seed.config.ExclaimCondition` holds: true", "Build identity: `" + id + "`"} {
		if !strings.Contains(string(region), want) {
			t.Errorf("REGION.md lacks %q", want)
		}
	}
	if strings.Contains(string(region), "PROVISIONAL") || res.State.Plan.Decisions.ByKind[decisions.KindAssertion] != 1 {
		t.Errorf("decision counts %v", res.State.Plan.Decisions.ByKind)
	}
	// The derived key is constrained to its reference value.
	if fmt.Sprint(res.Constrained["seed.quiet"]) != "[(unset)]" {
		t.Errorf("seed.quiet is constrained to %v, want its reference value", res.Constrained["seed.quiet"])
	}
}

// An assertion's content is checked against the code and the witness:
// keys the condition does not read, and an outcome Spring contradicted
// under a reference configuration, are refused even with -provisional.
func TestT9AssertionContentIsChecked(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	for _, c := range []struct{ name, from, to, why string }{
		{"a key the condition does not read", "answer: {holds: true}", "answer: {holds: true, keys: {seed.other: [x]}}", "does not read"},
		{"an outcome the witness contradicts", "answer: {holds: true}", "answer: {holds: false}", "contradicts the witness"},
		{"no outcome", "answer: {holds: true}", "answer: {holds: maybe}", "holds: true or false"},
	} {
		m, _ := manifest(t, seed.jar, strings.Replace(decisionsFile(""), c.from, c.to, 1))
		_, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
		var qe *QuestionsError
		if !errors.As(err, &qe) {
			t.Errorf("%s: honoured (%v)", c.name, err)
			continue
		}
		if q := questionByID(qe.Questions, "condition:seed.config.ExclaimCondition"); q == nil || !strings.Contains(q.Refused, c.why) {
			t.Errorf("%s: want a refusal mentioning %q, got %+v", c.name, c.why, q)
		}
	}
	// Values a reviewer adds for a key the condition reads widen it.
	m, _ := manifest(t, seed.jar, strings.Replace(decisionsFile(""), "answer: {holds: true}", "answer: {holds: true, keys: {seed.quiet: [\"false\"]}}", 1))
	res, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res.Constrained["seed.quiet"]) != "[(unset) false]" {
		t.Errorf("seed.quiet allowed %v", res.Constrained["seed.quiet"])
	}
}

// keep-on-java answers a condition question: the operations whose
// wiring the condition guards stay on Java (finding F-condition-keep).
func TestT9ConditionKeepOnJava(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	dec := strings.Replace(decisionsFile(""), "    kind: assertion\n", "    kind: keep-on-java\n", 1)
	dec = strings.Replace(dec, "    answer: {holds: true}\n", "", 1)
	m, _ := manifest(t, seed.jar, dec)
	res, err := Build(m, &Options{Version: "test", NoCheck: true})
	if err != nil {
		t.Fatalf("keep-on-java for a condition was not honoured: %v", err)
	}
	lanes := map[string]string{}
	for _, op := range res.State.Plan.Operations {
		lanes[op.Name] = op.Lane + ": " + op.Reason
	}
	if !strings.HasPrefix(lanes["GET /greeting"], "java: guarded by seed.config.ExclaimCondition") {
		t.Errorf("GET /greeting: %s", lanes["GET /greeting"])
	}
	if res.State.Plan.Decisions.ByKind[decisions.KindKeepOnJava] != 2 || len(res.State.Plan.Decisions.Stale) != 0 {
		t.Errorf("decisions %+v", res.State.Plan.Decisions)
	}
}

// A constrain decision is tied to the code that reads its key: a wrong
// or empty fingerprint voids it (finding F-constrain-no-fingerprint).
func TestT9ConstrainNeedsItsFingerprint(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	constrain := func(fp string) string {
		return decisionsFile(fmt.Sprintf("  - id: key:seed.greeting\n    kind: constrain\n    fingerprint: %q\n    answer: {allowed: [Hello]}\n    by: build_test\n    reason: test\n", fp))
	}
	var keyFP string
	for _, fp := range []string{"deadbeef", "", "not-a-fingerprint"} {
		m, _ := manifest(t, seed.jar, constrain(fp))
		_, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
		var qe *QuestionsError
		if !errors.As(err, &qe) {
			t.Fatalf("constrain with fingerprint %q was honoured: %v", fp, err)
		}
		q := questionByID(qe.Questions, "key:seed.greeting")
		if q == nil || q.Voided == nil {
			t.Fatalf("constrain with fingerprint %q: want it voided, got %+v", fp, q)
		}
		obs, _ := json.Marshal(q.Observed)
		if !strings.Contains(string(obs), "@Value") {
			t.Errorf("the key question does not say what reads the key: %s", obs)
		}
		keyFP = q.Fingerprint
	}
	m, _ := manifest(t, seed.jar, constrain(keyFP))
	res, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	if err != nil {
		t.Fatalf("constrain with its fingerprint was not honoured: %v", err)
	}
	if fmt.Sprint(res.Constrained["seed.greeting"]) != "[Hello]" {
		t.Errorf("seed.greeting constrained to %v", res.Constrained["seed.greeting"])
	}
}

// T9 criterion 5: the build reports the decision count by kind.
func TestT9DecisionCountsByKind(t *testing.T) {
	t.Parallel()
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

var registrarSeed struct {
	once       sync.Once
	err        error
	jar, facts string
}

// registrarApp builds the registrar variant of the seed and records its
// witness facts.
func registrarApp(t fatalT) {
	t.Helper()
	seedApp(t)
	registrarSeed.once.Do(func() {
		fixtureBuildMu.Lock()
		defer fixtureBuildMu.Unlock()
		registrarSeed.err = func() error {
			home, err := java21()
			if err != nil {
				return err
			}
			src, _ := filepath.Abs(filepath.Join("testdata", "seedapp"))
			out := filepath.Join(seed.dir, "build-registrar")
			if _, err := gradletest.Run(home, "-q", "-p", src, "bootJar", "-PseedBuildDir="+out, "-Pvariant=registrar",
				"--project-cache-dir", filepath.Join(seed.dir, "gradle-project-registrar")); err != nil {
				return fmt.Errorf("gradle registrar: %v", err)
			}
			registrarSeed.jar = filepath.Join(out, "libs", "seedapp-1.0.jar")
			facts, err := witness.Boot(context.Background(), &witness.Args{Jar: registrarSeed.jar, WorkDir: filepath.Join(seed.dir, "witness-registrar"), AppArgs: []string{testServerAddress, "--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
			if err != nil {
				return err
			}
			registrarSeed.facts = filepath.Join(seed.dir, "facts-registrar")
			os.MkdirAll(registrarSeed.facts, 0o755)
			data, _ := json.MarshalIndent(facts, "", " ")
			return os.WriteFile(filepath.Join(registrarSeed.facts, "default.json"), data, 0o644)
		}()
	})
	if registrarSeed.err != nil {
		t.Fatal(registrarSeed.err)
	}
}

// A definition-phase participant no pack models is a question, never
// skipped (finding F-stamp-filter): the registrar variant installs a
// servlet filter that adds a header to every response, and GET
// /greeting, which converts, would silently lose it.
func TestT9UnmodelledParticipantIsAQuestion(t *testing.T) {
	t.Parallel()
	registrarApp(t)
	fingerprints(t)
	mk := func(extra string) *Manifest {
		m, _ := manifest(t, registrarSeed.jar, decisionsFile(extra))
		m.Facts = registrarSeed.facts
		return m
	}
	_, err := Build(mk(""), &Options{Version: "test", WiringOnly: true, Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("the registrar asked nothing: %v", err)
	}
	q := questionByID(qe.Questions, "participant:seed.config.StampRegistrar")
	if q == nil {
		t.Fatalf("no question for the registrar among %v", qe.Questions)
	}
	obs, _ := json.Marshal(q.Observed)
	if !strings.Contains(string(obs), "servlet filter") || !strings.Contains(string(obs), `"stampFilter"`) || fmt.Sprint(q.Affects) != "[GET /greeting]" {
		t.Errorf("the question does not say what the registrar can do, what the witness saw, or what it affects: %s %v", obs, q.Affects)
	}
	// keep-on-java: the operation the filter would change stays on Java.
	keep := fmt.Sprintf("  - id: participant:seed.config.StampRegistrar\n    kind: keep-on-java\n    fingerprint: %s\n    by: build_test\n    reason: it installs a filter\n", q.Fingerprint)
	res, err := Build(mk(keep), &Options{Version: "test", WiringOnly: true, Provisional: true})
	if err != nil {
		t.Fatalf("keep-on-java for the registrar was not honoured: %v", err)
	}
	for _, op := range res.State.Plan.Operations {
		if op.Name == "GET /greeting" && (op.Lane != "java" || !strings.Contains(op.Reason, "StampRegistrar")) {
			t.Errorf("GET /greeting: %s %s", op.Lane, op.Reason)
		}
	}
	// An assertion that it changes nothing (provisional here): the bean
	// the witness saw with no candidate joins the wiring as presence.
	assert := fmt.Sprintf("  - id: participant:seed.config.StampRegistrar\n    kind: assertion\n    fingerprint: %s\n    answer: {holds: true}\n    by: build_test\n    reason: test\n", q.Fingerprint)
	//
	// Not on reasoning, though: without the measurement of the real JVM
	// run with the participant left out, even a provisional build
	// refuses it (🎯T29.1).
	_, err = Build(mk(assert), &Options{Version: "test", WiringOnly: true, Provisional: true})
	if !errors.As(err, &qe) {
		t.Fatalf("an assertion about a participant with no measurement was honoured: %v", err)
	}
	if q := questionByID(qe.Questions, "participant:seed.config.StampRegistrar"); q == nil || !strings.Contains(q.Refused, "present-versus-absent measurement") {
		t.Fatalf("the registrar's assertion was not refused for want of a measurement: %v", qe.Questions)
	}
	// The measurement has to be the whole replay of the manifest's suite
	// against this jar, with the registrar's bean out (🎯T29.1).
	m, dir := manifest(t, registrarSeed.jar, "")
	jarSum, err := witness.JarSHA256(m.Path(m.Jar))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "suite", "reference"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "suite", "reference", "manifest.json"), []byte(`{"suite":"seed","cases":["greeting"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report := func(suite, jar string, omitted string) string {
		return fmt.Sprintf(`{"suite":%q,"measurement":{"participant":"participant:seed.config.StampRegistrar","omitted":[%s],"jar_sha256":%q},"result":"pass","passed":1,"failed":0,"errors":0,"cases":[{"case":"greeting","operation":"GET /greeting","result":"pass"}]}`, suite, omitted, jar)
	}
	build := func(measurement string) error {
		sum := sha256.Sum256([]byte(measurement))
		withMeasurement := strings.TrimSuffix(assert, "\n") + fmt.Sprintf("\n    measurement: {report: measurement.json, report_sha256: %x}\n", sum)
		m, dir := manifest(t, registrarSeed.jar, decisionsFile(withMeasurement))
		m.Facts, m.Suite = registrarSeed.facts, filepath.Join(dir, "suite")
		if err := os.MkdirAll(filepath.Join(dir, "suite", "reference"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "suite", "reference", "manifest.json"), []byte(`{"suite":"seed","cases":["greeting"]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "measurement.json"), []byte(measurement), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err = Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
		return err
	}
	// A registrar names no bean of its own, so every bean the witness saw
	// with no static candidate has to be out: its filter, and the
	// infrastructure beans the seed app registers the same way. The
	// build names the next one it finds missing; the report is accepted
	// once it has them all, and not before.
	omitted := []string{"stampFilter"}
	quote := func(names []string) string { return `"` + strings.Join(names, `","`) + `"` }
	for name, bad := range map[string]string{
		"another suite": report("other", jarSum, quote(omitted)),
		"another jar":   report("seed", "deadbeef", quote(omitted)),
		"a decoy bean":  report("seed", jarSum, `"decoyBean"`),
	} {
		if err := build(bad); !errors.As(err, &qe) {
			t.Fatalf("%s: a measurement that is not the replay was honoured: %v", name, err)
		}
	}
	missing := regexp.MustCompile(`does not omit "([^"]+)"`)
	for round := 0; ; round++ {
		err = build(report("seed", jarSum, quote(omitted)))
		if err == nil {
			break
		}
		if !errors.As(err, &qe) || round > 20 {
			t.Fatal(err)
		}
		q := questionByID(qe.Questions, "participant:seed.config.StampRegistrar")
		m := missing.FindStringSubmatch(q.Refused)
		if q == nil || m == nil {
			t.Fatalf("the registrar's measurement was refused for another reason: %v", qe.Questions)
		}
		omitted = append(omitted, m[1])
	}
	if len(omitted) < 2 {
		t.Errorf("a registrar's measurement was accepted with only its own filter out: %v", omitted)
	}
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range res.Wiring.Included {
		found = found || (c.Name == "stampFilter" && c.Source == "jago/witness#stampFilter")
	}
	if !found {
		t.Error("the witness's stampFilter is not a presence candidate of the wiring")
	}
}

// beansOf runs a built binary's --jago.beans and parses it.
func beansOf(t *testing.T, bin string, args ...string) ([]BeanRow, string) {
	t.Helper()
	cmd := exec.Command(bin, append(args, "--jago.beans")...)
	cmd.Dir = t.TempDir()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, strings.TrimSpace(stderr.String())
	}
	var rows []BeanRow
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		p := strings.Split(line, "\t")
		if len(p) != 4 {
			t.Fatalf("--jago.beans line %q is not name, type, factory and concrete class", line)
		}
		rows = append(rows, BeanRow{Name: p[0], Type: p[1], Factory: p[2], Concrete: p[3]})
	}
	return rows, ""
}

// T8's wiring check on the built binary (findings
// F-wiringcheck-intersection, F-security-off-not-refused): the binary
// answers --jago.beans with name, type and factory after its startup
// region check; the comparison takes every application bean Spring
// registered, not the intersection with the wiring's candidates; a
// configuration outside the region is refused, not compared; and
// --jago.identity names the build.
func TestT8WiringCheckOnTheBinary(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	m, _ := manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	id, err := exec.Command(res.Binary, "--jago.identity").Output()
	if err != nil || strings.TrimSpace(string(id)) != res.Identity {
		t.Errorf("--jago.identity said %q, want %s (%v)", id, res.Identity, err)
	}
	data, _ := os.ReadFile(filepath.Join(seed.facts, "default.json"))
	f := &witness.Facts{}
	if err := json.Unmarshal(data, f); err != nil {
		t.Fatal(err)
	}
	rows, refused := beansOf(t, res.Binary)
	if refused != "" {
		t.Fatalf("the reference configuration was refused: %s", refused)
	}
	c := &WiringCase{}
	CompareBeans(c, res.State.Analysis.Ix, res.State.Model, res.Wiring, f, rows)
	why := map[string]string{}
	for _, d := range c.Differences {
		why[d.Name] = d.Why
	}
	// The operation left on Java needs a controller the Go wiring does
	// not build: a difference the old check, which intersected with the
	// wiring's names, could not see.
	if !strings.Contains(why["environmentController"], "not in the Go wiring") {
		t.Errorf("environmentController: %q (differences %v)", why["environmentController"], why)
	}
	for _, name := range []string{"greetingController", "greetingService", "exclaim"} {
		if _, differs := why[name]; differs {
			t.Errorf("%s differs: %s", name, why[name])
		}
	}
	if c.Equal == 0 || c.Spring <= c.Equal {
		t.Errorf("counts: %+v", c)
	}
	// The condition's derived key outside the values the assertion holds
	// for: refused, naming the key (finding F-g15-without-keys).
	if _, refused := beansOf(t, res.Binary, "--seed.quiet=true"); !strings.Contains(refused, "seed.quiet") || !strings.Contains(refused, "allowed: (unset)") {
		t.Errorf("--seed.quiet=true: %q", refused)
	}
}

// An assertion that is not honoured answers nothing anywhere (finding
// F-asserted-from-ignores-fingerprint): the wiring check's in-process
// evaluation answers a condition only from the build's honoured
// assertions, never from the decisions file or the witness, and a
// voided assertion stops the build that the check runs.
func TestT9UnhonouredAssertionAnswersNothing(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	m, _ := manifest(t, seed.jar, strings.Replace(decisionsFile(""), seed.conditionFP, "0"+seed.conditionFP[1:], 1))
	_, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) || questionByID(qe.Questions, "condition:seed.config.ExclaimCondition").Voided == nil {
		t.Fatalf("a voided assertion did not stop the build: %v", err)
	}
	m, _ = manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	env, err := config.Load(&config.Args{Dir: t.TempDir(), Classpath: fstest.MapFS{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, refused := InProcessBeans(res, env, nil); refused != "" {
		t.Fatalf("with the assertion honoured: %s", refused)
	}
	res.Asserted = map[string]bool{}
	if _, refused := InProcessBeans(res, env, nil); !strings.Contains(refused, "ExclaimCondition") {
		t.Errorf("without the honoured assertion the condition was answered: %q", refused)
	}
}

// seedVariant is one gradle variant of the seeded application, built
// and witnessed once per test binary.
type seedVariant struct {
	once       sync.Once
	err        error
	jar, facts string
}

var bootstrapSeed, independentSeed, backgroundSeed seedVariant

// build builds the variant's jar and records its witness facts under
// the seeded application's directory.
func (v *seedVariant) build(t fatalT, variant string) {
	t.Helper()
	v.once.Do(func() {
		fixtureBuildMu.Lock()
		defer fixtureBuildMu.Unlock()
		v.err = func() error {
			home, err := java21()
			if err != nil {
				return err
			}
			src, _ := filepath.Abs(filepath.Join("testdata", "seedapp"))
			out := filepath.Join(seed.dir, "build-"+variant)
			if _, err := gradletest.Run(home, "-q", "-p", src, "bootJar", "-PseedBuildDir="+out, "-Pvariant="+variant,
				"--project-cache-dir", filepath.Join(seed.dir, "gradle-project-"+variant)); err != nil {
				return fmt.Errorf("gradle %s: %v", variant, err)
			}
			v.jar = filepath.Join(out, "libs", "seedapp-1.0.jar")
			facts, err := witness.Boot(context.Background(), &witness.Args{Jar: v.jar, WorkDir: filepath.Join(seed.dir, "witness-"+variant), AppArgs: []string{testServerAddress, "--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
			if err != nil {
				return err
			}
			v.facts = filepath.Join(seed.dir, "facts-"+variant)
			os.MkdirAll(v.facts, 0o755)
			data, _ := json.MarshalIndent(facts, "", " ")
			return os.WriteFile(filepath.Join(v.facts, "default.json"), data, 0o644)
		}()
	})
	if v.err != nil {
		t.Fatal(v.err)
	}
}

// TestT9BootstrapChangesAreQuestions: what changes the environment
// before the context refreshes, with no bean candidate to show it, is a
// question (second review, finding 1; DECISIONS.md G28). The bootstrap
// variant's main sets a default property and a configuration class of
// its own adds a @PropertySource; the build asks about each, and about
// each property source the witness saw that the build's environment
// lacks.
func TestT9BootstrapChangesAreQuestions(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	bootstrapSeed.build(t, "bootstrap")
	m, _ := manifest(t, bootstrapSeed.jar, decisionsFile(""))
	m.Facts = bootstrapSeed.facts
	_, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("the bootstrap variant asked nothing: %v", err)
	}
	for _, id := range []string{
		"participant:main:org.springframework.boot.SpringApplication.setDefaultProperties",
		"participant:property-source-annotation:seed.boot.ExtraProperties",
		"participant:property-source:class path resource [seed-extra.properties]",
		"participant:property-source:defaultProperties",
	} {
		if questionByID(qe.Questions, id) == nil {
			var ids []string
			for _, q := range qe.Questions {
				ids = append(ids, q.ID)
			}
			t.Errorf("no question %s among %v", id, ids)
		}
	}
}

// The wiring check starts the binary as the witness started Spring:
// the configuration's own environment, not the caller's (second review,
// finding 3). With SEED_QUIET=true in the caller's environment, the
// reference configuration is still compared, not refused; a variant
// booted with --seed.quiet=true is refused by both the binary and the
// build's region (no failure); a reference configuration the binary
// refused would fail the check.
func TestT8WiringCheckStartsTheBinaryAsTheWitness(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	m, dir := manifest(t, seed.jar, decisionsFile(""))
	res, err := Build(m, &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(seed.facts, "default.json")
	data, _ := os.ReadFile(ref)
	f := &witness.Facts{}
	json.Unmarshal(data, f)
	f.Config, f.Args = "quiet", []string{"--seed.quiet=true", testServerAddress, "--server.port=0"}
	quiet, _ := json.Marshal(f)
	quietPath := filepath.Join(dir, "quiet.json")
	os.WriteFile(quietPath, quiet, 0o644)
	t.Setenv("SEED_QUIET", "true")
	cases, failed, err := CheckWiring(&CheckWiringArgs{Result: res, Manifest: m, Facts: []string{ref, quietPath}, Bin: res.Binary})
	if err != nil {
		t.Fatal(err)
	}
	if cases[0].Verdict == "refused-reference" || cases[0].Refused != "" {
		t.Errorf("the caller's SEED_QUIET reached the binary: %+v", cases[0])
	}
	if cases[1].Verdict != "refused" {
		t.Errorf("--seed.quiet=true: %+v", cases[1])
	}
	if strings.Contains(failed, "quiet.json") {
		t.Errorf("a refusal the region expects failed the check: %s", failed)
	}
}

// TestT9ConditionAffectsOnlyTheOperationsThatReachIt: a condition is
// attributed to the operations whose own wiring reaches a bean it
// governs (second review, finding 7). The independent variant adds GET
// /status, whose controller depends on a component of its own and
// nothing ExclaimCondition governs; the condition's question lists GET
// /greeting alone, and a decision on it voids nothing of GET /status.
func TestT9ConditionAffectsOnlyTheOperationsThatReachIt(t *testing.T) {
	t.Parallel()
	seedApp(t)
	independentSeed.build(t, "independent")
	m, _ := manifest(t, independentSeed.jar, "")
	m.Facts = independentSeed.facts
	root, _ := filepath.Abs(filepath.Join("testdata", "seedapp", "src", "independent", "java"))
	m.SourceRoots = append(m.SourceRoots, root)
	_, err := Build(m, &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("want open questions, got %v", err)
	}
	q := questionByID(qe.Questions, "condition:seed.config.ExclaimCondition")
	if q == nil {
		t.Fatal("no question for ExclaimCondition")
	}
	if fmt.Sprint(q.Affects) != "[GET /greeting]" {
		t.Errorf("the condition is attributed to %v, want [GET /greeting] only", q.Affects)
	}
	if questionByID(qe.Questions, "op:GET /status") != nil {
		t.Errorf("GET /status, which reaches nothing unmodelled, was asked about")
	}
}

// TestT9ReplacementQuestionCarriesTheWitness: the question about a bean
// replacement observes what the replacement must reproduce, the
// witnessed concrete class and factory under each reference
// configuration (second review, finding 9). The review asked about the
// JPA transaction manager of petclinic; this asks about the seeded
// application's own factory method SeedConfig#exclaim, and about
// SeedConfig#period, which the witness saw not registered.
func TestT9ReplacementQuestionCarriesTheWitness(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	extra := `  - id: bean:seed/config/SeedConfig#exclaim
    kind: replacement
    fingerprint: x
    answer: {go: "nil", go_type: "any"}
    by: build_test
    reason: probe
  - id: bean:seed/config/SeedConfig#period
    kind: replacement
    fingerprint: x
    answer: {go: "nil", go_type: "any"}
    by: build_test
    reason: probe
`
	m, _ := manifest(t, seed.jar, decisionsFile(extra))
	_, err := Build(m, &Options{Version: "test", NoCheck: true, Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("want open questions, got %v", err)
	}
	for id, want := range map[string][]string{
		"bean:seed/config/SeedConfig#exclaim": {`"concrete_type":"seed.config.Punctuation"`, `"factory_bean":"seedConfig"`, `"factory_method":"exclaim"`, `"declared_type":"seed.config.Punctuation"`},
		"bean:seed/config/SeedConfig#period":  {`"default":"not registered by this source"`},
	} {
		q := questionByID(qe.Questions, id)
		if q == nil {
			t.Errorf("no question %s", id)
			continue
		}
		obs, _ := json.Marshal(q.Observed)
		for _, w := range want {
			if !strings.Contains(string(obs), w) {
				t.Errorf("%s: the observation lacks %s: %s", id, w, obs)
			}
		}
	}
}

// TestT9BackgroundBeanMakesTheExecutorAliasAQuestion: Boot's
// bootstrapExecutor alias is modelled only while no application method
// declares a bean initialised in the background (G25's judgement list,
// second review). The background variant declares one, and the alias
// post-processor becomes a question naming it.
func TestT9BackgroundBeanMakesTheExecutorAliasAQuestion(t *testing.T) {
	t.Parallel()
	seedApp(t)
	fingerprints(t)
	backgroundSeed.build(t, "background")
	m, _ := manifest(t, backgroundSeed.jar, decisionsFile(""))
	m.Facts = backgroundSeed.facts
	_, err := Build(m, &Options{Version: "test", WiringOnly: true, Provisional: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("the background variant asked nothing: %v", err)
	}
	const id = "participant:org.springframework.boot.autoconfigure.task.TaskExecutorConfigurations$BootstrapExecutorConfiguration#bootstrapExecutorAliasPostProcessor"
	q := questionByID(qe.Questions, id)
	if q == nil {
		var ids []string
		for _, q := range qe.Questions {
			ids = append(ids, q.ID)
		}
		t.Fatalf("no question %s among %v", id, ids)
	}
	obs, _ := json.Marshal(q.Observed)
	if !strings.Contains(string(obs), "seed.background.BackgroundConfig.warmCache has @Bean(bootstrap = BACKGROUND)") {
		t.Errorf("the question does not name the background bean: %s", obs)
	}
}

// TestT9AdvisedWiringMakesClassProxyingAQuestion: a processor modelled
// unless_advised is asked about once a converted operation goes through
// an advised method's proxy, and only in that round (G25's judgement
// list: Boot's forceAutoProxyCreatorToUseClassProxying).
func TestT9AdvisedWiringMakesClassProxyingAQuestion(t *testing.T) {
	t.Parallel()
	seedApp(t)
	m, _ := manifest(t, seed.jar, "")
	st, err := MakePlan(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	const source = "org/springframework/boot/autoconfigure/aop/AopAutoConfiguration$ClassProxyingConfiguration#forceAutoProxyCreatorToUseClassProxying"
	shared := &activeParticipant{Participant: Participant{Class: "org/springframework/beans/factory/config/BeanFactoryPostProcessor", Kind: "processor", Bean: "forceAutoProxyCreatorToUseClassProxying", Source: source, Modelled: true, Why: "covered", unlessAdvised: true}, activeIn: []string{"default"}}
	args := func() *convertArgs {
		return &convertArgs{universe: &spring.Universe{}, refs: []*referenceEnv{{facts: &witness.Facts{Beans: map[string]witness.Bean{}}}}, later: map[string]*LaterBlocker{}, participants: []*activeParticipant{shared}}
	}
	id := "participant:" + strings.ReplaceAll(source, "/", ".")
	plain := map[string]*opWork{"GET /greeting": {}}
	st.Resolver = decisions.NewResolver(&decisions.File{}, "")
	st.participantQuestions(args(), plain, []string{"GET /greeting"})
	if len(st.Resolver.Open) != 0 {
		t.Fatalf("asked with no advised method: %+v", st.Resolver.Open)
	}
	advised := map[string]*opWork{"GET /greeting": {advised: []gen.AdvisedMethod{{Key: "seed/service/GreetingService.greet(Ljava/lang/String;)Ljava/lang/String;"}}}}
	st.Resolver = decisions.NewResolver(&decisions.File{}, "")
	st.participantQuestions(args(), advised, []string{"GET /greeting"})
	if len(st.Resolver.Open) != 1 || st.Resolver.Open[0].ID != id || !strings.Contains(fmt.Sprint(st.Resolver.Open[0].Observed), "goes through the proxy of seed.service.GreetingService.greet") {
		t.Fatalf("not asked with an advised method: %+v", st.Resolver.Open)
	}
	if !shared.Modelled {
		t.Error("the round with an advised method changed the shared participant")
	}
}
