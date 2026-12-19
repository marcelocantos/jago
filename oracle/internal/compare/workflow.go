// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// WorkflowControl checks that the reference and every control run record
// the same workflow histories up to the noise temporaltest.Compare
// allows, and returns the first control run's executions for the replay.
// A suite with no workflow channel returns nil, nil.
func WorkflowControl(ref *model.Case, controls []*model.Case) ([]model.WorkflowExecution, []string) {
	if ref == nil || (len(ref.Workflow) == 0 && !anyWorkflow(controls)) {
		// Both the reference and every control recorded none: a health
		// check or a rejection can rightly start no workflow. Noise has
		// nothing to derive; comparison notes the empty channel.
		return nil, nil
	}
	var errs []string
	for i, c := range controls {
		errs = append(errs, workflowDiffs(ref, c, ref, fmt.Sprintf("control %d", i+1))...)
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if len(controls) == 0 {
		return nil, []string{"workflow: no control run, so the history cannot be compared"}
	}
	return controls[0].Workflow, nil
}

func anyWorkflow(cs []*model.Case) bool {
	for _, c := range cs {
		if c != nil && len(c.Workflow) > 0 {
			return true
		}
	}
	return false
}

func workflowDeclared(ref *model.Case, more ...*model.Case) bool {
	if ref != nil && ref.Temporal {
		return true
	}
	for _, c := range more {
		if c != nil && c.Temporal {
			return true
		}
	}
	return false
}

// WorkflowReport is the workflow channel's differences and the list of
// what that comparison did not compare. err is set when the case cannot
// be judged.
func WorkflowReport(ref, cand *model.Case, noise *model.CaseNoise) (diffs []model.Difference, lenient []string, err string) {
	if ref == nil || (len(ref.Workflow) == 0 && (cand == nil || len(cand.Workflow) == 0)) {
		if workflowDeclared(ref, cand) {
			return nil, []string{"no workflow recorded"}, ""
		}
		return nil, nil, ""
	}
	if cand == nil {
		return nil, nil, ""
	}
	// One side empty: the execution-count difference names the counts.
	// Control histories are only needed when both sides recorded some.
	if len(ref.Workflow) == 0 || len(cand.Workflow) == 0 {
		hold := &model.Case{Steps: ref.Steps}
		if noise != nil {
			hold.Workflow = noise.WorkflowControl
		}
		lenient = workflowLenient()
		for _, line := range workflowDiffs(ref, hold, cand, "") {
			diffs = append(diffs, parseWorkflowDiff(ref, line))
		}
		return diffs, lenient, ""
	}
	if noise == nil || len(noise.WorkflowControl) == 0 {
		return nil, nil, "workflow: the noise file has no control history for this case; derive the noise again"
	}
	lenient = workflowLenient()
	// Hold the candidate to the reference, with the control run as the
	// second reference temporaltest.Compare requires.
	hold := &model.Case{Workflow: noise.WorkflowControl, Steps: ref.Steps}
	for _, line := range workflowDiffs(ref, hold, cand, "") {
		diffs = append(diffs, parseWorkflowDiff(ref, line))
	}
	return diffs, lenient, ""
}

// workflowDiffs runs temporaltest.Compare on each execution, paired in
// start order. who prefixes a difference that is between the reference
// and another reference run; empty who is a candidate difference.
func workflowDiffs(ref, control, cand *model.Case, who string) []string {
	if len(ref.Workflow) != len(control.Workflow) || len(ref.Workflow) != len(cand.Workflow) {
		return []string{fmt.Sprintf("workflow: %s has %d executions, %s has %d, %s has %d",
			label(who, "reference"), len(ref.Workflow),
			label(who, "control"), len(control.Workflow),
			label(who, "candidate"), len(cand.Workflow))}
	}
	var out []string
	for i := range ref.Workflow {
		rr, err1 := toRun(ref.Workflow[i])
		cr, err2 := toRun(control.Workflow[i])
		kr, err3 := toRun(cand.Workflow[i])
		for _, err := range []error{err1, err2, err3} {
			if err != nil {
				out = append(out, fmt.Sprintf("workflow execution %d (%s): %s", i, ref.Workflow[i].WorkflowID, err))
				return out
			}
		}
		cmp := temporaltest.Compare(rr, cr, kr)
		for _, d := range cmp.Diffs {
			if who != "" {
				d = who + ": " + d
			}
			out = append(out, fmt.Sprintf("execution %d %s: %s", i, ref.Workflow[i].WorkflowID, d))
		}
	}
	return out
}

func label(who, name string) string {
	if who == "" || name == "candidate" {
		return name
	}
	if name == "reference" {
		return "reference"
	}
	return who
}

func toRun(e model.WorkflowExecution) (temporaltest.Run, error) {
	from, err := time.Parse(time.RFC3339Nano, e.From)
	if err != nil {
		return temporaltest.Run{}, fmt.Errorf("window from %q: %w", e.From, err)
	}
	to, err := time.Parse(time.RFC3339Nano, e.To)
	if err != nil {
		return temporaltest.Run{}, fmt.Errorf("window to %q: %w", e.To, err)
	}
	return temporaltest.Run{Events: e.Events, From: from, To: to}, nil
}

// workflowLenient lists what the workflow comparison does not compare,
// from temporaltest's own rules.
func workflowLenient() []string {
	var out []string
	for _, f := range temporaltest.NoiseFields {
		switch f.Form {
		case temporaltest.FormJavaActivityID:
			out = append(out, fmt.Sprintf("workflow: %s is not compared by value (%s); its form is %s and its Java SDK counter is compared", f.Path, f.Why, f.Form))
		case temporaltest.FormStickyQueue, temporaltest.FormIdentity:
			out = append(out, fmt.Sprintf("workflow: %s is not compared by value (%s); its form is %s", f.Path, f.Why, f.Form))
		}
	}
	out = append(out,
		"workflow: a failure's stackTrace is not compared (temporaltest.SetAside)",
		"workflow: workflowTaskCompletedEventAttributes.sdkMetadata is not compared (temporaltest.SetAside)",
	)
	return out
}

// parseWorkflowDiff turns one temporaltest.Compare line into a difference
// that names the workflow channel, the event and the field.
func parseWorkflowDiff(ref *model.Case, line string) model.Difference {
	d := model.Difference{Channel: model.ChanWorkflow, Note: line, Expected: "", Actual: ""}
	rest := line
	exec := 0
	if strings.HasPrefix(rest, "execution ") {
		rest = strings.TrimPrefix(rest, "execution ")
		n, after, _ := strings.Cut(rest, " ")
		exec, _ = strconv.Atoi(n)
		_, rest, _ = strings.Cut(after, ": ")
	}
	d.Index = exec
	if exec < len(ref.Workflow) {
		d.Step = ref.StepName(ref.Workflow[exec].Step)
	}
	// "5:EVENT_TYPE_X.path: JVM a, Go b" or the absent forms.
	if i := strings.Index(rest, ": JVM "); i > 0 {
		key := rest[:i]
		tail := rest[i+len(": JVM "):]
		ev, field := splitEventKey(key)
		d.Path = eventPath(ev, field)
		switch {
		case strings.Contains(tail, ", Go "):
			exp, act, _ := strings.Cut(tail, ", Go ")
			d.Expected, d.Actual = exp, act
		case strings.HasSuffix(tail, ", absent from Go"):
			d.Expected = strings.TrimSuffix(tail, ", absent from Go")
			d.Actual = "absent"
		}
		return d
	}
	if i := strings.Index(rest, ": Go "); i > 0 && strings.Contains(rest, ", absent from the JVM") {
		key := rest[:i]
		ev, field := splitEventKey(key)
		d.Path = eventPath(ev, field)
		d.Expected = "absent"
		d.Actual = strings.TrimSuffix(rest[i+len(": Go "):], ", absent from the JVM")
		return d
	}
	d.Path = rest
	return d
}

func splitEventKey(key string) (event, field string) {
	head, field, ok := strings.Cut(key, ".")
	if !ok {
		return "", key
	}
	_, event, _ = strings.Cut(head, ":")
	return event, field
}

func eventPath(event, field string) string {
	if event == "" {
		return "/" + strings.ReplaceAll(field, ".", "/")
	}
	return "/" + event + "/" + strings.ReplaceAll(field, ".", "/")
}
