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

| Operation | Stage reached | Stops, in order |
|---|---|---|
| `GET /api/owners` | 5 (generate) | 1. rt/web refuses the application's message converters: `web: not implemented: the message converter org.springframework.http.converter.yaml.JacksonYamlHttpMessageConverter (media types application/yaml)`; `Jaxb2RootElementHttpMessageConverter` (`application/xml`, `text/xml`, `application/*+xml`) is the other one it does not model. 2. rt/json refuses the application's `ObjectMapper`: `json: not implemented: SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS (a feature this pack has no record of)` |
| `POST /api/owners` | 5 | the same |
| `POST /api/owners/{ownerId}/pets/{petId}/visits` | 5 | the same |

All three close at stage 1, their wiring holds under the reference
configuration (the JPA transaction manager is `rt/jdbc`'s
`NewJpaTransactionManager`), and their closures translate with no
diagnostic (stage 4). The converter list and the mapper's configuration
are global, so each refusal keeps every converted HTTP operation on
Java (G11). The converter stop comes from the witness's converter
inventory (G29), recorded since the re-witness of 11 December; a
diagnostic build with it switched off stops at rt/json, as before.
Jackson 3.1's features rt/json has no record of
(measured from the witness's dump): `SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS`,
`DeserializationFeature.IGNORE_ABSTRACT_TYPES_FOR_DEDUCTION`,
`USE_NULL_FOR_EMPTY_UNWRAPPED`, `USE_NULL_FOR_MISSING_REFERENCE_VALUES`,
`MapperFeature.INFER_RECORD_GETTERS_FROM_COMPONENTS_ONLY`,
`WRAPPERS_DEFAULT_TO_NULL`, `DateTimeFeature.TRUNCATE_TO_MSECS_ON_READ`,
`TRUNCATE_TO_MSECS_ON_WRITE`, `WRITE_UTC_AS_OFFSET`, and
`StreamReadConstraints.maxStringLength = 100000000`.

Earlier, before the converter inventory was recorded, a diagnostic build with the mapper refusal switched off (a scratch copy,
never committed, never given to the oracle) completed every stage and
compiled; its binary built its wiring at startup (29 beans) and stopped
only at rt/json's mapper. So the converters and the mapper are the
stops between these operations and an oracle verdict. Its wiring against Spring's (`jago
wiringcheck -bin`): reference, virtual threads and management port
differ as the section below says; `spring.jpa.open-in-view=true` and
`petclinic.security.enable=false` are refused at startup, naming the
key.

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
