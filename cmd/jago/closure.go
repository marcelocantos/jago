// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["closure"] = command{"inspect raw closure analysis (unchecked; use try for assessment)", runClosure}
}

func runClosure(args []string) error {
	fs := flag.NewFlagSet("closure", flag.ContinueOnError)
	witness := fs.String("jpa-witness", "", "Spring/Hibernate read facts for this jar and profile")
	brief := fs.Bool("brief", false, "one line per operation")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: jago closure [-brief] [-jpa-witness FILE] <app.jar> (unchecked; use jago try for assessment)")
	}
	if err := requireExecutable(fs.Arg(0)); err != nil {
		return err
	}
	app, err := appjar.Load(fs.Arg(0), nil)
	if err != nil {
		return err
	}
	if len(app.Skipped) > 0 {
		return fmt.Errorf("could not read %s; use jago try for an assessment with diagnostics", app.Skipped[0])
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return err
	}
	an := closure.New(app, cat, model)
	if *witness != "" {
		an.JPA, err = jparead.Load(app, fs.Arg(0), *witness)
		if err != nil {
			return err
		}
	}
	var results []*closure.Result
	for _, op := range an.Ix.Operations() {
		results = append(results, an.Analyze(op))
	}
	if results == nil {
		results = []*closure.Result{}
	}
	fmt.Fprintln(os.Stderr, "jago closure: unchecked static closure; use jago try for the assessment.")
	if *brief {
		if len(results) == 0 {
			fmt.Println("0 operations")
			return nil
		}
		for _, r := range results {
			first := "closes"
			if r.First != nil {
				first = fmt.Sprintf("first blocker: %s %s", r.First.Kind, r.First.Name)
				if r.First.Reason != "" {
					first += " (" + r.First.Reason + ")"
				}
			}
			fmt.Printf("%-50s methods=%-3d blockers=%-3d %s\n", r.Operation.Name, len(r.Methods), len(r.Blockers), first)
		}
		return nil
	}
	data, _ := json.MarshalIndent(results, "", "  ")
	fmt.Println(string(data))
	return nil
}
