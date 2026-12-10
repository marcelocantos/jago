# T3 Review — Round 2: Re-frozen Corpus of Open-Source Spring Boot Services

Reviewer: Gemini 4 Neon (independent reviewer). Clerk: Grok 4.7. Rule author / converter architect: Claude Fable 5.2. Date: 2026-12-10.
Subject: `corpus/` at re-freeze commit `1592750` (`corpus.yaml`, `selection-rule.md`, `DECISIONS.md`, `considered.md`, `pilot-operations.md`, `pilot-replay.yaml`, `corpus/sealed/`) plus `docs/judgement-calls.md` (J16, J18, J20), `docs/census/`, and `corpus/pilot/`.
Scripts and commands: [docs/reviews/T3-round2/README.md](T3-round2/README.md).

**Verdict: T3 CANNOT BE MARKED ACHIEVED.**

- Criterion 1 (corpus metadata, revisions, Boot majors, and feature booleans): **MET**
- Criterion 2 (selection rule written and applied before converter/pack work): **PARTLY MET**
- Criterion 3 (held-out split of whole service families): **PARTLY MET**
- Criterion 4 (every listed service builds and boots from its pinned revision on the reference machine, or excluded with reason): **PARTLY MET**

Evidence kinds are marked explicitly throughout: **measured** (run locally against git history, cloned source at pinned revisions, live JVM/Docker builds and boots, or `gh api`), **sourced** (read from repository documents or `bullseye.yaml`), or **judgement** (this reviewer's evaluation of rule compliance, fairness, or consequences). Held-out services (`alf.io`, `piggymetrics`, `xxl-job`, `kkfileview`) are never described beyond what `corpus/corpus.yaml` and `corpus/DECISIONS.md` already publish.

---

## 1. Status of Round 1 Findings (F1–F7)

| Round 1 Finding | Status | What was checked (measured / sourced) |
| --- | --- | --- |
| **F1 (Critical):** Only 1 JDBC-write family (< 3); no held-out T1 service | **Fixed** | Measured via `verify_mechanics.py`, source inspection of `reitti` and `alf.io`, and live PostgreSQL/PostGIS boots of both. The corpus now has 3 JDBC-write families (`reitti`, `petclinic`, `alf.io`), `reitti` is the pilot, and `alf.io` is held out in `corpus/sealed/alfio.yaml` with a verified T1 write behind a Spring Security access rule in one transaction. |
| **F2 (High):** `novel.features.security` factually wrong (`false`) | **Fixed** | Verified in `corpus/corpus.yaml`: `novel.features.security` is now `true`, matching its `SecurityFilterChain` measured in Round 1 and the code-based definition added to `corpus/DECISIONS.md`. |
| **F3 (High):** Inconsistent `messaging` on `piggymetrics` vs `novel`; messaging stratum missed (< 3) | **Fixed** | Verified in `corpus/DECISIONS.md` and `corpus/corpus.yaml`: `messaging` is now explicitly defined by application producers/consumers (`KafkaTemplate`, `@KafkaListener`, `AmqpTemplate`, `RabbitTemplate`, `@RabbitListener`, etc.). `piggymetrics` is now `false`, `novel` is `true`, and `metersphere` was added with verified `KafkaTemplate`/`@KafkaListener` code (6 files), giving 3 messaging services (`mall-portal`, `novel`, `metersphere`). Caveat: `novel`'s verified boot still passes `--spring.amqp.enabled=false` (disclosed in `DECISIONS.md` and `corpus.yaml`). |
| **F4 (High):** Boot 3 descending-star order violated (`metersphere`, `shenyu`, `wvp-gb28181-pro` skipped) | **Fixed** | Measured via `audit_features.py` and `verify_shenyu_wvp.sh`. All three higher-star Boot 3 repos (`metersphere` 13,682, `shenyu` 8,963, `wvp-gb28181-pro` 7,472) were built, booted, and added; `novel` (5,881) stays as the 3rd messaging service; 5th Boot 2 service `newbee-mall` (11,654) was removed so total services stay at 18 while Boot 2 retains its 4 highest-star services. |
| **F5 (Medium):** `pilot-replay.yaml` kept a non-behavioural commit and crossed Boot 3→4 without a recipe change | **Partly fixed** | Measured via `audit_reitti.py`, `audit_reitti_replay.py`, and `verify_reitti.sh`. The old `spring-petclinic-rest` replay was withdrawn. For `reitti`, all 20 kept commits touch `src/main/java`, all 7 sampled kept commits are genuine behavioural changes, the Boot 4.1.1→4.1.2 bump (`99a836c78f`) is recorded, and the oldest commit (`bf099665`) builds cleanly. **However**, three new defects were introduced: `walk:` falsely claims `--first-parent` (0 of 20 are first-parent), 5 of 19 consecutive commit pairs are non-ancestors across merged PR branches, and individual `skips:` entries were dropped in favour of aggregate counts (see Finding R2-F3). |
| **F6 (Medium):** Pilot T10 relied on `SimpleJdbcInsert` and a single-statement rollback | **Fixed** | Measured from `reitti` source and live PostGIS execution (`verify_reitti.sh`). Op 1 executes an explicit SQL `INSERT INTO users ... RETURNING id` via `JdbcTemplate`, and Op 2 executes `@Transactional` `UserService.deleteUser`, which issues earlier `DELETE`s (including `user_settings`) before failing on `location_metadata_user_id_fkey` and rolling back those earlier deletes. (New practical caveats for T10 are noted in Section 3 and Section 6.) |
| **F7 (Low):** Documentation staleness and minor metadata gaps | **Partly fixed** | Fixed: `"The corpus is not frozen."` is gone from `corpus/pilot-operations.md`; exact star counts and search provenance are now recorded in `corpus/considered.md`; `thingsboard` and `gravitee-api-management` now have 40-char `rev` pins. Remaining/new: `corpus/pilot/` still contains the first freeze's `spring-petclinic-rest` oracle suite (`suite.yaml`, `schema.sql`, `data.sql`, `reference/`); `metersphere`'s `source_roots` lists only 3 of its 12 backend Java modules; `eladmin`'s `jdk: 8` vs Temurin 17 boot remains disclosed. |

---

## 2. Mechanical Re-derivation and Rule Questions

### 2.1 Mechanical Re-derivation (`verify_mechanics.py`, measured)

- **Counts and caps:** 18 listed services (within 14–18), 5 excluded entries (all with 40-char `rev` and `reason`), 0 schema errors. Family caps respected: `mall` (2), `petclinic` (2), and 14 single-service families (1 each) = 16 families.
- **Boot major strata:** Boot 2 = 4 (`piggymetrics`, `ruoyi`, `litemall`, `eladmin`, ≥ 4); Boot 3 = 7 (`mall-admin`, `mall-portal`, `kkfileview`, `novel`, `metersphere`, `shenyu`, `wvp-gb28181-pro`, ≥ 4); Boot 4 = 7 (`spring-petclinic-rest`, `spring-petclinic`, `xxl-job`, `nacos`, `jeecg`, `reitti`, `alf.io`, ≥ 3).
- **Declared feature strata (all ≥ 3):** `mvc` = 18 (14 non-held-out), `jdbc` = 4 (`spring-petclinic-rest`, `nacos`, `reitti`, `alf.io`; 3 non-held-out), `jpa_writes` = 3 (`spring-petclinic-rest`, `spring-petclinic`, `eladmin`; 3 non-held-out), `security` = 11 (9 non-held-out), `messaging` = 3 (`mall-portal`, `novel`, `metersphere`; 3 non-held-out). `spring-projects/spring-petclinic` is included.
- **JDBC-write family SHA-256 order (lower-case UTF-8, ascending):**
  1. `58389cffccfc6506` `reitti` → **pilot** (not held out).
  2. `c256e6792411d5e8` `petclinic` → skipped for hold-out ("PetClinic's family is never held out").
  3. `f28ddc6cf3a34175` `alf.io` → **held out (T1 service)**.
  - Matches `corpus.yaml` and `corpus/DECISIONS.md`.
- **Every-third held-out split — TWO DEFECTS FOUND (measured):**
  `corpus/selection-rule.md` states:
  > Order those [JDBC-write] families by the SHA-256 of the family name (lower-case, UTF-8), ascending:
  > - the first is the **pilot family** and is not held out;
  > - the second is **held out** and supplies the service for 🎯T1;
  > - the rest follow the general rule below.
  >
  > Every other family is ordered by the same hash; every third family in that order (the 3rd, 6th, ...) is held out. Whole families are held out, never single services. PetClinic's family is never held out (makers have already seen it); skip it when counting.

  Comparing the literal rule against the clerk's table in `corpus/DECISIONS.md` and `corpus/corpus.yaml`:

| SHA-256 prefix | Family | Literal rule pos (excl. `reitti`, `alf.io`, `petclinic`) | Literal held out | Clerk table pos (excl. `petclinic` only) | Clerk table mult-of-3 | Actual `corpus.yaml` `held_out` |
| --- | --- | --- | --- | --- | --- | --- |
| `026c87e02f918672` | `shenyu` | 1 | no | 1 | no | no |
| `029d33cff2131472` | `mall` | 2 | no | 2 | no | no |
| `2a9d88b72c293dbe` | `piggymetrics` | **3** | **yes** | **3** | **yes** | **yes** |
| `2c8cb50df2dfc312` | `metersphere` | 4 | no | 4 | no | no |
| `30d4d3592e4d0130` | `ruoyi` | 5 | no | 5 | no | no |
| `31fed86e18bc021e` | `xxl-job` | **6** | **yes** | **6** | **yes** | **yes** |
| `498babf676bdf686` | `wvp-gb28181-pro` | 7 | no | 7 | no | no |
| `569bf0af7a7562f3` | `nacos` | 8 | no | 8 | no | no |
| `58389cffccfc6506` | `reitti` | *(pilot — excluded)* | no | **9** | **yes (pilot skipped)** | no |
| `bf129c093fe7db24` | `jeecg` | **9** | **yes** | 10 | no | no *(differs from literal)* |
| `c256e6792411d5e8` | `petclinic` | *(skipped)* | no | *(skipped)* | no | no |
| `d4779aa845c09e59` | `litemall` | 10 | no | 11 | no | no |
| `df4354a11ce5587b` | `kkfileview` | 11 | no | **12** | **yes** | **yes** *(differs from literal)* |
| `f2110e6cf92b93ae` | `novel` | **12** | **yes** | 13 | no | no *(differs from literal)* |
| `f28ddc6cf3a34175` | `alf.io` | *(T1 — excluded)* | **yes (T1)** | 14 | no | **yes (T1)** |
| `f35bc3d31374d991` | `eladmin` | 13 | no | **15** | **yes (MISSED!)** | **no** *(differs from clerk's own table!)* |

  1. **Non-literal reading of "Every other family" (judgement):** Because the third bullet says *"- the rest follow the general rule below"* and the next paragraph says *"Every other family is ordered by the same hash"*, the plain reading excludes the already-assigned 1st (pilot = `reitti`) and 2nd (T1 = `alf.io`) JDBC-write families from the every-third count. Under that reading, the 13 remaining non-petclinic families hold out **#3 `piggymetrics`, #6 `xxl-job`, #9 `jeecg`, #12 `novel`** plus T1 **`alf.io`** (5 families held out; `kkfileview` at #11 is not held out).
  2. **Arithmetic error even on the clerk's own table (measured):** Even granting the clerk's non-literal choice to keep `reitti` (#9) and `alf.io` (#14) inside the 1–15 table, **15 is a multiple of 3**, so `#15 eladmin` (`f35bc3d31374d991`) should have been held out. `corpus/DECISIONS.md` writes *"Hold out every third: the 3rd, the 6th, and the 12th"* and leaves `#15 eladmin` as `no` with zero mention. Consequently, `corpus.yaml` matches **neither** the literal rule **nor** the clerk's own stated table rule.

### 2.2 Rule Question 1: Leaving Out `TulevaEE/onboarding-service` and `categolj/blog-api` (judgement)

- **Fact (measured):** If `onboarding-service` (33 stars, hash `a5e08842cbd4666b`) and `blog-api` (19 stars, hash `f03e22a1c5fc31cb`) had been included alongside `reitti` (2,740 stars, `58389cff`), `alf.io` (1,635 stars, `f28ddc6c`), and `petclinic` (647 stars, `c256e679`), the SHA-256 order of JDBC-write families would have been `reitti` (pilot), `onboarding-service` (T1 holdout), `petclinic`, `blog-api`, `alf.io`.
- **Reading of `selection-rule.md`:** The rule specifies a total corpus size of **14 to 18 services**, requires **at least 3** JDBC-write families, and directs: *"Within a stratum take candidates in descending order of stars and accept the first that are eligible, build and boot."*
- **Judgement:** **The clerk's reading is defensible and what the rule yields.** "At least 3" is a stratum floor, and "within a stratum take candidates in descending order of stars" stops once the stratum floor is satisfied by the highest-star qualifying candidates — here `reitti` (2,740), `alf.io` (1,635), and `spring-petclinic-rest` (647) — just as Boot 2 stops at its 4 highest-star services. Moreover, adding the 3 higher-star Boot 3 services and 2 new JDBC-write services already hit the hard 18-service cap (forcing `newbee-mall` to be removed). Including a 4th JDBC-write family at 33 stars would have either breached the 18-service cap or evicted a far higher-star service without any rule requiring > 3 JDBC-write families. Stopping at three did change which family landed in the T1 slot, which is why the clerk's explicit disclosure in `corpus/DECISIONS.md` was necessary and appropriate.

---

## 3. Pilot Verification (`dedicatedcode/reitti`)

### 3.1 Point-by-Point Check Against the JDBC-Write Candidate Definition (measured from pinned source `c34a69913b2e7567ae0e74980b986c40a59503a1`)

| Rule requirement | Measured status in `reitti` |
| --- | --- |
| Single deployable Spring MVC service | **Pass.** Single Maven module (`target/reitti-app.jar`), `spring-boot-starter-webmvc`, Boot parent `4.1.2`, JDK 25, 494 main Java files (0 Kotlin), 64 controllers (26 `@RestController`, 38 `@Controller`). |
| Explicit SQL through Spring JDBC | **Pass.** `JdbcTemplate` in 72 main Java files (`UserJdbcService`, `UserSettingsJdbcService`, `MetadataOverrideJdbcService`, etc.). |
| ≥ 1 `@Transactional` (or `TransactionTemplate`) write | **Pass.** 45 files use `@Transactional` / `TransactionTemplate`, including `UserJdbcService` (class-level `@Transactional`), `UserService.deleteUser` (`@Transactional`), and `MetadataApiController.postMetadata` / `MetadataOverrideService.saveTripMetadata` (`@Transactional`). |
| ≥ 1 access rule enforced by Spring Security | **Pass.** `SecurityConfig.securityFilterChain` (`@EnableWebSecurity`) requires `hasAnyRole(ADMIN, USER)` on `/settings/**` and `.anyRequest()`, `hasAnyRole(MAP_HISTORY_ROLES)` on `GET /api/v1/visits/**`, and `hasRole(ADMIN)` on admin settings paths. |
| REST/JSON interface | **Pass.** 26 `@RestController`s under `/api/**`, including `MetadataApiController.postMetadata` (`POST /api/v2/metadata/{type}/{id}`). |
| PostgreSQL (or config-only DB choice) | **Pass.** PostgreSQL (`postgresql` + Flyway; PostGIS + `btree_gist` extensions required at boot). Verified live on `imresamu/postgis:17-3.5-alpine`. |
| ≥ 40 commits touching main sources | **Pass.** `git rev-list --count HEAD -- src/main/java` = **324**. |

### 3.2 Rule Question 2: REST/JSON Clause vs HTML Form POST (judgement + measured)

- **Reading of `selection-rule.md` (judgement):** The rule defines a JDBC-write candidate as *"a single deployable MVC service with explicit SQL through Spring JDBC, at least one `@Transactional` (or `TransactionTemplate`) write, at least one access rule enforced by Spring Security, a REST/JSON interface, PostgreSQL ... and at least 40 commits"*. Those clauses describe properties of the **service**, not a single handler; the text never states that the T10 write handler itself must return JSON. So the clerk's textual reading is defensible.
- **Crucial measured fact:** `reitti`'s eligibility does **not** even depend on that relaxed reading. Measured directly in source, `MetadataApiController.postMetadata` (`@RestController`, `@PostMapping("/api/v2/metadata/{type}/{id}")`, `@Transactional`) calls `MetadataOverrideService.saveTripMetadata` / `saveVisitMetadata` (`@Transactional`, `JdbcTemplate` writes), returns JSON (`MemoryMetadata`), is guarded by `.anyRequest().hasAnyRole(ADMIN, USER)`, and can be called statelessly with `X-API-Token` or `Authorization: Bearer <token>` (`TokenAuthenticationFilter`), which `SecurityConfig.tokenAuthenticatedRequest()` explicitly exempts from CSRF (lines 108–127, 199).
- **Consequence (judgement):** Choosing the HTML form POST handlers (`POST /settings/users`, `POST /settings/users/{id}/delete`) in `corpus/pilot-operations.md` was therefore a clerk choice rather than forced by `reitti`, and it pulls form login, Tomcat sessions, CSRF cookie rotation, and Thymeleaf HTML fragment rendering into T10.

### 3.3 Verification of `corpus/pilot-operations.md` (measured from source and live run)

All three operations were verified against source (`UserSettingsController.java`, `UserService.java`, `UserJdbcService.java`, `SecurityConfig.java`, `SetupFilter.java`, `V99__add_metadata_tables.sql`) and executed live (`verify_reitti.sh`):

1. **Op 1 (`POST /settings/users`, JDBC write):** Source matches `pilot-operations.md`: `UserSettingsController.createUser` checks `ADMIN == currentUser.getRole()`, calls `UserService.createNewUser` (14-arg password overload), which calls `UserJdbcService.createUser` (class-level `@Transactional`, explicit SQL `INSERT INTO users (username, password, display_name, role, user_type, profile_url, external_id, version) VALUES (?, ?, ?, ?, ?, ?, ?, 1) RETURNING id`). Live run returned **HTTP 200** containing `"User created successfully"`; `users` held `admin` and `pilotuser` (id=2), `user_settings` held 1 row for id=2.
   - **Two source details for T10/oracle (measured):** (a) Unlike the 4-arg OIDC overload at `UserService.java:99`, the 14-arg password overload at `UserService.java:151` is **not** annotated `@Transactional` — only `UserJdbcService.createUser` inside it is `@Transactional`, while `setDefaultMapStyle`, `saveDefaultVisitDetectionParameters`, `saveDefaultTransportationModeDetectionParameters`, `createDefaultDeviceForUser`, and `userSettingsJdbcService.save` run outside that transaction. (b) Because `homeLatitude`/`homeLongitude` are omitted in the form fields listed in `pilot-operations.md`, `UserService.addRandomHomeLocation` (line 205) runs `SELECT latitude, longitude FROM random_cities ORDER BY random() LIMIT 1`, introducing SQL non-determinism alongside token generation and `Instant.now()`.
2. **Op 2 (`POST /settings/users/{id}/delete`, multi-statement rollback):** `UserService.deleteUser` (`@Transactional`, `UserService.java:232`) deletes child rows including `userSettingsJdbcService.deleteFor(user)` before calling `userJdbcService.deleteUser(user.getId())`. `location_metadata.user_id` references `users(id)` without `ON DELETE CASCADE` (`V99__add_metadata_tables.sql:4`) and is not deleted by `deleteUser`. After inserting a blocking `location_metadata` row for user id=2, live `POST /settings/users/2/delete` returned **HTTP 200** with the alert containing `location_metadata_user_id_fkey`, and database verification confirmed `users=1, user_settings=1, location_metadata=1` — proving rollback undid the earlier `user_settings` delete.
3. **Op 3 (`GET /api/v1/visits` unauthenticated, denied):** After `POST /setup` sets the admin password (clearing `SetupFilter`), unauthenticated `GET /api/v1/visits` returned **HTTP 401** (`{"success":false,"error":"Authentication required.","status":401}`), matching `SecurityConfig.java:155`.

### 3.4 Audit of `corpus/pilot-replay.yaml` (`audit_reitti.py`, `audit_reitti_replay.py`, `verify_reitti.sh`, measured)

- **Walk verification:** Walking default `git log` from `c34a69913b` down to oldest kept commit `bf09966523` yields **113 commits = 67 merges + 46 non-merges = 20 kept + 26 skipped non-merges**, matching the aggregate counts in `walk:` (`67 merges`, `3 + 3 + 20 = 26` skipped non-merges). All 20 kept commits touch `src/main/java`; 0 of the 26 skipped non-merges touch `src/main/java`.
- **Sample of 7 kept commits audited by diff:**
  - `#1 bf099665` (`feature`): Immich pagination changes in `ImmichPhotoApiController.java` + `ImmichIntegrationService.java` — valid.
  - `#4 0491bf32` & `#5 9b36c80b` (`feature`, same subject `feature(#1401)...`): two distinct sequential commits (`#5`'s parent is `#4`) modifying 16 and 4 main Java files respectively — valid.
  - `#8 53d88b11` (`chore(#1409)...`, labelled `feature`): removes segmented API responses across 12 main Java files (`LocationDataApiController`, `MemoryController`, etc.) — genuinely behavioural, defensible as `feature`.
  - `#16 2794b5bb` & `#17 7d614d17` (`bug-fix`, same subject `bugfix(#1452)...`): two distinct commits in `GeocodeService.java` and `GeocodeJsonResultHandler.java` — valid.
  - `#20 3754083e` (`feature`, `"removed the recalc for user method"`): removes `POST /settings/manage-data/recalculate-user` from `ManageDataController.java` — genuine behavioural change, valid.
- **Sample of 5 skipped commits audited by diffstat:**
  - `b57d623a`: `ManageDataRecalculateUserTest.java` only (tests-only) — valid skip.
  - `ef120f8d`, `2ba1cbe7`, `df8fc0dd`: Weblate `messages_*.properties` only (no main Java) — valid skips.
  - `e3648948`: `src/main/resources/static/css/main.css` only (no main Java) — valid skip.
  - Also verified `99a836c78f`: `pom.xml` only (Boot 4.1.1 → 4.1.2 bump) — valid skip, properly recorded in `recipe_changes`.
- **Oldest commit build:** Checked out `bf099665231abd1806100309ef46cf501b476fb0` (Boot parent `4.1.1`) in a fresh clone (real `.git` directory) and built via `eclipse-temurin:25-jdk` + supplied Maven 3.9.11: **BUILD SUCCESS** in 17.7 s (`target/reitti-app.jar`, 170 MB).
- **Three defects found in `pilot-replay.yaml` (measured):**
  1. **False `--first-parent` claim:** `pilot-replay.yaml` (`walk:`) and `DECISIONS.md` state *"walk first-parent from the pin, skip merges"*. In fact, `git rev-list --first-parent --no-merges bf099665^..c34a6991` contains **0 commits** (all 31 first-parent commits are merge commits); all 20 kept commits come from merged PR branches via default `git log --no-merges`.
  2. **Non-linear branch-hopping replay sequence:** Because commits come from parallel PR branches ordered by commit timestamp, **5 of the 19 consecutive pairs** (`#1→#2`, `#10→#11`, `#11→#12`, `#13→#14`, `#18→#19`) are **not ancestor→descendant**. Replaying them in order for T11 will step sideways onto branches that lack features introduced in earlier steps.
  3. **Missing per-commit skip list:** `selection-rule.md` requires *"noting each skip"*. Unlike Round 1's `pilot-replay.yaml`, Round 2 gives only aggregate counts and lists none of the 26 skipped non-merge SHAs.

---

## 4. Held-Out Side, Leakage Audit, and `piggymetrics` / `xxl-job` Exposure

- **`alf.io` (held-out T1 service, measured):** Verified from pinned source (`d1d0c802218fd16434bab02ce644a0c2d9c88a5f`), `gh api` commit count (2,292 commits touching `src/main/java`), and `corpus/sealed/alfio.yaml`. `alf.io` satisfies every clause of the JDBC-write candidate definition (single deployable Java Spring MVC service, Boot `4.1.2`, JDK 25, Gradle, 0 Kotlin files, explicit Spring JDBC SQL, `@Transactional` writes, Spring Security access rules, REST/JSON interface, PostgreSQL, ≥ 40 commits). `corpus/sealed/alfio.yaml` names a real T1 write operation behind a Spring Security access rule in a single transaction, and live execution confirmed unauthenticated denial (**HTTP 403**). No code details beyond `corpus.yaml` are disclosed here.
- **Repository leakage check (measured):**
  - `git grep -n -iE 'piggymetrics|xxl-job|xxl_job|kkfileview|alf\.io|alfio|reitti|metersphere|shenyu|wvp-gb28181|corpus/sealed' -- cmd/ internal/ packs/ rt/ oracle/` returned **0 matches**.
  - Outside `corpus/`, `docs/reviews/`, and `docs/judgement-calls.md`, `git grep` for held-out service names matched only `docs/roles.md` (status summary mentioning `alf.io` by name only).
  - Current `docs/census/services/` contains no files for `alf.io`, `kkfileview`, `piggymetrics`, or `xxl-job`, and `docs/census/report.md` states `"Held out and not read: alf.io, kkfileview, piggymetrics, xxl-job."`
  - `$(scratch-root)/jago-census/` contains no checkouts or logs for `piggymetrics`, `xxl-job`, `kkfileview`, or `alf.io`.
- **History and impact of `piggymetrics` and `xxl-job` (measured + judgement):**
  - `git log` confirms `docs/census/services/piggymetrics.json` (459 lines) and `docs/census/services/xxl-job.json` (5,008 lines) were committed at `885adf5` (11:24, under the first freeze when neither was held out) and deleted at `f6dd3de` (12:36, 72 minutes later, immediately after the re-freeze). `git log -S` outside `corpus/` and `docs/reviews/` shows no other commit ever touched either name.
  - **Does this matter? (judgement):** For **T1** (held-out write operation), **no** — `alf.io` is the T1 service and has zero exposure in git history, scratch, or maker context. For **T7 / general held-out evaluation**, the practical impact is minimal given J20's record that makers never read the two JSON files beyond filenames and the files + checkouts were promptly removed; strictly speaking, the two census JSON blobs remain reachable in git history at `885adf5`, which is an unavoidable consequence of re-freezing after a census run started. By contrast, if the every-third split bug (Section 2.1) were corrected by moving `jeecg`, `novel`, or `eladmin` into `held_out`, those three have *also* already been measured by the census tool (`docs/census/services/{jeecg,novel,eladmin}.json`).

---

## 5. Recipe Re-runs and Feature Boolean Audit

### 5.1 Verbatim Recipe Failures on the Reference Machine (`check_verbatim_builds.sh`, measured)

On the reference machine (macOS arm64, host Temurin JDK 21, Docker 29.8.2, **no `mvn` on host `PATH`**, **no host JDK 25**), running the verbatim `build` commands from `corpus/corpus.yaml` with only a fresh empty `$JAGO_CACHE` produced:

| Service | Verbatim build result (measured) | Exact recipe / metadata defect |
| --- | --- | --- |
| `reitti` (pilot) | **FAIL — exit 127** (`/__cacert_entrypoint.sh: line 123: /opt/maven/bin/mvn: No such file or directory`) | Build mounts `$JAGO_CACHE/maven` into `eclipse-temurin:25-jdk` and assumes Maven 3.9.11 was pre-unpacked there (mentioned only in a comment). Boot requires an unstated `$JAVA25` binary (host has JDK 21/24, not 25). |
| `metersphere` | **FAIL — exit 127** (`mvn: command not found`) | Calls bare `mvn` on host despite `mvn` not being installed (repo ships `./mvnw`, and `maven:3.9.9-eclipse-temurin-21` is cached). Boot also references three uncreated files in `$JAGO_CACHE` (`metersphere-logback.xml`, `jmeter-home`, `metersphere-redisson.yml`), with `metersphere-redisson.yml` and `metersphere-logback.xml` contents unspecified. |
| `shenyu` | **FAIL — exit 127** (`mvn: command not found`) | Calls bare `mvn` on host despite `mvn` not being installed (repo ships `./mvnw`, and Docker `maven:3.9.9-eclipse-temurin-21` is cached). |
| `wvp-gb28181-pro` | **FAIL — exit 127** (`mvn: command not found`) | Calls bare `mvn` on host. In addition, `recipe.jar` is the literal placeholder `target/wvp-pro-3.0.0-TIMESTAMP.jar`, which matches **no file** on disk (`target/wvp-pro-3.0.0-12100354.jar` was built). |
| `nacos` | *(not re-built; audited from `corpus.yaml` & `e046d56`)* | `recipe.jar` names `distribution/target/nacos-server-3.3.1.tar.gz` (a distribution archive, not a runnable jar as `corpus/README.md` requires). |
| `alf.io` (sealed) | *(guarded by `test -n "$JAVA25_HOME"`)* | Fails fast with explicit guard rather than silent exit 127, though `$JAVA25_HOME` must still be provisioned outside the host's installed JDKs. |

**Judgement on Criterion 4:** A recipe that fails with exit 127 on the reference machine because it invokes an unstated/uninstalled tool (`mvn`, pre-unpacked `$JAGO_CACHE/maven`, unstated `$JAVA25`, uncreated `$JAGO_CACHE/metersphere-*.yml`), or whose `jar` field names a non-existent placeholder (`TIMESTAMP.jar`) or a tarball instead of a jar, **does not fully meet Criterion 4** (nor `corpus/selection-rule.md`'s *"a recipe sufficient to build and boot it"*). This defect immediately broke the automated census runner (forcing workaround commit `e046d56`).

### 5.2 Re-runs With Maven 3.9.11 and Temurin 25.0.5.1 Supplied Under Scratch (measured)

Once Maven 3.9.11 and Temurin 25.0.5.1 were downloaded into `$(scratch-root)/jago-review-t3r2-tools/` and supplied to the recipes (fresh clones at pinned revisions, private caches, Docker containers labelled `jago-review-t3=1`, all cleaned up afterwards), **all 4 tested services built and booted cleanly**:

| Service | Role / Boot | Build result (measured) | Dependencies started | Boot & ready result (measured) |
| --- | --- | --- | --- | --- |
| `reitti` | Pilot / Boot 4.1.2 | Docker `eclipse-temurin:25-jdk` + supplied `$JAGO_CACHE/maven` — **BUILD SUCCESS** (35 s cold, 172 MB `target/reitti-app.jar`). Oldest replay commit `bf099665` (Boot 4.1.1) also built (**BUILD SUCCESS**, 17.7 s, 170 MB). | `imresamu/postgis:17-3.5-alpine` (`postgis`, `btree_gist`), `redis:7-alpine` | Temurin 25 boot; `GET /actuator/health` **HTTP 200** `UP` in 8 s. All 3 T10 ops verified live (Op 1 HTTP 200 + DB rows; Op 2 HTTP 200 + FK rollback verified; Op 3 HTTP 401). |
| `alf.io` | Held-out T1 / Boot 4.1.2 | Sealed recipe `./gradlew --no-daemon bootJar` + Temurin 25 + private Gradle cache — **BUILD SUCCESSFUL** (135 s, 90 MB boot jar). | `postgres:17-alpine` | Temurin 25 boot; sealed ready check **HTTP 200** in 6 s; unauthenticated request to sealed T1 endpoint **HTTP 403**. |
| `shenyu` | Added Boot 3 (`3.5.16`) | Supplied `mvn` + host JDK 21 (`-pl shenyu-admin -am install`, then `package spring-boot:repackage`) — **BUILD SUCCESS** (114 s, 155 MB `shenyu-admin/target/shenyu-admin.jar`). | none (H2) | Host JDK 21 boot with `--shenyu.jwt.secretKey`; `GET /actuator/health` **HTTP 200** `{"status":"UP"}` in 9 s. |
| `wvp-gb28181-pro` | Added Boot 3 (`3.4.4`) | Supplied `mvn` + host JDK 21 (`mvn -B -DskipTests package`) — **BUILD SUCCESS** (577 s, 120 MB `target/wvp-pro-3.0.0-12100354.jar`; literal `TIMESTAMP.jar` **absent**). | `redis:7-alpine` | Host JDK 21 boot via glob `target/wvp-pro-3.0.0-*.jar` + `--spring.config.additional-location=file:src/main/resources/`; `POST /api/user/login` `{}` **HTTP 400** in 5 s. |

### 5.3 Feature Boolean Audit Against `corpus/DECISIONS.md` Definitions (measured via `audit_features.py` + Round 1 data)

| Service | Boot | Kotlin | `mvc` | `jdbc` | `jpa_writes` | `security` | `messaging` | Match? |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `reitti` | 4.1.2 (`4`) | 0 | `true` (64) | `true` (72) | `false` (0) | `true` (1) | `false` (0) | **Yes** |
| `metersphere` | 3.5.16 (`3`) | 0 | `true` (114) | `false` (0) | `false` (0) | `false` (0; Shiro 113) | `true` (6 Kafka) | **Yes** |
| `shenyu` (`shenyu-admin`) | 3.5.16 (`3`) | 0 | `true` (45) | `false` (0) | `false` (0) | `false` (0; Shiro 37) | `false` (0) | **Yes** |
| `wvp-gb28181-pro` | 3.4.4 (`3`) | 0 | `true` (40) | `false` (0) | `false` (0) | `true` (1) | `false` (0) | **Yes** |
| `alf.io` (held out) | 4.1.2 (`4`) | 0 | `true` | `true` | `false` | `true` | `false` | **Yes** |
| `novel` | 3.3.0 (`3`) | 0 | `true` | `false` | `false` | `true` (fixed) | `true` (fixed; AMQP off in boot) | **Yes** |
| `piggymetrics` (held out) | 2.0.3 (`2`) | 0 | `true` | `false` | `false` | `true` | `false` (fixed; no app producer/consumer) | **Yes** |

---

## 6. Findings Summary (by Severity)

### R2-F1 — High: Every-third held-out split misapplied in two ways (misses `#15 eladmin` even on clerk's own table)
- **Evidence:** Measured (`verify_mechanics.py`) and sourced (`corpus/selection-rule.md`, `corpus/DECISIONS.md`, `corpus/corpus.yaml`).
- **Detail:** Putting `reitti` (pilot) and `alf.io` (T1) into the general every-third list contradicts `selection-rule.md` (*"- the rest follow the general rule below. Every other family is ordered by the same hash..."*), which would hold out `piggymetrics` (#3), `xxl-job` (#6), `jeecg` (#9), `novel` (#12), plus `alf.io` (T1). Worse, even inside the clerk's own 1–15 table, **#15 `eladmin`** is a multiple of 3 and was silently left `held_out: false`. Thus `corpus.yaml` matches neither reading.
- **Criteria affected:** Criterion 2, Criterion 3.

### R2-F2 — High: Four re-freeze recipes fail as written on the reference machine, plus broken `jar` and boot file references
- **Evidence:** Measured (`check_verbatim_builds.sh`, `verify_shenyu_wvp.sh`, `corpus/corpus.yaml`).
- **Detail:** `reitti` (pilot), `metersphere`, `shenyu`, and `wvp-gb28181-pro` all exit 127 when run verbatim with only `$JAGO_CACHE` on the reference machine (no host `mvn`; `reitti` assumes Maven pre-unpacked at `$JAGO_CACHE/maven` and `$JAVA25` on host). `wvp-gb28181-pro`'s `jar` (`target/wvp-pro-3.0.0-TIMESTAMP.jar`) matches no file on disk; `metersphere`'s boot references three uncreated/unspecified files in `$JAGO_CACHE`; `nacos`'s `jar` names a `.tar.gz` distribution tarball.
- **Criteria affected:** Criterion 4.

### R2-F3 — Medium: `corpus/pilot-replay.yaml` misstates its walk, hops sideways across merged PR branches, and omits individual skips
- **Evidence:** Measured (`audit_reitti.py`, `audit_reitti_replay.py`).
- **Detail:** Claims a `--first-parent` walk when 0 of 20 commits are first-parent; 5 of 19 consecutive pairs (`#1→#2`, `#10→#11`, `#11→#12`, `#13→#14`, `#18→#19`) are non-ancestors; individual skipped commit SHAs ("noting each skip") are omitted.
- **Criteria affected:** Criterion 2.

### R2-F4 — Low: Stale `corpus/pilot/` directory and incomplete `metersphere` `source_roots`
- **Evidence:** Measured (`ls corpus/pilot/`, `audit_features.py`, `corpus/corpus.yaml`).
- **Detail:** `corpus/pilot/` still holds `spring-petclinic-rest`'s oracle suite and reference recording (`98d3f70`), creating a naming mismatch now that `reitti` is the pilot. `metersphere`'s `source_roots` lists 3 of 12 backend Java modules (`backend/framework/*` and 5 other `backend/services/*` modules are omitted).

---

## 7. Consequences: What the Corpus Now Supports and What It Still Cannot (judgement)

### What the corpus now supports
1. **End-to-end T1 experiment:** `alf.io` is a genuine, unseen, held-out Boot 4 / PostgreSQL / Spring MVC / Spring JDBC / Spring Security service with a verified transactional write sealed in `corpus/sealed/alfio.yaml`.
2. **All numeric stratification floors met:** 18 services across Boot 2 (4), Boot 3 (7), Boot 4 (7), explicit JDBC (4; 3 non-held-out), JPA writes (3), Spring Security (11), and application messaging (3), with consistent code-based feature booleans.
3. **Unseen pilot with real explicit SQL and true multi-statement rollback:** `reitti` was unseen by makers before the re-freeze, uses literal `JdbcTemplate` SQL, and its rollback operation (`UserService.deleteUser`) actually rolls back an earlier `DELETE` on a later FK failure.

### What the corpus still cannot cleanly support (things later targets must know)
1. **Severe T10/T8/pack friction on `reitti` (pilot):**
   - `reitti` runs on **Spring Boot 4.1.2 / Spring Security 7.x** and **JDK 25** (class-file version 69; host is JDK 21) and requires **PostGIS** (`postgis` + `btree_gist`) and **Redis**. (Per J20, `rt/security` currently refuses Security 7.1.)
   - Because `corpus/pilot-operations.md` chose HTML form POST handlers (`POST /settings/users`, `POST /settings/users/{id}/delete`) rather than a token-authenticated REST/JSON endpoint (such as `MetadataApiController.postMetadata`), T10's write and rollback operations pull in **form login, Tomcat HTTP sessions, CSRF cookie rotation, and Thymeleaf HTML fragment rendering**.
   - In Op 1 (`POST /settings/users`), `UserService.createNewUser` (14-arg overload) is **not** `@Transactional` as a whole (only `UserJdbcService.createUser` inside it is), and omitting `homeLatitude`/`homeLongitude` executes `ORDER BY random() LIMIT 1` (`UserService.java:205`), which the oracle will have to handle or pin by supplying explicit coordinates.
2. **T11 replay caveat:** Stepping through `corpus/pilot-replay.yaml` as currently ordered will hop sideways across 5 non-ancestor PR-branch boundaries, causing features to vanish and reappear between steps.
3. **Census / feature-coverage thinness:** Even at 18 services, the non-held-out set has only 3 explicit-JDBC services (`spring-petclinic-rest`, `nacos`, `reitti`), 3 JPA-write services (`spring-petclinic-rest`, `spring-petclinic`, `eladmin` — dropping to 2 if `eladmin` is held out), and 3 messaging services (`mall-portal`, `novel`, `metersphere` — dropping to 2 if `novel` is held out, and `novel`'s boot disables AMQP). Half the corpus remains Chinese MyBatis/MyBatis-Plus admin platforms.

---

## 8. Overall Verdict and Exact Changes Required Before T3 Can Be Marked Achieved

**Verdict: T3 CANNOT BE MARKED ACHIEVED.**

This re-freeze is a major improvement over Round 1 — Criteria 1 is now **MET**, F1–F4 and F6 are resolved, and `alf.io` unlocks T1 — but three concrete, fixable defects prevent marking T3 achieved:

1. **Resolve the every-third held-out split defect (R2-F1):**
   - Apply the rule cleanly and unambiguously — either follow the literal text of `selection-rule.md` (excluding pilot `reitti` and T1 `alf.io` from "Every other family", holding out `piggymetrics`, `xxl-job`, `jeecg`, `novel`, `alf.io`) OR, if keeping `reitti` and `alf.io` in the general count, fix the missed `#15 eladmin` slot (or record an explicit owner-approved rule clarification/deviation in `corpus/DECISIONS.md` and `docs/judgement-calls.md` explaining the exact disposition, noting that `jeecg`, `novel`, and `eladmin` have already been measured by the census tool since `1592750`).
2. **Make every published recipe self-contained and accurate on the reference machine (R2-F2):**
   - `metersphere`, `shenyu`, `wvp-gb28181-pro`: run builds via `docker run ... maven:3.9.9-eclipse-temurin-21` (matching `mall-admin`/`mall-portal`/`xxl-job`) or `./mvnw` where shipped, instead of bare uninstalled `mvn`.
   - `reitti`: make the build self-contained (e.g., use a Docker image with Maven + JDK 25 such as `maven:3.9.11-eclipse-temurin-25`, or download Maven into `$JAGO_CACHE/maven` inside `build:`), and run boot via `eclipse-temurin:25-jdk` or explicit `$JAVA25` download/check.
   - `wvp-gb28181-pro`: fix `recipe.jar` to a real matching glob (`target/wvp-pro-3.0.0-*.jar`) or copy/rename to a deterministic jar path in `build:`.
   - `metersphere`: create or inline `$JAGO_CACHE/metersphere-logback.xml`, `$JAGO_CACHE/jmeter-home/bin/jmeter.properties`, and `$JAGO_CACHE/metersphere-redisson.yml` in the recipe so boot works from a fresh `$JAGO_CACHE`.
   - `nacos`: set `recipe.jar` to the actual runnable Spring Boot jar path produced inside the unpacked distribution (or clarify the schema in `corpus/README.md` if archive paths are permitted).
3. **Fix `corpus/pilot-replay.yaml` (R2-F3):**
   - Correct the false `--first-parent` description; make the 20-commit replay sequence monotonic along mainline/ancestry (e.g., use the mainline merge commits or clearly specify a linearizable sequence so consecutive steps do not drop earlier features — or explicitly document if branch-order replay is intentional under the rule); and list each skipped commit SHA with its skip reason ("noting each skip").
4. **Minor cleanup (recommended alongside the commit above, R2-F4):**
   - Clarify or move `corpus/pilot/` (currently `spring-petclinic-rest`) so it is not confused with the `reitti` pilot, and add the remaining backend `source_roots` for `metersphere` if the census needs them.
5. **Commit the fix as a new corpus commit with the reason** (per `AGENTS.md` and `selection-rule.md`), and verify the fixed recipes build cleanly from a fresh `$JAGO_CACHE` on the reference machine.
