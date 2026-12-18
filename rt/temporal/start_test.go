// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"bufio"
	"context"
	stdjson "encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	sdktemporal "go.temporal.io/sdk/temporal"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The class path of the public Temporal 1.38 fixture
// (cmd/jago/testdata/try-starters/README.md): the same variable the
// jago try tests read.
const classpathVar = "JAGO_TEMPORAL_FIXTURE_CLASSPATH"

// TestStartFromGoMatchesJVM is the runtime half of GET /start: the
// fixture's client call made from Go, against the fixture's Java worker
// on a fresh Temporal dev server (temporaltest.Image), records the same
// history as the same call made from the JVM. Two JVM runs decide what
// is noise (values that differ between identical runs); every other
// field of every event must be equal, payload bytes included. Then each
// seeded fault in the runtime's start request (a retry policy, a run
// timeout, a workflow task timeout, a lost workflow id, another task
// queue) must make the comparison fail, naming the field or the run.
func TestStartFromGoMatchesJVM(t *testing.T) {
	cp := fixtureClasspath(t)
	type run struct {
		result  string
		history temporaltest.Run
		err     error
	}
	seeds := []struct {
		name string
		fn   func(o *WorkflowOptions) client.StartWorkflowOptions
	}{
		{"retry policy", func(o *WorkflowOptions) client.StartWorkflowOptions {
			return client.StartWorkflowOptions{ID: o.WorkflowID, TaskQueue: o.TaskQueue, RetryPolicy: &sdktemporal.RetryPolicy{MaximumAttempts: 3}}
		}},
		{"run timeout", func(o *WorkflowOptions) client.StartWorkflowOptions {
			return client.StartWorkflowOptions{ID: o.WorkflowID, TaskQueue: o.TaskQueue, WorkflowRunTimeout: time.Hour}
		}},
		{"workflow task timeout", func(o *WorkflowOptions) client.StartWorkflowOptions {
			return client.StartWorkflowOptions{ID: o.WorkflowID, TaskQueue: o.TaskQueue, WorkflowTaskTimeout: 20 * time.Second}
		}},
		{"lost workflow id", func(o *WorkflowOptions) client.StartWorkflowOptions {
			return client.StartWorkflowOptions{TaskQueue: o.TaskQueue}
		}},
		{"another task queue", func(o *WorkflowOptions) client.StartWorkflowOptions {
			return client.StartWorkflowOptions{ID: o.WorkflowID, TaskQueue: o.TaskQueue + "-other"}
		}},
	}
	runs := make([]run, 3+len(seeds))
	var wg sync.WaitGroup
	for i := range runs {
		var start func(ctx context.Context, target string) (string, error)
		bound := 5 * time.Second
		switch {
		case i < 2:
			start, bound = javaStart(cp), 20*time.Second
		case i == 2:
			start = goStart(nil)
		default:
			start = goStart(seeds[i-3].fn)
		}
		wg.Go(func() { runs[i].result, runs[i].history, runs[i].err = recordStart(cp, bound, start) })
	}
	wg.Wait()
	ref1, ref2, cand := runs[0], runs[1], runs[2]
	for name, r := range map[string]run{"JVM reference": ref1, "JVM control": ref2, "Go candidate": cand} {
		if r.err != nil {
			t.Fatalf("%s: %v", name, r.err)
		}
	}
	if ref1.result != `hello sample` || cand.result != ref1.result {
		t.Fatalf("results: JVM %q, Go %q", ref1.result, cand.result)
	}
	cmp := temporaltest.Compare(ref1.history, ref2.history, cand.history)
	for _, d := range cmp.Diffs {
		t.Error(d)
	}
	t.Logf("%d events, %d fields compared exactly, %d noise: %s", cmp.Events, cmp.Compared, len(cmp.Noise), strings.Join(cmp.Noise, " "))
	for i, seed := range seeds {
		r := runs[3+i]
		seeded := temporaltest.Compare(ref1.history, ref2.history, r.history)
		switch {
		case len(seeded.Diffs) > 0:
			t.Logf("seed %q caught: %s (run error: %v)", seed.name, seeded.Diffs[0], r.err)
		case r.err != nil:
			t.Logf("seed %q caught: the run failed: %v", seed.name, r.err)
		case r.result != ref1.result:
			t.Logf("seed %q caught: result %q", seed.name, r.result)
		default:
			t.Errorf("seed %q not caught: the history and result match the JVM's", seed.name)
		}
	}
}

func fixtureClasspath(t *testing.T) string {
	t.Helper()
	// The dev servers are Docker containers, which the default gate
	// does not assume: cv -d temporal-test opts in, as kafka-test does
	// for its brokers.
	if os.Getenv("JAGO_TEMPORAL_E2E") == "" {
		t.Skip("set JAGO_TEMPORAL_E2E=1 (cv -d temporal-test): the Temporal dev server runs in Docker")
	}
	file := os.Getenv(classpathVar)
	if file == "" {
		t.Skipf("set %s to the public Temporal starter class path file", classpathVar)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// jvm is a recorder process (testdata/recorder) that runs until its
// standard input closes.
type jvm struct {
	cmd   *child.Cmd
	stdin io.WriteCloser
	lines *bufio.Scanner
}

// pinnedJVM pins the JVM's process defaults to what the Go runtime
// answers when JAGO_USER_TIMEZONE and JAGO_USER_LANGUAGE are unset.
var pinnedJVM = []string{"-Duser.timezone=UTC", "-Duser.language=en", "-Duser.country=US", "-Dfile.encoding=UTF-8"}

func startJVM(cp string, args ...string) (*jvm, error) {
	dir, err := filepath.Abs("testdata/recorder")
	if err != nil {
		return nil, err
	}
	java := "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		java = filepath.Join(home, "bin", "java")
	}
	// The host's zone and locale are pinned, as the other recorders'
	// are: the Go side answers UTC and en (rt/java's DefaultZone and
	// defaultLocale), and a recording must not vary with the machine.
	cmd := child.Command(java, append(append(append([]string{}, pinnedJVM...), "-cp", cp, "Recorder.java"), args...)...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &jvm{cmd: cmd, stdin: stdin, lines: bufio.NewScanner(stdout)}, nil
}

// await returns the rest of the first line that starts with prefix.
func (j *jvm) await(prefix string) (string, error) {
	for j.lines.Scan() {
		if line := j.lines.Text(); strings.HasPrefix(line, prefix) {
			// Keep reading: a JVM whose log fills the pipe stops.
			go func() {
				for j.lines.Scan() {
				}
			}()
			return strings.TrimPrefix(line, prefix), nil
		}
	}
	return "", fmt.Errorf("%v ended before printing %q", j.cmd.Args[4:], prefix)
}

func (j *jvm) stop() {
	j.stdin.Close()
	done := make(chan struct{})
	go func() { j.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		j.cmd.Kill()
		<-done
	}
}

const workflowID = "fixture-flow"

// recordStart runs one case on fresh dependencies: a dev server, the
// Java worker, then start's client call; it returns the call's result and
// the workflow's history as protojson objects.
func recordStart(cp string, bound time.Duration, start func(ctx context.Context, target string) (string, error)) (string, temporaltest.Run, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := temporaltest.Start(ctx)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer server.Stop()
	worker, err := startJVM(cp, "worker", server.Target)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer worker.stop()
	if _, err := worker.await("WORKER ready"); err != nil {
		return "", temporaltest.Run{}, err
	}
	// A seeded fault may start a workflow no worker polls for. A Go call
	// takes 0.2 to 0.35 s here and a JVM one 1.6 to 1.9 s with its JVM's
	// start (measured 18 Dec 2026); the bound is over ten times that, and
	// the history is read even when the call fails, so a stuck run is
	// named by the field that sent it astray.
	callCtx, callCancel := context.WithTimeout(ctx, bound)
	defer callCancel()
	result, callErr := start(callCtx, server.Target)
	history, err := server.History(ctx, "default", workflowID)
	if callErr != nil {
		return "", history, fmt.Errorf("%w (history: %v)", callErr, err)
	}
	return result, history, err
}

func javaStart(cp string) func(ctx context.Context, target string) (string, error) {
	return func(ctx context.Context, target string) (string, error) {
		j, err := startJVM(cp, "start", target, workflowID, "sample")
		if err != nil {
			return "", err
		}
		defer j.stop()
		out, err := j.await("RESULT ")
		if err != nil {
			return "", err
		}
		var s string
		err = stdjson.Unmarshal([]byte(out), &s)
		return s, err
	}
}

// goStart is what the generated GET /start does: the starter's client,
// the builder's options, and the stub's call. seed, when set, replaces the
// runtime's mapping of the options onto the start request.
func goStart(seed func(o *WorkflowOptions) client.StartWorkflowOptions) func(ctx context.Context, target string) (string, error) {
	return func(ctx context.Context, target string) (string, error) {
		c, err := Dial(ctx, &ClientOptions{Target: target, JDK: webjava.JDK()})
		if err != nil {
			return "", err
		}
		defer c.Close()
		opts := NewWorkflowOptionsBuilder().SetTaskQueue("fixture").SetWorkflowID(workflowID).Build()
		if seed != nil {
			c.start = seed
		}
		var result string
		err = c.ExecuteWorkflow(ctx, opts, "PublicFlow", &result, "sample")
		return result, err
	}
}
