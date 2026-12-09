// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package decisions is the per-application decisions file
// (docs/design/principles.md section 5): the judgement the
// deterministic layer consumes. The pipeline never guesses; at an open
// decision point with no matching decision it stops with a question.
package decisions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// Decision kinds.
const (
	KindConstrain   = "constrain"    // constrain a configuration key to an allowed set
	KindLowerLane   = "lower-lane"   // drop a unit to a lower lane
	KindKeepOnJava  = "keep-on-java" // keep an operation on Java
	KindReplacement = "replacement"  // supply replacement code
	KindAssertion   = "assertion"    // assert a fact the transpiler cannot prove
)

// Kinds lists every kind, in the order reports use.
var Kinds = []string{KindConstrain, KindLowerLane, KindKeepOnJava, KindReplacement, KindAssertion}

// RiskFree reports whether a kind cannot make converted code wrong.
func RiskFree(kind string) bool {
	return kind == KindConstrain || kind == KindLowerLane || kind == KindKeepOnJava
}

// File is a decisions file.
type File struct {
	Schema    int        `yaml:"schema"`
	Decisions []Decision `yaml:"decisions"`
}

// Decision answers one question.
type Decision struct {
	// ID is the question's id, for example "op:POST /transfers".
	ID   string `yaml:"id"`
	Kind string `yaml:"kind"`
	// Fingerprint is the fingerprint of the code the decision
	// concerns, copied from the question. When the code changes the
	// fingerprint no longer matches, the decision is void and the
	// question returns.
	Fingerprint string `yaml:"fingerprint"`
	// Answer is the decision's content: allowed values for a
	// constrain, asserted values for an assertion, the shim or patch
	// for a replacement.
	Answer map[string]any `yaml:"answer,omitempty"`
	By     string         `yaml:"by"`
	Reason string         `yaml:"reason"`
	// Evidence is required before a replacement or an assertion is
	// honoured.
	Evidence *Evidence `yaml:"evidence,omitempty"`
}

// Evidence ties a risky decision to an oracle run and to a reviewer
// other than the decision's author.
type Evidence struct {
	// OracleReport is the path of the oracle report that covers the
	// decision, relative to the decisions file.
	OracleReport string `yaml:"oracle_report"`
	// ReportSHA256 pins the report.
	ReportSHA256 string `yaml:"report_sha256"`
	// Reviewer accepted the decision and is not its author.
	Reviewer string `yaml:"reviewer"`
}

// Question is an open decision point the pipeline cannot resolve.
type Question struct {
	ID string `json:"id"`
	// Site says where: an operation, a call site, a configuration key.
	Site string `json:"site"`
	// Observed says what the pipeline found there.
	Observed any `json:"observed"`
	// Permitted lists the kinds of decision that can answer it.
	Permitted   []string `json:"permitted"`
	Fingerprint string   `json:"fingerprint"`
	// Voided is set when a decision exists for this question but its
	// fingerprint no longer matches the code.
	Voided *Decision `json:"voided_decision,omitempty"`
	// Refused is set when a decision exists but is not honoured, with
	// the reason (a replacement or assertion without accepted oracle
	// evidence, a kind not permitted here).
	Refused string `json:"refused,omitempty"`
}

// Load reads a decisions file. A missing file is an empty one.
func Load(path string) (*File, error) {
	f := &File{Schema: 1}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, d := range f.Decisions {
		if seen[d.ID] {
			return nil, fmt.Errorf("%s: more than one decision for %q", path, d.ID)
		}
		seen[d.ID] = true
		ok := false
		for _, k := range Kinds {
			ok = ok || d.Kind == k
		}
		if !ok {
			return nil, fmt.Errorf("%s: decision %q has unknown kind %q", path, d.ID, d.Kind)
		}
	}
	return f, nil
}

// Save writes the file with its decisions sorted by id.
func (f *File) Save(path string) error {
	sort.Slice(f.Decisions, func(i, j int) bool { return f.Decisions[i].ID < f.Decisions[j].ID })
	data, err := yaml.Marshal(f)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Resolver matches questions against a decisions file.
type Resolver struct {
	File *File
	// Dir is the directory of the decisions file; evidence paths are
	// relative to it.
	Dir string

	byID map[string]*Decision
	used map[string]bool
	// Open are the questions with no honoured decision.
	Open []Question
	// Honoured are the decisions that answered a question this build.
	Honoured []*Decision
}

// NewResolver prepares a resolver.
func NewResolver(f *File, dir string) *Resolver {
	r := &Resolver{File: f, Dir: dir, byID: map[string]*Decision{}, used: map[string]bool{}}
	for i := range f.Decisions {
		r.byID[f.Decisions[i].ID] = &f.Decisions[i]
	}
	return r
}

// Ask poses a question. It returns the decision that answers it, or
// nil after recording the question as open.
func (r *Resolver) Ask(q Question) *Decision {
	d := r.byID[q.ID]
	if d == nil {
		r.Open = append(r.Open, q)
		return nil
	}
	r.used[q.ID] = true
	if d.Fingerprint != q.Fingerprint {
		q.Voided = d
		r.Open = append(r.Open, q)
		return nil
	}
	permitted := false
	for _, k := range q.Permitted {
		permitted = permitted || k == d.Kind
	}
	if !permitted {
		q.Refused = fmt.Sprintf("a %s decision cannot answer this question", d.Kind)
		r.Open = append(r.Open, q)
		return nil
	}
	if !RiskFree(d.Kind) {
		if why := r.evidenceProblem(d); why != "" {
			q.Refused = why
			r.Open = append(r.Open, q)
			return nil
		}
	}
	r.Honoured = append(r.Honoured, d)
	return d
}

// Peek returns the decision recorded for a question id without
// asking the question.
func (r *Resolver) Peek(id string) *Decision { return r.byID[id] }

// Refuse turns an honoured decision back into an open question with a
// reason: the pipeline cannot act on it.
func (r *Resolver) Refuse(id, why string) {
	for i, d := range r.Honoured {
		if d.ID == id {
			r.Honoured = append(r.Honoured[:i], r.Honoured[i+1:]...)
			r.Open = append(r.Open, Question{ID: id, Site: id, Fingerprint: d.Fingerprint, Permitted: []string{KindKeepOnJava}, Refused: why})
			return
		}
	}
}

// evidenceProblem says why a replacement or assertion is not yet
// honoured, or returns "".
func (r *Resolver) evidenceProblem(d *Decision) string {
	e := d.Evidence
	if e == nil || e.OracleReport == "" {
		return "a " + d.Kind + " decision is not honoured until an oracle run that covers it has passed: no evidence recorded"
	}
	if e.Reviewer == "" || e.Reviewer == d.By {
		return "a " + d.Kind + " decision must be accepted by a reviewer other than its author (" + d.By + ")"
	}
	path := e.OracleReport
	if r.Dir != "" && !isAbs(path) {
		path = r.Dir + "/" + path
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "oracle report not readable: " + err.Error()
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != e.ReportSHA256 {
		return "oracle report " + e.OracleReport + " does not match the recorded sha256"
	}
	if !ReportPassed(data) {
		return "oracle report " + e.OracleReport + " records differences or errors"
	}
	return ""
}

func isAbs(p string) bool { return len(p) > 0 && p[0] == '/' }

// Stale returns the decisions that answered no question this build:
// the code they concerned is gone or no longer raises the question.
func (r *Resolver) Stale() []*Decision {
	var out []*Decision
	for i := range r.File.Decisions {
		d := &r.File.Decisions[i]
		if !r.used[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

// Counts returns the honoured decisions by kind, every kind present.
func (r *Resolver) Counts() map[string]int {
	out := map[string]int{}
	for _, k := range Kinds {
		out[k] = 0
	}
	for _, d := range r.Honoured {
		out[d.Kind]++
	}
	return out
}
