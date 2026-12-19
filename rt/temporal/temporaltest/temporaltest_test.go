// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporaltest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdkpb "go.temporal.io/api/sdk/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The three histories were recorded by internal/build's
// TestGeneratedTemporalClientMatchesJVM (now ...ServiceMatchesJVM) on 18 Dec 2026, between 13:04:30
// and 13:05:10 UTC; that is each run's window here.
var (
	recordedFrom = time.Date(2026, 12, 18, 13, 4, 30, 0, time.UTC)
	recordedTo   = time.Date(2026, 12, 18, 13, 5, 10, 0, time.UTC)
)

func load(t *testing.T, name string) Run {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "e2e-"+name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var h []map[string]any
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := d.Decode(&h); err != nil {
		t.Fatal(err)
	}
	return Run{Events: h, From: recordedFrom, To: recordedTo}
}

// set replaces the value at path (dot-separated, a number indexing a
// list) in event i.
func set(r Run, i int, path string, v any) {
	var m any = r.Events[i]
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		if l, ok := m.([]any); ok {
			var n int
			fmt.Sscan(p, &n)
			m = l[n]
		} else {
			m = m.(map[string]any)[p]
		}
	}
	m.(map[string]any)[parts[len(parts)-1]] = v
}

// TestNoiseFields pins the fields a comparison lets differ between two
// runs of the same code. Adding one is a decision with a reason; this
// list is where a reviewer sees it.
func TestNoiseFields(t *testing.T) {
	want := []string{
		"eventTime time",
		"workflowExecutionStartedEventAttributes.identity pid@host",
		"workflowExecutionStartedEventAttributes.firstExecutionRunId uuid",
		"workflowExecutionStartedEventAttributes.originalExecutionRunId uuid",
		"workflowTaskScheduledEventAttributes.taskQueue.name pid@host:uuid4",
		"workflowTaskStartedEventAttributes.identity pid@host",
		"workflowTaskStartedEventAttributes.requestId uuid4",
		"workflowTaskCompletedEventAttributes.identity pid@host",
		"activityTaskScheduledEventAttributes.activityId uuid3",
		"activityTaskStartedEventAttributes.identity pid@host",
		"activityTaskStartedEventAttributes.requestId uuid4",
		"activityTaskCompletedEventAttributes.identity pid@host",
		"activityTaskFailedEventAttributes.identity pid@host",
		"workflowExecutionFailedEventAttributes.failure.activityFailureInfo.activityId uuid3",
		"workflowExecutionFailedEventAttributes.failure.activityFailureInfo.identity pid@host",
		"timerStartedEventAttributes.timerId uuid3",
		"timerFiredEventAttributes.timerId uuid3",
		"timerCanceledEventAttributes.timerId uuid3",
		"timerCanceledEventAttributes.identity pid@host",
	}
	var got []string
	for _, f := range NoiseFields {
		got = append(got, f.Path+" "+string(f.Form))
		if f.Why == "" {
			t.Errorf("%s has no reason", f.Path)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("NoiseFields is\n%s\nthe pinned list is\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestCompareRecordedHistories holds Compare to the three recorded
// histories: two JVM runs and the generated binary's, whose first
// workflow task's historySizeBytes differ by two bytes only because
// their first two event times' nanoseconds encode in five bytes on one
// side and four on the other. They compare equal, with the size
// compared exactly, and each seeded difference is reported.
func TestCompareRecordedHistories(t *testing.T) {
	ref, control, cand := load(t, "JVM-reference"), load(t, "JVM-control"), load(t, "generated-Go")
	cmp := Compare(ref, control, cand)
	if len(cmp.Diffs) != 0 {
		t.Fatalf("diffs: %s", strings.Join(cmp.Diffs, "\n"))
	}
	for _, k := range cmp.Noise {
		if strings.HasSuffix(k, ".historySizeBytes") {
			t.Fatalf("%s is noise; it should be compared", k)
		}
	}
	size := func(r Run, i int) int {
		// protojson writes an int64 as a string.
		var n int
		fmt.Sscan(r.Events[i]["workflowTaskStartedEventAttributes"].(map[string]any)["historySizeBytes"].(string), &n)
		return n
	}
	seeds := []struct {
		name    string
		control bool // seed the JVM control run instead of Go's
		seed    func(r Run)
	}{
		{"task queue", false, func(r Run) {
			set(r, 0, "workflowExecutionStartedEventAttributes.taskQueue.name", "fixture-other")
		}},
		{"run timeout", false, func(r Run) {
			set(r, 0, "workflowExecutionStartedEventAttributes.workflowRunTimeout", "3600s")
		}},
		// Event 2's size counts events 0 and 1, whose times are a byte
		// narrower each on the Go side than on the reference: a real
		// change of the width of that gap, or of two bytes, beside it.
		{"history size +2 beside the nanosecond gap", false, func(r Run) {
			set(r, 2, "workflowTaskStartedEventAttributes.historySizeBytes", fmt.Sprint(size(r, 2)+2))
		}},
		{"history size -2 beside the nanosecond gap", false, func(r Run) {
			set(r, 2, "workflowTaskStartedEventAttributes.historySizeBytes", fmt.Sprint(size(r, 2)-2))
		}},
		{"history size +1 beside the nanosecond gap", false, func(r Run) {
			set(r, 2, "workflowTaskStartedEventAttributes.historySizeBytes", fmt.Sprint(size(r, 2)+1))
		}},
		{"history size -2, second task", false, func(r Run) {
			set(r, 8, "workflowTaskStartedEventAttributes.historySizeBytes", fmt.Sprint(size(r, 8)-2))
		}},
		// A time's width changes and the size does not follow it.
		{"event time narrower, size unchanged", false, func(r Run) {
			set(r, 0, "eventTime", "2026-12-18T13:04:53Z")
		}},
		{"event time outside the window", false, func(r Run) {
			set(r, 10, "eventTime", "2026-12-18T13:06:00.395448349Z")
		}},
		{"event times out of order", false, func(r Run) {
			a, b := r.Events[5]["eventTime"], r.Events[6]["eventTime"]
			r.Events[5]["eventTime"], r.Events[6]["eventTime"] = b, a
		}},
		{"identity without a pid", false, func(r Run) {
			set(r, 2, "workflowTaskStartedEventAttributes.identity", "host.example")
		}},
		{"activity id in the Go SDK's form", false, func(r Run) {
			set(r, 4, "activityTaskScheduledEventAttributes.activityId", "5")
		}},
		{"request id not random", false, func(r Run) {
			set(r, 5, "activityTaskStartedEventAttributes.requestId", "01a28941-61e5-79f8-9184-657aaa2c1cf2")
		}},
		{"sticky queue named by host", false, func(r Run) {
			set(r, 7, "workflowTaskScheduledEventAttributes.taskQueue.name", "host.example:31f23968-4400-471d-8548-7a9a93c9bb58")
		}},
		{"run id not a UUID", false, func(r Run) {
			set(r, 0, "workflowExecutionStartedEventAttributes.firstExecutionRunId", "run-1")
		}},
		// A control run that differs on a payload or a timeout must not
		// make it noise.
		{"control run's payload differs", true, func(r Run) {
			set(r, 0, "workflowExecutionStartedEventAttributes.input.payloads.0.data", "ImUyZiI=")
		}},
		{"control run's timeout differs", true, func(r Run) {
			set(r, 4, "activityTaskScheduledEventAttributes.startToCloseTimeout", "11s")
		}},
	}
	for _, s := range seeds {
		c, g := load(t, "JVM-control"), load(t, "generated-Go")
		if s.control {
			s.seed(c)
		} else {
			s.seed(g)
		}
		if d := Compare(ref, c, g).Diffs; len(d) == 0 {
			t.Errorf("seed %s: not caught", s.name)
		} else {
			t.Logf("seed %s: %s", s.name, d[0])
		}
	}
	for v, n := range map[uint64]int{1: 1, 127: 1, 128: 2, 221654304: 4, 765644989: 5} {
		if varintLen(v) != n {
			t.Errorf("varintLen(%d) = %d, want %d", v, varintLen(v), n)
		}
	}
}

// TestNoWindow refuses to hold event times to a run with no window.
func TestNoWindow(t *testing.T) {
	ref, control, cand := load(t, "JVM-reference"), load(t, "JVM-control"), load(t, "generated-Go")
	cand.From = time.Time{}
	if len(Compare(ref, control, cand).Diffs) == 0 {
		t.Fatal("a run with no window compared")
	}
}

// A run-dependent value can coincide between the two JVM runs (cv 5852
// saw two dev servers record one event time to the nanosecond). A listed
// field whose values all have its form is noise even then; a value
// without the form is still compared exactly.
func TestNoiseThatCoincides(t *testing.T) {
	ref, control, cand := load(t, "JVM-reference"), load(t, "JVM-control"), load(t, "generated-Go")
	for path, i := range map[string]int{"eventTime": 0, "workflowTaskStartedEventAttributes.identity": 2} {
		parts := strings.Split(path, ".")
		var v any = ref.Events[i]
		for _, p := range parts {
			v = v.(map[string]any)[p]
		}
		c := load(t, "JVM-control")
		set(c, i, path, v)
		if d := Compare(ref, c, cand).Diffs; len(d) != 0 {
			t.Errorf("%s equal in both JVM runs: %s", path, strings.Join(d, "\n"))
		}
	}
	// The first workflow task goes to the workflow's own queue: the same
	// name in every run, not of the sticky form, so compared exactly.
	g := load(t, "generated-Go")
	set(g, 1, "workflowTaskScheduledEventAttributes.taskQueue.name", "fixture-other")
	if d := Compare(ref, control, g).Diffs; len(d) == 0 {
		t.Error("the first workflow task's queue is not compared")
	}
}

// An activity id's counter is compared exactly: the same form with
// another counter is a difference (cv 6154: 0,1 against 1,0 and 1,2).
func TestJavaActivityIDCounters(t *testing.T) {
	ref, control, cand := load(t, "JVM-reference"), load(t, "JVM-control"), load(t, "generated-Go")
	run, _ := cand.Events[0]["workflowExecutionStartedEventAttributes"].(map[string]any)["originalExecutionRunId"].(string)
	set(cand, 4, "activityTaskScheduledEventAttributes.activityId", javaActivityID(run, 1))
	d := Compare(ref, control, cand).Diffs
	if len(d) == 0 || !strings.Contains(strings.Join(d, "\n"), "activity id counter") {
		t.Fatalf("an activity id of counter 1 where the reference drew 0 passed: %v", d)
	}
}

// An activity id must be the Java SDK's for the run: a version 3 UUID
// of another string has the form and is still a difference (🎯T39: a
// Go workflow that counts otherwise could not replay the JVM's
// histories).
func TestJavaActivityIDsDerived(t *testing.T) {
	ref, control := load(t, "JVM-reference"), load(t, "JVM-control")
	for i, ev := range ref.Events {
		if _, ok := ev["activityTaskScheduledEventAttributes"]; !ok {
			continue
		}
		g := load(t, "generated-Go")
		// uuid3("other:0"), from java.util.UUID.nameUUIDFromBytes.
		set(g, i, "activityTaskScheduledEventAttributes.activityId", "e58e8591-6276-394d-aa2e-f9abfee3a31b")
		d := Compare(ref, control, g).Diffs
		if len(d) == 0 || !strings.Contains(strings.Join(d, "\n"), "not the Java SDK's id") {
			t.Fatalf("an activity id the Java SDK would not make passed: %v", d)
		}
		return
	}
	t.Fatal("the recorded history schedules no activity")
}

// A completed workflow task's SDK metadata names the SDK and is set
// aside, present or absent; the field next to it is still compared.
func TestSDKMetadataSetAside(t *testing.T) {
	ref, control := load(t, "JVM-reference"), load(t, "JVM-control")
	for i, ev := range ref.Events {
		if _, ok := ev["workflowTaskCompletedEventAttributes"]; !ok {
			continue
		}
		g := load(t, "generated-Go")
		// The Go SDK's metadata, and the history size the server would
		// record after it: the sizes count the metadata's bytes.
		before := len(sdkMetadataBytes(t, ev["workflowTaskCompletedEventAttributes"].(map[string]any)["sdkMetadata"]))
		goMeta := map[string]any{"sdkName": "temporal-go", "sdkVersion": "1.53.0", "langUsedFlags": []any{3}}
		grow := len(sdkMetadataBytes(t, goMeta)) - before
		set(g, i, "workflowTaskCompletedEventAttributes.sdkMetadata", goMeta)
		for j := i + 1; j < len(g.Events); j++ {
			if a, ok := g.Events[j]["workflowTaskStartedEventAttributes"].(map[string]any); ok {
				var n int
				fmt.Sscan(fmt.Sprint(a["historySizeBytes"]), &n)
				a["historySizeBytes"] = fmt.Sprint(n + grow)
			}
		}
		if d := Compare(ref, control, g).Diffs; len(d) != 0 {
			t.Errorf("SDK metadata compared: %s", strings.Join(d, "\n"))
		}
		set(g, i, "workflowTaskCompletedEventAttributes.scheduledEventId", "99")
		if d := Compare(ref, control, g).Diffs; len(d) == 0 {
			t.Error("a field beside the SDK metadata was set aside too")
		}
		return
	}
	t.Fatal("the recorded history completes no workflow task")
}

func sdkMetadataBytes(t *testing.T, m any) []byte {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var pb sdkpb.WorkflowTaskCompletedMetadata
	if err := protojson.Unmarshal(raw, &pb); err != nil {
		t.Fatal(err)
	}
	out, err := proto.Marshal(&pb)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
