// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"os"
	"path/filepath"
)

// inputsFlag adds -inputs, which sets JAGO_INPUTS: the root that the
// pilots' manifests name their jars, checkouts and outputs under
// (pilots/README.md).
func inputsFlag(fs *flag.FlagSet) func() error {
	dir := fs.String("inputs", "", "set JAGO_INPUTS, the root a manifest's ${JAGO_INPUTS} paths name")
	return func() error {
		if *dir == "" {
			return nil
		}
		abs, err := filepath.Abs(*dir)
		if err != nil {
			return err
		}
		return os.Setenv("JAGO_INPUTS", abs)
	}
}
