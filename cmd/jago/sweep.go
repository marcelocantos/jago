// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["sweep"] = command{"list every point where code can enter or be chosen by name", runSweep}
}

func runSweep(args []string) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	out := fs.String("o", "", "write the report to this file (default: standard output)")
	summary := fs.Bool("summary", false, "print only the summary")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago sweep [flags] <app.jar | classes directory> [dependency.jar ...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() < 1 {
		fs.Usage()
		return fmt.Errorf("sweep: no application given")
	}
	rep, err := sweepApp(fs.Arg(0), fs.Args()[1:])
	if err != nil {
		return err
	}
	var v any = rep
	if *summary {
		v = rep.Summary
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(*out, data, 0o644)
}

func sweepApp(path string, extra []string) (*sweep.Report, error) {
	app, err := appjar.Load(path, extra)
	if err != nil {
		return nil, err
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return nil, err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return nil, err
	}
	return sweep.Run(app, cat, model), nil
}
