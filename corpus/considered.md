# Candidates considered

The rule is selection-rule.md. Star counts below are the ones recorded when the stratum was filled. Within a stratum the order is descending stars. A service is listed only if it was built and booted from the pinned revision, except the excluded entries, which failed or are ineligible.

## Listed

| Service | Family | Boot | Why it is in |
| --- | --- | --- | --- |
| spring-petclinic-rest | petclinic | 4 | JDBC-write candidate. Pilot. See DECISIONS.md. |
| spring-petclinic | petclinic | 4 | The rule requires spring-projects/spring-petclinic at current main. Not the JDBC-write service. |
| jeecg | jeecg | 4 | Highest-star Boot 4 service that built and booted. |
| nacos | nacos | 4 | Boot 4. Built and booted. Held out. Not a JDBC-write candidate. |
| xxl-job | xxl-job | 4 | Boot 4. Built and booted. MyBatis, so `jdbc` is false. |
| mall-admin | mall | 3 | macrozheng/mall, on the order of 85000 stars. One of two services from that repository. |
| mall-portal | mall | 3 | Second service from the same repository. The boot connected to RabbitMQ. |
| kkfileview | kkfileview | 3 | Boot 3, on the order of 15000 stars. Built and booted. Held out. |
| novel | novel | 3 | Fourth Boot 3 service. Not the next repository by stars. See DECISIONS.md. |
| piggymetrics | piggymetrics | 2 | Boot 2.0.3, on the order of 14000 stars. The boot connected to RabbitMQ. |
| ruoyi | ruoyi | 2 | YunaiV/ruoyi-vue-pro, on the order of 41000 stars. Built and booted. Held out. |
| eladmin | eladmin | 2 | Boot 2.7. JPA writes and Spring Security. Built and booted. |
| litemall | litemall | 2 | Boot 2.1. Built and booted. |
| newbee-mall | newbee-mall | 2 | Boot 2.7. Built and booted. |

`ruoyi`, `nacos`, and `kkfileview` are the held-out families. Their recipes are under sealed/. This file does not describe their code.

## Held out, and why that slot

Family hashes and the every-third count are in DECISIONS.md. PetClinic is skipped. The pilot is not held out.

## Excluded

| Name | Why |
| --- | --- |
| fineract | Eligibility rule 1. The API is JAX-RS. It was built and it booted on PostgreSQL. See DECISIONS.md. |
| zipkin | Built and booted. HTTP is Armeria, not Spring MVC. |
| dataease | Three builds failed. The license SDK is not public. |
| thingsboard | Not cloned. A private snapshot dependency is not resolvable. Not booted. |
| gravitee-api-management | Not Spring Boot. Parent is gravitee-parent. Standalone process is Jetty. Not cloned. |

## Looked at and not listed

- `qiurunze123/miaosha`, on the order of 26000 stars. The README is a notes index, not one Spring Boot service. Not cloned.
- MeterSphere, `apache/shenyu`, and `648540858/wvp-GB28181-pro`. Higher star counts than novel in the Boot 3 stratum. Not attempted. The miss is recorded in DECISIONS.md.
- `cas` and `jeesite`. Rejected as JDBC-write candidates. `cas` does not ship JDBC in the default deployable. `jeesite` is MyBatis. Neither was needed to fill a stratum that was already full, and neither was built.
- `camunda`. `JdbcTemplate` appears in tests. Not a JDBC-write candidate. Not built.
- Boot 1 repositories were not used. They do not fill the Boot 2, 3, or 4 strata.
- No Kotlin or mixed-language candidate was eligible and then dropped, so none is excluded for that reason.

## JDBC-write search

The families above were read for a Spring MVC handler that performs a transactional Spring JDBC write behind a Spring Security rule, on PostgreSQL. The only one that met every part, including a PostgreSQL boot, is `spring-petclinic-rest`. The evidence for the rejects is in DECISIONS.md.
