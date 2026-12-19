# rt/tx

The transaction runtime pack: Spring's transaction abstraction
(`org.springframework.transaction`) in Go. It is the propagation
algorithm of `AbstractPlatformTransactionManager`, the thread-bound
synchronisation state, rollback rules, `TransactionTemplate`, and the
entry point a generated proxy for an `@Transactional` method calls. The
resource itself is supplied by a `ResourceManager`;
[../jdbc](../jdbc/README.md) has the one for a data source
(`DataSourceTransactionManager` and `JdbcTransactionManager`) and the
one for `JpaTransactionManager` used for JDBC work only (below).
`rt/tx/dao` is the `DataAccessException` hierarchy
(`org.springframework.dao`, which ships in spring-tx).

`packs/models/spring-tx.yaml` models the Java types.

## What is implemented

- **Propagation**: `REQUIRED`, `SUPPORTS`, `MANDATORY`, `REQUIRES_NEW`,
  `NOT_SUPPORTED`, `NEVER`, `NESTED` (savepoints), with suspension and
  resumption of the outer transaction and its synchronisations.
- **Isolation, read-only, timeout**, passed to the resource manager;
  a default timeout and rollback on commit failure
  (`spring.transaction.*`).
- **Rollback rules**: `rollbackFor`, `rollbackForClassName`,
  `noRollbackFor`, `noRollbackForClassName`, the rule closest to the
  exception's class winning; by default unchecked exceptions and errors
  roll back and checked exceptions commit.
- **Rollback-only**: `setRollbackOnly` on a status; a participant that
  fails marks the whole transaction; the outermost commit then raises
  `UnexpectedRollbackException` with Spring's two messages; a savepoint
  rollback clears the mark.
- **Synchronisation**: `registerSynchronization`, callbacks in order
  (`getOrder`), `beforeCommit`, `beforeCompletion`, `afterCommit`,
  `afterCompletion(status)`, `suspend`, `resume`, `flush`; which
  exceptions from callbacks propagate and which Spring swallows; the
  thread-bound name, read-only flag, isolation level and
  actual-transaction flag.
- **`TransactionTemplate`**, the platform API (`getTransaction`,
  `commit`, `rollback`, completed and rollback-only statuses), manual
  savepoints, `TransactionAspectSupport.currentTransactionStatus()`.
- **Exceptions**: `TransactionException` and its subclasses with
  Spring's messages.

Fixed at Spring's defaults, with no switch: transaction synchronisation
always active, participation failures mark the transaction
rollback-only, existing transactions are not validated against a
participant's isolation and read-only attributes, no early failure on a
rollback-only mark.

## JpaTransactionManager

A service with spring-boot-starter-data-jpa and an entity gets
`JpaTransactionManager` (Boot's `HibernateJpaConfiguration`), and its
`JdbcTemplate`, `NamedParameterJdbcTemplate` and `JdbcClient` work runs
on the connection of the transaction's Hibernate session.
`jdbc.NewJpaTransactionManager(dataSource, env)` reproduces that path
(rt/jdbc/jpa.go; DECISIONS D24). Building it also runs the statements
Hibernate's start runs on one pooled connection and caches that
connection's catalog (rt/jdbc DECISIONS D34; the two lines differ, and
the README there lists what else a framework's start leaves behind).
Generated startup does this by creating the bean. Every `tx/` scenario
is recorded again with it as `txjpa/` (testdata/fixtures-jpa/), plus
`txjpa/jpa-wiring` (the manager's settings and the beans beside it),
`txjpa/jpa-synchronizations`, `txjpa/jpa-provider-start` and
`txjpa/jpa-provider-start-pool`.

On the wire and in what the application sees, it is the same as
`DataSourceTransactionManager` in the scenarios that do not touch the
points below, and different here (each shown by the named fixtures):

| Point | DataSourceTransactionManager | JpaTransactionManager |
|---|---|---|
| JDBC work in `afterCommit` / `afterCompletion` | runs in a new transaction committed when the connection is reset | auto-commits statement by statement: Hibernate switches auto-commit back on right after the commit or rollback (`synchronization-callbacks-use-jdbc`, `review-sync-writes-after-commit-and-completion`) |
| a participant marked the transaction rollback-only, outer commit | rolls back at once, "Transaction rolled back because it has been marked as rollback-only" | goes through the commit path (beforeCommit and beforeCompletion callbacks run), Hibernate rolls back, "Transaction silently rolled back because..." (`inner-fails-caught`, `platform-api`, `set-rollback-only`, `template`, `review-rollback-only-unexpected`, `r2-unexpected-rollback-and-rules`, `r2-propagation-matrix-edges`) |
| a timeout reached between statements, caught by the body | the transaction is rollback-only: UnexpectedRollbackException | the mark is on the ConnectionHolder, which JpaTransactionManager does not read: the transaction commits (`review-timeout-between-statements`) |
| `NESTED` inside a transaction, savepoints on a status | savepoints | NestedTransactionNotSupportedException, "JpaDialect does not support savepoints - check your JPA provider's capabilities" on Spring 6; Spring 7's JpaTransactionManager does not allow nested transactions by default (`nested-*`, `savepoints`, `savepoint-failures`, `state`, `empty-transaction`, `statement-fails-caught`, `synchronization-scopes`, `review-savepoint-release-order`, `review-requires-new-in-nested-in-required`) |
| a failed commit | `JDBC commit; ...` (JdbcTransactionManager's translation), then a rollback | `Hibernate transaction: Unable to commit against JDBC Connection; ...`, no rollback call (`commit-failure`, `r2-connection-dropped-mid-transaction`) |
| a failed rollback | TransactionSystemException "JDBC rollback failed" | JpaSystemException "Unable to rollback against JDBC Connection" with Hibernate's TransactionException (`r2-connection-dropped-mid-transaction`) |
| no connection available at begin | CannotCreateTransactionException "Could not open JDBC Connection for transaction" | "Could not open JPA EntityManager for transaction", caused by Hibernate's JDBCConnectionException (`pool-exhausted`) |
| `status.flush()` | calls the synchronisations' `flush` | flushes the EntityManager only (`review-sync-ordering-and-edge`) |
| a beforeCommit callback throws a TransactionException | the connection is reset, which commits | the session's transaction stays open and the connection stays checked out of the pool (`review-sync-writes-after-commit-and-completion`) |

Refused by name: `spring.jpa.open-in-view` other than `false` (Boot's
default for a web application, which binds an EntityManager and its
connection to each request), `spring.jpa.hibernate.ddl-auto` other than
`none`, and any other `spring.jpa.*` key except `show-sql`. The
EntityManager itself (entities, JPA repositories,
`@PersistenceContext`, JPQL, entity listeners, the second-level cache)
has no model, so a service that uses it stays on Java.

## What is not there

- A declared `timeout = 0`: `tx.Attributes` cannot express it (zero is
  "none"); a generator must refuse it.
- Ordering synchronisations by `@Order` or `@Priority` annotations:
  only `getOrder()` is read.
- `@Transactional` methods that return a `Future` or a Vavr `Try`
  (Spring marks the transaction rollback-only when the future failed).
- Reactive transactions, a JTA `UserTransaction` (the
  `jakarta.transaction.Transactional` annotation is modelled, as
  Spring's parser applies it; `javax.transaction.Transactional` is
  not), `TransactionalEventListener`,
  `TransactionCallbackWithoutResult`, transaction execution listeners.
- AspectJ weaving mode. The generator emits proxies, so a call on
  `this` is not advised, as in Spring's proxy mode.

None of these is modelled: an operation that uses one stays on Java.

## Evidence

**Measured against real Spring**: 62 `tx/` scenarios on each Boot
line (`testdata/fixtures/boot-3.5/` and `boot-4.2/`), and 66 `txjpa/`
scenarios (the same 62 with JpaTransactionManager, plus
`txjpa/jpa-wiring`, `txjpa/jpa-synchronizations`,
`txjpa/jpa-provider-start` and `txjpa/jpa-provider-start-pool`;
`testdata/fixtures-jpa/`, recorded with Hibernate ORM 6.6.53 on Boot
3.5 and 7.4.15 on Boot 4.2), replayed by `go test ./rt/tx/...` through
this pack and rt/jdbc against PostgreSQL in Docker and compared with
what real Spring did: return values, exception classes and messages,
the order of synchronisation callbacks, the thread-bound state inside
each scope, and the server's statement log per connection, which shows
when `BEGIN`, `COMMIT`, `ROLLBACK` and the savepoint commands reach the
server and on which connection, the final tables, and what a second
connection saw before and after. `testdata/conditions/boot-<line>-jpa.json`
is what `jago witness` recorded about the beans of the JPA recorder;
`TestJPAWiringAgainstWitness` holds the model to it.

**Sourced** (ported from Spring Framework 6.2.19, no fixture): a default
timeout, rollback on commit failure, `InvalidTimeoutException`, the
failure paths of suspend and resume, a `TransactionSystemException`
carrying the application exception.

Recording, the harness, the comparison and how to add a scenario are
described in [../jdbc/README.md](../jdbc/README.md): the recorder and
the harness live there, and the transaction scenarios' Java side is
`rt/jdbc/testdata/recorder/.../TxScenarios.java` and `TxService.java`.
The fixtures here are under `testdata/fixtures/boot-<line>/`.

## For the generator

**The transaction manager** comes from rt/jdbc:
`jdbc.NewTransactionManager(dataSource, env)` returns a `*tx.Manager`,
and `jdbc.NewJpaTransactionManager(dataSource, env)` is the one a JPA
service gets (the model's `PlatformTransactionManager` bean).
Every Java transaction manager type a JDBC service sees
(`PlatformTransactionManager`, `DataSourceTransactionManager`,
`JdbcTransactionManager`) is that one Go type.
`tx.NewTemplate(manager)` is the `TransactionTemplate` bean.

**A transactional proxy.** For an advised method `m`, the generator
emits `m__proxy` next to the translated `m`
([encoding.md](../../docs/design/encoding.md), Interception). It is one
call:

```go
// @Transactional(propagation = REQUIRES_NEW, rollbackFor = PaymentException.class)
// public Receipt pay(Order order) throws PaymentException
func (this *PaymentService) pay__proxy(th *java.Thread, order *Order) *Receipt {
	return java.As[*Receipt](tx.Run(th, this.txManager, payAttributes, func() any {
		return this.pay(th, order)
	}))
}

var payAttributes = &tx.Attributes{
	Method:      "com.example.PaymentService.pay",
	Propagation: tx.PropagationRequiresNew,
	RollbackFor: []string{"com.example.PaymentException"},
}
```

- `tx.Run(th, manager, attributes, body)` obtains a transaction as the
  attributes say, runs the body, and commits or rolls back according to
  how the body ended and the rollback rules. Exceptions are Go panics
  carrying Java throwables; `Run` lets the body's exception through, or
  the exception that completing the transaction raised. A `void` method
  returns nil from the body.
- `Attributes.Method` is the transaction's name as Spring makes it: the
  target class's binary name, a dot, the method name.
- The zero value of every other field is Spring's default. `Isolation`
  takes the `tx.Isolation*` constants, `Timeout` seconds.
- Rollback rules are class names: `RollbackFor` and `NoRollbackFor`
  entries are binary names of exception classes (matching the class and
  its subclasses), the `...ClassName` entries are the patterns of the
  annotation attributes of those names. Matching walks the exception's
  superclass chain, which is read from how classes embed their
  superclass; every exception class must therefore have its own
  `Class_()` method, as the encoding gives it.
- The manager is the one the annotation's qualifier selects; with one
  transaction manager, that one.
- Class-level `@Transactional` applies to every public method; the
  method's own annotation replaces it. A method with no attribute is
  not wrapped.
- Self-invocation is not advised: a call through `this` goes to `m`,
  not `m__proxy`.

**The thread.** Everything that reads or changes the transaction bound
to the thread takes `th` (`thread: true`): the manager's methods,
`TransactionTemplate.execute`, the static methods of
`TransactionSynchronizationManager` and
`TransactionAspectSupport.currentTransactionStatus()`, savepoints on a
status. `TransactionCallback` is a Go func taking the thread first. A
class implementing `TransactionSynchronization` defines whichever
callbacks it overrides (`BeforeCommit(th, readOnly)`,
`BeforeCompletion(th)`, `AfterCommit(th)`,
`AfterCompletion(th, status)`, `Suspend(th)`, `Resume(th)`,
`Flush(th)`, `GetOrder()`); the forms without `th` are accepted too.

**A new thread** (an executor, `@Async`, a scheduler) gets a new
`java.Thread` token and so starts with no transaction, as in Java.
