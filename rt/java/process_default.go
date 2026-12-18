// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

// ProcessDefault marks a read of a process default: a value the program
// takes from its host rather than from its inputs (the default locale,
// the default time zone, a log level, a system property, an environment
// variable). Every function that reads one calls it, naming what it
// reads, and nothing else reads those values (TestProcessDefaultsHaveOneSource).
//
// Temporal workflow code must not see such a value: the host can differ
// between a run and its replay, and between the JVM and Go. The mark
// does two things. At run time it fails on a thread bound to a workflow.
// Before that, packs derives `workflow: forbidden` for every model
// member whose Go reaches it through static calls (packs/process_defaults.txt),
// so jago try refuses the member by name (docs/design/temporal.md
// section 5).
func ProcessDefault(what string) { nondeterministic(what) }
