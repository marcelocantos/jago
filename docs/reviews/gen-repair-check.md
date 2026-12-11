# repaired after rejection, checked against the reviewer's cases, not re-reviewed

Checker: Grok 4.7. The repair's authors are a Claude Opus 5.5 delegate and Claude Mythos 5.2. This checker did not write the repair and did not edit it. No file under rt/, internal/, cmd/, packs/, pilots/, oracle/ or corpus/ was edited. corpus/sealed/ and docs/reviews/T6/ were not read. The oracle's petclinic replay was not run.

Measured tree: `468ce91cab3ec1fd812ec73b91169f3781f05d44` (master, "J49: the security repair checked against the reviewer's cases by a Grok 4.7 delegate; the bypass is closed"). The repair commits `75f66199` and `93ce641f` are ancestors of that tree (read: `git merge-base --is-ancestor`). The check ran in a detached worktree of that commit, with `GOWORK=off`, JDK 21 (`/usr/libexec/java_home -v 21`, Temurin), and Gradle `--max-workers=2 --no-daemon` against a private Gradle home under the scratch directory. The main working tree was not built or tested. One Gradle, JVM or oracle process at a time.

Frozen tree of the review: `9980a0a0`, recorded in [docs/reviews/gen-review-round2.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-review-round2.md) and [docs/reviews/gen-round2/results/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-round2/results). The probes were the committed drivers under [docs/reviews/gen-round2/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-round2). No probe source was edited. Every setup change is listed under "What was changed so a probe could run". Raw outputs are under [docs/reviews/gen-repair-check/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check).

| Finding | Label |
|---|---|
| 1. Main-installed initializer | CLOSED |
| 2. Factory products reported equal | CHANGED |
| 3. Wiring check drops the reference config and exits 0 | CHANGED |
| 4. Fingerprints survive the determining change | CLOSED |
| 5. Report accepted without a recorded candidate build | CLOSED |
| 6. Module name leaves the build identity unchanged | CLOSED |
| 7. Independent route listed as affected | CLOSED |
| 8. Petclinic wiring 43 against 0 | CLOSED |
| 9. Replacement question's observed field is an instruction | CLOSED |

Nothing in the nine is STILL OPEN. Findings 2 and 3 are CHANGED because the reviewer's wiring check was not reached: those fixtures now stop on the initializer questions from finding 1, and no binary is written. The optional web-pack generator cases were NOT RERUN.

## 1. Main-installed initializer

Evidence: measured. Probe: `bootstrap_probe.py`, after `extensions.mvc()` had created the source tree the probe reads. Case `initializer-build`.

Frozen, at `9980a0a0`. The build exited 0 with an empty question list. Java returned `FromInitializer, there!`. Go returned `Hello, there!`. The witness listed `hiddenToken` and the property source. The binary wiring check saw the beans differ (the review's command log records that wiring check at status 1). The MVC fixture was already caught: `GET /ping` listed four cross-cutting blockers, and Java sent `X-Review-Mvc: active`.

Now. `initializer-build` status 3, `output_exists` false, no binary at `initializer-build/out/bin/review`. Stderr:

`jago: build identity 57a7be70c4662624151b3b894a70b2ceec473b9b298ff446871217fc25eead2d`

`jago: 2 open decision points: participant:main:org.springframework.boot.SpringApplication.addInitializers, participant:property-source:review-bootstrap`

Both questions affect `['GET /ping']` and permit `keep-on-java` and `assertion`.

- `participant:main:org.springframework.boot.SpringApplication.addInitializers`. Site `main main:org.springframework.boot.SpringApplication.addInitializers, imported by review.ReviewApplication`. Observed why: `the main method calls org.springframework.boot.SpringApplication.addInitializers, which customises SpringApplication and is not modelled`. Observed can: `changes the environment or the bean factory before or during the context's refresh, where no bean candidate shows it`. `active_in` is `["default"]`.
- `participant:property-source:review-bootstrap`. Observed why: `Spring's environment had property source "review-bootstrap" under [default], which the build's environment does not hold`.

Java HTTP is still 200, body `FromInitializer, there!` ([http-initializer-java.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/http-initializer-java.json)). There is no Go HTTP answer: the conversion stopped and wrote no binary. The witness of that boot still selected bean `hiddenToken`, type `review.config.HiddenToken`, factory `hiddenConfig#hiddenToken`, and the property sources include `review-bootstrap` ([initializer-witness.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/initializer-witness.json)).

The MVC comparison still holds. `mvc-open` status 3. `op:GET /ping` has `blocker_count` 4: `WebMvcConfigurer`, `InterceptorRegistry`, `HandlerInterceptor` and `HttpServletResponse`, all cross-cutting at `review.config.MvcStamp`. Java `GET /ping` is 200, body `Hello, there!`, header `mvc=active` ([http-mvc-java.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/http-mvc-java.json)). `mvc-resolved` status 3, the only remaining question `op:GET /ping`.

Label: CLOSED. An initializer installed from main raises two questions and stops the conversion. Go does not answer.

## 2. Factory products reported equal

Evidence: measured. Probe: `factory_probe.py`, unmodified. Case `factory-build`.

Frozen. `jago wiringcheck -bin` exited 0. The text was `equal ... Spring 3, Go 3, equal 3, differences 0`. Java body `red`. Go body `blue`. The witness bean type was `review.Red`.

Now. `factory-build` status 3, `output_exists` false, no binary. The two questions are the same initializer questions as finding 1, both affecting `GET /ping`. The factory fixture installs that initializer, so the build stops before a binary exists and `jago wiringcheck -bin` is not invoked. [commands.jsonl](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/commands.jsonl) has `factory-build` at status 3 and no wiring-check row for this case. Java still returns 200, body `red` ([http-factory-java.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/http-factory-java.json)). The witness still records the label bean as type `review.Red`, factory `reviewApplication#label` ([factory-witness.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/factory-witness.json)). There is no Go body and no wiring verdict.

Label: CHANGED. The false-equal report does not occur. The wiring check does not run, so it does not report the differing concrete product and it does not exit non-zero on that comparison. No decisions were added to force a binary.

## 3. Wiring check drops the reference configuration

Evidence: measured. Probe: `file_reference.py`, unmodified.

Frozen. `jago wiringcheck -bin` printed `exit 0`, then `refused ... review.extension is "(unset)" ... allowed: on`. The review's command log records that check at status 0.

Now. `file-reference-witness` status 0. `file-key-question` status 3, questions `key:review.extension` plus the two initializer questions. The probe then built with the key decision applied: `file-reference-build` status 3, and the only questions are the two initializer questions. `output_exists` false. The binary path `file-reference-build/out/bin/review` is absent; opening it raises `FileNotFoundError`. The probe calls `serve()` on that path without checking it, so the run stops there. [commands.jsonl](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/commands.jsonl) has no wiring-check row for this case. The wiring check does not start the binary, and it has no exit status.

Label: CHANGED. The drop-config-and-exit-0 outcome does not occur. The check is not reached, because the same initializer questions stop the build.

## 4. Fingerprints survive the determining change

Evidence: measured. Probes: `more_controls.py` (key-reader half) and `resource.py`, both unmodified. Both depend on `probe.py`'s `original()` outputs, which were produced first.

Constructor assignment. Frozen: the build exited 0, the `key:review.greeting` fingerprint beginning `aff2c338` still counted, `voided` was `[]`, and Java returned `Hello revised, there!`. The frozen file records status 0, honoured 6, voided `[]`.

Now. `key-reader` status 3. Decisions: honoured 5 (keep-on-java 3, assertion 2), `risk_free` 3, `voided` `["key:review.greeting"]`. The two assertions are marked provisional. The reopened question's fingerprint begins `7b7ebc5af427fd8c`. The decision that was voided carries fingerprint `23ff181845f169ae…` (the fingerprint the current provisional build issued; the frozen tree's surviving fingerprint began `aff2c338`). `read_by` is still `["@Value \"${review.greeting:Hi}\" injected into pingService (review/service/PingService)"]`. Java is 200, body `Hello revised, there!` ([http-key-reader-java.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/http-key-reader-java.json)).

Resource. Frozen: the keep for `GET /notice` stayed honoured after the bundle change, while Java went from `fallback-notice` to `from-new-bundle`.

Now. `resource-before` status 3, honoured 1 (the keep), voided `[]`. The notice operation's lane is `java`, reason `kept on Java by decision: first blocker framework-type org/springframework/context/MessageSource`. Java body `fallback-notice`. The honoured decision's fingerprint begins `4b2591bc70fe`. `resource-after` status 3, honoured 0, voided `["op:GET /notice"]`. The reopened question's fingerprint begins `14a3f89f39e43214`. Lane `java`, reason `open question: first blocker framework-type org/springframework/context/MessageSource`. Java body `from-new-bundle`. The other open questions (`ShoutCondition`, `/extra`, `/load`, `StampRegistrar`) were already open against a decision file whose only keep was the notice. They are the fixture's unanswered questions, not the defect under test.

Label: CLOSED on both named cases. The constructor assignment voids `key:review.greeting`. The resource change voids `op:GET /notice`.

## 5. Report accepted without a recorded candidate build

Evidence: measured. Probes: `oracle_probe.py`, `coverage.py`, `failed_report.py`, and the pack-overlay tail of `more_controls.py`.

Frozen. The genuine two-route report was accepted. `maker-real-acceptance` status 0, and the strict seed honoured the keep and the assertion. The accepted region named the reviewer as its source. The report itself had no candidate build identity. Same-author, bad hash, stale identity, a missing route and a real HTTP difference were refused. The greeting-only refusal text was `has no passed case for GET /status, which this decision can affect`.

Now. The two-route oracle report's result is `pass`, passed 2, failed 0. Case `greeting` dispatched and covered `GET /greeting`. Case `status` dispatched and covered `GET /status`. The report object's keys are `tool`, `suite`, `reference`, `candidate`, `result`, `passed`, `failed`, `errors`, `cases`, `precision`, `limits`. There is no candidate build identity. `candidate` is the string `go (<recording path>)`.

`maker-real-acceptance` status 3, `output_exists` false, no binary, no accepted replay. Build identity `958c8e64d0428c7a555bf038ee641c2d57a9aa5709c3a245c83f766c33307276`. The question `condition:seed.config.ExclaimCondition` affects only `['GET /greeting']`. Refused text:

`oracle report <scratch>/oracle-both-routes/report.json records no candidate build identity; the identity a reviewer states (build_identity) is not enough: the oracle must record the identity of the build it judged (this build is 958c8e64d0428c7a555bf038ee641c2d57a9aa5709c3a245c83f766c33307276)`

The same sentence is the refusal for `maker-evidence-greeting` and `maker-evidence-status-only`. The missing-route sentence from the frozen tree is not what this build prints, because the identity check fires on a genuine pass before a route check is the reason shown.

Controls that still refuse by name:

- `maker-same-author` and `maker-same-author-case`: `a assertion decision must be accepted by a reviewer other than its author (build_test)`. The spaced and cased author is still treated as the author. Reviewer identity remains a string comparison. J39 left that.
- `maker-checksum`: `does not match the recorded sha256`.
- `maker-stale-decision`: the evidence states the report judged build `958c8e64…`, not this build `7d2fbea6…`.
- `maker-stale-accepted-report`: the same shape, this build `e6301938…` against stated `958c8e64…`.
- `real-failing-report` status 3. The registrar-header oracle result is `fail`, failed 1, case `GET /ping`. Both `condition:review.config.ShoutCondition` and `participant:review.config.StampRegistrar` are refused with `records differences or errors`. Honoured 4.

Pack overlay, re-run once `maker-real-acceptance/jago.yaml` existed. Exit 3. Identity `9005250c2d47fde3ecf8fc48353b2a1bd9ab9fd2491bee1144b9f0b0712927b5`, which differs from the acceptance build `958c8e64…`. The question refuses because the evidence states the report judged `958c8e64…`, not this build. A one-line pack comment still changes the identity. The first execution of that tail exited 1 because the manifest did not exist yet; that run is setup order, and [pack-change.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/pack-change.json) is the second run.

Label: CLOSED on the reviewer's acceptance case. The genuine passing report that does not itself record the build is no longer honoured. What happens is a refusal by name. No final binary was produced from that evidence. The string reviewer identity is the residue J39 left with the architect.

## 6. Module name leaves the build identity unchanged

Evidence: measured. Probe: `more_controls.py`, module-name half, unmodified.

Frozen. Both executables returned the same `--jago.identity`. The executable hashes and the module lines differed.

Now. Both builds exited 0.

| Build | `--jago.identity` | binary sha256 | go.mod |
|---|---|---|---|
| provisional | `f35d47440abe8f66472949c776e5f764f8fa0f0f09f65effd2e8ec1134e45b77` | `3c792f65d126bc5c8484fb88e2a16319b2ad1806f6b1061ea8b8f814ce6831d1` | `module example.com/review` |
| module-name | `a1c11c0dcc4d92e735bcd9ea54f0d5f504669881776dcbf74d2694f98f7d30eb` | `d4525ab94c114bfa63c2f0cbf62021ba3b2831f073baf0abc25577805b2224d7` | `module example.com/renamed` |

The plan identity matches the identity the binary reports, on each build. The pack-overlay control in finding 5 also changes identity (`958c8e64…` to `9005250c…`).

Label: CLOSED. The two module names give different build identities.

## 7. Independent route listed as affected

Evidence: measured. Probe: `oracle_probe.py`, unmodified. Cases `maker-open`, `maker-evidence-greeting`, `maker-evidence-status-only`.

Frozen. `condition:seed.config.ExclaimCondition` affected `['GET /greeting', 'GET /status']`. A genuine greeting-only pass was refused with `has no passed case for GET /status, which this decision can affect`. The quiet JVM returned `ready` on `/status` both times while the greeting changed.

Now. `maker-open` status 3. The same question affects only `['GET /greeting']`. `GET /status` is not listed. The greeting-only report and the status-only report are both refused, and the refused string on each is the missing-candidate-build sentence quoted in finding 5, not the missing-route sentence. The decision stays open. No binary.

Label: CLOSED on the attribution. The independent route is not listed as affected. The greeting-only evidence is still refused, by the candidate-identity check, by name.

## 8. Petclinic wiring, 43 against 0

Evidence: measured. The review's procedure: build the reference manifest and run `jago wiringcheck -bin` over the five committed variant facts. The two extra fresh boots from the review (`open-in-view-false`, `cache-simple`) were not repeated. The oracle's petclinic replay was not run.

Frozen. Reference, virtual-threads and management-port each gave Spring 43, Go 0, equal 0, differences 43, verdict `differs`. `open-in-view-true` and `security-off` were `refused`, with the same two refusal sentences this run prints. No petclinic operation converted. The committed comparison the review called stale is `pilots/petclinic-rest/reports/t8-wiring.json`; this check did not write that file.

How the build was kept off the census tree. `JAGO_INPUTS` was `/Volumes/Storage/worktrees/jago-census` (read). The manifest was a copy of `pilots/petclinic-rest/jago.yaml` with `decisions`, `output` and `facts` rewritten to absolute paths. `output` is the scratch directory `pet-out`. Jar, sources and classpath still expand `${JAGO_INPUTS}`. `jago build` was also given `-o` to that scratch directory. `wiringcheck` has no build `-o`; it builds from the manifest, so the rewritten `output` is what keeps that build in the scratch directory. The lines are in [manifest-rewrites.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/manifest-rewrites.txt). After both builds, `/Volumes/Storage/worktrees/jago-census/jago-out/petclinic` was still mtime 2026-12-11 16:57:56, and `jago-out/petclinic-experiment` does not exist.

Strict build, no `-provisional`. Exit 3 in a few seconds. Identity `f125d0a3af54b55da4c55ce0d4f325fa43cde3e708096df1a3e3d34525c74cce`. Honoured 35. Sixteen open participant questions, so no binary. The questions are assertions with no oracle evidence, including `HibernateJpaConfiguration#entityManagerFactory`, the Hikari bean post-processor, SpringDoc, and `AuthorizationProxyConfiguration#authorizationProxyFactory`. Stderr is [pet-build.err](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/pet-build.err).

The wiring check needs a binary. A second build added `-provisional`. That flag is the adaptation: the frozen tree emitted a proxy without it and registered 0 Go beans; this tree's strict build writes none. Exit 0. Same identity `f125d0a3…`. Honoured 51 (assertion 16, constrain 1, keep-on-java 34). Stdout ends `PROVISIONAL: 16 risky decisions honoured without passing evidence`. Binary `pet-out/bin/petclinic`, digest `450d645d3b8b5385255d84a70d760c81d9a7a3da06b67d9446e9202c6f047850`. Three operations are on the Go lane with reason `every unit in its closure is supported`: `GET /api/owners`, `POST /api/owners`, `POST /api/owners/{ownerId}/pets/{petId}/visits`. The rest of the printed routes stay on Java by decision. `wiringcheck` was given `-provisional` as well, so its plan matches that binary. Identity does not include the flag.

Postgres. The manifest's reference configuration points at `jdbc:postgresql://127.0.0.1:5432/petclinic`. Host port 5432 was free. This check started one container, name `jago-gen-recheck-pg`, label `jago-gen-recheck`, image `postgres:16` (already local; the review used `postgres:18.3` on a random host port), publish `127.0.0.1:5432:5432`, database, user and password `petclinic`. The schema was not loaded. `pg_isready -h 127.0.0.1` reported accepting connections before the check. The binary started and printed beans for the five committed facts. Other containers that were already running were left alone.

`jago wiringcheck -provisional -bin <scratch>/pet-out/bin/petclinic` over the five committed facts. Exit 1. `go_side` on the compared cases is `binary --jago.beans`. Stderr names 23 differences on reference, virtual-threads and management-port.

| Facts | Verdict | Spring in scope | Go registered | Equal | Differences |
|---|---|---:|---:|---:|---:|
| reference | differs | 43 | 28 | 27 | 23 |
| virtual-threads | differs | 43 | 28 | 27 | 23 |
| management-port | differs | 43 | 28 | 27 | 23 |
| open-in-view-true | refused | 0 | 0 | 0 | 0 |
| security-off | refused | 0 | 0 | 0 | 0 |

The difference names, the same on the three compared facts: `customOpenAPI`, `inMemoryUserDetailsManager`, `jdbcClient`, `jdbcUserRepositoryImpl`, `namedParameterJdbcTemplate`, `ownerRestControllerV2`, `petClinicApplication`, `petRestControllerV1`, `petRestControllerV2`, `petTypeMapperImpl`, `petTypeRestControllerV1`, `rootRestControllerV1`, `specialtyMapperImpl`, `specialtyRestControllerV1`, `springSecurityFilterChain`, `swaggerConfig`, `transactionTemplate`, `userMapperImpl`, `userRestControllerV1`, `userServiceImpl`, `vetMapperImpl`, `vetRestControllerV1`, `visitRestControllerV1`. Twenty-two of them are `registered by Spring, not by Go: not in the Go wiring (no converted operation needs it)`. `springSecurityFilterChain` is `factory: Spring "", Go "org.springframework.security.config.annotation.web.configuration.WebSecurityConfiguration#springSecurityFilterChain"`.

`transactionManager` is not in that list. It is one of six names in `compared_by_declared_type` (`dataSource`, `jdbcTemplate`, `AuthenticationConfiguration`, `HttpSecurityConfiguration.httpSecurity`, `springSecurityFilterChain`, `transactionManager`). The report field is the beans compared by declared type because Go reported no concrete class. It counted toward the 27 equal, beside `springSecurityFilterChain`, which is in the same list and is also a factory difference. `transactionTemplate` is a difference. The 43-against-0 outcome is gone.

Refusals, the same sentences as the frozen run:

- `open-in-view-true`: `jago: refusing to start: configuration key spring.jpa.open-in-view is "true", outside the supported region; allowed: false`
- `security-off`: `jago: refusing to start: configuration key petclinic.security.enable is "false", outside the supported region; allowed: true`

Label: CLOSED on the five committed facts. The check starts the binary (`binary --jago.beans`), reports 23 differences where the frozen run reported 43 against 0, and exits 1. The two outside-region facts are refused by name. The strict build writes no binary, so the compared binary is the provisional one, and that is stated as an adaptation.

## 9. Replacement question's observed field

Evidence: measured. Command: `jago build -plan <scratch>/logs/experiment-strict-plan.json` on the restored experiment manifest, without `-provisional`. Exit 3. The directory `pilots/petclinic-rest/experiment-jpa-tm/` is not on this tree (removed in `c99d0ce6`). The yaml and `decisions.yaml` were restored from `9980a0a0` into the scratch directory. `decisions.yaml` is byte-identical to that blob. `output` and `facts` were rewritten to absolute paths ([manifest-rewrites.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/manifest-rewrites.txt)), so `facts: ../facts` could not resolve to the seed application's witness. `-o` pointed at the scratch directory. The census tree was not written.

Frozen. The question `bean:…HibernateJpaConfiguration#transactionManager` had an observed field whose entire value was `a replacement decision supplies its Go implementation`. The refusal was `a replacement decision is not honoured until an oracle run of this build that covers it has passed: no evidence recorded`.

Now. Identity `bbc9c161817abfb58aa1de750d128bd29fbfcfec907da29d312ac0c0640e2820`. 52 questions, 37 operations (go 25, java 12). Honoured 0. Voided 35, including `key:petclinic.security.enable` and the experiment's `op:*` keeps: those fingerprints no longer match. No binary.

The bean question is still open. Id `bean:org/springframework/boot/hibernate/autoconfigure/HibernateJpaConfiguration#transactionManager`. Site `framework bean org.springframework.boot.hibernate.autoconfigure.HibernateJpaConfiguration#transactionManager`. Permitted `['replacement']`. Refused text is the same sentence as the frozen run: no evidence recorded. Observed is no longer the instruction. It is:

```json
{
  "answer": "replacement: go (a Go expression that builds the bean), go_type, fallible; it must build what the witness saw under every reference configuration",
  "candidate": {
    "declared_type": "org.springframework.transaction.PlatformTransactionManager",
    "guards": 2,
    "name": "transactionManager"
  },
  "witness": {
    "reference": {
      "concrete_type": "org.springframework.orm.jpa.JpaTransactionManager",
      "definition_class": "",
      "factory_bean": "org.springframework.boot.hibernate.autoconfigure.HibernateJpaConfiguration",
      "factory_method": "transactionManager"
    }
  }
}
```

The `answer` string describes the permitted replacement. The witness block names the concrete class and the factory the review said were missing. The full question is [experiment-transaction-manager.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen-repair-check/experiment-transaction-manager.json).

Label: CLOSED. The observed field carries the witnessed product and factory. The build still stops, because the replacement has no passing oracle evidence.

## What was changed so a probe could run

No probe under docs/reviews/gen-round2/ was edited. Nothing the probes assert was rewritten. The changes are setup, in this order.

1. `extensions.mvc()` was run before `bootstrap_probe.py`. The probe reads `src-mvc/.../PingService.java`, which only `extensions.mvc()` creates. The review's command log runs `mvc` before `initializer`. The probe file was not changed.
2. `probe.py`'s `original()` was run before `more_controls.py` and `resource.py`, because those drivers read its decision files and fingerprints. That is the review's own prerequisite. Its exit codes matched the frozen command log's pattern (open 3, duplicate 1, condition-keep 0, registrar-keep 0, provisional 0). Those cases are not re-scored here.
3. `more_controls.py` was not re-run whole after the first pass. `variant("key-reader")` rewrites the constructor assignment and is not idempotent, so a second full run raises `ValueError` on the missing original line. The key-reader and module-name results are from the first run. The pack-overlay tail (the overlay file, `go build -overlay`, and `jago-changed-pack build` of `maker-real-acceptance/jago.yaml`) was executed again, with the same statements, after `coverage.py` had written that manifest. The first tail exited 1 because the manifest was not there yet.
4. `file_reference.py` was left unmodified. It stops with `FileNotFoundError` when the build writes no binary. That stop is the measurement for finding 3.
5. The experiment manifest was restored from `9980a0a0` into the scratch directory, with `output` and `facts` rewritten as above. It was not put back under `pilots/`.
6. The petclinic manifest was a copy with absolute `decisions`, `output` and `facts`. `-o` was passed to `jago build`. `-provisional` was added to the second petclinic build and to `wiringcheck`, because the strict build exits 3 and writes no binary. The five facts files are the committed ones.
7. Postgres `16` was published on `127.0.0.1:5432` for the petclinic binary. The review used `postgres:18.3` on a random host port. The schema was not loaded.

## Not rerun

The three generator and witness findings that [docs/reviews/rt-web-review-round3.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-web-review-round3.md) handed to this maker were not rerun. They are findings 7, 8 and 9 of that review: the emitted binary served on a bare listener so every Java-lane request got 501; the emitted startup could not see map-shaped keys and accepted two settings the pack refuses; the production witness recorded no message converters. The cases live under docs/reviews/rt-web-round3/. They were left because the nine required probes were the check, the machine was already under load, and those three are optional. Label for each of those three: NOT RERUN.

Also not rerun, and not part of the nine labels: the review's two extra petclinic boots (`open-in-view-false`, `cache-simple`); the oracle's petclinic replay; `isolated_changes.py`, `fresh_pilots.py`, `repro.py`, `live.py`, and `extensions.revisions()`. The round-one `original()` exits above were setup for findings 4, 5 and 6, not a new review of those cases.

The seed oracle runs (greeting, status-only, both-routes, registrar-header) started no containers. The only container this check started is `jago-gen-recheck-pg`. It is removed after this report is committed. Containers that were already running were not removed.
