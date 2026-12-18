// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package suite reads the two inputs of the oracle: a suite (what to run
// against a service) and a stand (how to start one implementation of it).
package suite

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/oracle/internal/route"
)

// SQL comparison modes.
const (
	SQLWrites = "writes"
	SQLExact  = "exact"
)

// Response header modes.
const (
	// ResponseHeadersAll compares every response header except the
	// transport's own (TransportHeaders) and the suite's
	// ignoreResponseHeaders (D39).
	ResponseHeadersAll = "all"
	// ResponseHeadersContract compares only the contract set (the opt-out;
	// the report says so).
	ResponseHeadersContract = "contract"
)

// TransportHeaders are response headers that belong to the connection or
// the clock, not to the answer: never compared, listed in every report.
var TransportHeaders = []string{"Date", "Content-Length", "Keep-Alive", "Connection", "Transfer-Encoding"}

// DefaultContractHeaders are the response headers compared on the HTTP
// channel under responseHeaders: contract, unless a suite names its own
// set.
var DefaultContractHeaders = []string{
	"Content-Type", "Location", "WWW-Authenticate", "Allow",
	"Cache-Control", "Expires", "Pragma", "ETag", "Last-Modified", "Vary",
}

// DefaultOutboundHeaders are the request headers compared on the outbound
// channel unless a suite names its own set. Any header beginning "X-" is
// also compared.
var DefaultOutboundHeaders = []string{"Content-Type", "Authorization"}

// Number comparison modes.
const (
	// NumbersExact compares a JSON number by its text and a numeric
	// value by value and scale: 30.00 differs from 30.
	NumbersExact = "exact"
	// NumbersValue compares by value only (the opt-out).
	NumbersValue = "value"
)

// Timeouts bound every wait the oracle makes. Each expiry is an error
// that names what was being waited for; none is a silent pass.
type Timeouts struct {
	// SettleQuiet is how long the service must show no activity (no SQL,
	// no statement in flight, no stub call, no new broker record) before
	// it is stopped. Default 1s.
	SettleQuiet Duration `yaml:"settleQuiet"`
	// SettleMax bounds settling. Default 60s.
	SettleMax Duration `yaml:"settleMax"`
	// MessagesQuiet is how long the broker's end offsets must stay put,
	// after the service has stopped, before records are read. Default 1s.
	MessagesQuiet Duration `yaml:"messagesQuiet"`
	// MessagesMax bounds that wait. Default 60s.
	MessagesMax Duration `yaml:"messagesMax"`
	// HoldWait bounds awaitHeld. Default 60s.
	HoldWait Duration `yaml:"holdWait"`
	// HoldLimit bounds how long a held commit waits for its release.
	// Default 120s.
	HoldLimit Duration `yaml:"holdLimit"`
	// PeerQuery bounds a peer observation's query. Default 10s.
	PeerQuery Duration `yaml:"peerQuery"`
	// DatabaseStart and BrokerStart bound the dependencies' start (and
	// the database's recovery after a crash). Default 120s each.
	DatabaseStart Duration `yaml:"databaseStart"`
	BrokerStart   Duration `yaml:"brokerStart"`
	// ClockTolerance widens the window a generated instant must fall in.
	// Default 2s.
	ClockTolerance Duration `yaml:"clockTolerance"`
	// TemporalStart bounds starting the case's Temporal server,
	// including the image coming up. Default 90s.
	TemporalStart Duration `yaml:"temporalStart"`
	// WorkflowClose bounds waiting for the case's workflow executions
	// to close after a step. Default 60s.
	WorkflowClose Duration `yaml:"workflowClose"`
}

// Suite is one service's cases and the dependencies they need.
type Suite struct {
	Name string `yaml:"name"`
	// SQLMode is "exact" (default: every statement, reads included, by
	// text and bind values) or "writes" (the opt-out: reads compared as a
	// count per step; the report says so).
	SQLMode string `yaml:"sqlMode"`
	// Numbers is "exact" (default) or "value" (the opt-out; the report
	// says so).
	Numbers string `yaml:"numbers"`
	// CompareStartup compares SQL the service runs before the first step
	// (default true).
	CompareStartup *bool    `yaml:"compareStartup"`
	Timeouts       Timeouts `yaml:"timeouts"`
	// ResponseHeaders is "all" (default: every response header but the
	// transport's own) or "contract" (the opt-out: only the contract set).
	ResponseHeaders string `yaml:"responseHeaders"`
	// IgnoreResponseHeaders are left out under responseHeaders: all; the
	// report lists them.
	IgnoreResponseHeaders []string `yaml:"ignoreResponseHeaders"`
	// ContractHeaders replaces DefaultContractHeaders.
	ContractHeaders []string `yaml:"contractHeaders"`
	// ExtraContractHeaders are added to the contract set.
	ExtraContractHeaders []string `yaml:"extraContractHeaders"`
	// OutboundHeaders replaces DefaultOutboundHeaders.
	OutboundHeaders []string  `yaml:"outboundHeaders"`
	Postgres        *Postgres `yaml:"postgres"`
	Kafka           *Kafka    `yaml:"kafka"`
	// Temporal starts a dev server per case when set. Image empty means
	// the pinned temporaltest image; another image is refused.
	Temporal *Temporal        `yaml:"temporal"`
	Stubs    map[string]*Stub `yaml:"stubs"`
	Defaults Defaults         `yaml:"defaults"`
	// Settle is the old name of timeouts.settleQuiet.
	Settle Duration `yaml:"settle"`
	// RequestTimeout bounds each HTTP request. Default 30s.
	RequestTimeout Duration `yaml:"requestTimeout"`
	Cases          []*Case  `yaml:"cases"`

	// Dir is the directory the suite file is in; relative paths resolve
	// against it.
	Dir string `yaml:"-"`
	// Warnings are problems that do not stop the suite loading, such as a
	// case whose declared operation none of its requests is.
	Warnings []string `yaml:"-"`
}

// Postgres is the database every case gets a fresh copy of.
type Postgres struct {
	Image    string `yaml:"image"`
	Database string `yaml:"database"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	// Init lists SQL files run once into the template database.
	Init []string `yaml:"init"`
}

// Temporal is the dev server each case gets for itself.
type Temporal struct {
	// Image is the server image. Empty is the pinned image. Any other
	// value is an error: the comparison is held to that server.
	Image string `yaml:"image"`
	// Namespace is the namespace stands receive as ${TEMPORAL_NAMESPACE}.
	// Empty is "default", the dev server's own.
	Namespace string `yaml:"namespace"`
}

// Kafka is the broker. Topics are created before any case.
type Kafka struct {
	Image  string  `yaml:"image"`
	Topics []Topic `yaml:"topics"`
}

// Topic is a Kafka topic the suite creates.
type Topic struct {
	Name       string `yaml:"name"`
	Partitions int    `yaml:"partitions"`
}

// Stub is an outbound HTTP service the application calls.
type Stub struct {
	Routes []Route `yaml:"routes"`
	// Down makes the stub refuse connections for the whole case.
	Down bool `yaml:"down"`
}

// Route is one canned answer.
type Route struct {
	Method string `yaml:"method"`
	// Path matches exactly, or as a prefix when it ends in "*".
	Path    string            `yaml:"path"`
	Status  int               `yaml:"status"`
	Headers map[string]string `yaml:"headers"`
	JSON    any               `yaml:"json"`
	Body    *string           `yaml:"body"`
	Delay   Duration          `yaml:"delay"`
	// Then lists answers for the second and later calls to this route;
	// the last one repeats.
	Then []Route `yaml:"then"`
}

// Defaults apply to every request unless it overrides them.
type Defaults struct {
	Headers map[string]string `yaml:"headers"`
	Auth    *Auth             `yaml:"auth"`
}

// Auth is HTTP Basic credentials. A request may say `auth: none`.
type Auth struct {
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	None     bool   `yaml:"-"`
}

// UnmarshalYAML accepts a mapping or the word "none".
func (a *Auth) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Value != "none" {
			return fmt.Errorf("line %d: auth must be a mapping or \"none\"", n.Line)
		}
		a.None = true
		return nil
	}
	type plain Auth
	return n.Decode((*plain)(a))
}

// Case is one named scenario.
type Case struct {
	Name string `yaml:"name"`
	// Operation is the entry point the case exercises, for example
	// "POST /transfers".
	Operation string `yaml:"operation"`
	// Setup is SQL run on the case's fresh database before the service
	// starts.
	Setup   []string         `yaml:"setup"`
	Stubs   map[string]*Stub `yaml:"stubs"`
	SQLMode string           `yaml:"sqlMode"`
	Steps   []*Step          `yaml:"steps"`
	// Note says what the case is for.
	Note string `yaml:"note"`
}

// Step is one of: a request, a concurrent group, a peer observation now,
// or a pause.
type Step struct {
	Request *Request `yaml:"request"`
	Group   *Group   `yaml:"group"`
	Peer    *Peer    `yaml:"peer"`
	Pause   Duration `yaml:"pause"`
}

// Request is one HTTP exchange driven by the oracle.
type Request struct {
	Name    string            `yaml:"name"`
	Method  string            `yaml:"method"`
	Path    string            `yaml:"path"`
	Headers map[string]string `yaml:"headers"`
	Auth    *Auth             `yaml:"auth"`
	JSON    any               `yaml:"json"`
	Body    *string           `yaml:"body"`
	// Capture names values from the response for later requests:
	// "body.<dot.path>" or "header.<Name>".
	Capture map[string]string `yaml:"capture"`
	// Expect is a sanity check on the reference run: when the reference
	// does not meet it the recording is an error, because the case does
	// not exercise what it says. Replays do not check it.
	Expect *Expect `yaml:"expect"`
	// During lists observations at moments inside this request.
	During []*Peer `yaml:"during"`
	// Fail induces a failure during this request.
	Fail *Fail `yaml:"fail"`
}

// Expect is what the reference must answer.
type Expect struct {
	Status int `yaml:"status"`
}

// Moments for peer observations and induced failures.
const (
	AtBeforeCommit = "before-commit"
	AtAfterEnd     = "after-end"
)

// Peer is a query on the oracle's own connection to the database.
type Peer struct {
	Name string `yaml:"name"`
	// At is "before-commit" or "after-end" inside a request; empty for a
	// stand-alone peer step, which runs at once.
	At string `yaml:"at"`
	// ExpectAbsent asserts that the during observation's moment never
	// occurs. The trigger is still armed to test that assertion.
	ExpectAbsent bool `yaml:"expectAbsent,omitempty"`
	// Table limits the moment to the transaction that writes this table.
	Table  string `yaml:"table"`
	SQL    string `yaml:"sql"`
	Params []any  `yaml:"params"`
	// Messages, instead of SQL, counts the records the service has
	// produced to the broker since the case started, once the broker's
	// offsets have been still this long. At before-commit the commit
	// waits meanwhile, so a record sent before a commit that then happens
	// is seen (D38).
	Messages Duration `yaml:"messages"`
}

// Commit failures.
const (
	FailDropBeforeCommit = "drop-before-commit"
	FailDropCommitAck    = "drop-commit-ack"
)

// Fail is an induced failure during a request.
type Fail struct {
	// Commit is "drop-before-commit" or "drop-commit-ack", applied to the
	// first transaction with a write (or one writing Table).
	Commit string `yaml:"commit"`
	Table  string `yaml:"table"`
	// StubDown makes the named stub refuse connections for this request.
	StubDown string `yaml:"stubDown"`
	// BrokerDown makes the broker refuse connections for this request.
	BrokerDown bool `yaml:"brokerDown"`
	// DownFor keeps a stub or the broker down at least this long from the
	// start of the request, past its answer if need be.
	DownFor Duration `yaml:"downFor"`
	// DownAfter keeps a stub or the broker down at least this long after
	// the request's answer has arrived. For a stub, set it when the
	// service calls the stub after answering. For the broker it is an
	// explicit fixed window; omitted, the outage ends when Produce
	// requests stop, and a replay will not outlast the reference's
	// measured give-up by more than a small slack (D21, D47).
	DownAfter Duration `yaml:"downAfter"`
}

// Group is several requests under a schedule.
type Group struct {
	Name     string     `yaml:"name"`
	Requests []*Request `yaml:"requests"`
	// Schedule is "parallel" (all released together; outcomes compared
	// without regard to order) or a list of operations that fixes the
	// interleaving.
	Schedule Schedule `yaml:"schedule"`
}

// Schedule is "parallel" or an ordered list of operations.
type Schedule struct {
	Parallel bool
	Ops      []ScheduleOp
}

// UnmarshalYAML accepts "parallel" or a sequence.
func (s *Schedule) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Value != "parallel" {
			return fmt.Errorf("line %d: schedule must be \"parallel\" or a list", n.Line)
		}
		s.Parallel = true
		return nil
	}
	return n.Decode(&s.Ops)
}

// ScheduleOp is one operation of a fixed interleaving. Exactly one field
// is set.
type ScheduleOp struct {
	// Start sends the named request without waiting for its answer.
	Start string `yaml:"start"`
	// Hold arms a hold on the next commit that matches; the commit waits
	// until Release names it.
	Hold *Hold `yaml:"hold"`
	// AwaitHeld waits until the named hold has caught a commit.
	AwaitHeld string `yaml:"awaitHeld"`
	// Release lets a held commit through.
	Release string `yaml:"release"`
	// Await waits for the named request's answer.
	Await string `yaml:"await"`
	// Settle waits this long. Prefer AwaitLockWait: a fixed wait races
	// the service on a loaded machine.
	Settle Duration `yaml:"settle"`
	// AwaitLockWait waits until at least this many sessions of the
	// case's database are waiting for a lock (pg_stat_activity), bounded
	// by timeouts.holdWait. Whether the wait was seen is recorded and
	// compared, like a hold.
	AwaitLockWait int `yaml:"awaitLockWait"`
}

// Hold names a commit to hold.
type Hold struct {
	ID    string `yaml:"id"`
	At    string `yaml:"at"`
	Table string `yaml:"table"`
}

// Duration is a time.Duration written as "300ms".
type Duration time.Duration

// UnmarshalYAML parses a Go duration string.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %v", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// Stand says how to start one implementation.
type Stand struct {
	Name string `yaml:"name"`
	// Command is the argv, with placeholders.
	Command []string `yaml:"command"`
	// Dir is the working directory, relative to the stand file.
	Dir   string            `yaml:"dir"`
	Env   map[string]string `yaml:"env"`
	Ready Ready             `yaml:"ready"`
	Stop  StopSpec          `yaml:"stop"`
	// Alongside are processes started before Command and stopped after
	// it. A hybrid stand runs the cut JVM here and the generated binary
	// as Command, which is the process that answers HTTP.
	Alongside []Alongside `yaml:"alongside"`
	// Identity is the argv, with placeholders, of a command that prints
	// the build identity of the implementation the stand runs: for a
	// binary jago built, the binary itself with --jago.identity. The
	// oracle runs it before and after every case and records the answer
	// (64 lower-case hex digits) in the recording and the report.
	Identity []string `yaml:"identity"`

	// File is the stand file's own directory.
	FileDir string `yaml:"-"`
}

// Alongside is one process beside the stand's command.
type Alongside struct {
	Command []string          `yaml:"command"`
	Dir     string            `yaml:"dir"`
	Env     map[string]string `yaml:"env"`
	// ReadyLog is text the process must write before Command starts.
	ReadyLog string `yaml:"readyLog"`
	// ReadyTimeout bounds that wait. Default 60s.
	ReadyTimeout Duration `yaml:"readyTimeout"`
}

// Ready says how to tell the implementation is serving.
type Ready struct {
	// HTTP is a path to GET; ready when it answers with one of Status
	// (any status when Status is empty).
	HTTP    string   `yaml:"http"`
	Status  []int    `yaml:"status"`
	Timeout Duration `yaml:"timeout"`
}

// StopSpec says how to stop it.
type StopSpec struct {
	// Timeout is how long to wait after SIGTERM before SIGKILL.
	Timeout Duration `yaml:"timeout"`
}

func decodeStrict(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// LoadSuite reads and checks a suite file.
func LoadSuite(path string) (*Suite, error) {
	var s Suite
	if err := decodeStrict(path, &s); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	s.Dir = filepath.Dir(abs)
	if err := s.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &s, nil
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

func (s *Suite) check() error {
	if s.SQLMode == "" {
		s.SQLMode = SQLExact
	}
	if s.SQLMode != SQLWrites && s.SQLMode != SQLExact {
		return fmt.Errorf("sqlMode %q", s.SQLMode)
	}
	if s.Numbers == "" {
		s.Numbers = NumbersExact
	}
	if s.ResponseHeaders == "" {
		s.ResponseHeaders = ResponseHeadersAll
	}
	if s.ResponseHeaders != ResponseHeadersAll && s.ResponseHeaders != ResponseHeadersContract {
		return fmt.Errorf("responseHeaders %q: use all or contract", s.ResponseHeaders)
	}
	if s.Numbers != NumbersExact && s.Numbers != NumbersValue {
		return fmt.Errorf("numbers %q: use exact or value", s.Numbers)
	}
	if s.CompareStartup == nil {
		t := true
		s.CompareStartup = &t
	}
	t := &s.Timeouts
	if t.SettleQuiet == 0 {
		t.SettleQuiet = s.Settle
	}
	def := func(d *Duration, v time.Duration) {
		if *d == 0 {
			*d = Duration(v)
		}
	}
	def(&t.SettleQuiet, time.Second)
	def(&t.SettleMax, 60*time.Second)
	def(&t.MessagesQuiet, time.Second)
	def(&t.MessagesMax, 60*time.Second)
	def(&t.HoldWait, 60*time.Second)
	def(&t.HoldLimit, 120*time.Second)
	def(&t.PeerQuery, 10*time.Second)
	def(&t.DatabaseStart, 120*time.Second)
	def(&t.BrokerStart, 120*time.Second)
	def(&t.ClockTolerance, 2*time.Second)
	def(&t.TemporalStart, 90*time.Second)
	def(&t.WorkflowClose, 60*time.Second)
	if s.Temporal != nil && s.Temporal.Namespace == "" {
		s.Temporal.Namespace = "default"
	}
	if t.SettleMax < t.SettleQuiet || t.MessagesMax < t.MessagesQuiet {
		return fmt.Errorf("timeouts: a maximum is shorter than its quiet period")
	}
	if s.RequestTimeout == 0 {
		s.RequestTimeout = Duration(30 * time.Second)
	}
	if s.Postgres != nil {
		pg := s.Postgres
		if pg.Image == "" {
			pg.Image = "postgres:16"
		}
		if pg.User == "" {
			pg.User = "app"
		}
		if pg.Password == "" {
			pg.Password = "app-password"
		}
		if pg.Database == "" {
			pg.Database = "app"
		}
	}
	for name, st := range s.Stubs {
		if !nameRE.MatchString(name) {
			return fmt.Errorf("stub name %q: use lower case letters, digits, '.', '_' or '-'", name)
		}
		if err := checkRoutes(st.Routes); err != nil {
			return fmt.Errorf("stub %s: %w", name, err)
		}
	}
	seen := map[string]bool{}
	for i, c := range s.Cases {
		if !nameRE.MatchString(c.Name) {
			return fmt.Errorf("case %d: name %q", i, c.Name)
		}
		if seen[c.Name] {
			return fmt.Errorf("case %s: duplicate name", c.Name)
		}
		seen[c.Name] = true
		if c.Operation == "" {
			return fmt.Errorf("case %s: operation is required", c.Name)
		}
		if c.SQLMode != "" && c.SQLMode != SQLWrites && c.SQLMode != SQLExact {
			return fmt.Errorf("case %s: sqlMode %q", c.Name, c.SQLMode)
		}
		for name, st := range c.Stubs {
			if _, ok := s.Stubs[name]; !ok {
				return fmt.Errorf("case %s: stub %q is not declared by the suite", c.Name, name)
			}
			if err := checkRoutes(st.Routes); err != nil {
				return fmt.Errorf("case %s: stub %s: %w", c.Name, name, err)
			}
		}
		if len(c.Steps) == 0 {
			return fmt.Errorf("case %s: no steps", c.Name)
		}
		names := map[string]bool{}
		for j, st := range c.Steps {
			if err := s.checkStep(c, j, st, names); err != nil {
				return fmt.Errorf("case %s step %d: %w", c.Name, j, err)
			}
		}
		if err := checkOperation(c); err != nil {
			s.Warnings = append(s.Warnings, err.Error())
		}
	}
	return nil
}

// checkOperation says when a case's declared operation is none of its
// requests as the suite writes them. It is a warning when the suite
// loads; the comparison decides, from the requests actually sent, and a
// case whose operation none of them matched is an error in every report
// (D27).
func checkOperation(c *Case) error {
	op, err := route.Parse(c.Operation)
	if err != nil {
		return fmt.Errorf("case %s: %w", c.Name, err)
	}
	var sent []string
	for _, st := range c.Steps {
		var reqs []*Request
		if st.Request != nil {
			reqs = append(reqs, st.Request)
		}
		if st.Group != nil {
			reqs = append(reqs, st.Group.Requests...)
		}
		for _, r := range reqs {
			if op.MatchesTemplate(r.Method, r.Path) {
				return nil
			}
			sent = append(sent, strings.ToUpper(r.Method)+" "+r.Path)
		}
	}
	return fmt.Errorf("case %s: declares operation %s, but none of its requests is that operation (it sends: %s)",
		c.Name, c.Operation, strings.Join(sent, ", "))
}

func checkRoutes(rs []Route) error {
	for _, r := range rs {
		if r.Path == "" {
			return fmt.Errorf("route without path")
		}
		if r.JSON != nil && r.Body != nil {
			return fmt.Errorf("route %s: json and body are exclusive", r.Path)
		}
	}
	return nil
}

func (s *Suite) checkRequest(c *Case, r *Request, names map[string]bool) error {
	if r.Name == "" {
		return fmt.Errorf("request needs a name")
	}
	if names[r.Name] {
		return fmt.Errorf("request name %q used twice", r.Name)
	}
	names[r.Name] = true
	if r.Method == "" || r.Path == "" {
		return fmt.Errorf("request %s: method and path are required", r.Name)
	}
	if r.JSON != nil && r.Body != nil {
		return fmt.Errorf("request %s: json and body are exclusive", r.Name)
	}
	for _, p := range r.During {
		if p.At != AtBeforeCommit && p.At != AtAfterEnd {
			return fmt.Errorf("request %s: during at %q", r.Name, p.At)
		}
		if err := s.checkPeer(p); err != nil {
			return fmt.Errorf("request %s: during %w", r.Name, err)
		}
	}
	if f := r.Fail; f != nil {
		n := 0
		if f.Commit != "" {
			n++
			if f.Commit != FailDropBeforeCommit && f.Commit != FailDropCommitAck {
				return fmt.Errorf("request %s: fail commit %q", r.Name, f.Commit)
			}
		}
		if f.StubDown != "" {
			n++
			if _, ok := s.Stubs[f.StubDown]; !ok {
				return fmt.Errorf("request %s: stub %q is not declared", r.Name, f.StubDown)
			}
		}
		if f.BrokerDown {
			n++
			if s.Kafka == nil {
				return fmt.Errorf("request %s: brokerDown without kafka", r.Name)
			}
		}
		if f.DownAfter < 0 || f.DownFor < 0 {
			return fmt.Errorf("request %s: negative downFor or downAfter", r.Name)
		}
		if (f.DownAfter != 0 || f.DownFor != 0) && f.Commit != "" {
			return fmt.Errorf("request %s: downFor and downAfter apply to stubDown and brokerDown", r.Name)
		}
		if n != 1 {
			return fmt.Errorf("request %s: fail names exactly one failure", r.Name)
		}
	}
	return nil
}

func (s *Suite) checkPeer(p *Peer) error {
	switch {
	case p.Name == "":
		return fmt.Errorf("needs a name")
	case (p.SQL == "") == (p.Messages == 0):
		return fmt.Errorf("%s: needs exactly one of sql and messages", p.Name)
	case p.Messages < 0:
		return fmt.Errorf("%s: negative messages", p.Name)
	case p.Messages > 0 && s.Kafka == nil:
		return fmt.Errorf("%s: messages without kafka", p.Name)
	}
	return nil
}

func (s *Suite) checkStep(c *Case, j int, st *Step, names map[string]bool) error {
	n := 0
	if st.Request != nil {
		n++
		if err := s.checkRequest(c, st.Request, names); err != nil {
			return err
		}
	}
	if g := st.Group; g != nil {
		n++
		if len(g.Requests) < 2 {
			return fmt.Errorf("group needs at least two requests")
		}
		inGroup := map[string]bool{}
		for _, r := range g.Requests {
			if err := s.checkRequest(c, r, names); err != nil {
				return err
			}
			inGroup[r.Name] = true
		}
		if !g.Schedule.Parallel && len(g.Schedule.Ops) == 0 {
			return fmt.Errorf("group %s: schedule is required", g.Name)
		}
		holds := map[string]bool{}
		started := map[string]bool{}
		for k, op := range g.Schedule.Ops {
			set := 0
			for _, b := range []bool{op.Start != "", op.Hold != nil, op.AwaitHeld != "", op.Release != "", op.Await != "", op.Settle != 0, op.AwaitLockWait != 0} {
				if b {
					set++
				}
			}
			if set != 1 {
				return fmt.Errorf("group %s op %d: exactly one operation per entry", g.Name, k)
			}
			switch {
			case op.Start != "":
				if !inGroup[op.Start] || started[op.Start] {
					return fmt.Errorf("group %s op %d: start %q", g.Name, k, op.Start)
				}
				started[op.Start] = true
			case op.Await != "":
				if !started[op.Await] {
					return fmt.Errorf("group %s op %d: await %q before start", g.Name, k, op.Await)
				}
			case op.Hold != nil:
				if op.Hold.ID == "" || (op.Hold.At != AtBeforeCommit && op.Hold.At != AtAfterEnd) {
					return fmt.Errorf("group %s op %d: hold needs id and at", g.Name, k)
				}
				holds[op.Hold.ID] = true
			case op.AwaitHeld != "":
				if !holds[op.AwaitHeld] {
					return fmt.Errorf("group %s op %d: unknown hold %q", g.Name, k, op.AwaitHeld)
				}
			case op.AwaitLockWait != 0:
				if op.AwaitLockWait < 0 || s.Postgres == nil {
					return fmt.Errorf("group %s op %d: awaitLockWait needs a database and a positive count", g.Name, k)
				}
			case op.Release != "":
				if !holds[op.Release] {
					return fmt.Errorf("group %s op %d: unknown hold %q", g.Name, k, op.Release)
				}
			}
		}
		if !g.Schedule.Parallel {
			for name := range inGroup {
				if !started[name] {
					return fmt.Errorf("group %s: request %s is never started", g.Name, name)
				}
			}
		}
	}
	if st.Peer != nil {
		n++
		if st.Peer.At != "" || st.Peer.ExpectAbsent {
			return fmt.Errorf("a stand-alone peer step runs at once; use during on a request for a moment")
		}
		if err := s.checkPeer(st.Peer); err != nil {
			return fmt.Errorf("peer %w", err)
		}
	}
	if st.Pause != 0 {
		n++
	}
	if n != 1 {
		return fmt.Errorf("a step is exactly one of request, group, peer, pause")
	}
	return nil
}

// SQLModeFor gives the SQL comparison mode of a case.
func (s *Suite) SQLModeFor(c *Case) string {
	if c.SQLMode != "" {
		return c.SQLMode
	}
	return s.SQLMode
}

// ContractHeaderSet gives the compared response headers, canonicalised.
func (s *Suite) ContractHeaderSet() []string {
	base := s.ContractHeaders
	if len(base) == 0 {
		base = DefaultContractHeaders
	}
	return canonicalNames(append(append([]string(nil), base...), s.ExtraContractHeaders...))
}

// IgnoredResponseHeaders gives the response headers never compared: the
// transport's own and the suite's ignore list, canonicalised.
func (s *Suite) IgnoredResponseHeaders() []string {
	return canonicalNames(append(append([]string(nil), TransportHeaders...), s.IgnoreResponseHeaders...))
}

// OutboundHeaderSet gives the compared outbound request headers.
func (s *Suite) OutboundHeaderSet() []string {
	base := s.OutboundHeaders
	if len(base) == 0 {
		base = DefaultOutboundHeaders
	}
	return canonicalNames(base)
}

func canonicalNames(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range in {
		c := CanonicalHeader(h)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// CanonicalHeader is the canonical MIME form of a header name.
func CanonicalHeader(h string) string {
	parts := strings.Split(strings.ToLower(h), "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "-")
}

// Path resolves a suite-relative path.
func (s *Suite) Path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(s.Dir, p)
}

// LoadStand reads and checks a stand file.
func LoadStand(path string) (*Stand, error) {
	var st Stand
	if err := decodeStrict(path, &st); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	st.FileDir = filepath.Dir(abs)
	if len(st.Command) == 0 {
		return nil, fmt.Errorf("%s: command is required", path)
	}
	if st.Ready.HTTP == "" {
		return nil, fmt.Errorf("%s: ready.http is required", path)
	}
	if st.Ready.Timeout == 0 {
		st.Ready.Timeout = Duration(120 * time.Second)
	}
	if st.Stop.Timeout == 0 {
		st.Stop.Timeout = Duration(15 * time.Second)
	}
	if st.Name == "" {
		st.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return &st, nil
}

var placeholderRE = regexp.MustCompile(`\$\{([A-Za-z0-9_:.-]+)\}`)

// Expand fills ${NAME} placeholders from vars and ${env:NAME} from the
// environment. An unknown placeholder or an unset environment variable
// is an error: the oracle never guesses.
func Expand(s string, vars map[string]string) (string, error) {
	var firstErr error
	out := placeholderRE.ReplaceAllStringFunc(s, func(m string) string {
		key := m[2 : len(m)-1]
		if strings.HasPrefix(key, "env:") {
			v, ok := os.LookupEnv(key[4:])
			if !ok && firstErr == nil {
				firstErr = fmt.Errorf("environment variable %s is not set (needed by %q)", key[4:], s)
			}
			return v
		}
		v, ok := vars[key]
		if !ok && firstErr == nil {
			firstErr = fmt.Errorf("unknown placeholder ${%s} in %q", key, s)
		}
		return v
	})
	return out, firstErr
}

// StubVar is the placeholder name for a stub's base URL.
func StubVar(name string) string {
	up := strings.ToUpper(name)
	up = strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, up)
	return "STUB_" + up + "_URL"
}
