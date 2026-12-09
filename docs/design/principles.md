# Design principles

Decisions taken on 10 December 2026, after the strategy report. Where
this file and [../research/strategy.md](../research/strategy.md) differ,
this file governs. None of it has been built; the measurements behind it
are in [../research/measurements.md](../research/measurements.md).

## 1. What is carried over from the strategy

- **The unit of migration is the operation**: one entry point (a
  request, a scheduled job, a message) with its transaction, the object
  identities it relies on and its external effects. It converts whole or
  stays on Java whole.
- **Lanes.** Each unit takes the highest lane that verifies: lifted
  idiomatic Go; Spring-aware conversion onto a Go runtime; faithful
  source translation; faithful bytecode translation; residual (a
  Java-owned operation, or a refusal).
- **Real Spring is a witness, not the specification of the output.** It
  is run at build time to observe what it decides. It does not tell what
  the app decides per request.
- **One independent oracle.** The original JVM is the only authority.
  Makers never grade their own work.

## 2. The inputs

The only thing the transpiler needs fixed is the universe of code.
Configuration is never baked by necessity.

1. **The built application**: classes, dependency jars, packaged
   resources.
2. **A declaration of anything outside it that can supply code**: plugin
   directories, scripts, remote class loading. Brought in or refused.
3. **Reference configurations that must work** (for example dev, staging
   and prod). They are points the supported region must contain. The
   build fails if one falls outside it.
4. **The decisions file** (section 5).

The output is a Go codebase and an explicit statement of the supported
configuration region. Both are a deterministic function of these inputs
and the transpiler version.

## 3. Decision points and the supported region

"Structural" is not a property of a configuration key. With the
classpath fixed, every selector has a finite domain, a class-name value
included: it can only name a class that is present. What limits freedom
is what can be converted.

Each decision point is in one of three states:

| State | When | In the Go binary |
|---|---|---|
| Free | Every alternative is convertible | Runtime switch |
| Constrained | Some alternatives are unsupported or unwanted | Allowed set checked at startup; refuses outside it |
| Fixed | One allowed value | Folded away |

The region is as large as the transpiler's envelope allows and grows as
runtime packs are added. Narrowing it is an opt-in way to shrink the
binary and simplify the code.

The test for "does this key matter" is whether it changes the code that
must be present in the binary, not whether it changes what the JVM
happens to load or call. The JVM loads lazily, so its load set follows
execution.

## 4. Guarded wiring

Bean wiring is not folded. It is Spring AOT with the conditions left in:
an ordered list of candidate bean definitions, each behind a guard over
properties and over which beans are already registered.

- The candidate list and its order are static once the classpath is
  fixed.
- Declarative conditions become guard formulas read from their
  annotations.
- Classpath conditions fold.
- A single-point region collapses the guards to straight constructor
  calls.

Definition-phase code that reads configuration programmatically (custom
conditions, registrars, post-processors) is the ragged edge. Each is
translated to run at Go startup, or the keys it reads are constrained.

## 5. The decisions file

Judgement lives in a per-app file of decisions that the deterministic
layer consumes. Nothing is decided by editing generated output.

- The transpiler never guesses. At each open decision point it stops
  with a named, structured question.
- Each decision carries a fingerprint of the code it concerns. When that
  code changes, the decision is void and the question returns.
- An agent proposes; the owner approves or delegates by policy.

| Decision | Risk | What makes it safe |
|---|---|---|
| Constrain a key to an allowed set | None to correctness | Enforced at startup |
| Drop a unit to a lower lane | None | Lower lanes are faithful by construction |
| Keep an operation on Java | None | Nothing is converted |
| Supply replacement code | Real | Must pass the oracle before it counts |
| Assert a fact the transpiler cannot prove | Real | Checked at run time or covered by oracle cases |

The agent that makes a decision of the last two kinds does not accept
it.

Replacement code goes in one of two places, the first preferred: a patch
on the Java side, verified on the original JVM before any Go exists; or
a named Go shim that suppresses the generated unit.

Honesty rules:

- A decision made the same way across several apps is promoted into a
  rule or a pack and leaves every app's file.
- Decision count per app is a headline metric. "Fully automated" means
  the share of apps that convert with zero decisions, or with only the
  three risk-free kinds.
- An app's count only falls across transpiler releases unless its Java
  changed.

The same file holds the other per-app choices: the width of the
supported region, where operations are cut, what runs in the residual
lane.

## 6. The decision-point sweep

A deterministic, default-deny sweep finds every point where code can
enter or be chosen by name. Anything not positively recognised is a
decision point.

1. **JVM primitives in kept code**: class loading by name, class
   definition from bytes, reflective member access, proxies, service and
   resource lookup, native library loading, script engines,
   deserialisation that names types.
2. **The seam into replaced frameworks**: every reference from kept code
   to a framework type or method matches a pack model entry, which
   declares its dynamic arguments. An unmodelled reference is flagged.
3. **Definition-phase participants and extension points**: conditions,
   registrars, post-processors, initialisers, listeners, and any class
   implementing a framework extension interface.

Sites are then discharged where possible: resolved statically (a
constant argument), or resolved by a pack. The rest go to the decisions
file, pre-filled with the values the build-time boot observed and
enforced at that site at run time.

The sweep does not find: wrong semantics in a pack (the oracle's job);
code that arrives looking like data, such as rules stored in a database;
what native libraries do. Its guarantee holds only if pack models are
closed: every public type in a replaced framework is modelled or denied
by default, checked mechanically per framework version.

## 7. Open questions the census must answer

- How many decision points per app are free, constrained or fixed.
- How many sites stay open after the two automatic discharges.
- How many whole operations close, and what the first unsupported
  dependency of the rest is.
- How often two environments of one service differ in what code they
  need.

## 8. Libraries that need explicit accommodation

Decided by the owner on 10 December 2026, during the first build pass.
None of it is built unless a target says so.

These need explicit accommodation of the kind the Spring packs give
(a model of the seam and a Go side held to the real library):

| Kind | Libraries |
|---|---|
| Persistence and migration | Hibernate; Oracle JDBC; Liquibase |
| Workflow, routing, messaging | Temporal SDK; Apache Camel; the MQ client |
| Compile-time generators | Lombok; MapStruct |
| Observability and logging | the OpenTelemetry agent; slf4j and logback |
| Compression | snappy; zstd |
| JDK | `BigDecimal`; `java.time`; `java.util.regex`; JDK concurrency |

Every other library that uses reflection should be supportable by a
generic translation of reflection, for the uses that port cleanly to
Go equivalents. This changes what the sweep's reflective sites mean:
a reflective call in kept code is no longer only "resolved statically"
or "open"; one whose use ports cleanly can be resolved by the
reflection lane. Where a library builds implementations at run time
from interfaces (Temporal's stubs are the likely case), `reflect.MakeFunc`
or eager code generation at build time may be warranted.

Where this stands after the first pass is in
[../judgement-calls.md](../judgement-calls.md) (J17) and in the
targets that carry each item.
