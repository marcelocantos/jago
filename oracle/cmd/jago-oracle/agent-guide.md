# jago-oracle agent guide

Judge an implementation of a service against a JVM recording. Full
documentation: oracle/README.md; decisions: oracle/DECISIONS.md.

## Typical loop

    jago-oracle record --suite S --stand ref.yaml --out REF      # reference, once
    jago-oracle noise  --suite S --stand ref.yaml --ref REF --out NOISE.json
    jago-oracle replay --suite S --stand cand.yaml --ref REF --noise NOISE.json --report R.json
    jago-oracle show R.json                                       # or read R.json

Exit 0: no difference beyond noise. 1: differences (read the report).
2: could not judge (the candidate did not start, a dependency failed, the
SQL record had anomalies, a value could not be canonicalised, the
reference is not reproducible for a case, a timeout expired) or bad
usage; never treat 2 as a pass. Runs take minutes; run them as a cv job.

`noise` fails, naming case, channel and path, when identical runs of
the reference differ in structure or outcome: fix the suite (or the
service) before replaying. Defaults since 10 December 2026: SQL compared
exactly (reads included), numbers with their scale, start-up SQL
compared; see README "Changed defaults".

## Reading a report

Each case: `result` pass, fail or error. Each difference: `channel`
(http, sql, tx, message, outbound, state, peer, workflow), `index` of the first
diverging item on that channel, `step` ("<index>:<name>"), `path` inside
the item, `expected`, `actual`, `more` (further differing positions on
the channel), `note`, and for a SQL read-budget difference `detail` with
both read lists. `info` lists differences in headers and connection
settings that are not compared (never a failure). `candidate_identity`
(per case and for the report) is the build the candidate said it was,
when its stand names an `identity` command; the report has one only if
every run gave the same. `lenient` lists what the case
did not check, or checked loosely (masked values by class, opt-outs in
force); read it before calling a pass a proof. The candidate's own recording is in `R.json.recording/`
(`cases/<case>.json`, `logs/<case>.log`).

## Stand placeholders

A stand (YAML) gives `command` (argv), optional `dir`, `env`, `ready.http`
(path to GET until any answer, or one of `ready.status`),
`ready.timeout`, `stop.timeout`, and optional `identity` (argv printing
the build identity, e.g. the generated binary with `--jago.identity`).
The oracle fills in, per case:

    ${HTTP_PORT} ${HTTP_ADDR} ${HTTP_BASE}          listen here (127.0.0.1)
    ${DB_HOST} ${DB_PORT} ${DB_NAME} ${DB_USER} ${DB_PASSWORD}   the SQL proxy
    ${JDBC_URL}   jdbc:postgresql://127.0.0.1:<port>/<db>
    ${DB_URL}     postgres://<user>:<password>@127.0.0.1:<port>/<db>?sslmode=disable
    ${KAFKA_BOOTSTRAP}                               broker address
    ${TEMPORAL_TARGET} ${TEMPORAL_NAMESPACE}         this case's Temporal dev server
    ${STUB_<NAME>_URL}                               each outbound stub (e.g. STUB_RISK_URL)
    ${STAND_DIR} ${SUITE_DIR} ${CASE}
    ${env:NAME}                                      environment (unset is an error)

The implementation must: listen on 127.0.0.1:${HTTP_PORT}; connect to
the database without TLS and send values as bind parameters (pgx's
default, not its simple protocol); stop on SIGTERM; not create the
schema (the suite loads it). For Kafka, partition by key as the Java
client does (murmur2).

## Suite essentials

Suite-level: `sqlMode` (exact | writes), `numbers` (exact | value),
`responseHeaders` (all | contract), `ignoreResponseHeaders`,
`compareStartup`, `requestTimeout` (a replay's request that outlasts it
fails its case), `timeouts` (settleQuiet, settleMax, messagesQuiet,
messagesMax, holdWait, holdLimit, peerQuery, databaseStart, brokerStart,
clockTolerance). Cases have `name`, `operation`, optional `setup` SQL,
stub overrides, `sqlMode` and `steps`. A step is one of `request`,
`group` (`schedule: parallel` or ops start/hold/awaitHeld/release/await/
settle), `peer` (query now) or `pause`. A request has method, path,
headers, auth (Basic or `none`), `json` or `body`, `capture`
(body.<path> | header.<Name>, used as ${name}), `expect` (reference only),
`during` (peer queries, or `messages: <quiet>` to count the records
produced so far, at before-commit | after-end) and `fail`
(commit: drop-before-commit | drop-commit-ack, stubDown, brokerDown;
brokerDown ends when Produce requests stop, downAfter is an
explicit fixed window, downFor is from the request's start).
