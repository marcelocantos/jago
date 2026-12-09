// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/decisions"
)

func init() {
	commands["plan"] = command{"say which operations convert and which questions are open", runPlan}
	commands["decide"] = command{"record risk-free decisions for open questions", runDecide}
}

// errQuestions is returned when a build stops at open decision points.
type errQuestions struct{ n int }

func (e errQuestions) Error() string {
	return fmt.Sprintf("%d open decision points: answer them in the decisions file (the questions are in the plan)", e.n)
}

func runPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	out := fs.String("o", "", "write the plan to this file (default: standard output)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago plan [-o FILE] <jago.yaml>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("plan: one manifest is required")
	}
	m, err := build.LoadManifest(fs.Arg(0))
	if err != nil {
		return err
	}
	st, err := build.MakePlan(m, version)
	if err != nil {
		return err
	}
	data, _ := json.MarshalIndent(st.Plan, "", "  ")
	data = append(data, '\n')
	if *out == "" {
		os.Stdout.Write(data)
	} else if err := os.WriteFile(*out, data, 0o644); err != nil {
		return err
	}
	if n := len(st.Plan.Questions); n > 0 {
		return errQuestions{n}
	}
	return nil
}

func runDecide(args []string) error {
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	by := fs.String("by", "", "who is deciding (required)")
	reason := fs.String("reason", "", "why (required)")
	keep := fs.Bool("keep-open-on-java", false, "answer every open operation question with keep-on-java")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago decide -keep-open-on-java -by WHO -reason WHY <jago.yaml>")
		fmt.Fprintln(fs.Output(), "Only the risk-free keep-on-java kind can be recorded here. Other kinds are written by hand and need oracle evidence.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 || !*keep || *by == "" || *reason == "" {
		fs.Usage()
		return fmt.Errorf("decide: a manifest, -keep-open-on-java, -by and -reason are required")
	}
	m, err := build.LoadManifest(fs.Arg(0))
	if err != nil {
		return err
	}
	st, err := build.MakePlan(m, version)
	if err != nil {
		return err
	}
	path := m.Path(m.Decisions)
	file, err := decisions.Load(path)
	if err != nil {
		return err
	}
	open := map[string]decisions.Question{}
	for _, q := range st.Plan.Questions {
		open[q.ID] = q
	}
	n := 0
	// A voided or refused decision is replaced; others are kept.
	var kept []decisions.Decision
	for _, d := range file.Decisions {
		if _, again := open[d.ID]; !again {
			kept = append(kept, d)
		}
	}
	file.Decisions = kept
	for _, q := range st.Plan.Questions {
		permitted := false
		for _, k := range q.Permitted {
			permitted = permitted || k == decisions.KindKeepOnJava
		}
		if !permitted {
			continue
		}
		file.Decisions = append(file.Decisions, decisions.Decision{ID: q.ID, Kind: decisions.KindKeepOnJava, Fingerprint: q.Fingerprint, By: *by, Reason: *reason})
		n++
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := file.Save(path); err != nil {
		return err
	}
	fmt.Printf("recorded %d keep-on-java decisions in %s\n", n, path)
	return nil
}
