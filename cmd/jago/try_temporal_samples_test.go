// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// The Temporal Java SDK's samples (testdata/temporal-samples, 🎯T41):
// each workflow feature jago does not model is refused by name at its
// place, with the reason: signal, query and update handlers and update
// validators at the handler; child workflows, Async and Promise, search
// attributes, Workflow.await, timers and local activities at the call.
// Each sample is its own jar (two define a GreetingWorkflow type), on
// the public 1.38.0 starter.
func TestTryTemporalSamples(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	const root = "testdata/temporal-samples"
	server := []string{"--spring.temporal.connection.target=127.0.0.1:7233"}
	const props = "spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=io.temporal.samples\n"
	sources := func(dir string) map[string]string {
		out := map[string]string{
			"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {}",
		}
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".java") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			out[filepath.ToSlash(rel)] = string(data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	hello := func(file string) func() map[string]string {
		return func() map[string]string {
			s := sources("io/temporal/samples/hello")
			for k := range s {
				if strings.HasPrefix(k, "io/") && !strings.HasSuffix(k, "/"+file) {
					delete(s, k)
				}
			}
			return s
		}
	}
	cases := []struct {
		name     string
		sources  func() map[string]string
		workflow string
		want     []string // each matches some blocker's name: its parts around "…" in order
	}{
		{name: "springboot update", sources: func() map[string]string { return sources("io/temporal/samples/springboot/update") },
			workflow: "PurchaseWorkflow", want: []string{
				"@UpdateMethod io/temporal/samples/springboot/update/PurchaseWorkflow.makePurchase(",
				"@UpdateValidatorMethod io/temporal/samples/springboot/update/PurchaseWorkflow.makePurchaseValidator(",
				"@SignalMethod io/temporal/samples/springboot/update/PurchaseWorkflow.exit()V: signal handlers are not modelled",
				"io/temporal/workflow/Workflow.await(Ljava/util/function/Supplier;)V in workflow code: Workflow.await waits",
				"io/temporal/workflow/Workflow.newLocalActivityStub(…: local activities are not modelled",
			}},
		{name: "springboot kafka", sources: func() map[string]string { return sources("io/temporal/samples/springboot/kafka") },
			workflow: "MessageWorkflow", want: []string{
				"@SignalMethod io/temporal/samples/springboot/kafka/MessageWorkflow.update(Ljava/lang/String;)V",
				"io/temporal/workflow/Workflow.await(…: Workflow.await waits",
			}},
		{name: "query", sources: hello("HelloQuery.java"), workflow: "GreetingWorkflow", want: []string{
			"@QueryMethod io/temporal/samples/hello/HelloQuery$GreetingWorkflow.queryGreeting()Ljava/lang/String;: query handlers are not modelled",
			"io/temporal/workflow/Workflow.sleep(Ljava/time/Duration;)V in workflow code: timers are not modelled",
		}},
		{name: "child workflow", sources: hello("HelloChild.java"), workflow: "GreetingWorkflow", want: []string{
			"io/temporal/workflow/Workflow.newChildWorkflowStub(…: child workflows are not modelled",
			"io/temporal/workflow/Async.function(…: Async and Promise are not modelled",
		}},
		{name: "Async and Promise", sources: hello("HelloAsync.java"), workflow: "GreetingWorkflow", want: []string{
			"io/temporal/workflow/Async.function(…: Async and Promise are not modelled",
			"io/temporal/workflow/Promise.…: Async and Promise are not modelled",
		}},
		{name: "search attributes", sources: hello("HelloTypedSearchAttributes.java"), workflow: "GreetingWorkflow", want: []string{
			"io/temporal/workflow/Workflow.upsertTypedSearchAttributes(…: search attributes are not modelled",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jar := fixture.jar(t, "example.App", tc.sources(), temporalConfig(props), libs)
			rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: server}})
			var wf *operationView
			for i := range rep.Operations {
				if rep.Operations[i].Name == "temporal workflow "+tc.workflow {
					wf = &rep.Operations[i]
				}
			}
			if wf == nil {
				t.Fatalf("no workflow %s:\n%s", tc.workflow, renderTry(rep))
			}
			var names []string
			for _, b := range wf.Blockers {
				names = append(names, b.Name)
			}
			if wf.Verdict != verdictBlocked {
				t.Errorf("want %s, got %s (facts %+v)\n%s", verdictBlocked, wf.Verdict, wf.Temporal, renderTry(rep))
			}
			for _, w := range tc.want {
				found := 0
				for _, n := range names {
					if containsInOrder(n, strings.Split(w, "…")) {
						found++
					}
				}
				// A handler is refused once, where its annotation is
				// written; a call, at each place it is made.
				if found == 0 || strings.HasPrefix(w, "@") && found != 1 {
					t.Errorf("%d blockers naming %q among:\n%s", found, w, strings.Join(names, "\n"))
				}
			}
		})
	}
}

// containsInOrder reports whether s holds each part, in order.
func containsInOrder(s string, parts []string) bool {
	for _, p := range parts {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return true
}
