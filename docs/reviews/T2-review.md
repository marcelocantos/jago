# T2 review — the oracle

Reviewer: Grok 4.7. Author of the oracle: Claude Opus 5.5. This review did not change anything under `oracle/`.

Overall: do not mark 🎯T2 achieved. Recording, naming, and authorship hold. The same-build replay is clean when the machine is quiet, and the comparator names the channel and the first item for every difference it reports. Two holes are large enough that a converted service can be wrong and still pass, and one of them already made the maker's own self-check miss mutations.

## Criteria

### 1. Recording captures the channels — MET

Measured on the recording from `make oracle-selftest` job 965, directory `jago-oracle-selftest.AS5WcU/ref` (24 cases), read directly. Cases: `transfer-ok`, `transfer-insufficient-funds`, `stale-read`.

`transfer-ok` (`POST /transfers`): 5 HTTP exchanges, 1 outbound call to the risk stub, 1 Kafka record (`ledger.transfers`, key `a1`, partition 2). Bind values are decoded: the lock is `text:t1`, `text:a1`, `text:a2`; the transfer insert is `uuid:…`, `text:t1`, `text:a1`, `text:a2`, `num:30`, `text:COMPLETED`, `tstz:2026-12-09T23:32:05.470699Z`; the balance updates are `num:70` and `num:130`. Transactions, all on connection 1: an explicit read-write commit (8 statements), an explicit read-only commit, an explicit read-only rollback, and two implicit autocommit commits. Outcomes come from command tags plus ReadyForQuery (decision D6); the SQL list does not repeat `BEGIN` as a compared statement. Final state is every public base table: `accounts` (5 rows, columns id, tenant, owner, balance, updated_at), `transfers` (1 row), `entries` (2 rows). Two peer observations fired, before-commit and after-end. No anomalies.

`transfer-insufficient-funds`: the writing transaction's outcome is `rollback`, `entries` and `transfers` have 0 rows, `accounts` still has the 5 seed rows, there is no message, and the after-rollback peer fired.

`stale-read`: the same three tables, a lock plus the writes with decoded binds, one message, and the account read both before and after the transfer.

`make oracle-vet` passed (`go vet ./oracle/...`). `make oracle-test` (cv job 964) exited 0; the pgwire tests ran against real Postgres.

### 2. Same-build replay stays within noise — PARTLY MET

Same build, quiet machine. cv job 975, `make oracle-selftest`, alone: noise from 3 runs, 0 unstable subtrees; `selfcheck: 363 checks, 0 missed`; replay of a fresh JVM printed a pass for every case (the log's replay section has no FAIL line before the negative control); the negative control named `transfer-insufficient-funds`, `POST /transfers`, channel `http`, item 0, step `0:overdraw`, `/body/value/error`, expected `insufficient_funds`, actual `funds_insufficient`. The script printed `oracle-selftest: PASS`.

Same build, machine shared with another oracle run. cv job 965 ran `make oracle-selftest` while job 969 ran `make oracle-selftest-full`. Control run 2 recorded HTTP 201 and an empty message list for `transfer-decimal`, `transfer-exact-balance` and `transfer-cross-tenant`. The reference and control run 1 each had one message. Noise then marked the whole message channel unstable (`path` empty, kind `unstable`) and warned that the message "varies in structure between identical runs and is not compared". Self-check missed 9 mutations: for each of those three cases, a leaf change, dropping the last message, and duplicating the last message. `selfcheck: 363 checks, 9 missed`. The script failed before the same-build replay. The fixture publishes with `kafka.send` and does not wait (`TransferEvents.completed`). The recorder takes end offsets once, after the suite's 300ms settle (`kafkarec.ReadSince`). A produce that lands after that snapshot is recorded as no message. One such control run, and the channel is not compared at all.

Five replays of the whole suite did not finish. cv job 988, `go run ./cmd/attack -mode flaky`, recorded the suite and two controls while other oracle jobs held the rest of the `default` pool. `transfer-ok` messages were 0 in the reference, 1 in control 1 and 0 in control 2, so noise warned that the message "varies in structure between identical runs and is not compared" and marked that channel unstable. Control 1 of `concurrent-held` exited with `induced failure hold:h1 at step 0 never fired`. Noise exited 2 (`1 cases could not be judged`) and the five replays never started.

Five replays of `transfer-ok` alone, against the stable noise from the channel attack (0 unstable entries), all exited 0 with no difference: reports `replay-ok-1` through `replay-ok-5`. That case did not flake in this window. The full suite's noise derivation did.

Masking, measured on `transfer-ok` against a fresh recording and its noise file (0 unstable entries; 28 correlated positions in two groups, a timestamp and a UUID, and nothing else):

- Clock. Stand `stand-clock.yaml` rewrote every generated instant to `2020-01-01T00:00:00Z` on the HTTP body, the JDBC binds and the Kafka value together (15 occurrences in the candidate recording). The seed instant `2026-01-01T00:00:00Z` was left (3 occurrences, same as the reference). Replay exited 0. A service that stamps one constant time on every generated instant passes. This is decision D3 as implemented, and it is a real defect a converter can ship. Plausible: a Go port that uses a fixed clock, or that formats time in a way that collapses to one value the group accepts.
- Numbers. Stand `stand-numbers.yaml` rewrote JSON numbers whose fraction is all zeros (`30.00` to `30`) in HTTP bodies. The reference has five `30.00`; the candidate has two left (the Kafka value, which the proxy does not touch). Replay exited 0. `100.00` and `100` both record as `num:100` in the driver probe. Decision D4. A wrong scale on a trailing-zero amount passes. Low practical weight: `30.50` would not collapse, and `12.50` was left alone by the stand.
- Reads. Stand `stand-drop-tenant-read.yaml`, narrowed to `SELECT … FROM accounts WHERE tenant = ? AND id = ?` without `FOR UPDATE`, replayed against a `transfer-ok`-only reference: exit 0, no difference. The same stand against `transfer-ok` plus `cache-tenant-isolation`: `transfer-ok` still passes; `cache-tenant-isolation` fails on HTTP status, expected 404, actual 200. Writes mode compares plain reads as a count. A predicate change that still returns the same row is invisible. The suite's cross-tenant account read catches a global drop. A reference that does not include that case, or a drop on a query the HTTP response does not expose, passes. Plausible for a converter: the tenant predicate is the bug the fixture's own README says matters, and `transfer-ok` alone does not see it.

### 3. A difference names the operation, the channel and the first item — MET

Every difference the oracle reported, across the stands below, is on case `transfer-ok` (operation `POST /transfers`) or `cache-tenant-isolation` (`GET /accounts/{id}`), and the first item of each channel names a path and the two values. The printer's case line carries the operation. Message items have an empty step; the case line still names the operation.

| Stand | Exit | First item |
|---|---|---|
| `stand-header.yaml` | 1 | http, item 0, step `0:transfer`, `/headers/Cache-Control`: `no-cache, no-store, max-age=0, must-revalidate` vs `private, max-age=86400` |
| `stand-bind-swap.yaml` | 1 | sql, item 0, step `0:transfer`, `/params/1`: `text:a1` vs `text:a2` |
| `stand-extra-read.yaml` | 1 | sql, item 6, step `0:transfer`, `/reads`: 0 vs 1, detail names `SELECT id FROM accounts WHERE tenant = $1` |
| `stand-split-tx.yaml` | 1 | sql, item 2, `/tx`: `tx1` vs `tx2`. The tx channel is also named: item 0, `/effects/2`, expected `UPDATE accounts`, missing. Peer item 0, `/rows/0/1`: `int:2` vs `int:0` |
| `stand-rollback-replay.yaml` | 1 | sql, item 6, the replayed `INSERT INTO transfers` (not in the reference). The tx channel is also named: item 0, `/outcome`, `commit` vs `rollback`. State is not in the difference list, so the final rows matched |
| `stand-message-key.yaml` | 1 | message, item 0, `/key`: `a1` vs `not-a1`. Partition stayed 2 (murmur2 of `a1` is 2, checked by running `jago.review.KeySwap`) |
| `stand-outbound-repeat.yaml` | 1 | outbound, item 1, the whole second `POST /risk/check` |
| `stand-hidden-column.yaml` (pool primed before ready) | 1 | state, item 7, table `entries`, `/row/tenant`: `text:t1` vs `text:tampered`. No HTTP difference |
| `stand-drop-tenant-read.yaml` on accounts only, `transfer-ok` | 0 | no difference. See criterion 2 |
| same stand plus `cache-tenant-isolation` | 1 | that case, http, `/status`: 404 vs 200. `transfer-ok` still passes |
| `stand-numbers.yaml`, `stand-clock.yaml` | 0 | no difference. See criterion 2 |

`stand-split-tx.yaml` and `stand-rollback-replay.yaml` lead with the SQL channel. The transaction channel is in the same report and names the split (a missing effect) and the rollback (outcome). That is the channel the attack asked about, present and specific. Judgement: leading with SQL is reasonable, because the statement's transaction label and the replayed insert really differ; it is not a report on the wrong channel.

The first hidden-column attempt reported the trigger's `DO` block as SQL inside the step, because the pool ran `connection-init-sql` during the request. After the stand primed one authenticated read before it accepted the oracle's ready check, the only difference was the state column. The column the HTTP bodies never carry is caught.

### 4. One author, and not a converter author — MET

`git log -- oracle/` is four commits, all by Marcelo Cantos, each with exactly one trailer, `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`: `dc43a70`, `33d9b27`, `9336104`, `c67f1ea`. No commit under `oracle/` carries Claude Fable 5.2 or Claude Sonnet 5.5. Those two are the converter makers; both have commits elsewhere in the repository and none that touch `oracle/`. Recordings are produced at runtime by the oracle and are not committed. Judgement: the tree matches "one designated role", and that role is the oracle's author, not a converter author.

## Findings, by severity

1. A late Kafka produce becomes "no message", and one such control run turns the message channel off. Measured on `transfer-decimal`, `transfer-exact-balance`, `transfer-cross-tenant` in job 965 control run 2 (HTTP 201, `messages` empty). Self-check then missed the leaf, drop and duplicate mutations of those messages. Quiet job 975 did not reproduce it (0 unstable). Mechanism: async `kafka.send`, 300ms settle, one snapshot of end offsets. A candidate that publishes nothing passes whenever the noise file says the message subtree is unstable. Plausible under load, and the maker's gate already failed this way once on this machine.

2. A changed read predicate is invisible when the row and the read count stay the same. Measured: dropping `tenant = ?` from the account lookup passes `transfer-ok` and fails `cache-tenant-isolation` on HTTP status. The SQL channel does not name the predicate. Plausible for a converter. The suite catches the global form only in the case that asks as the other tenant.

3. A constant generated timestamp passes. Measured: `stand-clock.yaml`, replay exit 0, with `2020-01-01T00:00:00Z` on the body, the binds and the message, seed rows unchanged. Decision D3 says correlated values are checked for identity, not for value. Plausible.

4. pgjdbc and pgx do not record the same thing for four shapes the shipped proxy test does not cover. Measured by `TestReviewEquivalenceGaps` (real Postgres, both drivers, 27 transactions each). These matched: null of every column including arrays, interval and jsonb; unicode text with an emoji, CJK, a backslash, a quote and a newline; `numeric` `100.00` and `100` both as `num:100`, and `NaN` as `num:NaN`; `timestamptz` at offset +14 as `tstz:2026-12-09T11:00:00Z`; `timestamp` `2026-06-15T23:30:00.25`; `date` and `date` infinity; uuid; empty `bytea` and `bytea` containing `0x00`; `bool` false and true; `int4[]` and `text[]` with a null element (both drivers as the same binary hex); jsonb; float NaN and both infinities; a prepared insert reused with a later null; a three-row batch; `DECLARE` / `FETCH 2` / `FETCH 2` / `CLOSE`. These did not match:
   - `timestamptz` infinity: pgjdbc `oid1184:undecodable:infinity`, pgx `tstz:infinity`.
   - `timestamp` infinity: pgjdbc `oid1114:undecodable:infinity`, pgx `ts:infinity`.
   - `interval` of 1 year 2 months 3 days 4 hours: pgjdbc `oid1186:1 years 2 mons 3 days 4 hours` (text), pgx `interval:14mon3d14400000000us` (binary). The README states this limit. It is real.
   - `PreparedStatement.setFetchSize(2)` on `SELECT id FROM extra ORDER BY id`: pgjdbc records the select 12 times with tag `SUSPENDED` and once with `SELECT 0`. pgx records it once with `SELECT 26`. A Go port that does not emulate fetch size fails against a Java service that set one, and the other way around.
   - One simple-protocol string with two inserts: pgjdbc records two statements, pgx records one statement with tags `INSERT 0 1;INSERT 0 1`.

   Judgement: a Go candidate of a service that uses interval, timestamp infinity, a fetch size, or a multi-statement query will disagree with the JVM recording even when the logical statement is the same. That is a fitness gap for the oracle's job of judging a Go implementation. The arrays the README warns about did match for these two binary sends; the warning is about text versus binary, which this pair did not exercise.

5. JSON and numeric scale are not compared. Measured, `stand-numbers.yaml` exit 0, and `num:100` for both `100.00` and `100`. Decision D4. A trailing-zero amount rendered as an integer passes. Low severity.

6. `make oracle-selftest-full` (cv job 969) failed while job 965 was also running: `transfer-exact-balance` died with `database: unexpected EOF`, and the following cases failed with `the database system is in recovery mode` / `not yet accepting connections`. The script exited 2. A solo re-run was not started: the `default` pool stayed full (six holders, other oracle recordings among them) after job 988. The maker's job 948, earlier the same day, exited 0; that run is not this review's evidence. Judgement: the failure is the oracle losing its Postgres under two of its own runs, which is the same load that drops messages. It is not a clean result for the extra negative controls.

## Ways a wrong implementation passes

Measured:

- One constant instant for every generated timestamp (`stand-clock.yaml`).
- `30.00` written as `30` in JSON, and `numeric` `100.00` stored as `100` (`stand-numbers.yaml`, driver probe).
- The account lookup without its tenant predicate, on any case that does not observe another tenant's row (`transfer-ok` passed).
- A missing Kafka message, once noise has marked that case's message channel unstable (job 965, and `transfer-ok` itself in job 988, where the reference recorded no message and one control recorded one).

From the README and the code, not re-tested here (judgement, each one is a path a converted service can take):

- An in-process cache, a log line, a metric, or a timing change, until it changes a read the HTTP response shows.
- `COPY` (the case errors, so it cannot pass; `LISTEN`/`NOTIFY` and the function-call protocol pass through unrecorded, so they can).
- Session `SET search_path`, `TIME ZONE`, `statement_timeout`.
- An outbound call to anything that is not a declared HTTP stub, including HTTPS.
- SQL before the first step and after the service stops. The hidden-column stand had to prime the pool for exactly this reason: installer SQL in that window is not compared, and the row change still was.
- A parallel group's other interleavings, when the control runs happened to agree.
- Two control runs that happen not to vary a value that usually varies: the candidate then shows a false difference. The reverse of a hole, and the README states it. Job 965 is the other direction: a value that varied in structure was dropped from comparison.

## What has to change before T2 is achieved

- A produce that arrives after the snapshot has to be recorded, or a missing message has to stay a difference. One control run that drops a message must not mark the channel unstable. The self-check has to keep failing, loudly, when that happens; today it does fail, which is the right symptom, and the noise file is the wrong remedy.
- A read whose text or binds differ from the reference has to be reported, or the target's "names every difference" has to be rewritten so that read text is out of scope on purpose. As written, `transfer-ok` accepts a dropped tenant predicate.
- pgjdbc and pgx have to record one value for interval, for timestamp and timestamptz infinity, for a portal fetch, and for a multi-statement simple query, before a Go candidate can be judged on those statements.

The clock and the numeric scale are decisions D3 and D4, written down and now measured. They do not need to change for the letter of criterion 2. They do mean a converted ledger can carry a wrong clock and a collapsed scale and pass. That should stay visible next to any later claim that the oracle accepted a port.

## Commands

`make oracle-vet`. cv jobs, pool `default`: 964 `make oracle-test` (exit 0), 965 `make oracle-selftest` (exit 2, concurrent), 969 `make oracle-selftest-full` (exit 2, concurrent), 975 `make oracle-selftest` (exit 0, alone), 988 `go run ./cmd/attack -mode flaky` (exit 1, noise exit 2). Five `transfer-ok` replays are in [flaky-transfer-ok.txt](T2/flaky-transfer-ok.txt). `go run ./cmd/attack -mode pgequiv` failed the test; the statement diffs are in [pgequiv-diff.txt](T2/pgequiv-diff.txt). `go run ./cmd/attack -mode channels` wrote [channels.json](T2/channels.json). The corrected tenant and hidden replays are quoted above; the first-pass log is [channels-rerun.txt](T2/channels-rerun.txt). JDK 21 from `/usr/libexec/java_home -v 21`. Containers the oracle started were labelled `jago-oracle`.
