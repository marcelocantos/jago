# Candidates considered

The rule is selection-rule.md. Star counts are from `gh api repos/<name>` on 2026-12-10. Within a stratum the order is descending stars. A listed service was built and booted from the pinned revision. Excluded entries failed or are ineligible. The JDBC-write search is at the bottom.

## Listed

| Service | Family | Stars | Boot | Why it is in |
| --- | --- | --- | --- | --- |
| reitti | reitti | 2740 | 4 | JDBC-write candidate. Pilot. Hash `58389cffccfc6506`. See DECISIONS.md. |
| spring-petclinic-rest | petclinic | 647 | 4 | JDBC-write candidate. The first freeze's pilot. Not the pilot now. |
| spring-petclinic | petclinic | 9708 | 4 | The rule requires spring-projects/spring-petclinic at current main. Not the JDBC-write service. |
| jeecg | jeecg | 48765 | 4 | Highest-star Boot 4 service that built and booted. Held out. |
| nacos | nacos | 33567 | 4 | Boot 4. Built and booted. Not held out. Not a JDBC-write candidate. |
| xxl-job | xxl-job | 30710 | 4 | Boot 4. Built and booted. Held out. MyBatis, so `jdbc` is false. |
| alf.io | alf.io | 1635 | 4 | JDBC-write candidate. Held out. The T1 service. Hash `f28ddc6cf3a34175`. |
| mall-admin | mall | 85105 | 3 | macrozheng/mall. One of two services from that repository. |
| mall-portal | mall | 85105 | 3 | Second service from the same repository. Application RabbitMQ code. |
| metersphere | metersphere | 13682 | 3 | Next Boot 3 repository by stars after kkFileView. Built and booted. Application Kafka. |
| kkfileview | kkfileview | 14898 | 3 | Boot 3. Built and booted. Not held out. |
| shenyu | shenyu | 8963 | 3 | Next Boot 3 repository by stars after metersphere. Built and booted. shenyu-admin. |
| wvp-gb28181-pro | wvp-gb28181-pro | 7472 | 3 | Next Boot 3 repository by stars after shenyu. Built and booted. |
| novel | novel | 5881 | 3 | Below wvp-gb28181-pro. Kept because it is the third messaging service. Held out. See DECISIONS.md. |
| ruoyi | ruoyi | 40891 | 2 | YunaiV/ruoyi-vue-pro. Built and booted. Not held out. |
| eladmin | eladmin | 21881 | 2 | Boot 2. JPA writes and Spring Security. Built and booted. |
| litemall | litemall | 20422 | 2 | Boot 2. Built and booted. |
| piggymetrics | piggymetrics | 13958 | 2 | Boot 2. Built and booted. Held out. `messaging` is false. |

`piggymetrics`, `xxl-job`, `jeecg`, `novel`, and `alf.io` are the held-out families. Their recipes are under sealed/. This file does not describe their code.

## Removed from the first freeze

| Service | Stars | Why it is gone |
| --- | --- | --- |
| newbee-mall | 11654 | Boot 2, previously listed at `a069069b07027613bf0e7f571736be86f431faee`. Fifth Boot 2 service. Removed so the corpus stays at 18 while `novel` stays as the third messaging service. The four Boot 2 services that remain have more stars. |

## Held out, and why that slot

Family hashes and the every-third count are in DECISIONS.md. PetClinic is skipped. The pilot is not held out. The second JDBC-write family is held out on its own rule.

## Excluded

| Name | Stars | Rev | Why |
| --- | --- | --- | --- |
| fineract | 2717 | `98fa00773b22bec7c7373e7de1b0eec542d888bf` | Eligibility rule 1. The API is JAX-RS. It was built and it booted on PostgreSQL. See DECISIONS.md. |
| zipkin | 17478 | `942bbe9b3769e0c95768ae36472a371018ae4db4` | Built and booted. HTTP is Armeria, not Spring MVC. |
| dataease | 24777 | `bf54e5a41e0e84ac77afe17a7cfb0b2520dcdfe0` | Three builds failed. The license SDK is not public. |
| thingsboard | 22769 | `6783334703d1e282773e685a7288ed3c51c59c99` | Not cloned. A private snapshot dependency is not resolvable. Not booted. The rev is the default-branch tip on 2026-12-10. The POM was not re-cloned. |
| gravitee-api-management | 480 | `24465398766462650959643e2d30bacb559840ba` | Not Spring Boot. Parent is gravitee-parent. Standalone process is Jetty. Not cloned. The rev is the default-branch tip on 2026-12-10. The POM was not re-cloned. |

## JDBC-write search

`gh` code search and repository search, run on 2026-12-10. Code search is capped at 100 results and 10 requests a minute. A query that returned zero repositories is recorded. A zero is what that query returned. It is not treated as proof that a named repository lacks the symbol. The union of these results, plus the named lookups below, is 374 repositories.

| Query | Repos |
| --- | --- |
| code `NamedParameterJdbcTemplate` language Java limit 100 | 79 |
| code `jdbcTemplate.update` language Java limit 100 | 49 |
| code `jdbcTemplate.batchUpdate` language Java limit 50 | 44 |
| code `JdbcClient org.springframework.jdbc` language Java limit 100 | 0 |
| code `SimpleJdbcInsert` language Java limit 100 | 50 |
| code `org.springframework.data.jdbc.repository` language Java limit 100 | 69 |
| code `TransactionTemplate JdbcTemplate` language Java limit 50 | 1 |
| code `spring-boot-starter-jdbc postgresql` filename pom.xml limit 100 | 0 |
| code `spring-boot-starter-jdbc postgresql` filename build.gradle limit 50 | 0 |
| code `spring-boot-starter-jdbc postgresql` filename build.gradle.kts limit 30 | 0 |
| code `spring-boot-starter-data-jdbc` filename pom.xml limit 50 | 50 |
| code `spring-boot-starter-security spring-boot-starter-jdbc` filename pom.xml limit 100 | 0 |
| code `spring-boot-starter-webmvc spring-boot-starter-jdbc postgresql` filename pom.xml limit 50 | 0 |
| repos `spring-boot postgresql jdbc` language Java sort stars limit 50 | 4 |
| repos `spring-boot-starter-jdbc` language Java sort stars limit 30 | 30 |
| repos `spring boot jdbc security postgres` language Java sort stars limit 30 | 0 |

Named lookups, not search hits: `metersphere/metersphere`, `apache/shenyu`, `648540858/wvp-GB28181-pro`, `dedicatedcode/reitti`, `alfio-event/alf.io`, `TulevaEE/onboarding-service`, `categolj/blog-api`, `kadai-io/kadai`, `OHDSI/WebAPI`, `flowable/flowable-engine`, `Activiti/Activiti`, `dependencytrack/dependency-track`, `apache/dolphinscheduler`, `dromara/hertzbeat`, `apereo/cas`, `eclipse-hawkbit/hawkbit`, `apache/syncope`, `apache/unomi`, `jmix-framework/jmix`, `shopizer-ecommerce/shopizer`, `camunda/camunda-bpm-platform`, `eugenp/tutorials`, `epam/NGB`, `epam/cloud-pipeline`, `DataBiosphere/jade-data-repo`, `maeil-mail/maeil-mail-be`, `erupts/erupt`, `making/survey-api`.

The three families that were built and booted on PostgreSQL and meet the definition are `reitti`, `petclinic` (`spring-petclinic-rest`), and `alf.io`. Evidence is in DECISIONS.md. `onboarding-service` and `blog-api` were cloned and not built.

## Looked at and not listed

- `qiurunze123/miaosha`. The README is a notes index, not one Spring Boot service. Not cloned.
- `cas` and the higher-star repositories in the JDBC-write section above. Rejected as JDBC-write candidates. Reasons are in DECISIONS.md. Not booted in this refreeze, except the three Boot 3 services and the two new JDBC-write services, which are listed.
- `shzlw/poli`, 1972 stars, pin `5b90d6adc6f839866cb77854ad33f3cd9e1e26e8`. Cloned. Boot 2.2.6, SQLite, no Spring Security. Not booted.
- Boot 1 repositories were not used. They do not fill the Boot 2, 3, or 4 strata.
- No Kotlin or mixed-language candidate was eligible and then dropped, so none is excluded for that reason.
