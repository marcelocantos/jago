// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import "syscall"

func launchSysExec() {
	syscall.Exec("true", []string{"true"}, nil)
}
