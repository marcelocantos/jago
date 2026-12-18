// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"strings"
	"testing"
	"time"

	commandpb "go.temporal.io/api/command/v1"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	failurepb "go.temporal.io/api/failure/v1"
	historypb "go.temporal.io/api/history/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// TestSameFailure: replay compares a failure's kind and its fields, not
// just its message, and its detail payloads by data and encoding.
func TestSameFailure(t *testing.T) {
	payload := func(data string) *commonpb.Payloads {
		return &commonpb.Payloads{Payloads: []*commonpb.Payload{{Metadata: map[string][]byte{"encoding": []byte("json/plain")}, Data: []byte(data)}}}
	}
	app := func(typ string, details *commonpb.Payloads) *failurepb.Failure {
		return &failurepb.Failure{Message: "boom", Source: "JavaSDK", StackTrace: "here",
			FailureInfo: &failurepb.Failure_ApplicationFailureInfo{ApplicationFailureInfo: &failurepb.ApplicationFailureInfo{Type: typ, Details: details}}}
	}
	timeout := &failurepb.Failure{Message: "boom", Source: "JavaSDK",
		FailureInfo: &failurepb.Failure_TimeoutFailureInfo{TimeoutFailureInfo: &failurepb.TimeoutFailureInfo{}}}
	other := app("E", payload(`"a"`))
	other.StackTrace = "elsewhere"
	cases := []struct {
		name      string
		got, want *failurepb.Failure
		same      bool
	}{
		{"equal but for the stack trace", app("E", payload(`"a"`)), other, true},
		{"a timeout and an application failure with the same message", timeout, app("E", nil), false},
		{"details a and b", app("E", payload(`"a"`)), app("E", payload(`"b"`)), false},
		{"details and none", app("E", payload(`"a"`)), app("E", nil), false},
		{"another type", app("E", nil), app("F", nil), false},
	}
	for _, c := range cases {
		if got := sameFailure(c.got, c.want); got != c.same {
			t.Errorf("%s: sameFailure = %v, want %v", c.name, got, c.same)
		}
	}
}

// TestReplayArgs: --namespace= and --workflow-id= apply to the files
// after them; anything else beginning with - is refused.
func TestReplayArgs(t *testing.T) {
	h, err := ReplayArgs([]string{"a.json", "--namespace=ns", "--workflow-id=w", "b.json"})
	if err != nil || len(h) != 2 || h[0] != (History{File: "a.json"}) || h[1] != (History{"b.json", "ns", "w"}) {
		t.Fatalf("ReplayArgs = %+v, %v", h, err)
	}
	if _, err := ReplayArgs([]string{"--run-id=x", "a.json"}); err == nil {
		t.Fatal("ReplayArgs accepted --run-id=")
	}
}

// TestMatchesActivities: replay compares every field of each scheduled
// activity with the history's, in order (the Go SDK's own replayer
// matches an activity by id and type alone), after the server's
// normalisation; the fields it does not compare are named.
func TestMatchesActivities(t *testing.T) {
	dc := converter.GetDefaultDataConverter()
	input, err := dc.ToPayloads("a")
	if err != nil {
		t.Fatal(err)
	}
	result, err := dc.ToPayloads("r")
	if err != nil {
		t.Fatal(err)
	}
	// The event the server records for StartToClose 5s, at most one
	// attempt, on queue q, in a run of workflow queue wfq with no run
	// timeout.
	event := func(run time.Duration, edit func(*historypb.ActivityTaskScheduledEventAttributes)) *historypb.History {
		a := &historypb.ActivityTaskScheduledEventAttributes{
			ActivityId: "1", ActivityType: &commonpb.ActivityType{Name: "Greet"}, Input: input,
			TaskQueue:           &taskqueuepb.TaskQueue{Name: "q", Kind: enumspb.TASK_QUEUE_KIND_NORMAL},
			StartToCloseTimeout: durationpb.New(5 * time.Second), ScheduleToCloseTimeout: durationpb.New(0), ScheduleToStartTimeout: durationpb.New(0),
			RetryPolicy:                  &commonpb.RetryPolicy{InitialInterval: durationpb.New(time.Second), MaximumInterval: durationpb.New(100 * time.Second), BackoffCoefficient: 2, MaximumAttempts: 1},
			WorkflowTaskCompletedEventId: 4,
		}
		if edit != nil {
			edit(a)
		}
		return &historypb.History{Events: []*historypb.HistoryEvent{
			{EventId: 1, EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_STARTED, Attributes: &historypb.HistoryEvent_WorkflowExecutionStartedEventAttributes{
				WorkflowExecutionStartedEventAttributes: &historypb.WorkflowExecutionStartedEventAttributes{TaskQueue: &taskqueuepb.TaskQueue{Name: "wfq"}, WorkflowRunTimeout: durationpb.New(run)}}},
			{EventId: 5, EventType: enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED, Attributes: &historypb.HistoryEvent_ActivityTaskScheduledEventAttributes{ActivityTaskScheduledEventAttributes: a}},
			{EventId: 9, EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_COMPLETED, Attributes: &historypb.HistoryEvent_WorkflowExecutionCompletedEventAttributes{
				WorkflowExecutionCompletedEventAttributes: &historypb.WorkflowExecutionCompletedEventAttributes{Result: result}}},
		}}
	}
	options := func(edit func(*workflow.ActivityOptions)) workflow.ActivityOptions {
		o := workflow.ActivityOptions{TaskQueue: "q", StartToCloseTimeout: 5 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}}
		if edit != nil {
			edit(&o)
		}
		return o
	}
	activity := func(typ, arg string, edit func(*workflow.ActivityOptions)) []scheduledActivity {
		return []scheduledActivity{{activityType: typ, args: []any{arg}, options: options(edit)}}
	}
	onWorkflowQueue := func(o *workflow.ActivityOptions) { o.TaskQueue = "" }
	cases := []struct {
		name  string
		act   []scheduledActivity
		event func(*historypb.ActivityTaskScheduledEventAttributes)
		want  string // "" when it matches
	}{
		{"the same activity", activity("Greet", "a", nil), nil, ""},
		{"the workflow's own queue", activity("Greet", "a", onWorkflowQueue), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.TaskQueue.Name, a.UseWorkflowBuildId = "wfq", true
		}, ""},
		{"the workflow's queue against payments", activity("Greet", "a", onWorkflowQueue), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.TaskQueue.Name, a.UseWorkflowBuildId = "payments", true
		}, `with task_queue {name:"payments"`},
		{"another type", activity("Wave", "a", nil), nil, "and the replayed workflow Wave"},
		{"another task queue", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.TaskQueue = "p" }), nil, `with task_queue {name:"q"`},
		{"another input", activity("Greet", "b", nil), nil, "with another input"},
		{"a 1s start-to-close against 1h", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.StartToCloseTimeout = time.Hour }), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.StartToCloseTimeout = durationpb.New(time.Second)
		}, "with start_to_close_timeout"},
		// Only the schedule-to-close timeout differs: 1m replayed (which
		// the server also makes the schedule-to-start), 2m recorded.
		{"a schedule-to-close timeout", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.ScheduleToCloseTimeout = time.Minute }), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.ScheduleToCloseTimeout, a.ScheduleToStartTimeout = durationpb.New(2*time.Minute), durationpb.New(time.Minute)
		}, "with schedule_to_close_timeout"},
		{"a heartbeat timeout", activity("Greet", "a", func(o *workflow.ActivityOptions) {
			o.ScheduleToCloseTimeout, o.HeartbeatTimeout = time.Minute, time.Second
		}), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.ScheduleToCloseTimeout, a.ScheduleToStartTimeout, a.StartToCloseTimeout = durationpb.New(time.Minute), durationpb.New(time.Minute), durationpb.New(5*time.Second)
		}, "with heartbeat_timeout"},
		{"another retry policy", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.RetryPolicy = nil }), nil, "with retry_policy"},
		{"a header", []scheduledActivity{{activityType: "Greet", args: []any{"a"}, options: options(nil), header: map[string]*commonpb.Payload{"k": input.Payloads[0]}}}, nil, "with header"},
		{"a schedule-to-start timeout", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.ScheduleToStartTimeout = time.Second }), nil, "with schedule_to_start_timeout"},
		// A one-minute run caps the timeouts the server fills in.
		{"timeouts capped by the run timeout", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.StartToCloseTimeout = time.Hour }), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.StartToCloseTimeout, a.ScheduleToCloseTimeout, a.ScheduleToStartTimeout = durationpb.New(time.Minute), durationpb.New(time.Minute), durationpb.New(time.Minute)
		}, ""},
		// The server caps the heartbeat by start-to-close (1.33.0),
		// after filling the other timeouts.
		{"a heartbeat capped by start-to-close", activity("Greet", "a", func(o *workflow.ActivityOptions) {
			o.ScheduleToCloseTimeout, o.StartToCloseTimeout, o.HeartbeatTimeout = time.Hour, 30*time.Second, time.Minute
		}), func(a *historypb.ActivityTaskScheduledEventAttributes) {
			a.ScheduleToCloseTimeout, a.ScheduleToStartTimeout = durationpb.New(time.Hour), durationpb.New(time.Hour)
			a.StartToCloseTimeout, a.HeartbeatTimeout = durationpb.New(30*time.Second), durationpb.New(30*time.Second)
		}, ""},
		{"a priority", activity("Greet", "a", func(o *workflow.ActivityOptions) { o.Priority = temporal.Priority{PriorityKey: 2} }), nil, "with priority"},
		{"the workflow's build id", activity("Greet", "a", nil), func(a *historypb.ActivityTaskScheduledEventAttributes) { a.UseWorkflowBuildId = true }, "with use_workflow_build_id"},
		{"no activity", nil, nil, "which the replayed workflow did not"},
	}
	for _, c := range cases {
		o := &replayOutcome{activities: c.act, done: true, result: "r"}
		// Every case runs without a run timeout but this one.
		run := map[string]time.Duration{"timeouts capped by the run timeout": time.Minute}[c.name]
		err := o.matches(event(run, c.event), dc, nil)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error naming %q", c.name, err, c.want)
		}
	}
}

// TestActivityFieldsAccounted: every field of the scheduling command and
// of the event it becomes is compared or named with why it is not.
func TestActivityFieldsAccounted(t *testing.T) {
	cf := (&commandpb.ScheduleActivityTaskCommandAttributes{}).ProtoReflect().Descriptor().Fields()
	ef := (&historypb.ActivityTaskScheduledEventAttributes{}).ProtoReflect().Descriptor().Fields()
	for i := range cf.Len() {
		n := cf.Get(i).Name()
		_, only := activityCommandOnly[n]
		if only == (ef.ByName(n) != nil) {
			t.Errorf("command field %s: in the event %v, listed as command-only %v", n, ef.ByName(n) != nil, only)
		}
	}
	for i := range ef.Len() {
		n := ef.Get(i).Name()
		_, only := activityEventOnly[n]
		if only == (cf.ByName(n) != nil) {
			t.Errorf("event field %s: in the command %v, listed as event-only %v", n, cf.ByName(n) != nil, only)
		}
	}
	for n := range activityComparedApart {
		if cf.ByName(n) == nil || ef.ByName(n) == nil {
			t.Errorf("%s is compared apart but is not a field of both", n)
		}
	}
}

// TestNormalisationMatchesTheServer: normalise copies the server the
// test image runs; a new server needs the copy checked against its
// source (chasm/lib/activity/validator.go) before this passes again.
func TestNormalisationMatchesTheServer(t *testing.T) {
	if normalisedFor != temporaltest.ServerVersion {
		t.Fatalf("normalise copies Temporal Server %s, and the test image runs %s: compare it with that server's chasm/lib/activity/validator.go and retrypolicy, then update normalisedFor", normalisedFor, temporaltest.ServerVersion)
	}
}
