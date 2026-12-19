// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	"strings"
	"testing"

	commandpb "go.temporal.io/api/command/v1"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/api/workflowservice/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// The run id and counter 0 are the activity id in
// temporaltest/testdata/e2e-JVM-reference.json. Counter 1 is the next
// slot, which an activity-then-timer command must use.
const (
	timerFixtureRun = "01a28941-601d-79d4-99fd-3384f7c81099"
	timerUUID0      = "a01cc59b-351e-39d2-b85a-4c0dedd1d2d7"
	timerUUID1      = "0bfaddc5-34d7-3548-b0f8-ba48ccb09608"
)

func TestJavaTimerID(t *testing.T) {
	if got := javaTimerID(timerFixtureRun, 0); got != timerUUID0 {
		t.Fatalf("counter 0: got %s, want %s", got, timerUUID0)
	}
	if got := javaTimerID(timerFixtureRun, 1); got != timerUUID1 {
		t.Fatalf("counter 1: got %s, want %s", got, timerUUID1)
	}
}

func TestTimerCommandsUseTheJavaCounter(t *testing.T) {
	t.Run("activity then timer", func(t *testing.T) {
		r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
		timer := startTimer("11")
		r.rewriteCommands([]*commandpb.Command{scheduleActivity("keep"), timer})
		if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID1 {
			t.Fatalf("timer id %s, want counter 1 %s", got, timerUUID1)
		}
		if got := r.next; got != 0 {
			t.Fatalf("rewrite stored the counter (%d): the history fold would count the same commands again", got)
		}
	})
	t.Run("timer then activity", func(t *testing.T) {
		r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
		timer := startTimer("5")
		activity := scheduleActivity("keep")
		r.rewriteCommands([]*commandpb.Command{timer, activity})
		if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID0 {
			t.Fatalf("timer id %s, want counter 0 %s", got, timerUUID0)
		}
		if got := activity.GetScheduleActivityTaskCommandAttributes().GetActivityId(); got != "keep" {
			t.Fatalf("activity id rewritten to %s", got)
		}
	})
}

func TestTimerHistoryTranslatesMatchingIDs(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	started := timerStarted(5, timerUUID0)
	fired := timerFired(6, 5, timerUUID0)
	if err := r.fold([]*historypb.HistoryEvent{started, fired}); err != nil {
		t.Fatal(err)
	}
	if got := started.GetTimerStartedEventAttributes().GetTimerId(); got != "5" {
		t.Fatalf("started id %s, want the event id", got)
	}
	if got := fired.GetTimerFiredEventAttributes().GetTimerId(); got != "5" {
		t.Fatalf("fired id %s, want the started event id", got)
	}
	if r.next != 1 {
		t.Fatalf("next = %d, want 1", r.next)
	}
	// Already applied: a second fold counts nothing and leaves the
	// translated ids.
	if err := r.fold([]*historypb.HistoryEvent{started, fired}); err != nil {
		t.Fatal(err)
	}
	if r.next != 1 {
		t.Fatalf("second fold next = %d, want 1", r.next)
	}
}

func TestTimerRewriteThenFoldCountsOnce(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, applied: 4, goToJava: map[string]string{}}
	timer := startTimer("5")
	r.rewriteCommands([]*commandpb.Command{timer})
	// The completion's next task carries the new events only, not the
	// workflow's start, so the fold must not reset and must not count
	// the command a second time.
	started := timerStarted(5, timerUUID0)
	if err := r.fold([]*historypb.HistoryEvent{started}); err != nil {
		t.Fatal(err)
	}
	if r.next != 1 {
		t.Fatalf("next = %d after rewrite and fold, want 1", r.next)
	}
	next := startTimer("11")
	r.rewriteCommands([]*commandpb.Command{next})
	if got := next.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID1 {
		t.Fatalf("second timer %s, want counter 1 %s", got, timerUUID1)
	}
}

func TestTimerActivityAdvancesTheCounter(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	if err := r.fold([]*historypb.HistoryEvent{activityScheduled(5)}); err != nil {
		t.Fatal(err)
	}
	timer := startTimer("11")
	r.rewriteCommands([]*commandpb.Command{timer})
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID1 {
		t.Fatalf("timer after an activity is %s, want %s", got, timerUUID1)
	}
}

func TestTimerFullHistoryDoesNotDoubleCount(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	r.goToJava["99"] = timerUUID1 // an in-flight command the history does not have yet
	events := []*historypb.HistoryEvent{
		executionStarted(timerFixtureRun),
		timerStarted(5, timerUUID0),
	}
	if err := r.fold(events); err != nil {
		t.Fatal(err)
	}
	if err := r.fold(events); err != nil {
		t.Fatal(err)
	}
	if r.next != 1 {
		t.Fatalf("full history recounted to %d, want 1", r.next)
	}
	if r.goToJava["99"] != timerUUID1 {
		t.Fatalf("full history dropped an in-flight timer id: %v", r.goToJava)
	}
}

func TestTimerMismatchedIDIsNotRewritten(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	started := timerStarted(5, "seeded-timer-id")
	fired := timerFired(6, 5, "seeded-timer-id")
	err := r.fold([]*historypb.HistoryEvent{executionStarted(timerFixtureRun), started, fired})
	if err == nil || !strings.Contains(err.Error(), "seeded-timer-id") {
		t.Fatalf("error %v, want the planted id", err)
	}
	if got := started.GetTimerStartedEventAttributes().GetTimerId(); got != "seeded-timer-id" {
		t.Fatalf("planted start id rewritten to %s", got)
	}
	if got := fired.GetTimerFiredEventAttributes().GetTimerId(); got != "seeded-timer-id" {
		t.Fatalf("planted fired id rewritten to %s", got)
	}
	// The slot was still consumed, so a later timer is not given the
	// planted one's counter.
	if r.next != 1 {
		t.Fatalf("next = %d, want 1", r.next)
	}
}

func TestTimerFiredIDMustMatchItsStart(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	started := timerStarted(5, timerUUID0)
	fired := timerFired(6, 5, "seeded-timer-id")
	err := r.fold([]*historypb.HistoryEvent{started, fired})
	if err == nil || !strings.Contains(err.Error(), "seeded-timer-id") {
		t.Fatalf("error %v, want the planted fired id", err)
	}
	if got := fired.GetTimerFiredEventAttributes().GetTimerId(); got != "seeded-timer-id" {
		t.Fatalf("planted fired id rewritten to %s", got)
	}
	if got := started.GetTimerStartedEventAttributes().GetTimerId(); got != "5" {
		t.Fatalf("matching start id %s, want the event id", got)
	}
}

func TestJavaRequestsRewritesTimerIDs(t *testing.T) {
	const runID = "timer-wire-test-run"
	const token = "timer-wire-test-token"
	poll := &workflowservice.PollWorkflowTaskQueueResponse{
		TaskToken:         []byte(token),
		WorkflowExecution: &commonpb.WorkflowExecution{RunId: runID},
		History: &historypb.History{Events: []*historypb.HistoryEvent{
			executionStarted(timerFixtureRun),
		}},
	}
	invoker := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error { return nil }
	if err := javaRequests(context.Background(), "/Poll", &workflowservice.PollWorkflowTaskQueueRequest{}, poll, nil, invoker); err != nil {
		t.Fatal(err)
	}
	timer := startTimer("5")
	completed := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte(token),
		Commands:  []*commandpb.Command{timer},
	}
	if err := javaRequests(context.Background(), "/Respond", completed, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, invoker); err != nil {
		t.Fatal(err)
	}
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID0 {
		t.Fatalf("outgoing timer id %s, want %s", got, timerUUID0)
	}
	// The next task comes back inside the completion response. Its
	// history is partial: the timer's events and not the start.
	next := &workflowservice.RespondWorkflowTaskCompletedResponse{
		WorkflowTask: &workflowservice.PollWorkflowTaskQueueResponse{
			TaskToken:         []byte(token),
			WorkflowExecution: &commonpb.WorkflowExecution{RunId: runID},
			History: &historypb.History{Events: []*historypb.HistoryEvent{
				timerStarted(5, timerUUID0),
				timerFired(6, 5, timerUUID0),
			}},
		},
	}
	if err := javaRequests(context.Background(), "/Respond", completed, next, nil, invoker); err != nil {
		t.Fatal(err)
	}
	if got := next.WorkflowTask.History.Events[0].GetTimerStartedEventAttributes().GetTimerId(); got != "5" {
		t.Fatalf("incoming started id %s, want the event id", got)
	}
	if got := next.WorkflowTask.History.Events[1].GetTimerFiredEventAttributes().GetTimerId(); got != "5" {
		t.Fatalf("incoming fired id %s, want the started event id", got)
	}
	timerIDs.mu.Lock()
	delete(timerIDs.byRun, runID)
	delete(timerIDs.byToken, token)
	timerIDs.mu.Unlock()
}

func TestTimerRawHistoryTranslates(t *testing.T) {
	w := &timerWire{byRun: map[string]*timerRun{}, byToken: map[string]*timerRun{}}
	events := []*historypb.HistoryEvent{
		executionStarted(timerFixtureRun),
		timerStarted(5, timerUUID0),
		timerFired(6, 5, timerUUID0),
	}
	blob, err := proto.Marshal(&historypb.History{Events: events})
	if err != nil {
		t.Fatal(err)
	}
	resp := &workflowservice.GetWorkflowExecutionHistoryResponse{
		RawHistory: []*commonpb.DataBlob{{
			EncodingType: enumspb.ENCODING_TYPE_PROTO3,
			Data:         blob,
		}},
	}
	w.noteGet("run-raw", resp)
	if resp.RawHistory == nil {
		t.Fatal("raw history was dropped")
	}
	got, err := decodeHistoryBlob(resp.RawHistory[0])
	if err != nil {
		t.Fatal(err)
	}
	if id := got[1].GetTimerStartedEventAttributes().GetTimerId(); id != "5" {
		t.Fatalf("raw started id %s, want the event id", id)
	}
	if id := got[2].GetTimerFiredEventAttributes().GetTimerId(); id != "5" {
		t.Fatalf("raw fired id %s, want the started event id", id)
	}
	// The same bytes counted once. A second read of a fresh copy of
	// the original events must not move the counter.
	again := []*historypb.HistoryEvent{
		executionStarted(timerFixtureRun),
		timerStarted(5, timerUUID0),
	}
	blob, err = proto.Marshal(&historypb.History{Events: again})
	if err != nil {
		t.Fatal(err)
	}
	resp.RawHistory[0].Data = blob
	w.noteGet("run-raw", resp)
	if w.byRun["run-raw"].next != 1 {
		t.Fatalf("second raw history next = %d, want 1", w.byRun["run-raw"].next)
	}
}

func executionStarted(runID string) *historypb.HistoryEvent {
	return &historypb.HistoryEvent{
		EventId:   1,
		EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_STARTED,
		Attributes: &historypb.HistoryEvent_WorkflowExecutionStartedEventAttributes{
			WorkflowExecutionStartedEventAttributes: &historypb.WorkflowExecutionStartedEventAttributes{
				OriginalExecutionRunId: runID,
			},
		},
	}
}

func activityScheduled(id int64) *historypb.HistoryEvent {
	return &historypb.HistoryEvent{
		EventId:   id,
		EventType: enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED,
		Attributes: &historypb.HistoryEvent_ActivityTaskScheduledEventAttributes{
			ActivityTaskScheduledEventAttributes: &historypb.ActivityTaskScheduledEventAttributes{},
		},
	}
}

func timerStarted(id int64, timerID string) *historypb.HistoryEvent {
	return &historypb.HistoryEvent{
		EventId:   id,
		EventType: enumspb.EVENT_TYPE_TIMER_STARTED,
		Attributes: &historypb.HistoryEvent_TimerStartedEventAttributes{
			TimerStartedEventAttributes: &historypb.TimerStartedEventAttributes{TimerId: timerID},
		},
	}
}

func timerFired(id, started int64, timerID string) *historypb.HistoryEvent {
	return &historypb.HistoryEvent{
		EventId:   id,
		EventType: enumspb.EVENT_TYPE_TIMER_FIRED,
		Attributes: &historypb.HistoryEvent_TimerFiredEventAttributes{
			TimerFiredEventAttributes: &historypb.TimerFiredEventAttributes{
				TimerId: timerID, StartedEventId: started,
			},
		},
	}
}

func startTimer(id string) *commandpb.Command {
	return &commandpb.Command{
		Attributes: &commandpb.Command_StartTimerCommandAttributes{
			StartTimerCommandAttributes: &commandpb.StartTimerCommandAttributes{TimerId: id},
		},
	}
}

func scheduleActivity(id string) *commandpb.Command {
	return &commandpb.Command{
		Attributes: &commandpb.Command_ScheduleActivityTaskCommandAttributes{
			ScheduleActivityTaskCommandAttributes: &commandpb.ScheduleActivityTaskCommandAttributes{ActivityId: id},
		},
	}
}
