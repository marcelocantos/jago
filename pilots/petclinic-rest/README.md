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

Measured on 11 December 2026 (`jago build -provisional -plan plan.json
pilots/petclinic-rest/jago.yaml` with `JAGO_INPUTS` set, JDK 21, tree
d17e9cce, build identity `cc526634…`; provisional because of the
participant assertions in [decisions.yaml](decisions.yaml)): the three
operations under study convert. The binary is built and, started on the
default port behind `jago hybrid` (a diagnostic, never given to the
oracle), answers `POST /api/owners` and the visit operation in Go when
the request accepts JSON only.

| Operation | Stage reached | Stops, in order, with their owner |
|---|---|---|
| `GET /api/owners` | converted (stage 5); the binary builds | 1. **rt/web**: the binary refuses to start on Boot 4.2 for any `server.port` other than the default (`web: not implemented: server.port=…: no recording on Boot 4.2 shows it harmless for every value`; rt/web W45: the `harmless-4` family is not recorded on 4.1 or 4.2). 2. **rt/web**: a request that accepts YAML (no `Accept`, or `*/*`) goes to Java, although the mapping produces JSON only (`foreignConverter` matches the unmodelled converters' types against what the client accepts, not against what the mapping can produce); the suite sends no `Accept`. 3. **rt/web and rt/security**: binding `lastName` behind the security filter's request wrapper recurses until the stack overflows (`ServletRequest.GetParameter` → `Ctx.param` → `checkParameter` → the firewall's wrapper → `ServletRequest.GetParameter`). |
| `POST /api/owners` | converted; served in Go with `Accept: application/json` (201, row written) | 1 and 2 as above |
| `POST /api/owners/{ownerId}/pets/{petId}/visits` | converted; served in Go with `Accept: application/json` (201; 404 for a missing pet) | 1 and 2 as above |

**Oracle.** `cv -d -label jago-gen-petclinic-replay petclinic-replay`
(job 2035; `PILOT_JAR`, `JAVA_HOME`, `PETCLINIC_GO` set): the reference
recorded again from the suite after its relabelling (corpus 02cad250),
17 cases, noise from three runs, then the replay against
[stand-go.yaml](stand-go.yaml): **ERROR, 0 passed, 0 failed, 17
errors**, every case "the implementation exited before it was ready",
the Go binary refusing `server.port` (stop 1). The report is
[reports/replay-2026-12-11.json](reports/replay-2026-12-11.json).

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
