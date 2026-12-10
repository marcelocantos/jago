# rt/jdbc

The JDBC runtime pack: what a Spring service's JDBC stack does against
PostgreSQL, reproduced in Go at Spring's own level of abstraction.
Translated application code keeps calling `JdbcTemplate`,
`NamedParameterJdbcTemplate` and `JdbcClient`; those calls land here
(`packs/models/spring-jdbc.yaml` says how). Its sibling
[../tx](../tx/README.md) holds the transaction abstraction.

The pack is held to fixtures recorded from real Spring Boot, HikariCP
and pgjdbc. PostgreSQL only.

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
- Pool: `maximum-pool-size`, `connection-timeout`, `validation-timeout`,
  `pool-name`, `auto-commit`, `read-only`, `transaction-isolation`,
  `connection-init-sql`, `schema`, `data-source-properties.*`.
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
- `spring.jdbc.template.*` (fetch size, row limit, query timeout).

Refused at the call, with `UnsupportedOperationException` naming the
feature: JDBC escape syntax (`{fn ...}`, `{d ...}`, `{call ...}`); a
bean class with no registered descriptors; a JDK value class with no
registered constructor (`OffsetDateTime`, `UUID`, `java.util.Date` on
read: rt/java does not have them yet); `getObject` on `money`,
`interval`, composite and domain columns; `Array.getArray`; binding a
`PGobject` of an unlisted type; `Statement.setMaxRows`; hexadecimal text
to a number; a property conversion Spring's conversion service would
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
- **A running statement is not cancelled at the transaction deadline.**
  The deadline is checked before each statement, as Spring does, and
  raises `TransactionTimedOutException`; pgjdbc would also cancel a
  statement that overruns it.
- **The pool opens connections on demand** and does not retire idle
  ones. HikariCP fills to its minimum in the background.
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

JDBC scenarios: 151 `jdbc/` fixtures on each Boot line
(`testdata/fixtures/boot-3.5/`, `boot-4.2/`; `RECORDED.txt` in each
names the library versions, and `REFUSED.txt` lists the steps refused
by name, all of them reads of geometric columns in
`jdbc/r3-binary-matrix-*` and the lower-cased driver property in
`jdbc/r3-config-keys`). The transaction scenarios (62, and the same 62
again with JpaTransactionManager plus two of its own) are described in
[../tx/README.md](../tx/README.md).

Among them are matrices: `jdbc/r3-binary-matrix-*` (every supported
column type, every getter, before and after the statement turns
binary, at extreme values, DECISIONS D19), and every `ResultSet` getter on every column
type, `getObject(column, Class)` for 19 classes on every column type,
and `queryForObject(sql, Class)` for the same.

`TestConditionsAgainstWitness` holds the three condition functions to
the outcomes `jago witness` recorded from a real Boot start.

**Sourced** (ported from the source of Spring Framework 6.2.19, HikariCP
6.3.3 and pgjdbc 42.7.11, not exercised by a fixture): pool settings
`auto-commit=false`, `read-only`, `transaction-isolation`,
`connection-init-sql`, `schema`; the message of a pool that cannot make
its first connection; `stringtype=unspecified`;
`spring.transaction.default-timeout` and
`rollback-on-commit-failure`; `spring.dao.exceptiontranslation.enabled`;
batches of more than 256 entries; `OffsetTime`; BC dates and infinity.

The parameter types are evidenced through the server
(`pg_typeof(?)` in `jdbc/bind-types` and `jdbc/bind-sql-types`), not
from the wire.

**What the comparison sets aside.** Driver housekeeping is recorded
but not compared: `SET application_name` and `SET extra_float_digits`
at connection time, HikariCP's empty validation query, and catalogue
lookups (whose text carries object ids). Three texts that differ
between two runs of the same Java are masked on both sides: the
milliseconds in the pool's timeout message, the deadline in
`TransactionTimedOutException`, and the identity hash of a `byte[]`.
The concrete class of a list or set is not compared; the class of a map
is. `TestDiffNoticesDifferences` is the comparison's negative control.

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
