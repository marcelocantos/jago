// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package packs

import (
	"slices"
	"testing"

	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// The WorkflowOptions.Builder members the model lists are exactly the
// setters rt/temporal/slice states, so the model never admits a setter
// whose effect on the start request is not recorded.
func TestTemporalModelIsTheSlice(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for k := range m.Types["io/temporal/client/WorkflowOptions$Builder"].Members {
		got = append(got, k)
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(slice.WorkflowOptionsSetters))
	if !slices.Equal(got, want) {
		t.Errorf("model WorkflowOptions$Builder members\n got %v\nwant %v", got, want)
	}
}
