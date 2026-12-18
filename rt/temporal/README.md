# rt/temporal: the Temporal Java SDK and its Spring Boot starter

Converted code runs on Temporal's Go SDK (`go.temporal.io/sdk`, MIT).
This pack supplies what makes the Go side indistinguishable from the
Java side on the server. Design: [docs/design/temporal.md](../../docs/design/temporal.md).

## What is implemented

| Java | Go | Held to |
|---|---|---|
| `DefaultDataConverter` for `java.lang.String` and null | `NewDataConverter`: the Java chain, with `json/plain` written by `rt/json` under the Java SDK's own `ObjectMapper` configuration | `TestPayloadsMatchJVM`: 8 recorded values, metadata, data and the whole `Payload` proto byte for byte, and read back |
| `WorkflowClient` from `spring.temporal.connection.target` and `namespace` | `Dial`, with the Java identity form `pid@hostname` and requests brought to the Java SDK's form (`javaRequests`) | `TestStartFromGoMatchesJVM` |
| `WorkflowOptions.newBuilder().setWorkflowId().setTaskQueue().build()` | `NewWorkflowOptionsBuilder` and its setters | the same |
| a `@WorkflowMethod` call on `newWorkflowStub` | `ExecuteWorkflow`: start and wait for the result | the same |

Everything else fails loudly: a payload of any other type is refused
naming its Go type; `connection.target=local` is refused at `Dial`.

## Evidence

**Measured** on JDK 21 with the public Temporal 1.38.0 class path
(`cmd/jago/testdata/try-starters/temporal/pom.xml`, Jackson 2.15.4):

- `TestPayloadsMatchJVM`: every case equal. `TestStockGoConverterDiffersFromJVM`
  pins why the stock Go converter is not used: for `a<b>&c…` it escapes
  what Jackson writes raw.
- `TestStartFromGoMatchesJVM`: three runs in parallel, each on a fresh
  server bound to 127.0.0.1 with the fixture's Java worker (two with the
  Java client, one with this package's). 11 events; 70 fields compared
  exactly, payloads included; 21 noise fields (event times, run ids,
  identities, the activity id), derived as the fields that differ
  between the two JVM runs; identities checked for the `pid@host` form.
  A workflow task's `historySizeBytes` is compared after subtracting the
  identities before it, whose length follows the process id. About 6 s.
- Seeded faults, each caught: without `javaRequests` the history differs
  in 5 places (the task queue's `kind`, and the sizes); with the Go
  SDK's default identity form the identity check fails.

## Recording

The JVM side is [testdata/recorder/Recorder.java](testdata/recorder/Recorder.java),
run with the JDK's source launcher on the fixture class path
(`JAGO_TEMPORAL_FIXTURE_CLASSPATH` names the file that holds it):

```sh
cd rt/temporal/testdata/recorder
java -cp "$(cat "$JAGO_TEMPORAL_FIXTURE_CLASSPATH")" Recorder.java payloads > ../fixtures/payloads.jsonl
```

`TestStartFromGoMatchesJVM` runs the recorder itself (`serve`, `worker`,
`start`) and skips when the variable is unset, as the jago try Temporal
tests do. The server is Temporal's own `temporal-test-server`, its gRPC
front end bound to 127.0.0.1; the Temporal CLI's dev server is not
installed on the reference machine (docs/design/temporal.md section 1).
