// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build darwin

package child

import "golang.org/x/sys/unix"

// darwinZombie is SZOMB in sys/proc.h. x/sys does not name it.
// A command in this state has exited and has not been reaped, so its
// pid cannot have been reused. NOTE_EXIT is edge-triggered and is missed
// when the filter is added after the exit, which a short command does.
const darwinZombie = 5

func waitWake(pid, deathFd, notifyFd int) (wake, error) {
	if childExited(pid) {
		return wake{
			exited: true,
			death:  fdReady(deathFd),
			ready:  notifyFd >= 0 && fdReady(notifyFd),
		}, nil
	}
	kq, err := unix.Kqueue()
	if err != nil {
		return wake{}, err
	}
	defer unix.Close(kq)

	changes := []unix.Kevent_t{procChange(pid), readChange(deathFd)}
	if notifyFd >= 0 {
		changes = append(changes, readChange(notifyFd))
	}
	events := make([]unix.Kevent_t, len(changes))
	zero := unix.Timespec{}
	var n int
	var w wake
	for {
		n, err = unix.Kevent(kq, changes, events, &zero)
		w, err = collectWake(n, err, events, deathFd, notifyFd)
		if err == unix.EINTR {
			continue
		}
		break
	}
	if err != nil {
		return wake{}, err
	}
	// The filter is in now. An exit in the gap before this check would
	// be missed by NOTE_EXIT, so the zombie state is what counts.
	if childExited(pid) {
		w.exited = true
	}
	if w.any() {
		return w, nil
	}
	for {
		n, err = unix.Kevent(kq, nil, events, nil)
		w, err = collectWake(n, err, events, deathFd, notifyFd)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return wake{}, err
		}
		if childExited(pid) {
			w.exited = true
		}
		if w.any() {
			return w, nil
		}
	}
}

func (w wake) any() bool { return w.exited || w.death || w.ready }

func procChange(pid int) unix.Kevent_t {
	return unix.Kevent_t{
		Ident:  uint64(pid),
		Filter: unix.EVFILT_PROC,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
		Fflags: unix.NOTE_EXIT,
	}
}

func readChange(fd int) unix.Kevent_t {
	return unix.Kevent_t{
		Ident:  uint64(fd),
		Filter: unix.EVFILT_READ,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
	}
}

func collectWake(n int, err error, events []unix.Kevent_t, deathFd, notifyFd int) (wake, error) {
	if err == unix.EINTR {
		return wake{}, err
	}
	if err != nil {
		return wake{}, err
	}
	var w wake
	for i := 0; i < n; i++ {
		ev := events[i]
		if ev.Flags&unix.EV_ERROR != 0 {
			// The process can exit between the snapshot and the filter.
			errno := unix.Errno(ev.Data)
			if ev.Filter == unix.EVFILT_PROC && (errno == unix.ESRCH || errno == unix.ENOENT) {
				w.exited = true
				continue
			}
			return wake{}, errno
		}
		switch ev.Filter {
		case unix.EVFILT_PROC:
			w.exited = true
		case unix.EVFILT_READ:
			switch int(ev.Ident) {
			case deathFd:
				w.death = true
			default:
				if notifyFd >= 0 && int(ev.Ident) == notifyFd {
					w.ready = true
				}
			}
		}
	}
	return w, nil
}

func childExited(pid int) bool {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return false
	}
	return info.Proc.P_stat == darwinZombie
}

func fdReady(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, 0)
	return err == nil && n > 0 && fds[0].Revents&(unix.POLLIN|unix.POLLHUP) != 0
}
