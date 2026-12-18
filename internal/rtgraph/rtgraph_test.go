// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rtgraph

import (
	"slices"
	"strings"
	"testing"
)

// TestClassification reads testdata/probe, whose functions each read
// one thing of the host or nothing, and checks what Graph says each
// reads: the closed classification of OutsidePackages, a package
// variable by its initialiser, time.Unix converted or not, an
// unclassified package, and an interface call's implementations.
func TestClassification(t *testing.T) {
	const probe = "internal/rtgraph/testdata/probe."
	// testdata is outside the workflow packages, so Dynamic is not
	// followed for it; the interface case is checked through implementations.
	saved := WorkflowPackages
	WorkflowPackages = map[string]bool{"internal/rtgraph/testdata/probe": true}
	defer func() { WorkflowPackages = saved }()
	code, err := Load("../..", []string{"internal/rtgraph/testdata/probe"})
	if err != nil {
		t.Fatal(err)
	}
	g := code.Graph()
	reads := map[string]string{
		"Home":         probe + "home",
		"WithTimeout":  "context.WithTimeout",
		"WithDeadline": "context.WithDeadline",
		"PoolGet":      "sync.Pool.Get",
		"Pointer":      "reflect.Value.Pointer",
		"WeakValue":    "weak.Pointer.Value",
		"Getwd":        "os.Getwd",
		"NumCPU":       "runtime.NumCPU",
		"Unix":         "time.Unix (a time in the local zone)",
		"Local":        "time.Time.Local",
	}
	for fn, want := range reads {
		if got := g.Host[probe+fn]; !slices.Contains(got, want) && !(fn == "Home" && g.Edges[probe+fn][want]) {
			t.Errorf("%s reads %v, want %s", fn, got, want)
		}
	}
	if got := g.Host[probe+"home"]; !slices.Contains(got, "os.Getenv") {
		t.Errorf("the variable home reads %v, want os.Getenv", got)
	}
	for _, fn := range []string{"UnixUTC", "Pure", "Dynamic"} {
		if got := g.Host[probe+fn]; len(got) > 0 {
			t.Errorf("%s reads %v, want nothing", fn, got)
		}
	}
	if got := g.Host[probe+"hostReader.read"]; !slices.Contains(got, "os.Hostname") {
		t.Errorf("hostReader.read reads %v, want os.Hostname", got)
	}
	if !g.Dynamic[probe+"Dynamic"][probe+"hostReader.read"] {
		t.Errorf("Dynamic's interface call does not reach hostReader.read: %v", g.Dynamic[probe+"Dynamic"])
	}
	var unclassified []string
	for o := range g.Unclassified {
		unclassified = append(unclassified, o)
	}
	if len(unclassified) != 1 || !strings.HasPrefix(unclassified[0], "text/tabwriter.") {
		t.Errorf("unclassified %v, want text/tabwriter only", unclassified)
	}
}
