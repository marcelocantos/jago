// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"strconv"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/marcelocantos/jago/rt/java"
)

// Timers (🎯T46). Workflow.sleep and Workflow.newTimer(Duration) share
// the run's UUID counter with activity ids: a positive duration
// consumes one, and javaRequests rewrites the Go SDK's timer id (the
// command's event id, which the SDK will not let a caller set) to the
// UUID the Java SDK would have written. A non-positive duration
// completes immediately and consumes nothing, as the Java SDK's
// newTimer does.
//
// workflow.Sleep is not used. It starts the timer with summary
// "Sleep", and the Java SDK's sleep writes no user metadata (a fresh
// TimerOptions builder leaves summary null, and makeUserMetadata
// returns null when both summary and details are null).

// TimerPromise is the Promise<Void> Workflow.newTimer returns.
// Promise itself stays unmodelled (🎯T41); get is the wait sleep and
// newTimer().get() perform.
type TimerPromise struct {
	state *workflowState
	fut   workflow.Future // nil when the timer already completed
	// canceled is a positive timer drawn after the workflow context was
	// already cancelled. Java completes that promise locally and sends
	// no command; fut stays nil, which is also the zero-duration case.
	canceled bool
}

// Sleep is Workflow.sleep(Duration).
func Sleep(th *java.Thread, d *java.Duration) { NewTimer(th, d).Get(th) }

// SleepMillis is Workflow.sleep(long), Duration.ofMillis then sleep.
func SleepMillis(th *java.Thread, millis int64) { Sleep(th, java.DurationOfMillis(millis)) }

// NewTimer is Workflow.newTimer(Duration).
func NewTimer(th *java.Thread, d *java.Duration) *TimerPromise {
	s := state(th)
	dur := javaDuration(d)
	p := &TimerPromise{state: s}
	if dur <= 0 {
		return p
	}
	// Java's ReplayWorkflowContextImpl.newTimer calls randomUUID before
	// WorkflowStateMachines.newTimer (temporal-sdk 1.38.0, offset 37).
	// An already-cancelled scope then drops the command
	// (TimerStateMachine.cancelStartTimerCommand) and completes the
	// promise with CanceledFailure, in this task, before the commands
	// are collected. The Go SDK would emit StartTimer and CancelTimer
	// for that call (CanceledBeforeSent still has a start command), so
	// it is not called. The id is still drawn: the next command takes
	// the next slot.
	id := s.randomUUID()
	// Only a cancellation drops the command. A deadline is not one:
	// Java's scope cancel is a CanceledFailure, and a timed-out
	// context still has its commands collected.
	if temporal.IsCanceledError(s.ctx.Err()) {
		p.canceled = true
		return p
	}
	// Replay re-runs this draw. The id was queued when the command was
	// first sent; queueing it again would give the next timer that slot.
	if !workflow.IsReplaying(s.ctx) {
		timerIDs.pushTimerID(workflow.GetInfo(s.ctx).WorkflowExecution.RunID, id)
	}
	p.fut = workflow.NewTimer(s.ctx, dur)
	return p
}

// Get is Promise.get. A fired timer returns null. A cancelled timer
// throws CanceledFailure("Canceled by request"), the failure the Java
// SDK completes the promise with. Any other error fails the workflow
// task by name: the history does not hold a value for it.
//
// Both SDKs complete that promise in the task that sends CancelTimer.
// The Go SDK marks the future done inside RequestCancelTimer. Java's
// TimerStateMachine calls notifyCancellation when the CancelTimer
// command is sent, and a client cancellation then cancels the workflow
// in that same task. Waiting for the server's TimerCanceled would not
// match: the server does not schedule another workflow task for that
// event alone.
func (p *TimerPromise) Get(th *java.Thread) any {
	if p.canceled {
		panic(canceledByRequest())
	}
	if p.fut == nil {
		return nil
	}
	err := p.fut.Get(p.state.ctx, nil)
	if err == nil {
		return nil
	}
	if temporal.IsCanceledError(err) {
		panic(canceledByRequest())
	}
	panic(fmt.Sprintf("rt/temporal: timer: %v", err))
}

// javaTimerID is one value of WorkflowStateMachines.randomUUID: the
// name-based UUID of "<originalExecutionRunId>:<n>". n is the counter
// before it increments.
func javaTimerID(runID string, n int64) string {
	return nameUUID([]byte(runID + ":" + strconv.FormatInt(n, 10)))
}
