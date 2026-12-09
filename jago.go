// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jago holds what the transpiler embeds from the repository
// root: the module files that every generated module starts from.
package jago

import _ "embed"

// GoMod and GoSum are jago's own module files. A generated module
// carries a copy of the runtime packs, so it needs the same
// dependencies at the same versions.
//
//go:embed go.mod
var GoMod string

//go:embed go.sum
var GoSum string

// ModulePath is jago's module path, which generated code's imports of
// the runtime packs are rewritten from.
const ModulePath = "github.com/marcelocantos/jago"
