# rt/temporal: the Temporal Java SDK and its Spring Boot starter

Converted code runs on Temporal's Go SDK (`go.temporal.io/sdk`, MIT).
This pack supplies what makes the Go side indistinguishable from the
Java side on the server. Design: [docs/design/temporal.md](../../docs/design/temporal.md).

## What is implemented

The client side (🎯T37, 🎯T38): an HTTP operation that starts a
workflow through the starter's `WorkflowClient` converts. Activities
(🎯T40): an activity converts when every type on its task queues does,
and runs in a Go worker the binary starts. Workflows (🎯T39): a
workflow converts when its closure holds to the determinism profile
(docs/design/temporal.md section 5) and every type on its task queues
converts, and runs in a Go worker on `Run`. `jago hybrid` starts the
Java service with internal/cut's `TemporalCut`, which keeps the
starter from starting the workers of the queues the binary serves, so
no queue has pollers on both sides.

| Java | Go | Held to |
|---|---|---|
| `DefaultDataConverter` for `java.lang.String` and null | `NewDataConverter`: the Java chain, with `json/plain` written by `rt/json` under the Java SDK's own `ObjectMapper` configuration | `TestPayloadsMatchJVM`: 8 recorded values, metadata, data and the whole `Payload` proto byte for byte, and read back |
| the starter's `WorkflowClient` bean | `NewClient(env, jdk)` (bean.go): binds `spring.temporal`, refuses what the slice does not cover, connects lazily as the Java stubs do | `TestStartFromGoMatchesJVM`, `TestGeneratedTemporalServiceMatchesJVM` |
| the starter's worker for an `@ActivityImpl` bean's queue | `Client.NewWorker`, `RegisterActivity` under the decided type name, `Invoke` on the bean (worker.go); started by the generated `jagoStartTemporal` once `ActivityDiscovery` (discovery.go) finds the starter would register the bean | `TestActivityFromGoMatchesJVM`, `TestActivityDiscovery`, `TestGeneratedTemporalServiceMatchesJVM` |
| the starter's worker for a `@WorkflowImpl` class's queue | `RegisterWorkflow` under the decided type name, `Run` on a new instance per execution, on a logical thread bound to the workflow (`java.BindWorkflow`), once `WorkflowDiscovery` finds the starter's scan would register the class; `Replay` for `--jago.temporal-replay`, which also compares the outcome with the history's close event (workflow.go) | `TestWorkflowFromGoMatchesJVM`: five recorded cases, replay of every JVM history and a seeded change; `TestWorkflowDiscovery`; `TestGeneratedTemporalServiceMatchesJVM` |
| `Workflow.newActivityStub`, `ActivityOptions`, `RetryOptions.setMaximumAttempts` | `NewActivityStub` and the builders; `ActivityStub.Execute` names each activity with the Java SDK's id (`WorkflowStateMachines.randomUUID`) and fails the workflow with the Java SDK's failure (failures_java.go) | `TestWorkflowFromGoMatchesJVM` |
| `Workflow.currentTimeMillis`, `Workflow.getInfo`, `Workflow.getLogger` | `CurrentTimeMillis` (`workflow.Now`); `GetInfo` and `WorkflowInfo`'s getters; `GetLoggerClass` and `GetLogger`, replay-aware (`log.Logger.ReplayAware`) | the same, input `info`, and the logger logging once per Go execution and never on replay |
| a Java exception leaving an activity | `JavaError`, written by the Java-form failure converter (failure.go): the class as the application failure type, the message, retryable, the causes | `TestActivityFromGoMatchesJVM`: four recorded cases |
| `WorkflowOptions.newBuilder().setWorkflowId().setTaskQueue().build()` | `NewWorkflowOptionsBuilder` and its setters | the same |
| `client.newWorkflowStub(I.class, options)` | `Client.NewWorkflowStub`: the stub jago build generates for `I` (`jago_temporal.go`, registered with `RegisterWorkflowStub`) | the same |
| a `@WorkflowMethod` call on the stub | `Client.Call`: `ExecuteWorkflow` with the workflow type the annotation names, then wait for the result | the same |

**The slice** is stated once, in [slice/slice.go](slice/slice.go), and
read by both `jago try` (internal/spring/temporal_client.go, through
`ix.PropertyTree`) and the binary at start (`NewClient`):

- properties: `spring.temporal.namespace`; `connection.target` as
  `host:port`; `connection.enable-https=false`;
  `test-server.enabled=false`. The worker keys are the worker side's.
  Every other `spring.temporal.*` key is refused by name.
- `connection.target` must be set: without it the starter registers no
  client (its `@ConditionalOnExpression`), and `local` (the in-process
  test server, any case) has no Go counterpart.
- `WorkflowOptions.Builder`: `setWorkflowId`, `setTaskQueue`, `build`
  (`packs/models/temporal.yaml` is held to this list by
  `TestTemporalModelIsTheSlice`).
- payloads: `java.lang.String` parameters and results.
- customisations the application defines (`DataConverter`,
  `WorkflowClientInterceptor`, `TemporalOptionsCustomizer`, plugins and
  the rest of `slice.ClientCustomisations`) are refused by name.
- a call on a workflow stub's non-`@WorkflowMethod` method (signal,
  query, update) is refused by name.

Everything outside fails loudly: `jago try` names the refusal; the
binary's `NewClient` refuses the same configuration at start; a payload
of any other type is refused naming its Go type.

## Evidence

**Measured** on JDK 21, Temporal Java SDK 1.38.0, Go SDK 1.53.0, the
dev server image `temporalio/temporal:1.11.0` (Server 1.33.0):

- `TestPayloadsMatchJVM`: every case equal. `TestStockGoConverterDiffersFromJVM`
  pins why the stock Go converter is not used: for `a<b>&c…` it escapes
  what Jackson writes raw.
- `TestStartFromGoMatchesJVM`: eight runs in parallel, each on its own
  dev server with the fixture's Java worker: two JVM starts (reference
  and control), one Go start, and five Go starts with a seeded fault.
  11 events; 95 fields compared exactly, payloads included; 25 noise
  fields: the fields that differ between the two JVM runs, each of which
  must be on the pinned list `temporaltest.NoiseFields` (event times, run ids,
  request ids, identities, the sticky task queue, the Java activity id
  and a timer id),
  so a flaky run cannot hide a payload or a timeout, and a listed field
  whose values have its form even where the two runs happen to agree.
  Each has its form in all three runs: event times in order and inside the run's
  window, identities `pid@host`, request ids random UUIDs, an activity
  id and a timer id the Java SDK's name-based UUID. About 9 s.
- Seeded faults, each caught by the history: a retry policy on the
  start, a one-hour run timeout, a 20 s workflow task timeout, a lost
  workflow id, another task queue.
- `TestGeneratedTemporalServiceMatchesJVM` (internal/build): jago build
  converts the fixture's `GET /start` and its `PublicGreeting` activity
  (alone on `fixture-activities`). On a fresh dev server the generated
  binary serves `GET /start` and runs the activity, beside the JVM
  service started as `jago hybrid` starts it (`cut.Launch`), which runs
  the workflow. It answers `hello e2e` as the JVM does, the history
  matches on 95 fields, the activity task was taken by the binary's
  process, and the JVM's starter registered no activity. A seeded run
  without the cut fails that last check. About 45 s.
- `historySizeBytes` is compared exactly. Each earlier event is
  re-encoded with only the listed run-dependent fields fixed (the
  identities, and the event times' nanoseconds, whose varint takes four
  or five bytes by the clock) and the set-aside stack traces cleared;
  nothing else, payloads included, is touched.
  `temporaltest.TestCompareRecordedHistories` holds that rule to three
  recorded histories, and catches a real change of one or two bytes
  beside the two-byte nanosecond gap, and a time whose width changes
  with no change in size.

## Known differences

- A failed start or workflow throws `RuntimeException` with the Go
  SDK's message; Java throws `WorkflowExecutionAlreadyStarted`,
  `WorkflowFailedException` and their kin. No fixture case fails, so
  the slice does not claim failure parity, and `jago try` names the
  limit as a scope note on every converted stub call. Mapping the Go
  SDK's errors to the Java types needs those types modelled in rt/java
  first.
- A stub reached through a field, a parameter or a merged branch is not
  traced by `jago try`'s receiver analysis, so a call on a
  `@WorkflowInterface` or `@ActivityInterface` whose receiver is traced
  neither to a stub factory nor to an allocation is refused by name: it
  could run on the server or locally.
- Payloads are String only, at runtime as at plan time: the converter
  chain holds the null and Jackson links alone, so a byte array, a
  protobuf message, or a payload in their encodings, is refused.
- `spring.temporal.connection.target` must be `host:port` with a host
  name or IP address: a scheme (`https://`, `dns:///`) or user info is
  refused, since the Go SDK would not read such a gRPC target as Java
  does.

## Running

The dev-server tests need Docker and opt in with `JAGO_TEMPORAL_E2E=1`;
`cv -d temporal-test` runs them all (cvfile). The JVM side is
[testdata/recorder/Recorder.java](testdata/recorder/Recorder.java), run
with the JDK's source launcher on the public starter class path
(`JAGO_TEMPORAL_FIXTURE_CLASSPATH` names the file that holds it):

```sh
cd rt/temporal/testdata/recorder
java -cp "$(cat "$JAGO_TEMPORAL_FIXTURE_CLASSPATH")" Recorder.java payloads > ../fixtures/payloads.jsonl
```

`temporaltest.Start` runs a dev server per case
(`server start-dev --headless`, its gRPC port published on 127.0.0.1),
ready in about half a second. The end-to-end test builds
[testdata/service](testdata/service), a Spring Boot 4 service whose
`GET /start` starts `PublicFlow` and whose own worker runs it.
