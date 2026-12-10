// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/decisions"
)

func init() {
	commands["plan"] = command{"say which operations convert and which questions are open (jago build's plan, without translating)", runPlan}
	commands["decide"] = command{"record risk-free decisions for open questions", runDecide}
}

// errQuestions is returned when a build stops at open decision points.
type errQuestions struct{ n int }

func (e errQuestions) Error() string {
	return fmt.Sprintf("%d open decision points: answer them in the decisions file (the questions are in the plan)", e.n)
}

func runPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	inputs := inputsFlag(fs)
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
	if err := inputs(); err != nil {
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
	// The plan is the build's own, up to the questions: stages 1 to 3
	// (the region changes which code each operation reaches, so a plan
	// of stage 1 alone would show other fingerprints).
	res, err := build.Build(m, &build.Options{Version: version, WiringOnly: true})
	var qe *build.QuestionsError
	if err != nil && !errors.As(err, &qe) {
		return err
	}
	st := res.State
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
	inputs := inputsFlag(fs)
	by := fs.String("by", "", "who is deciding (required)")
	reason := fs.String("reason", "", "why (required with -keep-open-on-java)")
	keep := fs.Bool("keep-open-on-java", false, "answer every open question that permits keep-on-java with keep-on-java")
	provisional := fs.Bool("provisional", false, "ask the questions of a -provisional build (risky decisions honoured without evidence, as jago build -provisional does): a constrain decision's fingerprint covers the converted operations, which differ between the two")
	refresh := fs.Bool("refresh", false, "re-record each voided risk-free decision (keep-on-java, constrain) with the fingerprint its question now carries, keeping its kind, answer and reason; the voided questions are listed. Risky decisions are never refreshed")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago decide [-provisional] (-keep-open-on-java -reason WHY | -refresh) -by WHO <jago.yaml>")
		fmt.Fprintln(fs.Output(), "Only risk-free decisions are recorded here. Other kinds are written by hand and need oracle evidence. The questions are those jago build asks (it stops at them).")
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
	if fs.NArg() != 1 || *keep == *refresh || *by == "" || (*keep && *reason == "") {
		fs.Usage()
		return fmt.Errorf("decide: a manifest, -by and exactly one of -keep-open-on-java (with -reason) or -refresh are required")
	}
	m, err := build.LoadManifest(fs.Arg(0))
	if err != nil {
		return err
	}
	res, err := build.Build(m, &build.Options{Version: version, WiringOnly: true, Provisional: *provisional})
	var qe *build.QuestionsError
	switch {
	case errors.As(err, &qe):
	case err != nil:
		return err
	default:
		fmt.Println("no open questions")
		return nil
	}
	_ = res
	path := m.Path(m.Decisions)
	file, err := decisions.Load(path)
	if err != nil {
		return err
	}
	open := map[string]decisions.Question{}
	for _, q := range qe.Questions {
		open[q.ID] = q
	}
	n := 0
	var kept []decisions.Decision
	for _, d := range file.Decisions {
		q, again := open[d.ID]
		switch {
		case !again:
			kept = append(kept, d)
		case *refresh && q.Voided != nil && decisions.RiskFree(d.Kind) && d.Kind != decisions.KindLowerLane:
			fmt.Printf("refreshed %s (%s): fingerprint %s -> %s\n", d.ID, d.Kind, d.Fingerprint, q.Fingerprint)
			d.Fingerprint, d.By = q.Fingerprint, *by
			kept = append(kept, d)
			delete(open, d.ID)
			n++
		case *refresh:
			kept = append(kept, d)
			delete(open, d.ID)
		}
	}
	file.Decisions = kept
	if *keep {
		for _, q := range qe.Questions {
			if _, still := open[q.ID]; !still {
				continue
			}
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
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := file.Save(path); err != nil {
		return err
	}
	fmt.Printf("recorded %d decisions in %s\n", n, path)
	return nil
}
