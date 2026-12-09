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
