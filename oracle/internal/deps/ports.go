// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package deps

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/marcelocantos/jago/internal/child"
)

// Reservation is a TCP port this process has chosen for a program it is
// about to start. Between choosing a free port and the program binding
// it, another oracle process could choose the same one; a lock file per
// port, held while the reservation lives, keeps oracle runs apart.
type Reservation struct {
	Port int
	f    *os.File
}

// ReservePort picks a free port on 127.0.0.1 that no other oracle process
// holds.
func ReservePort() (*Reservation, error) {
	dir := filepath.Join(os.TempDir(), "jago-oracle-ports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for range 100 {
		port, err := FreePort()
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(filepath.Join(dir, strconv.Itoa(port)+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			return nil, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			f.Close()
			continue
		}
		return &Reservation{Port: port, f: f}, nil
	}
	return nil, fmt.Errorf("no free port that another oracle run does not hold")
}

// Release gives the port back.
func (r *Reservation) Release() {
	if r.f != nil {
		syscall.Flock(int(r.f.Fd()), syscall.LOCK_UN)
		r.f.Close()
		r.f = nil
	}
}

// ListenerOwned reports whether the process listening on port belongs to
// the process group pgid. known is false when it cannot be told (no
// lsof); the caller then has no evidence either way.
func ListenerOwned(port, pgid int) (owned, known bool, owners []int) {
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		return false, false, nil
	}
	out, err := child.Command(lsof, "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-t").Output()
	if err != nil && len(out) == 0 {
		return false, true, nil
	}
	for _, f := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(f)
		if err != nil {
			continue
		}
		owners = append(owners, pid)
		if g, err := syscall.Getpgid(pid); err == nil && g == pgid {
			owned = true
		}
	}
	return owned, true, owners
}
