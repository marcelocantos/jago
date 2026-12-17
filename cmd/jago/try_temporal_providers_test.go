// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// temporalWitnessSources is the public workflow and activity the
// Temporal 1.38 starter runs in TestTryTemporalInventoryAgainstJVM.
func temporalWitnessSources(main string) map[string]string {
	return map[string]string{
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
	}
}

var unsupportedProvider = regexp.MustCompile(`unsupported provider (\S+)`)

func unsupportedProviders(diagnostic string) map[string]string {
	named := map[string]string{}
	for _, m := range unsupportedProvider.FindAllStringSubmatch(diagnostic, -1) {
		provider := strings.TrimRight(m[1], ";,.)")
		named[provider] = m[0]
	}
	return named
}

// The starter's six providers decorate metrics, add tracing, open the
// service stubs, host the in-process test server and register the
// client and workers. None adds a route. Each is admitted because its
// code is proven route-neutral, so the analysis no longer stops at
// them, and what the application cannot yet do is named where it is
// used: every Temporal type its code touches is a blocker with its
// place, and the workflow and activity candidates stay unconfirmed.
func TestTryTemporalProvidersAgainstJVM(t *testing.T) {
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
	jar := fixture.jar(t, "example.App", temporalWitnessSources(main), nil, libs)
	jvm, err := fixture.boot(t, jar, "example.App", nil)
	if err != nil || !strings.Contains(jvm, "TEMPORAL=200 hello sample") {
		t.Fatalf("the JVM witness did not run the workflow and activity: %v\n%s", err, jvm)
	}
	rep, _ := assess(tryOptions{Path: jar})
	t.Log("\n" + renderTry(rep))
	for provider, line := range unsupportedProviders(rep.Diagnostic) {
		if strings.HasPrefix(provider, "io.temporal.") {
			t.Errorf("a route-neutral starter provider is still refused: %s", line)
		}
	}
	if rep.Status == "incomplete" {
		t.Errorf("status %s, diagnostic %s", rep.Status, rep.Diagnostic)
	}

	// What stays unmodeled is named, not hidden: GET /start is blocked
	// by exactly these Temporal types, each with its place, and the
	// first is the starter's client bean.
	wantBlocked := []string{
		"io/temporal/activity/ActivityInterface", "io/temporal/activity/ActivityMethod",
		"io/temporal/activity/ActivityOptions", "io/temporal/activity/ActivityOptions$Builder",
		"io/temporal/client/WorkflowClient", "io/temporal/client/WorkflowOptions",
		"io/temporal/client/WorkflowOptions$Builder", "io/temporal/spring/boot/ActivityImpl",
		"io/temporal/spring/boot/WorkflowImpl", "io/temporal/workflow/Workflow",
		"io/temporal/workflow/WorkflowInterface", "io/temporal/workflow/WorkflowMethod",
	}
	seen := map[string]bool{}
	for _, op := range rep.Operations {
		switch op.Name {
		case "GET /start":
			if op.Verdict != verdictBlocked || op.WouldConvert || op.First == nil || op.First.Name != "io/temporal/client/WorkflowClient" {
				t.Errorf("want GET /start refused with WorkflowClient first, got %+v", op)
			}
			var got []string
			for _, b := range op.Blockers {
				if b.Kind == "framework-type" && b.Class == "" || b.Plain == "" {
					t.Errorf("blocker without a place: %+v", b)
				}
				got = append(got, b.Name)
			}
			sort.Strings(got)
			if strings.Join(got, ",") != strings.Join(wantBlocked, ",") {
				t.Errorf("GET /start blockers\n got %v\nwant %v", got, wantBlocked)
			}
			seen[op.Name] = true
		case "temporal workflow PublicFlow", "temporal activity PublicGreeting":
			if op.Verdict != verdictUnconfirmed || op.WouldConvert {
				t.Errorf("the worker side was confirmed without a model: %+v", op)
			}
			seen[op.Name] = true
		}
	}
	if len(seen) != 3 {
		t.Fatalf("missing candidates, saw %v", seen)
	}
}

// The route proof is applied to Temporal's family provider by
// provider: a provider of the same family that registers a servlet
// filter is refused with the type named, and one the archive cannot
// load or account for is refused as before. The starter's own providers
// stay admitted beside them.
func TestTryTemporalProviderThatTouchesRoutesStaysRefused(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	extension := fixtureModule(t, fixture, "temporal-web-extension.jar", map[string]string{
		"io/temporal/extension/WebExtension.java": `package io.temporal.extension;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.context.annotation.Bean;
@AutoConfiguration public class WebExtension {
  @Bean jakarta.servlet.Filter temporalAudit() { return (req, res, chain) -> chain.doFilter(req, res); }
}`,
		"io/temporal/extension/Quiet.java": `package io.temporal.extension;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.context.annotation.Bean;
@AutoConfiguration public class Quiet {
  @Bean String temporalQuiet() { return "quiet"; }
}`,
	}, map[string]string{
		"META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": "io.temporal.extension.WebExtension\nio.temporal.extension.Quiet\n",
	})
	libs["BOOT-INF/lib/temporal-web-extension.jar"] = extension
	jar := fixture.jar(t, "example.App", temporalWitnessSources(bootDumpMain), nil, libs)
	rep, _ := assess(tryOptions{Path: jar})
	named := unsupportedProviders(rep.Diagnostic)
	if !strings.Contains(rep.Diagnostic, "unsupported provider io.temporal.extension.WebExtension (reaches jakarta.servlet.Filter") {
		t.Errorf("the provider that registers a servlet filter was admitted or not explained:\n%s", rep.Diagnostic)
	}
	for provider := range named {
		if strings.HasPrefix(provider, "io.temporal.") && provider != "io.temporal.extension.WebExtension" {
			t.Errorf("a route-neutral provider was refused: %s", named[provider])
		}
	}
}

// Workers the application's properties name directly run code that no
// annotation introduces, so no operation accounts for them. The
// starter's providers that host workers stay refused, naming the key.
// Auto-discovery keys do not trip it, because discovery only finds the
// annotated classes the report already lists.
func TestTryTemporalWorkersConfiguredByPropertyStayRefused(t *testing.T) {
	fixture, libs := publicStarterFixture(t, "JAGO_TEMPORAL_FIXTURE_CLASSPATH", "temporal-")
	for _, tc := range []struct {
		name, file, body string
		refused          bool
	}{
		{"properties list", "application.properties", "spring.temporal.workers[0].task-queue=orders\nspring.temporal.workers[0].workflow-classes=example.work.FlowImpl\n", true},
		{"properties mapped", "application.properties", "spring.temporal.workers.orders.task-queue=orders\n", true},
		{"yaml list", "application.yml", "spring:\n  temporal:\n    workers:\n      - task-queue: orders\n        workflow-classes: [example.work.FlowImpl]\n", true},
		{"yaml relaxed", "application.yaml", "spring:\n  temporal:\n    workers:\n      orders:\n        task-queue: orders\n", true},
		{"auto-discovery only", "application.properties", "spring.temporal.workers-auto-discovery.packages=example.work\nspring.temporal.namespace=orders\n", false},
		{"no temporal keys", "application.properties", "server.port=8080\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jar := fixture.jar(t, "example.App", temporalWitnessSources(bootDumpMain),
				map[string][]byte{"BOOT-INF/classes/" + tc.file: []byte(tc.body)}, libs)
			rep, _ := assess(tryOptions{Path: jar})
			workers := 0
			for provider, line := range unsupportedProviders(rep.Diagnostic) {
				if strings.HasPrefix(provider, "io.temporal.") {
					workers++
					if !strings.Contains(rep.Diagnostic, "spring.temporal.workers") {
						t.Errorf("refusal does not name the property: %s", line)
					}
				}
			}
			if tc.refused && workers == 0 {
				t.Errorf("a worker the properties register was admitted:\n%s", rep.Diagnostic)
			}
			if !tc.refused && workers != 0 {
				t.Errorf("providers refused without a worker property:\n%s", rep.Diagnostic)
			}
		})
	}
}
