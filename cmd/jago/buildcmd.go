// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/marcelocantos/jago/internal/build"
)

func init() {
	commands["build"] = command{"convert the operations that close to Go; the rest stay on Java behind the binary", runBuild}
}

func runBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	inputs := inputsFlag(fs)
	provisional := fs.Bool("provisional", false, "honour replacement and assertion decisions that have no accepted oracle evidence; the output and the binary's startup banner say so")
	out := fs.String("o", "", "output directory (default: the manifest's output)")
	work := fs.String("work", "", "work directory for the source front end (default: <output>.work)")
	planOut := fs.String("plan", "", "also write the plan, with every open question, to this file")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago build [-provisional] [-o DIR] [-work DIR] [-plan FILE] <jago.yaml>")
		fmt.Fprintln(fs.Output(), "Stops with the open questions (exit 3) when a decision point has no answer in the decisions file; writes no Go then.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if err := inputs(); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("build: one manifest is required")
	}
	m, err := build.LoadManifest(fs.Arg(0))
	if err != nil {
		return err
	}
	res, err := build.Build(m, &build.Options{Version: version, Provisional: *provisional, Output: *out, Work: *work})
	var qe *build.QuestionsError
	if res != nil && res.State != nil && res.State.Plan != nil {
		fmt.Fprintf(os.Stderr, "jago: build identity %s\n", res.State.Plan.Identity)
		data, _ := json.MarshalIndent(res.State.Plan, "", "  ")
		data = append(data, '\n')
		if *planOut != "" {
			if werr := os.WriteFile(*planOut, data, 0o644); werr != nil {
				return werr
			}
		}
		if errors.As(err, &qe) {
			os.Stdout.Write(data)
			fmt.Fprintln(os.Stderr, "jago: "+err.Error())
			os.Exit(3)
		}
	}
	if err != nil {
		return err
	}
	p := res.State.Plan
	fmt.Printf("%s: %d operations\n", p.Application, len(p.Operations))
	for _, op := range p.Operations {
		fmt.Printf("  %-4s %-50s %s\n", op.Lane, op.Name, op.Reason)
	}
	kinds := make([]string, 0, len(p.Decisions.ByKind))
	for k := range p.Decisions.ByKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	fmt.Printf("decisions honoured: %d (", p.Decisions.Total)
	for i, k := range kinds {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Printf("%s %d", k, p.Decisions.ByKind[k])
	}
	fmt.Println(")")
	fmt.Printf("build identity: %s\n", res.Identity)
	if len(p.Decisions.Provisional) > 0 {
		fmt.Printf("PROVISIONAL: %d risky decisions honoured without passing evidence\n", len(p.Decisions.Provisional))
	}
	fmt.Printf("output: %s (digest %s)\n", res.Dir, res.Digest)
	if res.Binary != "" {
		fmt.Printf("binary: %s\n", res.Binary)
	}
	return nil
}
