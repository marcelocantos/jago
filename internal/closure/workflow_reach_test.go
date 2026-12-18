// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/rtgraph"
	"github.com/marcelocantos/jago/packs"
)

// hostReaders are runtime functions workflow code reaches that read
// their host without a mark, each with why that is no value of the
// program. The way out of TestWorkflowReachableCodeReadsNoHost is
// otherwise to mark the read with java.ProcessDefault.
var hostReaders = map[string]string{
	"rt/log.GetLogger":    "looks the logger up in the registry rt/log.global holds; the clock and output global also holds are read only by Logger.Log (a sink)",
	"rt/java.goroutineID": "the calling goroutine's id, parsed from runtime.Stack's first line: it identifies the logical thread, and no program value is computed from it",
	// Addresses and weak pointers: compared or used as keys, never
	// returned, so no value differs between processes.
	"rt/java.Same":                    "compares two values' addresses (reflect.Value.Pointer, and zerobase for empty slices) for identity; the addresses are not returned",
	"rt/java.ArraysDeepToString":      "keys the arrays it is already printing by address, to print a cycle as Java does; the addresses are not printed",
	"rt/java.monitorOf":               "keys an object's monitor by its address; the address is not returned",
	"rt/java.collectionsReverseOrder": "finds the comparator a reversed one reverses through a weak pointer to the live closure it is given, so the answer does not depend on what the collector has freed",
	// Reflective calls the graph does not follow.
	"rt/java.As":        "calls a translated class's generated As_<Interface> view method, which returns the receiver as that interface",
	"rt/java.storeElem": "calls a translated class's generated As_<Interface> view method, which returns the receiver as that interface",
}

// TestWorkflowReachableCodeReadsNoHost: what workflow code can reach in
// the runtime reads nothing of its host unmarked. The roots are the Go
// of every model member the workflow profile permits (a JDK type's or a
// workflow framework's, not marked forbidden, not refused by the
// platform list or the Temporal refusals). From them every call,
// reference and runtime implementation of an interface method is
// followed (internal/rtgraph). A function reached that reads its host,
// through an object rtgraph.OutsidePackages does not call pure or a
// variable set from one, must call a mark itself; a member reaching a
// ProcessDefault is then forbidden by derivation.
func TestWorkflowReachableCodeReadsNoHost(t *testing.T) {
	m, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range m.Imports {
		paths = append(paths, p)
	}
	code, err := rtgraph.Load("../..", paths)
	if err != nil {
		t.Fatal(err)
	}
	g := code.Graph()
	var unclassified []string
	for o := range g.Unclassified {
		unclassified = append(unclassified, o)
	}
	sort.Strings(unclassified)
	for _, o := range unclassified {
		t.Errorf("the runtime uses %s, whose package rtgraph.OutsidePackages does not classify", o)
	}
	hostVar := g.HostVars()
	reached := map[string]string{} // function to a root member reaching it
	var queue []string
	roots := 0
	for tname, ty := range m.Types {
		if fw := cat.FrameworkOf(tname); (fw != "" && !workflowFrameworks[fw]) || ty.Workflow == "forbidden" {
			continue
		}
		for mname, mm := range ty.Members {
			name, desc, _ := strings.Cut(mname, "(")
			if desc != "" {
				desc = "(" + desc
			}
			if mm.Workflow == "forbidden" || workflowPlatform(tname, name, desc) != "" || workflowTemporalRefusal(tname, name) != "" {
				continue
			}
			roots++
			for _, fn := range m.MemberGo(ty, mname, mm) {
				if _, ok := reached[fn]; !ok {
					reached[fn] = tname + "." + mname
					queue = append(queue, fn)
				}
			}
		}
	}
	if roots < 100 {
		t.Fatalf("%d model members are open to workflow code: the roots are wrong", roots)
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if _, sink := rtgraph.Sinks[k]; sink || g.Vars[k] || len(g.Marks[k]) > 0 {
			continue // output only; read where used; or marked
		}
		if pkg, _, _ := strings.Cut(k, "."); !rtgraph.WorkflowPackages[pkg] {
			t.Errorf("%s is outside rtgraph.WorkflowPackages, and workflow code reaches it from %s: values of its package can reach workflow code", k, reached[k])
		}
		reads := append([]string{}, g.Host[k]...)
		for c := range g.Edges[k] {
			if hostVar[c] {
				reads = append(reads, c)
			}
		}
		if _, ok := hostReaders[k]; len(reads) > 0 && !ok {
			sort.Strings(reads)
			t.Errorf("%s reads %s, and workflow code reaches it from %s: mark it with java.ProcessDefault", k, strings.Join(reads, ", "), reached[k])
		}
		for _, edges := range []map[string]map[string]bool{g.Edges, g.Dynamic} {
			for c := range edges[k] {
				if _, ok := reached[c]; !ok {
					reached[c] = reached[k]
					queue = append(queue, c)
				}
			}
		}
	}
	for k := range hostReaders {
		if _, ok := reached[k]; !ok {
			t.Errorf("hostReaders lists %s, which workflow code does not reach: remove it", k)
		}
	}
	t.Logf("%d model members open to workflow code reach %d runtime functions", roots, len(reached))
}
