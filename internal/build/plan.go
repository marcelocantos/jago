// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// Plan says, for every operation of the application, whether it is
// converted or stays on Java, and why.
type Plan struct {
	Application string `json:"application"`
	Transpiler  string `json:"transpiler_version"`
	// Identity is the build identity (Identity): an oracle report about
	// a risky decision must have judged a build with this identity.
	Identity   string          `json:"build_identity"`
	Operations []PlannedOp     `json:"operations"`
	Decisions  DecisionSummary `json:"decisions"`
	// Questions are the open decision points. A build with any
	// question produces no Go.
	Questions []decisions.Question `json:"questions"`
	// GuardsAnsweredByWitness are guards over beans that the static
	// universe denied while a definition-phase participant no pack
	// models was active, answered instead by what the witness saw
	// (stage 2; DECISIONS.md G25), by configuration and bean.
	GuardsAnsweredByWitness map[string]string `json:"guards_answered_by_witness,omitempty"`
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
	// Provisional are risky decisions honoured only because the build
	// ran with -provisional, with why their evidence was not enough.
	Provisional map[string]string `json:"provisional,omitempty"`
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
	// identity is the build identity; provisional and contextPaths
	// configure the resolver.
	identity     string
	provisional  bool
	contextPaths []string
	// replay is the replay a measurement must be: this build's suite
	// against this build's jar. Nil when the manifest names no suite.
	replay *decisions.Replay
	// witnessGuards are the guards stage 2 answered from the witness.
	witnessGuards map[string]string
	// jpaProvider names the JPA provider bean a reference configuration
	// registers (DECISIONS.md G4).
	jpaProvider string
	// inputs is what the identity was computed from, and what the
	// conversion reads.
	inputs       *inputs
	decisionsSum string
	// unreached are condition classes with no Go implementation that
	// no reference configuration reaches (G27).
	unreached map[string]bool
}

// MakePlan analyses the application and resolves every open decision
// point against the decisions file. It is stage 1 alone: the region
// (stage 2) is not applied, so every bean may be registered.
func MakePlan(m *Manifest, version string) (*State, error) {
	st, err := newState(m, version)
	if err != nil {
		return nil, err
	}
	st.replan(version, nil)
	return st, nil
}

// loadApp reads the application's archive. Only this package's tests
// replace it (cached_load_test.go), with one that parses an archive once.
var loadApp = appjar.Load

// newState loads the application, the packs and the decisions file.
func newState(m *Manifest, version string) (*State, error) {
	return newStateWriting(m, version, m.ownDirs())
}

// newStateWriting is newState for a build that writes into own.
func newStateWriting(m *Manifest, version string, own []string) (*State, error) {
	// The inputs are read before anything else reads them, so that
	// verify covers every later read.
	in, err := resolve(m, own)
	if err != nil {
		return nil, err
	}
	app, err := loadApp(m.Path(m.Jar), nil)
	if err != nil {
		return nil, err
	}
	if err := adoptModules(app, m); err != nil {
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
	parts, err := packs.LoadParticipants()
	if err != nil {
		return nil, err
	}
	st := &State{Manifest: m, App: app, Catalog: cat, Model: model}
	st.Analysis = closure.New(app, cat, model)
	st.Analysis.Ix.Participants = parts
	if m.JPAWitness != "" {
		st.Analysis.JPA, err = jparead.Load(app, m.Path(m.Jar), m.Path(m.JPAWitness))
		if err != nil {
			return nil, err
		}
	}
	st.decisionsFile, st.decisionsDir = file, filepath.Dir(decPath)
	st.inputs = in
	// The decisions are the one input the identity takes as loaded; this
	// is the hash REGION.md records for the file.
	if st.decisionsSum, err = fileSum(decPath); errors.Is(err, fs.ErrNotExist) {
		st.decisionsSum = absent
	} else if err != nil {
		return nil, err
	}
	if st.identity, err = in.identity(version, file); err != nil {
		return nil, err
	}
	st.witnessGuards = map[string]string{}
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
	// question is set when another decision (a keep-on-java answer to a
	// condition or participant question) sent the operation back: it is
	// asked again in every later round so that the decision counts.
	question *decisions.Question
}

// replan (re)computes the plan: stage 1 with what later stages found.
// Questions asked by later stages (conditions, keys) are added by them
// after this.
func (st *State) replan(version string, later map[string]*LaterBlocker) {
	m := st.Manifest
	st.Resolver = decisions.NewResolver(st.decisionsFile, st.decisionsDir)
	st.Resolver.Identity, st.Resolver.ContextPaths, st.Resolver.Provisional = st.identity, st.contextPaths, st.provisional
	st.Resolver.Replay = st.replay
	plan := &Plan{Application: m.Name, Transpiler: version, Identity: st.identity}
	asked := map[string]bool{}
	ops := st.Analysis.Ix.Operations()
	temporal := st.Analysis.Ix.TemporalOperations()
	copied := false
	for _, op := range temporal {
		if (op.Kind == "activity" || op.Kind == "workflow") && len(op.Temporal.TaskQueues) == 0 && later[op.Name] == nil {
			why := "the " + op.Kind + "'s task queue is not decided"
			for _, g := range op.Temporal.Unresolved {
				if g.Fact == spring.TemporalTaskQueue {
					why += ": " + g.Reason
				}
			}
			if !copied {
				later, copied = maps.Clone(later), true
				if later == nil {
					later = map[string]*LaterBlocker{}
				}
			}
			later[op.Name] = &LaterBlocker{Stage: "plan", What: why, Count: 1}
		}
	}
	for _, op := range append(ops, temporal...) {
		res := st.Analysis.Analyze(op)
		fingerprint := opFingerprint(res.Fingerprint, st.App.Resources)
		po := PlannedOp{Name: op.Name, Class: op.Class, Method: op.Method, Fingerprint: fingerprint, Blockers: len(res.Blockers), result: res}
		id := "op:" + op.Name
		lb := later[op.Name]
		switch {
		case lb != nil && lb.question != nil:
			// Another decision keeps it on Java; that decision's
			// question is asked again so it counts in this build.
			if !asked[lb.question.ID] {
				asked[lb.question.ID] = true
				st.Resolver.Ask(*lb.question)
			}
			po.Lane, po.Reason = "java", lb.What
			po.FirstBlocker = lb.Stage + ": " + lb.What
		case res.Closes && lb == nil:
			// A closed operation converts with no decision. The owner
			// may still keep it on Java.
			po.Lane, po.Reason = "go", "every unit in its closure is supported"
			if d := st.Resolver.Peek(id); d != nil && d.Kind == decisions.KindKeepOnJava {
				q := decisions.Question{ID: id, Site: "operation " + op.Name, Observed: "closes; kept on Java by choice", Permitted: []string{decisions.KindKeepOnJava}, Fingerprint: fingerprint}
				if st.Resolver.Ask(q) != nil {
					po.Lane, po.Reason = "java", "kept on Java by decision"
				}
			}
		default:
			var blockers []string
			for _, b := range res.Blockers {
				w := strings.ReplaceAll(b.Where.Class, "/", ".")
				if b.Where.Member != "" {
					w += "." + b.Where.Member
				}
				if b.Where.Line > 0 {
					w += fmt.Sprintf(" line %d", b.Where.Line)
				}
				cc := ""
				if b.CrossCutting {
					cc = " (cross-cutting)"
				}
				blockers = append(blockers, fmt.Sprintf("%s %s at %s%s", b.Kind, b.Name, w, cc))
			}
			observed := map[string]any{
				"closes":         false,
				"first_blocker":  res.First,
				"blocker_count":  len(res.Blockers),
				"blockers":       blockers,
				"closure_method": len(res.Methods),
			}
			first := ""
			if res.First != nil {
				first = res.First.Kind + " " + res.First.Name
			}
			if st.jpaProvider != "" {
				observed["jpa"] = jpaRefusals(st.jpaProvider)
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
				Permitted:   []string{decisions.KindKeepOnJava},
				Offered:     opOffered,
				Fingerprint: fingerprint,
			}
			if d := st.Resolver.Ask(q); d == nil {
				po.Lane, po.Reason = "java", "open question: first blocker "+first
			} else {
				po.Lane, po.Reason = "java", "kept on Java by decision: first blocker "+first
			}
			po.FirstBlocker = first
		}
		plan.Operations = append(plan.Operations, po)
	}
	temporalQueues(plan, temporal)
	st.Plan = plan
	st.finishPlan()
}

// temporalQueues applies the starter's unit of registration to the plan
// (🎯T40), as jago try does: a task queue's worker moves to Go only
// whole, so an activity in the Go lane goes to the Java lane, named,
// while any other type registered on one of its queues stays on Java.
func temporalQueues(plan *Plan, temporal []spring.Operation) {
	queues := map[string][]string{}
	for _, op := range temporal {
		queues[op.Name] = op.Temporal.TaskQueues
	}
	lane := map[string]*PlannedOp{}
	for i := range plan.Operations {
		lane[plan.Operations[i].Name] = &plan.Operations[i]
	}
	for changed := true; changed; {
		changed = false
		for _, op := range temporal {
			po := lane[op.Name]
			if (op.Kind != "activity" && op.Kind != "workflow") || po == nil || po.Lane != "go" {
				continue
			}
			for _, other := range temporal {
				o := lane[other.Name]
				if other.Name == op.Name || o == nil || o.Lane == "go" {
					continue
				}
				for _, q := range queues[op.Name] {
					if slices.Contains(queues[other.Name], q) && po.Lane == "go" {
						po.Lane = "java"
						po.Reason = fmt.Sprintf("task queue %s: %s stays on Java, and a queue's worker moves to Go only whole", q, other.Name)
						po.FirstBlocker = po.Reason
						changed = true
					}
				}
			}
		}
	}
}

// opOffered says why an operation question offers keep-on-java alone
// (docs/design/generator.md, "The kinds a question offers are the
// kinds the build honours"; internal/gen/DECISIONS.md G16).
const opOffered = "only keep-on-java is offered for a whole operation: this transpiler has one Go lane (the faithful source lane) and no lower lane to drop the operation to, and it implements no whole-operation replacement or assertion; to convert it, remove the blocker (a pack model entry), or replace the framework bean it needs (a bean:<source> replacement decision)"

// finishPlan copies the resolver's open questions and counts into the
// plan; called again after later stages ask their questions.
func (st *State) finishPlan() {
	st.Plan.Questions = st.Resolver.Open
	if st.Plan.Questions == nil {
		st.Plan.Questions = []decisions.Question{}
	}
	sort.SliceStable(st.Plan.Questions, func(i, j int) bool { return st.Plan.Questions[i].ID < st.Plan.Questions[j].ID })
	st.Plan.Decisions = summarise(st.Resolver)
	if len(st.witnessGuards) > 0 {
		st.Plan.GuardsAnsweredByWitness = st.witnessGuards
	}
}

func summarise(r *decisions.Resolver) DecisionSummary {
	s := DecisionSummary{ByKind: r.Counts(), Voided: []string{}, Stale: []string{}}
	if len(r.ProvisionalHonoured) > 0 {
		s.Provisional = r.ProvisionalHonoured
	}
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

// opFingerprint is an operation decision's fingerprint: its closure's
// (closure.Result.Fingerprint, the code) and every non-class file of
// the application's own (second review, finding 4). Which resources a
// closure reads cannot be told from its code in general (a message
// bundle is found by a base name, a template by a view name), so a
// change to any of them voids every operation decision; files inside
// dependency jars are not covered.
func opFingerprint(closureFP string, resources map[string][]byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "closure %s\n", closureFP)
	paths := make([]string, 0, len(resources))
	for p := range resources {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		d := sha256.Sum256(resources[p])
		fmt.Fprintf(h, "resource %s %s\n", p, hex.EncodeToString(d[:]))
	}
	return hex.EncodeToString(h.Sum(nil))
}
