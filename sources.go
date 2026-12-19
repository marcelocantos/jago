// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago

import "embed"

// ConverterSources are the files cmd/jago is compiled from, taken at
// compile time, so a digest of them describes the running binary and
// not whatever is on disk beside it. The runtime packs are not listed,
// only the file that embeds them: rt.Sources has the rest.
//
// The list is wider than the binary needs (whole directories, tests
// included; the digest drops tests and testdata). It must never be
// narrower: TestConverterSourcesCoverTheBinary holds it to
// `go list -deps ./cmd/jago`, so a package or an embedded file this
// misses fails that test.
//
//go:embed go.mod go.sum jago.go sources.go
//go:embed cmd/jago/*.go cmd/jago/help-agent.md
//go:embed internal/*/*.go
//go:embed internal/cut/java internal/frontend/java internal/gen/support
//go:embed internal/witness/java internal/witness/jackson2 internal/witness/jackson3
//go:embed internal/witness/mvc internal/witness/validation internal/witness/views
//go:embed packs rt/embed.go
var ConverterSources embed.FS
