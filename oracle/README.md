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
  internal/temporal/   one Temporal dev server per case, histories via temporaltest
  internal/deps/       Docker containers and the TCP forwarder used to cut the broker off
  internal/project/    the comparable view of each channel
  internal/compare/    noise derivation, comparison, self-check
  internal/show/       human-readable printing
  fixture/ledger/      the Spring Boot fixture service, its suite and stands
  selftest.sh          the end-to-end self-test (make oracle-selftest)
```

Nothing under `oracle/` imports a package outside it.

## Changed defaults (10 December 2026)

After the T2 review ([../docs/reviews/T2-review.md](../docs/reviews/T2-review.md))
the oracle became strict where it had been lenient. Existing suites and
stands load unchanged, but **they now compare more**, so a candidate that
passed before may fail now. That is intended.

- **SQL is compared exactly by default.** Every statement, reads included,
  by text and bind values (`sqlMode: exact`). The old default, `writes`
  (reads as a count per step), is an opt-out per suite or case, and every
  report case that used it says "plain reads compared only as a count".
- **Numbers keep their scale.** A JSON number compares by its exact text
  and a numeric bind or column by value and scale: `30.00` is not `30`.
  Opt-out: `numbers: value`, named in the report.
- **SQL run while the service starts is compared** (opt-out
  `compareStartup: false`), and so are session settings that change
  results (`SET search_path`, `SET TIME ZONE`, …) and `LISTEN`/`NOTIFY`.
- **Noise never switches a channel off.** If identical runs differ in
  structure or in what happened (a message present in one and not the
  other, a different status or outcome), `noise` fails for that case,
  names case, channel and path, and the case is an error on replay until
  the suite is fixed. An old noise file with `unstable` entries makes its
  case an error.
- **Masked values are checked for plausibility**: a generated instant must
  fall in its own step's time (± `timeouts.clockTolerance`), a UUID keeps
  its version and may not repeat across cases where the reference's did
  not, distinct generated values may not collapse into one, and orderings
  every reference run agreed on must hold.
- **Waiting is bounded and strict.** The default quiet period is 1s (was
  300ms) and watches broker offsets too; reading messages waits for the
  broker to be still and must reach every partition's end. Every bound is
  under `timeouts:` in the suite; every expiry is an error.
- **Values that cannot be canonicalised are errors** naming their type,
  never compared raw.

## Changed after the second review (10 December 2026)

After the second T2 review ([../docs/reviews/T2-review-round2.md](../docs/reviews/T2-review-round2.md)),
D21 to D26 in [DECISIONS.md](DECISIONS.md):

- **An induced outage is timed from the answer.** `downFor` alone timed
  a broker outage from the request's start, so whether the event was
  lost depended on how long the request took. `brokerDown` required
  `downAfter`, longer than the service's delivery timeout (D21). D47
  replaces that fixed window.
- **A held schedule waits for the lock, not the clock**: `awaitLockWait: N`
  instead of a fixed `settle` (D22).
- **A generated instant must lie between its step's request and the
  moment the oracle first saw it**, on the candidate's own run, widened
  only by the measured database clock offset and the value's resolution;
  it must keep the reference's sub-second precision (a replay-wide test,
  false alarm at most 10^-5) and every fixed separation the reference
  showed (D23).
- **Generated values must be fresh**: `replay` runs the cases with
  generated UUIDs or instants a second time and requires different values
  where every reference run had them (`--repeat=false` skips it, and the
  report says so) (D24).
- **The report lists what it did not compare**, per case and per varying
  position, with the check applied instead and how loose it was, and what
  the oracle never observes (D25).
- The function-call protocol makes a case an error, as COPY does (D25).

## Changed after the third review (15 December 2026)

After the third T2 review ([../docs/reviews/T2-review-round3.md](../docs/reviews/T2-review-round3.md))
and the seeded defects of T6 ([../docs/reviews/T6/results.md](../docs/reviews/T6/results.md)),
D29 to D40 in [DECISIONS.md](DECISIONS.md), made by a second oracle maker
([../docs/roles.md](../docs/roles.md), "Succession"). **Old noise files
and recordings still load, but derive the noise again and record the
reference again**: the bounds below are learnt by `noise`, and a
recording made before is reclassified when it is judged.

- **The report names the build it judged.** A stand may declare an
  `identity` command, such as the generated binary with
  `--jago.identity`. It uses the service command's environment,
  placeholder expansion and working directory. The oracle verifies it
  before and after each case, including repeats. An error in either run
  makes the case an error. The evidence gate requires every case's
  `candidate_identity` to equal the report's identity (D29, D41).
  A case verdict is sealed: a pass cannot carry an error, a difference,
  or no verdict at all.
- **Housekeeping matches complete, known statements.** Bare
  `SELECT current_catalog` and `SELECT 1` remain housekeeping.
  Other SQL is compared unless it matches a named driver setting or a
  recognised validation, session or metadata query. A system catalogue
  reference or a `pg_` prefix cannot exempt a statement (D42).
- **Related SQL can narrow the window of a generated instant.** The
  locking read before a transfer can bound the clock reading because it
  belongs to the transaction that binds that value. A held or parallel
  request group and a standalone broker timestamp have no such bound.
  The earliest position verified to hold the value sets its upper bound,
  including when that sighting precedes the inferred prerequisite (D43).
- **A version-4 UUID must be random**: its 30 random hex digits may not
  agree with the candidate's second run in more places than chance allows
  (false alarm 10^-6 per id), so an id partly derived from the request
  fails (finding 3, D37).
- **A peer may count the broker's records at a moment**
  (`during: {at: before-commit, messages: 500ms}`): the commit waits, so
  a record published before a commit that happens is seen (finding 5,
  D38). The fixture's `transfer-ok` does so.
- **Every response header is compared** except the transport's own
  (`Date`, `Content-Length`, `Keep-Alive`, `Connection`,
  `Transfer-Encoding`) and a suite's `ignoreResponseHeaders`;
  `responseHeaders: contract` is the opt-out to the old contract set
  (D39). A noise file derived before this has no entry for a varying
  header such as a session cookie: derive it again.
- **A proven transaction difference stops a replay case immediately.**
  The first write or row lock of an explicit transaction contributes
  evidence as soon as the proxy can attribute it to that transaction.
  If its count already exceeds the entire reference step, outstanding
  requests, outages and schedule waits are cancelled. The report
  rechecks the proof and names it on the transaction channel.
  `requestTimeout` still catches hangs without an earlier proof (D40, D45).
- **Dependency startup has one deadline per service.** The database and
  broker timers include Docker launch, published-port lookup, readiness
  and initial database or topic setup (D46).
- **The report lists what it never compares** that the review found
  unlisted: response header order, a record's offset, fetch counts, the
  cells a read returned (finding 9, D31).

## Changed after the seeded ledger round (16 December 2026)

D47 and D48 in [DECISIONS.md](DECISIONS.md):

- **A broker outage ends when Produce requests stop.** With `downAfter`
  omitted, `brokerDown` stays down until the producer stops sending
  Kafka Produce requests. Metadata refresh keeps connecting after a
  record expires and does not extend the outage. A replay will not
  outlast the reference's measured give-up by more than 45s. A reference
  that never shows the give-up is an error. `downAfter` remains an
  explicit fixed window. Old recordings have no measurement: record the
  reference again. The producer's own delivery timeout is unchanged (D47).
- **A full ledger reference must show three value partitions** that a
  route list does not: a balance of more than 12 significant digits read
  twice, an account read back at balance zero, and a risk refusal with
  no reason. The run log lists what it saw. Missing one is an error on
  the reference (D48).

## Changed for the hybrid stands (17 December 2026)

D50 to D54 in [DECISIONS.md](DECISIONS.md), from the first PetClinic
REST replay after the catalog ruling and a reviewer's finding on bodies (docs/judgement-calls.md J73):

- **Driver housekeeping is set aside wherever it is sent and by
  whichever process.** A hybrid stand has two processes with a driver
  each, so the JVM and the generated binary each ask pgjdbc's start-up
  questions (`select current_catalog`, the keyword query). The rule is
  what the statement can reach, never its step or its sender: a
  statement that can reach application data is compared at startup and
  in every step (D50).
- **pgjdbc's keyword query is housekeeping whatever its list holds.**
  The SQL:2003 list includes `end-exec`; only the quoted literal varies
  (D51).
- **A random id is one token.** A run of letters and digits with a
  letter in it is one word, so a session id's shape does not depend on
  whether it happens to start with a digit (D52). Derive noise again.
- **A body is compared byte for byte.** A JSON body keeps its bytes and
  is compared by its values and by its layout (whitespace, keys and
  their order, escapes), so a trailing newline or a reordered key fails.
  Framing (`Content-Length` or chunked) is listed as not compared; the
  bytes are. Record references again: one recorded before is an error
  (D54).
- **Every stand listens on loopback.** Each stand command gets
  `SERVER_ADDRESS=127.0.0.1` (Spring Boot's and jago's `server.address`)
  unless the stand sets it, and a listener of the service's process
  group on any other address makes the case an error (D53).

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
make oracle-selftest-full    # the same plus four more negative controls and a late-event control
make oracle-selftest-single  # generated values on a one-case reference (wrong clocks, wrong ids)
make oracle-selftest-concurrent  # two complete self-tests at once; both must pass
make oracle-selftest-concurrent-loaded  # the same beside a deliberate CPU and disk load
```

The self-tests are long: run them detached with
`cv -d -label jago-oracle-selftest oracle-selftest` and wait with `cv -wait`.

The commands:

```sh
jago-oracle record  --suite S --stand J --out DIR [--case NAME]...
jago-oracle noise   --suite S --stand J --ref DIR --out FILE [--controls N]
jago-oracle replay  --suite S --stand C --ref DIR --noise FILE --report R [--repeat=false]
jago-oracle compare --suite S --ref DIR --cand DIR --noise FILE --report R [--repeat DIR]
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
- `replay` records the candidate into `R.recording/`, records the cases
  with generated values a second time into `R.recording.repeat/` (unless
  `--repeat=false`), compares with the reference under the noise, writes
  the report `R` and prints it, including what each case did not compare.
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
sqlMode: exact                  # default; writes = reads as a count (opt-out, reported); a case may override
numbers: exact                  # default; value = ignore scale (opt-out, reported)
compareStartup: true            # default; compare SQL run before the first step
responseHeaders: all            # default: every response header but Date, Content-Length, Keep-Alive,
                                # Connection, Transfer-Encoding; contract = only the contract set (reported)
ignoreResponseHeaders: [X-Trace-Id]       # left out under all (reported)
extraContractHeaders: [X-Frame-Options]   # added to the contract set (compared in either mode)
outboundHeaders: [Content-Type, Authorization]  # compared on stub calls (every X-* is too)
timeouts:                       # every wait; each expiry is an error naming what it waited for
  settleQuiet: 1s               # no SQL, stub call or broker record for this long before stopping (old name: settle)
  settleMax: 60s
  messagesQuiet: 1s             # broker offsets still this long after the service stopped
  messagesMax: 60s
  holdWait: 60s                 # awaitHeld
  holdLimit: 120s               # a held commit waiting for its release
  peerQuery: 10s
  databaseStart: 120s           # launch through initialization; also bounds recovery
  brokerStart: 120s             # launch through topic creation
  clockTolerance: 2s            # added to an instant's window only when the implementation's clock is not shown to be the host's
requestTimeout: 120s            # on a replay a request that takes longer fails its case at once (D40)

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
            - {name: no-event-yet, at: before-commit, messages: 500ms}   # records produced so far, once
                                                  # the broker has been still 500ms (the commit waits)
            - {name: after, at: after-end, table: transfers, sql: "SELECT …"}
          fail: {commit: drop-before-commit}      # or drop-commit-ack, stubDown: risk, brokerDown: true
                                                  # brokerDown ends when Produce requests stop;
                                                  # downAfter is an explicit fixed window (180s after the
                                                  # answer) for a suite that wants one. downFor is from
                                                  # the request's start. A replay caps a detected outage
                                                  # at the reference's measured give-up plus a small slack.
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
            - awaitLockWait: 1                    # until a session of this database waits for a lock
            - release: h1
            - await: first
            - await: second
```

Moments (`at`) are `before-commit` (the service has sent COMMIT; the
database has not received it) and `after-end` (the database has ended the
transaction, commit or rollback; the service has not been told). They
apply to the first transaction in the request that writes or locks, or
that writes the named `table`. A commit failure applies the same way.
Every observation at one moment runs, in the order written. On a
reference or control run an observation whose moment never comes makes
the case an error. Use `expectAbsent: true` on a `during` observation
to assert the opposite. For example, Petclinic's `visit-rollback`
expects its visits transaction to never send COMMIT and still requires
its `after-end` observation. The trigger remains armed, so an unexpected
commit is detected. A replay compares whether the observation fired
against the reference (D44).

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
identity: ["${STAND_DIR}/bin/ledger", "--jago.identity"]   # optional: prints the build identity
```

`identity`, when given, is run before and after every case (at most 60s
each, from the stand's directory, with the same placeholders). It must
print one line of 64 lower-case hex digits, the same both times; anything
else makes the case an error. The recording keeps it as
`candidateIdentity`; the report gives each case's as `candidate_identity`
and sets the report's own `candidate_identity` only when every case and
every second run gave the same one (D29). A stand of a binary `jago build`
wrote names the binary itself; a hybrid stand names the generated binary
(not the `jago hybrid` launcher), since that binary is the build the
evidence gate asks about. The fixture's
[stand-jvm-identity.yaml](fixture/ledger/stand-jvm-identity.yaml) uses
the jar's SHA-256.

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
| `http` | every exchange: method, path, request headers and body, status, all response headers, body | status; body (JSON structurally, a number by its exact text; otherwise exactly); every response header by name and value but `Date`, `Content-Length`, `Keep-Alive`, `Connection`, `Transfer-Encoding` and the suite's `ignoreResponseHeaders` (under `responseHeaders: contract`, only `Content-Type`, `Location`, `WWW-Authenticate`, `Allow`, `Cache-Control`, `Expires`, `Pragma`, `ETag`, `Last-Modified`, `Vary` and the suite's extras); a transport failure, a timeout included. Headers not compared are reported as information when they differ; their order is not recorded |
| `sql` | every statement per connection in order: text, decoded bind values, command tag, rows, SQLSTATE, whether skipped or cut off; chunked reads as one statement (`fetches` kept as information) | mode `exact` (default): every statement except transaction control, reads and session settings included, with its bind values and result, in order per transaction per step, start-up included. Mode `writes` (opt-out): writes, row-locking reads, DDL, session settings and failing statements, plus the number of plain reads per step (when it differs both read lists are attached) |
| `tx` | every transaction: connection, explicit or autocommit, isolation, read-only, outcome (`commit`, `rollback`, `disconnected`), statements | per step, each transaction with a write, lock or error: explicit or autocommit, isolation, read-only, outcome, and its effects as verb and table; plus each induced failure or hold and whether it caught its moment |
| `message` | every record produced after the case started, read committed: topic, partition, key, value, headers, timestamp | exact, in partition order (the timestamp as a generated instant) (as a multiset when the case ran a parallel group). Values that are JSON compare structurally |
| `outbound` | every request to a stub: method, path, query, all headers, body, the answer given | method, path, query, body, the compared headers (`Content-Type`, `Authorization` or the suite's set, and every `X-*`), answer status, whether a route matched |
| `state` | every table of the `public` schema after the case, rows in primary-key order | every row, as a multiset per table, plus each table's columns and row count |
| `peer` | each observation: query (or, for `messages`, the number of records produced so far), columns, rows, whether its moment came, the observed transaction's outcome | exact |

Bind values and column values are canonical (`int:42`, `num:100.50`
with its scale, `text:…`, `tstz:2026-12-10T10:00:00.5Z`, `uuid:…`,
`bytes:…`, `interval:14mon3d14400000000us`, `array:[…]`, `range:[…)`,
`inet:…/24`, `enum:…`, `record:[…]`, `null`), so the same value sent by
pgjdbc in text and by pgx in binary records the same; `go test
./oracle/internal/pgwire` holds both drivers to one record for every
type and protocol shape it covers. A parameter sent without a type takes
the type the server infers; enums, composites, domains and user ranges
are decoded with the server's catalogue. A value the oracle cannot
canonicalise makes its case an error naming the type. Driver
housekeeping is kept in a separate, uncompared list, and the report
names every statement of it by its text. The allowlist covers named
driver settings, validation, bare session queries such as `SELECT
current_catalog` and `SELECT version()`, and complete metadata query
shapes used by pgjdbc, pgx and Hibernate (D42). These metadata exemptions
assume PostgreSQL's normal resolution of the named built-ins.
Application functions, unrecognised casts and CTEs, and all other reads
stay in the compared stream. Recordings made by an
earlier oracle are classified again when they are judged; a statement
once set aside outside any recorded transaction that is compared now
makes its case an error asking for a new recording. Work that happens
after a step's answer and before the next step (or the settle period)
belongs to that step; SQL before the first step is the `startup` step.

Each case in a report names its declared `operation` and, computed from
what the candidate run sent, `dispatched` (every request, query removed)
and `covered` (those matching the operation's route template: `METHOD
/path` with literal segments or `{name}`, one segment each). A case whose
declared operation no sent request matches is an error naming it (D27);
at load such a case is a warning.

**What a report does not establish:** who ran it, on what machine, from
which build of the oracle, and who accepted it. It names the candidate's
build (`candidate_identity`) only when the stand declares an identity
command, and then only as the candidate gave it. It is a file; whoever
relies on it takes its provenance as given.

Each case in a report lists under `lenient` a summary of what it did not
check, or checked loosely, and under `leniencies` one entry per varying
position and per relaxed channel: what it is, the check applied instead
of equality on this run, and the residual (an instant's window and its
width; "any fresh UUID of this version passes"). They are generated from
what the comparator did. `info` lists header and session-setting
differences that are recorded but not compared. The report as a whole
names the candidate's second run, the precision test's result, and
`limits`, what the oracle never observes.

### Noise

`noise` compares the reference with each control run, item by item and
token by token: a string is split into UUIDs, timestamps, numbers, words
and separators, so `/transfers/<uuid>` keeps `/transfers/` under
comparison. A position that differs is noise. Positions whose values move
together in every run (the id returned by a POST, used in the next
request's path, bound into three INSERTs, sent in the event and stored in
two tables) form one correlated group: in the candidate they must all
hold one value, and two groups that differ in the reference must not
share one. Other noisy positions are masked; the candidate must still put
a value of the same class (UUID, timestamp, number, word) there.

Masked and correlated values are checked for plausibility:

- an instant is bounded by its generating step's request and the first
  verified sighting of the value on any channel. A prior successful SQL
  statement can tighten the lower bound when the oracle can tie the
  value to a later bind in the same transaction and the statement led
  the instant by at least 100µs in every reference run. The candidate
  must have the same event in the value-bearing transaction. A
  shifted position holding another value supplies no sighting. An
  actual sighting of the value takes precedence over any later inferred
  prerequisite (D43). Measured clock offset, timestamp resolution and
  `timeouts.clockTolerance` still apply;
- an instant keeps the reference's sub-second precision: the digits all
  the candidate's instants lost are tested across the replay, and
  reported when a candidate with the reference's precision would lose
  that many with probability at most 10^-5;
- a UUID keeps the version every reference run used, may not repeat in
  another case where the reference generated a different one, and must
  differ in the candidate's second run where every reference run's
  differed (instants too); a version-4 UUID whose reference values looked
  random must also share no more of its 30 random hex digits with the
  candidate's second run than two random ids would (reported at
  probability ≤ 10^-6, which is 12 or more of the 30 in place) (D37);
- two generated values that differed in the reference (UUIDs, or instants
  at least a second apart) may not collapse into one;
- between neighbouring varying instants, and between varying numbers
  (sequence ids), the order every reference run agreed on must hold, and
  two instants separated by the same amount in every run (at least a
  second, or both with microseconds) keep that separation exactly.

The report lists, for every case, each varying position with the check
applied and its residual (for an instant, its window and the window's
width), and everything else the case did not compare exactly.

Only leaf values may vary. If identical runs differ in structure (an item
present in one and absent in another, a different count) or in a field
that says what happened (a status, a transport error, a statement's kind
or result, a transaction's outcome or effects, whether an induced
failure fired, a stub's answer, a table's row count, a peer's outcome),
`noise` fails for that case and names the case, the channel and the
path. The reference is not reproducible there; fix the suite (or the
service) and derive the noise again.

## Proving it notices

- `make oracle-selftest` records the fixture, derives noise from two
  control runs (failing if the reference is not reproducible), runs
  `selfcheck`, replays a fresh JVM of the same build (no difference
  allowed), and replays the negative control
  [stand-negative.yaml](fixture/ledger/stand-negative.yaml) (the
  overdraft error code changed by a property), which must be reported
  on the HTTP channel of `transfer-insufficient-funds`.
- `selfcheck` changes the recording on every channel (a value outside
  the noise, a dropped item, a duplicated item) and applies the
  mutations a lenient comparator once let through: every generated
  instant replaced by one constant, a predicate removed from a read, a
  number's scale changed, and a dropped message judged under a noise file
  that switches the message channel off. Each must be reported.
- `make oracle-selftest-full` adds four negative controls, each the same
  build with one property changed: caching off (SQL), serializable
  connections (transaction), a round-robin partitioner (message), a
  different risk path (outbound); and a positive control,
  [stand-late-event.yaml](fixture/ledger/stand-late-event.yaml), which
  publishes each event 600ms after its commit and must replay clean.
- `make oracle-selftest-full` also replays: a producer that keeps its
  event past the outage (`broker-down`, message); a clock a second late,
  whole-second instants and millisecond instants (`transfer-ok`, http); a
  constant id and an id derived from the request (`transfer-ok`, http);
  journal entries written in the other order (`transfer-ok` and the
  parallel step of `concurrent-parallel`, sql); a reversed account list
  with unchanged SQL (`list-accounts`, http). Each must be reported.
- `make oracle-selftest-single` records `transfer-ok` alone and replays a
  fresh JVM (must pass) and the clock and id controls (each must be
  reported): the reference the second review found too small to catch
  them.
- `make oracle-selftest-concurrent` runs two complete self-tests at once;
  `make oracle-selftest-concurrent-loaded` does so beside 8 spinning
  processes and 2 loops writing, syncing and reading 512 MiB.
- `go test ./oracle/...` includes the proxy tests that run scripts
  through pgjdbc and through pgx and require the same record (every type
  and protocol shape listed above), a test of each induced failure
  against a real server, and comparator tests for each channel, for
  structural noise, the clock, orderings, UUID reuse, scale, read
  predicates and start-up SQL.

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
  data or a read that does not reach the database. Order inside the
  process after a commit (evicting a cache entry versus publishing an
  event) and a pause that changes no compared value are not observed.
- **A route list is not the values the route carried.** A full ledger
  reference run is an error unless it read a balance of more than 12
  significant digits twice, read an account back at balance zero, and
  recorded a risk refusal that gave no reason. The run log lists the
  balances and refusals it saw (D48). The same routes with narrower
  balances, a reason on every refusal, or no read of the zero balance
  would not show those changes.
- **PostgreSQL only, plaintext only.** The proxy refuses TLS and GSS
  encryption. `COPY` is not recorded and makes the case an error. The
  function-call protocol passes through unrecorded. Geometry, text
  search, BC dates and anonymous records cannot be canonicalised: a case
  that binds or stores one is an error. `money` assumes two fractional
  digits (the container's locale).
- **Statements with values written into the SQL text** (pgx's simple
  protocol mode, or string-built SQL) do not normalise against the same
  statement with bind parameters. A Go candidate must use parameters, as
  pgx does by default, for the SQL channel to compare.
- **Session set-up in any number.** Driver housekeeping (D50) is
  set aside in any count, at startup or in a step: a candidate that asks
  its driver's start-up questions more or fewer times passes. What such
  a statement could carry is only the count, which no client or table
  sees.
- **A short all-digit random id.** A random hex id that is all digits
  in a run is a number token in that run (D52); for a 32-digit id that is
  about one run in three million, for an 8-digit id one in forty.
- **Loopback is checked once a case's service is ready** (D53): a
  listener opened later in the case, or by a process outside the
  service's process group, is not seen. Without `lsof` nothing is
  checked.
- **Driver settings** sent at connection start (`TimeZone`, `DateStyle`)
  are shown in `info`, not compared; driver housekeeping `SET`s are not
  compared.
- **Masked values are checked for plausibility, not value.** The window
  of a generated instant is one-sided. Late: an instant later than its
  first sighting fails, and the first sighting is normally the statement
  that carried it, so a late error has only the time from generation to
  that statement (about a millisecond on the third review's runs; 1.6s
  was measured once under heavy load, D28).
  Early: an instant may be early by as much as the time from its lower
  bound (related SQL that led it in every reference run, or the
  step's request when there is none) to its first sighting. On the
  fixture's `transfer-ok` that is the time from the locking read to the
  insert, 5.3 to 7.6ms on 15 December 2026 (it was the whole request,
  about 280ms, before D36); over the suite's transfer cases 1.7 to 7.6ms.
  An instant early by less than that passes. Instants in held or parallel
  request groups keep the request-to-sighting window (277ms in `concurrent-parallel` on the same run). The report
  gives every window's bound and width. One instant truncated to milliseconds is below the precision
  test's power; a varying word or a number with no agreed order is
  checked only for its kind. The report lists each under `leniencies`.
- **Order relative to a commit is seen only where the suite looks.** A
  message published before a commit that happens is reported when the
  case observes the broker at `before-commit` (`messages`), as the
  fixture's `transfer-ok` does. A standalone broker timestamp has no
  independently established link to the transaction that produced it.
  Its time window alone cannot establish publication order against the
  commit.
- **A generated id is checked for its version, its freshness and, for
  version 4, for random digits between two runs of the candidate.** An id
  derived from the request in fewer than about 12 of its 30 random hex
  digits, or derived from something that changes between runs (a clock),
  passes. Without a second run (`--repeat=false`) none of the run-to-run
  checks is made, and the report says so.
- **Not compared, and listed in every report that has them:** the order
  of response headers (not recorded), a record's offset in its partition
  and when the oracle read it, how many fetches read a statement's rows,
  and the cells a read returned (a read is compared by text, binds and
  row count; its values only where they reach another channel).
- **Session facts are housekeeping.** A second process's driver asking
  for the catalog, the schema or the server version is not a difference
  (J46, D30). An implementation that sends `SELECT 1` or `select
  current_catalog` more or less often, inside a transaction or not, passes;
  the report names each such statement.
- **A request the candidate does not answer within `requestTimeout`** is
  a difference on a replay, whatever the cause: a hung candidate fails
  after that long, and a correct candidate on a machine so loaded that a
  request outlasts it fails too (the transport difference says
  `timed out`). The fixture suite allows 300s.
- **Work the service schedules more than `settleQuiet` after its last
  observed activity** is not waited for: the service is stopped, and the
  work is lost from the record.
- **Two control runs can miss rare noise.** A value that happens not to
  vary in three runs is compared exactly; if it varies in the candidate's
  run the report shows a false difference. More `--controls` reduce this.
- **Interleavings.** A held schedule fixes one interleaving; a parallel
  group samples one. Other interleavings are not explored, and the
  oracle cannot tell that a parallel group's effects depend on order
  unless the control runs happened to differ (see "Writing a suite").
- **Kafka:** only records the service produces are read; consuming
  services are not driven. Transactional producers are not supported:
  their commit markers stop the read reaching a partition's end, which
  is an error.
- **Outbound:** only HTTP calls to declared stubs are seen. A call to any
  other host, any non-HTTP protocol (SMTP, gRPC, another broker) and
  HTTPS are invisible; the call simply fails or succeeds outside the
  record.
- **SQL after the service stops** is not seen (the service is gone), and
  a peer observation `after-end` does not fire for a transaction that
  ended by disconnection (the server's rollback has no answer to hook).
- **The broker is shared across the cases of a run** (each case reads
  from the offsets at its own start); the database and the service
  instance are fresh per case.
- Runs on macOS and Linux (process groups, Docker).
