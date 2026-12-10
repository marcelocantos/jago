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
- Holds out `piggymetrics`, `xxl-job`, `jeecg`, `novel`, and `alf.io`. `ruoyi`, `nacos`, `kkfileview`, and `eladmin` are not held out.
- Sets `piggymetrics` `messaging` to false. The earlier boot did connect to RabbitMQ. `notification-service` has no application producer or consumer.
- Sets `novel` `security` to true and `messaging` to true. The application configures a `SecurityFilterChain` and has a Rabbit listener and a producer. The verified boot left AMQP off. This refreeze did not boot it again with a broker.
- Leaves `ruoyi` `messaging` false. Listeners exist in framework starters. The booted server does not include those modules.
- Leaves `jeecg` `messaging` false. The Rabbit listeners are in a cloud-test sample, not in the booted application.
- Leaves `metersphere` and `shenyu` `security` false. Both use Apache Shiro.
- Pins the exclusion revisions for `thingsboard` and `gravitee-api-management`. The trees were not re-cloned.

Files outside `corpus/` and `docs/reviews/` do name the families added here. The freeze commit includes the reitti pilot manifest `pilots/reitti/jago.yaml` (and the rest of `pilots/reitti/`), `docs/pilot/reitti-closure.md`, `docs/pilot/reitti-wiring.md`, the cvfile's reitti build, census rows `docs/census/services/metersphere.json` and `docs/census/services/shenyu.json`, `docs/census/report.md` and `docs/census/report.json` (those reports also name wvp-gb28181-pro and alf.io), `docs/judgement-calls.md`, and `docs/roles.md`. Later census rows also name reitti and wvp-gb28181-pro.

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

Choice: walk the default branch backwards from the pin, first parent only:

```
git log --first-parent --date=short --format='%H%x1f%P%x1f%ad%x1f%s' c34a69913b2e7567ae0e74980b986c40a59503a1
```

A commit is kept when it is not a merge, the diff changes at least one Java file under `src/main/java`, and both the diff and the message make it a feature or a bug fix. A subject that says bugfix, hotfix, or fix is a bug fix. Any other kept commit is a feature. A refactor is skipped even when it changes main Java. The walk stops at twenty. The pin is a merge, so it is skipped and is not one of the twenty.

The twenty commits are in `pilot-replay.yaml`, oldest first. Each is an ancestor of the next: `git merge-base --is-ancestor` on the nineteen consecutive pairs exited 0. The oldest is `d3f0ba05f394de17882a2dd319330a3011de7a5e` (2026-09-24). The newest is `9f59851470079152ffc4651fec3f9cca9cad8427` (2026-10-18). Seventy-three commits on that stretch are skipped, and each is in that file with its SHA and the reason: 61 merges, 4 translation commits, 5 commits with no main Java, 2 refactors, and 1 documentation commit. The two refactors are `6363e6380f232fb21aa4cc0a3e505a78bcd507c2` and `eafbdaa7c3f18c1730145d77ac37fa3fe29f6115`. An earlier list kept them, so the walk stopped at `9339a14048cecf116d2ce90116140c1f14debcbf`.

An earlier list of this section walked merged pull-request branches by date and called that a first-parent walk. None of those twenty commits is this sequence. The oldest named there was `bf099665231abd1806100309ef46cf501b476fb0`, and the Boot bump named there was `99a836c78f`. Five consecutive pairs in that list were not ancestor and descendant.

On this first-parent line the Boot parent becomes 4.1.2 in merge `9220143e960693033455ef688ece0d62e7562a29` (2026-11-15, pull request 1397). That commit is a merge, so it is skipped. `java.version` stays 25 and `finalName` stays `reitti-app`, so the recipe commands do not change. The oldest kept commit, `d3f0ba05f394de17882a2dd319330a3011de7a5e`, is still on Boot 4.1.1. It built and booted with the pinned recipe and no command change. `GET /actuator/health` returned 200. The detail is under `oldest_boot` in `pilot-replay.yaml`.

The first freeze's replay of `spring-petclinic-rest` is withdrawn. It kept a non-behavioural commit and called a Boot 3.5 to 4.0 crossing the same recipe.

## Held-out families

Question: which families are held out, once the pilot is `reitti` and the T1 family is `alf.io`?

Choice: the JDBC-write paragraph assigns those two roles before the general rule. The first counted JDBC-write family is the pilot (`reitti`) and is not held out. PetClinic is skipped when it would be second, so the second counted JDBC-write family is `alf.io`, and that family is held out for 🎯T1. "The rest follow the general rule" and "Every other family" mean the families that do not already have one of those two assignments. PetClinic is skipped in that count as well. What remains is ordered by the same SHA-256, and the 3rd, 6th, 9th, and 12th are held out.

The previous table put the pilot and the T1 family back into the every-third numbering, and then did not hold out position 15. The rule does not say to put them back. This freeze uses the literal reading. Thirteen families are in the every-third count.

The prefix is the first 16 hex digits of the SHA-256 of the lower-case UTF-8 family name. Hash order of all sixteen families:

| Hash order | Family | SHA-256 prefix | Every-third position | Held out |
| --- | --- | --- | --- | --- |
| 1 | shenyu | `026c87e02f918672` | 1 | no |
| 2 | mall | `029d33cff2131472` | 2 | no |
| 3 | piggymetrics | `2a9d88b72c293dbe` | 3 | yes |
| 4 | metersphere | `2c8cb50df2dfc312` | 4 | no |
| 5 | ruoyi | `30d4d3592e4d0130` | 5 | no |
| 6 | xxl-job | `31fed86e18bc021e` | 6 | yes |
| 7 | wvp-gb28181-pro | `498babf676bdf686` | 7 | no |
| 8 | nacos | `569bf0af7a7562f3` | 8 | no |
| 9 | reitti | `58389cffccfc6506` | pilot, not in this count | no |
| 10 | jeecg | `bf129c093fe7db24` | 9 | yes |
| 11 | petclinic | `c256e6792411d5e8` | skipped, not in this count | no |
| 12 | litemall | `d4779aa845c09e59` | 10 | no |
| 13 | kkfileview | `df4354a11ce5587b` | 11 | no |
| 14 | novel | `f2110e6cf92b93ae` | 12 | yes |
| 15 | alf.io | `f28ddc6cf3a34175` | T1 family, not in this count | yes |
| 16 | eladmin | `f35bc3d31374d991` | 13 | no |

The held-out set is `piggymetrics`, `xxl-job`, `jeecg`, `novel`, and `alf.io`. `kkfileview` is position 11 and is not held out. `eladmin` is position 13 and is not held out.

`jeecg` and `novel` were published and are held out now. Their recipes moved into `sealed/`. `kkfileview` was held out and is published now. Its recipe moved out of `sealed/`. `piggymetrics`, `xxl-job`, and `alf.io` stay held out.

The converter's census had already built and measured `jeecg` and `novel` before this family became held out. `docs/census/services/jeecg.json` and `docs/census/services/novel.json` were in the tree at `1592750` and are still there. That is a fact about the corpus's history. Later claims have to be read against it. It is not a reason to choose a different split.

`eladmin` was measured too. `docs/census/services/eladmin.json` was not in the tree at `1592750`. `9be36a7` added it. The family stays published because its position is 13. The measurement is not a reason to hold it out. `piggymetrics` and `xxl-job` stay held out. Their census JSON was added in `885adf5`, before `1592750`, was still in that tree, and was deleted in `f6dd3de`. The earlier measurement is not a reason to publish them.

`mall` contributes two services. `petclinic` contributes two. Every other family contributes one. That is 18 services. Held-out services stay in the corpus, and the floors below count them.

The first freeze held out `ruoyi` and `nacos`. Both are published. Their recipes are not in `sealed/`.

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
- `kkFileView`'s recipe is published. It builds in `maven:3.9.9-eclipse-temurin-21` and boots with the host Temurin 21 JDK from `/usr/libexec/java_home -v 21`. LibreOffice must already be at `/Applications/LibreOffice.app`. Headless soffice processes that boot starts are stopped afterwards.
- `qiurunze123/miaosha` was not cloned. The README is a notes index.
- Zipkin, dataease, thingsboard, fineract, and gravitee-api-management stay excluded. The reasons are in `corpus.yaml`.
- This file does not mark target T3 achieved.

## The trailing-slash case names the path it sends (11 December 2026)

Question: `owner-create-trailing-slash` in `suites/spring-petclinic-rest/suite.yaml` was labelled `POST /petclinic/api/owners` and sends `POST /petclinic/api/owners/`. The oracle's coverage check (D27) treats a trailing slash as its own segment, so the label matched none of the case's requests.

Choice: the label is `POST /petclinic/api/owners/`.

The create-owner mapping does not have that slash. `OwnerRestControllerV1` is `@RequestMapping("/api")` and implements `OwnersApi.addOwner`, whose mapping is `POST` `PATH_ADD_OWNER` (`"/owners"`), at pin `476026ae8bc519b197bc70d55f936b3c6449972d`. The context path is `/petclinic/`. The application is Spring Boot 4.2.0, so Spring Framework 7.1.0. Trailing-slash matching was removed in Framework 7.0: a mapping matches a trailing slash only when the mapping has it, and this application registers no `UrlHandlerFilter`. The reference recording of this case is 500 `NoResourceFoundException`, so no handler answered it. No other mapping in the generated API ends with a slash. The suite format has no value for "no operation". D27 requires the label to be the route the case sent, and the matcher reads the final slash as an empty segment.

Every other case in `suites/spring-petclinic-rest/suite.yaml` sends at least one request whose method and path (query removed) match its declared operation. That is the only suite under `corpus/suites/`.

The reference recording made before this change still carries `POST /petclinic/api/owners` on this case. It must be recorded again before the next replay. The oracle's coverage check found the mismatch (D27).
