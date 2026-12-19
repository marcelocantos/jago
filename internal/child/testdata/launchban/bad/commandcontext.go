// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import (
	"context"
	"os/exec"
)

func launchCommandContext() {
	exec.CommandContext(context.Background(), "true")
}
