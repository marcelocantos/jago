# rt/jdbc

The JDBC runtime pack: what a Spring service's JDBC stack does against
PostgreSQL, reproduced in Go at Spring's own level of abstraction.
Translated application code keeps calling `JdbcTemplate`,
`NamedParameterJdbcTemplate` and `JdbcClient`; those calls land here
(`packs/models/spring-jdbc.yaml` says how). Its sibling
[../tx](../tx/README.md) holds the transaction abstraction.

The pack is held to fixtures recorded from real Spring Boot, HikariCP
and pgjdbc. PostgreSQL only.

`page.go` is the Spring Data page the JDBC repositories build:
`Sort.by(String...)`, `PageRequest.of(int, int, Sort)`, the page size
and offset, and `PageImpl`. Their SQL still names its own `ORDER BY`.
Every other member of those types is unmodelled.

## Layout

| Path | What |
|---|---|
| `*.go` | Spring JDBC: templates, parameter sources, row mappers, exception translation, the data source and the data-source transaction manager, `java.sql` objects and value types |
| `internal/pgwire` | pgjdbc and HikariCP on the wire: statement text, transaction commands, batches, the pool. Knows nothing of Java values |
| `jdbctest` | Replays scenarios through the packs and compares them with fixtures |
| `jdbctest/harness` | Observes a scenario from outside: the PostgreSQL container, the server's statement log, table dumps, the fixture format and the comparison. Imports neither pack |
| `testdata/recorder` | The Spring Boot application that runs the scenarios on real Spring, and its Go driver |
| `testdata/fixtures/boot-<line>/` | Recorded fixtures, one per scenario (the transaction scenarios' are under `../tx/testdata/fixtures/`) |
| `testdata/conditions/` | Condition outcomes recorded by `jago witness` |

## What is implemented

**Data source.** `jdbc.NewDataSource(env)` reads the same
`spring.datasource.*` and `spring.datasource.hikari.*` properties the
Java service uses, through `Get(key string) (string, bool)`. With an
environment that also offers `Sub(prefix)` (rt/config's does), every key
under `spring.datasource` is seen and relaxed binding applies; without
it, the known keys are probed in kebab-case and camelCase.

- URL `jdbc:postgresql://host[:port]/database?property=value`. Driver
  properties: `user`, `password`, `ApplicationName`, `currentSchema`,
  `options`, `sslmode`, `ssl`, `sslrootcert`, `sslcert`, `sslkey`,
  `connectTimeout`, `loginTimeout`, `stringtype`, `prepareThreshold`,
  `preparedStatementCacheQueries`, `binaryTransfer`.
- Every property Spring Boot binds under `spring.datasource`,
  `spring.jdbc`, `spring.transaction`, `spring.dao`, `spring.sql.init`
  and `spring.jpa`, every HikariConfig property and every pgjdbc driver
  property is classified in `testdata/config/audit.yaml` as honoured
  (with the fixtures that show it), harmless (with the reason) or
  refused by name; `TestConfigurationAudit` holds the classification to
  the property lists extracted from the libraries of each Boot line
  (`testdata/config/boot-<line>.json`, written by
  `testdata/config/extract`) and to the code. That file, not this
  README, is the list.
- Pool: `maximum-pool-size`, `connection-timeout`, `pool-name` (or
  `spring.datasource.name`), `auto-commit`, `read-only`,
  `transaction-isolation`, `connection-init-sql`, `schema`,
  `initialization-fail-timeout` (1, 0 or negative), `minimum-idle`,
  `idle-timeout`, `max-lifetime`, `keepalive-time`,
  `data-source-properties.*`.
- The pool's connections live as HikariCP's do (DECISIONS D31): one is
  opened when the pool starts (and closed again when `minimum-idle` is
  0); a housekeeper fills the pool in the background to `minimum-idle`
  idle connections (by default the pool's size) and retires connections
  idle past `idle-timeout`; each connection retires at `max-lifetime`
  (30 minutes by default) less a random variance, and is checked every
  `keepalive-time` (2 minutes by default) while idle and closed if it
  is dead. Fixture: `jdbc/r4-pool-lifetimes`.
- The session is opened as pgjdbc opens it: `client_encoding=UTF8`,
  `DateStyle=ISO`, `TimeZone` set to the service's default zone
  (`jdbc.DefaultZone`), `application_name=PostgreSQL JDBC Driver`.
- Connections are handed out as HikariCP's ConcurrentBag does
  (DECISIONS D20): the calling thread's own returned connections,
  newest first, then the pool's in creation order, a new one while the
  pool is below its size, then a fair wait that ends in
  `SQLTransientConnectionException` with HikariCP's message. A connection is given back in the pool's own state: work left
  uncommitted is rolled back, changed auto-commit, read-only and
  isolation are restored. A connection that raised SQL state `08xxx` (or
  one of HikariCP's other eviction states) is dropped.

## What a framework's start leaves in the pool

A request later depends on state a framework component left on a pooled
connection at startup. Each of these is recorded and reproduced, or
refused by name. What was not recorded is named that way.

Recorded and reproduced:

- **Hibernate's start**, when the application has the JPA provider.
  `jdbc.NewJpaTransactionManager` borrows one connection and runs the
  statements that start sends, then returns it with the catalog cached
  (DECISIONS D34). A later `SimpleJdbcInsert` on that connection does
  not send `select current_catalog`; the same insert on a connection
  the provider never borrowed sends it between `getTables` and
  `getColumns`. A new thread, with both connections idle, is given the
  warmed one. An application without the provider does not do this: a
  nil data source is not connected, and `NewTransactionManager` is
  unchanged. Generated startup does this by creating the bean. There
  is no second call.
  Fixtures: `txjpa/jpa-provider-start` (HikariCP's default pool of 10)
  and `txjpa/jpa-provider-start-pool` (a pool of two, then the first
  insert, query and transaction on the warmed connection and on one it
  did not use). Boot 3.5 is Hibernate 6.6.53; Boot 4.2 is Hibernate
  7.4.15. After the pool's own first `SHOW TRANSACTION ISOLATION
  LEVEL`, 6.6 sends `getSQLKeywords`, `select version()`,
  `select current_catalog`, then `select current_schema()` twice. 7.4
  sends `getSQLKeywords`, `select version()`, `select current_schema()`
  once, `select current_catalog`, `SELECT setting FROM
  pg_catalog.pg_settings WHERE name='default_transaction_isolation'`,
  and `SHOW TRANSACTION ISOLATION LEVEL` again. On both lines exactly
  one connection has the catalog cached (`jago` on this database).
  Schema is not cached. The type-lookup statements, the field-metadata
  cache and the statement cache are empty. The server parameters
  stored at connect are the same on every connection.
  `UseLibraryVersions` selects the line. The fixture tests call it.
  Nothing in the generated startup does, so a Boot 4.2 service that
  never calls it sends the 6.6 sequence. Both sequences cache the
  catalog. The statements that differ are housekeeping to the oracle.
- **HikariCP `connection-init-sql`**, already, on each new connection
  (`jdbc/review-datasource-pool-options`).
- **HikariCP's `isValid` check**, the empty validation query. It is
  housekeeping, so a fixture does not compare it. Java sends it during
  connection setup, before the first `SHOW`; the pool sends that
  `SHOW` inside `open` and skips `isValid` while the connection is
  younger than 500ms. Both texts are set aside.
- **`SimpleJdbcInsert`'s metadata**, cached on the instance
  (`compile`), so a later use of the same instance sends only the
  insert. The catalog cache is per physical connection, which is the
  state a new instance on a later request depends on.

Refused by name, in `testdata/config/audit.yaml`:

- `spring.sql.init.mode=always` (script initialisation is not
  implemented). `never`, and `embedded` against a database that is not
  embedded, run no scripts, so the script locations and the rest of
  `spring.sql.init.*` do nothing unless mode is `always`.
- `spring.datasource.hikari.connection-test-query`. The pack checks
  with `isValid`.
- `spring.datasource.hikari.health-check-properties`. Health checks
  are not implemented.

Not recorded:

- **Flyway and Liquibase.** They are not on the JPA recorder's
  classpath. `packs/catalog.yaml` names them as a migration framework
  and gives them no model, and these packs do not run their statements.
- **Actuator's `DataSourceHealthIndicator`.** It is not on the
  recorder's classpath and not implemented here. A validation query
  from the actuator is not reproduced.

**On the wire** (`internal/pgwire`), as pgjdbc:

- `?` placeholders become `$n` with pgjdbc's own parser (quotes,
  comments, dollar quotes, `??`); text is split at top-level semicolons
  and each part sent as its own statement before one `Sync`.
- `BEGIN` is sent, as a simple query, with the first statement of a
  transaction, and `BEGIN READ ONLY` on a read-only connection. A
  transaction that sent nothing sends no `COMMIT` or `ROLLBACK`.
- Savepoints are `SAVEPOINT "name"`, `ROLLBACK TO SAVEPOINT`,
  `RELEASE SAVEPOINT`; isolation is read with
  `SHOW TRANSACTION ISOLATION LEVEL` and set with
  `SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL`.
- Generated keys append `\nRETURNING *` or the quoted column names.
- A batch is sent with a `Sync` wherever pgjdbc's estimate of the
  reply size says so (it differs between 42.7.11 and 42.7.14); on
  failure the `BatchUpdateException` has pgjdbc's message (the failed
  entry with its parameters as literals) and update counts, and
  generated keys of a batch are returned as pgjdbc returns them.
- pgjdbc's statement cache is kept per connection: after
  `prepareThreshold` executions of one text, results come back in
  binary form for the types pgjdbc reads in binary, and the getters
  decode them as pgjdbc's binary getters do (DECISIONS D19).
- Parameters carry the types pgjdbc declares: `int4`, `int8`, `int2`,
  `float4`, `float8`, `bool`, `varchar`, `numeric`, `bytea`, `uuid`,
  `date`, `time`, `timestamp`, `timestamptz`, and no type for
  `java.sql.Timestamp`, `Date`, `Time` and untyped nulls.

**Spring JDBC.**

- `JdbcTemplate`: `update`, `execute`, `query` (with `RowMapper`,
  `ResultSetExtractor`, `RowCallbackHandler`, arguments, argument types,
  `PreparedStatementSetter`, `PreparedStatementCreator`),
  `queryForObject`, `queryForList`, `queryForMap`, `batchUpdate` (static
  statements, argument lists, `BatchPreparedStatementSetter`,
  parameterized), `update` with a `KeyHolder`, and `execute` with
  statement, prepared-statement and connection callbacks.
- `NamedParameterJdbcTemplate` with Spring's named-parameter parser
  (`:name`, `:{name}`, `&name`, `::` casts, `\:`, collection expansion),
  `MapSqlParameterSource`, `Map` parameters,
  `BeanPropertySqlParameterSource`, batches and key holders.
- `JdbcClient`: positional and named parameters, `paramSource`,
  `query()` rows, `query(Class)`, `query(RowMapper)`, `list`, `set`,
  `single`, `optional`, `stream`, `update` with and without keys.
- Row mappers: `SingleColumnRowMapper`, `ColumnMapRowMapper`
  (`LinkedCaseInsensitiveMap`), `SimplePropertyRowMapper`.
- `GeneratedKeyHolder`, `SqlParameterValue`.
- Exception translation as a `JdbcTemplate` with no
  `sql-error-codes.xml` does it (subclass translator, then SQL state):
  the `DataAccessException` hierarchy (`../tx/dao`) with Spring's
  messages, `BadSqlGrammarException`, `UncategorizedSQLException`,
  `CannotGetJdbcConnectionException`,
  `IncorrectResultSetColumnCountException`.
- `java.sql`: `Connection`, `Statement`, `PreparedStatement` (setters by
  type, `setObject` with and without a SQL type, `setNull`),
  `ResultSet` (getters by index and label, `wasNull`, `findColumn`,
  `getObject(Class)`, metadata), `Timestamp`, `Date`, `Time`,
  `SQLException` and the subclasses the driver and pool throw,
  `PGobject`.
- The data-source transaction manager for `rt/tx`
  (`jdbc.NewTransactionManager`): connection binding to the logical
  thread, so template calls inside a transaction use its connection and
  calls outside use a pooled one in auto-commit; read-only, isolation,
  timeout deadline, savepoints; commit and rollback failures translated
  as `JdbcTransactionManager` does.

## What fails loudly, and what is not there

Refused at startup, naming the key or property:

- any `spring.datasource.*` key not listed above (`jndi-name`,
  `hikari.catalog`, metrics, JMX and so on), a pool type other than
  HikariCP, a driver other than `org.postgresql.Driver`, an embedded
  database (no URL);
- URL properties that change what is sent: `reWriteBatchedInserts=true`,
  `preferQueryMode` other than `extended`, `autosave`, `readOnlyMode`,
  `defaultRowFetchSize`, `socketTimeout`, several hosts, and any
  property not known;
- `spring.jdbc.template.*` other than `fetch-size`, `max-rows` and
  `query-timeout` (which are honoured, fixture `jdbc/r3-config-keys`),
  except at their defaults.

Refused at the call, with `UnsupportedOperationException` naming the
feature: JDBC escape syntax (`{fn ...}`, `{d ...}`, `{call ...}`); a
bean class with no registered descriptors; a JDK value class with no
registered constructor (`OffsetDateTime`, `UUID`, `java.util.Date` on
read: rt/java does not have them yet); `getObject` on composite and
domain columns, on `xml` columns (pgjdbc returns a `java.sql.SQLXML`) and
the result set of a `refcursor` column (pgjdbc's `FETCH ALL` is sent,
and a cursor that does not exist fails as in pgjdbc); any read of a
geometric column; `Array.getArray`; binding a `PGobject` of an unlisted
type; hexadecimal text to a number; a property conversion Spring's conversion service would
make and this pack does not know.

Not modelled (an operation that uses one stays on Java):
`SimpleJdbcCall` and stored procedures, `queryForRowSet`,
`DataClassRowMapper`, the `SqlUpdate`/`MappingSqlQuery`
object API, LOB handlers, custom `SQLExceptionTranslator`s,
`sql-error-codes.xml`, `ArgumentPreparedStatementSetter` (reitti's
two call sites pass an `Object[]` to `query`; `query(String, Object[],
RowMapper)` is the modelled form), and PostGIS or JTS geometry values
(reitti binds WKT text and reads `ST_AsText`; see DECISIONS D17).
`SimpleJdbcInsert`,
`BeanPropertyRowMapper` and `OneToManyResultSetExtractor` are modelled.

Accepted with no effect, refused by name, and why: see
`testdata/config/audit.yaml`. Among the refusals the review asked
about: `hikari.initialization-fail-timeout` above 1 (HikariCP would
retry the first connection for that long; 1, 0 and negative values are
implemented), `gssEncMode=prefer` or `require` (pgjdbc would send a
GSSENCRequest first), `assumeMinServerVersion` that is not a version,
and a pgjdbc property spelled other than pgjdbc spells it, such as the
lower-cased `preparethreshold` an environment variable produces for
`data-source-properties` (pgjdbc would ignore it).

Known differences from the Java stack, by design:

- **No named server-side prepared statements.** The pack sends every
  statement unnamed with a Parse; it asks for the result formats pgjdbc
  would. The server log does not show the difference.
- **A statement that overruns the transaction deadline is cancelled**
  as in Java: the time left becomes the statement's query timeout
  (Spring's `DataSourceUtils.applyTimeout`), and the driver cancels it
  with SQL state 57014 (`tx/timeout-cancels-statement`; the third
  review's `tx/audit-deadline` also matched).
- `JdbcClient...stream()` and `queryForStream` hold the connection,
  statement and result set until the stream is closed, as Spring does
  (DECISIONS D26).
- Geometric column types (`point`, `box`, ...) are refused by name
  when read (DECISIONS D19).

## Evidence

Kinds of evidence, as [AGENTS.md](../../AGENTS.md) asks.

**Measured against real Spring** (fixtures, replayed by
`go test ./rt/jdbc/... ./rt/tx/...`): everything exercised by the
scenarios below, compared value for value: results and their Java
classes, exception classes, messages and causes, the server's statement
log per connection (statement text, bind values as the server prints
them, simple or extended protocol, errors), the final contents of every
table, and what a second connection saw at named moments.

JDBC scenarios: 175 `jdbc/` fixtures on each Boot line
(`testdata/fixtures/boot-3.5/`, `boot-4.2/`; `RECORDED.txt` in each
names the library versions and every scenario recorded alone, and
`REFUSED.txt` lists the steps refused by name). The transaction
scenarios (62, and the same 62 again with JpaTransactionManager plus
four of its own) are described in [../tx/README.md](../tx/README.md).
The counts are under "What the acceptance claim rests on" below.

Among them are matrices: `jdbc/r3-binary-matrix-*` (71 column types,
including those pgjdbc's `getObject` treats specially, every getter,
on the first and sixth execution of the statement, at extreme values;
DECISIONS D19, D30), and every `ResultSet` getter on every column
type, `getObject(column, Class)` for 19 classes on every column type,
and `queryForObject(sql, Class)` for the same.

`TestConditionsAgainstWitness` holds the three condition functions to
the outcomes `jago witness` recorded from a real Boot start.

**Sourced** (ported from source, not decided by a fixture): the
timing of the pool's housekeeper, connection lifetimes and keepalive
checks beyond what `jdbc/r4-pool-lifetimes` observes; a successful
`connectTimeout` or `loginTimeout` deadline (the fixture connects
within them); `OffsetTime`; BC dates and infinity.

The parameter types are evidenced through the server
(`pg_typeof(?)` in `jdbc/bind-types` and `jdbc/bind-sql-types`), not
from the wire.

**What the comparison sets aside.** Driver housekeeping is recorded
but not compared: `SET application_name` and `SET extra_float_digits`
at connection time, the empty validation query HikariCP's checks send,
and catalogue lookups (whose text carries object ids). Three texts that
differ between two runs of the same Java are masked on both sides: the
milliseconds in the pool's timeout message, the deadline in
`TransactionTimedOutException`, and the identity hash of a `byte[]`;
two more, the short prefix of a `byte[]` parse error and the process
and transaction ids in a deadlock message. The parameter passed to
`pg_terminate_backend` or `pg_cancel_backend` (a backend process id) is
masked, and no other. The concrete class of a list or set is not
compared; the class of a map is. `TestDiffNoticesDifferences` is the
comparison's negative control.

## Limits of the evidence

What the fixtures cannot decide, named so that it is not mistaken for
a match:

- **Housekeeping classification.** An application query whose text is
  exactly one of the housekeeping forms above is set aside with them:
  a wrong value from such a query would pass.
- **Victim PIDs.** A wrong process id passed to `pg_terminate_backend`
  passes the comparison; what the transcript shows of the connection
  afterwards is the only check.
- **`select current_catalog`.** The pack's comparison sets this text
  aside with the other housekeeping, on both sides, including the ask
  a connection makes the first time something needs the catalog.
  `txjpa/jpa-provider-start` records which connections have it cached
  after the provider's start, and that note is compared. The oracle
  classifies the statement as a read and compares it.
- **Pool timing.** The pool's housekeeper, connection lifetimes and
  keepalive checks follow HikariCP's schedule and its random variances,
  drawn independently: a Go and a Java pool do not retire or check a
  given connection at the same instant, and when the background adder
  and a borrower race, which of them opens a session first can differ.
  `jdbc/r4-pool-lifetimes` observes the outcomes (session counts after
  the fill, session state lost after `idle-timeout` and `max-lifetime`,
  a dead idle connection removed by keepalive) and not the instants. A
  test run long enough to pass a pool's `max-lifetime` (22.5 to 30
  minutes by default) retires connections in the middle of the run, as
  Java would.
- **`r3-batch-returning-no-keys` on Boot 4.2.** Its prepared
  multi-statement batch step is recorded on 3.5 only: on 42.7.14 pgjdbc
  throws a ClassCastException part-way through sending the batch, which
  the pack refuses by name before sending anything. That branch has no
  measured comparison.
- **Collections.** The class of a list or set, a statement's next
  exceptions beyond those a step records, cause chains past six links,
  and stack traces are not compared.

## What the acceptance claim rests on

Counted separately, per Boot line (3.5 and 4.2 are the same):

- **Fixtures.** 303 recorded fixtures per line: 175 `jdbc/`
  (`testdata/fixtures/boot-<line>/`), 62 `tx/` and 66 `txjpa/`
  (`../tx/testdata/fixtures*/`). The getter matrix is 71 of the
  `jdbc/` fixtures, 22,540 steps.
- **Matching values and named refusals.** Every fixture replays with no
  difference except the steps listed in `REFUSED.txt`, where the pack
  refused by name instead of matching: 149 steps per line,
  all `jdbc/`: 140 reads of `point` and `box` columns and 8 `getObject`
  calls on `xml` columns in the matrix, and the lower-cased driver
  property in `jdbc/r3-config-keys`. A refusal proves only that the
  pack stopped by name; it is not a matching value.
- **Provenance.** Each fixture directory's `RECORDED.txt` names the
  library versions, the command of the full recording, and every
  scenario recorded alone afterwards with its command.
- **Test events.** 318 passing named test events per line in
  `go test -v ./rt/jdbc/... ./rt/tx/...` (fixture subtests, their
  parent tests, and the unit and audit tests), none failing. These count
  Go test functions and subtests, not fixtures.
- **Not covered.** The limits above; operations that stay on Java
  (not modelled); refusals.

## How the fixtures are recorded

`testdata/recorder` is a Spring Boot application (Gradle) holding one
Java method per scenario. Its driver (`testdata/recorder/driver`, Go)
starts a PostgreSQL in Docker with statement logging, and for each
scenario: restores `testdata/seed.sql`, asks the application to run the
scenario, then reads, over a connection of its own, the server's log
since the scenario began and the contents of every table. The
application writes only what Spring returned or threw.

The Go tests do the same around the same scenario written against the
packs (`*_scenarios_test.go`), with the same harness, and compare.
Every fixture must have a Go scenario and every Go scenario a fixture.

The statement log is the server's own (`log_statement=all`, JSON
format, read with `pg_read_binary_file`): one recorder for both sides,
outside both implementations. Connections are numbered in order of
first appearance in a scenario.

### Re-recording

Needs Docker, a JDK 21, Gradle and Go. Nothing is written or edited by
hand.

```sh
# every scenario, for the Boot version in testdata/recorder/gradle.properties
cv -d -label jdbc-record jdbc-record      # then: cv -wait <id>
# or directly
GOWORK=off go run ./rt/jdbc/testdata/recorder/driver

# some scenarios
GOWORK=off go run ./rt/jdbc/testdata/recorder/driver jdbc/errors tx/nested-rollback

# another Spring Boot version: fixtures land in fixtures/boot-<major.minor>/
GOWORK=off go run ./rt/jdbc/testdata/recorder/driver -boot 3.4.13
JAGO_JDBC_BOOT_LINE=3.4 GOWORK=off go test ./rt/jdbc/... ./rt/tx/...
```

The recorder is built under `$(scratch-root)/jago-jdbc-build`. Each
fixture directory has a `RECORDED.txt` with the command and the library
versions. The condition outcomes were recorded with:

```sh
bin/jago witness -work DIR -o facts.json <recorder.jar> \
    --spring.datasource.url=jdbc:postgresql://HOST:PORT/jago \
    --spring.datasource.username=jago --spring.datasource.password=jago-secret \
    --spring.datasource.hikari.maximum-pool-size=4
```

and `testdata/conditions/boot-3.5.json` is the `conditions` of that
output filtered to the JDBC, data source, SQL initialisation and
transaction auto-configurations.

### Adding a scenario

Add a method to one of the `*Scenarios.java` files and its twin, of the
same name, to a `*_scenarios_test.go` file (`jdbc/...` here, `tx/...` in
rt/tx); re-record; run the tests. To inspect a mismatch,
`JAGO_JDBC_DUMP=DIR` writes what the Go side did in the fixture's form
and `JAGO_JDBC_ONLY=name` runs one scenario.

The tests fail without Docker. `JAGO_SKIP_DOCKER_TESTS=1` skips them.

## For the generator

**Wiring.** From the configuration environment `env` (anything with
`Get(key string) (string, bool)`; rt/config's `*Environment` also gives
relaxed binding):

```go
ds, err := jdbc.NewDataSource(env)                 // HikariDataSource; close with ds.Close()
jt, err := jdbc.NewTemplateFromEnv(ds, env)        // JdbcTemplate
named := jdbc.NewNamedTemplate(jt)                 // NamedParameterJdbcTemplate
client := jdbc.NewClientNamed(named)               // JdbcClient
tm, err := jdbc.NewTransactionManager(ds, env)     // the transaction manager, *tx.Manager
tt := tx.NewTemplate(tm)                           // TransactionTemplate
```

These are the `beans` of `packs/models/spring-jdbc.yaml` and
`spring-tx.yaml`, keyed by the type Boot's auto-configuration declares.
`NewDataSource` opens nothing (HikariCP starts on first use) and fails
on configuration it does not implement. `NewTransactionManager` reads
`spring.transaction.default-timeout`,
`spring.transaction.rollback-on-commit-failure` and
`spring.dao.exceptiontranslation.enabled`.

**Conditions.** `jdbc.PooledDataSourceCondition`,
`jdbc.EmbeddedDatabaseCondition` and
`jdbc.SqlInitializationModeCondition` implement the condition classes
of those names (Boot 3 and Boot 4 packages both listed in the model
file). Their class-path half assumes HikariCP and the PostgreSQL driver
are present and no embedded database is.

**Time zone.** Set `jdbc.DefaultZone` to the JVM's default zone before
building the data source if it is not the process's local zone.

**The thread.** Every template operation takes `th *java.Thread` first
(`thread: true` in the model). So does every callback interface: a
lambda for `RowMapper`, `ResultSetExtractor`, `RowCallbackHandler`,
`PreparedStatementSetter`, `PreparedStatementCreator`,
`PreparedStatementCallback`, `StatementCallback`, `ConnectionCallback`
or `ParameterizedPreparedStatementSetter` is a Go func whose first
parameter is the thread. A class implementing
`BatchPreparedStatementSetter` has `SetValues(th, ps, i)` and
`GetBatchSize()`.

**Beans.** Translated classes have no reflection, so a class used with
`BeanPropertySqlParameterSource`, `JdbcClient.paramSource(Object)`,
`JdbcClient.query(Class)` or `SimplePropertyRowMapper` needs
descriptors, registered once at start:

```go
jdbc.RegisterBean(&jdbc.BeanInfo{
    Class: accountClass,                         // *java.Class of the application class
    New:   func() any { return New_Account() },  // the no-argument constructor, if any
    // For a record or a class mapped through its constructor:
    // Construct: func(args []any) any { ... }, Parameters: []jdbc.BeanProperty{...},
    Properties: []jdbc.BeanProperty{
        {Name: "id", Type: java.JDKClass("java.lang.Integer"),
            Get: func(b any) any { ... },       // boxed, nil for null
            Set: func(b any, v any) { ... }},
    },
})
```

`Type` is the declared Java type of the property (Spring binds a bean
property as the SQL type of its declared type). `query(Class)` and
`SimplePropertyRowMapper` are marked `dynamic: [0]`: the class must be a
constant so its descriptors can be generated.

**JDK value types.** Values of `LocalDate`, `LocalTime`,
`LocalDateTime` and `Instant` are built with rt/java's own types.
`OffsetDateTime`, `UUID` and `java.util.Date` have no rt/java type yet;
when they do, register a constructor
(`jdbc.RegisterValueType("java.util.UUID", parse)`). Binding a value of
any of these classes needs only its class name and `toString`.
`java.sql.Timestamp`, `Date` and `Time` are `*jdbc.Timestamp`,
`*jdbc.Date` and `*jdbc.Time`.

**Transactional proxies** are described in
[../tx/README.md](../tx/README.md).
