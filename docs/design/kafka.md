# Kafka: converting spring-kafka `@KafkaListener` operations

Written on 18 December 2026 for 🎯T45. The owner's work service has one
Kafka entry point, a `@KafkaListener`; without this note's pack it would
be "would not convert" once the rest of its report completes (work-report
ledger, E9). Evidence is marked by kind: **measured** (run here),
**sourced** (read from a jar, a licence or documentation), **judgement**.

## 1. The library

| Candidate | Licence | Verdict |
|---|---|---|
| `github.com/twmb/franz-go` v1.22.4 (`pkg/kgo`, `pkg/kadm`) | BSD-3-Clause (its `LICENSE`, "Copyright 2020, Travis Bischel") | **Chosen.** Pure Go, already in `go.mod` for the oracle's broker reader, so no new dependency (runtime-packs.md). Has what the container needs: consumer groups with the Java balancers, manual synchronous commits, rebalances blocked while a poll's records are handled. (sourced) |
| `github.com/confluentinc/confluent-kafka-go` | Apache-2.0, wraps librdkafka (BSD-2) | Needs cgo and a C library in every converted binary; its consumer is librdkafka's, not Java's, so nothing is gained in fidelity. Rejected. (judgement) |
| `segmentio/kafka-go`, `IBM/sarama` | MIT | No advantage over franz-go and a new dependency. (judgement) |

What the Go side must reproduce is not the Kafka client, which both
sides use through the same wire protocol, but **spring-kafka's listener
container** on top of it. jago does not reimplement Kafka; `rt/kafka`
reimplements the container's behaviour.

## 2. The unit of migration

A `@KafkaListener` method is one operation (principles.md section 1):
its entry point is a record arriving, its effects are what the body does
plus what the container does with the record (commit, retry, skip).

**The cut is the consumer group.** Members of one group share its
partitions, so during a migration a Java and a Go instance of the same
listener may both be members. That is safe only if they behave alike on
the group: the same partition assignment protocol and the same commit
discipline. `rt/kafka` therefore offers kafka-clients' default
`partition.assignment.strategy`, `[RangeAssignor,
CooperativeStickyAssignor]`, in that order (sourced: `ConsumerConfig` in
kafka-clients 3.9.2 and 4.1.1), so a mixed group agrees on range as a Java-only
group does. That matters for a rolling migration between Go replicas
and Java replicas of one listener; it is not how `jago hybrid` runs.

### Hybrid deployment

`jago hybrid` runs the Java service behind the Go binary. If both ran
a container for a converted listener they would be two members of its
group, each assigned only part of the partitions: a silent loss of half
the traffic on each side. So the Java service runs no container for a
listener the binary converted:

- the binary names its listeners (`--jago.kafka-listeners`, one
  `class#name(parameter types)` per line, as `java.lang.reflect` spells
  them);
- `jago hybrid` starts the Java service exploded, with `jago.cut.KafkaCut`
  (`internal/cut`) on its class path and the names in the system
  property `jago.cut.kafka-listeners`;
- KafkaCut, an `ApplicationContextInitializer` registered through
  `spring.factories`, registers the listener endpoint registry under
  spring-kafka's bean name before any configuration class is read.
  `KafkaBootstrapConfiguration` registers its own only when that name is
  free (sourced: its bytecode, spring-kafka 4.0.2). The subclass skips
  the endpoints of the named methods, so they get no container, and
  registers every other one as usual;
- a named method that never registers stops the Java service at
  startup with an `IllegalStateException` naming it, so a binary and a
  Java service that disagree about the application cannot run.

The proof is `hybridCut` in `internal/build`'s end-to-end test.

## 3. What a `@KafkaListener` is in Go

```go
reg.StartAll(env, []*kafka.Listener{{
    ID:      "org.springframework.kafka.KafkaListenerEndpointContainer#0",
    Topics:  []string{jagoResolve(env, "${fixture.text-topic}")},
    GroupID: "",          // @KafkaListener(groupId), resolved
    IDIsGroup: true,
    OnString: func(th *java.Thread, p string) { bean.OnText(th, p) },
}})
```

- One `kafka.Container` per listener: one franz-go client in the
  listener's group, polling on its own goroutine, with a `java.Thread`
  named as Spring names the consumer thread (`<container id>-0-C-1`)
  bound to it, so translated code sees the right thread.
- The listener method is translated code. A Java exception is a panic
  carrying a `java.Throwable`, as everywhere else in jago; the container
  recovers it with `java.Caught`. A panic that is not a Java exception (a
  Go fault, a stub) is never swallowed.
- Started after the context is ready, as Spring starts containers in the
  `SmartLifecycle` phase after singletons are built; stopped in reverse
  order at shutdown, finishing the record in hand, committing, and
  leaving the group.

## 4. Semantics that must match the JVM

Each row says what spring-kafka does (recorded on Boot 3.5.16,
spring-kafka 3.3.16, kafka-clients 3.9.2, and again on Boot 4.0.2,
spring-kafka 4.0.2, kafka-clients 4.1.1 with identical outcomes, unless
noted), what `rt/kafka` does, and the state.

| Area | spring-kafka | rt/kafka | State |
|---|---|---|---|
| Value deserialisation, String | Boot's default `StringDeserializer`: `new String(bytes, UTF_8)`, each malformed sequence replaced by U+FFFD | `Record.StringValue` through `rt/java`'s decoder | **built, measured**: malformed bytes, an emoji, the empty string |
| Tombstone (null value) on a `String` parameter | `KafkaNull` fails argument resolution: `MethodArgumentNotValidException`, fatal, listener not called | same, before the listener is called | **built, measured** |
| JSON | Either `JsonDeserializer` (property `value-deserializer`, type from `__TypeId__` headers or `spring.json.value.default.type`) or a `RecordMessageConverter` bean (`JsonMessageConverter`, type from the method parameter). Both use `JacksonUtils.enhancedObjectMapper()`, not Boot's `ObjectMapper`: `FAIL_ON_UNKNOWN_PROPERTIES` and `DEFAULT_VIEW_INCLUSION` off, plus the JDK 8 and Java time modules | `rt/json`'s mapper with that configuration, reading the parameter type's `rt/json` type; recorded per type as rt/json's fixtures are | **designed**; refused today (POJO parameter; the deserializer key; the converter bean). JSON parsed *in the body* with Boot's `ObjectMapper` is the Jackson pack's (`ObjectMapper` is not yet modelled) |
| `byte[]` | `ByteArrayDeserializer`, the bytes as they are | a `[]int8` parameter | **designed**, refused today |
| Group | `groupId`, else the `id` when `idIsGroup` (default true), else `spring.kafka.consumer.group-id`, else the container fails: "No group.id found in consumer config, container properties, or @KafkaListener annotation" | `Listener.group`, same order and message | **built**, unit-tested; the property and literal routes **measured** |
| Topics | `topics`, each with `${…}` placeholders resolved against the Environment; SpEL `#{…}` evaluated | resolved at startup by the generated code's placeholder resolver (`jagoResolve`, the one generated code already uses for `@Value`) | **built** for literals and placeholders (**measured**); SpEL refused |
| Offset reset | `spring.kafka.consumer.auto-offset-reset`, Kafka's default `latest` | same | **built, measured** (a seeded fault that ignores it is caught) |
| Concurrency | `concurrency` attribute or `spring.kafka.listener.concurrency`: N consumers in the group, each its own thread `…-<n>-C-1` | **designed**: N containers, one goroutine and client each | refused when not 1 |
| Ack mode BATCH (default) | after all records from one poll are handled, `commitSync` of each partition's next offset | the same: offsets of the records handled, committed synchronously after each poll, rebalances held off until then | **built**; final offsets **measured** |
| Ack mode RECORD | `commitSync` after each record | commit after each record | **designed**, refused |
| Ack mode MANUAL, MANUAL_IMMEDIATE | an `Acknowledgment` parameter; `acknowledge()` queues the offset (MANUAL) or commits it now (MANUAL_IMMEDIATE); `nack(Duration)` seeks back and sleeps | a modelled `Acknowledgment` type over the container's pending offsets | **designed**, refused |
| DefaultErrorHandler default | `FixedBackOff(0, 9)`: ten deliveries in all, then the record is logged at ERROR ("Backoff … exhausted for t-p@o") and skipped, its offset committed (`ackAfterHandle` true). Fatal, not retried: `DeserializationException`, `MessageConversionException`, `ConversionException`, `MethodArgumentResolutionException`, `NoSuchMethodException`, `ClassCastException`, found anywhere in the cause chain | `deliver`: ten attempts, the same log line, skip and commit; fatal when a cause is `ClassCastException` or `NoSuchMethodException` (the others are raised by the container, not listener code) | **built, measured**: retried failure, `ClassCastException` direct and as a cause |
| Retry timing | after each failure the container seeks back and re-polls; the next delivery comes up to 500 ms later (measured) | retries in place, at once | **not compared**: timing is not a channel; the delivery sequence is |
| Custom error handling | a `CommonErrorHandler` bean, a back-off, `addNotRetryableExceptions`, `DeadLetterPublishingRecoverer` | **designed**: a modelled `DefaultErrorHandler` bean with `FixedBackOff`/`ExponentialBackOff` and the not-retryable list | refused (any application bean of the customising types) |
| Dead-letter topic | `DeadLetterPublishingRecoverer`: publishes the failed record to `<topic>-dlt`, same partition, original key and value, with headers `kafka_dlt-exception-fqcn`, `-message`, `-cause-fqcn`, `-stacktrace`, `kafka_dlt-original-topic`, `-partition`, `-offset`, `-timestamp`, `-timestamp-type`, `-consumer-group` | publish through the producer pack with the same headers; the stack trace is implementation text and is compared as present, not by value | **designed**, refused |
| `@SendTo` | the return value is sent with a `KafkaTemplate` to the `@SendTo` topic (or the request's `REPLY_TOPIC` header), carrying `kafka_correlationId` | the producer pack | **designed**, refused |
| Headers | `@Header(KafkaHeaders.RECEIVED_KEY / RECEIVED_TOPIC / RECEIVED_PARTITION / OFFSET / RECEIVED_TIMESTAMP)` parameters, a `ConsumerRecord` parameter, `@Headers Map` | `Record` already carries key, headers, partition, offset and timestamp; each parameter shape gets a model entry and a fixture | **designed**, refused |
| Shutdown | finish the record in hand, commit, leave the group | the same | **built** |

**Logging.** The error handler's ERROR line is written through `rt/log`
with Spring's text. Log text is not an oracle channel (generator.md), so
it is not compared; see the blind spot in section 7.

## 5. Configuration and what `jago try` refuses by name

`rt/kafka/slice` is the one statement of the slice. The runtime and
`jago try` both read it, so they cannot disagree.

**Configuration keys.** Every key under `spring.kafka` that reaches a
consumer must be one the slice honours, with a value it accepts:
`bootstrap-servers`, `client-id`, `consumer.{bootstrap-servers,
client-id, group-id, auto-offset-reset, max-poll-records}`,
`consumer.enable-auto-commit=false`, `consumer.{key,value}-deserializer=
StringDeserializer`, `listener.ack-mode=batch`, `listener.concurrency=1`,
`listener.type=single`. Producer, admin, template, streams and
retry-topic keys belong to other operations. Boot's relaxed names are one
key (`SPRING_KAFKA_LISTENER_ACKMODE` is `listener.ack-mode`).

These keys select code, so they are **constrained** decision points
(principles.md section 3): the binary checks them at startup and refuses
any outside the slice by name (`kafka.ConsumerConfigFrom`). `jago try`
reads them only through the one configuration reader
(`Index.PropertyKeys` and `Index.Property`, internal/spring/reference.go):
with a reference configuration a key outside the slice makes every
listener "would not convert", naming it; without one they stay
constrained at startup. Topic and group placeholders are **free**: they
change no code, the binary resolves them at startup, and `jago try`
reports them as a scope note rather than an unknown.

**What `jago try` names** (each an `unmodelled-feature` blocker, so the
listener is "would not convert", never unconfirmed):

- any `@KafkaListener` attribute other than `id`, `topics`, `groupId`,
  `idIsGroup` that is not at its default: `concurrency`,
  `containerFactory`, `topicPattern`, `topicPartitions`, `errorHandler`,
  `batch`, `properties`, `clientIdPrefix`, `filter`, `info`,
  `contentTypeConverter`, `containerPostProcessor`, `containerGroup`,
  `beanRef`, and `autoStartup` other than `true`;
- no `topics`; a SpEL expression in `id`, `groupId` or `topics`;
- a class-level `@KafkaListener` with `@KafkaHandler` methods; several
  `@KafkaListener` on one method;
- `@SendTo` or a non-void return (a reply); `@RetryableTopic`;
- parameters other than one `String` payload (unannotated or a bare
  `@Payload`): a POJO, `ConsumerRecord`, `@Header`, `Acknowledgment`,
  `List` for batch;
- an application bean or component that customises every container: a
  container factory, consumer factory, `CommonErrorHandler`, record
  interceptor, rebalance listener, container customizer, message
  converter, `KafkaListenerConfigurer`, record filter, or Boot's consumer
  factory and container factory customisers;
- with a reference configuration, each `spring.kafka` key above outside
  the slice.

A listener on a component the supported scan registers, unconditional,
is attested as registered, as an HTTP route is.

## 6. How the JVM proves a converted listener

The oracle's message channel reads what a service produced; it has no
step that *sends* a record into the service, and the oracle belongs to
its maker (oracle.md). As Temporal did before its channel existed, the
runtime carries its own JVM-referenced comparison, in the oracle's
terms, until the oracle grows the channel:

- **Dependencies.** A fresh Redpanda per run (the oracle's image,
  v24.3.6), on a free 127.0.0.1 port. Containers carry the label
  `jago-kafka` and their owner's pid; each start removes those whose
  owner has gone (`rt/kafka/kafkatest`).
- **Input.** The same records, produced before the service starts, to
  stated partitions: successes, a retried failure, fatal failures, a
  tombstone, malformed UTF-8, an empty value, a key and headers.
- **Observation, from outside.** Every delivery the listener's body
  makes visible (its side effect, one line per call, so retries are
  counted), and each group's committed offsets read with the admin API
  once every group has committed the end of every partition and the
  effects have been quiet for 1.5 s.
- **Compare.** Exactly. The JVM runs twice (reference and control): if
  they differ the scenario is not deterministic and the test fails
  before judging Go.
- **Seeded faults.** Six in the runtime and three in the Go side's
  configuration, each caught (rt/kafka/README.md).
- **The hybrid cut.** The Java service, started with the cut, and the
  generated binary share one broker: text on four partitions, orders
  on one, the input produced only once both groups have been stable for
  3 s, so a stray member would hold partitions. Every text record is
  handled by Go and every order by Java, with the commits of the Java
  service alone, and each group has one member. Seeds kept in the test
  and caught: the Java service started without the cut (text-group has
  two members; Java handled 13 of the 17 text deliveries), and the cut
  given the orders listener (orders-group never gets a member). A
  mutated KafkaCut that names methods by simple class name stops the
  Java service at startup, naming the listener.
- **The generated binary.** `internal/build`'s
  `TestGeneratedKafkaListenerMatchesJVM` runs `jago build` on the
  fixture (the JSON listener is kept on Java by decision, since no pack
  models its `ObjectMapper`) and compares the generated Go binary with
  the JVM on the text listener's nine records: 17 deliveries and the
  commit of `text-0:9` on both. Two generator seeds are caught by it
  (topics passed unresolved; the payload dropped).

**Oracle channel (follow-up for the oracle maker).** A suite step
`produce: {topic, partition, key, value, headers}`, the consumer-group
offsets as a recorded channel, and a wait until named groups reach the
end. With that, a converted service's listener is replayed by
`jago-oracle` like an HTTP case, side effects in SQL and messages
included.

## 7. Known limits of the proof

- Commit points inside a poll are not observed, only final offsets: a
  crash in mid-batch could redeliver a different number of records on
  the two sides. (judgement: the container commits after each poll on
  both; a crash test is the way to measure it.)
- A tombstone retried ten times instead of failing once is not caught:
  the listener is never called either way, and only the log differs.
  The runtime follows the JVM's classification as its log records it.
- The hybrid test drives the cut as `jago hybrid` does (the same
  `internal/cut` calls), not the `jago hybrid` command itself, whose
  merged output cannot say which process handled a record.
- No test runs Go and Java replicas of one listener in one group (a
  rolling migration, section 2).
- A listener without an `id` gets the container id
  `org.springframework.kafka.KafkaListenerEndpointContainer#<n>`, with
  `n` counted over the converted listeners in operation order; Spring
  counts every listener in registration order. Only the consumer
  thread's name shows it.

## 8. Order of work

| Step | What | State |
|---|---|---|
| 1 | `rt/kafka`: container, String payload, BATCH, DefaultErrorHandler default; JVM comparison | done |
| 2 | `jago try`: registration, slice refusals by name, configuration through the one reader | done |
| 3 | Generator: lift `emitargs`' "only HTTP operations are generated" for attested Kafka listeners; emit the `kafka.Listener` table and start and stop it in `jagoRun`; prove the generated binary with the same comparison | done |
| 4 | Oracle: produce step and offsets channel | oracle maker |
| 5 | JSON (container-side), `byte[]`, `@Header` and `ConsumerRecord` parameters | after 3 |
| 6 | RECORD and MANUAL ack modes, concurrency | after 3 |
| 7 | Custom error handler and back-off, dead-letter topic, `@SendTo` (with the producer pack) | after 5 |
| 8 | Hybrid: the Java service runs no container for a converted listener; mixed-group test | done |
| 9 | Go and Java replicas of one listener in one group | when a rolling migration needs it |
