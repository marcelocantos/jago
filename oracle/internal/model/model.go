// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package model holds the oracle's files: recordings, noise and reports.
// All are JSON with stable ordering.
package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Channels, in the order the comparator reports them.
const (
	ChanHTTP     = "http"
	ChanSQL      = "sql"
	ChanTx       = "tx"
	ChanMessage  = "message"
	ChanOutbound = "outbound"
	ChanState    = "state"
	ChanPeer     = "peer"
	// ChanWorkflow is compared by temporaltest.Compare, not by the leaf
	// walk the other channels use: event times, history size and the
	// pinned run-dependent fields need that comparison's form checks.
	// It is deliberately absent from Channels.
	ChanWorkflow = "workflow"
)

// Channels lists every compared channel in report order, except the
// workflow channel (see ChanWorkflow).
var Channels = []string{ChanHTTP, ChanSQL, ChanTx, ChanMessage, ChanOutbound, ChanState, ChanPeer}

// Manifest describes one recording directory.
type Manifest struct {
	Tool    string   `json:"tool"`
	Suite   string   `json:"suite"`
	Stand   string   `json:"stand"`
	Created string   `json:"created"`
	Cases   []string `json:"cases"`
}

// StepInfo is one step of a case as run.
type StepInfo struct {
	Index    int    `json:"index"`
	Kind     string `json:"kind"` // request, group, peer, pause
	Name     string `json:"name,omitempty"`
	Parallel bool   `json:"parallel,omitempty"`
	SeqStart int    `json:"seqStart"` // first SQL Seq of the step
	SeqEnd   int    `json:"seqEnd"`   // first SQL Seq after the step
	// Start is when the step began; End when the next step began (for
	// the last step, when the service was quiet). RFC 3339, UTC. They
	// bound the instants a step can plausibly generate.
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

// Body is an HTTP or message payload.
type Body struct {
	// Kind is "empty", "json", "text" or "base64".
	Kind  string `json:"kind"`
	Value any    `json:"value,omitempty"`
	// Raw is a JSON body's bytes as they came (D54). Its layout is
	// compared beside the parsed value, so the two are the bytes.
	Raw string `json:"raw,omitempty"`
}

// Exchange is one HTTP request the oracle made and what came back.
type Exchange struct {
	Step           int               `json:"step"`
	Name           string            `json:"name"`
	Group          string            `json:"group,omitempty"`
	Method         string            `json:"method"`
	Path           string            `json:"path"`
	RequestHeaders map[string]string `json:"requestHeaders,omitempty"`
	RequestBody    Body              `json:"requestBody"`
	Status         int               `json:"status"`
	Headers        map[string]string `json:"headers,omitempty"`
	Body           Body              `json:"body"`
	// BodySHA256 is the SHA-256 of the body's bytes as they came off the
	// wire. Not compared: Body is, by value. It lets a check see bytes the
	// value comparison cannot (whitespace, escapes, a trailing newline).
	BodySHA256 string `json:"bodySHA256,omitempty"`
	// TransportError is set when no HTTP answer came back, or the
	// request was not sent because a value it needed was never captured.
	TransportError string `json:"transportError,omitempty"`
	// CaptureError says why a capture failed. Not compared: the body it
	// came from is.
	CaptureError string `json:"captureError,omitempty"`
	// Sent and Received are when the oracle sent the request and had
	// read the whole answer (RFC 3339, UTC). Not compared: they bound the
	// instants the service generated while answering.
	Sent     string `json:"sent,omitempty"`
	Received string `json:"received,omitempty"`
}

// Statement is one SQL statement the service ran.
type Statement struct {
	Seq          int      `json:"seq"`
	Step         int      `json:"step"` // -1: outside every step
	Conn         int      `json:"conn"`
	Tx           int      `json:"tx"`
	Kind         string   `json:"kind"`
	SQL          string   `json:"sql"`
	Params       []string `json:"params,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Rows         int      `json:"rows,omitempty"`
	Error        string   `json:"error,omitempty"` // SQLSTATE
	ErrorMessage string   `json:"errorMessage,omitempty"`
	Skipped      bool     `json:"skipped,omitempty"`
	Incomplete   bool     `json:"incomplete,omitempty"`
	Simple       bool     `json:"simple,omitempty"`
	Name         string   `json:"name,omitempty"`
	Interference string   `json:"interference,omitempty"`
	// Fetches is how many Executes read the statement's portal (a JDBC
	// fetch size). Information only: the chunks are one statement.
	Fetches int  `json:"fetches,omitempty"`
	Partial bool `json:"partial,omitempty"`
	// At is when the proxy received the statement (RFC 3339, UTC). Not
	// compared: an instant bound into it was generated before it.
	At string `json:"at,omitempty"`
}

// Tx is one transaction.
type Tx struct {
	ID         int    `json:"id"`
	Step       int    `json:"step"`
	Conn       int    `json:"conn"`
	Implicit   bool   `json:"implicit,omitempty"`
	Isolation  string `json:"isolation,omitempty"`
	ReadOnly   bool   `json:"readOnly,omitempty"`
	Outcome    string `json:"outcome"`
	Statements []int  `json:"statements"`
}

// Header is one Kafka record header; names may repeat.
type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Message is one record the service produced.
type Message struct {
	Topic     string  `json:"topic"`
	Partition int32   `json:"partition"`
	Index     int64   `json:"index"` // offset relative to the case's start
	Key       *string `json:"key"`
	// Timestamp is the record's timestamp (RFC 3339, UTC, milliseconds).
	Timestamp string   `json:"timestamp,omitempty"`
	Value     Body     `json:"value"`
	Headers   []Header `json:"headers,omitempty"`
	// Seen is when the oracle read the record (RFC 3339, UTC). Not
	// compared.
	Seen string `json:"seen,omitempty"`
}

// OutboundCall is one request the service made to a stub.
type OutboundCall struct {
	Stub      string            `json:"stub"`
	Step      int               `json:"step"`
	Method    string            `json:"method"`
	Path      string            `json:"path"`
	Query     string            `json:"query,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      Body              `json:"body"`
	Status    int               `json:"status"`
	Unmatched bool              `json:"unmatched,omitempty"`
	// At is when the stub received the call (RFC 3339, UTC). Not compared.
	At string `json:"at,omitempty"`
}

// Table is a dump of one table.
type Table struct {
	Columns    []string            `json:"columns"`
	PrimaryKey []string            `json:"primaryKey,omitempty"`
	Rows       []map[string]string `json:"rows"`
}

// WorkflowExecution is one workflow run the case started, as the
// Temporal server recorded it. Events are the history's protojson
// objects, payload bytes included. From and To are the run's window
// (RFC 3339, UTC): before its server started, and after this history
// was read.
type WorkflowExecution struct {
	Step         int              `json:"step"`
	WorkflowID   string           `json:"workflowId"`
	RunID        string           `json:"runId"`
	WorkflowType string           `json:"workflowType"`
	TaskQueue    string           `json:"taskQueue"`
	Events       []map[string]any `json:"events"`
	From         string           `json:"from"`
	To           string           `json:"to"`
}

// PeerObservation is what the oracle's own connection saw.
type PeerObservation struct {
	Step    int        `json:"step"`
	Name    string     `json:"name"`
	At      string     `json:"at"`
	Fired   bool       `json:"fired"`
	Outcome string     `json:"outcome,omitempty"` // of the observed transaction, for after-end
	SQL     string     `json:"sql"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows"`
	Error   string     `json:"error,omitempty"`
	// Time is when the observation's answer arrived (RFC 3339, UTC). Not
	// compared.
	Time string `json:"time,omitempty"`
}

// Induced is one failure or hold the oracle armed during a step.
type Induced struct {
	Step  int    `json:"step"`
	Kind  string `json:"kind"`
	Fired bool   `json:"fired"`
}

// BrokerHold is how long one broker outage stayed down after the answer.
// Not compared: a replay uses it only as a cap, so a candidate that
// retries for longer still finds the broker back while its record can
// be delivered (D47). Capped is set when this run stopped at the
// reference's cap rather than at its own producer giving up, and must
// not be used as a later reference.
type BrokerHold struct {
	Step   int   `json:"step"`
	Ms     int64 `json:"ms"`
	Capped bool  `json:"capped,omitempty"`
}

// Case is the recording of one case.
type Case struct {
	Case      string `json:"case"`
	Operation string `json:"operation"`
	SQLMode   string `json:"sqlMode"`
	Stand     string `json:"stand"`
	Error     string `json:"error,omitempty"`
	// TxStopStep marks a partial candidate recording stopped after an
	// irreversible transaction difference. The comparator rechecks the
	// proof against its reference before judging the partial recording.
	TxStopStep *int       `json:"txStopStep,omitempty"`
	Steps      []StepInfo `json:"steps"`
	// Unordered steps ran requests in parallel; their items compare as
	// a multiset.
	HTTP     []Exchange        `json:"http"`
	SQL      []Statement       `json:"sql"`
	Tx       []Tx              `json:"tx"`
	Messages []Message         `json:"messages"`
	Outbound []OutboundCall    `json:"outbound"`
	State    map[string]*Table `json:"state"`
	Peer     []PeerObservation `json:"peer"`
	// Workflow is every execution the case started, in start order.
	// Empty when the suite has no Temporal server.
	Workflow []WorkflowExecution `json:"workflow,omitempty"`
	// Temporal is set when the suite declared a Temporal server, so an
	// empty workflow list is a declared channel that recorded nothing.
	// The recording notes "no workflow recorded"; comparison passes when
	// both sides are empty and fails, naming the counts, when they differ.
	Temporal bool `json:"temporal,omitempty"`
	// Induced lists the failures and holds the oracle armed, and whether
	// each caught its moment. Compared with the transaction channel.
	Induced []Induced `json:"induced,omitempty"`
	// BrokerHolds measures broker outages. Not compared (D47).
	BrokerHolds  []BrokerHold        `json:"brokerHolds,omitempty"`
	Housekeeping []Statement         `json:"housekeeping,omitempty"`
	Anomalies    []string            `json:"anomalies,omitempty"`
	Sessions     []map[string]string `json:"sessions,omitempty"`
	// Notes record what the run noticed but did not judge.
	Notes []string `json:"notes,omitempty"`
	Log   string   `json:"log,omitempty"`
	// Started is when the implementation's process was started, and
	// Dumped when the final state was read (RFC 3339, UTC). Not compared.
	Started string `json:"started,omitempty"`
	Dumped  string `json:"dumped,omitempty"`
	// Clock says how the clocks that could have generated an instant
	// relate to the oracle's own. Not compared.
	Clock *Clock `json:"clock,omitempty"`
	// CandidateIdentity is the build identity the implementation gave
	// before and after the case (the stand's identity command); empty
	// when the stand declares none.
	CandidateIdentity string `json:"candidateIdentity,omitempty"`
}

// Clock is what the oracle measured about the clocks of a case: the
// implementation's (by where its listener runs) and the database's (by
// asking it the time between two readings of the oracle's own clock).
type Clock struct {
	// Service says why the implementation's clock is taken to be the
	// oracle's: "host" when its listener belongs to the process group
	// the oracle started on this machine (one kernel clock, offset 0).
	// Empty when that could not be established.
	Service string `json:"service,omitempty"`
	// DBOffsetNs is the database server's clock minus the oracle's, and
	// DBUncertaintyNs half the round trip of the best of the samples.
	DBOffsetNs      int64 `json:"dbOffsetNs"`
	DBUncertaintyNs int64 `json:"dbUncertaintyNs"`
	DBSamples       int   `json:"dbSamples,omitempty"`
}

// StepName gives a readable name for a step index.
func (c *Case) StepName(i int) string {
	if i < 0 || i >= len(c.Steps) {
		return "(outside steps)"
	}
	s := c.Steps[i]
	if s.Name != "" {
		return fmt.Sprintf("%d:%s", i, s.Name)
	}
	return fmt.Sprintf("%d:%s", i, s.Kind)
}

// Parallel reports whether any step of the case ran requests in parallel.
func (c *Case) Parallel() bool {
	for _, s := range c.Steps {
		if s.Parallel {
			return true
		}
	}
	return false
}

// WriteJSON writes v as indented JSON with a trailing newline.
func WriteJSON(path string, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// ReadJSON reads a JSON file keeping numbers exact.
func ReadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// CasePath is where a case's recording lives in a recording directory.
func CasePath(dir, name string) string { return filepath.Join(dir, "cases", name+".json") }

// LoadRecording reads a recording directory.
func LoadRecording(dir string) (*Manifest, map[string]*Case, error) {
	var m Manifest
	if err := ReadJSON(filepath.Join(dir, "manifest.json"), &m); err != nil {
		return nil, nil, err
	}
	cases := map[string]*Case{}
	for _, name := range m.Cases {
		var c Case
		if err := ReadJSON(CasePath(dir, name), &c); err != nil {
			return nil, nil, err
		}
		cases[name] = &c
	}
	return &m, cases, nil
}

// NoiseEntry is one position that differed between control runs.
type NoiseEntry struct {
	Channel string `json:"channel"`
	Path    string `json:"path"`
	// Token is the index of the differing token within a string leaf;
	// -1 means the whole leaf.
	Token int `json:"token"`
	// Kind is "mask" (ignored), "correlate" (must equal the other
	// members of Group in the candidate, by position, not by value), or
	// "unstable" (the structure itself varied; the subtree is ignored).
	Kind  string `json:"kind"`
	Group int    `json:"group,omitempty"`
	// Sample is the reference value, for people reading the file.
	Sample string `json:"sample,omitempty"`
	// Class is the token class of the varying value: uuid, time, num,
	// word, or "value" for a whole leaf.
	Class string `json:"class,omitempty"`
	// For a time: the step the value is anchored to (-1: the whole case)
	// and the range of offsets seen across runs, in milliseconds: Lo is
	// the least (value − anchor start), Hi the greatest (value − anchor
	// end). A candidate's value must lie in [start+Lo, end+Hi] ± the
	// suite's clock tolerance, measured on its own run.
	Anchor int    `json:"anchor,omitempty"`
	Lo     *int64 `json:"lo,omitempty"`
	Hi     *int64 `json:"hi,omitempty"`
	// Version is a UUID's version digit when every run agreed on it.
	Version string `json:"version,omitempty"`
	// Fixed is a varying word's parts (runs of digits and of other
	// characters) when every run split it the same way and at least one
	// part was the same in all: that part's text, or "" where the part
	// varied. A candidate's word must split the same way, keep each fixed
	// part, and keep each varying part digits or not as the reference's
	// was (D56). Absent when the parts fell differently, as a random id's
	// do: the whole word varies.
	Fixed []string `json:"fixed,omitempty"`
	// Rule names how Lo and Hi bound an instant. "" (files written before
	// 10 December 2026, second review): Lo/Hi in milliseconds against the
	// anchor step's start and end, widened by timeouts.clockTolerance.
	// "seen": LoNs is the least (value − the moment the anchor step's
	// request was sent) and HiNs the greatest (value − the moment the
	// oracle first saw the value on any channel), in nanoseconds, across
	// all runs; the candidate's window is [sent + min(LoNs,0), seen +
	// max(HiNs,0)] widened only by the measured clock offsets and the
	// value's own resolution.
	Rule string `json:"rule,omitempty"`
	LoNs *int64 `json:"loNs,omitempty"`
	HiNs *int64 `json:"hiNs,omitempty"`
	// Digits is the most significant fractional-second digits an instant
	// had in any run (6 for microseconds): its precision, part of its form.
	Digits int `json:"digits,omitempty"`
	// Distinct is true when every run produced a different value here:
	// a candidate must too, between two runs of its own.
	Distinct bool `json:"distinct,omitempty"`
	// Random is true for a version-4 UUID whose 30 random hex digits
	// looked independent in every pair of runs: a candidate's two runs
	// must not share more of them than chance allows (D37).
	Random bool `json:"random,omitempty"`
	// After is, for an instant under rule "seen", the latest event the
	// service caused (a statement it sent, a stub call it made) that came
	// before the value in every run: the candidate's value may not lie
	// before the same event on its own run (D36). Nil when no event
	// qualified, and in files written before 15 December 2026.
	After *EventRef `json:"after,omitempty"`
}

// EventRef names one event of a run by its step, its channel and its
// position among that step's events on the channel, with its text so a
// candidate's event at that position can be checked to be the same one.
type EventRef struct {
	Channel string `json:"channel"` // sql or outbound
	Step    int    `json:"step"`    // -1: start-up
	Ordinal int    `json:"ordinal"`
	Text    string `json:"text"`
	// LeadNs is the least time from the event to the value across the
	// reference runs.
	LeadNs int64 `json:"leadNs"`
}

// OrderRel is an ordering every run agreed on between two noisy values
// of one class (times, or numbers such as sequence ids), by entry index.
type OrderRel struct {
	A   int    `json:"a"`
	B   int    `json:"b"`
	Rel string `json:"rel"` // "<", "=", or "+": B − A was DeltaNs in every run
	// DeltaNs is the fixed separation for Rel "+", in nanoseconds.
	DeltaNs int64 `json:"deltaNs,omitempty"`
}

// Noise kinds.
const (
	NoiseMask      = "mask"
	NoiseCorrelate = "correlate"
	NoiseUnstable  = "unstable"
)

// CaseNoise is the noise of one case.
type CaseNoise struct {
	Entries []NoiseEntry `json:"entries"`
	Order   []OrderRel   `json:"order,omitempty"`
	// WorkflowControl is the first control run's executions. The
	// workflow channel is compared with temporaltest.Compare, which
	// needs that run, not only the paths that differed.
	WorkflowControl []WorkflowExecution `json:"workflowControl,omitempty"`
}

// Noise is the file `jago-oracle noise` writes.
type Noise struct {
	Tool     string                `json:"tool"`
	Suite    string                `json:"suite"`
	Stand    string                `json:"stand"`
	Runs     int                   `json:"runs"` // including the reference
	Controls []string              `json:"controls"`
	Cases    map[string]*CaseNoise `json:"cases"`
	// Errors lists cases that could not be judged in a control run.
	Errors map[string]string `json:"errors,omitempty"`
}

// Difference is one channel's first divergence in one case.
type Difference struct {
	Channel  string `json:"channel"`
	Step     string `json:"step,omitempty"`
	Index    int    `json:"index"` // first diverging item on the channel
	Path     string `json:"path"`
	Expected any    `json:"expected"`
	Actual   any    `json:"actual"`
	// More counts further differing positions on the same channel.
	More int    `json:"more,omitempty"`
	Note string `json:"note,omitempty"`
	// Detail carries extra context, for example both read lists when the
	// query budget differs.
	Detail any `json:"detail,omitempty"`
}

// Case results.
const (
	ResultPass  = "pass"
	ResultFail  = "fail"
	ResultError = "error"
)

// Check outcomes. A check starts undecidable and becomes confirmed only
// when it has read the evidence it exists to read. Differed is a
// difference. Anything else is undecidable: a missing or unreadable
// value is not a pass (D49).
const (
	CheckConfirmed   = "confirmed"
	CheckDiffered    = "differed"
	CheckUndecidable = "undecidable"
)

// Check is one expectation the comparison owed this case, and how it ended.
type Check struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	Note    string `json:"note,omitempty"`
}

// Seal is the only verdict a case may be published with. A pass needs
// positive evidence: an error, a difference, an undecidable check, or no
// verdict at all cannot be reported as a pass. A concrete difference
// stays a failure even when another check could not decide.
func (r *CaseReport) Seal() {
	confirmed, differed, undecided := 0, 0, 0
	var notes []string
	for _, c := range r.Checks {
		switch c.Outcome {
		case CheckConfirmed:
			confirmed++
		case CheckDiffered:
			differed++
		default:
			undecided++
			switch {
			case c.Note != "":
				notes = append(notes, c.Note)
			case c.Name != "":
				notes = append(notes, c.Name)
			}
		}
	}
	switch {
	case r.Error != "" || r.Result == ResultError:
		r.Result = ResultError
		if r.Error == "" {
			r.Error = "the case could not be judged"
		}
	case len(r.Differences) > 0 || r.Result == ResultFail || differed > 0:
		r.Result = ResultFail
	case undecided > 0 || (r.Expectations > 0 && confirmed == 0):
		r.Result = ResultError
		switch {
		case undecided > 0 && len(notes) > 0:
			r.Error = "a check had nothing to confirm: " + strings.Join(notes, "; ")
		case undecided > 0:
			r.Error = "a check had nothing to confirm"
		default:
			r.Error = "the case had expectations and confirmed none"
		}
	case r.Result == ResultPass:
	default:
		r.Result = ResultError
		if r.Error == "" {
			r.Error = "the case has no verdict"
		}
	}
}

// CaseReport is the verdict on one case.
type CaseReport struct {
	Case string `json:"case"`
	// Operation is the operation the suite declares for the case. It is a
	// label: what the case covers is Covered.
	Operation string `json:"operation"`
	// Dispatched lists the requests the candidate run sent ("METHOD
	// /path", query removed, in order, repeats removed); Covered those of
	// them that match Operation's route template. A case none of whose
	// requests matched is an error, whatever else it compared (D27).
	Dispatched []string `json:"dispatched,omitempty"`
	Covered    []string `json:"covered,omitempty"`
	// CandidateIdentity is the build identity of the candidate that ran
	// this case, as it gave it (empty when the stand declares none).
	CandidateIdentity string       `json:"candidate_identity,omitempty"`
	Result            string       `json:"result"`
	Error             string       `json:"error,omitempty"`
	Differences       []Difference `json:"differences,omitempty"`
	// Info lists differences on recorded but uncompared fields.
	Info []Difference `json:"info,omitempty"`
	// Lenient lists what was not compared, or compared loosely, in this
	// case: a reader must know what a pass did not check. Generated from
	// what the comparator did.
	Lenient []string `json:"lenient,omitempty"`
	// Leniencies is the same, one entry per position or channel, with the
	// check that was applied instead of equality and how loose it was.
	Leniencies []Leniency `json:"leniencies,omitempty"`
	// Expectations is how many checks this case owed. Checks is one
	// outcome each. Seal refuses a pass while any check is undecidable,
	// and refuses a pass that confirmed nothing when Expectations is set.
	Expectations int     `json:"expectations,omitempty"`
	Checks       []Check `json:"checks,omitempty"`
}

// Leniency is one thing a case's comparison did not compare exactly.
type Leniency struct {
	// Channel and Path locate it ("" path: the whole channel; channel
	// "*": the whole case).
	Channel string `json:"channel"`
	Path    string `json:"path,omitempty"`
	// What it is, for example "generated instant (correlated group 2)".
	What string `json:"what"`
	// Check is what was checked instead of equality, as applied on this
	// run; Residual is how loose that was (for an instant, the width of
	// the window it was allowed).
	Check    string `json:"check"`
	Residual string `json:"residual,omitempty"`
}

// Report is the file `jago-oracle replay` writes.
type Report struct {
	Tool      string `json:"tool"`
	Suite     string `json:"suite"`
	Reference string `json:"reference"`
	Candidate string `json:"candidate"`
	// CandidateIdentity is the build identity every case's candidate
	// gave, read from the candidate itself; empty when the stand declares
	// no identity command. The build's evidence gate honours a risky
	// decision only on a report whose identity is its build's.
	CandidateIdentity string       `json:"candidate_identity,omitempty"`
	Result            string       `json:"result"`
	Passed            int          `json:"passed"`
	Failed            int          `json:"failed"`
	Errors            int          `json:"errors"`
	Cases             []CaseReport `json:"cases"`
	// Repeat is the candidate's second recording of the cases with
	// generated values, used to check they vary as the reference's did;
	// empty when the replay did not make one.
	Repeat string `json:"repeat,omitempty"`
	// Precision is the suite-wide test that the candidate's generated
	// instants keep the reference's sub-second precision.
	Precision string `json:"precision,omitempty"`
	// Limits lists what the oracle cannot observe at all, for every case.
	Limits []string `json:"limits,omitempty"`
}

// SortedKeys returns a map's keys in order.
func SortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
