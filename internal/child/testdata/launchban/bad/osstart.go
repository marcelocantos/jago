// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package banned

import "os"

func launchOS() {
	os.StartProcess("true", []string{"true"}, nil)
}
