// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
	jar := fixture.jar(t, "example.App", temporalSources(main, `"fixture"`), temporalConfig(
		"spring.temporal.namespace=default\nspring.temporal.workers-auto-discovery.packages=example.work\n"), libs)
	jvm, err := fixture.boot(t, jar, "example.App", nil)
	if err != nil || !strings.Contains(jvm, "TEMPORAL=200 hello sample") {
		t.Fatalf("Temporal starter did not run the workflow and activity on its in-process service: %v\n%s", err, jvm)
	}
	rep, _ := assess(tryOptions{Path: jar})
	t.Log("\n" + renderTry(rep))
	want := map[string]string{
		"GET /start": "http", "temporal workflow PublicFlow": "workflow",
		"temporal activity PublicGreeting": "activity",
	}
	for _, op := range rep.Operations {
		if kind := want[op.Name]; kind != "" {
			if op.Kind != kind || op.Verdict != verdictUnconfirmed {
				t.Errorf("want an unconfirmed %s candidate, got %+v", kind, op)
			}
			if kind == "http" && (op.First == nil || op.First.Name != "io/temporal/client/WorkflowClient") {
				t.Errorf("want WorkflowClient as the first blocker, got %+v", op.First)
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

// Each of the three facts that is a placeholder, missing or outside the
// worker package stays an unknown, and the text names which one.
func TestTryTemporalUnresolvedFactsAreNamed(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	const (
		namespace = "spring.temporal.namespace=default\n"
		packages  = "spring.temporal.workers-auto-discovery.packages=example.work\n"
	)
	cases := []struct {
		name, queue string
		files       map[string]string // under BOOT-INF/classes/
		unresolved  []string
	}{
		{"all literal", `"fixture"`, map[string]string{"application.properties": namespace + packages}, nil},
		{"indexed packages", `"fixture"`, map[string]string{"application.properties": namespace + "spring.temporal.workers-auto-discovery.packages[0]=example.work\n"}, nil},
		{"yaml", `"fixture"`, map[string]string{"application.yml": "spring:\n  temporal:\n    namespace: default\n    workers-auto-discovery:\n      packages:\n        - example.work\n"}, nil},
		{"placeholder task queue", `"${work.queue}"`, map[string]string{"application.properties": namespace + packages}, []string{"task queue"}},
		{"default task queue", `{}`, map[string]string{"application.properties": namespace + packages}, []string{"task queue"}},
		{"namespace not set", `"fixture"`, map[string]string{"application.properties": packages}, []string{"namespace"}},
		{"placeholder namespace", `"fixture"`, map[string]string{"application.properties": "spring.temporal.namespace=${NS}\n" + packages}, []string{"namespace"}},
		{"worker package not set", `"fixture"`, map[string]string{"application.properties": namespace}, []string{"worker package"}},
		{"placeholder worker package", `"fixture"`, map[string]string{"application.properties": namespace + "spring.temporal.workers-auto-discovery.packages=${PKGS}\n"}, []string{"worker package"}},
		{"class outside the worker package", `"fixture"`, map[string]string{"application.properties": namespace + "spring.temporal.workers-auto-discovery.packages=other.pkg\n"}, []string{"worker package"}},
		{"nothing literal", `"${work.queue}"`, nil, []string{"namespace", "task queue", "worker package"}},
		{"a profile file also sets the namespace", `"fixture"`, map[string]string{
			"application.properties":      namespace + packages,
			"application-prod.properties": "spring.temporal.namespace=prod\n"}, []string{"namespace"}},
		{"a config import may override", `"fixture"`, map[string]string{
			"application.properties": namespace + packages + "spring.config.import=optional:file:./x.properties\n"}, []string{"namespace", "worker package"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resources := map[string][]byte{}
			for name, data := range tc.files {
				resources["BOOT-INF/classes/"+name] = []byte(data)
			}
			jar := fixture.jar(t, "example.App", temporalSources("", tc.queue), resources, libs)
			rep, _ := assess(tryOptions{Path: jar})
			for _, name := range []string{"temporal workflow PublicFlow", "temporal activity PublicGreeting"} {
				got := temporalUnknowns(rep, name)
				if len(tc.unresolved) == 0 {
					if len(got) != 0 {
						t.Errorf("%s: want no unknown, got %+v", name, got)
					}
					continue
				}
				if len(got) != 1 {
					t.Fatalf("%s: want one unknown naming %v, got %+v", name, tc.unresolved, got)
				}
				for _, fact := range []string{"namespace", "task queue", "worker package"} {
					named := strings.Contains(got[0].Detail, "Unresolved:") && strings.Contains(strings.SplitN(got[0].Detail, "Unresolved:", 2)[1], fact)
					if want := slices.Contains(tc.unresolved, fact); named != want {
						t.Errorf("%s: %q named=%v want %v in %q", name, fact, named, want, got[0].Detail)
					}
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
func temporalSources(main, queue string) map[string]string {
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
		sources[name] = strings.ReplaceAll(source, "taskQueues=QUEUE", "taskQueues="+queue)
	}
	return sources
}

func publicStarterFixture(t *testing.T, variable, prefix string) (springFixture, map[string]string) {
	t.Helper()
	classpathFile := os.Getenv(variable)
	if classpathFile == "" {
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
