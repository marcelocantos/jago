// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// The JVM side of rt/temporal's fixtures, run with the JDK's source
// launcher on the public Temporal 1.38 class path
// (cmd/jago/testdata/try-starters/temporal/pom.xml):
//
//   java -cp <classpath> Recorder.java serve
//       Temporal's own in-memory server (temporal-test-server), with its
//       gRPC front end bound to 127.0.0.1 on a port the OS picks. Prints
//       "TEMPORAL 127.0.0.1:<port>" when it accepts calls and stops when
//       standard input closes.
//   java -cp <classpath> Recorder.java worker <target>
//       The fixture's worker: PublicFlow and PublicGreeting on task queue
//       "fixture", as the starter registers them. Prints "WORKER ready",
//       stops when standard input closes.
//   java -cp <classpath> Recorder.java workflow-worker <target> <activityQueue>
//       PublicFlow alone on "fixture", its activity scheduled on
//       activityQueue with one attempt: the JVM side of a queue whose
//       activities Go serves (rt/temporal's activity test).
//   java -cp <classpath> Recorder.java activity-worker <target> <activityQueue>
//       PublicGreeting alone on activityQueue: the reference for the Go
//       activity worker. An input "fail:<m>" throws
//       IllegalStateException(m); "failcause:<m>" adds an
//       IllegalArgumentException cause; "failnull" throws one with no
//       message.
//   java -cp <classpath> Recorder.java start <target> <workflowId> <input>
//       The fixture's client call, as GET /start makes it. Prints
//       "RESULT <json string>".
//   java -cp <classpath> Recorder.java payloads
//       DefaultDataConverter's payload for each value of payloadCases,
//       one JSON object per line.
//
// The fixture types are the ones in cmd/jago/try_temporal_test.go.

import io.grpc.BindableService;
import io.grpc.InsecureServerCredentials;
import io.grpc.Server;
import io.grpc.health.v1.HealthCheckResponse.ServingStatus;
import io.grpc.netty.shaded.io.grpc.netty.NettyServerBuilder;
import io.grpc.protobuf.services.HealthStatusManager;
import io.temporal.activity.ActivityInterface;
import io.temporal.activity.ActivityMethod;
import io.temporal.activity.ActivityOptions;
import io.temporal.api.common.v1.Payload;
import io.temporal.client.WorkflowClient;
import io.temporal.failure.ApplicationFailure;
import io.temporal.failure.CanceledFailure;
import io.temporal.client.WorkflowOptions;
import io.temporal.common.RetryOptions;
import io.temporal.common.converter.DefaultDataConverter;
import io.temporal.internal.testservice.TestServicesStarter;
import io.temporal.serviceclient.WorkflowServiceStubs;
import io.temporal.serviceclient.WorkflowServiceStubsOptions;
import io.temporal.worker.Worker;
import io.temporal.worker.WorkerFactory;
import io.temporal.testing.WorkflowReplayer;
import io.temporal.workflow.Workflow;
import io.temporal.workflow.WorkflowInfo;
import io.temporal.workflow.WorkflowInterface;
import io.temporal.workflow.WorkflowMethod;
import java.io.File;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

public class Recorder {
  @WorkflowInterface
  public interface Flow {
    @WorkflowMethod(name = "PublicFlow")
    String run(String value);
  }

  // Set by workflow-worker: the activity's own queue, tried once.
  static String activityQueue;

  public static class FlowImpl implements Flow {
    // Replay-aware (Workflow.getLogger): logs once per execution.
    private static final org.slf4j.Logger log = Workflow.getLogger(FlowImpl.class);

    public String run(String value) {
      log.info("flow {}", Workflow.getInfo().getRunId());
      if (value.equals("date")) {
        // The default zone, which the harness pins (start_test.go pinnedJVM).
        return new java.util.Date(0L).toString();
      }
      if (value.equals("time")) {
        return String.valueOf(Workflow.currentTimeMillis());
      }
      if (value.equals("info")) {
        WorkflowInfo i = Workflow.getInfo();
        return i.getNamespace() + "|" + i.getWorkflowId() + "|" + i.getWorkflowType() + "|" + i.getTaskQueue()
            + "|" + i.getAttempt() + "|" + i.getRunId().equals(i.getFirstExecutionRunId())
            + "|" + i.getRunId().equals(i.getOriginalExecutionRunId());
      }
      // Timers (🎯T46). sleep and newTimer share the run's UUID counter
      // with the activity below. A zero duration writes no timer.
      if (value.equals("sleep")) {
        Workflow.sleep(Duration.ofMillis(1));
        return "slept";
      }
      if (value.equals("timer")) {
        Workflow.newTimer(Duration.ofMillis(1)).get();
        return "timer";
      }
      if (value.equals("sleep-then")) {
        Workflow.sleep(Duration.ofMillis(1));
      }
      if (value.equals("sleep0")) {
        Workflow.sleep(Duration.ZERO);
      }
      if (value.equals("sleep-sleep")) {
        Workflow.sleep(Duration.ofMillis(1));
        Workflow.sleep(Duration.ofMillis(1));
        return "slept-twice";
      }
      if (value.equals("two-timers")) {
        var a = Workflow.newTimer(Duration.ofMillis(1));
        var b = Workflow.newTimer(Duration.ofMillis(2));
        a.get();
        b.get();
        return "two-timers";
      }
      if (value.equals("timer-act-timer")) {
        Workflow.sleep(Duration.ofMillis(1));
      }
      if (value.equals("cancel")) {
        Workflow.sleep(Duration.ofHours(1));
        return "cancelled";
      }
      // The client cancels during the first sleep. The second sleep
      // draws a timer id and, because the scope is already cancelled,
      // drops the command. Its CanceledFailure is not caught.
      if (value.equals("cancel-continue")) {
        try {
          Workflow.sleep(Duration.ofHours(1));
        } catch (CanceledFailure e) {
          Workflow.sleep(Duration.ofMillis(1));
        }
        return "continued";
      }
      if (value.equals("cancel-cause")) {
        try {
          Workflow.sleep(Duration.ofHours(1));
        } catch (CanceledFailure e) {
          throw ApplicationFailure.newFailureWithCause("wrapped", "wrapped", e);
        }
        return "wrapped";
      }
      // No client cancel. The execution fails, it does not cancel.
      if (value.equals("throw-cancel")) {
        throw new CanceledFailure("not requested");
      }
      if (value.equals("throw-wrapped")) {
        throw ApplicationFailure.newFailureWithCause(
            "wrapped", "wrapped", new CanceledFailure("not requested"));
      }
      ActivityOptions.Builder options = ActivityOptions.newBuilder().setStartToCloseTimeout(Duration.ofSeconds(5));
      if (activityQueue != null) {
        options.setTaskQueue(activityQueue).setRetryOptions(RetryOptions.newBuilder().setMaximumAttempts(1).build());
      }
      String greeted = Workflow.newActivityStub(Tasks.class, options.build()).greet(value);
      if (value.equals("then-sleep") || value.equals("timer-act-timer")) {
        Workflow.sleep(Duration.ofMillis(1));
      }
      return greeted;
    }
  }

  @ActivityInterface
  public interface Tasks {
    @ActivityMethod(name = "PublicGreeting")
    String greet(String value);
  }

  public static class TasksImpl implements Tasks {
    public String greet(String value) {
      if (value.equals("failnull")) {
        throw new IllegalStateException();
      }
      if (value.startsWith("fail:")) {
        throw new IllegalStateException(value.substring(5));
      }
      if (value.startsWith("failcause:")) {
        String m = value.substring(10);
        throw new IllegalStateException(m, new IllegalArgumentException("inner " + m));
      }
      return "hello " + value;
    }
  }

  public static void main(String[] args) throws Exception {
    switch (args.length == 0 ? "" : args[0]) {
      case "serve" -> serve();
      case "worker" -> worker(args[1]);
      case "workflow-worker" -> {
        activityQueue = args[2];
        serveQueue(args[1], "fixture", w -> w.registerWorkflowImplementationTypes(FlowImpl.class));
      }
      case "activity-worker" -> serveQueue(args[1], args[2], w -> w.registerActivitiesImplementations(new TasksImpl()));
      case "start" -> start(args[1], args[2], args[3]);
      case "payloads" -> payloads();
      case "replay" -> replay(args[1]);
      default -> {
        System.err.println(
            "usage: Recorder serve | worker <target> | start <target> <id> <input> | payloads | replay <history.json>");
        System.exit(2);
      }
    }
  }

  static void serve() throws Exception {
    // true locks time skipping: the server runs in real time, as a
    // standalone server does (TestServer.main without its flag).
    TestServicesStarter services = new TestServicesStarter(true, 0);
    NettyServerBuilder builder =
        NettyServerBuilder.forAddress(
            new InetSocketAddress("127.0.0.1", 0), InsecureServerCredentials.create());
    for (BindableService service : services.getServices()) {
      builder.addService(service);
    }
    HealthStatusManager health = new HealthStatusManager();
    builder.addService(health.getHealthService());
    health.setStatus("", ServingStatus.SERVING);
    health.setStatus("temporal.api.workflowservice.v1.WorkflowService", ServingStatus.SERVING);
    Server server = builder.build().start();
    InetSocketAddress bound = (InetSocketAddress) server.getListenSockets().get(0);
    System.out.println("TEMPORAL 127.0.0.1:" + bound.getPort());
    System.out.flush();
    System.in.readAllBytes();
    server.shutdownNow();
    services.close();
  }

  static WorkflowClient client(String target) {
    WorkflowServiceStubs stubs =
        WorkflowServiceStubs.newServiceStubs(
            WorkflowServiceStubsOptions.newBuilder().setTarget(target).build());
    return WorkflowClient.newInstance(stubs);
  }

  static void worker(String target) throws Exception {
    WorkerFactory factory = WorkerFactory.newInstance(client(target));
    Worker worker = factory.newWorker("fixture");
    worker.registerWorkflowImplementationTypes(FlowImpl.class);
    worker.registerActivitiesImplementations(new TasksImpl());
    factory.start();
    System.out.println("WORKER ready");
    System.out.flush();
    System.in.readAllBytes();
    factory.shutdownNow();
  }

  static void serveQueue(String target, String queue, java.util.function.Consumer<Worker> register) throws Exception {
    WorkerFactory factory = WorkerFactory.newInstance(client(target));
    register.accept(factory.newWorker(queue));
    factory.start();
    System.out.println("WORKER ready");
    System.out.flush();
    System.in.readAllBytes();
    factory.shutdownNow();
  }

  // replay checks a history file against FlowImpl, as a JVM worker
  // would when handed an execution a Go worker had run.
  static void replay(String path) throws Exception {
    WorkflowReplayer.replayWorkflowExecution(new File(path), FlowImpl.class);
    System.out.println("REPLAY ok");
  }

  static void start(String target, String id, String input) {
    WorkflowClient client = client(target);
    Flow flow =
        client.newWorkflowStub(
            Flow.class,
            WorkflowOptions.newBuilder().setTaskQueue("fixture").setWorkflowId(id).build());
    String result = flow.run(input);
    System.out.println("RESULT " + jsonString(result));
    System.exit(0);
  }

  // Each case is a name and a value. The Go test encodes the value its
  // case names and must produce the same bytes.
  static Map<String, Object> payloadCases() {
    Map<String, Object> cases = new TreeMap<>();
    cases.put("string-plain", "sample");
    cases.put("string-empty", "");
    cases.put("string-html", "a<b>&c'd\"e/f\\g");
    cases.put("string-line-separators", "x y z");
    cases.put("string-controls", "\u0000\u0001\b\t\n\f\r\u001f\u007f\u0080\u009f");
    cases.put("string-non-ascii", "é ü ñ 中文 עברית");
    cases.put("string-supplementary", "😀 𝄞");
    cases.put("string-null", null);
    return cases;
  }

  static void payloads() {
    DefaultDataConverter converter = DefaultDataConverter.newDefaultInstance();
    for (Map.Entry<String, Object> c : payloadCases().entrySet()) {
      Payload p = converter.toPayload(c.getValue()).get();
      StringBuilder out = new StringBuilder();
      out.append("{\"case\":").append(jsonString(c.getKey()));
      out.append(",\"java_type\":")
          .append(jsonString(c.getValue() == null ? "null" : c.getValue().getClass().getName()));
      out.append(",\"metadata\":{");
      List<String> keys = new ArrayList<>(p.getMetadataMap().keySet());
      keys.sort(null);
      for (int i = 0; i < keys.size(); i++) {
        if (i > 0) out.append(',');
        out.append(jsonString(keys.get(i))).append(':');
        out.append(
            jsonString(Base64.getEncoder().encodeToString(p.getMetadataMap().get(keys.get(i)).toByteArray())));
      }
      out.append("},\"data\":")
          .append(jsonString(Base64.getEncoder().encodeToString(p.getData().toByteArray())));
      out.append(",\"proto\":")
          .append(jsonString(Base64.getEncoder().encodeToString(p.toByteArray())));
      out.append('}');
      System.out.println(out);
    }
  }

  // ASCII-only JSON string, so the file is the same bytes everywhere.
  static String jsonString(String s) {
    StringBuilder b = new StringBuilder("\"");
    for (char ch : s.toCharArray()) {
      if (ch == '"' || ch == '\\') {
        b.append('\\').append(ch);
      } else if (ch < 0x20 || ch > 0x7e) {
        b.append(String.format("\\u%04x", (int) ch));
      } else {
        b.append(ch);
      }
    }
    return b.append('"').toString();
  }
}
