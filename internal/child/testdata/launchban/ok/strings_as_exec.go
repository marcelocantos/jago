// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package allowed

import exec "strings"

func stringsNamedExec() {
	_ = exec.Contains("exec.Command", "Command")
	_ = exec.Contains("exec.Cmd{}", "Cmd")
}
