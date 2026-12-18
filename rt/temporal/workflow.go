// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/log"
)

// Workflows (🎯T39, docs/design/temporal.md section 5). A converted
// workflow method runs on the Go SDK's workflow coroutine, on a Java
// thread bound to the workflow's context: rt/java's clock, random and
// thread start fail loudly on such a thread (java.BindWorkflow), and
// what Workflow offers (activity stubs, the workflow clock, the
// workflow's info) is reached through the thread.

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
// activity it schedules with one, so a Go workflow that does the same
// writes the ids the JVM writes and replays the JVM's histories, whose
// commands the Go SDK matches by these ids.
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
			if t, ok := java.Caught(p).(temporalFailure); ok {
				err = &JavaError{Throwable: t}
				return
			}
			panic(p)
		}
	}()
	return body(th), nil
}

// Replay replays each history file (Temporal's JSON form, as the server
// and the CLI export it) against workflows, the converted workflow
// functions by type name, as worker.WorkflowReplayer does: a workflow
// whose commands differ from the history's events fails with the Go
// SDK's nondeterminism error, naming the file.
func Replay(workflows map[string]any, files []string) error {
	if len(files) == 0 {
		return errors.New("rt/temporal: no history to replay")
	}
	r := worker.NewWorkflowReplayer()
	for name, fn := range workflows {
		r.RegisterWorkflowWithOptions(fn, workflow.RegisterOptions{Name: name})
	}
	for _, f := range files {
		if err := r.ReplayWorkflowHistoryFromJSONFile(nil, f); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
	}
	return nil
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
}

// GetInfo is Workflow.getInfo.
func GetInfo(th *java.Thread) *WorkflowInfo {
	i := &WorkflowInfo{info: workflow.GetInfo(state(th).ctx)}
	i.SetSelf(i)
	return i
}

func (i *WorkflowInfo) GetNamespace() string    { return i.info.Namespace }
func (i *WorkflowInfo) GetWorkflowId() string   { return i.info.WorkflowExecution.ID }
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
	return time.Duration(d.GetSeconds())*time.Second + time.Duration(d.GetNano())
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
