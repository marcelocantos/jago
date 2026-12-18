// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/cut"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// TestGeneratedTemporalServiceMatchesJVM is 🎯T38's and 🎯T40's
// end-to-end proof, and the converter side of 🎯T42's replay: jago build
// converts GET /start of rt/temporal's fixture service as a client
// operation and the PublicGreeting activity, alone on its task queue, as
// a Go worker (the workflow stays on Java). Deployed as jago hybrid
// deploys it, on a fresh Temporal dev server, the generated binary
// serves GET /start and runs the activity, and the JVM service, cut by
// internal/cut's TemporalCut, runs the workflow and registers the
// activity bean on no task queue. The body and the history are the
// JVM's own, two JVM runs deciding the noise, and the history shows the
// binary's process ran the activity. A seeded run without the cut, so
// that both processes serve the activity's queue, must fail those
// checks.
// It needs a JDK 21 and Docker; JAGO_TEMPORAL_E2E=1 opts in
// (`cv -d temporal-test` sets it), because it builds the fixture, boots
// the witness and compiles the output.
func TestGeneratedTemporalServiceMatchesJVM(t *testing.T) {
	if os.Getenv("JAGO_TEMPORAL_E2E") == "" {
		t.Skip("set JAGO_TEMPORAL_E2E=1 (cv -d temporal-test)")
	}
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(scratchDir(), "jago-temporal-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("JAGO_TEMPORAL_E2E_KEEP") != "" {
		t.Logf("keeping %s", dir)
	} else {
		t.Cleanup(func() { os.RemoveAll(dir) })
	}
	src, _ := filepath.Abs(filepath.Join("..", "..", "rt", "temporal", "testdata", "service"))
	gradle := exec.Command("gradle", "-q", "--offline", "--no-daemon", "-p", src, "bootJar", "printClasspath",
		"-PfixtureBuildDir="+filepath.Join(dir, "build"), "--project-cache-dir", filepath.Join(dir, "gradle-project"))
	gradle.Env = append(os.Environ(), "JAVA_HOME="+home)
	if out, err := gradle.CombinedOutput(); err != nil {
		t.Fatalf("gradle: %v\n%s", err, out)
	}
	jar := filepath.Join(dir, "build", "libs", "service.jar")
	os.Setenv("JAGO_JAVA_HOME", home)
	ctx := context.Background()
	// The witness boots the service, whose starter starts its workers,
	// against a server of its own; the reference configuration is the
	// witness's arguments, so it names that server's (stopped) address.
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
	manifest := func(decisions string) *Manifest {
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
		os.WriteFile(filepath.Join(work, "decisions.yaml"), []byte(decisions), 0o644)
		m, err := LoadManifest(filepath.Join(work, "jago.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	// The workflow does not close (workflows are not modelled, 🎯T39):
	// it is a question, kept on Java. The activity converts (🎯T40).
	_, err = Build(manifest("schema: 1\ndecisions: []\n"), &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	var keep []string
	if errors.As(err, &qe) {
		var unexpected []string
		for _, q := range qe.Questions {
			if !strings.Contains(q.ID, "temporal workflow ") {
				obs, _ := json.Marshal(q.Observed)
				unexpected = append(unexpected, q.ID+": "+string(obs))
				continue
			}
			keep = append(keep, fmt.Sprintf("  - id: %q\n    kind: keep-on-java\n    fingerprint: %s\n    by: temporal_test\n    reason: Temporal workflows are not modelled yet\n", q.ID, q.Fingerprint))
		}
		if len(unexpected) > 0 {
			t.Fatalf("questions beyond the worker side's:\n%s", strings.Join(unexpected, "\n"))
		}
	} else if err != nil {
		t.Fatal(err)
	}
	res, err := Build(manifest("schema: 1\ndecisions:\n"+strings.Join(keep, "")), &Options{Version: "test", Provisional: true})
	if errors.As(err, &qe) {
		for _, q := range qe.Questions {
			obs, _ := json.Marshal(q.Observed)
			t.Errorf("%s: %s", q.ID, obs)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	stub, err := os.ReadFile(filepath.Join(res.Dir, "app", "jago_temporal.go"))
	if err != nil || !strings.Contains(string(stub), `"PublicFlow"`) || !strings.Contains(string(stub), `RegisterActivity("PublicGreeting"`) {
		t.Fatalf("no workflow stub for PublicFlow or activity worker for PublicGreeting in the output: %v\n%s", err, stub)
	}

	// Each case on its own fresh server, in parallel: the JVM alone twice
	// (reference and control), the hybrid e2eDeployment, and the seeded one.
	runs := []struct {
		name string
		mode e2eDeployment
	}{{"JVM reference", e2eJVM}, {"JVM control", e2eJVM}, {"hybrid", e2eHybrid}, {"hybrid without the cut (seeded)", e2eHybridUncut}}
	out := make([]e2eOutcome, len(runs))
	var wg sync.WaitGroup
	for i, r := range runs {
		wg.Go(func() {
			out[i] = startCase(home, jar, res.Binary, r.mode, filepath.Join(dir, fmt.Sprintf("case%d", i)))
		})
	}
	wg.Wait()
	for i, r := range runs {
		if out[i].err != nil {
			t.Fatalf("%s: %v\n%s", r.name, out[i].err, out[i].logs)
		}
	}
	if os.Getenv("JAGO_TEMPORAL_E2E_KEEP") != "" {
		for i, r := range runs {
			data, _ := json.MarshalIndent(out[i].history.Events, "", " ")
			os.WriteFile(filepath.Join(dir, strings.ReplaceAll(r.name, " ", "-")+".history.json"), data, 0o644)
		}
	}
	ref, hybrid := out[0], out[2]
	if ref.body != "hello e2e" || hybrid.body != ref.body {
		t.Fatalf("GET /start bodies: JVM %q, hybrid %q\n%s", ref.body, hybrid.body, hybrid.logs)
	}
	cmp := temporaltest.Compare(out[0].history, out[1].history, hybrid.history)
	for _, d := range cmp.Diffs {
		t.Error(d)
	}
	// The positive control: the JVM alone shows the starter registering
	// the activity, so the log check below is not blind.
	if !slices.ContainsFunc(ranOnGo(ref), func(f string) bool { return strings.Contains(f, "registered it") }) {
		t.Errorf("JVM reference: the log does not show the starter registering the activity (%q), so the hybrid check would be blind", starterRegisters)
	}
	if f := ranOnGo(hybrid); len(f) != 0 {
		t.Errorf("hybrid: the binary's worker did not run the activity alone:\n%s\n%s", strings.Join(f, "\n"), hybrid.logs)
	}
	if f := ranOnGo(out[3]); len(f) == 0 {
		t.Errorf("seed: without the cut both processes serve the activity's queue, and nothing noticed")
	} else {
		t.Logf("seed without the cut caught: %s", f[0])
	}
	t.Logf("hybrid GET /start: body %q; history %d events, %d fields compared exactly, %d noise", hybrid.body, cmp.Events, cmp.Compared, len(cmp.Noise))
}

// e2eDeployment is how a case runs the fixture service.
type e2eDeployment int

const (
	// e2eJVM: the JVM service serves GET /start and runs everything.
	e2eJVM e2eDeployment = iota
	// e2eHybrid: the binary serves GET /start and runs the activity;
	// the JVM, started with internal/cut's arguments for what the
	// binary's probe reports, runs the workflow.
	e2eHybrid
	// e2eHybridUncut is e2eHybrid with the JVM started whole: the seed.
	e2eHybridUncut
)

type e2eOutcome struct {
	body           string
	history        temporaltest.Run
	logs           string
	goPid, javaPid int
	err            error
}

// starterRegisters is the line the starter logs as it registers an
// auto-discovered activity bean on a worker (WorkersTemplate, 1.38.0).
const starterRegisters = "Registering auto-discovered activity bean"

// ranOnGo lists why a case's activity did not run on the binary's worker
// alone: the JVM's starter registered the activity bean, or the
// activity's task was taken by a process other than the binary.
func ranOnGo(o e2eOutcome) []string {
	var why []string
	if strings.Contains(o.logs, "java: ") && strings.Contains(o.logs, starterRegisters) {
		why = append(why, "the JVM's starter registered it ("+starterRegisters+")")
	}
	for _, ev := range o.history.Events {
		attrs, ok := ev["activityTaskStartedEventAttributes"].(map[string]any)
		if !ok {
			continue
		}
		id, _ := attrs["identity"].(string)
		if pid, _, _ := strings.Cut(id, "@"); o.goPid == 0 || pid != fmt.Sprint(o.goPid) {
			why = append(why, fmt.Sprintf("the activity task was started by %s, not the binary (pid %d)", id, o.goPid))
		}
	}
	return why
}

const e2eWorkflowID = "e2e-flow"

// startCase runs one case on a fresh dev server, deployed as mode says.
// It returns GET /start's body, the history of the workflow it started,
// both processes' logs and pids. work is the case's own directory.
func startCase(home, jar, bin string, mode e2eDeployment, work string) (o e2eOutcome) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	srv, err := temporaltest.Start(ctx)
	if err != nil {
		o.err = err
		return o
	}
	defer srv.Stop()
	var logs strings.Builder
	var mu sync.Mutex
	run := func(name string, cmd *exec.Cmd) (int, error) {
		port, err := pickPort()
		if err != nil {
			return 0, err
		}
		cmd.Args = append(cmd.Args, testServerAddress, fmt.Sprintf("--server.port=%d", port), "--spring.temporal.connection.target="+srv.Target)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return 0, err
		}
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			return 0, err
		}
		go func() {
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				mu.Lock()
				logs.WriteString(name + ": " + sc.Text() + "\n")
				mu.Unlock()
			}
		}()
		// Up when any request is answered: 404 for a path no one maps.
		for ctx.Err() == nil {
			if resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/jago-ready", port)); err == nil {
				resp.Body.Close()
				return port, nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return 0, fmt.Errorf("%s did not answer HTTP on port %d", name, port)
	}
	stop := func(cmd *exec.Cmd) {
		cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			cmd.Process.Kill()
			<-done
		}
	}
	defer func() { o.logs = logs.String() }()
	// jago hybrid.s start of the Java service (cmd/jago/hybrid.go): what
	// the binary.s probe reports is cut.
	launch := []string{"-jar", jar}
	if mode == e2eHybrid {
		var err error
		if launch, err = cut.Launch(bin, jar, work); err != nil {
			o.err = err
			return o
		}
	}
	java := exec.CommandContext(ctx, filepath.Join(home, "bin", "java"), launch...)
	port, err := run("java", java)
	defer stop(java)
	if err != nil {
		o.err = err
		return o
	}
	o.javaPid = java.Process.Pid
	if mode != e2eJVM {
		g := exec.CommandContext(ctx, bin)
		g.Dir = os.TempDir()
		port, err = run("go", g)
		defer stop(g)
		if err != nil {
			o.err = err
			return o
		}
		o.goPid = g.Process.Pid
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/start?id=%s&value=e2e", port, e2eWorkflowID))
	if err != nil {
		o.err = err
		return o
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		o.err = fmt.Errorf("GET /start: %d %s", resp.StatusCode, body)
		return o
	}
	o.body = string(body)
	o.history, o.err = srv.History(ctx, "default", e2eWorkflowID)
	return o
}

func pickPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
