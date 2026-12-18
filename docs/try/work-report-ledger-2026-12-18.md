# Work-report ledger, 18 December 2026

Every item the owner reported from two `jago try` runs on a work service,
and where each one stands. No work code is in this repository: each item
is reproduced on a public fixture. An item counts as fixed only when a
`jago try` run on such a fixture shows it closed; a unit test does not count.

## Sources

1. **v0.7.0 run, 18 Dec 09:07 AEDT.** This is a verified pad message from
   the owner, quoted word for word in the triage brief (the Overseer's
   decisions.md, 18 Dec):
   1. `@workflowinterface/@activityinterface/Workflowclient unsupported`
   2. `Temporal Starter Worker/Queue/Namespace need runtime evidence (40 unknowns), class @conditional (18)`
   3. `Autoconfig providers: otel Starter 2.33 (43), Temporal Starter 1.38 (12)`
   4. `org.objectweb.asm duplicate class defs block closure`
   5. `Conditional @componentscan @import @propertysource(ignoreresourcenotfound)`
   6. `Filterregistrationbean @bean, errorcontroller unmodelled`
   7. `duplicate class def in registration scope`
2. **v0.6.0 run, 17 Dec.** This is a work email the owner forwarded,
   recorded without employer or code identifiers (the Overseer's
   decisions.md, 17 Dec). The service is a Spring Boot 4 / JDK 25 Temporal
   orchestrator with REST and Kafka, packaged as a 207 MB boot jar. Status
   was incomplete. It had 8 entry points (7 HTTP and 1 Kafka), all
   unconfirmed. Ownership gaps went from 124 to 123. Still open:
   - Temporal workflow and activity implementations are not entry points.
   - The app's own module jars have 59 gaps.
   - The OTel, Temporal and in-house logging starters are unsupported.
   - `@Import`, `@ComponentScan` and `@PropertySource` are unsupported.
   - FilterRegistrationBean and ErrorController are not modelled.
   - An exception class has duplicate definitions.
   - WorkflowClient is the first blocker on 7 of the 8 entry points.
   - There are 295 shared blockers, 205 of them Temporal.

The two lists give 17 distinct items. Several repeat across the two runs
and are merged below (R6 = E4 + E5, R4/R7 = E6, R3 = E3 in part).

## Measurement

The work was measured on two kinds of tree:

- **Integrated tree** (`jago/ledger-integration` 15be5205, scratch only,
  never for merge). It combines master v0.8.0 with the held branches
  `jago/t35-conditions` (which contains T32), `jago/t33-filter-registration`
  and `jago/temporal-runtime` (which contains T34). It shows what the owner
  would see once everything held lands. cv 5759 ran every item's public
  fixture test on it: all passed, in 148 s, with Temporal starter 1.38 and
  OpenTelemetry starter 2.33 resolved from Maven Central.
- **T43 branch** (`jago/t43-inactive-providers` 1ed00f5f, from
  `jago/t35-conditions`). This is the fix made in this round.

Each fixture test boots the same jar on the JVM as its witness, then
prints `renderTry` (the text `jago try` prints). The quotes below are from
those logs.

### Review state

A separate Opus review of T32–T35 asked for changes on three of them. A
separate Opus worker is fixing them on the existing branches and building
one structural rule: every property read goes through `ix.Property`. The
findings and their repro tests:

| Target | Finding | Repro |
|---|---|---|
| T32 | system properties given with `-D`; indexed lists merged across sources | review/T32 6f90d817 |
| T34 | `spring.temporal.workers` is read from packaged files only | review/combined 82f00ab5 |
| T35 | the same property-read rule | review/combined 82f00ab5 |
| T33 | approved; `server.error.path` is ignored | review/T33 c29b0bd1 |

## Ledger

Status values are: **in v0.8.0**; **on branch, awaiting review**; **fix in
progress** (review changes being made on the held branch); **fixed in this
round**; **not fixed**.

| # | What the owner saw | Target | Status | Evidence |
|---|---|---|---|---|
| R1 | `@WorkflowInterface`, `@ActivityInterface` and `WorkflowClient` unsupported | 🎯T34, 🎯T37, 🎯T38–T42 | **Not fixed** | [R1](#r1) |
| R2a | Temporal Worker/Queue/Namespace need runtime evidence (40 unknowns) | 🎯T32 | **Fix in progress** on `jago/t32-temporal-literals` (review/T32 6f90d817) | [R2a](#r2a) |
| R2b | class `@Conditional` (18) | 🎯T35 | **Fix in progress** on `jago/t35-conditions` (review/combined 82f00ab5) | [R2b](#r2b) |
| R3a | OTel starter 2.33 providers (43) | 🎯T31, 🎯T43, 🎯T44 | 39 of 43 lines in v0.8.0; 3 more lines **fixed in this round**; 1 **not fixed** | [R3a](#r3a) |
| R3b | Temporal starter 1.38 providers (12) | 🎯T34 | **Fix in progress** on `jago/t34-temporal-providers` (review/combined 82f00ab5) | [R3b](#r3b) |
| R4 | `org.objectweb.asm` duplicate class defs block closure | 🎯T30 | **In v0.8.0** | [R4/R7](#r4r7) |
| R5 | Conditional `@ComponentScan`, `@Import`, `@PropertySource(ignoreResourceNotFound)` | 🎯T35 | **Fix in progress** on `jago/t35-conditions` | [R5](#r5) |
| R6 | FilterRegistrationBean `@Bean`, ErrorController unmodelled | 🎯T33 | **On branch, review approved**; the `server.error.path` finding is being fixed (review/T33 c29b0bd1) | [R6](#r6) |
| R7 | duplicate class def in registration scope | 🎯T30 | **In v0.8.0** | [R4/R7](#r4r7) |
| E1 | Temporal workflow and activity implementations are not entry points | (v0.7.0 work) | **In v0.7.0** | [E1](#e1) |
| E2 | 59 gaps on components in the app's own module jars | (v0.7.0 work) | **In v0.7.0** | [E2](#e2) |
| E3 | in-house logging starter unsupported | 🎯T43 in part | **Not fixed**; cannot be reproduced publicly | [E3](#e3) |
| E7 | WorkflowClient is the first blocker on 7 of 8 entry points | 🎯T38 | **Not fixed** | [R1](#r1) |
| E8 | 295 shared blockers, 205 of them Temporal | 🎯T38 | **Not fixed**; red witness on `jago/t38-remote-seam` 60df9246 | [E8](#e8) |
| E9 | 8 entry points (7 HTTP, 1 Kafka), all unconfirmed | 🎯T44 plus the above | **Not fixed** until every gap source closes, and the owner's run needs `--config-*` | [E9](#e9) |
| E10 | ownership gaps went 124 → 123 | all of the above | Measurable only at work; the public sources of gaps are itemised in E9 | [E9](#e9) |

Items E4, E5 and E6 of the email are R5, R6 and R4 again.

## Classes and the rule that closes each

Several items are one fault, so each class has one rule that closes it.

| Class | Items | Rule | Where |
|---|---|---|---|
| A. Decided from packaged configuration alone | R2a, R2b, R3b, R5, E9 | A Spring property is decided only against a reference configuration that `rt/config.Load` resolves; every read goes through `ix.Property` | T32/T35 rework (other worker) |
| B. A condition the wiring table can answer is not applied | R2b, R5, R3a (WebMvc5, WebFlux), E3 (if gated) | Spring's own condition decides: a class, a scan edge or a provider whose condition the fold table decides false is never registered and is not judged | T35 for classes and scans, T43 for providers (this round) |
| C. Two definitions of one class | R4, R7 | Identical bytes are one definition; differing bytes use `classpath.idx` order and name both | T30 (in v0.8.0) |
| D. A framework type or provider with no model | R1, R3a (WebMvc6), R3b, R6, E7, E8 | Model it on the JVM's witness, or refuse it by name at its place; never admit it silently | T31, T33, T34, T38–T42, T44 |
| E. One gap makes every operation unconfirmed | E9, E10 | By design (`honesty.go` `finishReport`): an incomplete report decides nothing. It closes when classes A–D are closed for the service | not a defect; listed so the owner knows why |

## Evidence by item

### R1

`@WorkflowInterface`, `@ActivityInterface` and `WorkflowClient`
unsupported; email item E7 is the same item.

**Not fixed.** Running `jago try` on the integrated tree against the
public Temporal fixture (`TestTryTemporalInventoryAgainstJVM`, cv 5759)
prints:

```
GET /start — would not convert (static)
  first: framework-type io.temporal.client.WorkflowClient at example.Api.client: not yet supported
  remaining (11): … WorkflowInterface … WorkflowOptions … ActivityInterface … Workflow …
temporal workflow PublicFlow — unconfirmed (static)
temporal activity PublicGreeting — unconfirmed (static)
```

These are now named blockers at their places. They were previously part
of an incomplete run. That change is 🎯T34, which is under review fixes.
They are not modeled. The state of the Go runtime is as follows:

- **Done on `jago/temporal-runtime`, not on master.**
  - docs/design/temporal.md (47de79cc).
  - J72: depend on `go.temporal.io/sdk` v1.53.0.
  - 🎯T37 (f0d92253): `rt/temporal` starts the fixture's workflow from Go,
    and the server records the same history the Java client's start
    records. Payloads are Jackson-identical (`TestPayloadsMatchJVM`,
    `TestStartFromGoMatchesJVM`).
- **Not built**, as filed targets on that branch:
  - 🎯T38: the client operation. `WorkflowClient.newWorkflowStub` and
    `WorkflowOptions` are modeled, and a stub type is generated per
    `@WorkflowInterface`.
  - 🎯T42: the oracle's Temporal history channel.
  - 🎯T40: activities in a Go worker.
  - 🎯T39: deterministic workflows.
  - 🎯T41: signals, queries and the rest.

**Why it is not fixed in this round.** This is a Go model of the client,
the worker and the history oracle. It is the largest remaining piece, and
it is already filed and ordered: T38 depends on T37 and on T32. T32 is
being changed by the review rework, so building T38 on it now would build
on a moving base.

**What `jago try` reports today.** The types above appear as named
blockers. GET /start is "would not convert" with WorkflowClient first.

### R2a

The Temporal Worker, Queue and Namespace need runtime evidence (40
unknowns).

**Fix in progress** on `jago/t32-temporal-literals`, which held 720ef921
before the rework. On the integrated tree,
`TestTryTemporalInventoryAgainstJVM` logs:

> runtime-evidence unknowns on the public fixture: 0 (before this change: one per declaration, 2)

The other test, `TestTryTemporalFactsAreDecidedAgainstTheReferenceConfiguration`,
passes all of its 24 JVM cases in cv 5759. A placeholder or missing fact
still names which of namespace, queue or package is unresolved:

```
configuration-dependent temporal workflow PublicFlow: Temporal starter declaration. Unresolved: namespace (spring.temporal.namespace is not set in the reference configuration); worker package (…)
```

The review found two problems: system properties given with `-D`, and
indexed lists merged across sources. Its repro is review/T32 6f90d817. The
other worker is fixing it. Without `--config-*`, the facts are named as
the run's one configuration gap (see E9).

### R2b

Class `@Conditional` (18 unknowns).

**Fix in progress** on `jago/t35-conditions`, which held 2d137f48 before
the rework. On the integrated tree, cv 5759 passed
`TestTryClassConditionsAgainstJVM` and
`TestTryConditionalRegistrationAgainstJVM`:

- `OnProperty`, `OnClass`, `OnMissingClass`, `OnResource`, war deployment
  and composed annotations are decided against a JVM boot.
- A custom condition stays a named unknown, and the text names its
  condition class instead of the bare word "@Conditional".

The review's property-read rule applies here (review/combined 82f00ab5).

### R3a

OTel starter 2.33 providers (43).

- **39 lines in v0.8.0.** 🎯T31 (d8b3660d) took the public fixture from
  44 provider lines (43 starter, 1 planted) to 5 (4 starter, 1 planted).
  The 4 starter lines were WebMvc5, WebMvc6, and WebFlux twice, once from
  each metadata file.
- **3 more fixed in this round** by 🎯T43, on `jago/t43-inactive-providers`
  475ebfab. All three lines are the WebMvc5 and WebFlux providers, which
  Spring never registers on a Boot 4 servlet jar:
  - WebMvc5 is listed only under `spring.factories`
    `EnableAutoConfiguration`, a key Boot 3 and later never read. It also
    needs `javax.servlet.Filter`.
  - WebFlux needs `WebClient`, which this servlet jar does not package. It
    is listed in both metadata files.

  The JVM confirms which providers Spring registered:

  ```
  OTEL_PROVIDER …webmvc.SpringWebMvc5InstrumentationAutoConfiguration=false
  OTEL_PROVIDER …webmvc.SpringWebMvc6InstrumentationAutoConfiguration=true
  OTEL_PROVIDER …webflux.SpringWebfluxInstrumentationAutoConfiguration=false
  ```

  After T43, `jago try` on that fixture prints only these two lines:

  ```
  ownership: opentelemetry-spring-boot-autoconfigure-2.33.0.jar!META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports: unsupported provider io.opentelemetry.instrumentation.spring.autoconfigure.internal.instrumentation.webmvc.SpringWebMvc6InstrumentationAutoConfiguration (reaches jakarta.servlet.Filter, which can change the application's routes)
  ownership: public-logging.jar!…AutoConfiguration.imports: unsupported provider logging.PublicLogging
  ```

  The second line is the planted stand-in, which must stay refused.
- **1 not fixed:** WebMvc6, filed as 🎯T44. It is active and registers a
  `jakarta.servlet.Filter` that traces every request.

  Admitting it silently would drop server tracing from the converted
  service. That is a production behaviour the owner relies on, so it must
  be one of two things:
  - a Go filter that emits the same spans, checked on an exported-span
    channel against the JVM;
  - an owner-approved judgement call.

  The report names it today with the reason in brackets, as quoted above.
  Because it stays refused, a service using this starter stays incomplete
  (see E9).

T43's gate is green in cv 5787 (see [T43 gate](#t43-gate)). The test-first record
and the seeded faults are listed under [T43](#t43).

### R3b

Temporal starter 1.38 providers (12).

**Fix in progress** on `jago/t34-temporal-providers`, which held a54b2d43.
On the integrated tree, cv 5759 passed:

- `TestTryTemporalProvidersAgainstJVM`: the starter's providers are
  admitted.
- `TestTryTemporalProviderThatTouchesRoutesStaysRefused`.
- `TestTryTemporalWorkersConfiguredByPropertyStayRefused`, in six cases. A
  configuration that names workers by property
  (`spring.temporal.workers`) keeps the providers refused, and the refusal
  names the key.

The review found that this key is read from packaged files only (review
repro in review/combined 82f00ab5). The property-read rule fixes it.

If the work service names its workers through `spring.temporal.workers`,
the Temporal providers will still be refused by name there. That is
correct until 🎯T40 can run a worker.

### R4/R7

`org.objectweb.asm` duplicate class definitions, and a duplicate class
definition in registration scope.

**In v0.8.0** as 🎯T30 (fc3fd0f3, 92907d94):

- Identical copies are one definition.
- Differing ordinary copies use the body `classpath.idx` loads, and name
  both jars and both digests.
- Resource, versioned and unordered copies stay refused.

The witness is `TestTryDuplicateLibraryClassesAgainstJVM` with two
published ASM jars (9.7 and 9.4), with the JVM checked in both orders, and
`TestTryModuleScanAgainstJVM/exception_copies` (same, rival,
rival_reversed). It is gated (cv 5712, cv 5715 for the landing) and passed
again on the integrated tree (cv 5759).

### R5

Conditional `@ComponentScan`, `@Import` and
`@PropertySource(ignoreResourceNotFound)`.

**Fix in progress** on `jago/t35-conditions`. On the integrated tree, cv
5759 passed `TestTryConditionalRegistrationAgainstJVM` and
`TestTryPropertySourceAgainstJVM`:

- A scan, import or property source on a class whose condition the table
  answers is followed only when that condition holds.
- `ignoreResourceNotFound=true` on a missing file adds nothing and is no
  longer "uses unsupported attribute".
- A file that sets `spring.`, `server.` or `management.` keys is still
  refused.

### R6

FilterRegistrationBean as an `@Bean`, and ErrorController, unmodelled.

**On branch, review approved**: `jago/t33-filter-registration` 60af62b3,
gated cv 5726. On the integrated tree, cv 5759 passed
`TestTryFilterRegistrationAgainstJVM` in 13 cases and
`TestTryErrorControllerAgainstJVM` in 6.

- **Decided per path and dispatch against the JVM:** order, URL patterns,
  dispatcher types, an ERROR-only filter, and OncePerRequestFilter.
- **Refused by name:** a non-constant argument, `setServletNames` and
  `setEnabled`.
- **ErrorController:** a custom one that maps `/error` is decided. One
  that maps nothing is named.

The review's one finding is that `server.error.path` is ignored (review/T33
c29b0bd1). The other worker is fixing it.

### E1

Temporal workflow and activity implementations were not entry points.

**In v0.7.0** (1f299fb5, 2ccb0b3c). Both now appear as operations:
`temporal workflow PublicFlow` and `temporal activity PublicGreeting` (R1
quote).

### E2

59 gaps on components in the app's own module jars.

**In v0.7.0** (0cfc9133, 1f299fb5, 4d1f7bae, bd638c8d).
`TestTryModuleScanAgainstJVM` passes on the integrated tree in all its
cases: nested module, literal import, literal component scan, packaged
property source, filter registration, error controller and exception
copies.

### E3

The in-house logging starter is unsupported.

**Not fixed, and it cannot be reproduced publicly**: it is the owner's
employer's code. The public stand-in is `logging.PublicLogging` in
`TestTryTelemetryProvidersAgainstJVM`, which stays refused by design. An
unknown provider is never admitted.

After 🎯T43, the starter disappears from the report if its class-level
conditions are false on the service's class path. That would be visible
on the owner's next run. If it is active, it stays named as `unsupported
provider <class>`.

Closing it would need one of two things:

- jago's route check, which today admits only the families listed in
  `route_checked`, applied to any provider. That admits unknown code, so
  it is the owner's decision.
- A model of that starter. It needs its classes, which exist only on the
  work laptop.

### E8

295 shared blockers, 205 of them Temporal.

**Not fixed.** Most of the Temporal share comes from one fault. A call on
a `@WorkflowInterface` stub is followed by class-hierarchy dispatch into
the workflow's implementation, and from there into the activity's. So
every HTTP operation that starts a workflow inherits every blocker of the
workflow and activity code.

On the public fixture, GET /start shows 12 blockers (the first plus 11
remaining), of which 7 belong to FlowImpl or TasksImpl, not to the
controller. Per
docs/design/temporal.md, the task queue is the cut: the caller should hold
only the client, the options and the stub.

The red witness is on `jago/t38-remote-seam` 60df9246 as
`TestTryTemporalStubCallIsRemoteAgainstJVM`, which is red by design (cv
5773). Its assertions:

- **Fail (red):** GET /start inherits Workflow, ActivityOptions,
  WorkflowImpl and ActivityImpl, and the workflow inherits ActivityImpl.
- **Already pass:** GET /start keeps its own WorkflowClient,
  WorkflowOptions and WorkflowInterface, and a call on an implementation
  the caller allocated itself (`GET /local`) stays local.

**Why it is not fixed in this round.** A sound seam must know that a
receiver came from `newWorkflowStub` or `newActivityStub`, and not from an
injected bean of the same interface, which is a local call. On master,
`internal/classfile` tracks neither local variables (that arrives with
`jago/t33-filter-registration`) nor call results. The fixture's
`var flow = client.newWorkflowStub(…); flow.run(…)` goes through a local.
A seam built on the interface's annotation alone would turn the injected
case into a false "remote", so it would not be honest. This is part of
🎯T38. It should be built on T33 once T33 lands, by adding a call-result
value to `Ref.Recv`.

### E9

8 entry points (7 HTTP, 1 Kafka), all unconfirmed; email item E10, the
ownership-gap count, is covered here too.

**Not fixed. This is the summary of the items above, not a separate
fault.** `finishReport` (cmd/jago/honesty.go) marks every operation
unconfirmed whenever any gap remains (class E). For the owner's service to
get verdicts, every gap source must close. The public sources still open
after everything held lands, plus T43:

1. **The OTel WebMvc6 provider (🎯T44).** On the OTel fixture it is the
   one starter line left, and the whole report is `status: incomplete`
   with `GET /telemetry — unconfirmed`.
2. **The in-house logging starter (E3),** unless it is inactive.
3. **Temporal providers refused because of `spring.temporal.workers`,**
   if the service sets it (R3b).
4. **The reference configuration, which only the owner can give.** Since
   T32 and T35, a Spring property is decided only against the
   configuration the service starts with. Without it, the report names the
   properties as the run's one configuration gap and says how to supply
   it:

   > Give the configuration the application starts with: --config-arg ARG (repeatable), --config-env KEY=VALUE (repeatable), --config-dir DIR (an empty directory means no other files).

   That configuration exists only on the work laptop.

Once the report is complete, the Kafka entry point will be "would not
convert". No pack models spring-kafka, and no target asks for one yet.
The HTTP entry points that start workflows will be "would not convert" on
WorkflowClient until 🎯T38.

The 124 → 123 gap count can be measured only on the work service. Each
public fault class behind it is itemised above.

## T43

The rule: a provider is judged only when Spring registers it.

- **Branch and base.** `jago/t43-inactive-providers` 475ebfab and
  1ed00f5f, from
  `jago/t35-conditions` 2d137f48. It uses `Index.ClassCondition`, so it
  must be rebased onto T35's reworked head when that lands.
- **Code.** `internal/spring/channels.go`: `registers`,
  `factoriesAutoConfigurationRead` and `conditionGatedRegistration`.
  `internal/spring/conditions.go`: `InactiveByOwnCondition`.
- **Test first.** `TestTryTelemetryProvidersAgainstJVM` was red (cv 5763)
  with WebMvc5 and WebFlux refused. The JVM registers only WebMvc6.
- **Green** (cv 5766):
  - `TestTryTelemetryProvidersAgainstJVM`. The fixture jar now packages
    `tomcat-embed-core`, as a real Boot servlet jar does, because the
    condition reads the packaged class path.
  - `TestTryInactiveProvidersAgainstJVM`. It is JVM-witnessed: lib.Gated
    and lib.Legacy are never run and not named. lib.Listener is run and
    stays named. lib.ByProperty is named without a reference
    configuration, and not named when the reference leaves `lib.on`
    unset.
  - `TestFactoriesAutoConfigurationIsReadOnlyByABootThatAsksForIt`. It
    uses the published Boot 2.7.18 and Boot 4 selector class files.
- **Seeded faults** (cv 5767, then all five in cv 5786). Each was caught on the intended
  assertion:
  - no rule;
  - every metadata key treated as condition-gated, which admits the
    listener;
  - an unknown condition treated as inactive, which admits ByProperty and
    WebMvc6;
  - the Boot 2.7 `spring.factories` read missed;
  - the provider's properties leaked into the configuration gap (cv 5786).
- **Gate:** green in cv 5787 on 1ed00f5f; see [T43 gate](#t43-gate).

## T43 gate

- **Gate 5770 (failed).** It ran on 475ebfab and found a real fault in
  this change. Judging providers through `ClassCondition` added their
  undecided properties to the run's configuration gap, so
  `TestTryConditionsAgainstReferenceAgainstJVM` counted two classes with
  conditions instead of one. 1ed00f5f fixes it with
  `Index.InactiveByOwnCondition`, which records nothing. That fault is now
  seeded fault five (cv 5786).
- **Gate 5782 (failed, not on a test).** `rt/security` hit the 10-minute
  test timeout at a load average of 125 to 147. That is a known limit
  under load (cvfile.baseline.json; cv 4547 failed the same way at load
  62.5), and this change does not touch `rt/security`.
- **Gate 5787 (green)** on 1ed00f5f (gate-tree 1c262dc6), with both
  starter classpaths set. `rt/security` took 435 s and `cmd/jago` 424 s at
  a load average of about 60 to 100. The quiet floor is 357 s (cv 5726,
  5733).

## What would close the rest, in order of the owner's unknowns cleared per unit of work

1. **Land T32–T35 after the review fixes, with T43 rebased on T35.** This
   clears R2a, R2b, R3b, R5 and R6, and three of the four OTel starter
   lines left after v0.8.0. The
   owner then reruns with `--config-dir` (and `--config-arg` or
   `--config-env` as the service starts).
2. **🎯T38's seam** (on T33's local-variable tracking) and the T38 client
   model. This clears most of the 205 Temporal shared blockers and the 7
   WorkflowClient-first entry points.
3. **🎯T44, the OTel servlet filter.** This needs the owner's choice
   between modeling the spans and an approved loss of tracing.
4. **The in-house logging starter (E3).** The next work run will show
   whether T43 already drops it.
