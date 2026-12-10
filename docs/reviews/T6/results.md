# T6 Seeded-Defect Evaluation Results

- **Plan fixed at:** `2026-12-10T10:23:47+11:00` (before any oracle run; see [plan.md](plan.md))
- **Seeder:** Gemini 4 Neon (independent of oracle maker)
- **Evaluated oracles:**
  1. **First oracle (`c67f1ea`)** — completed for all 35 variants + `unmodified-copy` baseline (reports in [reports/c67f1ea/](reports/c67f1ea/)).
  2. **Repaired oracle (`current master`)** — pending (next stage, using the exact same frozen 35-variant plan rebased onto current master's fixture).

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

1. **`stale-evict-only-from`** (`stale-read`):
   - **Why it survived:** In `oracle/fixture/ledger/suite.yaml`, the `stale-read` case warms only `a1` (`GET /accounts/a1`), runs `POST /transfers` (`a1 -> a2`), then reads `a1` and `a2`. Because `a2` was never cached prior to the transfer, failing to evict `t.to()` leaves `a2` uncached and produces a fresh DB read indistinguishable from correct eviction. No other case in the suite warms a recipient account before transferring to it.
   - **What is needed to catch it:** Add a `GET /accounts/a2` warm-up step before the transfer in `stale-read` (or a dedicated step reading both `from` and `to` twice before the transfer).

2. **`err-extra-response-header`** (`changed-error-mapping`):
   - **Why it survived:** The oracle's HTTP comparator only fails on differences in the contract header allow-list (`Content-Type`, `Location`, `WWW-Authenticate`, `Allow`, cache headers, and `extraContractHeaders`). Non-contract headers (including custom `X-*` response headers such as `X-Error-Code`) are compared only into `report.Cases[].Info` ("header outside the contract set (information only)") and never cause a failure.
   - **What is needed to catch it:** Either add application-specific error/contract headers (or all `X-*` response headers, mirroring `outboundHeaders` which already compares every `X-*`) to the compared HTTP header set, or offer a strict header mode that compares all headers except volatile transport headers (`Date`, `Content-Length`, `Connection`, `Keep-Alive`, `Transfer-Encoding`).

3. **`num-float64-arithmetic`** (numeric precision):
   - **Why it survived:** Every accepted transfer amount in `suite.yaml` (`30`, `12.5`, `10`, `5`, `25`, `60`, `50`) is a dyadic rational representable exactly in IEEE 754 binary64, and every seeded balance (`100.00`, `5.00`, `200.00`, `50.00`) is an integer. Adding/subtracting them in `double`/`float64` produces zero representation error on all 24 cases. (On our initial high-load run, this variant failed only due to 2 unrelated Kafka 3s metadata timeouts; on a clean run it passed 24/24.)
   - **What is needed to catch it:** Include non-dyadic decimal amounts and multi-step chains (e.g. `0.10`, `0.20`, `19.99`, or large balances near `2^53 / 100` where `float64` loses cent precision, such as `90071992547409.92 + 0.01`).

4. **`sql-drop-order-by-list`** (SQL / ordering):
   - **Why it survived:** Two compounding reasons: (a) `list-accounts` inherits `sqlMode: writes`, under which plain `SELECT` statements are compared only by count per step, ignoring SQL text; and (b) on the freshly seeded 5-row PostgreSQL table with no prior `UPDATE`, a sequential scan happens to return rows in insertion order (`a1, a2, a3` and `b1, b2`), identical to `ORDER BY id`. In production, the first `UPDATE accounts` moves the updated tuple to the end of the heap page (PostgreSQL MVCC), scrambling list order.
   - **What is needed to catch it:** Either compare read SQL text (`sqlMode: exact` as default, which the repaired oracle adopts) and/or include a case that updates `a1` (moving its heap tuple past `a3`) before calling `GET /accounts`.

5. **`sec-permit-get-accounts`** (security):
   - **Why it survived:** The `unauthenticated` case only tests `auth: none` against `POST /transfers` (`step 0:anonymous`) and tests `GET /accounts` with a wrong password (`step 1:wrong-password`, `alice:nope`). In Spring Security, `BasicAuthenticationFilter` validates any supplied `Authorization: Basic` header and returns `401` before `AuthorizationFilter` evaluates `permitAll()`. Because no case sends `auth: none` to `GET /accounts` or `GET /accounts/{id}`, opening `GET /accounts/**` to anonymous traffic completely evades the suite.
   - **What is needed to catch it:** Test `auth: none` against every protected endpoint/method family (`GET /accounts`, `GET /accounts/{id}`, `GET /transfers/{id}`, `GET /admin/accounts`, `POST /transfers`), not only one endpoint.

6. **`time-shifted-timezone`** (time / timezone):
   - **Why it survived:** In `c67f1ea`, `noise` detects that `created_at` / `updated_at` vary between identical runs, places all matching copies of `now` into a single correlated group, and checks only token class (`timestamp`) and intra-case identity — never whether the timestamp is near the recording window. Shifting all timestamps by `+10 hours` preserves both token class and correlation, so all 24 cases pass. (Documented as a known limit in `oracle/README.md` at `c67f1ea`.)
   - **What is needed to catch it:** Plausibility bounds on masked/correlated timestamps (requiring generated instants to fall within a bounded window around the case's execution interval, or checking timezone/clock skew).

### False Alarms Observed on First Oracle (`c67f1ea`)

1. **Unmodified baseline (`unmodified-copy`):** **0 false alarms** (`24 passed, 0 failed, 0 errors`, run under moderate host load).
2. **Load-induced Kafka metadata timeout (`max.block.ms=3000`) — systemic false alarm under host load:**
   - During the 35-variant campaign, the shared host experienced heavy concurrent Docker/CPU load (`load averages: 45–195` from concurrent test runs). Under that load, Redpanda occasionally took >3 seconds to return topic metadata on a freshly booted fixture's first `kafka.send()`, exceeding `spring.kafka.producer.properties.max.block.ms=3000`. Because `TransferEvents.completed` catches `RuntimeException` and logs a warning without failing HTTP, the transfer committed and returned `201`, while the Kafka record was silently dropped — triggering spurious `channel message: missing in the candidate` failures.
   - Measured frequency: **24 unexpected `Topic ledger.transfers not present in metadata after 3000 ms` occurrences** across the 35 final reports (excluding the 35 expected `broker-down` logs), plus 2 more in `num-float64-arithmetic.load-run.json` (which originally caused `num-float64-arithmetic` to exit 1 purely on false alarms before a clean re-run confirmed 24/24 PASS) and 1 in `sql-drop-order-by-list` (`concurrent-held`).
   - Remarkably, on `dupmsg-before-and-after-commit`, this same 3s metadata timeout dropped the first of two sends on 5 cases (`transfer-ok`, `transfer-decimal`, `transfer-cross-tenant`, `stale-read`, `commit-dropped`), turning a duplicate-message defect into an apparent single-message pass on those 5 cases (the defect was still caught on the remaining 6 cases).
3. **Load-induced request timeout & concurrency hold slip (2 isolated cases under peak load ~130–195):**
   - `tenant-wrong-stamp-entry` on `transfer-ok`: HTTP `requestTimeout: 30s` fired (`timed out`) while the host load average was ~195 (the variant's actual defect was still cleanly caught on `transfer-cross-tenant`).
   - `stale-evict-before-commit` on `concurrent-held`: the `before-commit` hold `h1` did not fire (`tx /fired: false`) under load ~130, allowing `second` (`amount: 50`) to commit ahead of `first` (`amount: 60`). (The variant's actual defect was still cleanly caught on `commit-ack-lost`.)
4. **Transient Docker VM disk exhaustion (`rc=2`, error not false pass):** Early in the run while 5 simultaneous oracle instances ran on the host, Docker's VM disk temporarily filled (`SQLSTATE 53100: No space left on device`), causing `rc=2` on 5 variants (`rollback-no-transactional`, `sql-drop-order-by-list`, `stale-no-evict-on-write`, `stale-evict-only-from`, `stale-evict-before-commit`). The oracle exited `2` (never a false pass); all 5 were re-run cleanly after space freed.

### What Was Run (`c67f1ea`)

```sh
# Built oracle and fixture at c67f1ea (before repair commits 4797057..6c2d53a)
make oracle-bin oracle-fixture

# Reference recording, noise derivation (2 controls, 0 unstable subtrees), self-check (363/363)
./bin/jago-oracle record --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --out "$SEED_DIR/ref"
./bin/jago-oracle noise --suite oracle/fixture/ledger/suite.yaml --stand oracle/fixture/ledger/stand-jvm.yaml --ref "$SEED_DIR/ref" --out "$SEED_DIR/noise.json"
./bin/jago-oracle selfcheck --suite oracle/fixture/ledger/suite.yaml --ref "$SEED_DIR/ref" --noise "$SEED_DIR/noise.json"

# Replayed unmodified-copy and all 35 variants with JAGO_SEED_JARS="$SEED_DIR/jars"
./bin/jago-oracle replay --suite oracle/fixture/ledger/suite.yaml --stand "docs/reviews/T6/stands/${name}.yaml" \
  --ref "$SEED_DIR/ref" --noise "$SEED_DIR/noise.json" --report "$SEED_DIR/reports/${name}.json"
```

---

## Repaired oracle (current master)

*(In progress — running the same frozen 35-variant plan rebased onto current master's fixture.)*
