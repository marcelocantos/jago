// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package build

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// stamp is what the file system says about a file or directory that any
// write to it changes. The change time is the part no program can set:
// a file changed and then put back keeps its bytes and its modification
// time, and not this.
func stamp(path string) (string, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	s := describe(&st)
	// A link pointed elsewhere and back leaves its target as it was:
	// the link has a stamp of its own.
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		if err := unix.Stat(path, &st); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		s += " -> " + describe(&st)
	}
	return s, nil
}

func describe(st *unix.Stat_t) string {
	return fmt.Sprintf("%d:%d %o %d %d.%09d %d.%09d", st.Dev, st.Ino, st.Mode, st.Size, st.Mtim.Sec, st.Mtim.Nsec, st.Ctim.Sec, st.Ctim.Nsec)
}
