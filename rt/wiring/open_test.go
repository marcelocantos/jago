// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

type mapEnv struct {
	props    map[string]string
	profiles map[string]bool
	broken   map[string]bool
}

func (e mapEnv) Get(key string) (string, bool) {
	if e.broken[key] {
		panic(errors.New("cannot resolve placeholder in " + key))
	}
	v, ok := e.props[key]
	return v, ok
}

func (e mapEnv) AcceptsProfiles(expr string) bool { return e.profiles[expr] }

func cand(name, typ string, guards ...Guard) *Candidate {
	return &Candidate{Name: name, Type: typ, Types: []string{typ}, Source: typ, Guards: guards}
}

func prop(key string) Guard {
	return Guard{Kind: OnProperty, Names: []string{key}, HavingValue: "on"}
}

func outcomes(traces []OpenTrace) map[string]Outcome {
	out := map[string]Outcome{}
	for _, t := range traces {
		out[t.Candidate.Name] = t.Outcome
	}
	return out
}

// With nothing undecided, EvaluateOpen registers exactly what Evaluate
// does, for guards of every kind that can be answered.
func TestEvaluateOpenAgreesWithEvaluate(t *testing.T) {
	cands := []*Candidate{
		cand("a", "x/A", prop("a.enabled")),
		cand("b", "x/B", Guard{Kind: OnProfile, Profiles: []string{"dev"}}),
		cand("c", "x/C", Guard{Kind: OnBean, Types: []string{"x/A"}}),
		cand("d", "x/D", Guard{Kind: OnMissingBean, Types: []string{"x/B"}}),
		cand("e", "x/E", Guard{Kind: OnGate, Gate: "x/Cfg"}),
		cand("f", "x/F", Guard{Kind: OnGate, Gate: "x/Inner"}),
		cand("g", "x/G", Guard{Kind: Custom, Class: "jago/NotExcluded", Attrs: map[string]string{"class": "x.G"}}),
		cand("h", "x/H", Guard{Kind: OnSingleCandidate, Types: []string{"x/A"}}),
		cand("a", "x/A2"),
		cand("i", "x/I", Guard{Kind: Folded, Value: false}),
	}
	gates := map[string]*Gate{
		"x/Cfg":   {Guards: []Guard{prop("cfg")}},
		"x/Inner": {Importers: []string{"x/Cfg"}},
	}
	for name, env := range map[string]mapEnv{
		"all on":  {props: map[string]string{"a.enabled": "on", "cfg": "on"}, profiles: map[string]bool{"dev": true}},
		"none":    {},
		"profile": {profiles: map[string]bool{"dev": true}},
		"cfg":     {props: map[string]string{"cfg": "on"}},
	} {
		ctx := &Context{Env: env, Conditions: Builtin(), Gates: gates}
		if _, err := ctx.Evaluate(cands); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := ctx.Registered()
		traces := (&Context{Env: env, Conditions: Builtin(), Gates: gates}).EvaluateOpen(cands)
		var got []string
		for _, tr := range traces {
			if tr.Outcome == Undecided {
				t.Errorf("%s: %s undecided (%s)", name, tr.Candidate.Source, tr.Why)
			}
			if tr.Outcome == Registered {
				got = append(got, tr.Candidate.Name)
			}
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: EvaluateOpen registers %v, Evaluate %v", name, got, want)
		}
	}
}

func TestEvaluateOpenUndecided(t *testing.T) {
	opaque := Guard{Kind: Custom, Class: "x/Opaque", Why: "@Conditional(x.Opaque)"}
	cands := []*Candidate{
		cand("sure", "x/Sure"),
		cand("maybe", "x/Maybe", opaque),
		// no beats unknown: the property definitely fails.
		cand("failsAnyway", "x/Fails", opaque, prop("missing")),
		// Depends on the undecided bean.
		cand("needsMaybe", "x/NeedsMaybe", Guard{Kind: OnBean, Types: []string{"x/Maybe"}}),
		cand("ifNoMaybe", "x/IfNoMaybe", Guard{Kind: OnMissingBean, Types: []string{"x/Maybe"}}),
		// Settled by a bean that is certain, however Maybe turns out.
		cand("needsSure", "x/NeedsSure", Guard{Kind: OnBean, Types: []string{"x/Sure"}}),
		cand("ifNoSure", "x/IfNoSure", Guard{Kind: OnMissingBean, Types: []string{"x/Sure"}}),
		// Unrelated types are not touched by the undecided candidate.
		cand("ifNoOther", "x/IfNoOther", Guard{Kind: OnMissingBean, Types: []string{"x/Other"}}),
		cand("single", "x/Single", Guard{Kind: OnSingleCandidate, Types: []string{"x/Maybe"}}),
		// Same name as the undecided one.
		cand("maybe", "x/Maybe2"),
		// A gate behind an opaque condition.
		cand("gated", "x/Gated", Guard{Kind: OnGate, Gate: "x/G"}),
		// A property whose placeholder cannot be resolved.
		cand("broken", "x/Broken", prop("broken.key")),
	}
	gates := map[string]*Gate{"x/G": {Guards: []Guard{opaque}}}
	ctx := &Context{Env: mapEnv{broken: map[string]bool{"broken.key": true}}, Conditions: Builtin(), Gates: gates}
	traces := ctx.EvaluateOpen(cands)
	got := map[string]Outcome{}
	for _, tr := range traces {
		got[tr.Candidate.Source] = tr.Outcome
	}
	want := map[string]Outcome{
		"x/Sure": Registered, "x/Maybe": Undecided, "x/Fails": Absent,
		"x/NeedsMaybe": Undecided, "x/IfNoMaybe": Undecided,
		"x/NeedsSure": Registered, "x/IfNoSure": Absent, "x/IfNoOther": Registered,
		"x/Single": Undecided, "x/Maybe2": Undecided, "x/Gated": Undecided, "x/Broken": Undecided,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %v, want %v", k, got[k], w)
		}
	}
	for _, tr := range traces {
		switch tr.Candidate.Source {
		case "x/Maybe":
			if tr.Unanswered == nil || tr.Unanswered.Class != "x/Opaque" || !strings.Contains(tr.Why, "no implementation") {
				t.Errorf("x/Maybe: unanswered %v why %q", tr.Unanswered, tr.Why)
			}
		case "x/Fails":
			if tr.Failed == nil || tr.Failed.Kind != OnProperty {
				t.Errorf("x/Fails: failed guard %v", tr.Failed)
			}
		case "x/Broken":
			if !strings.Contains(tr.Why, "cannot resolve placeholder") {
				t.Errorf("x/Broken: why %q", tr.Why)
			}
		case "x/IfNoSure":
			if tr.Failed == nil || tr.Failed.Kind != OnMissingBean {
				t.Errorf("x/IfNoSure: failed guard %v", tr.Failed)
			}
		}
	}
}

// A guard inside the gate is named as the cause of absence.
func TestEvaluateOpenNamesTheGuardInsideTheGate(t *testing.T) {
	gates := map[string]*Gate{"x/Cfg": {Guards: []Guard{prop("cfg")}}}
	traces := (&Context{Env: mapEnv{}, Gates: gates}).EvaluateOpen([]*Candidate{cand("e", "x/E", Guard{Kind: OnGate, Gate: "x/Cfg"})})
	if f := traces[0].Failed; traces[0].Outcome != Absent || f == nil || f.Kind != OnProperty || f.Names[0] != "cfg" {
		t.Errorf("trace %+v failed %+v", traces[0], f)
	}
}

// A condition implementation that reads beans is unanswered when an
// undecided candidate could have matched.
func TestEvaluateOpenConditionReadingBeans(t *testing.T) {
	reads := func(ctx *Context, g *Guard) (bool, error) { return len(ctx.OfType("x/Maybe")) == 0, nil }
	opaque := Guard{Kind: Custom, Class: "x/Opaque"}
	cands := []*Candidate{
		cand("maybe", "x/Maybe", opaque),
		cand("reader", "x/Reader", Guard{Kind: Custom, Class: "x/Reads"}),
		cand("other", "x/Other", Guard{Kind: Custom, Class: "x/ReadsNothingUndecided"}),
	}
	conds := map[string]CustomCondition{
		"x/Reads": reads,
		"x/ReadsNothingUndecided": func(ctx *Context, g *Guard) (bool, error) {
			return len(ctx.OfType("x/Else")) == 0, nil
		},
	}
	got := outcomes((&Context{Env: mapEnv{}, Conditions: conds}).EvaluateOpen(cands))
	if got["reader"] != Undecided || got["other"] != Registered {
		t.Errorf("outcomes %v", got)
	}
}
