// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	failurepb "go.temporal.io/api/failure/v1"
	historypb "go.temporal.io/api/history/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/proto"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/log"
)

// Workflows (🎯T39, docs/design/temporal.md section 5). A converted
// workflow method runs on the Go SDK's workflow coroutine, on a Java
// thread bound to the workflow's context: rt/java's clock, random and
// thread start fail loudly on such a thread (java.BindWorkflow), and
// what Workflow offers (activity stubs, the workflow clock, timers,
// the workflow's info) is reached through the thread.

// WorkflowContext is the Go SDK's workflow context, which a generated
// workflow function receives.
type WorkflowContext = workflow.Context

// RegisterWorkflow registers fn as the workflow type name, the name
// temporalCandidates decides (@WorkflowMethod(name), else the
// interface's simple name). fn is a func(workflow.Context, args...)
// (R, error) whose body is Run.
func (w *Worker) RegisterWorkflow(name string, fn any) {
	if w.names["workflow "+name] {
		panic(fmt.Sprintf("rt/temporal: workflow type %q is registered twice on task queue %q", name, w.Queue))
	}
	w.names["workflow "+name] = true
	w.w.RegisterWorkflowWithOptions(fn, workflow.RegisterOptions{Name: name})
}

// workflowState is one workflow execution's Java-side state, held by
// the thread that runs its method.
type workflowState struct {
	ctx workflow.Context
	// runID and ids are the Java SDK's WorkflowStateMachines.randomUUID
	// state: the original execution's run id and its counter.
	runID string
	ids   int64
}

// randomUUID is WorkflowStateMachines.randomUUID: a name-based (MD5,
// version 3) UUID of "<originalExecutionRunId>:<counter>", the counter
// counting every call in the execution. The Java SDK names each
// activity it schedules and each timer it starts with one. Activity
// ids are set on the command. A timer id is not: the Go SDK names a
// timer with the command's event id, and javaRequests rewrites that
// to this UUID on the way out. Sleep and NewTimer call randomUUID for
// a positive duration, including one whose command is then dropped.
func (s *workflowState) randomUUID() string {
	id := s.runID + ":" + strconv.FormatInt(s.ids, 10)
	s.ids++
	return nameUUID([]byte(id))
}

// nameUUID is java.util.UUID.nameUUIDFromBytes.
func nameUUID(b []byte) string {
	h := md5.Sum(b)
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

type workflowKey struct{}

// state is the workflow execution th runs, or a named fault: Workflow's
// methods are only for workflow code, and Java throws the same way
// outside it.
func state(th *java.Thread) *workflowState {
	if s, ok := th.Context().Value(workflowKey{}).(*workflowState); ok {
		return s
	}
	panic(java.New1((*java.IllegalStateException).InitM, "rt/temporal: Workflow is called outside workflow code"))
}

// Run runs a converted workflow method on a Java thread bound to ctx.
// A Java TemporalFailure leaving it (an activity's ActivityFailure
// uncaught) fails the workflow with the failure the Java SDK writes.
// Any other exception fails the workflow task, as the Java SDK does
// for an exception that is not a TemporalFailure: the Go SDK retries
// the task, and the workflow waits for a fix, as on the JVM.
func Run[R any](ctx workflow.Context, body func(th *java.Thread) R) (r R, err error) {
	info := workflow.GetInfo(ctx)
	runID := info.OriginalRunID
	if runID == "" {
		runID = info.WorkflowExecution.RunID
	}
	s := &workflowState{ctx: ctx, runID: runID}
	th := java.NewThread(context.WithValue(context.Background(), workflowKey{}, s),
		fmt.Sprintf("workflow-method-%s-%s", info.WorkflowExecution.ID, info.WorkflowExecution.RunID))
	defer java.BindWorkflow(th)()
	defer func() {
		if p := recover(); p != nil {
			caught := java.Caught(p)
			t, ok := caught.(temporalFailure)
			if !ok {
				panic(p)
			}
			je := &JavaError{Throwable: t}
			// Java's cancelWorkflow sends an empty CancelWorkflowExecution.
			// The Go SDK emits that command only when the workflow error
			// unwraps to a CanceledError, and it copies that error's
			// details onto the command, so the cause carries none.
			// A CanceledFailure while the workflow was not cancelled
			// fails the workflow, as Java does when isCancelRequested
			// is false.
			// isCanceledCause walks getCause. A CanceledFailure wrapped in
			// another TemporalFailure is still a cancel, and one thrown
			// while the workflow was not cancelled fails it.
			if canceledInChain(caught) && temporal.IsCanceledError(ctx.Err()) {
				je.cause = temporal.NewCanceledError()
			}
			err = je
		}
	}()
	return body(th), nil
}

// canceledInChain is WorkflowExecutionHandler.isCanceledCause
// (temporal-sdk 1.38.0): true when t or any cause is a CanceledFailure.
// A cause that points at an earlier throwable is not followed twice.
func canceledInChain(t java.Throwable) bool {
	seen := map[java.Throwable]bool{}
	for t != nil && !seen[t] {
		if _, ok := t.(*CanceledFailure); ok {
			return true
		}
		seen[t] = true
		t = t.GetCause()
	}
	return false
}

// Replay replays each history file (Temporal's JSON form, as the server
// and the CLI export it) against workflows, the converted workflow
// functions by type name, as worker.WorkflowReplayer does, with the
// payload and failure converters a Go worker uses (jdk binds the JDK
// types): a workflow whose commands differ from the history's events
// fails with the Go SDK's nondeterminism error, naming the file.
//
// The Go SDK matches the closing command to the closing event by type
// alone (internal_task_handlers.go, isCommandMatchEvent, v1.53.0), so a
// workflow that completes with another result would replay cleanly.
// Replay also compares what the workflow returned with what the history
// records: the result payload of a completed execution, byte for byte;
// the failure of a failed one (message, type, non-retryable flag and
// causes). A history that closes any other way is refused by name; an
// open one has nothing to compare.
//
// A history file does not hold the execution's namespace or workflow
// id, and the Go SDK's replayer stands in placeholders for them. A
// History names them when they are known; when the workflow reads one
// that is not, a differing outcome says so.
func Replay(jdk *json.JDK, workflows map[string]any, histories []History) error {
	if len(histories) == 0 {
		return errors.New("rt/temporal: no history to replay")
	}
	dc, err := NewDataConverter(jdk)
	if err != nil {
		return err
	}
	failures := newJavaFailures(dc)
	out := &replayOutcome{}
	r, err := worker.NewWorkflowReplayerWithOptions(worker.WorkflowReplayerOptions{
		DataConverter: dc, FailureConverter: failures,
		Interceptors: []interceptor.WorkerInterceptor{out},
	})
	if err != nil {
		return err
	}
	for name, fn := range workflows {
		r.RegisterWorkflowWithOptions(fn, workflow.RegisterOptions{Name: name})
	}
	for _, hf := range histories {
		f := hf.File
		h, err := readHistory(f)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		// The replayer matches a timer command to its event by the Go
		// SDK's id. A history the JVM wrote carries the Java UUID;
		// translate it, and refuse one that is not that UUID.
		if err := translateTimerIDs(h); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		*out = replayOutcome{namespace: hf.Namespace, workflowID: hf.WorkflowID}
		opts := worker.ReplayWorkflowHistoryOptions{}
		opts.OriginalExecution.ID = hf.WorkflowID
		err = r.ReplayWorkflowHistoryWithOptions(nil, h, opts)
		if err == nil {
			err = out.matches(h, dc, failures)
		}
		if err != nil {
			// Any fault, the replayer's or the comparison's, may come
			// from a fact the history file does not hold.
			if len(out.unknown) > 0 {
				err = fmt.Errorf("%w; the workflow read its %s, which the history file does not hold (name it: --namespace=, --workflow-id=)", err, strings.Join(out.unknown, " and "))
			}
			return fmt.Errorf("%s: %w", f, err)
		}
	}
	return nil
}

// History is one history file to replay, with the execution's namespace
// and workflow id when they are known ("": not known).
type History struct{ File, Namespace, WorkflowID string }

// ReplayArgs reads --jago.temporal-replay's arguments: history files,
// each preceded by any --namespace=NS and --workflow-id=ID, which apply
// to the files after them.
func ReplayArgs(args []string) ([]History, error) {
	var out []History
	var ns, id string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--namespace="):
			ns = strings.TrimPrefix(a, "--namespace=")
		case strings.HasPrefix(a, "--workflow-id="):
			id = strings.TrimPrefix(a, "--workflow-id=")
		case strings.HasPrefix(a, "-"):
			return nil, fmt.Errorf("rt/temporal: replay takes history files, --namespace= and --workflow-id=, not %s", a)
		default:
			out = append(out, History{File: a, Namespace: ns, WorkflowID: id})
		}
	}
	return out, nil
}

func readHistory(file string) (*historypb.History, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return client.HistoryFromJSON(f, client.HistoryJSONOptions{})
}

// replayOutcome records what the replayed workflow function returned,
// and holds the execution facts the history file does not.
type replayOutcome struct {
	interceptor.WorkerInterceptorBase
	namespace, workflowID string
	// unknown lists the facts the workflow read that were not given.
	unknown []string
	// activities are the activities the workflow scheduled, in order.
	activities []scheduledActivity
	done       bool
	result     any
	err        error
}

// scheduledActivity is what the workflow asked the SDK to schedule.

type replayKey struct{}

// read notes that the workflow read a fact of its execution.
func (o *replayOutcome) read(fact, given string) {
	if given == "" && !slices.Contains(o.unknown, fact) {
		o.unknown = append(o.unknown, fact)
	}
}

func (o *replayOutcome) InterceptWorkflow(ctx workflow.Context, next interceptor.WorkflowInboundInterceptor) interceptor.WorkflowInboundInterceptor {
	i := &outcomeInbound{o: o}
	i.Next = next
	return i
}

type outcomeInbound struct {
	interceptor.WorkflowInboundInterceptorBase
	o *replayOutcome
}

func (i *outcomeInbound) Init(outbound interceptor.WorkflowOutboundInterceptor) error {
	o := &outcomeOutbound{o: i.o}
	o.Next = outbound
	return i.Next.Init(o)
}

type outcomeOutbound struct {
	interceptor.WorkflowOutboundInterceptorBase
	o *replayOutcome
}

func (x *outcomeOutbound) ExecuteActivity(ctx workflow.Context, activityType string, args ...any) workflow.Future {
	header := map[string]*commonpb.Payload{}
	maps.Copy(header, interceptor.WorkflowHeader(ctx))
	x.o.activities = append(x.o.activities, scheduledActivity{activityType, args, workflow.GetActivityOptions(ctx), header})
	return x.Next.ExecuteActivity(ctx, activityType, args...)
}

func (i *outcomeInbound) ExecuteWorkflow(ctx workflow.Context, in *interceptor.ExecuteWorkflowInput) (any, error) {
	res, err := i.Next.ExecuteWorkflow(workflow.WithValue(ctx, replayKey{}, i.o), in)
	i.o.done, i.o.result, i.o.err = true, res, err
	return res, err
}

// matches compares the outcome with the history's closing event.
func (o *replayOutcome) matches(h *historypb.History, dc converter.DataConverter, failures converter.FailureConverter) error {
	events := h.GetEvents()
	if len(events) == 0 {
		return nil
	}
	// The Go SDK matches a scheduled activity to its event by id and
	// type alone; every other field is compared here (replay_activity.go).
	run := startedExecution(events)
	k := 0
	for _, e := range events {
		a := e.GetActivityTaskScheduledEventAttributes()
		if e.GetEventType() != enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED || a == nil {
			continue
		}
		if k >= len(o.activities) {
			return fmt.Errorf("event %d schedules activity %s, which the replayed workflow did not", e.GetEventId(), a.GetActivityType().GetName())
		}
		got := o.activities[k]
		k++
		if err := sameActivity(got, a, run, dc); err != nil {
			return fmt.Errorf("event %d schedules activity %s %w", e.GetEventId(), a.GetActivityType().GetName(), err)
		}
	}
	last := events[len(events)-1]
	switch last.GetEventType() {
	case enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_COMPLETED:
		if !o.done {
			return errors.New("the history completes, and the replayed workflow did not")
		}
		if o.err != nil {
			return fmt.Errorf("the history completes, and the replayed workflow failed: %v", o.err)
		}
		want := last.GetWorkflowExecutionCompletedEventAttributes().GetResult().GetPayloads()
		got, err := dc.ToPayloads(o.result)
		if err != nil {
			return fmt.Errorf("encoding the replayed result: %w", err)
		}
		if err := samePayloads(got.GetPayloads(), want); err != nil {
			return fmt.Errorf("%w: the workflow computes another result than the run that recorded it", err)
		}
		return nil
	case enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_FAILED:
		want := last.GetWorkflowExecutionFailedEventAttributes().GetFailure()
		if !o.done || o.err == nil {
			return fmt.Errorf("the history fails with %q, and the replayed workflow did not fail", want.GetMessage())
		}
		got := failures.ErrorToFailure(o.err)
		for depth := 0; want != nil || got != nil; depth++ {
			if !sameFailure(got, want) {
				return fmt.Errorf("the replayed workflow failed with %s, and the history records %s (cause depth %d)", describeFailure(got), describeFailure(want), depth)
			}
			want, got = want.GetCause(), got.GetCause()
		}
		return nil
	case enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_CANCELED:
		// A client cancellation returns an error that unwraps to
		// CanceledError, which is what makes the SDK emit
		// CancelWorkflowExecution. Java's command carries no details,
		// and neither does this error.
		if !o.done || o.err == nil {
			return errors.New("the history cancels, and the replayed workflow did not")
		}
		var canceled *temporal.CanceledError
		if !errors.As(o.err, &canceled) {
			return fmt.Errorf("the history cancels, and the replayed workflow returned %v", o.err)
		}
		want := last.GetWorkflowExecutionCanceledEventAttributes().GetDetails().GetPayloads()
		if canceled.HasDetails() || len(want) != 0 {
			return fmt.Errorf("the history cancels with %d detail payloads, and the replayed cancellation carrying details is %v", len(want), canceled.HasDetails())
		}
		return nil
	case enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_TERMINATED,
		enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_TIMED_OUT, enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_CONTINUED_AS_NEW:
		return fmt.Errorf("the history closes with %s; replay compares the outcome of a completed or failed execution only", last.GetEventType())
	}
	return nil
}

// samePayloads compares payloads as the result is compared: each one's
// data and encoding, byte for byte.
func samePayloads(got, want []*commonpb.Payload) error {
	if len(got) != len(want) {
		return fmt.Errorf("the replayed workflow has %d payloads, and the history %d", len(got), len(want))
	}
	for k, w := range want {
		g := got[k]
		if !bytes.Equal(g.GetData(), w.GetData()) || !bytes.Equal(g.GetMetadata()["encoding"], w.GetMetadata()["encoding"]) {
			return fmt.Errorf("the replayed workflow has %s %q, and the history records %s %q",
				g.GetMetadata()["encoding"], g.GetData(), w.GetMetadata()["encoding"], w.GetData())
		}
	}
	return nil
}

// sameFailure compares one level of a failure chain: its message and
// source, which failure-info kind it is, and that kind's fields, detail
// payloads compared as samePayloads does. The stack trace is the
// running process's, and its cause is compared by the caller.
func sameFailure(got, want *failurepb.Failure) bool {
	if (got == nil) != (want == nil) {
		return false
	}
	if got == nil {
		return true
	}
	if got.GetMessage() != want.GetMessage() || got.GetSource() != want.GetSource() {
		return false
	}
	g, w := proto.Clone(got).(*failurepb.Failure), proto.Clone(want).(*failurepb.Failure)
	for _, f := range []*failurepb.Failure{g, w} {
		f.StackTrace, f.Cause = "", nil
	}
	if !detailsMatch(g, w) {
		return false
	}
	return proto.Equal(g, w)
}

// detailsMatch compares application failure details by data and
// encoding, and clears them so proto.Equal compares the rest.
func detailsMatch(g, w *failurepb.Failure) bool {
	ga, wa := g.GetApplicationFailureInfo(), w.GetApplicationFailureInfo()
	if (ga == nil) != (wa == nil) {
		return false
	}
	if ga == nil {
		return true
	}
	if samePayloads(ga.GetDetails().GetPayloads(), wa.GetDetails().GetPayloads()) != nil {
		return false
	}
	ga.Details, wa.Details = nil, nil
	return true
}

func describeFailure(f *failurepb.Failure) string {
	if f == nil {
		return "no failure"
	}
	return fmt.Sprintf("%q (%T %v)", f.GetMessage(), f.GetFailureInfo(), f.GetFailureInfo())
}

// GetLoggerClass is Workflow.getLogger(Class): the class's logger,
// replay-aware as the Java SDK's ReplayAwareLogger is (javap,
// temporal-sdk 1.38.0): it logs nothing, and reports every level off,
// while the calling workflow replays its history, so a line is logged
// once per execution and not again when a worker rebuilds the state.
// The Java SDK's enableLoggingInReplay option is not modelled
// (rt/temporal/slice refuses the worker options it does not model).
func GetLoggerClass(c *java.Class) *log.Logger {
	return log.GetLoggerClass(c).ReplayAware(replaying)
}

// GetLogger is Workflow.getLogger(String), as GetLoggerClass.
func GetLogger(name string) *log.Logger { return log.GetLogger(name).ReplayAware(replaying) }

// replaying is WorkflowInternal.isReplaying, of the calling thread: the
// logger may be made anywhere (a static field's initialiser, as the
// Java SDK's samples do) but is used in workflow code.
func replaying() bool { return workflow.IsReplaying(state(java.CurrentThread()).ctx) }

// WorkflowInfo is io.temporal.workflow.WorkflowInfo, as Workflow.getInfo
// returns it, with the getters the model lists. Each was recorded
// against the JVM's (TestWorkflowFromGoMatchesJVM, input "info").
type WorkflowInfo struct {
	java.Object
	info *workflow.Info
	// replay is Replay's outcome while replaying, else nil.
	replay *replayOutcome
}

// GetInfo is Workflow.getInfo.
func GetInfo(th *java.Thread) *WorkflowInfo {
	ctx := state(th).ctx
	r, _ := ctx.Value(replayKey{}).(*replayOutcome)
	i := &WorkflowInfo{info: workflow.GetInfo(ctx), replay: r}
	i.SetSelf(i)
	return i
}

// GetNamespace is the execution's namespace. Under Replay it is the one
// the history was named with: the Go SDK's replayer stands in a
// placeholder.
func (i *WorkflowInfo) GetNamespace() string {
	if i.replay != nil {
		i.replay.read("namespace", i.replay.namespace)
		if i.replay.namespace != "" {
			return i.replay.namespace
		}
	}
	return i.info.Namespace
}

// GetWorkflowId is the execution's workflow id.
func (i *WorkflowInfo) GetWorkflowId() string {
	if i.replay != nil {
		i.replay.read("workflow id", i.replay.workflowID)
	}
	return i.info.WorkflowExecution.ID
}
func (i *WorkflowInfo) GetRunId() string        { return i.info.WorkflowExecution.RunID }
func (i *WorkflowInfo) GetWorkflowType() string { return i.info.WorkflowType.Name }
func (i *WorkflowInfo) GetTaskQueue() string    { return i.info.TaskQueueName }
func (i *WorkflowInfo) GetAttempt() int32       { return i.info.Attempt }

// GetFirstExecutionRunId is the run id of the chain's first execution.
func (i *WorkflowInfo) GetFirstExecutionRunId() string { return i.info.FirstRunID }

// GetOriginalExecutionRunId is the run id the execution started with,
// before any reset.
func (i *WorkflowInfo) GetOriginalExecutionRunId() string {
	if i.info.OriginalRunID != "" {
		return i.info.OriginalRunID
	}
	return i.info.WorkflowExecution.RunID
}

// CurrentTimeMillis is Workflow.currentTimeMillis: the workflow clock,
// which replays as it ran.
func CurrentTimeMillis(th *java.Thread) int64 { return workflow.Now(state(th).ctx).UnixMilli() }

// ActivityOptions is io.temporal.activity.ActivityOptions as its
// modelled builder leaves it. A setter the model does not list keeps
// the workflow on Java; nothing here is defaulted differently from
// Java, whose unset fields the server fills as it does the Go SDK's.
type ActivityOptions struct {
	TaskQueue    string
	StartToClose time.Duration
	Retry        *RetryOptions
}

// NewActivityOptionsBuilder is ActivityOptions.newBuilder().
func NewActivityOptionsBuilder() *ActivityOptions { return &ActivityOptions{} }

// SetTaskQueue is ActivityOptions.Builder.setTaskQueue.
func (o *ActivityOptions) SetTaskQueue(q string) *ActivityOptions { o.TaskQueue = q; return o }

// SetStartToCloseTimeout is ActivityOptions.Builder.setStartToCloseTimeout.
func (o *ActivityOptions) SetStartToCloseTimeout(d *java.Duration) *ActivityOptions {
	o.StartToClose = javaDuration(d)
	return o
}

// SetRetryOptions is ActivityOptions.Builder.setRetryOptions.
func (o *ActivityOptions) SetRetryOptions(r *RetryOptions) *ActivityOptions { o.Retry = r; return o }

// Build is ActivityOptions.Builder.build: a copy.
func (o *ActivityOptions) Build() *ActivityOptions { c := *o; return &c }

// RetryOptions is io.temporal.common.RetryOptions as its modelled
// builder leaves it.
type RetryOptions struct {
	MaximumAttempts int32
}

// NewRetryOptionsBuilder is RetryOptions.newBuilder().
func NewRetryOptionsBuilder() *RetryOptions { return &RetryOptions{} }

// SetMaximumAttempts is RetryOptions.Builder.setMaximumAttempts.
func (o *RetryOptions) SetMaximumAttempts(n int32) *RetryOptions { o.MaximumAttempts = n; return o }

// Build is RetryOptions.Builder.build: a copy.
func (o *RetryOptions) Build() *RetryOptions { c := *o; return &c }

func javaDuration(d *java.Duration) time.Duration {
	if d == nil {
		panic(java.New0((*java.NullPointerException).Init0))
	}
	sec := d.GetSeconds()
	// time.Duration counts nanoseconds in an int64. A second count past
	// this overflows the multiplication (TestJavaDurationOverflow).
	const maxSec = int64(math.MaxInt64 / int64(time.Second))
	if sec > maxSec || sec < -maxSec {
		panic(fmt.Sprintf("rt/temporal: duration of %d seconds does not fit in time.Duration", sec))
	}
	out := time.Duration(sec) * time.Second
	nano := time.Duration(d.GetNano())
	if nano > 0 && out > math.MaxInt64-nano || nano < 0 && out < math.MinInt64-nano {
		panic(fmt.Sprintf("rt/temporal: duration of %d seconds does not fit in time.Duration", sec))
	}
	return out + nano
}

// ActivityStub is what Workflow.newActivityStub returns, under the
// generated type that implements the activity interface.
type ActivityStub struct {
	state   *workflowState
	options *ActivityOptions
}

var (
	activityStubsMu sync.Mutex
	activityStubs   = map[*java.Class]func(*ActivityStub) any{}
)

// RegisterActivityStub registers the generated stub type of an
// @ActivityInterface for Workflow.newActivityStub.
func RegisterActivityStub(iface *java.Class, make func(*ActivityStub) any) {
	activityStubsMu.Lock()
	defer activityStubsMu.Unlock()
	activityStubs[iface] = make
}

// NewActivityStub is Workflow.newActivityStub(Class, ActivityOptions).
func NewActivityStub(th *java.Thread, iface *java.Class, o *ActivityOptions) any {
	s := state(th)
	if o == nil {
		panic(java.New0((*java.NullPointerException).Init0))
	}
	activityStubsMu.Lock()
	make := activityStubs[iface]
	activityStubsMu.Unlock()
	if make == nil {
		panic(fmt.Sprintf("rt/temporal: no activity stub is generated for %s", iface.GetName()))
	}
	return make(&ActivityStub{state: s, options: o.Build()})
}

// Execute schedules activityType with args and waits for its result,
// as the Java stub's call does. result points at the Go value of the
// method's return type. A failed activity throws the ActivityFailure the
// Java SDK throws.
func (s *ActivityStub) Execute(activityType string, result any, args ...any) {
	o := s.options
	ao := workflow.ActivityOptions{
		ActivityID:          s.state.randomUUID(),
		TaskQueue:           o.TaskQueue,
		StartToCloseTimeout: o.StartToClose,
	}
	if o.Retry != nil {
		ao.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: o.Retry.MaximumAttempts}
	}
	ctx := workflow.WithActivityOptions(s.state.ctx, ao)
	err := workflow.ExecuteActivity(ctx, activityType, args...).Get(ctx, result)
	if err == nil {
		return
	}
	var ae *temporal.ActivityError
	if !errors.As(err, &ae) {
		// Not an activity outcome: options the server refuses, or the
		// workflow's own cancellation, which is not modelled.
		panic(fmt.Sprintf("rt/temporal: scheduling activity %s: %v", activityType, err))
	}
	panic(failureThrowable(activityFailure(ae)))
}

// activityFailure is the failure the Java SDK's ActivityStateMachine
// builds for an activity's outcome: its message names the outcome, it
// carries the activity's ids and identity, and its cause is the
// activity's failure as recorded.
func activityFailure(ae *temporal.ActivityError) *failurepb.Failure {
	cause := temporal.GetDefaultFailureConverter().ErrorToFailure(ae.Unwrap())
	msg := "Activity task failed"
	switch {
	case cause.GetTimeoutFailureInfo() != nil:
		msg = "Activity task timed out"
	case cause.GetCanceledFailureInfo() != nil:
		msg = "Activity canceled"
	}
	return &failurepb.Failure{
		Message: msg,
		Cause:   cause,
		FailureInfo: &failurepb.Failure_ActivityFailureInfo{ActivityFailureInfo: &failurepb.ActivityFailureInfo{
			ScheduledEventId: ae.ScheduledEventID(),
			StartedEventId:   ae.StartedEventID(),
			Identity:         ae.Identity(),
			ActivityType:     ae.ActivityType(),
			ActivityId:       ae.ActivityID(),
			RetryState:       ae.RetryState(),
		}},
	}
}
