// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package child

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// spin is what the orphans did: a shell burning a core, with a second
// process of its own, which only a group kill reaches. It writes both
// pids to the file $1.
const spin = `sleep 600 & echo "$$ $!" > "$1.tmp"; mv "$1.tmp" "$1"; while :; do :; done`

// hangEnv makes TestHang, run by another test, start a spinner and hang.
const hangEnv = "JAGO_CHILD_TEST_HANG"

func TestHang(t *testing.T) {
	pids := os.Getenv(hangEnv)
	if pids == "" {
		t.Skip("run by TestNothingSurvivesTheTest")
	}
	c := Test(t, "/bin/sh", "-c", spin, "spin", pids)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	waitPids(t, pids)
	lone := Test(t, "/bin/sh", "-c", "while :; do :; done")
	lone.SameGroup = true
	if err := lone.Start(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pids+".lone", []byte(strconv.Itoa(lone.Process.Pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pids+".binary", []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Minute)
}

// waitPids reads the pids a spinner or TestHang wrote.
func waitPids(t *testing.T, path string) []int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if data, err := os.ReadFile(path); err == nil && len(strings.Fields(string(data))) > 0 {
			var pids []int
			for _, f := range strings.Fields(string(data)) {
				pid, err := strconv.Atoi(f)
				if err != nil {
					t.Fatalf("%s: %q", path, data)
				}
				pids = append(pids, pid)
			}
			return pids
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing wrote %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// requireGone fails unless every pid stops existing soon. The last
// resort signals a pid only when its start time is still the one
// recorded here, so a pid reused by an unrelated process is left alone.
// A live pid whose start time cannot be read is reported and not signalled.
func requireGone(t *testing.T, pids []int) {
	t.Helper()
	type watched struct {
		pid   int
		stamp string
	}
	var live []watched
	for _, pid := range pids {
		stamp, ok := procStamp(pid)
		if !ok {
			if alive(pid) {
				t.Errorf("process %d is alive but has no start stamp; not signaling it", pid)
			}
			continue
		}
		live = append(live, watched{pid, stamp})
	}
	deadline := time.Now().Add(30 * time.Second)
	for _, w := range live {
		for stillOurs(w.pid, w.stamp) {
			if time.Now().After(deadline) {
				if signalIfSame(w.pid, w.stamp, syscall.SIGKILL) {
					t.Errorf("process %d survived", w.pid)
				}
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// stillOurs reports whether pid is still the process stamp was taken from.
func stillOurs(pid int, stamp string) bool {
	if stamp == "" {
		return false
	}
	now, ok := procStamp(pid)
	return ok && now == stamp
}

// signalIfSame sends sig only when pid is still the process stamp names.
func signalIfSame(pid int, stamp string, sig syscall.Signal) bool {
	if !stillOurs(pid, stamp) {
		return false
	}
	return syscall.Kill(pid, sig) == nil
}

// TestNothingSurvivesTheTest ends a real go test run in the ways that
// left orphans behind and looks for survivors: the test binary, the
// child it started and that child's child.
func TestNothingSurvivesTheTest(t *testing.T) {
	for _, how := range []string{"SIGKILL go test", "SIGKILL go test's group", "SIGKILL the test binary", "go test -timeout"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			pidFile := filepath.Join(t.TempDir(), "pids")
			args := []string{"test", "-count=1", "-run", "^TestHang$"}
			if how == "go test -timeout" {
				args = append(args, "-timeout", "5s")
			}
			// Guarded too, so that a failure here leaves nothing either.
			goTest := Test(t, "go", append(args, ".")...)
			goTest.Env = append(os.Environ(), hangEnv+"="+pidFile)
			goTest.Stdout, goTest.Stderr = io.Discard, io.Discard
			if err := goTest.Start(); err != nil {
				t.Fatal(err)
			}
			binary := waitPids(t, pidFile+".binary")
			pids := append(waitPids(t, pidFile), binary...)
			pids = append(pids, waitPids(t, pidFile+".lone")...)
			var err error
			switch how {
			case "SIGKILL go test":
				err = goTest.Process.Kill() // the go command alone
			case "SIGKILL go test's group":
				err = goTest.Kill()
			case "SIGKILL the test binary":
				err = syscall.Kill(binary[0], syscall.SIGKILL)
			}
			if err != nil {
				t.Fatal(err)
			}
			if how != "go test -timeout" {
				requireGone(t, pids)
			}
			_ = goTest.Wait() // it failed, one way or another
			requireGone(t, pids)
		})
	}
}

// TestGroupDies covers the ends a live parent brings about.
func TestGroupDies(t *testing.T) {
	start := func(t *testing.T, c *Cmd, pidFile string) []int {
		t.Helper()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		return waitPids(t, pidFile)
	}
	t.Run("context", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "pids")
		ctx, cancel := context.WithCancel(context.Background())
		c := CommandContext(ctx, "/bin/sh", "-c", spin, "spin", pidFile)
		pids := start(t, c, pidFile)
		cancel()
		if err := c.Wait(); err == nil {
			t.Error("a killed child reported success")
		}
		requireGone(t, pids)
	})
	t.Run("Kill", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "pids")
		c := Command("/bin/sh", "-c", spin, "spin", pidFile)
		pids := start(t, c, pidFile)
		if err := c.Kill(); err != nil {
			t.Fatal(err)
		}
		var exit *exec.ExitError
		if err := c.Wait(); !errors.As(err, &exit) || exit.Exited() {
			t.Errorf("want a signalled child, got %v", err)
		}
		requireGone(t, pids)
		if err := c.Kill(); !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("Kill after Wait: %v", err)
		}
	})
	t.Run("cleanup", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "pids")
		var pids []int
		t.Run("leaves it running", func(t *testing.T) {
			pids = start(t, Test(t, "/bin/sh", "-c", spin, "spin", pidFile), pidFile)
		})
		requireGone(t, pids)
	})
	t.Run("same group", func(t *testing.T) {
		c := Command("/bin/sh", "-c", "while :; do :; done")
		c.SameGroup = true
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		pid := c.Process.Pid
		if g, err := syscall.Getpgid(pid); err != nil || g != syscall.Getpgrp() || c.Pgid() != g {
			t.Errorf("group %d, %v; Pgid %d; want this process's, %d", g, err, c.Pgid(), syscall.Getpgrp())
		}
		if err := c.Kill(); err != nil {
			t.Fatal(err)
		}
		_ = c.Wait()
		requireGone(t, []int{pid})
	})
	t.Run("grandchild left after exit", func(t *testing.T) {
		out, err := Command("/bin/sh", "-c", `sleep 600 >/dev/null 2>&1 & echo $!`).Output()
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			t.Fatal(err)
		}
		requireGone(t, []int{pid})
	})
}

// TestBehavesLikeExec pins what callers rely on from exec.Cmd.
func TestBehavesLikeExec(t *testing.T) {
	out, err := Command("/bin/sh", "-c", "echo out; echo err >&2; exit 3").Output()
	var exit *exec.ExitError
	if string(out) != "out\n" || !errors.As(err, &exit) || exit.ExitCode() != 3 || string(exit.Stderr) != "err\n" {
		t.Errorf("Output: %q, %v", out, err)
	}
	out, err = Command("/bin/sh", "-c", "echo out; echo err >&2").CombinedOutput()
	if string(out) != "out\nerr\n" || err != nil {
		t.Errorf("CombinedOutput: %q, %v", out, err)
	}
	c := Command("cat")
	c.Stdin = strings.NewReader("in")
	pipe, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(pipe)
	if werr := c.Wait(); string(data) != "in" || err != nil || werr != nil {
		t.Errorf("pipes: %q, %v, %v", data, err, werr)
	}
	if err := Command("/no/such/program").Run(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a program that does not exist: %v", err)
	}
}
