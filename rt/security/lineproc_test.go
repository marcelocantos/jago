// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// securityLineEnv selects one recorded Spring line. UseVersion is
// process-wide, so the four lines run as four processes, not four
// goroutines. Unset, the test is the parent and only waits.
const securityLineEnv = "JAGO_SECURITY_LINE"

// runAcrossLines runs fn once per line, each in its own process, and
// fails the parent when a child fails or when a child exits without
// running that line. A child (the variable is set) runs one line.
func runAcrossLines(t *testing.T, testName string, lines []bootLine, fn func(*testing.T, bootLine)) {
	t.Helper()
	if only := os.Getenv(securityLineEnv); only != "" {
		for _, line := range lines {
			if line.boot == only {
				t.Run(line.boot, func(t *testing.T) { fn(t, line) })
				return
			}
		}
		t.Fatalf("%s: no Spring line %q", testName, only)
	}
	for _, line := range lines {
		t.Run(line.boot, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], "-test.run", "^"+testName+"$", "-test.count=1", "-test.v", "-test.timeout", "9m")
			cmd.Env = append(os.Environ(), securityLineEnv+"="+line.boot)
			out, err := cmd.CombinedOutput()
			if why := lineChildFailed(string(out), err, testName, line.boot); why != "" {
				t.Fatalf("Spring line %s: %s\n%s", line.boot, why, tail(string(out), 4000))
			}
			if row := loggedRow(string(out)); row != "" {
				t.Log(row)
			}
		})
	}
}

// lineChildFailed reports why a line process is not evidence. An exit
// of zero is not enough: a -test.run that matches nothing also exits
// zero.
func lineChildFailed(out string, err error, testName, boot string) string {
	if err != nil {
		return err.Error()
	}
	if strings.Contains(out, "no tests to run") || strings.Contains(out, "--- FAIL:") {
		return "child did not pass " + testName
	}
	want := "--- PASS: " + testName + "/" + boot
	if !strings.Contains(out, want) {
		return "child output has no " + want
	}
	return ""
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

func TestLineChildFailsClosed(t *testing.T) {
	const name = "TestEncodersAgainstSpring"
	pass := "=== RUN   TestEncodersAgainstSpring\n--- PASS: TestEncodersAgainstSpring (1.0s)\n    --- PASS: TestEncodersAgainstSpring/4.2 (1.0s)\nPASS\n"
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
		{"--- FAIL: TestEncodersAgainstSpring/4.2\n", nil, "4.2", true},
		{pass, nil, "3.5", true},
	}
	for _, c := range cases {
		got := lineChildFailed(c.out, c.err, name, c.boot)
		if c.bad && got == "" {
			t.Errorf("accepted a child that should fail: %#v", c.out)
		}
		if !c.bad && got != "" {
			t.Errorf("rejected a passing child: %s", got)
		}
	}
}

type errChild string

func (e errChild) Error() string { return string(e) }
