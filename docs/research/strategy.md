# A general Java→Go transpiler for Spring Boot: feasibility and strategy

10 December 2026, revision 2 (after an independent red-team review; its
changes are listed in section 10, and the review itself is
[red-team-review.md](red-team-review.md)). Starting point: the j2go
transpiler in https://github.com/marcelocantos/gouml.

Later design decisions in [../design/principles.md](../design/principles.md)
supersede this document where they differ: configuration is not baked,
wiring is guarded, and per-app judgement goes in a decisions file.

Evidence labels: **measured** = run in this session; **sourced** = a
research delegate or the reviewer opened the source this session;
**recalled** = from memory, unchecked; **judgement** = mine.

## 1. Verdict

- **Zero-touch translation of any Spring Boot app is not achievable as a
  guarantee.** An app may load classes that do not exist when the Go
  binary is built. Every system that kept that ability kept an
  interpreter or JIT (Excelsior JET, CheerpJ, and, as an opt-in
  experiment since GraalVM 25.1, native-image itself). Every system that
  dropped it publishes an explicit unsupported list (J2ObjC, J2CL,
  RoboVM). (sourced)
- **Fully automated translation inside a declared, measured envelope is
  feasible, and no demonstrated product does it.** One vendor sells a
  Java→Go snippet converter. No one has shown an unchanged Spring Boot
  app converted to maintainable Go. On one benchmark, the best agent
  passed all tests on 36.3% of 146 Java repositories in Go. (sourced)
- **Translating code 1:1 is the wrong centre of gravity.** In PetClinic
  the app is 35 of 19,802 loaded classes, and its code references only 82
  framework types. The main road is converting Spring's abstractions at
  their own level and not translating the framework. (measured)
- **The unit of migration is the operation, not the bean or the
  method.** An operation is one entry point (a request, a scheduled job,
  a message) together with its transaction, the object identities it
  relies on and its external effects. It converts whole or stays on Java
  whole. (reviewer's correction, accepted)
- **The strategy is a ladder of lanes under one independent oracle**
  (section 6), built in the order the evidence pays for: oracle and
  readiness report first, a JDBC write path second, JPA and broad
  bytecode translation only when a census shows they unlock whole
  services.
- **Two different products.** Go that becomes the maintained source
  (retire Java), and Go regenerated from Java that stays the source
  (footprint, or a Go library). The second has precedent in SaxonCS; for
  a service it competes with GraalVM native image. The first is where
  the large reward is. (judgement)

## 2. What was measured here

### The gouml baseline

| Fact | Value |
|---|---|
| Transpiler (`internal/j2go`) | 12,680 lines of Go; tree-sitter parse, own type attribution |
| Runtime (`rt`) | 106,135 lines: 67,595 generated data tables, 9,374 tests, about 29,000 hand-written; single goroutine |
| Input → output | 278,590 Java lines → 347,074 Go lines, one Go package |
| Parity | 12,449 of 12,550 golden cases match (lock file, not re-run) |
| Elapsed | 309 commits from 8 November 2026 |

Probing it on Spring code: on PetClinic's sources plus its Spring AOT
output it parses 218 files, then crashes on the first call into a type
it has no model for. On spring-core (738 files, 122,983 lines) it stops
at the first JDK type missing from its table. The encoding ideas carry
over; the front end and the hand-enumerated JDK table do not.

### PetClinic census (Spring Boot 4, Java 21)

| Measure | Value |
|---|---|
| App source | 1,921 lines, 30 files |
| Classes loaded serving nine GET requests | 19,802 |
| of which the app's | 35 |
| third-party libraries (94 jars) | 13,621 (Hibernate 4,098; ByteBuddy 916) |
| JDK | 2,691 |
| generated at run time | 3,374 (2,495 lambdas, 685 method-handle forms, 181 dynamic proxies, 12 Hibernate/ByteBuddy) |
| Beans in the live context | 415 (14 the app's; 171 configuration classes; 40 properties beans) |
| Auto-configuration conditions | 225 matched, 117 not matched |
| Non-app types referenced by app code | 121: 39 JDK, 82 framework, about 30 of those annotations |
| Spring AOT output | 193 Java files (10,324 lines), 258 class files, 1,094 reflection entries |
| Loaded classes with AOT on | 19,309 |

Limits of this census: it counts loaded classes, not executed methods or
CPU. The nine requests were reads; no commit, rollback or message was
exercised. It is one small app.

Two readings, within those limits. The framework is more than 99% of the
classes a small app loads, so a plan that translates the framework
inherits a JVM-sized problem. The seam between app and framework is
narrow and declarative: annotations and a few dozen interfaces.

## 3. What the world has already shown

- **Closed-world Spring is real, for a fixed configuration.** Spring AOT
  resolves bean membership and conditions at build time and emits wiring
  as Java source. Spring Data 2025.1 emits bodies for eligible query
  methods for JPA, JDBC, MongoDB and Cassandra; base CRUD, Query by
  Example and Querydsl stay with existing implementations, and the
  generated JPA methods still call the JPA provider. MVC handler mapping
  still scans at startup. (sourced)
- **Spring-aware re-implementation is real, for an enumerated slice.**
  Quarkus's Spring extensions and Micronaut for Spring map a listed set
  of annotations at build time and reject the rest. Quarkus boots
  Hibernate at build time and pre-generates lazy proxies. Codename One's
  2026 backend resolves Spring-style annotations into ordinary code and
  says plainly that it does not implement Spring. (sourced)
- **Mechanical source translation scales when the input is constrained.**
  gouml; jsgo (Closure Compiler, 813 Java files → Go, 91 preparation
  patches that remove reflection); SaxonCS (500K lines Java → C#,
  regenerated on every Java change, after Saxonica moved off IKVM).
  (sourced)
- **Bytecode→Go stalls on the class library, not the compiler.** Goahead
  had inheritance, lambdas and exceptions working while reflection,
  threading and I/O were open. Jacobin, the JVM in Go, still lacks
  `invokedynamic`, method handles and annotations. (sourced)
- **Agent-led rewrites work today, with a traffic oracle and an
  engineer.** Insider One moved a Scala service to Go in ten days. One
  Spring Boot→Go port matched 286 of 286 routes and still failed 9
  behaviours, all writes and error paths. Another found three SQL lookups
  where Java made one, only because it compared SQL. (sourced)
- **Translator-owned checks cannot be trusted.** An independent re-test
  of 11 LLM C→Rust translators found 160 defects; the translators' own
  checks had accepted 86 defective outputs. (sourced)

## 4. Where the reward is, and what competes for it

Spring Boot is 71% of identifiable Java services in Datadog's 2026
telemetry, and 52% of Java web services peak under one request per
second. (sourced) Whether a smaller memory footprint lowers a given
customer's bill depends on bin packing and replica counts, and the
telemetry does not show that. It has to be measured per deployment.

| Alternative | What it gives | What it leaves |
|---|---|---|
| Stay on the JVM, upgrade | Large latency gains from Java 21 alone | Memory floor, startup |
| GraalVM native image | Tens of milliseconds startup, roughly 80–150 MB | Still Java; 1% of services use GraalVM after six years |
| Agent rewrite with an engineer | Idiomatic Go in weeks per service | Not repeatable; fidelity depends on the harness someone builds |
| This product | Go, automatically, re-runnable until each operation is handed over, with proof | Must be built |

A deterministic pipeline can be re-run every day against a Java codebase
that is still shipping features. That holds per operation and in
sequence: while an operation is migrating, Java owns it and the Go is
disposable; on acceptance, generation stops for it and Go owns it.
Determinism makes a conflict reproducible; it does not resolve two teams
editing the same semantics.

The harness here is the easiest of any platform class in the
verified-migration thesis: HTTP, SQL and message topics are
machine-observable. (judgement)

## 5. The strategy space

| # | Strategy | Verdict |
|---|---|---|
| 1 | JVM written in Go running the original bytecode | Rejected as the product: slow and no leaner. |
| 2 | Bytecode→Go of the whole stack, framework included | Proven elsewhere (IKVM, JET). Multi-year, and at best equals native image. Long tail only, and only if a census shows it unlocks whole services. |
| 3 | Source 1:1 with a Java-semantics runtime (gouml) | Keep, for app code bodies and plain-Java libraries. |
| 4 | Spring-aware conversion of abstractions | The main road. Section 6.3. |
| 5 | Run real Spring at build time and read the result | Adopt as compiler input and independent witness. It tells what was selected, not every later decision (section 6.1). |
| 6 | Heap snapshot of the booted app as the Go program's initial state | Later optimisation. Freezes environment-derived values and native resources. |
| 7 | Capture run-time-generated classes with a Java agent | Partly blocked: HotSpot skips the class-file hook for hidden classes. Lower `invokedynamic` bootstrap recipes directly; instrument other generators one by one. |
| 8 | Residual JVM sidecar | Adopt as a transitional floor, cut by transaction ownership: the sidecar must own a whole operation and return detached values. |
| 9 | Embedded bytecode interpreter in the Go binary | Reopened for one narrow case: closed, value-only code. Compare against 8 and refusal by how many whole operations each unblocks. |
| 10 | Compile the ORM away: explicit SQL per transaction | Opportunistic lift, gated by parity. Research-grade in general (QBS, PLDI 2013, recalled). |
| 11 | Real Hibernate as a build-time witness for metamodel and SQL | Adopt, narrowed: it yields the metamodel and representative SQL. Final SQL can depend on bindings, limits, locks, filters and dirty fields (section 6.4). |
| 12 | LLM translates directly | Not the general translator (36% full pass on whole repositories). Keep as a competing backend for small, externally specified regions and as the economic control in every pilot. |
| 13 | Agents author deterministic rules and runtime packs against fixtures | Adopt as the working method. It is how gouml was built. |
| 14 | Translate the frameworks' own test suites | Adopt as a source of cases. Evidence is correlated when the same compiler translated the assertions. |
| 15 | Run the app's Java tests against the Go binary | Only for tests that are already black-box over HTTP. `MockMvc` and Mockito tests (most of PetClinic's) need their inputs harvested or a new driver. |
| 16 | Regenerate from IDL (protobuf, OpenAPI, Smithy SDKs) | Adopt. |
| 17 | Framework-neutral service IR with per-framework front ends | Adopt as the internal shape. |
| 18 | Fine-tune a lifting model on the pipeline's verified triples | Later. |
| 19 | Fork the Go runtime | Rejected. Customers want stock Go. |
| 20 | Java → C or Wasm → Go; GraalVM native shared library called from Go | Poor default for maintained Go. A native shared library is a cheap control for a sealed library before writing an interpreter. |
| 21 | One closed world per declared profile set | Start with a manifest of configuration decisions and allowed run-time inputs; compile separate variants only where structure changes; reject unrecognised structural configuration before serving. |
| 22 | Oracle harness and readiness report first | Adopt as the first build. Whether it sells alone is untested. |
| 23 | Partially evaluate the real framework method | New. Fix routing metadata, type descriptors and configuration; leave request and principal dynamic; emit the residual decision program. Sits between hand-porting an abstraction and translating Spring. Try on one converter chain. |
| 24 | First seam inside the JVM | New. Keep Spring and Hibernate running; call a generated Go kernel over a value-only interface. The original tests exercise real Go before any container is replaced. |
| 25 | Normalise in Java first | New. Typed Java→Java rewrites (OpenRewrite) replace reflective and framework patterns with explicit calls; verify on the original JVM; translate the simpler Java. Locates failures in one transformation at a time. |
| 26 | Checked lifting | New. Rules, an LLM or equality saturation propose idiomatic rewrites; alias and effect analysis or bounded translation validation accepts or rejects them. |
| 27 | Cut search by effects and identity | New. Build a graph of shared mutable objects, transaction enlistment, callbacks and messages; choose cuts that transfer whole operations. |
| 28 | Paired boundary instrumentation | New. Record values at matching Java and Go call boundaries to find the first divergence. For diagnosis only; acceptance stays black-box. |

## 6. Recommended strategy

### 6.1 Resolve with real Spring; record what stays dynamic

Run the customer's real build and real Spring on a JVM at build time,
per declared deployment configuration. Two runs give different facts.
Spring AOT gives bean definitions and constructor arguments as source. A
normal boot gives the instantiated graph, the advisors attached to each
bean, handler mappings with their resolvers and converters, the security
filter chains and the configured `ObjectMapper`.

Neither tells what the app will decide later: which security chain a
request selects, an advisor whose pointcut tests an argument, an
`ObjectProvider` lookup, a request-scoped or tenant-scoped dependency.
So every extracted object carries three records: what was fixed at
build, what must be decided again per request, and which code owns that
decision. The Go side gets executable selection logic for the second
kind, not a frozen answer.

Every bean then falls into one of four classes: app bean (translate);
framework bean with a Go counterpart (instantiate it from captured
state); build-time-only infrastructure (drop); unknown (lower lane or
refuse).

### 6.2 The lane ladder

| Lane | What it does | Used for |
|---|---|---|
| L4 Lifted | Idiomatic Go, each rewrite checked (strategy 26) | App code |
| L3 Abstraction | Spring-aware conversion onto a Go semantic runtime | Everything Spring-shaped |
| L2 Faithful source | gouml-style 1:1 with Java semantics | App code bodies; plain-Java libraries |
| L1 Faithful bytecode | Class files → Go | Closed-source jars, Kotlin |
| L0 Residual | A Java-owned operation, or refusal with a precise reason | Whatever nothing above accepts |

Lanes are chosen per operation: every unit an operation touches must
verify, or the whole operation stays on Java. The original JVM is the
only authority. Agreement between two generated lanes proves nothing
where they share a compiler approximation (gouml's boxed-identity rule
is one).

Headline measures: whole services deployable without Java; named
operations transferred; defects caught on unseen changes. Not the
percentage of methods lifted.

### 6.3 Spring-aware conversion, by abstraction family

| Family | Read from real Spring | Go side |
|---|---|---|
| Wiring | Bean set, constructor arguments, scopes, lifecycle order | Generated constructor calls in order |
| Configuration | Which properties bind where | Loader that reproduces Boot's property-source precedence and relaxed binding; the same YAML and environment variables keep working |
| Interception (`@Transactional`, `@Cacheable`, `@Async`, `@PreAuthorize`, custom aspects) | Advisors per bean; static pointcut matches | Generated wrapper per bean; dynamic matchers become run-time checks. Proxy mode bypasses self-calls; AspectJ weaving mode does not, and the mode is read from the app |
| Web MVC | Mappings, argument resolvers, converters, advice | Generated router and per-handler adapters; Boot's exact error bodies and status codes |
| JSON | Jackson's resolved property list, order and formats per type | Generated codecs, fuzzed byte-for-byte against Jackson |
| Validation | Constraint metadata | Generated validators; same messages |
| Data repositories | Spring Data AOT query strings | Generated repository methods |
| Transactions | Propagation, isolation, rollback rules | Runtime transaction manager |
| Security | Built filter chains and their request matchers; SpEL in annotations | Go filter chains with per-request selection; SpEL compiled to Go |
| Messaging, scheduling, caching | Listener containers, cron expressions, cache names | Runtime packs over franz-go, a cron port, ristretto or Redis |
| Actuator, metrics, logs | Endpoint shapes, meter names, log pattern | Same health JSON, metric names and log format |
| Templates | Thymeleaf and SpEL sources | L2 translation of the engine first |

What the output looks like for a REST handler:

```go
// routes.go (generated from the resolved mapping)
mux.Handle("GET /api/owners/{id}", web.Handler(func(c *web.Ctx) error {
    id, err := web.PathInt32(c, "id")
    if err != nil {
        return web.TypeMismatch(c, "id", err) // Spring's 400 body
    }
    dto, err := owners.Get(c.Context(), id)
    if err != nil {
        return advice.Handle(c, err) // @ControllerAdvice chain, resolved at build
    }
    return web.JSON(c, http.StatusOK, encodeOwnerDto, dto)
}))
```

Two ways to build each family, to be compared on the first one: a
hand-specified Go pack held to fixtures, or partial evaluation of the
real Spring method (strategy 23). The second may track Spring versions
with fewer hand-maintained rules.

The limit of this lane is Spring's extension points. An app that
supplies its own argument resolver, bean post-processor or Jackson
module is using a second, wider interface. Each is modelled, served by a
lower lane, or a refusal.

### 6.4 Persistence

JPA is a unit-of-work problem before it is a SQL problem. A managed
entity mutated without `save`, an overlapping query that forces a flush,
then an exception and rollback: a second connection can tell correct
from incorrect where a final-row comparison cannot.

1. JDBC, `JdbcTemplate` and Spring Data JDBC first. Explicit SQL and
   explicit transactions convert directly.
2. JPA reads into detached projections next.
3. A JPA write is admitted only when its whole unit of work converts, or
   it stays on Java whole.
4. A general Go persistence context (identity map, dirty checking,
   cascades, flush ordering, generated lazy proxies) is deferred until
   the census shows how many services it unlocks. Build-time Hibernate
   supplies the metamodel and representative SQL, obtained through a
   session against the real dialect; where the SQL varies with bindings,
   limits, locks, filters or dirty fields, the Go side needs a bounded
   run-time decision or the operation stays on Java.

### 6.5 The faithful lanes: what changes from gouml

- **Front end.** A javac plugin that exports attributed trees after
  annotation processing, and a class-file reader for L1.
- **Normalise first.** Typed Java→Java rewrites before translation
  (strategy 25).
- **JDK.** Do not translate a whole class library up front. Grow from the
  API surface the census finds in app code; translate library classes
  mechanically where plain Java, hand-write natives and hot intrinsics.
- **Threads.** A logical-thread token in code that observes thread
  identity: thread-locals, re-entrant monitors, interruption. It is
  created and reused at executor and callback boundaries as Java does,
  and erased where analysis shows nothing observes it. Request
  cancellation is a separate `context.Context`; two goroutines may share
  a context, so a context cannot stand in for monitor ownership.
- **Data races.** The Go memory model permits memory corruption from
  races on strings, slices, interfaces and maps; Java stays memory-safe.
  Single-word references prevent tearing only; `volatile`, monitor and
  final-field guarantees need their own implementation.
- **Exceptions.** Choose the lowering by test: `finally`, suppressed
  exceptions, exceptions crossing callbacks.
- **Packages.** Partition by dependency cycles.

### 6.6 One independent oracle

- Record on the JVM: HTTP exchanges, SQL with bindings and transaction
  boundaries, messages produced, outbound calls, final database state,
  and what a second connection observes mid-transaction.
- Replay against Go on isolated real dependencies, with a two-control
  noise baseline (the Diffy design).
- Exact SQL is compared where it is contractual or diagnostic.
  Transaction outcomes, external effects and query budgets are checked
  separately, since two correct implementations may issue different
  reads.
- **Prove the oracle notices.** Seed undisclosed defects (missing
  rollback, wrong tenant, duplicate message, stale read, changed error
  mapping) and publish every survivor.
- Case sources, budgeted separately: black-box tests that run as they
  are; tests whose inputs can be harvested; tests that need a new driver;
  generated fixtures; shadowed production traffic.
- Governance from gouml: frozen held-out corpus, locks that only ratchet,
  a clerk who alone produces references, makers who never grade
  themselves.

## 7. Where this can fail

- Few whole operations close: bean kinds are common, yet most write
  paths hit one unsupported dependency.
- JPA units of work that cannot be separated from Hibernate.
- Bug-for-bug behaviour in error paths, where the published ports failed.
- Security re-implementation: a wrong default is a vulnerability.
- Reactive (WebFlux) is a different execution model; exclude at first.
- A residual JVM keeps the memory floor the migration was meant to
  remove.
- Frontier agents plus the harness may beat deterministic packs on cost.
  The oracle keeps its value in that world; the packs may not.
- Licensing of translated class-library code.

## 8. Plan, with kill criteria

| Step | Work | Decides |
|---|---|---|
| 1. Oracle and readiness | Replay harness; configuration extractor; operation-by-operation readiness report. Freeze a stratified corpus of Boot 2, 3 and 4 services with whole service families held out | Whole-operation closure: for each operation, the first unsupported dependency or effect. A dense bean histogram with few transferable writes kills the ladder as the headline |
| 2. One service, three operations | One JDBC write, one rollback and one denied request from a pinned service, Java and Go checked against isolated real dependencies, with seeded defects | Whether L3 output is maintainable and whether the oracle is sensitive |
| 3. Only what those need | The Spring packs and faithful subset those operations require; JVM retained around wider transaction boundaries | Cost per abstraction family |
| 4. First recurring blocker | Compare partial evaluation, an embedded residual and direct agent translation on the blocker that recurs across held-out services | Which technique earns investment |
| 5. Moving source | Replay 20 historical commits through the pipeline and through an agent-plus-harness baseline; then give a Go engineer an unseen feature after handover | Whether re-runnability and maintainability are real |
| Later, if earned | General JPA runtime; broad bytecode lane | Only if step 1 or 4 shows they unlock whole services |

First milestone worth accepting: a previously unseen service whose named
write operation changes implementation, survives an induced failure, and
transfers to a Go engineer while the rest of the Java service keeps
shipping.

## 9. Feasibility estimates (judgement, low confidence)

| Outcome | Likelihood |
|---|---|
| Steps 1 and 2 on one pinned service | High, within a quarter |
| A PetClinic-class REST and JPA service converts whole and passes the oracle | Likely, but JPA writes make it longer than a quarter |
| Half of a frozen corpus of real open-source Boot services deployable without Java, no human edit | Less than even within 18 months; the census could move this sharply either way |
| Arbitrary enterprise monolith, zero touch | Very unlikely in any horizon worth planning |

## 10. What the red-team review changed

Reviewer: Astra at xhigh effort, a different model from the author.
Accepted in full unless noted.

- The Hibernate claim was wrong: a static JPQL string does not imply one
  SQL string obtainable at boot. Narrowed in 5 (row 11) and 6.4.
- A live context does not contain future decisions. Added the
  fixed/dynamic/owner record in 6.1.
- Hidden classes bypass the class-file hook. Row 7 rewritten.
- The app's Java tests are not a free oracle. Row 15 and 6.6 rewritten.
- "99% of what executes" overstated a loaded-class count. Reworded, with
  the census limits stated.
- `rt` is about 29,000 hand-written lines, not 106,135. Corrected.
- A request context cannot replace thread identity. 6.5 rewritten.
- A regenerated artefact can have value (SaxonCS). Verdict reworded into
  two products.
- Sidecar cuts follow transaction ownership, not bean boundaries.
- Unit of migration changed to the operation; headline metric changed
  from lane mix to transferable operations.
- Six strategies added (rows 23–28); rows 9, 12 and 20 reopened.
- Build order changed: JDBC write path before JPA; general JPA runtime
  and class-library translation deferred.
- The universal thread-handle on every function is dropped; the token is
  kept only in code that observes thread identity.

## Appendix: provenance

- Measurements: cv jobs 847 and 849 (PetClinic class-load and bean
  census), j2go probes on PetClinic and spring-core, `rt` line counts.
- Research, each used as delivered: transpiler prior art (Astra, high
  effort; [prior-art.md](prior-art.md)); Spring closed-world and AOT
  (Astra, high effort; [spring-closed-world.md](spring-closed-world.md)); Go target, demand and vendors (Grok 4.7;
  [go-target-and-demand.md](go-target-and-demand.md)).
- Review: Astra, xhigh effort; folded in as section 10.
- First-hand web checks on Fable: no Java→Go product found; GraalVM
  Crema and Ristretto; TypeScript's Go port; Jacobin's gaps.
