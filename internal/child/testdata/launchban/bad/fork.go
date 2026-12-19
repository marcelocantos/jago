// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import "syscall"

func launchFork() {
	syscall.ForkExec("true", []string{"true"}, nil)
}
