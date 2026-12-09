# Oracle decisions

Choices the contract ([../docs/design/oracle.md](../docs/design/oracle.md))
left open or got wrong, made by the oracle maker without the owner.
Each: the question, the choice, the alternatives, why, and what it costs
to reverse. Ordered by how much they deserve review.

## D1. Fresh service instance and fresh database per case; one broker per run

**Question.** "Run every case on fresh dependencies … isolated per run
(own container or own database per case)."

**Choice.** One PostgreSQL container per run; every case gets its own
database, copied from a template that holds the suite's schema and seed
(`CREATE DATABASE … TEMPLATE`). Every case also starts its own instance
of the implementation, its own SQL proxy and its own stubs. One Kafka
broker per run; each case notes every partition's end offset before the
service starts and reads from there after it stops.

**Alternatives.** One service instance for all cases with the database
reset between them (faster, but in-process state such as caches would
leak from case to case); a broker per case (about 3 s more per case).

**Why.** A per-case service is the only way to keep in-process state
(the fixture's cache) from leaking between cases; its cost is the JVM's
start, about 2.5 s here. The broker holds no state the service reads, so
offsets isolate it well enough.

**Reversal cost.** Low: a broker per case is a change in `runner.run`.

## D2. Peer observations and induced failures attach to a request

**Question.** The contract lists a peer observation and an induced
failure as steps, at moments "before the commit of the transaction
opened by the previous step". A transaction opened by a finished request
is already over.

**Choice.** A request carries `during:` (peer queries at `before-commit`
or `after-end`) and `fail:` (one induced failure). They apply to the
first transaction inside the request that writes or locks, or that writes
a named `table`. A stand-alone `peer:` step runs its query at once.
Holds for interleavings are schedule operations of a group.

**Alternatives.** Steps that arm a trigger for the next request (more
indirection, same power); naming transactions by ordinal (brittle when
an implementation adds a read-only transaction).

**Why.** The moment exists only while a request is in flight; attaching
it there says so. Matching "the first write transaction" is the same
transaction in any faithful implementation.

**Reversal cost.** Low: YAML shape and `runner.request`.

## D3. Noise: tokens, correlation by co-variation, two controls

**Question.** How noise is found and how correlated values are compared
"by identity of position".

**Choice.** `noise` runs two control recordings by default (three runs
in all) and compares each with the reference item by item. String leaves
are tokenised (UUIDs, ISO timestamps, numbers, words, separators) and
noise is recorded per token, so `/transfers/<uuid>` keeps its fixed part.
A noisy position whose tuple of values across all runs equals another
position's tuple is in the same correlated group; the candidate must hold
one value across a group, and two groups that differ in the reference may
not share a candidate value. Other noisy positions are masked, but the
candidate's token must be of the same class. Instants are normalised to
one UTC form before grouping and binding, so `.495420Z` (Jackson) and
`.49542Z` (PostgreSQL) are one value. A structural difference between
identical runs marks the subtree `unstable` and prints a warning.

**Alternatives.** Mask whole leaves (loses the fixed part of paths and
messages); detect correlation by value equality in the reference alone
(coincidences, such as two timestamps in one millisecond, would bind);
regex lists of known noise (guesswork).

**Why.** Co-variation across independent runs is evidence; equality in
one run is not. Token classes keep a masked field from becoming anything.

**Reversal cost.** Medium: the noise file format would change; recordings
would not.

## D4. Canonical values; numbers by value

**Question.** "Decode binary and text bind values to one canonical form
using the parameter types."

**Choice.** `pgval` gives `family:value` strings. Integers of every width
are `int:`, `text`/`varchar`/`bpchar`/`name` are `text:`, `timestamptz` is
UTC, `numeric` drops trailing zeros (`100.00` is `num:100`). A parameter
the driver sent untyped (pgjdbc does for `setTimestamp` and some
`setObject`) takes the type the server infers, asked on the oracle's own
connection with the driver's declared types. JSON numbers in bodies and
messages compare by value (`30.00` equals `30`).

**Alternatives.** Keep scale (`100.00` ≠ `100`): a stricter check on
numeric formatting that the column's own scale makes moot in storage,
and that JSON consumers do not see.

**Why.** Two correct drivers differ in width and scale of the same
logical value; the contract asks for one record.

**Reversal cost.** Low: one function per decision, recordings
re-derivable by recording again.

## D5. What the SQL and transaction channels compare

**Question.** "SQL, default mode writes: every statement that writes …
Reads are compared as a count per operation."

**Choice.** In `writes` mode the compared statements are writes, DDL,
row-locking reads (`SELECT … FOR UPDATE/SHARE`) and every statement that
failed, with bind values and command tag (which carries the row count),
in order per transaction per step. Reads are counted per step, which is
per request: the operation invoked once. The transaction channel lists,
per step, each transaction with a compared statement: explicit or
autocommit, effective isolation, read-only, outcome and its effects as
verb and table, plus each induced failure and hold and whether it fired.
In `exact` mode every non-control statement and every such transaction
is compared.

**Alternatives.** Count reads per case; leave locking reads among reads.

**Why.** A missing `FOR UPDATE` is a concurrency defect that the state
shows only under the right interleaving; comparing the lock directly
catches it in every case. A failing statement is an effect the service
reacts to.

**Reversal cost.** Low: `project.sqlView` and `project.txView`.

## D6. Transactions derived from command tags; implicit ones span to Sync

**Choice.** A transaction begins at a `BEGIN`/`START TRANSACTION`
command tag and ends at `COMMIT`/`ROLLBACK` (a `COMMIT` of a failed
transaction answers `ROLLBACK`), cross-checked against ReadyForQuery's
status byte; a mismatch is an anomaly. Statements outside an explicit
transaction belong to an implicit one that lasts until the next Sync,
because PostgreSQL commits or rolls back a pipelined batch as one. A
connection that closes inside a transaction records `disconnected`.
Isolation is recorded as effective: requested by `BEGIN … ISOLATION
LEVEL`, else set by `SET SESSION CHARACTERISTICS`, else `read committed`
(the server default the oracle's container keeps). pgjdbc resets the
session to `READ COMMITTED` explicitly where pgx says nothing; both now
record the same.

**Reversal cost.** Low.

## D7. A SQL record with anomalies makes the case an error

**Choice.** When the proxy cannot account for an answer (an unexpected
message order, COPY, a transaction it did not see begin), it records an
anomaly; the comparison of that case is an error, not a pass or a fail.

**Why.** "A run that could not be judged is an error, never a pass."

## D8. State compared as a multiset per table

**Question.** "Rows in primary-key order."

**Choice.** The dump is in primary-key order (by all columns when there
is no key). The comparison sorts each table's rows by content, with
generated-looking values (UUIDs, timestamps, long digit runs) blanked,
then compares in that order.

**Why.** With a generated UUID key, key order differs between identical
runs; row order carries no meaning the contract asks to compare.

**Reversal cost.** Low.

## D9. Parallel groups compare without order

**Choice.** A group with `schedule: parallel` releases its requests
together. The transactions of that step, the stub calls of that step and
the case's Kafka records (per partition) are compared as multisets. HTTP
exchanges are compared by request name, which fixes their order.
Deterministic interleavings use a held schedule instead.

**Why.** The order a parallel pair reaches the database is not a property
of either implementation.

**Found the hard way.** The first fixture case ran two transfers from one
account in parallel. Three runs took one order and the replay the other:
the balances written, the entries' sequence values and the shared
`updated_at` all followed the order, and the replay reported false
differences. A multiset cannot absorb effects whose content depends on
the order. The case now runs order-insensitive requests in parallel, and
contention is left to the held schedule, which fixes the order.

## D10. Headers

**Choice.** Response headers compared: the contract's list
(`Content-Type`, `Location`, `WWW-Authenticate`, `Allow`) and cache
headers taken to be `Cache-Control`, `Expires`, `Pragma`, `ETag`,
`Last-Modified`, `Vary`; a suite adds more with `extraContractHeaders`
(the fixture adds Spring Security's `X-Content-Type-Options`,
`X-Frame-Options`, `X-XSS-Protection`). Other response headers are
reported as information. Outbound request headers compared:
`Content-Type` and `Authorization` (or the suite's `outboundHeaders`) and
every `X-*`; never `User-Agent`, `Host`, `Content-Length` or HTTP/2
upgrade headers, which belong to the HTTP client library.

**Reversal cost.** Low: suite settings.

## D11. Commands beyond the contract

**Choice.** Added `compare` (offline comparison of two recordings),
`selfcheck` (mutation test of the comparator on the real recording),
`expect` (assert a named difference, for negative controls) and `clean`
(remove containers of dead oracle processes). `noise` keeps its control
recordings in `FILE.controls/` and `replay` its candidate recording in
`R.recording/` for inspection.

## D12. `expect` on requests checks the suite, not the candidate

**Choice.** A request's `expect: {status: N}` is checked on reference and
control runs; if the reference does not meet it the recording fails. It
is not checked on replay; the reference is the only authority there.

**Why.** It stops a suite from silently recording something other than
what a case claims to exercise (for example a transfer refused for a
reason the author did not intend), which would weaken every later
comparison of that case.

## D13. Transport failures are recorded by kind

**Choice.** When the implementation gives no HTTP answer, the exchange
records `connection refused`, `connection closed without an answer`,
`timed out` or `transport error`, without addresses or ports.

## D14. The broker is reached through the oracle's forwarder

**Choice.** Redpanda advertises a local TCP forwarder's address, so the
service and the oracle both reach the broker through it; `brokerDown`
closes and refuses connections at the forwarder for one request.

**Alternatives.** `docker pause` (slow to recover, affects the oracle's
own reads).

## D15. The fixture

**Choice.** Spring Boot 3.5.16 rather than 4, Java 21, the Gradle on the
machine (no wrapper is committed), `JdbcClient`. The risk call is made
inside the transaction; the event and the cache eviction run after
commit. A lost commit acknowledgement therefore leaves the transfer
durable, the client told 503, no event and a stale cache: the reference
behaviour a port must reproduce. The property
`ledger.insufficient-funds-code` exists only for the negative control.
The suite owns the schema; the service never creates tables.

**Why.** Boot 3.5 is the line most services in a corpus will be on, and
its APIs are stable; Boot 4 changes Jackson's package. The suite owning
the schema keeps both implementations on the same database.

**Reversal cost.** Low for the Boot version (`build.gradle`).

## D16. Things the contract assumed that do not hold

- "Same record for the same logical statement from pgjdbc and pgx" holds
  for statements sent with bind parameters. It does not hold for pgx's
  simple protocol mode, which writes values into the SQL text. Stated as
  a limit (README) rather than worked around.
- `go vet ./oracle/...` as written fails on this machine unless
  `GOWORK=off` is set, because `~/work/github.com/marcelocantos/go.work`
  does not list this module. The Makefile and cvfile export it.
