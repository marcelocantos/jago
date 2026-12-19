// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/cut"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// TestOracleTemporalReplay is 🎯T42's replay and the check 🎯T40 asked
// the oracle for. GET /start is served by the generated binary behind
// jago hybrid, both task queues are cut to Go, and the history is
// compared with the JVM's. Seeded one-line differences in the Go
// worker are each caught on the workflow channel and then reverted.
func TestOracleTemporalReplay(t *testing.T) {
	if os.Getenv("JAGO_TEMPORAL_E2E") == "" {
		t.Skip("set JAGO_TEMPORAL_E2E=1 (cv -d oracle-temporal)")
	}
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	root := moduleRoot(t)
	dir := t.TempDir()
	if os.Getenv("JAGO_TEMPORAL_E2E_KEEP") != "" {
		dir = filepath.Join(scratchDir(), "jago-oracle-temporal")
		os.RemoveAll(dir)
		os.MkdirAll(dir, 0o755)
		t.Logf("keeping %s", dir)
	}
	src := filepath.Join(root, "rt", "temporal", "testdata", "service")
	gradle := child.Test(t, "gradle", "-q", "--offline", "--no-daemon", "-p", src, "bootJar", "printClasspath",
		"-PfixtureBuildDir="+filepath.Join(dir, "build"), "--project-cache-dir", filepath.Join(dir, "gradle-project"))
	gradle.Env = append(os.Environ(), "JAVA_HOME="+home)
	if out, err := gradle.CombinedOutput(); err != nil {
		t.Fatalf("gradle: %v\n%s", err, out)
	}
	jar := filepath.Join(dir, "build", "libs", "service.jar")
	os.Setenv("JAGO_JAVA_HOME", home)
	ctx := context.Background()
	wsrv, err := temporaltest.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := witness.Boot(ctx, &witness.Args{Jar: jar, WorkDir: filepath.Join(dir, "witness"),
		AppArgs: []string{testServerAddress, "--server.port=0", "--spring.temporal.connection.target=" + wsrv.Target}, Config: "default", Timeout: 3 * time.Minute})
	wsrv.Stop()
	if err != nil {
		t.Fatal(err)
	}
	factsDir := filepath.Join(dir, "facts")
	os.MkdirAll(factsDir, 0o755)
	data, _ := json.MarshalIndent(facts, "", " ")
	if err := os.WriteFile(filepath.Join(factsDir, "default.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "jago")
	os.MkdirAll(work, 0o755)
	yaml := fmt.Sprintf(`name: service
jar: %s
source_roots: [%s]
classpath_file: %s
release: "21"
external_code: [none]
reference_configs:
  - name: default
    args: [--server.address=127.0.0.1, --server.port=0, --spring.temporal.connection.target=%s]
decisions: decisions.yaml
output: out
go_module: example.com/service
facts: %s
`, jar, filepath.Join(src, "src", "main", "java"), filepath.Join(dir, "build", "classpath.txt"), wsrv.Target, factsDir)
	os.WriteFile(filepath.Join(work, "jago.yaml"), []byte(yaml), 0o644)
	os.WriteFile(filepath.Join(work, "decisions.yaml"), []byte("schema: 1\ndecisions: []\n"), 0o644)
	m, err := LoadManifest(filepath.Join(work, "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := Build(m, &Options{Version: "test", Provisional: true})
	if err != nil {
		t.Fatal(err)
	}

	oracle := filepath.Join(dir, "jago-oracle")
	buildOracle := child.Test(t, "go", "build", "-o", oracle, "./oracle/cmd/jago-oracle")
	buildOracle.Dir = root
	buildOracle.Env = append(os.Environ(), "GOWORK=off")
	if out, err := buildOracle.CombinedOutput(); err != nil {
		t.Fatalf("jago-oracle: %v\n%s", err, out)
	}

	suite := filepath.Join(root, "oracle", "fixture", "temporal", "suite.yaml")
	jvm := filepath.Join(root, "oracle", "fixture", "temporal", "stand-jvm.yaml")
	hybrid := filepath.Join(dir, "stand-hybrid.yaml")
	stand, err := hybridStand(home, jar, res.Binary, filepath.Join(dir, "cut"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hybrid, []byte(stand), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "JAVA_HOME="+home, "JAGO_TEMPORAL_FIXTURE_JAR="+jar, "JAGO_TEMPORAL_BIN="+res.Binary, "GOWORK=off")
	run := func(args ...string) (string, error) {
		t.Helper()
		cmd := child.Test(t, oracle, args...)
		cmd.Dir = root
		cmd.Env = env
		var buf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &buf, &buf
		err := cmd.Run()
		return buf.String(), err
	}
	ref := filepath.Join(dir, "ref")
	if out, err := run("record", "--suite", suite, "--stand", jvm, "--out", ref); err != nil {
		t.Fatalf("record: %v\n%s", err, out)
	}
	if out, err := run("noise", "--suite", suite, "--stand", jvm, "--ref", ref, "--out", filepath.Join(ref, "noise.json"), "--controls", "1"); err != nil {
		t.Fatalf("noise: %v\n%s", err, out)
	}
	report := filepath.Join(dir, "report.json")
	rec := filepath.Join(dir, "hybrid")
	out, err := run("replay", "--suite", suite, "--stand", hybrid, "--ref", ref, "--noise", filepath.Join(ref, "noise.json"),
		"--report", report, "--recording", rec, "--repeat=false")
	if err != nil {
		t.Fatalf("replay: %v\n%s", err, out)
	}
	assertPass(t, report)
	body, err := os.ReadFile(filepath.Join(rec, "cases", "start.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"PublicGreeting", "activityId", "startToCloseTimeout", "retryPolicy", "fixture-activities"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("hybrid recording has no %s", want)
		}
	}
	log, err := os.ReadFile(filepath.Join(rec, "logs", "start.alongside-0.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "fixture-activities") || !strings.Contains(string(log), cutLine) {
		t.Errorf("the JVM did not log the cut of the activity queue:\n%s", tailText(string(log), 40))
	}
	rep := readTemporalReport(t, report)
	joined := strings.Join(rep.Cases[0].Lenient, "\n")
	for _, want := range []string{"sdkMetadata", "sticky", "pid@host"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the report does not list %s as not compared:\n%s", want, joined)
		}
	}

	type seedCase struct {
		name, event, field string
		patch              func(gen, act string) string
	}
	seeds := []seedCase{
		{"activity-id", "EVENT_TYPE_ACTIVITY_TASK_SCHEDULED", "activityId", func(gen, act string) string {
			return replaceOnce(filepath.Join(gen, "rt", "temporal", "workflow.go"), "ActivityID:          s.state.randomUUID(),", `ActivityID:          "1",`)
		}},
		{"identity", "EVENT_TYPE_WORKFLOW_EXECUTION_STARTED", "identity", func(gen, act string) string {
			return replaceOnce(filepath.Join(gen, "rt", "temporal", "client.go"), "Identity:         JavaIdentity(),", `Identity:         "not-a-worker",`)
		}},
		{"retry", "EVENT_TYPE_ACTIVITY_TASK_SCHEDULED", "maximumAttempts", func(gen, act string) string {
			return replaceOnce(filepath.Join(gen, "rt", "temporal", "workflow.go"),
				"if o.Retry != nil {\n\t\tao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: o.Retry.MaximumAttempts}\n\t}",
				"ao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: 2}")
		}},
		{"start-to-close", "EVENT_TYPE_ACTIVITY_TASK_SCHEDULED", "startToCloseTimeout", func(gen, act string) string {
			return replaceOnce(filepath.Join(gen, "rt", "temporal", "workflow.go"),
				"StartToCloseTimeout: o.StartToClose,",
				"StartToCloseTimeout: 9 * time.Second,")
		}},
		{"task-queue-kind", "EVENT_TYPE_WORKFLOW_EXECUTION_STARTED", "taskQueue.kind", func(gen, act string) string {
			// Server 1.33.0 records NORMAL whether the start request
			// sent NORMAL or left the kind unset, so removing
			// javaTaskQueue is not a history difference. STICKY is.
			return replaceOnce(filepath.Join(gen, "rt", "temporal", "client.go"),
				"r.TaskQueue = javaTaskQueue(r.TaskQueue)",
				"r.TaskQueue = javaTaskQueue(r.TaskQueue); r.TaskQueue.Kind = enumspb.TASK_QUEUE_KIND_STICKY")
		}},
		{"error-type", "EVENT_TYPE_ACTIVITY_TASK_FAILED", "applicationFailureInfo", func(gen, act string) string {
			if why := replaceOnce(filepath.Join(gen, "rt", "temporal", "workflow.go"),
				"if o.Retry != nil {\n\t\tao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: o.Retry.MaximumAttempts}\n\t}",
				"ao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: 1}"); why != "" {
				return why
			}
			return patchActivityPanic(act)
		}},
		{"error-message", "EVENT_TYPE_ACTIVITY_TASK_FAILED", "failure.message", func(gen, act string) string {
			if why := replaceOnce(filepath.Join(gen, "rt", "temporal", "workflow.go"),
				"if o.Retry != nil {\n\t\tao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: o.Retry.MaximumAttempts}\n\t}",
				"ao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: 1}"); why != "" {
				return why
			}
			return patchActivityPanicMsg(act, "seeded-message")
		}},
	}
	var wg sync.WaitGroup
	errc := make(chan string, len(seeds))
	for _, s := range seeds {
		s := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			gen := filepath.Join(dir, "seed-"+s.name+"-src")
			if err := copyDir(res.Dir, gen); err != nil {
				errc <- s.name + ": " + err.Error()
				return
			}
			bin := filepath.Join(dir, "seed-"+s.name+"-bin")
			act := filepath.Join(gen, "app", "jago_temporal.go")
			if why := s.patch(gen, act); why != "" {
				errc <- s.name + ": " + why
				return
			}
			cmd := child.Test(t, "go", "build", "-trimpath", "-buildvcs=false", "-tags", cut.ProbeTags, "-o", bin, ".")
			cmd.Dir = gen
			cmd.Env = reproducibleEnv()
			if out, err := cmd.CombinedOutput(); err != nil {
				errc <- fmt.Sprintf("%s rebuild: %v\n%s", s.name, err, out)
				return
			}
			st, err := hybridStand(home, jar, bin, filepath.Join(dir, "cut-"+s.name))
			if err != nil {
				errc <- s.name + ": " + err.Error()
				return
			}
			stand := filepath.Join(dir, "stand-"+s.name+".yaml")
			if err := os.WriteFile(stand, []byte(st), 0o644); err != nil {
				errc <- s.name + ": " + err.Error()
				return
			}
			srep := filepath.Join(dir, "seed-"+s.name+".json")
			srec := filepath.Join(dir, "seed-"+s.name)
			out, err := run("replay", "--suite", suite, "--stand", stand, "--ref", ref, "--noise", filepath.Join(ref, "noise.json"),
				"--report", srep, "--recording", srec, "--repeat=false")
			if err == nil {
				errc <- "seed " + s.name + " was not caught\n" + out
				return
			}
			rep, rerr := loadReport(srep)
			if rerr != nil {
				errc <- s.name + ": " + rerr.Error() + "\n" + out
				return
			}
			if !seedNamed(rep, s.event, s.field) {
				errc <- fmt.Sprintf("seed %s: no workflow difference names event %s and field %s (exit %v)\n%s", s.name, s.event, s.field, err, out)
				return
			}
			t.Logf("seed %s caught on %s %s", s.name, s.event, s.field)
		}()
	}
	wg.Wait()
	close(errc)
	for msg := range errc {
		t.Error(msg)
	}
}

func seedNamed(rep temporalOracleReport, event, field string) bool {
	if len(rep.Cases) == 0 {
		return false
	}
	for _, d := range rep.Cases[0].Differences {
		text := d.Note + " " + d.Path
		slash := strings.ReplaceAll(field, ".", "/")
		if d.Channel == "workflow" && strings.Contains(text, event) && (strings.Contains(text, field) || strings.Contains(text, slash)) {
			return true
		}
	}
	return false
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, info.Mode())
	})
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(dir, "..", ".."))
}

func hybridStand(home, jar, bin, cutDir string) (string, error) {
	launch, err := cut.Launch(bin, jar, cutDir)
	if err != nil {
		return "", err
	}
	java := append([]string{filepath.Join(home, "bin", "java"),
		"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US", "-Dfile.encoding=UTF-8"}, launch...)
	java = append(java, "--server.address=127.0.0.1", "--server.port=0",
		"--spring.temporal.connection.target=${TEMPORAL_TARGET}",
		"--spring.temporal.namespace=${TEMPORAL_NAMESPACE}")
	goArgs := []string{bin, "--server.address=127.0.0.1", "--server.port=${HTTP_PORT}",
		"--spring.temporal.connection.target=${TEMPORAL_TARGET}",
		"--spring.temporal.namespace=${TEMPORAL_NAMESPACE}"}
	var b strings.Builder
	b.WriteString("name: hybrid\ncommand:\n")
	for _, a := range goArgs {
		b.WriteString("  - " + strconv.Quote(a) + "\n")
	}
	b.WriteString("env:\n  JAGO_USER_TIMEZONE: UTC\n  JAGO_USER_LANGUAGE: en\n  JAGO_USER_COUNTRY: US\n")
	b.WriteString("identity:\n  - " + strconv.Quote(bin) + "\n  - --jago.identity\n")
	b.WriteString("ready:\n  http: /jago-ready\n  timeout: 120s\nstop:\n  timeout: 20s\nalongside:\n  - readyLog: " + strconv.Quote(cutLine) + "\n    readyTimeout: 120s\n    command:\n")
	for _, a := range java {
		b.WriteString("      - " + strconv.Quote(a) + "\n")
	}
	return b.String(), nil
}

func replaceOnce(path, old, new string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	if !strings.Contains(string(b), old) {
		return "patch text not found in " + path
	}
	return writeErr(os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644))
}

func patchActivityPanic(path string) string {
	return patchActivityPanicMsg(path, "seeded")
}

func patchActivityPanicMsg(path, msg string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	const start = "return temporal.Invoke(ctx, w, func(th *java.Thread) string {\n"
	i := strings.Index(string(b), start)
	if i < 0 {
		return "activity invoke not found in " + path
	}
	rest := string(b)[i+len(start):]
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 || !strings.Contains(rest[:nl], "return ") {
		return "activity return not found"
	}
	indent := rest[:strings.Index(rest[:nl], "return")]
	// The return stays, so its bean is still used; the panic is what runs.
	patched := string(b)[:i+len(start)] + indent + "if true { panic(java.New1((*java.IllegalStateException).InitM, \"" + msg + "\")) }\n" + rest
	return writeErr(os.WriteFile(path, []byte(patched), 0o644))
}

func writeErr(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

type temporalOracleReport struct {
	Result string `json:"result"`
	Cases  []struct {
		Result      string   `json:"result"`
		Error       string   `json:"error"`
		Lenient     []string `json:"lenient"`
		Differences []struct {
			Channel string `json:"channel"`
			Path    string `json:"path"`
			Note    string `json:"note"`
		} `json:"differences"`
	} `json:"cases"`
}

func readTemporalReport(t *testing.T, path string) temporalOracleReport {
	t.Helper()
	rep, err := loadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func loadReport(path string) (temporalOracleReport, error) {
	var rep temporalOracleReport
	data, err := os.ReadFile(path)
	if err != nil {
		return rep, err
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return rep, err
	}
	return rep, nil
}

func assertPass(t *testing.T, path string) {
	t.Helper()
	rep := readTemporalReport(t, path)
	if rep.Result != "pass" {
		t.Fatalf("report %s: %+v", path, rep)
	}
}

func tailText(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
