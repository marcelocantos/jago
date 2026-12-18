// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporaltest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, name string) []map[string]any {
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
	return h
}

// TestCompareRecordedHistories holds Compare to three histories recorded
// by internal/build's TestGeneratedTemporalClientMatchesJVM: two JVM runs
// and the generated binary's, whose first workflow task's
// historySizeBytes differ by two bytes only because their eventTime
// nanoseconds encode in five bytes on one side and four on the other.
// They compare equal, with the size compared exactly, and each seeded
// difference is reported.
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
	seeds := []struct {
		name, path string
		value      any
	}{
		{"task queue", "workflowExecutionStartedEventAttributes.taskQueue.name", "fixture-other"},
		{"run timeout", "workflowExecutionStartedEventAttributes.workflowRunTimeout", "3600s"},
		{"history size", "", nil},
	}
	for _, s := range seeds {
		c := load(t, "generated-Go")
		if s.path == "" {
			attrs := c[2]["workflowTaskStartedEventAttributes"].(map[string]any)
			attrs["historySizeBytes"] = json.Number("259")
		} else {
			m := c[0]
			parts := strings.Split(s.path, ".")
			for _, p := range parts[:len(parts)-1] {
				m = m[p].(map[string]any)
			}
			m[parts[len(parts)-1]] = s.value
		}
		if d := Compare(ref, control, c).Diffs; len(d) == 0 {
			t.Errorf("seed %s: not caught", s.name)
		}
	}
	for v, n := range map[uint64]int{1: 1, 127: 1, 128: 2, 221654304: 4, 765644989: 5} {
		if varintLen(v) != n {
			t.Errorf("varintLen(%d) = %d, want %d", v, varintLen(v), n)
		}
	}
}
