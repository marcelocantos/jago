# spring-petclinic-rest through jago build

A corpus service, not the pilot (J20). At
`476026ae8bc519b197bc70d55f936b3c6449972d` its jar carries Spring Boot
4.2.0, Spring Framework 7.1.0, Spring Security 7.2.0 and Jackson 3.1.8
(read from the jar; the application's own version is 4.0.2). The
clerk's suite and reference are in
[corpus/suites/spring-petclinic-rest](../../corpus/suites/spring-petclinic-rest).

## Files

| File | What |
|---|---|
| [jago.yaml](jago.yaml) | the manifest: the census checkout and jar (read only), the clerk's reference configuration |
| [decisions.yaml](decisions.yaml) | all 37 operations selected for conversion (T29.1 and T29.2), 13 provisional participant assertions (each with a measurement), the region constraint `petclinic.security.enable=true` and three stale condition assertions |
| [facts/reference.json](facts/reference.json) | the witness boot of the reference configuration (PostgreSQL 18.3 in a `jago-gen` container) |
| [stand-go.yaml](stand-go.yaml) | the candidate stand: `jago hybrid` with the generated binary in front of the jar |
| [reports/reference-proxy-only.json](reports/reference-proxy-only.json) | the clerk's suite against that stand, nothing converted |
| [reports/t8-wiring.json](reports/t8-wiring.json) | the provisional binary checked against five witness boots |
| [seeds/](seeds) | the seeded-fault driver (T29.1) |
| [measure/](measure) | the present-versus-absent measurement tool: replays the whole suite against the real JVM with one participant's beans removed |
| [measurements/](measurements) | one report per asserted participant (13) and per refuted control (3), pinned by sha256 in decisions.yaml |
| [reports/t29-37ops-replay-t17-oracle-2026-12-17.json](reports/t29-37ops-replay-t17-oracle-2026-12-17.json) | all 37 operations through the hybrid stand against the JVM, 114 of 114 cases pass (T17 oracle) |
| [reports/t29-37ops-replay-master-oracle-2026-12-17.json](reports/t29-37ops-replay-master-oracle-2026-12-17.json) | the same stand under master's oracle: 0 of 114 pass, every difference is startup housekeeping (200 `pg_get_keywords()` queries, 14 startup read counts) |
| [reports/t29-37ops-seeds-2026-12-17.json](reports/t29-37ops-seeds-2026-12-17.json) | 240 seeded faults over 37 operations: 139 caught, 4 missed, 97 not applicable, 0 errors |

## Result

Measured on 11 December 2026 from tree 94314ff1 (`jago build -provisional
-plan plan.json pilots/petclinic-rest/jago.yaml`, `JAGO_INPUTS` set, JDK
21; build identity `4459ee99…`; provisional because of the 16
participant assertions in [decisions.yaml](decisions.yaml)): the three
operations under study convert and the binary serves them behind
`jago hybrid`.

**Oracle.** `cv -d -label jago-gen-petclinic-replay2 petclinic-replay`
(job 2085; `PILOT_JAR`, `JAVA_HOME`, `PETCLINIC_GO` set): the reference
recorded again from the suite (17 cases), noise from three runs, then
the replay against [stand-go.yaml](stand-go.yaml): **FAIL, 4 passed,
13 failed, 0 errors**
([reports/replay-2026-12-11b.json](reports/replay-2026-12-11b.json)).
PASS: `owner-create-auth`, `owner-create-trailing-slash`,
`owners-denied`, `owners-denied-variants`. Every FAIL's first diverging
item is one of two:

| Cases | First diverging item (oracle) | Reading |
|---|---|---|
| `owner-create`, `visit-rollback` | sql, item 3, at `/sql`: expected the `INSERT … RETURNING "id"`, actual `"select current_catalog"` | The reference sends `select current_catalog` at startup (step -1, connection 1, every case: measured in the recording): the JPA provider's start asks pgjdbc the catalog on a pooled connection, so the request's insert finds it cached. The Go binary's pool never went through that start, and rt/jdbc (faithful to pgjdbc) asks at the first insert. This refutes the provisional assertion `participant:…HibernateJpaConfiguration#entityManagerFactory` (the provider changes something the operations observe); the fix belongs to rt/jdbc (the pool as the provider's start leaves it, G4), or the operations stay on Java. |
| `owner-create-readback`, `owner-create-unknown-field`, `owner-create-content-type`, `visit-ok`, `visit-unknown-owner`, `owner-create-concurrent` | sql, at `/reads`: expected 2 (4), actual 3 (5) | the same extra `select current_catalog` |
| `owner-create-invalid`, `owner-create-forbidden`, `visit-invalid`, `owner-create-ack-lost`, `owner-create-commit-dropped` | http, item 0, at `/headers/Content-Type`: expected `"application/problem+json"`, actual `"application/json"` | the advice's `ResponseEntity<ProblemDetail>`, written by rt/web (`Ctx.Entity` → `writeProblem` → `selectMediaType`) for a request with no `Accept`: Spring's Jackson converter produces `application/problem+json` for a ProblemDetail. rt/web. Also on these: the body's `timestamp` (the advice's `Instant.now()`) has millisecond precision written with nine digits (`…17.687000000Z`) where the reference has six: rt/java's clock and rt/json's instant format. |

**Later replays.** The table above is the second replay. The third
([reports/replay-2026-12-11c.json](reports/replay-2026-12-11c.json))
was ERROR, 0 passed, 16 failed, 1 error. The fourth
([reports/replay-2026-12-11d.json](reports/replay-2026-12-11d.json),
tree 56bdf653) and fifth
([reports/replay-2026-12-11e.json](reports/replay-2026-12-11e.json),
cv job 2161, tree e91211d8, build identity `ca12c2fa…`, provisional)
were built and run from a clean checkout of the commit: both **FAIL, 0
passed, 17 failed, 0 errors**. In the fifth the only difference the
oracle reports, in every case, is the Go process's own `select
current_catalog` when its pool starts (sql, step startup, reads
expected 1, actual 2): the hybrid stand has two processes with a
driver each, and the JVM beside the binary has already asked. Nothing
differs on HTTP, on the statements and transactions of any request
step, on final state or on generated values. Whether that statement is
driver housekeeping, as `select current_schema()` and
`current_database()` already are for the oracle, is a question for the
oracle's maker and reviewer (target T17), not decided here
([docs/judgement-calls.md](../../docs/judgement-calls.md) J46, J47).

[jago.yaml](jago.yaml) lists one type under `describe:`
(`ValidationMessageDto`, which the advice stores in a `ProblemDetail`
property); [witness-variants.sh](witness-variants.sh) passes the list
to `jago witness -describe`.

## The 37 operations (T29.1 and T29.2)

Measured on 17 December 2026 on branch `jago/t29-1-rest`, rebased on
`jago/t29-2-rest-gaps` (44cbf371). All 37 operations are in the go lane
and no decision keeps any on the JVM. Build identity `ef7a957c…`, still
provisional because of the 13 participant assertions.

**Replay.** The stand is `jago hybrid` with both servers bound to
127.0.0.1. All 114 cases pass against the JVM reference under the T17
oracle (commit `682b4c89`, cv job 5521; the reference was recorded with
it under scratch, cv job 5491, because T17 refuses a reference recorded
before its D54). The twelve operations of T29.2 pass with: DELETE owner
4 cases, pet 4, pet type 3, specialty 3, vet 3, visit 3; GET vets 2, GET
vet 3; POST vets 2; PUT vet 3; GET v2 owners 2, v2 pets 2; every method
on `/` 2. Under master's oracle every case fails (cv job 5551): 200
differences are the `pg_get_keywords()` query pgjdbc sends at start-up
and 14 are the start-up read count (the `select current_catalog`
probe), and there is no other kind of difference. T17 sets both aside.

**Faults the replay found, each fixed in the pack that owns it with a
failing test first:** the translator missed member-class constructors
named by the enclosing-instance form (`inner_member_closure`); the
generated server did not wire the application's custom constraint
validators (`custom_validator_test.go`); `ResponseEntity<Void>` was
written without the entity writer, which panicked the witness; the
hybrid passed `--server.address` to the JVM twice; `java.sql.Date`
read from JDBC was cast to `java.util.Date` and threw (a model-level
`widen` plus `rt/jdbc` conversions, `sql_date_widening_test.go`).

**Seeded faults** (`seeds/`, cv job 5692, the `petclinic-seeds` rule on
all of them): 240 per-operation faults over the 37 operations, 140
caught, 0 missed, 100 not applicable, 0 errors, 0 caught on another
channel. (The run of cv 5567 read 139 caught, 4 missed, 97 not applicable:
the three unreachable seeds below were then counted as missed, and
`saveUser` was missed for the reason below, closed by the two triggers
added since. cv 5648, the first run with the channel check, read 138
caught and two role seeds caught on tx alone, which is why a dropped role
check may now show on http, sql or tx.) Every operation of T29.2 has at least two
caught: each DELETE four or five, the vets operations two to four, the v2
pages three, and the root two (the redirect target and the redirect's
context path, the two seeds its handler has: it has no status literal,
missing-id branch, constrained parameter or method proxy to seed).

*Commit on a failing request* (`NoRollbackFor` Throwable on a service
method) shows only when a request fails inside the method's transaction,
and what the oracle then records is PostgreSQL's answer, not the client's
verb: the proxy takes COMMIT or ROLLBACK from the command tag the server
sends (`oracle/internal/pgwire/proxy.go`, `verb := ...firstWord(tag)`),
PostgreSQL answers a COMMIT on an aborted transaction with ROLLBACK, and in
`sqlMode: exact` both the SQL and the tx views drop the client's own
COMMIT and ROLLBACK statements. Three cases follow.
- *Unreachable, "not applicable"* (`saveOwner`, `savePetType`,
  `saveSpecialty`): no request of the suite fails inside their
  transaction (validation answers 400 first), so the fault cannot fire
  under this recording. The driver says so as the verdict and the reason,
  and it still replays them: if a case ever fails inside one, the seed is
  judged like any other.
- *A statement error, seen by the verb only through a trigger*
  (`saveVisit`, `saveUser`): the failure is a database error (a foreign
  key, a column too long), PostgreSQL rolls back either way, and the
  outcome is the same. The Go binary does send COMMIT where Spring sends
  ROLLBACK: the seeded candidate's recording of `user-add-duplicate` had
  COMMIT where the reference has ROLLBACK at the same statement. So
  `rt/tx` does not stop it: the status is not rollback-only after a
  statement error here (`manager.go` `Commit` sends a rollback-only
  status to `processRollback`, and this one never reaches it). Only a
  `before-commit` trigger sees the client's verb (it fires when the
  client sends COMMIT, never on ROLLBACK). `visit-rollback` had one, so
  `saveVisit` was caught, on the peer channel. `user-add-duplicate` had
  none, so `saveUser` was missed, and `visit-post-fail`'s foreign-key
  failure was as blind as it.
  **What changed in the reference (by the Overseer's ruling):** the
  failing request of each of the two cases (`long-role` in
  `user-add-duplicate`, `missing-pet` in `visit-post-fail`) now has a
  `before-commit` trigger, `expectAbsent`, as `visit-rollback`'s. Both
  cases were recorded again from the JVM, never from Go: the oracle's
  `record --case` and `noise` on those two cases only, merged into the
  reference with their logs and noise entries (the committed reference
  by the oracle on this branch, the scratch reference the seeds use by
  the T17 oracle). The recorded trigger is `fired: false` in both,
  because Spring sends ROLLBACK; a service that commits makes it fire,
  which the seeds show (`saveUser` and `saveVisit` caught on the peer
  channel). The other 112 cases are untouched.
  **The class.** Every case in the reference whose failing request ends
  its transaction with a rollback, found from the 114 recordings: the
  two above, `visit-rollback` (has the trigger), and `pet-add-fail`
  (`unknown-type`), `pet-update-fail` (`unknown-type`) and
  `owner-pet-update-fail` (`unknown-type`). Those three fail with an
  exception that is no statement error, so the transaction is healthy,
  the server obeys the client's verb, and the tx channel sees COMMIT
  where Spring's is ROLLBACK (the `savePet` seed is caught on tx); they
  need no trigger. No other case rolls back.
  **Should the tx channel compare the client's verb?** Yes, that would
  make the trigger unnecessary, and it is not small: the proxy keeps
  only the server's tag (`proxy.go`, `verb := ...firstWord(tag)`) and
  drops the client's own COMMIT and ROLLBACK from both views in
  `sqlMode: exact`, so the transaction record would need a field for the
  verb sent, projected by `txView`, and every reference re-recorded
  (a reference without the field would differ from every candidate). It
  is a change in `oracle/`, in the same proxy the 🎯T17 oracle maker is
  changing, so it is theirs, with this paragraph as the case for it.
- *A non-database failure* (`savePet`): the exception is not a statement
  error, so the transaction is still healthy and the server's outcome is
  COMMIT where Spring's is ROLLBACK: caught on the tx channel.

Not applicable: seeds whose edit has nothing to act on (a POST has no
missing-id branch, an operation without a path variable has no `@Min` to
drop, only the root redirects).

**The driver exits non-zero unless the evidence passes.** The baseline
must be `pass`; every seed must be caught on the channel it was written
for or be not applicable; a missed seed, one caught on another channel,
and one in error fail the run. The oracle's exit status and its report
must agree, and a report left over from an earlier run is removed first
(`seeds/main_test.go`, `cv petclinic-seeds-test`).

**Participant assertions are measured, not reasoned (steer from the
review of the first 16).** Cursor Grok (cv 5161) refuted three
assertions written from reasoning: `entityManagerFactory`
(`JpaTransactionManager` needs it; startup aborts without it),
`methodValidationPostProcessor` (`OwnersApi` is `@Validated` with
`@Min(0)` on `ownerId`: `POST /owners/-1/pets/1/visits` answers 500
with the post-processor and 201 with an insert without it) and
`authorizationProxyFactory` (startup aborts without it). Two reasons
were rewritten (`internalAutoProxyCreator`: the advice is the
persistence-translation advisor, `CallMonitoringAspect` is not a bean;
`SameManagementContextConfiguration`: the `local.management.port`
property source).

The class fix: `internal/decisions` refuses a participant assertion
unless it carries a `measurement:` (report path and sha256) whose
report omitted exactly that participant from the real JVM, replayed the
whole suite, covers every converted operation and shows no difference at
a request a converted operation serves. The report is checked for being
that replay, not taken at its word: the manifest's `suite`, this build's
jar, exactly the suite's cases once each, totals and verdict that agree
with them, and every bean the build says the participant contributes
(`decisions.Resolver.MeasurementProblem`). It applies under `-provisional`
too. [measure/](measure) builds the report; the three refuted
assertions are kept as controls and the tool fails if one passes. All
13 remaining assertions pass 114 of 114 cases except
`healthEndpointGroupsBeanPostProcessor`, whose one difference is the
`groups` of `GET /actuator/health`, a request no converted operation
serves. The three refuted ones are now modelled in
`packs/participants.yaml` (rt/jdbc `NewJpaTransactionManager`,
rt/web `MethodValidation`, and the `@AuthorizeReturnObject` condition),
so they ask no question. 21 `negative-id-*` cases cover every handler
with a `@Min` path variable; Go already reproduced the 500 (21 of 21
pass), so the failing-first tests are the decisions gate, the frozen
participants list and the `validation-*` seeds. Residue: the suite
bounds the measurement, and a participant that acts only under other
configuration is unmeasured.

## The wiring check (T8)

[reports/t8-wiring.json](reports/t8-wiring.json) is the output of
`TestPetclinicWiringReportIsCurrent` (internal/build): the provisional
build of [jago.yaml](jago.yaml) checked over the five witness boots of
[witness-variants.sh](witness-variants.sh) ([facts/variants](facts/variants)).
The test starts the generated binary with `--jago.beans` and each boot's
arguments. The binary evaluates the conditions. The recorded JVM facts
supply the comparison. A current report can still show disagreement.

| Configuration | Verdict |
|---|---|
| reference | Spring has 43 beans in scope. Go registers 28 and 27 agree. Spring alone registers 22. Its registry lists no factory for `springSecurityFilterChain`, while Go reports `WebSecurityConfiguration#springSecurityFilterChain`. |
| `spring.threads.virtual.enabled=true` | The same 23 differences remain. |
| `management.server.port=9090` | The same 23 differences remain. |
| `spring.jpa.open-in-view=true` | refused: `spring.jpa.open-in-view` is `true`, allowed `false` (G4) |
| `petclinic.security.enable=false` | refused: `petclinic.security.enable` is `false`, allowed `true` |

## Commands

The inputs live under `${JAGO_INPUTS}` ([../README.md](../README.md)):
the census checkout at the pin, built by its recipe, under
`$JAGO_INPUTS/spring-petclinic-rest/src`.

```sh
# The compile class path, with the census's private Maven cache (JDK 21).
cd "$JAGO_INPUTS/spring-petclinic-rest/src" && JAVA_HOME=$(/usr/libexec/java_home -v 21) ./mvnw -B -q \
    dependency:build-classpath -Dmdep.outputFile="$JAGO_INPUTS/spring-petclinic-rest/cp.txt" \
    -Dmaven.repo.local="$JAGO_INPUTS/spring-petclinic-rest/cache/m2"

# The witness facts of the reference configuration and of the four
# configurations the wiring check compares (PostgreSQL 18.3 in a
# container labelled jago-gen, loaded with the suite's schema and data):
JAGO_INPUTS=... pilots/petclinic-rest/witness-variants.sh   # or: cv -d -label petclinic-witness petclinic-witness
cp pilots/petclinic-rest/facts/variants/reference.json pilots/petclinic-rest/facts/reference.json

JAVA_HOME=$(/usr/libexec/java_home -v 21) bin/jago build -inputs "$JAGO_INPUTS" pilots/petclinic-rest/jago.yaml

PILOT_JAR="$JAGO_INPUTS/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar" JAVA_HOME=<JDK 21> \
  PETCLINIC_GO="$JAGO_INPUTS/jago-out/petclinic/bin/petclinic" cv -d -label petclinic-replay petclinic-replay
```
