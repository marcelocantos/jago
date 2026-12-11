# 🎯T2 review, round 3

Judged commit `d17e9cce` (frozen worktree). Binary: `jago-oracle` built from that tree with `GOWORK=off`. Java: Temurin 21. Evidence labels: **measured** (this review, shipped binary), **sourced** (repo text), **judgement**.

## Overall: ACHIEVED WITH NAMED LIMITS

Criteria 1, 2, 3 and 4 are met on the runs below. Round 2's three failures are closed: a same-build replay no longer disagrees when two oracle runs share the machine, an instant one second late fails, a whole-second truncation fails, and a constant UUID fails on a one-case suite.

Two designed limits still let a wrong port pass, and the README states the first of them too broadly:

1. An instant **earlier** than the true value passes when it still falls inside the window from the step's request to the oracle's first sighting. Measured on `transfer-ok`: early by 100ms and by 250ms passes; early by 400ms fails; late by 100ms, 500ms, 1s and 2s fails. The window on these runs was about 280–330ms wide, and the value is generated at the end of it, so the late side has about a millisecond of room and the early side has the whole window. The README says an instant wrong by less than that time passes. That sentence is wrong for a late instant. Under the maker's heavier-load figure of 1.6s (sourced, not re-measured here) a larger early error would pass.
2. Truncating the one generated instant to milliseconds passes. The precision line was: lost 3 digits, probability 0.0037, reported only at ≤ 1e-5. Truncation to whole seconds fails.

Smaller limits, also named below: a fresh version-4 id whose high 48 bits are a function of the request; a message published before commit when the transaction still commits; a `SELECT 1` inside the transaction (listed as housekeeping); response-header order; a route template wider than the route that was hit; coverage of a request a filter rejects before the handler.

The worst of these is the early-instant window. It grows with how long the request takes, and a port that stamps instants early by less than that passes.

`go vet ./oracle/...` from the frozen tree exited 0 (**measured**). `make oracle-test` and `make oracle-selftest` were not run.

## Criterion 1 — MET

**Measured.** `jago-oracle record` of `oracle/fixture/ledger` (cv job 2036, exit 0, 24 cases, broker-down 187.9s). Load at start 70.28 93.79 103.56 (11:54), at end 62.90 81.28 94.44 (12:02). A petclinic oracle noise was already running (pid 18025).

`results/ref-transfer-ok.json` (case `transfer-ok`, operation `POST /transfers`, sqlMode exact, no anomalies):

| Channel | What was recorded |
|---|---|
| HTTP | 5 exchanges, including `POST /transfers` 201 |
| SQL | 16 statements with binds. The transfer insert binds `uuid:e4e3e19a-4979-4111-ba6c-ab79214b99d6`, `text:t1`, `text:a1`, `text:a2`, `num:30.00`, `text:COMPLETED`, `tstz:2026-12-11T00:54:59.61534Z`. 4 housekeeping statements beside those. |
| Transaction | 5 boundaries (the write commits; later reads are separate) |
| Message | 1 record, topic `ledger.transfers`, partition 2, key `a1`. The recording also has `index` and `seen`, which the comparator does not use (finding 9). |
| Outbound | 1 `POST /risk/check` |
| State | tables `accounts`, `entries`, `transfers` |
| Peer | 2 observations |

## Criterion 2 — MET

**Measured.** Same stand, same build, the noise file from the recording above.

| Run | cv | Result | Load |
|---|---|---|---|
| noise, reference plus 2 controls | 2041, exit 0, 12:02–12:12 | "noise from 3 runs", 24 cases | start 60.34 79.49 93.49, end 68.10 74.65 83.83 |
| replay | 2051, exit 0, 12:15–12:25 | pass, 24 passed, 0 failed, 0 errors | start 84.43 76.44 82.80, end 69.60 103.04 109.42 |
| replay A, concurrent with B | 2064, exit 0, 12:27–12:39 | pass, 24, including broker-down | start 95.34 102.43 108.26, end 128.04 173.26 153.23 |
| replay B, concurrent with A | 2065, exit 0, same window | pass, 24, including broker-down | same |

Reports: `results/replay1.json`, `results/replayA.json`, `results/replayB.json`. No case had a difference or an info entry on replay 1. Beside the concurrent pair: gouml parity, pigeon bullseye, and `jago-r6-full` (cv 2061, a web-worktree script, ended 12:34, so it overlapped the first seven minutes). No false difference.

Round 2's `broker-down` disagreement did not recur. Commands: `commands/criterion2.txt`.

## Criterion 3 — MET

**Measured.** Every failing report from the variant batch names the case's operation, a channel, and a path. The first item matched the change for the variants in the table below. Two wrinkles, neither of which let a wrong port pass:

- `stand-message-key` (this review's build, key `a2` instead of `a1`) reports one difference, `message /partition` expected 2 actual 0, with `more: 1`. The key itself is the unprinted second position. Partition 0 is the real partition of key `a2`. The defect is reported.
- Round 1 `stand-hidden-column` reports a timestamp first, against a window of **negative** width (−169ms: the sighting used is before the request). The tamper is also reported (`state /row/tenant` `text:t1` vs `text:tampered`, and the injected SQL). Finding 8.

## Criterion 4 — MET

**Measured** on `git log` of `oracle/` at `d17e9cce`: 21 commits, every one with exactly one trailer `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` and no other co-author. The author line is Marcelo Cantos, which is the account the delegate commits as. **Sourced** from `docs/roles.md`: the oracle maker is the Claude Opus 5.5 delegate and may edit `oracle/`; converter makers may not; the clerk (Grok 4.7 delegate) owns reference recordings. No JSON recording is committed under `oracle/`. `bed82d21` (Fable) matched a pickaxe of the Makefile only because that commit is large; its files are `Makefile` and `internal/frontend/`, not `oracle/`.

## Variant table

Patches: `docs/reviews/T2-round3/patches/`. Stands: `docs/reviews/T2-round3/stands/`. Rebuild notes: `commands/rebuild-and-replay.txt`. Each row is one replay of the named stand against a stock reference of the named case. **Measured.**

| Change | Case | Result | First item |
|---|---|---|---|
| Extra `SELECT id` inside the transfer transaction | transfer-ok | fail | sql `/sql` |
| Extra `SELECT 1` inside the transaction | transfer-ok | **pass** | listed as housekeeping (`SELECT 1` in the residual). Finding 4. |
| Credit journal insert omitted | transfer-ok | fail | sql `/sql` |
| Credit insert moved to after commit | transfer-ok | fail | sql `/tx` |
| Isolation `REPEATABLE READ` | transfer-ok | fail | tx `/isolation` read committed → repeatable read |
| GET transfer not read-only | transfer-ok | fail | sql `/tx` `tx1` → `tx1 (autocommit)`; tx `/implicit` also differs |
| Lock binds swapped | transfer-ok | fail | sql `/params/1` |
| `entries.tenant` set to `tampered` | transfer-ok | fail | sql `/sql` (the extra update) |
| No Kafka record | transfer-ok | fail | message |
| Kafka send twice | transfer-ok | fail | message |
| Message key is the destination account | transfer-ok | fail | message `/partition` 2 → 0 (`more: 1` is the key) |
| Header `event-type` `transfer.done` | transfer-ok | fail | message `/headers/0/1` |
| Partition pinned to 0 | transfer-ok | fail | message `/partition` |
| Publish before commit, and not after | transfer-ok | **pass** | content matches. Finding 5. |
| Same, on a transfer that rolls back | transfer-insufficient-funds | fail | message (a record the reference does not have) |
| Risk call header `X-Review: tampered` | transfer-ok | fail | outbound `/headers/X-Review` |
| Risk body amount + 0.01 | transfer-ok | fail | outbound `/body/value/amount` |
| Risk call made twice | transfer-ok | fail | outbound |
| Risk call skipped when `from` is `a3` | transfer-insufficient-funds | fail | outbound |
| Response `ETag` added | transfer-ok | fail | http `/headers/Etag` |
| `Cache-Control` dropped | transfer-ok | fail | http `/headers/Cache-Control` |
| `Content-Type` value `application/JSON` | transfer-ok | fail | http `/headers/Content-Type` |
| `Expires` emitted before `Pragma` | transfer-ok | **pass** | headers are a map. Finding 6. |
| Insufficient funds returns 400 | transfer-insufficient-funds | fail | http `/status` |
| Amount scale 0 (`30` instead of `30.00`) | transfer-ok | fail | http `/body/value/amount` |
| Amount + 0.01 | transfer-ok | fail | http `/body/value/amount` |
| Same instant, offset +10 | transfer-ok | **pass** | wire value is the same UTC instant |
| Instant + 10 hours | transfer-ok | fail | http `/body/value/createdAt` |
| Fresh UUID version 7 | transfer-ok | fail | http `/headers/Location` |
| Fresh version 4, high 48 bits from the request | transfer-ok | **pass** | prefixes `190442d2-6d4d` match across the two runs; the rest differs. Finding 3. |
| Admin list reversed in Java | admin-list | fail | http `/body/value/0/balance` |
| `ORDER BY id` removed, rows reversed | list-accounts | fail | http `/body/value/0/balance`; sql text also differs |
| Successful transfer rolled back | transfer-ok | fail | http `/status` |
| Read-back amount + 1, only the second response | transfer-ok | fail | http `/body/value/amount` |
| No row lock, but only while another transfer overlaps the commit | transfer-ok (alone) | pass | the lock is still taken |
| Same | concurrent-held | fail | http `/status` 409 → 201; sql, tx outcome and a second message also differ |

Clock edges, stock jar, `transfer-ok` (**measured**). Windows on the late runs were 278–331ms wide.

| Skew | Result |
|---|---|
| late 100ms, 500ms, 1s, 2s | fail, http `/body/value/createdAt` outside the window |
| early 100ms, early 250ms | pass |
| early 400ms | fail, the instant is before the request |
| truncate to `SECONDS` | fail |
| truncate to `MILLIS` | pass (probability 0.0037) |
| `--ledger.id-generator=fixed`, one case and two cases | fail, http `/body/value/id` |
| `--ledger.id-generator=derived` (stable v4), one case and two cases | fail, http `/body/value/id` |

## Round 1 and round 2 stands

Unmodified stands under `docs/reviews/T2/stands/` and `docs/reviews/T2-round2/stands/`, replayed against a stock `transfer-ok` reference (two cases where the original attack did). **Measured.** Exit 1 unless noted.

| Stand | First item | Earlier finding |
|---|---|---|
| r1 header, numbers, clock, bind-swap, extra-read, split-tx, rollback-replay, drop-tenant-read, hidden-column, message-key, outbound-repeat | each fails on http, sql, message or outbound | round 1 catches still fail |
| r1 drop-tenant on transfer-ok and cache-tenant-isolation | sql `/sql` | the dropped predicate is still visible in exact mode |
| r2 plus1s, truncate, time-split, seq-offset, shuffle-rows, drop-message, uuid-consistent, uuid-split | fail | round 2 leniencies that were repaired still fail |
| r2 uuid-fixed (two cases) | http `/body/value/id` | round 2 finding 3, fixed |
| r2 drop-message with a noise file that marks message unstable | **error, exit 2** | a missing message cannot pass behind an unstable channel |
| r2 pgx-account (Go pgx reimplementation of GET account) | pass, exit 0 | no false difference on that one read |

`r1-extra-read` and `r1-hidden-column` name a timestamp before the SQL change. For extra-read the instant is 3ms past the window and the SQL change is also listed. For hidden-column the window is inverted (finding 8) and the tenant tamper is also listed.

## Earlier findings

| Earlier finding | State |
|---|---|
| Round 1. Late produce recorded as "no message", and one such control makes the channel unstable | **Fixed.** A dropped message fails. An unstable noise entry is an error (exit 2), not a pass. |
| Round 1. A changed read predicate is invisible when the row count stays the same (writes mode) | **Fixed for the default.** The suite is exact SQL. `drop-tenant-read` fails on the statement text. `sqlMode: writes` remains an opt-out the suite can choose (**named**). |
| Round 1. A constant generated timestamp passes | **Fixed** for a large shift (`r1-clock`, `r2-plus1s` fail). An early shift inside the window still passes (finding 1). |
| Round 1. pgjdbc/pgx shape gaps (infinity, interval text, fetch size, multi-statement) | **Partly re-checked.** The pgx reimplementation of `get-account` passes with no difference. Infinity, interval and fetch size were not re-run. Fetch counts are not in the compared view (finding 9). |
| Round 1. JSON and numeric scale not compared | **Fixed.** Scale 0 and a last-digit change both fail. `r1-numbers` fails. |
| Round 1. Concurrent self-test lost Postgres | **Not reproduced.** Two full replays at once, both including broker-down, both passed. The self-test harness itself was not re-run. |
| Round 2. `broker-down` differs between same-build runs that share the machine | **Fixed** on the concurrent pair above. |
| Round 2. An instant one second late, or truncated to whole seconds, passes | **Fixed.** Both fail. Truncation to milliseconds still passes (finding 2, named). |
| Round 2. One fixed v4 UUID passes a one-case suite | **Fixed.** `id-fixed` and `r2-uuid-fixed` fail. A fresh id that is only partly random still passes (finding 3). |

## D27

**Measured.**

- `suite-mislabel.yaml` labels `list-accounts` as `DELETE /nope` while both requests are `GET /accounts`. Record warns. Replay exits 2: "the case declares operation DELETE /nope, but no request the candidate sent matches it (sent: GET /accounts)". Differences would still be listed; this case had none. `results/d27-mislabel.json`.
- `suite-broad.yaml` labels `get-account` as `GET /{a}/{b}`. Replay exits 0. Covered is `GET /accounts/a1`, `GET /accounts/b1`, `GET /accounts/zz`. A template wider than the route is not an error (finding 7).
- From replay 1: `unauthenticated` sends `POST /transfers`, gets 401, and `covered` is `POST /transfers`. `missing-tenant` sends `GET /accounts` with a bad tenant, gets 400, and `covered` is `GET /accounts`. A request the filter rejects before the handler counts as covering the operation. That matches D27's wording (the request was sent). It does mean a case can claim an operation whose handler never ran.

## Masks against the report

**Measured** on replay 1, case `transfer-ok`. The leniencies list every masked instant and UUID with its check and its window, the housekeeping statements by text, response headers outside the contract set (`Date`), outbound headers outside the set (`User-Agent`), session start-up parameters, and physical row order. The report's `limits` list is the six lines in `compare.go`.

Positions the comparator skips and the report does not list (finding 9):

- A Kafka record's `index` (offset) and, as a field of its own, header order. The record timestamp's window **is** stated on that leniency: from when the candidate started, not from the step.
- Portal fetch counts and `partial`. They are on the statement and not in the SQL view.
- The cell values of a `SELECT`. The view keeps the command tag (`SELECT n`), the text and the binds. A different text is caught. A same text with different returned cells is not a compared position; the final table state is compared separately.
- The order of response headers. Values of contract headers are compared.

`SELECT 1` is skipped and **is** listed, by its text, in the housekeeping residual. That one is disclosed.

## What the oracle does not observe

**Sourced** from `oracle/README.md` "Known limits" and from the `limits` array on every report. **Judgement** on each.

An owner can live with: in-process caches except through a stale read; logs and metrics; TLS to Postgres refused rather than silently missed; `COPY` and the function-call protocol as errors; driver `SET`s and start-up parameters in `info`; physical row order; one interleaving per parallel group; the broker shared across cases; Kafka consume not driven; transactional producers as an error; SQL after stop; a peer `after-end` that does not fire when the session drops.

These let a wrong port pass, and they are the ones that matter:

- **Early instants inside the window** (finding 1). Worst. The bound is the request duration, which the maker measured at 1.6s under load. A late instant of 100ms already fails, so the README's symmetric sentence is the part that is wrong.
- **Millisecond truncation of a single instant** (finding 2). A port that stores `timestamp(3)` passes a case with two sub-second instants.
- **A fresh id that is a function of the request in part** (finding 3). A stable derived id fails, so D24 does what it says. It does not require the id to be independent of the request.
- **Publish before commit when the commit still happens** (finding 5). The rollback case is caught, which is the durable bug. The race is the README's timing limit.
- **Anything but a declared HTTP stub.** A port that calls a different host, or HTTPS, is invisible. Named, and it is the largest hole outside the clock: the oracle cannot see the call at all.
- **Work later than `settleQuiet` (1s).** A port that publishes a second later is not waited for.

The README list is not complete. It does not mention fetch counts, `SELECT` cell values, message offsets, or header order (finding 9). Those four are weaker than the clock window: a different statement is still caught by its text, and header order is not part of HTTP's meaning.

## Findings

1. **The README's instant sentence is wrong on the late side.** An instant late by less than the request-to-sighting time does not pass, because the value is generated at the sighting. Early by less than that time does pass.
   Reproduction: stock jar, `--ledger.clock-skew=100ms` (fail), `500ms`, `1s`, `2s` (fail), `-100ms` (pass), `-250ms` (pass), `-400ms` (fail). Stands `stands/clock-*.yaml` and `stands/clock-early-*.yaml`, reference of `transfer-ok`. Reports `results/clock-100ms.json`, `results/clock-early-250ms.json`, `results/clock-early-400ms.json`.

2. **Truncation to milliseconds passes; truncation to seconds fails.**
   Reproduction: `--ledger.clock-truncate=MILLIS` exits 0 (precision probability 0.0037). `--ledger.clock-truncate=SECONDS` exits 1. Stands `stands/trunc-MILLIS.yaml`, `stands/trunc-SECONDS.yaml`.

3. **A fresh version-4 id derived from the request passes.**
   Reproduction: `--ledger.defect=uuid-derived-fresh`. The two runs' ids were `190442d2-6d4d-404d-9464-c68a0ba88fe4` and `190442d2-6d4d-4f9e-8f8e-2e4bc4740752` (`results/uuid-derived-fresh-ids.json`). Exit 0. `--ledger.id-generator=fixed` and `derived` exit 1.

4. **`SELECT 1` inside the transaction passes, and the report says so.**
   Reproduction: `--ledger.defect=extra-select1`, exit 0. The leniency residual includes `SELECT 1`. An ordinary extra `SELECT id` (`extra-sql`) exits 1 on sql `/sql`.

5. **A message sent before commit passes when the transaction commits, and fails when it rolls back.**
   Reproduction: `--ledger.defect=message-before` on `transfer-ok` exits 0; the same stand on `transfer-insufficient-funds` exits 1 with a message difference.

6. **Response header order is not compared. Adding, dropping, or changing the case of a contract header is.**
   Reproduction: `header-order` exits 0. `header-add`, `header-drop`, `header-case` exit 1 on the http header path.

7. **A route template that matches too much is not an error. A label that matches nothing is.**
   Reproduction: `stands/suite-broad.yaml` (operation `GET /{a}/{b}` on `get-account`) exits 0, covered all three requests. `stands/suite-mislabel.yaml` (operation `DELETE /nope` on `list-accounts`) exits 2. Both suites need `schema.sql` and `seed.sql` beside them.

8. **A sighting from before the request inverts the window, and that spurious instant is named first.**
   Reproduction: unmodified `docs/reviews/T2/stands/stand-hidden-column.yaml` against a `transfer-ok` reference. `results/r1-hidden-column.json`. The window is −169ms (`[…08.912Z, …08.743Z]`). The first difference is `http /body/value/createdAt`. `state /row/tenant` and the injected SQL are also differences, so the port still fails.

9. **Message offset, fetch counts, `SELECT` cell values and header order are skipped and not listed.**
   Reproduction: `results/ref-transfer-ok.json` has `index` and `seen` on the message. Replay 1's leniencies for `transfer-ok` (`results/replay1.json`) do not mention index, fetches, or header order. They do mention housekeeping, `Date`, `User-Agent`, and row order.

## What I could not decide

- Whether a Kafka record timestamp moved by itself, with the payload instant left alone, would pass. The report's check text bounds it below by the service start (**measured** on replay 1). I did not build a probe that changes only that field.
- Infinity, interval encoding, and fetch size, from round 1 finding 4. The pgx stand for `get-account` passes; the other shapes were not re-run.
- `make oracle-test` and the thirteen-control self-test. The gate logs under `docs/reviews/T2-gate-1891/` are the maker's (**sourced**), not this review's evidence.
- The first `concurrent-only` build was a bad probe: the in-flight count dropped before Spring committed, so the lock was still taken and both replays passed. The rebuilt jar holds the count until `afterCompletion`. That replay is the one in the table.

## Named limits (the verdict)

- An instant may be early by up to the time from the request to the first sighting (250ms passed, 400ms failed, on a window of about 300ms). A late instant of 100ms fails. The README states this as symmetric. It is not.
- One instant truncated to milliseconds is below the precision test. Whole seconds are not.
- Generated ids are checked for version and, where every reference run differed, for freshness. They are not checked for independence from the request.
- A message's order relative to a commit that does happen is not compared. A message for a transaction that rolls back is.
- `SELECT 1` and the other housekeeping texts are not compared, and the report names them.
- Header order, message offsets, fetch counts and `SELECT` cell values are not compared. The first is harmless. The cell values are covered when the SQL text or the final state differs.
- Coverage is the request line. A filter rejection still covers. A `{placeholder}` segment matches any one segment.
- The README's other limits: non-stub and non-HTTP calls, `settleQuiet`, one interleaving, in-process state, driver housekeeping, physical row order.
