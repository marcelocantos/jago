// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
)

func init() {
	commands["ops"] = command{"list raw operation declarations (unchecked; use try for assessment)", runOps}
}

func runOps(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: jago ops <app.jar> (unchecked; use jago try for assessment)")
	}
	if err := requireExecutable(args[0]); err != nil {
		return err
	}
	app, err := appjar.Load(args[0], nil)
	if err != nil {
		return err
	}
	if len(app.Skipped) > 0 {
		return fmt.Errorf("could not read %s; use jago try for an assessment with diagnostics", app.Skipped[0])
	}
	fmt.Fprintln(os.Stderr, "jago ops: unchecked static declarations; use jago try for the assessment.")
	ix := &spring.Index{App: app}
	ops := ix.Operations()
	if ops == nil {
		ops = []spring.Operation{}
	}
	data, _ := json.MarshalIndent(ops, "", "  ")
	fmt.Println(string(data))
	return nil
}
