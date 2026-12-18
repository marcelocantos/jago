// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

func TestToolVersionReportsRevision(t *testing.T) {
	old, dirty := revision, revisionModified
	t.Cleanup(func() {
		revision, revisionModified = old, dirty
	})
	revision, revisionModified = "abcdef1234567890", false
	if got := toolVersion(); got != version+" abcdef1234567890" {
		t.Fatalf("version %q", got)
	}
	revisionModified = true
	if got := toolVersion(); !strings.HasSuffix(got, " dirty") {
		t.Fatalf("dirty tree: %q", got)
	}
}

func TestClosureSourceAndThinJarAreIncomplete(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := captureStdout(t, func() error { return runClosure([]string{dir}) })
	if err == nil {
		t.Fatal("source checkout exited 0")
	}
	if strings.TrimSpace(out) != "" || strings.Contains(out, "null") {
		t.Fatalf("stdout should be empty, not a null result: %q", out)
	}
	if !strings.Contains(err.Error(), "Incomplete analysis") || !strings.Contains(err.Error(), "source checkout") {
		t.Fatal(err)
	}
	if !strings.Contains(err.Error(), "mvn -DskipTests package") || !strings.Contains(err.Error(), "gradlew bootJar") {
		t.Fatal(err)
	}

	thin := filepath.Join(t.TempDir(), "thin.jar")
	if err := writeZip(thin, map[string]string{"com/example/A.class": "not-a-class"}); err != nil {
		t.Fatal(err)
	}
	out, err = captureStdout(t, func() error { return runClosure([]string{thin}) })
	if err == nil || strings.Contains(out, "null") || strings.TrimSpace(out) != "" {
		t.Fatalf("thin jar: err=%v stdout=%q", err, out)
	}
	if !strings.Contains(err.Error(), "thin jar") || !strings.Contains(err.Error(), "Incomplete analysis") {
		t.Fatal(err)
	}

	out, err = captureStdout(t, func() error { return runOps([]string{dir}) })
	if err == nil || strings.Contains(out, "null") {
		t.Fatalf("ops source: err=%v stdout=%q", err, out)
	}
}

func TestMalformedClassIsIncomplete(t *testing.T) {
	jar := filepath.Join(t.TempDir(), "app.jar")
	if err := writeZip(jar, map[string]string{"BOOT-INF/classes/com/example/A.class": "not-a-class"}); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep.Status != "incomplete" {
		t.Fatalf("malformed class: err=%v status=%s", err, rep.Status)
	}
	if rep.Totals.WouldConvert != 0 || strings.Contains(renderTry(rep), "would convert") {
		t.Fatalf("malformed class produced a conversion claim:\n%s", renderTry(rep))
	}
	if !strings.Contains(rep.Diagnostic, "A.class") && !strings.Contains(rep.Diagnostic, "not a Spring") {
		t.Fatal(rep.Diagnostic)
	}
	for _, run := range []func([]string) error{runOps, runClosure} {
		out, err := captureStdout(t, func() error { return run([]string{jar}) })
		if err == nil || out != "" || !strings.Contains(err.Error(), "jago try") {
			t.Errorf("malformed class in diagnostic command: err=%v stdout=%q", err, out)
		}
	}

}

func TestTrySourceDoesNotExecute(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	called := false
	old := execCommand
	execCommand = func(name string, args ...string) *child.Cmd {
		called = true
		return child.Command("true")
	}
	t.Cleanup(func() { execCommand = old })

	rep, err := assess(tryOptions{Path: dir})
	if err == nil || rep.Status != "incomplete" || rep.Build.Ran || rep.Network {
		t.Fatalf("err=%v report=%+v", err, rep)
	}
	if called {
		t.Fatal("default path started a process")
	}
	if _, err := os.Stat(filepath.Join(dir, "target")); !os.IsNotExist(err) {
		t.Fatal("default path wrote a build directory")
	}
	raw, _ := json.Marshal(rep)
	if bytes.Contains(raw, []byte(`"status":"complete"`)) {
		t.Fatal(string(raw))
	}
	if !bytes.Contains(raw, []byte(`"status":"incomplete"`)) || !bytes.Contains(raw, []byte(`"version":1`)) {
		t.Fatal(string(raw))
	}
}

func TestBuildFlagPreflightNamesWhatIsMissing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("JAVA_HOME", "")
	rep, err := assess(tryOptions{Path: dir, Build: true})
	if err == nil || rep.Build.Ran || rep.Network {
		t.Fatalf("err=%v ran=%v network=%v", err, rep.Build.Ran, rep.Network)
	}
	if rep.Status != "incomplete" {
		t.Fatal(rep.Status)
	}
	if !strings.Contains(rep.Diagnostic, "java") && !strings.Contains(rep.Diagnostic, "JDK") {
		t.Fatal(rep.Diagnostic)
	}
	if !strings.Contains(rep.Diagnostic, "Nothing from the project was run") {
		t.Fatal(rep.Diagnostic)
	}
}

func TestPetClinicInventory(t *testing.T) {
	jar := os.Getenv("JAGO_PETCLINIC_JAR")
	if jar == "" {
		jar = "/Volumes/Storage/worktrees/jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
	}
	if _, err := os.Stat(jar); err != nil {
		t.Skip(err)
	}
	called := false
	old := execCommand
	execCommand = func(name string, args ...string) *child.Cmd {
		called = true
		return child.Command("true")
	}
	t.Cleanup(func() { execCommand = old })

	rep, err := assess(tryOptions{Path: jar})
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("assessment started a process")
	}
	if rep.Status != "complete" || !rep.Static || rep.Network || rep.Build.Ran || rep.Version != 1 {
		t.Fatalf("header: status=%s static=%v network=%v build=%v version=%d", rep.Status, rep.Static, rep.Network, rep.Build.Ran, rep.Version)
	}
	var names []string
	for _, op := range rep.Operations {
		if op.Kind != "http" {
			t.Fatalf("unexpected kind %s %s", op.Kind, op.Name)
		}
		if op.Claim != "static" || op.WouldConvert || op.Closes {
			t.Fatalf("%s claim=%s convert=%v", op.Name, op.Claim, op.WouldConvert)
		}
		if op.First == nil || op.First.Plain == "" || op.First.Class == "" {
			t.Fatalf("%s missing first blocker %#v", op.Name, op.First)
		}
		if !strings.Contains(op.First.Plain, "not yet supported") {
			t.Fatal(op.First.Plain)
		}
		if op.Name == "GET /owners" && op.First.Plain != "Spring Data JPA repository OwnerRepository: not yet supported" {
			t.Fatal(op.First.Plain)
		}
		names = append(names, op.Name)
	}
	if strings.Join(names, "\n") != strings.Join(petClinicRoutes, "\n") {
		t.Fatalf("routes:\n%s", strings.Join(names, "\n"))
	}
	if rep.Totals.Operations != 17 || rep.Totals.WouldConvert != 0 || rep.Totals.WouldNotConvert != 17 {
		t.Fatalf("totals %+v", rep.Totals)
	}
	if len(rep.Shared) == 0 {
		t.Fatal("no shared blockers")
	}
	text := renderTry(rep)
	if !strings.Contains(text, "Closure claims are static") || !strings.Contains(text, "GET /owners") {
		t.Fatal(text[:400])
	}
}

// petClinicRoutes is the JVM witness inventory: 17 routes.
var petClinicRoutes = []string{
	"GET /",
	"GET /oups",
	"GET /owners",
	"GET /owners/find",
	"GET /owners/new",
	"GET /owners/{ownerId}",
	"GET /owners/{ownerId}/edit",
	"GET /owners/{ownerId}/pets/new",
	"GET /owners/{ownerId}/pets/{petId}/edit",
	"GET /owners/{ownerId}/pets/{petId}/visits/new",
	"GET /vets",
	"GET /vets.html",
	"POST /owners/new",
	"POST /owners/{ownerId}/edit",
	"POST /owners/{ownerId}/pets/new",
	"POST /owners/{ownerId}/pets/{petId}/edit",
	"POST /owners/{ownerId}/pets/{petId}/visits/new",
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Drain the pipe while fn runs: reading only after it returns
	// deadlocks once fn writes more than the pipe buffer holds.
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		io.Copy(&buf, r)
		close(done)
	}()
	old := os.Stdout
	os.Stdout = w
	ferr := fn()
	os.Stdout = old
	w.Close()
	<-done
	r.Close()
	return buf.String(), ferr
}

func writeZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, body); err != nil {
			return err
		}
	}
	return w.Close()
}

// TestCaptureStdoutTakesMoreThanAPipeHolds: a report larger than the
// pipe buffer must come back whole, not block the writer forever.
func TestCaptureStdoutTakesMoreThanAPipeHolds(t *testing.T) {
	want := strings.Repeat("x", 1<<20)
	stdout := os.Stdout
	got := make(chan string, 1)
	go func() {
		out, _ := captureStdout(t, func() error { _, err := os.Stdout.WriteString(want); return err })
		got <- out
	}()
	select {
	case out := <-got:
		if out != want {
			t.Fatalf("captured %d bytes, want %d", len(out), len(want))
		}
	case <-time.After(10 * time.Second):
		os.Stdout = stdout // the stuck helper still holds the pipe
		t.Fatal("captureStdout blocked on a 1 MiB write")
	}
}
