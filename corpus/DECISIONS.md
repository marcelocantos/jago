# Decisions

The selection rule left these choices open, or a requirement could not be met. The rule was not weakened in silence.

## Pilot family

Question: which JDBC-write family is the pilot?

Choice: `fineract` (Apache Fineract, `apache/fineract` at `98fa00773b22bec7c7373e7de1b0eec542d888bf`).

Alternatives: `nacos` (hash `569bf0af`), `thingsboard` (hash `b5ad60de`), `petclinic` (hash `c256e679`).

Why: JDBC-write families are ordered by the SHA-256 of the lower-case family name. `fineract` is `12b96fdbb607`, which is below every other family that meets the definition. It was built on a downloaded Temurin 25 JDK and booted against PostgreSQL 18.3 in Docker. Health returned 200 with status UP.

Families checked and rejected as the pilot, because they do not meet the definition:

- `cas` (`0ab2b186`, below fineract). The default Tomcat starter depends only on `cas-server-webapp-init-tomcat`. JDBC support modules are optional overlays and are not in the deployable that boots. Same treatment as a module that is not packaged.
- `jeesite` (`0bf93eee`, below fineract). `thinkgem/jeesite5` is Spring Boot and MyBatis, not Spring JDBC.
- `shenyu`, `mall`, `ruoyi`, `xxl-job` hash below fineract and do not use Spring JDBC for a transactional write in the booted service. RuoYi's `JdbcTemplate` writes are in modules commented out of `yudao-server`.
- `camunda` has `JdbcTemplate` only in tests.

`nacos` and `petclinic` (the REST service, profile `jdbc`) do meet the definition and hash higher, so they are not the pilot. `thingsboard` meets it on a source reading (`JdbcTemplate` updates inside `TransactionTemplate`, `SecurityFilterChain`, PostgreSQL) and also hashes higher. It has not been built yet. Nothing that hashes between `fineract` and those families has been shown to qualify. `gravitee` (`3ac47aae`) has a JDBC repository module and is still unresolved; it cannot replace the pilot.

The second JDBC-write family, which the rule holds out for T1, is not named in this commit. The corpus is not frozen.

## Develop is merge commits

Question: how do you walk Fineract's default branch when every first-parent commit is a GitHub merge?

Choice: skip those merges, and take non-merge commits reachable from the pinned revision (`git log --no-merges`).

Alternatives: stop at zero commits, because a first-parent walk is entirely merges.

Why: the rule says to skip merges and to take feature and bug-fix commits that change main Java. Those commits are the ones the merges brought in.

## JDK 25 build

Question: the host JDK is 21, and a Docker Temurin 25 build fails.

Choice: download Temurin 25 for macOS aarch64 and run Gradle on the host. `build_image` is empty.

Alternatives: exclude Fineract; keep fighting the container build.

Why: QueryDSL codegen starts PostgreSQL through Testcontainers inside a Gradle worker. In the container that worker's `PATH` was null (`CommandLine.getSystemPath` threw), so codegen aborted before Docker was used. On the host, `PATH` and the Docker socket are both present. The pinned revision then built, and the jar booted. One failed container build, then the host build. That is the recipe.

## Boot with TLS off

Question: `server.ssl.enabled` defaults to true, with `classpath:keystore.jks`.

Choice: set `FINERACT_SERVER_SSL_ENABLED=false` and serve HTTP on port 18443.

Alternatives: boot HTTPS and trust the sample keystore.

Why: the ready check is a plain HTTP GET. The keystore password `openmf` is the project's sample default; turning TLS off is a documented property, not a patch.

## Remote jobs without Kafka

Question: Kafka bootstrap defaults to `localhost:9092`, and no broker was running.

Choice: set `FINERACT_REMOTE_JOB_MESSAGE_HANDLER_SPRING_EVENTS_ENABLED=true`, which the project's `fineract-common.env` also sets. Do not start Kafka for this boot.

Why: the process came up and health was UP without a broker. Messaging stays true because the deployable includes Spring Kafka and the external-event producer. The boot itself used Spring events for remote jobs.
