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

**Risk.** A JPA provider can do other things at startup (an
`Integrator`, entity listeners on a schema-validation path). Judgement;
**worth review**, since it departs from the contract's wording.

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
under `-provisional`. Used only by the spring-petclinic-rest experiment
(pilots/petclinic-rest/experiment-jpa-tm), never by its reference
decisions.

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

## G15. A condition assertion names the keys its condition reads

**Question.** An assertion fixes an opaque condition's value for the
whole region; nothing stops a configuration from changing what the
condition would read.

**What was measured.** The T8 check on the seeded application:
`ExclaimCondition` reads `seed.quiet`; with the assertion `holds: true`
and `--seed.quiet=true`, the binary registered `exclaim` where Spring
registered `period`.

**Choice.** An assertion's answer may carry `keys:`, each key with the
values for which it holds (`(unset)` for absent). The build adds them to
the constrained keys and the binary refuses any other value at startup,
naming the key and the allowed set. The keys are part of the risky
claim: the reviewer who accepts the assertion accepts the list.
`--jago.beans` applies the region check before printing, so a refused
configuration prints no beans.

**Alternative.** Translating the condition class to run at startup
(principles section 4's first option): the better answer where the
condition's code closes.

**Reversal cost.** Low.
