// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// An activity converts when its task queue moves to Go whole (🎯T40):
// its closure converts, the starter's registration of it is decided
// (namespace, queue, an activity bean the scan owns), its payloads are
// in the slice, and every other type registered on its queue converts
// too. A queue shared with a workflow that stays on Java (one the
// determinism profile refuses, 🎯T39) keeps the activity on Java, named
// at the activity. The JVM side of
// the converted activity is rt/temporal's TestActivityFromGoMatchesJVM.
func TestTryTemporalActivityQueue(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	const props = "spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=example.work\n"
	server := []string{"--spring.temporal.connection.target=127.0.0.1:7233"}
	ownQueue := func(s map[string]string) {
		s["example/work/TasksImpl.java"] = strings.Replace(s["example/work/TasksImpl.java"], `taskQueues="fixture"`, `taskQueues="fixture-activities"`, 1)
		s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], `.setStartToCloseTimeout(`, `.setTaskQueue("fixture-activities").setStartToCloseTimeout(`, 1)
	}
	cases := []struct {
		name      string
		edit      func(map[string]string)
		component bool
		want      []string // blocker name prefixes, in order; none: converts
		verdict   string
	}{
		{name: "its own queue converts", edit: ownQueue, component: true, verdict: verdictConvertible},
		{name: "a queue shared with a workflow on Java", component: true, verdict: verdictBlocked,
			edit: func(s map[string]string) {
				// The workflow reads the wall clock, so the determinism
				// profile keeps it on Java (🎯T39), and its queue with it.
				s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], ".greet(value)", ".greet(value + java.time.Instant.now())", 1)
			},
			want: []string{"task queue fixture: temporal workflow PublicFlow stays on Java"}},
		{name: "two activities, one blocked", component: true, verdict: verdictBlocked,
			edit: func(s map[string]string) {
				ownQueue(s)
				s["example/work/Other.java"] = `package example.work;
@io.temporal.activity.ActivityInterface public interface Other { String other(String v); }`
				s["example/work/OtherImpl.java"] = `package example.work;
@org.springframework.stereotype.Component @io.temporal.spring.boot.ActivityImpl(taskQueues="fixture-activities")
public class OtherImpl implements Other {
  public String other(String v) { return io.temporal.activity.Activity.getExecutionContext().getInfo().getActivityId(); }
}`
			},
			want: []string{"task queue fixture-activities: temporal activity Other stays on Java"}},
		{name: "a payload outside the slice", component: true, verdict: verdictBlocked,
			edit: func(s map[string]string) {
				ownQueue(s)
				s["example/work/Tasks.java"] = strings.Replace(s["example/work/Tasks.java"], "String greet(String value);", "String greet(int value);", 1)
				s["example/work/TasksImpl.java"] = strings.Replace(s["example/work/TasksImpl.java"], "public String greet(String value)", "public String greet(int value)", 1)
				s["example/work/FlowImpl.java"] = strings.Replace(s["example/work/FlowImpl.java"], ".greet(value)", ".greet(value.length())", 1)
			},
			want: []string{"Temporal payload of type I in example.work.Tasks.greet"}},
		{name: "an activity that is not a bean", edit: ownQueue, component: false, verdict: verdictUnconfirmed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := temporalSources("", `"fixture"`, tc.component)
			if tc.edit != nil {
				tc.edit(sources)
			}
			jar := fixture.jar(t, "example.App", sources, temporalConfig(props), libs)
			rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: server}})
			var act *operationView
			for i := range rep.Operations {
				if rep.Operations[i].Name == "temporal activity PublicGreeting" {
					act = &rep.Operations[i]
				}
			}
			if act == nil {
				t.Fatalf("no activity:\n%s", renderTry(rep))
			}
			var names []string
			for _, b := range act.Blockers {
				names = append(names, b.Name)
			}
			if act.Verdict != tc.verdict || len(names) != len(tc.want) {
				t.Fatalf("want %s with %q, got %s with %q\n%s", tc.verdict, tc.want, act.Verdict, names, renderTry(rep))
			}
			for i, w := range tc.want {
				if !strings.HasPrefix(names[i], w) {
					t.Errorf("blocker %d: want %q..., got %q", i, w, names[i])
				}
			}
		})
	}
}
