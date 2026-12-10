// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// A committed witness must carry every field the recorder writes today,
// or it was recorded by an older recorder and says nothing about what the
// newer one would: its converter inventory is missing, a root is missing,
// a flag flips. The reference is a dump recorded by the current recorder
// (profile cond, which every change to the recorder re-records on each
// Boot line): a field it carries in every object of a path (arrays
// collapsed to []; objects keyed by class names are maps and have no
// fields to compare) is a field every other dump must carry in every
// object of that path. TestWitnessesAreCurrent fails for the first file
// that does not, and the cure is re-recording it (README, "Re-recording"),
// never editing it. TestWitnessReferenceIsFresh checks the reference
// itself against the recorder's source.

// heterogeneous are the paths whose objects differ by what the profile
// installs (Boot's own advice has fewer fields than an application's).
var heterogeneous = map[string]bool{".advice[]": true}

func looksLikeMap(obj map[string]any) bool {
	for k := range obj {
		if strings.ContainsAny(k, "./$") {
			return true
		}
	}
	return false
}

// alwaysFields maps a path to the fields every object at that path has.
func alwaysFields(v any, path string, out map[string]map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if looksLikeMap(x) || heterogeneous[path] {
			return
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		if prev, ok := out[path]; ok {
			for k := range prev {
				if !keys[k] {
					delete(prev, k)
				}
			}
		} else {
			out[path] = keys
		}
		for k, child := range x {
			alwaysFields(child, path+"."+k, out)
		}
	case []any:
		for _, e := range x {
			alwaysFields(e, path+"[]", out)
		}
	}
}

// lacking lists the paths at which v lacks a field of the reference.
func lacking(v any, path string, ref map[string]map[string]bool, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if looksLikeMap(x) || heterogeneous[path] {
			return
		}
		for k := range ref[path] {
			if _, ok := x[k]; !ok {
				*out = append(*out, path+"."+k)
			}
		}
		for k, child := range x {
			lacking(child, path+"."+k, ref, out)
		}
	case []any:
		for _, e := range x {
			if len(*out) > 50 {
				return
			}
			lacking(e, path+"[]", ref, out)
		}
	}
}

func TestWitnessesAreCurrent(t *testing.T) {
	checked := 0
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		for _, kind := range []string{"witness-mvc.json", "witness-validation.json", "witness-json.json"} {
			data, err := os.ReadFile(filepath.Join("testdata/fixtures/boot-"+line, "cond", kind))
			if err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			ref := map[string]map[string]bool{}
			alwaysFields(doc, "", ref)
			files, _ := filepath.Glob(filepath.Join("testdata/fixtures/boot-"+line+"/*", kind))
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				var d any
				if err := json.Unmarshal(data, &d); err != nil {
					t.Fatalf("%s: %v", f, err)
				}
				var missing []string
				lacking(d, "", ref, &missing)
				if len(missing) > 0 {
					uniq := map[string]bool{}
					for _, m := range missing {
						uniq[m] = true
					}
					var names []string
					for m := range uniq {
						names = append(names, m)
					}
					sort.Strings(names)
					t.Errorf("%s lacks fields the recorder writes now (an older recorder wrote it): %s", f, strings.Join(names[:min(len(names), 5)], ", "))
				}
				checked++
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d witnesses checked", checked)
	}
}

// TestWitnessReferenceIsFresh: the reference dump carries the converter
// inventory and the other fields the recorder's Witness.java names.
func TestWitnessReferenceIsFresh(t *testing.T) {
	src, err := os.ReadFile("testdata/recorder/src/main/java/recorder/rec/Witness.java")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		data, err := os.ReadFile(filepath.Join("testdata/fixtures/boot-"+line, "cond", "witness-mvc.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"routes", "controllers", "controllerTypes", "advice", "exceptionTypes", "messageConverters"} {
			if !strings.Contains(string(src), `"`+field+`"`) {
				t.Errorf("Witness.java no longer writes %q: update this test", field)
			}
			if _, ok := doc[field]; !ok {
				t.Errorf("boot-%s/cond/witness-mvc.json lacks %q: the reference is stale, re-record the cond profile", line, field)
			}
		}
	}
}
