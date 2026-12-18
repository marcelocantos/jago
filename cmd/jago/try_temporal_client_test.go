// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// GET /start converts as a client operation when the reference
// configuration names a server (🎯T38), and each thing rt/temporal does
// not model is refused by name at its place (rt/temporal/slice is the
// one statement of the slice): an unmodelled WorkflowOptions setter, an
// application bean that customises the client, a payload type with no
// recorded fixture, a stub call that is not the @WorkflowMethod, and
// each spring.temporal key outside the slice. The JVM witness for the
// fixture itself is TestTryTemporalInventoryAgainstJVM and rt/temporal's
// TestStartFromGoMatchesJVM.
func TestTryTemporalClientSlice(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	const props = "spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=example.work\n"
	server := []string{"--spring.temporal.connection.target=127.0.0.1:7233"}
	cases := []struct {
		name    string
		edit    func(map[string]string)
		args    []string
		environ []string
		want    []string // blocker name prefixes of GET /start, in order; none: would convert
	}{
		{name: "a server target converts", args: server},
		{name: "relaxed spellings of the slice's keys", args: []string{"--spring.temporal.connection.target=127.0.0.1:7233", "--spring.temporal.testServer.enabled=false", "--spring.temporal.connection.enableHttps=false"}},
		{name: "worker keys do not concern the client", args: append([]string{"--spring.temporal.workers-auto-discovery.register-activity-beans=true"}, server...),
			want: nil},
		{name: "no target: the starter registers no client", args: nil,
			want: []string{"spring.temporal.connection.target is not set"}},
		{name: "in-process service", args: []string{"--spring.temporal.connection.target=Local"},
			want: []string{"spring.temporal.connection.target=Local "}},
		{name: "target from the environment", environ: []string{"SPRING_TEMPORAL_CONNECTION_TARGET=local"},
			want: []string{"spring.temporal.connection.target=local "}},
		{name: "TLS", args: append([]string{"--spring.temporal.connection.enable-https=true"}, server...),
			want: []string{"spring.temporal.connection.enable-https=true "}},
		{name: "API key", args: append([]string{"--spring.temporal.connection.api-key=k"}, server...),
			want: []string{"spring.temporal.connection.api-key "}},
		{name: "an unmodelled WorkflowOptions setter", args: server,
			edit: func(s map[string]string) {
				s["example/Api.java"] = strings.Replace(s["example/Api.java"], `.setTaskQueue("fixture")`, `.setTaskQueue("fixture").setWorkflowRunTimeout(java.time.Duration.ofSeconds(9))`, 1)
			},
			want: []string{"io/temporal/client/WorkflowOptions$Builder.setWorkflowRunTimeout"}},
		{name: "an application DataConverter bean", args: server,
			edit: func(s map[string]string) {
				s["example/Converter.java"] = `package example;
@org.springframework.context.annotation.Configuration public class Converter {
  @org.springframework.context.annotation.Bean public io.temporal.common.converter.DataConverter converter() {
    return io.temporal.common.converter.DefaultDataConverter.newDefaultInstance();
  }
}`
			},
			// The bean method's own code is cross-cutting (only the
			// framework consumes its product): its types are named too.
			want: []string{"io/temporal/common/converter/DataConverter", "io/temporal/common/converter/DefaultDataConverter",
				"application bean example.Converter.converter returns a io.temporal.common.converter.DataConverter"}},
		{name: "a payload with no recorded fixture", args: server,
			edit: func(s map[string]string) {
				s["example/work/Flow.java"] = strings.Replace(s["example/work/Flow.java"], "String run(String value);", "String run(String value);\n  @SignalMethod void poke(int n);", 1)
				s["example/work/Flow.java"] = strings.Replace(s["example/work/Flow.java"], `@WorkflowMethod(name="PublicFlow") String run(String value);`, `@WorkflowMethod(name="PublicFlow") String run(String value, int n);`, 1)
				s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], "public String run(String value) {", "public void poke(int n) {}\n  public String run(String value, int n) {", 1)
				s["example/Api.java"] = strings.Replace(s["example/Api.java"], `flow.run("sample")`, `flow.run("sample", 1)`, 1)
			},
			want: []string{"Temporal payload of type I in example.work.Flow.run"}},
		{name: "a signal on a stub", args: server,
			edit: func(s map[string]string) {
				s["example/work/Flow.java"] = strings.Replace(s["example/work/Flow.java"], "String run(String value);", "String run(String value);\n  @SignalMethod void poke(String n);", 1)
				s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], "public String run(String value) {", "public void poke(String n) {}\n  public String run(String value) {", 1)
				s["example/Api.java"] = strings.Replace(s["example/Api.java"], `return flow.run("sample");`, `flow.poke("x");
    return flow.run("sample");`, 1)
			},
			want: []string{"call of example.work.Flow.poke on a workflow stub", "Temporal payload of type V in example.work.Flow.poke", "io/temporal/workflow/SignalMethod"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := temporalSources("", `"fixture"`, true)
			if tc.edit != nil {
				tc.edit(sources)
			}
			jar := fixture.jar(t, "example.App", sources, temporalConfig(props), libs)
			rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: tc.args, Environ: tc.environ}})
			var start *operationView
			for i := range rep.Operations {
				if rep.Operations[i].Name == "GET /start" {
					start = &rep.Operations[i]
				}
			}
			if start == nil {
				t.Fatalf("no GET /start:\n%s", renderTry(rep))
			}
			var names []string
			for _, b := range start.Blockers {
				names = append(names, b.Name)
			}
			if len(tc.want) == 0 {
				if start.Verdict != verdictConvertible || len(names) != 0 {
					t.Fatalf("want GET /start to convert, got %s with %q", start.Verdict, names)
				}
				return
			}
			if start.Verdict != verdictBlocked || len(names) != len(tc.want) {
				t.Fatalf("want GET /start blocked by %q, got %s with %q", tc.want, start.Verdict, names)
			}
			for i, w := range tc.want {
				if !strings.HasPrefix(names[i], w) {
					t.Errorf("blocker %d: want %q..., got %q", i, w, names[i])
				}
			}
		})
	}
}
