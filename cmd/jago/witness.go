// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/witness"
)

func init() {
	commands["witness"] = command{"boot the real application and record what Spring decided", runWitness}
}

func runWitness(args []string) error {
	fs := flag.NewFlagSet("witness", flag.ContinueOnError)
	work := fs.String("work", "", "work directory (required)")
	out := fs.String("o", "", "write the facts to this file (default: standard output)")
	config := fs.String("config", "", "the reference configuration's name, recorded in the facts (jago build checks it)")
	var describe multiFlag
	fs.Var(&describe, "describe", "a JSON type (canonical name) to describe besides the handlers' body types (repeatable)")
	timeout := fs.Duration("timeout", 0, "bound on the boot (default 3m)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago witness -work DIR [-o FILE] [-config NAME] [-describe TYPE]... <app.jar> [application arguments ...]")
		fmt.Fprintln(fs.Output(), "The environment of this command is the application's; `jago build` reads one facts file per reference configuration.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() < 1 || *work == "" {
		fs.Usage()
		return fmt.Errorf("witness: an application jar and -work are required")
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		return err
	}
	facts, err := witness.Boot(context.Background(), &witness.Args{Jar: fs.Arg(0), WorkDir: *work, AppArgs: fs.Args()[1:], Config: *config, Describe: describe, Timeout: *timeout})
	if err != nil {
		return err
	}
	data, _ := json.MarshalIndent(facts, "", " ")
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(*out, data, 0o644)
}

