// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"sort"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/packs"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// Plan says, for every operation of the application, whether it is
// converted or stays on Java, and why.
type Plan struct {
	Application string          `json:"application"`
	Transpiler  string          `json:"transpiler_version"`
	Operations  []PlannedOp     `json:"operations"`
	Decisions   DecisionSummary `json:"decisions"`
	// Questions are the open decision points. A build with any
	// question produces no Go.
	Questions []decisions.Question `json:"questions"`
}

// PlannedOp is one operation's disposition.
type PlannedOp struct {
	Name        string `json:"name"`
	Class       string `json:"class"`
	Method      string `json:"method"`
	Lane        string `json:"lane"` // go, java
	Reason      string `json:"reason"`
	Fingerprint string `json:"fingerprint"`
	Blockers    int    `json:"blockers"`
	// FirstBlocker names what keeps an operation on Java.
	FirstBlocker string `json:"first_blocker,omitempty"`

	result *closure.Result
}

// DecisionSummary is the decision count by kind: a headline metric.
type DecisionSummary struct {
	ByKind   map[string]int `json:"honoured_by_kind"`
	Total    int            `json:"honoured"`
	RiskFree int            `json:"risk_free"`
	// Voided are decisions whose code changed; their questions are
	// open again. Stale are decisions that no longer match any
	// question.
	Voided []string `json:"voided"`
	Stale  []string `json:"stale"`
}

// State is everything the later stages of a build share.
type State struct {
	Manifest *Manifest
	App      *appjar.App
	Catalog  *packs.Catalog
	Model    *packs.Model
	Analysis *closure.Analysis
	Resolver *decisions.Resolver
	Plan     *Plan

	decisionsFile *decisions.File
	decisionsDir  string
}

// MakePlan analyses the application and resolves every open decision
// point against the decisions file. It is stage 1 alone: the region
// (stage 2) is not applied, so every bean may be registered.
func MakePlan(m *Manifest, version string) (*State, error) {
	st, err := newState(m)
	if err != nil {
		return nil, err
	}
	st.replan(version, nil)
	return st, nil
}

// newState loads the application, the packs and the decisions file.
func newState(m *Manifest) (*State, error) {
	app, err := appjar.Load(m.Path(m.Jar), nil)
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
	decPath := m.Path(m.Decisions)
	file, err := decisions.Load(decPath)
	if err != nil {
		return nil, err
	}
	st := &State{Manifest: m, App: app, Catalog: cat, Model: model}
	st.Analysis = closure.New(app, cat, model)
	st.decisionsFile, st.decisionsDir = file, filepath.Dir(decPath)
	return st, nil
}

// LaterBlocker is something a later stage found in an operation that
// closed at stage 1: a translator diagnostic, an injection the wiring
// cannot express, a blocker in the wiring's own code. The operation
// goes back to stage 1 as a question.
type LaterBlocker struct {
	Stage string `json:"stage"`
	What  string `json:"what"`
	Count int    `json:"count"`
}

// replan (re)computes the plan: stage 1 with what later stages found.
// Questions asked by later stages (conditions, keys) are added by them
// after this.
func (st *State) replan(version string, later map[string]*LaterBlocker) {
	m := st.Manifest
	st.Resolver = decisions.NewResolver(st.decisionsFile, st.decisionsDir)
	plan := &Plan{Application: m.Name, Transpiler: version}
	for _, op := range st.Analysis.Ix.Operations() {
		res := st.Analysis.Analyze(op)
		po := PlannedOp{Name: op.Name, Class: op.Class, Method: op.Method, Fingerprint: res.Fingerprint, Blockers: len(res.Blockers), result: res}
		id := "op:" + op.Name
		lb := later[op.Name]
		if res.Closes && lb == nil {
			// A closed operation converts with no decision. The owner
			// may still keep it on Java.
			po.Lane, po.Reason = "go", "every unit in its closure is supported"
			if d := st.Resolver.Peek(id); d != nil && d.Kind == decisions.KindKeepOnJava {
				q := decisions.Question{ID: id, Site: "operation " + op.Name, Observed: "closes; kept on Java by choice", Permitted: []string{decisions.KindKeepOnJava}, Fingerprint: res.Fingerprint}
				if st.Resolver.Ask(q) != nil {
					po.Lane, po.Reason = "java", "kept on Java by decision"
				}
			}
		} else {
			observed := map[string]any{
				"closes":         false,
				"first_blocker":  res.First,
				"blocker_count":  len(res.Blockers),
				"closure_method": len(res.Methods),
			}
			first := ""
			if res.First != nil {
				first = res.First.Kind + " " + res.First.Name
			}
			if lb != nil {
				observed["closes"] = res.Closes
				observed["later_stage_blocker"] = lb
				if first == "" {
					first = lb.Stage + ": " + lb.What
				}
				po.Blockers += lb.Count
			}
			q := decisions.Question{
				ID:          id,
				Site:        fmt.Sprintf("operation %s (%s.%s)", op.Name, op.Class, op.Method),
				Observed:    observed,
				Permitted:   []string{decisions.KindKeepOnJava, decisions.KindReplacement, decisions.KindAssertion, decisions.KindLowerLane},
				Fingerprint: res.Fingerprint,
			}
			d := st.Resolver.Ask(q)
			switch {
			case d == nil:
				po.Lane, po.Reason = "java", "open question: first blocker "+first
			case d.Kind == decisions.KindKeepOnJava:
				po.Lane, po.Reason = "java", "kept on Java by decision: first blocker "+first
			default:
				// Replacement, assertion and lower-lane answers to a
				// whole operation are recorded but nothing implements
				// them yet, so the operation cannot convert.
				st.Resolver.Refuse(id, fmt.Sprintf("a %s decision for a whole operation is not implemented; only keep-on-java is", d.Kind))
				po.Lane, po.Reason = "java", "open question: first blocker "+first
			}
			po.FirstBlocker = first
		}
		plan.Operations = append(plan.Operations, po)
	}
	st.Plan = plan
	st.finishPlan()
}

// finishPlan copies the resolver's open questions and counts into the
// plan; called again after later stages ask their questions.
func (st *State) finishPlan() {
	st.Plan.Questions = st.Resolver.Open
	if st.Plan.Questions == nil {
		st.Plan.Questions = []decisions.Question{}
	}
	sort.SliceStable(st.Plan.Questions, func(i, j int) bool { return st.Plan.Questions[i].ID < st.Plan.Questions[j].ID })
	st.Plan.Decisions = summarise(st.Resolver)
}

func summarise(r *decisions.Resolver) DecisionSummary {
	s := DecisionSummary{ByKind: r.Counts(), Voided: []string{}, Stale: []string{}}
	for k, n := range s.ByKind {
		s.Total += n
		if decisions.RiskFree(k) {
			s.RiskFree += n
		}
	}
	for _, q := range r.Open {
		if q.Voided != nil {
			s.Voided = append(s.Voided, q.ID)
		}
	}
	for _, d := range r.Stale() {
		s.Stale = append(s.Stale, d.ID)
	}
	sort.Strings(s.Voided)
	sort.Strings(s.Stale)
	return s
}

// Converted returns the closure results of the operations that take
// the Go lane.
func (p *Plan) Converted() []*closure.Result {
	var out []*closure.Result
	for _, op := range p.Operations {
		if op.Lane == "go" {
			out = append(out, op.result)
		}
	}
	return out
}
