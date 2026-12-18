// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// A task queue's worker moves to Go only whole (🎯T39, 🎯T40): a
// workflow or activity that closes stays on Java while another type on
// one of its queues does, and the rule follows chains of shared queues.
func TestPlanTemporalQueues(t *testing.T) {
	t.Parallel()
	op := func(name, kind string, queues ...string) spring.Operation {
		return spring.Operation{Name: name, Kind: kind, Temporal: &spring.TemporalFacts{TaskQueues: queues}}
	}
	temporal := []spring.Operation{
		op("temporal workflow Flow", "workflow", "main"),
		op("temporal activity Shared", "activity", "main"),
		op("temporal activity Chained", "activity", "side"),
		op("temporal activity Bridge", "activity", "side", "main2"),
		op("temporal activity Alone", "activity", "own"),
		op("temporal activity Blocked", "activity", "main2"),
		op("temporal workflow Closed", "workflow", "wf"),
		op("temporal activity Held", "activity", "wf"),
		op("temporal workflow Free", "workflow", "free"),
	}
	plan := &Plan{Operations: []PlannedOp{
		{Name: "temporal workflow Flow", Lane: "java"},
		{Name: "temporal activity Shared", Lane: "go"},
		{Name: "temporal activity Bridge", Lane: "go"},
		{Name: "temporal activity Chained", Lane: "go"},
		{Name: "temporal activity Alone", Lane: "go"},
		{Name: "temporal activity Blocked", Lane: "java"},
		{Name: "GET /start", Lane: "go"},
		{Name: "temporal workflow Closed", Lane: "go"},
		{Name: "temporal activity Held", Lane: "java"},
		{Name: "temporal workflow Free", Lane: "go"},
	}}
	temporalQueues(plan, temporal)
	want := map[string]string{
		"temporal activity Shared":  "task queue main: temporal workflow Flow stays on Java",
		"temporal activity Bridge":  "task queue main2: temporal activity Blocked stays on Java",
		"temporal activity Chained": "task queue side: temporal activity Bridge stays on Java",
		"temporal activity Alone":   "",
		"GET /start":                "",
		"temporal workflow Closed":  "task queue wf: temporal activity Held stays on Java",
		"temporal workflow Free":    "",
	}
	for _, po := range plan.Operations {
		w, ok := want[po.Name]
		if !ok {
			continue
		}
		switch {
		case w == "" && po.Lane != "go":
			t.Errorf("%s: lane %s (%s), want go", po.Name, po.Lane, po.Reason)
		case w != "" && (po.Lane != "java" || !strings.HasPrefix(po.Reason, w)):
			t.Errorf("%s: lane %s (%s), want java: %s", po.Name, po.Lane, po.Reason, w)
		}
	}
}
