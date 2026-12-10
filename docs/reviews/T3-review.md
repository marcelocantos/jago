# T3 review: frozen corpus of open-source Spring Boot services

Reviewer: Gemini 4 Neon (independent reviewer). Clerk: Grok 4.7. Rule author / converter architect: Claude Fable 5.2. Date: 2026-12-10.
Subject: `corpus/` at freeze commit `74a34a1` (`corpus.yaml`, `selection-rule.md`, `DECISIONS.md`, `considered.md`, `pilot-operations.md`, `pilot-replay.yaml`, `corpus/sealed/`).
Scripts and commands: [docs/reviews/T3/README.md](T3/README.md).

**Verdict: T3 CANNOT BE MARKED ACHIEVED.**

- Criterion 1 (corpus metadata and feature booleans): **PARTLY MET**
- Criterion 2 (selection rule written and applied before converter/pack work): **NOT MET**
- Criterion 3 (whole-family held-out split): **PARTLY MET**
- Criterion 4 (pinned services build and boot, or excluded with reason): **MET**

Evidence kinds are marked explicitly throughout: **measured** (run locally against git history, cloned source at pinned revisions, live JVM/Docker boots, or `gh` API/search), **sourced** (read from repository documents or `bullseye.yaml`), or **judgement** (this reviewer's evaluation of compliance, fairness, or consequences). Held-out services (`ruoyi`, `nacos`, `kkfileview`) are never described beyond what `corpus/corpus.yaml` already publishes.

---

## Acceptance Criteria

### 1. Corpus listing, revisions, Boot majors, and feature booleans — PARTLY MET

- **What was run (measured):**
  - `python3 docs/reviews/T3/verify_mechanics.py` checked all 14 listed services and 5 excluded entries in `corpus/corpus.yaml`.
  - `python3 docs/reviews/T3/audit_features.py` cloned and inspected 9 services at their pinned revisions (`spring-petclinic-rest`, `spring-petclinic`, `piggymetrics`, `xxl-job`, `novel`, `newbee-mall`, `eladmin`, `litemall`, plus held-out `kkfileview`), and `gh api` checked the pinned root POMs of the remaining 5 (`mall-admin`, `mall-portal`, `jeecg`, plus held-out `ruoyi`, `nacos`).
- **What was seen (measured):**
  - Every listed service has `name`, `family`, `repo`, a 40-character `rev`, `boot_major` in `{2, 3, 4}`, all 5 boolean `features`, `build_tool`, `jdk`, and `held_out`.
  - All 14 `boot_major` values match their pinned POMs:
    - Boot 4 (5): `spring-petclinic-rest` (`4.2.0`), `spring-petclinic` (`4.2.0`), `xxl-job` (`4.1.1`), `jeecg` (`4.1.0`), `nacos` (`4.0.9`).
    - Boot 3 (4): `mall-admin` (`3.5.14`), `mall-portal` (`3.5.14`), `kkfileview` (`3.5.6`), `novel` (`3.3.0`).
    - Boot 2 (5): `piggymetrics` (`2.0.3.RELEASE`), `ruoyi` (`2.7.18`), `newbee-mall` (`2.7.5`), `litemall` (`2.1.5.RELEASE`), `eladmin` (`2.7.18`).
  - Zero Kotlin files were found in the 9 cloned services (all Java).
  - **Defect (`novel.features.security`):** `novel` (`201206030/novel` at `7418b8f8`) is recorded as `security: false`, which is **factually false**. Its `pom.xml` declares `spring-boot-starter-security` and `spring-security-crypto`; `src/main/java/io/github/xxyopen/novel/NovelApplication.java` defines `@Bean public SecurityFilterChain securityFilterChain(HttpSecurity http)` securing `EndpointRequest.toAnyEndpoint()` with `hasRole("ENDPOINT_ADMIN")` and `http.httpBasic()`; `UserServiceImpl.java` uses `BCryptPasswordEncoder`; and `corpus.yaml`'s own `ready` check for `novel` expects HTTP `401` on `/actuator/health` because of that filter chain.
  - **Defect (`messaging` inconsistency between `piggymetrics` and `novel`):** `piggymetrics` (`notification-service`) is recorded as `messaging: true`, yet its 17 main Java files contain **zero** AMQP, RabbitMQ, Kafka, JMS, or Spring Cloud Stream references — only a POM dependency on `spring-cloud-starter-bus-amqp` (with Spring Cloud Config disabled in the boot). Conversely, `novel` contains explicit application AMQP code (`AmqpConfig`, `AmqpMsgManager` using `AmqpTemplate` with `TransactionSynchronization.afterCommit`, and `@RabbitListener` in `RabbitQueueListener`), yet is recorded as `messaging: false` because the clerk's boot kept `spring.elasticsearch.enabled=false` and did not trigger a publish.
  - All other audited booleans across `spring-petclinic-rest`, `spring-petclinic`, `xxl-job`, `newbee-mall`, `eladmin`, `litemall`, and `kkfileview` matched source inspection (for `piggymetrics`, `RecipientRepository` extends Spring Data MongoDB `CrudRepository`, so `jpa_writes: false` is accurate).
- **Judgement:** Schema completeness and Boot major versions are clean, but an outright false security boolean on `novel` and an inconsistent messaging classification on `piggymetrics` vs `novel` distort the census denominator, so this criterion is **PARTLY MET**.

### 2. Selection rule written and applied before converter/pack work — NOT MET

- **Timing check (measured via `git log` / `git ls-tree` / `git grep`):**
  - `corpus/selection-rule.md` was committed at `f378065` (2026-12-10 08:27:52 +1100), the second commit in the repository, before any directory under `internal/`, `packs/`, `rt/`, `cmd/`, or `oracle/` existed (`git ls-tree --name-only f378065`).
  - The replay-commit rule was added at `0600c5b` (09:17:24), 37 minutes before the first pilot commit `13141e0` (09:54:39).
  - At the corpus freeze `74a34a1` (10:45:57), `git grep` across `internal/`, `packs/`, `rt/`, `cmd/`, and `oracle/` found zero references to any corpus service other than classic `spring-petclinic` (mandated by the rule from pre-existing measurements; its pin `1a87d298` matches `spring-projects/spring-petclinic` `main`). The first commit consuming corpus recipes is `b8e5d3a` (10:54:47), after the freeze.
  - Timing alone is **met**.
- **Mechanical re-derivation (measured via `verify_mechanics.py`):**
  - Total services: 14 (within 14–18). Boot strata: Boot 2 = 5 (≥ 4), Boot 3 = 4 (≥ 4), Boot 4 = 5 (≥ 3). JPA writes = 3 (`spring-petclinic-rest`, `spring-petclinic`, `eladmin`, ≥ 3). Security = 7 declared / 8 actual (≥ 3). Family caps respected (`mall` has 2, `petclinic` has 2, all other 10 families have 1).
  - SHA-256 (lower-case UTF-8) ascending order of the 12 families matches `corpus/DECISIONS.md` exactly:
    1. `029d33cff213` `mall`
    2. `2a9d88b72c29` `piggymetrics`
    3. `30d4d3592e4d` `ruoyi` (held out, 3rd non-petclinic)
    4. `31fed86e18bc` `xxl-job`
    5. `4d7a3f4d46d4` `newbee-mall`
    6. `569bf0af7a75` `nacos` (held out, 6th non-petclinic)
    7. `bf129c093fe7` `jeecg`
    8. `c256e6792411` `petclinic` (pilot; never held out; skipped when counting)
    9. `d4779aa845c0` `litemall`
    10. `df4354a11ce5` `kkfileview` (held out, 9th non-petclinic)
    11. `f2110e6cf92b` `novel`
    12. `f35bc3d31374` `eladmin`
- **Substantive rule application failures (measured):**
  - **Miss 1 (critical, avoidable): Only 1 JDBC-write candidate family instead of ≥ 3.** The rule requires at least 3 families with a JDBC-write candidate (1st = pilot, 2nd = held out for T1, rest in general split). The corpus has only `petclinic` (`spring-petclinic-rest`), leaving **no held-out T1 service**. Our bounded ~15-minute `gh` search found **4 active open-source Java Spring Boot MVC services on PostgreSQL** satisfying every source-level requirement of the JDBC-write candidate definition (details below), two of them with 2.5×–4.2× more stars than `spring-petclinic-rest`.
  - **Miss 2 (avoidable): Explicit JDBC in 2 services instead of ≥ 3** (`spring-petclinic-rest`, `nacos`). Adding any of the qualifying JDBC-write candidates found below immediately satisfies this floor too.
  - **Miss 3 (avoidable): Messaging in 2 declared services instead of ≥ 3** (`mall-portal`, `piggymetrics` — and only `mall-portal` actually has application messaging code, while `novel`'s application AMQP code was marked `false` and higher-star Boot 3 candidate `metersphere/metersphere` with Kafka was never attempted).
  - **Miss 4 (avoidable): Descending-star order broken in Boot 3.** `201206030/novel` (5,881 stars) was selected while three higher-star Boot 3 repositories — `metersphere/metersphere` (13,682 stars, Boot 3.5.16), `apache/shenyu` (8,963 stars, Boot 3.5.16), and `648540858/wvp-GB28181-pro` (7,472 stars, Boot 3.4.4, which also declares `spring-boot-starter-jdbc`, `spring-boot-starter-security`, and `postgresql`) — were not attempted.
  - **Replay commit misclassification:** In `corpus/pilot-replay.yaml`, kept commit #4 (`d6c1fb1ff62a`) is a non-behavioural dependency removal + `toString` whitespace reformat that the rule says to skip.
- **Judgement:** Although the rule was written before converter code existed and the hash arithmetic over the chosen 12 families is exact, the rule was **not met in application** on its core stratification and T1-enabling requirements, and those misses were avoidable rather than forced by scarcity on GitHub. Criterion 2 is **NOT MET**.

### 3. Held-out split of whole service families — PARTLY MET

- **What was checked (measured):**
  - Verified `corpus.yaml` and `corpus/sealed/{README.md,kkfileview.yaml,nacos.yaml,ruoyi.yaml}`.
  - Three whole families (`ruoyi`, `nacos`, `kkfileview`, one service each) are marked `held_out: true`. No family is split across `held_out`.
  - None of the three publishes a `recipe` in `corpus.yaml`; all three recipes are confined to `corpus/sealed/`.
  - `git grep` confirms no converter or pack code references `corpus/sealed/` or any held-out service.
  - Every-third family hash selection (`ruoyi` 3rd, `nacos` 6th, `kkfileview` 9th, skipping `petclinic`) matches `selection-rule.md`.
- **Gap (sourced & measured):**
  - `corpus/selection-rule.md` requires the second JDBC-write candidate family to be held out and its chosen T1 write operation recorded in `corpus/sealed/`. Because only one JDBC-write family (`petclinic`) was included, `corpus/sealed/` contains **no JDBC-write candidate family and no T1 write operation** (acknowledged in `corpus/sealed/README.md`).
- **Judgement:** Whole-family isolation and anti-leakage hygiene are properly executed, so the structural mechanics of the split work, but the split fails to supply the held-out JDBC-write service that T1 requires. Criterion 3 is **PARTLY MET**.

### 4. Every listed service builds and boots from its pinned revision, or is excluded with reason — MET

- **What was run (measured):** Re-ran 4 non-held-out recipes (`spring-petclinic-rest`, `piggymetrics`, `xxl-job`, `novel`) and 1 held-out sealed recipe (`kkfileview`) on the reference machine (macOS arm64, host Temurin JDK 21, Docker 29.8.2), from fresh clones at pinned revisions with private Maven caches under `scratch-root` (`jago-review-t3-*`) and containers labelled `jago-review-t3=1`:

| Service | Held out | Boot | Build recipe | Dependencies started | Boot & ready result |
| --- | --- | --- | --- | --- | --- |
| `spring-petclinic-rest` (pilot) | no | 4.2.0 | Host JDK 21 `./mvnw -B -DskipTests package` — **BUILD SUCCESS** (14.4 s, 70.7 MB jar) | `postgres:18.3` (`15433:5432`) | Host JDK 21 boot; unauth `/petclinic/actuator/health` **HTTP 401**, `admin:admin` **HTTP 200** (`{"groups":["liveness","readiness"],"status":"UP"}`) |
| `piggymetrics` | no | 2.0.3 | Docker `maven:3.9.9-eclipse-temurin-8` `-pl notification-service -am` — **BUILD SUCCESS** (25.2 s, 56.1 MB jar) | `mongo:7` (`27018:27017`), `rabbitmq:3-management` (`5673:5672`) | Docker `eclipse-temurin:8-jre` boot; `/notifications/actuator/health` **HTTP 401** in 7 s |
| `xxl-job` | no | 4.1.1 | Docker `maven:3.9.9-eclipse-temurin-21` `-pl xxl-job-admin -am` — **BUILD SUCCESS** (47.1 s) | `mysql:8.4` (`13306:3306`) + `doc/db/tables_xxl_job.sql` | Host JDK 21 boot with `-DLOG_HOME`; `/` **HTTP 302** in 3 s |
| `novel` | no | 3.3.0 | Host JDK 21 `./mvnw -B -DskipTests package` — **BUILD SUCCESS** (4 m 22 s, 154.9 MB jar) | `mysql:8.4` (`13306:3306`), `redis:7-alpine` (`16380:6379`, `requirepass`) | Host JDK 21 boot; `/actuator/health` **HTTP 401** in 7 s |
| `kkfileview` | **yes** (sealed) | 3.5.6 | Sealed recipe Docker `maven:3.9.9-eclipse-temurin-21` — **BUILD SUCCESS** (1 m 06 s) | none (uses host `/Applications/LibreOffice.app` per sealed note) | Host JDK 21 boot; sealed ready check **HTTP 200** in 3 s; headless `soffice` cleaned up |

- **Exclusions check (sourced):** All 5 excluded repositories (`zipkin`, `dataease`, `thingsboard`, `fineract`, `gravitee-api-management`) record explicit reasons under `excluded` in `corpus.yaml` (note: `thingsboard` and `gravitee-api-management` have `rev: ""` because they were not cloned).
- **Observation during `piggymetrics` run (measured):** The `rabbitmq:3-management` container was no longer running when checked after `piggymetrics` passed its ready check, yet `piggymetrics` still booted to HTTP 401 in 7 s — showing its HTTP boot does not depend on an active broker connection.
- **Judgement:** 5 of 5 sampled recipes (covering pilot, Boot 2, Boot 3, Boot 4, Docker builds, host builds, SQL/NoSQL/cache dependencies, and one held-out sealed service) succeeded on the first try with exact ready-check matches, and exclusions are documented with reasons. Criterion 4 is **MET**.

---

## Findings (ordered by severity)

### F1 — Critical: Avoidable failure to include ≥ 3 JDBC-write candidate families leaves T1 without a held-out service

- **Evidence:** Measured (local `verify_mechanics.py` + bounded GitHub search via `gh` + local source inspection).
- **Detail:** `corpus/selection-rule.md` mandates at least 3 families with a JDBC-write candidate so the 1st is the pilot and the 2nd is held out for T1. `corpus.yaml` contains only **1** (`petclinic` / `spring-petclinic-rest`). `corpus/DECISIONS.md` discloses this miss, but attributes it to no other checked family meeting the definition.
- **Why this was avoidable:** The clerk searched mainly among top ultra-high-star Chinese MyBatis mega-repos (`mall`, `jeecg`, `ruoyi`, `xxl-job`, `litemall`, `newbee-mall`, `novel`, `jeesite`) plus a few large infrastructure projects (`nacos`, `thingsboard`, `cas`, `fineract`, `gravitee`). In ~15 minutes of targeted `gh search code` queries (`NamedParameterJdbcTemplate` / `JdbcTemplate` / `JdbcClient` + `@Transactional` + `spring-boot-starter-jdbc` + `spring-boot-starter-security` + `postgresql`), this review found **four** distinct, active, pure-Java open-source Spring Boot MVC services on PostgreSQL that meet every source-level clause of the rule's JDBC-write candidate definition (see "Candidates found by bounded GitHub search" below). Two of them (`dedicatedcode/reitti` at 2,739 stars and `alfio-event/alf.io` at 1,635 stars) have **2.5× to 4.2× more stars** than `spring-petclinic-rest` (647 stars).
- **Impact:** Blocks T1 completely (no unseen held-out JDBC-write service exists in `corpus/sealed/`), collapses the pilot onto the already-familiar `petclinic` family, and also causes the explicit-JDBC feature stratum miss (2 of ≥ 3).

### F2 — High: `novel.features.security` is factually wrong (`false` when Spring Security is active)

- **Evidence:** Measured (`audit_features.py` + source read + live boot of `201206030/novel` at `7418b8f8`).
- **Detail:** `corpus.yaml` marks `novel.features.security: false`. In fact, `novel`'s `pom.xml` includes `spring-boot-starter-security` and `spring-security-crypto`, `NovelApplication.java` defines a `@Bean SecurityFilterChain` enforcing `hasRole("ENDPOINT_ADMIN")` + HTTP Basic on Actuator endpoints, `UserServiceImpl.java` uses `BCryptPasswordEncoder`, and the recipe's own ready check asserts HTTP `401` on `/actuator/health`.
- **Impact:** Misclassifies a listed service in the corpus denominator (`security` is 8 of 14, not 7 of 14).

### F3 — High: Inconsistent `messaging` classification between `piggymetrics` and `novel`, and avoidable miss of messaging stratum (≥ 3)

- **Evidence:** Measured (`audit_features.py` + source inspection of `piggymetrics/notification-service` and `novel` + `gh api` on `metersphere/metersphere`).
- **Detail:**
  - `piggymetrics` (`notification-service`) is marked `messaging: true`, yet its 17 main Java files contain **zero** RabbitMQ/AMQP/Kafka/JMS code; its only messaging dependency is `spring-cloud-starter-bus-amqp` in `pom.xml` (for Spring Cloud Config refresh, while Config Server is disabled in the boot).
  - `novel` is marked `messaging: false`, yet its application sources contain `AmqpConfig` (unconditional `FanoutExchange`, `Queue`, `Binding` beans), `AmqpMsgManager` (using `AmqpTemplate` with `TransactionSynchronization.afterCommit`), and `RabbitQueueListener` (`@RabbitListener`). The clerk set `messaging: false` because its boot disabled Elasticsearch and never invoked a publish.
  - Meanwhile, higher-star Boot 3 candidate `metersphere/metersphere` (13,682 stars, Boot 3.5.16, uses Kafka) was skipped without attempt.
- **Impact:** Applying one standard (application code uses messaging) leaves `piggymetrics` false and only 1 of the two marked services (`mall-portal`) actually containing application messaging operations; applying the other standard (`novel` has real RabbitMQ code) contradicts the clerk's choice. Either way, the ≥ 3 messaging floor is missed avoidably.

### F4 — High: Boot 3 descending-star order violated by skipping three higher-star repositories

- **Evidence:** Measured (`gh api` star counts and root `pom.xml` versions) and sourced (`corpus/DECISIONS.md`).
- **Detail:** `selection-rule.md` requires taking candidates within a stratum in descending order of stars and accepting the first that are eligible, build, and boot. `201206030/novel` (5,881 stars) was taken as the 4th Boot 3 service while `metersphere/metersphere` (13,682 stars, Boot 3.5.16), `apache/shenyu` (8,963 stars, Boot 3.5.16), and `648540858/wvp-GB28181-pro` (7,472 stars, Boot 3.4.4, declares `spring-boot-starter-jdbc`, `spring-boot-starter-security`, and `postgresql`) were never attempted. The clerk disclosed this in `DECISIONS.md`, citing unwillingness to reshuffle the held-out boundary, which is a process shortcut rather than a technical impossibility.

### F5 — Medium: `pilot-replay.yaml` includes a non-behavioural commit (#4) and crosses a Spring Boot 3 → 4 major upgrade without recording a recipe change

- **Evidence:** Measured (`audit_pilot.py` + `git show` on sampled commits in `spring-petclinic-rest`).
- **Detail:**
  - All 20 kept commits and 85 skips cleanly partition `git log --no-merges 85366a56^..476026ae` (0 missing, 0 extra; chronological oldest-first order verified; all 20 touch `src/main/java/*.java`).
  - **Sample of 5 kept commits audited by diff:**
    - `85366a56` (#1, `feature`): adds `updateOwnersPet` PUT endpoint + tests — valid.
    - `d6c1fb1f` (#4, labelled `bug-fix`): **misclassified**. Its diff removes 6 lines from `pom.xml` and only reorders imports and re-indents `Owner.toString()` in `Owner.java` — zero behavioural Java change; should have been skipped under the rule ("pure formatting ... dependency or build changes").
    - `ff80e67d` (#7, `bug-fix`): fixes ambiguous `id` column (`visits.id`) in `JdbcVisitRepositoryImpl.findAll()` — valid.
    - `0b02b04a` (#14, `feature`): adds pagination support for listing owners across repositories/service/controller — valid.
    - `3131f6db` (#20, `feature`): adds `ResourceLocation.of(...)` to include servlet context path in `Location` headers — valid.
  - **Sample of 7 skipped commits audited by diffstat:**
    - `476026ae` (pinned, `no main Java`): touches only `postman-tests.sh` — valid skip.
    - `3c1dadd3` (`no main Java`): touches `openapi.yml` and test files only — valid skip.
    - `d66f39e0` (`no main Java`): touches `src/main/resources/db/postgres/data.sql` only — valid skip.
    - `abd2bd4d` (`refactor or formatting`): removes redundant `@Autowired` on 8 constructors — valid skip.
    - `f2670f96` (`refactor or formatting`): delegates DTO mapping to `OwnerMapper` — valid skip.
    - `28a1c2ce` (`refactor or formatting`): reorganizes V1/V2 controllers and splits `PetRestControllerV2` — borderline (adds a controller class while refactoring), defensible skip.
    - `a66fd636` (`dependency or build`): **"Migrate project from Spring Boot 3.5.7 to Spring Boot 4.0 #282"** (touches `pom.xml` + 12 main Java files). Skipping it means T11's 20-commit replay jumps silently from Boot 3.5.x (commit #7) to Boot 4.0+ (commit #8), and `pilot-replay.yaml` records `oldest_recipe: same` even though `corpus.yaml` hardcodes `target/spring-petclinic-rest-4.0.2.jar` while commit #1 (`85366a56`) builds `target/spring-petclinic-rest-3.4.3.jar` (Boot 3.4.4).
  - Minor: 43 merge commits in the range are omitted from `skips` (disclosed via `git log --no-merges` in `walk`), and commit #13 (`9d3c02bf`) strips a literal leading `"` from the upstream subject.

### F6 — Medium: Pilot T10 operations rely on `SimpleJdbcInsert` metadata introspection and a single-statement rollback

- **Evidence:** Measured (source inspection of `OwnerRestControllerV1`, `ClinicServiceImpl`, `JdbcOwnerRepositoryImpl`, `JdbcVisitRepositoryImpl`, `BasicAuthenticationConfig`, `ExceptionControllerAdvice`, plus live execution against PostgreSQL 18.3 with `log_statement=all`).
- **Detail:**
  - All 3 operations in `corpus/pilot-operations.md` do execute as described against the live JVM + PostgreSQL 18.3:
    1. **JDBC write (`POST /petclinic/api/owners` as `admin`):** HTTP **201**, `Location: /petclinic/api/owners/11`, `owners` count 10 → 11. Runs `OwnerRestControllerV1.addOwner` (`@PreAuthorize("hasRole(@roles.OWNER_ADMIN)")`) → `ClinicServiceImpl.saveOwner` (`@Transactional`) → `JdbcOwnerRepositoryImpl.save` → `SimpleJdbcInsert.executeAndReturnKey`.
    2. **Rollback (`POST /petclinic/api/owners/1/pets/999999/visits` as `admin`):** HTTP **404** (`ProblemDetail` with `title: DataIntegrityViolationException`), `visits` count 4 → 4. PostgreSQL logs directly confirm: `BEGIN` → `pg_catalog` metadata lookup → `INSERT INTO visits (pet_id, visit_date, description) VALUES('999999', '2013-01-01', 'rabies shot') RETURNING "id"` → `ERROR: violates foreign key constraint "visits_pet_id_fkey"` → `ROLLBACK`.
    3. **Denied (`GET /petclinic/api/owners`, no `Authorization` header):** HTTP **401** empty body (authenticated `admin:admin` control returns HTTP **200**). Rejected by `BasicAuthenticationConfig.filterChain` (`anyRequest().authenticated()`).
  - **Two caveats (judgement grounded in measured behaviour):**
    1. Neither Op 1 nor Op 2 executes an explicit SQL string via `JdbcTemplate` / `NamedParameterJdbcTemplate` — both hit `SimpleJdbcInsert`, which queries `pg_catalog` to synthesize the `INSERT` dynamically. (`spring-petclinic-rest` *does* satisfy the service-level rule because its `UPDATE`, `DELETE`, and `SELECT` methods use explicit SQL in `NamedParameterJdbcTemplate`, so `PUT /petclinic/api/owners/{id}` would have exercised an explicit SQL write.)
    2. Because Op 2 has only a single write statement and PostgreSQL rejects that statement itself on a foreign-key constraint, a broken non-transactional implementation (omitting `BEGIN`/`ROLLBACK`) would also leave `visits` unchanged as seen from a second connection. The oracle can still detect missing `BEGIN`/`ROLLBACK` on the wire, but the "rollback as seen from a second connection" check in T10 is weaker than a multi-statement transaction where an earlier write succeeds before a later statement fails.

### F7 — Low: Documentation staleness and minor metadata gaps

- **Evidence:** Measured (file reads of `corpus/pilot-operations.md`, `corpus/considered.md`, `corpus/corpus.yaml`).
- **Detail:**
  - `corpus/pilot-operations.md` line 3 still states `"The corpus is not frozen."` after freeze commit `74a34a1`.
  - `corpus/considered.md` omits exact star counts and search/ranking provenance for most services (e.g., Boot 4 and Boot 2 candidates), making descending-star compliance impossible to audit from `considered.md` alone without querying GitHub.
  - `corpus/corpus.yaml` has empty `rev: ""` for excluded services `thingsboard` and `gravitee-api-management` (not cloned).
  - `corpus/corpus.yaml` declares `jdk: 8` for `newbee-mall` and `eladmin` (matching their POMs), while both recipes build and boot on Temurin 17 (disclosed in recipe notes).

---

## Judgement of the Fineract → `spring-petclinic-rest` Episode (J2, J16)

- **Facts (measured from `f378065`, `13141e0`, `1e8f71a`, `c8be71f`):**
  - `corpus/selection-rule.md` (committed at `f378065`, before any converter code existed) sets Eligibility #1 as *"a Spring Boot service that serves HTTP through Spring MVC (servlet)"* and defines a JDBC-write candidate as *"a single deployable MVC service with explicit SQL through Spring JDBC, at least one `@Transactional` (or `TransactionTemplate`) write, at least one access rule enforced by Spring Security, a REST/JSON interface, PostgreSQL as its database or a database choice that is configuration only, and at least 40 commits touching its main sources."*
  - At `13141e0` (09:54), the clerk named `apache/fineract` as pilot. The clerk's own `corpus/pilot-operations.md` documented that Fineract's REST API is **Jersey (JAX-RS `@Path`)**, and both the named T10 JDBC write (`DatatablesApiResource.createDatatableEntry`) and denied request (`ClientsApiResource`) were JAX-RS resources; the only production Spring MVC controller (`LoginController`) served a view and did not write.
  - At `1e8f71a` (10:22, J16), the architect (Claude Fable 5.2) quoted the two sentences of the pre-existing rule back to the clerk without naming any replacement or reading candidate code, asking the clerk to re-verify Fineract and every other candidate. At `c8be71f` (10:43), the clerk excluded Fineract under Eligibility #1 and replaced the pilot with `spring-petclinic-rest`.
- **Judgement:**
  1. **Was the challenge a fair reading of the pre-written rule?** **Yes.** Excluding a JAX-RS (Jersey) API under *"serves HTTP through Spring MVC"* and *"a single deployable MVC service ... a REST/JSON interface"* is a faithful reading of the pre-written rule — consistent with the clerk's own exclusion of `zipkin` for Armeria. Calling a Jersey `@Path` endpoint a Spring MVC pilot would have tested the wrong web framework entirely.
  2. **Did it still introduce a real maker-influence concern?** **Yes, modestly.** J16 candidly acknowledges that a maker challenging a hard pilot (Fineract, JDK 25, huge banking monolith) after pack construction had started is on the boundary of independence. Keeping the intervention strictly limited to quoting the pre-written rule without naming an alternative mitigated the taint, **but did not eliminate it**, because the clerk's replacement ended up being the smallest, cleanest, already-familiar PetClinic-family service.
  3. **Was `spring-petclinic-rest` what the rule yields?** **Only inside the clerk's under-searched pool — NOT under the full rule.** Within the clerk's 12 families, `petclinic` was the only remaining qualifying family. Under the full rule (which requires **≥ 3 JDBC-write families** ordered by `SHA-256(family)` ascending), dropping Fineract required replenishing the JDBC-write pool back to 3 families rather than collapsing to 1. For example, had `reitti` (`sha256("reitti") = 58389cff...`, 2,739 stars) and `alf.io` (`sha256("alf.io") = f28ddc6c...`, 1,635 stars) been included alongside `petclinic` (`c256e679...`, 647 stars), **`reitti` would have been the pilot** (lowest hash) and **`alf.io` would have been held out for T1** (`petclinic` is skipped for held-out).

---

## Pilot Verification (`spring-petclinic-rest`)

Point-by-point check of `spring-petclinic-rest` (`476026ae`) against `selection-rule.md`'s JDBC-write candidate definition (all **measured** from source and live PostgreSQL 18.3 run):

| Rule requirement | Measured status in `spring-petclinic-rest` |
| --- | --- |
| Single deployable Spring MVC service | **Pass.** `spring-boot-starter-webmvc`, 10 `@RestController`s, 88 main Java files (0 Kotlin). |
| Explicit SQL through Spring JDBC | **Pass at service level** (`NamedParameterJdbcTemplate` SQL in `JdbcOwnerRepositoryImpl` `UPDATE`/`DELETE`/`SELECT` and 7 other `Jdbc*` classes); **caveat:** T10 Op 1 & Op 2 hit `SimpleJdbcInsert` metadata-generated `INSERT`s rather than literal SQL strings. |
| ≥ 1 `@Transactional` (or `TransactionTemplate`) write | **Pass.** `ClinicServiceImpl.saveOwner` and `ClinicServiceImpl.saveVisit` carry `org.springframework.transaction.annotation.Transactional`; `BEGIN` and `ROLLBACK` verified in PostgreSQL wire logs. |
| ≥ 1 access rule enforced by Spring Security | **Pass.** `BasicAuthenticationConfig` (`@ConditionalOnProperty(name = "petclinic.security.enable", havingValue = "true")`, `@EnableMethodSecurity(prePostEnabled = true)`) enforces `anyRequest().authenticated()` + HTTP Basic + `@PreAuthorize("hasRole(@roles.OWNER_ADMIN)")`. Verified HTTP 401 unauthenticated vs 200/201 as `admin:admin`. |
| REST/JSON interface | **Pass.** OpenAPI-backed JSON REST endpoints under `/petclinic/api`. |
| PostgreSQL (or config-only DB choice) | **Pass.** `application-postgres.properties` selects PostgreSQL by profile/env (`--spring.profiles.active=postgres,jdbc`). Verified live against `postgres:18.3`. |
| ≥ 40 commits touching main sources | **Pass.** `git rev-list --count HEAD -- 'src/main/**/*.java'` = **279** (282 for `src/main/java`). |

---

## Candidates Found by Bounded GitHub Search

In ~15 minutes of `gh search code` + `gh api` + local shallow-clone source inspection (no personal names or emails in any query), **four** distinct open-source Java Spring Boot families satisfied every **source-level** requirement of `selection-rule.md`'s eligibility and JDBC-write candidate rules. (Note: **sourced/measured from code and GitHub API only** — none of these four was built or booted on PostgreSQL during this review, so build/boot verification remains the clerk's job if adopted.)

| Repository | Stars / Owner | Boot / Build | Main Java / Commits | Concrete MVC → Tx → Spring JDBC → Security → PostgreSQL chain (measured from source) | Family SHA-256 prefix |
| --- | --- | --- | --- | --- | --- |
| `dedicatedcode/reitti` | 2,739 (Org) | Boot 4.1.2 / Maven | 497 Java (0 kt) / 324 commits | `spring-boot-starter-webmvc`, `postgresql` + Flyway. `MetadataApiController.postMetadata` (`@RestController`, `@PostMapping("/api/v2/metadata/{type}/{id}")`, `@Transactional`) → `MetadataOverrideService.saveTripMetadata` → `MetadataOverrideJdbcService` (`JdbcTemplate` writes; 64 JDBC-write files total, e.g. `NoVisitZoneJdbcService` `@Transactional` `jdbcTemplate.update`). Guarded by `SecurityConfig.securityFilterChain` (`.anyRequest().hasAnyRole(ADMIN, USER)`). | `58389cff` (`reitti`) |
| `alfio-event/alf.io` | 1,635 (Org) | Boot 4.1.2 / Gradle | 683 Java (0 kt) / 2,292 commits | `spring-boot-starter-webmvc`, `postgresql` + Flyway. `SubscriptionApiV1Controller.create` (`@RestController`, `@PostMapping("/api/v1/admin/subscription/create")`, `@Transactional`) → `SubscriptionManager.createSubscriptionDescriptor` → `SubscriptionRepository` (`NamedParameterJdbcTemplate` explicit SQL; 20 JDBC-write repos). Guarded by `APITokenAuthWebSecurity` (`SecurityFilterChain`: `.requestMatchers("/api/v1/admin/**").hasRole(API_CLIENT)`). | `f28ddc6c` (`alf.io`) |
| `TulevaEE/onboarding-service` | 33 (Org) | Boot 4.2.0 / Gradle | 3,320 Java (0 kt) / 5,273 commits | Spring MVC (86 `@RestController`s), `postgresql`, 46 files with `JdbcClient`/`JdbcTemplate` writes, 140 `@Transactional`/`TransactionTemplate` files (e.g. `JournalEntryWriter`), `SecurityConfiguration` (`SecurityFilterChain` with authority matchers on `/v1/**`). | `a5e08842` (`onboarding-service`) |
| `categolj/blog-api` | 19 (Org) | Boot 3.5.3 / Maven | 69 Java (0 kt) / 229 commits | `spring-boot-starter-web` (`webflux` is `test`-scope only), `postgresql`. `EntryRestController.postEntryFromJson` (`@RestController`, `@PostMapping(path="/entries", consumes=APPLICATION_JSON_VALUE)`, `@Transactional`) → `EntryService.save` → `EntryMapper.save` (`@Transactional`, `jdbcClient.sql(...).paramSource(...).update()`). Guarded by `SecurityConfig.securityFilterChain` (`.requestMatchers(POST, "/entries/**").hasAuthority("entry:edit")`, HTTP Basic). | `f03e22a1` (`blog-api`) |

*(Also noted from the unattempted Boot 3 list: `648540858/wvp-GB28181-pro` at 7,472 stars, Boot 3.4.4, declares `spring-boot-starter-web`, `spring-boot-starter-jdbc`, `spring-boot-starter-security`, and `postgresql`; and `metersphere/metersphere` at 13,682 stars, Boot 3.5.16, includes Kafka — neither was attempted by the clerk.)*

---

## Consequences: What This Corpus Cannot Support (judgement)

1. **No held-out T1 experiment:** Because `corpus/sealed/` contains no JDBC-write candidate family and no T1 write operation, target T1 cannot be executed against this corpus as frozen.
2. **Weakened pilot independence and Boot-version mismatch:** The pilot defaulted to `petclinic` (`spring-petclinic-rest`, Boot 4.2.0 / Spring Security 7), which shares the domain model and family of classic `spring-petclinic` (already studied by makers). Furthermore, per `docs/roles.md`, `rt/security` currently refuses Boot 4 / Security 7, and T11's 20-commit replay spans a Boot 3.4 → Boot 4.2 major-version upgrade.
3. **Weak messaging and explicit-JDBC coverage in the T7 census:** Only 2 services have explicit JDBC (`spring-petclinic-rest`, `nacos`, one of which is held out, leaving only **1** non-held-out explicit-JDBC service for T7!), and effectively only **1** service (`mall-portal`) is both marked `messaging: true` and has application messaging operations (`piggymetrics` has none in app code; `novel`'s AMQP code is marked `false`). Coverage claims for JDBC or messaging from the T7 census cannot generalize from a sample size of 1.
4. **Heavy MyBatis / Chinese admin-panel skew:** Eight of the 14 services (`mall-admin`, `mall-portal`, `ruoyi`, `xxl-job`, `newbee-mall`, `jeecg`, `litemall`, `novel`) are MyBatis/MyBatis-Plus web apps, largely from one ecosystem; only 3 use JPA writes and only 2 use Spring JDBC.

---

## What Must Change Before T3 Can Be Marked Achieved

1. **Add at least two built-and-booted JDBC-write candidate families on PostgreSQL** (bringing the total to ≥ 3, e.g. from `dedicatedcode/reitti`, `alfio-event/alf.io`, `categolj/blog-api`, `TulevaEE/onboarding-service`, or equivalent candidates verified by the clerk), re-apply the SHA-256 family ordering to assign the pilot and the **held-out T1 family**, and seal the T1 write operation in `corpus/sealed/` (before makers read any newly held-out family). This also resolves the explicit-JDBC floor (≥ 3).
2. **Fix the factual feature errors and inconsistent messaging rule:** set `novel.features.security: true`; define `messaging` consistently based on application code (not transitive Spring Cloud Bus dependencies), update `piggymetrics` and `novel` accordingly, and ensure ≥ 3 services genuinely have messaging (e.g. by attempting `metersphere/metersphere` or another messaging service).
3. **Resolve the Boot 3 star-order skip:** either attempt `metersphere/metersphere`, `apache/shenyu`, and `648540858/wvp-GB28181-pro` (accepting or excluding with measured reasons) or record an explicit owner deviation accepting the skipped order.
4. **Clean up pilot artifacts for the chosen pilot:** replace non-behavioural replay commit #4 (`d6c1fb1f`) if `spring-petclinic-rest` remains pilot, record the jar-name / Boot-version change across the replay range, remove the stale `"The corpus is not frozen."` header in `corpus/pilot-operations.md`, and (if keeping `spring-petclinic-rest`) consider naming an explicit-SQL `NamedParameterJdbcTemplate` write and a multi-statement rollback operation (or explicitly documenting the single-statement `SimpleJdbcInsert` limit).
5. **Freeze in a new commit** stating the reason for every change to the frozen corpus (per `AGENTS.md` and `selection-rule.md`), and re-submit for independent review.
