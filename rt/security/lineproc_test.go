// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

const (
	// securityLineEnv is the boot line a spawned child runs. The parent
	// does not read it: an inherited value must not drop a line.
	securityLineEnv = "JAGO_SECURITY_LINE"
	// securityChildEnv marks the process the parent spawned. The child
	// test skips without it, so a normal suite run does not run one line
	// and pass.
	securityChildEnv = "JAGO_SECURITY_CHILD"
	// securityWhichEnv selects the work the child runs.
	securityWhichEnv = "JAGO_SECURITY_WHICH"
	// securityTrackEnv makes the parent open its inputs and return. The
	// cache check uses it so a withheld file fails without the encoders.
	securityTrackEnv = "JAGO_SECURITY_TRACK_ONLY"
)

// childTest is the child's own entry point. It is not a prefix of the
// parent names, and the parent's -test.run does not select it.
const childTest = "TestSecurityLineChild"

// runLineProc runs one line. Tests replace it.
var runLineProc = func(which, boot string) ([]byte, error) {
	cmd := child.Command(os.Args[0], "-test.run", "^"+childTest+"$", "-test.count=1", "-test.v", "-test.timeout", "9m")
	cmd.Env = childEnv(which, boot)
	return cmd.CombinedOutput()
}

// The line children are the slowest part of the suite (the encoder
// replay and the encoder differential: about half a minute of CPU a
// line each, bcrypt, scrypt and PBKDF2 at their real costs, on distinct
// inputs), and they share nothing with the tests that run in this
// process. TestMain starts them before the first test, so they run
// beside the in-process tests instead of after them, and the two tests
// that need them collect the result. Starting them is all it changes:
// each child, its arguments and the checks on its output are the same
// ones runAcrossLines applies to a child it starts itself.
var earlyLineTests = map[string]string{
	"TestPasswordEncoderDifferential": "diff",
	"TestEncodersAgainstSpring":       "replay",
}

type earlyLine struct {
	done chan struct{}
	out  []byte
	err  error
}

var (
	earlyMu    sync.Mutex
	earlyLines = map[string]*earlyLine{}
)

func TestMain(m *testing.M) {
	flag.Parse()
	sectest.ShareServer()
	startEarlyLines()
	code := m.Run()
	sectest.CloseShared()
	os.Exit(code)
}

// startEarlyLines starts the children of the tests this run selects.
// A spawned child, a track-only run and a listing start nothing.
func startEarlyLines() {
	if os.Getenv(securityChildEnv) == "1" || os.Getenv(securityTrackEnv) == "1" {
		return
	}
	if f := flag.Lookup("test.list"); f != nil && f.Value.String() != "" {
		return
	}
	selected := func(flagName, test string, none bool) bool {
		f := flag.Lookup(flagName)
		if f == nil || f.Value.String() == "" {
			return none
		}
		// Only the top-level name decides: a pattern is split on '/'
		// by the testing package, and so is it here.
		top, _, _ := strings.Cut(f.Value.String(), "/")
		re, err := regexp.Compile(top)
		return err == nil && re.MatchString(test)
	}
	for test, which := range earlyLineTests {
		if !selected("test.run", test, true) || selected("test.skip", test, false) {
			continue
		}
		for _, line := range bootLines {
			e := &earlyLine{done: make(chan struct{})}
			earlyMu.Lock()
			earlyLines[which+"/"+line.boot] = e
			earlyMu.Unlock()
			go func(which, boot string) {
				defer close(e.done)
				e.out, e.err = runLineProc(which, boot)
			}(which, line.boot)
		}
	}
}

// lineResultOf is the child's output: the one TestMain started, or one
// started now.
func lineResultOf(which, boot string) ([]byte, error) {
	earlyMu.Lock()
	e := earlyLines[which+"/"+boot]
	delete(earlyLines, which+"/"+boot)
	earlyMu.Unlock()
	if e == nil {
		return runLineProc(which, boot)
	}
	<-e.done
	return e.out, e.err
}

// runAcrossLines runs every line in its own process. UseVersion is
// process-wide, so the lines cannot be goroutines. The parent opens
// inputs itself: a child-only open is invisible to the test cache.
// The parent does not consult JAGO_SECURITY_LINE, and it does not use
// subtests, so a -run suffix cannot keep one line and drop the rest.
func runAcrossLines(t *testing.T, which string, lines []bootLine, inputs []string) {
	t.Helper()
	if which == "diff" {
		// The seed is an input. Reading it here puts it in the cache key.
		_ = os.Getenv("JAGO_SECURITY_DIFF_SEED")
	}
	if err := openInputs(inputs); err != nil {
		t.Fatal(err)
	}
	if os.Getenv(securityTrackEnv) == "1" {
		return
	}
	results := make([]lineResult, len(lines))
	var wg sync.WaitGroup
	for i, line := range lines {
		wg.Add(1)
		go func(i int, line bootLine) {
			defer wg.Done()
			out, err := lineResultOf(which, line.boot)
			text := string(out)
			results[i] = lineResult{
				boot: line.boot,
				why:  lineChildFailed(text, err, line.boot),
				out:  text,
				row:  loggedRow(text),
			}
		}(i, line)
	}
	wg.Wait()
	failed := false
	for _, r := range results {
		if r.why != "" {
			failed = true
			t.Errorf("Spring line %s: %s\n%s", r.boot, r.why, tail(r.out, 4000))
			continue
		}
		if r.row != "" {
			t.Log(r.row)
		}
	}
	if failed {
		t.FailNow()
	}
}

type lineResult struct {
	boot, why, out, row string
}

// childEnv is the child's environment: one value for each selector, with
// any inherited copy removed. Appending a second copy leaves the first
// one in force.
func childEnv(which, boot string) []string {
	return setEnv(os.Environ(), map[string]string{
		securityChildEnv: "1",
		securityWhichEnv: which,
		securityLineEnv:  boot,
		securityTrackEnv: "",
	})
}

func setEnv(base []string, replace map[string]string) []string {
	drop := map[string]bool{}
	for k := range replace {
		drop[k] = true
	}
	var out []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range replace {
		if v == "" {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func openInputs(paths []string) error {
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		f, err := os.Open(p)
		if err != nil {
			return fmt.Errorf("input %s: %w", p, err)
		}
		f.Close()
	}
	return nil
}

func encoderFixture(boot string) string {
	return filepath.Join("testdata", "fixtures", "boot-"+boot, "encoders.jsonl")
}

func encoderFixturePaths() []string {
	var paths []string
	for _, line := range bootLines {
		paths = append(paths, encoderFixture(line.boot))
	}
	return paths
}

func diffInputPaths(t *testing.T) []string {
	t.Helper()
	srcs, err := filepath.Glob(filepath.Join("testdata", "diff", "src", "diff", "*.java"))
	if err != nil || len(srcs) == 0 {
		t.Fatal("no differential sources")
	}
	return srcs
}

// lineChildFailed reports why a line process is not evidence. An exit
// of zero is not enough: a -test.run that matches nothing also exits
// zero. The pass line's name must be exactly this line, so 4.20 does
// not count as 4.2.
func lineChildFailed(out string, err error, boot string) string {
	if err != nil {
		return err.Error()
	}
	if strings.Contains(out, "no tests to run") || strings.Contains(out, "--- FAIL:") {
		return "child did not pass " + childTest
	}
	want := childTest + "/" + boot
	if !passLineExact(out, want) {
		return "child output has no exact pass " + want
	}
	return ""
}

func passLineExact(out, name string) bool {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "--- PASS: ")
		if !ok {
			continue
		}
		got, _, _ := strings.Cut(rest, " ")
		if got == name {
			return true
		}
	}
	return false
}

func loggedRow(out string) string {
	var last string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "replayed map[") || strings.Contains(line, "matches pairs") {
			last = strings.TrimSpace(line)
		}
	}
	return last
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// TestSecurityLineChild is the spawned entry point. A suite run skips
// it. The parent names this test explicitly, so the parent's selector
// is not applied to it.
func TestSecurityLineChild(t *testing.T) {
	if os.Getenv(securityChildEnv) != "1" {
		t.Skip("spawned by a line parent")
	}
	bootName := os.Getenv(securityLineEnv)
	var line bootLine
	found := false
	for _, l := range bootLines {
		if l.boot == bootName {
			line = l
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no Spring line %q", bootName)
	}
	switch os.Getenv(securityWhichEnv) {
	case "replay":
		t.Run(line.boot, func(t *testing.T) {
			if err := security.UseVersion(line.security); err != nil {
				t.Fatal(err)
			}
			replayEncoders(t, encoderFixture(line.boot))
		})
	case "diff":
		t.Run(line.boot, func(t *testing.T) { diffPasswordLine(t, line) })
	default:
		t.Fatalf("unknown line work %q", os.Getenv(securityWhichEnv))
	}
}

func TestLineChildFailsClosed(t *testing.T) {
	pass := "--- PASS: TestSecurityLineChild/4.2 (1.0s)\n"
	cases := []struct {
		out  string
		err  error
		boot string
		bad  bool
	}{
		{pass, nil, "4.2", false},
		{"", nil, "4.2", true},
		{"PASS\nno tests to run\n", nil, "4.2", true},
		{pass, errChild("exit status 1"), "4.2", true},
		{"--- FAIL: TestSecurityLineChild/4.2\n", nil, "4.2", true},
		{pass, nil, "3.5", true},
		{"--- PASS: TestSecurityLineChild/4.20 (1.0s)\n", nil, "4.2", true},
		{"--- PASS: TestSecurityLineChild/4.2/extra (1.0s)\n", nil, "4.2", true},
	}
	for _, c := range cases {
		got := lineChildFailed(c.out, c.err, c.boot)
		if c.bad && got == "" {
			t.Errorf("accepted a child that should fail: %#v", c.out)
		}
		if !c.bad && got != "" {
			t.Errorf("rejected a passing child: %s", got)
		}
	}
}

func TestChildEnvReplacesInheritedSelector(t *testing.T) {
	t.Setenv(securityLineEnv, "3.5")
	env := childEnv("replay", "4.2")
	var saw []string
	for _, kv := range env {
		if strings.HasPrefix(kv, securityLineEnv+"=") || strings.HasPrefix(kv, securityTrackEnv+"=") {
			saw = append(saw, kv)
		}
	}
	if len(saw) != 1 || saw[0] != securityLineEnv+"=4.2" {
		t.Fatalf("child env kept an inherited selector: %v", saw)
	}
}

func TestInheritedLineSelectorRunsEveryBoot(t *testing.T) {
	t.Setenv(securityLineEnv, "3.5")
	t.Setenv(securityChildEnv, "1")
	prev := runLineProc
	var mu sync.Mutex
	var got []string
	runLineProc = func(which, boot string) ([]byte, error) {
		mu.Lock()
		got = append(got, which+"/"+boot)
		mu.Unlock()
		return []byte("--- PASS: " + childTest + "/" + boot + " (0.01s)\n"), nil
	}
	t.Cleanup(func() { runLineProc = prev })
	runAcrossLines(t, "replay", bootLines, encoderFixturePaths())
	if len(got) != len(bootLines) {
		t.Fatalf("ran %v, want every boot", got)
	}
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
	}
	for _, line := range bootLines {
		if !seen["replay/"+line.boot] {
			t.Errorf("missing replay/%s in %v", line.boot, got)
		}
	}
}

func TestTrackInputsRejectsAMissingFile(t *testing.T) {
	err := openInputs(append(encoderFixturePaths(), "testdata/no-such-fixture.jsonl"))
	if err == nil {
		t.Fatal("missing fixture was accepted")
	}
}

// TestWithheldEncoderFixtureIsNotACachedPass is the maintainer's repro:
// a passing run, then the same command with one fixture withheld, must
// not come back from the test cache.
func TestWithheldEncoderFixtureIsNotACachedPass(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test to watch the test cache")
	}
	if os.Getenv(securityTrackEnv) == "1" {
		t.Fatal("the cache check must not run as the track-only parent")
	}
	fixture := encoderFixture("4.2")
	aside := fixture + ".aside"
	run := func() (string, error) {
		// An explicit package enables result caching. The outer gate's
		// -count=1 must not disable the very cache under test.
		cmd := child.Command("go", "test", "-run", "^TestEncodersAgainstSpring$", "-timeout", "4m", ".")
		cmd.Env = setEnv(os.Environ(), map[string]string{
			"GOWORK":         "off",
			"GOFLAGS":        "",
			securityTrackEnv: "1",
			securityLineEnv:  "",
			securityChildEnv: "",
		})
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil {
		t.Fatalf("recording the inputs: %v\n%s", err, out)
	}
	if out, err = run(); err != nil || !strings.Contains(out, "(cached)") {
		t.Fatalf("could not warm the input cache: %v\n%s", err, out)
	}
	if err := os.Rename(fixture, aside); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(aside, fixture); err != nil {
			t.Errorf("restore fixture: %v", err)
		}
	})
	out, err = run()
	if err == nil || strings.Contains(out, "(cached)") {
		t.Fatalf("withheld fixture was a pass:\n%s", out)
	}
	if !strings.Contains(out, fixture) {
		t.Fatalf("withheld run failed for another reason:\n%s", out)
	}
}

type errChild string

func (e errChild) Error() string { return string(e) }
