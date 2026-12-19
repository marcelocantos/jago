// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package allowed

import "os/exec"

func shadowed() {
	exec := struct {
		Command        func(string, ...string)
		CommandContext func(string)
		Start          func()
	}{}
	exec.Command("true")
	exec.CommandContext("true")
	exec.Start()
	_ = realExec()
}

func realExec() string { return exec.ErrNotFound.Error() }
