// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package child

import (
	"bytes"
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// waitWake waits until the command can be reaped, the parent dies, or
// the trampoline has reset signals. A pidfd makes the exit readable.
// Where pidfds are missing, a short poll is paired with the zombie
// mark in /proc so a command that has already exited is reaped and not
// signalled.
func waitWake(pid, deathFd, notifyFd int) (wake, error) {
	pfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		if errors.Is(err, unix.ESRCH) {
			return wake{exited: true, death: pipeReady(deathFd), ready: notifyFd >= 0 && pipeReady(notifyFd)}, nil
		}
		return waitWakePoll(pid, deathFd, notifyFd)
	}
	defer unix.Close(pfd)
	for {
		fds := []unix.PollFd{
			{Fd: int32(pfd), Events: unix.POLLIN},
			{Fd: int32(deathFd), Events: unix.POLLIN},
		}
		if notifyFd >= 0 {
			fds = append(fds, unix.PollFd{Fd: int32(notifyFd), Events: unix.POLLIN})
		}
		_, err := unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return wake{}, err
		}
		w := wake{
			exited: pipeEvent(fds[0].Revents),
			death:  pipeEvent(fds[1].Revents),
		}
		if notifyFd >= 0 {
			w.ready = pipeEvent(fds[2].Revents)
		}
		if w.exited || w.death || w.ready {
			return w, nil
		}
	}
}

func waitWakePoll(pid, deathFd, notifyFd int) (wake, error) {
	for {
		w := wake{exited: linuxZombie(pid)}
		fds := []unix.PollFd{{Fd: int32(deathFd), Events: unix.POLLIN}}
		if notifyFd >= 0 {
			fds = append(fds, unix.PollFd{Fd: int32(notifyFd), Events: unix.POLLIN})
		}
		timeout := 50
		if w.exited {
			timeout = 0
		}
		_, err := unix.Poll(fds, timeout)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return wake{}, err
		}
		w.death = pipeEvent(fds[0].Revents)
		if notifyFd >= 0 {
			w.ready = pipeEvent(fds[1].Revents)
		}
		if linuxZombie(pid) {
			w.exited = true
		}
		if w.exited || w.death || w.ready {
			return w, nil
		}
	}
}

func pipeEvent(rev int16) bool {
	return rev&(unix.POLLIN|unix.POLLHUP) != 0
}

func pipeReady(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, 0)
	return err == nil && n > 0 && pipeEvent(fds[0].Revents)
}

// linuxZombie reads /proc/pid/stat. The state is the character after the
// last ")", which is past the command name, so a name containing spaces
// or a ")" does not move it.
func linuxZombie(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	i := bytes.LastIndexByte(b, ')')
	return i >= 0 && i+2 < len(b) && b[i+2] == 'Z'
}
