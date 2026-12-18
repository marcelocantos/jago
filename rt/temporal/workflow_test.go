// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	stdjson "encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/marcelocantos/jago/rt/java"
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

// flowBody is what jago build generates for Recorder's FlowImpl.run on
// the activity test's queue: the options built through the modelled
// builders, the stub made by Workflow.newActivityStub, its method
// called.
func flowBody(th *java.Thread, value string) string {
	o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
	o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
	return NewActivityStub(th, tasksClass, o.Build()).(*tasksStub).Greet(value)
}

func flow(w *Worker, body func(th *java.Thread, value string) string) func(ctx workflow.Context, value string) (string, error) {
	return func(ctx workflow.Context, value string) (string, error) {
		return Run(ctx, w, func(th *java.Thread) string { return body(th, value) })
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
	inputs := []string{"sample", "fail:boom", "failcause:boom", "failnull"}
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
	for i, in := range inputs {
		for k := range 3 {
			wg.Go(func() {
				r := &base[i][k]
				r.result, r.history, r.err = recordWorkflow(cp, fmt.Sprintf("workflow-%d", i), in, k == 2, workflowSeed{})
			})
		}
	}
	for i, s := range seeds {
		wg.Go(func() {
			idx := indexOf(inputs, s.input)
			r := &seeded[i]
			r.result, r.history, r.err = recordWorkflow(cp, fmt.Sprintf("workflow-%d", idx), s.input, true, s)
		})
	}
	wg.Wait()
	for i, in := range inputs {
		ref, control, cand := base[i][0], base[i][1], base[i][2]
		for k, r := range base[i] {
			if r.history.Events == nil {
				t.Fatalf("%s run %d: no history: %v", in, k, r.err)
			}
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
	replay := func(name string, h temporaltest.Run, body func(th *java.Thread, value string) string) error {
		hist, err := h.Proto()
		if err != nil {
			return err
		}
		r := worker.NewWorkflowReplayer()
		w := &Worker{Queue: "fixture", names: map[string]bool{}}
		r.RegisterWorkflowWithOptions(flow(w, body), workflow.RegisterOptions{Name: "PublicFlow"})
		return r.ReplayWorkflowHistory(nil, hist)
	}
	for i, in := range inputs {
		for k := range 2 {
			if err := replay(in, base[i][k].history, flowBody); err != nil {
				t.Errorf("%s: the Go workflow does not replay JVM run %d: %v", in, k, err)
			}
		}
	}
	changed := func(th *java.Thread, value string) string {
		o := NewActivityOptionsBuilder().SetStartToCloseTimeout(java.DurationOfSeconds(5))
		o.SetTaskQueue(activityQueue).SetRetryOptions(NewRetryOptionsBuilder().SetMaximumAttempts(1).Build())
		s := NewActivityStub(th, tasksClass, o.Build()).(*tasksStub)
		s.typeName = "Greet"
		return s.Greet(value)
	}
	if err := replay("changed", base[0][0].history, changed); err == nil {
		t.Errorf("a workflow that schedules another activity type replays the JVM history without a nondeterminism error")
	} else {
		t.Logf("seeded nondeterministic change caught by the replayer: %v", err)
	}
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
		w.RegisterWorkflow("PublicFlow", flow(w, body))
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
