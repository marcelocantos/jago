# internal/gen and internal/build: judgement calls

The maker's calls under [docs/design/generator.md](../../docs/design/generator.md)
(the architect's contract). Each: the question, the choice, the
alternatives, why, and what reversing it costs. Evidence is labelled
measured, sourced, recalled or judgement.

## G1. The witness's dumps are the recorders' code, compiled per Jackson line, and tell application classes by code source

**Question.** The MVC, validation and JSON dumps must serve Boot 3 and 4
and Jackson 2 and 3.

**Choice.** `internal/witness` carries the reference implementations
(rt/web's recorder `Witness.java`, both `Describe.java`) as source sets
(`mvc/`, `jackson2/`, `jackson3/`) and compiles the ones the
application's class path can compile (Jackson 3 when both are present,
as Boot 4 prefers it); `Witness.java` reaches them by name. The JSON
dump describes every handler's body types, not only the converted
operations', so the facts do not depend on which operations convert
(`jago witness -describe` adds more). Application controllers and advice
are told from Spring's by where the class was loaded from
(`BOOT-INF/classes`), not by package: the recorder's
`org.springframework.` filter dropped every spring-petclinic-rest
controller (measured: 4 routes instead of 41). Boot's own error
controller is left out, as rt/web implements Boot's error handling.

**Alternatives.** One witness written against reflection only (much
larger, and the recorders' code is already held to fixtures).

**Reversal cost.** Low.

## G2. Self-contained families: openapi and jmx, and their advice

**Question.** J22: which framework families serve only their own
endpoints?

**Choice.** `openapi` (springdoc, Swagger) and a new `jmx` family
(`org/springframework/jmx/`, `javax/management/`) are listed under
`self_contained` in `packs/catalog.yaml`. A bean method whose product
type belongs to one is not cross-cutting, and an advice bean of one
(springdoc's `OpenApiResourceAdvice`, a global `@RestControllerAdvice`
that handles `OpenApiResourceNotFoundException`) is left out of the
advice chain of converted operations. Judgement: springdoc's exception
type is thrown only by springdoc's own controllers, which stay on Java.

**Risk.** A family wrongly listed would silently drop behaviour that only
the oracle can catch (J22).

**Reversal cost.** Low: catalogue data.

## G3. The Spring core annotations the generators consume

`packs/models/spring-core.yaml` lists the stereotypes, `@Bean`,
`@Import`, `@ComponentScan`, `@Profile`, `@Primary`, `@Fallback`,
`@Conditional`, `@Order`, `@AliasFor`, `@SpringBootApplication` and
friends, `@Autowired`, `@Value`, `@Qualifier`, `@PostConstruct`, and
Boot's condition annotations that `internal/spring` turns into guards or
folds. What the generators do not consume stays unmodelled and so a
blocker: `@PropertySource`, `@ConfigurationProperties`,
`@ConditionalOnExpression`, `@EventListener`, `@Async`, `@Scheduled`,
`@Lazy` (refused by name at an injection point), `@Resource` (refused by
name). Sourced from `internal/spring/candidates.go` and
`internal/gen/inject.go`.

## G4. Annotations consumed by nobody, and the JPA provider the JDBC profile still starts

**Question.** The contract makes JPA mapping annotations "consumed by
nobody" and says this is sound "only because a JPA provider bean, if a
configuration registers one, has no Go implementation and stops the
binary".

**What was measured.** spring-petclinic-rest's reference configuration
(profile `jdbc`) still builds a Hibernate `EntityManagerFactory`
(corpus/suites/spring-petclinic-rest/README.md; the witness facts list
`entityManagerFactory`). Read literally, the rule refuses the reference
configuration.

**Choice.** The provider bean is not refused by its registration. The
mapping annotations act only through an `EntityManager` (every member of
which stays unmodelled, so any code that uses one is a blocker) or
through the provider managing the schema at startup. The binary refuses
`spring.jpa.hibernate.ddl-auto` other than `none` or `validate` and
`spring.jpa.generate-ddl=true` whenever Hibernate is on the class path.
`packs/models/unconsumed.yaml` lists every public annotation and enum
of jakarta.persistence-api 3.2.0, MapStruct 1.6.3, Lombok 1.18.40 and
swagger-annotations 3.0.0, read with `javap` from the jars.

**Alternatives.** The literal rule (no spring-petclinic-rest operation
could ever convert); refusing JPA on the class path outright.

**Revised after the first review.** The review judged that refusing only
schema management departs from the contract's "a JPA provider bean
stops the binary". The JPA transaction manager for JDBC-only
operations is being added to `rt/tx` (recorded from real Spring; it
makes anything a JDBC-only transaction could observe from JPA a refusal
by name). Aligned with it, when a reference configuration registers a
JPA provider bean (the witness sees an `EntityManagerFactory`, as
`entityManagerFactory` from `HibernateJpaConfiguration` under
spring-petclinic-rest's `jdbc` profile), the binary refuses at startup,
naming the key:

- `spring.jpa.hibernate.ddl-auto` other than `none` or `validate`, and
  `spring.jpa.generate-ddl=true`: the provider must not manage the
  schema (as before, also whenever Hibernate is on the class path);
- any value of `spring.jpa.open-in-view` other than the reference
  configurations' (a constrained key): it binds an `EntityManager` to
  each request, which a JDBC-only transaction under the JPA transaction
  manager would join (the review measured that turning it on adds
  `openEntityManagerInViewInterceptor` and two more beans);
- whatever `rt/tx` refuses by name that a JDBC-only transaction could
  observe from JPA (rt/tx's README, once that work lands).

Go converts only operations whose closure touches JDBC alone: every
`EntityManager` member stays unmodelled, so code that uses one is a
blocker. Every operation question says this when a JPA provider bean is
registered (`observed.jpa`), and `REGION.md` lists the refusals. Until
`rt/tx` implements the JPA transaction manager, an operation whose
transactions need it is sent back at stage 3 (the bean is not
implemented), as spring-petclinic-rest's are.

**Risk.** A JPA provider can do other things at startup (an
`Integrator`, entity listeners on a schema-validation path) that no
refusal above names. Judgement; still **worth review**.

**Reversal cost.** Low.

## G5. Condition classes at build time are answered by the witness; Spring reports only Boot's

**Question.** Stage 2 evaluates the whole candidate universe; most
condition classes have no Go implementation.

**Choice.** At build time every custom condition is answered by what
the witness observed under that reference configuration: Spring's
condition evaluation report, and, for a condition the report does not
record (it records only `SpringBootCondition`s; measured on the seeded
application's `ExclaimCondition`), whether the bean of that source was
registered. Conditions that guard the converted operations' wiring and
have no Go implementation become `assertion` questions pre-filled with
those observations; the answer is `holds: true|false` for the whole
region. Region classification (`WiringPlan.Region`) uses the same
witness answers when it varies one key, which is an approximation: a
condition that reads the varied key is answered as under the reference.

**Alternatives.** Booting the witness once per varied key (exact, and
slow: one JVM per alternative of every key).

**Reversal cost.** Medium.

## G6. Routes and advice are registered at startup from the embedded MVC dump

**Question.** The contract asks for routes and handler adapters
"generated" from the dump.

**Choice.** The generated module embeds the MVC and validation dumps and
a fixed adapter (`support/web.go.tmpl`, adapted from rt/web's
`webtest`, which its README calls the reference of what the generator
does) that registers every mapping at startup; only the call closures of
converted handlers and exception handlers are generated per method. The
output is still a deterministic function of the inputs, and the
adapter's binding logic is the one rt/web's tests hold to fixtures.

**Alternatives.** Emitting each binding statically (more generated code
with the same behaviour; the next step if startup work matters).

**Reversal cost.** Low.

## G7. Synthetic and derived security beans

`AuthenticationConfiguration` is registered by an import selector that
the static reading does not follow; when the wiring needs it (an
`HttpSecurity` or `AuthenticationManagerBuilder` injection point) and no
candidate provides it, a synthetic candidate named as Spring names it
(its binary name) is added, built by the security model's bean
expression, and stated in REGION.md. `HttpSecurity` is a prototype:
each injection point calls `Configuration.HttpSecurity()`;
`AuthenticationManagerBuilder` is `Configuration.AuthenticationManagerBuilder()`.
Sourced from rt/security's README, "For the generator".

Since the first review's repair the universe collects every `@Import`
through every meta-annotation path (G25), so `@EnableWebSecurity`'s
import of `AuthenticationConfiguration` through
`@EnableGlobalAuthentication` is read as Spring reads it, and the
synthetic candidate is added only where that reading still finds none.

## G8. A configuration class's @Autowired methods run after it is registered

**Question.** spring-petclinic-rest's `BasicAuthenticationConfig` has
`@Autowired configureGlobal(AuthenticationManagerBuilder)`; the builder
comes from `AuthenticationConfiguration`, which takes the
`PasswordEncoder` bean, which is a `@Bean` method of the same class: a
cycle in eager construction (measured: "bean basicAuthenticationConfig
depends on itself").

**Choice.** For `@Configuration` classes with `@Autowired` methods, the
methods and lifecycle callbacks run as a pending step once the bean is
registered, before any of its bean methods is called and before startup
continues. Spring avoids the cycle with a lazy password-encoder lookup
(sourced: `AuthenticationConfiguration`'s `LazyPasswordEncoder`); here a
bean method may run before the class's injection methods, which is
observable only if a bean method reads what an `@Autowired` method set.

**Reversal cost.** Low.

## G9. Bean replacement decisions

A `replacement` decision with id `bean:<candidate source>` and answer
`go`, `go_type`, `fallible` makes the generator build that framework
bean with the given Go expression instead of a pack's. It is risky:
honoured only with an accepted oracle report and another reviewer, or
under `-provisional`. Its question observes what the replacement must
reproduce: the candidate's name and declared type and, under each
reference configuration, the bean the witness saw that source register
(its concrete class, definition class, factory bean and method) or that
it registered none (second review, finding 9;
`TestT9ReplacementQuestionCarriesTheWitness`). The spring-petclinic-rest
experiment that used one (experiment-jpa-tm) was removed when rt/jdbc
gained the JPA transaction manager; no pilot's decisions use one.

## G10. The closure resolves modelled members through supertypes and leaves descriptor types to the translator

A framework member is modelled when its type, a modelled supertype
(the model's `supers`) or a class-file supertype models it, or a JDK
supertype declares it, as the translator resolves members (measured:
`DataIntegrityViolationException.getMessage()` was a false blocker). The
types in a modelled member's descriptor are no longer checked by the
closure: the translator resolves them and diagnoses an unmodelled result
type where it is used, and stage 4 sends the operation back (measured:
`HttpSecurityBuilder`, the erased result of
`AbstractHttpConfigurer::disable`, was a false blocker). Condition
classes named by `@Conditional` are not part of any operation's
closure: the wiring stage handles them.

## G11. Later stages send operations back, one cause at a time

An operation that closes at stage 1 can fail later: an injection the
wiring cannot express, a blocker in the wiring's own code (constructors,
bean methods, injection methods), a bean its wiring or proxies need that
Go does not implement under a reference configuration, a translator
diagnostic in its closure, no witness mapping for its handler, or the
application's `ObjectMapper` refused by the JSON pack (which sends every
converted HTTP operation back). The build records the cause as the
operation's `later_stage_blocker`, plans again and repeats until stable.
The fingerprint is still the stage-1 closure's.

## G12. Facts are committed; the dumps must not differ between reference configurations

The witness facts of each pilot are committed beside its manifest: they
are inputs of a pure function, and a reviewer can check the build
without booting the service. A build whose reference configurations
produce different MVC, JSON or validation dumps fails: configuration
that changes Spring MVC's mappings or Jackson's properties is not yet
part of the region (J14 says those keys belong to it).

## G13. Only HTTP operations are generated

Scheduled methods and message listeners are operations of the plan, but
the generators emit entry points only for HTTP handlers; another kind
that closes goes back to stage 1 with that reason.

## G14. jago hybrid

The Java service gets the same Spring arguments with `--server.port`
replaced by a free loopback port; the Go binary starts only when the
Java service answers (any status) on `-ready`, so a readiness probe
through the binary means both are up. Either process exiting stops the
other. The context path for the probe is not read from the
application's properties; the stand names the full path.

## G15. An assertion about a condition is held to the keys its code reads (revised after the first review)

**Question.** An assertion fixes an opaque condition's value for the
whole region; nothing stops a configuration from changing what the
condition would read. The first version let the assertion's author
type the keys, and omitting them was the path on which Go and Spring
disagreed (review finding F-g15-without-keys).

**Choice.** The keys come from the condition's code, never from the
decision (`internal/build/reads.go`, `ConditionReads`). The build
follows the condition class's methods, its superclasses' (stopping at
Boot's `SpringBootCondition`, whose `matches` only logs and records
what the subclass's `getMatchOutcome` decides) and every method they
call that has a body on the class path, JDK classes excepted, and reads
the constant arguments the class-file reader's symbolic stack recovers:

- `PropertyResolver.getProperty`, `getRequiredProperty`,
  `containsProperty` with a constant key: that key;
  `resolvePlaceholders`/`resolveRequiredPlaceholders` with a constant:
  every `${key}` in it; the profile methods: `spring.profiles.active`.
- A key that is not a constant, when the condition also reads the
  attributes of the annotation that carries it (`AnnotatedTypeMetadata`,
  `MergedAnnotations`): every string attribute value of that annotation
  at each guarded site (`from_annotation_attributes`).

Anything else that reaches the configuration makes the reads
underivable, with the reason in the question: a key computed at run
time, `Binder.bind` (a whole prefix), any other `Environment` method, the
bean factory or registry (`ConditionContext.getBeanFactory`), JNDI,
`System.getProperty`/`getenv`, the configuration handed to a method
that cannot be followed (an interface or a class not on the class
path), or more than 400 methods. Virtual calls are followed into the
application's overrides; a framework override is fixed by the jar,
which the build identity covers. At an `invokedynamic` every lambda
body of the calling class (javac's `lambda$...` methods) is followed:
the first version skipped them and derived "no keys" for Boot's nested
conditions, which evaluate their members in a lambda
(`TestConditionReadsFollowLambdas`). Logging libraries are not
followed: they record an outcome, they do not decide it.

A derivable condition's question permits `assertion` and
`keep-on-java`; an underivable one only `keep-on-java`, and the
question's `offered` says why. An honoured assertion constrains each
key it reads to the values the reference configurations give it (where
the witness observed the outcome) plus those the answer's `keys:` adds;
`keys:` naming a key the condition does not read is refused. An
assertion that contradicts what Spring did under a reference
configuration (its condition report, or a registered bean, which means
every condition on it held) is refused. The question's fingerprint
covers the condition class, the digest of every method followed and
the derived keys.

**Measured.** The seeded application's `ExclaimCondition` derives
`seed.quiet`; with the assertion honoured the build constrains it to
`(unset)` (`TestT9AssertionNeedsEvidenceThatCoversThisBuild`), and
`keys: {seed.other: ...}` and `holds: false` are refused
(`TestT9AssertionContentIsChecked`).

**Alternative.** Translating the condition class to run at startup
(principles section 4's first option): the better answer where its
code closes; not done.

**Reversal cost.** Low.

## G16. What an operation question offers

**Question.** The review found `lower-lane`, `replacement` and
`assertion` offered for every operation and then refused as
unimplemented (F-whole-operation-kinds). The contract: a question lists
a kind only if answering with it works.

**Choice.** An operation question permits `keep-on-java` alone, and its
`offered` says why: this transpiler has one Go lane (the faithful
source lane) and no lower lane to drop an operation to (the bytecode
lane of the design is not built), and no whole-operation replacement or
assertion is implemented. What converts a blocked operation is a pack
model entry, or a `bean:<source>` replacement of the framework bean it
needs (G9). A decision of another kind for an operation is refused as
not permitted, naming what is. The question's `observed` lists every
blocker (kind, name, where, whether cross-cutting), not only the first
(F-notice-blockers).

**Reversal cost.** Low: when a lower lane exists, the question offers it.

## G17. Build identity

As docs/design/generator.md states it. The SHA-256 of: the transpiler
version; a digest of everything the transpiler embeds (the pack data,
`packs.Digest`, and the runtime packs' sources, `rt.Sources`); the jar;
the module patterns (G24); every source root's content; the javac
release and options; each reference configuration (arguments and
environment after expansion, the files of its directory) and its facts
file; and the decisions file with every `evidence` entry removed, in
one canonical encoding (decisions sorted by id, comments and layout
dropped; `decisions.File.Identity`); the binary's name and Go module
path; and the compile class path by each jar's file name, which carries
its version (second review, finding 6: changing `go_module` alone
changed the program and kept the identity). Not in it: the class path
jars' directories, which are a machine's; the generators' own Go code
beyond the version string. `TestIdentityCoversEveryOutputInput`.
`jago build` prints it, the plan carries it (`build_identity`),
`REGION.md` states it, and the binary answers `--jago.identity`.

## G18. What a decision's fingerprint covers

**An operation** (`closure.Result.Fingerprint`, the architect's): the
declaration of every kept class in the closure (access, superclass,
interfaces, signature, annotations with their values, fields with their
constant values and annotations) and the digest of every kept method
in it, constructors and static initialisers included. A method's digest
covers its instructions with every constant-pool operand replaced by
what it names, and, since commit 4b019085, its bootstrap methods and
their arguments (a string concatenation's recipe). Measured by
`TestT9FingerprintCoverage`: the fingerprint changes for a changed
field initialiser, a changed superclass method, a constant changed two
calls deep, a changed concatenation recipe and a changed annotation
value on the handler; it does not change for a comment above the class
(line numbers are not in the digest, which is wanted). An operation
decision's fingerprint (`opFingerprint`) is that closure fingerprint
with the digest of every non-class file of the application's own
(second review, finding 4: adding the message bundle Spring looked up
changed a kept operation's response and the decision stood). Which
resources a closure reads cannot be told from its code in general (a
bundle is found by base name, a template by view name), so any change
to them voids every operation decision, `application.properties`
included; that is over-invalidation, accepted. Files inside dependency
jars are not covered: they change with the jar, which the build
identity covers, but not with any fingerprint. Equally accepted: a
change to code in the closure that does not change behaviour (the
review's unused private field) voids the decision.

**A condition** (G15): its class, every method its reads were derived
from, and the keys derived. **A constrain decision** (G20), with the
closure fingerprint of each converted operation whose wiring reads the
key. **A bean
replacement**: the candidate's source, type, types and guards.

**What no fingerprint covers, and why that is sound.** Resource files,
pack model entries and the packs' versions. A fingerprint voids a
decision so its question returns; for the risk-free kinds a stale
answer cannot make converted code wrong (keeping an operation on Java
is correct whatever the packs do; a constrained key is checked at
startup). The risky kinds are honoured only on an oracle report of
this very build (G19), and the build identity changes with any byte of
the jar (its resources included) and with any pack file. So a pack
change does not void a keep-on-java decision about code translated
through it; it does void every risky decision's evidence.

## G19. Evidence covers the decision and the build

As docs/design/generator.md states it (`decisions.Resolver.Ask`). A
replacement or assertion is honoured only when its evidence names a
report that hashes to the recorded value, passed with no failure and no
error (`result: pass`, counts that agree with the cases, every case
passed), was accepted by a reviewer other than the author (compared
without case or surrounding space), judged this build, and covers the
decision. *Judged this build*: the report's `candidate_identity`,
equal to the build identity; an evidence `build_identity`, when given,
must agree with it. A report that records no candidate identity is
refused, whatever identity the reviewer states (second review, finding
5: a genuine passing report lacking the identity was accepted on the
reviewer's word, so the region named the reviewer as the source of the
build it judged). Until the oracle records the identity of the build it
judged, no risky decision is honoured without `-provisional`.
Reviewer identity and the cases' `operation` labels remain what the
report and the decision say: neither is authenticated, and the label
is not checked against the requests dispatched (residue, stated in the
review). *Covers*: a passed case for every converted
operation the decision can affect, matching the case's `operation`
(`METHOD /path` as sent) against the operation's template under each
reference configuration's servlet context path; a trailing slash is a
segment, as Spring 6 and 7 route it and as the oracle's own matcher
reads it (oracle D27), so `POST /petclinic/api/owners/` covers no
`POST /api/owners`. Since oracle D27 a case whose requests do not match
its label is an error in the report, so the label the build reads is
one the oracle checked against what was sent. What a decision can
affect: for a condition, every converted operation whose own wiring
(without the inactive beans every wiring carries for the startup
refusal) reaches a bean it governs; a condition that governs only
inactive beans affects every converted operation, since the binary
evaluates it to refuse a configuration that would register them and
their code is in no operation's closure (second review, finding 7;
`TestT9ConditionAffectsOnlyTheOperationsThatReachIt`); for a bean
replacement or a participant (G25), every converted operation. A decision that affects no converted operation
honours nothing. `-provisional` still honours a fingerprint-matching
risky decision whose evidence fails, lists each with the reason in the
plan and `REGION.md`, and marks the binary's banner; it never honours a
voided one. The decisions file rejects unknown fields, so a misspelt
`evidence` is an error, not an absence. The cheats tried are in
`TestRiskyDecisionNeedsCoveringReportOfThisBuildAndAnotherReviewer`
(internal/decisions) and `TestT9AssertionNeedsEvidenceThatCoversThisBuild`
(internal/build).

## G20. A constrain decision is tied to the code that reads its key

`key:<key>` is asked as a question whose fingerprint covers everything
in the converted operations' wiring that reads the key: each guard on a
candidate or a configuration class that consults it, each `@Value`
placeholder naming it, and each condition whose derived reads include
it (by that condition's fingerprint); and the closure fingerprint of
every converted operation whose own wiring reads it, since the value is
used wherever that code carries it (second review, finding 4: changing
only the constructor that consumed the injected greeting changed
Spring's response and the decision stood). Any change to such a
closure voids the decision, whether or not it touches the value. The
question's `observed` lists the readers in words and the operations
(`used_by_operations`). The fingerprint therefore depends on which
operations convert: `jago decide -provisional -refresh` refreshes it
as a `-provisional` build asks it. Tests:
`TestT9KeyDecisionCoversTheCodeThatUsesTheValue`, and the
`resource-content` case of `TestT9FingerprintCoverage`. `region:single-point`'s fingerprint covers every
candidate and gate of the wiring with its guards. A wrong or empty
fingerprint voids the decision like any other. When an assertion and a
constrain decision both limit a key, the binary allows their
intersection.

## G21. keep-on-java for a condition

A condition question answered with `keep-on-java` sends every converted
operation whose wiring consults the condition back to Java, with the
reason; the decision is asked again in each later round so it counts
and is not stale. With no operation converted the wiring is empty (no
inactive beans either: a proxy builds no bean of the application's), so
no condition question is asked.

## G22. The binary is reproducible

Stage 6 compiles with `-trimpath -buildvcs=false` in a fixed
environment: no cgo, the local toolchain, `GOEXPERIMENT`, `GOAMD64`,
`GOARM64` and `GODEBUG` pinned, only the caches, module proxy settings,
`PATH`, `HOME` and `TMPDIR` taken from the caller (they change no output
byte). Measured by `TestT9ByteIdenticalBuilds`: two builds in different
directories, the second with another `HOME` and `TMPDIR`, give the same
binary.

## G23. A refusal of an inactive bean names what to change

The binary's refusal of a configuration that registers an inactive bean
names the keys its guards (its configuration classes' gates included)
consult, the condition as written for each, and the values the region
allows for that key. Where the guards consult no key (only conditions or
other beans) the refusal says so.

## G25. Definition-phase participants: modelled as data, or a question

**Question.** The review's registrar installed a filter that adds a
response header; the build asked nothing and the converted operation
lost the header (F-stamp-filter). On the pilot, Boot's cache
auto-configuration was wrongly denied because `@EnableCaching` imports
through a selector the candidate universe recorded and did not follow
(docs/pilot/reitti-wiring.md). The contract: a participant active in a
reference configuration is modelled (its effect is data in a pack,
checked against the witness) or a question, never skipped; a condition
on a bean type an unfollowed participant may supply is not "no".

**Choice.**

- `packs/participants.yaml` is the data: bean definitions the context
  registers itself (`context`), import selectors and registrars by
  class (`imports`: the classes each imports, under which class-path and
  annotation-attribute conditions, what it reads from a `.imports` or
  `spring.factories` file, and the beans it registers, with the
  auto-proxy creator's priority escalation), and beans that act in the
  definition phase or on every request (`processors`: post-processors,
  servlet context initialisers, filters and their registration beans,
  by the bean method that declares them or by type), each with its
  effect and which pack covers it or why converted operations do not
  observe it. Every entry was read from bytecode in the two services'
  jars and names its source; the ones marked judgement say so.
- The universe (`internal/spring`) follows a modelled participant: its
  imports are read as configuration classes, its registrations become
  candidates gated by the importing class, after that class's own bean
  methods, as Spring's reader orders them. It also now collects every
  `@Import` through every meta-annotation path (`Index.Imports`, as
  `ConfigurationClassParser.collectImports`: `@EnableWebSecurity`
  imports `AuthenticationConfiguration` through
  `@EnableGlobalAuthentication`, which G7's synthetic candidate stood
  in for), reads the member classes of a configuration class's
  superclasses, names an imported class by its stereotype's value, and
  resolves an auto-configuration listed with a dot before a nested
  class's name, as `ClassUtils.forName` does.
- `TestParticipantsAgainstWitness` checks the data against the witness
  boots of spring-petclinic-rest and reitti: nothing registered by jago
  that Spring did not register, nothing Spring registered denied by a
  jago guard, every modelled contribution of the type Spring gave it,
  and the beans with no candidate and the unmodelled participants equal
  to frozen lists, each with its reason (ratchets).
- Every other active participant is a question, `participant:<class>`
  for a selector or registrar, `participant:<declaring source>` for a
  processor bean, naming the class, what its kind can do, the
  configurations it is active in and the beans the witness saw with no
  static candidate. It can affect every converted operation, so
  `keep-on-java` sends them all back to Java, and an `assertion` that it
  changes nothing they do is risky (G19: a report with a case for every
  converted operation). An honoured assertion adds the beans the witness
  saw with no candidate, under every reference configuration, to the
  wiring as presence-only beans, first, so that guards over beans see
  them as Spring did. With no operation converted nothing is asked.
- Stage 2 evaluates the universe with `Probe`: while an unmodelled
  participant is active, a guard over beans that the static universe
  denies is answered by the witness when Spring registered the
  candidate from the same source, and the plan lists each such guard
  (`guards_answered_by_witness`). In the binary such a guard is
  evaluated over the wiring, which holds the witness's beans once the
  participant's assertion is honoured; otherwise the participant's
  question keeps the operations on Java.

**Measured.** `jago candidates` with the facts committed under
`pilots/`: reitti 749 Spring beans, 739 registered by both, 0 by jago
only, 0 denied by a jago guard (the ten cache beans of
docs/pilot/reitti-wiring.md are registered), 0 answered by the witness,
10 with no candidate (all registered by `DataRedisRepositoriesRegistrar`,
unmodelled); spring-petclinic-rest 502, 496, 0, 0, 0, 6 (all from
`JpaRepositoriesImportSelector`, unmodelled). The seeded application's
registrar variant (`TestT9UnmodelledParticipantIsAQuestion`) asks
`participant:seed.config.StampRegistrar`.

**Assertions are measured, not reasoned (🎯T29.1).** Three of the sixteen
petclinic assertions about participants, written from reasoning, were
refuted when a reviewer booted the real JVM without the participant:
`entityManagerFactory` (the JDBC profile's JPA transaction manager opens
an EntityManager on every call, and startup aborts without the factory),
`methodValidationPostProcessor` (`@Validated` handlers answer a negative
`@Min` path variable with a 500 `ConstraintViolationException` and no
row, and with a 201 and an insert without it) and
`authorizationProxyFactory` (startup aborts). The class is "an assertion
that a participant does not matter, accepted on a judgement". So an
assertion on a `participant:` question needs a `measurement` in every
build, `-provisional` included: the report of `jago-oracle replay` of
the suite against the original application with the participant's beans
removed (`pilots/petclinic-rest/measure`), naming the participant and
what was removed, every case passed, a passed case for each converted
operation the decision can affect (`decisions.Resolver.MeasurementProblem`).
The report is not trusted for what it is: it must be the whole replay of
the manifest's `suite` (exactly that suite's cases, once each, with totals
and verdict that agree with them) against this build's jar (the witness's
`jar_sha256`), with every bean the build says the participant contributes
removed (the bean a processor is registered as; for a selector or
registrar, the beans the witness saw with no static candidate). A report
with another suite or jar, a missing, extra or repeated case, totals that
do not add up, or a decoy bean list is refused, though the sha256 pins. A
participant measured by downgrading its bean to a plainer type
(`bean -> type`) counts as removed; that substitution is the measurement's
own claim and is named in the measure tool's README.
A participant whose absence changes an answer or stops the application
has no passing report, so nothing can assert it away; the three are
modelled instead, in `packs/participants.yaml`, with the pack that
reproduces their effect named (rt/web's method validation for
handlers, rt/jdbc's JPA transaction manager) and the application
classes that would make them act beyond it
(`unless_app_annotated`, `web_handlers_covered`). The suite is what
bounds a measurement, so every handler with a constrained parameter has a
negative case, and a seeded fault that drops the check is caught on each.

**Not modelled**, and so questions where active: repository registrars
(they scan for interfaces), the OAuth2 client's registrar and selector,
`ForwardedHeaderFilter` and `ServerHttpObservationFilter` registrations
(no pack records what they do to a request), and every application
filter or registrar.

**The second review's judgement list** (entries that reason about
request context, the task-executor alias, RSA conversion and class
proxies; "a JVM recorder could observe ... I found no independent basis
here to grade those effects harmless"). Each is now one of: sourced,
decided by the generator's code, or a question where it could act.

| Entry | Now | Kind of evidence |
|---|---|---|
| `requestContextFilter` | Kept. `FrameworkServlet.processRequest` sets both holders for every handler (spring-webmvc 7.1.0 bytecode), so the filter changes only what filters before the dispatcher see: rt/security's chain (recorded with it active) and application filters (questions of their own). | sourced; recorded by rt/security's fixtures |
| `bootstrapExecutorAliasPostProcessor` | A question when an application method declares `@Bean(bootstrap = BACKGROUND)` (`unless_app_method_annotated`); otherwise kept: an injection by that name finds no Go bean and the binary refuses. Residue: background beans of framework configuration are not looked for. | code; judgement for the framework residue. `TestT9BackgroundBeanMakesTheExecutorAliasAQuestion` |
| `conversionServicePostProcessor` (RSA) | Kept: the emitted `jagoValue` converts `@Value` only to String, int, long and boolean and refuses any other type at startup. | code |
| `forceAutoProxyCreatorToUseClassProxying` | A question whenever a converted operation's wiring has an advised method (`unless_advised`): how a class proxy differs from the generated `m__proxy` method (concrete class, self-invocation, what code reading the class sees) is not recorded. With no advised method nothing is proxied. | `TestT9AdvisedWiringMakesClassProxyingAQuestion` |
| G4, the JPA provider | A question: the `entityManagerFactory` factory bean is a processor-type participant (FactoryBean), asked about wherever it is registered; petclinic answers it with a provisional assertion. | question |

No new JVM recording was made: each entry a recording could decide is a
question where it can act. A recorder at a consumer (alias resolution,
initialisation order, the proxy's concrete class, the holders inside a
filter) is what would turn those questions back into model entries.

**Reversal cost.** Low: data.

## G24. The project's own modules, from the manifest

**Question.** A multi-module project packages every module but the one
holding the main class as a jar under `BOOT-INF/lib`; the census counts
them as the application's code from a built checkout
(docs/judgement-calls.md J24). How does a build know them?

**Choice.** The manifest's `modules:` lists file-name patterns of those
jars (`shop-core-*.jar`). `newState` adopts them right after loading
the jar (`appjar.App.AdoptModules`), before anything else reads the
application, so every stage sees their classes as the application's:
the sweep and the closure (operations, blockers, fingerprints), the
candidate universe (scanning), the inactive beans, the wiring and the
translation. A pattern that matches no jar is an error, so a typo
cannot silently leave a module to be read as a library. The patterns
are part of the build identity, and `REGION.md` lists the modules
adopted.

**Alternative.** Deriving them from a built checkout as the census does
(`census.ProjectClasses`, `OwnModule`): it needs the checkout's class
output directories, which a build's inputs do not otherwise include,
and it would make the manifest depend on a build tool's layout. The
patterns state the same fact as data the owner can read.

**Measured.** `TestModulesAreTheApplicationsCode` on
`testdata/multimodule` (an application module and a library module
holding a controller and the service both operations call): without
`modules:` the library's controller is no operation; with it both
operations close, convert and compile; a pattern that matches nothing
fails the build.

**Reversal cost.** Low.

## G26. The wiring check compares what T8 says

**Question.** The first check compared bean names in the intersection
of Spring's beans with the wiring's candidates, answered condition
classes from the witness, ran no region check, and counted a refusal as
success (F-wiringcheck-intersection, F-security-off-not-refused).

**Choice** (`internal/build/wiringcheck.go`, `jago wiringcheck`):

- **The form that counts runs the built binary**: `-bin` runs its
  `--jago.beans`, which applies the startup region check first and
  prints each registered bean's name, declared type and factory
  (`class#method` for a bean method, empty for a constructor),
  tab-separated. `--jago.identity` must equal the manifest's build
  identity, so the binary compared is this build's. Without `-bin` the
  wiring is evaluated in-process as the binary would (conditions
  answered by Go implementations and honoured assertions only, the
  constrained keys, the inactive beans and the needed beans checked),
  and the report says it is the convenience form.
- **Complete sets**: Spring's side is every bean the witness recorded
  that is an application bean (its type or its factory's class is the
  application's) or a framework bean a pack models (its type, or the
  wiring candidate's declared type, has a pack bean); the Go side is
  every bean the wiring registered. Names on either side are compared
  over the union.
- **Identity by name, concrete type and factory**: `--jago.beans`
  builds the application's beans as startup does and prints each one's
  concrete class; the check requires it to be exactly the class Spring
  recorded (a nested class's `$` and `.` spellings are one class), not
  merely assignable to the declared type (second review, finding 2,
  `TestWiringCheckComparesConcreteProducts`). A pack's bean and a
  presence-only bean report no concrete class; they are compared by
  declared type and listed in the report as such
  (`compared_by_declared_type`). Another factory (CGLIB suffixes
  stripped) is a difference.
- **The binary is started exactly as the witness started Spring**
  (second review, finding 3): in its configuration's working directory
  (the reference configuration's `dir`; a facts file of another
  configuration names the reference configuration it was booted in with
  `-base`), with that configuration's environment and nothing of the
  caller's but `PATH`, `HOME` and `TMPDIR`, and with the arguments the
  facts recorded. Facts without recorded arguments are refused.
- **A configuration outside the region is refused**, reported as
  refused with the binary's message, and not compared. A refusal of a
  reference configuration, or of a configuration the build's own region
  check accepts, fails the check with a non-zero exit
  (`TestT8WiringCheckStartsTheBinaryAsTheWitness`).
- **The in-process form** answers a condition a pack implements in Go
  from the facts being checked (it cannot run the Go), and each case says
  so; the binary is the form that counts.
- **The pilot's committed report is a test output**
  (`TestPetclinicWiringReportIsCurrent`, second review finding 8): it
  fails when `pilots/petclinic-rest/reports/t8-wiring.json` is not what
  the tree produces.
- **The report lists every difference by bean and configuration**,
  saying for a Spring-only bean whether the Go wiring has no candidate
  for it (no converted operation needs it), has one its guards did not
  register, or no static candidate exists at all.

**Measured.** `TestT8WiringCheckOnTheBinary` on the seeded application:
the reference configuration differs only by `environmentController`
(its operation stays on Java, so the Go wiring does not build it);
`--seed.quiet=true` is refused, naming the key and its allowed values.

**Reversal cost.** Low.

## G27. Nested conditions, @ConditionalOnJndi, and conditions no reference configuration reaches

**Question.** Converting spring-petclinic-rest stopped at three
condition questions that offered only keep-on-java: Boot's
`DefaultServletWebSecurityCondition` (an `AllNestedConditions`),
`MissingAlternativeUserDetailsManagerOrUserPropertiesConfigured` (an
`AnyNestedCondition`) and `OnJndiCondition`. Their reads are not
derivable from their code (G15), yet each is decidable without an
assertion.

**Choice.**

- The universe (`internal/spring`) reads a class extending Boot's
  `AllNestedConditions` as the conjunction of its member classes'
  condition annotations, read like any other; an `AnyNestedCondition`
  or `NoneNestedConditions` only where the class path decides it (a
  member that folds true, or every member folding), or where exactly one
  member is left (`AnyNestedCondition`). Anything else stays opaque.
  Sourced from the classes' bytecode; the nesting is Boot's.
- `@ConditionalOnJndi` folds to false when no `jndi.properties` is on
  the class path: a JVM has a JNDI provider only through that resource
  or a JVM system property, and a JVM system property is not
  configuration the application is given (the Go binary and the Java
  service behind it receive the same arguments and environment).
  Judgement on the JVM's launch: a service started with
  `-Djava.naming.factory.initial` is outside what a build can know.
- A condition with no Go implementation that no reference
  configuration's evaluation reaches (earlier guards on the same
  candidate or configuration class decide first) is not asked: stage 2
  asks about the conditions it reaches (docs/design/generator.md). The
  binary refuses any configuration that reaches it (its evaluation has
  no answer), the region is classified as the binary evaluates, and
  `REGION.md` lists each such condition among the refusals.

**Measured.** `TestNestedAndJndiConditionsAreRead`: none of the three is
opaque on spring-petclinic-rest, and `JndiJtaConfiguration`'s gate
folds false.

**Reversal cost.** Low.

## G28. What can change the environment or the bean factory is modelled, asked about, or named as unseen

**Question.** The second review's initializer, installed from `main`,
added a property source and enabled a conditional bean; the build
converted `GET /ping` with no question and Go answered otherwise than
Spring (finding 1). Which entry points can change the environment or
the bean factory before or during refresh, and what does the build do
with each?

**Choice** (`internal/build/bootstrap.go`, `internal/build/candidates.go`).
Everything below that the build does not model is a participant
question (G25: keep-on-java for every converted operation, or a risky
assertion that it changes nothing they do).

| Entry point (Spring Boot 4) | The build | What it relies on |
|---|---|---|
| `SpringApplication`/`SpringApplicationBuilder` calls from `main` (and the application's methods it calls, lambdas included): `addInitializers`, `addListeners`, `setDefaultProperties`, `setAdditionalProfiles`, `addBootstrapRegistryInitializer`, `setEnvironment`, `setLazyInitialization`, any builder chain | **asks**, one question per member; only the constructor, `run` and the banner mode (console output, which the oracle does not compare) are harmless | the main class's bytecode |
| `spring.factories` entries for `EnvironmentPostProcessor`, `ApplicationContextInitializer`, `ApplicationListener`, `PropertySourceLoader`, `ConfigDataLoader`, `ConfigDataLocationResolver`, `SpringApplicationRunListener`, `BootstrapRegistryInitializer`, in the application's own resources, a project module or any jar not Spring Boot's own | **asks**, one question per entry | the jars' `META-INF/spring.factories` |
| the same entries in Spring Boot's own jars (`spring-boot*`) | **models**: Boot's startup, which rt/config's environment is held to and whose beans `packs/participants.yaml`'s `context` lists | rt/config's recordings; the witness's beans |
| a property source Spring had at the ready event that the build's environment lacks | **asks** (`property-source:<name>`), except the ones Boot adds at run time: `server.ports`, the servlet init parameters, `Management Server`, `configurationProperties` | the witness's `property_sources` against rt/config's `Sources()` |
| `@PropertySource` on an application class | **asks** | the class's annotations |
| `@Import` of a selector or registrar | **models** what `packs/participants.yaml` lists (checked against the witness), **asks** about the rest (G25) | the witness's beans |
| `BeanFactoryPostProcessor`, `BeanDefinitionRegistryPostProcessor`, `ServletContextInitializer`, filter beans | **models** the listed processors, **asks** about the rest (G25) | processor entries |
| `BeanPostProcessor`, `FactoryBean`, `SmartInitializingSingleton` beans | **models** the listed ones, each with what in the application would make it act beyond its entry (`unless_app_annotated`, `unless_app_implements`); **asks** about the rest | processor entries; the application's classes |
| beans the context registers itself (`AnnotationConfigUtils`) | **models** (`context`) | the witness's beans |
| a JVM system property or a `-javaagent` given to the Java service | **cannot see**: not configuration the application is given; the Go binary and the Java service behind it receive the same arguments and environment | none |
| code an `ApplicationListener` bean runs on refresh events | **cannot see** as a definition-phase change: it runs after the bean factory is built; its effect on a converted operation is the closure's (the listener's code is reached only if called) | none |

A facts file must also have been recorded under its reference
configuration's arguments (the server port aside), or the build stops.

**Measured.** `TestT9BootstrapChangesAreQuestions` (a seed variant
whose `main` sets default properties and whose configuration class adds
a `@PropertySource`: four questions, including the two property sources
the witness saw), `TestFactoriesEntriesAreParticipants`, and the
participants ratchet, which now lists the BeanPostProcessors,
FactoryBeans and SmartInitializingSingletons of spring-petclinic-rest
and reitti that no entry models.

**Reversal cost.** Low.

## G29. The emitted server, the web pack's properties, and the facts the packs' checks consume

From the third review of the web and JSON packs (findings 7, 8 and 9,
docs/reviews/rt-web-review-round3.md), in the generator's paths:

- **The listener.** The emitted server serves on `web.Listen(ln)`: the
  proxy to the Java service forwards each request's bytes as received
  and refuses a connection not accepted through it. With a bare
  listener every Java-lane request answered 501
  (`TestTwoLaneBinaryProxiesTheJavaLane`: a two-lane seed binary in front
  of the live JVM, `GET /greeting` on Go and `GET /env` on Java, each
  compared with the JVM; it fails on the old code with the 501).
- **Properties.** The emitted startup configures rt/web with
  `ConfigFromSource(boot, &web.PropertySource{Get: env.Get, Keys:
  env.Keys})`, so map-shaped keys reach the pack's default-deny
  (`TestEmittedStartupSeesMapShapedKeys`). The other packs the emitter
  configures were checked for the same defect: rt/jdbc, rt/tx and
  rt/security receive the whole rt/config `Environment` (`$env`), which
  can enumerate (`Bind`, `Keys`), so their default-deny is theirs to
  apply; rt/json's mapper is built from the witness's dump and its
  `spring.jackson.*` properties are classified by rt/web's table (some
  "read through the witness", which holds only at the reference
  configurations: a residue of rt/web's classification, not something
  the emitter can lift); rt/log reads `logging.level.*` through
  `env.Sub`. No other entry point takes a getter alone.
- **The facts the packs' checks consume.** The production MVC witness
  now records, as rt/web's recorder does, the message converters (class
  and media types, in order) and whether each handler and exception
  handler writes a body (`responseBody`); the emitted startup calls
  `ConverterRefusal`, and the build refuses facts without the inventory
  or without `responseBody`, and sends every converted HTTP operation
  back, naming the converter, when one is not modelled
  (`TestConverterInventoryIsRequiredAndChecked`). Compared key by key
  with the packs' own recorders: the JSON dumps (both Jackson lines)
  record the same fields; rt/security, rt/jdbc and rt/tx consume no
  witness fact at startup. No other gap was found.
- **Unmodelled converters, since rt/web W42 and W46.** The emitted
  startup sets `Config.Converters` from `MVCDump.ConverterPlan()` in
  place of `ConverterRefusal`, and each route carries `Returns` and
  `BodyType` (the `@RequestBody` parameter's type as the dump spells
  it; `web.BodyAny` for an `HttpEntity` or `RequestEntity` parameter);
  the build no longer sends the operations back for an unmodelled
  converter, and still refuses facts without the inventory. The binary
  forwards to Java each request an unmodelled converter may read or
  write. The production witness records, for each converter, `canWrite`
  for every handler and exception-handler return type, Boot's error
  body (`java.util.Map<java.lang.String, java.lang.Object>`) and
  `ProblemDetail`, and `canRead` for every `@RequestBody` type: whether
  it can, asked as Spring MVC asks (a `GenericHttpMessageConverter`
  with the generic type, a `SmartHttpMessageConverter` with the
  `ResolvableType`, any other with the class; a `ResponseEntity` about
  its body, an `Optional` body about its content), and
  `getSupportedMediaTypes(class)`. **Limit:** Spring asks about the
  returned value's runtime class, the witness about the declared one.
  **Keys (corrected):** the facts are keyed as rt/web looks them up,
  with `ResponseEntity`/`HttpEntity` taken off a return type and
  `Optional`/`HttpEntity`/`RequestEntity` off a body type, repeatedly,
  from the type's spelling; the first version keyed them by the whole
  declared type, so a wrapped type's fact was never found.
  `TestConverterFactKeysAreWhatTheWebPackReads` (seed variant `advice`:
  a converter carrying the witness's facts under the keys it wrote is
  consulted for `ResponseEntity<List<Greeting>>` and an `Optional<String>`
  body; it fails on the old keys).
- **The listener.** The emitted main listens where `web.ListenAddress`
  says (`server.port`, `server.address`), which refuses a port Boot's
  binder would (`TestListenAddressRefusesABadPort`).
  `TestConverterInventoryIsRequiredAndChecked`: the seed's witness
  records Jackson writing `Greeting` as JSON and the String converter
  not writing it; with an XML converter added and no facts, `Accept:
  application/xml` is a 501 naming it (no Java service); with the fact
  that it cannot write `Greeting`, Go answers.

## G30. The security proxy's seam (rt/security S32), reviewed

The orchestrator made the seam while the generator's maker was idle
(7d833c35): the witness's `security_chains` (with `Chain.Error`) go
into `EmitArgs.SpringChains`, the emitted `jagoSecurityProxy` passes
them, and reference configurations whose chains differ are refused at
stage 5. Reviewed and kept, with one change: facts that lack
`security_chains` altogether (an older witness; the witness writes the
field, possibly empty, whenever it runs) are refused at stage 5, not
read as "no chains". Matchers are not compared across reference
configurations (only the filters): the pack builds the matchers in Go
under each configuration. The model's `AuthenticationConfiguration`
constructor names the container by the new template placeholder
`$container` (`TestPackFactoryPlaceholders`).
## G31. What the petclinic binary needed of the generator to start and serve

Found by starting the binary behind `jago hybrid` (a diagnostic on the
default port; see the pilot's README), each a defect in the generator's
paths:

- **Bean descriptors for rt/jdbc.** `BeanPropertySqlParameterSource`
  and the bean row mappers need each class's properties
  (`jdbc.RegisterBean`); none were emitted, so `POST /api/owners`
  answered 500. The witness now records Spring's own view of every
  concrete class under Boot's auto-configuration packages
  (`BeanUtils.getPropertyDescriptors`, the `class` property included:
  `bean_properties`, with `bean_properties_error`), and when converted
  code uses rt/jdbc the startup registers, before any bean is built,
  each such class that is translated and not a Spring bean, bound to
  its translated accessors (`jago_beans.go`). A class one of whose
  accessors has no translation (or is declared on an interface) is
  left out whole and named in a comment; rt/jdbc refuses it by name if
  it is used. Facts without `bean_properties` stop the build when
  rt/jdbc is used. `TestBeanDescriptorsBindTheTranslatedAccessors`.
- **The validation dump.** It held every translated class; petclinic's
  `PetDto`, translated because `GET /api/owners` returns owners with
  their pets, carries a constraint whose validator (`PetAgeValidator`)
  no converted operation runs, and the start was refused. It now holds
  the classes the converted handlers' parameter, method-validation and
  return types name, and what they cascade to.
  `TestValidatedClassesFollowCascades`.
- **`ResponseEntity<ProblemDetail>` from advice.** The writer asked
  the JSON dump for `ProblemDetail`, which the witness leaves out
  because rt/web writes it itself (`Ctx.Entity`); the start panicked.
  `TestProblemDetailEntityFromAdvice` (seed variant `advice`, compared
  with the JVM; it fails on the old template).

## G32. A JSON type no handler signature names comes from the witness, through the manifest's describe list

**Question.** petclinic's advice stores `ValidationMessageDto` values
in a `ProblemDetail` property. The witness describes the types of
handler returns and `@RequestBody` parameters, so the generated mapper
had no description of the class, and the write failed at run time
(the fourth oracle replay, docs/judgement-calls.md J47).

**Decision (the orchestrator's, 11 December 2026).** The manifest
lists such types under `describe:`. `jago witness -describe` describes
them with the application's own mapper; stage 5 keeps them (and what
they reach) in the pruned dump, generates their accessors like any
other bean, and stops the build when a listed type is missing from
the facts, naming the witness option. The list is part of the build
identity. 56bdf653 had synthesised the description from the class
file instead (`jsonany.go`); that is removed, because it is a second
implementation of Jackson's introspection and it named Jackson 2's
serializer for a Jackson 3 application.

**Not done.** The build does not find these types itself: a value of
an undescribed class reaching the mapper is refused at run time by
rt/web (501, by name). `TestDescribedTypesAreWitnessed`
(internal/build) holds the pilot's list to its committed facts; the
evidence that the generated mapper writes the type is petclinic's
build and the oracle's fifth replay, not a test in this package.
