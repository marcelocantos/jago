// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build darwin

package child

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func procStamp(pid int) (string, bool) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || k.Proc.P_pid != int32(pid) {
		return "", false
	}
	tv := k.Proc.P_starttime
	return fmt.Sprintf("%d.%d", tv.Sec, tv.Usec), true
}
