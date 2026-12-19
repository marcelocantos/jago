// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

func javaActivityIDForTest(run string, n int) string {
	h := md5.Sum([]byte(fmt.Sprintf("%s:%d", run, n)))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// The histories were recorded on 18 Dec 2026 between these times
// (rt/temporal/temporaltest). That is each run's window here.
var (
	histFrom = time.Date(2026, 12, 18, 13, 4, 30, 0, time.UTC)
	histTo   = time.Date(2026, 12, 18, 13, 5, 10, 0, time.UTC)
)

func loadHist(t *testing.T, name string) model.WorkflowExecution {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "rt", "temporal", "temporaltest", "testdata", "e2e-"+name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := d.Decode(&events); err != nil {
		t.Fatal(err)
	}
	return model.WorkflowExecution{
		Step: 0, WorkflowID: "e2e-flow", RunID: "run",
		WorkflowType: "PublicFlow", TaskQueue: "fixture",
		Events: events, From: histFrom.Format(time.RFC3339Nano), To: histTo.Format(time.RFC3339Nano),
	}
}

func histCase(name string, execs ...model.WorkflowExecution) *model.Case {
	return &model.Case{
		Case: name, Operation: "GET /start",
		Steps:    []model.StepInfo{{Index: 0, Kind: "request", Name: "start"}},
		Workflow: execs,
	}
}

func cloneExec(t *testing.T, e model.WorkflowExecution) model.WorkflowExecution {
	t.Helper()
	data, err := json.Marshal(e.Events)
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := d.Decode(&events); err != nil {
		t.Fatal(err)
	}
	e.Events = events
	return e
}

// setHist replaces the value at a dot path in event i. A number indexes a list.
func setHist(e model.WorkflowExecution, i int, path string, v any) {
	var m any = e.Events[i]
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		if l, ok := m.([]any); ok {
			var n int
			fmtSscan(p, &n)
			m = l[n]
		} else {
			m = m.(map[string]any)[p]
		}
	}
	m.(map[string]any)[parts[len(parts)-1]] = v
}

func fmtSscan(s string, n *int) {
	for _, c := range s {
		*n = *n*10 + int(c-'0')
	}
}

func noiseOf(control model.WorkflowExecution) *model.CaseNoise {
	return &model.CaseNoise{WorkflowControl: []model.WorkflowExecution{control}}
}

func diffText(ds []model.Difference) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.Channel)
		b.WriteString(" ")
		b.WriteString(d.Path)
		b.WriteString(" ")
		b.WriteString(d.Note)
		b.WriteString("\n")
	}
	return b.String()
}

func TestNoWorkflowRecorded(t *testing.T) {
	ref := histCase("start")
	ref.Temporal = true
	cand := histCase("start")
	cand.Temporal = true
	diffs, lenient, err := WorkflowReport(ref, cand, &model.CaseNoise{})
	if err != "" {
		t.Fatalf("empty Temporal case: %q", err)
	}
	if len(diffs) != 0 {
		t.Fatalf("empty Temporal case diffs:\n%s", diffText(diffs))
	}
	if !strings.Contains(strings.Join(lenient, "\n"), "no workflow recorded") {
		t.Fatalf("empty Temporal case omitted the note: %v", lenient)
	}
	rep := CompareCase(startCase(ref), startCase(cand), &model.CaseNoise{}, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("both sides empty: %s %s", rep.Result, rep.Error)
	}
	if !strings.Contains(strings.Join(rep.Lenient, "\n"), "no workflow recorded") {
		t.Fatalf("pass omitted the note: %v", rep.Lenient)
	}
}

func TestReferenceWorkflowCandidateNoneFails(t *testing.T) {
	refExec := loadHist(t, "JVM-reference")
	control := loadHist(t, "JVM-control")
	ref := histCase("start", refExec)
	ref.Temporal = true
	cand := histCase("start")
	cand.Temporal = true
	diffs, _, err := WorkflowReport(ref, cand, noiseOf(control))
	if err != "" {
		t.Fatalf("could not be judged: %s", err)
	}
	text := diffText(diffs)
	if !strings.Contains(text, "workflow") || !strings.Contains(text, "1") || !strings.Contains(text, "0") {
		t.Fatalf("count difference not named:\n%s", text)
	}
	rep := CompareCase(startCase(ref), startCase(cand), noiseOf(control), opts)
	if rep.Result != model.ResultFail {
		t.Fatalf("reference started a workflow and the candidate did not: %s %s", rep.Result, rep.Error)
	}
	found := false
	for _, d := range rep.Differences {
		if d.Channel == model.ChanWorkflow && strings.Contains(d.Note, "1") && strings.Contains(d.Note, "0") {
			found = true
		}
	}
	if !found {
		t.Fatalf("FAIL did not name the execution counts: %+v", rep.Differences)
	}
}

func startCase(c *model.Case) *model.Case {
	out := *c
	out.HTTP = []model.Exchange{{
		Step: 0, Name: "start", Method: "GET", Path: "/start",
		RequestBody: model.Body{Kind: "empty"}, Status: 200,
		Body: model.Body{Kind: "empty"},
	}}
	return &out
}

func TestWorkflowRecordedHistoriesMatch(t *testing.T) {
	ref := loadHist(t, "JVM-reference")
	control := loadHist(t, "JVM-control")
	cand := loadHist(t, "generated-Go")
	diffs, lenient, err := WorkflowReport(histCase("start", ref), histCase("start", cand), noiseOf(control))
	if err != "" {
		t.Fatal(err)
	}
	if len(diffs) != 0 {
		t.Fatalf("diffs:\n%s", diffText(diffs))
	}
	text := strings.Join(lenient, "\n")
	for _, want := range []string{"sticky", "sdkMetadata", "stackTrace", "pid@host", "uuid3"} {
		if !strings.Contains(text, want) {
			t.Errorf("lenient list omits %q:\n%s", want, text)
		}
	}
	if !temporaltest.SetAside("x.stackTrace") || !temporaltest.SetAside("workflowTaskCompletedEventAttributes.sdkMetadata.sdkName") {
		t.Fatal("temporaltest.SetAside no longer names the fields the report lists")
	}
}

func TestWorkflowSeedsAreNamed(t *testing.T) {
	ref := loadHist(t, "JVM-reference")
	control := loadHist(t, "JVM-control")
	base := loadHist(t, "generated-Go")
	judge := func(edit func(model.WorkflowExecution)) []model.Difference {
		t.Helper()
		cand := cloneExec(t, base)
		edit(cand)
		diffs, _, err := WorkflowReport(histCase("start", ref), histCase("start", cand), noiseOf(control))
		if err != "" {
			t.Fatalf("err: %s", err)
		}
		return diffs
	}
	caught := func(name string, edit func(model.WorkflowExecution), field string) {
		t.Helper()
		diffs := judge(edit)
		text := diffText(diffs)
		if !strings.Contains(text, "workflow") || !strings.Contains(text, field) {
			t.Errorf("%s: the diff does not name the workflow channel and %s:\n%s", name, field, text)
		}
	}
	quiet := func(name string, edit func(model.WorkflowExecution), field string) {
		t.Helper()
		diffs := judge(edit)
		text := diffText(diffs)
		if strings.Contains(text, field) {
			t.Errorf("%s: %s was compared:\n%s", name, field, text)
		}
	}

	caught("task queue kind", func(e model.WorkflowExecution) {
		setHist(e, 0, "workflowExecutionStartedEventAttributes.taskQueue.kind", "TASK_QUEUE_KIND_STICKY")
	}, "taskQueue/kind")
	caught("activity id form", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.activityId", "1")
	}, "activityId")
	caught("activity id counter", func(e model.WorkflowExecution) {
		run, _ := e.Events[0]["workflowExecutionStartedEventAttributes"].(map[string]any)["originalExecutionRunId"].(string)
		setHist(e, 4, "activityTaskScheduledEventAttributes.activityId", javaActivityIDForTest(run, 1))
	}, "activityId")
	caught("worker identity form", func(e model.WorkflowExecution) {
		setHist(e, 5, "activityTaskStartedEventAttributes.identity", "not-a-worker")
	}, "identity")
	quiet("worker identity of the same form", func(e model.WorkflowExecution) {
		setHist(e, 5, "activityTaskStartedEventAttributes.identity", "999@other.host")
	}, "not-a-worker")
	quiet("sticky task queue of the same form", func(e model.WorkflowExecution) {
		setHist(e, 7, "workflowTaskScheduledEventAttributes.taskQueue.name", "999@other.host:97bff494-afda-476f-b08a-da4c7a238e99")
	}, "97bff494-afda-476f-b08a-da4c7a238e99")
	quiet("sdk metadata", func(e model.WorkflowExecution) {
		setHist(e, 3, "workflowTaskCompletedEventAttributes.sdkMetadata.sdkName", "temporal-go")
	}, "sdkName")

	caught("start-to-close timeout", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.startToCloseTimeout", "9s")
	}, "startToCloseTimeout")
	caught("schedule-to-close timeout", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.scheduleToCloseTimeout", "30s")
	}, "scheduleToCloseTimeout")
	caught("schedule-to-start timeout", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.scheduleToStartTimeout", "15s")
	}, "scheduleToStartTimeout")
	caught("retry policy", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.retryPolicy.initialInterval", "2s")
	}, "retryPolicy/initialInterval")
	caught("activity task queue", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.taskQueue.name", "other")
	}, "taskQueue/name")
	caught("heartbeat", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.heartbeatTimeout", "10s")
	}, "heartbeatTimeout")
	caught("header", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.header", map[string]any{
			"fields": map[string]any{"trace": map[string]any{"data": "eA=="}},
		})
	}, "header")
	caught("priority", func(e model.WorkflowExecution) {
		setHist(e, 4, "activityTaskScheduledEventAttributes.priority", map[string]any{"priorityKey": "1"})
	}, "priority")

	failed := cloneExec(t, base)
	failActivity(failed)
	refF, ctlF := cloneExec(t, failed), cloneExec(t, failed)
	// The reference and the control carry the same failure, so only the
	// candidate's one-field change is a difference.
	judgeFail := func(edit func(model.WorkflowExecution), field string) {
		t.Helper()
		cand := cloneExec(t, failed)
		edit(cand)
		diffs, _, err := WorkflowReport(histCase("start", refF), histCase("start", cand), noiseOf(ctlF))
		if err != "" {
			t.Fatalf("%s: %s", field, err)
		}
		text := diffText(diffs)
		if !strings.Contains(text, "workflow") || !strings.Contains(text, field) {
			t.Errorf("application failure %s was not named:\n%s", field, text)
		}
	}
	judgeFail(func(e model.WorkflowExecution) {
		setHist(e, 6, "activityTaskFailedEventAttributes.failure.applicationFailureInfo.type", "changed.Type")
	}, "applicationFailureInfo/type")
	judgeFail(func(e model.WorkflowExecution) {
		setHist(e, 6, "activityTaskFailedEventAttributes.failure.message", "changed message")
	}, "failure/message")
	judgeFail(func(e model.WorkflowExecution) {
		setHist(e, 6, "activityTaskFailedEventAttributes.failure.applicationFailureInfo.nonRetryable", true)
	}, "nonRetryable")
	judgeFail(func(e model.WorkflowExecution) {
		setHist(e, 6, "activityTaskFailedEventAttributes.failure.applicationFailureInfo.details.payloads.0.data", "Y2hhbmdlZA==")
	}, "details")
}

// failActivity turns the completed activity into an ApplicationError
// failure, on this copy only.
func failActivity(e model.WorkflowExecution) {
	ev := e.Events[6]
	id, _ := ev["activityTaskCompletedEventAttributes"].(map[string]any)["identity"].(string)
	delete(ev, "activityTaskCompletedEventAttributes")
	ev["eventType"] = "EVENT_TYPE_ACTIVITY_TASK_FAILED"
	ev["activityTaskFailedEventAttributes"] = map[string]any{
		"failure": map[string]any{
			"message": "boom",
			"applicationFailureInfo": map[string]any{
				"type":         "java.lang.IllegalStateException",
				"nonRetryable": false,
				"details": map[string]any{
					"payloads": []any{map[string]any{
						"data":     "ImJvb20i",
						"metadata": map[string]any{"encoding": "anNvbi9wbGFpbg=="},
					}},
				},
			},
		},
		"identity":         id,
		"scheduledEventId": "5",
		"startedEventId":   "6",
	}
}
