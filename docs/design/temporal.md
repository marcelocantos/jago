# Temporal: converting operations that use the Temporal SDK

Written on 18 December 2026 for 🎯T34 and the targets under it
(🎯T37 to 🎯T42). [principles.md](principles.md) section 8 names the
Temporal SDK as a library that needs explicit accommodation; this note
says how. Evidence is marked by kind: **measured** (run here),
**sourced** (read from a jar or the SDK source), **judgement**.

## 1. The library

The converted code runs on Temporal's official Go SDK,
`go.temporal.io/sdk`. jago does not reimplement Temporal.

| Question | Answer | Kind |
|---|---|---|
| Licence | MIT (`LICENSE` of `go.temporal.io/sdk@v1.53.0`: "The MIT License, Copyright (c) 2020 Temporal Technologies Inc."). Its own requirements are MIT, BSD or Apache (grpc, protobuf, gogo/protobuf, google/uuid, robfig/cron, nexus-rpc). No GPL. | sourced |
| Version | v1.53.0, the latest on 18 December 2026; it needs Go 1.26, jago is on 1.27.4. | sourced |
| Interoperability | A Temporal server is language-neutral: workflow and activity types are strings, payloads are `Payload{metadata, data}` protos, and any SDK's worker polls a task queue by name. A Go client can start a workflow a Java worker runs, and the reverse. **Measured** for this note's slice: `TestStartFromGoMatchesJVM` (rt/temporal) starts the fixture's `PublicFlow` from Go against a Java worker on the same 127.0.0.1 server, namespace and task queue, and gets the JVM's result and history (section 6). | measured |
| Testing | `go.temporal.io/sdk/testsuite`: `WorkflowTestSuite` runs workflows and activities in memory with no server (unit tests only: it writes no real history). `testsuite.StartDevServer` runs `temporal server start-dev`, downloading the CLI when no path is given. On the Java side, `temporal-test-server` 1.38 (already on the fixture's class path) is an in-memory server with a gRPC front end. | sourced |

**Which server the tests use.** Temporal's own dev server, in its
Docker image `temporalio/temporal:1.11.0` (CLI 1.11.0, Server 1.33.0),
run as `server start-dev --headless` with its gRPC port published on
127.0.0.1 at a port Docker picks; one fresh server per case, ready in
about half a second (`rt/temporal/temporaltest`). The brief for 🎯T38
named the CLI or a container; the container needs no installed tool.
The first slice ran the Java `temporal-test-server` through a launcher;
the dev server is the production server's code, so it replaced it.

## 2. The unit of migration

A Temporal service has three kinds of operation, and T32 already
inventories each as its own: the HTTP (or other) entry point that uses
`WorkflowClient`, each workflow type, and each activity type. They
convert separately:

- **A client operation** (`GET /start`) calls a stub of a
  `@WorkflowInterface`. That call is a remote call, like an outbound
  HTTP request: the closure stops at the stub and does not descend into
  the workflow's implementation. The workflow is another operation.
- **An activity type** converts when its method's closure does. It runs
  in a Go worker.
- **A workflow type** converts when its method's closure does and every
  call in it is deterministic (section 5). It runs in a Go worker.

**The cut is the task queue.** A task queue's pollers must all be able
to run every type sent to it: a Go worker polling a queue on which a
Java-only workflow type is scheduled fails those tasks ("unable to find
workflow type"). So a worker moves to Go only when every workflow and
activity type registered on its queue converts; until then the queue
stays on the JVM behind `jago hybrid`, and the Go binary starts no
worker for it. The client operations convert independently of where
the workers are. (judgement)

The thinnest slice is therefore `GET /start` in Go with `PublicFlow`
and `PublicGreeting` still on the JVM. It needs a Go client, the
workflow stub, the options and the payload converter, and no Go worker.

**Hybrid deployment (🎯T40, 🎯T39).** `jago try` and `jago build` apply
the same rule: a workflow or activity converts only when every type on
each of its task queues converts (the plan's queue fixpoint), so a
queue moves to Go whole or stays on the JVM whole. The generated binary
starts one worker per Go queue on the root namespace's client, once the
context is ready, as the starter's `WorkerFactoryStarter` does: each
activity registered under its type name and run on its bean, each
workflow under its type name and run by `rt/temporal.Run` on a new
instance of its class (the starter makes one per execution). At
startup it refuses by name a configuration under which the starter
would not register those types: `rt/temporal.ActivityDiscovery`
(`workers-auto-discovery`, explicit `spring.temporal.workers`,
`start-workers`) and `WorkflowDiscovery` (the workflow's package must
be under `packages` or `workflow-packages`, which the starter's class
path scan reads).

The binary answers `--jago.temporal-queues` with the task queues its
workers serve. `jago hybrid` asks only a binary whose build tags carry
the probe marker of a version that knows the question (`cut.ProbeTags`:
`jago_probe_1` answers Kafka, `jago_probe_2` adds the Temporal queues),
read from the binary's build information without running it; a
probe-tagged binary refuses any `--jago.` question it does not know
(exit 2) instead of starting the service. `jago hybrid` starts the Java
service with internal/cut's `TemporalCut`, a `WorkerPlugin` the starter
applies to every worker: the worker of a cut queue is built and its
types registered as usual, but never started, so the JVM does not poll
it, and it logs `jago: Temporal task queue <q> runs in the Go binary;
the Java service does not poll it`. A cut queue the starter never
builds a worker for stops the Java service at startup.

The binary also answers `--jago.temporal-replay [--namespace=NS]
[--workflow-id=ID] FILE...`: it replays each history (Temporal's JSON
form) against its converted workflows with the Go SDK's
`WorkflowReplayer`, using the payload and failure converters its workers
use, and exits 1 naming the file and the fault when one does not replay.
The Go SDK matches a command to its event by type, and an activity by
id and type alone (`isCommandMatchEvent`, v1.53.0), so a workflow that
scheduled an activity with another input, or completed with another
result, would replay cleanly. `rt/temporal.Replay` records what the
workflow did through interceptors and compares it with the history.
Each scheduled activity, in order: the
`ScheduleActivityTaskCommandAttributes` the SDK sends are rebuilt from
the activity options and header in force at the call, the task queue
defaulting to the workflow's own (from `WorkflowExecutionStarted`),
then normalised as the server normalises a command before recording it
(Temporal Server 1.33.0, `chasm/lib/activity/validator.go`: timeouts
deduced and capped by the run timeout, then the heartbeat capped by the
start-to-close timeout; `retrypolicy.EnsureDefaults`: 1s, coefficient 2,
a maximum interval of 100 initial intervals), and every field is
compared with the event's. The copy is pinned to that server
(`normalisedFor`): `TestNormalisationMatchesTheServer` fails when
`temporaltest.ServerVersion` moves, and `TestImageRunsServerVersion`
asks the image's server for its version, so a new server makes the
copy be checked again. The fields not compared are named
with why (`rt/temporal/replay_activity.go`): the eager-execution request
(not recorded), the event's completed-task id (bookkeeping), the
activity id (the replayer's own match) and the input (compared by data
and encoding); `TestActivityFieldsAccounted` fails on a field a new API
version adds to either message. The live comparisons replay the JVM's
histories with every field equal, which checks the normalisation
against the server. Then the outcome: the
result payload byte for byte, or the failure at each cause depth
(the kind of failure info and every field of it, the detail payloads
by data and encoding, the message and source; not the stack trace).
A history that closes any other way is refused by name. A history file
holds neither the namespace nor the workflow id, and the Go replayer
stands in placeholders: `--namespace=` and `--workflow-id=` name them
for the files after them, and any fault, the replayer's own or the
comparison's, says when the workflow read one that was not given.
`internal/build`'s `TestGeneratedTemporalServiceMatchesJVM` replays
the JVM's own histories through it; `TestWorkflowFromGoMatchesJVM`
seeds another result, another failure, another activity input (the
namespace passed to an activity) and a branch on the workflow id, each
caught; `TestSameFailure` and `TestMatchesActivities` hold each field
of the comparison (an activity on the workflow's queue against one
recorded on `payments`, a 1s start-to-close against 1h).

## 3. Interfaces, annotations and type names

| Java | Go |
|---|---|
| `@WorkflowInterface` interface | the translated Go interface, plus a generated stub type `<I>WorkflowStub` that implements it through `rt/temporal.Client` (eager code generation, not `reflect.MakeFunc`: every method and type name is known at build time) |
| `@WorkflowMethod(name=…)` | the workflow type name: `name`, or the interface's simple name. The stub passes it to `ExecuteWorkflow`; a Go worker registers the adapter with `RegisterWorkflowWithOptions(fn, workflow.RegisterOptions{Name: …})` |
| `@ActivityInterface(namePrefix=…)` + `@ActivityMethod(name=…)` | the activity type name: `name`, or `namePrefix` + the method name with its first letter upper-cased. Registered per method with `RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: …})` |
| `@WorkflowImpl(taskQueues=…)`, `@ActivityImpl(taskQueues=…)` | which worker registers the type (section 4) |
| `@SignalMethod`, `@QueryMethod`, `@UpdateMethod`, `@UpdateValidatorMethod` | refused by name until each is recorded (🎯T41) |

The type names are computed once, by `temporalCandidates`
(internal/spring/temporal.go, T32), and the generator takes them from
there, so the inventory and the code cannot disagree. Whether they
match on the wire is not reasoned but measured: the history records
`workflowType.name` and `activityType.name`, and the oracle compares
them (section 6).

A workflow method runs as a Go function
`func(ctx workflow.Context, args …) (R, error)` that creates a new
instance of the translated `@WorkflowImpl` class (the Java SDK makes one
per execution) and calls the method on a jago logical thread
(`rt/java.Thread`) that carries the `workflow.Context`. `Workflow.*`
statics are modeled with `thread: true` and read the context from the
thread, so translated code never passes a context explicitly. An
activity method runs as `func(ctx context.Context, args …) (R, error)`
on the activity bean, with a logical thread carrying the activity
context. A Java exception that leaves either becomes an
`ApplicationError` whose type is the Java class name, as the Java SDK
reports it; that mapping needs its own fixtures (🎯T40).

## 4. Client, options and the starter's wiring

| Java | Go (rt/temporal) |
|---|---|
| `WorkflowServiceStubs` + `WorkflowClient` beans | `temporal.Client`, wrapping `client.Dial` with `HostPort` = `spring.temporal.connection.target`, `Namespace` = `spring.temporal.namespace` (default `default`), `DataConverter` = rt/temporal's (section 6), and `Identity` in the Java form `pid@hostname` (Go's default adds a trailing `@`, which the history records) |
| `WorkflowOptions.newBuilder()…build()` | `temporal.WorkflowOptions`, a value built by the modeled builder; `build()` maps it to `client.StartWorkflowOptions` |
| `setWorkflowId`, `setTaskQueue` | `ID`, `TaskQueue` (the slice) |
| any other `WorkflowOptions.Builder` setter | refused by name at the call until its effect on the start request is recorded (🎯T38) |
| `client.newWorkflowStub(I.class, options)` | `client.NewWorkflowStub(I_class, options)`, which builds the stub jago build generated for `I` (`<I>__temporalStub` in `jago_temporal.go`, registered by class with `temporal.RegisterWorkflowStub`) |
| `stub.method(args)` on a `@WorkflowMethod` | `client.Call(options, typeName, args…)`: `ExecuteWorkflow`, then `Get` into the result: synchronous, as the Java stub is. The type name is the annotation's `name`, else the method's simple name |
| `Workflow.newActivityStub(I.class, ActivityOptions)` | `temporal.NewActivityStub`, which builds the generated `<I>__temporalActivityStub`; each method calls `ActivityStub.Execute`, `workflow.ExecuteActivity` with the Java SDK's activity id (🎯T39) |
| `ActivityOptions.Builder` setters | `setTaskQueue`, `setStartToCloseTimeout`, `setRetryOptions` (with `RetryOptions.setMaximumAttempts`), each recorded; the rest refused by name |

**The failure-type note is the client's alone.** jago try notes on
every converted `@WorkflowMethod` stub call that a failed start or run
throws `RuntimeException` where Java throws `WorkflowFailedException`
and its kin. `Workflow.newActivityStub` calls carry no such note, on
purpose: in workflow code an activity's failure is the Java SDK's own
`ActivityFailure` with its cause (`failures_java.go`, recorded), so
there is no difference to name. `Workflow.newLocalActivityStub` is
refused, so it needs none.

**Bean wiring.** The starter's beans become `beans` entries in
`packs/models/temporal.yaml` (runtime-packs.md, "Beans and conditions a
pack provides"): the client is built from `$env`, and the worker
factory, when a Go worker exists, is started after the context is ready
(`spring.temporal.start-workers`, default true) and shut down with
`close`. Workers come from T32's decided facts: for each task queue
whose types all convert, one `worker.New(client, queue, …)` and a
registration per workflow and activity on it. A fact T32 leaves
undecided keeps its operation unconfirmed; no worker is started on a
guess.

**The starter's guard.** The starter registers its client only when
`${spring.temporal.test-server.enabled:false} ||
'${spring.temporal.connection.target:}'.length() > 0` holds
(`@ConditionalOnExpression`). jago evaluates such expressions in Go
in Boot's order: every `${…}` in the whole text is substituted first
(leniently, as `Environment.resolvePlaceholders` does), and only then
is the result parsed, as a strict subset of SpEL with SpEL's
precedence (`or`, `and`, one relational operator, unary `!`/`not`/`-`,
literals, `.length()`). A placeholder on the side `||` or `&&` would
skip still has to substitute into valid SpEL, as on the JVM, and `!`
binds tighter than `>`. The template must parse with placeholders
standing for values, or it stays opaque, a build question as before; a
substituted text outside the subset is an error at start, never a
guess (rt/wiring/expression.go, held to Boot 4.0.2's
`OnExpressionCondition` on 71 recorded cases, a property value that is
itself SpEL among them). So the client bean is
registered exactly when the JVM registers it, and `jago try` refuses a
configuration with no target (`slice.NoTarget`): the operation would
fail on the JVM too.

**The supported region.** `spring.temporal.connection.target` is
constrained to `host:port`: the value `local` (the starter's in-process
test server) is refused at startup by name, because the Go binary has
no in-process server. `spring.temporal.test-server.enabled=true` is
refused the same way. TLS, API keys and `connection.*` beyond `target`
are refused by name until modeled. A `DataConverter`,
`WorkflowClientOptions` or `WorkerFactoryOptions` bean the application
defines is refused by name: it changes payloads or wire behaviour the
pack does not reproduce.

## 5. Determinism

Workflow code is replayed from history, so every decision it makes must
be a function of the history. Java and Go SDKs impose the same
discipline; jago enforces it statically and again at run time.

**Translated** (inside a workflow's closure), each recorded against the
JVM's history by `rt/temporal`'s `TestWorkflowFromGoMatchesJVM`:
computation over the JDK packs (rt/java keeps Java's semantics,
including `HashMap` iteration order, so no Go map order leaks in);
`Workflow.newActivityStub` with `ActivityOptions` (task queue,
start-to-close timeout, retry options with a maximum attempt count);
`Workflow.currentTimeMillis` → `workflow.Now` (input `time`: on both
SDKs the first workflow task's start as the history records it, and
replaying a JVM history through the Go workflow computes the JVM's
value; the run-dependent result keeps that case out of the history
comparison); `Workflow.getInfo` (the
namespace, workflow id, run ids, type, task queue and attempt);
`Workflow.getLogger`, replay-aware as the Java SDK's
`ReplayAwareLogger` is: silent while the workflow replays, asked of the
calling thread at each call, so a logger made in a static initialiser
works. `Workflow.sleep(Duration)`, `Workflow.sleep(long)` and
`Workflow.newTimer(Duration)` (🎯T46), recorded the same way, including
a timer before an activity, an activity before a timer, a zero
sleep, two sequential timers, a timer on either side of an activity,
and two timers outstanding at once. A client cancellation during a
sleep cancels the execution in the same task that cancels the timer,
as the JVM's does. The server does not schedule another workflow task
for `TimerCanceled` alone. `Async` and `Promise` are 🎯T41's, except `Promise.get`, which
is the wait on a timer.

**Timers.** Both sleep overloads and the one-argument `newTimer` run
on `workflow.NewTimer`. `workflow.Sleep` is not used: it starts the
timer with summary `"Sleep"`, and the Java SDK's sleep writes no user
metadata (a fresh `TimerOptions` builder leaves summary null, and
`makeUserMetadata` returns null when both summary and details are
null). A non-positive duration completes immediately and consumes no
id, as the Java SDK's `newTimer` does. A positive duration consumes
one id from the same counter as activity ids.

The Go SDK (v1.53.0) names a timer with the command's event id and
gives no way to set it. `javaRequests`, the worker's gRPC interceptor,
rewrites an outgoing `StartTimer` and `CancelTimer` to the Java UUID
and translates `TimerStarted`, `TimerFired` and `TimerCanceled` back
to the event-id string before the SDK matches them. The counter is
not stored with the command: storing it would count the same command
twice when those events come back. A timer the workflow sends is
given the id it drew. Replay does the same translation in process
(`translateTimerIDs`), because `WorkflowReplayer` does not go through
gRPC. A history file has no record of a draw that never became an
event, so replay requires each stored id to be the UUID for the slot
the events count, and leaves a different id untranslated. A seeded
change fails naming that id. The JVM's `WorkflowReplayer` checks the
same equality.

`newTimer(Duration, TimerOptions)` stays unmodelled: a summary is
user metadata the one-argument call does not write.

**Activity ids.** The Go SDK matches a replayed command to its history
event by activity id, so a Go workflow must name its activities as the
JVM does: `WorkflowStateMachines.randomUUID`, a name-based (version 3)
UUID of `<originalExecutionRunId>:<counter>`, one counter per
execution, shared with timers. `rt/temporal`'s stub does the same, and
`temporaltest` checks every activity id and timer id in a recorded
history against that derivation. The set is every counter value up to
the number of events, not the slot; a timer in the wrong slot still
has the form, and replay is what rejects it.

A timer drawn while the workflow context is already cancelled
consumes a counter slot and sends no command. Java's `newTimer`
calls `WorkflowStateMachines.randomUUID` before
`WorkflowStateMachines.newTimer`, and an already-cancelled scope
drops the command (`TimerStateMachine.cancelStartTimerCommand`)
before the task's commands are collected. The Go SDK would send
`StartTimer` and `CancelTimer` for that call, so `NewTimer` does not
call it: it draws the id, and `Promise.get` throws `CanceledFailure`
("Canceled by request") at once. Only a cancellation drops it; a
deadline does not. The dropped draw is not queued and is not an
event, so a counter taken from the history cannot see it. A timer
that is sent takes the id the workflow drew. The queue is that
task's sent draws, and draw order is command order. An activity
scheduled after that draw takes the next id, because the stub draws
from the same counter.

No timer is sent after a skipped slot. Root cancellation is
irreversible, and detached scopes are not modelled, so a cancelled
draw ends the task's timer commands. A timer drawn after that
cancellation is not queued. The queue belongs to the current task
token. A poll or a completion response that registers a new token
drops it, and drops the ids of commands that task rewrote but the
server never accepted. A retried completion of the same token keeps
both. A started event's id must be the UUID for the slot the events
count. The one exception is a strictly later slot, a draw that was
dropped and never sent. Any other difference fails by name: trusting
the id the rewrite just stored would let a stale queue id match
itself.

**The rule: provenance.** A value workflow code reads must come from
the workflow's history: its arguments, its activities' results and
what `Workflow` reports, constants, and the objects it allocates and
computes from these. Every other source differs between a run and its
replay, and is refused: the clocks and randomness; the process's
environment (`System`, `Runtime`, the default locale, zone and
charset); identity (an identity hash, so the default `hashCode` and
`toString`, and `Enum.hashCode`, which the JDK takes from identity: a
`HashMap` keyed by an enum iterates in a different order in each
process); state shared beyond the execution (statics that are not
constants, Spring beans); I/O; and other threads. The lists below are
that rule spelt out member by member. Implicit uses the closure cannot
see (a `toString` of an operand whose class is not known, a
`HashMap`'s internal hashing) are caught at run time: rt/java's identity hash panics by
name on a workflow's thread, failing the workflow task, never
replaying differently (`TestWorkflowThreadRefusesNondeterminism`, and
`TestWorkflowFromGoMatchesJVM` replaying a workflow that hashes an
identity key).

**Process defaults are marked at their source.** A process default is
a value the program takes from its host: the default locale and zone,
the time zone database, a log level, a system property, an environment
variable. In the runtime, every function that reads one calls
`java.ProcessDefault`, naming what it reads. `internal/rtgraph` holds
that to a closed set: it type-checks the runtime from source and
classifies every package outside it as pure, as a list of named pure
objects (`time.Duration`'s methods, `os.Exit`, `runtime.Gosched`;
`context` but its timeouts and deadlines, `sync` but `Pool`, `reflect`
but addresses and reflective calls, `weak` but a pointer's value), or
as reading the host; a package it does not classify is an error, so a
new import is classified before it is used. A package variable counts
by its initialiser (`var home = os.Getenv("HOME")` reads the host),
and `time.Unix` counts as pure only when its result is converted at
once (`.UTC()`, `.In(z)`, `.Unix()`): its zone is the host's.
`TestWorkflowReachableCodeReadsNoHost` walks every runtime function a
workflow-reachable model member's Go may run, following interface
calls to every implementation in the workflow packages (`rt/java`,
`rt/log`, `rt/temporal`, `rt/json`), and stops at the mark and at the
sinks (`rt/log.Logger.Log`: logging writes, it decides nothing); every
host read it finds must be marked or listed with why
(`rt/log.GetLogger`'s registry, `rt/java.goroutineID`; `Same`,
`ArraysDeepToString`, `monitorOf` and `collectionsReverseOrder`, which
use an address or a weak pointer only as a key or for identity; `As`
and `storeElem`, which call a generated `As_<Interface>` view), and every
function it reaches must be in the workflow packages. From the source,
`packs` derives `workflow: forbidden` for each model member whose Go
reaches the mark through static calls only (`packs/process_defaults.txt`,
which `TestProcessDefaultsAreCurrent` holds to the source;
`TestMemberGoTargets` pins each template form, `TestProcessDefaultMarks`
the real marks), and the refusal names what it reads. Interface calls
are not followed for the marks: doing so marked 448 members, among
them `String.split`, `Map.of` and every log call, since some
implementation of an interface they call reads a default; a dynamic
call is held at run time instead, where the mark panics by name on a
workflow's thread. A member that comes to read a default is refused
without anyone marking it. Today that refuses `Logger.isTraceEnabled`
to `isErrorEnabled` (the level: a replay-aware logger reports every
level off while replaying, a plain one follows configuration), the
no-argument `toUpperCase` and `toLowerCase`, `String.format`,
`formatted` and `printf`, `new Formatter()` and its `format` (`%t`
reads the zone), `DateTimeFormatter.ofPattern(String)`,
`Date.toString`, the zoned `now()`s, and `ZoneId.of` (a region reads
the host's time zone database, which a JVM ships in its own build);
plain log calls convert, since what is logged is not a value the
workflow reads, but logging a `Date` fails on a workflow thread, where
its conversion reaches the mark. A timed wait for a lock or a
condition reads the clock and is marked too.

**Implicit conversions are checked by the operand's class.**
Concatenation, `String.valueOf(Object)`, `StringBuilder.append(Object)`
and `Objects.toString` call the operand's own `toString`, which no
member reference names. javac 9 to 18 passes each concatenated operand
to the `StringConcatFactory` site with its static type; current javac
(and 17u since JDK-8273914) converts it first through
`String.valueOf(Object)`. The closure checks each converted operand as
if its `toString` were called, on the class the bytecode shows: an
allocation's or a constant's (exact), or the bound a parameter, a cast,
a field, a call or an array's component declares
(`classfile.Ref.ArgTypes`, tracked through locals in a straight-line
run; a parameter's wherever its slot is never stored to, a join and a
catch handler included, whatever is stored to the slots after it; a cast's replaces any bound but an exact class, since javac
casts down to what the use needs). `value + new Date(0L)` and `value + dateField` are
refused as `Date.toString`, as are `"" + d` for a `Date d` parameter,
`"" + a[0]` for a `Date[] a` and `"" + (Date) c`; `value + new Box()` as `Object.toString`
(an identity). An erased generic result is declared `Object`, which
bounds nothing, so `value + list.get(0)` converts at try time and is
held at run time. A method with a subroutine (`jsr`, `ret`) follows no
local variable at all; javac has not emitted one since Java 6, so this
costs nothing in practice.

The JVM harnesses run with `-Duser.timezone=UTC -Duser.language=en
-Dfile.encoding=UTF-8`, what the Go runtime answers unconfigured,
checked by a JVM run of `new Date(0).toString()`.

A reference comparison of two Strings (`if_acmpeq`/`if_acmpne`)
converts where the JVM's answer is fixed: both operands interned
constants sitting on the stack (`ldc`, or a `static final` String
with a ConstantValue), or one operand `null` on the stack. A
computed String against a constant or another computed one is
refused by name. An operand whose type is unknown after a join is
left to the translator (🎯T47). This check is on every closure, not
only workflows.

**Refused by name** at the place, when reached from a workflow method
(`internal/closure/workflow.go`, `TestTryTemporalWorkflowDeterminism`
with one case per rule, each seeded out and caught):

- members and types marked `workflow: forbidden` in the JDK packs:
  `Thread`, `ThreadLocal`, every executor, `CompletableFuture`,
  `Future`, locks, latches and semaphores, blocking queues; the `now()`
  of every `java.time` type, `Clock.system*`, `ZoneId.systemDefault`;
  `SecureRandom`, `UUID.randomUUID`, `System.identityHashCode`;
  `Object.hashCode`, `Object.toString` and `Enum.hashCode` (identity),
  also where a class inherits them: a kept class's member inherited
  from a JDK type resolves to that type's model entry and its mark;
- the platform list in the profile, modelled or not: the packages
  `java.io`, `java.nio`, `java.net`, `java.sql`, `javax.sql`,
  `java.rmi`, `javax.net` and `java.lang.management` (but
  `java.nio.charset`: charsets are values; and `java.io.Serializable`,
  `java.io.ObjectStreamConstants` and `java.io.Serial`, which name no
  I/O: 🎯T50. Concatenating a Serializable is checked by that
  declared type, whose `toString` is not known statically, so a
  `Date` held as Serializable converts at try time and is held at
  run time, as an `Object` is); `System` (but
  `arraycopy`), `Runtime`, processes, `Timer`, `Random`,
  `SplittableRandom`, `ThreadLocalRandom`, `Calendar`, `TimeZone`;
  `Math.random`, `new Date()`, `TimeUnit.sleep`, and the system-property
  readers `Integer.getInteger`, `Long.getLong` and `Boolean.getBoolean`;
  `Locale.getDefault` and `Charset.defaultCharset`;
- the Temporal workflow API jago does not model, each with its reason
  (🎯T41, `workflowTemporal`): `Async`, `Promise` except `Promise.get`;
  child and external
  workflow stubs; search attributes and memos; `Workflow.await`;
  dynamic handlers (`registerListener`); local activities;
  `newTimer(Duration, TimerOptions)`; `Workflow.randomUUID` and `newRandom`, until
  Java's seeding is reproduced and recorded; continue-as-new; side
  effects and version markers;
- a signal, query or update handler, or an update validator, on the
  workflow interface or class, refused once where its annotation is
  written: the Go worker registers the workflow method alone, so a
  signal would never reach the workflow, a query would fail with an
  unknown type and an update would be rejected (🎯T41). The client side
  already refuses a call of such a method on a stub (section 3);
- every framework family but Temporal's own, logging and the pure
  value libraries (Jackson, Lombok): the others are I/O or a bean's
  state, which workflow code reaches only through activity stubs;
- `synchronized` blocks and methods, and writes to static fields
  outside the class initialiser;
- reads of static fields, except a `static final` primitive or
  `String` (set once by a class initialiser, which the profile walks for
  a kept class), an enum constant, the compiler's synthetic statics
  (enum switch maps, an enum's values, the assertion flag), a `static
  final` slf4j `Logger` (it decides nothing; `Workflow.getLogger`'s is
  replay-aware) and a JDK constant. An activity or a bean may change a
  static, or the contents of a `static final` collection, between a run
  and its replay;
- a workflow class Spring would not leave plain: the starter makes each
  execution's instance with `createBean`, so a constructor with
  parameters, an injection or lifecycle annotation on a field or
  method, a Spring supertype, or any registered `@Aspect` is refused.

The public fixtures for these refusals are the Temporal Java SDK's own
samples (cmd/jago/testdata/temporal-samples, `TestTryTemporalSamples`):
the Spring Boot module's update and Kafka samples unchanged, and the
core `HelloQuery`, `HelloChild`, `HelloAsync` and
`HelloTypedSearchAttributes` registered through `@WorkflowImpl`. A
workflow class need not be under the component scan: the starter finds
it by its own class path scan over the workflow packages, which the
registration's facts hold.

The mechanism is a profile on the closure walk for operations of kind
`workflow`. Belt and braces: `rt/temporal.Run` binds the workflow's
logical thread (`java.BindWorkflow`), on which rt/java's clocks,
randomness, thread start, scheduled executors and timed futures panic
with a named fault, so a gap in the static list fails the workflow task
loudly and never replays differently. A workflow that replays
differently is caught by the Go SDK's own replayer, run over
JVM-recorded histories in `rt/temporal` and through the generated
binary (`--jago.temporal-replay`).

**Set aside in the comparison.** `workflowTaskCompletedEventAttributes.
sdkMetadata` is the SDK's own record of the flags and language it ran
with, so it differs between the Java and Go SDKs by construction. The
Go replayer replays the JVM's histories, Java metadata and all; whether
the JVM replays a history a Go worker wrote (a queue moved back to
Java with executions in flight) is not tested. The history size
the server records after it follows. Each Go worker's workflow-task
requests are otherwise the JVM's: an empty worker version (the Java
SDK sends no build id) and the sticky queue named as the Java SDK names
it (`<identity>:<uuid>`).

## 6. Payloads

Both SDKs try the same chain in the same order: null (`binary/null`),
`byte[]` (`binary/plain`), protobuf JSON, protobuf binary, then JSON
(`json/plain`). The last link differs:

- Java's `JacksonJsonPayloadConverter` is Jackson 2 with
  `WRITE_DATES_AS_TIMESTAMPS` off, `ADJUST_DATES_TO_CONTEXT_TIME_ZONE`
  off, `JavaTimeModule`, `Jdk8Module`, and field visibility `ANY`
  (private fields are properties, getters are not needed). (sourced:
  `javap -c` of `JacksonJsonPayloadConverter.newDefaultObjectMapper`,
  temporal-sdk 1.38.0)
- Go's `JSONPayloadConverter` is `encoding/json.Marshal`, which escapes
  `<`, `>`, `&`, U+2028 and U+2029, writes `1.0` as `1`, and names
  fields its own way. (sourced) So the stock Go converter does **not**
  produce Jackson's bytes.

rt/temporal therefore installs its own `json/plain` converter that
writes and reads with `rt/json` under Temporal's mapper configuration,
from the value's `rt/json` type. Null is `binary/null` with empty data,
as Java writes it. A value whose type has no recorded fixture is
refused by name, never encoded with `encoding/json`.

Proof, in two layers:

1. **Pack fixtures.** The recorder runs
   `DefaultDataConverter.newDefaultInstance().toPayload` on the real JVM
   for a list of values (strings with HTML characters, line separators,
   controls and supplementary characters; null) and writes encoding,
   metadata and data bytes to `rt/temporal/testdata/fixtures`. The Go
   test encodes the same values and must produce the same bytes, and
   decode the Java bytes to the same values. Beans and the JDK types
   join when the witness can read Temporal's mapper (field visibility
   differs from Spring's, so Spring's witness output is not reused).
2. **Histories.** The oracle compares every payload in the history
   byte for byte with its metadata, so a converter difference on any
   real operation is a named difference, not a guess.

## 7. How the oracle proves a converted operation

The observable result of a Temporal operation is the HTTP exchange
plus what the Temporal server recorded. The oracle gains a channel,
**workflow** (contract in [oracle.md](oracle.md)):

- **Dependency.** A Temporal server per case, fresh, bound to 127.0.0.1
  on a port chosen at run time; stands receive `${TEMPORAL_TARGET}` and
  `${TEMPORAL_NAMESPACE}`. The dev server in Docker (section 1).
- **Observation.** After each step, the oracle waits (bounded) until
  every execution started in the case is closed, lists them, and reads
  each history with `GetWorkflowExecutionHistory`, from outside both
  implementations.
- **Record.** Per execution, in start order: workflow id, workflow
  type, task queue, input payloads; then the events in order, each with
  its type and the attributes that are behaviour: activity type, task
  queue, input and result payloads, timeouts and retry policy as
  scheduled, timer durations, failure type and message, the completion
  result.
- **Compare.** Exactly, after noise. Noise is a field on which two JVM
  runs differ, and it must be on the pinned list
  `temporaltest.NoiseFields` (event times, run ids, request ids,
  identities, sticky queue names, the Java activity id and timer id), or the
  comparison fails: a flaky run cannot hide a payload or a timeout.
  Each noise field keeps its form in every run (an identity is
  `pid@host`; request ids and sticky queue suffixes are random UUIDs;
  an activity id and a timer id are the Java SDK's name-based UUID; event times are in
  order and inside the run's window, from before its server started to
  after its history was read). Sticky task-queue names are noise of
  that kind: each is checked to be `<identity>:<uuid>`, not compared.
  Set aside, and listed as not compared (`temporaltest.SetAside`), are
  only a failure's stack trace and a completed workflow task's
  `sdkMetadata` (the SDK's name, version and its own replay flags,
  which each SDK numbers for itself and a Go worker must write as the
  Go SDK reads them back): they name the implementation, not its
  behaviour. The event
  type sequence is compared exactly, so an extra workflow task, a
  marker or a missing timer is a difference.

The slice's proof is the oracle run of the fixture with `GET /start`
and the activity in Go behind `jago hybrid` and the workflow on the
JVM: HTTP and history equal to the JVM's. Until the oracle has the
channel (🎯T42, owned by the oracle maker), three tests make the same
claim with the same projection (`temporaltest.Compare`):
`TestStartFromGoMatchesJVM` and `TestActivityFromGoMatchesJVM` in
rt/temporal for the runtime (each with seeded faults, each caught), and
`TestGeneratedTemporalServiceMatchesJVM` in internal/build for jago
build's output: the generated binary serves `GET /start` and runs the
workflow and the activity, and the JVM service, started with the
arguments `jago hybrid` gives it (`cut.Launch`), polls neither queue.
The history shows the binary's process took every workflow and activity
task and the JVM logged the cut of each queue; a seeded run without the
cut fails that check. `TestWorkflowFromGoMatchesJVM` holds the workflow
worker the same way.
They run on dev servers in Docker, so they opt in with
`JAGO_TEMPORAL_E2E=1` (`cv -d temporal-test`).

`historySizeBytes` is compared exactly after re-encoding each earlier
event with only the listed run-dependent fields fixed: the identities
(and the sticky queue named after one), and the event times'
nanoseconds, whose varint is four or five bytes by the clock
(measured: 765644989 against 221654304 made two runs differ by two
bytes). Set-aside stack traces are cleared. No other field, and never
a payload, is touched, so a real change of a byte or two beside that
gap is caught (seeded in `TestCompareRecordedHistories`).

## 8. Order of work

| Target | What | Depends on |
|---|---|---|
| 🎯T37 | rt/temporal: client, workflow options, stub support, Jackson-faithful payload converter, recorder, and the JVM-referenced start test | — |
| 🎯T38 | packs/models/temporal.yaml: the client seam and the beans; the closure treats a workflow stub call as remote; the generator emits stubs; `GET /start` would convert | T37, T32 |
| 🎯T42 | oracle: the workflow channel and the Temporal dependency; `GET /start` replays green with its history | T38 |
| 🎯T40 | activities in Go: activity stub, options, worker registration, error mapping | T37, T42 |
| 🎯T39 | workflows in Go: determinism profile, replay of JVM histories, the queue-level cut | T40 |
| 🎯T41 | signals, queries, updates, child workflows, `Async`, search attributes | T39 |
