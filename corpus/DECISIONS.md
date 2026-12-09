# Decisions

The selection rule left these choices open, or a requirement could not be met. The rule was not weakened in silence.

## The pilot is spring-petclinic-rest, not Fineract

Question: which JDBC-write family is the pilot?

Choice: family `petclinic`, service `spring-petclinic-rest` (`spring-petclinic/spring-petclinic-rest` at `476026ae8bc519b197bc70d55f936b3c6449972d`). It is not held out. The classic `spring-projects/spring-petclinic` stays in the corpus as well, because the rule requires it, and it is not the JDBC-write service.

Alternatives: keep `fineract` (the choice in `13141e0`); take `nacos`; take `thingsboard`.

Why this replaces `13141e0`: a JDBC-write candidate has to be a single deployable MVC service, and the transactional JDBC write and the denied request have to be Spring MVC handler methods (`@RestController` / `@RequestMapping`). Fineract's API resources are JAX-RS (`@Path`). `DatatablesApiResource` is `@Path("/v1/datatables")`, and the insert that the previous T10 operation named is a JAX-RS method. The only production Spring MVC controller is `LoginController`, a `@GetMapping("/login")` that returns the view name `login`. That is not a JDBC write. Fineract does not meet the definition. It is excluded under eligibility rule 1. It was built on a downloaded Temurin 25 JDK and it did boot against PostgreSQL; the exclusion is the HTTP stack, not a failed boot.

`spring-petclinic-rest` is the next family that meets every part, and the only one that does.

- Handler: `OwnerRestControllerV1.addOwner`, `POST /petclinic/api/owners`, declared `@RestController` and `@RequestMapping("/api")`. The mapping comes from the OpenAPI interface it implements.
- Transaction: `ClinicServiceImpl.saveOwner` is `org.springframework.transaction.annotation.Transactional` and calls `ownerRepository.save`.
- JDBC: with profile `jdbc`, that repository is `JdbcOwnerRepositoryImpl`. `save` inserts through `SimpleJdbcInsert` or updates through `NamedParameterJdbcTemplate`. `JdbcOwnerRepositoryImpl.delete` is annotated `jakarta.transaction.Transactional`, which is the JTA annotation. The Spring transaction boundary is the service method, and that is the one this decision relies on.
- Access rule: `BasicAuthenticationConfig` is active only when `petclinic.security.enable=true`. Its `SecurityFilterChain` requires `anyRequest().authenticated()` with HTTP Basic. `addOwner` is also `@PreAuthorize("hasRole(@roles.OWNER_ADMIN)")`. The shipped default leaves security off. This boot set it on.
- PostgreSQL: `application-postgres.properties` selects PostgreSQL by configuration (`POSTGRES_URL`, default `jdbc:postgresql://localhost/petclinic`). This boot set `POSTGRES_URL` to the labelled PostgreSQL 18.3 container and set `spring.docker.compose.enabled=false`, because that profile otherwise starts the project's own Compose file. The process logged profiles `postgres` and `jdbc`, connected, and `GET /petclinic/actuator/health` returned 200 as `admin`/`admin` and 401 with no credentials. The body status was UP.
- History: `git rev-list --count HEAD -- 'src/main/**/*.java'` at the pin is 279, which is at least 40.

Families checked and rejected as JDBC-write candidates:

- `fineract` (`12b96fdb`). JAX-RS, as above.
- `shenyu`, `cas`, `jeesite`, `mall`, `ruoyi`, `xxl-job`. No transactional Spring JDBC write in the booted service. `cas` (`0ab2b186`) hashes below Fineract; its default Tomcat starter does not include the JDBC modules. `jeesite` (`0bf93eee`) is MyBatis.
- `gravitee` (`3ac47aae`). Not a Spring Boot service. The parent is `gravitee-parent` and the standalone process is Jetty.
- `nacos` (`569bf0af`). It has Spring MVC controllers and explicit `JdbcTemplate` writes inside `TransactionTemplate`, and it configures Spring Security, so the feature booleans `jdbc` and `security` stay true. It is not a JDBC-write candidate: every `SecurityFilterChain` permits `/**`, and the boot that succeeded was MySQL, not PostgreSQL.
- `thingsboard` (`b5ad60de`). Not cloned and not booted. The root POM depends on `org.thingsboard.ai:common:2.1.13-SNAPSHOT`, which is not on Maven Central, and the private repository returns HTTP 401. A handler was not named and PostgreSQL was not started, so it is not a candidate.

No other family both names such a handler and was booted on PostgreSQL. The corpus therefore has one JDBC-write family, not the three the rule requires. There is no second family to hold out, and there is no T1 service. PetClinic's family is never held out, which does not change that result: it is the pilot, and it would have been skipped in the every-third count anyway.

## Replay walk for spring-petclinic-rest

Question: the pin `476026ae` does not change main Java. Several later commits change only the OpenAPI document, tests, or dependencies.

Choice: `git log --no-merges` from the pin. Skip a commit with no Java file under `src/main/java`, and skip formatting, renames, refactors, and dependency or build commits. Take twenty. The oldest is `85366a56` (2025-04-15, Boot 3.4.4, artifact 3.4.3).

Why: the rule says to skip merges, formatting, renames, dependency changes, documentation, and tests-only commits, and to keep features and bug fixes that change main Java. The pin is one of the skips. The oldest built with the host Temurin 21 JDK and `./mvnw`, and it booted with the same command line against a newly created `petclinic` database. Health returned 200 as `admin`/`admin` and 401 without credentials. Profiles were `postgres` and `jdbc`. PostgreSQL reported version 18.3. `--spring.docker.compose.enabled=false` is not a property this revision defines; the process started with it on the command line anyway. One earlier boot of this same jar returned 401 for `admin`/`admin` because `DROP DATABASE` had been run inside a transaction and the previous pin's bcrypt user was still in the table. That was a clerk error, not a recipe change. The clean-database boot is the one that counts.

## Held-out families

Question: which families are held out, once Fineract is excluded and `petclinic` is the pilot?

Choice: in hash order of the lower-case family name, skip `petclinic` (the rule says to, and it is also the pilot), and hold out every third of the rest. That is `ruoyi` (3rd), `nacos` (6th), and `kkfileview` (9th).

The order is `mall`, `piggymetrics`, `ruoyi`, `xxl-job`, `newbee-mall`, `nacos`, `jeecg`, `litemall`, `kkfileview`, `novel`, `eladmin`.

Alternatives: hold `petclinic` out because a naive every-third count would land on it; invent a T1 service from a family that is not a JDBC-write candidate.

Why: the rule holds out whole families, never holds PetClinic out, and holds out the second JDBC-write family for T1. There is no second JDBC-write family. The absolute "never held out" rule and the "skip PetClinic when counting" rule agree here. A family that is not a JDBC-write candidate is not labelled as the T1 service.

`mall` contributes two services from one repository, which is the family cap of two. `petclinic` contributes the classic sample and the REST service.

## Requirements the corpus does not meet

Question: the rule requires at least three JDBC-write families, explicit JDBC in at least three services, and messaging in at least three services.

Choice: freeze with the misses stated, and do not add a further family to paper over them.

Alternatives: keep Fineract in the list with `mvc: false`; mark `novel` as messaging because it contains a `@RabbitListener`; start MeterSphere, ShenYu, or wvp-GB28181-pro.

Why: Fineract is ineligible, so it cannot fill a feature count. `novel`'s listener is conditional on Elasticsearch and AMQP both being enabled. The boot that succeeded left both off, and two later boots with AMQP enabled did not open a broker connection. `mall-portal` and `piggymetrics` are the two services whose boots actually used RabbitMQ. Explicit JDBC is `spring-petclinic-rest` and `nacos`. The other booted services use JPA, MyBatis, or Mongo. Adding a family now would reshuffle the held-out split after the services above had already been built, and the three higher-star Boot 3 repositories were not attempted (see below). The misses stay on the record.

What is met: 14 services (inside 14 to 18); Boot 2 has five (`piggymetrics`, `ruoyi`, `newbee-mall`, `litemall`, `eladmin`); Boot 3 has four (`mall-admin`, `mall-portal`, `kkfileview`, `novel`); Boot 4 has five (`spring-petclinic-rest`, `spring-petclinic`, `xxl-job`, `nacos`, `jeecg`). JPA writes are in three (`spring-petclinic-rest`, `spring-petclinic`, `eladmin`). Spring Security is in seven.

## Boot 3 star order

Question: the fourth Boot 3 service was supposed to be the next repository by stars.

Choice: `201206030/novel` is the fourth Boot 3 service. MeterSphere, `apache/shenyu`, and `648540858/wvp-GB28181-pro` had more stars at selection (about 13682, 8963, and 7471, against novel's 5881) and were not built.

Why: the Boot 3 minimum of four was already met by the time those three were identified as higher, and starting another large repository would have moved the held-out boundary. The miss is recorded. They were not rejected for eligibility.

## Other choices

Question: a repository's default branch is Boot 1, or the service is Kotlin, or the Maven cache sits inside the git tree, or a Boot 2.0 process is handed an empty `--key=`.

Choice, in each case:

- Boot 1 does not fill the Boot 2, 3, or 4 strata and is not listed.
- No Kotlin or mixed candidate was eligible and then dropped. None is under `excluded` for that reason.
- The private Maven cache is a sibling of the git tree. `spring-petclinic` checkstyle scans the tree and fails if `.m2` is inside it.
- On Boot 2.0, an empty `--spring.data.mongodb.username=` is an illegal argument. JVM `-D` flags go before `-jar`. `piggymetrics` failed twice on those two mistakes, then booted. Spring Cloud Finchley reads `bootstrap.yml` before application arguments, so the config client was also disabled with `SPRING_CLOUD_CONFIG_ENABLED=false` and `-Dspring.cloud.config.enabled=false`.
- Docker Desktop on this Mac does not implement `--network host`. Containers reach the host as `host.docker.internal`.
- Boot 2.7 was built and run on Temurin 17. Boot 2.1 and Boot 2.0 were built and run on Temurin 8. A project with no `mvnw`, or a JDK the host 21 cannot satisfy, records `build_image`.
- A candidate that failed for more than about twenty minutes was excluded. A long compile that was still making progress was allowed to finish. Jeecg's build ran past twenty minutes and then booted.
- `macrozheng/mall`'s Docker Maven plugin targets a hardcoded daemon. The recipe passes `-Ddocker.skip=true`.
- `xxl-job` exits unless `-DLOG_HOME` is a writable directory. The flag is before `-jar`.
- `eladmin`'s runnable jar is `eladmin-system/target/eladmin-system-2.9.jar`. The verified boot used Temurin 17 even though the project declares Java 8, and the Druid URL uses the p6spy scheme the project ships.
- `litemall`'s runnable jar is the `-exec` classifier. Schema SQL is imported before table SQL and data SQL.
- `yudao-server.jar` has no version in the filename. The booted server does not contain the modules that would make JDBC or RabbitMQ true, so those features stay false.
- Jeecg's ready check is under the context path `/jeecg-boot`. Quartz auto-startup was turned off. There is no `JdbcTemplate` in that tree, so `jdbc` stays false.
- `novel` needs a non-empty `spring.ai.openai.api-key` or the process fails during bean creation. The verified boot used a dummy value. Messaging stays false, as above.
- `kkFileView`'s recipe is sealed. The process was booted on the host JDK. A Linux container did not stay up. Headless LibreOffice processes started by that boot were stopped afterwards.
- `qiurunze123/miaosha` was not cloned. The README is a notes index, not one Spring Boot service.
- `dataease` is excluded. `io.dataease:dataease-license-sdk:3.4.0` is not public. Three builds failed.
- Zipkin built and booted and is excluded because its HTTP server is Armeria.
- `camunda` was not listed. `JdbcTemplate` there is in tests.
- The early commit `13141e0` named Fineract as the pilot before the corpus was frozen, so the makers were not blocked on the whole list. `c8be71f` replaces that pilot. This freeze commit is the one that completes the list.
