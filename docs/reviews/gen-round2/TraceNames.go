// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Print the evaluator's registrations before the candidate comparison counts them.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: trace-names JAR FACTS")
	}
	app, err := appjar.Load(os.Args[1], nil)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		return err
	}
	var f witness.Facts
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	parts, err := packs.LoadParticipants()
	if err != nil {
		return err
	}
	index := &spring.Index{App: app, Participants: parts}
	trace, _, _, err := build.Probe(index, index.Candidates(), build.FactsEnv{F: &f}, &f)
	if err != nil {
		return err
	}
	var names []string
	for _, step := range trace {
		if step.Registered {
			names = append(names, step.Candidate.Name)
		}
	}
	slices.Sort(names)
	return json.NewEncoder(os.Stdout).Encode(slices.Compact(names))
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
