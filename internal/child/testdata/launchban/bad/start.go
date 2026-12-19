// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import "os/exec"

func launchStart(c *exec.Cmd) {
	c.Start()
	c.Run()
	c.Output()
	c.CombinedOutput()
}
