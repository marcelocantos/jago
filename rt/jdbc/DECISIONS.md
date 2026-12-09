# Judgement calls: rt/jdbc and rt/tx

Calls made by the maker of these packs (Claude Fable 5.2, 10 December
2026) without consulting anyone, for review. Each entry: the question,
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

## D3. No server-side prepared statements, no binary transfer

**Question.** pgjdbc names a statement after five uses on a connection
and may switch to binary results. Reproduce that?

**Choice.** No. Every statement is unnamed, values are text.

**Why.** It is a driver optimisation the application does not ask for;
statement text, bind values and results are the same, and the oracle
resolves named statements. Reproducing it means a per-connection
statement cache with pgjdbc's eviction rules.

**Known consequences.** Listed in the README (text notation of floats
through `getString` after pgjdbc's switch; "cached plan must not change
result type" cannot occur here).

**Reversal cost.** Medium: additive in `internal/pgwire`.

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
a `byte[]` identity hash. Everything else is compared exactly. The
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

**Choice.** Connections are opened on demand, never retired when idle,
and handed out most-recently-returned first. HikariCP fills to
`minimum-idle` in the background, retires by `max-lifetime` and
`idle-timeout`, and prefers the connection last used by the same
thread. Those keys are accepted with no effect.

**Why.** No application or database observation distinguishes them in a
single-threaded scenario; with several threads the choice of physical
connection may differ from HikariCP's, which the oracle's
per-connection record would show as a different numbering, not a
different behaviour.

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
