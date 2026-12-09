// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package rt embeds the runtime packs' sources so the transpiler can
// copy them into each generated module.
package rt

import "embed"

// Sources holds every Go file of the runtime packs, up to four
// directories deep. Tests and test data are filtered out when copying.
//
//go:embed */*.go */*/*.go */*/*/*.go
var Sources embed.FS
