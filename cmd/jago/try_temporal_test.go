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
	classpathFile := os.Getenv("JAGO_TEMPORAL_FIXTURE_CLASSPATH")
	if classpathFile == "" {
		t.Skip("set JAGO_TEMPORAL_FIXTURE_CLASSPATH to the Temporal 1.38.0 starter and testing classpath file")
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
		if strings.HasPrefix(name, "temporal-") {
			libs["BOOT-INF/lib/"+name] = jar
		}
	}
	if len(libs) == 0 {
		t.Fatal("fixture classpath has no Temporal artifacts")
	}
	main := strings.Replace(bootDumpMain, `"--server.port=0",`, `
        "--server.port=0", "--spring.temporal.test-server.enabled=true",
        "--spring.temporal.workers-auto-discovery.packages=example.work",
        "--spring.temporal.connection.target=local",`, 1)
	main = strings.Replace(main, `System.out.println("MAP done");`, `
      var client = ctx.getBean(io.temporal.client.WorkflowClient.class);
      var flow = client.newWorkflowStub(example.work.Flow.class, io.temporal.client.WorkflowOptions.newBuilder()
          .setTaskQueue("fixture").setWorkflowId("fixture-flow").build());
      System.out.println("TEMPORAL=" + flow.run("sample"));
`, 1)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + main + "}",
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
	if err != nil || !strings.Contains(jvm, "TEMPORAL=hello sample") {
		t.Fatalf("Temporal starter did not run the workflow and activity on its in-process service: %v\n%s", err, jvm)
	}
	rep, _ := assess(tryOptions{Path: jar})
	t.Log("\n" + renderTry(rep))
	want := map[string]string{"temporal workflow PublicFlow": "workflow", "temporal activity PublicGreeting": "activity"}
	for _, op := range rep.Operations {
		if kind := want[op.Name]; kind != "" {
			if op.Kind != kind || op.Verdict != verdictUnconfirmed {
				t.Errorf("want an unconfirmed %s candidate, got %+v", kind, op)
			}
			delete(want, op.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing Temporal candidates: %v", want)
	}
}
