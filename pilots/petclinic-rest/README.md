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
| [experiment-jpa-tm/](experiment-jpa-tm) | an experiment with one replacement decision; not the reference build |

## Result

All three operations stay on Java.

| Operation | Lane | First blocker |
|---|---|---|
| `POST /api/owners` | java | under the reference configuration Spring's transaction manager is `org.springframework.orm.jpa.JpaTransactionManager` (`HibernateJpaConfiguration#transactionManager`), which no pack implements; the handler's `@Transactional` service method needs it |
| `POST /api/owners/{ownerId}/pets/{petId}/visits` | java | the same |
| `GET /api/owners` | java | the same (`findAllOwners` is `@Transactional(readOnly = true)`) |

Behind that, every converted HTTP operation would stop at the
application's `ObjectMapper`: rt/json has no record of Jackson 3.1's
`SerializationFeature.APPLY_JSON_INCLUDE_FOR_CONTAINERS`,
`DeserializationFeature.IGNORE_ABSTRACT_TYPES_FOR_DEDUCTION`,
`USE_NULL_FOR_EMPTY_UNWRAPPED`, `USE_NULL_FOR_MISSING_REFERENCE_VALUES`,
`MapperFeature.INFER_RECORD_GETTERS_FROM_COMPONENTS_ONLY`,
`WRAPPERS_DEFAULT_TO_NULL`, `DateTimeFeature.TRUNCATE_TO_MSECS_ON_READ`,
`TRUNCATE_TO_MSECS_ON_WRITE`, `WRITE_UTC_AS_OFFSET`, nor of
`StreamReadConstraints.maxStringLength = 100000000` (measured by the
experiment's build). rt/web was recorded on Boot 4.0 (Spring MVC 7.0);
this jar is Spring MVC 7.1, whose differences rt/security's README
names (`OPTIONS` and `QUERY`, a relative `Location`).

Before those, the closures of all three operations closed at stage 1
once the region set the JPA repositories inactive, their wiring planned
and their code translated with no diagnostic and compiled
(experiment-jpa-tm, before the JSON check existed).

The reference build therefore converts nothing; the binary is a proxy.
The clerk's suite replayed against that stand: **PASS, 17 passed, 0
failed, 0 errors** (cv job 1092,
[reports/reference-proxy-only.json](reports/reference-proxy-only.json)).
That shows the stand and the upstream proxy change nothing the oracle
compares; it is not evidence about converted code.

## The wiring check (T8)

`jago wiringcheck -provisional experiment-jpa-tm/jago.yaml <facts>...`,
in-process (the binary's evaluation; the witness answers condition
classes, so their outcomes are not independently checked), over the 33
candidates the experiment's wiring emits: Go and Spring registered the
same beans under the reference configuration and under
`spring.threads.virtual.enabled=true`, `spring.jpa.open-in-view=false`,
`logging.level.root=WARN`, `management.server.port=0`,
`spring.cache.type=simple` and `petclinic.security.enable=false`.

## Commands

```sh
# facts (needs PostgreSQL with corpus/suites/spring-petclinic-rest/schema.sql and data.sql)
POSTGRES_URL=jdbc:postgresql://127.0.0.1:<port>/petclinic POSTGRES_USER=petclinic POSTGRES_PASS=petclinic \
JAVA_HOME=$(/usr/libexec/java_home -v 21) bin/jago witness -work <scratch>/w -config reference \
  -o pilots/petclinic-rest/facts/reference.json <jar> \
  --spring.profiles.active=postgres,jdbc --petclinic.security.enable=true \
  --spring.docker.compose.enabled=false --spring.sql.init.mode=never --server.port=0

JAVA_HOME=$(/usr/libexec/java_home -v 21) bin/jago build pilots/petclinic-rest/jago.yaml

PILOT_JAR=<jar> JAVA_HOME=<JDK 21> PETCLINIC_GO=<output>/bin/petclinic \
  cv -d -label petclinic-replay petclinic-replay
```
