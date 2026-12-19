# The oracle: contract

Written by the converter architect for the oracle maker. The architect
and anyone building converter code do not edit `oracle/`. Design
freedom inside this contract belongs to the oracle maker; where the
contract is wrong, the oracle maker changes it and records why in
`oracle/DECISIONS.md`.

Sources: [principles.md](principles.md) section 1;
[../research/strategy.md](../research/strategy.md) section 6.6; targets
🎯T2 and 🎯T6.

## Purpose

Record what a Spring Boot service does on the JVM. Replay the same
inputs against a second implementation (another JVM instance, a seeded
variant, or a Go binary) and name every difference. The oracle is the
only judge of converted code, so it must be independent of it: it
observes both implementations from outside, through the same recorder.

## Shape

- Go, in this module (`github.com/marcelocantos/jago`), under `oracle/`.
  Binary: `oracle/cmd/jago-oracle`. Nothing under `oracle/` imports a
  package outside `oracle/`, except `rt/temporal/temporaltest`, the
  history observer the workflow channel calls so its rules are not a
  second copy (D57). Nothing outside imports `oracle/`.
- External dependencies run in Docker, isolated per run (own container
  or own database per case), on ports chosen at run time. Containers
  carry the label `jago-oracle` and are removed when the run ends.
- A long run is a cvfile target (see `cv --help-agent`); the root
  `cvfile` and `Makefile` are shared, so add targets, do not rewrite.

## Channels

| Channel | How it is observed | What is recorded |
|---|---|---|
| HTTP | The oracle is the client | Each request and response: status, headers, body |
| SQL | A PostgreSQL wire-protocol proxy between the app and the database | Each statement with decoded bind values, per connection, in order |
| Transaction | The same proxy | Boundaries per connection (begin, commit, rollback), the statements inside each, the outcome |
| Message | Reading the broker after each case (Kafka API; Redpanda in Docker is fine) | Topic, key, value, headers, in partition order |
| Outbound | Stub HTTP servers the app is pointed at | Each request the app made, in order; the stub's answers come from the suite |
| State | Dump of every table after the case | Rows in primary-key order |
| Peer | A second database connection used by the oracle at a named moment | What that connection sees, for example before a commit or after a rollback |
| Workflow | A Temporal server per case on 127.0.0.1, read with `GetWorkflowExecutionHistory` after each step (added 18 December 2026, [temporal.md](temporal.md) section 7) | Per execution in start order: id, workflow type, task queue, input; each event's type and behavioural attributes (activity type, task queue, payloads with metadata, timeouts, retry policy, timer durations, failures, result) |

The SQL recorder must give the same record for the same logical
statement from pgjdbc and from Go's pgx: decode binary and text bind
values to one canonical form using the parameter types, resolve named
prepared statements, derive transaction state from the protocol, and
set aside driver housekeeping (session `SET`s, catalogue lookups)
as a separate, uncompared list.

## Inputs

**Suite** (YAML, one per service): the dependencies to start and how to
initialise them; outbound stubs with their canned answers; and named
cases. A case names the **operation** it exercises (for example
`POST /transfers`), an optional setup, and steps:

- an HTTP request;
- a group of requests run concurrently under a stated schedule;
- a peer observation: a query on a second connection at a named moment
  (before the commit of the transaction opened by the previous step,
  after its end);
- an induced failure at a named moment: connection dropped before the
  commit reaches the database; commit applied but its acknowledgement
  dropped; broker or stub unavailable (until a stated time after the
  request's answer, so that work the service does after answering, such
  as a producer's delivery, meets the outage however long the request
  took: D21).

**Stand** (YAML, one per implementation): the command and environment
that start it, with placeholders the oracle fills in (HTTP port,
database host/port/name/user/password pointing at the proxy, broker
address, each stub's base URL), and how to tell it is ready. The same
suite runs against any stand.

## Commands

- `jago-oracle record --suite S --stand J --out DIR`: run every case on
  fresh dependencies and write the recording.
- `jago-oracle noise --suite S --stand J --ref DIR --out FILE`: run
  control instances of the same stand (at least two runs in total
  including the reference) and derive what differs between identical
  implementations: timestamps, generated identifiers, ordering that is
  not fixed. Noise is recorded per case, channel and field path. A
  field that is noise is masked; correlated values (an id generated in
  one response and reused in a later request or row) are compared by
  identity of position, not by value.
- `jago-oracle replay --suite S --stand C --ref DIR --noise FILE --report R`:
  run every case against the candidate and compare. Exit 0 only when no
  difference is found beyond noise.
- `jago-oracle show`: print a recording or a report for people.

## Comparison

Changed on 10 December 2026, after the T2 review
([../reviews/T2-review.md](../reviews/T2-review.md)) showed a dropped
tenant predicate, a constant clock and a collapsed numeric scale passing.
The reasons are in `oracle/DECISIONS.md` (D4, D5, D17).

- HTTP: status; body (JSON compared structurally, a number by its exact
  text, anything else byte-for-byte); a named set of headers that are
  part of the contract (`Content-Type`, `Location`, `WWW-Authenticate`,
  `Allow`, cache headers), the rest recorded and reported only as
  information.
- SQL, default mode `exact`: every statement, reads included, with its
  text and bind values in order per transaction, plus session settings
  that change results and the SQL run while the service starts. A numeric
  bind or column compares by value and scale. Mode `writes` is an opt-out
  for services whose reads legitimately differ between implementations
  (an ORM): reads are then compared as a count per operation (the query
  budget) and listed when the count differs, and the report says the
  case ran with reads uncompared.
- Transaction: the sequence of transactions per operation with their
  outcomes and the statements inside each.
- Message, outbound, state, peer: exact after noise masking.
- Workflow: the event type sequence and every behavioural attribute
  exactly, payload bytes included, after noise. Run and event ids,
  timestamps and the client identity are noise with form checks;
  activity ids keep the Java SDK's form and the counter that made them
  is compared exactly; sticky task-queue names and the SDK name and
  flags in `WorkflowTaskCompleted` are set aside and listed as not
  compared.
- Noise masks only leaf values that varied between identical runs. A
  structural difference between them (an item present in one and absent
  in another, a different status or outcome) is not noise: noise
  derivation fails for that case. A masked value is still checked for
  plausibility: a generated instant must lie in its step's own time
  window, a generated identifier must keep its form and differ where the
  reference's differed, and orderings every run agreed on must hold.

Changed again on 10 December 2026, after the second T2 review
([../reviews/T2-review-round2.md](../reviews/T2-review-round2.md)), which
showed an instant one second late, an instant truncated to a whole
second and a constant UUID (on a one-case reference) passing. Reasons in
`oracle/DECISIONS.md` D23 to D25.

- A generated instant's window is measured on the candidate's own run:
  from the moment the request of the step that generated it was sent to
  the moment the oracle first saw the value on any channel (the answer
  read, the statement received by the proxy, the stub call, the record in
  the broker's log, the state read). It is widened only by what was
  measured: the database's clock offset and its uncertainty, and the
  value's own resolution; a fixed tolerance applies only when the
  implementation's clock is not shown to be the host's. The report gives
  each window's width.
- Precision is part of a generated instant's form: the candidate's
  instants must not be coarser than the reference's, by a replay-wide
  test whose false-alarm probability is stated (10^-5).
- Generated instants that every reference run kept equal, ordered, or
  separated by a fixed amount keep that relation.
- A value that differed in every reference run (a generated identifier
  or instant) must differ between two runs of the candidate: a replay
  runs those cases twice unless told not to, and the report says which.
- Every case in a report lists what it did not compare exactly: each
  varying position with the check applied instead and how loose it was,
  channels compared without order, what was set aside, and the opt-outs
  in force; the report lists what the oracle never observes.

A recording, a noise file and a report are deterministic, readable
files (JSON or YAML) with stable ordering.

## The report

Each difference names: the case, the operation, the channel, the index
of the first diverging item on that channel, and the expected and
actual values at that point. A run that could not be judged (the
candidate did not start, a dependency failed) is an error, never a
pass.

Added on 11 December 2026 (oracle maker, after the second build-pipeline
review; `oracle/DECISIONS.md` D27): a case's operation is a label, and
the report also lists what the case covers, computed from the requests
the run sent matched against the operation's route template (`METHOD
/path`, segments literal or `{name}`). A case that sent no request
matching its declared operation is an error naming it. A report does not
establish who ran it or who accepted it; a consumer takes that as given.

## The fixture service

The oracle is proven on `oracle/fixture/ledger`, a small Spring Boot
(3 or 4) service written for the purpose, built with Gradle, on
PostgreSQL with `JdbcTemplate` or `JdbcClient`:

- tenant taken from a request header and stored on every row;
- a transactional transfer between two accounts that writes several
  rows, produces a Kafka message and makes an outbound HTTP call;
- a failure path (insufficient funds) that throws inside the
  transaction, rolls back and is mapped to an error body by a
  `@ControllerAdvice`;
- a read that goes through a cache, so that a stale read is possible;
- Spring Security with at least one rule that denies (401 and 403).

Its suite covers each of these, including a concurrent schedule, a peer
observation of a rollback and an induced failure around a commit.

A different party will later prepare variants of this service with
seeded defects (🎯T6) and will not say what they are. Write the suite
to catch what a correct checker should catch, not to a list.

## Acceptance (what the reviewer will run)

1. `make oracle-selftest` builds the fixture, records it on the JVM,
   derives noise from control runs, replays against a fresh JVM
   instance of the same build, and reports no difference.
2. The recording of the transfer case contains the HTTP exchange, the
   SQL with bind values, the transaction boundary, the Kafka message,
   the outbound call and the final state.
3. A deliberately different stand (the maker's own negative control,
   for example the fixture started with a property that changes an
   error body) is reported with case, operation, channel and first
   diverging item.
4. `go vet ./oracle/...` and `go test ./oracle/...` pass, including a
   proxy test that feeds the same statements through pgjdbc and pgx and
   gets the same record.
