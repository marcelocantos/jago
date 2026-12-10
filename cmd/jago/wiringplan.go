// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["wiring"] = command{"show the guarded wiring named operations would need (whether or not they close)", runWiring}
}

func runWiring(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: jago wiring <app.jar> <operation name> ...")
	}
	app, err := appjar.Load(args[0], nil)
	if err != nil {
		return err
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
	if an.Ix.Participants, err = packs.LoadParticipants(); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range args[1:] {
		want[n] = true
	}
	classes, methods := map[string]bool{}, map[string]bool{}
	for _, op := range an.Ix.Operations() {
		if !want[op.Name] {
			continue
		}
		delete(want, op.Name)
		res := an.Analyze(op)
		for _, c := range res.Classes {
			classes[c] = true
		}
		for _, m := range res.Methods {
			methods[m] = true
		}
	}
	for n := range want {
		return fmt.Errorf("no operation named %q", n)
	}
	plan := gen.PlanWiring(&gen.PlanArgs{Ix: an.Ix, Universe: an.Ix.Candidates(), Model: model, Classes: classes, Methods: methods})
	fmt.Print(plan.Describe())
	fmt.Printf("\nkeys consulted: %s\n", strings.Join(plan.Keys, ", "))
	for _, o := range plan.Opaque {
		fmt.Printf("opaque condition: %s (%d sources)\n", o.Class, len(o.Sources))
	}
	for _, u := range plan.Unsupported {
		fmt.Printf("unsupported: %s\n", u.Error())
	}
	return nil
}
