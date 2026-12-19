// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"strconv"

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
	// The string is discarded: the Go SDK names the timer itself.
	// Consuming the counter here is what keeps a later activity's id
	// in the slot the Java SDK would give it.
	s.randomUUID()
	p.fut = workflow.NewTimer(s.ctx, dur)
	return p
}

// Get is Promise.get. A timer that fails (cancelled, or a duration the
// server refuses) fails the workflow task by name rather than
// completing with a value the history does not hold.
func (p *TimerPromise) Get(th *java.Thread) any {
	if p.fut == nil {
		return nil
	}
	if err := p.fut.Get(p.state.ctx, nil); err != nil {
		panic(fmt.Sprintf("rt/temporal: timer: %v", err))
	}
	return nil
}

// javaTimerID is one value of WorkflowStateMachines.randomUUID: the
// name-based UUID of "<originalExecutionRunId>:<n>". n is the counter
// before it increments.
func javaTimerID(runID string, n int64) string {
	return nameUUID([]byte(runID + ":" + strconv.FormatInt(n, 10)))
}
