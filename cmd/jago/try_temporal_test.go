// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// The public Temporal 1.38.0 starter and temporal-testing artifact run
// a real workflow and activity over the SDK's in-process test service.
func TestTryTemporalInventoryAgainstJVM(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	main := strings.Replace(bootDumpMain, `"--server.port=0",`, `
        "--server.port=0", "--spring.temporal.test-server.enabled=true",
        "--spring.temporal.connection.target=local",`, 1)
	main = strings.Replace(main, `System.out.println("MAP done");`, `
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var request = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "/start")).build();
      var response = java.net.http.HttpClient.newHttpClient().send(request, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("TEMPORAL=" + response.statusCode() + " " + response.body());
`, 1)
	jar := fixture.jar(t, "example.App", temporalSources(main, `"fixture"`, true), temporalConfig(
		"spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=example.work\n"), libs)
	jvm, err := fixture.boot(t, jar, "example.App", nil)
	if err != nil || !strings.Contains(jvm, "TEMPORAL=200 hello sample") {
		t.Fatalf("Temporal starter did not run the workflow and activity on its in-process service: %v\n%s", err, jvm)
	}
	// The reference configuration is what the JVM above was started with.
	rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: []string{
		"--server.port=0", "--spring.temporal.test-server.enabled=true", "--spring.temporal.connection.target=local"}}})
	t.Log("\n" + renderTry(rep))
	want := map[string]string{
		"GET /start": "http", "temporal workflow PublicFlow": "workflow",
		"temporal activity PublicGreeting": "activity",
	}
	for _, op := range rep.Operations {
		if kind := want[op.Name]; kind != "" {
			// GET /start's code converts (🎯T38), but this JVM ran the
			// starter's in-process service: connection.target=local and
			// test-server.enabled=true are refused by name, as values of
			// the constrained region the Go binary has no counterpart for.
			// The activity shares its queue with the workflow, which
			// stays on Java (🎯T39), so the queue's worker stays whole on
			// Java and the activity is blocked, named (🎯T40).
			verdict := verdictUnconfirmed
			if kind == "http" || kind == "activity" {
				verdict = verdictBlocked
			}
			if op.Kind != kind || op.Verdict != verdict {
				t.Errorf("want a %s %s candidate, got %+v", verdict, kind, op)
			}
			if kind == "http" {
				var names []string
				for _, b := range op.Blockers {
					names = append(names, b.Name)
				}
				if len(names) != 2 || !strings.HasPrefix(names[0], "spring.temporal.connection.target=local ") ||
					!strings.HasPrefix(names[1], "spring.temporal.test-server.enabled=true ") {
					t.Errorf("want GET /start refused on connection.target=local and test-server.enabled=true only, got %q", names)
				}
			}
			delete(want, op.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing Temporal candidates: %v", want)
	}
	var runtime int
	for _, u := range rep.Unknowns {
		if strings.Contains(u.Detail, "runtime evidence") {
			runtime++
		}
	}
	t.Logf("runtime-evidence unknowns on the public fixture: %d (before this change: one per declaration, 2)", runtime)
	// The queue, namespace and worker package are literal here, so the
	// declarations carry no runtime-evidence unknown.
	for _, name := range []string{"temporal workflow PublicFlow", "temporal activity PublicGreeting"} {
		if got := temporalUnknowns(rep, name); len(got) != 0 {
			t.Errorf("%s: literal namespace, task queue and worker package still unknown: %+v", name, got)
		}
	}
	wantFacts := map[string]spring.TemporalFacts{
		"temporal workflow PublicFlow":     {Namespace: "default", TaskQueues: []string{"fixture"}, Packages: []string{"example.work"}},
		"temporal activity PublicGreeting": {Namespace: "default", TaskQueues: []string{"fixture"}, RegistersActivityBeans: true},
	}
	for _, op := range rep.Operations {
		if want, ok := wantFacts[op.Name]; ok && !reflect.DeepEqual(op.Temporal, &want) {
			t.Errorf("%s: want decided facts %+v, got %+v", op.Name, want, op.Temporal)
		}
	}
}

func temporalUnknowns(rep *tryReport, name string) []unknownView {
	var out []unknownView
	for _, u := range rep.Unknowns {
		if u.Name == name {
			out = append(out, u)
		}
	}
	return out
}

type temporalWant struct {
	namespace     string
	queues, pkgs  []string
	activityBeans bool
	unresolved    []string // fact names; the rest are decided to the values above
}

// Spring properties are decided only against a reference configuration
// that rt/config.Load resolved: the packaged literal alone decides
// nothing, and an override from the environment, the command line,
// SPRING_APPLICATION_JSON or a file outside the jar decides its own
// value. What is not decided is named.
func TestTryTemporalFactsAreDecidedAgainstTheReferenceConfiguration(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	const (
		namespace = "spring.temporal.namespace=default\n"
		packages  = "spring.temporal.workers-auto-discovery.packages=example.work\n"
		d         = "spring.temporal.workers-auto-discovery."
	)
	props := func(s ...string) map[string]string {
		return map[string]string{"application.properties": strings.Join(s, "")}
	}
	none := &spring.ReferenceConfig{}
	fixed := []string{"fixture"}
	pkgs := []string{"example.work"}
	flow := func(ns string) temporalWant { return temporalWant{namespace: ns, queues: fixed, pkgs: pkgs} }
	task := func(ns string) temporalWant { return temporalWant{namespace: ns, queues: fixed, activityBeans: true} }
	cases := []struct {
		name, queue string
		plain       bool // the activity is not a @Component
		files       map[string]string
		ref         *spring.ReferenceConfig
		refFiles    map[string]string // under the reference working directory
		wf, act     temporalWant
		quoted      string // the unknown quotes this packaged value
	}{
		{name: "packaged literals alone decide nothing", queue: `"fixture"`, files: props(namespace, packages), ref: nil,
			wf:     temporalWant{queues: fixed, unresolved: []string{"namespace", "worker package"}},
			act:    temporalWant{queues: fixed, unresolved: []string{"namespace", "worker package"}},
			quoted: `packaged value: "default"`},
		{name: "packaged literals under an empty reference", queue: `"fixture"`, files: props(namespace, packages), ref: none, wf: flow("default"), act: task("default")},
		{name: "indexed packages", queue: `"fixture"`, files: props(namespace, d+"packages[0]=example.work\n"), ref: none, wf: flow("default"), act: task("default")},
		{name: "yaml", queue: `"fixture"`, ref: none, wf: flow("default"), act: task("default"),
			files: map[string]string{"application.yml": "spring:\n  temporal:\n    namespace: default\n    workers-auto-discovery:\n      packages:\n        - example.work\n"}},
		{name: "environment variable replaces the namespace", queue: `"fixture"`, files: props(namespace, packages),
			ref: &spring.ReferenceConfig{Environ: []string{"SPRING_TEMPORAL_NAMESPACE=prod"}}, wf: flow("prod"), act: task("prod")},
		{name: "relaxed environment variable replaces the packages", queue: `"fixture"`, files: props(namespace, packages),
			ref: &spring.ReferenceConfig{Environ: []string{"SPRING_TEMPORAL_WORKERSAUTODISCOVERY_PACKAGES=other.pkg"}},
			wf:  temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}, act: task("default")},
		{name: "command line replaces the namespace", queue: `"fixture"`, files: props(namespace, packages),
			ref: &spring.ReferenceConfig{Args: []string{"--spring.temporal.namespace=cli"}}, wf: flow("cli"), act: task("cli")},
		{name: "SPRING_APPLICATION_JSON replaces the namespace", queue: `"fixture"`, files: props(namespace, packages),
			ref: &spring.ReferenceConfig{Environ: []string{`SPRING_APPLICATION_JSON={"spring":{"temporal":{"namespace":"json"}}}`}}, wf: flow("json"), act: task("json")},
		{name: "file outside the jar replaces the namespace", queue: `"fixture"`, files: props(namespace, packages), ref: none,
			refFiles: map[string]string{"config/application.properties": "spring.temporal.namespace=outside\n"}, wf: flow("outside"), act: task("outside")},
		{name: "config import resolved from the reference directory", queue: `"fixture"`, ref: none,
			files:    props("spring.config.import=optional:file:./extra.properties\n", packages),
			refFiles: map[string]string{"extra.properties": "spring.temporal.namespace=imported\n"}, wf: flow("imported"), act: task("imported")},
		{name: "config import that cannot load", queue: `"fixture"`, ref: none, files: props(namespace, packages, "spring.config.import=file:./missing.properties\n"),
			wf:  temporalWant{queues: fixed, unresolved: []string{"namespace", "worker package"}},
			act: temporalWant{queues: fixed, unresolved: []string{"namespace", "worker package"}}},
		{name: "active profile file replaces the namespace", queue: `"fixture"`, ref: &spring.ReferenceConfig{Args: []string{"--spring.profiles.active=prod"}},
			files: map[string]string{"application.properties": namespace + packages, "application-prod.properties": "spring.temporal.namespace=prod\n"}, wf: flow("prod"), act: task("prod")},
		{name: "inactive profile file changes nothing", queue: `"fixture"`, ref: none,
			files: map[string]string{"application.properties": namespace + packages, "application-prod.properties": "spring.temporal.namespace=prod\n"}, wf: flow("default"), act: task("default")},
		{name: "placeholder resolved by the reference", queue: `"fixture"`, files: props("spring.temporal.namespace=${NS}\n", packages),
			ref: &spring.ReferenceConfig{Environ: []string{"NS=resolved"}}, wf: flow("resolved"), act: task("resolved")},
		{name: "placeholder with no value", queue: `"fixture"`, files: props("spring.temporal.namespace=${NS}\n", packages), ref: none,
			wf: temporalWant{queues: fixed, pkgs: pkgs, unresolved: []string{"namespace"}}, act: temporalWant{queues: fixed, activityBeans: true, unresolved: []string{"namespace"}}},
		{name: "placeholder task queue", queue: `"${work.queue}"`, files: props(namespace, packages), ref: none,
			wf: temporalWant{namespace: "default", pkgs: pkgs, unresolved: []string{"task queue"}}, act: temporalWant{namespace: "default", activityBeans: true, unresolved: []string{"task queue"}}},
		{name: "default task queue", queue: `{}`, files: props(namespace, packages), ref: none,
			wf: temporalWant{namespace: "default", pkgs: pkgs, unresolved: []string{"task queue"}}, act: temporalWant{namespace: "default", activityBeans: true, unresolved: []string{"task queue"}}},
		{name: "namespace not set", queue: `"fixture"`, files: props(packages), ref: none,
			wf: temporalWant{queues: fixed, pkgs: pkgs, unresolved: []string{"namespace"}}, act: temporalWant{queues: fixed, activityBeans: true, unresolved: []string{"namespace"}}},
		{name: "no workflow package", queue: `"fixture"`, files: props(namespace), ref: none,
			wf: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}, act: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}},
		{name: "class outside the workflow package", queue: `"fixture"`, ref: none, files: props(namespace, d+"packages=other.pkg\n"),
			wf: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}, act: task("default")},
		{name: "packages beside workflow-packages", queue: `"fixture"`, ref: none, files: props(namespace, packages, d+"workflow-packages=example.work\n"),
			wf: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}, act: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}},
		{name: "packages beside enabled", queue: `"fixture"`, ref: none, files: props(namespace, packages, d+"enabled=true\n"),
			wf: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}, act: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}},
		{name: "workflow-packages alone", queue: `"fixture"`, ref: none, files: props(namespace, d+"workflow-packages=example.work\n"),
			wf: flow("default"), act: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}},
		{name: "workflow-packages with activity beans on", queue: `"fixture"`, ref: none, files: props(namespace, d+"workflow-packages=example.work\n", d+"register-activity-beans=true\n"),
			wf: flow("default"), act: task("default")},
		{name: "activity that is not a bean", queue: `"fixture"`, plain: true, ref: none, files: props(namespace, packages),
			wf: flow("default"), act: temporalWant{namespace: "default", queues: fixed, unresolved: []string{"worker package"}}},
		{name: "nothing literal", queue: `"${work.queue}"`, ref: none,
			wf: temporalWant{unresolved: []string{"namespace", "task queue", "worker package"}}, act: temporalWant{unresolved: []string{"namespace", "task queue", "worker package"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resources := map[string][]byte{}
			for name, data := range tc.files {
				resources["BOOT-INF/classes/"+name] = []byte(data)
			}
			ref := tc.ref
			if ref != nil && len(tc.refFiles) != 0 {
				dir := t.TempDir()
				for name, data := range tc.refFiles {
					if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				copied := *ref
				copied.Dir = dir
				ref = &copied
			}
			jar := fixture.jar(t, "example.App", temporalSources("", tc.queue, !tc.plain), resources, libs)
			rep, _ := assess(tryOptions{Path: jar, Reference: ref, NoReference: ref == nil})
			if tc.ref == nil {
				// One run-level statement, not one per declaration.
				gaps := configurationGaps(rep)
				if len(gaps) != 1 || !strings.Contains(gaps[0].Reason, "2 Temporal declarations depend on spring.temporal.namespace") {
					t.Errorf("want one run-level gap naming the Temporal properties, got %v", gaps)
				}
			}
			for name, want := range map[string]temporalWant{"temporal workflow PublicFlow": tc.wf, "temporal activity PublicGreeting": tc.act} {
				var got *spring.TemporalFacts
				for _, op := range rep.Operations {
					if op.Name == name {
						got = op.Temporal
					}
				}
				if got == nil {
					t.Fatalf("%s: no decided facts in the report", name)
				}
				var unresolved []string
				for _, gap := range got.Unresolved {
					unresolved = append(unresolved, gap.Fact)
				}
				if got.Namespace != want.namespace || !slices.Equal(got.TaskQueues, want.queues) || !slices.Equal(got.Packages, want.pkgs) ||
					got.RegistersActivityBeans != want.activityBeans || !slices.Equal(unresolved, want.unresolved) {
					t.Errorf("%s:\n got namespace=%q queues=%v packages=%v activityBeans=%v unresolved=%v\nwant namespace=%q queues=%v packages=%v activityBeans=%v unresolved=%v",
						name, got.Namespace, got.TaskQueues, got.Packages, got.RegistersActivityBeans, unresolved,
						want.namespace, want.queues, want.pkgs, want.activityBeans, want.unresolved)
				}
				unknowns := temporalUnknowns(rep, name)
				if len(want.unresolved) == 0 {
					if len(unknowns) != 0 {
						t.Errorf("%s: want no unknown, got %+v", name, unknowns)
					}
					continue
				}
				if len(unknowns) != 1 {
					t.Fatalf("%s: want one unknown naming %v, got %+v", name, want.unresolved, unknowns)
				}
				tail := strings.SplitN(unknowns[0].Detail, "Unresolved:", 2)
				if len(tail) != 2 {
					t.Fatalf("%s: unknown does not name the unresolved facts: %q", name, unknowns[0].Detail)
				}
				for _, fact := range []string{"namespace", "task queue", "worker package"} {
					if named := strings.Contains(tail[1], fact); named != slices.Contains(want.unresolved, fact) {
						t.Errorf("%s: %q named=%v in %q", name, fact, named, unknowns[0].Detail)
					}
				}
				if tc.quoted != "" && !strings.Contains(unknowns[0].Detail, tc.quoted) {
					t.Errorf("%s: want the unknown to quote %s, got %q", name, tc.quoted, unknowns[0].Detail)
				}
			}
		})
	}
}
func temporalConfig(properties string) map[string][]byte {
	return map[string][]byte{"BOOT-INF/classes/application.properties": []byte(properties)}
}

// temporalSources is the public fixture; queue is the Java expression
// written as taskQueues on @WorkflowImpl and @ActivityImpl.
func temporalSources(main, queue string, component bool) map[string]string {
	sources := map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + main + "}",
		"example/Api.java": `package example;
import example.work.Flow;
import io.temporal.client.*;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  private final WorkflowClient client;
  public Api(WorkflowClient client) { this.client = client; }
  @GetMapping("/start") public String start() {
    var flow = client.newWorkflowStub(Flow.class, WorkflowOptions.newBuilder()
        .setTaskQueue("fixture").setWorkflowId("fixture-flow").build());
    return flow.run("sample");
  }
}`,
		"example/work/Flow.java": `package example.work;
import io.temporal.workflow.*;
@WorkflowInterface public interface Flow {
  @WorkflowMethod(name="PublicFlow") String run(String value);
}`,
		"example/work/FlowImpl.java": `package example.work;
import io.temporal.activity.ActivityOptions;
import io.temporal.spring.boot.WorkflowImpl;
import io.temporal.workflow.Workflow;
import java.time.Duration;
@WorkflowImpl(taskQueues=QUEUE) public class FlowImpl implements Flow {
  public String run(String value) {
    return Workflow.newActivityStub(Tasks.class, ActivityOptions.newBuilder()
        .setStartToCloseTimeout(Duration.ofSeconds(5)).build()).greet(value);
  }
}`,
		"example/work/Tasks.java": `package example.work;
import io.temporal.activity.*;
@ActivityInterface public interface Tasks {
  @ActivityMethod(name="PublicGreeting") String greet(String value);
}`,
		"example/work/TasksImpl.java": `package example.work;
import org.springframework.stereotype.Component;
import io.temporal.spring.boot.ActivityImpl;
@Component @ActivityImpl(taskQueues=QUEUE) public class TasksImpl implements Tasks {
  public String greet(String value) { return "hello " + value; }
}`,
	}
	for name, source := range sources {
		source = strings.ReplaceAll(source, "taskQueues=QUEUE", "taskQueues="+queue)
		if !component {
			source = strings.ReplaceAll(source, "@Component @ActivityImpl", "@ActivityImpl")
		}
		sources[name] = source
	}
	return sources
}

func publicStarterFixture(t *testing.T, variable, prefix string) (springFixture, map[string]string) {
	t.Helper()
	classpathFile := os.Getenv(variable)
	if classpathFile == "" {
		// The gate (make test) builds the class paths and requires them:
		// there a missing one fails rather than passing unrun.
		if os.Getenv("JAGO_REQUIRE_STARTER_FIXTURES") != "" {
			t.Fatalf("%s is not set; make starter-classpaths resolves it (cmd/jago/testdata/try-starters)", variable)
		}
		t.Skipf("set %s to the public starter classpath file", variable)
	}
	data, err := os.ReadFile(classpathFile)
	if err != nil {
		t.Fatal(err)
	}
	fixture := newSpringFixture(t)
	libs := map[string]string{}
	for _, jar := range filepath.SplitList(strings.TrimSpace(string(data))) {
		if strings.Contains(filepath.ToSlash(jar), "/org/springframework/") {
			continue // use the fixture's Boot 4 and Framework runtime
		}
		fixture.cp += string(os.PathListSeparator) + jar
		name := filepath.Base(jar)
		if strings.HasPrefix(name, prefix) {
			libs["BOOT-INF/lib/"+name] = jar
		}
	}
	if len(libs) == 0 {
		t.Fatalf("fixture classpath has no %s artifacts", prefix)
	}
	return fixture, libs
}
