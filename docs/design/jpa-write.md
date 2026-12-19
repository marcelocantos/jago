# Spring Data JPA writes (🎯T29.4)

The write lane extends [the read lane](jpa-read.md): the same witness run,
the same trust rules, the same oracle evidence. A converted write owns
the HTTP response, every statement with its binds, the transaction
outcome and the rows left behind.

## What is witnessed

`internal/jpawrite/witness/WriteWitness.java` runs inside the read
witness (`ReadWitness.main` calls it for every mapping with one HTTP
method other than GET) and writes two keys into `mapping.json`:
`writes`, keyed by `METHOD /path`, and `writeDenied`, the named refusals.
A witness from before this lane has neither key and credits no write.

A write is admitted when all of these hold:

* **The controller** is a `@RestController` handler with
  `@PostMapping`, `@PutMapping`, `@PatchMapping` or `@DeleteMapping`,
  scalar `@RequestParam`/`@PathVariable` arguments, no status or
  transaction of its own, and a body that forwards every argument, in
  order, to one method of one injected service, returning its result
  (the entity, or nothing).
* **The service method** is on a `@Service` whose only advice is a
  read-write `REQUIRED` transaction with no rules, qualifier or timeout.
  Its body is read by symbolic execution over a closed instruction set:
  `new Entity()` (a constructor that does nothing else),
  `repository.findById(arg).orElseThrow()`, a plain setter with an
  argument or another local's plain getter as value, `save`, `delete`
  and `deleteById`, locals, and a return of a local or nothing. Any
  other instruction (a constant, arithmetic, a branch, a lambda, a try
  block, a static call) is a named refusal. The identifier may be set
  only on a new entity, from an argument: that is Spring Data's merge of
  a detached state.
* **The repository** is a Spring Data JPA interface over
  `SimpleJpaRepository` with an `Integer` identifier; each called method
  is Spring Data's own, with only Spring Data's interceptors and its
  `REQUIRED` transactions, which join the service's.
* **The entity** is the read lane's single-table scalar entity (no
  relation, no computed getter) with an `IDENTITY` key, and no version,
  dynamic SQL, generated values, natural id, collection, JPA callback,
  or listener other than Hibernate's defaults. Bean Validation's listener
  is admitted only for an entity with no constraint.
* **Hibernate's settings**: the mutation executor's batch size is 1
  (the PostgreSQL dialect reports 15, but executors batch only at the
  configured `hibernate.jdbc.batch_size`, read from the executor service
  itself), no ordered inserts or updates, no statement inspector.
* **Failures**: every failure the program can raise must reach a
  controller `@ExceptionHandler` with a 4xx `@ResponseStatus` and an
  empty body, resolved by Spring's own `ExceptionHandlerMethodResolver`:
  an integrity violation (both `DataIntegrityViolationException` and
  `DuplicateKeyException` must resolve to the same handler), a missing
  row from `orElseThrow`, and, where a save can merge, a stale merge
  (`ObjectOptimisticLockingFailureException`).
* **Hibernate's own SQL**: the witness records the entity's static
  insert, update and delete from the persister's mutation coordinators.
  `internal/jpawrite` derives all four statements (with the loader) from
  the mapping and refuses the write when the derivation differs.

Writes are measured on the Boot 4.2 line (Spring Data JPA 4.2.0,
Hibernate 7.4.15); the Boot 3.5 line is refused.

## What the runtime reproduces

`rt/jpa/write.go` keeps one persistence context per transaction:

* `save` of an entity without an identifier persists it. An `IDENTITY`
  key makes Hibernate insert at once, through pgjdbc's
  `getGeneratedKeys` (`insert ... RETURNING *`), and read the key back.
  Hibernate 7.4's `coordinateInsert` takes that static insert: the
  dynamic path is `generatedOnExecution && id != null`, and IDENTITY
  persist passes a null id. Null columns stay in the statement.
* `save` of a managed instance returns it, unless it was removed:
  Spring Data `save` merges a non-new entity, and Hibernate's merge of
  that same removed instance is `ObjectDeletedException`. Spring maps
  that to `InvalidDataAccessApiUsageException`, which the controller
  does not handle. `save` of a detached state merges it onto the
  managed instance, or a fresh load. When that managed instance was
  removed, Hibernate's detached merge is `StaleObjectStateException`;
  Spring maps that to `ObjectOptimisticLockingFailureException`. When
  the row is absent, Hibernate's transient check loads it a second
  time (the same statement) and the merge is stale.
* `findById` returns the managed instance without a statement; a
  removed one is absent.
* `delete` does nothing for a new entity or an absent row, and removes a
  managed one; `deleteById` finds first and removes what it finds.
* At commit, the flush updates each managed, dirty, not removed entity
  in the order it entered the context, with every column, then deletes
  in removal order. An unchanged entity sends nothing.
* A flush statement that fails on a UNIQUE constraint (SQLSTATE 23505)
  is executed once more with the same binds before the first failure
  propagates: Hibernate 7.4's
  `AbstractMutationExecutor.performNonBatchedMutation` retries after
  `ConstraintViolationException` of kind `UNIQUE`, and on PostgreSQL the
  retry meets the aborted transaction (25P02). The identity insert goes
  through the generated-values delegate and is not retried.
* Any failure rolls back and answers with its handler's status. Success
  commits, and only then negotiates the response, so a request that
  accepts no JSON gets 406 after its write has committed, as on the JVM.

## Evidence

The stock sample (`pilots/petclinic/stock`) runs six writes on two data
sets each through `jago-oracle` in the clinic journey
(`TestStandaloneJPA/stock`), with seeded faults that must each be caught
on their channel: flush order swapped (transaction: the clash commits),
a dirty field not flushed (SQL), no retry after a unique violation
(SQL), commit instead of rollback (transaction), no stale-merge
snapshot (SQL), a delete of an absent row (SQL) and a wrong generated
key (HTTP). A seventh write, with arithmetic in the service, must stay
refused.

Commit instead of rollback is caught on `copy`, which inserts and then
fails with 404 when its source is missing. After a constraint violation
the same seed is invisible on PostgreSQL: the failed statement aborts
the transaction, so a COMMIT there ends it exactly as ROLLBACK would.
Rollback is therefore proven where it changes the outcome.

## Not yet covered

Cascades and associations (PetClinic's owner, pet and visit graph),
`saveAll`, `@CreationTimestamp`, `@UpdateTimestamp`,
`AuditingEntityListener` and `@TimeZoneStorage` (these need the oracle's
generated-value check), request bodies, form binding and validation
(🎯T29.7), redirects and flash attributes, assigned and sequence
identifiers, versioned entities, and FACT's write operations, which also
need the FACT shell (🎯T29.5).
