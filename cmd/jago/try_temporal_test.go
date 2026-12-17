// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The public Temporal 1.38.0 starter and temporal-testing artifact run
// a real workflow and activity over the SDK's in-process test service.
func TestTryTemporalInventoryAgainstJVM(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	main := strings.Replace(bootDumpMain, `"--server.port=0",`, `
        "--server.port=0", "--spring.temporal.test-server.enabled=true",
        "--spring.temporal.workers-auto-discovery.packages=example.work",
        "--spring.temporal.connection.target=local",`, 1)
	main = strings.Replace(main, `System.out.println("MAP done");`, `
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var request = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "/start")).build();
      var response = java.net.http.HttpClient.newHttpClient().send(request, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("TEMPORAL=" + response.statusCode() + " " + response.body());
`, 1)
	jar := fixture.jar(t, "example.App", map[string]string{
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
@WorkflowImpl(taskQueues="fixture") public class FlowImpl implements Flow {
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
@Component @ActivityImpl(taskQueues="fixture") public class TasksImpl implements Tasks {
  public String greet(String value) { return "hello " + value; }
}`,
	}, nil, libs)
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
			// With the starter's providers admitted, GET /start is decided
			// by what its code uses: WorkflowClient has no model.
			verdict := verdictUnconfirmed
			if kind == "http" {
				verdict = verdictBlocked
			}
			if op.Kind != kind || op.Verdict != verdict {
				t.Errorf("want a %s %s candidate, got %+v", verdict, kind, op)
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
