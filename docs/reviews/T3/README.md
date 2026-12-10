# T3 review scripts and commands

Scripts used during the independent review of target T3 (`docs/reviews/T3-review.md`):

- `verify_mechanics.py`: validates `corpus/corpus.yaml` schema, strata counts, family caps, SHA-256 ascending family ordering, every-third held-out selection (skipping `petclinic`), and `corpus/sealed/` completeness.
- `audit_features.py`: inspects POMs and main Java/Kotlin source roots of 9 cloned services at their pinned revisions (`spring-petclinic-rest`, `spring-petclinic`, `piggymetrics`, `xxl-job`, `novel`, `newbee-mall`, `eladmin`, `litemall`, and held-out `kkfileview`) against `boot_major`, `jdk`, and the 5 feature booleans.
- `audit_pilot.py`: verifies `spring-petclinic-rest` main-source commit count and compares `corpus/pilot-replay.yaml` (20 kept commits and 85 skips) against `git log --no-merges` from `476026ae`.
- `verify_pilot_recipe.sh`: builds and boots `spring-petclinic-rest` against a labelled `postgres:18.3` container (`log_statement=all`), checks `/petclinic/actuator/health` (401 unauthenticated, 200 as `admin`), and executes all three T10 operations from `corpus/pilot-operations.md`.
- `verify_batch1_piggy_kk.sh`: re-runs the build, dependency startup, boot, and ready check for `piggymetrics` (Boot 2, Docker build/boot, Mongo + RabbitMQ) and held-out `kkfileview` (from its sealed recipe).
- `verify_batch2_xxl_novel.sh`: re-runs the build, dependency startup, boot, and ready check for `xxl-job` (Boot 4, Docker build, MySQL + schema init) and `novel` (Boot 3, host `./mvnw`, MySQL + Redis with `requirepass`).
- `search_jdbc_candidates.py` / `verify_github_candidates.py` / `inspect_candidates.py`: bounded GitHub `gh` search and local source inspection for services satisfying `corpus/selection-rule.md`'s JDBC-write candidate definition.

All scratch clones, private Maven caches (`jago-review-t3-*` under `scratch-root`), and Docker containers (`--label jago-review-t3=1`) were removed after verification.
