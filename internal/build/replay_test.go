// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/web"
)

// TestSeedVerifiedReplay is the seed conversion the owner can run:
// record the JVM, generate Go, serve GET /greeting from Go and GET /env
// from Java, and replay against that build's identity. A changed
// greeting body must fail the replay. The assertion that lets greeting
// convert is honoured from the oracle report, not by -provisional.
//
// Floor, from what the work does, not from a usual runtime: the shared
// seed build (Gradle and one witness boot), two tool compiles, two
// generated-module compiles, and four service boots (reference, one
// noise control, the passing replay, the changed-response replay).
// No Docker. The changed-response replay is the check this test exists
// to keep.
func TestSeedVerifiedReplay(t *testing.T) {
	seedApp(t)
	fingerprints(t)
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	root := moduleRoot()
	if root == "" {
		t.Fatal("the converter sources are not beside this test")
	}
	work := t.TempDir()
	jagoBin := filepath.Join(work, "jago")
	oracleBin := filepath.Join(work, "jago-oracle")
	buildTool := func(out, pkg string) error {
		cmd := exec.Command("go", "build", "-o", out, pkg)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off")
		data, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("go build %s: %v\n%s", pkg, err, data)
		}
		return nil
	}
	errc := make(chan error, 2)
	go func() { errc <- buildTool(jagoBin, "./cmd/jago") }()
	go func() { errc <- buildTool(oracleBin, "./oracle/cmd/jago-oracle") }()
	for i := 0; i < 2; i++ {
		if err := <-errc; err != nil {
			t.Fatal(err)
		}
	}

	m, dir := manifest(t, seed.jar, decisionsFile(""))
	t0 := time.Now()
	provisional, err := Build(m, &Options{Version: "0.1.0-dev", Provisional: true})
	if err != nil {
		t.Fatalf("provisional build: %v", err)
	}
	t.Logf("provisional build %s in %s", provisional.Identity, time.Since(t0).Round(time.Second))
	lanes := map[string]string{}
	for _, op := range provisional.State.Plan.Operations {
		lanes[op.Name] = op.Lane
	}
	if lanes["GET /greeting"] != "go" || lanes["GET /env"] != "java" {
		t.Fatalf("lanes: %v", lanes)
	}

	suitePath := filepath.Join(work, "suite.yaml")
	jvmStand := filepath.Join(work, "stand-jvm.yaml")
	goStand := filepath.Join(work, "stand-go.yaml")
	mutStand := filepath.Join(work, "stand-mutant.yaml")
	mustWrite(t, suitePath, []byte(seedSuiteYAML))
	mustWrite(t, jvmStand, []byte(fmt.Sprintf(`name: seed-jvm
command:
  - %s
  - -jar
  - %s
  - --server.port=${HTTP_PORT}
  - --server.address=127.0.0.1
ready:
  http: /greeting
  status: [200]
  timeout: 180s
stop:
  timeout: 20s
`, filepath.Join(home, "bin", "java"), seed.jar)))
	writeGoStand(t, goStand, jagoBin, provisional.Binary, seed.jar, home)

	ref := filepath.Join(work, "ref")
	if code, out := runOracle(t, oracleBin, "record", "--suite", suitePath, "--stand", jvmStand, "--out", ref); code != 0 {
		failOracle(t, "record", code, out)
	}
	noise := filepath.Join(work, "noise.json")
	if code, out := runOracle(t, oracleBin, "noise", "--suite", suitePath, "--stand", jvmStand, "--ref", ref, "--out", noise, "--controls", "1"); code != 0 {
		failOracle(t, "noise", code, out)
	}
	report1 := filepath.Join(work, "report-provisional.json")
	code, out := runOracle(t, oracleBin, "replay", "--suite", suitePath, "--stand", goStand, "--ref", ref, "--noise", noise, "--report", report1, "--repeat=false")
	if code != 0 {
		failOracle(t, "provisional replay", code, out)
	}
	rep1 := readReport(t, report1)
	if rep1.Result != "pass" || rep1.CandidateIdentity != provisional.Identity {
		t.Fatalf("provisional replay result %s identity %s, build %s\n%s", rep1.Result, rep1.CandidateIdentity, provisional.Identity, out)
	}

	// The report covers this build. Evidence is not part of the identity,
	// so the rebuild without -provisional is the same build.
	raw, err := os.ReadFile(report1)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if err := os.WriteFile(filepath.Join(dir, "report.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	dec := strings.Replace(decisionsFile(""), "    reason: the witness saw the bean exclaim registered\n",
		fmt.Sprintf("    reason: the witness saw the bean exclaim registered\n    evidence: {oracle_report: report.json, report_sha256: %s, reviewer: %q, build_identity: %q}\n", hex.EncodeToString(sum[:]), "seed-reviewer", provisional.Identity), 1)
	if err := os.WriteFile(filepath.Join(dir, "decisions.yaml"), []byte(dec), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err = LoadManifest(filepath.Join(dir, "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t0 = time.Now()
	final, err := Build(m, &Options{Version: "0.1.0-dev"})
	if err != nil {
		t.Fatalf("build without -provisional: %v", err)
	}
	t.Logf("accepted build %s in %s", final.Identity, time.Since(t0).Round(time.Second))
	if final.Identity != provisional.Identity {
		t.Fatalf("evidence changed the identity: provisional %s final %s", provisional.Identity, final.Identity)
	}
	if len(final.State.Plan.Decisions.Provisional) != 0 {
		t.Fatalf("provisional decisions: %v", final.State.Plan.Decisions.Provisional)
	}
	region, err := os.ReadFile(filepath.Join(dir, "out", "REGION.md"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(region, []byte("PROVISIONAL")) {
		t.Fatal("REGION.md still says the build is provisional")
	}

	writeGoStand(t, goStand, jagoBin, final.Binary, seed.jar, home)
	report2 := filepath.Join(work, "report-accepted.json")
	rec2 := report2 + ".recording"
	code, out = runOracle(t, oracleBin, "replay", "--suite", suitePath, "--stand", goStand, "--ref", ref, "--noise", noise, "--report", report2, "--recording", rec2, "--repeat=false")
	if code != 0 {
		failOracle(t, "accepted replay", code, out)
	}
	rep2 := readReport(t, report2)
	if rep2.Result != "pass" || rep2.Passed != 2 || rep2.Failed != 0 || rep2.Errors != 0 || rep2.CandidateIdentity != final.Identity {
		t.Fatalf("accepted replay %+v\n%s", rep2, out)
	}
	assertHandlerMark(t, rec2)

	// The check written for the failure: the same build, with the
	// greeting body changed on the way out, must not pass.
	mutant := filepath.Join(work, "mutant")
	mutSrc := filepath.Join(work, "mutant-src")
	if err := os.MkdirAll(mutSrc, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(mutSrc, "go.mod"), []byte("module mutant\n\ngo 1.27.4\n"))
	mustWrite(t, filepath.Join(mutSrc, "main.go"), []byte(mutantSource))
	cmd := exec.Command("go", "build", "-o", mutant, ".")
	cmd.Dir = mutSrc
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mutant: %v\n%s", err, data)
	}
	script := filepath.Join(work, "mutate.sh")
	mustWrite(t, script, []byte(fmt.Sprintf(`#!/bin/bash
set -euo pipefail
port=$1
up=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')
%s hybrid -go %s -jar %s -java %s -ready /greeting -timeout 180s -- --server.port="$up" &
exec %s "127.0.0.1:$port" "http://127.0.0.1:$up"
`, jagoBin, final.Binary, seed.jar, filepath.Join(home, "bin", "java"), mutant)))
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, mutStand, []byte(fmt.Sprintf(`name: seed-go-changed
command:
  - /usr/bin/env
  - -i
  - HOME=%s
  - TMPDIR=%s
  - PATH=/usr/bin:/bin:/usr/sbin
  - bash
  - %s
  - ${HTTP_PORT}
identity:
  - /usr/bin/env
  - -i
  - HOME=%s
  - TMPDIR=%s
  - PATH=/usr/bin:/bin:/usr/sbin
  - %s
  - --jago.identity
ready:
  http: /greeting
  status: [200]
  timeout: 180s
stop:
  timeout: 30s
`, os.Getenv("HOME"), os.TempDir(), script, os.Getenv("HOME"), os.TempDir(), final.Binary)))
	report3 := filepath.Join(work, "report-changed.json")
	code, out = runOracle(t, oracleBin, "replay", "--suite", suitePath, "--stand", mutStand, "--ref", ref, "--noise", noise, "--report", report3, "--repeat=false")
	if code == 2 {
		failOracle(t, "changed-response replay", code, out)
	}
	rep3 := readReport(t, report3)
	if rep3.Result != "fail" || rep3.Failed == 0 {
		t.Fatalf("a changed greeting passed: result %s failed %d\n%s", rep3.Result, rep3.Failed, out)
	}
	var greetingFailed bool
	for _, c := range rep3.Cases {
		if c.Case == "greeting" && c.Result == "fail" {
			greetingFailed = true
			body := false
			for _, d := range c.Differences {
				if d.Channel == "http" && strings.Contains(d.Path, "body") {
					body = true
				}
			}
			if !body {
				t.Errorf("greeting failed, but not on the response body: %+v", c.Differences)
			}
		}
		if c.Case == "env" && c.Result != "pass" {
			t.Errorf("GET /env changed too: %s %v", c.Result, c.Differences)
		}
	}
	if !greetingFailed {
		t.Fatalf("the greeting case did not fail\n%s", out)
	}
	t.Logf("changed greeting failed the replay; accepted identity %s", final.Identity)
}

const seedSuiteYAML = `name: seed
ignoreResponseHeaders: [X-Jago-Handler]
requestTimeout: 60s
cases:
  - name: greeting
    operation: GET /greeting
    steps:
      - request: {name: greet, method: GET, path: /greeting, expect: {status: 200}}
  - name: env
    operation: GET /env
    steps:
      - request: {name: env, method: GET, path: /env, expect: {status: 200}}
`

const mutantSource = `package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
)

func main() {
	up, err := url.Parse(os.Args[2])
	if err != nil {
		panic(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(up)
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.Request == nil || resp.Request.URL.Path != "/greeting" {
			return nil
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		body := []byte("{\"text\":\"Hello, world?\",\"length\":13}")
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.ContentLength = int64(len(body))
		resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
		resp.Header.Del("Transfer-Encoding")
		return nil
	}
	if err := http.ListenAndServe(os.Args[1], proxy); err != nil {
		panic(err)
	}
}
`

// writeGoStand starts the generated binary in front of the jar with a
// clean environment. The runtime refuses a property it does not know,
// and the process that runs the test carries many.
func writeGoStand(t *testing.T, path, jagoBin, binary, jar, javaHome string) {
	t.Helper()
	body := fmt.Sprintf(`name: seed-go
command:
  - /usr/bin/env
  - -i
  - HOME=%s
  - TMPDIR=%s
  - PATH=/usr/bin:/bin:/usr/sbin
  - %s
  - hybrid
  - -go
  - %s
  - -jar
  - %s
  - -java
  - %s
  - -ready
  - /greeting
  - -timeout
  - 180s
  - --
  - --server.port=${HTTP_PORT}
identity:
  - /usr/bin/env
  - -i
  - HOME=%s
  - TMPDIR=%s
  - PATH=/usr/bin:/bin:/usr/sbin
  - %s
  - --jago.identity
ready:
  http: /greeting
  status: [200]
  timeout: 180s
stop:
  timeout: 30s
`, os.Getenv("HOME"), os.TempDir(), jagoBin, binary, jar, filepath.Join(javaHome, "bin", "java"), os.Getenv("HOME"), os.TempDir(), binary)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func failOracle(t *testing.T, what string, code int, out string) {
	t.Helper()
	var extra strings.Builder
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		i := strings.Index(line, "log: ")
		if i < 0 {
			continue
		}
		p := line[i+len("log: "):]
		if j := strings.IndexAny(p, " ;\t"); j >= 0 {
			p = p[:j]
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		text := string(b)
		if len(text) > 4000 {
			text = text[len(text)-4000:]
		}
		fmt.Fprintf(&extra, "\n----- %s -----\n%s\n", p, text)
	}
	t.Fatalf("%s exited %d\n%s%s", what, code, out, extra.String())
}

func runOracle(t *testing.T, bin string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err == nil {
		return 0, buf.String()
	}
	ee, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatal(err)
	}
	return ee.ExitCode(), buf.String()
}

type seedReport struct {
	Result            string `json:"result"`
	Passed            int    `json:"passed"`
	Failed            int    `json:"failed"`
	Errors            int    `json:"errors"`
	CandidateIdentity string `json:"candidate_identity"`
	Cases             []struct {
		Case        string `json:"case"`
		Result      string `json:"result"`
		Differences []struct {
			Channel string `json:"channel"`
			Path    string `json:"path"`
		} `json:"differences"`
	} `json:"cases"`
}

func readReport(t *testing.T, path string) seedReport {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rep seedReport
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func assertHandlerMark(t *testing.T, recDir string) {
	t.Helper()
	type exchange struct {
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
	}
	type caseFile struct {
		HTTP []exchange `json:"http"`
	}
	read := func(name string) caseFile {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(recDir, "cases", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var c caseFile
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	greet := read("greeting")
	if len(greet.HTTP) != 1 || greet.HTTP[0].Headers[web.ServedByHeader] == "" {
		t.Fatalf("GET /greeting was not marked by the Go handler: %+v", greet.HTTP)
	}
	env := read("env")
	if len(env.HTTP) != 1 {
		t.Fatalf("GET /env recording: %+v", env.HTTP)
	}
	if env.HTTP[0].Headers[web.ServedByHeader] != "" {
		t.Fatalf("GET /env was served by Go (%s); it must come from Java", env.HTTP[0].Headers[web.ServedByHeader])
	}
}
