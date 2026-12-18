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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/cut"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// TestGeneratedTemporalServiceMatchesJVM is 🎯T38's, 🎯T40's and
// 🎯T39's end-to-end proof, and the converter side of 🎯T42's replay:
// jago build converts GET /start of rt/temporal's fixture service as a
// client operation, the PublicGreeting activity as a Go activity worker
// and the PublicFlow workflow as a Go workflow worker. Deployed as jago
// hybrid deploys it, on a fresh Temporal dev server, the generated
// binary serves GET /start and runs the workflow and the activity, and
// the JVM service, cut by internal/cut's TemporalCut, polls neither
// task queue. The body and the history are the JVM's own, two JVM runs
// deciding the noise, and the history shows the binary's process took
// every task. A seeded run without the cut, so that both processes
// serve the queues, must fail those checks. The binary then replays
// both JVM histories (--jago.temporal-replay), and fails one whose
// activity type was changed.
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
	// Every operation converts: GET /start as a client operation, the
	// PublicGreeting activity (🎯T40) and the PublicFlow workflow
	// (🎯T39), whose closure the determinism profile admits. A question
	// is a failure.
	res, err := Build(manifest("schema: 1\ndecisions: []\n"), &Options{Version: "test", Provisional: true})
	var qe *QuestionsError
	if errors.As(err, &qe) {
		for _, q := range qe.Questions {
			obs, _ := json.Marshal(q.Observed)
			t.Errorf("%s: %s", q.ID, obs)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	gen, err := os.ReadFile(filepath.Join(res.Dir, "app", "jago_temporal.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`RegisterWorkflow("PublicFlow"`, `RegisterActivity("PublicGreeting"`, `__temporalActivityStub`, `__temporalStub`} {
		if !strings.Contains(string(gen), want) {
			t.Fatalf("the output's jago_temporal.go has no %s:\n%s", want, gen)
		}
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
	// The positive control: on the JVM alone, the checks below flag
	// every task, so they are not blind.
	if f := ranOnGo(ref); len(f) < 3 {
		t.Errorf("JVM reference: the go-only check flags %d of its tasks, want every workflow and activity task:\n%s", len(f), strings.Join(f, "\n"))
	}
	if f := ranOnGo(hybrid); len(f) != 0 {
		t.Errorf("hybrid: the binary's workers did not run the workflow and the activity alone:\n%s\n%s", strings.Join(f, "\n"), hybrid.logs)
	}
	if f := ranOnGo(out[3]); len(f) == 0 {
		t.Errorf("seed: without the cut both processes serve the queues, and nothing noticed")
	} else {
		t.Logf("seed without the cut caught: %s", f[0])
	}

	// FlowImpl logs its workflow id and task queue (Workflow.getInfo)
	// through Workflow.getLogger, replay-aware: once per execution, by
	// the JVM alone and by the binary in the hybrid.
	logged := func(logs, process string) int {
		n := 0
		for _, l := range strings.Split(logs, "\n") {
			if strings.HasPrefix(l, process+": ") && strings.Contains(l, "PublicFlow "+e2eWorkflowID+" on fixture") {
				n++
			}
		}
		return n
	}
	if j, g := logged(ref.logs, "java"), logged(hybrid.logs, "go"); j != 1 || g != 1 {
		t.Errorf("FlowImpl's log line: the JVM alone logged it %d times, the hybrid's binary %d; want once each\n%s", j, g, hybrid.logs)
	}

	// Replay (🎯T39): the binary's converted PublicFlow replays both
	// histories the JVM recorded, and fails a history whose activity
	// type differs from the one the workflow schedules.
	replay := func(name string, events []map[string]any) (string, error) {
		data, err := json.Marshal(map[string]any{"events": events})
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, name+".replay.json")
		if err := os.WriteFile(f, data, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(res.Binary, "--jago.temporal-replay", f).CombinedOutput()
		return string(out), err
	}
	for i, r := range runs[:2] {
		if out, err := replay(fmt.Sprintf("jvm%d", i), out[i].history.Events); err != nil {
			t.Errorf("%s: the binary's PublicFlow does not replay the JVM's history: %v\n%s", r.name, err, out)
		}
	}
	var changed []map[string]any
	if err := remarshal(ref.history.Events, &changed); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range changed {
		if attrs, ok := ev["activityTaskScheduledEventAttributes"].(map[string]any); ok {
			attrs["activityType"] = map[string]any{"name": "ChangedGreeting"}
			n++
		}
	}
	if n == 0 {
		t.Fatal("the JVM's history schedules no activity, so the replay seed would change nothing")
	}
	if out, err := replay("changed", changed); err == nil {
		t.Errorf("seed: a history whose activity type differs replays on the binary's PublicFlow")
	} else {
		t.Logf("seed with a changed activity type caught: %s", strings.TrimSpace(out))
	}
	t.Logf("hybrid GET /start: body %q; history %d events, %d fields compared exactly, %d noise", hybrid.body, cmp.Events, cmp.Compared, len(cmp.Noise))
}

func remarshal(from, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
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

// cutLine is the line internal/cut's TemporalCut logs for each task
// queue it keeps the starter from polling.
const cutLine = "runs in the Go binary; the Java service does not poll it"

// e2eQueues are the fixture's task queues, all served by the binary.
var e2eQueues = []string{"fixture", "fixture-activities"}

// ranOnGo lists why a case's workflow and activity did not run on the
// binary's workers alone: the JVM did not log the cut of each queue, or
// a workflow or activity task was taken by a process other than the
// binary.
func ranOnGo(o e2eOutcome) []string {
	var why []string
	for _, q := range e2eQueues {
		if !strings.Contains(o.logs, "Temporal task queue "+q+" "+cutLine) {
			why = append(why, fmt.Sprintf("the JVM did not log the cut of task queue %s", q))
		}
	}
	for _, ev := range o.history.Events {
		var id, kind string
		if attrs, ok := ev["activityTaskStartedEventAttributes"].(map[string]any); ok {
			id, _ = attrs["identity"].(string)
			kind = "activity"
		} else if attrs, ok := ev["workflowTaskStartedEventAttributes"].(map[string]any); ok {
			id, _ = attrs["identity"].(string)
			kind = "workflow"
		} else {
			continue
		}
		if pid, _, _ := strings.Cut(id, "@"); o.goPid == 0 || pid != fmt.Sprint(o.goPid) {
			why = append(why, fmt.Sprintf("a %s task was started by %s, not the binary (pid %d)", kind, id, o.goPid))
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
	// The host's zone and locale are pinned on both sides, as the other
	// recorders pin them: a comparison must not vary with the machine.
	launch = append([]string{"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US", "-Dfile.encoding=UTF-8"}, launch...)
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
		g.Env = append(os.Environ(), "JAGO_USER_TIMEZONE=UTC", "JAGO_USER_LANGUAGE=en", "JAGO_USER_COUNTRY=US")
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
