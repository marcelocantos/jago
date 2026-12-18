// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package decisions is the per-application decisions file
// (docs/design/principles.md section 5): the judgement the
// deterministic layer consumes. The pipeline never guesses; at an open
// decision point with no matching decision it stops with a question.
package decisions

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	ID   string `yaml:"id" json:"id"`
	Kind string `yaml:"kind" json:"kind"`
	// Fingerprint is the fingerprint of the code the decision
	// concerns, copied from the question. When the code changes the
	// fingerprint no longer matches, the decision is void and the
	// question returns.
	Fingerprint string `yaml:"fingerprint" json:"fingerprint"`
	// Answer is the decision's content: allowed values for a
	// constrain, asserted values for an assertion, the shim or patch
	// for a replacement.
	Answer map[string]any `yaml:"answer,omitempty" json:"answer,omitempty"`
	By     string         `yaml:"by" json:"by"`
	Reason string         `yaml:"reason" json:"reason"`
	// Evidence is required before a replacement or an assertion is
	// honoured. It is not part of the build identity (Identity).
	Evidence *Evidence `yaml:"evidence,omitempty" json:"evidence,omitempty"`
	// Measurement is required of an assertion that a participant
	// changes nothing the converted operations do. Like Evidence it is
	// not part of the build identity.
	Measurement *Measurement `yaml:"measurement,omitempty" json:"measurement,omitempty"`
}

// Measurement ties an assertion about a participant to the real JVM
// run without it: the report of `jago-oracle replay` of the suite
// against the original application with the participant's beans
// removed, as pilots/petclinic-rest/measure writes it (the report with
// a "measurement" member naming the participant and the beans left
// out, and each difference tied to the request it was found at). An assertion is a claim; this is the observation that a claim
// about "does not affect" has to rest on (🎯T29.1: three of sixteen
// assertions written from reasoning were refuted when the participant
// was left out of a real boot).
type Measurement struct {
	// Report is the path of the measurement, relative to the decisions
	// file.
	Report string `yaml:"report"`
	// ReportSHA256 pins it.
	ReportSHA256 string `yaml:"report_sha256"`
}

// Replay is the replay a measurement must be, as the build knows it
// (not as the measurement reports it): this build's suite, run against
// this build's jar.
type Replay struct {
	// JarSHA256 is the application's jar, as the witness recorded it.
	JarSHA256 string
	// Suite is the oracle suite's name, and Cases the names of every
	// case of its reference recording.
	Suite string
	Cases []string
}

// Evidence ties a risky decision to an oracle run of this build and to
// a reviewer other than the decision's author
// (docs/design/generator.md, "Evidence covers the decision and the
// build").
type Evidence struct {
	// OracleReport is the path of the oracle report, relative to the
	// decisions file.
	OracleReport string `yaml:"oracle_report"`
	// ReportSHA256 pins the report.
	ReportSHA256 string `yaml:"report_sha256"`
	// Reviewer accepted the decision and is not its author.
	Reviewer string `yaml:"reviewer"`
	// BuildIdentity is the identity of the build the report judged
	// (jago build prints it, the binary answers --jago.identity). Until
	// the oracle records the candidate's identity itself the reviewer
	// states it here; when the report records one, both must agree.
	BuildIdentity string `yaml:"build_identity"`
}

// Question is an open decision point the pipeline cannot resolve.
type Question struct {
	ID string `json:"id"`
	// Site says where: an operation, a call site, a configuration key.
	Site string `json:"site"`
	// Observed says what the pipeline found there.
	Observed any `json:"observed"`
	// Permitted lists the kinds of decision that can answer it: each one
	// the build honours when given.
	Permitted []string `json:"permitted"`
	// Offered says why the permitted kinds are those, when kinds a
	// reader might expect are not offered.
	Offered     string `json:"offered,omitempty"`
	Fingerprint string `json:"fingerprint"`
	// Affects are the converted operations a decision here can affect:
	// a replacement or an assertion is honoured only with a passed
	// oracle case for each of them.
	Affects []string `json:"affects,omitempty"`
	// Voided is set when a decision exists for this question but its
	// fingerprint no longer matches the code.
	Voided *Decision `json:"voided_decision,omitempty"`
	// Refused is set when a decision exists but is not honoured, with
	// the reason (a replacement or assertion without accepted oracle
	// evidence, a kind not permitted here).
	Refused string `json:"refused,omitempty"`
}

// Load reads a decisions file. A missing file is an empty one. Unknown
// fields are an error: a misspelt field must not pass for an absent one.
func Load(path string) (*File, error) {
	f := &File{Schema: 1}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(f); err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Schema != 1 {
		return nil, fmt.Errorf("%s: schema %d is not supported (want 1)", path, f.Schema)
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

// Save writes the file with its decisions sorted by id, keeping the
// comment block that heads the file it replaces.
func (f *File) Save(path string) error {
	sort.Slice(f.Decisions, func(i, j int) bool { return f.Decisions[i].ID < f.Decisions[j].ID })
	data, err := yaml.Marshal(f)
	if err != nil {
		return err
	}
	var head []byte
	if old, err := os.ReadFile(path); err == nil {
		for _, line := range bytes.SplitAfter(old, []byte("\n")) {
			if !bytes.HasPrefix(line, []byte("#")) {
				break
			}
			head = append(head, line...)
		}
	}
	return os.WriteFile(path, append(head, data...), 0o644)
}

// Identity is the decisions file's part of the build identity: every
// decision sorted by id, with every evidence entry removed, in one
// canonical encoding. Adding or changing evidence does not change it;
// changing anything else a decision says does. Comments and layout are
// not part of it.
func (f *File) Identity() []byte {
	ds := make([]Decision, len(f.Decisions))
	copy(ds, f.Decisions)
	for i := range ds {
		ds[i].Evidence = nil
		ds[i].Measurement = nil
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].ID < ds[j].ID })
	data, err := yaml.Marshal(&File{Schema: f.Schema, Decisions: ds})
	if err != nil {
		// Every value was decoded from YAML, so it encodes again.
		panic(err)
	}
	return data
}

// Resolver matches questions against a decisions file.
type Resolver struct {
	File *File
	// Dir is the directory of the decisions file; evidence paths are
	// relative to it.
	Dir string
	// Identity is the build identity an oracle report must have judged.
	Identity string
	// ContextPaths are the servlet context paths the reference
	// configurations serve under: an oracle case names the request it
	// made ("POST /petclinic/api/owners"), an operation does not.
	ContextPaths []string
	// Replay is what this build says a measurement must be a replay
	// of; with none, no measurement is accepted.
	Replay *Replay
	// Provisional honours a replacement or assertion whose evidence
	// does not pass the checks (jago build -provisional); each such
	// decision is listed in ProvisionalHonoured.
	Provisional bool

	byID map[string]*Decision
	used map[string]bool
	// Open are the questions with no honoured decision.
	Open []Question
	// Honoured are the decisions that answered a question this build.
	Honoured []*Decision
	// ProvisionalHonoured are honoured only because of Provisional,
	// with the reason the evidence was not enough.
	ProvisionalHonoured map[string]string
}

// NewResolver prepares a resolver.
func NewResolver(f *File, dir string) *Resolver {
	r := &Resolver{File: f, Dir: dir, byID: map[string]*Decision{}, used: map[string]bool{}, ProvisionalHonoured: map[string]string{}}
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
	if d.Fingerprint == "" || d.Fingerprint != q.Fingerprint {
		q.Voided = d
		r.Open = append(r.Open, q)
		return nil
	}
	permitted := false
	for _, k := range q.Permitted {
		permitted = permitted || k == d.Kind
	}
	if !permitted {
		q.Refused = fmt.Sprintf("a %s decision cannot answer this question (permitted: %s)", d.Kind, strings.Join(q.Permitted, ", "))
		if q.Offered != "" {
			q.Refused += "; " + q.Offered
		}
		r.Open = append(r.Open, q)
		return nil
	}
	if !RiskFree(d.Kind) {
		why := r.evidenceProblem(d, q.Affects)
		if why != "" {
			if r.Provisional {
				r.ProvisionalHonoured[d.ID] = why
				r.Honoured = append(r.Honoured, d)
				return d
			}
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

// Used marks a decision as answering a question this build although
// the question was asked in an earlier round (a later stage's
// keep-on-java that sent operations back to Java).
func (r *Resolver) Used(id string) { r.used[id] = true }

// Refuse turns an honoured decision back into an open question with a
// reason: the pipeline cannot act on it. q is the question it
// answered.
func (r *Resolver) Refuse(q Question, why string) {
	for i, d := range r.Honoured {
		if d.ID == q.ID {
			r.Honoured = append(r.Honoured[:i], r.Honoured[i+1:]...)
			delete(r.ProvisionalHonoured, q.ID)
			q.Refused = why
			r.Open = append(r.Open, q)
			return
		}
	}
}

// MeasurementProblem says why an assertion about a participant is not
// backed by a measurement of the real JVM without it, or returns "". It
// applies in every build, -provisional included: reasoning about a
// participant is the thing that was wrong. A measurement is accepted
// only if it is the whole replay of this build's suite against this
// build's jar (r.Replay) with every bean the participant contributes
// (beans, computed by the build) removed, whatever the report says about
// itself: the same suite and jar, exactly the suite's cases, totals
// that agree with the cases, and every bean omitted. Every case passed,
// except that a difference may lie in a request no converted operation
// serves, and there is a passed case for every converted operation the
// decision can affect. A JVM that does not start without the
// participant has no passed case, so it fails here too.
func (r *Resolver) MeasurementProblem(d *Decision, affects, beans []string) string {
	m := d.Measurement
	if m == nil || m.Report == "" {
		return "no present-versus-absent measurement: an assertion that " + d.ID + " changes nothing is accepted only with the oracle's replay of the suite against the real JVM with it left out (pilots/petclinic-rest/measure)"
	}
	path := m.Report
	if r.Dir != "" && !filepath.IsAbs(path) {
		path = filepath.Join(r.Dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "measurement not readable: " + err.Error()
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != strings.ToLower(m.ReportSHA256) {
		return "measurement " + m.Report + " does not match the recorded sha256"
	}
	rep, err := ReadReport(data)
	if err != nil {
		return "measurement " + m.Report + ": " + err.Error()
	}
	switch {
	case rep.Measurement == nil:
		return "measurement " + m.Report + " records no omission: it is not a replay with the participant left out"
	case rep.Measurement.Participant != d.ID:
		return fmt.Sprintf("measurement %s measures %s, not %s", m.Report, rep.Measurement.Participant, d.ID)
	case len(rep.Measurement.Omitted) == 0:
		return "measurement " + m.Report + " omitted no bean: it measures nothing"
	}
	if problem := r.replayProblem(rep, beans); problem != "" {
		return "measurement " + m.Report + " " + problem
	}
	if problem := rep.measurementProblem(affects, r.ContextPaths); problem != "" {
		return "measurement " + m.Report + " " + problem + ": the JVM answered differently, or did not start, without " + d.ID
	}
	for _, op := range affects {
		if !rep.Covers(op, r.ContextPaths) {
			return fmt.Sprintf("measurement %s has no passed case for %s, which this decision can affect", m.Report, op)
		}
	}
	return ""
}

// replayProblem says why a measurement is not the whole replay of this
// build's suite against this build's jar with the participant's beans
// removed, or returns "".
func (r *Resolver) replayProblem(rep *Report, beans []string) string {
	want := r.Replay
	if want == nil || want.Suite == "" || want.JarSHA256 == "" || len(want.Cases) == 0 {
		return "cannot be checked: this build does not know which suite and jar a measurement must replay"
	}
	if rep.Suite != want.Suite {
		return fmt.Sprintf("replays suite %q, not this build's %q", rep.Suite, want.Suite)
	}
	if !strings.EqualFold(rep.Measurement.JarSHA256, want.JarSHA256) {
		return fmt.Sprintf("replays jar %q, not this build's %q", rep.Measurement.JarSHA256, want.JarSHA256)
	}
	if rep.Errors != 0 || rep.Result == "error" {
		return fmt.Sprintf("records %d errors: the application did not run the suite without the participant", rep.Errors)
	}
	// What ran, case by case: the suite's own case set, each once.
	inSuite := map[string]bool{}
	for _, c := range want.Cases {
		inSuite[c] = true
	}
	seen := map[string]bool{}
	var passed, failed, errored int
	for _, c := range rep.Cases {
		switch {
		case !inSuite[c.Case]:
			return fmt.Sprintf("has case %q, which the suite does not", c.Case)
		case seen[c.Case]:
			return fmt.Sprintf("has case %q twice", c.Case)
		}
		seen[c.Case] = true
		switch {
		case c.Error != "":
			errored++
		case c.Result == "pass":
			passed++
		default:
			failed++
		}
	}
	for _, c := range want.Cases {
		if !seen[c] {
			return fmt.Sprintf("has no case %q: the suite has %d cases and the replay %d", c, len(want.Cases), len(rep.Cases))
		}
	}
	// The totals and the verdict agree with the cases.
	switch {
	case rep.PassedCount != passed:
		return fmt.Sprintf("says %d cases passed but %d did", rep.PassedCount, passed)
	case rep.Failed != failed:
		return fmt.Sprintf("says %d cases failed but %d did", rep.Failed, failed)
	case rep.Errors != errored:
		return fmt.Sprintf("says %d cases are errors but %d are", rep.Errors, errored)
	}
	verdict := "pass"
	if failed+errored > 0 {
		verdict = "fail"
	}
	if errored > 0 {
		verdict = "error"
	}
	if rep.Result != verdict {
		return fmt.Sprintf("says result %q but its cases make it %q", rep.Result, verdict)
	}
	// Every bean the participant contributes is out.
	if len(beans) == 0 {
		return "cannot be checked: the build names no bean for this participant"
	}
	omitted := map[string]bool{}
	for _, o := range rep.Measurement.Omitted {
		// "bean -> replacement" is a bean put back as a plainer type.
		name, _, _ := strings.Cut(o, " -> ")
		omitted[strings.TrimSpace(name)] = true
	}
	for _, b := range beans {
		if !omitted[b] {
			return fmt.Sprintf("does not omit %q, a bean this participant contributes", b)
		}
	}
	return ""
}

// evidenceProblem says why a replacement or assertion is not honoured,
// or returns "".
func (r *Resolver) evidenceProblem(d *Decision, affects []string) string {
	e := d.Evidence
	if e == nil || e.OracleReport == "" {
		return "a " + d.Kind + " decision is not honoured until an oracle run of this build that covers it has passed: no evidence recorded"
	}
	if e.Reviewer == "" || strings.EqualFold(strings.TrimSpace(e.Reviewer), strings.TrimSpace(d.By)) {
		return "a " + d.Kind + " decision must be accepted by a reviewer other than its author (" + d.By + ")"
	}
	path := e.OracleReport
	if r.Dir != "" && !filepath.IsAbs(path) {
		path = filepath.Join(r.Dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "oracle report not readable: " + err.Error()
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != strings.ToLower(e.ReportSHA256) {
		return "oracle report " + e.OracleReport + " does not match the recorded sha256"
	}
	rep, err := ReadReport(data)
	if err != nil {
		return "oracle report " + e.OracleReport + ": " + err.Error()
	}
	if problem := rep.passProblem(); problem != "" {
		return "oracle report " + e.OracleReport + " " + problem
	}
	// (d) the report judged this build.
	switch {
	case rep.CandidateIdentity != "" && rep.CandidateIdentity != r.Identity:
		return fmt.Sprintf("oracle report %s judged build %s, not this build (%s)", e.OracleReport, rep.CandidateIdentity, r.Identity)
	case rep.CandidateIdentity != "" && e.BuildIdentity != "" && e.BuildIdentity != rep.CandidateIdentity:
		return fmt.Sprintf("the evidence states build %s but the report records %s", e.BuildIdentity, rep.CandidateIdentity)
	case rep.CandidateIdentity == "" && e.BuildIdentity != "" && e.BuildIdentity != r.Identity:
		return fmt.Sprintf("the evidence states that report %s judged build %s, not this build (%s)", e.OracleReport, e.BuildIdentity, r.Identity)
	case rep.CandidateIdentity == "":
		// A stated identity is the reviewer's word, not the oracle's
		// record (second review, finding 5): a report that records no
		// candidate identity honours nothing outside -provisional.
		return "oracle report " + e.OracleReport + " records no candidate build identity; the identity a reviewer states (build_identity) is not enough: the oracle must record the identity of the build it judged (this build is " + r.Identity + ")"
	}
	// (e) the report covers every converted operation the decision can
	// affect.
	if len(affects) == 0 {
		return "a " + d.Kind + " decision here affects no converted operation, so no oracle case can cover it: nothing to honour"
	}
	var missing []string
	for _, op := range affects {
		if !rep.Covers(op, r.ContextPaths) {
			missing = append(missing, op)
		}
	}
	if len(missing) > 0 {
		return fmt.Sprintf("oracle report %s has no passed case for %s, which this decision can affect: it does not cover the decision", e.OracleReport, strings.Join(missing, ", "))
	}
	return ""
}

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
