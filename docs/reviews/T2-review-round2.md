# T2 review, round 2 — the oracle

Reviewer: Grok 4.7. Author of the oracle: Claude Opus 5.5. This review did not change anything under `oracle/`.

Overall: do not mark 🎯T2 achieved. The six round-1 holes in the comparator are closed on the cases that showed them, a correct pgx read of one fixture endpoint passes, and a quiet same-build replay of all 24 cases passes five times. The repair's own concurrency gate does not: while two self-tests and a third full self-test shared the machine, every same-build replay of `broker-down` reported a difference.

## The six round-1 findings

1. **A late Kafka produce becomes "no message", and one such control run turns the message channel off. Fixed.** Measured on a quiet machine: `noise` for the whole suite exited 0 ([flaky.json](T2-round2/flaky.json)), and five replays of all 24 cases passed, including `transfer-ok`, `transfer-decimal`, `transfer-exact-balance` and `transfer-cross-tenant`. On the overlapping self-tests, `selfcheck` reported `453 checks, 0 missed` on every run before the replay; a dropped message was not swallowed. Replaying `stand-drop-message.yaml` (the event published to `ledger.review-dropped`) exited 1: message, item 0, `/topic`, `ledger.transfers` vs `ledger.review-dropped`. The same stand against a noise file with an `unstable` message entry exited 2: `transfer-ok` is an error, `the noise file marks message unstable (not comparable)`. The log line is in [plaus.json](T2-round2/plaus.json).

2. **A changed read predicate is invisible when the row count stays the same. Fixed.** `stand-drop-tenant-read.yaml` on `transfer-ok` alone exited 1. First item: sql, item 8, step `3:balance-from`, `/sql`, `SELECT id, tenant, owner, balance, updated_at FROM accounts WHERE tenant = $1 AND id = $2` vs the same statement `WHERE id = $1`. With `cache-tenant-isolation` as well, that case fails on http `/status` 404 vs 200, and the SQL text is named there too. [channels.json](T2-round2/channels.json).

3. **A constant generated timestamp passes. Partly fixed.** `stand-clock.yaml` (every generated instant rewritten to `2020-01-01T00:00:00Z`) exited 1. The http, sql, message and state channels each name that instant against the step window `2026-12-10T05:01:33.986539Z`–`2026-12-10T05:01:37.989068Z`. A constant one second later still passes, and so does truncation to a whole second. See the new findings. Both of those candidate recordings show the rewritten value (`tstz:2026-12-10T05:04:32.538249Z` with the `plus1s` defect logged, and `2026-12-10T05:04:41Z` with no fraction for `truncate-sec`).

4. **pgjdbc and pgx record five shapes differently. Fixed.** `TestReviewEquivalenceGaps` passed: 27 transactions on each side, `equal true` ([pgequiv-diff.txt](T2-round2/pgequiv-diff.txt)). The shared record has `num:100.00` and `num:100` as different values, `tstz:infinity`, `ts:infinity`, `interval:14mon3d14400000000us`, one `SELECT id FROM extra ORDER BY id` with tag `SELECT 26` (the fetch-size read is not repeated), two `FETCH 2` rows for the declared cursor, and the multi-statement simple query split into two `INSERT`s.

5. **JSON and numeric scale are not compared. Fixed.** `stand-numbers.yaml` exited 1: http, item 0, step `0:transfer`, `/body/value/amount`, `30.0` vs `30`. The driver record above keeps `num:100.00` distinct from `num:100`.

6. **Two oracle runs lose the PostgreSQL server. Fixed as that symptom.** The overlapping full self-test and both concurrent runs finished their recordings. No case died with `unexpected EOF` or `the database system is in recovery mode`. The runs failed later, on `broker-down`, which is the new finding below.

## Criteria

### 1. Recording captures the channels — MET

Measured on the `transfer-ok` recording written by the channels attack, directory `jago-review-t2r2-channels/ref` (removed with the other review scratch after these figures were taken).

`transfer-ok` (`POST /transfers`): 5 HTTP exchanges, 16 SQL statements, 5 transactions (a commit of 8 statements, a read-only commit, a read-only rollback, two implicit autocommit commits), 1 outbound call, 1 Kafka record (`ledger.transfers`, key `a1`, partition 2), 2 peer observations, 3 housekeeping statements, no anomalies. Final state: `accounts` 5 rows, `transfers` 1, `entries` 2. The transfer insert binds are `uuid:…`, `text:t1`, `text:a1`, `text:a2`, `num:30.00`, `text:COMPLETED`, `tstz:2026-12-10T05:00:52.502414Z`.

`make oracle-vet` passed (`go vet ./oracle/...`). `make oracle-test` (cv job 1044) exited 0; `oracle/internal/pgwire` ran in 21s against real Postgres. The full self-test recorded all 24 cases before its replay failed.

### 2. Same-build replay stays within noise — PARTLY MET

Quiet machine. The flaky attack recorded the suite, derived noise (exit 0) and replayed the same JVM five times. Each replay exited 0 with `result: PASS (24 passed, 0 failed, 0 errors)`. `broker-down`, `transfer-ok` and `transfer-decimal` are among the passes. Case times in that window were about 4.5s.

Machine shared. cv job 1045 (`make oracle-selftest-full`) and cv job 1046 (`make oracle-selftest-concurrent`, two self-tests) ran together from 14:51, and other `jago-oracle` containers were already up. All three same-build replays failed on one case:

| Run | `broker-down` | What was named |
|---|---|---|
| full, `jago-oracle-selftest.ScVNnq` | FAIL | http and sql and state: generated instant `2026-12-10T04:51:50.996830Z` outside `[2026-12-10T04:51:42.54085Z, 2026-12-10T04:51:49.640216Z]`; message item 1 present, reference has no such item (key `a1`, the transfer whose event the outage is supposed to lose) |
| concurrent run a, `…4jhqIq` | FAIL | the same pair: instant `2026-12-10T04:49:47.027520Z` outside the window, and message item 1 (key `a1`) not in the reference |
| concurrent run b, `…0kcqJZ` | FAIL | message item 1 (key `a1`) not in the reference. The instant check did not fire on this run |

The reference and both control runs of the full self-test each have one message, key `a2` (the second transfer, after the broker is back). The first step lasts about 10s and its `createdAt` falls several seconds before the response. The candidate replay has two messages; the extra one is key `a1`, created about 8s into the step, and the response follows it by about 2s. The producer gives up after `delivery.timeout.ms=5000` while the forwarder is supposed to refuse connections for `downFor: 10s` (`broker-down` in [suite.yaml](../../oracle/fixture/ledger/suite.yaml)). Under that load the produce landed anyway. `selfcheck` had already passed (`453 checks, 0 missed`) on each of these runs, so the comparator was noticing planted mutations; the replay difference is the service's own record.

Two short recordings at once, after the suite replays, both exited 0 (`transfer-ok` and `get-account`, [tworuns.json](T2-round2/tworuns.json)). That does not cover `broker-down`. A second concurrent self-test with nothing else on the machine was not run: when the attacks finished, two other ledger replays were already holding `jago-oracle` containers.

### 3. A difference names the operation, the channel and the first item — MET

Every difference below is on `transfer-ok` (`POST /transfers`), `transfer-decimal` (`POST /transfers`), `cache-tenant-isolation` (`GET /accounts/{id}`) or `get-account` (`GET /accounts/{id}`). The case line carries the operation. Message items have an empty step; the case line still names the operation.

| Stand | Exit | First item |
|---|---|---|
| `stand-header.yaml` | 1 | http, item 0, step `0:transfer`, `/headers/Cache-Control`: `no-cache, no-store, max-age=0, must-revalidate` vs `private, max-age=86400` |
| `stand-numbers.yaml` | 1 | http, item 0, `/body/value/amount`: `30.0` vs `30` |
| `stand-clock.yaml` | 1 | http, item 0, `/body/value/createdAt`: the step window vs `2020-01-01T00:00:00Z`. sql, message and state name it too |
| `stand-bind-swap.yaml` | 1 | sql, item 0, `/params/1`: `text:a1` vs `text:a2` |
| `stand-extra-read.yaml` | 1 | sql, item 0, `/sql`: the `FOR UPDATE` lock vs `SELECT id FROM accounts WHERE tenant = $1`. tx item 0, `/effects/0`: `LOCK accounts` vs `READ accounts` |
| `stand-split-tx.yaml` | 1 | sql, item 2, `/tx`: `tx1` vs `tx2`. tx item 0, `/effects/2`: `UPDATE accounts` missing. peer item 0, `/rows/0/1`: `int:2` vs `int:0` |
| `stand-rollback-replay.yaml` | 1 | sql, item 6, step `1:read-back`: the read of `transfers` vs `SELECT setval('entries_id_seq', 1, false)`. tx item 0, `/outcome`: `commit` vs `rollback` |
| `stand-drop-tenant-read.yaml` | 1 | sql, item 8, the account lookup with and without `tenant = $1`. See finding 2 |
| `stand-hidden-column.yaml` | 1 | sql, item 0, the trigger's `DO` block installed by `connection-init-sql` during the step. state item 7, table `entries`, `/row/tenant`: `text:t1` vs `text:tampered` |
| `stand-message-key.yaml` | 1 | message, item 0, `/key`: `a1` vs `not-a1` |
| `stand-outbound-repeat.yaml` | 1 | outbound, item 1, the second `POST /risk/check` |
| `stand-drop-message.yaml` | 1 | message, item 0, `/topic`: `ledger.transfers` vs `ledger.review-dropped` |
| `stand-time-split.yaml` | 1 | http, item 3, `/body/value/updatedAt` must equal the transfer `createdAt`; the binds were spread a second apart |
| `stand-seq-offset.yaml` | 1 | sql, item 0, `SELECT setval('entries_id_seq', 1000, false)`. state item 7, table `entries`, `/row/id`: `int:1` vs `int:1000` |
| `stand-shuffle-rows.yaml` | 1 | http, item 3, `updatedAt` of `a1` is the seed instant. state item 3, table `accounts`, `a3`'s `updated_at` is the transfer instant |
| `stand-uuid-fixed.yaml` on `transfer-ok` and `transfer-decimal` | 1 | `transfer-ok` passes. `transfer-decimal` fails: http, `/0/body/value/id#0`, expected a UUID not generated in another case, actual `11111111-1111-4111-8111-111111111111` |
| `stand-plus1s.yaml`, `stand-truncate.yaml` | 0 | no difference. See the new findings |
| pgx `stand-pgx-account.yaml` on `get-account` | 0 | no difference. See the candidate experiment |

`stand-hidden-column.yaml` leads with the installer statement because exact SQL now includes it. The tampered column is in the same report. Judgement: the report names the column the HTTP body never carries.

### 4. One author, and not a converter author — MET

`git log -- oracle/` is eight commits, all by Marcelo Cantos, each with exactly one trailer, `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`: `dc43a70`, `33d9b27`, `9336104`, `c67f1ea`, `4797057`, `a65079e`, `3541bd4`, `6c2d53a`. No commit under `oracle/` carries Claude Fable 5.2, Claude Sonnet 5.5 or Grok. Recordings are produced at runtime and are not committed.

## The correct pgx candidate

`stand-pgx-account.yaml` is a Go process using pgx v5 that serves `GET /accounts/{id}` with the fixture's SQL text, HTTP Basic, the tenant header, the JSON body and the Spring Security contract headers. It does not copy pgjdbc's session setup. Replay against the fixture's `get-account` reference exited 0 ([candidate.json](T2-round2/candidate.json)).

Compared SQL, three statements, identical text and binds: `SELECT id, tenant, owner, balance, updated_at FROM accounts WHERE tenant = $1 AND id = $2` with `(text:t1, text:a1)`, `(text:t1, text:b1)` and `(text:t1, text:zz)`. Both sides: three implicit read-committed commits. Housekeeping was not compared: the JVM recorded `SET application_name = 'PostgreSQL JDBC Driver'`, an empty statement and `SHOW TRANSACTION ISOLATION LEVEL`; pgx recorded `-- ping`. The report lists `3 driver housekeeping statements not compared`. Session startup differed and is information only: `TimeZone` `Australia/Melbourne` vs empty, `DateStyle` `ISO` vs empty, `client_encoding` `UTF8` vs empty.

Measured: for this read, exact SQL does not turn pgx's housekeeping, startup parameters, prepared-statement names or parameter type OIDs into a difference. The README's list of housekeeping held.

## New findings, by severity

1. **`broker-down` is not stable when several oracle runs share the machine.** Measured on cv jobs 1045 and 1046, case `broker-down`, as in the table under criterion 2. The reference and both controls lost the first event; the replay recorded it, and on two of the three replays the generated instant then fell outside the step window because the response was no longer waiting out a failed send. A quiet series of five replays did not reproduce it. Plausible for any later run that shares the host with another recording. The concurrent gate the repair added exits 1 on this case in the run this review executed.

2. **A generated instant one second late, or truncated to a whole second, passes.** Measured: `stand-plus1s.yaml` and `stand-truncate.yaml`, replay exit 0, on `transfer-ok`. The candidate logs show the defect ran (`wrapping connection for defect plus1s` / `truncate-sec`, and `rewrote the kafka value`). The stored instant is `2026-12-10T05:04:32.538249Z` and `2026-12-10T05:04:41Z`. Decision D3 and D20: plausibility against the step window, tolerance 2s, and instants under a second apart may coincide. A converted ledger can stamp a clock that is a second off, or drop fractional seconds, and pass.

3. **One fixed version-4 UUID passes a case that generates a single id.** Measured: `stand-uuid-fixed.yaml`, `transfer-ok` result pass, with `11111111-1111-4111-8111-111111111111` on the HTTP id and the insert binds. `transfer-decimal` in the same replay fails because that UUID was reused. A suite of one case does not see the reuse. Judgement: this is D20's version check working as written; it is a hole only for a reference that never generates a second id.

## D20, each remaining leniency

Judgement except where a measurement is named.

- **Driver housekeeping.** The pgx candidate issued different housekeeping and passed, while its real `SELECT` was compared. An extra `SELECT 1` or catalogue lookup can hide. Replacing the account `SELECT` with one of those would remove a compared statement, which the tenant-predicate stand shows is reported. A wrong business result does not get through by being classified as housekeeping.
- **Startup parameters (`TimeZone`, `DateStyle`, `client_encoding`).** Measured on the passing pgx candidate: they differ and are information only. This read's `timestamptz` values still matched. A result that depends on `DateStyle` and survives canonical form would pass. Not shown on this fixture.
- **Response headers outside the contract set.** `Cache-Control` is in the set and `stand-header.yaml` fails. A header the set omits is information. The fixture's extra contract headers are what make the security headers count.
- **Masked values, plausibility only.** Measured holes: +1s and whole-second truncation pass; a fixed UUID passes one case and fails the next; `2020-01-01` fails; spreading one shared instant across a second fails (`stand-time-split.yaml`); swapping `updated_at` between `a1` and `a3` fails (`stand-shuffle-rows.yaml`). A sequence id is not masked when the controls agree: `int:1` vs `int:1000` on `entries` fails (`stand-seq-offset.yaml`).
- **Row order in a table, and order inside a parallel step.** Not re-tested this round. The state projection sorts rows by content, so two states with the same rows in a different order compare equal. An HTTP JSON array is walked by index, so a different list order is a difference. Judgement from `oracle/internal/project`.
- **`numbers: value`, `sqlMode: writes`, `compareStartup: false`.** The ledger suite uses none of them. A candidate cannot turn them on. A suite that does is named in the report. That is a choice of the recording role, and it would widen what a wrong service can pass.
- **Error text, connection numbers, prepared-statement names, simple versus extended protocol, the kind of a transport failure past refused, closed or timed out.** The pgx candidate used pgx's default extended protocol against the JVM recording and passed, so statement names and parameter OIDs were not a difference on this read. A statement with its values written into the SQL text still differs by text; the README says so, and this review did not re-test that shape.

## Ways a wrong implementation passes

Measured:

- Every generated instant shifted one second later, on the body, the binds and the Kafka value (`stand-plus1s.yaml`).
- Every generated instant truncated to a whole second (`stand-truncate.yaml`).
- One constant version-4 UUID for the transfer id, on a reference that contains only `transfer-ok` (`stand-uuid-fixed.yaml`; adding `transfer-decimal` catches the reuse).
- Driver housekeeping and startup `TimeZone` / `DateStyle` / `client_encoding` that differ from pgjdbc, on `GET /accounts/{id}` (`stand-pgx-account.yaml`).
- The first Kafka event of `broker-down` present or absent, when the three runs used for noise happened to agree and a later run did not (cv jobs 1045 and 1046). The report then fails; it does not pass. The hole is the reverse of round 1: a correct second instance can be failed, or a flaky one accepted, because three runs missed the variation.

From D20 and the code, not re-tested here (judgement):

- An in-process cache, a log line, a metric, or a timing change, until it changes a compared read or response.
- A response header outside the contract set.
- Row order inside a table.
- A suite that opts out of exact SQL, exact numbers, or startup SQL.
- `COPY` (the case errors). The function-call protocol passes through unrecorded.
- An outbound call to anything that is not a declared HTTP stub.
- SQL after the service stops.
- A parallel group's other interleavings, when the control runs happened to agree.

## What has to change before T2 is achieved

Criterion 2, case `broker-down`. `make oracle-selftest-concurrent` has to pass when those two self-tests are the oracle workload on the machine: both replays report no difference, and the event the outage is supposed to lose is either lost in every run or present in every run. A produce that lands only on some runs has to make `noise` fail for that case, which it will if a control run sees it; three runs that miss it are what happened here. Lengthening the outage past `max.block.ms` (10s) and `delivery.timeout.ms` (5s), or failing the send on the request thread before the response, is the kind of change that would satisfy this review. A clean passing concurrent gate, with the log showing `broker-down` pass on both runs, would also satisfy it. This review did not get that run: other ledger replays were still up.

The one-second clock and the whole-second truncation are D3 as revised. They do not by themselves fail the letter of criterion 2, and they do mean a converted ledger can carry that clock and pass. That limit has to stay next to any later claim that the oracle accepted a port.

## Commands

`make oracle-vet`. cv jobs: 1044 `make oracle-test` (exit 0), 1045 `make oracle-selftest-full` (exit 1, overlapped 1046), 1046 `make oracle-selftest-concurrent` (exit 1, both runs). From `docs/reviews/T2-round2`, `GOWORK=off`, JDK 21 from `/usr/libexec/java_home -v 21`: `go run ./cmd/attack -mode channels|plaus|candidate|flaky|tworuns|pgequiv`. Results: [channels.json](T2-round2/channels.json), [plaus.json](T2-round2/plaus.json), [candidate.json](T2-round2/candidate.json), [flaky.json](T2-round2/flaky.json), [tworuns.json](T2-round2/tworuns.json), [pgequiv-diff.txt](T2-round2/pgequiv-diff.txt). The command list is [commands.txt](T2-round2/commands.txt).
