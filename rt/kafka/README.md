# rt/kafka: spring-kafka listener containers

Converted `@KafkaListener` methods run on franz-go (`github.com/twmb/franz-go`,
BSD-3-Clause, already in `go.mod` for the oracle). This pack makes a Go
listener consume, retry and commit as Boot's default container does.
Design: [docs/design/kafka.md](../../docs/design/kafka.md).

## What is implemented

| Java (Boot 4.0 / spring-kafka 4.0; also Boot 3.5 / spring-kafka 3.3) | Go |
|---|---|
| `spring.kafka.bootstrap-servers`, `client-id`, `consumer.{bootstrap-servers, client-id, group-id, auto-offset-reset, max-poll-records}` | `ConsumerConfigFrom`, through Boot's relaxed binding (`config.Environment.Bind`) |
| group: `groupId`, else the `id` when `idIsGroup`, else `consumer.group-id`, else Spring's "No group.id found" failure | `Listener.group` |
| `StringDeserializer` (`new String(bytes, UTF_8)`, malformed input replaced) | `Record.StringValue` via `rt/java` |
| ConcurrentMessageListenerContainer, concurrency 1, ack mode BATCH: `commitSync` after each poll's records | `Container`: one consumer per listener, offsets committed synchronously after each poll |
| DefaultErrorHandler, `FixedBackOff(0, 9)`: ten deliveries, then logged at ERROR and skipped, its offset committed | `deliver` (`Attempts = 10`) |
| Fatal (not retried) when the exception or any cause is `ClassCastException` or `NoSuchMethodException` | `fatalCause` |
| A tombstone on a `String` parameter: `MethodArgumentNotValidException`, fatal, listener not called | `invoke` |
| The consumer thread `<container id>-0-C-1` | a logical `java.Thread` bound to the consumer goroutine |

Refused by name at startup (`ConsumerConfigFrom`): every other key under
`spring.kafka` that reaches a consumer, including `listener.ack-mode`
other than `batch`, `listener.concurrency` other than 1, `listener.type`
other than `single`, `consumer.enable-auto-commit=true`, any deserializer
other than `StringDeserializer`, `consumer.properties.*`, `properties.*`,
`security.*` and `ssl.*`. Producer, admin, template, streams and retry-topic
keys belong to other operations and are not judged here.

## Evidence

**Measured** on JDK 21 with the fixture in [testdata/listener](testdata/listener)
(Boot 4.0.2, spring-kafka 4.0.2, kafka-clients 4.1.1; first recorded,
with identical outcomes, on Boot 3.5.16, spring-kafka 3.3.16,
kafka-clients 3.9.2) against Redpanda v24.3.6, the broker the oracle
uses:

- `TestListenerMatchesJVM`: the fixture's two listeners, TextListener and OrderListener (topic from a
  property with the default group; literal topic with `groupId` from a
  property, JSON parsed in the body) run on the JVM twice and in Go
  ([testdata/golistener](testdata/golistener), written as generated code
  calls the pack), each on its own fresh broker with the same 13 input
  records. Compared exactly: every delivery each listener saw, in order,
  retries included (17 and 12), and each group's committed offsets. The
  two JVM runs agree, so the outcome is deterministic. About 18 s, most of
  it the JVM starting.
- Seeded faults, each caught by that comparison (measured 18 December 2026
  by editing `kafka.go` and re-running): three attempts instead of ten;
  no fatal classification; only the top exception classified (a
  `ClassCastException` as a cause retried); Go's own byte-to-string
  conversion instead of Java's decoder; a tombstone delivered as an
  empty string; no commit (the groups never reach the end). Three more
  seeds in the Go side's configuration are kept as `TestSeededFaultsAreCaught`
  (annotation `groupId` ignored, topic placeholder misread,
  `auto-offset-reset` ignored).
- `internal/build`'s `TestGeneratedKafkaListenerMatchesJVM` (with
  `JAGO_KAFKA_E2E=1`): `jago build` on the fixture, then the generated
  binary against the JVM on the text listener (17 deliveries, `text-0:9`
  committed, the same on both). About 28 s. Seeded in `internal/gen`
  and caught: topics emitted unresolved (no group reaches the end, at
  the 60 s limit), the payload dropped (22 s).
- The same test then runs the hybrid cut (`internal/cut`, design note
  "Hybrid deployment"): the Java service with no container for the
  converted listener and the generated binary on one broker and both
  groups. Each text record is handled by Go once, each order by Java,
  commits as the Java service alone; two seeds caught (the cut left
  off; the wrong listener cut).
- Not caught: a tombstone retried ten times instead of failing at once,
  because the listener is never called either way. Only the error log
  differs, and log text is not a compared channel. `invoke` follows the
  JVM's classification as recorded in its log.

What the comparison does not observe: commit points inside a poll (only
the final committed offsets are compared, so a crash in mid-batch could
redeliver a different number of records); the time between retries (the
JVM's are up to 500 ms apart after each seek, Go retries in place); log
text.

## Running

```sh
cv -d -wait kafka-test
```

builds the fixture from the Gradle cache into the scratch root and runs
the tests with `JAGO_KAFKA_FIXTURE_JAR` set, then the generated-binary
comparison. Without the
variable the JVM tests skip. Every broker container carries the label
`jago-kafka` and its owner's pid; each start removes the containers whose
owner has gone ([kafkatest](kafkatest)).
