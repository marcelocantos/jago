// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package child

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func shells() []string {
	out := []string{"/bin/sh"}
	if _, err := os.Stat("/bin/dash"); err == nil {
		out = append(out, "/bin/dash")
	}
	return out
}

// survivors are processes whose command line contains marker and is not
// the guard (the guard's argv contains jago-child-guard).
func survivors(t *testing.T, marker string) []int {
	t.Helper()
	out, err := exec.Command("ps", "-ax", "-o", "pid=", "-o", "command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, marker) || strings.Contains(line, "jago-child-guard") {
			continue
		}
		fields := strings.Fields(line)
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		if pid == os.Getpid() {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

func requireNoMarker(t *testing.T, marker string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var left []int
	for {
		left = survivors(t, marker)
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	again := survivors(t, marker)
	for _, pid := range again {
		stamp, ok := procStamp(pid)
		if ok {
			_ = signalIfSame(pid, stamp, syscall.SIGKILL)
		}
	}
	t.Fatalf("command %s still running: %v", marker, again)
}

func TestGuardReadyBeforeCommand(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			marker := fmt.Sprintf("jago-child-ready-%d", os.Getpid())
			for range 10 {
				c := Command("/bin/sh", "-c", "echo "+marker+"; sleep 30")
				c.useShell = sh
				if err := c.Start(); err != nil {
					t.Fatal(err)
				}
				// Start has returned, so the trap is in. SIGTERM must not
				// kill the guard and leave the command behind.
				guard := c.Pgid()
				if err := syscall.Kill(guard, syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
				if !alive(guard) {
					c.release()
					t.Fatal("SIGTERM killed the guard after it reported ready")
				}
				if err := c.Kill(); err != nil {
					t.Fatal(err)
				}
				_ = c.Wait()
				requireNoMarker(t, marker)
			}
		})
	}
}

func TestGuardExitBeforeReadyFailsClosed(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			marker := fmt.Sprintf("jago-child-closed-%d-%s", os.Getpid(), filepath.Base(sh))
			c := Command("/bin/sh", "-c", "echo "+marker+"; sleep 30")
			c.useShell = sh
			// Sleep long enough that the signal lands before the trap.
			c.useScript = "sleep 2\n" + groupScript
			c.pause = func(stage string, pid int) {
				if stage == "guard-started" {
					_ = syscall.Kill(pid, syscall.SIGTERM)
				}
			}
			if err := c.Start(); err == nil {
				c.Kill()
				c.Wait()
				t.Fatal("Start succeeded after the guard was killed")
			}
			time.Sleep(50 * time.Millisecond)
			if got := survivors(t, marker); len(got) > 0 {
				t.Fatalf("command ran without a guard: %v", got)
			}
		})
	}
}

func TestSameGroupDiesDuringStart(t *testing.T) {
	if os.Getenv("JAGO_CHILD_DIE") != "" {
		dieDuringStart()
		return
	}
	for _, sh := range shells() {
		for _, stage := range []string{"same-ready", "same-go", "same-armed"} {
			t.Run(filepath.Base(sh)+"/"+stage, func(t *testing.T) {
				marker := fmt.Sprintf("jago-child-die-%s-%s-%d", filepath.Base(sh), stage, time.Now().UnixNano())
				cmd := exec.Command(os.Args[0], "-test.run=^TestSameGroupDiesDuringStart$", "-test.paniconexit0")
				cmd.Env = append(os.Environ(),
					"JAGO_CHILD_DIE="+stage,
					"JAGO_CHILD_MARKER="+marker,
					"JAGO_CHILD_SHELL="+sh,
				)
				out, err := cmd.CombinedOutput()
				var exit *exec.ExitError
				if err == nil || !errors.As(err, &exit) || exit.Exited() {
					t.Fatalf("helper quit before it was killed (%v):\n%s", err, out)
				}
				requireNoMarker(t, marker)
			})
		}
	}
}

func dieDuringStart() {
	marker := os.Getenv("JAGO_CHILD_MARKER")
	stage := os.Getenv("JAGO_CHILD_DIE")
	// The loop stays in this process, so killing it does not leave a child.
	c := Command("/bin/sh", "-c", "while :; do :; done # "+marker)
	c.SameGroup = true
	c.useShell = os.Getenv("JAGO_CHILD_SHELL")
	c.pause = func(got string, _ int) {
		if got == stage {
			// SIGKILL can be delivered to another thread first. Do not
			// continue into the launch on this one.
			syscall.Kill(os.Getpid(), syscall.SIGKILL)
			select {}
		}
	}
	if err := c.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c.Kill()
	c.Wait()
	os.Exit(0)
}

func TestSameGroupPipesAndGroup(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			c := Command("/bin/sh", "-c", "echo out; echo err >&2; exit 3")
			c.SameGroup = true
			c.useShell = sh
			out, err := c.Output()
			var exit *exec.ExitError
			if string(out) != "out\n" || !errors.As(err, &exit) || exit.ExitCode() != 3 || string(exit.Stderr) != "err\n" {
				t.Fatalf("Output: %q, %v", out, err)
			}
			marker := fmt.Sprintf("jago-child-group-%d-%s", os.Getpid(), filepath.Base(sh))
			c = Command("/bin/sh", "-c", "while :; do :; done # "+marker)
			c.SameGroup = true
			c.useShell = sh
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { c.Kill(); c.Wait() })
			pid := c.Process.Pid
			if g, err := syscall.Getpgid(pid); err != nil || g != syscall.Getpgrp() {
				t.Fatalf("group %d, %v; want %d", g, err, syscall.Getpgrp())
			}
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			extra := Command("/bin/sh", "-c", "cat <&3", "sh")
			extra.SameGroup = true
			extra.useShell = sh
			extra.ExtraFiles = []*os.File{r}
			var buf bytes.Buffer
			extra.Stdout = &buf
			if err := extra.Start(); err != nil {
				t.Fatal(err)
			}
			r.Close()
			if _, err := w.Write([]byte("xyz")); err != nil {
				t.Fatal(err)
			}
			w.Close()
			if err := extra.Wait(); err != nil || buf.String() != "xyz" {
				t.Fatalf("extra fd: %q %v", buf.String(), err)
			}
			if err := c.Kill(); err != nil {
				t.Fatal(err)
			}
			_ = c.Wait()
			requireNoMarker(t, marker)
		})
	}
}

func TestSignalIfSameLeavesAReapedPid(t *testing.T) {
	c := Command("/bin/sleep", "30")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	pid := c.Process.Pid
	stamp, ok := procStamp(pid)
	if !ok || !signalIfSame(pid, stamp, 0) {
		t.Fatalf("live process stamp %q ok %v", stamp, ok)
	}
	if err := c.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = c.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for signalIfSame(pid, stamp, 0) {
		if time.Now().After(deadline) {
			t.Fatal("reaped process still matches its stamp")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if signalIfSame(pid, stamp, syscall.SIGKILL) {
		t.Fatal("cleanup signaled a pid that is no longer the child")
	}
}

func TestOrphanAtInit(t *testing.T) {
	dir := t.TempDir()
	hold := filepath.Join(dir, "hold")
	if err := os.WriteFile(hold, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	errFile := filepath.Join(dir, "err")
	f, err := os.Create(errFile)
	if err != nil {
		t.Fatal(err)
	}
	// The shell stays the parent. Killing it reparents the binary to pid 1
	// while init is still waiting on the hold file.
	script := `"$@" & echo $! > "$PIDFILE"; wait`
	pidFile := filepath.Join(dir, "child")
	cmd := exec.Command("/bin/sh", "-c", script, "sh", os.Args[0], "-test.run=^TestOrphanAtInitHelper$", "-test.paniconexit0")
	cmd.Env = append(os.Environ(), holdInitEnv+"="+hold, "PIDFILE="+pidFile)
	cmd.Stdout, cmd.Stderr = f, f
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pidText := waitFile(t, hold+".pid")
	helper, err := strconv.Atoi(strings.TrimSpace(string(pidText)))
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	reparentBy := time.Now().Add(5 * time.Second)
	for {
		ppid, ok := parentOf(t, helper)
		if ok && ppid <= 1 {
			break
		}
		if time.Now().After(reparentBy) {
			t.Fatalf("helper %d parent is %d (known %v)", helper, ppid, ok)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	exitBy := time.Now().Add(5 * time.Second)
	for alive(helper) {
		if time.Now().After(exitBy) {
			t.Fatalf("helper %d ran on after its parent was pid 1", helper)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = cmd.Wait()
	_ = f.Close()
	msg, _ := os.ReadFile(errFile)
	if !bytes.Contains(msg, []byte("go test is gone")) {
		t.Fatalf("stderr:\n%s", msg)
	}
}

func TestOrphanAtInitHelper(t *testing.T) {
	if os.Getenv(holdInitEnv) == "" {
		t.Skip()
	}
	t.Fatal("init should have exited")
}

func parentOf(t *testing.T, pid int) (int, bool) {
	t.Helper()
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "ppid=").Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	return n, true
}

// TestSameGroupTermStopsIt is the service stop. The guard ignores TERM so
// a signal aimed at this process's group does not tear the guard down;
// the command itself must still die.
func TestSameGroupTermStopsIt(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			c := Command("/bin/sleep", "30")
			c.SameGroup = true
			c.useShell = sh
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			pid := c.Process.Pid
			if err := c.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.Wait() }()
			select {
			case err := <-done:
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 128+int(syscall.SIGTERM) {
					t.Fatalf("Wait: %v", err)
				}
			case <-time.After(2 * time.Second):
				_ = c.Kill()
				<-done
				t.Fatal("SIGTERM did not stop the command")
			}
			requireGone(t, []int{pid})
		})
	}
}

// TestSameGroupStdin is the command's standard input. A background job
// in the guard used to have its input replaced with /dev/null.
func TestSameGroupStdin(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			c := Command("/bin/cat")
			c.SameGroup = true
			c.useShell = sh
			c.Stdin = bytes.NewReader([]byte("hello\n"))
			out, err := c.Output()
			if err != nil || string(out) != "hello\n" {
				t.Fatalf("stdin: %q %v", out, err)
			}
		})
	}
}

// TestSameGroupReapedPidIsNotSignaled closes the death pipe after the
// command has been reaped and after a new process owns its pid. The
// guard must not signal that process.
func TestSameGroupReapedPidIsNotSignaled(t *testing.T) {
	for _, sh := range shells() {
		t.Run(sh, func(t *testing.T) {
			dir := t.TempDir()
			hold := filepath.Join(dir, "hold")
			c := Command("/bin/true")
			c.SameGroup = true
			c.useShell = sh
			c.Env = append(os.Environ(), "JAGO_CHILD_AFTER_REAP_HOLD="+hold)
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				os.Remove(hold)
				c.hold.Close()
				c.Wait()
			})
			text := waitFile(t, hold)
			pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
			if err != nil {
				t.Fatal(err)
			}
			sleeper, burn := reusePID(t, dir, pid)
			t.Cleanup(func() {
				_ = syscall.Kill(sleeper, syscall.SIGKILL)
				_ = syscall.Kill(burn, syscall.SIGKILL)
			})
			stamp, ok := procStamp(sleeper)
			if !ok {
				t.Fatal("reused pid has no stamp")
			}
			// Parent death, after the pid belongs to the sleeper.
			if err := c.hold.Close(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(300 * time.Millisecond)
			got, ok := procStamp(sleeper)
			state := pidState(sleeper)
			if !ok || got != stamp || strings.Contains(state, "Z") || state == "" {
				t.Fatalf("pid %d was signaled after reuse (stamp %q -> %q, known %v, state %q)", sleeper, stamp, got, ok, state)
			}
			os.Remove(hold)
		})
	}
}

// reusePID returns a live process whose pid is target, and the burner
// that forked it. The burner is paused so it does not exit and take the
// sleeper with it.
func reusePID(t *testing.T, dir string, target int) (sleeper, burn int) {
	t.Helper()
	src := filepath.Join(dir, "burn.c")
	bin := filepath.Join(dir, "burn")
	if err := os.WriteFile(src, []byte(burnSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cc", "-O2", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, strconv.Itoa(target))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 32)
	n, err := out.Read(buf)
	if err != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil || pid != target {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatalf("burner: %q", buf[:n])
	}
	// The sleeper left this group after printing. Stop the burners.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return pid, cmd.Process.Pid
}

func pidState(pid int) string {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "state=").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

const burnSource = `#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <sys/wait.h>

static int target;

static void worker(void) {
	for (;;) {
		pid_t p = fork();
		if (p < 0) _exit(1);
		if (p == 0) {
			if (getpid() == target) {
				/* Leave the burner group before announcing, so the
				   test can stop the burners without killing us. */
				setpgid(0, 0);
				printf("%d\n", (int)getpid());
				fflush(stdout);
				for (;;) pause();
			}
			_exit(0);
		}
		if (p == target) {
			for (;;) pause();
		}
		waitpid(p, 0, 0);
	}
}

int main(int argc, char **argv) {
	int i;
	if (argc != 2) return 2;
	target = atoi(argv[1]);
	for (i = 0; i < 7; i++) {
		pid_t w = fork();
		if (w < 0) return 1;
		if (w == 0) worker();
	}
	worker();
	return 0;
}
`

func waitFile(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
			return b
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing wrote %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
