// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// A call on a @WorkflowInterface or @ActivityInterface stub goes to the
// Temporal server, and a worker runs the implementation as its own
// operation (docs/design/temporal.md: the task queue is the cut). The
// caller's closure therefore holds the stub and the client, not the
// implementation: GET /start does not inherit the workflow's and the
// activity's blockers, and the workflow does not inherit the
// activity's. A call on an implementation the caller allocated itself
// is an ordinary local call and keeps the implementation in the closure.
// A call on such an interface whose receiver jago does not trace, to a
// stub factory or to an allocation, may be either (a stub held in a
// field or passed in, or a bean): it is refused by name. Every converted
// stub call names the failure-type limit: Go throws RuntimeException
// where Java throws WorkflowFailedException and its kin.
// The JVM witness is the same public fixture as
// TestTryTemporalInventoryAgainstJVM: GET /start answers through the
// server and the worker.
func TestTryTemporalStubCallIsRemoteAgainstJVM(t *testing.T) {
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
import example.work.*;
import io.temporal.client.*;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  private final WorkflowClient client;
  private final Flow held;
  public Api(WorkflowClient client) {
    this.client = client;
    this.held = client.newWorkflowStub(Flow.class, WorkflowOptions.newBuilder()
        .setTaskQueue("fixture").setWorkflowId("held-flow").build());
  }
  @GetMapping("/start") public String start() {
    var flow = client.newWorkflowStub(Flow.class, WorkflowOptions.newBuilder()
        .setTaskQueue("fixture").setWorkflowId("fixture-flow").build());
    return flow.run("sample");
  }
  @GetMapping("/held") public String held() { return held.run("held"); }
  @GetMapping("/passed") public String passed() {
    return call(client.newWorkflowStub(Flow.class, WorkflowOptions.newBuilder()
        .setTaskQueue("fixture").setWorkflowId("passed-flow").build()));
  }
  private String call(Flow flow) { return flow.run("passed"); }
  @GetMapping("/local") public String local() {
    Flow flow = new FlowImpl();
    return flow.run("local");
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
    // Refused by name (internal/closure/workflow.go): the marker of
    // the workflow's own code in a closure. sleep converts (🎯T46).
    Workflow.randomUUID();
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
	blockers := map[string]map[string]bool{}
	notes := map[string][]string{}
	for _, op := range rep.Operations {
		notes[op.Name] = op.ScopeNotes
		names := map[string]bool{}
		if op.First != nil {
			names[op.First.Name] = true
		}
		for _, b := range op.Blockers {
			names[b.Name] = true
		}
		blockers[op.Name] = names
	}
	start, local, flow := blockers["GET /start"], blockers["GET /local"], blockers["temporal workflow PublicFlow"]
	if start == nil || local == nil || flow == nil {
		t.Fatalf("missing operations: %v", blockers)
	}
	// What the caller itself uses is modelled (🎯T38), so GET /start's
	// only blocker is the configuration: this run gives no reference
	// arguments, and without connection.target the starter registers no
	// client.
	if len(start) != 1 || !start[slice.NoTarget] {
		t.Errorf("GET /start: want only %q, got %v", slice.NoTarget, start)
	}
	// The workflow's and the activity's own code is not GET /start's.
	for _, impl := range []string{"io/temporal/workflow/Workflow", "io/temporal/activity/ActivityOptions",
		"io/temporal/spring/boot/WorkflowImpl", "io/temporal/spring/boot/ActivityImpl"} {
		if start[impl] {
			t.Errorf("GET /start inherited %s from the workflow or activity the server runs: %v", impl, start)
		}
	}
	if flow["io/temporal/spring/boot/ActivityImpl"] {
		t.Errorf("the workflow inherited the activity implementation's blockers: %v", flow)
	}
	marks := func(names map[string]bool) bool {
		for n := range names {
			if strings.Contains(n, "io/temporal/workflow/Workflow.randomUUID") {
				return true
			}
		}
		return false
	}
	if marks(start) {
		t.Errorf("GET /start inherited the workflow's Workflow.randomUUID: %v", start)
	}
	if !marks(flow) {
		t.Errorf("the workflow lost its own blocker io/temporal/workflow/Workflow.randomUUID: %v", flow)
	}
	// A locally allocated implementation is a local call.
	if !marks(local) {
		t.Errorf("GET /local calls the implementation it allocated, but its closure lost it: %v", local)
	}
	// A stub held in a field, or passed in, is not traced: refused.
	untraced := func(names map[string]bool) bool {
		for n := range names {
			if strings.Contains(n, "example/work/Flow.run") && strings.Contains(n, "not traced") {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"GET /held", "GET /passed"} {
		if !untraced(blockers[name]) {
			t.Errorf("%s calls a stub jago does not trace, but it is not refused by name: %v", name, blockers[name])
		}
	}
	if untraced(start) || untraced(local) {
		t.Errorf("a traced stub or a local allocation was refused as untraced: start %v, local %v", start, local)
	}
	// The failure-type limit is named on the converted stub call.
	var named bool
	for _, n := range notes["GET /start"] {
		named = named || strings.Contains(n, "example/work/Flow.run") && strings.Contains(n, "WorkflowFailedException")
	}
	if !named {
		t.Errorf("GET /start does not name the failure-type limit of its stub call: %q", notes["GET /start"])
	}
}
