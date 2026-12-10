# Independent Review: `rt/jdbc`, `rt/tx`, and `packs/models/spring-{jdbc,tx}.yaml`

**Reviewer:** Gemini 4 Neon (independent reviewer; author: Claude Fable 5.2)  
**Target:** [`rt/jdbc`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc), [`rt/tx`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx), [`packs/models/spring-jdbc.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml), [`packs/models/spring-tx.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-tx.yaml)  
**Governing contracts:** [`docs/design/principles.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/principles.md), [`docs/design/runtime-packs.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/runtime-packs.md), [`docs/design/encoding.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/encoding.md)  
**Review artifacts:** [`docs/reviews/rt-jdbc/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc) (Java recorder additions, Go tests, all 31 Spring-recorded fixtures, 13 Go mismatch dumps, witness output, translator probes, and [`COMMANDS.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/COMMANDS.md))

---

## Verdict: **REJECT**

The core transaction state machine (`rt/tx`) and most of `rt/jdbc` are genuinely strong — 11 of 12 adversarial transaction scenarios and 7 of 19 adversarial JDBC scenarios reproduced real Spring Boot 3.5.16 / Spring 6.2.19 / HikariCP 6.3.3 / pgjdbc 42.7.11 / PostgreSQL 16.15 down to wire statements, exception classes, and messages, and all 12 re-recorded maker fixtures reproduced cleanly.

However, the packs **must not be accepted in their current state** because adversarial testing against real Spring + Postgres and end-to-end `jago` translation exposed **multiple blocking defects**:

1. **Data-consistency bug (commits a row Spring rolls back):** Auto-commit batch updates larger than 255 rows commit 256 rows instead of Spring/pgjdbc's 255 when row 258 fails (`jdbc/review-batch-large-260`).
2. **Broken model files (emit uncompilable Go):** All 13 modelled exception-accessor methods across `spring-jdbc.yaml` and `spring-tx.yaml` (including `SQLException.getSQLState()`, `DataAccessException.getMostSpecificCause()`, `BadSqlGrammarException.getSql()`, `IncorrectResultSizeDataAccessException.getExpectedSize()`, `TransactionSystemException.getOriginalException()`) emit `.As_<Type>()` calls on `java.Throwable` and **fail `go build`** (`TestReviewJdbcTxTranslate`).
3. **Startup integration failure with real `rt/config`:** `jdbc.NewDataSource(env)` crashes at startup on every camelCase, snake_case, and multi-word environment-variable `spring.datasource.*` / `spring.datasource.hikari.*` key when wired to real `rt/config.Environment` (`TestReviewRelaxedDatasourceAndTx`).
4. **Transaction error-handling bug:** `ReleaseSavepoint` unconditionally swallows all errors instead of only `3B001` / `SQLFeatureNotSupportedException`, silently returning normally where Spring throws `TransactionSystemException` (`tx/review-savepoint-release-order`).
5. **Silent no-op violation of default-deny:** `Statement.setQueryTimeout` and `Statement.setFetchSize` are modelled in `spring-jdbc.yaml` but implemented as empty `{}` stubs (`jdbc/review-statement-settings`): a 1-second query timeout never fires and lets a 2-second query return normally.
6. **Timezone data corruption:** Reading a `timestamp without time zone` in a DST spring-forward gap (`2024-03-10 02:30:00` in `America/New_York`) via `getTimestamp` returns a value **2 hours earlier** than Spring/pgjdbc (`01:30:00` vs `03:30:00`, `jdbc/review-timestamps-dst-epoch-future`).
7. **Additional measured behavioural divergences and silent config acceptance:** `Types.NVARCHAR`/`Types.NCLOB` silently succeed where pgjdbc throws `SQLFeatureNotSupportedException`; non-BMP `String` -> `Character` corrupts the code point instead of throwing `ConversionFailedException`; `ResultSet.findColumn` uses wrong case precedence; `spring.transaction.*` and `spring.jdbc.*` silently ignore unknown keys; `spring.transaction.default-timeout=0` or `<1s` silently disables timeout; `BatchUpdateParameterized` loses `AggregatedBatchUpdateException`.

See [Required Changes for Acceptance](#required-changes-for-acceptance) at the end for the exact list of fixes needed.

---

## 1. What Was Run and Observed

| Check | Result | Evidence kind |
|---|---|---|
| `make jdbc-test` (via `cv -d -label review-jdbc-test jdbc-test`) | **PASS** in 28s (`go vet` clean; `rt/jdbc` 16.6s, `rt/jdbc/internal/pgwire` 0.13s, `rt/tx` 20.9s) | Measured |
| Re-record 12 existing fixtures from real Spring Boot 3.5.16 + Postgres 16.15 | **12/12 reproduced** (only uncompared fields differed) | Measured |
| 12 new adversarial `tx` scenarios (real Spring vs `rt/tx` + `rt/jdbc`) | **11/12 exact match**, **1 real bug** (`tx/review-savepoint-release-order`) | Measured |
| 19 new adversarial `jdbc` scenarios (real Spring vs `rt/jdbc`) | **7/19 exact match**, **9 real bugs**, **1 documented call-time refusal + minor NaN diff**, **1 test-input list-type diff**, **1 dynamic PG PID/thread-order diff** (all 6 real PG exceptions matched) | Measured |
| Refusal, relaxed-binding (`rt/config`), and URL-parameter audit (`review_refusals_test.go`) | **Multiple failures**: real `rt/config` relaxed-binding startup crash; unrefused unknown keys under `spring.transaction.*`, `spring.jdbc.*`, `Properties`-without-`Sub`, and JDBC URL params | Measured & Sourced |
| `jago witness` + `jago candidates` on `recorder.jar` | **79/79 beans agree** (`jago_registers_spring_does_not: null`, `spring_registers_jago_guard_denied: null`); all 3 opaque JDBC conditions match | Measured |
| `review_models_deep_test.go` + `javap -p -s` + real `jago` translation (`TestReviewJdbcTxTranslate`, `TestReviewJdbcTxTranslateWide`) | **BLOCKING**: all 13 exception-accessor templates on `go: java.Throwable` fail `go build`; `CannotGetJdbcConnectionException(String, SQLException)` missing; core template/tx APIs compile cleanly | Measured |

---

## 2. Fixture Genuineness Verification

**Verdict on fixtures: GENUINE** (measured).

We inspected the recorder under [`rt/jdbc/testdata/recorder`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/testdata/recorder) (`RecorderApplication.java`, `Ctx.java`, `Enc.java`, `JdbcScenarios.java`, `NamedScenarios.java`, `ClientScenarios.java`, `TypeScenarios.java`, `TxScenarios.java`, `TxService.java`, `driver/main.go`, `build.gradle`, `gradle.properties`) and re-recorded 12 committed scenarios in a scratch copy against real Spring Boot 3.5.16 (Spring Framework 6.2.19, HikariCP 6.3.3, pgjdbc 42.7.11) and PostgreSQL 16.15 using JDK 21 and Gradle 9:

- `jdbc/update-args`
- `jdbc/errors`
- `jdbc/batch-update-failure`
- `jdbc/generated-keys`
- `jdbc/named-parsing`
- `jdbc/resultset-getters`
- `jdbc/client-mapped-class`
- `tx/rollback-rules`
- `tx/nested-rollback`
- `tx/synchronization-callbacks-use-jdbc`
- `tx/commit-failure`
- `tx/pool-exhausted`

Every single step, return value, exception class/message/SQLState/cause chain, table snapshot, and compared transcript entry reproduced 100% identically. The only differences were fields [`rt/jdbc/README.md`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/README.md) explicitly documents as uncompared or masked: `.transcript.entries[*].raw` server statement names (`S_51` vs `S_4`/`<unnamed>`), `.transcript.housekeeping`, and the elapsed wait milliseconds in HikariCP's timeout message (`1097ms` vs `1000ms` in `tx/pool-exhausted`).

---

## 3. Findings Ordered by Severity

### CRITICAL (Data Consistency, Uncompilable Generated Code, Startup Integration Failure, Transaction Error Loss)

#### C1. Auto-commit batch > 255 rows commits a row that Spring rolls back (`jdbc/review-batch-large-260`) — **Measured**
- **Where:** [`rt/jdbc/internal/pgwire/statement.go:17`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/internal/pgwire/statement.go#L17) (`const batchSyncEvery = 256`, listed in `rt/jdbc/README.md` as "Sourced, no fixture").
- **Scenario:** `jdbc/review-batch-large-260`, steps `autocommit-fail-258` and `count-after-autocommit-258` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-batch-large-260.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-batch-large-260.json)). Executes a 260-row `batchUpdate` in auto-commit where entry index 257 (the 258th row) collides with an existing primary key (`id=1`).
- **Spring/pgjdbc 42.7.11:** Commits **255** rows (`count-after-autocommit-258 = 255`); `BatchUpdateException.updateCounts` has 255 `1`s followed by 5 `-3` (`EXECUTE_FAILED`) starting at index 255. (In pgjdbc `QueryExecutorImpl.sendQueryPipelined`, the first flush occurs after 255 queued queries — `MAX_BUFFERED_RECV_BYTES`/batch threshold `256` flushes *before* adding the 256th or batches 255 per Sync.)
- **Go `rt/jdbc`:** Commits **256** rows (`count-after-autocommit-258 = 256`); `updateCounts` has 256 `1`s followed by 4 `-3` starting at index 256.
- **Impact:** Direct violation of the transaction/commit-boundary invariant — a batch failure in auto-commit leaves **1 extra row committed** in PostgreSQL that Spring rolled back.

#### C2. All 13 modelled exception-accessor methods in `spring-jdbc.yaml` and `spring-tx.yaml` emit uncompilable Go — **Measured**
- **Where:** [`packs/models/spring-jdbc.yaml:480-566`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml#L480-L566) and [`packs/models/spring-tx.yaml:170-177`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-tx.yaml#L170-L177).
- **Evidence:** End-to-end translation + `go build` via [`review_translate_probe_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/review_translate_probe_test.go) (`TestReviewJdbcTxTranslate`).
- **What happens:** Six exception classes declare `go: java.Throwable` alongside `embed: ...` and templates that invoke `$recv.As_<Type>()`:
  - `java/sql/SQLException`: `getSQLState`, `getErrorCode`, `getNextException`
  - `org/springframework/core/NestedRuntimeException` (and every Spring `DataAccessException` / `TransactionException` subclass): `getRootCause`, `getMostSpecificCause`
  - `org/springframework/dao/IncorrectResultSizeDataAccessException`: `getExpectedSize`, `getActualSize`
  - `org/springframework/jdbc/BadSqlGrammarException`: `getSql`, `getSQLException`
  - `org/springframework/jdbc/UncategorizedSQLException`: `getSql`, `getSQLException`
  - `org/springframework/transaction/TransactionSystemException`: `getApplicationException`, `getOriginalException`
- Because `go:` is `java.Throwable`, the translator emits e.g.:
  ```go
  java.NN(e, "...").As_SQLException().GetSQLState()
  ```
  with zero translation diagnostics, and `go build` fails hard with:
  ```
  java.NN(e, "...").As_SQLException undefined (type java.Throwable has no field or method As_SQLException)
  java.NN(e, "...").As_NestedRuntimeException undefined (type java.Throwable has no field or method As_NestedRuntimeException)
  java.NN(e, "...").As_IncorrectResultSizeDataAccessException undefined (type java.Throwable has no field or method As_IncorrectResultSizeDataAccessException)
  java.NN(e, "...").As_BadSqlGrammarException undefined (type java.Throwable has no field or method As_BadSqlGrammarException)
  java.NN(e, "...").As_UncategorizedSQLException undefined (type java.Throwable has no field or method As_UncategorizedSQLException)
  ```
  (Compare [`packs/models/jdk-util.yaml:577-584`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/jdk-util.yaml#L577-L584) where `PatternSyntaxException` defines a subtype interface `go: java.PatternSyntaxError`, or type-asserting `$recv` in the template.)
- **Why the maker's test missed it:** [`rt/jdbc/models_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/models_test.go) only checked that `As_<Type>` exists on the concrete struct, never running the translator or `go build` against `java.Throwable`.

#### C3. `jdbc.NewDataSource(env)` crashes at startup on camelCase, snake_case, and multi-word env-var keys when given real `rt/config.Environment` — **Measured**
- **Where:** [`rt/jdbc/datasource.go:102-106`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/datasource.go#L102-L106).
- **Evidence:** `TestReviewRelaxedDatasourceAndTx` (run against real `rt/config.Load` with `application.properties` and environment variables).
- **What happens:** `NewDataSource` iterates `env.Sub("spring.datasource")` and checks each returned key verbatim against canonical kebab-case sets (`knownDataSourceKeys`, `knownHikariKeys`, `noEffectKeys`). Real `rt/config.Environment.Sub` preserves raw file spelling (`hikari.maximumPoolSize`, `hikari.maximum_pool_size`, `hikari.connectionTimeout`) and emits dot-separated env-var keys (`SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE` -> `hikari.maximum.pool.size`).
- **Measured outcome:**
  - `spring.datasource.hikari.maximumPoolSize=4` in `application.properties` -> **startup error:** `rt/jdbc: configuration key spring.datasource.hikari.maximumPoolSize is not supported`
  - `spring.datasource.hikari.maximum_pool_size=4` in `application.properties` -> **startup error:** `rt/jdbc: configuration key spring.datasource.hikari.maximum_pool_size is not supported`
  - `SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE=4` in environment -> **startup error:** `rt/jdbc: configuration key spring.datasource.hikari.maximum.pool.size is not supported`
- **Why the maker's test missed it:** [`rt/jdbc/unit_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/unit_test.go) tested `NewDataSource` with a fake `map` wrapper rather than `rt/config.Load`. Every real Spring Boot app using camelCase YAML/properties or Docker/Kubernetes `SPRING_DATASOURCE_HIKARI_*` env vars will fail to boot.

#### C4. `ReleaseSavepoint` swallows non-`3B001` errors instead of throwing `TransactionSystemException` (`tx/review-savepoint-release-order`) — **Measured & Sourced**
- **Where:** [`rt/jdbc/holder.go:252-254`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/holder.go#L252-L254) (`catch(func() { _ = h.conn.ReleaseSavepoint(sp) })`).
- **Scenario:** `tx/review-savepoint-release-order`, step `release-sp1` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/tx/review-savepoint-release-order.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/tx/review-savepoint-release-order.json)). Inside a transaction aborted by an uncaught SQL error (PG state `25P02`), calls `status.releaseSavepoint(sp1)`.
- **Spring 6.2.19 (measured, and verified via `javap -c` on `JdbcTransactionObjectSupport.releaseSavepoint`):** Throws `org.springframework.transaction.TransactionSystemException("Could not explicitly release JDBC savepoint", PSQLException[25P02])`. Real Spring ONLY ignores `SQLFeatureNotSupportedException` and SQLState `3B001` (or message containing `"not supported"` / `"3B001"`).
- **Go `rt/jdbc`:** Swallows the `25P02` error and returns `void` normally.

---

### HIGH (Default-Deny Violations, Silent Data Corruption, Wrong Behaviour on Supported APIs)

#### H1. `Statement.setQueryTimeout` and `Statement.setFetchSize` are modelled in YAML as supported but are silent no-ops (`jdbc/review-statement-settings`) — **Measured & Sourced**
- **Where:** [`rt/jdbc/statement.go:39-40`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/statement.go#L39-L40) (`func (s *Statement) SetQueryTimeout(int32) {}`, `func (s *Statement) SetFetchSize(int32) {}`); modelled in [`packs/models/spring-jdbc.yaml:317-318,346-347`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml#L317-L318) on both `Statement` and `PreparedStatement`.
- **Scenario:** `jdbc/review-statement-settings` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-statement-settings.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-statement-settings.json)):
  - Step `query-timeout-1s`: sets `st.setQueryTimeout(1)` and runs `SELECT 1 FROM pg_sleep(2)`.
    - **Spring:** Cancels after 1s and throws `org.springframework.dao.QueryTimeoutException` (`StatementCallback; ERROR: canceling statement due to user request`, cause `PSQLException` SQLState `57014`).
    - **Go:** Waits the full 2s and returns `1`.
  - Step `fetch-size-1`: sets `st.setFetchSize(1)` inside a transaction and fetches 3 rows.
    - **Spring:** Opens a portal cursor and issues 4 separate `Execute` calls in the PG transcript (10 total entries vs Go's 5).
    - **Go:** Fetches all 3 rows in 1 `Execute`.
  - *(Note: `st.setMaxRows(1)` in the same scenario DID fail loudly as documented: `UnsupportedOperationException: rt/jdbc: Statement.setMaxRows is not implemented`.)*
- **Impact:** Violates the default-deny / fail-loudly rule in [`docs/design/runtime-packs.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/runtime-packs.md). Silently dropping a query timeout in a service allows runaway queries to hang indefinitely.

#### H2. DST spring-forward gap `timestamp` is off by 2 hours in `getTimestamp` (`jdbc/review-timestamps-dst-epoch-future`) — **Measured**
- **Where:** [`rt/jdbc/resultset.go:428`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/resultset.go#L428) (`time.Date(..., c.ds.zone)`).
- **Scenario:** `jdbc/review-timestamps-dst-epoch-future`, step `read-11` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-timestamps-dst-epoch-future.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-timestamps-dst-epoch-future.json)). Session/JVM zone `America/New_York`; row stores `timestamp '2024-03-10 02:30:00'` (inside the 02:00->03:00 spring-forward gap).
- **Spring/pgjdbc:** `rs.getTimestamp(1)` returns `2024-03-10 03:30:00.0` (lenient `GregorianCalendar` shifts gap forward +1h).
- **Go `rt/jdbc`:** `rs.GetTimestamp(1)` returns `2024-03-10 01:30:00.0` (Go's `time.Date` shifts gap backward -1h — **2 hours earlier than Java**).
- *(All other timestamps in the scenario — pre-DST, both fall-back ambiguous instants `-04` and `-05`, Unix epoch `1970-01-01T00:00Z`, pre-epoch `1969-12-31T23:59:59.5Z`, `2500-06-15`, and `9999-12-31 23:59:59.999999` — matched values identically; the remaining JSON diff in steps `read-10..17` was only `java.util.Arrays$ArrayList` vs `java.util.ArrayList` from our Go test helper.)*

#### H3. `Types.NVARCHAR` and `Types.NCLOB` silently succeed in Go where pgjdbc throws `SQLFeatureNotSupportedException` (`jdbc/review-sql-parameter-value-scale`) — **Measured**
- **Where:** [`rt/jdbc/statement.go:794-800`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/statement.go#L794-L800).
- **Scenario:** `jdbc/review-sql-parameter-value-scale`, steps `nvarchar-val` and `nclob-val` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-sql-parameter-value-scale.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-sql-parameter-value-scale.json)). Passes `SqlParameterValue(Types.NVARCHAR, "nv")` and `SqlParameterValue(Types.NCLOB, "nclobtext")`.
- **Spring/pgjdbc 42.7.11:** Spring calls `ps.setNString(index, value)`, pgjdbc throws `java.sql.SQLFeatureNotSupportedException("Method org.postgresql.jdbc.PgPreparedStatement.setNString(int, String) is not yet implemented.")` (`0A000`), and Spring translates to `org.springframework.dao.InvalidDataAccessApiUsageException`.
- **Go `rt/jdbc`:** Routes both SQL types to `ps.SetString` and returns `"character varying|nv"` and `"character varying|nclobtext"`.

#### H4. Non-BMP `String` -> `Character` silently corrupts code point instead of throwing `ConversionFailedException` (`jdbc/review-bytea-and-strings`) — **Measured**
- **Where:** [`rt/jdbc/convert.go:663`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/convert.go#L663) (`if r := []rune(v); len(r) == 1 { return uint16(r[0]), true }`).
- **Scenario:** `jdbc/review-bytea-and-strings`, step `nonbmp-as-character` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-bytea-and-strings.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-bytea-and-strings.json)). Queries `😀` (`U+1F600`, UTF-16 length 2) with `queryForObject(..., Character.class)`.
- **Spring:** Throws `org.springframework.core.convert.ConversionFailedException` (`Failed to convert from type [java.lang.String] to type [java.lang.Character] for value [😀]`, cause `IllegalArgumentException: Can only convert a [String] with length of 1 to a [Character]; string value '😀'  has length of 2`).
- **Go `rt/jdbc`:** Matches `len([]rune(v)) == 1` and silently truncates `0x1F600` to `uint16(0xF600)` (`'\uf600'`).

#### H5. `ResultSet.findColumn` returns the wrong column when two labels differ only in case (`jdbc/review-query-list-map-labels`) — **Measured**
- **Where:** [`rt/jdbc/resultset.go:69-77`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/resultset.go#L69-L77).
- **Scenario:** `jdbc/review-query-list-map-labels`, step `find-column-case` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-query-list-map-labels.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-query-list-map-labels.json)). Executes `SELECT 1 AS x, 2 AS "X", 3 AS dup, 4 AS dup`.
- **Spring/pgjdbc:** `rs.findColumn("X")` returns **`1`** (pgjdbc lowercases column labels on lookup, so the first case-insensitive match wins).
- **Go `rt/jdbc`:** Checks exact-case match before case-insensitive match, returning **`2`**.

---

### MEDIUM (Silent Configuration Acceptance, Exception Wrapper Fidelity, Wire & Edge-Case Divergences)

#### M1. Silently accepted / unrefused configuration keys and URL parameters — **Measured & Sourced**
Audited via [`review_refusals_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/review_refusals_test.go) and source inspection of [`rt/jdbc/datasource.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/datasource.go), [`rt/jdbc/holder.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/holder.go), [`rt/jdbc/template.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/template.go), [`rt/tx/manager.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx/manager.go), and [`rt/jdbc/internal/pgwire/url.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/internal/pgwire/url.go):

1. **`spring.transaction.*` does not check unknown keys (`rt/jdbc/holder.go:416-455`)** — *Measured*: `NewTransactionManager` never calls `env.Sub("spring.transaction")`, so keys such as `spring.transaction.jta.enabled=true` or `spring.transaction.unknown-key=true` are silently ignored instead of refused at startup.
2. **`spring.transaction.default-timeout=0` or sub-second (`500ms`) silently disables timeout (`rt/jdbc/holder.go:431`, `rt/tx/manager.go:91`)** — *Measured*: `500ms` truncates to `0` seconds, and `tx.NewManager` converts `<= 0` to `TimeoutDefault` (`-1`, infinite timeout).
3. **`spring.transaction.rollback-on-commit-failure` rejects `TRUE`/`yes` (`rt/jdbc/holder.go:440`)** — *Measured*: Case-sensitive `"true"`/`"false"` switch rejects `"TRUE"`, inconsistent with `DataSource`'s `boolKey` and Spring Boot's relaxed boolean binding.
4. **`spring.jdbc.*` does not check unknown keys (`rt/jdbc/template.go:64-74`)** — *Measured*: `NewTemplateFromEnv` never calls `env.Sub("spring.jdbc")`; `spring.jdbc.template.unknown-key=true` is silently ignored.
5. **Plain `Properties` without `Sub` silently ignores unsupported `spring.datasource.*` keys (`rt/jdbc/datasource.go:108-125`)** — *Measured*: If the caller passes a `Properties` without `Sub`, `hikari.data-source-properties.reWriteBatchedInserts=true`, `dbcp2.max-total=5`, `tomcat.max-active=5`, and `hikari.unknown-prop=1` are silently ignored.
6. **JDBC URL parameter `loginTimeout` silently ignored (`rt/jdbc/internal/pgwire/url.go:185-192`)** — *Measured*: Validated as an integer, then discarded; not mentioned in `rt/jdbc/README.md`.
7. **JDBC URL parameter `disableColumnSanitiser=true` silently ignored (`rt/jdbc/internal/pgwire/url.go:98`)** — *Measured & Sourced*: Listed in `ignoredProps` even though in pgjdbc it changes `findColumn` to case-sensitive matching.
8. **Undocumented `noEffectKeys` in `datasource.go:64-70`** — *Sourced*: `name`, `generate-unique-name`, `hikari.isolate-internal-queries`, `hikari.login-timeout`, and `hikari.initialization-fail-timeout` are accepted as no-ops without being listed in `rt/jdbc/README.md`; `hikari.initialization-fail-timeout=-1` vs `1` changes fail-fast startup behaviour in HikariCP.

*(Confirmed working refusals — measured in `review_refusals_test.go`: with `Sub`, `spring.datasource.hikari.data-source-properties.reWriteBatchedInserts`, `spring.datasource.dbcp2.max-total`, `spring.datasource.tomcat.max-active`, `spring.datasource.type=org.apache.tomcat.jdbc.pool.DataSource`, `spring.datasource.driver-class-name=com.mysql.cj.jdbc.Driver`, `spring.datasource.jndi-name`, `spring.datasource.xa.data-source-class-name`, `spring.datasource.url=jdbc:mysql://...`, `spring.jdbc.template.fetch-size=10`, `spring.jdbc.template.max-rows=10`, `spring.jdbc.template.query-timeout=5`, and URL params `sslmode=verify-full`, `reWriteBatchedInserts=true`, `preferQueryMode=simple`, `prepareThreshold=0`, `stringtype=unspecified`, `autosave=conservative`, `escapeSyntaxCallMode=call`, `unknownParam=1` all fail loudly by name at startup. Call-time refusals for `Template.SetFetchSize`/`SetMaxRows`/`SetQueryTimeout`, `Statement.SetMaxRows`, `Connection.PrepareCall`/`SetSavepoint(named)`/`CreateArrayOf`, `ResultSet.GetObject` on `money`/`interval`, and `tx.NewManager` with `ValidateExistingTransaction`/`RollbackOnCommitFailure` mismatch also fail loudly.)*

#### M2. `BatchUpdateParameterized` loses `AggregatedBatchUpdateException` wrapper (`jdbc/review-batch-failure-tx-and-autocommit`) — **Measured**
- **Where:** [`rt/jdbc/template.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/template.go) (`BatchUpdateParameterized`).
- **Scenario:** `jdbc/review-batch-failure-tx-and-autocommit`, steps `param-batch-size2-autocommit` and `param-batch-size2-in-tx` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-batch-failure-tx-and-autocommit.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-batch-failure-tx-and-autocommit.json)). Calls `batchUpdate(sql, items, batchSize=2, pss)` where batch 1 (2 rows) succeeds and batch 2 fails on duplicate key.
- **Spring 6.2.19:** Wraps the `BatchUpdateException` in `org.springframework.jdbc.core.AggregatedBatchUpdateException` (carrying `successfulUpdateCounts` of earlier batches) as the cause of `DuplicateKeyException`.
- **Go `rt/jdbc`:** Sets the raw `java.sql.BatchUpdateException` directly as the cause of `DuplicateKeyException`, losing the earlier batches' update counts.

#### M3. Embedded NUL (`\x00`) in string parameter uses obsolete client-side pgjdbc message instead of server error (`jdbc/review-bytea-and-strings`) — **Measured**
- **Where:** [`rt/jdbc/internal/pgwire/`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/internal/pgwire) string parameter check.
- **Scenario:** `jdbc/review-bytea-and-strings`, step `ins-embedded-nul` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-bytea-and-strings.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-bytea-and-strings.json)).
- **Spring/pgjdbc 42.7.11:** Sends the parameter to PostgreSQL, which rejects it with `ERROR: invalid byte sequence for encoding "UTF8": 0x00\n  Where: unnamed portal parameter $2` (`22021`).
- **Go `rt/jdbc`:** Rejects client-side without touching the server with `Zero bytes may not occur in string parameters.` (`22021`), causing both the message and the wire transcript (10 entries vs Spring's 11) to diverge.

#### M4. BC `java.sql.Date.ToString()` formats negative years wrongly (`jdbc/review-localdate-pre1582`) — **Measured**
- **Where:** [`rt/jdbc/javatypes.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/javatypes.go) (`Date.ToString`, listed in `rt/jdbc/README.md` as "Sourced, no fixture").
- **Scenario:** `jdbc/review-localdate-pre1582`, step `read-ld-25` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-localdate-pre1582.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-localdate-pre1582.json)). Inserts `LocalDate.of(-44, 3, 15)` (`0045-03-15 BC`).
- **Spring/Java:** `rs.getDate(1).toString()` returns `"0045-03-15"` (historical BC year without sign; `getLocalDate` returns `"-0044-03-15"`).
- **Go `rt/jdbc`:** `rs.GetDate(1).ToString()` returns `"-044-03-15"` (proleptic negative 3-digit year).
- *(Pre-1582 proleptic Gregorian dates `1582-10-15`, `1582-10-04`, `1500-02-28`, `1000-01-01`, and `0001-01-01` all matched cleanly.)*

#### M5. `hikari.schema` + `hikari.connection-init-sql` combined into one multi-statement Sync with leading space (`jdbc/review-datasource-pool-options`) — **Measured**
- **Where:** [`rt/jdbc/datasource.go:332`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/datasource.go#L332) (`initSQL = ... + "; " + initSQL`).
- **Scenario:** `jdbc/review-datasource-pool-options` ([Spring fixture](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures/jdbc/review-datasource-pool-options.json), [Go dump](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/go-mismatches/jdbc/review-datasource-pool-options.json)).
- **Spring/HikariCP:** Sends `SET SESSION search_path TO 'public'` and `SET work_mem = '8MB'` as separate executions without leading whitespace.
- **Go `rt/jdbc`:** Concatenates them with `"; "`, putting `" SET work_mem = '8MB'"` (with a leading space) in the PostgreSQL transcript.

#### M6. `CannotGetJdbcConnectionException` missing Spring's `(String, SQLException)` constructor in model — **Measured**
- **Where:** [`packs/models/spring-jdbc.yaml:566`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-jdbc.yaml#L566).
- **Evidence:** `TestReviewJdbcTxTranslate` (`review_translate_probe_test.go`) on `new CannotGetJdbcConnectionException("boom", sqlEx)` emitted:
  `unmodelled-member: constructor org.springframework.jdbc.CannotGetJdbcConnectionException(Ljava/lang/String;Ljava/sql/SQLException;)V has no pack model entry`.
- `spring-jdbc.yaml` reused `*throwable` (`(String, Throwable)`), which does not match Spring 6.2.19's actual `(String, SQLException)` descriptor.

---

### LOW (Minor Formatting, Bit Pattern, and Model-Metadata Gaps)

#### L1. `Unsupported Types value` number formatting (`jdbc/review-sql-parameter-value-scale`) — **Measured**
- Step `timetz-offsettime` (`Types.TIME_WITH_TIMEZONE` = `2013`): Spring/pgjdbc uses `MessageFormat` (`"Unsupported Types value: 2,013"`); Go prints `"Unsupported Types value: 2013"`.

#### L2. Canonical `NaN` bit pattern (`jdbc/review-resultset-extra`) — **Measured**
- Step `float-specials`: Java `Double.doubleToLongBits(NaN)` is `7ff8000000000000`; Go's `math.NaN()` / `jdbctest/encode.go` emits `7ff8000000000001`.

#### L3. Minor model omissions & `supers:` gaps (`packs/models/spring-jdbc.yaml`) — **Sourced**
- `java/sql/PreparedStatement` omits `supers: [java/sql/Statement]`.
- `java/sql/Timestamp`, `java/sql/Date`, and `java/sql/Time` omit `supers: [java/util/Date]`.
- `BatchUpdateException.getUpdateCounts` and `IncorrectResultSetColumnCountException.getExpectedCount`/`getActualCount` are implemented in `rt/jdbc` but omitted from `spring-jdbc.yaml`.
- `GetObjectClass` (`rt/jdbc/resultset.go`) does not handle `infinity`/`-infinity` for `LocalDate`/`LocalDateTime`/`OffsetDateTime`, nor `java.time.OffsetTime`.

---

## 4. Complete Inventory of 31 New Adversarial Scenarios

All 31 scenarios were added to a scratch copy of the recorder ([`ReviewTxService.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/ReviewTxService.java), [`ReviewScenarios.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/ReviewScenarios.java)), recorded from real Spring Boot 3.5.16 + PostgreSQL 16.15 ([`spring-fixtures/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/spring-fixtures)), and executed against `rt/tx` and `rt/jdbc` ([`review_tx_scenarios_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/review_tx_scenarios_test.go), [`review_jdbc_scenarios_test.go`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/review_jdbc_scenarios_test.go)).

### Transaction Scenarios (`rt/tx` — 11/12 exact match, 1 bug)
| Scenario | Status | Notes |
|---|---|---|
| `tx/review-requires-new-in-nested-in-required` | **PASS** | 3-level nesting with failures caught and uncaught at every level; exact commit/rollback/savepoint/wire match |
| `tx/review-rollback-only-unexpected` | **PASS** | Inner `REQUIRED` marks rollback-only, outer returns normally -> `UnexpectedRollbackException` + `ROLLBACK` on wire; also checked exception overridden by global rollback-only |
| `tx/review-rollback-rules-specificity` | **PASS** | `noRollbackFor` subclass of `rollbackFor`, `rollbackFor` subclass of `noRollbackFor`, same-class tie-breaker (rollback wins), pattern/name matching |
| `tx/review-template-checked-exception` | **PASS** | Sneaky-thrown checked exception in `TransactionTemplate.execute` / `executeWithoutResult` rolls back and wraps in `UndeclaredThrowableException` |
| `tx/review-sync-writes-after-commit-and-completion` | **PASS** | JDBC writes in `afterCommit`, `afterCompletion` (commit & rollback), `beforeCommit` calling `setRollbackOnly()`, peer visibility |
| `tx/review-pool-state-restoration` | **PASS** | Isolation, read-only, and auto-commit restored on pooled connection reuse, including raw dirty `Connection` |
| `tx/review-two-threads-interleaving` | **PASS** | Two concurrent threads on pools of size 1 and 2; connection reuse and isolation verified |
| `tx/review-timeout-between-statements` | **PASS** | Timeout expiring between statements -> `TransactionTimedOutException`; `timeout=0` behaviour |
| `tx/review-default-timeout-manager` | **PASS** | `spring.transaction.default-timeout=1` applied across transactions |
| `tx/review-commit-exception` | **PASS** | Commit failure with plain `DataSourceTransactionManager` vs `JdbcTransactionManager` and `rollbackOnCommitFailure=true` |
| `tx/review-sync-ordering-and-edge` | **PASS** | Sync registration order, `Ordered` sorting, duplicate registration, unmodifiable list, suspend/resume order |
| `tx/review-savepoint-release-order` | **FAIL (C4)** | `ReleaseSavepoint` swallows `25P02` instead of throwing `TransactionSystemException` |

### JDBC Scenarios (`rt/jdbc` — 7/19 exact match, 9 bugs, 3 non-bug / documented-refusal diffs)
| Scenario | Status | Notes |
|---|---|---|
| `jdbc/review-null-args-every-type` | **PASS** | All 32 `java.sql.Types` null arguments match PG `pg_typeof` and wire binds |
| `jdbc/review-named-in-lists` | **PASS** | Empty, singleton, multi, `Set`, nested tuples `(a, b) IN (:pairs)`, typed `SqlParameterValue` |
| `jdbc/review-named-and-positional-parsing` | **PASS** | Named params inside quotes, `--`/`/* */` nested comments, `::` casts, PG JSONB `?`/`??`/`?|`/`?&` with positional params |
| `jdbc/review-query-for-object-null-primitives` | **PASS** | Null columns into every primitive (`int`, `long`, `boolean`, `double`, etc.) and wrapper (`Integer`, `Long`, etc.) |
| `jdbc/review-bigdecimal-scale` | **PASS** | `BigDecimal` scale preserved through `numeric`, `numeric(10,4)`, `numeric(10,0)`, negative scale, trailing zeros |
| `jdbc/review-generated-keys-multi` | **PASS** | Multi-column and multi-row generated keys (`getKeyList`, `getKeys`, `getKey` failure on multi-row) |
| `jdbc/review-rowmapper-and-extractor-edge` | **PASS** | Throwing `RowMapper` (unchecked & `SQLException`), early-stopping `ResultSetExtractor`, `RowCallbackHandler` |
| `jdbc/review-batch-large-260` | **FAIL (C1)** | Auto-commit 260-row batch failing at index 257 commits **256** rows in Go vs **255** in Spring |
| `jdbc/review-statement-settings` | **FAIL (H1)** | `setQueryTimeout(1)` & `setFetchSize(1)` are silent no-ops (`setMaxRows(1)` fails loudly as documented) |
| `jdbc/review-timestamps-dst-epoch-future` | **FAIL (H2)** | DST spring-forward gap `2024-03-10 02:30:00` (`America/New_York`): Go `getTimestamp` returns `01:30:00` vs Spring's `03:30:00` |
| `jdbc/review-sql-parameter-value-scale` | **FAIL (H3, L1)** | `Types.NVARCHAR` & `Types.NCLOB` silently succeed in Go vs `SQLFeatureNotSupportedException` in Spring; `2013` vs `2,013` formatting |
| `jdbc/review-bytea-and-strings` | **FAIL (H4, M3)** | Non-BMP `😀` -> `Character` returns `'\uf600'` vs `ConversionFailedException`; embedded `\x00` rejected client-side with obsolete message |
| `jdbc/review-query-list-map-labels` | **FAIL (H5)** | `findColumn("X")` on `SELECT 1 AS x, 2 AS "X"` returns `2` vs Spring's `1` |
| `jdbc/review-batch-failure-tx-and-autocommit` | **FAIL (M2)** | `BatchUpdateParameterized` exposes raw `BatchUpdateException` instead of `AggregatedBatchUpdateException` |
| `jdbc/review-localdate-pre1582` | **FAIL (M4)** | BC `java.sql.Date.toString()` returns `"-044-03-15"` vs Spring's `"0045-03-15"` |
| `jdbc/review-datasource-pool-options` | **FAIL (M5)** | `hikari.schema` + `connection-init-sql` sends `" SET work_mem = '8MB'"` (leading space, combined Sync) |
| `jdbc/review-resultset-extra` | **DIFF (L2 + doc refusal)** | `money`/`interval` `getObject` refuse loudly as documented; `NaN` bit pattern `7ff8000000000001` vs `7ff8000000000000` |
| `jdbc/review-real-exceptions` | **DIFF (non-bug noise)** | All 6 real PG exceptions (`40001` `CannotAcquireLockException`, `40P01` `PessimisticLockingFailureException`, `55P03` `UncategorizedSQLException`, `57014` `QueryTimeoutException`, `57P01` -> `Connection is closed` -> `TransactionSystemException`) matched exact exception class & SQLState; diff is only dynamic PG PID/XID numbers in deadlock detail and 2-thread transcript interleaving order |
| `jdbc/review-client-edge-cases` | **DIFF (test-input only)** | All 12 `JdbcClient` edge-case steps matched behaviourally; diff is `ArrayList` vs `List12` because our Go test passed `java.NewArrayList` where Java used `List.of(1, 2)` |

---

## 5. Audit of "Sourced (no fixture)" Items

Both [`rt/jdbc/README.md`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/jdbc/README.md) and [`rt/tx/README.md`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx/README.md) list areas ported from source without fixtures. Our adversarial tests specifically targeted them and found that **several of those unpinned areas contain real bugs** (*judgement + measured*):

- **`batchSyncEvery = 256` (`rt/jdbc/internal/pgwire/statement.go:17`):** **WRONG (C1, measured)** — commits 256 rows instead of 255 on auto-commit batch failure. Must be fixed and pinned by a fixture.
- **BC `Date.ToString` (`rt/jdbc/javatypes.go`):** **WRONG (M4, measured)** — formats `-044-03-15` instead of `0045-03-15`. Must be fixed and pinned.
- **Exception translator SQLState map (for states not hit by maker fixtures):** **MOSTLY RIGHT, 1 NOTABLE VERIFICATION (measured)** — real PostgreSQL `40001`, `40P01`, `55P03`, `57014`, `57P01` all translated identically to Spring 6.2.19 in `jdbc/review-real-exceptions`. (Notably, PG `40P01` translates to `PessimisticLockingFailureException` and `40001` to `CannotAcquireLockException` in Spring 6.2.19's `SQLErrorCodeSQLExceptionTranslator`/`SQLExceptionSubclassTranslator`, matching `rt/jdbc`.)
- **Savepoint release error handling (`rt/jdbc/holder.go:252`):** **WRONG (C4, measured)** — unconditionally ignores all errors instead of only `3B001`/`SQLFeatureNotSupportedException`.
- **`PreparedStatement` / `Statement` setter stubs (`SetQueryTimeout`, `SetFetchSize`):** **WRONG (H1, measured)** — silent no-ops while exposed in the model YAML.
- **`GetObjectClass` for `infinity`/`-infinity` and `OffsetTime`:** **INCOMPLETE (L3, sourced)** — unpinned and missing.
- **Hikari pool lifecycle / eviction / `idleTimeout` / `maxLifetime` / `keepaliveTime` (`rt/jdbc/internal/pgwire/pool.go`):** **JUDGEMENT: ACCEPTABLE RISK** for non-timed queries if documented as unpinned, *except* `hikari.initialization-fail-timeout` should not silently be in `noEffectKeys`.

---

## 6. Model Files & Witness Audit (`packs/models/spring-{jdbc,tx}.yaml`)

1. **`jago witness` & `jago candidates` on `recorder.jar` (Measured):**
   - Built `recorder.jar` (Spring Boot 3.5.16) and ran `jago witness` against PostgreSQL 16.15 ([`witness-facts.json`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-jdbc/witness-facts.json)).
   - `jago candidates` reported `agree_registered: 79`, `jago_registers_spring_does_not: null`, `spring_registers_jago_guard_denied: null`.
   - All 3 opaque JDBC/SQL conditions (`PooledDataSourceCondition`, `EmbeddedDatabaseCondition`, `SqlInitializationModeCondition`) matched `rt/jdbc/conditions.go`.
   - Verified all 6 `@Bean` declared return types via `javap` on `spring-boot-autoconfigure-3.5.16.jar`: `HikariDataSource`, `JdbcTemplate`, `NamedParameterJdbcTemplate`, `JdbcClient`, `DataSourceTransactionManager`, `TransactionTemplate` — all 6 match `beans:` in `spring-jdbc.yaml` and `spring-tx.yaml`.
2. **Go-side template/signature/thread audit (`review_models_deep_test.go`, Measured):**
   - Verified every modelled Go method/function exists with matching arity, void vs non-void return shape, and `thread: true` <-> `*java.Thread` parameter alignment across all 300+ entries: **0 mismatches** on those checks.
   - Confirmed `beans:` constructors, `fallible: true`, `close: Close`, and `conditions:` signatures match `rt/jdbc` and `rt/tx`.
3. **JVM descriptor audit via `javap -p -s` (Measured):**
   - 0 missing classes across both YAML files.
   - **1 real descriptor bug (M6):** `CannotGetJdbcConnectionException` lacks `<init>(Ljava/lang/String;Ljava/sql/SQLException;)V`.
   - Harmless YAML anchor sharing puts `<init>`/`getDataSource`/`getJdbcTemplate` on `JdbcOperations`/`NamedParameterJdbcOperations` and setters on `TransactionDefinition` (never resolved by javac on interfaces).
4. **End-to-end `jago` translation + `go build` (`review_translate_probe_test.go` & `review_translate_wide_probe_test.go`, Measured):**
   - `WideProbe` (exercising `JdbcTemplate`, `NamedParameterJdbcTemplate`, `JdbcClient`, `MapSqlParameterSource`, `SqlParameterValue`, `GeneratedKeyHolder`, `DefaultTransactionDefinition`, `PlatformTransactionManager`, `TransactionSynchronization`, `TransactionSynchronizationManager`, `TransactionTemplate`) translated with **0 diagnostics** and **built cleanly**.
   - `Probe` (exercising the 13 exception-accessor methods) **failed `go build` on every single one (C2)**.

---

## Required Changes for Acceptance

To earn an `ACCEPT`, the maker must fix the following and add real Spring-recorded fixtures pinning every fix:

1. **Fix `batchSyncEvery` / batch flushing in `rt/jdbc/internal/pgwire/statement.go` (C1)** so a 260-row auto-commit batch failing at index 257 commits 255 rows and returns the same `updateCounts` as pgjdbc 42.7.11; add a recorded fixture covering `>255` rows.
2. **Fix all 13 exception-accessor templates across `packs/models/spring-jdbc.yaml` and `packs/models/spring-tx.yaml` (C2)** (either give each exception class with extra methods a subtype interface embedding `java.Throwable` as `jdk-util.yaml` does for `PatternSyntaxException`, or type-assert `$recv` in the template) AND add a real `internal/translate` + `go build` test covering them. Also add `CannotGetJdbcConnectionException(String, SQLException)` (M6).
3. **Fix `rt/jdbc/datasource.go` relaxed key canonicalisation (C3)** so `NewDataSource(env)` canonicalises keys returned by real `rt/config.Environment.Sub("spring.datasource")` (camelCase, snake_case, and dot-separated env-var spellings) before checking `knownDataSourceKeys`/`knownHikariKeys`/`noEffectKeys`, and add tests using real `rt/config.Load`.
4. **Fix `ReleaseSavepoint` in `rt/jdbc/holder.go` (C4)** to ignore only `SQLFeatureNotSupportedException` / SQLState `3B001` (matching Spring's `JdbcTransactionObjectSupport.releaseSavepoint`) and throw `TransactionSystemException` on other errors such as `25P02`; add a recorded fixture.
5. **Remove silent no-ops on `Statement.setQueryTimeout` and `Statement.setFetchSize` (H1):** either implement them faithfully (verified against Spring fixtures) or make them fail loudly with `UnsupportedOperationException` (matching `setMaxRows`) so `default-deny` is honoured.
6. **Fix DST spring-forward gap handling in `rt/jdbc/resultset.go` `GetTimestamp` (H2)** so non-existent local timestamps in a DST gap shift forward to match Java's `GregorianCalendar` / pgjdbc instead of Go's `time.Date` backward shift; add a recorded fixture.
7. **Fix `Types.NVARCHAR`/`Types.NCLOB` (H3)** to fail with `SQLFeatureNotSupportedException` (`0A000`) like pgjdbc 42.7.11 (or refuse loudly), **fix non-BMP `String` -> `Character` conversion (H4)** to check UTF-16 length (`len(utf16.Encode(...)) == 1`) and throw `ConversionFailedException`, and **fix `ResultSet.findColumn` (H5)** to match pgjdbc's first-case-insensitive-match rule.
8. **Close startup refusal holes (M1):** reject unknown keys under `spring.transaction.*` and `spring.jdbc.*` via `Sub`, handle `spring.transaction.default-timeout=0` / sub-second values and case-insensitive `rollback-on-commit-failure` consistently with Spring Boot, reject or implement `loginTimeout` and `disableColumnSanitiser=true` in `pgwire/url.go`, and document or refuse every key in `noEffectKeys`.
9. **Fix medium fidelity issues (M2–M5):** wrap multi-batch failures in `AggregatedBatchUpdateException` in `BatchUpdateParameterized` (M2), let PostgreSQL reject embedded NUL bytes on the wire instead of using the obsolete client-side message (M3), fix BC `java.sql.Date.ToString()` (M4), and send `hikari.schema` and `hikari.connection-init-sql` as separate statements without a leading space (M5).
