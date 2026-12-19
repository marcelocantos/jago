# Temporal Java SDK samples (public fixtures for 🎯T41)

From [temporalio/samples-java](https://github.com/temporalio/samples-java)
at commit `016353cc6031f57a1c227013b0961f2d8ec45fbe` (2026-12-08),
Apache License 2.0: [LICENSE](LICENSE) is the licence's full text and
[NOTICE](NOTICE) upstream's copyright notice (its `LICENSE` file). `TestTryTemporalSamples`
(cmd/jago/try_temporal_samples_test.go) compiles each sample against the
public Temporal 1.38.0 starter and checks that `jago try` refuses each
workflow feature jago does not model, by name, at its place.

- `io/temporal/samples/springboot/update` and `.../kafka`: the
  `springboot` module's update and Kafka samples, the workflow side,
  unchanged. They use `@UpdateMethod`, `@UpdateValidatorMethod`,
  `@SignalMethod`, `Workflow.await` and a local activity stub.
- `io/temporal/samples/hello`: the `core` module's `HelloQuery`,
  `HelloChild`, `HelloAsync` and `HelloTypedSearchAttributes`, which
  cover what the Spring Boot samples do not (`@QueryMethod`, child
  workflows, `Async` and `Promise`, search attributes). Changed for the
  starter: each workflow implementation is annotated
  `@io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE)`, and
  `main` (the standalone runner the starter replaces, which needs
  `io.temporal.envconfig`, absent from 1.38.0) and the
  `io.temporal.envconfig` imports are removed. Each of these files says
  so in a comment at its top; the Spring Boot files are byte-for-byte
  upstream's (upstream's files carry no header of their own).
