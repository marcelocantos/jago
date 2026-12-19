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

## D3. Noise: tokens, correlation by co-variation, two controls (revised 10 December 2026)

**Revision.** The T2 review showed two holes. A structural difference
between control runs (one control without a message) had marked the
whole message channel `unstable` and switched it off, so a candidate
that sent nothing passed; and correlated values were checked for
identity only, so one constant timestamp on every generated instant
passed. Now: only leaf values may vary. A structural difference, or a
difference in a field that says what happened (status, transport error,
statement kind and result, transaction outcome, effects, induced-failure
firing, stub answer, table shape and row count, peer outcome), fails
`noise` for that case and names the case, channel and path; the case is
then an error on every replay until the suite is fixed. `unstable`
entries are no longer written, and an old noise file that has them makes
the case an error. Every varying value records what bounds it: an
instant (class `time`) the window it fell in relative to its step's
start and end across all runs, checked against the candidate's own step
times ± `timeouts.clockTolerance`; a UUID its version digit; and, for
instants and for numbers (sequence ids), the order between neighbouring
values that every run agreed on. Two different generated values (UUIDs,
or instants at least a second apart in the reference) may not collapse
into one candidate value, masked or correlated, and a UUID may not
repeat across cases where the reference's differed. A correlated
instant is anchored to the earliest step it appears in, since it is
generated there and read back later.

**Original text.**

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

## D4. Canonical values; numbers by value (reversed 10 December 2026)

**Reversal.** Scale is compared by default. `pgval` keeps a numeric's
scale (`num:30.00` is not `num:30`; binary numerics use their display
scale), and a JSON number compares by its exact text. A Go service that
prints `30` where Java printed `30.00` differs to its clients; the review
measured that passing. A suite may opt out with `numbers: value`; the
report then lists "numbers compared by value" on every case.

Also new: every value is decoded with the server's catalogue at hand, so
enums, composites, domains and user ranges canonicalise; intervals,
infinities, arrays (text and binary, any bounds), ranges and
multiranges (discrete ones in `[lo,hi)` form), money, bit strings, inet,
cidr, macaddr, timetz and timestamps before 1970 or 2000 decode the same
from both formats. A value that cannot be canonicalised (geometry, text
search, BC dates, an anonymous record) is an error naming its type,
recorded as an anomaly, so its case is an error; raw forms are never
compared. `money` assumes the container's `lc_monetary` (two fractional
digits); a database with another locale must not use money in a suite.

**Original text.**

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

## D5. What the SQL and transaction channels compare (reversed 10 December 2026)

**Reversal.** The default is `exact`: every statement except
transaction control, reads included, by normalised text and bind values,
in order per transaction per step. The review dropped `tenant = ?` from
the account read and `transfer-ok` passed, because `writes` compared
reads as a count. `writes` remains an opt-out per suite or case, for
services whose reads legitimately differ between implementations (an
ORM's lazy loading); the report lists "plain reads compared only as a
count" on each such case. The contract (`docs/design/oracle.md`,
Comparison) was changed to match. Statements run before the first step
(start-up) are now compared too (opt-out `compareStartup: false`), as
are session settings that change results (`SET search_path`, `SET TIME
ZONE`, `statement_timeout`, …: kind `session`) and `LISTEN`/`NOTIFY`.

**Original text.**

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

## D17. Waiting for quiet, with stated bounds (10 December 2026)

**Question.** When is a case over, and what if it never goes quiet?

**Choice.** After the last step the oracle waits until there has been no
new statement, no statement in flight, no stub call and no movement of
the broker's end offsets for `timeouts.settleQuiet` (default 1s, was
300ms with no broker watch), then stops the service. After it stops, it
waits until the end offsets have been still for `timeouts.messagesQuiet`
and reads every partition to its end. Every wait has a bound in the
suite (`settleMax`, `messagesMax`, `holdWait`, `holdLimit`, `peerQuery`,
`databaseStart`, `brokerStart`; the stand has `ready.timeout` and
`stop.timeout`), and every expiry is an error naming what was being
waited for: never an empty list, never a silent pass. A service that has
to be killed after SIGTERM is an error too, since its unfinished work may
be missing. The broker reader used to stop after four empty polls and
return what it had; it now fails, naming the partitions short of their
end. That makes transactional producers unsupported (their commit
markers are never read as records), stated as a limit.

**Why.** The review measured three cases whose control run recorded no
message. The fixture's own log showed the cause: its first send after
start fetched metadata under `max.block.ms=3000`, timed out under load,
and the event was never produced. The oracle had faithfully recorded a
service whose behaviour depended on load, and the noise rule then hid it.
The fixture now fetches the topic's metadata before it serves; a
`stand-late-event.yaml` control publishes each event 600ms after commit
on another thread and must replay without a difference.

**Reversal cost.** Low (suite defaults).

## D18. Concurrent runs (10 December 2026)

**Question.** Several parties run the oracle on one machine at once. What
must not be shared?

**Choice.** Containers already had their own run label, names chosen by
Docker and ports chosen by Docker. The implementation's HTTP port was
chosen with a listen-and-close probe, so two oracle processes could pick
the same port before either service bound it; ports are now reserved
with a lock file per port that other oracle processes respect, and after
readiness the oracle checks with `lsof` that the listener belongs to the
process group it started. PostgreSQL runs with `--shm-size 256m` (Docker
gives 64MB), `shared_buffers=64MB`, and with `full_page_writes` back on;
a database error quotes the server's own log, and each recording keeps
`logs/postgres.log` and `logs/broker.log`.

**What was not found.** The reviewer's PostgreSQL crash ("unexpected
EOF", then "in recovery mode" until the run ended) could not be
explained after the fact: the containers were gone and the Docker VM's
kernel log no longer held an OOM record. Redpanda, the suspect for
memory, uses about 70MB per instance. The changes above remove the
plausible causes the oracle controls (shared memory, a recovery the
oracle did not wait for: it now waits up to `timeouts.databaseStart` for
the server to accept connections again, and fails with the log if it
does not), and the next crash will carry its own evidence.
`make oracle-selftest-concurrent` runs two complete self-tests at once.

## D19. One logical statement per protocol shape (10 December 2026)

**Choice.** A portal read in chunks (a JDBC fetch size: Execute with a
row limit, PortalSuspended, Execute again) is one statement whose tag
counts every row; the number of Executes is kept as uncompared
information (`fetches`), and a portal closed before its last row is
marked `partial` with the rows read. A simple query holding several
statements is split, as the server executes it, into one statement each
(quotes, `E''` strings, dollar quotes and comments respected), all in
the one implicit transaction the server gives them. A statement whose
values are written into its text still differs from the same statement
with bind parameters; that is a real difference in what the service
sends, and stays one.

## D20. What remains lenient, and why (10 December 2026)

Each of these is shown in the report (`lenient` per case, or `info`):

- Driver housekeeping: `SET` of driver settings (`extra_float_digits`,
  `application_name`, `DateStyle`, …), `SHOW`, `DISCARD`, empty and
  `SELECT 1` validation queries and catalogue lookups. pgjdbc, pgx and
  pools issue different ones; comparing them would fail every port.
  Counted in `lenient`.
- Start-up parameters the driver sends (`TimeZone`, `DateStyle`,
  `search_path`): drivers differ by default. Differences are listed in
  `info`; the SQL they would change is compared.
- Response headers outside the contract set, and outbound request
  headers outside the compared set (`User-Agent`, `Host`, …): they
  belong to the HTTP library. Response headers are listed in `info`.
- Masked values: checked for plausibility (window, version, ordering,
  no collapse, no reuse across cases), not for value. A value with no
  such bound (a varying word, or a number with no agreed order) is
  checked only for its kind; `lenient` counts them.
- Row order within a table, and order within a parallel step: not
  semantic (D8, D9).
- `numbers: value`, `sqlMode: writes` and `compareStartup: false`, when
  a suite chooses them.
- Not shown, because nothing a client or another service sees depends
  on them: the text of a database error (its SQLSTATE is compared; the
  message is the server's own), connection numbers and prepared-statement
  names (pool and driver choices), whether a statement used the simple
  or extended protocol (a statement with its values written into its
  text already differs by text), and the kind of a transport failure
  beyond refused, closed or timed out.

## D21. An induced outage is timed from the answer (10 December 2026)

Prompted by the second T2 review
([../docs/reviews/T2-review-round2.md](../docs/reviews/T2-review-round2.md),
new finding 1).

**Question.** `broker-down` lost its event in the reference and both
control runs and delivered it in the replay, when several oracle runs
shared the machine. What made the induced failure depend on load, and
how is every induced failure made deterministic in what the service
observes?

**Cause.** The outage ran from the request's start for `downFor: 10s`.
The service hands the event to its producer after the commit, before it
answers; the producer gives up `delivery.timeout.ms` (5s) after that
send. On a quiet machine the send happened about a second into the
outage and expired at about six seconds: lost. On a loaded machine the
request took eight seconds before it sent, so the send would expire at
thirteen, three seconds after the broker came back: delivered. The
outcome depended on how long the request took, which is the machine's
load, not the service's behaviour.

**Choice.** A stub or broker outage now lasts until `downAfter` after the
answer has arrived (and at least `downFor` after the start, which is
kept). Everything the service does on the request's thread happens
before its answer, so a producer's record is created before the outage's
end minus `downAfter`; with `downAfter` longer than the service's own
delivery timeout it expires before the broker returns, however long the
request took. `brokerDown` without `downAfter` is refused when the suite
loads, with the reason. The ledger's `broker-down` uses `downAfter: 180s`
against a 120s delivery timeout (a send that waits on metadata gives up
after `max.block.ms`, 120s, also before the answer). The alternative the
review offered, failing the send on the request thread, would change the
fixture's behaviour (the event would no longer be after commit and
fire-and-forget) to suit the oracle; the outage timing is the oracle's
own mistake, so it is fixed there.

**Measured.** With the first timings (`downAfter: 10s` against a 5s
delivery timeout), at a load average of 160 to 200 (other agents'
builds), the reference's first request in `broker-down` took 22s; the
fixture's log shows `Expiring 1 record(s) … 5184 ms has passed since
batch creation`, and the broker came back ten seconds after the answer.
The case recorded one message, key `a2`, in all eight runs made with
those timings. The final timings and their runs are in the oracle
maker's final message of this round. Negative control
`stand-negative-retry.yaml` keeps the record for 180s, so it outlives the
outage: reported on `broker-down`'s message channel.

**Other induced failures and timing-dependent steps, examined for the
same weakness** (a window that races the service's own retry or
timeout):

- `stubDown` (`transfer-risk-unreachable`): the risk call is made on the
  request thread before the answer, the stub refuses connections from
  before the request is sent until after its answer, and the fixture's
  client does not retry. Deterministic as it was; `downAfter` is
  available for a service that calls a stub after answering.
- `drop-before-commit`, `drop-commit-ack`, `during` observations and
  holds: triggered by the protocol message itself in the proxy, not by
  time. Deterministic.
- `concurrent-held` released the held commit after `settle: 500ms`,
  assuming the second transfer had reached the row lock by then. On a
  loaded machine it may not have: the recording is the same for the
  fixture, but a candidate without the lock (a lost update) would then
  not be caught, because the interleaving the case claims did not happen.
  Replaced by `awaitLockWait: 1` (D22).
- The settle period (`timeouts.settleQuiet`, 1s): work the service starts
  more than that after its last observed activity is not waited for. The
  late-event positive control published 600ms after commit, leaving
  400ms of margin on a loaded machine; it now publishes after 300ms. The
  limit itself stays (README, Known limits): the oracle cannot know that
  a service has work scheduled.
- The fixture's own timeouts were races of the same kind on a loaded
  machine: a produce request timed out after 2s and the record expired
  after 5s, the risk call timed out after 5s, a pool connection after
  30s; any of them would change what a run records (an event missing, a
  502 for a 201) only when the machine was slow. They are now 10s and
  30s (producer request and delivery, `max.block.ms` 30s), 30s (risk
  read; connect 10s) and 120s (pool). Two more showed up in the first
  gate runs at a load average of 300 to 1000, each making a reference
  case an error (never a pass): the producer's metadata warm-up at start
  (60s, now 300s) and pgjdbc's connection timeout (10s by default, now
  120s; the fixture now logs the cause of a store failure it maps to
  503). No case relies on any of them expiring except `broker-down`,
  which outlasts the delivery timeout by 60s after the answer.
- The first full gate series (cv job 1527, load average about 400) then
  found the rest of the fixture's deadlines too short as well: a request
  ran past the oracle's 120s request bound while the producer lost its
  broker connection, and a risk call failed. The rule now: every deadline
  in the fixture and the suite is several times the worst latency seen
  on 10 December (JVM start 270s, one request over 120s): producer
  request 60s, delivery and `max.block.ms` 120s, risk connect 60s and
  read 300s, the oracle's request bound 600s, `settleMax` 600s,
  `messagesMax` 300s. The risk client logs the cause of a failure.
- Bounds that expire under load make a run an error, never a pass, but a
  gate that errors under load is no gate. The fixture's stands now allow
  600s to start and 60s to stop, and the suite 120s per request,
  `settleMax` 180s and `messagesMax` 120s. Measured on 10 December 2026,
  with the load average between 160 and 300: a JVM took up to 173s to
  start, a GET five seconds, and a case of the self-test up to 230s.

**Cost.** `broker-down` takes three minutes longer, plus the request.
Suites that used `brokerDown` with `downFor` alone must add `downAfter`
(none outside `oracle/` did).

## D22. Interleavings wait for the database, not the clock (10 December 2026)

**Question.** How does a held schedule know the second request is waiting
for the first's lock before it releases the first's commit?

**Choice.** A schedule operation `awaitLockWait: N` polls
`pg_stat_activity` on the oracle's own connection until at least N
sessions of the case's database wait for a lock, bounded by
`timeouts.holdWait`. Whether it saw them is recorded as an induced item
(`lock-wait:N`, fired true or false) and compared on the transaction
channel like a hold; a reference or control run that did not see the wait
is an error (the case does not exercise what it says). A candidate that
does not lock, and does not block on the first transfer's row update
either, shows `fired: false`: reported.

**Why.** Both a correct implementation (waiting in `SELECT … FOR UPDATE`)
and a lost-update one (waiting in its `UPDATE` on the row the first
transfer changed) block on a lock; the poll sees either, on any machine.

**Cost.** One query every 10ms during the wait.

## D23. Generated instants: request to first sighting, precision, relations (10 December 2026)

Prompted by the second T2 review, new finding 2: an instant one second
late and an instant truncated to a whole second both passed (D3's window
was the step's start and end ± 2s).

**Choice.**

1. *Window.* The recording now keeps when the oracle sent each request and
   read its answer, when the proxy received each statement, when each stub
   call arrived, when each peer observation answered, when each broker
   record first appeared in the log (the oracle polls the end offsets
   every 50ms while the service runs), and when the state was read. An
   instant generated by the service cannot precede the request that made
   it, and cannot follow the first moment the oracle saw it anywhere. So
   noise records, across all runs, how far each value lay from those two
   bounds (`rule: seen`, `loNs`, `hiNs`, nanoseconds; normally a value lies
   inside both, and a value read back from an earlier step lies before its
   anchor, which is then allowed). On replay the window is computed on the
   candidate's own run: [its anchor step's start + min(loNs,0), its first
   sighting + max(hiNs,0)].
2. *Clocks measured.* The window is widened only by what was measured:
   the database's clock offset (ten readings of `clock_timestamp()`
   between two readings of the oracle's clock, five at the start and five
   at the end; offset from the shortest round trip, uncertainty half that
   round trip plus half the drift between start and end), and the value's
   own resolution below (a reading truncated to microseconds may be up to
   one microsecond before the moment it was taken). The implementation's
   clock is the host's when its HTTP listener belongs to the process group
   the oracle started (checked with `lsof` since D18), which is the case
   for every stand the oracle can run; when that is not shown,
   `timeouts.clockTolerance` is added on both sides and the report says
   so. On the loaded machine of 10 December the database's offset was
   -0.2ms to -0.7ms with an uncertainty of 0.2ms to 2.2ms.
3. *Precision is form.* Noise keeps the most significant fractional
   digits any run gave each instant (`digits`). Under the hypothesis that
   a candidate has the reference's precision, the trailing digits of its
   values are uniform, so a value loses j trailing digits with probability
   0.9·0.1^j. The replay adds up the digits all the candidate's generated
   instants lost and computes, exactly by convolution, the probability of
   losing that many or more; at or below 10^-5 every case with a coarser
   value is reported. False alarm: at most 10^-5 per replay. One value
   truncated to whole seconds beside one millisecond Kafka timestamp gives
   about 2·10^-6 (reported); ten values truncated to milliseconds, far
   below 10^-5 (reported); a single value truncated to milliseconds, 10^-3
   (not reported by precision: a named limit).
4. *Relations.* Orderings every run agreed on are kept (D3). New: two
   instants whose difference was the same in every run (an expiry an hour
   after a creation) must keep exactly that difference, when the
   difference is at least a second or both carry at least five fractional
   digits (coarse clocks read close together can coincide in their
   difference by chance). Equal instants are one correlated group and
   must hold one value (D3).
5. *Report.* Every masked instant is listed with the window it was given
   on this run, its width, and the slack and its causes.

**Measured on the review's stands** (`stand-plus1s.yaml`,
`stand-truncate.yaml`, on a reference of `transfer-ok` alone): see the
oracle maker's final message of this round and the README.

**Alternatives.** A fixed tolerance smaller than 2s (still arbitrary, and
wrong on a loaded machine where a request takes seconds); comparing
instants to the reference's values (they differ by the time between
runs).

**What remains.** An instant wrong by less than the time between its
request and its first sighting passes: for a statement that carries it,
the window is the request's processing time up to that statement
(milliseconds on a quiet machine, seconds under load; the report gives
each window's width). A record timestamp the oracle first sees only after
a later poll is bounded by that poll (50ms). A broker record's own
timestamp is bounded below only by the service's start: a record carries
no step, and anchoring it to the step during which it was first seen
(tried on 11 December) failed same-build replays, because a record
produced late in one step is often first seen in the next, by a margin
that varies between runs (cv job 1782; test
`TestRecordTimestampProducedBeforeItsSighting`). An instant first seen only in
the final state is bounded by the end of the case. Precision is tested
across the replay, so one value truncated by three digits is below the
test's power. Old noise files and recordings (without timings) keep D3's
rule and say so in the report.

**Cost.** Recordings and noise files carry more fields; old ones still
load.

## D24. Generated identifiers must be fresh in a second candidate run (10 December 2026)

Prompted by the second T2 review, new finding 3: one constant version-4
UUID passed a reference holding only `transfer-ok`.

**Question.** Check the candidate's value against every value the
reference and control runs produced for any case, or run the candidate's
generating cases twice?

**Choice.** Twice. A constant that never appeared in the reference (the
review's `11111111-…`) is not caught by comparing with the reference's
values at all, and an id computed from the request differs between cases
but repeats between runs. Noise now marks each position where every run
produced a different value (`distinct`). `replay` records the cases that
have a distinct UUID or instant a second time (`R.recording.repeat/`,
named in the report) and requires each such value to differ between the
candidate's two runs. `--repeat=false` skips it, and every UUID position
in the report then says it was not checked against a second run.
`compare --repeat DIR` takes a second recording. The cross-case check
(D3) stays.

**False alarm.** None for a correct candidate unless its generator
repeats a value between runs (for random UUIDs about 2^-122).

**Cost.** A replay runs those cases twice (12 of the ledger's 24). The
self-test's negative controls other than the id generators replay with
`--repeat=false`, since they test other channels; the positive controls
replay with it.

**Negative controls.** `stand-negative-uuid-fixed.yaml` (one constant
version-4 id) and `stand-negative-uuid-derived.yaml` (a version-4-shaped
id from a hash of the request), each reported on `transfer-ok` with a
reference of that case alone (`make oracle-selftest-single`) and with
the whole suite (`make oracle-selftest-full`).

## D25. The report says what it did not compare (10 December 2026)

Prompted by the second T2 review ("What has to change").

**Choice.** Every case in a report carries `leniencies`, generated from
what the comparator did on that run, not written by hand: each varying
position with the check applied instead of equality (an instant's window
and its width, a UUID's version and freshness checks, an ordering, or
"kind only") and its residual; order within parallel steps; row order
within tables; driver housekeeping set aside, with the statements;
response and outbound headers outside the compared sets, by name;
start-up parameters; database error messages (SQLSTATE compared);
opt-outs in force; the clocks of the run. The report as a whole carries
the second run's directory (or says there was none), the precision
test's result, and `limits`: what the oracle never observes in any case.
`jago-oracle show` and `replay` print all of it.

**Row order and parallel order, tested.** Insertion order is compared on
the SQL channel (statements in order per transaction):
`stand-negative-entry-order.yaml` writes the two journal entries the
other way round and is reported on `transfer-ok` and, inside a parallel
step, on `concurrent-parallel`. Order a client sees is compared on the
HTTP channel (arrays by index): `stand-negative-list-order.yaml` reverses
a tenant's account list with the SQL unchanged and is reported on
`list-accounts`. What stays uncompared is the physical order of rows in a
table (no client sees it without a query, and that query's answer is
compared) and the order in which a parallel step's requests reached the
database (not a property of either implementation, D9).

**Function calls.** The function-call protocol (pgjdbc's large objects,
fastpath) was passed through unrecorded. It is now an anomaly, so a case
that uses it is an error, as for COPY.

## D26. What remains lenient after the second review (10 December 2026)

Each entry of the review's "Ways a wrong implementation passes" and of
D20, closed or kept as a named limit:

- One second late, whole seconds: closed (D23).
- A constant UUID on a one-case reference: closed (D24).
- `broker-down` varying with load: closed (D21).
- Driver housekeeping and start-up parameters that differ from pgjdbc:
  kept; drivers differ by design, the statements and values they could
  change are compared in canonical form, and the report names each.
- An in-process cache, a log line, a metric, a timing change: kept; the
  oracle observes only what crosses the HTTP, SQL, broker and stub
  boundaries.
- A response header outside the contract set: kept, named in the report;
  a suite that cares adds it with `extraContractHeaders`.
- Row order inside a table: closed where it is observable (D25);
  physical order kept, because nothing outside the database sees it.
- Opt-outs (`sqlMode: writes`, `numbers: value`, `compareStartup:
  false`): kept; a suite's choice, named on every case.
- `COPY` and the function-call protocol: errors, never passes (D25).
- An outbound call to anything but a declared HTTP stub: kept; the oracle
  sees only what is routed to it.
- SQL after the service stops: kept; there is no service left to observe
  (SQL during its shutdown is recorded).
- A parallel group's other interleavings: kept; one interleaving is
  sampled per run, and held schedules fix the ones a suite names.
- Error text, connection numbers, prepared-statement names, simple versus
  extended protocol, transport failures beyond refused, closed or timed
  out: kept; none is visible to a client or another service (a
  statement's SQLSTATE and its text are compared, and the text decides
  the server's message).
- An instant wrong by less than its window, or one value truncated to
  milliseconds: kept, with each window's width in the report (D23).
- Work scheduled later than `settleQuiet` after the last activity: kept
  (D21).

## D27. What a case covers is what it sent, not its label (11 December 2026)

Prompted by the second review of the build pipeline
(`docs/reviews/gen-review-round2.md`, finding 5, relayed by the
orchestrator; not read here): the build decides whether a risky decision
is covered by reading each case's operation in the oracle's report, and
that operation was the suite's label, copied through unchecked. A case
labelled `GET /api/owners` that only requested `/status` counted as
covering `GET /api/owners`.

**Question.** (a) Compute coverage from the requests dispatched, the
label beside it, a mismatch failing the case by name; or (b) refuse to
run a case whose label matches none of its requests?

**Choice.** (a), as the authority. The suite format already carries a
route template: every operation is `METHOD /path` with literal segments
or `{name}` placeholders (both suites in the repository use that form).
A request matches when its method is the operation's and its path, query
removed, has the same segments, each literal equal and each placeholder
non-empty; nothing else is inferred (no prefixes, no optional segments, a
trailing slash is a segment). Each case in a report now carries
`dispatched` (the requests the candidate run sent, a request the oracle
did not send for want of a capture excluded) and `covered` (those that
match the label). A case none of whose sent requests matches, in the
candidate run or in the reference run, is an error naming the operation
and listing what it sent, whatever else it compared. At load the suite
only warns (`jago-oracle: warning: case …`): refusing the whole suite (b)
would block every other case of a suite for one label, and the run is
still needed to know what was sent. Coverage is judged after the
comparison, so a case that covers nothing still lists its differences
(the self-check drops a case's only request and must see it named on the
http channel; the first version stopped at the coverage error and the
self-check counted seven misses, cv job 1768).

**Found at once.** `corpus/suites/spring-petclinic-rest/suite.yaml`, case
`owner-create-trailing-slash`, declares `POST /petclinic/api/owners` and
sends `POST /petclinic/api/owners/`, which Spring 6 routes as a different
path. That suite belongs to another role; its reports now show the case
as an error until it is relabelled (for example
`POST /petclinic/api/owners/`, which the matcher reads as a trailing
empty segment).

**Tests.** `TestMislabelledOperationIsAnError` (compare: a case labelled
`GET /api/owners` that requests `/status` is an error naming the
operation; relabelled, it passes and lists its coverage; a placeholder
matches one segment; an unsent request is not coverage),
`TestMislabelledOperationWarns` (suite), `TestMatch` (route), and the
fixture suite must load without a warning.

**What a report does not establish.** Who ran the replay, on what
machine, from which build of the oracle and of the candidate, and who
accepted the result. The report names the stands and recordings it
compared; it is a file anyone can write. A consumer that relies on a
report takes its provenance as given: that is a trust assumption of the
consumer, recorded here, not something the oracle checks.

## D28. The self-check's one-second shift where windows are longer (11 December 2026)

The first gate series at a load average near 400 (cv job 1655) had one
self-check miss: in `transfer-decimal` the JVM took 1.6s between reading
its clock and sending the INSERT that carried the value, so every
instant shifted by a second still lay before its first sighting. That is
D23's stated residual, not a comparator fault. The mutation now applies
only when some instant of the run was first seen less than a second
after it was generated, and is otherwise listed as not applicable with
the run's shortest generation-to-sighting time.

## D29. The report records the build it judged (15 December 2026)

From here on the oracle maker is a second Claude Opus 5.5 delegate
(`docs/roles.md`, "Succession"); D29 to D40 are its decisions, for 🎯T17
and 🎯T18.

**Question.** The build's evidence gate (`internal/decisions`, read here
only where it reads the report) honours a risky decision only on a report
whose `candidate_identity` is the build's identity, and refuses a report
without one; the oracle wrote none (J45). Where does the identity come
from, and what may a report claim?

**Choice.** A stand names an `identity` command (argv with the stand's
placeholders); for a binary jago built, the binary itself with
`--jago.identity`. The oracle runs it before every case and again after
the service has stopped, at most 60s each, and requires one line of 64
lower-case hex digits, the same both times; anything else makes the case
an error. The recording keeps it as `candidateIdentity`; the report gives
each case's `candidate_identity` beside what the case `dispatched` and
`covered`, and sets the report's `candidate_identity` only when every case
and every second run of the replay gave the same identity. If they
differ, or some runs gave none, every case is an error naming them: a
report cannot be attributed to two builds.

**Why from the candidate and not from a flag of the oracle.** A flag is
the operator's word, which the gate already refuses (a `build_identity`
stated by the reviewer is "not enough"). Reading the binary before and
after the case ties the identity to the file that served it; a binary
replaced during the case is an error.

**What it does not establish.** That the process answering is the binary
named: a stand could name one binary and run another. A hybrid stand
names the generated binary, not the launcher. The gate's coverage check
reads each case's `operation` label; the report's `covered` (D27) is the
computed coverage, and the gate does not read it (named for the gate's
maker, not changed here).

**Checked outside the oracle.** The gate's own test
(`TestRiskyDecisionNeedsCoveringReportOfThisBuildAndAnotherReviewer`)
refuses a report without an identity and one of another build; the probe
in `docs/reviews/T17-maker/gate_probe_test.go.txt` runs the gate on a
report this oracle wrote (see D40's evidence).

**Tests.** `TestReportRecordsTheCandidatesIdentity` (one identity is
recorded; two, a missing one, or a second run of another build make
every case an error and leave the report without one); the self-test
replays `stand-jvm-identity.yaml` (the jar's SHA-256) and checks the
report's identity.

## D30. `select current_catalog` is housekeeping (J46) (15 December 2026)

**Question** (🎯T17, J46). In the hybrid petclinic stand the Go process's
pgjdbc-imitating pool asks `select current_catalog` once more than the
JVM alone does; the fifth and sixth replays differ from the JVM by that
statement only, in all 17 cases. Is it session set-up, like `select
current_schema()`, or an application read the oracle must compare? The
architect who proposed it (J46) is the converter's architect and has an
interest in the answer; a continued FAIL is a valid result.

**Choice, made independently.** Set aside, by a rule about what any
statement can touch (D35), not by its text: `select current_catalog`
reads no relation, changes nothing, and returns the name of the database
the connection was opened with, which the stand fixes. Its count follows
the number of processes and pools that have a driver in them, which the
oracle already does not compare ("connection numbers" is in every
report's `limits`). Comparing it would make every strangler stand fail by
construction, for a difference no client and no table can see.

**Could a wrong port hide behind it?** Only by sending it more or fewer
times, which changes nothing observable. It cannot stand in for a read:
a statement that reads an application relation beside the catalog, or
filters by it, is compared, and so is any other function without a FROM.
What the ruling does not show is that the petclinic hybrid passes: that
is the next replay's (🎯T10), and the generator's own differences may
still be there.

**Controls.** Compared: `select current_catalog, balance from accounts`,
`select current_catalog from accounts`, `select count(*) from things where
current_catalog = 'x'`, `select current_catalog || balance from accounts`,
`select nextval(…)`, `select now()`, an application read filtered by
`current_setting(…)`. Set aside: `select current_catalog`, `select
current_schema()`, `select version()`, `SELECT 1`, the drivers' catalogue
lookups (`TestClassify`'s `housekeepingControls`;
`TestCurrentCatalogIsHousekeeping` at the comparator, inside the
transaction as in petclinic's report). End to end: the stock fixture with
a second process asking its own driver for the catalog
(`stand-hybrid-catalog.yaml`) must pass, and the same process reading
`count(*) from accounts` beside it (`stand-negative-hybrid-read.yaml`)
must be reported on SQL.

**For the reviewer.** Told that the proposer has an interest: the
question to rerun is whether any statement this rule sets aside could
carry a difference a client or the database would see.

## D31. The report lists every position it never compares (15 December 2026)

The third review (finding 9) found four positions skipped and not listed:
a record's offset (`index`) and read time, a statement's fetch count and
partial read, the cells a read returned (not recorded), and response
header order (not recorded). Each case's `leniencies` now carries one
entry for each that applies, with counts (`skippedPositions`,
`TestSkippedPositionsAreListed`). Header order stays uncompared: it has
no meaning in HTTP. Cells stay unrecorded: what a read returned reaches a
client or a write if it matters, and both are compared.

## D32. The ledger suite's inputs after T6 (15 December 2026)

T6's survivors (`docs/reviews/T6/results.md`; disclosed to this maker by
🎯T18) were three gaps in what the suite sends. The suite now:

- caches the recipient before the transfer in `stale-read` (`before-to`,
  `cached-to`), so an eviction that forgets `to` serves a stale balance;
- chains fractional amounts in `transfer-decimal`, the recipient holding
  90071992547409.91: below about 2^52 cents a double rounded back to two
  places recovers the exact sum, so small balances cannot show binary
  arithmetic, and at that size the spacing of doubles is 1/64;
- sends a request without credentials to every protected route family in
  `unauthenticated` (`GET /accounts`, `GET /accounts/{id}`,
  `GET /transfers/{id}`, `GET /admin/accounts`, beside `POST /transfers`):
  a wrong password is refused before any rule that permits, so it cannot
  stand in for none.

The case count stays 24. `transfer-ok` also counts the broker's records
at its commit (D38). A reference recorded before these changes does not
fit the suite: record it again.

## D33. What remains lenient after the third review (15 December 2026)

Closed: an early instant before the event it follows (D36); a spurious
instant named first (D36); a request-derived v4 id (D37); a publish
before a commit that happens, where the suite looks (D38); a header
outside the contract set (D39); a hung candidate as an error (D40); the
unlisted positions (D31). Remaining, each in the README's known limits:
an instant early by less than the time from the last event before it;
one instant truncated to milliseconds; an id derived in fewer than about
12 random digits, or from a clock; a publish before commit where no
`messages` observation looks; `SELECT 1` and session facts in any number;
header order, offsets, fetch counts and read cells; a route template
wider than the route hit and a filter's rejection counting as coverage
(D27, unchanged).

## D34. Old noise files and recordings (15 December 2026)

Every rule above loads old files and does what it can: a statement is
classified again when judged (a statement once set aside outside any
recorded transaction and compared now is an anomaly, the case an error,
because its transaction was not recorded); a noise file without `after`
bounds an instant by its step's request as before; one without `random`
does not test a v4 id's digits; one derived when only the contract
headers were in the view has no entry for a varying header such as a
session cookie, which is then a false difference. The remedy each time
is to record the reference and derive the noise again, which the README
asks for.

## D35. Housekeeping is what cannot touch the application's data (15 December 2026)

**Fault and class.** Before this, a statement was housekeeping when its
text matched a list: any mention of `pg_class`, `information_schema`,
`version(`, `current_setting(`… anywhere. So `SELECT a.*, version() FROM
accounts a` and `SELECT … FROM accounts WHERE tenant =
current_setting('app.tenant')` were set aside unseen, and `select
current_catalog` (no parentheses) was compared. The class: a text list
decides by resemblance; it must decide by what the statement can reach.

**Rule.** Housekeeping is: empty; a driver `SET`/`RESET`; `SHOW`,
`DISCARD`, `DEALLOCATE`; a SELECT with no FROM whose every token is a
constant, a cast, an alias, a session keyword (`current_catalog`,
`current_schema`) or a session function (`version`, `current_schema`,
`current_schemas`, `current_setting`, `current_database`, `txid_current`,
`pg_backend_pid`); a SELECT (or WITH) whose every FROM and JOIN names a
relation in `pg_catalog` or `information_schema`, an unqualified `pg_`
relation, one of its own CTEs, or a catalogue set-returning function.
Never housekeeping: a state-changing built-in anywhere (`nextval`,
`setval`, `set_config`, advisory locks, `pg_notify`, large objects,
`dblink`, `pg_sleep`), `SELECT … INTO`, a row lock. What the rule cannot
read is compared. The proxy uses the same rule for what joins an
autocommit transaction, and judging reclassifies older recordings
(`project.Reclassify`).

**Tests.** `TestClassify` with its controls; the pgjdbc and pgx protocol
tests (`go test ./oracle/internal/pgwire`) still find the same record for
both drivers.

## D36. A generated instant is bounded by what came before it (15 December 2026)

**Fault** (third review, finding 1). The window was [the step's request,
the first sighting]. A transfer reads its clock after the risk call and
the row locks, about 300ms into the request on the review's machine, so
an instant 250ms early passed. The late side was tight; the early side
was the request's whole duration.

**Rule.** `noise` records, for each instant, the latest event of its step
(a statement the proxy received, transaction control included, or a stub
call) that came at least 100µs before the value in every reference run,
the same event (position and text) in each. On the candidate's run the
window opens at the later of the step's request and that event, found at
the same position with the same text; another statement there is
reported on its own channel and the bound is not applied. Parallel steps
have no such events. A value anchored to the whole case (a record
timestamp) may take an event of any step. A cause the value waited for
precedes it on every run, so a correct candidate never fails it; an
event that only happened to come first in three runs is the risk, which
the 100µs margin reduces and does not remove.

**Finding 8, and its class.** The window's upper end is the first
sighting of the value. A sighting was taken at every position of the
value's group, whatever the candidate held there; when the candidate has
an item more or less before it, a position holds another item, and its
sighting inverted the window (the review's −169ms) or put it inside the
true value (the fixture's own `stand-negative-hybrid-read.yaml`, cv job
4129: every transfer case was named first on http). A sighting now counts
only at a position that holds the value being checked, and not before
the window's lower bound. When no sighting remains, the instant is not
checked, and the case fails on it only if nothing else differs: the
round-1 `stand-hidden-column.yaml`, unmodified, names the injected
trigger first.

**Measured** (cv job 4141, oracle ab0e4006, reference of 15 December
2026). The noise file bounds `transfer-ok`'s instant by the locking read
(`SELECT … FOR UPDATE`, sql event 1 of the transfer step), which led the
value by at least 5.6ms in all three runs; the reference values lay 276ms
after the request. The review's unmodified stands on a `transfer-ok`
reference: stock passes (window 6.2ms); early by 100ms, 250ms and 400ms
and late by 100ms each fail on `http /body/value/createdAt` (windows 5.6
to 7.2ms); the same instant at another offset (`defect-zone-same`) and
one truncated to milliseconds (`trunc-MILLIS`) still pass. A fresh JVM of
the same build over the whole suite passes 24 of 24, its transfer
windows 1.7 to 7.6ms; `concurrent-parallel` (a parallel step, no event)
keeps 277ms. The fixture's `stand-negative-clock-early.yaml` fails 11
cases, every transfer case that generates an instant.

**Tests.** `TestInstantBoundedByPrecedingEvent`,
`TestEventMustLeadInEveryRun`, `TestSightingBeforeTheWindowIsNotUsed`,
`TestShiftedPositionIsNotASighting`, `TestEarlySightingOfTheValueIsNotUsed`,
`TestValueSeenOnlyBeforeItsWindowFails`; negative control
`stand-negative-clock-early.yaml` (-250ms, `transfer-ok`, http).

## D37. A version-4 id must be random between two runs (15 December 2026)

Third review, finding 3: a v4 id whose high 48 bits come from the request
is fresh between runs and passed. A v4 id has 30 hex digits of random
bits (all but the version digit and the variant digit). Two independent
ids agree in place in k of them with probability Binomial(30, 1/16); the
replay reports a candidate whose two runs agree in 12 or more (p ≈
1.1·10^-7; the threshold is the least k with p ≤ 10^-6), where every pair
of reference values looked random (`random` in the noise file). The
reviewer's two ids agree in 12 (`TestRequestDerivedUUIDFails`). An id
derived in fewer digits, or from something that changes between runs,
still passes.

## D38. What the broker held at the commit (15 December 2026)

Third review, finding 5: a record published before a commit that then
happens matched in content and passed; its order against the commit was
not observed. A peer observation may now count the records produced
since the case started (`messages: <quiet>`), after the broker's offsets
have been still that long. At `before-commit` the commit waits for it,
so the count is what the world could see before the transaction was
durable. `transfer-ok` counts at its commit; the reference shows 0, and
the review's `defect-message-before` shows 1.

**Found on the way, and its class.** The first run of this (cv jobs 4129
and 4130) recorded the count as never fired, in the reference and every
candidate alike, so it checked nothing and said so nowhere: the proxy
fired only the first trigger armed for a moment, and `transfer-ok` already
had an SQL observation at its commit. Two rules now: every call armed for
one moment of one transaction runs, in the order armed, while the commit
waits (`TestInducedFailures`); and on a reference or control run an
observation whose moment never comes is an error, as an induced failure
that never fires already was ("the case does not exercise what it says").
A suite with such an observation (the petclinic corpus suite has three)
finds out when its reference is next recorded. The record timestamp's
window (D36) catches a publish more than its millisecond before the
commit only when the COMMIT led it by 100µs in every reference run.

## D39. Every response header is compared (15 December 2026)

T6's `err-extra-response-header` (an `X-Error-Code` on a 404) passed: the
HTTP channel compared a contract set and listed the rest as information,
while outbound calls compared every `X-*`. A header a port adds or drops
is part of what a client sees. The default is now every response header
but the transport's own (`Date`, `Content-Length`, `Keep-Alive`,
`Connection`, `Transfer-Encoding`) and a suite's
`ignoreResponseHeaders`, all listed in the report; `responseHeaders:
contract` keeps the old set as a reported opt-out. A varying header (a
session cookie) is noise like any value; a noise file derived before has
no entry for it (D34). Test: `TestEveryResponseHeaderIsCompared`.

## D40. A request that times out fails its case at once (15 December 2026)

T6's `rollback-separate-tx-transfer` deadlocks itself on every transfer.
With the suite's limits at 600s the first case waited out the request
and then `settleMax` for the statement still in flight, and ended in an
error after 20 minutes, so the variant was never judged. On a replay the
reference answered (a reference that times out is an error), so a
timeout is a difference already: the case's later requests are recorded
as not sent, peers as not run, the service is stopped at once (in-flight
statements recorded as incomplete; a kill noted, not an error), and the
case fails on the HTTP channel. Its second run is skipped. The fixture's
`requestTimeout` is 300s, two and a half times the slowest request
measured under the heaviest load, so a hung case fails in about five
minutes plus the stand's stop timeout; a correct candidate slower than
that fails too, visibly (`timed out`).

**Evidence** (cv job 4142, oracle ab0e4006, the reference of cv job
4141; `oracle/rerun-reviews.sh t6`, every T6 variant unmodified from
`docs/reviews/T6/variants/`, the repaired patch where there is one, each
replayed over the whole suite). The unmodified copy passes 24 of 24. All
35 variants fail and none errors, so none survives. Every variant
`docs/reviews/T6/results.md` lists as detected still is. The four
survivors now fail: `stale-evict-only-from` on `stale-read`'s `after-to`
balance, `num-float64-arithmetic` on `transfer-decimal`'s recipient
balance, `sec-permit-get-accounts` on `unauthenticated`'s `anonymous-list`
status, and `err-extra-response-header` on `X-Error-Code` in four cases.
`rollback-separate-tx-transfer` fails 12 cases, each on `http /transport`
(`timed out`), and passes the 12 that make no transfer. Each hung case
took about 338s (the 300s request, then the stop), `broker-down` 518s (its
outage) and `concurrent-held` 398s (its hold wait); the whole replay took
4,382s, where the earlier run needed 1,238s for its first case alone and
was abandoned.

## D41. A build and its verdict require positive evidence (16 December 2026)

The common failure in the follow-up review was letting an exemption,
inference or missing fact stand in for an observation. Both service and
identity argv now use one stand-command builder, with the same directory
and environment. An unsuccessful or anomalous second candidate recording
makes the case an error before any masking or comparison. The runner
records an identity only after both reads agree. The build gate checks
the identity of every case, including cases outside the operation for
which it is accepting a decision. Replays without a stand identity can
still judge behaviour and cannot supply build evidence.

The stand still chooses which program provides its identity. A stand
that deliberately names a different executable can misrepresent it.
The tests exercise an inherited environment overridden by the stand,
a repeat run whose identity check failed, and reports with absent or
conflicting case identities (review cv jobs 4215, 4205 and 4213).

**The structure.** `CaseReport.Seal` is the only published verdict. It
runs as the comparison returns and again when the report is counted.
A pass is an empty error and an empty difference list. An error, a
difference, or a missing verdict stays an error or a failure, whichever
the evidence supports. The evidence gate uses the same rule: a case
that says pass and still carries an error or a difference is not a pass.

## D42. Exempt complete housekeeping shapes (16 December 2026)

The presence of a system relation says nothing about the rest of a SQL
statement. D35's recogniser exempted parenthesised application relations,
data-modifying CTEs, application functions, and arbitrary `pg_` tables
(cv jobs 4205 and 4186). The SQL classifier defaults to the compared
stream. A complete known driver query, session query or validation
statement can be exempted. Writes and row locks are classified first.
Session settings are limited to the named driver settings and recorded
transaction characteristics. Known metadata query shapes assume ordinary
resolution of PostgreSQL system objects. A changed or unfamiliar shape
enters comparison. J46 still applies to bare `SELECT current_catalog`.
The PostgreSQL JDBC and pgx protocol fixtures exercise real metadata
queries beside the unit tests for shapes that must remain observable.

## D43. Use transaction evidence and keep the first verified sighting (16 December 2026)

In the reviewed `concurrent-held` recordings, an UPDATE in a different
transaction was chosen as the lower bound for an earlier transaction's
Kafka publication. On stock run 12 the publication preceded that
unrelated UPDATE by 2.265 ms (cv jobs 4216, 4225, 4221 and 4228).
A lower-bound event now has to be successful SQL before the first known
bind of that value in the same transaction and the same ordered request
step, with the existing 100µs lead in every reference run. The candidate
must independently satisfy that relation. This keeps the locking read
for `transfer-ok` and declines to infer causality for held or parallel
request groups, independent outbound calls, and standalone message
timestamps.

Every verified sighting can set the upper bound. The candidate's early
SQL bind cannot be discarded because a later inferred event opens the
window (cv job 4186). A shifted position must actually hold the value
before it supplies timing evidence. When an inferred lower bound follows
a verified sighting, the observed step and sighting bound the value.
The tests cover an unrelated transaction, overlapping requests, and a
late timestamp exposed by its SQL bind even though HTTP later echoed it.

## D44. A deliberate absence is an observation expectation (16 December 2026)

`during` still requires its moment to fire by default. A reference or
control with `expectAbsent: true` instead requires that its moment
does not fire. The trigger stays armed and records an unexpected
firing. The Petclinic `visit-rollback` case asserts that no COMMIT is sent
for the visits transaction and keeps its after-end and final-state checks
(cv job 4187). The recording format is unchanged. Candidates are
compared to the reference's observed firing or absence.

## D45. Stop a replay when a transaction difference is already established (16 December 2026)

The previously hung variant opens an inner transaction whose first write
cannot proceed while the outer transaction holds the lock. PostgreSQL
was waiting about 0.42 seconds into the request and the extra transaction
was visible already (cv job 4206). The oracle counts the first write or
row lock in each confirmed explicit transaction. For an open transaction
it uses only the first pending SQL statement. PostgreSQL may buffer
Parse, Bind and Describe responses behind a blocked Execute, so those
protocol messages cannot conceal the SQL already received. A transaction
without a write or lock supplies no evidence. Each first
effect's count in a step can only increase. Exceeding the complete
reference step's count establishes a difference even if other requests in
that step overlap.

Once established, the runner cancels the case's HTTP, outage and schedule
waits and releases the database connections before stopping the service.
The shared broker still reaches a quiet offset before the next case
starts. The partial recording can serve only as evidence of that transaction
difference. Comparison recomputes the proof against its reference and
returns an error if it cannot establish it. No repeat is needed for that
case. Request timeout still catches hangs that provide no early evidence.
A live PostgreSQL test holds a row lock and checks that the extra
transaction stops the replay while the write is pending.

## D46. Dependency deadlines start before Docker (16 December 2026)

Each startup takes one context, from before Docker launch through port
lookup, readiness and initial database or broker setup. Logs and cleanup
have separate bounded budgets. A Docker helper that inherits output pipes
cannot hold startup open after the CLI is cancelled. The deadline tests
delay Docker for both services and verify that the configured deadline
wins (review cv job 4191).

## D47. A broker outage ends when Produce requests stop (16 December 2026)

**Question.** `broker-down` held the broker down for a fixed 180s after
the answer. Of a 437s floor, 360s was the two passes of that wait. Is
180s the producer's requirement, or margin pasted on after it?

**Cause.** The fixture publishes after commit and does not wait for the
send. The answer returns while the producer is still retrying.
`delivery.timeout.ms` is 120s from the batch, and with metadata warmed
at startup the batch is created just before the answer. The other 60s
is margin, so a slow answer cannot bring the broker back while the
record can still be sent (D21). The 180s never looks at the producer.
Waiting for this run's own expiry on a replay would also hide the
negative control: that stand keeps the record for 600s, so the record
would die before the broker returned and the control would pass.

**Choice.** The forwarder counts Kafka Produce requests it refuses
(api key 0). A connection it cannot read counts as a Produce request,
so an unread send cannot be mistaken for chatter. After the answer the
outage stays down until those Produce attempts have stopped: a gap of
at least 10s, at least four times the longest gap already seen, and at
most 45s. A reference or control run that never sees them stop, or
never sees one, within `requestTimeout` is an error.

Counting every refused TCP connection does not work. The client's
metadata updater keeps connecting after the record has expired: one
live reference (cv 4306) saw 4775 refusals in 300s with a longest gap
of 596ms and never went quiet. Resetting the connection at the first
bytes also hides Produce. The client's first request is ApiVersions,
and Produce is sent only after that handshake: cv 4308 saw 5513
non-produce connections and no Produce. While the broker is down the
forwarder relays every request except Produce, counts each Produce,
and resets that connection. Metadata does not extend the outage.
The measured hold, from the answer until the broker is back, is stored
on the case (`brokerHolds`) and is not compared.

A replay ends at its own producer's give-up or at the reference's
measured hold plus 45s, whichever is sooner. The stock producer stops
inside the cap. A candidate that retries for longer still has the
record in flight when the broker returns, and the message channel shows
it. A replay whose reference has no measured hold, or only a capped
one, is an error. It does not fall back to 180s. Old recordings have to
be made again.

`downAfter` remains an explicit fixed window for a suite that wants
one. The ledger's `broker-down` no longer sets it. `downFor` is
unchanged. Stub outages are unchanged: the risk call is on the request
thread and the client does not retry.

**What this does not shorten.** The producer's own delivery timeout.
The outage has to outlast it or the event survives. The saving is the
60s margin, minus the quiet gap used to notice the give-up.

**Class.** A fixed wait standing in for an observation reports a result
for a duration the oracle chose. The outage ends on the observation,
and a missing observation is an error.

## D48. The ledger reference must show the values a route list misses (16 December 2026)

**Question.** Three seeded changes survived because no case reached
them. Route coverage would not have said so. One skips a cache only
when a balance has more than 12 significant digits, and no case read
such a balance twice. One changes the refusal body only when the risk
service sends no reason, and every refusal stub sent one. One returns
the epoch for `updatedAt` only when the balance just read is zero, and
no case read that row back: `transfer-exact-balance` wrote the zero and
stopped, and the overdraft case reads the account back only after a
rollback, while the balance is still 5.

**Choice.** A full ledger reference or control run is an error unless
the recording shows all three. An account whose balance has more than
12 significant digits was read twice over HTTP (`cache-high-precision`,
two GETs and no write between them, so a second SELECT is a difference
under exact SQL). An account was read back with a zero balance (the GET
added to `transfer-exact-balance`; the stored row is unchanged, so the
state channel would still match). A risk refusal carried no reason
(`transfer-risk-no-reason`; the body is compared, and the stock message
uses the word "unspecified"). The run log lists the balances, their
precisions and the refusal messages it saw.

A line-coverage tool on the stock source would see the null-reason
branch and not the other two, which are not branches until a change
adds them. The check is these three partitions, not a coverage
framework. The inventory is what makes the next hole visible.

In-process order after commit (evict versus publish) and a pause on a
list stay unobserved. Neither crosses a compared channel.

## D49. Only positive evidence confirms (16 December 2026)

A check that cannot decide — a missing value, an unreadable time, a
noise entry with no bound, an empty case list — is not a pass. This is
the same class as the lifecycle witness, the first oracle round, and the
cv ratchet. `CaseReport.Seal` is where it is enforced: every expectation
is recorded as confirmed, differed, or undecidable, and a case with any
undecidable check, or with expectations and nothing confirmed, cannot
seal as a pass. A concrete difference still seals as a failure.

D36 and D43 treated an earlier statement in the same transaction as a
lower bound for a generated instant. That is temporal coincidence. A
service that reads the clock at request entry, before `BEGIN` or
`SELECT … FOR UPDATE`, was failed. Only a statement that returns a
clock reading to the client may bound the instant: `SELECT`, `VALUES`,
or a statement with `RETURNING`, when the call is not only in a `WHERE`
predicate, a literal, or an identifier. The match is a word, so
`NOW ()` counts and `know()` does not. An `UPDATE` that sets a column
to `now()` and returns no row does not bound it. The call must be successful, not a client bind of the
value, before the first bind, in the same transaction. The request and
the first sighting remain the window. An empty statement time is
untimed and still takes an ordinal. A non-empty time that is not an
instant is missing evidence. An instant earlier than the request still
fails. One that is only earlier than a locking read, or earlier than
an `UPDATE` that does not return the clock, passes.

`CaseReport.Seal` still refuses a pass. A check confirms only through
`confirm`, which records the evidence it checked. `settle` cannot
confirm: a fall-through, including one that asks to confirm with no
evidence, stays undecidable. A repeat value that is missing, null,
unparseable, or the wrong class is a difference. `sharedRandomDigits`
failing to parse is a difference, not a confirmation.

The fixture's early-clock control shifts the clock by 1s, which is
before the request. A 250ms shift sits inside the request-to-sighting
window (about 280ms) and passes, so it no longer tests the bound.

A second candidate run that drops a generated value is a difference,
not a skipped check. A suite with no reference cases is an error.
A database clock with no readable sample is an error, not an offset of
zero. `make oracle-race` runs the race detector over every oracle package.

## Follow-up verification (16 December 2026)

**Measured, cv job 4242.** A fresh 24-case reference and two control
runs produced 525 self-checks with zero misses. The identity-enabled
JVM and hybrid catalogue controls each passed 24 of 24. The hybrid
application-read control failed on SQL and the early-clock control
failed 10 cases. In the early-clock control, `concurrent-held` fell
inside its wider request-to-sighting window after the unrelated lower
bound was removed. All 17 T2 outcomes matched the review, including the
round-one hidden-column trigger reported first on SQL. On the stock
`transfer-ok` the locking read still opened the measured 4.30004 ms
window. The independently calibrated `concurrent-held` replay passed
50 of 50 times while other review jobs ran, at one-minute machine loads
of 15.98 to 27.28 on 16 cores. The timestamp regressions reproduced
both the unrelated prerequisite and suppressed SQL sighting on the
original comparator, then passed on the fixed comparator (cv job 4277).

**Measured, cv jobs 4242 and 4273.** Petclinic recorded `owner-create`,
`visit-rollback` and `owner-create-ack-lost`. Removing the absence
expectation made the rollback's recording an error. Applying it to
`owner-create` also made the recording an error because COMMIT fired.
The live SQL checks reported both `FROM ONLY (accounts)` and the
modifying CTE. The live stand recorded the hash of the jar selected by
the stand's environment, despite a conflicting inherited setting. A
changed identity after the second run produced an error with no report
identity.

**Measured, cv job 4269.** The unmodified
`rollback-separate-tx-transfer` stand took 116.723 seconds over the
entire 24-case suite, compared with 4,370 seconds in cv job 4202. It
passed 12 cases and failed 12 on the transaction channel, with no
errors. The affected cases took 3.5 to 4.0 seconds each, including
service startup and the broker quiet check. This includes the outage
and held-schedule cases, which exited on the same proof. The test
against live PostgreSQL using a blocked extended-protocol write
reproduced the missed detection before the proxy fix (cv job 4265).

**Measured, cv jobs 4239, 4254 and 4272.** The delayed-Docker regression
failed for both dependencies on the old oracle. The combined commit
`8e98a77c` passed the full Go oracle and decision tests and the runner
and comparator race checks. The generator's build-evidence integration
tests passed.

**Measured, cv jobs 4242 and 4275.** All 35 fixed T6 variants failed
without an oracle error and `unmodified-copy` passed all 24 cases.
The four former survivors failed on the extra error header, the
fractional recipient balance, anonymous account access, and the stale
recipient balance. The blocked variant's full T6 run took 110 seconds
and failed the same 12 cases on transaction evidence. A clean build
from `8e98a77c` rejudged the live recordings after verdict sealing
landed during the matrix. It reproduced all 36 T6 verdicts, all 17 T2
outcomes, the four controls and all 50 held-schedule results.

## D50. Driver housekeeping from a second process, at startup or in a step (17 December 2026)

**Question** (🎯T17, J46, J47; the Overseer's brief of 17 December).
D30 set `select current_catalog` aside. The brief asked again whether
housekeeping a candidate's driver issues on its own connection belongs
with what is already set aside, and asked that the rule stay narrow: a
statement the application issues, or any statement inside a request
step, must still count, and a seeded fault that adds or drops a real
statement at startup must still fail.

**Choice.** Set aside, as D30 and D35 rule, by what the statement can
reach and never by its step or its sender. The oracle sees connections,
not processes, so "who issued it" is not observable. And the step is not
a safe line either: before rt/jdbc 35110f6e the hybrid's Go pool asked
for the catalog at its first insert, inside a request, and on the 17
December replay it sent pgjdbc's keyword query inside `owner-create`'s
first step in two cases (its pool opened its first connection there).
Comparing housekeeping inside steps would fail every strangler stand by
how its pools happen to open. What stays compared is everything that
can reach application data, at startup and in every step, from any
process: the narrowness lives in the statement's shape (D42), not in
its position.

**Tests.** `TestHousekeepingStaysNarrowAtStartup`: the reference's start
reads an application relation and asks the catalog once; a candidate
asking the catalog again at startup, or in a request step's autocommit
transaction, passes; one that drops the real startup read, asks the
catalog in its place, adds a real read or a write at startup, reads an
application table beside the catalog, or adds a real read in a request
fails on SQL. Measured against five seeded oracle faults (go test
-overlay, the worktree untouched): pre-D30 (catalog compared), any
mention of `current_catalog`, a prefix match, everything at startup set
aside, startup not compared. The new test fails on all five, and is the
only test that fails on "everything at startup set aside".

## D51. pgjdbc's keyword query, whatever its list holds (17 December 2026)

**Fault.** On the first PetClinic REST replay after D30 every case still
failed: the hybrid sends pgjdbc's `getSQLKeywords()` statement twice
(Hibernate's start in the JVM and the generated pool's start), and the
oracle compared it as a read. The pattern allowed `[a-z0-9_",]` inside
the array literal; pgjdbc's SQL:2003 list holds `end-exec`. On a JVM
stand the miss was invisible (one copy against one).

**Class and rule.** A fixed statement whose only varying part is a
literal: what the literal holds cannot change what the statement reads,
provided it cannot leave the quotes. The pattern now accepts any content
without a quote or a backslash. `TestDriverKeywordsQueryIsHousekeeping`
holds the statement recorded on 17 December and four near misses (a
UNION, a subquery beside the literal, a concatenation that leaves the
literal, an application relation in the same shape), all compared.

## D52. A random id is one token (17 December 2026)

**Fault.** `owner-create-auth` failed on `Set-Cookie`: the three
reference runs' `JSESSIONID` values each began with digits
(`80577DB1…`), so each was tokenised as a number and a word and the noise
masked the two tokens; the candidate's began with a letter (`C457C2A8…`),
one token, so the shapes differed and the value was reported. Nothing
differed. Chance: with three reference runs all starting with a digit
(about one in four) a candidate fails about three times in eight.

**Rule.** A run of letters, digits and underscores with a letter in it is
one word token; a number is a run of digits not followed by a letter.
`TestRandomIdShapeIsNotLearnt` reproduces the replay's values (it failed
before the change) and keeps a cookie of another name, another path or
without `HttpOnly` failing on HTTP. Noise derived before this change may
name token positions that have moved: derive it again (D34).

## D53. Every stand listens on loopback (17 December 2026)

**Fault.** Services the oracle started listened on every address. On
macOS each new executable that does so makes the application firewall
ask the owner whether to accept incoming connections; generated binaries
are new executables every build. The owner's screen held such a prompt
on 17 December.

**Rule.** Every stand command gets `SERVER_ADDRESS=127.0.0.1`, which
Spring Boot and the binaries jago generates read as `server.address`;
it overrides an inherited value, and a stand's own `env` overrides it.
Once the service is ready the runner lists, with `lsof -g`, the
listening TCP sockets of the service's process group; one bound
anywhere but loopback makes the case an error naming the address and
pid. The oracle's own listeners (proxy, stubs, forwarders, container
ports) were already on 127.0.0.1. Tests: `TestStandsListenOnLoopbackByDefault`,
`TestParseListenersAndLoopback`, `TestGroupListenersSeesThisProcess`
(loopback only: a test that opened a wider listener would prompt).

## D54. A body is compared byte for byte (17 December 2026)

**Fault** (a reviewer's finding, relayed by the Overseer on 17
December). Generated Go JSON bodies ended in a newline the JVM does not
send (798 bytes against 797 on `/vets`) and the replay passed. A JSON
body was recorded only as its parsed value, so whitespace, key order,
a repeated key and the escaping of a string were never seen, and
`Content-Length` was a transport header, not compared.

**Rule.** Every JSON body (a response, a request, an outbound call's
body, a message value) keeps its bytes (`raw`) beside its value, and its
view carries a `layout` leaf: the bytes with each value the parsed body
already compares replaced by a placeholder (a plainly written string by
`"?"`, a number by `0`). Keys, whitespace, separators, `true`, `false`,
`null` and any string written other than plainly (an HTML escape, `\/`)
stay as sent. Equal layouts and equal values are equal bytes, and a
masked value stays masked without hiding the bytes around it. A layout
that varies between reference runs is noise like any value and is listed
under `leniencies`. Text and binary bodies were already compared as
bytes. Framing (`Content-Length` against chunked) is listed under
`leniencies` as not compared: the bytes, and so the length, are; Go's
client reports a body shorter than its declared length as a transport
error. A reference recorded before this rule against a candidate
recorded after (or the reverse) is an error asking for a new recording,
not a weaker comparison.

**Tests.** `TestBodiesAreComparedByteForByte`: a trailing newline, keys
in another order, spaces after colons and an HTML-escaped `<` each fail
on HTTP; the same bytes with other generated values pass; an old
reference is an error. With the layout switched off (go test -overlay)
all four seeded faults pass, the fault as reported. `TestJSONLayout` for
the layout itself.

**Measured for D50 to D54, 17 December 2026** (commit 0ed617a7, the
oracle as committed, clean checkout; the review harness's comment-line
fix 682b4c89 changes only `rerun-reviews.sh`). cv 5060: `make
oracle-test` every package ok; `oracle-selftest` PASS (the stock JVM 26
of 26 with its identity, the negative control caught); the review rerun's
reference with selfcheck 562 checks, 0 missed, and every fixture control
as expected (`hybrid-catalog` passes 26 of 26, `hybrid-read` fails on
SQL); the PetClinic REST hybrid replay PASS 17 of 17 with candidate
identity `697ffc96…`. cv 5203, on the same reference: the T2 stands all
as expected; the 36 T6 variants all as expected, 35 detected and
`unmodified-copy` 26 of 26. `err-leak-exception-field` is now named
first on its body's layout (an extra key), its value difference behind
it. Wall time under a load average of 25 to 80: about 500 s per 26-case
variant replay (D40 measured 3.5 to 4 s a case unloaded), and the 36
variant jars built one after another in about 15 minutes.

## D55. Housekeeping is a positive, exact form (17 December 2026)

**Fault** (the independent review of D50–D54). A statement was set
aside as housekeeping when nothing was left after a hand-written
stripper removed its string literals and then its comments. The
stripper took a quote inside a `--` comment for the start of a string
and removed everything after it, so `-- it's fine` followed by any
insert or read became "empty" and was never compared, alone or as the
second statement of a batch after `select current_catalog`. The class:
any place where that stripper read text differently from PostgreSQL (a
quote in a comment, a line ended by `\r`, `$$` bodies, `E''` strings,
nested comments) could hide a statement, because the decision rested on
the absence of text, not on its presence.

**Rule.** A statement is housekeeping only by a positive, exact match:
the empty query, or an allowlisted form (D35, D42, D51). "Empty" is
decided by PostgreSQL's own lexical rules (`scan.l`): only white space
(space, tab, newline, carriage return, form feed, vertical tab) and
comments, with `--` running to the end of the line whatever it holds and
`/* */` nesting; an unterminated comment is not empty, it is compared. A
driver `SET` is exact too: the setting, `=` or `TO`, and one literal
value, nothing after it. One scanner (`scanSQL`) finds comments and
quoted tokens for both the classifier and `SplitStatements`: `'…'` with
doubled quotes, `E'…'` (after a lone E) with backslash escapes, `"…"`,
and `$tag$…$tag$` where `$` does not continue a word or start a
parameter; a quote or comment marker inside any of these opens nothing.
What the scanner strips now only tells a write from a read, and both are
compared. A text holding several statements (a batch the server would
refuse to prepare) is housekeeping only if every one is, and otherwise
takes the strongest kind among them.

**Tests.** `TestHousekeepingIsAnExactForm` (pgwire): the review's two
statements, a carriage-return line end, comments holding quotes, `$$`
and `E'\`, nested comments, unterminated comments, a statement batched
after a driver question and a `SET` with anything after its value are
all compared, three of them as writes; empty and comment-only queries
(nested included), a batch of driver questions and the drivers' own
`SET` forms stay housekeeping. `TestSplitStatementsReadsLikePostgreSQL`
for the splitter. `TestQuotedCommentHidesNothing` (compare): each
statement, added to a candidate, fails on SQL. On the classifier as it
was (go test -overlay) the first two tests fail on 12 and 1 inputs, and
the third passes a candidate holding `-- it's fine` before an insert or
a read. The ten statement forms the 17 December PetClinic REST replay
set aside (`replay-2026-12-17c.json`) are all still housekeeping.

## D56. A varying word keeps its constant parts (17 December 2026)

**Fault** (the same review). Since D52 a run of letters and digits is
one token, so when `100px`, `200px` and `300px` were the reference
values the whole token was learnt as varying and a candidate's `100em`
passed: the varying digits carried the constant `px` along with them.

**Rule.** A token stays whole, so a random id's shape is still not
learnt (D52), but a varying word also records its parts (runs of digits
and runs of other characters) when every reference run split it the
same way and at least one part was the same in all: `fixed` in the
noise entry, that part's text or `""` where it varied. A candidate's
word must split into the same parts, keep every fixed part exactly, and
keep every varying part digits or not as the reference's was. When the
runs split differently (a random hex id) nothing is recorded and any
word passes, as before. The report names the fixed parts in the
leniency's check. Chance of a false alarm on a random id: its three
reference values would have to split identically and share a part,
negligible for the 32-character session ids seen so far, larger for
short random words.

**Tests.** `TestConstantPartOfAVaryingWordStaysCompared`: with those
references, `150px`, `4000px` and `1px` pass; `100em`, `100PX`,
`px100`, `100px2` and `abc` fail on HTTP. All five passed before the
change. `TestRandomIdShapeIsNotLearnt` still passes unchanged.
`TestFixedPartsAreNamedInTheReport`. Noise derived before this change
lacks `fixed` and judges such words as before: derive it again.

**Measured for D55 and D56, 17 December 2026** (commit 9ca07112, clean
checkout). cv 5374: `make oracle-test` every package ok;
`oracle-selftest` PASS (the stock JVM 26 of 26 with its identity, the
negative control caught); the review rerun's reference with selfcheck
562 checks, 0 missed; every fixture control and every T2 stand as
expected; 35 of the 36 T6 variants as expected, including
`unmodified-copy` 26 of 26. The 36th, `rollback-no-transactional`,
ended in error (13 passed, 12 failed, 1 error) where cv 5203 had it
fail (13/13/0): its `concurrent-held` case lost the state read's
connection ("state: conn closed") after about 125 s. The same variant,
same reference and same jars replayed by an oracle built from a6e70adb's
sources (before D55 and D56, cv 5583) ends identically, as does a second
run on 9ca07112 (cv 5581), so the change is not the cause; the load
average was 50 to 94. The variant is still detected, by its 12 failing
cases, and the error is reported, not hidden. The PetClinic REST replay
was not rerun: the ten statement forms it set aside are all still
housekeeping, and its only varying words are random session ids, which
D56 leaves as they were.

## D57. The workflow channel calls temporaltest.Compare (19 December 2026)

The workflow channel needs the same rules the runtime's histories are
already held to: noise only on `temporaltest.NoiseFields`, form checks
for identities, activity ids and sticky queues, history size normalised
for the run-dependent bytes, and `temporaltest.SetAside` for a failure's
stack trace and a completed workflow task's `sdkMetadata`. A second copy
of those rules would drift. The oracle therefore imports
`rt/temporal/temporaltest` and calls `Compare`. That package observes
with the stock Go SDK; it does not import the runtime under test. The
boundary "nothing under oracle/ imports a package outside oracle/" is
amended for this one import. Each case starts its own dev server from
the pinned image (`temporaltest.Image`, server `temporaltest.ServerVersion`)
through the oracle's own Docker labels, so a run still removes only its
own containers. The control run's histories are kept in the noise file,
because `Compare` needs that run and not only the paths that differed.
