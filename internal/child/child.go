// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package child starts processes that cannot outlive the process that
// started them. It is the only way this repository starts a process
// (TestOnlyChildStartsProcesses): a generated binary, a JVM or a server
// left running after its test spins or holds a port until somebody
// finds it.
//
// Protection is in place before the command runs. A guard, a shell in
// its own process group, installs its traps and only then says it is
// ready. The command is started after that, into the guard's group, so
// a signal that arrives while the shell is still starting kills the
// guard and fails the start instead of leaving a child behind. The
// guard kills the group when the pipe it reads is closed, which is what
// happens when this process dies, SIGKILL included. A descendant that
// puts itself in a new session or process group, as a Gradle daemon
// does, leaves the group and is not covered.
//
// A SameGroup command stays in this process's group, so a signal to the
// supervisor still reaches it (jago hybrid). Its guard is its parent, a
// re-exec of this binary: the guard is armed, and only then starts the
// command. The guard ignores the signals aimed at a supervisor's group.
// The command is started with those signals put back to their default,
// so the service can be stopped. The guard signals the command only when
// this process dies, and only before reaping it, so a pid is never
// signalled once it can have been reused. Wait reports the guard's
// encoding of the status: a signal is 128 plus the signal number.
//
// Killing "go test" does not kill the test binary it started, so a test
// binary that imports this package also exits when the go command goes
// away, and its guards then kill its children. A binary whose parent is
// already gone at init (pid 1) exits immediately rather than treating
// that as its parent.
package child

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// groupScript is the guard of a command that gets its own process group.
// The trap is installed before "ready"; a signal before that kills the
// guard, and the parent then does not start the command. After ready,
// the guard blocks on stdin and kills its group when the pipe closes.
const groupScript = `trap '' HUP INT QUIT TERM PIPE
printf 'ready\n' >&3 || exit 1
exec 3>&-
read -r _ || true
kill -9 0
`

// sameGroupMaxExtra is how many extra files a SameGroup command may have.
// The trampoline that puts the command's signals back to their default
// is a shell with descriptors 0-9, and one of those tells the guard the
// command is past that point. Three extras fit beside it.
const sameGroupMaxExtra = 3

// guardArg is the re-exec marker. init exits into the guard before any
// other work when this is Args[1]. The process's command line contains
// it, which is how tests tell the guard from the command.
const guardArg = "jago-child-guard"

// guardShell runs the guard: dash where there is one, which costs half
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

// execCmd is unexported so the embedded [exec.Cmd] is not a field other
// packages can name. They would otherwise call its Start and bypass the
// guard. The exported fields and methods are still promoted.
type execCmd = exec.Cmd

// Cmd is an exec.Cmd whose process group dies with this process. Start,
// Run, Output, CombinedOutput, Wait, Kill and Signal are the ones
// declared here; the embedded command cannot be reached from another
// package.
type Cmd struct {
	*execCmd

	// SameGroup keeps the child in this process's group instead of giving
	// it one of its own, as a supervisor's children must be: a signal to
	// the supervisor's group still reaches them, and whoever owns that
	// group, as the oracle owns a stand's, still counts them as its own
	// (jago hybrid). The child still dies with this process; what it
	// starts itself is left to the group. Set it before Start.
	SameGroup bool

	ctx context.Context

	// useShell, useScript and pause are for tests in this package.
	useShell  string
	useScript string
	pause     func(stage string, pid int)

	mu       sync.Mutex
	waited   bool
	guard    *exec.Cmd
	hold     *os.File // write end of the guard's death pipe
	finished chan struct{}
}

// Command is exec.Command for a guarded child.
func Command(name string, arg ...string) *Cmd {
	return CommandContext(context.Background(), name, arg...)
}

// CommandContext is exec.CommandContext for a guarded child: the whole
// group is killed when ctx ends.
func CommandContext(ctx context.Context, name string, arg ...string) *Cmd {
	c := &Cmd{execCmd: exec.CommandContext(ctx, name, arg...), ctx: ctx}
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
		_ = c.Wait()
	}
	c.release()
}

func (c *Cmd) shell() string {
	if c.useShell != "" {
		return c.useShell
	}
	return guardShell()
}

func (c *Cmd) at(stage string, pid int) {
	if c.pause != nil {
		c.pause(stage, pid)
	}
}

// Start starts the guard, waits until it is armed, and only then lets
// the command run.
func (c *Cmd) Start() error {
	if c.ctx != nil && c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if c.SameGroup {
		return c.startSameGroup()
	}
	return c.startGroup()
}

func (c *Cmd) startGroup() error {
	script := groupScript
	if c.useScript != "" {
		script = c.useScript
	}
	deathR, deathW, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("child guard: %w", err)
	}
	statusR, statusW, err := os.Pipe()
	if err != nil {
		deathR.Close()
		deathW.Close()
		return fmt.Errorf("child guard: %w", err)
	}
	guard := exec.Command(c.shell(), "-c", script, "jago-child-guard")
	guard.Stdin = deathR
	guard.ExtraFiles = []*os.File{statusW}
	guard.Env = []string{}
	guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := guard.Start(); err != nil {
		deathR.Close()
		deathW.Close()
		statusR.Close()
		statusW.Close()
		return fmt.Errorf("child guard: %w", err)
	}
	deathR.Close()
	statusW.Close()
	c.at("guard-started", guard.Process.Pid)
	if err := readLine(statusR, "ready"); err != nil {
		deathW.Close()
		statusR.Close()
		_ = guard.Process.Kill()
		_ = guard.Wait()
		return err
	}
	statusR.Close()

	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.Setpgid, c.SysProcAttr.Pgid = true, guard.Process.Pid
	if c.WaitDelay == 0 {
		c.WaitDelay = waitDelay
	}
	c.mu.Lock()
	c.guard, c.hold = guard, deathW
	c.mu.Unlock()
	c.at("group-ready", guard.Process.Pid)
	if !alive(guard.Process.Pid) {
		c.release()
		return errors.New("child guard exited before the command started")
	}
	if err := c.execCmd.Start(); err != nil {
		c.release()
		return err
	}
	if !alive(guard.Process.Pid) {
		_ = c.Kill()
		_ = c.execCmd.Wait()
		c.release()
		return errors.New("child guard exited before the command was protected")
	}
	return nil
}

func (c *Cmd) startSameGroup() error {
	if len(c.ExtraFiles) > sameGroupMaxExtra {
		return fmt.Errorf("child: SameGroup keeps at most %d extra files", sameGroupMaxExtra)
	}
	argv, err := c.argv()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("child guard: %w", err)
	}
	deathR, deathW, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("child guard: %w", err)
	}
	statusR, statusW, err := os.Pipe()
	if err != nil {
		deathR.Close()
		deathW.Close()
		return fmt.Errorf("child guard: %w", err)
	}
	// useScript is the group guard's script. SameGroup's guard is this
	// binary, not a shell, so a test cannot replace it.
	args := append([]string{guardArg, c.shell(), strconv.Itoa(len(c.ExtraFiles))}, argv...)
	guard := exec.Command(exe, args...)
	guard.Stdin, guard.Stdout, guard.Stderr = c.Stdin, c.Stdout, c.Stderr
	guard.Dir, guard.Env = c.Dir, c.Env
	guard.ExtraFiles = append([]*os.File{statusW, deathR}, c.ExtraFiles...)
	// The guard stays in this process's group so the command it forks
	// does too. It is not a group leader; release must not signal the group.
	if err := guard.Start(); err != nil {
		deathR.Close()
		deathW.Close()
		statusR.Close()
		statusW.Close()
		return fmt.Errorf("child guard: %w", err)
	}
	statusW.Close()
	deathR.Close()
	c.at("guard-started", guard.Process.Pid)
	in := bufio.NewReader(statusR)
	if err := readFrom(in, "ready"); err != nil {
		deathW.Close()
		statusR.Close()
		_ = guard.Process.Kill()
		_ = guard.Wait()
		return err
	}
	c.at("same-ready", guard.Process.Pid)
	if _, err := io.WriteString(deathW, "go\n"); err != nil {
		deathW.Close()
		statusR.Close()
		_ = guard.Wait()
		return fmt.Errorf("child guard: %w", err)
	}
	// The command is forked only after the guard reads "go", and this
	// process learns its pid only from "armed". Parent death in between
	// is same-go.
	c.at("same-go", guard.Process.Pid)
	line, err := in.ReadString('\n')
	statusR.Close()
	if err != nil {
		deathW.Close()
		_ = guard.Wait()
		return fmt.Errorf("child guard: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(line), "armed "))
	if err != nil || !strings.HasPrefix(strings.TrimSpace(line), "armed ") {
		deathW.Close()
		_ = guard.Wait()
		return fmt.Errorf("child guard: %q", strings.TrimSpace(line))
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		deathW.Close()
		_ = guard.Wait()
		return err
	}
	c.Process = proc
	c.mu.Lock()
	c.guard, c.hold = guard, deathW
	c.finished = make(chan struct{})
	c.mu.Unlock()
	c.at("same-armed", pid)
	c.watch()
	return nil
}

// argv is the command the SameGroup guard execs. Path wins over Args[0],
// as it does for exec.Cmd, so a looked-up binary cannot be replaced by
// another one of the same name.
func (c *Cmd) argv() ([]string, error) {
	if len(c.Args) == 0 {
		return nil, errors.New("child: no command")
	}
	path := c.Path
	if path == "" {
		var err error
		path, err = exec.LookPath(c.Args[0])
		if err != nil {
			return nil, err
		}
	}
	return append([]string{path}, c.Args[1:]...), nil
}

func (c *Cmd) watch() {
	if c.ctx == nil || c.ctx.Done() == nil {
		return
	}
	go func() {
		select {
		case <-c.ctx.Done():
			_ = c.Kill()
		case <-c.finished:
		}
	}()
}

func readLine(r io.Reader, want string) error {
	return readFrom(bufio.NewReader(r), want)
}

func readFrom(in *bufio.Reader, want string) error {
	line, err := in.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != want {
		if err == nil {
			err = fmt.Errorf("%q", strings.TrimSpace(line))
		}
		return fmt.Errorf("child guard: %w", err)
	}
	return nil
}

func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// Wait is exec.Cmd.Wait; whatever the child left running is then killed.
func (c *Cmd) Wait() error {
	c.mu.Lock()
	if c.waited {
		c.mu.Unlock()
		return errors.New("exec: Wait was already called")
	}
	c.waited = true
	same, guard, done := c.SameGroup, c.guard, c.finished
	c.mu.Unlock()
	var err error
	if same {
		if guard == nil {
			err = errors.New("child: not started")
		} else {
			err = guard.Wait()
			// The guard exits with the command's status, so this is the
			// status callers read. A signal is 128 plus the signal number.
			c.ProcessState = guard.ProcessState
		}
		if done != nil {
			close(done)
		}
	} else {
		err = c.execCmd.Wait()
	}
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

// Signal sends sig to the child's whole group; a SameGroup child's
// Signal reaches that child alone. After the group is gone it is
// os.ErrProcessDone. The group leader has not been waited for, so its
// pid still names this group and no other.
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
	return syscall.Kill(-c.guard.Process.Pid, sig)
}

// release closes the guard's pipe, which is what makes it kill, and
// reaps it. It does not signal a pid it has already reaped.
func (c *Cmd) release() {
	c.mu.Lock()
	guard, hold, proc := c.guard, c.hold, c.Process
	waited := c.waited && c.SameGroup
	same := c.SameGroup
	c.guard, c.hold = nil, nil
	c.mu.Unlock()
	if hold != nil {
		_ = hold.Close()
	}
	if guard == nil || waited {
		// SameGroup Wait already reaped the guard. Closing the pipe
		// above is what a caller who never waited still needs.
		return
	}
	done := make(chan struct{})
	go func() {
		_ = guard.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		// The guard has not been reaped, so it has not reaped a
		// SameGroup command either, and both pids are still theirs.
		if same && proc != nil {
			_ = proc.Signal(syscall.SIGKILL)
		}
		_ = guard.Process.Kill()
		<-done
	}
}

// orphanPoll is how often a test binary checks that the go command that
// started it is still there.
const orphanPoll = 200 * time.Millisecond

// holdInitEnv, when set to a path, makes init wait until that path is
// removed before it decides whether it is already orphaned. Tests use it
// to kill the parent during init.
const holdInitEnv = "JAGO_CHILD_HOLD_INIT"

func init() {
	// Before the test-orphan poll. A re-exec'd guard must not wait on
	// the go command, and must not return into the program it guards.
	if len(os.Args) > 1 && os.Args[1] == guardArg {
		os.Exit(runGuard(os.Args[2:]))
	}
	if !startedByGoTest(os.Args[1:]) {
		return
	}
	if hold := os.Getenv(holdInitEnv); hold != "" {
		_ = os.WriteFile(hold+".pid", []byte(strconv.Itoa(os.Getpid())), 0o644)
		for {
			if _, err := os.Stat(hold); errors.Is(err, os.ErrNotExist) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	parent := os.Getppid()
	// pid 1 is launchd or init. Adopting it as the parent we expect means
	// the poll below never sees a change, and the binary runs forever
	// after the go command has already died.
	if parent <= 1 {
		fmt.Fprintln(os.Stderr, "child: go test is gone; exiting so that nothing it started survives it")
		os.Exit(1)
	}
	exitWhenOrphaned(parent)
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
