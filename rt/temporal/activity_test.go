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
	"go.temporal.io/sdk/temporal"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

const activityQueue = "fixture-activities"

// greet is what jago build generates for the fixture's
// TasksImpl.greet registered on a Go worker: the translated body run by
// Invoke. It throws as Recorder.java's TasksImpl does.
func greet(w *Worker) func(ctx context.Context, value string) (string, error) {
	return func(ctx context.Context, value string) (string, error) {
		return Invoke(ctx, w, func(th *java.Thread) string {
			switch {
			case value == "failnull":
				panic(java.New0((*java.IllegalStateException).Init0))
			case strings.HasPrefix(value, "fail:"):
				panic(java.New1((*java.IllegalStateException).InitM, value[5:]))
			case strings.HasPrefix(value, "failcause:"):
				m := value[10:]
				cause := java.New1((*java.IllegalArgumentException).InitM, "inner "+m)
				panic(java.New2((*java.IllegalStateException).InitMC, m, java.Throwable(cause)))
			}
			return "hello " + value
		})
	}
}

// activitySeed changes one thing the runtime does, to show the test
// notices it.
type activitySeed struct {
	name     string
	input    string
	failures func(dc converter.DataConverter) converter.FailureConverter
	typeName string
}

// TestActivityFromGoMatchesJVM is 🎯T40's runtime half: PublicGreeting
// served by a Go worker on its own task queue, with PublicFlow on the
// JVM worker scheduling it there, leaves the history the JVM's own
// activity worker leaves, for a result, a thrown exception, one with a
// cause and one with no message. Two JVM runs per case decide the noise;
// the stack traces are set aside (temporaltest.SetAside). Four seeded
// faults are each caught.
func TestActivityFromGoMatchesJVM(t *testing.T) {
	cp := fixtureClasspath(t)
	inputs := []string{"sample", "fail:boom", "failcause:boom", "failnull"}
	seeds := []activitySeed{
		{name: "Go SDK failures", input: "failcause:boom", failures: func(dc converter.DataConverter) converter.FailureConverter {
			return goFailures{}
		}},
		{name: "non-retryable", input: "fail:boom", failures: func(dc converter.DataConverter) converter.FailureConverter {
			return mutate{newJavaFailures(dc), func(f *failurepb.Failure) { f.GetApplicationFailureInfo().NonRetryable = true }}
		}},
		{name: "cause dropped", input: "failcause:boom", failures: func(dc converter.DataConverter) converter.FailureConverter {
			return mutate{newJavaFailures(dc), func(f *failurepb.Failure) { f.Cause = nil }}
		}},
		{name: "activity name", input: "sample", typeName: "Greet"},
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
				id := fmt.Sprintf("activity-%d", i)
				r := &base[i][k]
				r.result, r.history, r.err = recordActivity(cp, id, in, k == 2, activitySeed{})
			})
		}
	}
	for i, s := range seeds {
		wg.Go(func() {
			idx := indexOf(inputs, s.input)
			r := &seeded[i]
			r.result, r.history, r.err = recordActivity(cp, fmt.Sprintf("activity-%d", idx), s.input, true, s)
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
				os.WriteFile(filepath.Join(dir, fmt.Sprintf("activity-%d-%d.json", i, k)), data, 0o644)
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
}

func indexOf(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	panic(x)
}

// recordActivity runs one case on a fresh dev server: the JVM workflow
// worker, the activity worker (Go when goes, else the JVM's), and the
// fixture's start from Go (TestStartFromGoMatchesJVM shows it is the
// JVM's). It returns the workflow's result, or its failure's message,
// and its history.
func recordActivity(cp, id, input string, goes bool, seed activitySeed) (string, temporaltest.Run, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := temporaltest.Start(ctx)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer server.Stop()
	wf, err := startJVM(cp, "workflow-worker", server.Target, activityQueue)
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer wf.stop()
	if goes {
		c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK(), failures: seed.failures})
		if err != nil {
			return "", temporaltest.Run{}, err
		}
		defer c.Close()
		w := c.NewWorker(activityQueue)
		name := "PublicGreeting"
		if seed.typeName != "" {
			name = seed.typeName
		}
		w.RegisterActivity(name, greet(w))
		if err := w.Start(); err != nil {
			return "", temporaltest.Run{}, err
		}
		defer w.Stop()
	} else {
		act, err := startJVM(cp, "activity-worker", server.Target, activityQueue)
		if err != nil {
			return "", temporaltest.Run{}, err
		}
		defer act.stop()
		if _, err := act.await("WORKER ready"); err != nil {
			return "", temporaltest.Run{}, err
		}
	}
	if _, err := wf.await("WORKER ready"); err != nil {
		return "", temporaltest.Run{}, err
	}
	c, err := Dial(ctx, &ClientOptions{Target: server.Target, JDK: webjava.JDK()})
	if err != nil {
		return "", temporaltest.Run{}, err
	}
	defer c.Close()
	// A Go activity runs in milliseconds; a run whose activity no one
	// picks up (a seeded name) is cut at 10 s, and its history read.
	callCtx, callCancel := context.WithTimeout(ctx, 10*time.Second)
	defer callCancel()
	var result string
	opts := NewWorkflowOptionsBuilder().SetTaskQueue("fixture").SetWorkflowID(id).Build()
	if err := c.ExecuteWorkflow(callCtx, opts, "PublicFlow", &result, input); err != nil {
		result = "failed"
	}
	history, err := server.History(ctx, "default", id)
	return result, history, err
}

// goFailures is the Go SDK's own failure converter, as a worker
// without javaFailures would write.
type goFailures struct{}

func (goFailures) ErrorToFailure(err error) *failurepb.Failure {
	return temporal.GetDefaultFailureConverter().ErrorToFailure(err)
}
func (goFailures) FailureToError(f *failurepb.Failure) error {
	return temporal.GetDefaultFailureConverter().FailureToError(f)
}

type mutate struct {
	converter.FailureConverter
	change func(*failurepb.Failure)
}

func (m mutate) ErrorToFailure(err error) *failurepb.Failure {
	f := m.FailureConverter.ErrorToFailure(err)
	if _, ok := err.(*JavaError); ok {
		m.change(f)
	}
	return f
}
