# jago-oracle

The oracle records what a service does on the JVM and names every
difference in a second implementation of it: another JVM instance, a
seeded variant, or a Go binary. It observes both from outside, through
the same recorder, so it never depends on the code it judges. The
contract it implements is [../docs/design/oracle.md](../docs/design/oracle.md);
where this code departs from it, [DECISIONS.md](DECISIONS.md) says why.

```
oracle/
  cmd/jago-oracle/     the command
  internal/pgwire/     PostgreSQL wire-protocol proxy (statements, binds, transactions, triggers)
  internal/pgval/      canonical form of PostgreSQL values, text or binary
  internal/runner/     runs a suite against a stand: dependencies, HTTP driver, schedules, state, peers
  internal/stub/       outbound HTTP stubs
  internal/kafkarec/   reads what the service produced to Kafka
  internal/deps/       Docker containers and the TCP forwarder used to cut the broker off
  internal/project/    the comparable view of each channel
  internal/compare/    noise derivation, comparison, self-check
  internal/show/       human-readable printing
  fixture/ledger/      the Spring Boot fixture service, its suite and stands
  selftest.sh          the end-to-end self-test (make oracle-selftest)
```

Nothing under `oracle/` imports a package outside it.

## Running

Requirements: Go 1.27, Docker, and for the fixture Java 21 and Gradle 9.
`JAVA_HOME` must point at a Java 21 when a stand uses `${env:JAVA_HOME}`;
the Makefile sets it from `/usr/libexec/java_home -v 21` when it is unset.
A `go.work` in the parent directory does not list this module, so plain
`go` commands need `GOWORK=off` (the Makefile and cvfile export it).

```sh
make oracle-fixture          # gradle bootJar for the fixture, plus the pgjdbc jar for tests
make oracle-bin              # bin/jago-oracle
make oracle-vet              # go vet ./oracle/...
make oracle-test             # go test ./oracle/... (starts PostgreSQL in Docker, runs pgjdbc)
make oracle-selftest         # acceptance items 1 and 3, end to end (about 8 minutes)
make oracle-selftest-full    # the same plus four more negative controls (about 15 minutes)
```

The self-tests are long: run them detached with
`cv -d -label jago-oracle-selftest oracle-selftest` and wait with `cv -wait`.

The commands:

```sh
jago-oracle record  --suite S --stand J --out DIR [--case NAME]...
jago-oracle noise   --suite S --stand J --ref DIR --out FILE [--controls N]
jago-oracle replay  --suite S --stand C --ref DIR --noise FILE --report R
jago-oracle compare --suite S --ref DIR --cand DIR --noise FILE --report R
jago-oracle selfcheck --suite S --ref DIR --noise FILE
jago-oracle expect  --report R --case C --channel CH
jago-oracle show PATH
jago-oracle clean
```

- `record` runs every case on fresh dependencies and writes
  `DIR/manifest.json`, `DIR/cases/<case>.json` and the service's output in
  `DIR/logs/<case>.log`. It fails when a case could not be recorded or
  when a reference answer does not meet the case's `expect`.
- `noise` runs `N` control recordings (default 2, so 3 runs in all) into
  `FILE.controls/` and writes what differed between identical runs.
- `replay` records the candidate into `R.recording/`, compares it with the
  reference under the noise, writes the report `R` and prints it.
- `compare` does the comparison of two existing recordings.
- `selfcheck` mutates the reference on every channel (a changed value
  outside the noise, a dropped item, a duplicated item) and fails unless
  the comparator notices each one on that channel and passes an
  unchanged copy. It proves the noise has not swallowed a channel.
- `expect` asserts that a report failed and names a difference on a
  channel of a case (used for negative controls).
- `show` prints a recording directory, a case file, a noise file or a
  report.
- `clean` removes containers left by oracle processes that have died.

Exit status: 0 no difference; 1 differences; 2 could not judge (a case
that could not be recorded on either side, a dependency failure, an
anomaly in the SQL record) or bad usage. An error is never a pass.

Every container is labelled `jago-oracle` (plus the run id and the oracle's
pid), publishes on 127.0.0.1 at a port Docker chooses, and is removed when
the run ends, also on Ctrl-C.

## Writing a suite

A suite is YAML, one per service. Paths are relative to the suite file.
The fixture's [suite.yaml](fixture/ledger/suite.yaml) is a complete
example.

```yaml
name: ledger
sqlMode: writes                 # or exact; a case may override
extraContractHeaders: [X-Frame-Options]   # added to the compared response headers
outboundHeaders: [Content-Type, Authorization]  # compared on stub calls (every X-* is too)
settle: 300ms                   # quiet time after the last step before stopping the service
requestTimeout: 30s

postgres:
  image: postgres:16
  user: ledger
  password: ledger-password
  init: [schema.sql, seed.sql]  # loaded once into a template; every case gets a copy

kafka:
  image: docker.redpanda.com/redpandadata/redpanda:v24.3.6
  topics: [{name: ledger.transfers, partitions: 3}]

stubs:
  risk:                         # the stand gets ${STUB_RISK_URL}
    routes:
      - {method: POST, path: /risk/check, status: 200, json: {approved: true}}
      # path may end in * (prefix); body: "raw text"; headers: {…}; delay: 2s;
      # then: [routes…] answers the second and later calls

defaults:
  headers: {X-Tenant-Id: t1}    # a request header set to "" removes a default
  auth: {user: alice, password: alice-pw}   # HTTP Basic; a request may say auth: none

cases:
  - name: transfer-ok           # lower case, digits, . _ -
    operation: POST /transfers  # the entry point the case exercises
    setup: ["UPDATE accounts SET balance = 0 WHERE id = 'a3'"]   # SQL before the service starts
    stubs: {risk: {routes: [...]}}   # replace a stub's routes for this case; down: true refuses connections
    steps:
      - request:
          name: transfer
          method: POST
          path: /transfers
          json: {from: a1, to: a2, amount: 30}    # or body: "raw"
          capture: {transferId: body.id}          # or header.Location; use as ${transferId}
          expect: {status: 201}                   # checked on reference and control runs only
          during:                                 # peer observations inside this request
            - {name: before, at: before-commit, sql: "SELECT count(*) FROM transfers"}
            - {name: after, at: after-end, table: transfers, sql: "SELECT …"}
          fail: {commit: drop-before-commit}      # or drop-commit-ack, stubDown: risk, brokerDown: true
      - request: {name: read-back, method: GET, path: "/transfers/${transferId}"}
      - peer: {name: afterwards, sql: "SELECT id, balance FROM accounts ORDER BY id"}   # runs now
      - pause: 100ms
      - group:
          name: race
          requests: [{name: a, ...}, {name: b, ...}]
          schedule: parallel                      # released together; compared without order
      - group:
          name: interleaved
          requests: [{name: first, ...}, {name: second, ...}]
          schedule:                               # a fixed interleaving
            - hold: {id: h1, at: before-commit}   # the next write transaction's COMMIT waits
            - start: first
            - awaitHeld: h1
            - start: second
            - settle: 500ms
            - release: h1
            - await: first
            - await: second
```

Moments (`at`) are `before-commit` (the service has sent COMMIT; the
database has not received it) and `after-end` (the database has ended the
transaction, commit or rollback; the service has not been told). They
apply to the first transaction in the request that writes or locks, or
that writes the named `table`. A commit failure applies the same way.

Write cases so the reference is deterministic. A parallel group must have
effects that do not depend on which request runs first: two transfers
that contend for one account write balances, sequence values and
timestamps that depend on the order, and noise derivation sees that only
if the control runs happened to take a different order, so it surfaces
later as a false difference. Use a held schedule to fix the interleaving
of contending requests.

## Writing a stand

A stand is YAML, one per implementation. The same suite runs against
any stand.

```yaml
name: ledger-go
command: ["${STAND_DIR}/bin/ledger", "--listen", "${HTTP_ADDR}"]
dir: .                          # working directory, relative to the stand file
env:
  DATABASE_URL: ${DB_URL}
  KAFKA_BROKERS: ${KAFKA_BOOTSTRAP}
  RISK_URL: ${STUB_RISK_URL}
ready:
  http: /                       # GET until it answers
  status: []                    # accepted statuses; empty accepts any answer
  timeout: 120s
stop:
  timeout: 20s                  # SIGTERM to the process group, then SIGKILL
```

Placeholders the oracle fills in, per case:

| Placeholder | Value |
|---|---|
| `${HTTP_PORT}` | port the implementation must listen on (127.0.0.1) |
| `${HTTP_ADDR}` | `127.0.0.1:<port>` |
| `${HTTP_BASE}` | `http://127.0.0.1:<port>` |
| `${DB_HOST}`, `${DB_PORT}` | the SQL proxy (always `127.0.0.1` and a fresh port) |
| `${DB_NAME}` | the case's database |
| `${DB_USER}`, `${DB_PASSWORD}` | from the suite |
| `${JDBC_URL}` | `jdbc:postgresql://127.0.0.1:<port>/<db>` |
| `${DB_URL}` | `postgres://<user>:<password>@127.0.0.1:<port>/<db>?sslmode=disable` |
| `${KAFKA_BOOTSTRAP}` | broker address (through the oracle's forwarder) |
| `${STUB_<NAME>_URL}` | base URL of each stub; the name upper-cased, other characters `_` |
| `${STAND_DIR}`, `${SUITE_DIR}` | directories of the stand and suite files |
| `${CASE}` | the case name |
| `${env:NAME}` | an environment variable of the oracle; unset is an error |

An unknown placeholder is an error. The implementation must connect to
the database without TLS (the proxy refuses it so the stream stays
readable), stop on SIGTERM, and log to stdout or stderr.

## What each channel compares

Every channel is a list of items (the compared view below, not the raw
record: for `sql` in `writes` mode, the compared statements of each step
followed by that step's read count). A difference names the case, the
operation, the channel, the index of the first diverging item, the step,
the path inside the item and the expected and actual values, and counts
the further differing positions on that channel.

| Channel | Recorded | Compared |
|---|---|---|
| `http` | every exchange: method, path, request headers and body, status, all response headers, body | status; body (JSON structurally, numbers by value; otherwise exactly); the contract headers (`Content-Type`, `Location`, `WWW-Authenticate`, `Allow`, `Cache-Control`, `Expires`, `Pragma`, `ETag`, `Last-Modified`, `Vary`, plus the suite's extras); a transport failure. Other headers are reported as information only |
| `sql` | every statement per connection in order: text, decoded bind values, command tag, rows, SQLSTATE, whether skipped or cut off | mode `writes`: each write, row-locking read (`FOR UPDATE`/`SHARE`), DDL and failing statement with its bind values and result, in order per transaction per step, plus the number of plain reads per step (the query budget; when it differs both read lists are attached). Mode `exact`: every statement except transaction control |
| `tx` | every transaction: connection, explicit or autocommit, isolation, read-only, outcome (`commit`, `rollback`, `disconnected`), statements | per step, each transaction with a write, lock or error: explicit or autocommit, isolation, read-only, outcome, and its effects as verb and table; plus each induced failure or hold and whether it caught its moment |
| `message` | every record produced after the case started, read committed: topic, partition, key, value, headers | exact, in partition order (as a multiset when the case ran a parallel group). Values that are JSON compare structurally |
| `outbound` | every request to a stub: method, path, query, all headers, body, the answer given | method, path, query, body, the compared headers (`Content-Type`, `Authorization` or the suite's set, and every `X-*`), answer status, whether a route matched |
| `state` | every table of the `public` schema after the case, rows in primary-key order | every row, as a multiset per table, plus each table's columns and row count |
| `peer` | each observation: query, columns, rows, whether its moment came, the observed transaction's outcome | exact |

Bind values and column values are canonical (`int:42`, `num:100.5`,
`text:…`, `tstz:2026-12-10T10:00:00.5Z`, `uuid:…`, `bytes:…`, `null`), so the
same value sent by pgjdbc in text and by pgx in binary records the same.
A parameter sent without a type takes the type the server infers.
Driver housekeeping (session `SET`/`SHOW`/`RESET`, empty validation
queries, `SELECT 1`, catalogue lookups) is kept in a separate,
uncompared list, as is SQL before the first step (startup). Work that
happens after a step's answer and before the next step (or the settle
period) belongs to that step.

### Noise

`noise` compares the reference with each control run, item by item and
token by token: a string is split into UUIDs, timestamps, numbers, words
and separators, so `/transfers/<uuid>` keeps `/transfers/` under
comparison. A position that differs is noise. Positions whose values move
together in every run (the id returned by a POST, used in the next
request's path, bound into three INSERTs, sent in the event and stored in
two tables) form one correlated group: in the candidate they must all
hold one value, and two groups that differ in the reference must not
share one. Other noisy positions are masked; where the noise is one
token of a string, the candidate must still put a token of the same
class (UUID, timestamp, number, word) there. Where the structure itself
varied between identical runs the subtree is marked `unstable`, printed
as a warning, and not compared.

## Proving it notices

- `make oracle-selftest` records the fixture, derives noise from two
  control runs, runs `selfcheck`, replays a fresh JVM of the same build
  (no difference allowed), and replays the negative control
  [stand-negative.yaml](fixture/ledger/stand-negative.yaml) (the
  overdraft error code changed by a property), which must be reported
  on the HTTP channel of `transfer-insufficient-funds`.
- `make oracle-selftest-full` adds four negative controls, each the same
  build with one property changed: caching off (SQL read budget),
  serializable connections (transaction), a round-robin partitioner
  (message), a different risk path (outbound).
- `go test ./oracle/...` includes the proxy test that runs one script
  through pgjdbc and through pgx and requires the same record, a test of
  each induced failure against a real server, and comparator tests that
  change each channel in turn.

## The fixture

[fixture/ledger](fixture/ledger) is a Spring Boot 3.5 service on
PostgreSQL with `JdbcClient`, built with Gradle (`gradle -p
oracle/fixture/ledger bootJar`). The schema and seed data belong to the
suite (`schema.sql`, `seed.sql`), not the service.

- Tenant from the `X-Tenant-Id` header, stored on every row and in every
  `WHERE`; account ids are unique across tenants, so a query that drops
  its tenant finds the other tenant's account.
- `POST /transfers` asks the risk service (outbound), locks both accounts
  `FOR UPDATE` in id order, inserts the transfer, updates both balances,
  inserts two journal entries, and only then refuses an overdraft, which
  rolls everything back. After commit it evicts both cached accounts
  and publishes `transfer.completed` to Kafka, keyed by the debited
  account.
- A `@RestControllerAdvice` maps every failure to `{"error", "message"}`
  with its status (400, 404, 409, 422, 502, 503).
- `GET /accounts/{id}` is cached per tenant and account.
- HTTP Basic: no credentials is 401; `/admin/**` without ADMIN is 403.

The suite covers each of these, with a parallel pair, a held interleaving
that exposes a lost update, peer observations before a commit and after a
rollback, a dropped commit, a lost commit acknowledgement, an unreachable
risk service and an unreachable broker.

A Go candidate of the fixture must also partition Kafka records as
Kafka's Java client does (murmur2 of the key), since partitions are
compared.

## Known limits

What the oracle cannot observe or decide, stated so nobody relies on it:

- **Only what crosses the four boundaries.** In-process state (caches,
  sessions, thread pools), logs, metrics, timing and latency are not
  observed. A stale cache shows only through a read that returns old
  data or a read that does not reach the database.
- **PostgreSQL only, plaintext only.** The proxy refuses TLS and GSS
  encryption. `COPY` is not recorded and makes the case an error.
  `LISTEN`/`NOTIFY` and the function-call protocol pass through
  unrecorded. Arrays, composites and ranges are compared in their raw
  wire form, so text and binary renderings of them differ; `interval`
  likewise.
- **Statements with values written into the SQL text** (pgx's simple
  protocol mode, or string-built SQL) do not normalise against the same
  statement with bind parameters. A Go candidate must use parameters, as
  pgx does by default, for the SQL channel to compare.
- **Session settings** other than isolation level and read-only mode are
  housekeeping and are not compared (`SET search_path`, `SET TIME ZONE`,
  `statement_timeout`).
- **Masked noise is checked only for its shape.** A timestamp that varies
  between identical runs is not checked for its value, only that a
  timestamp is there; a candidate that writes the wrong time passes.
  Correlated values are checked for identity, not for value.
- **Two control runs can miss rare noise.** A value that happens not to
  vary in three runs is compared exactly; if it varies in the candidate's
  run the report shows a false difference. More `--controls` reduce this.
- **Interleavings.** A held schedule fixes one interleaving; a parallel
  group samples one. Other interleavings are not explored, and the
  oracle cannot tell that a parallel group's effects depend on order
  unless the control runs happened to differ (see "Writing a suite").
- **Kafka:** only records the service produces are read; consuming
  services are not driven. Record timestamps are not compared. Records
  are read with read-committed isolation.
- **Outbound:** only HTTP calls to declared stubs are seen. A call to any
  other host, any non-HTTP protocol (SMTP, gRPC, another broker) and
  HTTPS are invisible; the call simply fails or succeeds outside the
  record.
- **SQL before the first step and after the service stops** is not
  compared, and a peer observation `after-end` does not fire for a
  transaction that ended by disconnection (the server's rollback has no
  answer to hook).
- **The broker is shared across the cases of a run** (each case reads
  from the offsets at its own start); the database and the service
  instance are fresh per case.
- Runs on macOS and Linux (process groups, Docker).
