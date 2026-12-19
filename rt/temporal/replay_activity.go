// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"time"

	commandpb "go.temporal.io/api/command/v1"
	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/durationpb"
)

// A replayed activity is compared with its ActivityTaskScheduled event
// field by field: the Go SDK's replayer matches the command to the
// event by activity id and type alone (isCommandMatchEvent, v1.53.0).
// The replayed workflow's ScheduleActivityTaskCommandAttributes are
// rebuilt as the SDK builds them, normalised as the server normalises
// them before recording the event, and every field of both messages is
// either compared or named below with why it is not. A field a new API
// version adds is neither, and fails the comparison until it is.
var (
	// activityCommandOnly are command fields the event does not record.
	activityCommandOnly = map[protoreflect.Name]string{
		"request_eager_execution": "a request to the server about where to run the activity, not recorded in the history",
	}
	// activityEventOnly are event fields no command sets.
	activityEventOnly = map[protoreflect.Name]string{
		"workflow_task_completed_event_id": "the history's own bookkeeping",
	}
	// activityComparedApart are fields of both, compared otherwise.
	activityComparedApart = map[protoreflect.Name]string{
		"activity_id": "the Go replayer itself matches the command to the event by it",
		"input":       "compared as the result is, by each payload's data and encoding",
	}
)

// scheduledActivity is what the workflow asked the SDK to schedule: the
// type, the arguments, the options in force and the header at the call.
type scheduledActivity struct {
	activityType string
	args         []any
	options      workflow.ActivityOptions
	header       map[string]*commonpb.Payload
}

// replayedExecution is what the history's WorkflowExecutionStarted
// event says of the run, which the server's normalisation reads.
type replayedExecution struct {
	taskQueue  string
	runTimeout time.Duration
}

func startedExecution(events []*historypb.HistoryEvent) replayedExecution {
	for _, e := range events {
		if a := e.GetWorkflowExecutionStartedEventAttributes(); a != nil {
			return replayedExecution{taskQueue: a.GetTaskQueue().GetName(), runTimeout: a.GetWorkflowRunTimeout().AsDuration()}
		}
	}
	return replayedExecution{}
}

// command is the ScheduleActivityTaskCommandAttributes the SDK sends
// for the activity (internal_event_handlers.go ExecuteActivity), the
// task queue defaulting to the workflow's.
func (a scheduledActivity) command(run replayedExecution) *commandpb.ScheduleActivityTaskCommandAttributes {
	o := a.options
	queue := o.TaskQueue
	if queue == "" {
		queue = run.taskQueue
	}
	c := &commandpb.ScheduleActivityTaskCommandAttributes{
		ActivityId:             o.ActivityID,
		ActivityType:           &commonpb.ActivityType{Name: a.activityType},
		TaskQueue:              &taskqueuepb.TaskQueue{Name: queue, Kind: enumspb.TASK_QUEUE_KIND_NORMAL},
		ScheduleToCloseTimeout: durationpb.New(o.ScheduleToCloseTimeout),
		StartToCloseTimeout:    durationpb.New(o.StartToCloseTimeout),
		ScheduleToStartTimeout: durationpb.New(o.ScheduleToStartTimeout),
		HeartbeatTimeout:       durationpb.New(o.HeartbeatTimeout),
		RetryPolicy:            retryPolicyProto(o.RetryPolicy),
		RequestEagerExecution:  !o.DisableEagerExecution,
		UseWorkflowBuildId:     inheritBuildID(o.VersioningIntent, run.taskQueue, o.TaskQueue),
		Priority:               priorityProto(o.Priority),
	}
	if len(a.header) > 0 {
		c.Header = &commonpb.Header{Fields: a.header}
	}
	return c
}

// retryPolicyProto is the SDK's ConvertToPBRetryPolicy.
func retryPolicyProto(p *temporal.RetryPolicy) *commonpb.RetryPolicy {
	if p == nil {
		return nil
	}
	return &commonpb.RetryPolicy{
		InitialInterval:        durationpb.New(p.InitialInterval),
		MaximumInterval:        durationpb.New(p.MaximumInterval),
		BackoffCoefficient:     p.BackoffCoefficient,
		MaximumAttempts:        p.MaximumAttempts,
		NonRetryableErrorTypes: p.NonRetryableErrorTypes,
	}
}

// priorityProto is the SDK's ConvertToPBPriority: nil for the default.
func priorityProto(p temporal.Priority) *commonpb.Priority {
	if p == (temporal.Priority{}) {
		return nil
	}
	return &commonpb.Priority{PriorityKey: int32(p.PriorityKey), FairnessKey: p.FairnessKey, FairnessWeight: p.FairnessWeight}
}

// inheritBuildID is the SDK's determineInheritBuildIdFlagForCommand.
func inheritBuildID(intent temporal.VersioningIntent, workerQueue, targetQueue string) bool {
	switch intent {
	case temporal.VersioningIntentDefault, temporal.VersioningIntentUseAssignmentRules:
		return false
	case temporal.VersioningIntentUnspecified:
		return targetQueue == "" || targetQueue == workerQueue
	}
	return true
}

// normalisedFor is the Temporal Server version whose normalisation
// normalise copies: temporaltest.Image's server, which records the
// histories the tests replay. TestNormalisationMatchesTheServer fails
// when temporaltest.ServerVersion moves, and temporaltest's own test
// when the image runs another server, so the copy is checked again.
const normalisedFor = "1.33.0"

// normalise applies what the server does to the command before it
// records the event (Temporal Server 1.33.0): a nil retry policy becomes
// an empty one (service/history/api/command_attr_validator.go), then
// chasm/lib/activity/validator.go validateAndNormalizeTimeouts deduces
// the timeouts, caps them by the run timeout, and caps the heartbeat
// timeout by the start-to-close timeout; retrypolicy.EnsureDefaults
// fills the policy (1s initial interval, coefficient 2, a maximum
// interval of 100 initial intervals, attempts unlimited).
func normalise(c *commandpb.ScheduleActivityTaskCommandAttributes, runTimeout time.Duration) {
	minDur := func(a, b *durationpb.Duration) *durationpb.Duration {
		if a.AsDuration() < b.AsDuration() {
			return a
		}
		return b
	}
	scheduleToClose := c.GetScheduleToCloseTimeout().AsDuration() > 0
	scheduleToStart := c.GetScheduleToStartTimeout().AsDuration() > 0
	startToClose := c.GetStartToCloseTimeout().AsDuration() > 0
	switch {
	case scheduleToClose:
		if scheduleToStart {
			c.ScheduleToStartTimeout = minDur(c.ScheduleToStartTimeout, c.ScheduleToCloseTimeout)
		} else {
			c.ScheduleToStartTimeout = c.ScheduleToCloseTimeout
		}
		if startToClose {
			c.StartToCloseTimeout = minDur(c.StartToCloseTimeout, c.ScheduleToCloseTimeout)
		} else {
			c.StartToCloseTimeout = c.ScheduleToCloseTimeout
		}
	case startToClose:
		c.ScheduleToCloseTimeout = durationpb.New(runTimeout)
		if !scheduleToStart {
			c.ScheduleToStartTimeout = durationpb.New(runTimeout)
		}
	}
	if runTimeout > 0 {
		for _, d := range []**durationpb.Duration{&c.ScheduleToCloseTimeout, &c.ScheduleToStartTimeout, &c.StartToCloseTimeout, &c.HeartbeatTimeout} {
			if (*d).AsDuration() > runTimeout {
				*d = durationpb.New(runTimeout)
			}
		}
	}
	c.HeartbeatTimeout = minDur(c.HeartbeatTimeout, c.StartToCloseTimeout)
	p := c.RetryPolicy
	if p == nil {
		p = &commonpb.RetryPolicy{}
		c.RetryPolicy = p
	}
	if p.GetInitialInterval().AsDuration() == 0 {
		p.InitialInterval = durationpb.New(time.Second)
	}
	if p.BackoffCoefficient == 0 {
		p.BackoffCoefficient = 2
	}
	if p.GetMaximumInterval().AsDuration() == 0 {
		p.MaximumInterval = durationpb.New(100 * p.GetInitialInterval().AsDuration())
	}
}

// sameActivity compares the replayed activity with its event: every
// field of the command and the event is compared or accounted for.
func sameActivity(got scheduledActivity, want *historypb.ActivityTaskScheduledEventAttributes, run replayedExecution, dc converter.DataConverter) error {
	if got.activityType != want.GetActivityType().GetName() {
		return fmt.Errorf("and the replayed workflow %s", got.activityType)
	}
	c := got.command(run)
	normalise(c, run.runTimeout)
	cm, em := c.ProtoReflect(), want.ProtoReflect()
	cf, ef := cm.Descriptor().Fields(), em.Descriptor().Fields()
	for i := range cf.Len() {
		name := cf.Get(i).Name()
		if _, ok := activityCommandOnly[name]; !ok && ef.ByName(name) == nil {
			return fmt.Errorf("the activity command's field %s is neither compared nor accounted for (rt/temporal activityCommandOnly)", name)
		}
	}
	for i := range ef.Len() {
		fd := ef.Get(i)
		name := fd.Name()
		if _, ok := activityEventOnly[name]; ok {
			continue
		}
		if _, ok := activityComparedApart[name]; ok {
			continue
		}
		cd := cf.ByName(name)
		if cd == nil {
			return fmt.Errorf("the activity event's field %s is neither compared nor accounted for (rt/temporal activityEventOnly)", name)
		}
		if !sameField(cm, cd, em, fd) {
			return fmt.Errorf("with %s %s, and the replayed workflow %s", name, fieldText(em, fd), fieldText(cm, cd))
		}
	}
	in, err := dc.ToPayloads(got.args...)
	if err != nil {
		return fmt.Errorf("encoding the replayed activity input: %w", err)
	}
	if err := samePayloads(in.GetPayloads(), want.GetInput().GetPayloads()); err != nil {
		return fmt.Errorf("with another input: %w", err)
	}
	return nil
}

// sameField compares one field of two messages, an unset message field
// counting as its empty message.
func sameField(a protoreflect.Message, af protoreflect.FieldDescriptor, b protoreflect.Message, bf protoreflect.FieldDescriptor) bool {
	if af.Kind() != bf.Kind() || af.Cardinality() != bf.Cardinality() || af.IsMap() != bf.IsMap() {
		return false
	}
	if af.Kind() == protoreflect.MessageKind && !af.IsList() && !af.IsMap() {
		return proto.Equal(messageOrEmpty(a, af), messageOrEmpty(b, bf))
	}
	return a.Get(af).Equal(b.Get(bf))
}

func messageOrEmpty(m protoreflect.Message, fd protoreflect.FieldDescriptor) proto.Message {
	if m.Has(fd) {
		return m.Get(fd).Message().Interface()
	}
	return m.NewField(fd).Message().Interface()
}

func fieldText(m protoreflect.Message, fd protoreflect.FieldDescriptor) string {
	if fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap() {
		return fmt.Sprintf("{%v}", messageOrEmpty(m, fd))
	}
	return fmt.Sprintf("%v", m.Get(fd))
}
