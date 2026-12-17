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
| [decisions.yaml](decisions.yaml) | 25 operations selected for conversion (T29.1), 12 left on the JVM until T29.2 lands, 16 provisional participant assertions, the region constraint `petclinic.security.enable=true` and three stale condition assertions |
| [facts/reference.json](facts/reference.json) | the witness boot of the reference configuration (PostgreSQL 18.3 in a `jago-gen` container) |
| [stand-go.yaml](stand-go.yaml) | the candidate stand: `jago hybrid` with the generated binary in front of the jar |
| [reports/reference-proxy-only.json](reports/reference-proxy-only.json) | the clerk's suite against that stand, nothing converted |
| [reports/t8-wiring.json](reports/t8-wiring.json) | the provisional binary checked against five witness boots |
| [seeds/](seeds) | the seeded-fault driver (T29.1) |
| [reports/t29-1-replay-25ops-t17-oracle-2026-12-17.json](reports/t29-1-replay-25ops-t17-oracle-2026-12-17.json) | the 25 converted operations against the JVM, 68 of 68 cases pass |
| [reports/t29-1-replay-25ops-master-oracle-2026-12-17.json](reports/t29-1-replay-25ops-master-oracle-2026-12-17.json) | the same stand under master's oracle: 65 of 65 cases fail, all on the startup driver queries |
| [reports/t29-1-seeds-2026-12-17.json](reports/t29-1-seeds-2026-12-17.json) | 93 seeded faults: 83 caught, 4 missed, 6 not applicable |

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

## The 25 closing operations (T29.1)

Measured on 17 December 2026 on branch `jago/t29-1-rest`. 25
operations are in the go lane, 12 stay on the JVM (the ones T29.2
closes). Build identity `9e157161…`, still provisional because of the
16 participant assertions.

**Replay.** The stand is `jago hybrid` with both servers bound to
127.0.0.1. The cases of the 25 operations (68 of the suite's 93) pass
against the JVM reference under the T17 oracle (commit `682b4c89`,
cv job 5299, reference recorded with it under scratch because T17
refuses a reference recorded before its D54). Under master's oracle
every case fails, on the startup `select current_catalog` and pgjdbc's
`pg_get_keywords()` query and nothing else (T17 sets both aside).

**Faults the replay found, each fixed in the pack that owns it with a
failing test first:** the translator missed member-class constructors
named by the enclosing-instance form (`inner_member_closure`); the
generated server did not wire the application's custom constraint
validators (`custom_validator_test.go`); `ResponseEntity<Void>` was
written without the entity writer, which panicked the witness; the
hybrid passed `--server.address` to the JVM twice; `java.sql.Date`
read from JDBC was cast to `java.util.Date` and threw (a model-level
`widen` plus `rt/jdbc` conversions, `sql_date_widening_test.go`).

**Seeded faults** (`seeds/`, cv job 5302): 93 per-operation faults, 83
caught, 4 missed, 6 not applicable. Missed: commit on a failing request
for the owner, pet-type and specialty saves (no request fails inside
their transaction: validation answers 400 first) and for the user save.
For the user save a request does fail in the transaction, but
PostgreSQL answers COMMIT on an aborted transaction with ROLLBACK, so
the wire shows the same outcome; that is a residue of the oracle, not a
fault in the Go. Not applicable: the six POST operations have no
missing-id branch.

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
