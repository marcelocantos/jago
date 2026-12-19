// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

func TestWaitExitLetsAProcessFinish(t *testing.T) {
	exited := make(chan string, 1)
	exited <- "java"
	killed := false
	waitExit(exited, 1, time.Second, func() { killed = true })
	if killed {
		t.Fatal("killed a process that had already exited")
	}
}

func TestWaitExitKillsAfterGrace(t *testing.T) {
	exited := make(chan string)
	killed := make(chan struct{}, 1)
	start := time.Now()
	waitExit(exited, 1, 150*time.Millisecond, func() { killed <- struct{}{} })
	select {
	case <-killed:
	default:
		t.Fatal("process was left running past the grace")
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("killed without waiting")
	}
}

// TestBuildForwardsInterrupt sends SIGINT to the process that is waiting
// on a build, not to the build's group. The build must see that signal
// and exit by its own trap. A kill of the group would not exit 0.
func TestBuildForwardsInterrupt(t *testing.T) {
	if os.Getenv("JAGO_TRY_SIGNAL") == "1" {
		cmd := child.Command("/bin/sh", "-c", "trap 'exit 0' INT; echo jago-build-ready; while :; do :; done")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := runInvokedBuild(cmd); err != nil {
			t.Fatal(err)
		}
		return
	}
	cmd := child.Command(os.Args[0], "-test.run=^TestBuildForwardsInterrupt$", "-test.paniconexit0")
	cmd.Env = append(os.Environ(), "JAGO_TRY_SIGNAL=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := make(chan error, 1)
	go func() {
		r := bufio.NewReader(stdout)
		for {
			line, err := r.ReadString('\n')
			if strings.Contains(line, "jago-build-ready") {
				ready <- nil
				return
			}
			if err != nil {
				ready <- err
				return
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("ready: %v\n%s", err, stderr.String())
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("build helper did not become ready\n%s", stderr.String())
	}
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("helper: %v\n%s", err, stderr.String())
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("interrupt was not forwarded; the build was still running")
	}
}
