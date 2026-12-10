# T3 Round 2 Review Scripts

Scripts run by the independent reviewer (Gemini 4 Neon) for [../T3-review-round2.md](../T3-review-round2.md) on 2026-12-10 against re-freeze commit `1592750` (and HEAD through `9be36a7`).

- `verify_mechanics.py`: validates `corpus/corpus.yaml` schema, strata counts, family caps, SHA-256 family ordering, JDBC-write family ordering (with and without `onboarding-service` / `blog-api`), both readings of the every-third held-out rule (literal vs clerk's `DECISIONS.md` table), and `corpus/sealed/` inventory.
- `audit_reitti.py`: inspects `dedicatedcode/reitti` at `c34a69913b2e7567ae0e74980b986c40a59503a1` for Java/Kotlin counts, commit count, POM dependencies, Spring MVC / JDBC / JPA / Security / Messaging / `@Transactional` patterns, `@RestController` write endpoints, and `corpus/pilot-replay.yaml` walk coverage.
- `audit_reitti_replay.py`: walks `git log` of `reitti` from `c34a69913b` down to `bf09966523`, verifies commit counts (merges vs kept vs skipped), pairwise ancestry across consecutive kept commits, diffs of sampled kept and skipped commits, and Boot parent versions at the oldest commit vs bump commit `99a836c78f`.
- `audit_features.py`: scans pinned checkouts of `reitti`, `metersphere`, `shenyu` (`shenyu-admin`), `wvp-gb28181-pro`, and `alf.io` (counts only for held-out) against the feature boolean definitions in `corpus/DECISIONS.md`.
- `check_verbatim_builds.sh`: runs the verbatim `build` commands from `corpus/corpus.yaml` for `reitti`, `metersphere`, `shenyu`, and `wvp-gb28181-pro` with an empty `$JAGO_CACHE` and the reference host `PATH` (no `mvn` installed).
- `verify_reitti.sh`: supplies Maven 3.9.11 at `$JAGO_CACHE/maven` and Temurin 25 under scratch; builds `reitti` at the pinned revision, boots against `imresamu/postgis:17-3.5-alpine` and `redis:7-alpine`, executes all three T10 operations from `corpus/pilot-operations.md` live with database state verification, and builds oldest replay commit `bf099665231abd1806100309ef46cf501b476fb0`.
- `verify_alfio.sh`: reads paths dynamically from `corpus/sealed/alfio.yaml` (embedding no sealed details), builds `alf.io` with Temurin 25 and a private Gradle cache, boots against `postgres:17-alpine`, checks readiness, and verifies unauthenticated denial on the sealed T1 endpoint.
- `verify_shenyu_wvp.sh`: supplies Maven 3.9.11 on `PATH` with host JDK 21; builds and boots `shenyu` (`shenyu-admin` on H2) and `wvp-gb28181-pro` (confirming `target/wvp-pro-3.0.0-TIMESTAMP.jar` does not exist on disk, then booting the glob-matched jar against `redis:7-alpine`).

All temporary clones, downloaded tools, private caches (`$(scratch-root)/jago-review-t3r2-*`), and Docker containers (`label=jago-review-t3=1`) were removed upon completion.
