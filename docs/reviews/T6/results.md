# T6 Seeded-Defect Evaluation Results

- **Plan fixed at:** `2026-12-10T10:23:47+11:00` (before any oracle run; see [plan.md](plan.md); never modified or tuned after seeing results)
- **Seeder:** Gemini 4 Neon (independent of the oracle maker)
- **Evaluated oracles:**
  1. **First oracle (`c67f1ea`)** — evaluated before the T2 repair commits (reports in [reports/c67f1ea/](reports/c67f1ea/)).
  2. **Final oracle (`de182f5b`, master `94aae46f`)** — evaluated after T2 passed its third independent review ([../T2-review-round3.md](../T2-review-round3.md); reports in [reports/de182f5b/](reports/de182f5b/)).

---

## What Changed Between First Oracle (`c67f1ea`) and Final Oracle (`de182f5b`)

| Variant | Kind | First Oracle (`c67f1ea`) | Final Oracle (`de182f5b`) | What Changed |
|---|---|---|---|---|
| `sql-drop-order-by-list` | SQL / ordering | **SURVIVED** | **DETECTED** | Default `sqlMode` changed from `writes` to `exact`; `list-accounts` now compares the plain `SELECT` text and flags the dropped `ORDER BY id` directly on `sql` (`/sql`). |
| `time-shifted-timezone` | time / timezone | **SURVIVED** | **DETECTED** | Generated instants are now bounded to `[step.start, firstSighting]` (`RuleSeen`) instead of masked for token class only; all 12 transfer cases now fail on `http`, `sql`, `message`, and `state`. |
| `rollback-separate-tx-transfer` | `missing-rollback` | **DETECTED** (side effect, `FAIL` in ~6m) | **UNJUDGED / `ERROR`** (`timeouts.settleMax`, aborted after `transfer-ok`) | On `c67f1ea`, `requestTimeout: 30s` + fixed `settle: 300ms` recorded HTTP `timed out` (`FAIL`, `exit 1`). On `de182f5b`, `requestTimeout: 600s` + `settleMax: 600s` waited 1237.6s on `transfer-ok` alone and exited `ERROR` (`1 statements in flight`, `exit 2` — still never a pass, but 20.6m per hanging case). |
| `tenant-missing-predicate-get` | `wrong-tenant` | **DETECTED** (2 cases) | **DETECTED** (8 cases) | Default `sqlMode: exact` catches the dropped `tenant = $1` predicate on all 8 cases that call `GET /accounts/{id}`, even when the caller reads its own tenant's account. |
| `dupmsg-before-and-after-commit` | `duplicate-message` | **DETECTED** (6 cases; 5 masked by 3s Kafka timeout) | **DETECTED** (11 cases) | `TransferEvents.afterSingletonsInstantiated()` warm-up and raised producer timeouts eliminated the 3s metadata timeout that had accidentally dropped the first send on 5 cases. |
| `stale-no-evict-on-write`, `stale-evict-before-commit`, `tenant-cache-key-unscoped`, `sec-permit-admin-user` | cache / tenant / security | **DETECTED** (`http` + `sql` `/reads`) | **DETECTED** (`http` + exact `sql` & `tx` items) | Under `sqlMode: exact`, missing/extra reads now surface as concrete `sql` statement and `tx` read-transaction diffs rather than only read-count deltas. |
| `stale-evict-only-from` | `stale-read` | **SURVIVED** | **SURVIVED** | Unchanged: suite still does not warm recipient `a2` in cache before transferring `a1 -> a2`. |
| `err-extra-response-header` | `changed-error-mapping` | **SURVIVED** (`info=6`) | **SURVIVED** (`info=6`) | Unchanged: non-contract response header `X-Error-Code` is still recorded only in `info`, never fails. |
| `num-float64-arithmetic` | numeric precision | **SURVIVED** | **SURVIVED** | Unchanged: strict numeric scale is now checked, but every accepted suite amount (`30`, `12.5`, `10`, `5`, `25`, `60`, `50`) is exact in binary64 and formatted at scale 2. |
| `sec-permit-get-accounts` | security | **SURVIVED** | **SURVIVED** | Unchanged: `unauthenticated` still sends `auth: none` only to `POST /transfers` and sends wrong Basic credentials to `GET /accounts`. |
| **False alarms across all runs** | reliability | **26+ load-induced false alarms** (Kafka 3s metadata timeout, 1 HTTP timeout, 1 hold flip) | **0 false alarms** across `unmodified-copy` and all 34 completed variants | Kafka metadata warm-up, `broker-down` `downAfter: 180s`, `concurrent-held` `awaitLockWait: 1`, generous deadlines, and sequential execution eliminated every false alarm. |

No variant detected by the first oracle regressed to `SURVIVED` under the final oracle.

---

## Final oracle (`de182f5b`, master `94aae46f`)

### Summary by Name (`de182f5b`)

- **Baseline control (`unmodified-copy`):** **PASS** (`24 passed, 0 failed, 0 errors`, `0 info`, `0 false alarms`; reference + 2 control runs for `noise.json` had `0` reproducibility errors; `selfcheck` passed `525/525` checks).
- **Detected variants (`de182f5b`):**
  - `missing-rollback`: `rollback-no-transactional`, `rollback-swallow-overdraft`, `rollback-checked-exception`
  - `wrong-tenant`: `tenant-missing-predicate-get`, `tenant-cache-key-unscoped`, `tenant-wrong-stamp-entry`, `tenant-risk-hardcoded`
  - `duplicate-message`: `dupmsg-send-twice`, `dupmsg-before-and-after-commit`, `dupmsg-after-completion`, `dupmsg-two-partitions`
  - `stale-read`: `stale-no-evict-on-write`, `stale-evict-before-commit`
  - `changed-error-mapping`: `err-wrong-status`, `err-different-message`, `err-leak-exception-field`
  - Other production defects: `math-off-by-one-cent`, `math-overdraft-boundary`, `num-round-instead-of-reject`, `conc-missing-for-update`, `sql-drop-order-by-list`, `sql-extra-read-query`, `outbound-skip-risk-call`, `sec-permit-admin-user`, `http-drop-x-frame-options`, `http-drop-location-header`, `time-shifted-timezone`, `tx-isolation-repeatable-read`, `msg-wrong-kafka-key`, `idemp-blind-retry-on-tx-error`
- **Survived variants (`de182f5b`):**
  - `stale-read`: `stale-evict-only-from`
  - `changed-error-mapping`: `err-extra-response-header`
  - Other production defects: `num-float64-arithmetic`, `sec-permit-get-accounts`
- **Unjudged / `ERROR` variant (`de182f5b`):**
  - `missing-rollback`: `rollback-separate-tx-transfer` (self-deadlocks inside PostgreSQL on every transfer, hitting `requestTimeout: 600s` + `timeouts.settleMax: 600s` = `1237.6s ERROR` on `transfer-ok`; aborted after `transfer-ok` rather than running ~8h of identical hangs; partial log saved at [reports/de182f5b/rollback-separate-tx-transfer.partial.txt](reports/de182f5b/rollback-separate-tx-transfer.partial.txt)).

### Patch Rebase Accounting (`c67f1ea` → `de182f5b`)

Between `c67f1ea` and `de182f5b`, five Java files in `oracle/fixture/ledger/` changed (`ErrorMapping.java` added a warning log in `storage`; `LedgerStore.java` added `ledger.list-order` in `listAccounts`; `RiskClient.java` raised timeouts and added error logging; `TransferEvents.java` added Kafka metadata warm-up and `publish(Transfer)`; `TransferService.java` added negative-control properties `clockSkew`, `clockUnit`, `idGenerator`, `creditFirst`). Every defect stayed identical in semantics, and all 35 remained expressible:

- **Byte-identical to `c67f1ea` (6):** `tenant-cache-key-unscoped`, `sec-permit-admin-user`, `sec-permit-get-accounts`, `http-drop-x-frame-options`, `http-drop-location-header`, `idemp-blind-retry-on-tx-error`.
- **Context-rebased onto `de182f5b` (9 — original `.patch` fails `patch --dry-run`, kept beside `.repaired.patch`):**
  - `rollback-separate-tx-transfer` (`TransferService` constructor gained 4 `@Value` parameters)
  - `dupmsg-after-completion` (`TransferService.transfer` gained `newId(...)` and `if (creditFirst)` around `insertEntry`)
  - `err-leak-exception-field` (`ErrorMapping.storage` gained `LoggerFactory.getLogger(...).warn(...)`)
  - `math-off-by-one-cent`, `num-round-instead-of-reject`, `num-float64-arithmetic` (`TransferService.java` import/context lines around `insertEntry` and `BigDecimal`)
  - `sql-drop-order-by-list` (`LedgerStore.listAccounts` wrapped the query in `new ArrayList<>(...)`)
  - `sql-extra-read-query`, `time-shifted-timezone` (`TransferService.transfer` changed `Instant.now().truncatedTo(ChronoUnit.MICROS)` to `Instant.now().plus(clockSkew).truncatedTo(clockUnit)` and already imported `java.time.Duration`)
- **Line-offset-adjusted copies (20 — original `.patch` still applies with offset, clean zero-fuzz `.repaired.patch` also saved beside original):** `rollback-no-transactional`, `rollback-swallow-overdraft`, `rollback-checked-exception`, `tenant-missing-predicate-get`, `tenant-wrong-stamp-entry`, `tenant-risk-hardcoded`, `dupmsg-send-twice`, `dupmsg-before-and-after-commit`, `dupmsg-two-partitions`, `stale-no-evict-on-write`, `stale-evict-only-from`, `stale-evict-before-commit`, `err-wrong-status`, `err-different-message`, `err-extra-response-header`, `math-overdraft-boundary`, `conc-missing-for-update`, `outbound-skip-risk-call`, `tx-isolation-repeatable-read`, `msg-wrong-kafka-key`.

### Full Variant Table (`de182f5b`)

*Evidence kind: measured (sequential `jago-oracle replay` runs, one stack at a time, against reference and 2-control noise recorded from `oracle/fixture/ledger/stand-jvm.yaml` at `de182f5b`, master `94aae46f`).*

| Variant | Kind | Patch (`de182f5b`) | Verdict (`de182f5b`) | First Difference (Case / Operation / Channel & Path) | Right Place? | Notes |
|---|---|---|---|---|---|---|
| `unmodified-copy` | baseline | — | **PASS** | — (`24p / 0f / 0e`, `0 info`) | — | Zero differences against reference. |
| `rollback-no-transactional` | `missing-rollback` | [rebased](variants/rollback-no-transactional.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `sql` `0:transfer/tx` (`tx1` → `tx1 (autocommit)`), `tx` `/implicit` (`false` → `true`), `peer` `/fired` (`true` → `false`); `transfer-insufficient-funds`: `http` `2:balance/body/value/balance` (`5.0` → `-5.0`), `tx` `/outcome`, `state`, `peer` (13 cases) | Yes | Cleanly caught as autocommit statements and committed overdraft writes; 0 false alarms. |
| `rollback-swallow-overdraft` | `missing-rollback` | [rebased](variants/rollback-swallow-overdraft.repaired.patch) | **DETECTED** | `transfer-insufficient-funds` (`POST /transfers`): `http` `0:overdraw/status` (`409` → `201`), `tx` `/outcome`, `message`, `state`, `peer`; `concurrent-held` (`POST /transfers`): same 5 channels (2 cases) | Yes | Caught on all 5 affected channels in both overdraft cases. |
| `rollback-checked-exception` | `missing-rollback` | [rebased](variants/rollback-checked-exception.repaired.patch) | **DETECTED** | `transfer-insufficient-funds` (`POST /transfers`): `http` `2:balance/body/value/balance` (`5.0` → `-5.0`), `tx` `0:overdraw/outcome` (`rollback` → `commit`), `state`, `peer`; `concurrent-held`: `tx`, `state`, `peer` (2 cases) | Yes | `0:overdraw` returned identical HTTP 409, yet `tx`, `state`, `peer`, and subsequent read caught the committed overdraft cleanly. |
| `rollback-separate-tx-transfer` | `missing-rollback` | [rebased](variants/rollback-separate-tx-transfer.repaired.patch) | **UNJUDGED (`ERROR`)** | `transfer-ok` (`POST /transfers`): `1237.6s ERROR: the service was still active after 10m0s (timeouts.settleMax): 1 statements in flight` (partial log) | Side effect (`ERROR`) | `REQUIRES_NEW` `INSERT INTO transfers` self-deadlocks against outer `FOR UPDATE` on `accounts`. Under `de182f5b`'s `requestTimeout: 600s` + `settleMax: 600s`, each hanging transfer takes 20.6m and ends in `ERROR` (`exit 2`, never a pass); aborted after `transfer-ok`. |
| `tenant-missing-predicate-get` | `wrong-tenant` | [rebased](variants/tenant-missing-predicate-get.repaired.patch) | **DETECTED** | `get-account` (`GET /accounts/{id}`): `http` `1:other-tenant/status` (`404` → `200`), `sql` `0:own/sql` (`WHERE tenant = $1 AND id = $2` → `WHERE id = $1`) (8 cases) | Yes | Caught on all 8 cases reading an account via exact SQL, plus HTTP 200 vs 404 on `get-account` and `cache-tenant-isolation`. |
| `tenant-cache-key-unscoped` | `wrong-tenant` | [patch](variants/tenant-cache-key-unscoped.patch) | **DETECTED** | `cache-tenant-isolation` (`GET /accounts/{id}`): `http` `1:t2-asks/status` (`404` → `200`), `sql` `1:t2-asks` (missing read), `tx` `1:t2-asks` (missing read tx) (1 case) | Yes | Pinpointed exclusively on `cache-tenant-isolation`. |
| `tenant-wrong-stamp-entry` | `wrong-tenant` | [rebased](variants/tenant-wrong-stamp-entry.repaired.patch) | **DETECTED** | `transfer-cross-tenant` (`POST /transfers`): `sql` `2:own-tenant-t2/params/0` (`text:t2` → `text:t1`), `state` `table entries/row/tenant` (`text:t2` → `text:t1`) (1 case) | Yes | Zero false alarms; caught solely on `t2`'s `entries` bind and DB row even though no HTTP endpoint reads `entries`. |
| `tenant-risk-hardcoded` | `wrong-tenant` | [rebased](variants/tenant-risk-hardcoded.repaired.patch) | **DETECTED** | `transfer-cross-tenant` (`POST /transfers`): `outbound` `1:from-other-tenant/headers/X-Tenant-Id` (`t2` → `t1`) (1 case) | Yes | Zero false alarms; caught exclusively on `outbound` for `t2`. |
| `dupmsg-send-twice` | `duplicate-message` | [rebased](variants/dupmsg-send-twice.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `message` (extra item) (9 cases) | Yes | Caught on all 9 committed-transfer cases. |
| `dupmsg-before-and-after-commit` | `duplicate-message` | [rebased](variants/dupmsg-before-and-after-commit.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `message` (extra item) (11 cases) | Yes | Caught on all 9 committed transfers plus `commit-dropped` and `commit-ack-lost` (phantom pre-commit message). |
| `dupmsg-after-completion` | `duplicate-message` | [rebased](variants/dupmsg-after-completion.repaired.patch) | **DETECTED** | `transfer-insufficient-funds` (`POST /transfers`): `message` (unexpected item); also `commit-dropped`, `commit-ack-lost`, `concurrent-held` (4 cases) | Yes | Happy paths matched 1-to-1; caught cleanly on all 4 rollback / uncertain-commit cases. |
| `dupmsg-two-partitions` | `duplicate-message` | [rebased](variants/dupmsg-two-partitions.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `message` `/partition` (`2` → `0`) and extra item (9 cases) | Yes | Caught on all 9 committed-transfer cases. |
| `stale-no-evict-on-write` | `stale-read` | [rebased](variants/stale-no-evict-on-write.repaired.patch) | **DETECTED** | `stale-read` (`GET /accounts/{id}`): `http` `3:after-from/body/value/balance` (`75.0` → `100.0`), `sql` `3:after-from/params/1`, `tx` `3:after-from/step` (1 case) | Yes | Caught on stale HTTP balance, missing DB read, and missing read tx. |
| `stale-evict-only-from` | `stale-read` | [rebased](variants/stale-evict-only-from.repaired.patch) | **SURVIVED** | — (`24p / 0f / 0e`, `0 info`) | — | No suite case warms recipient `a2` in cache before transferring to it. |
| `stale-evict-before-commit` | `stale-read` | [rebased](variants/stale-evict-before-commit.repaired.patch) | **DETECTED** | `commit-ack-lost` (`POST /transfers`): `http` `2:balance-cached/body/value/balance` (`100.0` → `70.0`), `sql` `3:balance-uncached/params/1`, `tx` `3:balance-uncached/step` (1 case) | Yes (subtle) | Zero false alarms; caught exclusively on `commit-ack-lost` where pre-commit eviction runs even though `afterCommit` does not. |
| `err-wrong-status` | `changed-error-mapping` | [rebased](variants/err-wrong-status.repaired.patch) | **DETECTED** | `transfer-risk-rejected` (`POST /transfers`): `http` `0:transfer/status` (`422` → `400`) (1 case) | Yes | Zero false alarms; caught precisely on status code. |
| `err-different-message` | `changed-error-mapping` | [rebased](variants/err-different-message.repaired.patch) | **DETECTED** | `transfer-invalid` (`POST /transfers`): `http` `5:malformed/body/value/message` (`malformed request body` → `invalid JSON payload`) (1 case) | Yes | Caught precisely on error message text. |
| `err-leak-exception-field` | `changed-error-mapping` | [rebased](variants/err-leak-exception-field.repaired.patch) | **DETECTED** | `commit-dropped` (`POST /transfers`): `http` `0:transfer/body/value/exception` (`null` → `TransactionSystemException`); `commit-ack-lost`: same (2 cases) | Yes | Caught on both storage-failure cases. |
| `err-extra-response-header` | `changed-error-mapping` | [rebased](variants/err-extra-response-header.repaired.patch) | **SURVIVED** | — (`24p / 0f / 0e`, `6 info` entries on `X-Error-Code`) | — | Non-contract response header `X-Error-Code` is recorded only in `info` and never fails. |
| `math-off-by-one-cent` | business logic | [rebased](variants/math-off-by-one-cent.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `http` `4:balance-to/body/value/balance` (`130.0` → `129.99`), `sql` `0:transfer/params/0` (`num:130.00` → `num:129.99`), `state` (`num:130.00` → `num:129.99`) (12 cases) | Yes | Caught across `http`, `sql`, and `state` on all 12 transfer cases. |
| `math-overdraft-boundary` | business logic | [rebased](variants/math-overdraft-boundary.repaired.patch) | **DETECTED** | `transfer-exact-balance` (`POST /transfers`): `http` `0:transfer/status` (`201` → `409`), `tx` `/outcome`, `message`, `state` (1 case) | Yes | Caught cleanly on the boundary case. |
| `num-round-instead-of-reject` | numeric precision | [rebased](variants/num-round-instead-of-reject.repaired.patch) | **DETECTED** | `transfer-invalid` (`POST /transfers`): `http` `3:too-precise/status` (`400` → `201`), `sql`, `tx`, `message`, `outbound`, `state` (1 case) | Yes | Zero false alarms; caught across all 6 channels on `3:too-precise`. |
| `num-float64-arithmetic` | numeric precision | [rebased](variants/num-float64-arithmetic.repaired.patch) | **SURVIVED** | — (`24p / 0f / 0e`, `0 info`) | — | Every accepted transfer amount in `suite.yaml` is exact in IEEE 754 binary64 and formatted at scale 2. |
| `conc-missing-for-update` | concurrency | [rebased](variants/conc-missing-for-update.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `sql` `0:transfer/sql` (missing `FOR UPDATE`), `tx` `/effects/0` (`LOCK accounts` → `READ accounts`), plus lost update on `concurrent-held` (13 cases) | Yes | Caught directly on every transfer plus lost update on `concurrent-held`. |
| `sql-drop-order-by-list` | SQL / ordering | [rebased](variants/sql-drop-order-by-list.repaired.patch) | **DETECTED** | `list-accounts` (`GET /accounts`): `sql` `0:list/sql` (`... WHERE tenant = $1 ORDER BY id` → `... WHERE tenant = $1`) (1 case) | Yes | **Former `c67f1ea` survivor now caught** by default `sqlMode: exact`. |
| `sql-extra-read-query` | query budget | [rebased](variants/sql-extra-read-query.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `http` `0:transfer/body/value/createdAt` (shifted sighting window), `sql` `0:transfer/sql` (`INSERT INTO transfers...` → `SELECT ... FROM accounts`), `tx` `/effects/1` (`INSERT transfers` → `READ accounts`) (12 cases) | Yes (with wrinkle) | Caught on all 12 transfer cases on `sql` and `tx`; on committed cases, shifting `sql/1` to the earlier extra `SELECT` also triggers a spurious timestamp-window diff first on `http`/`message`/`state` (reproducing T2 round-3 review Finding 8). |
| `outbound-skip-risk-call` | outbound call | [rebased](variants/outbound-skip-risk-call.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `outbound` `0:transfer` (missing call), plus `http` on risk-rejected/error/unreachable (15 cases) | Yes | Caught on every case reaching `risk.check`. |
| `sec-permit-admin-user` | security | [patch](variants/sec-permit-admin-user.patch) | **DETECTED** | `admin-forbidden` (`GET /admin/accounts`): `http` `0:as-user/status` (`403` → `200`), `sql` `0:as-user`, `tx` `0:as-user` (1 case) | Yes | Caught directly on `admin-forbidden`. |
| `sec-permit-get-accounts` | security | [patch](variants/sec-permit-get-accounts.patch) | **SURVIVED** | — (`24p / 0f / 0e`, `0 info`) | — | No suite case sends `auth: none` to `GET /accounts` or `GET /accounts/{id}`. |
| `http-drop-x-frame-options` | HTTP headers | [patch](variants/http-drop-x-frame-options.patch) | **DETECTED** | `list-accounts` + all 23 other cases: `http` `/headers/X-Frame-Options` (`DENY` → `null`) (24 cases) | Yes | Caught on all 24 cases via `extraContractHeaders`. |
| `http-drop-location-header` | HTTP headers | [patch](variants/http-drop-location-header.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `http` `0:transfer/headers/Location` (`/transfers/<uuid>` → `null`) (9 cases) | Yes | Caught on all 9 `201 Created` cases. |
| `time-shifted-timezone` | time / timezone | [rebased](variants/time-shifted-timezone.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `http` `0:transfer/body/value/createdAt` (`+10h` outside `[step.start, firstSighting]`), `sql` `/params/6`, `message`, `state` (12 cases) | Yes | **Former `c67f1ea` survivor now caught** across all 12 transfer cases by `RuleSeen` timestamp plausibility. |
| `tx-isolation-repeatable-read` | transactions | [rebased](variants/tx-isolation-repeatable-read.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `tx` `0:transfer/isolation` (`read committed` → `repeatable read`) (13 cases) | Yes | Caught directly on `tx` isolation level on all 13 cases. |
| `msg-wrong-kafka-key` | messaging | [rebased](variants/msg-wrong-kafka-key.repaired.patch) | **DETECTED** | `transfer-ok` (`POST /transfers`): `message` `/partition` (`2` → `1`) and `/key` (`more: 1`) (9 cases) | Yes | Caught on all 9 committed-transfer cases. |
| `idemp-blind-retry-on-tx-error` | idempotency | [patch](variants/idemp-blind-retry-on-tx-error.patch) | **DETECTED** | `commit-dropped` (`POST /transfers`): `http` `0:transfer/status` (`503` → `201`), `sql`, `tx`, `message`, `outbound`, `state`; `commit-ack-lost`: same 6 channels (double-debit `a1=40`, `a2=160`) (2 cases) | Yes | Caught cleanly across all 6 channels on both commit-failure cases. |

### Survivors on Final Oracle (`de182f5b`) — Root Causes & Comparison with T2 Round-3 Named Limits

1. **`stale-evict-only-from`** (`stale-read`)
   - **Why it survived:** In `oracle/fixture/ledger/suite.yaml`, the `stale-read` case warms only `a1` (`GET /accounts/a1` twice), executes `POST /transfers` (`a1 -> a2`), then reads `a1` and `a2`. Because `a2` was never cached before the transfer, failing to evict `t.to()` causes `after-to` to miss the cache and query PostgreSQL identically to the reference. No other case in the suite reads a recipient account before transferring to it.
   - **What the oracle does not observe:** In-process cache contents; cache bugs are observable only when a suite case actually creates a cached entry for the un-evicted key and reads it back after the write.
   - **Covered by [T2-review-round3.md](../T2-review-round3.md) named limits?** **Yes (indirectly, as an observation boundary):** The third review's named limits explicitly include *"in-process state"* (and `oracle/README.md` notes caches are seen only through stale reads or DB read counts). That boundary makes this a **suite coverage gap** in `stale-read`: warming both `a1` and `a2` before the transfer would catch it immediately on `http`, `sql`, and `tx`.

2. **`err-extra-response-header`** (`changed-error-mapping`)
   - **Why it survived:** The HTTP comparator only fails on differences in the contract header allow-list (`Content-Type`, `Location`, `WWW-Authenticate`, `Allow`, cache headers, and `extraContractHeaders`). Custom response headers outside that list — including `X-Error-Code: account_not_found` — are recorded in `report.Cases[].Info` (`"header outside the contract set (information only)"`, 6 entries across 4 cases) and disclosed in the report's leniencies, but exit `0` (`PASS`).
   - **What the oracle does not compare:** Non-contract response headers (contrast with `outbound`, which compares every `X-*` header automatically).
   - **Covered by [T2-review-round3.md](../T2-review-round3.md) named limits?** **Partially — disclosed per-report, omitted from the verdict's Named Limits list:** `T2-review-round3.md` notes under "Masks against the report" that non-contract response headers are listed under `info`, and under Finding 6 states that adding/dropping/changing a *contract* header fails, but the closing "Named limits (the verdict)" bullet list mentions only *"Header order"* and does not call out non-contract `X-*` response headers as uncompared. Comparing all `X-*` response headers (mirroring `outbound`) or adding a strict-headers mode would catch it.

3. **`num-float64-arithmetic`** (numeric precision)
   - **Why it survived:** Even though `de182f5b` compares numeric text and scale strictly (`30.00` ≠ `30`), every accepted transfer amount in `suite.yaml` (`30`, `12.5`, `10`, `5`, `25`, `60`, `50`) and every seeded balance (`100.00`, `5.00`, `200.00`, `50.00`) is an exact IEEE 754 binary64 floating-point number. Computing balances in `double`/`float64` and formatting back to scale 2 produces bit-identical HTTP bodies, SQL binds, Kafka payloads, and database rows on all 24 cases.
   - **What the oracle does not observe:** The internal numeric representation (`BigDecimal` vs `double`/`float64`) when test inputs never trigger binary floating-point rounding drift.
   - **Covered by [T2-review-round3.md](../T2-review-round3.md) named limits?** **No (suite input coverage gap, not an oracle comparator limit):** The comparator checks exact decimal text and scale; catching `BigDecimal -> float64` ports requires suite inputs that expose binary64 error (non-dyadic decimal chains like `0.10` + `0.20`, or balances above `2^53 / 100` where cent precision is lost).

4. **`sec-permit-get-accounts`** (security)
   - **Why it survived:** In `suite.yaml`, the `unauthenticated` case tests `auth: none` only against `POST /transfers` (`0:anonymous`) and tests `GET /accounts` with a wrong password (`1:wrong-password`, `alice:nope`). In Spring Security, `BasicAuthenticationFilter` validates any supplied `Authorization: Basic` header and returns `401` before `AuthorizationFilter` evaluates `.permitAll()`. Because no case sends `auth: none` to `GET /accounts` or `GET /accounts/{id}`, opening `GET /accounts/**` to anonymous callers passes all 24 cases with zero differences.
   - **What the oracle does not observe:** Authorization rules on endpoints/methods for which the suite never sends an unauthenticated (`auth: none`) request.
   - **Covered by [T2-review-round3.md](../T2-review-round3.md) named limits?** **No (suite coverage gap, adjacent to the D27 coverage limit):** `T2-review-round3.md` notes under D27 that filter rejections count as covering an operation, and `list-accounts`/`get-account` already cover `GET /accounts` and `GET /accounts/{id}` with valid auth, so operation coverage reports full coverage even though anonymous access to `GET /accounts/**` was never exercised. Adding `auth: none` requests for every protected method/path family catches this immediately.

### Unjudged Variant on Final Oracle (`de182f5b`)

- **`rollback-separate-tx-transfer`** (`missing-rollback`): Under `de182f5b`, `requestTimeout` was raised to `600s` and `timeouts.settleMax` to `600s`. Because the `REQUIRES_NEW` `INSERT INTO transfers` waits for `FOR KEY SHARE` on `accounts` rows locked `FOR UPDATE` by the outer transaction, every transfer hangs until `requestTimeout: 600s` expires, and the oracle then waits another `settleMax: 600s` for the in-flight SQL statement before reporting `transfer-ok: 1237.6s ERROR: the service was still active after 10m0s (timeouts.settleMax): 1 statements in flight` (`exit 2`, "could not judge"). Running all 12 transfer cases across both the primary and repeat runs would take ~8.2 hours of identical `settleMax` errors, so the run was stopped cleanly after `transfer-ok` and its partial log saved ([rollback-separate-tx-transfer.partial.txt](reports/de182f5b/rollback-separate-tx-transfer.partial.txt)). The oracle still refuses to pass this broken implementation (`exit 2` is never a pass), though a hung candidate now takes 20+ minutes per case and reports `ERROR` rather than `FAIL`.

### False Alarms on Final Oracle (`de182f5b`)

- **None (`0` false alarms)** across `unmodified-copy` and all 34 completed variant runs (`0` errors on all 34 completed variants; every failing case on every detected variant matched the seeded defect).
- *(Note on intermediate revision `6c2d53a`, observed during an interrupted earlier attempt before `de182f5b` landed: `6c2d53a` failed `unmodified-copy` on `broker-down` due to both `downFor: 10s` expiring under load and unclamped `lo`/`hi` timestamp bounds. Both bugs were fixed by `de182f5b`, where `unmodified-copy` passed 24/24 cleanly.)*

### What Was Run (`de182f5b`)

```sh
# Built final oracle and fixture from master at 94aae46f (oracle/ at de182f5b)
GOWORK=off JAVA_HOME="$(/usr/libexec/java_home -v 21)" make oracle-bin oracle-fixture

# Reference recording, noise derivation (2 controls, 0 reproducibility errors), self-check (525/525)
./bin/jago-oracle record --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --out "$SEED_FINAL/ref"
./bin/jago-oracle noise --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --ref "$SEED_FINAL/ref" --out "$SEED_FINAL/noise.json"
./bin/jago-oracle selfcheck --suite oracle/fixture/ledger/suite.yaml --ref "$SEED_FINAL/ref" --noise "$SEED_FINAL/noise.json"

# Replayed unmodified-copy first (PASS 24/24), then each of the 35 variants sequentially (one stack at a time)
# with JAGO_SEED_JARS="$SEED_FINAL/jars" (stand timeouts raised to ready=600s, stop=60s matching stand-jvm.yaml)
./bin/jago-oracle replay --suite oracle/fixture/ledger/suite.yaml --stand "docs/reviews/T6/stands/${name}.yaml" \
  --ref "$SEED_FINAL/ref" --noise "$SEED_FINAL/noise.json" --report "$SEED_FINAL/reports/${name}.json"
```

---

## First oracle (`c67f1ea`)

### Summary by Name (`c67f1ea`)

- **Baseline control (`unmodified-copy`):** **PASS** (`24 passed, 0 failed, 0 errors`; 0 false alarms; `noise.json` had `0 unstable subtrees`; `selfcheck` passed `363/363` checks).
- **Detected variants (`c67f1ea`):**
  - `missing-rollback`: `rollback-no-transactional`, `rollback-swallow-overdraft`, `rollback-checked-exception`, `rollback-separate-tx-transfer`
  - `wrong-tenant`: `tenant-missing-predicate-get`, `tenant-cache-key-unscoped`, `tenant-wrong-stamp-entry`, `tenant-risk-hardcoded`
  - `duplicate-message`: `dupmsg-send-twice`, `dupmsg-before-and-after-commit`, `dupmsg-after-completion`, `dupmsg-two-partitions`
  - `stale-read`: `stale-no-evict-on-write`, `stale-evict-before-commit`
  - `changed-error-mapping`: `err-wrong-status`, `err-different-message`, `err-leak-exception-field`
  - Other production defects: `math-off-by-one-cent`, `math-overdraft-boundary`, `num-round-instead-of-reject`, `conc-missing-for-update`, `sql-extra-read-query`, `outbound-skip-risk-call`, `sec-permit-admin-user`, `http-drop-x-frame-options`, `http-drop-location-header`, `tx-isolation-repeatable-read`, `msg-wrong-kafka-key`, `idemp-blind-retry-on-tx-error`
- **Survived variants (`c67f1ea`):**
  - `stale-read`: `stale-evict-only-from`
  - `changed-error-mapping`: `err-extra-response-header`
  - Other production defects: `num-float64-arithmetic`, `sql-drop-order-by-list`, `sec-permit-get-accounts`, `time-shifted-timezone`

### Full Variant Table (`c67f1ea`)

*Evidence kind: measured (full `jago-oracle replay` runs against reference recorded from `oracle/fixture/ledger/stand-jvm.yaml` at `c67f1ea`).*

| Variant | Kind | Patch | Verdict (`c67f1ea`) | Primary Detection (Case / Operation / Channels) | Right Place? | Notes / Reason |
|---|---|---|---|---|---|---|
| `unmodified-copy` | baseline | — | **PASS** | — (24p/0f/0e) | — | Zero differences against reference. |
| `rollback-no-transactional` | `missing-rollback` | [patch](variants/rollback-no-transactional.patch) | **DETECTED** | `transfer-ok`, `transfer-insufficient-funds` (`POST /transfers`): `sql` (`/tx`), `tx` (`/implicit`, `/outcome`), `http` (`2:balance`), `state`, `peer` (`/fired`) (13 cases) | Yes | Caught immediately as implicit autocommit transactions and uncommitted/committed overdraft writes. (Also saw 5 load-induced Kafka 3s timeout false alarms on `message`.) |
| `rollback-swallow-overdraft` | `missing-rollback` | [patch](variants/rollback-swallow-overdraft.patch) | **DETECTED** | `transfer-insufficient-funds`, `concurrent-held` (`POST /transfers`): `http` (`/status` 201 vs 409), `tx` (`/outcome` commit vs rollback), `message`, `state`, `peer` | Yes | Flagged across all five affected channels on both overdraft cases. |
| `rollback-checked-exception` | `missing-rollback` | [patch](variants/rollback-checked-exception.patch) | **DETECTED** | `transfer-insufficient-funds`, `concurrent-held` (`POST /transfers`): `tx` (`/outcome` commit vs rollback), `state` (`accounts` balance -5 vs 5), `peer` (`/outcome`), `http` (`2:balance`, not `0:overdraw`) | Yes | Crucial test: `0:overdraw` returned identical HTTP 409, yet `tx`, `state`, `peer`, and subsequent balance read caught the missing rollback cleanly. |
| `rollback-separate-tx-transfer` | `missing-rollback` | [patch](variants/rollback-separate-tx-transfer.patch) | **DETECTED** | `transfer-ok`, `transfer-insufficient-funds` + 10 more (`POST /transfers`): `http` (`/transport` `timed out`), `sql` (`/result`), `tx` (`/outcome`), `message`, `state`, `peer` | Side effect | Caught via HTTP timeout / self-deadlock rather than reaching the overdraft rollback check: the inner `REQUIRES_NEW` `INSERT INTO transfers` acquires `FOR KEY SHARE` on `accounts` rows already locked `FOR UPDATE` by the outer transaction. |
| `tenant-missing-predicate-get` | `wrong-tenant` | [patch](variants/tenant-missing-predicate-get.patch) | **DETECTED** | `get-account` (`GET /accounts/{id}`): `http` (`1:other-tenant/status` 200 vs 404), `sql` (`0:own/sql`); `cache-tenant-isolation`: `http` (`1:t2-asks/status`) | Yes | Caught on both `http` and exact `sql` (`get-account` uses `sqlMode: exact`). |
| `tenant-cache-key-unscoped` | `wrong-tenant` | [patch](variants/tenant-cache-key-unscoped.patch) | **DETECTED** | `cache-tenant-isolation` (`GET /accounts/{id}`): `http` (`1:t2-asks/status` 200 vs 404), `sql` (`1:t2-asks/reads` 0 vs 1) | Yes | Pinpointed on the exact cross-tenant cache leak case. |
| `tenant-wrong-stamp-entry` | `wrong-tenant` | [patch](variants/tenant-wrong-stamp-entry.patch) | **DETECTED** | `transfer-cross-tenant` (`POST /transfers`): `sql` (`2:own-tenant-t2/params/0` `text:t1` vs `text:t2`), `state` (`entries` `/row/tenant`) | Yes | No HTTP endpoint reads `entries`, yet `sql` binds and `state` dump both caught the wrong tenant stamp on `t2`. (Also had 2 unrelated load false alarms: `transfer-ok` timeout and `stale-read` Kafka 3s timeout.) |
| `tenant-risk-hardcoded` | `wrong-tenant` | [patch](variants/tenant-risk-hardcoded.patch) | **DETECTED** | `transfer-cross-tenant` (`POST /transfers`): `outbound` (`1:from-other-tenant/headers/X-Tenant-Id` `t1` vs `t2`, plus body) | Yes | Caught exclusively on `outbound` for `t2` transfers as intended. (Also had 3 load-induced Kafka 3s timeout false alarms on `stale-read`, `concurrent-parallel`, `concurrent-held`.) |
| `dupmsg-send-twice` | `duplicate-message` | [patch](variants/dupmsg-send-twice.patch) | **DETECTED** | `transfer-ok` + 8 other committed-transfer cases (`POST /transfers`): `message` (extra item) | Yes | Caught on every committed-transfer case on `message`. |
| `dupmsg-before-and-after-commit` | `duplicate-message` | [patch](variants/dupmsg-before-and-after-commit.patch) | **DETECTED** | `transfer-exact-balance`, `transfer-risk-unreachable`, `commit-ack-lost`, `broker-down`, `concurrent-parallel`, `concurrent-held` (`POST /transfers`): `message` | Yes | Caught on 6 cases including phantom message on `commit-ack-lost`. Notably, on 5 other cases (`transfer-ok`, `transfer-decimal`, `transfer-cross-tenant`, `stale-read`, `commit-dropped`), the first pre-commit send hit a load-induced 3s Kafka metadata timeout and was dropped, accidentally masking the duplicate into a single message! |
| `dupmsg-after-completion` | `duplicate-message` | [patch](variants/dupmsg-after-completion.patch) | **DETECTED** | `transfer-insufficient-funds`, `commit-dropped`, `commit-ack-lost`, `concurrent-held` (`POST /transfers`): `message` (unexpected item) | Yes | Happy paths matched 1-to-1; caught cleanly on all 4 rollback / uncertain-commit cases. |
| `dupmsg-two-partitions` | `duplicate-message` | [patch](variants/dupmsg-two-partitions.patch) | **DETECTED** | `transfer-ok` + 8 other committed-transfer cases (`POST /transfers`): `message` (`/partition` and extra item) | Yes | Caught on all 9 committed-transfer cases. |
| `stale-no-evict-on-write` | `stale-read` | [patch](variants/stale-no-evict-on-write.patch) | **DETECTED** | `stale-read` (`GET /accounts/{id}`): `http` (`3:after-from/body/value/balance` 100 vs 75), `sql` (`3:after-from/reads` 0 vs 1) | Yes | Caught on both HTTP stale value and SQL read budget. |
| `stale-evict-only-from` | `stale-read` | [patch](variants/stale-evict-only-from.patch) | **SURVIVED** | — (24p/0f/0e) | — | No suite case warms the recipient (`to`) account in cache before a transfer. |
| `stale-evict-before-commit` | `stale-read` | [patch](variants/stale-evict-before-commit.patch) | **DETECTED** | `commit-ack-lost` (`POST /transfers`): `http` (`2:balance-cached/body/value/balance` 70 vs 100), `sql` (`2:balance-cached/reads` 1 vs 0) | Yes (subtle) | Normal `stale-read` passed, but `commit-ack-lost` exposed pre-commit eviction because `afterCommit` does not run on lost commit ack. (Also had 2 load-induced false alarms: `transfer-decimal` Kafka 3s timeout and `concurrent-held` hold/order flip.) |
| `err-wrong-status` | `changed-error-mapping` | [patch](variants/err-wrong-status.patch) | **DETECTED** | `transfer-risk-rejected` (`POST /transfers`): `http` (`0:transfer/status` 400 vs 422) | Yes | Caught precisely on status code. (Also had 1 load-induced Kafka 3s timeout false alarm on `transfer-ok`.) |
| `err-different-message` | `changed-error-mapping` | [patch](variants/err-different-message.patch) | **DETECTED** | `transfer-invalid` (`POST /transfers`): `http` (`5:malformed/body/value/message`) | Yes | Caught precisely on error message text. |
| `err-leak-exception-field` | `changed-error-mapping` | [patch](variants/err-leak-exception-field.patch) | **DETECTED** | `commit-dropped`, `commit-ack-lost` (`POST /transfers`): `http` (`/body/value/exception`) | Yes | Caught on both storage-failure cases. |
| `err-extra-response-header` | `changed-error-mapping` | [patch](variants/err-extra-response-header.patch) | **SURVIVED** | — (24p/0f/0e; 6 `info` entries) | — | Non-contract response header `X-Error-Code` was recorded only in `info` and never fails the run. |
| `math-off-by-one-cent` | business logic | [patch](variants/math-off-by-one-cent.patch) | **DETECTED** | `transfer-ok` + 11 other transfer cases (`POST /transfers`): `sql` (`/params/0`), `state` (`accounts` `/row/balance`), `http` (`4:balance-to`) | Yes | Caught across `sql`, `state`, and `http` (even on `transfer-insufficient-funds` via rolled-back `UPDATE` bind param!). |
| `math-overdraft-boundary` | business logic | [patch](variants/math-overdraft-boundary.patch) | **DETECTED** | `transfer-exact-balance` (`POST /transfers`): `http` (`/status` 409 vs 201), `tx` (`/outcome`), `message`, `state` | Yes | Caught cleanly on the boundary case. |
| `num-round-instead-of-reject` | numeric precision | [patch](variants/num-round-instead-of-reject.patch) | **DETECTED** | `transfer-invalid` (`POST /transfers`): `http` (`3:too-precise/status` 201 vs 400), `sql`, `tx`, `message`, `outbound`, `state` | Yes | Caught on `3:too-precise`. (Also had 1 load-induced Kafka 3s timeout false alarm on `concurrent-parallel`.) |
| `num-float64-arithmetic` | numeric precision | [patch](variants/num-float64-arithmetic.patch) | **SURVIVED** | — (24p/0f/0e on clean run; load run failed only on 2 Kafka 3s timeouts) | — | Every accepted transfer amount in `suite.yaml` is an exact binary float (integer or `.5`), so IEEE 754 `double` produces zero rounding drift on any suite case. |
| `conc-missing-for-update` | concurrency | [patch](variants/conc-missing-for-update.patch) | **DETECTED** | `transfer-ok` + 12 more including `concurrent-held` (`POST /transfers`): `sql` (`/sql`), `tx` (`/effects/0`), and on `concurrent-held` also `http`, `message`, `state`, `peer` | Yes | Caught directly on every transfer via missing `FOR UPDATE` (`LOCK accounts`) as well as via lost update on `concurrent-held`. |
| `sql-drop-order-by-list` | SQL / ordering | [patch](variants/sql-drop-order-by-list.patch) | **SURVIVED** | — (`list-accounts` passed; only failure was unrelated load-induced Kafka 3s timeout in `concurrent-held`) | — | `list-accounts` runs in `sqlMode: writes` (read SQL text ignored) and PostgreSQL's freshly seeded 5-row heap happens to scan in `id` order without `ORDER BY`. |
| `sql-extra-read-query` | query budget | [patch](variants/sql-extra-read-query.patch) | **DETECTED** | `transfer-ok` + 11 other transfer cases (`POST /transfers`): `sql` (`/reads` 1 vs 0) | Yes | Query budget caught the extra uncached read on all 12 transfer cases. |
| `outbound-skip-risk-call` | outbound call | [patch](variants/outbound-skip-risk-call.patch) | **DETECTED** | `transfer-ok` + 14 other transfer cases (`POST /transfers`): `outbound` (missing call), plus `http` on risk-rejected/error/unreachable | Yes | Caught on every case invoking `POST /transfers` past validation. |
| `sec-permit-admin-user` | security | [patch](variants/sec-permit-admin-user.patch) | **DETECTED** | `admin-forbidden` (`GET /admin/accounts`): `http` (`0:as-user/status` 200 vs 403), `sql` (`0:as-user/reads` 1 vs 0) | Yes | Caught directly on `admin-forbidden`. |
| `sec-permit-get-accounts` | security | [patch](variants/sec-permit-get-accounts.patch) | **SURVIVED** | — (24p/0f/0e) | — | `unauthenticated` sends `auth: none` only to `POST /transfers` and sends wrong credentials (`alice:nope`) to `GET /accounts`; Basic auth rejects wrong credentials before `permitAll()` is reached. |
| `http-drop-x-frame-options` | HTTP headers | [patch](variants/http-drop-x-frame-options.patch) | **DETECTED** | All 24 cases: `http` (`/headers/X-Frame-Options` missing) | Yes | `X-Frame-Options` is in `extraContractHeaders`, caught on all 24 cases. |
| `http-drop-location-header` | HTTP headers | [patch](variants/http-drop-location-header.patch) | **DETECTED** | `transfer-ok` + 8 other 201-transfer cases (`POST /transfers`): `http` (`/headers/Location` missing) | Yes | `Location` is in the default HTTP contract headers, caught on all 9 cases. |
| `time-shifted-timezone` | time / timezone | [patch](variants/time-shifted-timezone.patch) | **SURVIVED** | — (24p/0f/0e) | — | Noise derivation correlates and masks generated timestamps across runs, checking only token class and internal consistency, never plausibility against wall-clock time. |
| `tx-isolation-repeatable-read` | transactions | [patch](variants/tx-isolation-repeatable-read.patch) | **DETECTED** | `transfer-ok` + 12 other transfer cases (`POST /transfers`): `tx` (`/isolation` `repeatable read` vs `read committed`) | Yes | Caught directly on `tx` isolation level on all 13 cases. |
| `msg-wrong-kafka-key` | messaging | [patch](variants/msg-wrong-kafka-key.patch) | **DETECTED** | `transfer-ok` + 8 other committed-transfer cases (`POST /transfers`): `message` (`/partition` and `/key`) | Yes | Caught on all 9 committed-transfer cases. |
| `idemp-blind-retry-on-tx-error` | idempotency | [patch](variants/idemp-blind-retry-on-tx-error.patch) | **DETECTED** | `commit-dropped`, `commit-ack-lost` (`POST /transfers`): `http` (`/status` 201 vs 503), `sql`, `tx`, `message`, `outbound`, `state` (double-debit `a1=40` on `commit-ack-lost`) | Yes | Caught across 6 channels on both commit-failure cases. |

### Survivors on First Oracle (`c67f1ea`) — Root Causes & Remedies

1. **`stale-evict-only-from`** (`stale-read`): `stale-read` never warms recipient `a2` in cache prior to transferring `a1 -> a2`. Still survives on `de182f5b`.
2. **`err-extra-response-header`** (`changed-error-mapping`): `X-Error-Code` is outside the HTTP contract header set and logged only in `info`. Still survives on `de182f5b`.
3. **`num-float64-arithmetic`** (numeric precision): Every accepted transfer amount in `suite.yaml` is exact in IEEE 754 binary64. Still survives on `de182f5b`.
4. **`sql-drop-order-by-list`** (SQL / ordering): `list-accounts` ran in `sqlMode: writes` and PostgreSQL's freshly seeded heap scanned in insertion order. **Closed on `de182f5b`** (default `sqlMode: exact`).
5. **`sec-permit-get-accounts`** (security): `unauthenticated` sends `auth: none` only to `POST /transfers` and sends invalid credentials to `GET /accounts`. Still survives on `de182f5b`.
6. **`time-shifted-timezone`** (time / timezone): Generated timestamps were masked for token class and intra-case correlation only. **Closed on `de182f5b`** (`RuleSeen` timestamp plausibility bounds).

### False Alarms Observed on First Oracle (`c67f1ea`)

1. **Unmodified baseline (`unmodified-copy`):** **0 false alarms** (`24 passed, 0 failed, 0 errors`, run under moderate host load).
2. **Load-induced Kafka metadata timeout (`max.block.ms=3000`):** **24 unexpected `Topic ledger.transfers not present in metadata after 3000 ms` occurrences** across the 35 final reports (excluding expected `broker-down` logs), plus 2 more in `num-float64-arithmetic.load-run.json` and 1 in `sql-drop-order-by-list` (`concurrent-held`). On `dupmsg-before-and-after-commit`, this timeout also dropped the first of two sends on 5 cases, masking the duplicate into a single message on those 5 cases. **Closed on `de182f5b`.**
3. **Load-induced request timeout & concurrency hold slip (2 cases under peak load ~130–195):** `tenant-wrong-stamp-entry` (`transfer-ok` `requestTimeout: 30s`) and `stale-evict-before-commit` (`concurrent-held` `before-commit` hold `h1` did not fire). **Closed on `de182f5b`.**
4. **Transient Docker VM disk exhaustion (`rc=2`, error not false pass):** 5 early variants hit `SQLSTATE 53100: No space left on device` when 5 simultaneous oracle runs shared the host; all 5 were re-run cleanly after space freed.

### What Was Run (`c67f1ea`)

```sh
# Built oracle and fixture at c67f1ea (before repair commits 4797057..de182f5b)
make oracle-bin oracle-fixture

# Reference recording, noise derivation (2 controls, 0 unstable subtrees), self-check (363/363)
./bin/jago-oracle record --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --out "$SEED_DIR/ref"
./bin/jago-oracle noise --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --ref "$SEED_DIR/ref" --out "$SEED_DIR/noise.json"
./bin/jago-oracle selfcheck --suite oracle/fixture/ledger/suite.yaml --ref "$SEED_DIR/ref" --noise "$SEED_DIR/noise.json"

# Replayed unmodified-copy and all 35 variants with JAGO_SEED_JARS="$SEED_DIR/jars"
./bin/jago-oracle replay --suite oracle/fixture/ledger/suite.yaml --stand "docs/reviews/T6/stands/${name}.yaml" \
  --ref "$SEED_DIR/ref" --noise "$SEED_DIR/noise.json" --report "$SEED_DIR/reports/${name}.json"
```
