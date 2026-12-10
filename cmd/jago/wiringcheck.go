// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["candidates"] = command{"compare the statically read bean candidates with what Spring registered in a witness boot", runCandidates}
}

func runCandidates(args []string) error {
	fs := flag.NewFlagSet("candidates", flag.ContinueOnError)
	list := fs.Bool("list", false, "print every candidate with its guards and stop")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago candidates [-list] <app.jar> [facts.json]")
		fmt.Fprintln(fs.Output(), "Evaluates every statically known bean candidate, with the definition-phase participants packs/participants.yaml models, under a witness boot's configuration and compares the result with the beans Spring registered. Conditions without a Go implementation are answered by the witness; a guard over beans that an active unmodelled participant may satisfy is answered by the witness and listed as such.")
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
		return fmt.Errorf("candidates: a jar is required")
	}
	app, err := appjar.Load(fs.Arg(0), nil)
	if err != nil {
		return err
	}
	parts, err := packs.LoadParticipants()
	if err != nil {
		return err
	}
	if *list || fs.NArg() < 2 {
		ix := &spring.Index{App: app, Participants: parts}
		data, _ := json.MarshalIndent(ix.Candidates(), "", " ")
		fmt.Println(string(data))
		return nil
	}
	data, err := os.ReadFile(fs.Arg(1))
	if err != nil {
		return err
	}
	facts := &witness.Facts{}
	if err := json.Unmarshal(data, facts); err != nil {
		return err
	}
	rep, err := build.CompareCandidates(app, parts, facts)
	if err != nil {
		return err
	}
	enc, _ := json.MarshalIndent(rep, "", " ")
	fmt.Println(string(enc))
	return nil
}
