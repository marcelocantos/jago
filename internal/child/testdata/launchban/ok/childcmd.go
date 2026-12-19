// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package allowed

import "github.com/marcelocantos/jago/internal/child"

func throughChild() {
	child.Command("true")
	child.CommandContext(nil, "true")
}
