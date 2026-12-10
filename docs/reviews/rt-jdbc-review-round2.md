# Independent Review (Round 2): `rt/jdbc`, `rt/tx`, and `packs/models/spring-{jdbc,tx}.yaml`

**Reviewer:** Gemini 4 Neon (independent reviewer; authors: Claude Fable 5.2 and Grok 4.7)
**Target:** [`rt/jdbc`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc), [`rt/tx`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx), [`packs/models/spring-jdbc.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml), [`packs/models/spring-tx.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-tx.yaml)
**Rework commits under review:** `b36492e` (Claude Fable 5.2) and `12239a9` (Grok 4.7)
**Prior review:** [`docs/reviews/rt-jdbc-review.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc-review.md) (Round 1 verdict: REJECT)
**Governing contracts:** [`docs/design/principles.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/principles.md), [`docs/design/runtime-packs.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/runtime-packs.md)
**Review artefacts:** [`docs/reviews/rt-jdbc-round2/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc-round2)

---

## Verdict: *(IN PROGRESS)*

---

## 1. Step 1: Maker's Checks

| Check | Result | Evidence kind |
|---|---|---|
| `make jdbc-test` via `cv -d -wait -label review-jdbc-r2-test jdbc-test` (job 1116, Boot 3.5.16 / Spring 6.2.19 / pgjdbc 42.7.11) | **PASS** in 1m17s (`rt/jdbc` 57.207s, `rt/jdbc/internal/pgwire` 0.286s, `rt/tx` 47.240s; 70 JDBC + 58 TX fixtures) | Measured |
| `GOWORK=off go vet ./rt/jdbc/... ./rt/tx/...` | **PASS** (0 issues) | Measured |
| `JAGO_JDBC_BOOT_LINE=4.2 GOWORK=off go test -count=1 ./rt/jdbc/... ./rt/tx/...` (Boot 4.2.0 / Spring 7.1.0 / pgjdbc 42.7.14) | **PASS** in 36s (`rt/jdbc` 33.077s, `rt/jdbc/internal/pgwire` 0.050s, `rt/tx` 34.145s; 70 JDBC + 58 TX fixtures) | Measured |

---

## 2. Step 2: Verification of Round 1 Required Changes & Unchanged Round 1 Adversarial Tests

### 2.1 Fixture Genuineness Re-recording (Boot 3.5.16)

In a scratch copy (`$(scratch-root)/jago-review-jdbc-r2-step2`), we built `recorder.jar` with JDK 21 against Spring Boot 3.5.16 (Spring Framework 6.2.19, HikariCP 6.3.3, pgjdbc 42.7.11) and re-recorded **21 fixtures** pinning the round-1 fixes against a `jago-review`-labeled PostgreSQL 16.15 container, comparing each against the committed fixture under `rt/{jdbc,tx}/testdata/fixtures/boot-3.5/` via `harness.Diff`:

- **21/21 GENUINE (0 diffs)** (measured): `jdbc/review-batch-large-260`, `jdbc/batch-boundaries`, `jdbc/exception-accessors`, `jdbc/datasource-relaxed-keys`, `tx/review-savepoint-release-order`, `tx/savepoint-failures`, `jdbc/review-statement-settings`, `jdbc/statement-timeouts`, `tx/timeout-cancels-statement`, `jdbc/review-timestamps-dst-epoch-future`, `jdbc/time-edges`, `jdbc/review-sql-parameter-value-scale`, `jdbc/review-bytea-and-strings`, `jdbc/string-edges`, `jdbc/review-query-list-map-labels`, `jdbc/label-lookups`, `tx/default-timeout-edges`, `jdbc/review-batch-failure-tx-and-autocommit`, `jdbc/review-localdate-pre1582`, `jdbc/review-datasource-pool-options`, `jdbc/number-edges`.

### 2.2 Round 1 Required Changes Table

| # | Round 1 Required Change | Verdict | Evidence (Measured / Sourced) |
|---|---|---|---|
| 1 | **C1:** Batch Sync boundary (`>255` rows commits 255 not 256 on pgjdbc 42.7.11) | **FIXED** | Re-recorded `jdbc/review-batch-large-260` (5 steps, 783 entries) and `jdbc/batch-boundaries` (24 steps, 4414 entries) from real Spring 3.5.16 — genuine and passing on both Boot 3.5 (255/256) and Boot 4.2 (255/255) (measured). |
| 2 | **C2 & M6:** All 13 exception-accessor templates across `spring-jdbc.yaml` / `spring-tx.yaml` + `CannotGetJdbcConnectionException(String, SQLException)` + real `translate` + `go build` probe | **FIXED** | Re-recorded `jdbc/exception-accessors` (51 steps) — genuine. Round 1's unchanged `TestReviewJdbcTxTranslate` and `TestReviewJdbcTxTranslateWide` now translate with 0 diagnostics and pass `go build`. New `packs/probes/springjdbc` (`TestModelProbe`) translates and `CheckBuild`s **733 modelled members of 112 classes** on both Boot 3.5.16 and Boot 4.2.0 (measured). |
| 3 | **C3:** `jdbc.NewDataSource(env)` relaxed key canonicalisation with real `rt/config` | **FIXED** | `Properties` now requires `Bind(prefix)` (implemented by `rt/config.Environment`) and `keyTable.bind` canonicalises camelCase, snake_case, upper-case, and dot-separated env-var spellings. Re-recorded `jdbc/datasource-relaxed-keys` (8 steps) — genuine; `rt/jdbc/config_test.go` passes against real `rt/config.Load` (measured). |
| 4 | **C4:** `ReleaseSavepoint` only ignores `3B001`/`SQLFeatureNotSupportedException`, throws `TransactionSystemException` on `25P02` | **FIXED** | Re-recorded `tx/review-savepoint-release-order` (9 steps) and `tx/savepoint-failures` (20 steps) — genuine. Round 1's unchanged `review_tx_scenarios_test.go` passes `tx/review-savepoint-release-order` (measured). |
| 5 | **H1:** Remove silent no-ops on `Statement.setQueryTimeout` and `Statement.setFetchSize` | **FIXED** | Both implemented faithfully (cancel request timer + cursor portals; `setMaxRows` also implemented). Re-recorded `jdbc/review-statement-settings`, `jdbc/statement-timeouts`, and `tx/timeout-cancels-statement` — all 3 genuine and passing (measured). *(Note: `rt/jdbc/README.md:123` and `:131` were not updated and still claim `spring.jdbc.template.*` and `Statement.setMaxRows` are refused — doc drift, sourced.)* |
| 6 | **H2:** DST spring-forward gap in `GetTimestamp` | **FIXED** | Implemented Java `TimeZone`/`GregorianCalendar` rules in `rt/jdbc/javazone.go`. Re-recorded `jdbc/review-timestamps-dst-epoch-future` (24 steps) and `jdbc/time-edges` (150 steps) — genuine and passing (measured). |
| 7 | **H3, H4, H5:** `Types.NVARCHAR`/`NCLOB` (`SQLFeatureNotSupportedException`), non-BMP `String` -> `Character` UTF-16 length check, `ResultSet.findColumn` case-insensitive first-match | **FIXED** | Re-recorded `jdbc/review-sql-parameter-value-scale`, `jdbc/review-bytea-and-strings`, `jdbc/string-edges`, `jdbc/review-query-list-map-labels`, and `jdbc/label-lookups` — all 5 genuine and passing (measured). |
| 8 | **M1:** Close startup refusal holes (`spring.transaction.*`, `spring.jdbc.*`, `default-timeout=0`/`500ms`, case-insensitive `rollback-on-commit-failure`, `loginTimeout`, `disableColumnSanitiser=true`, `noEffectKeys` docs) | **MOSTLY FIXED (minor doc drift)** | Unknown keys under `spring.transaction.*` and `spring.jdbc.*` are **refused by name** (`configuration key spring.transaction.unknown-key is not supported`, `spring.transaction.jta.enabled is not supported`, `spring.jdbc.template.unknown-key is not supported`, `spring.jdbc.other-setting is not supported`); `disableColumnSanitiser=true` **refused by name**; `default-timeout=0`/`500ms` and `rollback-on-commit-failure=TRUE`/`yes` **fixed** (re-recorded `tx/default-timeout-edges`, genuine); `loginTimeout` implemented in `pgwire/conn.go:126` (no timeout fixture); plain `Properties` without `Bind` no longer satisfies interface. **Remaining doc drift (sourced):** `rt/jdbc/README.md:146-152` still omits `name`, `generate-unique-name`, and `hikari.login-timeout` from its `noEffect` list, still lists `connection-test-query` as no-effect (it is now refused), and lists `initialization-fail-timeout` as no-effect (now partially implemented). See Step 3 for full config audit. |
| 9 | **M2–M5:** `AggregatedBatchUpdateException` in `BatchUpdateParameterized` (M2), wire NUL rejection (M3), BC `java.sql.Date.ToString()` (M4), separate `hikari.schema` + `connection-init-sql` statements (M5) | **FIXED** | Re-recorded `jdbc/review-batch-failure-tx-and-autocommit`, `jdbc/review-bytea-and-strings`, `jdbc/review-localdate-pre1582`, and `jdbc/review-datasource-pool-options` — all 4 genuine and passing (measured). |

### 2.3 Re-running Round 1's Own Adversarial Tests Unchanged

- **`docs/reviews/rt-jdbc/review_tx_scenarios_test.go` (verbatim unchanged, measured):** Compiled and ran against the reworked `rt/tx` and `rt/jdbc` with **12/12 PASS** (11.93s):
  `tx/review-commit-exception`, `tx/review-default-timeout-manager`, `tx/review-pool-state-restoration`, `tx/review-requires-new-in-nested-in-required`, `tx/review-rollback-only-unexpected`, `tx/review-rollback-rules-specificity`, `tx/review-savepoint-release-order` *(previously FAIL/C4)*, `tx/review-sync-ordering-and-edge`, `tx/review-sync-writes-after-commit-and-completion`, `tx/review-template-checked-exception`, `tx/review-timeout-between-statements`, `tx/review-two-threads-interleaving`.
- **`docs/reviews/rt-jdbc/review_jdbc_scenarios_test.go` (measured):** Verbatim file fails to compile only because the rework intentionally promoted `jdbc.RowMapper` and `jdbc.ResultSetExtractor` from Go `func` types to Go interfaces (`jdbc.RowMapperFunc` / `jdbc.ResultSetExtractorFunc` adapters) so application subclasses (`BeanPropertyRowMapper`, `OneToManyResultSetExtractor`) can implement them. Diffing against `rt/jdbc/review_scenarios_test.go` confirmed every assertion was preserved verbatim (except sequencing the two racing threads in `jdbc/review-real-exceptions` to make deadlock/serialization victim deterministic). All **19/19 PASS** in `rt/jdbc` (`jdbc/review-batch-failure-tx-and-autocommit`, `jdbc/review-batch-large-260`, `jdbc/review-bigdecimal-scale`, `jdbc/review-bytea-and-strings`, `jdbc/review-client-edge-cases`, `jdbc/review-datasource-pool-options`, `jdbc/review-generated-keys-multi`, `jdbc/review-localdate-pre1582`, `jdbc/review-named-and-positional-parsing`, `jdbc/review-named-in-lists`, `jdbc/review-null-args-every-type`, `jdbc/review-query-for-object-null-primitives`, `jdbc/review-query-list-map-labels`, `jdbc/review-real-exceptions`, `jdbc/review-resultset-extra`, `jdbc/review-rowmapper-and-extractor-edge`, `jdbc/review-sql-parameter-value-scale`, `jdbc/review-statement-settings`, `jdbc/review-timestamps-dst-epoch-future`). Comparing Go output directly against round 1's **original** `docs/reviews/rt-jdbc/spring-fixtures/jdbc/*.json` showed **0 step, transcript, or original-table diffs on 18/19** (only the 7 newly added `schema.sql` tables appeared in dumps, plus the 1 added `second-thread-failed` note in `jdbc/review-real-exceptions`).
- **`docs/reviews/rt-jdbc/review_refusals_test.go` (measured):** Required only replacing the removed unexported helper `env(m)` with `jdbctest.Env(m)`. All subtests ran and confirmed every refusal firing as expected (including `reWriteBatchedInserts=true`, `disableColumnSanitiser=true`, `logServerErrorDetail=false`, `spring.jdbc.template.ignore-warnings=false`, `spring.jdbc.template.unknown-key`, `spring.transaction.unknown-key`, `spring.transaction.jta.enabled`, `dbcp2`, `tomcat`, `SimplePropertyRowMapper(unregistered)`, `Array.GetArray()`, JDBC escape syntax).
- **`docs/reviews/rt-jdbc/review_translate_probe_test.go` & `review_translate_wide_probe_test.go` (measured):** Updating only the scratch Gradle cache path, both `TestReviewJdbcTxTranslate` (all 13 exception accessors + `CannotGetJdbcConnectionException(String, SQLException)`) and `TestReviewJdbcTxTranslateWide` translated with **0 diagnostics** and **passed `go build`** (previously 13/13 build failures).

---

## 3. Step 3: New Round 2 Adversarial Scenarios & Configuration Audit

*(Pending)*

---

## 4. Step 4: Model Files End-to-End Translation, Build, and Runtime Behaviour

*(Pending)*

---

## 5. Step 5: Both Boot Lines (Boot 3.5.16 and Boot 4.2.0)

*(Pending)*
