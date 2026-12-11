# Judgement calls: rt/jdbc and rt/tx

Calls made by the maker of these packs (Claude Fable 5.2, 10 December
2026; D19 onwards, the round-3 rework, Claude Opus 5.5) without
consulting anyone, for review. Each entry: the question,
the choice, the alternatives, why, and what it costs to reverse.

## D1. Driver: pgx's wire layer, not a database driver

**Question.** What speaks PostgreSQL's protocol?

**Choice.** `github.com/jackc/pgx/v5`, using only `pgconn` for the
connection and `pgproto3` for messages. Statements are sent by hand
(Parse, Bind, Describe, Execute, one Sync per JDBC execution).

**Alternatives.** `database/sql` with a pgx or lib/pq driver; pgx's
high-level `Conn` or `pgxpool`.

**Why.** The oracle compares what reaches the server. pgjdbc's choices
(lazy `BEGIN` as a simple query, declared parameter types, one Sync per
execution so a multi-statement text is atomic in auto-commit, batches
before a Sync) cannot be reproduced through an API that makes its own.
The module was already in `go.mod`.

**Reversal cost.** Contained in `internal/pgwire`.

## D2. The statement transcript is the server's own log

**Question.** Fixtures must carry "the server-side statement transcript
per connection", recorded outside both implementations.

**Choice.** PostgreSQL runs with `log_statement=all` in JSON format; the
harness reads the log through a connection of its own
(`pg_read_binary_file`) between two marker statements. Parameter values
are compared as the server prints them. Parameter *types*, which the
log does not show, are evidenced by scenarios that ask the server
(`pg_typeof(?)`).

**Alternatives.** A wire proxy of my own (I would be the author of the
recorder that judges me, and the oracle already has one I may not
import); `docker logs` (flush timing, text parsing).

**Why.** The server is the one party that is neither Spring nor the
packs, and the log needs no code of mine to produce.

**What it cannot see.** Message grouping, statement names, binary
versus text values. The oracle's proxy sees those.

**Reversal cost.** Low: the harness is one package.

## D3. Unnamed text on the wire; getters follow a binary result

*Superseded by D19: results now travel in binary form when pgjdbc's
would.*

**Question.** pgjdbc names a statement after `prepareThreshold`
executions (default 5) and from the next execution asks for binary
results. Several getters then disagree with the text form.

**Choice.** Every statement is still sent unnamed, with text parameters
and text results. Per connection the pack counts executions as pgjdbc's
statement cache does (`prepareThreshold`,
`preparedStatementCacheQueries`, least recently used out). Once pgjdbc
would have received binary, `Result.Binary` is set and the getters
reformat the server's text the way those binary getters do
(`rt/jdbc/binary.go`). `binaryTransfer=false` or `prepareThreshold=0`
leaves the count at zero.

**Why.** The server log cannot tell binary from text (D2). What a
service observes is the getter value. `jdbc/number-edges` and
`jdbc/time-edges` repeat one statement past the threshold and pin it.
Naming the statement would change the log and is not something the
service asks for.

**Earlier choice.** The first cut always formatted text and treated the
float-notation difference as unmeasured. `number-edges` shows it.

**Reversal cost.** The counter and the reformatting are additive.

## D4. Callbacks take the logical thread

**Question.** `RowMapper`, `TransactionCallback` and the other callback
interfaces are called by the packs. Do their Go funcs take `th`?

**Choice.** Yes, all of them, first parameter (`thread: true` on the
interface's method in the model).

**Alternatives.** No `th`, lambdas capturing the enclosing one. That
breaks for a callback that is a method reference or a class instance
defined where no `th` is in scope.

**Why.** A callback body may call a template (joining the same
transaction); the translator already gives a lambda the thread when the
functional interface's method is marked.

**Reversal cost.** Mechanical: the func types and the model entries.

## D5. Bean access through registered descriptors

**Question.** `BeanPropertySqlParameterSource`, `paramSource(Object)`
and class-based row mapping read and write bean properties by
reflection. Translated classes live in another Go package with
unexported members.

**Choice.** `jdbc.RegisterBean(&jdbc.BeanInfo{...})`: the generator
supplies, per class, its properties with declared Java types and
getter/setter funcs, and its constructor. An unregistered class fails
at the call, naming it.

**Alternatives.** Go reflection on exported members (the encoding does
not export them); an interface every bean implements.

**Reversal cost.** Low for the pack; the generator has to emit the
descriptors either way.

## D6. JDK value types the runtime lacks go through a registry

**Question.** The packs return `LocalDate`, `OffsetDateTime`, `UUID` and
so on. rt/java was being written while these packs were, and still has
no `OffsetDateTime`, `UUID` or `java.util.Date`.

**Choice.** To *bind* such a value the packs use only its class name
and `toString`. To *build* one they call a constructor registered by
class name (`jdbc.RegisterValueType`), taking the class's ISO text.
rt/jdbc registers rt/java's `LocalDate`, `LocalTime`, `LocalDateTime`
and `Instant`; the tests register stand-ins for the three missing
classes. `java.sql.Timestamp`, `Date` and `Time` are defined here, as
JDBC's own types. Nothing was added to rt/java.

**Reversal cost.** Low: a registration per class once rt/java has it.

## D7. One Go type for every transaction manager; attribute zero values

**Choice.** `PlatformTransactionManager`, `DataSourceTransactionManager`
and `JdbcTransactionManager` are all `*tx.Manager`; the difference
(translated commit failures) is in the resource manager.
`tx.Attributes` is a plain struct whose zero value is Spring's default,
so a generated literal names only what the annotation set. The price:
a declared `timeout = 0` cannot be expressed and must be refused by the
generator.

**Alternatives.** A constructor with explicit defaults (`-1` for
isolation and timeout): every generated literal would have to repeat
them.

**Reversal cost.** Low.

## D8. Package boundaries

**Choice.** `rt/tx` holds the transaction abstraction and
`NestedRuntimeException`; `rt/tx/dao` the data access exceptions (they
ship in spring-tx); `rt/jdbc` imports both and holds the data-source
transaction manager, as spring-jdbc does. `rt/jdbc/jdbctest` is an
ordinary package, not `internal`, because rt/tx's tests use it too;
`jdbctest/harness` imports neither pack, so recording does not depend
on the packs compiling.

**Reversal cost.** Low.

## D9. Scenarios are written twice, by hand

**Question.** How do the Java recorder and the Go tests run "the same
scenario"?

**Choice.** Each scenario is a Java method and a Go function of the
same name, written by hand against each API. A test fails if a fixture
has no Go scenario or the reverse.

**Alternatives.** A scenario language interpreted on both sides. It
would test the interpreter's API coverage, not calls shaped the way
translated code makes them, and a reviewer could not add a scenario in
plain Java.

**Risk.** The two can differ by mistake. The comparison would then
fail, not pass, unless the mistake cancels a defect.

## D10. What the comparison sets aside

**Choice.** Not compared: driver housekeeping statements (session
setup, HikariCP's validation query, catalogue lookups), the concrete
class of a list or set. Masked on both sides: the milliseconds in the
pool's timeout message, the deadline in `TransactionTimedOutException`,
a `byte[]` identity hash, the process and transaction numbers in a
deadlock detail, and the backend pid bound to `pg_terminate_backend`
or `pg_cancel_backend`. Everything else is compared exactly. The
exclusions are patterns in `jdbctest/harness`, listed in the README.

**Why.** Two recordings of the same Java differ in exactly these (shown
by re-recording: only uncompared fields changed).

**Risk.** A pattern that is too wide hides a defect. They are narrow
and anchored.

## D11. The recording time zone

**Choice.** The recorder JVM runs with
`-Duser.timezone=America/New_York`, a zone with daylight saving that is
not UTC, and the tests set `jdbc.DefaultZone` to it. pgjdbc sends the
JVM's zone as the session `TimeZone` and interprets `java.sql` values
in it, so a wrong zone shows up in bind values and results.

## D12. Pool behaviour that is not reproduced

*Superseded: the hand-out order by D20 (HikariCP's ConcurrentBag), the
filling and retiring of connections by D31.*

**Choice.** Connections are opened on demand and never retired when
idle. A thread is handed back a connection it returned while nobody
was waiting, which is HikariCP's thread-local bag; otherwise the most
recently returned idle connection is handed out. `minimum-idle`,
`idle-timeout`, `max-lifetime` and `keepalive-time` are accepted with
no effect: there is still no background fill and no idle retirement.

**Why.** `jdbc/review-real-exceptions` continues the main thread on the
connection it last returned, after another thread has returned a
different connection. A global stack hands out that other connection,
so the later `statement_timeout` and `pg_terminate_backend` steps run
on the wrong session. Single-threaded scenarios never notice.

## D13. `application_name` in the startup packet

pgjdbc sets it with `SET application_name` right after connecting
(unless `assumeMinServerVersion` is given); the pack sends it as a
startup parameter. The session ends up the same; the `SET` is
housekeeping the comparison sets aside.

## D14. Conversions outside the recorded matrix

**Choice.** Column-to-class conversion follows Spring's algorithm
(`JdbcUtils.getResultSetValue`, `SingleColumnRowMapper`,
`NumberUtils`), with a small stand-in for the conversion service
covering the conversions the recorded matrix shows. A pair outside it
raises the `IllegalArgumentException` Spring raises when it cannot
convert (so a `TypeMismatchDataAccessException`), which is wrong where
Spring's `DefaultConversionService` could convert (for example a
`String` column asked for as `java.sql.Timestamp`). For property
mapping (`SimplePropertyRowMapper`) an unknown conversion is refused
with `UnsupportedOperationException` instead.

**Reversal cost.** Additive: extend the table, with a fixture.

## D15. Condition classes assume the pack's class path

`PooledDataSourceCondition` and `EmbeddedDatabaseCondition` test the
class path for a pool and an embedded database. The Go versions assume
HikariCP present and no embedded database, which is what the pack is.
Held to one witness recording (URL set). A service that relies on an
embedded database is outside the pack and stays on Java.

## D16. Things recorded but not chased

The `ResultSet` getter matrix reproduces pgjdbc faithfully, including
its unchecked failures (`getDate` on a non-date raises
`ArrayIndexOutOfBoundsException` from pgjdbc's parser). These were
ported from pgjdbc's source rather than replaced with a tidier error,
because the fixture is the specification.

## D17. PostGIS stays text

**Question.** reitti (`c34a699`, the pilot) stores points in PostGIS
`geometry` columns. Does the pack speak a geometry type?

**Choice.** No. reitti binds WKT text (`CAST(? AS geometry)`,
`Geometry.toString()`) and reads `ST_AsText(...)`. A Java value whose
class is `org.locationtech.jts.geom.*` or `org.postgresql.geometric.*`
is refused by `cannotInfer`, which names the class. A `PGobject` whose
type is `geometry` or `geography` is refused by name in `setPGobject`.
The pack's PostgreSQL has no PostGIS extension.

**Reversal cost.** Additive, and it wants a PostGIS server in the
fixtures.

## D18. One ISO-year parser change in rt/java

**Question.** `LocalDate` years outside 0000–9999 use
`SignStyle.EXCEEDS_PAD`: `+12345`, `-0043`. The pack's tests construct
those values through `rt/java`.

**Choice.** `parseISODate` accepts a leading `+` of 5 to 9 digits and a
leading `-` of 4 to 9 digits, and an unsigned year of exactly 4. This
is the one edit outside `rt/jdbc` and `rt/tx`. `jdbc/time-edges` pins
the values the parser has to build.

**Reversal cost.** The dates in that fixture stop being constructible.

## D19. Binary results, ported from pgjdbc's binary getters

**Question.** Round 2 found getters that disagree with real Spring once
a statement passes `prepareThreshold`: D3 reformatted the server's text
to imitate binary results and missed cases. Port pgjdbc's binary
decoding, or refuse every getter whose binary and text results differ?

**Choice.** Port. `internal/pgwire/querycache.go` keeps pgjdbc's
statement cache state per connection (LruCache of CachedQuery,
SimpleQuery's prepared types and described fields, the execution
count, PgPreparedStatement.executeBatch's jump to the threshold), and
from the execution pgjdbc would ask for binary results the pack asks
the server for the same result format codes. `binary.go` decodes them
as pgjdbc 42.7.11 and 42.7.14 do (ByteConverter, TimestampUtils'
binary paths, the numeric scale each version applies, ArrayEncoding's
text of an array, the `[B@` text of a byte array). Geometric types
(`point`, `lseg`, `path`, `box`, `polygon`, `line`, `circle`) are
refused by name in every mode. The statement is still sent unnamed
with a Parse each time: the server log cannot tell, and nothing a
service observes depends on it.

**Evidence.** `jdbc/r3-binary-matrix`: every supported type × every
getter × before and after the threshold, at extreme values, recorded on
both lines (rt/jdbc/testdata/recorder/.../BinaryMatrix.java and
`binary-matrix.json`), with the refused cells listed in REFUSED.txt.

**Reversal cost.** Contained in `binary.go` and `querycache.go`.

## D20. Pool hand-out order is HikariCP's ConcurrentBag

**Question.** Round 2 showed connections handed out in an order HikariCP
does not use, visible as which session a statement runs on (session
settings, temporary tables, advisory locks).

**Choice.** `internal/pgwire/pool.go` ports
`com.zaxxer.hikari.util.ConcurrentBag` (HikariCP 6.3.3 and 7.1.0, the
same algorithm): borrow scans the calling thread's list newest first,
removing what it scans, then the shared list in creation order, then
waits; a waiter is handed a returned connection directly; requite puts
a returned connection on the returning thread's list (at most 16); a
connection marked evicted is closed when returned; an idle connection
older than HikariCP's alive-bypass window (500 ms) is validated before
it is handed out. Fixtures `jdbc/r3-pool-*` (two threads, three
threads, many threads, waiters, eviction and replacement,
maximum-pool-size 1).

**Not reproduced** (unchanged from D12): background fill to
`minimum-idle`, idle retirement and `max-lifetime`.

**Reversal cost.** Contained in `pool.go`.

## D21. Every scenario starts from the same pool state

**Question.** Hand-out order depends on which thread returned which
connection in earlier scenarios, so a fixture recorded after one
scenario does not replay after another.

**Choice.** Before its log window opens, every scenario, on both sides,
borrows every idle connection, resets the session state the scenarios
change (`RESET jago.tag`, `RESET work_mem`, `DISCARD TEMP`,
`pg_advisory_unlock_all()`), and returns them on the scenario's thread
in the order the server started them. This is harness, not product:
it is outside the transcript and the steps.

**Reversal cost.** Re-record.

## D22. Refusals are a committed ledger

**Question.** A scenario step that the packs refuse by name
(`UnsupportedOperationException` beginning `rt/jdbc:` or `rt/tx:`)
cannot match Spring's value. Accept such steps silently, or list them?

**Choice.** Each fixture directory has `REFUSED.txt`, one line per
refused step with the refusal's text. Replay accepts a refusal only if
it is listed, and fails on a listed line that no longer occurs.
`JAGO_JDBC_WRITE_REFUSALS=1` rewrites the ledger, so a change in what
is refused is a reviewed diff.

## D23. `List.of` classes are masked in the comparison

*Retired.* `rt/java` now reports `ImmutableCollections$List12` and
`$ListN` as the JDK does, and the third review found that removing the
mask changed no comparison. The two patterns are gone from
`harness/fixture.go`.

## D24. JpaTransactionManager, for JDBC work only

**Question.** A service with spring-boot-starter-data-jpa and an entity
gets JpaTransactionManager, not DataSourceTransactionManager. How much
of it does the pack reproduce?

**Choice.** The path its JDBC work takes, ported from spring-orm
(JpaTransactionManager, HibernateJpaDialect) and Hibernate ORM 6.6
(LogicalConnectionManagedImpl, AbstractLogicalConnectionImplementor,
JdbcResourceLocalTransactionCoordinatorImpl, SessionImpl.close), as a
second resource manager in `rt/jdbc/jpa.go` behind rt/tx's propagation
algorithm (one new switch there:
`ManagerArgs.CommitOnGlobalRollbackOnly`). Recorded on both lines by
the JPA recorder (`rt/tx/testdata/jpa-recorder`), which runs every
`tx/` scenario again as `txjpa/` with Hibernate on the class path and
an `Account` entity. Where the behaviour differs from
DataSourceTransactionManager is listed in `jpa.go` and
`rt/tx/README.md`.

A beforeCommit callback that throws a TransactionException leaves the
Hibernate session's transaction active; Hibernate then defers closing
the session, and the connection stays checked out with its transaction
(and locks) open for the life of the process. The pack does the same,
because that is what the service does; it is recorded
(`txjpa/review-sync-writes-after-commit-and-completion`, run last on
both sides for that reason, `Suite.RunLast`).

**Refused by name.** `spring.jpa.open-in-view` other than `false`
(Boot's default for a web application binds an EntityManager, and its
connection, to each request); `spring.jpa.hibernate.ddl-auto` other
than `none`; `generate-ddl` or `defer-datasource-initialization`
true; any other `spring.jpa.*` key. EntityManager use,
`@PersistenceContext`, JPA repositories, entity listeners and the
second-level cache have no model, so the generator refuses them.

**Reversal cost.** Contained in `jpa.go`; removing it leaves JPA
services refused.

## D25. `Optional` bean properties carry their element type

**Question.** `BeanPropertyRowMapper` and `DataClassRowMapper` convert a
column to an `Optional<T>` property through Spring's
ObjectToOptionalConverter, which needs `T`.

**Choice.** `BeanProperty.Element` names `T` (a new field: existing
registrations still compile). A registration without it is refused by
name when the property is `Optional`, never guessed.

## D26. A JdbcClient stream holds its connection until it is closed

**Question.** `JdbcClient...stream()` is lazy in Spring: the connection,
statement and result set stay open until the stream is closed.

**Choice.** The same (`template.go`, `queryForStream`): closing twice is
harmless, an SQLException while the stream is consumed is
InvalidResultSetAccessException, and a stream never closed keeps its
connection (in a transaction, until the transaction ends).

## D27. `Connection.close()` takes the thread

**Question.** HikariCP puts a returned connection on the list of the
thread that returns it, not the one that borrowed it (D20).

**Choice.** The model maps `java/sql/Connection.close()V` to
`CloseOn(thread)`; `Close()` (no thread) keeps the borrower's list.

## D28. Configuration: honoured with a fixture, harmless with a reason, or refused

**Question.** Round 2 asked for a default-deny audit of every
configuration property the packs could meet. What counts as honoured,
and what happens to a property that is implemented but not measured?

**Choice.** `testdata/config/audit.yaml` classifies every property
Spring Boot binds under the packs' prefixes, every HikariConfig
property and every pgjdbc property, for both Boot lines, from lists
extracted from the libraries (`testdata/config/extract`), and
`TestConfigurationAudit` holds code and classification together. A
property is honoured only with a fixture that shows its effect; one
implemented from the source but never measured is refused, except at
its default. That turned these into refusals: `sslrootcert`,
`sslcert`, `sslkey`, `sslmode=verify-ca|verify-full`, `ssl=true`
(verify-full), `hikari.validation-timeout` other than 5000,
`hikari.initialization-fail-timeout` above 1, `gssEncMode=prefer`
(a GSSENCRequest first), `assumeMinServerVersion` that is not a
version, `spring.datasource.connection-fetch=lazy` (Boot 4.2), and any
unknown `spring.dao.*` key (it was ignored). A pgjdbc property spelled
other than pgjdbc spells it (`preparethreshold`, as an environment
variable produces for `data-source-properties`) is refused by name,
where pgjdbc would ignore it. `spring.datasource.hikari.jdbc-url`
without `spring.datasource.url` is refused, as Boot fails to start
then. `jdbc/r3-config-keys` records the honoured keys that had no
fixture.

**Harmless.** *Amended by D32.* Deprecated keys Boot no longer binds
are refused rather than ignored, so a service that relies on one is
noticed.

**Reversal cost.** A refusal becomes honoured by adding a fixture.

## D29. Every execution starts from nothing

**Question.** The third review found an empty batch on a reused
prepared statement returning the previous batch's generated keys
(`jdbc/audit-key-reuse`): `ExecuteBatch` returned before replacing
them. Where else does an execution leave the previous one's state?

**Choice.** pgjdbc clears its results and generated keys at the start
of every execution (`PgStatement.closeForNextExecution`, called first
by `executeInternal` and `executeBatch`, before anything that can
return early). The pack does the same in one place each:
`pgwire.Statement.closeForNextExecution` (generated keys) at the start
of `run` and `ExecuteBatch`, and `jdbc.Statement.closeForNextExecution`
(what `getResultSet` and `getUpdateCount` report) at the start of
`Statement.executeUpdate`, `executeQuery`, `execute`, `executeBatch`
and `PreparedStatement.executeUpdate`, `executeQuery`, `execute`,
`executeBatch`. Checked and found leaking before: an empty batch; a
prepared statement whose parameters were not all set (it failed before
clearing); `execute()` and `executeQuery()` after a keyed execution
(they never cleared); `getUpdateCount` and `getResultSet` after an
`executeUpdate`, `executeQuery` or `executeBatch` that followed an
`execute()`. `execute()` on a statement prepared for generated keys now
takes the keys from its first result as pgjdbc does, instead of
reporting them as a result set. The pack has no `CallableStatement`.

## D30. pgjdbc's getObject special cases

**Question.** `getObject` on an `hstore` column returned a PGobject
where pgjdbc returns a `java.util.HashMap`; the getter matrix's 48 types
had missed it. Which other types does pgjdbc treat specially?

**Choice.** From `PgResultSet.internalGetObject`, `TypeInfoCache` and
`PgConnection`'s registered types: `bool` and `bit` (a `bit` of length
one is a Boolean, longer is a PGobject), `xml` (SQLXML), `refcursor`
(it fetches the cursor), `hstore` (HashMap), `unknown`, `uuid`, `money`
(Double), `interval` (PGInterval), the geometric types, `json`/`jsonb`
(PGobject), ranges (PGobject), and arrays of each. Now implemented:
`hstore` by `HStoreConverter.fromString`, and `bit`/`varbit` with
pgjdbc's types and its length rule. Refused by name: `getObject` of
`xml` and of `refcursor`, and (already) every read of a geometric
column and `Array.getArray`. The rest of pgjdbc's core types and their
array types now carry pgjdbc's `java.sql.Types` code instead of a
catalogue lookup's. The matrix gains `hstore`, `bit(1)`, `bit(4)`,
`varbit`, `xml`, `refcursor`, `int8range`, `tstzrange`, `daterange`, and
arrays of `interval`, `money`, `json`, `hstore`, `bit`, `varbit`,
`time`, `timetz`, `name`, `"char"`, an enum, `point`, `xml` and
`int8range`, recorded on both lines (71 types).

## D31. The pool's connections live as HikariCP's do

**Question.** The third review measured four settings classed harmless
changing what a Java service observes: `minimum-idle` (sessions in
`pg_stat_activity`), `idle-timeout` and `max-lifetime` (a session's
state lost), `keepalive-time` (a dead idle connection removed); and the
defaults themselves do these things.

**Choice.** Ported from HikariCP 6.3.3 and 7.1.0 (they agree):
`checkFailFast` (one connection when the pool starts; closed again when
`minimumIdle` is zero), the housekeeper (100 ms after the start, then
every 30 s: idle retirement past `idleTimeout`, then filling to
`minimumIdle`), the single connection adder and its rule for when to
add, each connection's end of life at `maxLifetime` less up to a
quarter, its keepalive check every `keepaliveTime` less up to a fifth,
refilling after every close, and `HikariConfig.validateNumerics`
(`internal/pgwire/pool_lifecycle.go`). `spring.datasource.name` names
the pool unless `hikari.pool-name` does. Fixture:
`jdbc/r4-pool-lifetimes`.

**Not reproduced.** The random variances are drawn independently, so a
Go and a Java pool do not retire or check a given connection at the
same instant; the order of sessions the housekeeper opens can differ
from HikariCP's when the adder and a borrower race (README, "Limits").

## D32. Harmless means shown harmless

**Question.** D28 classed some settings harmless by judgement, and the
review found counterexamples. What may be classed harmless?

**Choice.** Only a setting that provably has no effect under HikariCP
with pgjdbc, with the source cited in the reason, or whose possible
observation is named and a recording shows unchanged. Re-examined:
the four lifetime settings and `spring.datasource.name` are now
honoured (D31); `assumeMinServerVersion`, `tcpKeepAlive`, `tcpNoDelay`,
`sendBufferSize`, `receiveBufferSize`, `databaseMetadataCacheFields` and
`databaseMetadataCacheFieldsMiB` are refused except at their defaults;
`generate-unique-name`, `leak-detection-threshold`, `login-timeout`,
the `spring.sql.init` script settings, the other pools' settings,
`spring.jpa.show-sql` and pgjdbc's logging settings stay harmless, each
with the source that shows it.

## D33. What the comparison still conceals

**Question.** The review listed comparison mechanisms that can hide a
wrong value.

**Choice.** The PID mask now covers only the parameter passed to
`pg_terminate_backend` or `pg_cancel_backend`, on each side by its own
SQL; any other parameter of the statement is compared. The housekeeping
classification (empty validation query, `SET extra_float_digits`, `SET
application_name`, catalogue lookups) stays, and an application query
with exactly one of those texts is set aside with it: that, and a wrong
victim PID, are named limits in the README rather than fixed.

## D34. The JPA provider's start caches the catalog on one connection

**Question.** A Boot application with spring-boot-starter-data-jpa
sends `select current_catalog` once, at startup, on one pooled
connection. pgjdbc caches the name on that connection, so a later
`SimpleJdbcInsert` there does not ask again. The same insert on a
connection the provider never borrowed asks between `getTables` and
`getColumns`. Hibernate 6.6 and 7.4 do not send the same statements
around that ask. An application without the provider sends none of
this at startup.

**Choice.** `NewJpaTransactionManager`, given a data source, borrows
one connection after the pool's own first `SHOW TRANSACTION ISOLATION
LEVEL` and runs the rest of what that line's provider sends, then
returns the connection with the catalog cached. Spring Framework 6
(Hibernate 6.6): `getSQLKeywords`, `select version()`,
`select current_catalog`, `select current_schema()` twice. Spring
Framework 7 (Hibernate 7.4): `getSQLKeywords`, `select version()`,
`select current_schema()` once, `select current_catalog`, the
`pg_settings` read of `default_transaction_isolation`, and `SHOW
TRANSACTION ISOLATION LEVEL` again. `UseLibraryVersions` selects the
line. Only the one connection is warmed: a second borrower still asks.
A nil data source does not connect. Generated startup does this by
creating the bean. Fixtures: `txjpa/jpa-provider-start` and
`txjpa/jpa-provider-start-pool`, on both Boot lines.

The pack's comparison sets `select current_catalog` aside with the
other housekeeping. The fixture's note is what holds the cache: exactly
one connection has it, the statement cache and the type-lookup
statements and the field-metadata cache are empty, and the server
parameters stored at connect match across the pool. The oracle
classifies `select current_catalog` as a read.
