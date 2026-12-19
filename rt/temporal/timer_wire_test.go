// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	commandpb "go.temporal.io/api/command/v1"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/web/webjava"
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
		rewrite(t, r, []*commandpb.Command{scheduleActivity("keep"), timer})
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
		rewrite(t, r, []*commandpb.Command{timer, activity})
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
	rewrite(t, r, []*commandpb.Command{timer})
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
	rewrite(t, r, []*commandpb.Command{next})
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
	rewrite(t, r, []*commandpb.Command{timer})
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID1 {
		t.Fatalf("timer after an activity is %s, want %s", got, timerUUID1)
	}
}

func TestTimerFullHistoryDoesNotDoubleCount(t *testing.T) {
	r := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	r.goToJava["99"] = timerUUID1 // an in-flight command the history does not have yet
	// Each fold is a fresh server history. The first rewrites the Java
	// id to the Go event id in place; folding that slice again would
	// present a Go-form id, which a live task must reject.
	events := func() []*historypb.HistoryEvent {
		return []*historypb.HistoryEvent{
			executionStarted(timerFixtureRun),
			timerStarted(5, timerUUID0),
		}
	}
	if err := r.fold(events()); err != nil {
		t.Fatal(err)
	}
	if err := r.fold(events()); err != nil {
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

func rewrite(t *testing.T, r *timerRun, cmds []*commandpb.Command) {
	t.Helper()
	if err := r.rewriteCommands(cmds); err != nil {
		t.Fatal(err)
	}
}

func TestJavaRequestsRejectsAStartTimerWithNoRun(t *testing.T) {
	invoked := false
	invoker := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		invoked = true
		return nil
	}
	timer := startTimer("5")
	unknown := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte("timer-unknown-token"),
		Commands:  []*commandpb.Command{timer},
	}
	err := javaRequests(context.Background(), "/Respond", unknown, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, invoker)
	if err == nil || !strings.Contains(err.Error(), "no run") {
		t.Fatalf("unknown token: %v, want the missing run named", err)
	}
	if invoked {
		t.Fatal("the task was sent with a timer whose run is unknown")
	}
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != "5" {
		t.Fatalf("timer id rewritten to %s", got)
	}

	// An activity completion with no run still goes out: it carries no
	// timer id to get wrong.
	invoked = false
	activity := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte("timer-unknown-token"),
		Commands:  []*commandpb.Command{scheduleActivity("keep")},
	}
	if err := javaRequests(context.Background(), "/Respond", activity, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, invoker); err != nil {
		t.Fatal(err)
	}
	if !invoked {
		t.Fatal("an activity completion with no run was refused")
	}

	// A run that was polled but never learnt its original run id cannot
	// derive a Java timer id either.
	const runID = "timer-no-original-run"
	const token = "timer-no-original-token"
	t.Cleanup(func() {
		timerIDs.mu.Lock()
		delete(timerIDs.byRun, runID)
		delete(timerIDs.byToken, token)
		timerIDs.mu.Unlock()
	})
	poll := &workflowservice.PollWorkflowTaskQueueResponse{
		TaskToken:         []byte(token),
		WorkflowExecution: &commonpb.WorkflowExecution{RunId: runID},
		History:           &historypb.History{},
	}
	invoked = false
	if err := javaRequests(context.Background(), "/Poll", &workflowservice.PollWorkflowTaskQueueRequest{}, poll, nil, invoker); err != nil {
		t.Fatal(err)
	}
	bare := startTimer("5")
	completed := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte(token),
		Commands:  []*commandpb.Command{bare},
	}
	invoked = false
	err = javaRequests(context.Background(), "/Respond", completed, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, invoker)
	if err == nil || !strings.Contains(err.Error(), "original execution run id") {
		t.Fatalf("empty original run id: %v", err)
	}
	if invoked {
		t.Fatal("the task was sent with a timer and no original run id")
	}
	if got := bare.GetStartTimerCommandAttributes().GetTimerId(); got != "5" {
		t.Fatalf("timer id rewritten to %s", got)
	}
	timerIDs.mu.Lock()
	if _, ok := timerIDs.byRun[runID]; !ok {
		timerIDs.mu.Unlock()
		t.Fatal("a failed rewrite evicted the run")
	}
	timerIDs.mu.Unlock()
}

func TestReplayRejectsGoFormTimerID(t *testing.T) {
	h := &historypb.History{Events: []*historypb.HistoryEvent{
		executionStarted(timerFixtureRun),
		timerStarted(5, "5"),
	}}
	data, err := protojson.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	err = Replay(webjava.JDK(), map[string]any{"PublicFlow": flow(flowBody)}, []History{{File: f}})
	if err == nil || !strings.Contains(err.Error(), `"5"`) || !strings.Contains(err.Error(), timerUUID0) {
		t.Fatalf("replay error %v, want the Go-form id and %s", err, timerUUID0)
	}
}

func TestTimerRunEvictedWhenTheWorkflowCloses(t *testing.T) {
	w := &timerWire{byRun: map[string]*timerRun{}, byToken: map[string]*timerRun{}}
	const runID = "timer-close-run"
	const token = "timer-close-token"
	w.notePoll(&workflowservice.PollWorkflowTaskQueueResponse{
		TaskToken:         []byte(token),
		WorkflowExecution: &commonpb.WorkflowExecution{RunId: runID},
		History:           &historypb.History{Events: []*historypb.HistoryEvent{executionStarted(timerFixtureRun)}},
	})
	timer := startTimer("5")
	req := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte(token),
		Commands: []*commandpb.Command{timer, {
			Attributes: &commandpb.Command_CompleteWorkflowExecutionCommandAttributes{
				CompleteWorkflowExecutionCommandAttributes: &commandpb.CompleteWorkflowExecutionCommandAttributes{},
			},
		}},
	}
	if err := w.outgoing(req); err != nil {
		t.Fatal(err)
	}
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID0 {
		t.Fatalf("timer id %s, want %s", got, timerUUID0)
	}
	w.mu.Lock()
	if _, ok := w.byRun[runID]; !ok {
		w.mu.Unlock()
		t.Fatal("outgoing evicted the run before the completion RPC")
	}
	w.mu.Unlock()
	w.evictClosed(req)
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.byRun[runID]; ok {
		t.Fatal("the run is still registered after the workflow completed")
	}
	if _, ok := w.byToken[token]; ok {
		t.Fatal("the task token is still registered after the workflow completed")
	}
}

func TestRewriteUsesADrawnTimerIDAheadOfTheEventCount(t *testing.T) {
	slot2 := javaTimerID(timerFixtureRun, 2)
	r := &timerRun{
		originalRunID: timerFixtureRun,
		goToJava:      map[string]string{},
		// Slot 1 was drawn and dropped. It is not queued, and it is not an event.
		pending: []string{timerUUID0, slot2},
	}
	first := startTimer("5")
	second := startTimer("7")
	rewrite(t, r, []*commandpb.Command{first, second})
	if got := first.GetStartTimerCommandAttributes().GetTimerId(); got != timerUUID0 {
		t.Fatalf("first timer %s, want %s", got, timerUUID0)
	}
	if got := second.GetStartTimerCommandAttributes().GetTimerId(); got != slot2 {
		t.Fatalf("second timer %s, want the drawn id %s", got, slot2)
	}
	if len(r.pending) != 2 {
		t.Fatalf("rewrite consumed %d drawn ids before the completion succeeded", 2-len(r.pending))
	}
	if r.next != 0 {
		t.Fatalf("rewrite stored the counter (%d)", r.next)
	}
	started := timerStarted(5, timerUUID0)
	skipped := timerStarted(7, slot2)
	if err := r.fold([]*historypb.HistoryEvent{started, skipped}); err != nil {
		t.Fatal(err)
	}
	if got := skipped.GetTimerStartedEventAttributes().GetTimerId(); got != "7" {
		t.Fatalf("drawn id translated to %s, want the event id", got)
	}
	// A history file has no draw. The second event's id is one slot
	// ahead of the events, and replay must say so.
	cold := &timerRun{originalRunID: timerFixtureRun, goToJava: map[string]string{}}
	err := cold.fold([]*historypb.HistoryEvent{timerStarted(5, timerUUID0), timerStarted(7, slot2)})
	if err == nil || !strings.Contains(err.Error(), slot2) || !strings.Contains(err.Error(), timerUUID1) {
		t.Fatalf("cold replay error %v, want the stored id %s and the event-count id %s", err, slot2, timerUUID1)
	}
	// The Go-form id is still not a Java id, even when a draw was queued.
	bad := &timerRun{
		originalRunID: timerFixtureRun,
		goToJava:      map[string]string{"5": timerUUID0, "7": slot2},
	}
	err = bad.fold([]*historypb.HistoryEvent{timerStarted(5, timerUUID0), timerStarted(7, "7")})
	if err == nil || !strings.Contains(err.Error(), `"7"`) || !strings.Contains(err.Error(), slot2) {
		t.Fatalf("Go-form id error %v, want it named against %s", err, slot2)
	}
}

func TestJavaRequestsKeepsTheRunWhenCompletionFails(t *testing.T) {
	const runID = "timer-retry-run"
	const token = "timer-retry-token"
	t.Cleanup(func() {
		timerIDs.mu.Lock()
		delete(timerIDs.byRun, runID)
		delete(timerIDs.byToken, token)
		timerIDs.mu.Unlock()
	})
	poll := &workflowservice.PollWorkflowTaskQueueResponse{
		TaskToken:         []byte(token),
		WorkflowExecution: &commonpb.WorkflowExecution{RunId: runID},
		History:           &historypb.History{Events: []*historypb.HistoryEvent{executionStarted(timerFixtureRun)}},
	}
	fail := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		return fmt.Errorf("completion rpc failed")
	}
	okInvoke := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error { return nil }
	if err := javaRequests(context.Background(), "/Poll", &workflowservice.PollWorkflowTaskQueueRequest{}, poll, nil, okInvoke); err != nil {
		t.Fatal(err)
	}
	timerIDs.mu.Lock()
	timerIDs.byRun[runID].pending = []string{javaTimerID(timerFixtureRun, 2)}
	timerIDs.mu.Unlock()
	timer := startTimer("5")
	completed := &workflowservice.RespondWorkflowTaskCompletedRequest{
		TaskToken: []byte(token),
		Commands: []*commandpb.Command{timer, {
			Attributes: &commandpb.Command_CompleteWorkflowExecutionCommandAttributes{
				CompleteWorkflowExecutionCommandAttributes: &commandpb.CompleteWorkflowExecutionCommandAttributes{},
			},
		}},
	}
	err := javaRequests(context.Background(), "/Respond", completed, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, fail)
	if err == nil || !strings.Contains(err.Error(), "completion rpc failed") {
		t.Fatalf("failed completion: %v", err)
	}
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != javaTimerID(timerFixtureRun, 2) {
		t.Fatalf("timer id %s, want the drawn id", got)
	}
	timerIDs.mu.Lock()
	run, ok := timerIDs.byRun[runID]
	pending := 0
	if ok {
		pending = len(run.pending)
	}
	timerIDs.mu.Unlock()
	if !ok {
		t.Fatal("a failed completion evicted the run")
	}
	if pending != 1 {
		t.Fatalf("a failed completion consumed the drawn id (%d left)", pending)
	}
	if err := javaRequests(context.Background(), "/Respond", completed, &workflowservice.RespondWorkflowTaskCompletedResponse{}, nil, okInvoke); err != nil {
		t.Fatal(err)
	}
	if got := timer.GetStartTimerCommandAttributes().GetTimerId(); got != javaTimerID(timerFixtureRun, 2) {
		t.Fatalf("retried timer id %s, want the same drawn id", got)
	}
	timerIDs.mu.Lock()
	defer timerIDs.mu.Unlock()
	if _, ok := timerIDs.byRun[runID]; ok {
		t.Fatal("a successful closing completion left the run registered")
	}
}

// TestTimerAbandonedTaskUsesTheNextDraw drives the queue through
// NewTimer. The first task draws a timer and never completes. The
// next task's timer must get the second slot, not the stale head.
func TestTimerAbandonedTaskUsesTheNextDraw(t *testing.T) {
	token1 := t.Name() + "-1"
	token2 := t.Name() + "-2"
	var current string
	var poisoned bool
	t.Cleanup(func() {
		timerIDs.mu.Lock()
		defer timerIDs.mu.Unlock()
		if current != "" {
			delete(timerIDs.byRun, current)
		}
		delete(timerIDs.byToken, token1)
		delete(timerIDs.byToken, token2)
	})
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(func(ctx workflow.Context) (string, error) {
		s, th, unbind := bindTimerWorkflow(ctx)
		defer unbind()
		current = workflow.GetInfo(ctx).WorkflowExecution.RunID
		// The task that draws the first timer never completes. The
		// retry's history is still only the start.
		pollTimerTask(current, token1, s.runID)
		NewTimer(th, java.DurationOfMillis(1))
		if n := queuedTimers(current); n != 1 {
			return "", fmt.Errorf("first draw queued %d ids", n)
		}
		// The same token is a redelivery, not a new task.
		pollTimerTask(current, token1, s.runID)
		if n := queuedTimers(current); n != 1 {
			return "", fmt.Errorf("same task token left %d ids queued", n)
		}
		// The abandoned task rewrote a command. That mapping goes
		// with the queue.
		if err := rewriteRun(current, startTimer("5")); err != nil {
			return "", err
		}
		pollTimerTask(current, token2, s.runID)
		timerIDs.mu.Lock()
		if run := timerIDs.byRun[current]; run != nil {
			_, poisoned = run.goToJava["5"]
		}
		timerIDs.mu.Unlock()
		NewTimer(th, java.DurationOfMillis(1))
		timer := startTimer("7")
		if err := rewriteRun(current, timer); err != nil {
			return "", err
		}
		if s.ids != 2 {
			return "", fmt.Errorf("counter %d, want 2 draws", s.ids)
		}
		return timer.GetStartTimerCommandAttributes().GetTimerId(), nil
	})
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := env.GetWorkflowResult(&got); err != nil {
		t.Fatal(err)
	}
	timerIDs.mu.Lock()
	original := ""
	if run := timerIDs.byRun[current]; run != nil {
		original = run.originalRunID
	}
	timerIDs.mu.Unlock()
	want := javaTimerID(original, 1)
	if got != want {
		t.Fatalf("timer id %s, want the second draw %s", got, want)
	}
	if poisoned {
		t.Fatal("abandoned command id is still mapped")
	}
}

func TestTimerDrawnAfterCancelIsNotQueued(t *testing.T) {
	token := t.Name()
	var current string
	t.Cleanup(func() {
		timerIDs.mu.Lock()
		defer timerIDs.mu.Unlock()
		if current != "" {
			delete(timerIDs.byRun, current)
		}
		delete(timerIDs.byToken, token)
	})
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(func(ctx workflow.Context) error {
		current = workflow.GetInfo(ctx).WorkflowExecution.RunID
		runID := workflow.GetInfo(ctx).OriginalRunID
		if runID == "" {
			runID = current
		}
		pollTimerTask(current, token, runID)
		cancelled, cancel := workflow.WithCancel(ctx)
		cancel()
		s, th, unbind := bindTimerWorkflow(cancelled)
		defer unbind()
		NewTimer(th, java.DurationOfMillis(1))
		if s.ids != 1 {
			return fmt.Errorf("counter %d, want the cancelled draw to consume a slot", s.ids)
		}
		if n := queuedTimers(current); n != 0 {
			return fmt.Errorf("timer drawn after cancel queued %d ids", n)
		}
		return nil
	})
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
}

func TestTimerStaleDrawnIDFailsTheFold(t *testing.T) {
	r := &timerRun{
		originalRunID: timerFixtureRun,
		goToJava:      map[string]string{"5": timerUUID0, "7": timerUUID0},
	}
	err := r.fold([]*historypb.HistoryEvent{
		timerStarted(5, timerUUID0),
		timerStarted(7, timerUUID0),
	})
	if err == nil || !strings.Contains(err.Error(), timerUUID0) || !strings.Contains(err.Error(), timerUUID1) {
		t.Fatalf("stale drawn id error %v, want %s and %s", err, timerUUID0, timerUUID1)
	}
}

func bindTimerWorkflow(ctx workflow.Context) (*workflowState, *java.Thread, func()) {
	info := workflow.GetInfo(ctx)
	runID := info.OriginalRunID
	if runID == "" {
		runID = info.WorkflowExecution.RunID
	}
	s := &workflowState{ctx: ctx, runID: runID}
	th := java.NewThread(context.WithValue(context.Background(), workflowKey{}, s), "timer-"+info.WorkflowExecution.RunID)
	return s, th, java.BindWorkflow(th)
}

func pollTimerTask(current, token, original string) {
	timerIDs.notePoll(&workflowservice.PollWorkflowTaskQueueResponse{
		TaskToken:         []byte(token),
		WorkflowExecution: &commonpb.WorkflowExecution{RunId: current},
		History:           &historypb.History{Events: []*historypb.HistoryEvent{executionStarted(original)}},
	})
}

func queuedTimers(current string) int {
	timerIDs.mu.Lock()
	defer timerIDs.mu.Unlock()
	run := timerIDs.byRun[current]
	if run == nil {
		return 0
	}
	return len(run.pending)
}

func rewriteRun(current string, cmds ...*commandpb.Command) error {
	timerIDs.mu.Lock()
	run := timerIDs.byRun[current]
	timerIDs.mu.Unlock()
	if run == nil {
		return fmt.Errorf("no timer run %s", current)
	}
	return run.rewriteCommands(cmds)
}

func TestJavaDurationOverflow(t *testing.T) {
	defer func() {
		p := recover()
		s, _ := p.(string)
		if !strings.Contains(s, "time.Duration") {
			t.Fatalf("panic %v, want time.Duration named", p)
		}
	}()
	javaDuration(java.DurationOfSeconds(1 << 34))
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
