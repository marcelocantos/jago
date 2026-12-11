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
| [decisions.yaml](decisions.yaml) | keep-on-java for every operation, the region constraint `petclinic.security.enable=true`, three condition assertions (stale while nothing converts) |
| [facts/reference.json](facts/reference.json) | the witness boot of the reference configuration (PostgreSQL 18.3 in a `jago-gen` container) |
| [stand-go.yaml](stand-go.yaml) | the candidate stand: `jago hybrid` with the generated binary in front of the jar |
| [reports/reference-proxy-only.json](reports/reference-proxy-only.json) | the clerk's suite against that stand, nothing converted |
| [reports/t8-wiring.json](reports/t8-wiring.json) | the wiring check against seven witness boots |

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

## The wiring check (T8)

[reports/t8-wiring.json](reports/t8-wiring.json) is the output of
`TestPetclinicWiringReportIsCurrent` (internal/build): the provisional
build of [jago.yaml](jago.yaml) checked over the five witness boots of
[witness-variants.sh](witness-variants.sh) ([facts/variants](facts/variants)).
While rt/json refuses the application's `ObjectMapper` no binary exists,
so the report is the in-process form, with conditions a pack implements
in Go answered by the facts being checked; it says so in every case.

| Configuration | Verdict |
|---|---|
| reference | differs: Spring 43 beans in scope, Go 29, 28 equal. The 21 application beans of operations left on Java are not in the Go wiring; `springSecurityFilterChain` has no factory method in Spring 7.2's registry, while the static universe reads `WebSecurityConfiguration#springSecurityFilterChain` |
| `spring.threads.virtual.enabled=true` | differs: the same 22 |
| `management.server.port=9090` | differs: the same 22 |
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
