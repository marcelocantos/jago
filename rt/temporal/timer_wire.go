// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"strconv"
	"sync"

	commandpb "go.temporal.io/api/command/v1"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/api/workflowservice/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// timerIDs rewrites timer ids on the worker's gRPC connection.
//
// The Go SDK names a timer with the event id of the start command and
// matches a replayed command to its history event by that string
// (internal_task_handlers.go, isCommandMatchEvent, v1.53.0). The Java
// SDK names it with WorkflowStateMachines.randomUUID, the same counter
// as activity ids. The server stores the id it is sent and both
// replayers require the command's id to equal the event's, so a Go
// worker's timers have to leave the process as Java ids and come back
// as the event-id strings the SDK has already put on its commands.
//
// The counter is not stored when a command is sent. The events those
// commands become are counted when a history is folded, and a stored
// counter would count them twice. A full history (it carries event 1
// or WorkflowExecutionStarted) recounts from zero; ids already assigned
// to commands stay, so a fetch that has not yet recorded an in-flight
// timer does not forget the id the command was given.
var timerIDs = &timerWire{
	byRun:   map[string]*timerRun{},
	byToken: map[string]*timerRun{},
}

// timerWire is the process-wide runs. The worker's polls and the
// starter's history reads share a client, so a run is keyed by its
// current run id and a task token is only how the completion that
// follows a poll finds the run.
type timerWire struct {
	mu      sync.Mutex
	byRun   map[string]*timerRun
	byToken map[string]*timerRun
}

// timerRun is one execution's timer ids.
type timerRun struct {
	currentRunID  string
	originalRunID string
	next          int64
	applied       int64
	// goToJava maps the Go SDK's timer id (the start event's id, in
	// decimal) to the Java UUID written for it.
	goToJava map[string]string
	// taskToken is the workflow task pending belongs to. Empty until
	// the first poll. A different token abandons the task.
	taskToken string
	// uncommitted is the Go timer ids of StartTimer commands this task
	// has rewritten and the server has not accepted. Abandoning the
	// task drops their goToJava entries. Accepting the completion
	// clears the set and keeps the entries.
	uncommitted map[string]bool
	// pending is the Java ids of timers the current task has drawn and
	// is about to send, oldest first. Draw order is command order. A
	// draw that sends no command is not queued. rewriteCommands reads
	// them and leaves them; they are dropped once the completion RPC
	// has succeeded, so a retry of that RPC still has them. A new task
	// token drops them with the task that drew them.
	pending []string
}

func (w *timerWire) run(id string) *timerRun {
	r := w.byRun[id]
	if r == nil {
		r = &timerRun{currentRunID: id, goToJava: map[string]string{}}
		w.byRun[id] = r
	}
	return r
}

func (w *timerWire) evict(run *timerRun) {
	delete(w.byRun, run.currentRunID)
	for token, r := range w.byToken {
		if r == run {
			delete(w.byToken, token)
		}
	}
}

// outgoing rewrites the timer ids of a completed workflow task's
// commands. The run is the one the poll that carried this task token
// was for. A StartTimer whose run is not known fails the task: sending
// it would record the Go SDK's id. A completion with no StartTimer
// (an activity, a cancellation of a timer already rewritten) stays
// quiet, as it did when the run was known to have nothing to rewrite.
func (w *timerWire) outgoing(req any) error {
	completed, ok := req.(*workflowservice.RespondWorkflowTaskCompletedRequest)
	if !ok || len(completed.GetCommands()) == 0 {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	cmds := completed.GetCommands()
	run := w.byToken[string(completed.GetTaskToken())]
	if run == nil {
		if commandsStartTimer(cmds) {
			return fmt.Errorf("rt/temporal: StartTimer but the task token has no run")
		}
		return nil
	}
	if err := run.rewriteCommands(cmds); err != nil {
		return err
	}
	// The run stays until the completion RPC succeeds. Evicting here
	// would make a retry of that RPC fail the task: the token would
	// have no run, and a StartTimer would be refused.
	return nil
}

// pushTimerID queues a timer id the workflow drew for a command it is
// sending. runID is the current execution's run id, which is how a
// poll records the run. A dropped timer is not queued.
func (w *timerWire) pushTimerID(runID, id string) {
	if runID == "" || id == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.run(runID)
	r.pending = append(r.pending, id)
}

// commitPending drops one queued id per StartTimer of a completion
// the server accepted, and forgets which command ids that completion
// wrote. The goToJava entries stay: the history fold matches them.
// A retry has not called this, so its rewrite still reads the same ids.
func (w *timerWire) commitPending(req any) {
	completed, ok := req.(*workflowservice.RespondWorkflowTaskCompletedRequest)
	if !ok {
		return
	}
	n := 0
	for _, c := range completed.GetCommands() {
		if c.GetStartTimerCommandAttributes() != nil {
			n++
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	run := w.byToken[string(completed.GetTaskToken())]
	if run == nil {
		return
	}
	run.uncommitted = nil
	if n == 0 || len(run.pending) == 0 {
		return
	}
	if n > len(run.pending) {
		n = len(run.pending)
	}
	run.pending = append([]string(nil), run.pending[n:]...)
}

// evictClosed drops a run whose completion closes the workflow, after
// that completion has succeeded. A failed rewrite never reaches it, and
// neither does a completion RPC that failed.
func (w *timerWire) evictClosed(req any) {
	completed, ok := req.(*workflowservice.RespondWorkflowTaskCompletedRequest)
	if !ok || !commandsClose(completed.GetCommands()) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	run := w.byToken[string(completed.GetTaskToken())]
	if run == nil {
		return
	}
	w.evict(run)
}

// incoming translates timer ids in a history the SDK is about to match
// against its commands. A mismatched id is left as stored, so the SDK's
// own nondeterminism error names it; Replay reports the mismatch itself
// because a history file never passes through here.
func (w *timerWire) incoming(req, reply any) {
	if reply == nil {
		return
	}
	switch resp := reply.(type) {
	case *workflowservice.PollWorkflowTaskQueueResponse:
		w.notePoll(resp)
	case *workflowservice.RespondWorkflowTaskCompletedResponse:
		// The SDK sets ReturnNewWorkflowTask, so the completion's
		// response carries the next task and its history.
		if task := resp.GetWorkflowTask(); task != nil {
			w.notePoll(task)
		}
	case *workflowservice.GetWorkflowExecutionHistoryResponse:
		var runID string
		if greq, ok := req.(*workflowservice.GetWorkflowExecutionHistoryRequest); ok {
			runID = greq.GetExecution().GetRunId()
		}
		w.noteGet(runID, resp)
	}
}

func (w *timerWire) notePoll(resp *workflowservice.PollWorkflowTaskQueueResponse) {
	runID := resp.GetWorkflowExecution().GetRunId()
	token := string(resp.GetTaskToken())
	if runID == "" && token == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var run *timerRun
	switch {
	case runID != "":
		run = w.run(runID)
	default:
		run = w.byToken[token]
	}
	if run == nil {
		return
	}
	// A new task token means the previous task was abandoned: its
	// completion never succeeded (the workflow task failed, the
	// completion was rejected, or the sticky cache was evicted).
	// Drop that task's queue before folding, so a stale id is not
	// what the new history is checked against. The first token only
	// registers the run. The same token is a retry of a completion
	// the server has not accepted, and its queue stays.
	if token != "" {
		if run.taskToken != "" && token != run.taskToken {
			w.abandonTask(run)
		}
		run.taskToken = token
		w.byToken[token] = run
	}
	events := resp.GetHistory().GetEvents()
	run.fold(events)
	if historyTerminal(events) {
		w.evict(run)
	}
}

// abandonTask drops a task's unaccepted draws. goToJava entries a
// history fold or an accepted completion put there are not in
// uncommitted, and stay. The caller holds w.mu.
func (w *timerWire) abandonTask(run *timerRun) {
	for id := range run.uncommitted {
		delete(run.goToJava, id)
	}
	run.uncommitted = nil
	run.pending = nil
	delete(w.byToken, run.taskToken)
}

func (w *timerWire) noteGet(runID string, resp *workflowservice.GetWorkflowExecutionHistoryResponse) {
	if runID == "" || resp == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	run := w.run(runID)
	var events []*historypb.HistoryEvent
	if len(resp.RawHistory) > 0 {
		// The SDK prefers raw history over History and decodes it
		// itself, so the bytes have to carry the translated ids.
		decoded := make([][]*historypb.HistoryEvent, len(resp.RawHistory))
		for i, blob := range resp.RawHistory {
			evs, err := decodeHistoryBlob(blob)
			if err != nil {
				return
			}
			decoded[i] = evs
			events = append(events, evs...)
		}
		run.fold(events)
		for i, blob := range resp.RawHistory {
			if err := encodeHistoryBlob(blob, decoded[i]); err != nil {
				resp.RawHistory = nil
				resp.History = &historypb.History{Events: events}
				break
			}
		}
	} else if resp.History != nil {
		events = resp.History.GetEvents()
		run.fold(events)
	}
	if historyTerminal(events) {
		w.evict(run)
	}
}

func historyTerminal(events []*historypb.HistoryEvent) bool {
	for _, e := range events {
		switch e.GetEventType() {
		case enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_COMPLETED,
			enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_FAILED,
			enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_TIMED_OUT,
			enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_CANCELED,
			enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_TERMINATED,
			enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_CONTINUED_AS_NEW:
			return true
		}
	}
	return false
}

// translateTimerIDs checks a history file's timer ids against the Java
// SDK's and rewrites each match to the event-id string the Go SDK's
// replayer compares. The replayer takes the history in process, so the
// gRPC interceptor never sees it. A mismatch is returned untranslated:
// rewriting by position would let a changed id replay.
func translateTimerIDs(h *historypb.History) error {
	if h == nil {
		return nil
	}
	r := &timerRun{goToJava: map[string]string{}}
	return r.fold(h.GetEvents())
}

// rewriteCommands assigns each StartTimer the Java id the workflow
// drew for it, or, when none was queued, the id of its counter slot,
// and each CancelTimer the id its start was given. The queue is not
// consumed here, and next is not stored: the history that comes back
// counts the same commands, and a retry of this completion must assign
// the same ids. A StartTimer with no original run id fails; without
// one the Java id cannot be derived, and sending the command would
// record the Go id.
func (r *timerRun) rewriteCommands(cmds []*commandpb.Command) error {
	if r.originalRunID == "" {
		if commandsStartTimer(cmds) {
			return fmt.Errorf("rt/temporal: StartTimer but the run has no original execution run id")
		}
		return nil
	}
	if r.goToJava == nil {
		r.goToJava = map[string]string{}
	}
	n := r.next
	drawn := 0
	for _, c := range cmds {
		switch {
		case c.GetScheduleActivityTaskCommandAttributes() != nil:
			n++
		case c.GetStartTimerCommandAttributes() != nil:
			a := c.GetStartTimerCommandAttributes()
			id := javaTimerID(r.originalRunID, n)
			if drawn < len(r.pending) {
				id = r.pending[drawn]
				drawn++
			}
			// The Go id, before it is overwritten. An abandoned task
			// drops this entry; an accepted completion keeps it.
			goID := a.GetTimerId()
			if r.uncommitted == nil {
				r.uncommitted = map[string]bool{}
			}
			r.uncommitted[goID] = true
			r.goToJava[goID] = id
			a.TimerId = id
			n++
		case c.GetCancelTimerCommandAttributes() != nil:
			a := c.GetCancelTimerCommandAttributes()
			if id := r.goToJava[a.GetTimerId()]; id != "" {
				a.TimerId = id
			}
		}
	}
	return nil
}

func commandsStartTimer(cmds []*commandpb.Command) bool {
	for _, c := range cmds {
		if c.GetStartTimerCommandAttributes() != nil {
			return true
		}
	}
	return false
}

func commandsClose(cmds []*commandpb.Command) bool {
	for _, c := range cmds {
		if c.GetCompleteWorkflowExecutionCommandAttributes() != nil ||
			c.GetFailWorkflowExecutionCommandAttributes() != nil ||
			c.GetCancelWorkflowExecutionCommandAttributes() != nil ||
			c.GetContinueAsNewWorkflowExecutionCommandAttributes() != nil {
			return true
		}
	}
	return false
}

// fold counts the activities and timers in events and translates timer
// ids that are the Java SDK's. An event already counted is translated
// again when this copy of it still carries the Java id, and is not
// counted again. The first mismatch is returned; later events are still
// counted so a bad id does not shift every slot after it.
func (r *timerRun) fold(events []*historypb.HistoryEvent) error {
	if r.goToJava == nil {
		r.goToJava = map[string]string{}
	}
	if fullHistory(events) {
		r.next = 0
		r.applied = 0
		for _, e := range events {
			a := e.GetWorkflowExecutionStartedEventAttributes()
			if a == nil {
				continue
			}
			if id := a.GetOriginalExecutionRunId(); id != "" {
				r.originalRunID = id
			} else if r.currentRunID != "" {
				r.originalRunID = r.currentRunID
			}
			break
		}
	}
	var mismatch error
	for _, e := range events {
		advance := e.GetEventId() > r.applied
		if err := r.apply(e, advance); err != nil && mismatch == nil {
			mismatch = err
		}
		if id := e.GetEventId(); id > r.applied {
			r.applied = id
		}
	}
	return mismatch
}

func fullHistory(events []*historypb.HistoryEvent) bool {
	for _, e := range events {
		if e.GetEventId() == 1 || e.GetWorkflowExecutionStartedEventAttributes() != nil {
			return true
		}
	}
	return false
}

func (r *timerRun) apply(e *historypb.HistoryEvent, advance bool) error {
	switch {
	case e.GetActivityTaskScheduledEventAttributes() != nil:
		if advance {
			r.next++
		}
		return nil
	case e.GetTimerStartedEventAttributes() != nil:
		return r.timerStarted(e, e.GetTimerStartedEventAttributes(), advance)
	case e.GetTimerFiredEventAttributes() != nil:
		a := e.GetTimerFiredEventAttributes()
		return r.timerRef(&a.TimerId, a.GetStartedEventId())
	case e.GetTimerCanceledEventAttributes() != nil:
		a := e.GetTimerCanceledEventAttributes()
		return r.timerRef(&a.TimerId, a.GetStartedEventId())
	default:
		return nil
	}
}

func (r *timerRun) timerStarted(e *historypb.HistoryEvent, a *historypb.TimerStartedEventAttributes, advance bool) error {
	goID := strconv.FormatInt(e.GetEventId(), 10)
	if !advance {
		return r.timerRef(&a.TimerId, e.GetEventId())
	}
	n := r.next
	r.next++
	// A new timer is accepted only as the Java id. The Go form (the
	// event id in decimal) is what a history this process already
	// translated carries, and what a non-Java worker would have
	// recorded; taking it here would let that history replay.
	if r.originalRunID == "" {
		return fmt.Errorf("rt/temporal: timer id %q but the history has no original execution run id", a.GetTimerId())
	}
	// The rewrite already chose this timer's id, from the workflow's
	// draw when it had one. A history file has no draw to consult, so
	// it requires the id the events count. An id taken from the
	// rewrite has to be that same UUID: the rewrite stored it, so
	// comparing the event only to the map would let a stale queue id
	// match itself. A strictly later slot is a draw that was dropped
	// and never sent.
	counted := javaTimerID(r.originalRunID, n)
	want, fromDraw := r.goToJava[goID]
	if !fromDraw || want == "" {
		want = counted
		r.goToJava[goID] = want
	} else if want != counted && !laterTimerSlot(r.originalRunID, want, n) {
		return fmt.Errorf("rt/temporal: timer id %q is not the Java SDK's id %q (%s:%d)", want, counted, r.originalRunID, n)
	}
	got := a.GetTimerId()
	if got != want {
		return fmt.Errorf("rt/temporal: timer id %q is not the Java SDK's id %q (%s:%d)", got, want, r.originalRunID, n)
	}
	a.TimerId = goID
	return nil
}

// maxDroppedTimerSlots bounds how far ahead of the event count a
// started timer's id may be. One skipped slot is a draw that was
// cancelled before send. No timer is sent after that skip: root
// cancellation is irreversible and detached scopes are not modelled.
// The bound is that one slot, with room for a few.
const maxDroppedTimerSlots = 8

func laterTimerSlot(runID, id string, n int64) bool {
	for k := n + 1; k <= n+maxDroppedTimerSlots; k++ {
		if javaTimerID(runID, k) == id {
			return true
		}
	}
	return false
}

// timerRef translates a fired or cancelled timer's id, or a started
// timer's id on a copy that was already counted. The Go id is the
// start event's id. An id that is already that string is left alone.
func (r *timerRun) timerRef(id *string, startedEventID int64) error {
	goID := strconv.FormatInt(startedEventID, 10)
	if *id == goID {
		return nil
	}
	want := r.goToJava[goID]
	if want == "" {
		return fmt.Errorf("rt/temporal: timer id %q (started event %s) does not match a timer this run started", *id, goID)
	}
	if *id != want {
		return fmt.Errorf("rt/temporal: timer id %q is not the Java SDK's id %q (started event %s)", *id, want, goID)
	}
	*id = goID
	return nil
}

func decodeHistoryBlob(b *commonpb.DataBlob) ([]*historypb.HistoryEvent, error) {
	if b == nil || len(b.GetData()) == 0 {
		return nil, nil
	}
	h := &historypb.History{}
	var err error
	switch b.GetEncodingType() {
	case enumspb.ENCODING_TYPE_PROTO3:
		err = proto.Unmarshal(b.GetData(), h)
	case enumspb.ENCODING_TYPE_JSON:
		err = protojson.Unmarshal(b.GetData(), h)
	default:
		err = fmt.Errorf("rt/temporal: history encoding %s", b.GetEncodingType())
	}
	if err != nil {
		return nil, err
	}
	return h.GetEvents(), nil
}

func encodeHistoryBlob(b *commonpb.DataBlob, events []*historypb.HistoryEvent) error {
	h := &historypb.History{Events: events}
	var data []byte
	var err error
	switch b.GetEncodingType() {
	case enumspb.ENCODING_TYPE_PROTO3:
		data, err = proto.Marshal(h)
	case enumspb.ENCODING_TYPE_JSON:
		data, err = protojson.Marshal(h)
	default:
		err = fmt.Errorf("rt/temporal: history encoding %s", b.GetEncodingType())
	}
	if err != nil {
		return err
	}
	b.Data = data
	return nil
}
