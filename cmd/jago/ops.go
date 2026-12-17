// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
)

func init() {
	commands["ops"] = command{"list the operations (entry points) an application declares", runOps}
}

func runOps(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: jago ops <app.jar>")
	}
	if err := requireExecutable(args[0]); err != nil {
		return err
	}
	app, err := appjar.Load(args[0], nil)
	if err != nil {
		return err
	}
	ix := &spring.Index{App: app}
	ops := ix.Operations()
	if ops == nil {
		ops = []spring.Operation{}
	}
	data, _ := json.MarshalIndent(ops, "", "  ")
	fmt.Println(string(data))
	return nil
}
