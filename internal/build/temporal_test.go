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

	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// TestGeneratedTemporalClientMatchesJVM is 🎯T38's end-to-end proof, and
// the converter side of 🎯T42's replay: jago build converts GET /start of
// rt/temporal's fixture service as a client operation (the workflow and
// activity stay on Java), and the generated binary, serving GET /start on
// a fresh Temporal dev server with the fixture's own JVM service as the
// worker, answers with the JVM's body and leaves the history the JVM
// leaves when it serves GET /start itself. Two JVM runs decide the noise.
// It needs a JDK 21 and Docker; JAGO_TEMPORAL_E2E=1 opts in
// (`cv -d temporal-test` sets it), because it builds the fixture, boots
// the witness and compiles the output.
func TestGeneratedTemporalClientMatchesJVM(t *testing.T) {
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
	// The workflow and the activity do not close (the worker side is not
	// modelled, 🎯T39 and 🎯T40): they are questions, kept on Java.
	_, err = Build(manifest("schema: 1\ndecisions: []\n"), &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	var keep []string
	if errors.As(err, &qe) {
		var unexpected []string
		for _, q := range qe.Questions {
			if !strings.Contains(q.ID, "temporal ") {
				obs, _ := json.Marshal(q.Observed)
				unexpected = append(unexpected, q.ID+": "+string(obs))
				continue
			}
			keep = append(keep, fmt.Sprintf("  - id: %q\n    kind: keep-on-java\n    fingerprint: %s\n    by: temporal_test\n    reason: the Temporal worker side is not modelled yet\n", q.ID, q.Fingerprint))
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
	if err != nil || !strings.Contains(string(stub), `"PublicFlow"`) {
		t.Fatalf("no workflow stub for PublicFlow in the output: %v\n%s", err, stub)
	}

	// Three cases, each on its own fresh server, in parallel: the JVM
	// serving GET /start twice (reference and control), and the generated
	// binary serving it with the JVM service as the worker.
	type outcome struct {
		body    string
		history temporaltest.Run
		logs    string
		err     error
	}
	runs := []struct {
		name string
		goes bool
	}{{"JVM reference", false}, {"JVM control", false}, {"generated Go", true}}
	out := make([]outcome, len(runs))
	var wg sync.WaitGroup
	for i, r := range runs {
		wg.Go(func() {
			out[i].body, out[i].history, out[i].logs, out[i].err = startCase(home, jar, res.Binary, r.goes)
		})
	}
	wg.Wait()
	for i, r := range runs {
		if out[i].err != nil {
			t.Fatalf("%s: %v\n%s", r.name, out[i].err, out[i].logs)
		}
	}
	if out[0].body != "hello e2e" || out[2].body != out[0].body {
		t.Fatalf("GET /start bodies: JVM %q, generated Go %q\n%s", out[0].body, out[2].body, out[2].logs)
	}
	if os.Getenv("JAGO_TEMPORAL_E2E_KEEP") != "" {
		for i, r := range runs {
			data, _ := json.MarshalIndent(out[i].history.Events, "", " ")
			os.WriteFile(filepath.Join(dir, strings.ReplaceAll(r.name, " ", "-")+".history.json"), data, 0o644)
		}
	}
	cmp := temporaltest.Compare(out[0].history, out[1].history, out[2].history)
	for _, d := range cmp.Diffs {
		t.Error(d)
	}
	t.Logf("GET /start from the generated binary: body %q; history %d events, %d fields compared exactly, %d noise", out[2].body, cmp.Events, cmp.Compared, len(cmp.Noise))
}

const e2eWorkflowID = "e2e-flow"

// startCase runs one case on a fresh dev server: the fixture's JVM
// service (the worker, and the server of GET /start unless goes), and,
// when goes, the generated binary serving GET /start. It returns the
// body, the history of the workflow GET /start started, and the logs.
func startCase(home, jar, bin string, goes bool) (string, temporaltest.Run, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	srv, err := temporaltest.Start(ctx)
	if err != nil {
		return "", temporaltest.Run{}, "", err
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
	java := exec.CommandContext(ctx, filepath.Join(home, "bin", "java"), "-jar", jar)
	port, err := run("java", java)
	defer stop(java)
	if err != nil {
		return "", temporaltest.Run{}, logs.String(), err
	}
	if goes {
		g := exec.CommandContext(ctx, bin)
		g.Dir = os.TempDir()
		port, err = run("go", g)
		defer stop(g)
		if err != nil {
			return "", temporaltest.Run{}, logs.String(), err
		}
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/start?id=%s&value=e2e", port, e2eWorkflowID))
	if err != nil {
		return "", temporaltest.Run{}, logs.String(), err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", temporaltest.Run{}, logs.String(), fmt.Errorf("GET /start: %d %s", resp.StatusCode, body)
	}
	history, err := srv.History(ctx, "default", e2eWorkflowID)
	return string(body), history, logs.String(), err
}

func pickPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
