// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package child starts processes that cannot outlive the process that
// started them. It is the only way this repository starts a process
// (TestOnlyChildStartsProcesses): a generated binary, a JVM or a server
// left running after its test spins or holds a port until somebody
// finds it.
//
// Each child has a process group of its own (but see Cmd.SameGroup, for
// a supervisor's children), led by a guard: a shell that reads a pipe
// only this process holds. The group is killed when the child has been
// waited for, when its context ends, when Kill is called, and, by the
// guard, when this process dies however it dies, SIGKILL included,
// because the pipe then closes. The child joins the group as it is
// forked, so there is no moment at which it runs unguarded. A descendant that puts itself in a new session or process
// group, as a Gradle daemon does, leaves the group and is not covered.
//
// Killing "go test" does not kill the test binary it started, so a test
// binary that imports this package also exits when the go command goes
// away, and its guards then kill its children.
package child

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// guardScript ignores what a polite stop of the group would send, waits
// for the pipe to close and kills its own group, itself included.
const guardScript = `trap '' HUP INT QUIT TERM; read -r _; kill -9 0`

// loneGuardScript is the guard of a SameGroup child: it is told the pid
// and kills that process alone.
const loneGuardScript = `trap '' HUP INT QUIT TERM; read -r pid || exit 0; read -r _; kill -9 "$pid"`

// guardShell runs guardScript: dash where there is one, which costs half
// what macOS's /bin/sh does to start.
var guardShell = sync.OnceValue(func() string {
	if _, err := os.Stat("/bin/dash"); err == nil {
		return "/bin/dash"
	}
	return "/bin/sh"
})

// waitDelay bounds Wait once the child has exited or been killed: a
// descendant still holding its output open cannot hang the caller, and
// is killed with the group.
const waitDelay = 30 * time.Second

// Cmd is an exec.Cmd whose process group dies with this process. Use it
// as an exec.Cmd; Start, Run, Output, CombinedOutput and Wait are the
// ones declared here.
type Cmd struct {
	*exec.Cmd

	// SameGroup keeps the child in this process's group instead of giving
	// it one of its own, as a supervisor's children must be: a signal to
	// the supervisor's group still reaches them, and whoever owns that
	// group, as the oracle owns a stand's, still counts them as its own
	// (jago hybrid). The child still dies with this process; what it
	// starts itself is left to the group. Set it before Start.
	SameGroup bool

	mu     sync.Mutex
	waited bool      // somebody has called Wait
	guard  *exec.Cmd // nil before Start and once the group is gone
	hold   *os.File  // the write end of the guard's pipe
}

// Command is exec.Command for a guarded child.
func Command(name string, arg ...string) *Cmd {
	return CommandContext(context.Background(), name, arg...)
}

// CommandContext is exec.CommandContext for a guarded child: the whole
// group is killed when ctx ends.
func CommandContext(ctx context.Context, name string, arg ...string) *Cmd {
	c := &Cmd{Cmd: exec.CommandContext(ctx, name, arg...)}
	c.Cancel = c.Kill
	return c
}

// TB is the part of testing.TB that Test needs.
type TB interface {
	Helper()
	Context() context.Context
	Cleanup(func())
}

// Test is a child of the test t: if nothing has waited for it when t
// ends, its group is killed and it is waited for then. A child shared by
// several tests belongs to their parent t.
func Test(t TB, name string, arg ...string) *Cmd {
	t.Helper()
	c := CommandContext(t.Context(), name, arg...)
	t.Cleanup(c.end)
	return c
}

// end kills the child and reaps it, unless its Wait is already under way
// or done.
func (c *Cmd) end() {
	c.mu.Lock()
	ours := c.guard != nil && !c.waited && c.Process != nil
	c.mu.Unlock()
	if ours {
		_ = c.Kill()
		_ = c.Wait() // it was just killed
	}
	c.release()
}

// Start starts the guard, then the child in the guard's group.
func (c *Cmd) Start() error {
	r, w, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("child guard: %w", err)
	}
	script := guardScript
	if c.SameGroup {
		script = loneGuardScript
	}
	guard := exec.Command(guardShell(), "-c", script, "jago-child-guard")
	guard.Stdin = r
	guard.Env = []string{}
	guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = guard.Start()
	r.Close()
	if err != nil {
		w.Close()
		return fmt.Errorf("child guard: %w", err)
	}
	c.mu.Lock()
	c.guard, c.hold = guard, w
	c.mu.Unlock()

	if !c.SameGroup {
		if c.SysProcAttr == nil {
			c.SysProcAttr = &syscall.SysProcAttr{}
		}
		c.SysProcAttr.Setpgid, c.SysProcAttr.Pgid = true, guard.Process.Pid
	}
	if c.WaitDelay == 0 {
		c.WaitDelay = waitDelay
	}
	if err := c.Cmd.Start(); err != nil {
		c.release()
		return err
	}
	if c.SameGroup {
		if _, err := fmt.Fprintln(w, c.Process.Pid); err != nil {
			_ = c.Kill()
			_ = c.Wait()
			return fmt.Errorf("child guard: %w", err)
		}
	}
	return nil
}

// Wait is exec.Cmd.Wait; whatever the child left running is then killed.
func (c *Cmd) Wait() error {
	c.mu.Lock()
	c.waited = true
	c.mu.Unlock()
	err := c.Cmd.Wait()
	c.release()
	return err
}

// Run is exec.Cmd.Run.
func (c *Cmd) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	return c.Wait()
}

// Output is exec.Cmd.Output.
func (c *Cmd) Output() ([]byte, error) {
	if c.Stdout != nil {
		return nil, errors.New("child: Stdout already set")
	}
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	captured := c.Stderr == nil
	if captured {
		c.Stderr = &stderr
	}
	err := c.Run()
	var exit *exec.ExitError
	if captured && errors.As(err, &exit) {
		exit.Stderr = stderr.Bytes()
	}
	return stdout.Bytes(), err
}

// CombinedOutput is exec.Cmd.CombinedOutput.
func (c *Cmd) CombinedOutput() ([]byte, error) {
	if c.Stdout != nil || c.Stderr != nil {
		return nil, errors.New("child: Stdout or Stderr already set")
	}
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	err := c.Run()
	return out.Bytes(), err
}

// Pgid is the id of the child's process group, which is not the child's
// pid: the guard leads it, or, for a SameGroup child, it is this
// process's. It is 0 before Start and once the child has been waited
// for.
func (c *Cmd) Pgid() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard == nil {
		return 0
	}
	if c.SameGroup {
		return syscall.Getpgrp()
	}
	return c.guard.Process.Pid
}

// Kill kills the child and everything in its group; a SameGroup child
// is killed alone.
func (c *Cmd) Kill() error { return c.Signal(syscall.SIGKILL) }

// Signal sends sig to the child's whole group; c.Process.Signal reaches
// the child alone, and a SameGroup child's Signal does the same. After
// the group is gone it is os.ErrProcessDone.
func (c *Cmd) Signal(sig syscall.Signal) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard == nil {
		return os.ErrProcessDone
	}
	if c.SameGroup {
		if c.Process == nil {
			return os.ErrProcessDone
		}
		return c.Process.Signal(sig)
	}
	// The guard has not been waited for, so its pid still names this
	// group and no other.
	return syscall.Kill(-c.guard.Process.Pid, sig)
}

// release kills what is left of the group and reaps the guard.
func (c *Cmd) release() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard == nil {
		return
	}
	_ = syscall.Kill(-c.guard.Process.Pid, syscall.SIGKILL)
	_ = c.hold.Close()
	_ = c.guard.Wait() // it was just killed
	c.guard, c.hold = nil, nil
}

// orphanPoll is how often a test binary checks that the go command that
// started it is still there.
const orphanPoll = 200 * time.Millisecond

func init() {
	if startedByGoTest(os.Args[1:]) {
		exitWhenOrphaned(os.Getppid())
	}
}

// startedByGoTest reports whether these are the arguments the go command
// gives a test binary; a binary run by hand or under a debugger is left
// alone.
func startedByGoTest(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "-test.paniconexit0") {
			return true
		}
	}
	return false
}

func exitWhenOrphaned(parent int) {
	go func() {
		for os.Getppid() == parent {
			time.Sleep(orphanPoll)
		}
		fmt.Fprintln(os.Stderr, "child: go test is gone; exiting so that nothing it started survives it")
		os.Exit(1)
	}()
}
