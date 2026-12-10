# Decisions

The selection rule left these choices open, or a requirement could not be met. The rule was not weakened in silence. This file replaces the decisions of the first freeze. The corpus is frozen again by the commit that adds this text.

## What the feature booleans mean

Applied to every service in this corpus.

`security` is true when the booted service's application code configures Spring Security: a `SecurityFilterChain`, a Boot 2 `WebSecurityConfigurerAdapter`, or method security (`@EnableMethodSecurity`, `@EnableGlobalMethodSecurity`, or `@PreAuthorize` with security enabled). Apache Shiro and Sureness are not Spring Security.

`messaging` is true when the booted service's application code produces or consumes messages: `KafkaTemplate`, `@KafkaListener`, `AmqpTemplate`, `RabbitTemplate`, `@RabbitListener`, `JmsTemplate`, `@JmsListener`, or `StreamBridge`. A dependency, a sample module that is not in the booted service, or spring-cloud-bus alone is not enough.

`jdbc` is true when the booted service uses explicit SQL through `JdbcTemplate`, `NamedParameterJdbcTemplate`, `JdbcClient`, or Spring Data JDBC. A JDBC starter on the classpath with no such use is false.

## How this corpus differs from the first freeze

The first freeze listed 14 services. Its pilot was `spring-petclinic-rest`. It held out `ruoyi`, `nacos`, and `kkfileview`. It had one JDBC-write family.

This refreeze:

- Adds `reitti`, `metersphere`, `shenyu`, `wvp-gb28181-pro`, and `alf.io`.
- Removes `newbee-mall`.
- Changes the pilot from `spring-petclinic-rest` to `reitti`. The makers had already been shown `spring-petclinic-rest`. That does not keep it as the pilot. The rule picks the pilot, and the rule now picks `reitti`.
- Holds out `piggymetrics`, `xxl-job`, `kkfileview`, and `alf.io`. `ruoyi` and `nacos` are no longer held out. `kkfileview` stays held out.
- Sets `piggymetrics` `messaging` to false. The earlier boot did connect to RabbitMQ. `notification-service` has no application producer or consumer.
- Sets `novel` `security` to true and `messaging` to true. The application configures a `SecurityFilterChain` and has a Rabbit listener and a producer. The verified boot left AMQP off. This refreeze did not boot it again with a broker.
- Leaves `ruoyi` `messaging` false. Listeners exist in framework starters. The booted server does not include those modules.
- Leaves `jeecg` `messaging` false. The Rabbit listeners are in a cloud-test sample, not in the booted application.
- Leaves `metersphere` and `shenyu` `security` false. Both use Apache Shiro.
- Pins the exclusion revisions for `thingsboard` and `gravitee-api-management`. The trees were not re-cloned.

No file outside `corpus/` and `docs/reviews/` names the families added here.

## The pilot changed

Question: which JDBC-write family is the pilot, once more than one family meets the definition?

Choice: family `reitti`, service `reitti` (`dedicatedcode/reitti` at `c34a69913b2e7567ae0e74980b986c40a59503a1`). It is not held out. `spring-petclinic-rest` stays in the corpus. It is no longer the pilot. `spring-projects/spring-petclinic` stays because the rule requires it, and it is not the JDBC-write service.

The JDBC-write families that were built and booted, ordered by the SHA-256 of the lower-case family name:

| Family | SHA-256 prefix | Built and booted on PostgreSQL | Role |
| --- | --- | --- | --- |
| reitti | `58389cffccfc6506` | yes, this refreeze, PostGIS | pilot, not held out |
| petclinic | `c256e6792411d5e8` | yes, the first freeze, not repeated | skipped for the holdout |
| alf.io | `f28ddc6cf3a34175` | yes, this refreeze, PostgreSQL 17 | held out, the T1 service |

`reitti` is first, so it is the pilot. `petclinic` would be second. The rule says to skip PetClinic when it would be the second, and to take the next. `alf.io` is that next family. It is held out. Its handler, its SQL, its access rule, and the T1 operation are in `sealed/alfio.yaml`. This file does not repeat them.

Public facts for `alf.io`: 1635 stars on 2026-12-10, Boot 4.1.2, Gradle, JDK 25, pin `d1d0c802218fd16434bab02ce644a0c2d9c88a5f`, 2292 commits touching `src/main/java` (GitHub history at that pin). It meets every clause of the definition.

`reitti` meets every clause. 2740 stars on 2026-12-10. Boot parent 4.1.2. Maven. JDK 25. One module, jar `target/reitti-app.jar`. `git rev-list --count HEAD -- src/main/java` at the pin is 324.

- Handler and SQL: `UserSettingsController.createUser` (`POST /settings/users`) calls `UserJdbcService.createUser`. That class is `@Transactional`. The statement is `INSERT INTO users (username, password, display_name, role, user_type, profile_url, external_id, version) VALUES (?, ?, ?, ?, ?, ?, ?, 1) RETURNING id`, through `JdbcTemplate`.
- Access rule: `SecurityConfig` has a `SecurityFilterChain`. `/settings/**` requires `hasAnyRole(ADMIN, USER)`. The handler also refuses the call unless the signed-in user's role is `ADMIN`.
- REST/JSON: the service has `/api` controllers. The write used for T10 is an HTML form POST. The definition's REST/JSON clause and the transactional write do not have to be the same handler. The denial operation is `GET /api/v1/visits`.
- PostgreSQL: the verified boot used PostGIS (PostgreSQL 17 plus extensions) and Redis. `GET /actuator/health` returned 200 with status UP. The official `postgis/postgis` image has no linux/arm64 manifest. The recipe uses `imresamu/postgis:17-3.5-alpine`. `postgis` and `btree_gist` were created.
- The three T10 operations were executed against that process. They are in `pilot-operations.md`. The write is the explicit insert above. The rollback is `POST /settings/users/{id}/delete`: `UserService.deleteUser` is `@Transactional`, deletes child rows, and then `DELETE FROM users` fails a foreign key that the method does not clear. The user row and a child row were still present. The denial is `GET /api/v1/visits` with no credentials, which returned 401 after setup.

`spring-petclinic-rest` still meets the definition. The first freeze built it and booted it on PostgreSQL at `476026ae8bc519b197bc70d55f936b3c6449972d`. This refreeze did not repeat that boot. The handler, the transaction, and the access rule recorded in the first freeze still name that service. 647 stars on 2026-12-10. History at the pin was 279 commits touching main sources.

Two further repositories were in the pool and were not built. Three higher-star families had already qualified, which is as far as the descending-star rule goes. Their source was not re-checked point by point in this refreeze, and they were not booted.

- `onboarding-service` (`TulevaEE/onboarding-service`), 33 stars, pin `5f9d05ab1175f92b112b3b7a2b2bb71ff1ef5f25`, hash `a5e08842cbd4666b`. That hash sits between `reitti` and `petclinic`. If this family had been included it would have been the second JDBC-write family and the T1 holdout. It was not included.
- `blog-api` (`categolj/blog-api`), 19 stars, pin `23ae16bab3f5a50fac932cb51efad5d9d9c41959`, hash `f03e22a1c5fc31cb`. It would not have changed the pilot or the T1 slot. It was not included. The corpus is at 18 services.

Families checked and rejected as JDBC-write candidates, without a boot in this refreeze:

- `fineract` (`12b96fdb`). JAX-RS. Excluded. The first freeze built it and booted it on PostgreSQL.
- `eugenp/tutorials` (37303 stars). A tutorial collection, not one service.
- `apache/dolphinscheduler` (14588). `JdbcTemplate` only in tests.
- `cas` (`0ab2b186`, 11412 stars). `JdbcTemplate` only in optional support modules. The first freeze found the default deployable has no JDBC. Not rebuilt.
- `Activiti/Activiti` (10559). `JdbcTemplate` only in tests.
- `flowable/flowable-engine` (9704). `JdbcTemplate` only in tests.
- `dromara/hertzbeat` (7494). Boot 4.0.3. Sureness, not Spring Security. No `JdbcTemplate`. The Boot 4 stratum was already full.
- `metersphere`, `shenyu`, `wvp-gb28181-pro`. Built and booted for the Boot 3 stratum. None has a Spring JDBC write. `metersphere` and `shenyu` use Shiro. `wvp-gb28181-pro` has a `SecurityFilterChain` and a JDBC starter, and no `JdbcTemplate` write.
- `dependencytrack/dependency-track` (4600). No `JdbcTemplate`.
- `camunda/camunda-bpm-platform` (4256). No `JdbcTemplate` in the code search. The first freeze found it in tests. Not built.
- `erupts/erupt` (4078). A framework POM, not one deployable service.
- `shopizer-ecommerce/shopizer` (3963). No `JdbcTemplate`.
- `vector4wang/spring-boot-quick` (2795). A collection of samples.
- `bit4woo/domain_hunter_pro` (2156). A Burp Suite plugin, not a Spring MVC service.
- `shzlw/poli` (1972, pin `5b90d6adc6f839866cb77854ad33f3cd9e1e26e8`). Boot 2.2.6, SQLite, no Spring Security. Not a JDBC-write candidate. Boot 2 was already full. Not booted.
- `kadai-io/kadai` (26). A library, not a service.
- `nacos` (`569bf0af`). Spring MVC, `JdbcTemplate` inside `TransactionTemplate`, and Spring Security. Not a JDBC-write candidate: every `SecurityFilterChain` permits `/**`, and the boot that succeeded was MySQL.
- `mall`, `ruoyi`, `xxl-job`, `jeecg`, `litemall`, `kkfileview`, `novel`, `eladmin`, `piggymetrics`, `spring-petclinic`. No transactional Spring JDBC write in the booted service. `eladmin`, `spring-petclinic`, and `spring-petclinic-rest` are the three JPA-write services. `spring-petclinic-rest` is both.
- `gravitee-api-management` (`3ac47aae`). Not Spring Boot. Excluded.
- `thingsboard` (`b5ad60de`). Not cloned and not booted. Private snapshot. Excluded.

The searches that produced this pool are listed in `considered.md`.

## Replay walk for reitti

Question: the pin is a merge. The history crosses a Boot parent bump from 4.1.1 to 4.1.2.

Choice: walk first-parent from the pin, skip merges, and keep a commit when the diff changes Java under `src/main/java` and is a feature or a bug fix. Subjects that say bugfix are bug-fix. One subject says chore and is kept as feature because the diff removes an API. Twenty commits. The list is `pilot-replay.yaml`.

The oldest is `bf099665231abd1806100309ef46cf501b476fb0` (2026-11-14). It built with the downloaded Temurin 25 JDK and Maven 3.9.11 on the host, and it booted against a new PostGIS database. `GET /actuator/health` returned 200 with status UP. The jar path is still `target/reitti-app.jar`. `java.version` is still 25. The parent on that commit is 4.1.1. The bump to 4.1.2 is `99a836c78f` (2026-11-15), which changes no main Java and is recorded as a recipe note, not as a recipe change. A Docker build of a git worktree failed the git-commit-id plugin because a worktree's `.git` is a file. That is a checkout detail. The host build is the one that counts.

The first freeze's replay of `spring-petclinic-rest` is withdrawn. It kept a non-behavioural commit and called a Boot 3.5 to 4.0 crossing the same recipe.

## Held-out families

Question: which families are held out, once the pilot is `reitti` and `newbee-mall` is gone?

Choice: skip `petclinic` when counting. Order the other families by the same hash. Hold out every third: the 3rd, the 6th, and the 12th. The 9th is `reitti`. It is the pilot, so it occupies that slot and is not held out, and the next family is not promoted into it. Separately, hold out `alf.io` because it is the second JDBC-write family. That hold is not an every-third slot.

| # | Family | SHA-256 prefix | Held out |
| --- | --- | --- | --- |
| 1 | shenyu | `026c87e02f918672` | no |
| 2 | mall | `029d33cff2131472` | no |
| 3 | piggymetrics | `2a9d88b72c293dbe` | yes |
| 4 | metersphere | `2c8cb50df2dfc312` | no |
| 5 | ruoyi | `30d4d3592e4d0130` | no |
| 6 | xxl-job | `31fed86e18bc021e` | yes |
| 7 | wvp-gb28181-pro | `498babf676bdf686` | no |
| 8 | nacos | `569bf0af7a7562f3` | no |
| 9 | reitti | `58389cffccfc6506` | no, the pilot |
| 10 | jeecg | `bf129c093fe7db24` | no |
| 11 | litemall | `d4779aa845c09e59` | no |
| 12 | kkfileview | `df4354a11ce5587b` | yes |
| 13 | novel | `f2110e6cf92b93ae` | no |
| 14 | alf.io | `f28ddc6cf3a34175` | yes, the T1 service |
| 15 | eladmin | `f35bc3d31374d991` | no |

`petclinic` (`c256e6792411d5e8`) is not in that count. `mall` contributes two services. `petclinic` contributes two. Every other family contributes one. That is 18 services.

The first freeze held out `ruoyi` (then 3rd) and `nacos` (then 6th). Both are published now. Their recipes moved out of `sealed/`. `piggymetrics` and `xxl-job` moved in. `kkfileview` stayed.

## Boot 3 star order

Question: the first freeze skipped three Boot 3 repositories that had more stars than `novel`.

Choice: build and boot them, in star order. All three booted.

- `metersphere/metersphere`, 13682 stars, branch `v3.x`, pin `ff4bcf55a5f10ee69cd1a900ed9e016907ce559c`. Boot 3.5.16. MySQL 8.4. The ready check is `GET /actuator/health` status 302. Kafka is real application code, so `messaging` is true. Auth is Shiro, so `security` is false.
- `apache/shenyu`, 8963 stars, pin `77961e9c51d956b7aae523403887de200f3fca59`. Boot 3.5.16. The booted process is `shenyu-admin` (Spring MVC) on the H2 profile. `GET /actuator/health` returned 200. The gateway is WebFlux and was not booted. Auth is Shiro. No Kafka or Rabbit listener in `shenyu-admin`. The admin plugin does not repackage on its own: the recipe installs the reactor, then runs `package spring-boot:repackage`. The process needs `--shenyu.jwt.secretKey`.
- `648540858/wvp-GB28181-pro`, 7472 stars, pin `f5c95211b6f6747656cb07aac7cafc9527513d6a`. Boot 3.4.4. Redis and an H2 file database. The jar name includes a timestamp. `application-standalone.yml` is not inside the jar. The ready check is `POST /api/user/login` with an empty body, status 400. `security` is true. `jdbc` is false.

`novel` (5881 stars) stays. It is below those three. It is the third messaging service. See the next section.

## newbee-mall is removed

Question: adding the five services above makes 19, and the cap is 18.

Choice: remove `newbee-mall` (Boot 2, 11654 stars, pin `a069069b07027613bf0e7f571736be86f431faee`). Keep `novel`.

Why: Boot 2 still has four services, which is the floor, and those four are the higher-star Boot 2 services (`ruoyi` 40891, `eladmin` 21881, `litemall` 20422, `piggymetrics` 13958). `newbee-mall` was fifth and carries no feature the others lack. `novel` is the third service whose application code produces or consumes messages. Without it, messaging would be `mall-portal` and `metersphere` only.

## Requirements the corpus does not meet

Question: which clauses of the rule are still unmet?

Choice: none of the numeric floors.

- 18 services, inside 14 to 18.
- Boot 2 has four (`piggymetrics`, `ruoyi`, `litemall`, `eladmin`). Boot 3 has seven (`mall-admin`, `mall-portal`, `kkfileview`, `novel`, `metersphere`, `shenyu`, `wvp-gb28181-pro`). Boot 4 has seven (`spring-petclinic-rest`, `spring-petclinic`, `xxl-job`, `nacos`, `jeecg`, `reitti`, `alf.io`).
- Explicit JDBC is in four (`spring-petclinic-rest`, `nacos`, `reitti`, `alf.io`).
- JPA writes are in three (`spring-petclinic-rest`, `spring-petclinic`, `eladmin`).
- Spring Security is in more than three.
- Messaging is in three (`mall-portal`, `novel`, `metersphere`).
- Three JDBC-write families, with a held-out T1 family.
- `spring-projects/spring-petclinic` is included.
- At most two services per family.

Two facts a reader should not have to infer:

- `novel` is kept below the Boot 3 repositories that filled that stratum, because it is the third messaging service. Its verified boot left AMQP off, and this refreeze did not boot it with a broker. The boolean is the code definition above.
- `onboarding-service` and `blog-api` were not built or booted. The descending-star rule stopped once three higher-star JDBC-write families had qualified.

## Other choices that still stand

- Boot 1 does not fill the Boot 2, 3, or 4 strata and is not listed.
- No Kotlin or mixed candidate was eligible and then dropped.
- The private Maven or Gradle cache is outside the git tree.
- Docker Desktop on this Mac does not implement `--network host`. Containers reach the host as `host.docker.internal`.
- A candidate that fought for more than about 30 minutes of failing builds was not kept. A long compile that was still making progress was allowed to finish. The `alf.io` Gradle build took about 22 minutes and then booted. The `shenyu-admin` build failed twice (javadoc, then a resume that could not see reactor snapshots) and the third invocation booted.
- `kkFileView`'s recipe stays sealed. Headless LibreOffice processes started by the first-freeze boot were stopped afterwards.
- `qiurunze123/miaosha` was not cloned. The README is a notes index.
- Zipkin, dataease, thingsboard, fineract, and gravitee-api-management stay excluded. The reasons are in `corpus.yaml`.
- This file does not mark target T3 achieved.
