# Review: build pipeline and generators (T8, T9)

Reviewer: Grok 4.7. The piece was not written here and was not modified.
Branch `master`. Verdict: **T9 cannot be marked achieved. T8 cannot be marked achieved.**

Measured statements are marked *measured*. Readings of source that were not executed as a probe are marked *code*. Judgements that go beyond a measurement are marked *judgement*.

## What ran

- `GOWORK=off go vet ./internal/... ./cmd/...` exited 0. *measured*
- cv job 1140 `gen-test` exited 0 after waiting on the default pool. The target vets `internal/build`, `internal/gen`, `internal/witness`, `internal/closure`, `cmd/jago` and `rt/log`, then `go test -count=1 -timeout 30m` of `internal/build`, `internal/gen`, `internal/closure` and `rt/log`. Results: `internal/build` ok (1221s), `internal/gen` ok (226s), `internal/closure` no tests, `rt/log` ok (0.3s). Vet printed nothing and the job exited 0, so vet passed. *measured*
- Independent application `docs/reviews/gen/app` (Boot 4.0.2, JDK 21, private Gradle cache under scratch). Operations: `GET /ping` (intended to convert), `GET /load` (`Class.forName` of a computed name), `GET /notice` (`MessageSource`), `GET /extra` (bean registered only by `StampRegistrar`). Also `ShoutCondition` (no Go implementation), `StampFilter` (servlet filter registered by that registrar, sets `X-Stamp`), and `HiddenToken` (`@Profile("hidden")`).
- Witness of that jar, then `jago build` with an empty decisions file: exit 3, no output directory. Plan saved at `docs/reviews/gen/plan-initial.json`. *measured*
- cv job 1175 `docs/reviews/gen/t9_probe.py`. Results in `docs/reviews/gen/t9-results.json`. The comment-only build inside that job failed with `open decisions.yaml: operation not permitted`; the same manifest was built again and the result is `docs/reviews/gen/comment-retry.json`. *measured*
- Java boots the 45s matrix timed out are in `docs/reviews/gen/java-retry.json` (90s). *measured*
- cv job 1150 `jago wiring` on the census reitti jar at the pin in `pilots/reitti/READINESS.md`, for `POST /settings/users`, `POST /settings/users/{userId}/delete` and `GET /api/v1/visits`. Summary: `docs/reviews/gen/reitti-wiring-summary.json`. *measured*
- PostgreSQL 18 container `jago-review` on `127.0.0.1:61442`, loaded with `corpus/suites/spring-petclinic-rest/schema.sql` and `data.sql`, removed at the end of the review.
- cv job 1154 witnessed spring-petclinic-rest (reference, `open-in-view=false`, `cache.type=simple`) and was killed during the virtual-threads boot (`signal: killed` under a 4 minute witness timeout, while Hibernate was still starting). cv job 1176 retried with a 12 minute timeout and added the flips that actually change beans. Bean diffs: `docs/reviews/gen/petclinic-bean-diffs.json`. *measured*
- cv job 1191 `jago wiringcheck -provisional` on `pilots/petclinic-rest/experiment-jpa-tm/jago.yaml` against those facts. Report: `docs/reviews/gen/petclinic-wiringcheck.json`. *measured*
- cv job 1206 `jago build -provisional` of that experiment manifest exited 3. The three operations were sent back because rt/json refuses the application's `ObjectMapper` (`SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS`). No binary, so `--jago.beans` was not available. *measured*

`jago wiring` does not print guards and does not evaluate them. `jago wiringcheck` compares bean *names* in the intersection of Spring's beans with the wiring's candidate names, answers condition classes from the witness, and treats a Go refusal as success (`allEqual && (equal || refused != "")` in `cmd/jago/wiringcheck2.go`). *code* for the refusal-as-success line; the runs below did not take that branch, they reported `equal: true`.

## What the maker's T9 tests assert

All five are in `internal/build/build_test.go`. The package passed, so these tests passed. What each would fail on, from the test source:

- `TestT9StopsWithStructuredQuestion` fails if `Build` does not return `QuestionsError`, if `op:GET /env` or `condition:seed.config.ExclaimCondition` lacks site, observed, permitted kinds or a fingerprint, if the env observation does not contain `org/springframework/core/env/Environment`, if the condition observation does not contain `"bean_registered":true`, if the condition's permitted kinds are not exactly `assertion` and `keep-on-java`, or if `out/` was written. It does not check the operation's permitted kinds, a second blocker, a registrar, or a stub written somewhere other than `out/`.
- `TestT9FingerprintVoidsDecision` uses `MakePlan` only. It fails if `keep-on-java` for `op:GET /env` is not honoured on the original jar, or if changing `EnvironmentController.env`'s default does not bring that question back with the old decision voided. It does not change an unrelated class, a condition class, or a `constrain` decision.
- `TestT9ByteIdenticalBuilds` builds twice from the same manifest path in one process, with `-provisional`. It compares every file except `bin/`. It fails if those files differ, or if `app/jago_wiring.go` lacks `wiring.Guard{`. It does not vary the directory, `HOME`, `TMPDIR`, or entry order.
- `TestT9AssertionNeedsEvidenceAndAnotherReviewer` writes a synthetic report. The test's own comment says the report is not evidence about the seeded application. It fails if no evidence is honoured, if the reviewer equal to the author (`build_test`) is honoured, if `result: fail` is honoured, or if a passing report with reviewer `another-reviewer` is *not* honoured. The passing report's only case is named `greeting`. That name is not the condition. The test expects that report to be honoured, and expects `REGION.md` to state the assertion and not to say `PROVISIONAL`. It does not check that a case covers the decision, that the report is newer than the code, or a sha256 mismatch.
- `TestT9DecisionCountsByKind` fails if a provisional build's plan counts are not constrain 0, lower-lane 0, keep-on-java 1, replacement 0, assertion 1, total 2, or if `REGION.md` lacks those rows and `PROVISIONAL`. It counts the provisional assertion.

## T9

### 1. An open decision point stops the build with a structured question — NOT MET

*measured.* Empty decisions, review application: exit 3, output directory not created. Four questions, each with id, site, observed, permitted kinds and a fingerprint:

| id | site | permitted |
|---|---|---|
| `condition:review.config.ShoutCondition` | condition class, guarding `ReviewConfig#exclaim` | `assertion`, `keep-on-java` |
| `op:GET /extra` | `ExtraController.extra` | `keep-on-java`, `replacement`, `assertion`, `lower-lane` |
| `op:GET /load` | `LoadController.load`, first blocker `Class.forName` line 15 | the same four |
| `op:GET /notice` | `NoticeController.notice`, first blocker `MessageSource` | the same four |

`GET /ping` was lane `go` in the plan and was not a question. No Go was written while any question was open.

The questions that were asked are structured. The criterion is still not met, because of the cases below (findings `F-stamp-filter`, `F-whole-operation-kinds`, `F-notice-blockers`, `F-condition-keep`).

### 2. Kind and fingerprint; changing the code voids the decision — NOT MET

*measured* where a decision is voided, and *measured* where a real change is not.

- `keep-on-java` for `GET /notice` was voided when the ldc string `fallback-notice` became `fallback-notice-edited`. The question returned (exit 3).
- A decision for `GET /load` whose fingerprint was copied from `GET /notice` was voided. The question returned.
- `assertion` for `ShoutCondition` was voided when the compared string `"true"` became `"TRUE"`. The question returned.
- Changing `HiddenToken` from `"hidden"` to `"hidden-edited"` (a class none of those decisions name) did not void them. The provisional build exited 0.
- Inserting a comment above `class ShoutCondition` did not void the assertion. Exit 0, assertion still honoured (`docs/reviews/gen/comment-retry.json`). Line numbers are not in `Code.Digest`.
- Changing `LoadController` so the computed name is `java.util.` plus the argument, instead of `java.lang.`, did **not** void `keep-on-java` for `GET /load`. The class file's SHA-256 changed (`javap`). The plan's fingerprint stayed `05264e1b833a74a7f7d00e63116f011d8d9bc78558cb98a3b6079ab3cbf1b668`, the decision was honoured, and the build exited 0. The string is a `StringConcatFactory` bootstrap argument. Methods are fingerprinted before the class's `BootstrapMethods` attribute is parsed (`internal/classfile/classfile.go` parses methods, then bootstrap methods; `code.go` hashes an `invokedynamic` with `c.Bootstrap`, which is still empty). *code* for that order; *measured* that this edit did not void the decision.
- `constrain` on `key:review.greeting` with fingerprint `deadbeef`, and again with `not-a-fingerprint`, was honoured (count constrain 1) and did not become a question. The plan lists it under `stale` because a `key:` id is never passed to `Ask`, so it is "unused", and the build still applies the allowed set (`internal/build/build.go` appends every `key:` and `region:single-point` constrain to `Honoured` with no fingerprint check). *measured* on the review app; *code* for the loop. The demonstration file already ships `key:petclinic.security.enable` with `fingerprint: ''`.

`keep-on-java` and `assertion` are voided when the bytes `Code.Digest` covers change. They are not voided for every change of the code the decision concerns. `constrain` is not tied to a fingerprint at all.

### 3. Two builds from the same inputs are byte-identical Go — MET

*measured* on the review application, provisional builds, 186 files excluding `bin/`:

- A second build from the same manifest in another directory: no source file differed.
- The same inputs with `HOME` and `TMPDIR` pointed at empty scratch directories: no source file differed.
- The reference-config argument list reversed (`--review.greeting=Hello` and `--server.port=0`): both builds exited 0 and no source file differed.
- Decision entries reversed: every `.go` file matched the unshuffled build. `REGION.md` differed only in the SHA-256 of `decisions.yaml` itself, which is a different byte string. Stage 6 of that one build failed because `go build` could not open files in the shared GOCACHE (`could not import reflect`, `no such file`) while other Go builds were running. That is an environment failure of the compile check. The generated Go had already been written and matched.

The compiled `bin/review` was not byte-identical across directories or across `HOME` (`bin_same: false`). The acceptance text says byte-identical Go. The generated Go was. The contract's word "output" also covers the binary; that difference is finding `F-binary`.

### 4. Replacement and assertion wait for a covering oracle run and another reviewer — NOT MET

*measured.*

Refused, question left open, no Go:

- assertion with no evidence: `no evidence recorded`
- reviewer equal to `by` (`maker`): `reviewer other than its author`
- report `result: fail`: `records differences or errors`
- report sha256 all zeros: `does not match the recorded sha256`
- `replacement` of `op:GET /notice` with a passing report, reviewer `other-reviewer`, answer `go: stub`: `a replacement decision for a whole operation is not implemented; only keep-on-java is`
- `assertion` of that same operation, same evidence: `a assertion decision for a whole operation is not implemented`
- `lower-lane` of `op:GET /load`: `a lower-lane decision for a whole operation is not implemented` (this kind is risk-free in the contract, and the question lists it)

Honoured, exit 0, `REGION.md` did not say `PROVISIONAL`:

- assertion `holds: true` for `ShoutCondition`, reviewer `other-reviewer`, report dated 2020-01-01 whose only case is `some-other-application`.

The refusal text says the oracle run must cover the decision. The check (`ReportPassed`) requires `result: pass`, `failed: 0`, `errors: 0`, and every case passing. It does not read the case name, and it does not compare the report's time with the code. The maker's own test honours a case named `greeting` for `ExclaimCondition`, which is the same hole. `-provisional` honours a fingerprint-matching assertion with no evidence and writes `PROVISIONAL` into `REGION.md` and the process banner. That flag behaved as the maker described. It is not a substitute for the covering run the criterion requires.

### 5. The build reports the decision count by kind — MET

*measured.* Provisional review build, plan and `REGION.md`: assertion 1, constrain 1, keep-on-java 3, lower-lane 0, replacement 0, total 5. The comment-retry stdout was `decisions honoured: 5 (assertion 1, constrain 1, keep-on-java 3, lower-lane 0, replacement 0)`. The count includes the provisional assertion and the `constrain` whose fingerprint is `deadbeef`. The number is reported. It is not a count of decisions that survived the checks in criteria 2 and 4.

## T8, pilot (reitti)

`pilots/reitti/READINESS.md`: nothing converts, and stage 2 cannot build the reference environment because `application.properties` sets `spring.config.import` and `rt/config` refuses it. The manifest's jar path does not exist on this machine. The wiring command used the census jar at the same pin.

| Criterion | Verdict |
|---|---|
| 1. Ordered guarded candidates; no baked value unless a decision fixes it | PARTLY MET |
| 2. Registered beans equal Spring for each reference configuration and each applicable single-key change | NOT JUDGED |
| 3. A configuration outside the region is refused at startup, naming the key and the allowed set | NOT JUDGED |
| 4. The same files and environment variables, Boot precedence, relaxed binding | NOT JUDGED |
| 5. One-point region, no guards | NOT JUDGED |

Criterion 1, *measured*: `jago wiring` printed 117 candidate rows (110 distinct names) for the three operations. 102 of those names are in `pilots/reitti/facts/default.json` (749 beans). Eight names are absent: `oidcSecurityConfiguration`, `clientRegistrationRepository`, `oauth2LoginConfigurer`, `oidcLogoutSuccessHandler`, the OAuth2 client properties bean, `reactiveClientRegistrationRepository`, `redisConnectionFactoryVirtualThreads`, `inMemoryUserDetailsManager`. Those match the configuration-dependent beans the readiness note leaves guarded (OIDC off, virtual threads off, reactive OAuth). The command also named three unsupported injections (`ObjectProvider`, a programmatic `CacheManager`, a programmatic `ApplicationContext`). It did not print a guard, and it did not evaluate one, so this is a name overlap with the reference boot. Criteria 2 to 5 need an environment `rt/config` will load and a binary or a wiring check. Neither exists for reitti today. The demonstration below is not a substitute.

## T8, demonstration (spring-petclinic-rest)

The reference build converts nothing (JPA transaction manager). The experiment build, which replaces that bean under `-provisional`, stops at the `ObjectMapper` and writes no binary. Comparison is `jago wiringcheck`, in-process, conditions answered by the witness. The published `pilots/petclinic-rest/reports/t8-wiring.json` is that same check, including `petclinic.security.enable=false` reported `equal: true`.

| Criterion | Verdict |
|---|---|
| 1. Ordered guarded candidates; no baked value unless a decision fixes it | NOT JUDGED |
| 2. Registered beans equal Spring | NOT MET |
| 3. Refusal at startup naming the key and the allowed set | NOT JUDGED |
| 4. Same files, environment, precedence, relaxed binding | NOT JUDGED |
| 5. One-point region, no guards | NOT JUDGED |

Criterion 1 is not judged because no generated wiring file was produced: the build stopped before emit. wiringcheck reports 33 candidates. That is a count, not the guard text, and not a check that a value was left unbaked.

Criterion 2, *measured*. Reference boot: 502 beans, profiles `postgres,jdbc`, `petclinic.security.enable=true`, and `spring.jpa.open-in-view` already `false`. wiringcheck, for every facts file, reported equal, with Spring's side at 23 names (22 when security was off), not 502.

Bean identity below ignores `jdk.proxy2.$ProxyN` number changes on `entityManagerFactory` and `jpaSharedEM_entityManagerFactory`. Those numbers moved and the factory method did not.

- `spring.jpa.open-in-view=false` and `spring.cache.type=simple`: no bean added, removed, or changed. The first is already the reference value. The second changes class loads in `docs/research/measurements.md` and does not change a bean this witness records.
- `spring.jpa.open-in-view=true` added `openEntityManagerInViewInterceptor`, `openEntityManagerInViewInterceptorConfigurer`, and `JpaBaseConfiguration$JpaWebConfiguration`. wiringcheck stayed at 23 and 23. Those three names are outside the candidate set.
- `spring.threads.virtual.enabled=true` added `tomcatVirtualThreadsProtocolHandlerCustomizer`. `applicationTaskExecutor` changed from `ThreadPoolTaskExecutor` via `applicationTaskExecutor` to `SimpleAsyncTaskExecutor` via `applicationTaskExecutorVirtualThreads`. The two builder beans kept their types and changed factory method to the `VirtualThreads` variants. wiringcheck stayed at 23 and 23. The added name is outside the candidate set. A name that stays in both sets hides the type and factory change.
- `management.server.port=9090` added five beans (`childManagementContextInitializer`, the management-server properties bean, `DifferentManagementContextConfiguration`, `TomcatServletManagementContextAutoConfiguration`, `servletWebChildContextFactory`) and removed fourteen (the same-context management configuration and its enable class, `controllerEndpointHandlerMapping`, `webEndpointServletHandlerMapping`, `endpointJsonMapperWebMvcConfigurer`, the servlet endpoint registrar and filter, the CORS properties bean, the security request-matcher configuration and its MVC class, `requestMatcherProvider`, and the WebMVC endpoint configuration plus its health class). wiringcheck stayed at 23 and 23. None of those nineteen names are in the candidate set.
- `petclinic.security.enable=false` added `disableSecurityConfig` and removed 22 beans: `basicAuthenticationConfig`, `passwordEncoder`, `_prePostMethodSecurityConfiguration`, `authorizationProxyFactory`, `authorizeReturnObjectAdvisor`, `authorizeReturnObjectHintsRegistrar`, `authorizeReturnObjectMethodInterceptor`, `methodAuthorizationManagerPostProcessor`, `methodResultAuthorizationManagerPostProcessor`, `AuthorizationProxyConfiguration`, `AuthorizationProxyWebConfiguration`, `MethodObservationConfiguration`, `preAuthorizeAuthorizationAdvisor`, `preAuthorizeAuthorizationMethodInterceptor`, `postAuthorizeAuthorizationAdvisor`, `postAuthorizeAuthorizationMethodInterceptor`, `preFilterAuthorizationAdvisor`, `preFilterAuthorizationMethodInterceptor`, `postFilterAuthorizationAdvisor`, `postFilterAuthorizationMethodInterceptor`, `prePostAuthorizeExpressionHintsRegistrar`, `webTargetVisitor`. `filterChain` stayed, and its factory bean changed from `basicAuthenticationConfig` to `disableSecurityConfig`. wiringcheck reported equal, 22 and 22, and did not refuse. The decisions file allows only `true` for that key. One candidate name disappeared on both sides. The other removed names, the added `disableSecurityConfig`, and the factory change were invisible to the check.

Criteria 3 to 5 were not run on a petclinic binary, because none was produced. The same checks on the review application are in the next section and are not a demonstration result.

## Startup and configuration, review application

*measured*, except where a Java boot in the first matrix hit the 45s limit and was replaced by `java-retry`.

Both processes, where Java stayed up:

| input | Java `GET /ping` | Go `GET /ping` |
|---|---|---|
| reference | `Hello, there!`, header `X-Stamp: programmatic` | `Hello, there!`, no `X-Stamp` |
| `--review.not-a-key=1` | same body, header present | same body, header absent |
| `REVIEW_GREETING=FromEnv` | `FromEnv, there!`, header present | `FromEnv, there!`, header absent |
| profile `extra` (`application-extra.properties`) | `FromProfile, there!` | `FromProfile, there!` |
| `--review.greeting=FromArg` | `FromArg, there!` | `FromArg, there!` |
| profile `extra` and `REVIEW_GREETING=FromEnv` and `--review.greeting=FromArg` | `FromArg, there!` | `FromArg, there!` |
| `--review.greeting=nope` | `nope, there!` | refused: `configuration key review.greeting is "nope", outside the supported region; allowed: Hello, FromEnv, FromProfile, FromArg, FromFile` |
| profile `hidden` | started, `Hello, there!` | refused: `bean hiddenToken (review.config.HiddenConfig#hiddenToken) would be registered; no reference configuration registers it, so its code is not part of this binary` |
| `REVIEW_QUIET=true`, assertion carries keys `(unset)` and `false` | `Hello, there.` | refused: `configuration key review.quiet is "true", outside the supported region; allowed: (unset), false` |
| `REVIEW_QUIET=true`, assertion has no keys | `Hello, there.` | `Hello, there!` |

Relaxed binding, the packaged profile file, the command line, and command-line over environment over profile file all matched on the body. An unknown key was ignored by both. A value outside the constrained set was refused with the key and the allowed set. The inactive bean was refused with the bean's name and source, and without an allowed set.

The one-point region (`region:single-point` → `default`) emitted four candidates, every one `Guards: nil`, and no `wiring.Guard{` literal (`docs/reviews/gen/t9-results.json`, `single-point-guards`). `exclaim` is unconditional. `--review.greeting=nope` was still refused, by the constrain decision's allowed set. `REVIEW_GREETING=FromEnv` was accepted and the body was `FromEnv, there!`, so the reference value `Hello` was not baked.

`GET /ping`'s generated method calls `PingService.ping`. There is no stub in that operation. `StampFilter` and `StampRegistrar` do not appear in the generated wiring.

This matrix was not repeated on the maker's seeded application. `gen-test` compiles that seed and runs `TestT9*`; it does not boot the binary against Java for these inputs.

## Findings

**F-stamp-filter.** Expected: `StampRegistrar` is a definition-phase participant (principles section 6), so the build asks, or the converted `GET /ping` sends `X-Stamp: programmatic` as Java does. Happened: the open plan has no question naming the registrar or the filter. Java sends the header. Go does not, on every pair where both served. *measured*

**F-whole-operation-kinds.** Expected: `lower-lane` is honoured (risk-free, faithful by construction), and `replacement` and `assertion` of an operation are honoured once a covering oracle report has passed and another reviewer has accepted them. Happened: all three are listed on the question and then refused with `not implemented; only keep-on-java is`, including the two that carried a passing report and reviewer `other-reviewer`. *measured*

**F-evidence-no-coverage.** Expected: a report that does not cover the decision, or is older than the code, is not enough. Happened: case `some-other-application`, mtime 2020-01-01, was honoured with no `PROVISIONAL` banner. The maker's test expects a case named `greeting` to honour `ExclaimCondition`. *measured*

**F-constrain-no-fingerprint.** Expected: a constrain decision carries a fingerprint of the code it concerns, and a wrong fingerprint voids it. Happened: `deadbeef` and `not-a-fingerprint` were honoured. The id is reported stale and the allowed set is applied. `pilots/petclinic-rest/decisions.yaml` uses `fingerprint: ''` on `key:petclinic.security.enable`. *measured*

**F-fingerprint-ignores-concat-recipe.** Expected: editing the expression `Class.forName` is called on voids `keep-on-java` for `GET /load`. Happened: `java.lang.` to `java.util.` changed the class file and not the fingerprint. The question did not return. A direct ldc (`fallback-notice`, and `"true"` in `ShoutCondition`) did void. *measured*

**F-condition-keep.** Expected: `keep-on-java` is a permitted answer for a condition question, so it is honoured or refused as that kind. Happened: the build refused it with `an assertion about a condition must answer holds: true or false`. *measured*

**F-notice-blockers.** Expected: the observation names what was seen. Happened: `GET /notice` has `blocker_count: 2` and only the first blocker (`MessageSource`) in the observation. The condition observation does not name `review.quiet`. *measured*

**F-wiringcheck-intersection.** Expected: the registered beans equal what Spring reports. Happened: wiringcheck reported equal while the witness bean set gained or lost the beans listed in the demonstration section. The check drops any Spring bean whose name is not one of the 33 candidates, and it compares names, so a new class behind an old name is equal. *measured*

**F-security-off-not-refused.** Expected: `petclinic.security.enable=false` is outside the allowed set `{true}`, so the Go side refuses and names the key. Happened: wiringcheck reported equal, 22 and 22, `go_refused` empty. The in-process path does not run the startup region check. *measured*

**F-inactive-bean-message.** Expected, by the T8 sentence: a configuration outside the region is refused naming the key and the allowed set. Happened for profile `hidden`: the refusal names `hiddenToken` and `HiddenConfig#hiddenToken`, and does not name an allowed set. The out-of-set key `review.greeting=nope` does name the key and the allowed set. *measured*

**F-g15-without-keys.** Expected: an assertion that the condition holds does not let a later configuration make Go and Spring disagree without a refusal. Happened: with no `keys`, `REVIEW_QUIET=true` makes Java return `Hello, there.` and Go return `Hello, there!`. With keys `(unset)` and `false`, Go refuses and names the key and the allowed set. *measured*

**F-binary.** Expected if "output" is the whole directory: two builds are byte-identical, binary included. Happened: generated Go matched; `bin/review` did not, across directories and across `HOME`. *measured*

**F-asserted-from-ignores-fingerprint.** `assertedFrom` answers condition classes from every assertion in the file whose `holds` is a bool, with no fingerprint check and no honour check. `jago wiringcheck` uses it. A voided assertion can still answer the in-process check. *code*. Not executed as a probe.

## Flagged decisions

**G4.** *measured* that the reference boot registers `entityManagerFactory` from `HibernateJpaConfiguration`. *code* that the generated region check refuses `spring.jpa.hibernate.ddl-auto` other than `none` or `validate`, and `spring.jpa.generate-ddl=true`, only when `SessionFactory` is on the classpath, and does not refuse the provider bean for being registered. *judgement*: that is a departure from the contract's "a JPA provider bean stops the binary", and the maker's note already says so. No converted petclinic binary was produced, so there is no measured request on which Go and Spring disagree because of it. The reference build leaves the operation on Java, where Hibernate does run.

**G2.** *judgement*: no case was built in which a self-contained family's advice dropped a behaviour Spring performs for a converted operation. The catalogue skip is silent if the family is wrong. Not measured.

**G8.** *judgement*: no case was found where a `@Bean` method reads state an `@Autowired` method set and the generated order disagrees with Spring. `BasicAuthenticationConfig.passwordEncoder` returns `new BCryptPasswordEncoder()` and does not read the injected `DataSource`. Not measured.

**G15.** *measured* silent difference, finding `F-g15-without-keys`. The keys are optional. Omitting them is the path on which Go and Spring disagree and the build does not ask again.

**G10.** *judgement*: no operation was constructed whose modelled member resolved through a supertype and then silently mis-compiled. Stage 4 sends a translator diagnostic back as a question. Not measured as a silent difference.

**G6.** *judgement* on mappings: `GET /ping`'s body matched Java wherever both served, which is one route. No second mapping was compared with the embedded dump. The missing `X-Stamp` header is `F-stamp-filter`, a filter the registrar installs, not a mapping the dump got wrong.

**G9.** The experiment's bean replacement never reached an oracle: `-provisional` got as far as translate, then the `ObjectMapper` sent the operations back (job 1206). *measured* that a whole-operation `replacement` is refused as unimplemented even with a passing report. *judgement*: the evidence check that honoured `some-other-application` is the same check a `bean:` replacement uses, so a report about a different case would honour a Go expression. That was not executed against a `bean:` id.

## Verdict

T9: criteria 1 NOT MET, 2 NOT MET, 3 MET, 4 NOT MET, 5 MET. **T9 cannot be marked achieved.**

T8 on the pilot: criterion 1 PARTLY MET, criteria 2 to 5 NOT JUDGED. **T8 cannot be marked achieved.** The demonstration does not fill those gaps. On the demonstration, criterion 2 is NOT MET and criteria 1, 3, 4 and 5 are NOT JUDGED.
