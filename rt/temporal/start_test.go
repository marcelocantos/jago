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
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The class path of the public Temporal 1.38 fixture
// (cmd/jago/testdata/try-starters/README.md): the same variable the
// jago try tests read.
const classpathVar = "JAGO_TEMPORAL_FIXTURE_CLASSPATH"

// TestStartFromGoMatchesJVM is the runtime half of GET /start: the
// fixture's client call made from Go, against the fixture's Java worker
// on a fresh 127.0.0.1 server, records the same history as the same call
// made from the JVM. Two JVM runs decide what is noise (values that
// differ between identical runs); every other field of every event must
// be equal, payload bytes included.
func TestStartFromGoMatchesJVM(t *testing.T) {
	cp := fixtureClasspath(t)
	type run struct {
		result  string
		history []map[string]any
		err     error
	}
	var ref1, ref2, cand run
	var wg sync.WaitGroup
	for _, r := range []struct {
		out   *run
		start func(ctx context.Context, target string) (string, error)
	}{
		{&ref1, javaStart(cp)},
		{&ref2, javaStart(cp)},
		{&cand, goStart},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.out.result, r.out.history, r.out.err = recordStart(cp, r.start)
		}()
	}
	wg.Wait()
	for name, r := range map[string]run{"JVM reference": ref1, "JVM control": ref2, "Go candidate": cand} {
		if r.err != nil {
			t.Fatalf("%s: %v", name, r.err)
		}
	}
	if ref1.result != `hello sample` || cand.result != ref1.result {
		t.Fatalf("results: JVM %q, Go %q", ref1.result, cand.result)
	}
	a, b, c := flatten(ref1.history), flatten(ref2.history), flatten(cand.history)
	for _, h := range []map[string]string{a, b, c} {
		identitySized(h)
	}
	if keys(a) != keys(b) {
		t.Fatalf("two JVM runs differ in structure:\n%s\n%s", keys(a), keys(b))
	}
	noise := map[string]bool{}
	for k, v := range a {
		if b[k] != v {
			noise[k] = true
		}
	}
	for _, k := range sortedKeys(a) {
		if _, ok := c[k]; !ok {
			t.Errorf("%s: JVM %s, absent from Go", k, a[k])
		}
	}
	for _, k := range sortedKeys(c) {
		if _, ok := a[k]; !ok {
			t.Errorf("%s: Go %s, absent from the JVM", k, c[k])
		}
	}
	compared := 0
	for _, k := range sortedKeys(a) {
		if noise[k] {
			continue
		}
		compared++
		if c[k] != a[k] {
			t.Errorf("%s: JVM %s, Go %s", k, a[k], c[k])
		}
	}
	// Noise keeps its form: an identity is pid@host on both sides.
	identity := regexp.MustCompile(`^"[0-9]+@[^@"]+"$`)
	for k := range noise {
		if strings.HasSuffix(k, ".identity") && (!identity.MatchString(a[k]) || !identity.MatchString(c[k])) {
			t.Errorf("%s: identity form differs: JVM %s, Go %s", k, a[k], c[k])
		}
	}
	t.Logf("%d events, %d fields compared exactly, %d noise: %s", len(ref1.history), compared, len(noise), strings.Join(sortedKeys(noise), " "))
}

func fixtureClasspath(t *testing.T) string {
	t.Helper()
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
	cmd   *exec.Cmd
	stdin io.WriteCloser
	lines *bufio.Scanner
}

func startJVM(cp string, args ...string) (*jvm, error) {
	dir, err := filepath.Abs("testdata/recorder")
	if err != nil {
		return nil, err
	}
	java := "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		java = filepath.Join(home, "bin", "java")
	}
	cmd := exec.Command(java, append([]string{"-cp", cp, "Recorder.java"}, args...)...)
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
		j.cmd.Process.Kill()
		<-done
	}
}

const workflowID = "fixture-flow"

// recordStart runs one case on fresh dependencies: a server, the Java
// worker, then start's client call; it returns the call's result and
// the workflow's history as protojson objects.
func recordStart(cp string, start func(ctx context.Context, target string) (string, error)) (string, []map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := startJVM(cp, "serve")
	if err != nil {
		return "", nil, err
	}
	defer server.stop()
	target, err := server.await("TEMPORAL ")
	if err != nil {
		return "", nil, err
	}
	worker, err := startJVM(cp, "worker", target)
	if err != nil {
		return "", nil, err
	}
	defer worker.stop()
	if _, err := worker.await("WORKER ready"); err != nil {
		return "", nil, err
	}
	result, err := start(ctx, target)
	if err != nil {
		return "", nil, err
	}
	// The history is read with the stock Go client: it is the observer,
	// not the implementation under test.
	reader, err := client.DialContext(ctx, client.Options{HostPort: target})
	if err != nil {
		return "", nil, err
	}
	defer reader.Close()
	var events []map[string]any
	it := reader.GetWorkflowHistory(ctx, workflowID, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		ev, err := it.Next()
		if err != nil {
			return "", nil, err
		}
		raw, err := protojson.Marshal(ev)
		if err != nil {
			return "", nil, err
		}
		var m map[string]any
		if err := stdjson.Unmarshal(raw, &m); err != nil {
			return "", nil, err
		}
		events = append(events, m)
	}
	return result, events, nil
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
// the builder's options, and the stub's call.
func goStart(ctx context.Context, target string) (string, error) {
	c, err := Dial(ctx, &ClientOptions{Target: target, JDK: webjava.JDK()})
	if err != nil {
		return "", err
	}
	defer c.Close()
	opts := NewWorkflowOptionsBuilder().SetTaskQueue("fixture").SetWorkflowID(workflowID).Build()
	var result string
	err = c.ExecuteWorkflow(ctx, opts, "PublicFlow", &result, "sample")
	return result, err
}

// flatten maps each leaf of the events to its JSON text, keyed by
// event index, event type and path.
func flatten(events []map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				walk(path+"."+k, x)
			}
		case []any:
			for i, x := range v {
				walk(fmt.Sprintf("%s[%d]", path, i), x)
			}
		default:
			b, _ := stdjson.Marshal(v)
			out[path] = string(b)
		}
	}
	for i, ev := range events {
		walk(fmt.Sprintf("%d:%v", i, ev["eventType"]), ev)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keys(m map[string]string) string { return strings.Join(sortedKeys(m), " ") }

// identitySized makes each workflow task's historySizeBytes comparable:
// the size counts the identities in the events before it, and an
// identity's length follows its process id. The size less those
// lengths is what the implementation decided.
func identitySized(h map[string]string) {
	for k, v := range h {
		if !strings.HasSuffix(k, ".historySizeBytes") {
			continue
		}
		event := eventIndex(k)
		var size int
		fmt.Sscanf(strings.Trim(v, `"`), "%d", &size)
		for j, id := range h {
			if strings.HasSuffix(j, ".identity") && eventIndex(j) < event {
				size -= len(strings.Trim(id, `"`))
			}
		}
		h[k] = fmt.Sprintf("%q (less identities)", fmt.Sprint(size))
	}
}

func eventIndex(key string) int {
	var i int
	fmt.Sscanf(key, "%d:", &i)
	return i
}
