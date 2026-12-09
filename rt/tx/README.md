# rt/tx

The transaction runtime pack: Spring's transaction abstraction
(`org.springframework.transaction`) in Go. It is the propagation
algorithm of `AbstractPlatformTransactionManager`, the thread-bound
synchronisation state, rollback rules, `TransactionTemplate`, and the
entry point a generated proxy for an `@Transactional` method calls. The
resource itself is supplied by a `ResourceManager`;
[../jdbc](../jdbc/README.md) has the one for a data source
(`DataSourceTransactionManager` and `JdbcTransactionManager`).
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

## What is not there

- A declared `timeout = 0`: `tx.Attributes` cannot express it (zero is
  "none"); a generator must refuse it.
- Ordering synchronisations by `@Order` or `@Priority` annotations:
  only `getOrder()` is read.
- `@Transactional` methods that return a `Future` or a Vavr `Try`
  (Spring marks the transaction rollback-only when the future failed).
- Reactive transactions, JTA, `TransactionalEventListener`,
  `TransactionCallbackWithoutResult`, transaction execution listeners.
- AspectJ weaving mode. The generator emits proxies, so a call on
  `this` is not advised, as in Spring's proxy mode.

None of these is modelled: an operation that uses one stays on Java.

## Evidence

**Measured against real Spring**: the 42 scenarios below, replayed by
`go test ./rt/tx/...` through this pack and rt/jdbc against PostgreSQL
in Docker and compared with what real Spring did: return values,
exception classes and messages, the order of synchronisation callbacks,
the thread-bound state inside each scope, and the server's statement
log per connection, which shows when `BEGIN`, `COMMIT`, `ROLLBACK` and
the savepoint commands reach the server and on which connection, the
final tables, and what a second connection saw before and after.

`tx/checked-exception-commits`, `tx/commit-failure`,
`tx/connection-reuse`, `tx/empty-transaction`, `tx/error-rolls-back`,
`tx/inner-checked-caught`, `tx/inner-fails-caught`,
`tx/inner-fails-propagates`, `tx/isolation`, `tx/mandatory`,
`tx/nested-commit`, `tx/nested-first-statement`,
`tx/nested-inner-required-fails`, `tx/nested-no-outer`,
`tx/nested-outer-fails`, `tx/nested-rollback`, `tx/never`,
`tx/not-supported`, `tx/platform-api`, `tx/pool-exhausted`,
`tx/read-only`, `tx/read-only-propagation`, `tx/required-commit`,
`tx/required-joins`, `tx/required-rollback-runtime`,
`tx/requires-new-chain`, `tx/requires-new-commits-outer-rolls-back`,
`tx/requires-new-fails-outer-commits`, `tx/requires-new-no-outer`,
`tx/rollback-rules`, `tx/savepoints`, `tx/set-rollback-only`,
`tx/state`, `tx/statement-fails-caught`, `tx/supports`,
`tx/synchronization`, `tx/synchronization-callbacks-use-jdbc`,
`tx/synchronization-scopes`, `tx/synchronization-throws`,
`tx/template`, `tx/threads`, `tx/timeout`.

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
`jdbc.NewTransactionManager(dataSource, env)` returns a `*tx.Manager`.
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
