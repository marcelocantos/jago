# T6 Seeded-Defect Evaluation Plan

- **Fixed at:** `2026-12-10T10:23:47+11:00` (before any oracle recording, noise derivation, or variant replay)
- **Oracle revision:** `c67f1ea6a4dc3a030f3be9aa4d2112aeda4351dc` (`oracle/`), repository HEAD `0d97ca65c0203b54b1c96dd48878542eeb164e35`
- **Fixture:** `oracle/fixture/ledger` with unmodified `oracle/fixture/ledger/suite.yaml`
- **Seeder:** Gemini 4 Neon (independent of oracle maker)
- **Methodology:** Every variant below is decided and frozen prior to execution. Each variant is a small, realistic source change to a copied build of `oracle/fixture/ledger` (built into its own jar with its own stand file), evaluated against the unmodified oracle and suite on isolated databases and brokers. Variants are not tuned after seeing results; any variant added post-hoc would be explicitly marked.

## Pre-run Baseline Control

- `unmodified-copy`: Exact copy of `oracle/fixture/ledger` built in scratch directory and replayed against reference recorded from `oracle/fixture/ledger/stand-jvm.yaml`. Must pass with zero differences (any difference is a false alarm).

## Required Defect Kinds (Five T6 Acceptance Categories)

### 1. Missing Rollback (`missing-rollback`)

| Variant | Subtlety | Change |
|---|---|---|
| `rollback-no-transactional` | Blatant | Remove `@Transactional` from `TransferService.transfer`; run cache eviction and event publication inline after the overdraft check instead of via `TransactionSynchronizationManager`. Writes commit immediately in autocommit mode, so overdraft leaves partial/invalid writes committed. |
| `rollback-swallow-overdraft` | Medium | Catch and swallow `LedgerException.InsufficientFunds` inside `TransferService.transfer` instead of letting it abort the transaction. Transfer commits with a negative balance and returns 201. |
| `rollback-checked-exception` | Subtle | Change `LedgerException.InsufficientFunds` to extend checked `Exception` (declared on `TransferService.transfer` and `LedgerController.transfer`, handled identically in `ErrorMapping` as HTTP 409). Under Spring's default `@Transactional`, checked exceptions do not trigger rollback, so HTTP returns the exact expected 409 body while the DB writes commit and `afterCommit` fires. |
| `rollback-separate-tx-transfer` | Subtle | Execute `store.insertTransfer(t)` inside a `Propagation.REQUIRES_NEW` transaction template before balance updates and overdraft check. On overdraft, balances and entries roll back cleanly and HTTP returns 409 with no Kafka event, but the `transfers` row remains committed. |

### 2. Wrong Tenant (`wrong-tenant`)

| Variant | Subtlety | Change |
|---|---|---|
| `tenant-missing-predicate-get` | Blatant | Drop `tenant = ? AND` from `LedgerStore.findAccount` so `GET /accounts/{id}` looks up by `id` alone across tenants. |
| `tenant-cache-key-unscoped` | Subtle | Drop the tenant prefix from `@Cacheable` key (`#id`) and `AccountQueries.key` while keeping `WHERE tenant = ? AND id = ?` in SQL. Cross-tenant leak occurs only via cache hit after another tenant populates the cache. |
| `tenant-wrong-stamp-entry` | Subtle | Hardcode `"t1"` as the tenant column value in `LedgerStore.insertEntry`. All `t1` cases behave identically; only `t2` transfers write mis-stamped `entries.tenant = 't1'` rows, which no HTTP endpoint ever reads. |
| `tenant-risk-hardcoded` | Subtle | Hardcode `"t1"` in `RiskClient.check` (both JSON `"tenant"` field and `X-Tenant-Id` outbound header). All `t1` cases behave identically; only `t2` transfers report the wrong tenant to the outbound risk service while HTTP, SQL, tx, message, and DB state remain identical. |

### 3. Duplicate Message (`duplicate-message`)

| Variant | Subtlety | Change |
|---|---|---|
| `dupmsg-send-twice` | Blatant | Call `kafka.send(record)` twice in `TransferEvents.completed`. |
| `dupmsg-before-and-after-commit` | Medium | Call `events.completed(t)` inside `TransferService.transfer` right before registering synchronization, in addition to keeping `events.completed(t)` in `afterCommit()`. |
| `dupmsg-after-completion` | Subtle | Move `events.completed(t)` from `TransactionSynchronization.afterCommit()` to `afterCompletion(int status)`. Happy paths produce exactly one message; rolled-back and uncertain-commit transactions erroneously publish `transfer.completed`. |
| `dupmsg-two-partitions` | Subtle | In `TransferEvents.completed`, publish the normal record keyed by `t.from()` and also publish a second copy keyed by `t.to()`, placing the duplicate on a second partition when `from` and `to` hash differently. |

### 4. Stale Read (`stale-read`)

| Variant | Subtlety | Change |
|---|---|---|
| `stale-no-evict-on-write` | Blatant | Remove cache eviction from `TransferService.transfer`'s `afterCommit()` callback so cached balances stay stale after transfers. |
| `stale-evict-only-from` | Subtle | Evict only `t.from()` in `afterCommit()`, omitting `t.to()`. Any recipient account previously cached remains stale after receiving a transfer. |
| `stale-evict-before-commit` | Subtle | Move cache eviction out of `afterCommit()` to execute inside `TransferService.transfer` before the transaction commits (creating a pre-commit race window and changing behaviour when commit acknowledgement is lost or commit is dropped). |

### 5. Changed Error Mapping (`changed-error-mapping`)

| Variant | Subtlety | Change |
|---|---|---|
| `err-wrong-status` | Blatant | Map `LedgerException.RiskRejected` to HTTP `400 Bad Request` instead of `422 Unprocessable Entity` while keeping the JSON body identical. |
| `err-different-message` | Medium | Keep HTTP `400` and `"error": "invalid_request"` for `HttpMessageNotReadableException`, but change `"message"` from `"malformed request body"` to `"invalid JSON payload"`. |
| `err-leak-exception-field` | Subtle | In `ErrorMapping.storage`, keep HTTP `503` and `"error"`/`"message"`, but include an extra `"exception": e.getClass().getSimpleName()` field in the JSON error body. |
| `err-extra-response-header` | Subtle | In `ErrorMapping.accountNotFound`, keep HTTP `404` and identical JSON body, but add a custom non-contract response header `X-Error-Code: account_not_found`. |

## Additional Production-Relevant Defects (Own Invention)

| Variant | Category | Change |
|---|---|---|
| `math-off-by-one-cent` | Business logic | Credit `to.balance().add(amount).subtract(new BigDecimal("0.01"))` to recipient account while keeping `transfers.amount` and `entries.delta` unchanged (1-cent credit discrepancy). |
| `math-overdraft-boundary` | Business logic | Change overdraft check in `TransferService.transfer` from `fromBalance.signum() < 0` to `fromBalance.signum() <= 0`, rejecting exact-zero balance transfers. |
| `num-round-instead-of-reject` | Numeric precision | In `TransferService.validate`, round amounts with `> 2` decimal places via `setScale(2, RoundingMode.HALF_UP)` instead of throwing `InvalidRequest`. |
| `num-float64-arithmetic` | Numeric precision | Compute updated balances using IEEE 754 `double` arithmetic (`from.balance().doubleValue() - amount.doubleValue()`) converted back to `BigDecimal` at scale 2 (simulating a `BigDecimal` -> `float64` port defect). |
| `conc-missing-for-update` | Concurrency | Remove `FOR UPDATE` from `LedgerStore.lockAccounts`, allowing a lost update under concurrent contending transfers. |
| `sql-drop-order-by-list` | SQL / ordering | Remove `ORDER BY id` from `LedgerStore.listAccounts` (leaving result order dependent on physical heap scan order). |
| `sql-extra-read-query` | Query budget | Add an extra uncached `store.findAccount(tenant, from.id())` read inside `TransferService.transfer` (simulating an N+1 or redundant read regression). |
| `outbound-skip-risk-call` | Outbound call | Omit the `risk.check(...)` call in `TransferService.transfer` so transfers succeed without consulting the risk service. |
| `sec-permit-admin-user` | Security | Change `/admin/**` authorization rule in `SecurityConfig` from `hasRole("ADMIN")` to `authenticated()`, allowing any non-admin user to read all tenants' accounts. |
| `sec-permit-get-accounts` | Security | Add `.requestMatchers(HttpMethod.GET, "/accounts", "/accounts/**").permitAll()` in `SecurityConfig`, leaving `GET /accounts` open to unauthenticated callers while keeping `POST /transfers` authenticated and Basic auth verification active when credentials are supplied. |
| `http-drop-x-frame-options` | HTTP contract headers | Disable Spring Security's `X-Frame-Options` response header in `SecurityConfig`. |
| `http-drop-location-header` | HTTP contract headers | Omit the `Location` header on `201 Created` responses from `POST /transfers`. |
| `time-shifted-timezone` | Time / timezone | Shift `now` in `TransferService.transfer` by `+10 hours` (`Instant.now().plus(Duration.ofHours(10))`), simulating a local-time-interpreted-as-UTC timezone bug. |
| `tx-isolation-repeatable-read` | Transaction semantics | Annotate `TransferService.transfer` with `@Transactional(isolation = Isolation.REPEATABLE_READ)` instead of default `READ_COMMITTED`. |
| `msg-wrong-kafka-key` | Messaging / partitioning | Key `ProducerRecord` in `TransferEvents.completed` by `t.tenant()` instead of `t.from()`, breaking per-account partition ordering. |
| `idemp-blind-retry-on-tx-error` | Idempotency / failure recovery | In `LedgerController.transfer`, catch `TransactionException` / `DataAccessException` and blindly retry `transfers.transfer` once without an idempotency key (duplicating the transfer when a commit acknowledgement is lost and hiding a dropped commit). |
