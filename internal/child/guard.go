// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package child

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// afterReapHoldEnv, when set to a path, makes the guard write the
// command's pid after reaping it and wait until that path is removed.
// The test that reuses the pid closes the death pipe during the wait.
// Nothing in the guard is still watching that pipe: the reap already
// happened, and a signal after it would hit whatever now owns the pid.
const afterReapHoldEnv = "JAGO_CHILD_AFTER_REAP_HOLD"

// trampoline is the command's parent for the moment it takes to put
// HUP, INT, QUIT, TERM and PIPE back to their default disposition, and
// to say so on fd 3 before exec. A non-interactive shell cannot change
// a signal it inherited as ignored, so the guard must still be on Go's
// ordinary handlers when it forks: the runtime then puts the default
// disposition back in the child. Extra files arrive on 4 and up and
// move down onto 3 before the command runs. $1 is how many; the rest
// of "$@" is the command.
const trampoline = `trap - HUP INT QUIT TERM PIPE
printf '.\n' >&3 || exit 1
n=$1
shift
i=0
while [ "$i" -lt "$n" ]; do
  from=$((4 + i))
  to=$((3 + i))
  eval "exec $to<&$from $from>&-"
  i=$((i + 1))
done
if [ "$n" -eq 0 ]; then
  exec 3>&-
fi
exec "$@"`

// wake is why the guard stopped waiting. exited means the command has
// died and must be reaped with no signal: it is already a zombie, and a
// signal after the reap would name a different process. death means the
// parent is gone and the command, if it has not exited, has to be
// killed before that reap.
type wake struct {
	exited bool
	death  bool
	ready  bool
}

// runGuard is the SameGroup parent. args are the shell, the extra-file
// count and the command. Status is fd 3 and the death pipe is fd 4,
// from the process that re-exec'd this binary. The exit code is the
// command's, with a signal reported as 128 plus its number.
func runGuard(args []string) int {
	if len(args) < 3 {
		return 1
	}
	shell := args[0]
	n, err := strconv.Atoi(args[1])
	if err != nil || n < 0 || n > sameGroupMaxExtra {
		return 1
	}
	cmdArgs := args[2:]

	status := os.NewFile(3, "status")
	death := os.NewFile(4, "death")
	if _, err := io.WriteString(status, "ready\n"); err != nil {
		return 1
	}
	line, err := readFDLine(int(death.Fd()))
	if err != nil || line != "go" {
		return 1
	}
	gone, err := parentGone(int(death.Fd()))
	if err != nil || gone {
		// "go" was the last thing the parent wrote, and its end is
		// already closed. Starting the command now would leave it
		// with nobody waiting to hear it had started.
		return 1
	}

	notifyR, notifyW, err := os.Pipe()
	if err != nil {
		return 1
	}
	extras := make([]*os.File, 1+n)
	extras[0] = notifyW
	for i := 0; i < n; i++ {
		extras[1+i] = os.NewFile(uintptr(5+i), "extra")
	}
	cmd := exec.Command(shell, append([]string{"-c", trampoline, "jago-child-exec", strconv.Itoa(n)}, cmdArgs...)...)
	// nil would replace standard input with /dev/null. The command
	// must see the descriptors this process was given.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = extras
	if err := cmd.Start(); err != nil {
		return 1
	}
	// After the fork, not before. An ignored signal is inherited across
	// exec, and the shell is not allowed to turn it back on. The guard
	// itself must still survive a later SIGTERM to the group.
	signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGPIPE)
	notifyW.Close()
	for _, f := range extras[1:] {
		f.Close()
	}
	// The command has its own copies. Keeping these would hold the
	// pipes open after the command exits.
	dropStdio()

	armed := false
	notifyFd := int(notifyR.Fd())
	for {
		w, err := waitWake(cmd.Process.Pid, int(death.Fd()), notifyFd)
		if err != nil {
			// Not reaped yet, so this pid is still the command.
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return 1
		}
		if w.ready && notifyFd >= 0 {
			notifyFd = -1
			notifyR.Close()
		}
		if !armed && (w.ready || w.exited) {
			if err := writeArmed(status, cmd.Process.Pid); err != nil {
				if !w.exited {
					_ = cmd.Process.Kill()
				}
				_ = cmd.Wait()
				return 1
			}
			armed = true
			status.Close()
		}
		if w.exited {
			err := cmd.Wait()
			holdAfterReap(cmd.Process.Pid)
			return exitStatus(err)
		}
		if w.death {
			// Parent died first. Kill before the reap, never after.
			_ = cmd.Process.Kill()
			err := cmd.Wait()
			if armed {
				holdAfterReap(cmd.Process.Pid)
				return exitStatus(err)
			}
			return 1
		}
	}
}

func writeArmed(w io.Writer, pid int) error {
	_, err := fmt.Fprintf(w, "armed %d\n", pid)
	return err
}

func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			if ws.Exited() {
				return ws.ExitStatus()
			}
		}
	}
	return 1
}

func holdAfterReap(pid int) {
	path := os.Getenv(afterReapHoldEnv)
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		return
	}
	for {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// readFDLine reads one line with no buffering past it, so a later check
// can see whether the write end is still open.
func readFDLine(fd int) (string, error) {
	var buf [16]byte
	n := 0
	var b [1]byte
	for {
		got, err := unix.Read(fd, b[:])
		if err == unix.EINTR {
			continue
		}
		if got == 1 {
			if b[0] == '\n' {
				return string(buf[:n]), nil
			}
			if n == len(buf) {
				return "", errors.New("child guard: line too long")
			}
			buf[n] = b[0]
			n++
			continue
		}
		if err != nil {
			return "", err
		}
		return "", io.EOF
	}
}

// parentGone reports whether the death pipe's write end is closed.
func parentGone(fd int) (bool, error) {
	if err := unix.SetNonblock(fd, true); err != nil {
		return false, err
	}
	defer unix.SetNonblock(fd, false)
	var b [1]byte
	for {
		n, err := unix.Read(fd, b[:])
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN || err == unix.EWOULDBLOCK {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if n == 0 {
			return true, nil
		}
		// The parent only writes "go". Anything further means it is
		// still there; the byte is not part of the protocol.
		return false, nil
	}
}

// dropStdio points 0, 1 and 2 at /dev/null. Closing them would leave
// the runtime with descriptors it still believes are open.
func dropStdio() {
	null, err := os.OpenFile("/dev/null", os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer null.Close()
	for _, fd := range []int{0, 1, 2} {
		_ = unix.Dup2(int(null.Fd()), fd)
	}
}
