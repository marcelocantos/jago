// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/wiring"
)

func init() {
	commands["candidates"] = command{"compare the statically read bean candidates with what Spring registered in a witness boot", runCandidates}
}

// factsEnv answers guards from a witness boot's resolved properties.
type factsEnv struct{ f *witness.Facts }

func canonical(k string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
}

func (e factsEnv) Get(key string) (string, bool) {
	if v, ok := e.f.Properties[key]; ok {
		return v, true
	}
	want := canonical(key)
	for k, v := range e.f.Properties {
		if canonical(k) == want {
			return v, true
		}
	}
	return "", false
}

func (e factsEnv) AcceptsProfiles(expr string) bool {
	expr = strings.TrimSpace(expr)
	neg := strings.HasPrefix(expr, "!")
	name := strings.TrimPrefix(expr, "!")
	active := false
	profiles := e.f.Profiles
	if len(profiles) == 0 {
		profiles = []string{"default"}
	}
	for _, p := range profiles {
		active = active || p == name
	}
	return active != neg
}

func runCandidates(args []string) error {
	fs := flag.NewFlagSet("candidates", flag.ContinueOnError)
	list := fs.Bool("list", false, "print every candidate with its guards and stop")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: jago candidates [-list] <app.jar> [facts.json]")
	}
	app, err := appjar.Load(fs.Arg(0), nil)
	if err != nil {
		return err
	}
	ix := &spring.Index{App: app}
	u := ix.Candidates()
	if *list || fs.NArg() < 2 {
		data, _ := json.MarshalIndent(u, "", " ")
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
	// Opaque conditions are answered from Spring's own report, so the
	// comparison isolates what the static reading decides by itself.
	opaqueUsed := map[string]int{}
	opaqueUnknown := map[string]int{}
	ctx := &wiring.Context{Env: factsEnv{facts}, WebApplication: u.WebApplication, Conditions: wiring.Builtin()}
	ctx.Gates = u.Gates
	answer := func(c *wiring.Context, g *wiring.Guard) (bool, error) {
		src := strings.ReplaceAll(g.Source, "/", ".")
		cls := strings.ReplaceAll(g.Class, "/", ".")
		if res, ok := facts.Conditions[src]; ok {
			for _, o := range res.Outcomes {
				if o.Condition == cls {
					opaqueUsed[cls]++
					return o.Match, nil
				}
			}
		}
		opaqueUnknown[cls+" at "+src]++
		return false, nil
	}
	mark := func(gs []wiring.Guard) {
		for _, g := range gs {
			if g.Kind == wiring.Custom && ctx.Conditions[g.Class] == nil {
				ctx.Conditions[g.Class] = answer
			}
		}
	}
	for _, cand := range u.Candidates {
		mark(cand.Guards)
	}
	for _, gate := range u.Gates {
		mark(gate.Guards)
	}
	registered := map[string]bool{}
	traces, err := ctx.Evaluate(u.Candidates)
	if err != nil {
		return err
	}
	denied := map[string]string{}
	for _, t := range traces {
		if t.Registered {
			registered[t.Candidate.Name] = true
		} else if t.Failed != nil {
			denied[t.Candidate.Name] = t.Candidate.Source + ": " + t.Failed.Kind + " " + t.Failed.Class + " " + t.Failed.Why
		} else {
			denied[t.Candidate.Name] = t.Candidate.Source + ": duplicate name"
		}
	}
	known := map[string]bool{}
	for _, c := range u.Candidates {
		known[c.Name] = true
	}
	var both, onlyJago, onlySpringKnown, onlySpringUnknown []string
	for name := range facts.Beans {
		switch {
		case registered[name]:
			both = append(both, name)
		case known[name]:
			onlySpringKnown = append(onlySpringKnown, name)
		default:
			onlySpringUnknown = append(onlySpringUnknown, name)
		}
	}
	for name := range registered {
		if _, ok := facts.Beans[name]; !ok {
			onlyJago = append(onlyJago, name)
		}
	}
	for _, l := range [][]string{both, onlyJago, onlySpringKnown, onlySpringUnknown} {
		sort.Strings(l)
	}
	out := map[string]any{
		"candidates":                            len(u.Candidates),
		"auto_configurations":                   len(u.AutoConfigurations),
		"dynamic_imports":                       len(u.Dynamic),
		"spring_beans":                          len(facts.Beans),
		"agree_registered":                      len(both),
		"jago_registers_spring_does_not":        onlyJago,
		"spring_registers_jago_guard_denied":    onlySpringKnown,
		"spring_registers_no_candidate":         onlySpringUnknown,
		"opaque_conditions_answered_by_witness": opaqueUsed,
		"opaque_conditions_not_in_report":       opaqueUnknown,
		"notes":                                 u.Notes,
		"why_denied": func() map[string]string {
			out := map[string]string{}
			for _, n := range onlySpringKnown {
				out[n] = denied[n]
			}
			return out
		}(),
	}
	enc, _ := json.MarshalIndent(out, "", " ")
	fmt.Println(string(enc))
	return nil
}
