// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import "os/exec"

func launchLit() {
	_ = exec.Cmd{}
	_ = &exec.Cmd{Path: "true"}
}
