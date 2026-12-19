// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	stdjson "encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/log"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// tasksClass stands for the fixture's Tasks interface, and tasksStub
// for the stub type jago build generates for it.
var tasksClass = java.NewClass("Recorder$Tasks", "Tasks", java.KindInterface)

type tasksStub struct {
	java.Object
	s *ActivityStub
	// typeName replaces the activity type (a seed).
	typeName string
}

func (t *tasksStub) Greet(value string) string {
	var r string
	name := "PublicGreeting"
	if t.typeName != "" {
		name = t.typeName
	}
	t.s.Execute(name, &r, value)
	return r
}

func init() {
	RegisterActivityStub(tasksClass, func(s *ActivityStub) any {
		t := &tasksStub{s: s}
		t.SetSelf(t)
		return t
	})
}

// workflowSeed changes one thing the Go workflow does, to show the
// comparison (or the replayer) notices it.
type workflowSeed struct {
	name     string
	input    string
	failures func(dc converter.DataConverter) converter.FailureConverter
	// body replaces the translated workflow method.
	body func(th *java.Thread, value string) string
}

var flowClass = java.NewClass("Recorder$FlowImpl", "FlowImpl", java.KindClass)

// flowLog is FlowImpl's static Workflow.getLogger(FlowImpl.class),
// made outside any workflow, as a static initialiser makes it.
var flowLog = GetLoggerClass(flowClass)

// flowBody is what jago build generates for Recorder's FlowImpl.run on
// the activity test's queue: the options built through the modelled
// builders, the stub made by Workflow.newActivityStub, its method
// called. The timer branches are Workflow.sleep and Workflow.newTimer
// (🎯T46), in the same order as Recorder.FlowImpl.
func flowBody(th *java.Thread, value string) string {
	flowLog.Log(log.Info, "flow {}", []any{GetInfo(th).GetRunId()})
	if value == "time" {
		return strconv.FormatInt(CurrentTimeMillis(th), 10)
	}
	if value == "info" {
		i := GetInfo(th)
		return i.GetNamespace() + "|" + i.GetWorkflowId() + "|" + i.GetWorkflowType() + "|" + i.GetTaskQueue() +
			"|" + strconv.Itoa(int(i.GetAttempt())) + "|" + strconv.FormatBool(i.GetRunId() == i.GetFirstExecutionRunId()) +
			"|" + strconv.FormatBool(i.GetRunId() == i.GetOriginalExecutionRunId())
	}
	// A positive duration consumes one id from the run's UUID counter,
	// shared with the activity below. A zero duration writes no timer.
	if value == "sleep" {
		Sleep(th, java.DurationOfMillis(1))
		return "slept"
	}
	if value == "timer" {
		NewTimer(th, java.DurationOfMillis(1)).Get(th)
		return "timer"
	}
	if value == "sleep-then" {
		Sleep(th, java.DurationOfMillis(1))
	}
	if value == "sleep0" {
		Sleep(th, java.DurationOfSeconds(0))
	}
	if value == "sleep-sleep" {
		Sleep(th, java.DurationOfMillis(1))
		Sleep(th, java.DurationOfMillis(1))
		return "slept-twice"
	}
	if value == "two-timers" {
		a := NewTimer(th, java.DurationOfMillis(1))
		b := NewTimer(th, java.DurationOfMillis(2))
		a.Get(th)
		b.Get(th)
		return "two-timers"
	}
	if value == "timer-act-timer" {
		Sleep(th, java.DurationOfMillis(1))
	}
	if value == "cancel" {
		Sleep(th, java.DurationOfHours(1))
		return "cancelled"
	}
	// The client cancels during the first sleep. The catch runs with
	// the workflow context already cancelled. The second sleep draws a
	// timer id and sends nothing; its CanceledFailure is not caught,
	// so the execution cancels. Returning a value here would complete
	// on the Go SDK and cancel on the JVM.
	if value == "cancel-continue" {
		catchCancel(func() { Sleep(th, java.DurationOfHours(1)) })
		Sleep(th, java.DurationOfMillis(1))
		return "continued"
	}
	// The caught cancel's cause is wrapped and thrown again. Java
	// cancels whenever the client asked, whatever the exception is.
	// The Go side cancels because the cause chain holds a
	// CanceledFailure and the context is cancelled.
	if value == "cancel-cause" {
		rethrowWrapped(func() { Sleep(th, java.DurationOfHours(1)) })
		return "wrapped"
	}
	// No client cancel. A CanceledFailure the workflow throws itself
	// fails the execution, and so does one that is only a cause.
	if value == "throw-cancel" {
		panic(canceledFailure("not requested"))
	}
	if value == "throw-wrapped" {
		panic(applicationFailure("wrapped", "wrapped", canceledFailure("not requested")))
	}
	greeted := flowGreet(th, value)
	if value == "then-sleep" || value == "timer-act-timer" {
		Sleep(th, java.DurationOfMillis(1))
	}
	return greeted
}

// catchCancel swallows a CanceledFailure from fn and re-panics anything else.
func catchCancel(fn func()) {
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		if _, ok := java.Caught(p).(*CanceledFailure); !ok {
			panic(p)
		}
	}()
	fn()
}

// rethrowWrapped catches a CanceledFailure from fn and throws it as the
// cause of an ApplicationFailure. Any other panic is left as it was.
func rethrowWrapped(fn func()) {
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		caught := java.Caught(p)
		if _, ok := caught.(*CanceledFailure); !ok {
			panic(p)
		}
		panic(applicationFailure("wrapped", "wrapped", caught))
	}()
	fn()
}

func flowGreet(th *java.Thread, value string) string {
	o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
	o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
	return NewActivityStub(th, tasksClass, o.Build()).(*tasksStub).Greet(value)
}

func flow(body func(th *java.Thread, value string) string) func(ctx workflow.Context, value string) (string, error) {
	return func(ctx workflow.Context, value string) (string, error) {
		return Run(ctx, func(th *java.Thread) string { return body(th, value) })
	}
}

// TestWorkflowFromGoMatchesJVM is 🎯T39's runtime half: PublicFlow
// served by a Go worker, its activity on the JVM's activity worker,
// leaves the history the JVM's own workflow worker leaves, for a result
// and for each kind of activity failure the activity test records. Two
// JVM runs per case decide the noise. The Go SDK's replayer then
// replays each JVM history with the Go workflow without a
// nondeterminism error (the JVM may hand an execution in flight to the
// Go worker), and a seeded change to the workflow fails that replay.
// Seeded faults in the Go workflow are each caught by the comparison.
func TestWorkflowFromGoMatchesJVM(t *testing.T) {
	cp := fixtureClasspath(t)
	// "time" returns Workflow.currentTimeMillis, which differs between
	// runs, so its history is not compared; it is held below instead.
	// Timers are a second wave. The first already starts one server per
	// run; another fifteen at the same time would pile onto that.
	core := []string{"sample", "fail:boom", "failcause:boom", "failnull", "info", "time"}
	timers := []string{"sleep", "timer", "sleep-then", "then-sleep", "sleep0", "sleep-sleep", "timer-act-timer", "two-timers"}
	inputs := append(append([]string{}, core...), timers...)
	// FlowImpl's replay-aware logger writes here: once per Go execution,
	// never while the replayer replays.
	logs := &syncBuffer{}
	if err := log.Configure(&log.Config{Out: logs}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Configure(&log.Config{}) })
	seeds := []workflowSeed{
		{name: "activity ids seeded from another run id", input: "sample", body: func(th *java.Thread, value string) string {
			o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
			o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
			s := NewActivityStub(th, tasksClass, o.Build()).(*tasksStub)
			s.s.state.runID = "01a289a7-1fe0-7ecc-9d5f-99c71c944130"
			return s.Greet(value)
		}},
		{name: "Go SDK failures", input: "failcause:boom", failures: func(dc converter.DataConverter) converter.FailureConverter {
			return goFailures{}
		}},
		{name: "no retry options", input: "fail:boom", body: func(th *java.Thread, value string) string {
			o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5)).SetTaskQueue(activityQueue)
			return NewActivityStub(th, tasksClass, o.Build()).(*tasksStub).Greet(value)
		}},
		{name: "failure message", input: "fail:boom", failures: func(dc converter.DataConverter) converter.FailureConverter {
			return mutateAll{newJavaFailures(dc), func(f *failurepb.Failure) {
				if f.GetActivityFailureInfo() != nil {
					f.Message = "activity error"
				}
			}}
		}},
	}
	type run struct {
		result  string
		history temporaltest.Run
		err     error
	}
	base := make([][3]run, len(inputs))
	seeded := make([]run, len(seeds))
	var wg sync.WaitGroup
	for i, in := range core {
		for k := range 3 {
			wg.Go(func() {
				r := &base[i][k]
				r.result, r.history, r.err = recordWorkflow(cp, fmt.Sprintf("workflow-%d", i), in, k == 2, workflowSeed{})
			})
		}
	}
	// The JVM's default zone, pinned as the Go runtime's is: a JVM run
	// only, since Date.toString on a Go workflow thread fails by name.
	var date run
	wg.Go(func() {
		date.result, date.history, date.err = recordWorkflow(cp, "workflow-date", "date", false, workflowSeed{})
	})
	for i, s := range seeds {
		wg.Go(func() {
			idx := indexOf(inputs, s.input)
			r := &seeded[i]
			r.result, r.history, r.err = recordWorkflow(cp, fmt.Sprintf("workflow-%d", idx), s.input, true, s)
		})
	}
	wg.Wait()
	if want := "Thu Jan 01 00:00:00 UTC 1970"; date.result != want {
		t.Errorf("the JVM's Date(0).toString() is %q (%v), want %q: its default zone is not pinned to the Go runtime's", date.result, date.err, want)
	}
	var wave sync.WaitGroup
	for i, in := range timers {
		for k := range 3 {
			wave.Go(func() {
				idx := len(core) + i
				r := &base[idx][k]
				r.result, r.history, r.err = recordWorkflow(cp, fmt.Sprintf("workflow-timer-%d", i), in, k == 2, workflowSeed{})
			})
		}
	}
	wave.Wait()
	for i, in := range inputs {
		ref, control, cand := base[i][0], base[i][1], base[i][2]
		for k, r := range base[i] {
			if r.history.Events == nil {
				t.Fatalf("%s run %d: no history: %v", in, k, r.err)
			}
		}
		if in == "time" {
			continue
		}
		if cand.result != ref.result {
			t.Errorf("%s: result Go %q, JVM %q", in, cand.result, ref.result)
		}
		if dir := os.Getenv("JAGO_TEMPORAL_KEEP"); dir != "" {
			for k, r := range base[i] {
				data, _ := stdjson.MarshalIndent(r.history.Events, "", " ")
				os.WriteFile(filepath.Join(dir, fmt.Sprintf("workflow-%d-%d.json", i, k)), data, 0o644)
			}
		}
		cmp := temporaltest.Compare(ref.history, control.history, cand.history)
		for _, d := range cmp.Diffs {
			t.Errorf("%s: %s", in, d)
		}
		t.Logf("%s: %d events, %d fields compared exactly, %d noise, %d set aside", in, cmp.Events, cmp.Compared, len(cmp.Noise), len(cmp.SetAside))
	}
	for i, s := range seeds {
		idx := indexOf(inputs, s.input)
		cmp := temporaltest.Compare(base[idx][0].history, base[idx][1].history, seeded[i].history)
		switch {
		case len(cmp.Diffs) > 0:
			t.Logf("seed %q caught: %s", s.name, cmp.Diffs[0])
		case seeded[i].result != base[idx][0].result:
			t.Logf("seed %q caught: result %q", s.name, seeded[i].result)
		default:
			t.Errorf("seed %q not caught", s.name)
		}
	}

	// Replay: every JVM history, with the Go workflow; then a changed
	// workflow (a different activity type) against the first.
	replay := func(name string, h temporaltest.Run, body func(th *java.Thread, value string) string, facts ...string) error {
		// Through Replay, from the JSON file the server's export writes,
		// as a generated binary's --jago.temporal-replay does.
		hist, err := h.Proto()
		if err != nil {
			return err
		}
		data, err := protojson.Marshal(hist)
		if err != nil {
			return err
		}
		f := filepath.Join(t.TempDir(), "history.json")
		if err := os.WriteFile(f, data, 0o644); err != nil {
			return err
		}
		args := append(facts, f)
		histories, err := ReplayArgs(args)
		if err != nil {
			return err
		}
		return Replay(webjava.JDK(), map[string]any{"PublicFlow": flow(body)}, histories)
	}
	// A history file holds neither the namespace nor the workflow id;
	// "info" reads both, so its replay is told them (from the JVM's
	// result, which reports them), and without them says why it differs.
	facts := func(in string, r run) []string {
		if in != "info" {
			return nil
		}
		f := strings.Split(r.result, "|")
		return []string{"--namespace=" + f[0], "--workflow-id=" + f[1]}
	}
	for i, in := range inputs {
		for k := range 2 {
			if err := replay(in, base[i][k].history, flowBody, facts(in, base[i][k])...); err != nil {
				t.Errorf("%s: the Go workflow does not replay JVM run %d: %v", in, k, err)
			}
		}
	}
	// The other direction (🎯T46): a JVM worker handed a Go history that
	// holds a timer. sleep0 has none; it is here because a zero sleep
	// that consumed an id would name the activity wrong.
	for _, in := range timers {
		out, err := replayOnJVM(t, cp, base[indexOf(inputs, in)][2].history)
		if err != nil || !strings.Contains(out, "REPLAY ok") {
			t.Errorf("%s: the JVM does not replay the Go history: %v\n%s", in, err, out)
		}
	}
	// A timer id that is not the Java SDK's fails both replayers, and
	// the error names the id that was stored. Rewriting by position
	// would let this succeed.
	for _, in := range []string{"sleep", "timer", "sleep-then", "then-sleep", "sleep-sleep", "timer-act-timer", "two-timers"} {
		idx := indexOf(inputs, in)
		if err := replay("seeded timer id", plantTimerIDs(t, base[idx][0].history), flowBody); err == nil || !strings.Contains(err.Error(), "seeded-timer-id") {
			t.Errorf("seed: a JVM %s history with a changed timer id: replay error %v, want the stored id named", in, err)
		} else {
			t.Logf("seeded timer id on %s caught by the Go replayer: %.240s", in, err)
		}
		if out, err := replayOnJVM(t, cp, plantTimerIDs(t, base[idx][2].history)); err == nil || !strings.Contains(out, "seeded-timer-id") {
			t.Errorf("seed: a Go %s history with a changed timer id: JVM replay %v\n%s, want the stored id named", in, err, out)
		} else {
			t.Logf("seeded timer id on %s caught by the JVM replayer: %.240s", in, out)
		}
	}
	// The Go SDK matches a scheduled activity by id and type alone; an
	// activity input computed from the namespace the history file does
	// not hold is caught by the input comparison, which says so.
	if err := replay("namespace as input", base[0][0].history, func(th *java.Thread, value string) string {
		o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
		o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
		return NewActivityStub(th, tasksClass, o.Build()).(*tasksStub).Greet(GetInfo(th).GetNamespace())
	}); err == nil || !strings.Contains(err.Error(), "with another input") || !strings.Contains(err.Error(), "the workflow read its namespace") {
		t.Errorf("seed: an activity input from the namespace: replay error %v, want the input and the namespace named", err)
	} else {
		t.Logf("seed with the namespace as activity input caught: %.240s", err)
	}
	info := indexOf(inputs, "info")
	if err := replay("info", base[info][0].history, flowBody); err == nil || !strings.Contains(err.Error(), "the workflow read its namespace and workflow id, which the history file does not hold") {
		t.Errorf("info replayed without its namespace and workflow id: error %v, want them named", err)
	}
	// An identity hash on the workflow's thread (a HashMap keyed by a
	// plain Object, whose iteration order differs between processes)
	// fails the workflow task by name, never replays differently.
	if err := replay("identity", base[0][0].history, func(th *java.Thread, value string) string {
		m := java.NewHashMap()
		m.Put(java.NewObject(), "a")
		return flowBody(th, value)
	}); err == nil || !strings.Contains(err.Error(), "identity hash") {
		t.Errorf("a workflow hashing an identity key: replay error %v, want the identity hash named", err)
	} else {
		t.Logf("identity hash on the workflow thread named: %.160s", err)
	}

	// Workflow.currentTimeMillis is the workflow clock: on the JVM and on
	// Go, the time the first workflow task started, as the history
	// records it; and replaying a JVM history through the Go workflow
	// computes the JVM's value. A Go workflow that read the wall clock
	// (the seed) computes another on replay.
	clock := indexOf(inputs, "time")
	for k, r := range base[clock] {
		if want := firstTaskStartedMillis(t, r.history); r.result != want {
			t.Errorf("time, run %d: Workflow.currentTimeMillis returned %q, want the first workflow task's start %q", k, r.result, want)
		}
	}
	replayed := func(h temporaltest.Run, body func(th *java.Thread, value string) string) string {
		var got string
		if err := replay("time", h, func(th *java.Thread, value string) string {
			got = body(th, value)
			return got
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	for k := range 2 {
		if got := replayed(base[clock][k].history, flowBody); got != base[clock][k].result {
			t.Errorf("time: replaying JVM run %d, the Go workflow computed %q, the JVM %q", k, got, base[clock][k].result)
		}
	}
	time.Sleep(2 * time.Millisecond)
	if err := replay("time", base[clock][0].history, func(th *java.Thread, value string) string {
		return strconv.FormatInt(time.Now().UnixMilli(), 10)
	}); err == nil || !strings.Contains(err.Error(), "computes another result") {
		t.Errorf("seed: a Go workflow reading the wall clock: replay error %v, want the result named", err)
	} else {
		t.Logf("seed with the wall clock caught: %.200s", err)
	}

	// The Go SDK's replayer matches the closing command by type alone;
	// Replay compares the outcome too. Seeds: another result (what
	// Date.toString answers in another zone), and a workflow that
	// completes where the history fails. Date.toString itself on a
	// workflow thread fails by name: it reads the default zone.
	if err := replay("other result", base[0][0].history, func(th *java.Thread, value string) string {
		flowBody(th, value)
		return "Thu Jan 01 10:00:00 AEST 1970"
	}); err == nil || !strings.Contains(err.Error(), "computes another result") {
		t.Errorf("seed: a workflow returning another result: replay error %v, want the result named", err)
	} else {
		t.Logf("seed with another result caught: %.200s", err)
	}
	failed := indexOf(inputs, "fail:boom")
	if err := replay("completes where the history fails", base[failed][0].history, func(th *java.Thread, value string) (s string) {
		defer func() {
			if recover() != nil {
				s = "recovered"
			}
		}()
		return flowBody(th, value)
	}); err == nil || !strings.Contains(err.Error(), "did not fail") {
		t.Errorf("seed: a workflow completing where the history fails: replay error %v, want the failure named", err)
	} else {
		t.Logf("seed completing where the history fails caught: %.200s", err)
	}
	if err := replay("Date.toString", base[0][0].history, func(th *java.Thread, value string) string {
		flowBody(th, value)
		return java.NewDateMillis(0).ToString()
	}); err == nil || !strings.Contains(err.Error(), "the default time zone") {
		t.Errorf("Date.toString on a workflow thread: replay error %v, want the default time zone named", err)
	} else {
		t.Logf("Date.toString on the workflow thread named: %.200s", err)
	}

	// The replay-aware logger: each Go execution logged its line once,
	// and the replays above logged none; a plain logger, the control,
	// logs again on replay.
	runID := func(h temporaltest.Run) string {
		attrs, _ := h.Events[0]["workflowExecutionStartedEventAttributes"].(map[string]any)
		id, _ := attrs["originalExecutionRunId"].(string)
		return id
	}
	for i, in := range inputs {
		if n := strings.Count(logs.String(), "flow "+runID(base[i][2].history)); n != 1 {
			t.Errorf("%s: the Go execution logged its line %d times, want once", in, n)
		}
		for k := range 2 {
			if id := runID(base[i][k].history); id == "" || strings.Contains(logs.String(), id) {
				t.Errorf("%s: replaying JVM run %d (%q) logged through the replay-aware logger:\n%s", in, k, id, logs.String())
			}
		}
	}
	plain := log.GetLoggerClass(flowClass)
	if err := replay("plain logger", base[0][0].history, func(th *java.Thread, value string) string {
		plain.Log(log.Info, "flow {}", []any{GetInfo(th).GetRunId()})
		return flowBody(th, value)
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), runID(base[0][0].history)) {
		t.Errorf("control: a plain logger logs nothing on replay either, so the replay-aware check is blind")
	}
	changed := func(th *java.Thread, value string) string {
		o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
		o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
		s := NewActivityStub(th, tasksClass, o.Build()).(*tasksStub)
		s.typeName = "Greet"
		return s.Greet(value)
	}
	// A replayer error, not only the outcome comparison's, carries the
	// hint when the workflow read a fact the history file lacks.
	if err := replay("changed after reading the workflow id", base[0][0].history, func(th *java.Thread, value string) string {
		GetInfo(th).GetWorkflowId()
		return changed(th, value)
	}); err == nil || !strings.Contains(err.Error(), "TMPRL1100") || !strings.Contains(err.Error(), "the workflow read its workflow id") {
		t.Errorf("a nondeterminism error after reading the workflow id: %v, want the replayer's error with the hint", err)
	}
	if err := replay("changed", base[0][0].history, changed); err == nil {
		t.Errorf("a workflow that schedules another activity type replays the JVM history without a nondeterminism error")
	} else {
		t.Logf("seeded nondeterministic change caught by the replayer: %v", err)
	}
}

// replayOnJVM runs Recorder's replay command: the JVM's
// WorkflowReplayer against one history file, one shot. startJVM is not
// used; that waits on standard input.
func replayOnJVM(t *testing.T, cp string, h temporaltest.Run) (string, error) {
	t.Helper()
	hist, err := h.Proto()
	if err != nil {
		return "", err
	}
	data, err := protojson.Marshal(hist)
	if err != nil {
		return "", err
	}
	f := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(f, data, 0o644); err != nil {
		return "", err
	}
	dir, err := filepath.Abs("testdata/recorder")
	if err != nil {
		return "", err
	}
	javaBin := "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		javaBin = filepath.Join(home, "bin", "java")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := child.CommandContext(ctx, javaBin, append(append([]string{}, pinnedJVM...), "-cp", cp, "Recorder.java", "replay", f)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// plantTimerIDs copies a history and writes a timer id neither SDK
// would produce. The copy keeps the later checks on the original.
func plantTimerIDs(t *testing.T, h temporaltest.Run) temporaltest.Run {
	t.Helper()
	out := h
	out.Events = make([]map[string]any, len(h.Events))
	n := 0
	for i, ev := range h.Events {
		cp := maps.Clone(ev)
		for _, key := range []string{"timerStartedEventAttributes", "timerFiredEventAttributes", "timerCanceledEventAttributes"} {
			attrs, ok := cp[key].(map[string]any)
			if !ok {
				continue
			}
			attrs = maps.Clone(attrs)
			attrs["timerId"] = "seeded-timer-id"
			cp[key] = attrs
			n++
		}
		out.Events[i] = cp
	}
	if n < 2 {
		t.Fatalf("planted %d timer ids, want at least a start and its fire", n)
	}
	return out
}

// recordWorkflow runs one case on a fresh dev server: the JVM activity
// worker, the workflow worker (Go when goes, else the JVM's), and the
// fixture's start from Go. It returns the workflow's result, or
// "failed", and its history.
func recordWorkflow(cp, id, input string, goes bool, seed workflowSeed) (string, temporaltest.Run, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := temporaltest.Start(ctx)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer server.Stop()
	act, err := startJVM(cp, "activity-worker", server.Target, activityQueue)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer act.stop()
	if goes {
		c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK(), failures: seed.failures})
		if err != nil {
			return "", temporaltest.Run{}, err
		}
		defer c.Close()
		w := c.NewWorker("fixture")
		body := flowBody
		if seed.body != nil {
			body = seed.body
		}
		w.RegisterWorkflow("PublicFlow", flow(body))
		if err := w.Start(); err != nil {
			return "", temporaltest.Run{}, err
		}
		defer w.Stop()
	} else {
		wf, err := startJVM(cp, "workflow-worker", server.Target, activityQueue)
		if err != nil {
			return "", temporaltest.Run{}, err
		}
		defer wf.stop()
		if _, err := wf.await("WORKER ready"); err != nil {
			return "", temporaltest.Run{}, err
		}
	}
	if _, err := act.await("WORKER ready"); err != nil {
		return "", temporaltest.Run{}, err
	}
	c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK()})
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer c.Close()
	callCtx, callCancel := context.WithTimeout(ctx, 10*time.Second)
	defer callCancel()
	var result string
	opts := NewWorkflowOptionsBuilder().SetTaskQueue("fixture").SetWorkflowID(id).Build()
	if err := c.ExecuteWorkflow(callCtx, opts, "PublicFlow", &result, input); err != nil {
		result = "failed"
		if !strings.Contains(err.Error(), "Activity") && !strings.Contains(err.Error(), "activity") {
			result = "failed: " + err.Error()
		}
	}
	history, err := server.History(ctx, "default", id)
	return result, history, err
}

// firstTaskStartedMillis is the epoch millisecond at which a run's
// first workflow task started, as its history records it.
func firstTaskStartedMillis(t *testing.T, h temporaltest.Run) string {
	for _, ev := range h.Events {
		if ev["eventType"] == "EVENT_TYPE_WORKFLOW_TASK_STARTED" {
			at, err := time.Parse(time.RFC3339Nano, ev["eventTime"].(string))
			if err != nil {
				t.Fatal(err)
			}
			return strconv.FormatInt(at.UnixMilli(), 10)
		}
	}
	t.Fatal("no workflow task started")
	return ""
}

// syncBuffer is a bytes.Buffer the workers' goroutines write at once.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// mutateAll changes every failure the converter writes.
type mutateAll struct {
	converter.FailureConverter
	change func(*failurepb.Failure)
}

func (m mutateAll) ErrorToFailure(err error) *failurepb.Failure {
	f := m.FailureConverter.ErrorToFailure(err)
	m.change(f)
	return f
}

// TestCancelSleepMatchesJVM cancels a workflow blocked in
// Workflow.sleep. The Java SDK completes that promise with
// CanceledFailure and, because the client asked, cancels the execution
// with an empty command, in the same task that cancels the timer. Two
// JVM runs decide the noise; the Go run is the candidate. Each run has
// its own server: a dev server's task ids count from a fixed start, and
// a second run on the same server would move them.
func TestCancelSleepMatchesJVM(t *testing.T) {
	cp := fixtureClasspath(t)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	const id = "cancel-sleep"
	jvm1 := cancelSleep(t, ctx, cp, id, false)
	jvm2 := cancelSleep(t, ctx, cp, id, false)
	got := cancelSleep(t, ctx, cp, id, true)
	cmp := temporaltest.Compare(jvm1, jvm2, got)
	for _, d := range cmp.Diffs {
		t.Errorf("cancel: %s", d)
	}
	if len(cmp.Diffs) > 0 {
		t.Logf("jvm: %s", eventTypes(jvm1))
		t.Logf("go:  %s", eventTypes(got))
	}
	t.Logf("cancel: %d events, %d fields compared exactly, %d noise, %d set aside", cmp.Events, cmp.Compared, len(cmp.Noise), len(cmp.SetAside))
	if err := replayFlow(t, jvm1, flowBody); err != nil {
		t.Errorf("the Go workflow does not replay the JVM's cancelled history: %v", err)
	}
	out, err := replayOnJVM(t, cp, got)
	if err != nil || !strings.Contains(out, "REPLAY ok") {
		t.Errorf("the JVM does not replay the Go cancelled history: %v\n%s", err, out)
	}
	if err := replayFlow(t, plantTimerIDs(t, jvm1), flowBody); err == nil || !strings.Contains(err.Error(), "seeded-timer-id") {
		t.Errorf("seed: a cancelled JVM history with a changed timer id: %v", err)
	}
	if out, err := replayOnJVM(t, cp, plantTimerIDs(t, got)); err == nil || !strings.Contains(out, "seeded-timer-id") {
		t.Errorf("seed: a cancelled Go history with a changed timer id: %v\n%s", err, out)
	}
}

func cancelSleep(t *testing.T, ctx context.Context, cp, id string, goes bool) temporaltest.Run {
	t.Helper()
	server, err := temporaltest.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if goes {
		w := c.NewWorker("fixture")
		w.RegisterWorkflow("PublicFlow", flow(flowBody))
		if err := w.Start(); err != nil {
			t.Fatal(err)
		}
		defer w.Stop()
	} else {
		j, err := startJVM(cp, "workflow-worker", server.Target, activityQueue)
		if err != nil {
			t.Fatal(err)
		}
		defer j.stop()
		if _, err := j.await("WORKER ready"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.SDK().ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: id, TaskQueue: "fixture"}, "PublicFlow", "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err := waitForEvent(ctx, server, id, "EVENT_TYPE_TIMER_STARTED"); err != nil {
		t.Fatal(err)
	}
	if err := c.SDK().CancelWorkflow(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	h, err := waitForEvent(ctx, server, id, "EVENT_TYPE_WORKFLOW_EXECUTION_CANCELED")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestCanceledInChainWalksTheCause(t *testing.T) {
	if !canceledInChain(canceledByRequest()) {
		t.Fatal("a CanceledFailure is a cancel cause")
	}
	wrapped := applicationFailure("wrapped", "wrapped", canceledByRequest())
	if !canceledInChain(wrapped) {
		t.Fatal("a CanceledFailure cause was not walked")
	}
	if canceledInChain(applicationFailure("wrapped", "wrapped", nil)) {
		t.Fatal("an application failure with no cause is a cancel")
	}
}

// TestCancelContinueMatchesJVM sleeps, takes a client cancel, catches
// it, and sleeps again. The second sleep's CanceledFailure is not
// caught. Java draws an id for that timer and sends no command; the
// execution cancels with one timer. A seeded id fails both replayers.
func TestCancelContinueMatchesJVM(t *testing.T) {
	matchClosed(t, "cancel-continue", "EVENT_TYPE_WORKFLOW_EXECUTION_CANCELED", true, true, 1)
}

// TestCancelCauseMatchesJVM wraps the caught cancel and throws that.
// The client did ask, so both SDKs cancel. The cause walk is what makes
// the Go side a cancellation rather than an application failure.
func TestCancelCauseMatchesJVM(t *testing.T) {
	matchClosed(t, "cancel-cause", "EVENT_TYPE_WORKFLOW_EXECUTION_CANCELED", true, true, 1)
}

// TestThrownCancelFailsTheWorkflow is a CanceledFailure the workflow
// throws with no client cancel. The execution fails.
func TestThrownCancelFailsTheWorkflow(t *testing.T) {
	matchClosed(t, "throw-cancel", "EVENT_TYPE_WORKFLOW_EXECUTION_FAILED", false, false, 0)
}

// TestUnsolicitedCancelCauseFailsTheWorkflow is an ApplicationFailure
// whose cause is a CanceledFailure, with no client cancel. Walking the
// cause must not turn that into a cancellation.
func TestUnsolicitedCancelCauseFailsTheWorkflow(t *testing.T) {
	matchClosed(t, "throw-wrapped", "EVENT_TYPE_WORKFLOW_EXECUTION_FAILED", false, false, 0)
}

func matchClosed(t *testing.T, input, terminal string, cancel, seed bool, timers int) {
	t.Helper()
	cp := fixtureClasspath(t)
	ctx, stop := context.WithTimeout(context.Background(), 8*time.Minute)
	defer stop()
	jvm1 := runFlow(t, ctx, cp, input, input, false, cancel, terminal)
	jvm2 := runFlow(t, ctx, cp, input, input, false, cancel, terminal)
	got := runFlow(t, ctx, cp, input, input, true, cancel, terminal)
	if n := countEvents(jvm1, "EVENT_TYPE_TIMER_STARTED"); n != timers {
		t.Errorf("%s JVM started %d timers, want %d", input, n, timers)
	}
	if n := countEvents(got, "EVENT_TYPE_TIMER_STARTED"); n != timers {
		t.Errorf("%s Go started %d timers, want %d", input, n, timers)
	}
	cmp := temporaltest.Compare(jvm1, jvm2, got)
	for _, d := range cmp.Diffs {
		t.Errorf("%s: %s", input, d)
	}
	if len(cmp.Diffs) > 0 {
		t.Logf("jvm: %s", eventTypes(jvm1))
		t.Logf("go:  %s", eventTypes(got))
	}
	t.Logf("%s: %d events, %d fields compared exactly, %d noise, %d set aside", input, cmp.Events, cmp.Compared, len(cmp.Noise), len(cmp.SetAside))
	if err := replayFlow(t, jvm1, flowBody); err != nil {
		t.Errorf("the Go workflow does not replay the JVM's %s history: %v", input, err)
	}
	out, err := replayOnJVM(t, cp, got)
	if err != nil || !strings.Contains(out, "REPLAY ok") {
		t.Errorf("the JVM does not replay the Go %s history: %v\n%s", input, err, out)
	}
	if !seed {
		return
	}
	if err := replayFlow(t, plantTimerIDs(t, jvm1), flowBody); err == nil || !strings.Contains(err.Error(), "seeded-timer-id") {
		t.Errorf("seed: a %s JVM history with a changed timer id: %v", input, err)
	}
	if out, err := replayOnJVM(t, cp, plantTimerIDs(t, got)); err == nil || !strings.Contains(out, "seeded-timer-id") {
		t.Errorf("seed: a %s Go history with a changed timer id: %v\n%s", input, err, out)
	}
}

func runFlow(t *testing.T, ctx context.Context, cp, id, input string, goes, cancel bool, terminal string) temporaltest.Run {
	t.Helper()
	server, err := temporaltest.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if goes {
		w := c.NewWorker("fixture")
		w.RegisterWorkflow("PublicFlow", flow(flowBody))
		if err := w.Start(); err != nil {
			t.Fatal(err)
		}
		defer w.Stop()
	} else {
		j, err := startJVM(cp, "workflow-worker", server.Target, activityQueue)
		if err != nil {
			t.Fatal(err)
		}
		defer j.stop()
		if _, err := j.await("WORKER ready"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.SDK().ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: id, TaskQueue: "fixture"}, "PublicFlow", input); err != nil {
		t.Fatal(err)
	}
	if cancel {
		if _, err := waitForEvent(ctx, server, id, "EVENT_TYPE_TIMER_STARTED"); err != nil {
			t.Fatal(err)
		}
		if err := c.SDK().CancelWorkflow(ctx, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	h, err := waitForEvent(ctx, server, id, terminal)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func countEvents(h temporaltest.Run, typ string) int {
	n := 0
	for _, ev := range h.Events {
		if ev["eventType"] == typ {
			n++
		}
	}
	return n
}

func waitForEvent(ctx context.Context, server *temporaltest.Server, id, want string) (temporaltest.Run, error) {
	deadline := time.Now().Add(45 * time.Second)
	var last temporaltest.Run
	for {
		h, err := server.History(ctx, "default", id)
		if err != nil {
			return h, err
		}
		last = h
		for _, ev := range h.Events {
			if ev["eventType"] == want {
				return h, nil
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return last, fmt.Errorf("no %s in %s", want, eventTypes(last))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func eventTypes(h temporaltest.Run) string {
	var b strings.Builder
	for i, ev := range h.Events {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%v", ev["eventType"])
	}
	return b.String()
}

func replayFlow(t *testing.T, h temporaltest.Run, body func(th *java.Thread, value string) string) error {
	t.Helper()
	hist, err := h.Proto()
	if err != nil {
		return err
	}
	data, err := protojson.Marshal(hist)
	if err != nil {
		return err
	}
	f := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(f, data, 0o644); err != nil {
		return err
	}
	return Replay(webjava.JDK(), map[string]any{"PublicFlow": flow(body)}, []History{{File: f}})
}
