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

Measured on 11 December 2026 with the decisions file set to convert the
three operations under study (`jago build -provisional -inputs
"$JAGO_INPUTS" pilots/petclinic-rest/jago.yaml`, JDK 21; provisional
because of the two participant assertions in
[decisions.yaml](decisions.yaml)):

| Operation | Stage reached | Stop |
|---|---|---|
| `GET /api/owners` | 5 (generate) | rt/json refuses the application's `ObjectMapper`: `json: not implemented: SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS (a feature this pack has no record of)` |
| `POST /api/owners` | 5 | the same |
| `POST /api/owners/{ownerId}/pets/{petId}/visits` | 5 | the same |

All three close at stage 1, their wiring holds under the reference
configuration (the JPA transaction manager is `rt/jdbc`'s
`NewJpaTransactionManager`), and their closures translate with no
diagnostic (stage 4). The mapper's configuration is global, so rt/json's
refusal keeps every converted HTTP operation on Java (G11); it is the
first and only stop. Jackson 3.1's features rt/json has no record of
(measured from the witness's dump): `SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS`,
`DeserializationFeature.IGNORE_ABSTRACT_TYPES_FOR_DEDUCTION`,
`USE_NULL_FOR_EMPTY_UNWRAPPED`, `USE_NULL_FOR_MISSING_REFERENCE_VALUES`,
`MapperFeature.INFER_RECORD_GETTERS_FROM_COMPONENTS_ONLY`,
`WRAPPERS_DEFAULT_TO_NULL`, `DateTimeFeature.TRUNCATE_TO_MSECS_ON_READ`,
`TRUNCATE_TO_MSECS_ON_WRITE`, `WRITE_UTC_AS_OFFSET`, and
`StreamReadConstraints.maxStringLength = 100000000`.

A diagnostic build with that one refusal switched off (a scratch copy,
never committed, never given to the oracle) completed every stage and
compiled; its binary built its wiring at startup (29 beans) and stopped
only at rt/json's mapper. So the mapper is the one stop between these
operations and an oracle verdict. Its wiring against Spring's (`jago
wiringcheck -bin`): reference, virtual threads and management port
differ only by the 21 application beans of operations left on Java and
by `springSecurityFilterChain`'s factory (Spring 7.2 registers it with
no factory method; the static universe reads
`WebSecurityConfiguration#springSecurityFilterChain`);
`spring.jpa.open-in-view=true` and `petclinic.security.enable=false`
are refused at startup, naming the key.

## The wiring check (T8)

Run again after the first review's repair (internal/gen/DECISIONS.md
G26) by [wiringcheck.sh](wiringcheck.sh) on 11 December 2026: the built
binary's `--jago.beans` (after its startup region check), every
application bean and every pack-modelled framework bean Spring
registered against every bean Go registered, by name, type and factory,
over the five witness boots of [witness-variants.sh](witness-variants.sh)
([facts/variants](facts/variants)). Report:
[reports/t8-wiring.json](reports/t8-wiring.json).

| Configuration | Verdict |
|---|---|
| reference | differs: Spring 42 beans in scope, Go 0. Nothing converts, so the Go wiring is empty and every application bean is a difference ("not in the Go wiring") |
| `spring.jpa.open-in-view=true` | refused at startup: `spring.jpa.open-in-view` is `true`, allowed `false` (G4) |
| `spring.threads.virtual.enabled=true` | differs: the same 42 |
| `management.server.port=9090` | differs: the same 42 |
| `petclinic.security.enable=false` | refused at startup: `petclinic.security.enable` is `false`, allowed `true` |

The first check's "equal" on all of these was the artefact of comparing
names in the intersection with the wiring's candidates (finding
F-wiringcheck-intersection). T8 cannot be met here until operations
convert; the Result section above says what the converting build's
wiring compares as.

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
