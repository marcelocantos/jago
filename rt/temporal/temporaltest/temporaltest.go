// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package temporaltest holds what rt/temporal's tests and jago build's
// end-to-end Temporal test share: a fresh Temporal dev server per case,
// the history of an execution as the server recorded it, and the
// comparison of a Go run's history with the JVM's after noise
// (docs/design/temporal.md section 7).
package temporaltest

import (
	"bytes"
	"context"
	"crypto/md5"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/marcelocantos/jago/internal/child"
)

// Image is the Temporal CLI image whose `server start-dev` is the
// reference server: CLI 1.11.0, Temporal Server 1.33.0 (MIT). Pinned by
// tag so a re-run talks to the same server.
const Image = "temporalio/temporal:1.11.0"

// ServerVersion is the Temporal Server Image runs, as GetSystemInfo
// reports it. Code that copies the server's behaviour (rt/temporal's
// activity normalisation) pins it; TestImageRunsServerVersion checks it.
const ServerVersion = "1.33.0"

// Server is one dev server, bound to 127.0.0.1 on a port the OS chose.
type Server struct {
	Target    string    // host:port of the frontend
	Started   time.Time // before the container was asked for
	container string
}

// Label marks every container this package starts, so `jago-oracle clean`
// finds a server left by a process that has gone.
const Label = "jago-oracle"

// LabelPID carries the pid of the process that started the container.
const LabelPID = "jago-oracle.pid"

// Start runs a fresh dev server in Docker and waits until its frontend
// answers. Each case gets its own, so histories never share a server.
func Start(ctx context.Context) (*Server, error) {
	sweepStale(ctx)
	started := time.Now()
	out, err := child.CommandContext(ctx, "docker", "run", "-d", "--rm",
		"--label", Label, "--label", LabelPID+"="+strconv.Itoa(os.Getpid()),
		"-p", "127.0.0.1::7233", Image,
		"server", "start-dev", "--ip", "0.0.0.0", "--headless", "--log-level", "error").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("temporaltest: docker run %s: %v: %s", Image, err, ee.Stderr)
		}
		return nil, fmt.Errorf("temporaltest: docker run %s: %w", Image, err)
	}
	s := &Server{Started: started, container: strings.TrimSpace(string(out))}
	port, err := child.CommandContext(ctx, "docker", "port", s.container, "7233/tcp").Output()
	if err != nil {
		s.Stop()
		return nil, fmt.Errorf("temporaltest: docker port: %w", err)
	}
	s.Target = strings.TrimSpace(strings.SplitN(string(port), "\n", 2)[0])
	deadline := time.Now().Add(60 * time.Second)
	for {
		c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Logger: quiet{}})
		if err == nil {
			_, err = c.CheckHealth(ctx, &client.CheckHealthRequest{})
			c.Close()
		}
		if err == nil {
			return s, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			logs, _ := child.Command("docker", "logs", s.container).CombinedOutput()
			s.Stop()
			return nil, fmt.Errorf("temporaltest: dev server at %s not ready: %v\n%s", s.Target, err, logs)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Observe reads a server the caller started. Stop does nothing: the
// caller owns the container.
func Observe(target string, started time.Time) *Server {
	return &Server{Target: target, Started: started}
}

// Stop removes the server this Start launched. A server from Observe
// has no container, and Stop leaves it.
func (s *Server) Stop() {
	if s == nil || s.container == "" {
		return
	}
	child.Command("docker", "rm", "-f", s.container).Run()
}

// sweepStale removes labelled servers whose owner process has gone.
func sweepStale(ctx context.Context) {
	out, err := child.CommandContext(ctx, "docker", "ps", "-a", "--filter", "label="+Label,
		"--format", `{{.ID}} {{.Label "`+LabelPID+`"}}`).Output()
	if err != nil {
		return
	}
	var dead []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if pid, err := strconv.Atoi(f[1]); err == nil && !processAlive(pid) {
			dead = append(dead, f[0])
		}
	}
	if len(dead) > 0 {
		child.CommandContext(ctx, "docker", append([]string{"rm", "-f", "-v"}, dead...)...).Run()
	}
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

type quiet struct{}

func (quiet) Debug(string, ...any) {}
func (quiet) Info(string, ...any)  {}
func (quiet) Warn(string, ...any)  {}
func (quiet) Error(string, ...any) {}

// Run is an execution's history as the server recorded it, each event
// its protojson object, and the window of wall-clock time the run had:
// from before its server started to after its history was read. Every
// event happened inside it.
type Run struct {
	Events   []map[string]any
	From, To time.Time
}

// Proto is the run's history as the Go SDK's replayer reads it.
func (r Run) Proto() (*historypb.History, error) {
	raw, err := stdjson.Marshal(map[string]any{"events": r.Events})
	if err != nil {
		return nil, err
	}
	var h historypb.History
	if err := protojson.Unmarshal(raw, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// History reads an execution's latest run with the stock Go client:
// the observer, not the implementation under test.
func (s *Server) History(ctx context.Context, namespace, workflowID string) (Run, error) {
	return s.HistoryOf(ctx, namespace, workflowID, "")
}

// HistoryOf reads one run. An empty runID is the latest run.
func (s *Server) HistoryOf(ctx context.Context, namespace, workflowID, runID string) (Run, error) {
	run := Run{From: s.Started}
	reader, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Namespace: namespace, Logger: quiet{}})
	if err != nil {
		return run, err
	}
	defer reader.Close()
	it := reader.GetWorkflowHistory(ctx, workflowID, runID, false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		ev, err := it.Next()
		if err != nil {
			return run, err
		}
		raw, err := protojson.Marshal(ev)
		if err != nil {
			return run, err
		}
		var m map[string]any
		d := stdjson.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if err := d.Decode(&m); err != nil {
			return run, err
		}
		run.Events = append(run.Events, m)
	}
	run.To = time.Now()
	return run, nil
}

// Comparison is a candidate history compared with a reference after the
// noise two reference runs show.
type Comparison struct {
	Events   int
	Compared int      // fields compared exactly
	Noise    []string // fields that differ between the two reference runs
	SetAside []string // fields not compared, by SetAside's rule
	Diffs    []string // each names the event, the field and both values
}

// SetAside reports a field that names the implementation, not its
// behaviour, and is not compared (docs/design/temporal.md section 7),
// present or absent, and lists it in Comparison.SetAside:
//   - a failure's stack trace. The JVM's lists the application's frame
//     and then its own reflection and Temporal worker frames; a Go
//     worker has neither, and rt/java keeps no frames, so it writes none.
//   - a completed workflow task's SDK metadata (🎯T39): the SDK's name
//     and version, and the SDK's own replay flags, which each SDK
//     numbers for itself. A Go worker must write its own: the Go SDK
//     reads these flags back when it replays.
func SetAside(key string) bool {
	return strings.HasSuffix(key, ".stackTrace") || strings.Contains(key, "workflowTaskCompletedEventAttributes.sdkMetadata")
}

// Compare holds a candidate history to a reference one. A field is noise
// when the two reference runs disagree on it, and it must be one of
// NoiseFields: any other field on which they disagree is reported, so a
// flaky run cannot hide a payload or a timeout. A NoiseFields field whose
// values all have its form is noise even when the two runs agree on it.
// Every other field of every event must be equal, payload bytes
// included, and the structure (which fields exist) must match exactly.
// In all three runs each NoiseFields field has its form, and the event times are in order and
// inside the run's window.
func Compare(ref, control, cand Run) Comparison {
	a, b, c := flatten(ref.Events), flatten(control.Events), flatten(cand.Events)
	out := Comparison{Events: len(ref.Events)}
	for i, r := range []Run{ref, control, cand} {
		h := []map[string]string{a, b, c}[i]
		for _, d := range forms(r, h) {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s run: %s", runNames[i], d))
		}
	}
	aside := map[string]bool{}
	for i, h := range []map[string]string{a, b, c} {
		historySized([]Run{ref, control, cand}[i].Events, h)
		for k := range h {
			if SetAside(k) {
				aside[k] = true
				delete(h, k)
			}
		}
	}
	out.SetAside = sortedKeys(aside)
	if keys(a) != keys(b) {
		out.Diffs = append(out.Diffs, fmt.Sprintf("two reference runs differ in structure:\n%s\n%s", keys(a), keys(b)))
		return out
	}
	noise := map[string]bool{}
	for k, v := range a {
		f, ok := noiseByPath[fieldPath(k)]
		if b[k] == v {
			// Run-dependent values can coincide (two dev servers once
			// recorded one event time to the nanosecond): a listed field
			// whose values all have its form is noise even then. One
			// without the form, such as the workflow's own queue where
			// a sticky one may stand, is compared exactly.
			if cv, in := c[k]; ok && in && f.matches(v) && f.matches(cv) {
				noise[k] = true
			}
			continue
		}
		noise[k] = true
		if !ok {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: the two JVM runs differ (%s, %s), and it is not a run-dependent field (temporaltest.NoiseFields): the comparison cannot hold it", k, v, b[k]))
			continue
		}
		// Each run's value has the form, the candidate's included.
		for i, x := range []string{v, b[k], c[k]} {
			if !f.matches(x) {
				out.Diffs = append(out.Diffs, fmt.Sprintf("%s run: %s: %s is not of the form %s", runNames[i], k, x, f.Form))
			}
		}
	}
	for _, k := range sortedKeys(a) {
		if _, ok := c[k]; !ok {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: JVM %s, absent from Go", k, a[k]))
		}
	}
	for _, k := range sortedKeys(c) {
		if _, ok := a[k]; !ok {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: Go %s, absent from the JVM", k, c[k]))
		}
	}
	for _, k := range sortedKeys(a) {
		if noise[k] {
			continue
		}
		out.Compared++
		if cv, ok := c[k]; ok && cv != a[k] {
			out.Diffs = append(out.Diffs, fmt.Sprintf("%s: JVM %s, Go %s", k, a[k], cv))
		}
	}
	out.Diffs = append(out.Diffs, activityCounters(ref, control, cand, a, b, c)...)
	out.Noise = sortedKeys(noise)
	sort.Strings(out.Diffs)
	return out
}

// NoiseField is a field whose value follows the run, not the
// implementation, with the form every run's value must have.
type NoiseField struct {
	Path string // within the event, without list indices
	Form Form
	Why  string
}

// Form is the shape of a run-dependent value.
type Form string

const (
	// FormTime is an RFC 3339 time inside the run's window; event times
	// are also in event order.
	FormTime Form = "time"
	// FormIdentity is a worker or client identity, pid@host, as both
	// SDKs make it.
	FormIdentity Form = "pid@host"
	// FormRunID is a run id the server made: a UUID.
	FormRunID Form = "uuid"
	// FormRandomUUID is a random (version 4) UUID, as both SDKs make
	// request ids and sticky queue suffixes.
	FormRandomUUID Form = "uuid4"
	// FormJavaActivityID is the Java SDK's activity or timer id:
	// WorkflowStateMachines.randomUUID, the name-based (version 3) UUID
	// of "<originalExecutionRunId>:<n>", n counting the execution's
	// calls (javap, temporal-sdk 1.38.0). The value must be one of
	// these for the run's own id. Which call took which n is not
	// checked here; replay rejects a timer in the wrong slot.
	FormJavaActivityID Form = "uuid3"
	// FormStickyQueue is a sticky task queue, identity:uuid4, as the
	// Java SDK names it. A workflow task on the workflow's own queue
	// has the same name in every run, and is compared exactly.
	FormStickyQueue Form = "pid@host:uuid4"
)

// NoiseFields is every field allowed to differ between two runs of the
// same code. It is pinned by TestNoiseFields; a field joins it only with
// a reason, and never a payload, a timeout, a type, a queue a caller
// names, or a failure's message.
var NoiseFields = []NoiseField{
	{"eventTime", FormTime, "the server's clock when it recorded the event"},
	{"workflowExecutionStartedEventAttributes.identity", FormIdentity, "the starting client's process"},
	{"workflowExecutionStartedEventAttributes.firstExecutionRunId", FormRunID, "the server's id for this run"},
	{"workflowExecutionStartedEventAttributes.originalExecutionRunId", FormRunID, "the server's id for this run"},
	{"workflowTaskScheduledEventAttributes.taskQueue.name", FormStickyQueue, "a later workflow task goes to the worker's sticky queue, named after its process"},
	{"workflowTaskStartedEventAttributes.identity", FormIdentity, "the workflow worker's process"},
	{"workflowTaskStartedEventAttributes.requestId", FormRandomUUID, "the poll's random request id"},
	{"workflowTaskCompletedEventAttributes.identity", FormIdentity, "the workflow worker's process"},
	{"activityTaskScheduledEventAttributes.activityId", FormJavaActivityID, "the workflow's seeded random, seeded per run"},
	{"activityTaskStartedEventAttributes.identity", FormIdentity, "the activity worker's process"},
	{"activityTaskStartedEventAttributes.requestId", FormRandomUUID, "the poll's random request id"},
	{"activityTaskCompletedEventAttributes.identity", FormIdentity, "the activity worker's process"},
	{"activityTaskFailedEventAttributes.identity", FormIdentity, "the activity worker's process"},
	{"workflowExecutionFailedEventAttributes.failure.activityFailureInfo.activityId", FormJavaActivityID, "the failed activity's id, as scheduled"},
	{"workflowExecutionFailedEventAttributes.failure.activityFailureInfo.identity", FormIdentity, "the failed activity's worker process"},
	{"timerStartedEventAttributes.timerId", FormJavaActivityID, "the workflow's seeded random, the same counter as an activity id"},
	{"timerFiredEventAttributes.timerId", FormJavaActivityID, "the started timer's id"},
	{"timerCanceledEventAttributes.timerId", FormJavaActivityID, "the cancelled timer's id"},
	{"timerCanceledEventAttributes.identity", FormIdentity, "the workflow worker's process, which sends CancelTimer"},
}

var noiseByPath = func() map[string]NoiseField {
	m := map[string]NoiseField{}
	for _, f := range NoiseFields {
		m[f.Path] = f
	}
	return m
}()

var (
	listIndex  = regexp.MustCompile(`\[[0-9]+\]`)
	identityRE = `[0-9]+@[^@":]+`
	uuidHex    = `[0-9a-f]{8}-[0-9a-f]{4}-%s[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`
	formRE     = map[Form]*regexp.Regexp{
		FormIdentity:       regexp.MustCompile(`^` + identityRE + `$`),
		FormRunID:          regexp.MustCompile(`^` + fmt.Sprintf(uuidHex, `[1-8]`) + `$`),
		FormRandomUUID:     regexp.MustCompile(`^` + fmt.Sprintf(uuidHex, `4`) + `$`),
		FormJavaActivityID: regexp.MustCompile(`^` + fmt.Sprintf(uuidHex, `3`) + `$`),
		FormStickyQueue:    regexp.MustCompile(`^` + identityRE + `:` + fmt.Sprintf(uuidHex, `4`) + `$`),
	}
)

var runNames = [...]string{"JVM reference", "JVM control", "Go"}

// matches reports a flattened value (its JSON text) has the field's
// form.
func (f NoiseField) matches(text string) bool {
	var v string
	if err := stdjson.Unmarshal([]byte(text), &v); err != nil {
		return false
	}
	if f.Form == FormTime {
		_, err := time.Parse(time.RFC3339Nano, v)
		return err == nil
	}
	return formRE[f.Form].MatchString(v)
}

// fieldPath is a flattened key's path within its event, without list
// indices: "3:EVENT_TYPE_X.a.b[0].c" is "a.b.c".
func fieldPath(key string) string {
	_, p, _ := strings.Cut(key, ".")
	return listIndex.ReplaceAllString(p, "")
}

// clockSlack is how far an event time may fall outside a run's window:
// the server runs in Docker's VM, whose clock follows the host's to
// within milliseconds; a second is far beyond that and far below any
// difference that matters.
const clockSlack = time.Second

// forms checks one run's times: each FormTime field is inside the
// run's window, and the events' times are in event order. (The form of
// a field that differs between runs is checked in Compare.)
func forms(r Run, h map[string]string) []string {
	var out []string
	times := map[int]time.Time{}
	for _, k := range sortedKeys(h) {
		if noiseByPath[fieldPath(k)].Form != FormTime {
			continue
		}
		var v string
		stdjson.Unmarshal([]byte(h[k]), &v)
		t, err := time.Parse(time.RFC3339Nano, v)
		switch {
		case err != nil:
			out = append(out, fmt.Sprintf("%s: %s is not an RFC 3339 time", k, h[k]))
			continue
		case r.From.IsZero() || r.To.IsZero():
			out = append(out, fmt.Sprintf("%s: the run has no window to hold %s to", k, v))
		case t.Before(r.From.Add(-clockSlack)) || t.After(r.To.Add(clockSlack)):
			out = append(out, fmt.Sprintf("%s: %s is outside the run's window %s to %s", k, v, r.From.Format(time.RFC3339Nano), r.To.Format(time.RFC3339Nano)))
		}
		if fieldPath(k) == "eventTime" {
			times[eventIndex(k)] = t
		}
	}
	javaIDs := javaActivityIDs(r)
	for _, k := range sortedKeys(h) {
		if noiseByPath[fieldPath(k)].Form != FormJavaActivityID {
			continue
		}
		var v string
		stdjson.Unmarshal([]byte(h[k]), &v)
		if _, ok := javaIDs[v]; !ok {
			out = append(out, fmt.Sprintf("%s: %s is not the Java SDK's id for this run (a name UUID of the original run id and a counter)", k, h[k]))
		}
	}
	for i := 1; i < len(r.Events); i++ {
		if a, b := times[i-1], times[i]; b.Before(a) {
			out = append(out, fmt.Sprintf("event %d at %s is before event %d at %s", i, b.Format(time.RFC3339Nano), i-1, a.Format(time.RFC3339Nano)))
		}
	}
	return out
}

// javaActivityIDs maps each Java SDK id the run can make, for an
// activity or a timer, to the counter n that made it: one per counter
// value up to the number of events, each call taking one. The set is not
// the slot for a timer: a timer in the wrong slot still has this form;
// replay is what rejects it.
func javaActivityIDs(r Run) map[string]int {
	out := map[string]int{}
	if len(r.Events) == 0 {
		return out
	}
	attrs, _ := r.Events[0]["workflowExecutionStartedEventAttributes"].(map[string]any)
	run, _ := attrs["originalExecutionRunId"].(string)
	if run == "" {
		return out
	}
	for n := range len(r.Events) {
		out[javaActivityID(run, n)] = n
	}
	return out
}

func javaActivityID(run string, n int) string {
	h := md5.Sum([]byte(fmt.Sprintf("%s:%d", run, n)))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// activityCounters holds each run's Java activity-id counter n to the
// others'. The ids themselves differ with the run id, so they are
// noise; n is the workflow's own draw and must match.
func activityCounters(ref, control, cand Run, a, b, c map[string]string) []string {
	ids := []map[string]int{javaActivityIDs(ref), javaActivityIDs(control), javaActivityIDs(cand)}
	hs := []map[string]string{a, b, c}
	var out []string
	for _, k := range sortedKeys(a) {
		if noiseByPath[fieldPath(k)].Form != FormJavaActivityID {
			continue
		}
		var ns [3]int
		ok := true
		for i := range hs {
			var v string
			stdjson.Unmarshal([]byte(hs[i][k]), &v)
			n, found := ids[i][v]
			if !found {
				ok = false
				break
			}
			ns[i] = n
		}
		if !ok {
			continue
		}
		if ns[0] != ns[1] || ns[0] != ns[2] {
			out = append(out, fmt.Sprintf("%s: activity id counter JVM reference %d, JVM control %d, Go %d", k, ns[0], ns[1], ns[2]))
		}
	}
	return out
}

// flatten maps each leaf of the events to its JSON text, keyed by event
// index, event type and path. An empty object or list is a leaf.
func flatten(events []map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			// An empty message is a leaf: the server records its
			// presence, and the history size counts it.
			if len(v) == 0 {
				out[path] = "{}"
			}
			for k, x := range v {
				walk(path+"."+k, x)
			}
		case []any:
			if len(v) == 0 {
				out[path] = "[]"
			}
			for i, x := range v {
				walk(fmt.Sprintf("%s[%d]", path, i), x)
			}
		default:
			b, _ := stdjson.Marshal(v)
			out[path] = string(b)
		}
	}
	for i, ev := range events {
		walk(fmt.Sprintf("%d:%v", i, ev["eventType"]), ev)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keys(m map[string]string) string { return strings.Join(sortedKeys(m), " ") }

// historySized makes each workflow task's historySizeBytes comparable.
// The size is the protobuf encoding of the events before it, and parts
// of that follow the run, not the implementation: the NoiseFields that
// are identities (pid@host, and the sticky task queue named after one)
// and times (765644989 nanoseconds take five varint bytes, 221654304
// four), and the set-aside fields (SetAside), with the length prefixes
// of every message around them. Each earlier event is encoded as
// recorded and again with exactly those fields fixed (identities as one
// spelling, a time's nanoseconds as 1, set-aside fields cleared); the
// size is corrected by the difference, so it is compared exactly. No
// other field is touched: a payload, or any field that is not listed,
// weighs what it weighs.
func historySized(events []map[string]any, h map[string]string) {
	var ids []string
	for k, v := range h {
		if noiseByPath[fieldPath(k)].Form == FormIdentity {
			ids = append(ids, strings.Trim(v, `"`))
		}
	}
	// delta[i] is what events before i weigh beyond their normal form.
	delta := make([]int, len(events)+1)
	for i, ev := range events {
		raw, norm := eventSizes(ev, ids)
		delta[i+1] = delta[i] + raw - norm
	}
	for k, v := range h {
		if !strings.HasSuffix(k, ".historySizeBytes") {
			continue
		}
		event := eventIndex(k)
		var size int
		fmt.Sscanf(strings.Trim(v, `"`), "%d", &size)
		if event < len(delta) {
			size -= delta[event]
		}
		h[k] = fmt.Sprintf("%q (normalised)", fmt.Sprint(size))
	}
}

// eventSizes returns an event's encoded size, framing included, as
// recorded and normalised. An event that does not decode weighs the
// same both ways, so its fields still decide.
func eventSizes(ev map[string]any, ids []string) (raw, norm int) {
	data, err := stdjson.Marshal(ev)
	if err != nil {
		return 0, 0
	}
	var pb historypb.HistoryEvent
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(data, &pb); err != nil {
		return 0, 0
	}
	framed := func(m proto.Message) int { n := proto.Size(m); return 1 + varintLen(uint64(n)) + n }
	raw = framed(&pb)
	normalise(pb.ProtoReflect(), "", ids)
	return raw, framed(&pb)
}

// normalise fixes, in one event, the fields historySized names. path
// is the message's path within the event, as NoiseFields spells it.
func normalise(m protoreflect.Message, path string, ids []string) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		p := fd.JSONName()
		if path != "" {
			p = path + "." + p
		}
		form := noiseByPath[p].Form
		switch {
		case SetAside("." + p):
			m.Clear(fd)
		case fd.IsMap():
			// No listed field is inside a map.
		case form == FormTime && fd.Message() != nil && fd.Message().FullName() == "google.protobuf.Timestamp":
			// Nanoseconds of 0 are absent from the encoding; 1 is present
			// at the least width, either way.
			v.Message().Interface().(*timestamppb.Timestamp).Nanos = 1
		case (form == FormIdentity || form == FormStickyQueue) && fd.Kind() == protoreflect.StringKind && !fd.IsList():
			x := v.String()
			for _, id := range ids {
				// An identity, or the identity a sticky queue's name
				// starts with.
				if x == id || form == FormStickyQueue && strings.HasPrefix(x, id+":") {
					x = "pid@host" + x[len(id):]
					break
				}
			}
			m.Set(fd, protoreflect.ValueOfString(x))
		case fd.Kind() == protoreflect.MessageKind && fd.IsList():
			l := v.List()
			for i := 0; i < l.Len(); i++ {
				normalise(l.Get(i).Message(), p, ids)
			}
		case fd.Kind() == protoreflect.MessageKind:
			normalise(v.Message(), p, ids)
		}
		return true
	})
}

func varintLen(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

func eventIndex(key string) int {
	var i int
	fmt.Sscanf(key, "%d:", &i)
	return i
}
