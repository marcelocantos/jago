# Judgement calls in the translator and rt/java

Each entry: the question, the choice, the alternatives, why, and what
it costs to reverse. The maker of these decisions does not accept
them; they are here to be reviewed. The ones most worth a second
opinion are marked **review first**.

Evidence kinds follow the repository's rule: *measured* means run
against the JVM in a differential case, *sourced* means read from the
JDK's source or documentation, *recalled* means from memory of the
JDK's behaviour without a check, *judgement* means a design choice.

## D1. Generic JDK types are erased — **review first**

- **Question.** encoding.md says type arguments are kept
  (`List<String>` is a Go type that knows its element type). Should
  `rt/java`'s collections, `Optional` and `Stream` be Go generics?
- **Choice.** No. They are erased: elements are `any`, the JDK's
  functional interfaces are func types over `any` and the primitives,
  and the translator inserts the checkcast javac inserts, from the
  expression's static type.
- **Alternatives.** Go generic collections (`java.List[T]`). Rejected
  because Java's generics are erased and its programs rely on it: raw
  types, wildcards (`List<? extends Number>` has no Go type),
  heap pollution that surfaces as a `ClassCastException` at the use
  and not at the insertion, one `ArrayList` seen as `List<Object>` and
  `List<String>`, bridge methods. A generic Go encoding has to refuse
  or special-case all of these.
- **Why.** Faithfulness first: the erased encoding is the JVM's own,
  so it has the JVM's behaviour in every corner, including where a
  cast fails. Pack types may still spell type arguments (`$T0`), which
  the JDBC and fake packs use.
- **Evidence.** Measured: the cases `generics`, `collections_list`,
  `optional_streams`, `comparable_sort` pass.
- **Cost of this choice.** Boxing of primitives in collections, as on
  the JVM, and type assertions at reads.
- **Reversal.** Very high: it is the representation rule every
  conversion in `conv.go` and every signature in `rt/java` is built
  on. It deviates from the contract's wording; encoding.md should be
  amended or this decision overturned before more is built on it.

## D2. Arrays are typed Go slices; covariance is refused or copied

- **Question.** Java arrays are covariant (`String[]` is an
  `Object[]`); Go slices are not.
- **Choice.** `T[]` is `[]T` in the element's Go representation. A
  `String[]` used as an `Object[]` is a diagnostic
  (`array-covariance`), except as a varargs argument, where the
  elements are copied into a `[]any`. Templates that take arrays of
  any reference type use `$Nraw`/`$Nconv`.
- **Alternatives.** Every reference array as `[]any` with a recorded
  element class (uniform and covariant, and it makes `ArrayStoreException`
  possible). Rejected for now: arrays of strings and of application
  classes would lose their Go types everywhere, and array-heavy code
  is rare in services.
- **Why.** Typed slices keep the common case simple and fast. The copy
  for varargs changes behaviour only if the callee writes into the
  array, which is declared in README as a known difference.
- **Evidence.** Measured for what is supported (`arrays_basic`);
  judgement for the copy.
- **Reversal.** Medium: `conv.go`'s array cases and the array helpers
  in `rt/java/array.go`.

## D3. `==` on two strings is a diagnostic — **review first**

- **Question.** Java's `==` on strings compares references. A Go
  string has no identity.
- **Choice.** `a == b` where both are `String` typed and neither is
  the null literal is a diagnostic (`string-identity`).
- **Alternatives.** Translate as value equality (right for interned
  literals and constants, wrong for computed strings, and silently
  so); give strings identity by boxing every string (pays on every
  string operation for a comparison that is almost always a bug in the
  source).
- **Why.** Default-deny: the two candidate translations each give a
  wrong answer for some programs, and the construct is usually a
  latent bug. A decision in the decisions file could later allow value
  equality per site.
- **Reversal.** Low: one branch in `expr.go` (`equality`).

## D4. Strings are Go strings in WTF-8, with a sentinel for null

- **Question.** How is `java.lang.String` represented?
- **Choice.** A Go `string` holding the text as WTF-8 (UTF-8 that can
  also hold unpaired surrogates), indexed by UTF-16 code unit by the
  helpers. `null` in a `String`-typed variable is the sentinel
  `java.NullString` (`"\xff"`, not valid WTF-8). In an `any`, null is
  `nil` and never the sentinel.
- **Alternatives.** `*string` (an allocation and a dereference per
  use); a struct with a UTF-16 slice (fast `charAt`, slow interop with
  Go and every pack).
- **Why.** The contract's rule, and packs take and return Go strings.
  `charAt` on ASCII strings is direct; others pay a scan.
- **Reversal.** Very high.

## D5. A regex engine written for this runtime, no dependency

- **Question.** Java's regex flavour cannot be expressed in RE2. Port
  gouml's engine, depend on `regexp2`, or build one?
- **Choice.** A backtracking matcher in `rt/java/regex*.go`, built for
  Java's flavour, standard library only (rewritten clean-room in D88).
- **Alternatives.** `github.com/dlclark/regexp2` (a .NET flavour:
  different class syntax, no possessive quantifiers in the same form,
  no Java property names, different errors); copying gouml's (it was
  written for another representation of strings).
- **Why.** The brief asks for the standard library unless a dependency
  is truly needed, and the flavour differences would have needed a
  translation layer as large as a parser. The engine works on UTF-16
  code units, as `Matcher`'s indices do.
- **Evidence.** Measured: `regex_basic` (groups, lookaround,
  possessive, flags, `PatternSyntaxException` text).
- **Cost.** Exponential blow-up on the same patterns that blow up on
  the JVM; no memoisation.
- **Reversal.** Low for callers (the `Pattern`/`Matcher` API is the
  boundary).

## D6. Class initialisation re-entrancy is by goroutine id

- **Question.** JLS 12.4.2 lets the initialising thread re-enter a
  class's initialisation. Static initialisers do not take the thread
  token.
- **Choice.** `java.ClassInit` records the id of the goroutine that is
  initialising, read from `runtime.Stack`, on the slow path only.
- **Alternatives.** Pass the token to every static access (every
  method would take it); ignore re-entrancy (deadlock on the cyclic
  static references ordinary code has).
- **Why.** The fast path is one atomic load; the goroutine id is read
  only while a class is still initialising.
- **Reversal.** Low: one type in `rt/java/system.go`.

## D7. A lambda runs with the calling thread's token — **review first**

- **Question.** A lambda for a JDK functional interface (`Runnable`,
  `Function`) has no token parameter. Which token does its body use?
- **Choice.** The token bound to the goroutine that calls it
  (`java.Cur`), falling back to the token of the method that created
  it. Goroutines started by `rt/java` (threads, pool workers) are
  bound; `java.RunMainThread` binds main; packs bind with
  `java.Bind(th)`. `Cur` costs nothing until a second token has ever
  been bound.
- **Alternatives.** (a) Always the creator's token: wrong as soon as a
  `Runnable` is handed to an executor, where a lock held by the
  submitting thread would be re-entered by the worker. (b) Make every
  JDK functional type take the token: every stream, comparator and
  collection callback in `rt/java` would thread it through; a very
  large change. (c) Goroutine-local lookup only: no fallback for packs
  that do not bind.
- **Why.** (a) is unsound for concurrency, which the owner made
  required surface. The registry lookup reads the goroutine id (about
  a microsecond), paid only by lambdas whose body needs the token and
  only once a second thread exists.
- **Evidence.** Measured: `threads_basic`, `executors_futures`,
  `completable_future` (thread names seen inside lambdas).
- **Risk.** A pack that runs translated lambdas on its own goroutines
  without binding gets the creator's token, which is today's
  behaviour. The fallback hides the omission.
- **Reversal.** Medium: the capture sites in `call.go` and `conv.go`,
  and `java.Cur`.

## D8. Code the runtime calls without a token takes the bound one

- **Question.** `toString`, `equals`, `compareTo`, `run` are called by
  `rt/java` with no token. What if the application's implementation
  needs one (it takes a lock)?
- **Choice.** The exported forwarder passes `java.CurrentThread()`:
  the token bound to the goroutine, or a fresh token when none is
  bound.
- **Alternatives.** A diagnostic (the previous behaviour: such a
  method was not translated); thread the token through every runtime
  call.
- **Why.** With monitors supported, a synchronized `toString` or `run`
  is ordinary. The fresh token on an unbound goroutine is wrong for
  re-entrancy; it is listed as a known difference, and binding fixes
  it.
- **Reversal.** Low: one branch in `class.go`.

## D9. Advised methods and local classes and the token

- **Choice.** A method in `Args.Advised` always takes the token, as do
  all the implementations of the same virtual method. A local or
  anonymous class that needs the token captures it in a field at
  construction and does not change the signatures of the methods it
  overrides.
- **Alternatives.** Threading the token into anonymous classes'
  methods would change the Go interface of whatever they implement.
- **Why.** Proxies need the token to find the transaction or security
  context; a local class usually implements an interface whose
  signature is not the translator's to change.
- **Reversal.** Medium: `thread.go`.

## D10. `volatile` is a lock striped by address

- **Question.** Go has no volatile, and a plain racing read may be
  hoisted out of a loop by the compiler.
- **Choice.** A volatile field keeps its Go type; reads go through
  `java.VGet(&f)` and writes through `java.VSet(&f, v)`, which take one
  of 256 mutexes chosen by the field's address.
- **Alternatives.** `atomic.Value` or typed atomics per field (changes
  the field's type and every use; no generic atomic for strings and
  interfaces); a single global lock.
- **Why.** It gives the total order volatile promises with no change
  to the struct layout. Compound operations stay non-atomic, as in
  Java.
- **Evidence.** Measured: `threads_basic` (a spin on a volatile flag).
- **Reversal.** Low: `expr.go` (`lvalue.load`/`store`) and two
  functions.

## D11. Monitors live in the object header; other values use a table

- **Choice.** `java.Object` has a pointer-sized field for the monitor,
  created on first `synchronized`. Values with no header (strings,
  boxes, arrays, runtime collections) get monitors from a global table
  keyed by the value, never freed.
- **Alternatives.** A table for everything (a leak for every object
  ever locked); a monitor in every runtime type.
- **Why.** `synchronized (this)` and synchronized methods are the
  common forms. Locking on a string or a collection is rare and the
  leak is bounded by the number of distinct such values.
- **Cost.** Eight bytes per object.
- **Reversal.** Low.

## D12. ConcurrentHashMap: one writer lock, exact table order

- **Question.** How faithful must `ConcurrentHashMap` be?
- **Choice.** Its iteration order is reproduced exactly (table sizing,
  growth points, the split of a bin on resize, the presize of
  `putAll`), because programs print maps. Its concurrency is simpler
  than the JDK's: one lock serialises writers and is held across the
  functions given to `compute` and `merge`; readers take a short lock
  on the table.
- **Alternatives.** Per-bin locks as the JDK has (more concurrency,
  much more code); a `sync.Map` (no order).
- **Why.** Order is observable in output; the degree of write
  concurrency is not. A function that updates the map it is called
  from deadlocks here and is an error on the JVM.
- **Evidence.** Measured: `concurrent_hashmap` (orders after growth,
  with colliding keys, after `putAll` and the copy constructor).
  Sourced: the resize and split rules, from the JDK 21 source.
- **Reversal.** Low: one file.

## D13. CompletableFuture follows the JDK's implementation, not its specification

- **Question.** The order in which dependent stages run and how
  exceptions are wrapped are implementation behaviour that programs
  observe.
- **Choice.** Dependents run most-recent-first, nested dependents are
  moved onto the completing stage's stack as `postComplete` does, and
  exceptions are wrapped in `CompletionException` exactly where the
  JDK wraps them (`join` against `get`, `exceptionally` seeing the
  stored exception).
- **Evidence.** Measured: `completable_future`. Sourced: JDK 21's
  `CompletableFuture`.
- **Reversal.** Low: one file.

## D14. Model fields `embed`, `is`, `supers`, and `lambda:` keys

- **Question.** The pack model had no way to say that a type can be
  extended, how to test for it, or what its supertypes are.
- **Choice.** Three fields on `packs.ModelType` (a change outside this
  package, kept minimal) and one key convention:
  `"lambda:<name><descriptor>"` names the adapter that makes a lambda
  a value of an interface-typed callback.
- **Alternatives.** Deriving supertypes only from class files (fails
  for JDK types, whose class files are not in the application jar);
  a separate file for extensibility.
- **Why.** The translator must know, for a framework type, the same
  things it knows for an application class.
- **Reversal.** Medium: three packs now use them.

## D15. Member lookup starts at the receiver's static type

- **Question.** javac names the class that declares a member, or for a
  call through an interface the interface. Which type's model entry
  applies?
- **Choice.** The receiver's static type first, then its modelled
  supertypes breadth-first, then the class javac names. A library
  class that narrows an inherited method's result resolves to the
  inherited entry.
- **Why.** It lets a pack model a member once on an interface and
  override it on a concrete type whose Go representation differs.
- **Reversal.** Low: `findMember` in `call.go`.

## D16. Requested methods, stubs, shells and tainting

- **Choice.** A requested method with a diagnostic is a stub that
  panics with `*java.NotTranslated`; it is in `NotEmitted`. A
  translated method that can reach a stub is in `Tainted`. A class
  whose type is mentioned by a requested class's declarations but that
  was not requested is emitted as a shell, all stubs, so the package
  compiles; diagnostics inside a shell are not reported.
- **Alternatives.** Refusing the whole request when anything is
  missing (nothing could be tried); omitting the unrequested types
  (the package does not compile, as the pilot showed).
- **Why.** The orchestrator decides per operation, from `NotEmitted`
  and `Tainted`, what stays on Java. A stub that panics cannot return
  a wrong answer.
- **Risk.** Suppressing a shell's own diagnostics hides nothing that a
  requested method depends on, because any use of a shell's member is
  itself an `outside-closure` diagnostic. Worth a check by a reviewer.
- **Reversal.** Low.

## D17. Java names are kept; Go names are unique across the package

- **Choice.** Classes, methods and fields keep their Java names; a
  class name used by two packages in the request is qualified by its
  package; Go keywords and predeclared names used as identifiers are
  suffixed. The package is one Go package, so glue lives in it.
- **Alternatives.** Exported Go names (`GetName`): readable from other
  packages, but two Java members that differ only in the case of the
  first letter would collide, and every name would differ from the
  source.
- **Why.** The contract; and `Symbols` makes the mapping explicit so
  nothing has to derive names.
- **Reversal.** High (every generator reads the names).

## D18. Interfaces of the JDK that carry default methods

- **Choice.** A Go interface for a JDK interface has only the abstract
  methods (`Iterator` is `HasNext` and `Next`); a default method is a
  helper that uses the implementation's own method when it has one
  (`java.IteratorRemove`).
- **Why.** An application class that implements `Iterator` without
  `remove` must still be an `Iterator`.
- **Reversal.** Low.

## D19. Time zones: fixed offsets only

- **Choice.** `ZoneId` is a fixed offset, with the region id kept for
  `UTC`, `GMT` and `UT`. A region id (`Europe/Paris`) throws.
- **Alternatives.** Go's `time.LoadLocation` (tz database rules; the
  JDK ships its own copy, so results can differ at the edges).
- **Why.** Default-deny. The JDBC pack asked for `OffsetDateTime`,
  which needs offsets only.
- **Reversal.** Low; zone rules are additive.

## D20. Executor threads and process exit

- **Choice.** Pool workers are threads that are not daemons, as on the
  JVM: a program that never shuts a fixed pool down does not exit. A
  cached pool's idle threads end after 60 seconds, as the JDK's do.
  The common pool's threads are daemons.
- **Alternatives.** Daemon workers everywhere (programs exit that
  would hang on the JVM).
- **Why.** The exit behaviour is observable. A generator that owns the
  process's life cycle can ignore it by not using `RunMain`.
- **Reversal.** Low.

## D21. The readiness tool compiles what it emits

- **Question.** The orchestrator asked whether the translator could
  check an emitted package cheaply and name the model entry at fault.
- **Choice.** `CheckBuild` runs `go build` on the emitted package in a
  scratch module and maps each compiler error to the Java method whose
  Go function holds it. It does not name the model entry.
- **Alternatives.** Type-checking each template against the pack's Go
  API at translation time with `go/types` (the translator would need
  the packs' sources and a typed expansion of every template; much
  larger); annotating emitted code with the model entry of each
  expansion (possible later: a comment per expansion would let
  `CheckBuild` name it).
- **Why.** It is cheap (seconds) and finds every such mistake. On its
  first run on the pilot it found that types mentioned only in
  declarations were not emitted (they are shells now, D16).
- **Reversal.** None needed; it is additive.

## D22. The corpus: broad cases, recorded once

- **Choice.** 103 cases. About a third are single-topic (one area of
  the language or one JDK type); the rest exercise tens of behaviours
  each, and nine are whole small programs.
- **Why.** Broad cases found the most: almost every one written after
  the first thirty exposed a missing JDK member or a translator
  defect, which was then fixed in the runtime or the translator and
  never in the case. Where a case's own line was not reproducible on
  the JVM (an identity hash in the output), or used something that is
  refused by design (array covariance), the line was changed and the
  case recorded again.
- **Risk.** The cases and the fixes have one author. A defect I do not
  think to test for is in neither. The held-out cases are the check.
- **Reversal.** Additive: more cases.

## D23. Object[] views of typed arrays are copies

- **Question.** After D2, what should `instanceof Object[]` and a cast
  to `Object[]` do for a `String[]` that reached them as an `Object`?
- **Choice.** The test is true for every array of references, and the
  cast copies the elements into a `[]any`.
- **Alternatives.** A diagnostic (the cast's operand is an `Object`, so
  nothing is known at translation time and every such cast would be
  refused); failing at run time with `ClassCastException` (wrong: the
  JVM accepts it).
- **Why.** Reading is what such code does. The copy is a known
  difference in README.
- **Reversal.** Low, and moot if D2 is overturned.

## D24. An object that implements a JDK functional interface

- **Question.** A class implements `Supplier` or `Comparator`. JDK
  functional interfaces are Go func types. What is the object when it
  is stored as an `Object` and read back as the interface?
- **Choice.** It stays the object (identity, `instanceof` and
  `getClass` keep working); the conversion to the func type, where the
  static type is the interface, takes the method value of the class's
  forwarder, at translation time when the class is known and at run
  time (`java.CastFn`) when the value comes out of an `any`.
- **Alternatives.** Converting to the func as soon as the object is
  created (loses the object).
- **Cost.** Two func values made from one object are not `==`.
- **Reversal.** Low.

## D25. Math.pow with a whole exponent is exact

- **Question.** Go's `math.Pow` differed from the JVM by 2e-13
  relative for `Math.pow(1.0001, 10000)` (measured).
- **Choice.** For a whole exponent up to 2^20 in magnitude the power
  is computed with `math/big` at 320 bits and rounded once. Other
  exponents use Go's.
- **Alternatives.** Porting fdlibm's `pow`, `exp` and `log` (the
  JDK's `StrictMath`), which would make all three bit-identical to
  `StrictMath`; about 500 lines, not done.
- **Why.** Whole exponents are the common case in business code
  (compound interest over whole periods).
- **Reversal.** Low; the fdlibm port would replace it.

## D26. Object.clone copies the most-derived struct by reflection

- **Question.** `super.clone()` must copy the fields of the runtime
  class, which the method that calls it does not know.
- **Choice.** `java.Clone` copies the struct behind the self pointer
  with `reflect`, then gives the copy its own object header. A class
  is cloneable when it has the marker method `Cloneable_`, which the
  translator emits for classes that implement `Cloneable`.
- **Alternatives.** Emitting a `clone__copy` method per class (no
  reflection, more generated code).
- **Reversal.** Low.

# Rework after the first review (F1 to F12, K1 to K6)

The first independent review rejected the piece
([docs/reviews/translator-review.md](../../docs/reviews/translator-review.md)).
The entries below are the decisions taken in repairing it. D3 above is
amended by D27.

## D27. `==` and `!=` are refused wherever both operands can be a String (F2; amends D3)

- **Question.** D3 refused `String == String` only. A String also
  arrives through `Object`, `CharSequence`, `Comparable`,
  `Serializable`, `Constable`, `ConstantDesc`, a type variable, a
  wildcard or a ternary of those, and there `==` silently compared
  by value.
- **Choice.** Refuse (`string-identity`) every `==` and `!=` whose two
  operands both have an erased static type through which a String can
  arrive (those seven types; a type variable is its bound's erasure, a
  wildcard is `Object`). If either operand's type cannot hold a String
  (an application class or interface, a box, an array, an enum, any
  other JDK type) the comparison is encoded as reference equality as
  before: a String cannot be identical to a non-String, and the other
  operand's identity is a pointer. Comparison with `null`, and
  comparison of two compile-time constants, are unchanged. A cast, a
  parenthesis, the branches of a conditional, and a local assigned only
  where it is declared are looked through (`Object o = Integer.valueOf(1)`
  never holds a String); a parameter, a field or a reassigned local is
  not.
- **Alternatives.** Box every String that flows into an `Object`, so
  that it has an identity (a cost on every string conversion for a
  comparison that is usually a bug; and strings from packs and the
  runtime would need boxing too, so the boundary leaks). A run-time
  panic when a string reaches `java.Same` (not a refusal and not the
  JVM's answer; a method would translate and fail in service).
- **Why.** Default-deny. The JVM's answer depends on interning and on
  how each string was built, which the translation cannot see.
  Programs that compare `Object`s with `==` pay a refusal even when no
  String ever reaches the site (an `equals` that starts `if (a == b)`
  on two `Object` parameters, generic container code); the method
  stays on Java. That is the price of "never a silent difference".
- **Evidence.** Measured: cases `identity_refusals` (every refused
  type, and the comparisons that stay encoded, recorded on the JVM) and
  the reviewer's programs under `testdata/refusals`
  (`id_hidden_reviewer`, `id_corners_reviewer`).
- **Reversal.** Low: `mayHoldString` and one case in `equality`
  (expr.go).

## D28. The casts javac inserts under erasure are emitted at the places javac emits them (F3; completes D1)

- **Question.** D1 erases generic JDK types and says the translator
  inserts the checkcast javac inserts. It did so only where the Go type
  of the context differed from the Go type of the erased value, so a
  heap-polluted list read as `String` and passed on as an `Object`
  parameter (`Main.<String>identity(sl.get(1))`), or read as a
  `CharSequence`, `Comparable` or `Number` (all `any` in Go), threw
  nothing where the JVM throws `ClassCastException`; and it cast where
  javac does not (`sl.get(1) == null`, `instanceof`).
- **Choice.** Follow javac's `TransTypes`. An expression whose erased
  type is not a subtype of the type its context expects is cast to the
  *context's* type, and to nothing else:
  - an argument is coerced to the **instantiated** parameter type
    (`c.selType`, and for a constructor the class's type arguments
    substituted into its generic signature), not the erased
    declaration; varargs elements to the instantiated element type;
  - a value assigned, returned or used as a receiver is coerced to
    the variable's, the method's or the static type of the receiver
    (`Object o = sl.get(1)` has no cast; `Comparable c = sl.get(1)` has);
  - a primitive context casts to the expression's static type
    (Integer), then unboxes;
  - the operands of `==`, `!=`, `instanceof` and of a string
    concatenation other than a String operand have no cast;
  - a lambda's returned expression is coerced to the interface's
    instantiated result type, and a lambda or method reference's
    arguments to its instantiated parameter types (`samGenerics`
    holds the generic signatures of the JDK functional interfaces; an
    application interface uses its own signature);
  - `synchronized (e)` casts `e` to its static type;
  - a narrowing among the types the model spells `any` (Object,
    Comparable, CharSequence, Number, Serializable) is a real
    checkcast with the JDK class's name in the message.
  Also in `rt/java`: a joiner (`Collectors.joining`, `String.join` of an
  Iterable) casts each element to `CharSequence`, as the JDK does.
- **Alternatives.** Cast every generic read to its static type at the
  read (simple, but throws where javac does not: `Object o =
  list.get(i)` on a polluted list is legal and common).
- **Why.** A heap-polluted program is rare, but the translator's job is
  to throw where the JVM throws and nowhere else; the rule is javac's,
  so the check sites follow it.
- **Residue.** JDK-internal casts inside library methods other than
  the two joiners are not reproduced individually (a collection's own
  `sort` on elements that are not `Comparable` is). Method references
  whose interface is a JDK functional interface missing from
  `samGenerics` take their arguments uncast. Both are in the README's
  list of known differences.
- **Evidence.** Measured: cases `erasure_casts` (119 contexts, on
  a list, a map, a generic class, a wildcard, boxes, lambdas, method
  references and varargs, each with the JVM's message),
  `erasure_bridges` (35 contexts: bridges, bounded type variables, wildcards,
  `Optional`) and the reviewer's `erasure_reviewer_d1`.
- **Reversal.** Medium: `adapt`, `convertArgs`, `samBinding`.

## D29. Every use of a shell is diagnosed, and every type a body names compiles (F4; amends D16)

- **Question.** D16's invariant is that using a shell's member from
  translated code is an `outside-closure` diagnostic. Class literals and
  lambdas tested `emit` (true for a shell) and not `converted`; a
  requested class whose superclass is a shell, a write to a shell's
  field through an expression, and a `switch` on a shell enum were also
  silent; and a body naming a class no declaration mentions (a `catch`
  parameter, say) emitted Go that did not build.
- **Choice.** Each of those tests `converted`. A shell's own method
  bodies are not scanned for the thread token. Shells are also declared
  for every class whose type any expression or declaration in a
  requested body names, so the package always compiles; the uses that
  matter (members, construction, constants) stay diagnosed where they
  occur. A type test or a catch of a shell is not a use of its members
  and stays allowed.
- **Evidence.** Measured: the reviewer's `shell_probe`, extended with
  the cases above, under `testdata/refusals/shell_probe_reviewer`
  (diagnostics checked, and the emitted Go built with `CheckBuild`).
- **Reversal.** Low.

## D30. `toArray` follows the JDK's three implementations (F5, F8)

- **Question.** `Collection.toArray(T[])` wrote Go's zero value after the
  last element (`""` for a String array, where the JVM writes null);
  `toArray(IntFunction)` on a collection and on a stream never called
  the generator, so a generator with a side effect, or null, was
  silently ignored; an element of the wrong type was a
  `ClassCastException` where the JVM throws `ArrayStoreException`, and
  with one of two messages.
- **Choice.** `CollectionToArrayFrom` writes the typed null; throws
  the NPE `Cannot read the array length because "a" is null`; stores
  with `ArrayStoreException` carrying the `System.arraycopy` message for
  `ArrayList`, its sub-lists, `ArrayDeque` and an immutable list of
  more than two elements, and the stored value's class name for the
  rest (that is what the JDK's loops do). `CollectionToArrayGen` calls
  the generator once with 0, as the default method does.
  `StreamToArrayGen` calls it once: before any element is pulled and
  with the exact size when the pipeline's size is known (which is when
  the JDK builds a fixed-size node, and then checks the array's length:
  `IllegalStateException: Begin size n is not equal to fixed size m`),
  after the stream is drained otherwise. A null generator is the JDK's
  NPE naming `generator`.
- **Why.** Each message and order was read off the JVM in the case
  `toarray_fidelity`; the choice of arraycopy or element store per
  collection class is from the JDK 21 sources of those classes.
- **Residue.** A generator that returns an array of another element
  type than the call's static type is not reproduced (the Go slice type
  is the static one). `Collections.unmodifiable*` delegate their style;
  the other collection classes the runtime models are treated as
  element-store.
- **Reversal.** Low.

## D31. Floating-point formatting: upper-case words, widened floats, `%a` (F9)

- **Question.** `%E` and `%G` printed `NaN` and `Infinity`; `%a` threw
  `UnknownFormatConversionException`; a `Float` argument was formatted
  from its shortest digits (`%.10f` of `0.1f` gave `0.1000000000`).
- **Choice.** `%E`, `%G` and `%A` print `NAN` and `INFINITY` (with the
  sign flags as for the lower-case ones); `%a` and `%A` are implemented
  as `Formatter.hexDouble` is (half-even rounding of the significand to
  the precision, a precision of 0 meaning 1, subnormals normalised,
  `Double.toHexString` for none or 13 or more digits, the JDK's width
  and zero-padding arithmetic, `(` and `,` rejected); a `Float` is
  widened to double, as `Formatter` does (`0.1000000015`).
- **Evidence.** Measured: cases `format_special_values` and
  `format_hex_float` (about 600 formatted values, including the carry
  into the exponent and the subnormals).
- **Reversal.** Low.

## D32. A failed class initialiser is remembered as the JVM remembers it (F11)

- **Choice.** When a static initialiser fails, the class keeps one
  `ExceptionInInitializerError` whose message is what HotSpot writes,
  `Exception <class>: <stored message> [in thread "<name>"]` (no colon
  and message for a null one, and none for a helpful
  `NullPointerException`, whose text the JVM computes on demand), and
  every later use throws a new `NoClassDefFoundError: Could not
  initialize class <name>` whose cause is that error. The thread name
  is the failing thread's, whichever thread asks later.
- **Evidence.** Measured: `class_init_failure` (a runtime exception, an
  Error, a checked one wrapped, an NPE, a dependent class, an enum, and
  a use from another thread) and the reviewer's `class_init_reviewer`.
- **Reversal.** Low.

## D33. `DateTimeFormatter`: SMART for patterns, STRICT for the constants, ISO_DATE implemented (F6, F7)

- **Question.** A formatter made by `ofPattern` validated its fields
  strictly, so `2023-02-29` was an error where the JDK, whose
  `ofPattern` resolves in `ResolverStyle.SMART`, gives `2023-02-28`;
  `ISO_DATE` was `ISO_LOCAL_DATE` (no offset: a format of an
  `OffsetDateTime` and a parse of `2024-06-15+02:00` failed);
  `BASIC_ISO_DATE` was a pattern (and would have turned SMART with the
  rest); `format` of an `OffsetDateTime` was an error; case-insensitive
  matching of month, day and AM/PM names; a pattern letter the JDK has
  but the runtime lacks was `IllegalArgumentException: Unknown pattern
  letter`.
- **Choice.** Parsing a pattern is now `NumberPrinterParser`'s strict
  parse (widths, sign styles, adjacent-value reservation, error
  indices) followed by `Parsed.resolve` as the JDK runs it: year of era
  to year (1 to 999999999), then year-month-day (SMART clamps a day to
  the month's length; the range messages are `ValueRange`'s,
  `1 - 28/31`) or year-day; clock hours (0 allowed in SMART), AM/PM,
  minute, nano, then hour and second, with 24:00 as midnight plus a day;
  cross-checks of the day of week and AM/PM; the text of
  `Unable to obtain X from TemporalAccessor: {..},ISO resolved to ..`.
  Names match case-sensitively. `ISO_DATE` and `BASIC_ISO_DATE` are
  formatters of their own (the first with the optional offset id, the
  second STRICT with an optional `+HHMMss` offset), and an
  `OffsetDateTime` formats. A pattern letter the JDK has and the
  runtime has not (`G Y w W e c F B V v z O X x Z p A N`) or an optional
  section throws `UnsupportedOperationException` naming the letter when
  the pattern is built, not `IllegalArgumentException`.
  `ISO_LOCAL_DATE`'s year parse reports failures at the index the JDK
  does (an earlier edit to `parseISODate` had moved them).
- **Residue.** Unresolved fields in an `Unable to obtain` message are
  listed in `ChronoField` order; the JDK lists them in the order of a
  `HashMap` keyed by identity hashes, which is not reproducible even
  on the JVM. Formatting with the unsupported letters is refused
  loudly, not translated.
- **Evidence.** Measured: `time_formatter_smart` (about 120 parses and
  formats), `time_iso_years`, and the reviewer's `model_probe_reviewer`,
  `model_probe2_reviewer`, `behind_refusals_reviewer`.
- **Reversal.** Low.

## D34. Case mapping from tables measured on the JDK (F10)

- **Question.** `toUpperCase` knew two of SpecialCasing's one-to-many
  mappings (`ß`, `ŉ`) and took the rest from Go's `unicode`, whose
  Unicode version differs from the JDK's; the final sigma was decided
  by a guess at which neighbours "case mapping ignores" and was wrong in
  `"ΟΣ-ΟΣ"`.
- **Choice.** `rt/java/gen/unicase/Gen.java` runs on the JDK and writes
  `unicase_data.go`: `Character.toUpperCase/toLowerCase` for every code
  point where it is not the identity (1450 and 1433), the full mappings
  `String.toUpperCase/toLowerCase(Locale.ROOT)` give where they differ
  from those (102 expansions, and U+0130), and the ranges
  `ConditionalSpecialCasing.isCased` accepts. `String` and `Character`
  case mapping use only those tables. The final sigma is decided as the
  JDK decides it: a cased letter before the sigma and none after it
  within the sigma's word, where a word is delimited by
  `BreakIterator.getWordInstance`; `wordBreaks` is the rule set of that
  iterator written from its behaviour and checked against 13,654
  strings the JDK segmented (generated by the same program).
- **Refused.** A string with both a capital sigma and a supplementary
  character: the legacy iterator's `isBoundary` answers around a
  supplementary character depend on where in the text it is (it
  starts a word at index 0 and ends one after it elsewhere, and its
  marks attach or not) in ways no rule set reproduced, so
  `toLowerCase` throws `UnsupportedOperationException` for it instead
  of guessing. `toUpperCase` is not affected.
- **Evidence.** Measured: case `string_case_mapping` (a digest over all
  1,112,064 code points of `String` and `Character` mappings, equal to
  the JDK's, and about 80 words), the reviewer's `case_locale_reviewer`;
  Go tests `TestCaseMappingAgainstJDK` (9,739 strings) and
  `TestWordBreaksAgainstJDK` (18,775) against data under
  `rt/java/testdata/unicase`. Regenerate with the command in `Gen.java`.
- **Residue.** The locale-dependent mappings (`tr`, `az`, `lt`) are not
  modelled: only the no-argument methods are.
- **Reversal.** Low.

## D35. `Math` transcendental functions are fdlibm's, ported (K5; supersedes D25)

- **Question.** `Math.pow` (fractional exponent), `exp`, `log10`, `sin`,
  `tan` and `cbrt` differed from the JVM in the last digit because they
  were Go's `math`, and D25 patched only whole exponents of `pow`.
- **Measurement.** `rt/java/gen/fdlibm/Measure.java` compares `Math.f`
  with `StrictMath.f` on 200,000 inputs of each function (Temurin
  21.0.13 on arm64): **no difference** for `tan asin acos atan exp log
  log10 cbrt sinh cosh tanh expm1 log1p pow atan2 hypot`; `sin` differs
  on 7.1% of inputs and `cos` on 6.7%, by at most one unit in the last
  place (they are HotSpot intrinsics).
- **Choice.** Port fdlibm 5.3, from Sun's C sources, for every function
  that matches (`rt/java/fdlibm.go`, one function per C file, the file
  named in the header), and use it for `Math` and `StrictMath` alike.
  `sin` and `cos` also use the fdlibm port: it is what `StrictMath`
  returns, so the result is within one ulp of the JVM's `Math.sin` and
  differs from it on about 7% of inputs; that is a **named known
  difference** in the README. Go's compiler fuses multiplications and
  additions on arm64 and a few shapes survive an explicit `float64()`,
  so every product that feeds a sum goes through a non-inlined `mul`,
  and `TestFdlibmHasNoFusedMultiplyAdd` reads the compiler's assembly for a fused
  instruction.
- **Evidence.** Measured: `TestFdlibmAgainstJDK`, 35,060 recorded inputs
  (`rt/java/testdata/fdlibm`, written by `gen/fdlibm/Gen.java` from
  `StrictMath`), all bit-equal; cases `math_fdlibm` and the reviewer's
  `math_ulps_reviewer`.
- **Residue.** `Math.sin` and `Math.cos` on a JVM whose intrinsics differ
  (x86-64 uses another implementation) may differ from the port in the
  last digit on some inputs; `StrictMath` never does.
- **Reversal.** Low: the model entries and `fdlibm.go`.

## D36. Views are views (K1, K2; amends D2's list of copies)

- **Question.** `Arrays.asList`, `TreeMap.headMap/tailMap/subMap`,
  `descendingMap`, `navigableKeySet`, `TreeSet.headSet/tailSet/subSet/
  descendingSet`, `List.reversed` and `Collections.unmodifiable*`'s
  iterators were copies or snapshots: a write on either side did not
  reach the other, and a list from `Arrays.asList` accepted `remove`
  with no match and refused it up front otherwise.
- **Choice.** Each is a view.
  - `Arrays.asList(a)` is a `viewList` over the array itself (the Go
    slice, whatever its element type; a store of a value of another
    type is the `ArrayStoreException` of the array's type, a bad index
    the `ArrayIndexOutOfBoundsException`). Its fixed-size behaviour
    follows `AbstractList`/`AbstractCollection` as the JDK has it: `add`
    and `remove(int)` throw `UnsupportedOperationException` (no
    message), an iterator's `remove` throws it with the message
    `remove`, `remove(Object)`, `removeAll`, `retainAll` and `removeIf`
    throw only when something would be removed, `addAll` of an empty
    collection and `clear` of an empty list do not. `sort`,
    `replaceAll`, `ListIterator.set`, `Collections.reverse/swap/
    shuffle/fill` and `subList(..).set` write the array. Its `subList`
    and `reversed()` are views of the same kind. `toArray(T[])` of it
    copies with `System.arraycopy`, as the JDK does.
  - `TreeMap.headMap/tailMap/subMap` (and the sets built on them) are
    windows (`treeWindow`): the entries are a slice of the base's, so a
    value written through the window is the base's, and the window is
    derived from the base on every use, so a key added or removed on
    either side shows on both. `put` out of range is
    `IllegalArgumentException: key out of range`; a window of a window
    checks its bounds against the first (`fromKey out of range`).
    `descendingMap`, `descendingKeySet` and `descendingSet` are views
    over the reversed entries, rebuilt when the base's structure
    changes (an O(n) cost on a change, not on a read); a structural
    change through them goes to the base at the mirrored position.
    `navigableKeySet` is a view that refuses `add`.
  - `Collections.unmodifiable*` iterate their collection live (a
    `readOnlyIterator`, whose `remove` is `UnsupportedOperationException`
    with no message), hand out read-only entries (`setValue` throws), and
    the list's `listIterator` is read-only.
  - `List.reversed()` is a view (`ReverseOrderListView`'s behaviour).
- **Residue.** A `subList` of a `subList` checks the root's
  modification count but a structural change through the inner one is
  not written through the outer one. `Arrays.asList(varargs literal)`
  makes an `Object[]`-typed array, where javac makes one of the
  elements' type (so `set` of another type succeeds where the JVM's
  `ArrayStoreException` would not). The README lists both.
- **Evidence.** Measured: case `views_writethrough` (about 170 results,
  asList, sub-lists, maps and their views, windows, descending views,
  unmodifiable views, reversed) and the reviewer's
  `aslist_writethrough_reviewer`, `treemap_nav_reviewer`,
  `iterators_views_reviewer`.
- **Reversal.** Medium: `viewlist.go`, `treemap.go`.

## D37. A narrower array is never copied into an Object[] where it can be observed (K3; amends D2 and D23)

- **Question.** Passing a `String[]` where an `Object[]` is expected
  copied it in a varargs call, and a cast or pattern binding to
  `Object[]` of a value that was a `String[]` copied it too: a write
  through the copy did not reach the original, and a store of an
  `Integer` into it did not throw `ArrayStoreException`.
- **Choice.** The copy stays only where it cannot be seen: the varargs
  parameter of a JDK member that reads its array (`String.format`,
  `String.join`, `Objects.hash`, ...), which does not write it or keep
  it. A varargs call of an *application* method with a narrower array is
  an `array-covariance` diagnostic at the call, as an assignment is.
  A cast (or `instanceof` binding) to `Object[]` of a value whose static
  type is `Object` is allowed for an `Object[]`, which keeps its
  identity, and fails with `UnsupportedOperationException: array
  covariance` when the value is an array of another element type; it
  does not copy. Exact casts (`(String[]) o`, `(int[]) o`, `Object[][]`)
  keep identity and the JVM's `ClassCastException`.
- **Alternatives.** Reference arrays as `[]any` plus an element class
  (faithful, a very large change, rejected in D2); read-only analysis of
  the binding (copy when the variable is only read) which still shows a
  later write to the original.
- **Residue.** The run-time failure is loud, not silent, but a program
  that does this fails where the JVM runs. `Arrays.asList`'s varargs
  literal and a generic `T...` of a JDK member that is given a narrower
  array use the converted element type. Named in the README.
- **Evidence.** Measured: case `array_identity`; the reviewer's
  `arr_covariance_leak` under `testdata/refusals/covariance_reviewer`
  (its varargs call refused); `TestCastObjectArrayRefusesNarrowerArrays`.
- **Reversal.** Medium.

## D38. Region time zones are refused where written (K4; amends D19)

- **Question.** `ZoneId.of("Europe/Paris")` translated and threw
  `UnsupportedOperationException` when run, where the JVM returns a zone.
- **Choice.** Region rules need the zone database and a zone type that
  is not a fixed offset (`ZoneId` is `*java.ZoneOffset` in the model, and
  `ZonedDateTime` is unmodelled), which is a larger piece than the
  review's repair. Not built. A **constant** region id is an
  `unsupported-construct` (`time-zone`) diagnostic at the call, so the
  operation containing it stays on Java; an id that is not a constant
  fails loudly when evaluated, as before. Fixed offsets (`Z`, `+05:30`,
  `+0100`), `UTC`, `GMT`, `UT` and `UTC+2`-style ids work and are
  checked against the JVM, including their classes (`ZoneOffset`,
  `ZoneRegion`), their equality with `ZoneOffset.UTC` and that an
  `OffsetDateTime` made at a region-with-offset carries the plain
  offset (it printed the region's name before).
- **Evidence.** Measured: cases `time_zone_ids`; diagnostics for
  `testdata/refusals/zone_regions` and the reviewer's
  `time_conversions_chrono` (`zone_conversions_reviewer`).
- **Reversal.** Additive: a zone type with rules.

## D39. Lock fairness is a named limit (K6); the other small repairs

- **K6.** `new ReentrantLock(true)`, `new ReentrantReadWriteLock(true)`
  and `new Semaphore(n, true)` drop the `fair` argument. The JDK
  documents an order among waiters only for fair instances, and a
  program that relies on it for correctness relies on the scheduler as
  well. Kept, and listed in the README's "Known differences" (the
  architect's ruling: not silent).
- **F12.** Every diagnostic names a real line: the native-method one the
  method's, and any raised without a node the line of its method or class
  (`translator.diag`). Case `testdata/refusals/native_method_reviewer`.
- **EnumMap.** `EnumMap.put(Enum, Object)` (the narrowed signature javac
  resolves on an `EnumMap`-typed receiver) is modelled; it was a
  diagnostic where the program typed the variable as `EnumMap`. Case
  `enummap_put`.
- **Found while repairing, fixed.** `OffsetDateTime` made at a
  `UTC`-family zone printed the zone's name; a `ZoneOffset` had no class
  (`getClass().getSimpleName()` was empty); `%.10f` of a float used its
  shortest digits; `Collection.removeIf`, `removeAll`, `retainAll` and
  `clear` on an `Arrays.asList` list refused up front where the JDK
  refuses only when something would be removed; the models of
  `TreeSet.headSet/tailSet/subSet(.., boolean)` named functions that did
  not exist (a build failure for any program using them); LocalDate.of
  reported `1 - 31` for the day range where the JDK says `1 - 28/31`; an
  edit by another maker to `parseISODate` had moved the error index of
  `LocalDate.parse("28/02/2024")` (cases `time_basic` and `time_more`).

# Java 22 to 25, the check of the emitted Go, and the pilot's JDK members (D40 to D52)

The independent review of D1 to D39 rejected nothing in this part; these
are new decisions, and like the others they are the maker's, to be
reviewed. Evidence kinds as above.

## D40. An unnamed variable is a variable with a fresh Go name (JEP 456)

- **Question.** javac represents `_` (Java 22) as a declaration whose
  name is empty. The translator took the name for a Go identifier: a
  lambda `(rs, _) -> ...` produced `func(rs, )`, which does not parse
  (ten times on the pilot, `DeviceInactivityJdbcService.java` and nine
  others).
- **Choice.** `fn.declare` gives a symbol with an empty name a fresh Go
  name (`unnamed__N`), so each `_` is its own variable and several in
  one scope do not collide; the `_ = x` the translator writes after
  every declaration keeps Go from complaining. An unnamed *pattern*
  variable in a switch label is neither declared nor assigned (a label
  may list several: `case Circle _, Square _`), and in `instanceof` and
  in a record pattern it is hoisted like any binding.
- **Why.** Nothing can refer to it, so the name is arbitrary, and the
  initialiser of `var _ = f();` must still run once and a resource
  `try (var _ = open())` must still close: those are the ordinary paths.
- **Evidence.** Measured, recorded on JDK 25: cases `unnamed_variables`
  (lambda parameters one, several and mixed with named ones and typed;
  locals; enhanced `for` over an array, a list, entries, nested;
  `catch` single and multi; try-with-resources one, three and typed,
  with an exception) and `unnamed_patterns`. The pilot's ten
  "generated Go does not parse" entries are gone.
- **Reversal.** None needed.

## D41. Record patterns are encoded to any depth; a merged accessor is refused

- **Question.** Record deconstruction patterns were refused (`pattern`).
- **Choice.** Encoded, in `pattern.go`: a pattern is a Go function
  literal that returns false at the first component that does not match
  and otherwise assigns the pattern's variables (hoisted before the
  statement) and returns true. The record's type is tested, then each
  component is read through its accessor, left to right, and matched
  before the next is read (javac's translation of a single pattern: the
  case `record_patterns` records `[a, a, b, matched2]` for a pattern
  that fails on its first component). An accessor that throws is wrapped
  in `MatchException(t.toString(), t)` (`java.MatchAccess`, measured). A
  nested type pattern whose type is a supertype of the component's
  *instantiated* type is unconditional and matches null (so
  `Box<String>(String s)` matches `new Box<>(null)` and
  `Box<Object>(String s)` does not; the instantiation comes from the
  record pattern's type arguments), as are `var` and `_`. Switches: the
  labels' bindings are declared in a block of their own so two cases may
  name a variable alike; an exhaustive pattern switch with no default
  throws `MatchException` when nothing matches (the type javac did not
  see); a qualified enum constant as a label of a switch whose selector
  is a sealed interface compares by identity (Java 21); generics, `when`
  guards, `case null`, `case null, default`, sealed exhaustiveness,
  dominance (javac checks it) and old-style `case Point(...):` labels
  are measured.
- **Refused.** A switch in which two labels deconstruct the same record
  class (at any depth) that has an accessor that is not a plain read (a
  compiler-made accessor, or a single `return` of an expression that
  calls no application method and assigns nothing): javac merges such
  labels so that the accessor is read once for several labels, and *how*
  differs between 21 and 25 (measured: for `case P(int x, int y) when
  x > y` then `case P(int x, int y) when x < y` the accessor `y()` ran
  once on JDK 21 and twice on JDK 25). The JLS leaves the number of
  accessor calls unspecified. An accessor with a side effect is rare,
  and the refusal costs a method only in that case. `instanceof` and a
  one-label switch are not merged and are encoded. Refusal program
  `record_accessor_merge`; the case `diagnosed` has one.
- **Also found and fixed.** The body of an expression lambda did not
  hoist its pattern variables, so `x -> x instanceof P(var a, var b) ? a
  : 0` was a diagnostic ("not in scope"); a multi-label `case A _, B _`
  cast the value to each type.
- **Reversal.** Low: `pattern.go` and two call sites.

## D42. The translator checks the Go it emits, and a method that fails is a stub (the safety net)

- **Question.** A construct mis-encoded as Go that does not parse (D40
  was one) took its whole file with it, reported as one diagnostic on the
  class; and Go that parsed but did not type-check was found only by
  `CheckBuild`, outside the translator.
- **Choice.** `Translate` runs a loop: translate, check, and if a Java
  method's Go fails the check, translate again with that method forced
  to a stub (`tr.forced`), until nothing new fails or eight rounds have
  passed. The unit is a Java method, constructor or static initialiser
  (a class's own declarations, its struct and class object, are the
  class's: a failure there cannot be stubbed away and is reported on the
  class, and the Result then does not compile). Each file body is cut at
  `//jago:chunk <method key>` marks the emitter writes; the chunks are
  parsed one by one (always) and the package is type-checked with
  `go/types` against the runtime's source (`Args.RuntimeDir`; this
  checkout's `rt` by default when the translator is built from it; with
  neither only the parse is done, and the README says so). Errors map to
  a chunk by line. The diagnostic is `internal`, names the Java file and
  the line of the method, says "generated Go does not parse" or "does not
  type-check" with the first error, and the method is in `NotEmitted`, its
  callers in `Tainted`. An error in an imported runtime package is not the
  emitted code's and is ignored (another maker's half-edited pack must not
  stub the world).
- **Alternatives.** Running `go build` (needs a go tool and the module on
  disk; `CheckBuild` stays for that); stubbing a whole file (loses the
  neighbours).
- **Cost.** One type-check of the runtime per process (about 0.4 s,
  cached by file stamps) and of the emitted package per round.
- **Evidence.** Measured: refusal program `go_check_probe` with three
  wrong model entries in the fake pack (a method the Go type lacks, a
  slice where a string is declared, Go that does not parse), in a method,
  in a lambda, in an inner class; `TestGoCheckStubs` checks that exactly
  those five methods are stubs, their caller tainted and the neighbours
  translated; `CheckBuild` on the result passes.
- **Reversal.** Low.

## D43. Flexible constructor bodies: the explicit call is found wherever it is (JEP 513)

- **Question.** `ctorCallOf` looked for `super(...)`/`this(...)` as the
  first statement. With statements before it (Java 25) the translator
  found no call, ran an implicit `super()` and the field initialisers
  first and then the statements, including the `super(...)`: silently
  wrong order, an initialiser block run twice for a `this(...)`
  delegation. (Found by the case, not by a diagnostic.)
- **Choice.** `ctorParts` splits the body into prologue, call and rest;
  the prologue's statements are emitted first, in a scope that the rest
  shares; then the call; then (unless it delegates) the field
  initialisers; then the rest. The fields a prologue assigns are struct
  fields, so a superclass constructor that calls an override sees them,
  and the initialisers of the class have not run when it does.
- **Evidence.** Measured, JDK 25: case `flexible_constructors` (a throw
  before `super`, a local, a field assigned before `super` and seen by
  an override called from the superclass constructor while an initialised
  field is still null, `this(...)` with a computed argument, try/for/switch
  in a prologue, an inner class using the enclosing instance in the
  prologue, a generic class).
- **Reversal.** None needed.

## D44. Compact source files, instance main, module imports, Markdown comments

- **Choice.** Nothing was needed in the translator for module imports
  (`import module java.base;`, a compile-time matter) and Markdown
  documentation comments (`///`): javac resolves the first and discards
  the second. A compact source file (JEP 512) is a class of the unnamed
  package that javac names after the file; it is translated like any
  class. The one defect: a class of the unnamed package was written to
  `__Name.go`, which `go build` ignores (a leading underscore); it is
  now `unnamed_package__Name.go`. An instance `main` is the launcher's
  business (the generated glue, and the test's entry file, create the
  instance and call it, in the launcher's order: static `main(String[])`,
  static `main()`, instance `main(String[])`, instance `main()`).
- **Evidence.** Measured, JDK 25: case `compact_source_file` (fields,
  methods, a record and an enum inside, a module import, `///` comments,
  an instance `main`).

## D45. Sequenced collections complete (Java 21)

- **Choice.** `rt/java/sequenced.go`: `LinkedHashSet` and `LinkedHashMap`
  get the sequenced methods (`putFirst` and `putLast` move an existing
  entry as `LinkedHashMap.afterNodeAccess` does, and a first-position
  insertion links at the head); the entry methods return the JDK's
  `NullableKeyValueHolder` copy that refuses `setValue` with "not
  supported"; `sequencedKeySet`, `sequencedValues` and
  `sequencedEntrySet` are live views, forward and reversed, whose
  `getFirst`, `removeFirst` and `reversed` act on the map;
  `reversed()` of a set and of a map are views that write through
  (`ReverseLinkedHashSetView`, `ReverseOrderLinkedHashMapView`);
  `TreeSet`/`SortedSet` get `getFirst`, `getLast`, `removeFirst`,
  `removeLast` and the `UnsupportedOperationException` of `addFirst`
  and `addLast`; `TreeMap.putFirst`/`putLast` throw it; `Deque.reversed()`
  is a view. The model has `SequencedCollection`, `SequencedSet` and
  `SequencedMap`; a call through them dispatches on the concrete kind and
  a kind with no implementation fails with `*java.NotTranslated`.
- **Residue.** `compute`, `merge` and `putIfAbsent` on the *reversed*
  map view insert where the base map would (the tail), not where the
  JDK's view does; `sequencedKeySet`/`sequencedValues`/
  `sequencedEntrySet` of a `TreeMap` and `Collections.unmodifiableSequenced*`
  are not modelled. Access-order `LinkedHashMap`s do not exist in the
  runtime.
- **Evidence.** Measured, JDK 21: case `sequenced_collections` (about 150
  results over lists, deques, linked sets and maps and their views,
  sorted sets and maps, the exceptions of empty ones).

## D46. Region time zones on Go's tz database, for the ids shown equal to the JDK's — **review first**

- **Question.** D38 refused `ZoneId.of("Europe/Paris")`. A service that
  keeps its users' zones needs them. The brief allowed Go's embedded
  database (`time/tzdata`) only on proof that offsets match the JVM's
  across at least 40 zones, before 1970, around every kind of transition
  and far in the future.
- **Versions.** The JDK 21.0.13.1 and 25.0.5.1 used here both carry tz
  database **2026f** (`ZoneRulesProvider.getVersions`); the Go 1.27.4
  that builds the runtime carries **2026c** (`lib/time/update.bash`).
  They differ, so the claim could have failed.
- **Evidence (measured).** `rt/java/gen/zones/Gen.java` wrote, for all
  604 zones of each JDK, the offset before the first transition, every
  transition up to 2100-01-01, and seven windows of years far in the future
  (2100-2104, 2200-2203, 2500-2503, 2999-3002, 9996-9999, 99998-100001,
  999999-1000002), where the JDK computes from recurring rules: JDK 21
  and JDK 25 gave identical data (diff, 604 zones). `rt/java/gen/zones/verify`
  compared that with Go's offset function: Go's zone periods are walked
  to 2030 and compared transition by transition (every historical change,
  every LMT, the 1920s double summer times, Apia's skipped day), and from 2030 on, because
  Go's `ZoneBounds` stops advancing at some year boundaries after 2040,
  the offset is compared at every JDK transition (and one second before
  it) and every second day to 2100 and in each window. **591 of 604 zones
  agree; the 13 that do not are the JDK's `SystemV/*` aliases, which Go
  does not have.** No zone Go has differs from the JDK's in any compared
  instant (so 2026c and 2026f carry the same offsets for them). The
  committed `rt/java/testdata/zones/sample.txt` (66 zones: UTC family,
  `Etc/GMT+5`, Europe, the Americas, Asia including +5:30, +5:45, Tehran and
  Jerusalem, Australia with Adelaide's +9:30, Lord Howe's half hour and
  Eucla's +8:45, Pacific including Chatham, Apia, Kiritimati and Tonga,
  Africa including Cairo and Casablanca's negative saving, Dublin's negative
  saving, Troll, the Azores) is checked by `TestZoneRulesAgainstJDK` on every
  run (34 million comparisons): offsets at and before every transition,
  every second day to 2100, and the windows.
- **Choice.** `ZoneId.of` accepts exactly the 591 ids in
  `zoneIDsVerified` (generated by `verify` into `zone_ids.go`, with the
  JDK and Go versions and the counts in its header). The 13 others are in
  `zoneIDsJDKOnly`: a constant one is a translation diagnostic, any other
  throws `UnsupportedOperationException`; an id the JDK does not have
  throws the JDK's `ZoneRulesException` ("Unknown time-zone ID: x") and a
  malformed one its `DateTimeException`. Rules for an id enter the list
  only by running `verify` again.
- **What is and is not modelled.** `ZoneId` (`getId`, `getRules`),
  `ZoneRules.getOffset(Instant)` and `isFixedOffset`, `ZonedDateTime`
  (`of`, `ofInstant`, `now`, `parse`, arithmetic with the JDK's rule that
  date-based units move the local time and time-based ones the instant,
  `withZoneSameInstant`, `withZoneSameLocal`, comparison, equality, hash,
  `toString`, `format` with the local-time letters, `until`/`between`),
  `LocalDate.atStartOfDay(ZoneId)`, `Instant.atZone`,
  `LocalDateTime.atZone`, `Clock`. Gaps and overlaps resolve as
  `ZonedDateTime.ofLocal` does (a gap moves forward by its length, an
  overlap takes the earlier offset unless the previous one is still
  valid). **Not modelled:** `DateTimeFormatter` pattern letters `z v V O
  X x Z` and the zone display names (the localised names need CLDR),
  `ZoneRules` transitions and `isDaylightSavings`/`getStandardOffset`
  (Go does not expose the standard offset), `ZoneId.getAvailableZoneIds`,
  `ZoneId.SHORT_IDS`, `getDisplayName`.
- **Evidence for the semantics.** Measured, JDK 21: case `zoned_datetime`
  (offsets of 11 zones at 14 instants from 1850 to 9999 including LMT
  before 1970; gaps in Paris, New York, Lord Howe, Apia and Cairo's
  skipped midnight; overlaps in Paris, New York, Lord Howe and Dublin;
  `plusHours` and `plusDays` over a change; 23- and 25-hour days;
  `atStartOfDay` over a skipped midnight; conversions; ordering, equality
  and the hash; parse including an offset that contradicts the zone; the
  exceptions of `ZoneId.of`).
- **Residue.** Go's tz database can be older than the JDK's: a zone
  whose rules the JDK's newer version changed after 2026c would differ.
  Today none does for any compared instant; the check is `verify`, to be
  run when either side is updated.
- **Reversal.** Low: delete `zone_ids.go`'s accepting entries.

## D47. The other JDK members of the pilot's list (item 5)

- **Modelled with recorded cases** (`jdk_additions`, JDK 21 unless
  noted): `Locale` (`of`, the constants, `toString`, `toLanguageTag` for a
  language and a region, `equals`, `hashCode`, `getLanguage`, `getCountry`;
  not variants, scripts or extensions: a language or region that is not
  well formed makes `toLanguageTag` throw rather than guess) and
  `String.toLowerCase(Locale)`/`toUpperCase(Locale)` (a `tr`, `az` or
  `lt` locale throws `UnsupportedOperationException`: D34's residue);
  `Base64` (the basic and URL encoders, `withoutPadding`, `encode`,
  `encodeToString`, the decoders, with the JDK's messages for 15 malformed
  inputs; the MIME variants are not modelled); `SecureRandom` (the
  constructor and `nextBytes`: the entropy is the operating system's);
  `Properties` (`load(InputStream)` with the JDK's line reader and escape
  rules, `getProperty`, `setProperty`, `size`), `InputStream` and
  `ByteArrayInputStream`, `Class.getClassLoader` and
  `ClassLoader.getResourceAsStream` (the generator registers the
  resources the application ships with `java.RegisterResource`; none
  registered is null); `CopyOnWriteArraySet` (snapshot iterators that
  cannot remove); `LinkedBlockingQueue` (`put`, `take`, timed `offer` and
  `poll`, `add`'s `IllegalStateException`, `drainTo`, interruption); a
  `ThreadFactory` for `Executors.newFixedThreadPool`,
  `newSingleThreadExecutor`, `newCachedThreadPool` and
  `newSingleThreadScheduledExecutor`; `ScheduledExecutorService`
  (`schedule`, `scheduleAtFixedRate`, `scheduleWithFixedDelay`, the
  `ScheduledFuture`, the shutdown policies: `shutdown` cancels periodic
  tasks and lets delayed ones run, `shutdownNow` returns the queued ones
  uncancelled); `ChronoField` through `get` and `getLong` of `LocalTime`,
  `LocalDate` and `LocalDateTime`; `Instant.MAX`, `Instant.MIN`,
  `Instant.plus`/`minus(TemporalAmount)` for a `Duration` and a `Period`
  (with the `UnsupportedTemporalTypeException` for months and years);
  `Clock` (`systemUTC`, `system`, `fixed`, `instant`, `millis`, `withZone`,
  `Instant.now(Clock)` and the others); `Arrays.equals` for `byte[]`,
  `short[]` and `boolean[]` (a gap the case found).
- **Left unmodelled, so a diagnostic** (the reasons): `java.net.http.*`
  (`HttpClient`, `HttpRequest`, `HttpResponse`: network I/O that no
  recorded case can decide, and the framework packs, not the JDK model,
  are where a service's outbound HTTP belongs); `java.net.URL` (it arrives
  from the OIDC pack's `getIssuer()`, whose Go type the pack decides;
  `URL`'s own parsing and `openConnection` are I/O); `CopyOnWriteArrayList`,
  `ConcurrentLinkedQueue`, the other blocking queues, `ForkJoinPool`
  scheduling (the pilot does not use them; D12's list stays).
- **Residue.** `LinkedBlockingQueue` implements the runtime's `Queue`,
  which is its `Deque` interface, so `instanceof Deque` is true for one
  and the deque-only methods throw `UnsupportedOperationException`;
  `ScheduledThreadPoolExecutor`'s class name and `toString` are the plain
  pool's.

## D48. Gatherers and ScopedValue

- **Choice.** The built-in gatherers (`windowFixed`, `windowSliding`,
  `fold`, `scan`) and `Gatherer.andThen` are encoded as stream
  transformers over the runtime's pull-based `Stream`, lazy as the JDK's
  (an infinite stream through `windowFixed` and `limit`); windows are
  immutable lists that allow nulls; `Stream.gather`. A gatherer someone
  writes (`Gatherer.of`, `ofSequential`, an `Integrator` and a
  `Downstream`) and `Gatherers.mapConcurrent` (virtual threads, results
  in order, which no recorded case can pin down) are diagnostics.
  `ScopedValue` keeps its bindings on the logical-thread token: `where`,
  `run`, `call`, `get`, `isBound`, `orElse`, `orElseThrow`, the nested
  rebinding of a key, restoration when a body throws, no inheritance by a
  thread or an executor worker (structured concurrency, which Java 25 has
  in preview, is not modelled).
- **Evidence.** Measured, JDK 25: case `gatherers_scoped_values`
  (window sizes, short and empty streams, nulls in a window, fold of an
  empty stream, scan, `andThen`, laziness with `peek`, the exceptions;
  bindings nested three deep, a throw, `Carrier.get`, null bindings,
  another thread and an executor not seeing the binding, a lambda that
  outlives its scope); refusal program `gatherer_custom`.

## D49. Cases carry the Java release they need; the base is JDK 21

- **Choice.** A case or refusal program that needs Java 22 to 25 has a
  file `release.txt` (the number). The recorder (`record`) records the
  base cases on JDK 21 (it refuses a JDK that is not 21: the corpus is the
  JDK 21 oracle, and `java_home` on this machine answers 24 by default)
  with `--release 21`, and a case with a newer release on
  `$JAGO_JAVA25_HOME` with `--release <n>`. `TestDifferential` and
  `TestRefusals` group by release, compile each group with its JDK's
  javac for the front end, and skip the newer cases with a message when the
  variable is not set. `JAGO_JAVA25_HOME` is never a path in committed
  code. `mainclass.txt` names the class of a compact source file.
- **Evidence.** All 131 existing cases re-recorded on JDK 21 with `--release
  21`: 0 changed. `record -on25` runs them on JDK 25 (compiled by JDK 21):
  see D50.

## D50. JDK 21 against JDK 25: what the 131 recorded cases show (measured)

`record -on25` compiled the 131 cases with JDK 21's javac and ran the
classes on JDK 25.0.5.1: **129 print what JDK 21 printed; two differ.**

- `concurrent_hashmap`: the order of a `ConcurrentHashMap` built by the
  copy constructor and by `putAll` changed in JDK 25 (JDK 22 made the copy
  constructor `this(m.size())` and `putAll` presize only when the table
  exists: `tryPresize(size() + m.size())`, from the two sources). The
  runtime reproduces JDK 21's order. **A service that runs on JDK 25 and
  prints such a map sees the other order**: a known difference (listed in
  the README), not repaired because the corpus is the JDK 21 oracle and
  one runtime cannot have both. The pilot runs JDK 25.
- `string_case_mapping`: the JDK 25 `String` and `Character` case mappings
  are Unicode 16's, the JDK 21's Unicode 15's (up 1,552 against 1,525,
  down 1,460 against 1,433: 27 more characters of each; the
  expansions are the same 102). The runtime's tables are JDK 21's (D34).
  A character added in Unicode 16 (for example U+A7DC's lower case)
  differs. Listed as a known difference.
- The JDK 25 `javac` merges the cases of a record-pattern switch differently
  from JDK 21's (D41); that is a compiler difference and the reason for
  the refusal, not a runtime one.

## D51. Symbols names the fields

- **Choice.** `ClassSymbol.Embed` (the embedded Go type) and
  `ClassSymbol.Fields` (`FieldSymbol`: Java name, Go name, Go type,
  descriptor, static, final, and for a static field the `_ref` function)
  are additions, so the generator can read the names instead of parsing the
  emitted Go. Instance fields come in declaration order, then static ones.
  `TestSymbolsFields` compares them with the emitted structs of eleven cases.

## D52. A `time-zone` refusal now means "the JDK has it and the runtime does not"

- **Choice.** D38's refusal of every constant region id is replaced (D46)
  by the refusal of a constant id in `zoneIDsJDKOnly`; the diagnostics of
  the programs `zone_regions` and the reviewer's `zone_conversions_reviewer`
  were updated in their own commit with the reason (the programs are
  unchanged).

# Third round (after the second review, J29)

## D53. A class's initialisation initialises its superinterfaces that declare concrete methods (round 2, `r2_clinit_order`)

- **Question.** Initialising `C implements IB extends IA`, where `IA`
  declares a default method, ran `C`'s static initialiser and not
  `IA`'s. Which interfaces does a class's initialisation initialise,
  and in which order?
- **Choice.** HotSpot's order, which is JLS 12.4.2 step 7: the
  superclass first; then, for each interface the class directly
  implements, left to right, that interface's superinterfaces first
  (depth first, only when one of them declares a concrete method), then
  the interface itself if it declares a concrete instance method. A
  "concrete instance method" is a default method or a private instance
  method: the JLS says "default method"; HotSpot counts private
  instance methods too (`declares_nonstatic_concrete_methods`), and
  the JVM printed `P7 A7` for an interface whose only concrete method is
  private. The interfaces of the superclass are the superclass's
  initialisation's business. A class with no static initialiser of its
  own gets an initialiser when its superclass or such an interface has
  one, so that `new C()` and `C.m()` trigger them.
- **Evidence.** Measured: the case `clinit_matrix` (15 scenarios: a
  plain interface, a default, a sub-interface with and without its own
  default, several interfaces left to right with one reached twice, a
  static-only interface, a private instance method, an abstract-only
  interface, a three-level superclass chain with an interface at each
  level, classes with no initialiser between the class and the
  interface, an interface through the superclass and directly, a
  static method as the trigger, an interface's own static method,
  field read and sub-interface field read, constants that trigger
  nothing, an interface initialised before its class) and the
  reviewer's `r2_clinit_order`, both recorded on JDK 21. On the commit
  before this one the matrix differs on six scenarios.

## D54. Array classes are classes; JDK classes answer from a table the JDK wrote (round 2, `r2_model_lang`)

- **Question.** `String[].class` was registered as a plain class named
  `[Ljava.lang.String;` with the simple name `String;`, so `isArray`
  was false. Looking for the other members of `Class` on other shapes
  found more: `List.class.isInterface()` was false (every JDK class
  literal was a `KindClass`), `String.class.getSuperclass()` was null,
  and `getEnumConstants` handed out the enum's base struct for a
  constant with a body, so its `toString` override was lost.
- **Choice.** An array class has its component class: name, simple
  name, type name, canonical name, `isArray`, `getSuperclass`
  (`Object`), `isInstance` and `cast` by the components (a reference
  array is an `Object[]`; primitive arrays only themselves). What a JDK
  class is (interface, enum, record, class), its superclass and all its
  interfaces come from `jdk_classes.go`, written by
  `rt/java/gen/classes/Gen.java` on JDK 21 from the classes the model
  and the runtime name (`names.txt`) and their supertypes. A question
  the table cannot answer (`isInstance` of a JDK interface on an
  application object, whose interfaces the runtime does not record, or
  a class missing from the table) throws `UnsupportedOperationException`
  instead of answering false. A local class has no canonical name.
- **Evidence.** Measured: the case `class_literals` (every modelled
  `Class` member on 23 classes: arrays of a JDK class, of primitives,
  two-dimensional, of application classes, records, enums, an
  interface and a local class; primitives and `void`; JDK and
  application classes; an anonymous class and an enum constant body;
  `getClass()` of arrays; `isInstance`/`cast` across array and class
  pairs) and `r2_model_lang`.

## D55. The JDK library is held to generated traces, not to cases somebody thought of (J29)

- **Question.** Each review that wrote sixty programs found a dozen new
  differences in `rt/java`. How is the library's behaviour shown to be
  the JVM's?
- **Choice.** For each family of the library (lists, maps and sets, the
  concurrent collections, queues, `Formatter`, `java.time`,
  `BigDecimal`, strings, `Math`, the utilities, streams, regex) a
  **generator**: a Java program under `testdata/gen/<family>` that, from
  a seed (SplitMix64 in plain `long` arithmetic, `gen/common/Rng.java`),
  performs a long sequence of operations on the real JDK classes and
  prints a trace: each operation with its arguments, what it returned
  or the class and message of what it threw, and the state after it
  (`gen/common/Out.java`). `record -gen` runs it on JDK 21 with the
  seeds of `seeds.txt` and commits the traces gzipped with their SHA-256
  in `DIGESTS`; with `JAGO_JAVA25_HOME` it also runs the same classes on
  JDK 25, records that digest, and keeps the JDK 25 trace where it
  differs. `record -gen-check` regenerates into a temporary directory
  and compares digests, so a reviewer can show the committed traces are
  what the JVM prints. `TestGenerators` **translates the same program**
  with the translator, builds it and compares its trace line by line,
  reporting the first divergence and the operation it belongs to.
  Translating the generator (rather than replaying the trace through a
  hand-written Go driver) means the runtime is reached through exactly
  the model templates translated code uses, and that a member the model
  lacks or a construct the translator refuses fails the test.
- **Why not a replay driver.** A Go driver written by hand would be a
  second implementation of the model's templates, and agreement between
  it and the runtime would be agreement between two things this piece
  wrote.
- **The JVM's own nondeterminism is kept out of traces.** Identity hash
  codes are never printed (an `unmodifiableCollection`'s `hashCode`
  prints whether it is stable); the recorder runs with
  `-XX:-OmitStackTraceInFastThrow`, because HotSpot otherwise throws a
  preallocated exception with a null message once a site has thrown
  often enough in compiled code (measured: `List.copyOf(...).get(1)`
  printed `ArrayIndexOutOfBoundsException: null` after warm-up). That
  HotSpot behaviour is a Known difference a program cannot rely on.

## D56. The lists follow the JDK's class structure (round 2, `r2_col_sublist_nest`, `r2_col_failfast`, `r2_col_listof_copyof`)

- **Question.** The list runtime was one slice-backed `listBase` shared
  by `ArrayList`, `LinkedList` and the immutable lists, a sub-list that
  copied its window and wrote it back, and a `viewList` of closures. The
  lists generator, on the runtime before this change, diverged within
  the first 120 operations of each seed: `List.copyOf(null)`'s message
  (the reviewer's `r2_col_listof_copyof`), an iterator of a `LinkedList`
  failing where the JVM's does not, a list iterator of an unmodifiable
  list, `removeFirst` of an empty immutable list. Patch each, or change
  the structure?
- **Choice.** The structure, because what a program observes (which
  exception with which message, whether an iterator fails fast, what a
  view writes through, how many comparisons a sort makes) is decided by
  which JDK class implements which method. `absList` is
  `AbstractCollection` and `AbstractList` with the `Collection`, `List`
  and `Iterable` defaults, calling the other methods through `self` so a
  subclass's override runs, as in Java; `ArrayList` (with its `SubList`,
  `Itr` and `ListItr`), `LinkedList` (nodes, its `ListItr`, the deque
  methods and `ReverseOrderLinkedListView`), `AbstractList.SubList` and
  `RandomAccessSubList`, `Arrays$ArrayList` and `ArrayItr`,
  `ImmutableCollections.List12`, `ListN` and `SubList`, the
  `Collections` lists (`EmptyList`, `SingletonList`, `CopiesList`,
  `UnmodifiableList` and its random-access form) and
  `ReverseOrderListView` each override what their JDK class overrides,
  with the JDK's messages. Sorting is the JDK's `TimSort` and
  `ComparableTimSort` (`timsort.go`), comparison for comparison, with the
  receiver expression of each comparison site so that a null element
  gives the JVM's message (`"a[runHi]"`, `"pivot"`, `"midVal"`, `"next"`,
  `"c2"`), measured. `ListIterator` is an interface now; `LinkedList`'s
  static Go type is `LinkedListType` (a `LinkedList` or the reversed view
  that extends it in Java). `ArrayDeque` keeps the old storage until the
  queues' generator reaches it.
- **Found by the generator and fixed, beyond the reviewer's:**
  `List.of(x).reversed()` is a non-modifiable view whose
  `removeFirst`/`removeLast` delegate without checking (an empty base
  throws `NoSuchElementException`); `ReverseOrderListView`'s add-range
  message has a comma; `Collections.unmodifiableList(x).iterator()` is
  `x.iterator()` wrapped, not a list iterator; the null messages of
  `unmodifiableList` and `unmodifiableCollection` name
  `java.util.List.getClass()` and `java.util.Collection.getClass()`;
  `unmodifiableCollection` keeps the identity hash and returns an
  existing wrapper unchanged; `nCopies(n).get` is `Objects.checkIndex`.
- **Also fixed:** `Collections.reverse`, `rotate`, `fill`,
  `binarySearch`, `disjoint`, `max`, `min` follow the JDK's algorithms
  (random-access thresholds included).

## D57. The array javac makes for varargs has the instantiated element type (round 2, `r2_col_aslist_mut`)

- **Question.** `Arrays.asList("p", "q")` got an `Object[]` here and a
  `String[]` on the JVM, so `set` of an `Integer` succeeded here and threw
  `ArrayStoreException` there.
- **Choice.** When a template takes the varargs array raw (`$Nraw`), the
  array is created with the erasure of the parameter's instantiated type
  (javac's `T` for `asList`), as javac creates it. A type variable of the
  caller is erased to its bound, as javac erases it.
- **Evidence.** The reviewer's case and the lists generator (`Arrays.asList(literals)`
  then a raw `set` of an `Integer`), which found it unaided.

## D58. Default-deny by evidence: the coverage table

- **Question.** A member the generators never exercise has no evidence
  behind it. Which modelled JDK members may stay?
- **Choice.** `TestJDKCoverage` translates every generator with
  `Args.Cover` (each translated method records its first execution,
  `java.CoverMethod`, to the file `JAGO_COVER_OUT` names), runs every
  seed, and counts a member as exercised by a generator when a method
  whose body resolved it (`Result.Uses`) ran and the generator agreed with
  the JVM on every seed. It adds the members each corpus case resolves.
  A member is kept when (`gen`) a generator exercised it; (`case-noargs`)
  a case uses it and it takes no arguments; (`case`) a case uses it and
  no generator family claims its type (`scope.txt`); or (`pack`) a pack
  needs it and nothing covers it yet (`testdata/gen/pack-uses.txt`, for
  the architect). Every other member is removed from the model. The
  table is `packs/models/jdk-coverage.tsv`, written with
  `JAGO_WRITE_COVERAGE=1` and compared otherwise; the test fails while
  any modelled member has no evidence.
- **Granularity.** Uses are recorded per Java method, so a generator
  keeps each operation in a method of its own or in a switch whose
  cases are all reached (the generators print every operation; a case
  that never runs leaves its members unexercised only if no other
  executed method uses them). A lambda's uses count with the method that
  writes it.
- **Why the case rule is narrow.** A case is one program somebody thought
  of; for a member with arguments in a family a generator answers for,
  that is the evidence J29 says is not enough.

## D59. Lists, second pass (8 seeds × 5,000 operations)

- **Found and fixed.** `ArrayList` keeps the JDK's capacity (ten on the
  first add of `new ArrayList()`, then half again, `ensureCapacity`'s
  minimum otherwise): a sub-list whose root shrank reads `null` past the
  size within the capacity and then fails fast, as the JVM does, where a
  slice of exactly the size threw `ArrayIndexOutOfBoundsException`.
  `Collections.reverseOrder` unwraps by identity as the JDK does
  (`reverseOrder(reverseOrder())` is natural order, so a null element is
  reported as `"c1"`); comparators are Go funcs, so the runtime's own are
  package variables and a reversed comparator is found by its closure's
  address (`comparators.go`, with a weak pointer so a reused address is
  not mistaken for it). A reversed view's `toArray(T[])` stores as its
  base does (`ArraysSupport.toArrayReversed`).
- **Before the fixes.** 60 exploratory seeds of 1,500 operations against
  the commit before this work (`ed23e96a`): every seed diverged, most in
  the first 100 operations. The first divergences include the reviewer's
  `r2_col_aslist_mut` (seeds 128, 136), `r2_col_listof_copyof` (151),
  `r2_col_failfast` (137, 146) and stale nested sub-lists (110, 152),
  and 20 other kinds: NullPointerException messages of `addAll`,
  `containsAll`, `new LinkedList(null)`, `Collections.max/min`, sorting;
  `removeIf`/`removeAll` of `nCopies`/`emptyList`/`singletonList`;
  `emptyList().sort`; `removeFirst` of empty unmodifiable lists; index
  messages of `List.of`; iterators failing fast or not.

## D60. Arguments that select a behaviour the runtime lacks are refused when constant (round 2: D39, `r2_time_pattern_opt`)

- **Question.** `new ReentrantLock(true)` dropped the fairness argument;
  a constant `DateTimeFormatter` pattern with a letter or section the
  runtime does not implement threw `UnsupportedOperationException` at
  run time. The reviewer judged both silent or avoidable.
- **Choice.** `constargs.go` holds the members whose arguments are
  checked where they are written. The fairness argument of
  `ReentrantLock(boolean)`, `ReentrantReadWriteLock(boolean)` and
  `Semaphore(int, boolean)` must be the constant `false`, or the call
  is an `unsupported-construct: fair-lock` diagnostic (a non-constant
  argument is refused too: the runtime cannot honour `true` when it
  comes). A constant `ofPattern` pattern that the runtime's pattern
  compiler would refuse is an `unsupported-construct: time-pattern`
  diagnostic naming the letter or section; a pattern computed at run
  time still throws `UnsupportedOperationException` when it is built,
  which the translator cannot predict (a Known difference of the loud
  kind).
- **Evidence.** Refusal programs `fair_locks` (six refused constructions,
  seven accepted) and the reviewer's `r2_time_pattern_opt` (three
  patterns, three diagnostics).

## D61. The default locale is an input of the service (round 2: case mapping is root-locale only)

- **Question.** On the JVM the no-argument `toLowerCase` of `"I"` is `"ı"`
  under `-Duser.language=tr` (measured by the reviewer); the runtime
  mapped as the root locale whatever the default.
- **Choice.** A converted service is given its default locale as
  `JAGO_USER_LANGUAGE` and `JAGO_USER_COUNTRY` (the counterparts of
  `-Duser.language` and `-Duser.country`; unset is `en`, the locale the
  oracle records in). The runtime implements the English behaviour; under
  another default the members that consult it throw
  `UnsupportedOperationException` instead of answering in English: the
  no-argument `toLowerCase`/`toUpperCase` under `tr`, `az` and `lt` (the
  only languages whose case mapping differs from the root locale's), and
  `String.format`, `formatted`, `printf`/`format` of `PrintStream` and
  `PrintWriter` and `DateTimeFormatter.ofPattern(String)` under any
  language but English. Translated code calls them through
  `StringToLowerCaseDefault` and friends; the root-locale functions the
  packs call are unchanged.
- **Why not implement Turkish.** Nothing in the corpora or the pilots
  runs under another locale; refusing loudly costs nothing until one
  does, and implementing it is a table recorded from the JDK as
  `unicase` is.
- **Evidence.** `TestDefaultLocaleIsHonoured` (rt/java): unset and `en`
  answer, `tr` and `lt` throw for both, `de` throws for formatting only.

## D62. instanceof of a JDK type whose Go type others share is answered from what the JDK says each class implements

- **Question.** The maps generator took another branch than the JVM at
  `x instanceof SequencedSet` for a `HashSet`. `java.Set` has the same
  method set as `java.Collection`, so `list instanceof Set` was true in
  Go, and likewise every collection was a `SequencedCollection`, every
  set a `SequencedSet`, every map a `SequencedMap`, an `EnumSet` (a
  `*TreeSet` in Go) a `SortedSet`.
- **Choice.** The model gives those types an `is:` predicate
  (`IsSet`, `IsSequencedCollection`, `IsSequencedSet`, `IsSequencedMap`,
  `IsSortedSet`, `IsNavigableSet`, `IsSortedMap`, `IsNavigableMap`,
  `IsTreeMap`, `IsTreeSet`, `IsEnumMap`, `IsEnumSet`, `IsQueue`,
  `IsDeque`), answered by `Class.isAssignableFrom` over the object's
  class: for a JDK class from the table the JDK wrote (D54), for an
  application class from its superclasses and the interfaces it
  declares, which the translator now records on its class object
  (`.Interfaces(...)`). What the runtime cannot answer throws.
- **Also.** The translator records `implements Comparable<itself>`
  (`.ComparableSelf()`), which HashMap's tree bins order keys by
  (`comparableClassFor`).

## D63. Maps and sets follow the JDK's classes (family 2)

- **Question.** The maps generator diverged in its first dozen
  operations of every seed on the runtime before this work: tree bins
  (a bin of eight colliding keys in a table of 64 is a red-black tree
  whose root moves to the front of the bin), `TreeMap` comparing with
  the existing key as the receiver, live entries where the JDK hands out
  snapshots, `Collections.singletonMap(k, v).remove(other)` throwing,
  `Map.of`/`Set.of` and the `Collections` maps and sets backed by a
  read-only `LinkedHashMap`, `EnumMap`/`EnumSet` built on `TreeMap`.
- **Choice.** As for the lists (D56): the JDK's classes, each with what
  its class overrides. `HashMap` keeps its table (already the JDK's) and
  gains tree bins (`hashmap_tree.go`, a port of `TreeNode`: treeify,
  `putTreeVal`, `removeTreeNode`, `split`, `untreeify`, the balancing,
  new node objects when a bin changes form, an iterator's remove by the
  node's stored hash). `TreeMap` is the JDK's red-black tree with
  `buildFromSorted` (its shape is observable: `deleteEntry` copies a
  successor's key into the node an old entry object still refers to),
  `NavigableSubMap` (ascending and descending, fences, `tooLow`,
  `tooHigh`, the entry-set view's cached size), `KeySet`, `Values`,
  `EntrySet`, snapshot entries (`SimpleImmutableEntry`) from navigation,
  the key cast to `Comparable` before any lookup; `TreeSet` over any of
  them. `EnumMap` (values by ordinal, the `NULL` mask, iterators that are
  not fail-fast, entries that detach) and `RegularEnumSet` (a bit
  vector). `ImmutableCollections.Set12`/`SetN`/`Map1`/`MapN` with their
  null and duplicate checks and messages; `Collections.emptySet`,
  `singleton`, `emptyMap`, `singletonMap` as their classes;
  `AbstractMap.equals` catching `ClassCastException` and
  `NullPointerException`; `AbstractCollection.toString` and
  `AbstractMap.toString` through the iterator (a sub-map's `isEmpty`
  compares with the other receiver); `AbstractSet.removeAll` iterating
  the smaller side; `LinkedHashMap`'s own `Linked*` views and its
  reversed view's `put` going to the base's `put`; the SequencedMap
  defaults for sorted maps.
- **The generator.** Keys include strings with equal hash codes, a key
  class whose hash collides by design (enough of them to make tree
  bins), integers and null; a key class implementing
  `Comparable<itself>`. The JVM salts `Map.of`/`Set.of`'s iteration
  order per run and hashes enum constants by identity, so the generator
  never prints what depends on either (it prints those maps sorted,
  passes only ordered collections as arguments, keeps enum keys out of
  hashed collections, and prints only whether such a hash code is
  stable); a second JVM recording gives the same bytes (`record
  -gen-check`).
- **Known difference kept.** `Map.of` and `Set.of` iterate in argument
  order here and in a salted order on the JVM, which differs between JVM
  runs: no program can rely on it.

## D64. Maps, second pass (8 seeds × 5,000 operations, access order)

- **Added.** `new LinkedHashMap(int, float, boolean)`: in access order,
  `get`, `getOrDefault`, `compute*`, `merge` and `replace` on an existing
  entry move it to the end and count as a modification, as
  `afterNodeAccess` does. `Map.entry` is a `KeyValueHolder`; `Map.ofEntries`
  and `Map.copyOf` are exercised.
- **Found and fixed.** `new HashSet(Collection)` and `new
  LinkedHashSet(Collection)` size their table by
  `HashMap.newHashMap(max(n, 12))` (JDK 19 and later), which decides the
  bucket order; `Collections.reverseOrder()` and natural order cast both
  arguments to `Comparable` before comparing; a `LinkedHashMap` entry set's
  `contains` finds the node without an access move; the reversed view's
  `equals` and `hashCode` are the base map's (measured: comparing the view
  of an access-ordered map with itself is a
  `ConcurrentModificationException` on the JVM).
- **Streams of collections bind late.** A collection's stream asks for the
  iterator and then the size at the terminal operation (the JDK's
  `IteratorSpliterator`); the key and entry sets of a sorted sub-map are
  not `SIZED`, so `count()` traverses them (and compares, and throws, as
  the JVM does).

## D65. The concurrent collections in single-threaded use (family 3); ConcurrentHashMap iteration is named, not matched

- **Question.** The round 2 reviewer's `r2_cc_chm` put new keys during an
  entry-set iteration: the JVM's iterator visited three, the runtime's two.
  The JVM's `Traverser` reads the live table (a key added ahead of it is
  visited, a resize is followed through the forwarding nodes); the
  runtime's iterates a snapshot. Match it, or name it?
- **Choice.** Name it. The specification promises only weak consistency,
  the order a thread sees depends on where in the table its keys land
  relative to the traversal, and the reviewer judged it acceptable once
  named. The concurrent generator therefore never modifies a
  `ConcurrentHashMap` or a `LinkedBlockingQueue` while one of their
  iterators is live, except through that iterator; everything else is
  generated.
- **Found and fixed.** The null-key messages (`get`, `containsKey`,
  `getOrDefault`, `remove` name `key` from `key.hashCode()`; `compute*`,
  `merge`, `remove(k, v)` throw without a message); an iterator's
  `remove` after its element was removed; the views are
  `CollectionView`s (`keySet().add` unsupported, `newKeySet` adding with
  `TRUE`, a key or entry set equal to a set when each contains the other,
  `removeAll` iterating the view when the argument is a set larger than
  the table, entry `contains` by `get` and `remove` by `remove(k, v)`,
  value and entry `removeIf` over snapshots of the entries);
  `ConcurrentHashMap.equals` (each side's mappings in the other, nothing
  caught) and `hashCode`; `MapEntry.equals` refusing null keys and values.
- **Evidence.** The generator `concurrent` (8 seeds × 5,000 operations,
  `ConcurrentHashMap` with every map method and its views,
  `CopyOnWriteArraySet` with snapshot iterators across mutations,
  `LinkedBlockingQueue` with every non-waiting `BlockingQueue` method)
  agrees with JDK 21; the JVM side regenerates to the same bytes.

## D66. Queues (family 4); the JDK's sources as the behavioural reference

- **Question.** `ArrayDeque` ran on the old list storage. What it shows
  under modification during iteration depends on its circular array (an
  iterator notices a modification only when it meets a null slot) and on
  `delete` moving whichever side is shorter.
- **Choice.** `ArrayDeque` follows the JDK's class: the array of 16 + 1
  (or n + 1), growth by `oldCapacity + 2` below 64 and by half above,
  `delete`, `bulkRemove` with its two-finger compaction, `DeqIterator`
  and `DescendingIterator` with `postDelete` and `forEachRemaining`'s
  checks. `ReverseOrderDequeView`'s `offer` is the base's `offerFirst`;
  its `remove`, `removeAll`, `retainAll` and `removeIf` go through its own
  (descending) iterator; `Deque.removeFirstOccurrence` and
  `removeLastOccurrence` are each deque's own (`removeLastOccurrence(null)`
  is false).
- **`System.arraycopy`.** HotSpot checks a negative source index, then
  destination index, then length, then the last source and last
  destination index, and names the array `object array[n]` or `int[n]`
  (measured); the runtime said `for length n` and checked the length
  first. Fixed in `ArrayCopy` and `ArrayCopyAny`, and used by the deque so
  that a delete through a stale iterator throws what the JVM throws.
- **The JDK's sources.** From this family on, where the generator showed a
  difference whose cause was not evident, the behaviour was read in the
  JDK's own source (`lib/src.zip` of the JDK the traces are recorded
  on), and the Go written by hand to reproduce it, as `rt/java` always
  was. That is reading the specification's reference implementation, not
  translating it; J29's question (translating `java.util` from that
  source) remains the owner's.
- **Evidence.** The generator `queues` (8 seeds × 5,000 operations:
  `ArrayDeque`, `LinkedList` as a deque and a queue, reversed views, every
  `Queue` and `Deque` method, live ascending and descending iterators)
  agrees with JDK 21.

## D67. Formatter (family 5): the JDK's parser, checks and printers; Formattable; `%t` of a long

*Superseded by D89: the file is now written clean-room. The behaviour listed
below still holds; the claim that it follows the JDK's source does not.*

- **Question.** `String.format` ran on a hand-written approximation: its
  own scanner, a check table, Go's float formatting rounded half-up. The
  reviewers found `%x`/`%o` of a `BigInteger`, `%c` of an invalid code
  point, `%s` of a `Formattable` and the flag messages wrong
  (`r2_fmt_flags`, `r2_fmt_index_bad`, `r2_fmt_formattable`); the
  generator found every seed wrong within its first operations.
- **Choice.** `rt/java/format.go` follows JDK 21's `java.util.Formatter`
  (read in `lib/src.zip`, as D66): `parse` with the `FORMAT_SPECIFIER`
  expression (it can match only one way, so it is matched greedily) and
  the fast path for a one-letter conversion; the whole format is parsed
  before anything prints, with `FormatSpecifier`'s order of checks
  (index, duplicate flags, width, precision, conversion, then the
  conversion's checks); the messages quote `FormatSpecifier.toString`
  (flags in canonical order, then the index); integers through
  `localizedMagnitude` (zero padding counts the sign), `%o`/`%x` of a
  negative `BigInteger` signed, of a narrower box widened unsigned;
  `%c` of a `Byte`, `Short` or `Integer` checked with
  `IllegalFormatCodePointException`; `%e %f %g` through
  `FormattedFPDecimal` (the shortest decimal, as `Double.toString`,
  rounded half-up) and `%a` through `hexDouble`; `BigDecimal` through
  `BigDecimalLayout`; `%t` of a `TemporalAccessor` through its fields
  (an unsupported field is `IllegalFormatConversionException` naming the
  innermost conversion), of a `Long` or `Date` through a
  `GregorianCalendar` in the default zone (Julian before 15 October
  1582). `printf` writes each part as it is formatted, so a failure
  leaves the parts before it printed, as `PrintStream` does.
- **`Formattable` and `Formatter`.** `%s` and `%S` of a `Formattable`
  call its `formatTo` with the formatter, Formatter's own flag bits
  (including `^` and `<`), width and precision. `java.util.Formatter` is
  modelled for `new Formatter()`, `format` and `toString`.
- **Refused at run time.** `%tZ` of a region zone other than UTC and GMT,
  and of a `Long` or `Date` when the default zone is not UTC: the
  display name comes from the JDK's time-zone names, which jago does not
  carry (`UnsupportedOperationException`, named).
- **JDK 25.** The traces differ from JDK 21 in two places (measured, seeds
  1 to 8): `%tF` reads `YEAR` (not `YEAR_OF_ERA`) for ISO dates and its
  failure names `F`, not `Y`; and the new hand-written parser reports a
  different conversion for a `t` or `T` that no conversion follows. The
  runtime follows JDK 21; the JDK 25 traces are committed beside the
  JDK 21 ones.
- **Evidence.** The generator `format` (8 seeds × 4,000 operations, 18,500
  results and 13,400 exceptions: legal specifiers matched to their
  argument types, random specifiers over every conversion, flag, width,
  precision, index and date suffix, `Formattable`, `Formatter`) agrees
  with JDK 21, and so do 40 exploratory seeds (101 to 140). Before the
  fix (tree at ed23e96a, a variant without `Formatter`), all 20 seeds
  tried diverged: specifier text and flag order in messages, upper-case
  conversions in messages, the first bad flag instead of all, check
  order, `BigDecimal` `%e`/`%g`, `BigInteger` `%o`/`%x`, `%c` code
  points, `%t` of a long, partial `printf` output.
## D68. java.time (family 6): the JDK's classes ported; the default zone is an input

*The core types of `rt/java/time.go` (LocalDate, LocalTime, LocalDateTime,
Instant, Duration, Period, ZoneOffset, DayOfWeek, Month, ChronoUnit) are
superseded by D-time: they are written clean-room. The behaviour listed
below still holds; the claim that they are ported from the JDK's source
does not. `timefmt.go`, `time_fields.go`, `time_offset.go`, `time_parse.go`
and `zone.go` are not yet rewritten.*

- **Question.** `java.time` ran on a hand approximation: arithmetic
  without the JDK's range checks and overflow rules, units and fields
  the JDK supports answered as unsupported, `until`/`between` across
  types with made-up messages, and `DateTimeFormatter` as an ad-hoc
  pattern walker (its `toString` the pattern, its parsing a regex-like
  reader, its resolution a sketch of `Parsed`). The generator diverged
  on every seed within its first operations.
- **Choice.** `rt/java` follows JDK 21's sources (read in
  `lib/src.zip`, as D66): `LocalDate`, `LocalTime`, `LocalDateTime`,
  `Instant`, `Duration`, `Period`, `OffsetDateTime`, `ZonedDateTime`,
  `ZoneOffset`, `ZoneId.of`, `ChronoUnit` (with its durations, every
  unit including `CENTURIES` to `FOREVER`) and `ChronoField` (with its
  `ValueRange`s and `checkValidValue`/`checkValidIntValue` messages):
  `plusDays`' fast path then `Math.addExact` and `ofEpochDay`'s range
  check, `plusMonths`' unchecked long arithmetic, `plusWithOverflow`,
  the `minusX(Long.MIN_VALUE)` forms, `Instant.create`'s limits, the
  `Duration` constructors and `toString`, `Period`'s exact arithmetic,
  `until` per unit with `from(TemporalAccessor)` and its messages,
  `Duration.between`'s fallback, `TemporalAmount.addTo`, the
  `TemporalQueries`. `Duration.parse` and `Period.parse` match the
  classes' `PATTERN`s and number parsing (`time_parse.go`).
  `DateTimeFormatter` is a port of `DateTimeFormatterBuilder`'s
  pattern parsing (adjacent value parsing included), the
  printer-parsers jago needs (numbers with sign styles, reduced values,
  `NanosPrinterParser`, English text, literals, settings,
  `OffsetIdPrinterParser`, `InstantPrinterParser`, the zone-region
  prefix tree over the JDK's zone ids), the print and parse contexts
  with optional sections, and `Parsed` with `IsoChronology`'s
  resolution, `resolveTimeLenient`, the cross-checks and
  `DateTimeFormatter.parse`'s error wrapping. The ISO formatters,
  `Instant.toString` (ISO_INSTANT) and the `parse(CharSequence)`
  methods are built from the same builder.
- **Refused, named.** Pattern letters outside `uyDMLdQqEahKkHmsSn` and
  optional sections in `ofPattern` (constant ones at translation, D60);
  resolving aligned weeks; lenient text parsing; `Temporal`s other than
  the modelled ones; `Date.toString` in a default zone with rules.
- **The default zone.** `ZoneId.systemDefault`, `Clock.systemDefaultZone`
  and the no-argument `now()` methods use `DefaultZone`, which is now
  an input like the default locale (D61): `JAGO_USER_TIMEZONE`, unset
  the region `UTC` (what the JVM answers when started with
  `-Duser.timezone=UTC`; it was the offset `Z`, which printed `Z` where
  the JVM prints `UTC`).
- **Not matched, named.** `Parsed.toString` lists its fields in the
  order of a `HashMap` keyed by `ChronoField`, which follows identity
  hashes; jago lists them in `ChronoField` order, and the generator
  sorts them before printing (`sortParsedFields`). Where several parsed
  fields conflict, which one the JDK reports first follows the same
  order.
- **Evidence.** The generator `time` (8 seeds × 4,000 operations;
  27,549 results and 4,451 exceptions: `DateTimeException`,
  `UnsupportedTemporalTypeException`, `DateTimeParseException`,
  `ArithmeticException`, `IllegalArgumentException`,
  `ZoneRulesException`) agrees with JDK 21, and so do 50 exploratory
  seeds (101 to 150, 200,000 operations). It covers 470 of the 492
  modelled `java.time` members; the other 22 are constants. JDK 25's
  traces are identical to JDK 21's on all 8 seeds. Before the port (the
  tree at ed23e96a) all 20 seeds tried diverged within their first
  hundred operations; the first divergences were missing range and
  overflow checks (`plusDays`, `plusWeeks`, `minusMinutes`,
  `ZonedDateTime` and `OffsetDateTime` arithmetic, `now(Clock)` at the
  limits), `DateTimeFormatter.toString`, `Instant.parse` reporting a
  resolution error where the JDK reports a parse index, `until` on an
  incompatible temporal (message and the order of the unit check),
  `ChronoUnit.between` on `OffsetDateTime`, `ZoneOffset.ofTotalSeconds`'
  range, `Period.ofWeeks` overflow, the units above `DECADES`, and
  formatting an unsupported field (`Unsupported temporal` instead of
  `Unsupported field: X`). No round-2 reviewer finding about
  `java.time` was open at that tree (F6 and F7 of round 1,
  `r2_time_iso`, `r2_time_smart`, `r2_time_pattern_opt` were fixed in
  round 2); the hand cases `time_*`, `zoned_datetime`, `date_business`
  and the refusals `zone_regions`, `zone_conversions_reviewer`,
  `r2_time_pattern_opt` still pass.

## D69. BigDecimal and BigInteger (family 7): the JDK's division, scale checks and parsers

*The division, rounding and scale code described below is superseded by
D-bigdecimal: it is written clean-room. The behaviour listed still holds; the
claim that it is ported from the JDK's source does not.*

- **Question.** `BigDecimal` ran on `math/big` with Go-shaped
  algorithms: scales aligned by multiplying by 10^Δscale, division by
  one rational rounding, a hand-written parser. Which results and
  messages differ from the JDK's?
- **Choice.** The arithmetic stays on `math/big`; where a result, a
  scale or a message depends on the JDK's algorithm, the algorithm is
  ported from JDK 21's `BigDecimal` and `BigInteger` (read in
  `lib/src.zip`, as D66): `compareMagnitude` orders by adjusted
  exponent before matching scales; `divide(divisor, mc)` is the JDK's
  `divide(xs, xscale, ys, yscale, preferredScale, mc)` (the quotient at
  the scale that gives `mc.precision` digits, an exact one stripped
  toward the preferred scale, then `doRound`); `divide(divisor)` runs it
  at the JDK's precision with `UNNECESSARY`, any failure becoming the
  non-terminating message; `divideToIntegralValue`, `remainder` and
  `divideAndRemainder` follow the JDK's composition (so a remainder has
  the scale of `this - q × divisor`); `checkScale` saturates for a zero
  and throws `Underflow`/`Overflow` otherwise (multiply, pow,
  movePoint, scaleByPowerOfTen); `movePointLeft/Right(0)` of a negative
  scale goes through `setScale(0)`; `longValueExact` checks
  `fractionOnly`, then precision, then the long range; a zero divisor
  in `divide(divisor, scale, mode)` says `/ by zero` or `BigInteger
  divide by zero` as the JDK's long or BigInteger path would;
  `new BigDecimal(String)` is the JDK's char parser (any Unicode decimal
  digit, the compact path's per-character message for 18 characters or
  fewer, `parseExp`'s messages); `new BigInteger(String, radix)` parses
  in `digitsPerInt` groups and names the bad group, `toString(radix)`
  falls back to radix 10.
- **Not generated.** `MathContext.hashCode` adds the identity hash of
  its `RoundingMode` (an enum), so it differs between JVM runs; it is
  removed from the model.
- **JDK 25.** `BigDecimal.valueOf(NaN or ±Infinity)` says `Infinite or
  NaN` on JDK 25 and the parser's message on JDK 21 (measured, 20 cases
  in seeds 1 to 8); the runtime follows JDK 21. Nothing else differs.
- **Evidence.** The generator `bignum` (8 seeds × 4,000 operations,
  27,800 results and 4,200 exceptions; values of every size and scale,
  every operation under every rounding mode and precisions 0 to 80,
  conversions, parsing, extreme scales) agrees with JDK 21, and so do 40
  exploratory seeds (101 to 140). It found nine kinds of divergence in
  the tree before this decision (a stall in `compareTo` across scales
  2^32 apart, remainder scales, Unicode digits, radix panics,
  `movePoint(0)`, `valueOf(Infinity)`'s message, `longValueExact`'s
  order of checks, zero-value scale saturation, `MathContext.hashCode`).
  On the base tree (ed23e96a) every seed stalls before its first
  output. The round-2 review had no BigDecimal finding.
||||||| parent of ed6d59bc (internal/translate: the time generator (family 6): 8 seeds x 4,000 operations over every modelled java.time member, JDK 21 and 25 traces; D68)

## D70. Strings and Character (family 8): the JDK's Unicode data, decoder and comparisons

- **Question.** `Character` answered from Go's `unicode` package, which is
  Unicode 17.0 on this toolchain; JDK 21 is Unicode 15.0 (JDK 25, 16.0).
  `getNumericValue` was `digit(c, 36)`. `new String(bytes, UTF_8)` used
  Go's replacement of invalid runs. Which other String, StringBuilder and
  Character behaviours differ?
- **Choice.** `Character`'s properties come from tables read out of the
  JDK by `rt/java/gen/chardata/Gen.java` (`chardata_data.go`, as
  `unicase_data.go` already was for case mappings): `getType`,
  `getNumericValue` (fractions are -2), `digit`, `isUpperCase`,
  `isLowerCase`, `isAlphabetic`, `isIdeographic`, the Java and Unicode
  identifier properties, `isWhitespace`, `isSpaceChar`, `isMirrored`.
  `new String(bytes, UTF_8)` is `String.decodeUTF8_UTF16` (how many bytes a
  malformed sequence spans, and a truncated sequence ending the decoding).
  `compareToIgnoreCase`, `equalsIgnoreCase` and `regionMatches(true, ...)`
  compare char by char when either string is LATIN1 and by code point
  (`StringUTF16.compareToCIImpl`) when both are UTF16. `repeat` checks the
  JDK's length limit on its byte array (`OutOfMemoryError`, a new runtime
  class). Bounds messages are `Preconditions`' (`codePointCount`,
  `append(CharSequence, int, int)`, `new String(char[], int, int)`);
  `appendCodePoint` validates; `translateEscapes` formats a trailing
  backslash as the JDK does. The final-sigma word-break rules treat format
  characters other than the soft hyphen as transparent (measured with
  `BreakIterator`); `\b` in a regex counts a non-spacing mark after a
  letter or digit as a word character (`Pattern.hasBaseCharacter`).
- **Not generated, named.** A string constant holding a lone surrogate
  reaches the translator as U+FFFD: the front end (`internal/frontend`,
  not the translator's) decodes the javac export's JSON strings with
  `encoding/json`, so the translator cannot see or refuse it; the
  generator makes lone surrogates at run time instead. Turkish, Azeri and
  Lithuanian case mapping stays refused at run time. `toLowerCase` of text
  holding both a capital sigma and a supplementary character stays
  refused (D34, the word-break iterator). Regexes over text with
  supplementary characters are left to the regex generator (family 12).
  Lengths near 2^31 are `OutOfMemoryError`s whose threshold is the heap's.
- **JDK 25.** Its Unicode 16 maps `U+019B` and `U+0264` to new upper-case
  letters (measured, seeds 4, 5, 6); the runtime follows JDK 21.
- **Evidence.** The generator `strings` (8 seeds × 4,000 operations) agrees
  with JDK 21, and so do 40 exploratory seeds (101 to 140). Before the fix
  (base tree ed23e96a) all 8 seeds diverge, on bounds messages first; the
  current tree before this decision diverged on 14 kinds (lone-surrogate
  constants, bounds messages, `appendCodePoint`, `getNumericValue` of
  fractions and superscripts, malformed UTF-8, code-point case-insensitive
  comparison, `translateEscapes`, `repeat`'s limit, the final sigma after a
  zero-width space, `\b` before a combining mark, and Unicode 17 versus 15
  answers). All 211 String, StringBuilder, StringBuffer, Character and
  CharSequence members are covered.

## D71. instanceof of a pack's throwable reads its embedded classes (D62 follow-up)

- **Question.** D62 answers `isInstance` between JDK classes from the
  JDK's table and throws when it does not know. A runtime pack's
  throwable (rt/tx's `org.springframework.dao.DuplicateKeyException`,
  registered with `JDKClass`) is in no table, so rt/tx's
  `instanceOf(SQLException, x)` threw where it answered false before
  (rt/jdbc `TestFixtures/exception-accessors`, reported by the family-6
  run).
- **Choice.** For a throwable, `isInstance` first reads the classes its
  Go struct embeds (the pack's own superclass chain, as rt/tx's
  `classChain` does) down to one whose supertypes are known, and answers
  from those; it throws only when that chain ends unknown. The packs are
  not edited.
- **Evidence.** rt/jdbc `TestFixtures` passes again.

## D72. Math, StrictMath and the number boxes (family 9): NaNs propagate, the JDK's ulp, nextUp, clamp and unsigned parsing

- **Question.** Where do Math, StrictMath, Integer, Long, Short, Byte,
  Double, Float, Boolean and Number differ from the JVM over ordinary,
  extreme and special values?
- **Choice.** NaN results follow the JVM: an operand's NaN propagates
  (`%` is the hardware's `x*y` for a NaN operand and the default NaN for
  an invalid operation, through the new `DoubleRem`/`FloatRem` the
  translator now emits for `%`; fdlibm's `asin`/`acos` compute
  `(x-x)/(x-x)`; `Math.max`/`min` return the NaN operand as the JDK's
  code does; `nextUp`/`nextDown` return a NaN as it is, with the JDK's
  bit arithmetic; `IEEEremainder` computes fdlibm's `(x*p)/(x*p)`); no
  path returns Go's NaN with payload 1. `Math.ulp` is the JDK's power of
  two (`ulp(Double.MAX_VALUE)` is 2^971, not infinity). `Math.clamp`'s
  messages name a NaN bound. `Long.parseUnsignedLong` of more than 18
  characters is the JDK's `parseLong(s, 0, len-1)` times ten plus the last
  digit, so its errors are "Error at index i in: ..." of the shorter text.
- **Named, not matched.** `Math.sin`, `cos` and `tan` are HotSpot
  intrinsics that may differ from fdlibm (`StrictMath`, which the runtime
  is) by one ulp and return `7ff0000000000001` for NaN and infinite
  arguments (r2_math_sin_cos, Known differences (a)); the generator prints
  StrictMath's exact value and whether Math is within one ulp of it.
  Every other Math function agreed bit for bit on this JVM (aarch64).
- **JDK 25.** `Long.parseUnsignedLong`'s messages differ (JDK 25 says
  "For input string" of the whole text, measured, seeds 7 and 8); the
  runtime follows JDK 21.
- **Evidence.** The generator `numbers` (8 seeds × 4,000 operations) agrees
  with JDK 21, and so do 40 exploratory seeds (101 to 140). Before the fix
  (base tree ed23e96a) all 8 seeds diverge on NaN payloads, the
  r2_math_sin_cos finding's `Double.NaN` part; the current tree before
  this decision diverged on eight kinds (sin/cos intrinsics, NaN payloads
  of nextUp, %, IEEEremainder, asin, acos, max and min, `clamp`'s message,
  `ulp` at the top exponent, `parseUnsignedLong`'s message). All 276
  members of those types are covered.

## D73. Optional, Objects, Arrays, UUID, Base64, StringJoiner (family 10); array lengths past HotSpot's limit

- **Question.** Where do the small `java.util` utilities differ from the
  JVM over null, empty, extreme and malformed input?
- **Choice.** `Arrays.deepToString` prints an array that contains itself
  as `[...]` (it recursed until the stack overflowed); `deepEquals`
  compares non-array elements with `Objects.equals` (a null `String`
  element threw); `copyOfRange` is the JDK's `checkLength`, then
  `new T[to - from]` (so a length that wraps is a
  `NegativeArraySizeException`), then `System.arraycopy`'s checks and
  messages, and copies (not aliases) an empty array; every new array's
  length is checked as HotSpot does: above 2^31 - 3 is an
  `OutOfMemoryError: Requested array size exceeds VM limit` (measured for
  every element type) rather than an allocation; `UUID.fromString` is the
  JDK's fast path for 36 characters, then `fromString1` with
  `Long.parseLong(CharSequence, ...)` of each group (an empty group's
  message is empty); `Base64.getEncoder()` and the others return one
  instance each, as the JDK's do.
- **Not generated.** Lengths the heap may or may not hold (between the
  array limit and what fits) are an environment's, not the program's.
- **JDK 25.** `copyOfRange`'s checks for wrapping lengths and
  `UUID.fromString`'s empty-group message differ (measured, seed 8); the
  runtime follows JDK 21.
- **Evidence.** The generator `misc` (8 seeds × 4,000 operations) agrees
  with JDK 21, and so do 40 exploratory seeds (101 to 140). Before the
  fix (base tree ed23e96a) every seed's program dies on its first
  self-containing `deepToString`; the current tree before this decision
  diverged on seven kinds (that recursion, null String elements,
  `copyOfRange`'s order of checks and its empty copy, array limits,
  `UUID.fromString`, Base64 instance identity). All 144 members of those
  types are covered.

## D74. Streams and collectors (family 11): sorted is a barrier; method references run in hidden frames

- **Question.** The runtime's streams pull elements lazily; the JDK's push
  them from the source when the terminal operation starts. Where does
  that show, and what else differs?
- **Choice.** `sorted()` and `sorted(c)` are barriers as the JDK's
  `SortedOps` sinks are: when a terminal operation starts (or, for
  `iterator()`, at its first `hasNext`/`next`), the last sorting stage
  takes every upstream element even if nothing downstream asks
  (`peek().sorted().limit(0)` peeks everything), except for `count()` of a
  sized pipeline, which runs nothing. The SORTED flag is kept by filter,
  peek, limit, skip, distinct, takeWhile and dropWhile and set by
  `sorted()`; a `sorted()` of a stream already in natural order is no
  stage (`sorted().peek().sorted().findAny()` peeks one element).
  `sorted()` sorts with `Comparator.naturalOrder()` (its null message
  names `c1`). `toArray(generator)` of a sized pipeline runs it to the end
  (a skip past the end still pulls what it drops). In the translator, the
  adapter of a method reference is emitted as a hidden frame: unboxing
  null there throws a `NullPointerException` with no message, as the
  JVM's hidden classes do (`reducing(0, Integer::sum)` over a null).
- **Approximated, named.** A primitive stream made from an object stream
  (`mapToInt` and the others) runs the upstream barrier at its first
  element rather than at its terminal's start; a `limit(0)` after the
  conversion would differ. Not generated.
- **Not generated.** `Stream.gather` and `Gatherers` are Java 24 API.
- **Evidence.** The generator `streams` (8 seeds × 4,000 operations:
  random pipelines with peek observing order, every terminal and
  collector, primitive streams, reuse, nulls, duplicate keys) agrees with
  JDK 21 and JDK 25 (identical traces), and so do 40 exploratory seeds
  (101 to 140). Before the fix (base tree ed23e96a) all 8 seeds diverge,
  on the method-reference unboxing message and the sorted null message;
  the current tree before this decision diverged on five kinds (those
  two, the barrier, the natural-order elision, `toArray`'s skip). 129 of
  130 members covered (`gather` is not).

## D75. Default-deny by evidence, applied: 293 members removed

- **Question.** D58 set the rule: a JDK member stays only with evidence.
  With families 1 to 11 done and 12 (regex) not reached, which members go?
- **Choice.** `TestJDKCoverage` classifies every member and the 293 with
  no evidence were removed from `packs/models/jdk-*.yaml` (aliased member
  blocks, `members: *throwable` and the lock anchors, expanded into each
  type's own block first, so a member can go from one type and stay on
  another): jdk-lang 120 removed (605 kept), jdk-concurrent 118 (169),
  jdk-util 46 (536), jdk-stream 8 (206), jdk-math 1 (117), jdk-time 0
  (492); 2,125 kept in all (1,722 `gen`, 192 `case`, 192 `case-noargs`,
  17 `case25`, 2 `sam`). Kinds of use the table did not count before are
  counted now: a method that **overrides** a modelled member uses it
  whenever it runs (an application's `Thread.run`, `toString`,
  `compareTo`: the runtime reaches the method through that member, and
  removing it silently renamed the method, as `threads_basic` showed); a
  lambda or method reference uses its functional interface's abstract
  method; a member a **Java 22 to 25 case** uses is `case25` (generators
  recorded on JDK 21 cannot reach that API; the list,
  `testdata/gen/case25-uses.txt`, is written and checked by the test when
  `JAGO_JAVA25_HOME` is set, read otherwise). An abstract method no
  lambda reached is kept as `sam`: it is the interface's Go
  representation (whether a value of the type is a func), and goes with
  the type.
- **Corpus changes.** The refusal case `fair_locks` (created in this
  round) now also reports `unmodelled-member` for
  `ReentrantReadWriteLock(boolean)`, which nothing covers; its expected
  diagnostics were re-recorded. A new case, `throwable_causes`, covers
  `IOException`'s constructors with a cause, which the reitti pilot uses.
- **Readiness.** The reitti closures: 2,186 translated clean, 99 stubbed,
  66 tainted (2,189, 96, 66 before); 9 JDK members and types unmodelled
  (8 before; the new one is `Throwable.getStackTrace`, which the runtime
  answers with an empty array: a Known difference that is now refused).
- **Packs.** No member was kept for a pack (`testdata/gen/pack-uses.txt`
  is empty); see the commit's evidence for the pack tests on the pruned
  models.

## D76. A string constant with a lone surrogate is refused (round 3, service_literal)

- **Question.** The front end decodes the javac export's JSON strings
  with `encoding/json`, which turns a lone surrogate into U+FFFD before
  the translator sees it (D70). `charAt` of such a constant answered
  65533 where the JVM answers 55296. Can the translator tell?
- **Choice.** Not the surrogate itself, but its trace: a string constant
  (a literal, a constant variable, a folded expression) holding U+FFFD
  is refused (`unsupported-construct`, `string-constant: ...`), at the method that uses it or, for
  a constant field, the class. A program that writes U+FFFD on purpose is
  refused too; that is the price of default-deny until the export
  escapes surrogates (a front-end change, reported). Strings made at run
  time keep their surrogates as before.
- **Evidence.** Refusal program `lone_surrogate`; the round-3 held case
  `service_literal` is refused at its line.

## D77. The expression a static member is named through is evaluated (round 3, finding 1)

- **Question.** `q().x++` named a static field through an expression and
  the translator discarded `q()` with its effects (JLS 15.11.1 evaluates
  and discards the primary; 15.12.4.1 does the same for a static method).
  Where else was an operand or receiver dropped?
- **Choice.** Every static member through an expression (field read,
  assignment, compound assignment, increment, array element of a static
  field, static call, a JDK static field, a constant variable) evaluates
  the qualifier first, exceptions included, then discards it
  (`java.After`); a constant through an expression keeps its folded value
  but still evaluates the qualifier, and an instance constant through a
  qualifier null-checks it as javac does. The audit of other places
  found one more: an array read checked the array for null before
  evaluating the index (JLS 15.10.4 evaluates both, then fails);
  `java.IdxNN` checks after both.
- **Evidence.** Case `static_qualifier` (every form above, effects and
  exceptions), `adv_eval_args_exceptions` (the array case, found by it),
  held case `init_static_qualifier` matches.

## D78. Generated names never collide with Java names (round 3, finding 2)

- **Question.** The lambda adapter emitted a field `f` beside the
  application's method `f` on the same struct and the package failed the
  Go compiler. Which other generated names could meet a Java name?
- **Choice.** One rule (docs/design/encoding.md, "Names"): a Java name of
  a *generated shape* (upper-case first letter, a double underscore, `$`,
  the prefixes the emitters use: `j0`, `init_`, `cap_`, `outer_`, `th_`,
  and `th`) or a Go keyword is escaped injectively under `j0` (`_` as
  `_u`, `$` as `_S`); generated members use `__` (the adapter's func is
  `__f`), which an escaped Java name cannot contain; package-level names
  (types, class objects, statics, constructors, adapters) and struct
  fields are allocated distinct per package; a class whose file name
  would make Go ignore the file (`_test`, a GOOS or GOARCH suffix) gets
  `_j`; file names are unique without regard to case.
- **Evidence.** `TestNameCollisions` takes every identifier from the
  emitters' string literals (and its suffixed variants) and uses each as
  a class, field, method, local, parameter and lambda parameter in one
  program, which must build and agree with the JVM. The round-3 controls
  (`sam_f`) and the forty removed-member programs now build.

## D79. The default locale is checked at startup (round 3, finding 8; amends D61)

- **Question.** D61 made the default locale an input and refused
  unmodelled locale behaviour where it was used. Under `tr`, `az` or `lt`
  a program could run halfway and then throw.
- **Choice.** `RunMain` refuses a default language other than English
  before the program runs: it prints the unsupported locale by name and
  exits with status 3. The case mappings of those languages are not
  modelled; nothing partial runs.
- **Evidence.** `TestDefaultLocaleCheckedAtStartup` (rt/java); `r2_case_special` and the
  round-3 locale variations under `JAGO_USER_LANGUAGE=tr|az|lt` exit 3
  before their first output.

## D80. java.util.regex matches the JDK's behaviour (round 3, finding 4; the engine is D88's)

- **Question.** Five hand cases and one held case showed the code-point
  engine's positions, region, replacement and flags differing from the
  JDK's. Fix or restrict?
- **Choice.** Make the engine match JDK 21's `Pattern` and `Matcher`
  observably: the parser's messages and cursor, UTF-16 positions,
  `flags()`, `hitEnd` and `requireEnd`, Character data from the JDK
  (regex_data.go, written by rt/java/gen/regexdata/Gen.java, which reads
  the JVM's own tables). The first engine did it by a port of the JDK's
  sources; D88 replaced it with a clean-room one that is measured
  against the same generator. **Refused**, at translation time
  for a constant pattern and with `UnsupportedOperationException` naming
  the construct at `Pattern.compile` otherwise: `\N{name}`, `\X`,
  `\b{g}` and `CANON_EQ` (also as `(?c)`).
- **Evidence.** Generator `regex` (8 seeds × 3,000 cases: patterns from a
  grammar of Java's syntax, malformed ones included, random flags, text
  with supplementary characters and lone surrogates, every modelled
  member), traces equal on JDK 21 and 25; fresh seeds 101 to 140 and 201
  to 260 agree (for the port; D88 gives the clean-room engine's own
  fresh-seed figures). Refusal program `regex_refused`. The reviewer's
  regex hand cases and held cases match.

## D81. java.net.URI is the JDK's, ported, with the JDK's NFC (round 3, finding 4)

- **Question.** URI equality, ordering, hashing and `toASCIIString`
  differed (escape hex case, NFC before encoding).
- **Choice.** A port of JDK 21's `URI`: the parser (its reasons and
  indexes), raw and decoded components, `equals`, `hashCode` and
  `compareTo` with escapes compared without regard to hex case,
  `normalize`, `resolve`, `toASCIIString`. `toASCIIString` normalizes to
  NFC as the JDK does: nfc.go, with decompositions, combining classes and
  composition pairs generated from JDK 21's `Normalizer` (Gen.java finds
  each pair from the normaliser's own behaviour). A lone surrogate gives
  the JDK's `NullPointerException` (its encoder fails and the JDK reads
  the null buffer).
- **Evidence.** Generator `uri` (8 × 3,000 URI strings, text NFC changes
  included); `TestNFCMatchesJDK` (40,000 committed strings; 2,003,482 in
  the run that made them: every code point NFC changes, the NFD of every
  decomposable one, random strings of marks, composites, two-part vowels
  and jamo) agrees with JDK 21. **JDK 25 differs**: a
  `URISyntaxException`'s input is trimmed, and NFC composes the scripts
  Unicode 16 added compositions for (228 of the same 2,003,482 strings,
  or 248 of the 2,003,502 generated on JDK 25, round four finding 15).

## D82. Evidence is operation-level, by mutation (round 3, ruling on finding 7)

- **Question.** A member counted as covered when a program entered the
  method that called it, and two functional interfaces counted only as
  representation. The ruling: evidence is a generator operation or case
  that calls the member and whose comparison with the JVM would fail if
  the member's result, exception or callback were wrong.
- **Choice.** Measured, not inferred. With `Args.Cover` the translator
  instruments each use of a modelled member (call, field read,
  constructor including a superclass's, super call, a lambda or method
  value the runtime calls through a JDK functional interface, an
  override the runtime calls through a forwarder). A run records the
  members it used; `JAGO_MUTATE` withholds one member (`skip`: no call,
  zero result) or changes its result (`perturb`). `TestJDKCoverage`
  keeps a member when a case or generator seed that uses it agrees with
  the JVM unmutated and **disagrees mutated**, trying up to twelve such
  programs in a fixed order (cases, Java 25 cases, generators by name);
  the table names the program and the mutation that showed it. Members
  with no such program are removed from the model (`prune.txt`). The
  categories `sam` and `case-noargs` are gone.
- **Evidence.** jdk-coverage.tsv: 2,172 members, each with its program
  and mutation (1,699 kept by a case, 17 by a Java 25 case, 456 by a
  generator seed; 2,124 shown by withholding the member, 48 only by
  perturbing its result). Removed for want of evidence when the rule
  changed: `InputStream.close`, `AutoCloseable.close`,
  `Class.getClassLoader`, `ClassLoader.getResourceAsStream`,
  `Thread.onSpinWait` (cases `jdk_additions` and `threads_basic` stopped
  calling them, their own commit); the explicit overrides of D83 with no
  evidence went too. The four functional interfaces that had only
  representation credit (`BooleanSupplier`, `DoubleSupplier`,
  `LongSupplier`, `ToIntBiFunction`) got a case (`member_evidence`) whose
  output depends on the callback's result.

## D83. A JDK class's toString, equals and hashCode are pruned on every route (round 3, finding 6)

- **Question.** Removing `URI.toString` (and four others) from the model
  left it callable: the translator fell back to `Object.toString`, and
  the runtime answered with its own implementation on routes the
  translator cannot see.
- **Choice.** A JDK class's own `toString`, `equals` or `hashCode` is
  modelled by that class's entry, never by `Object`'s: the translator
  refuses the fallback for a modelled JDK type. The routes it cannot see
  (dispatch through `Object` or an interface, string concatenation,
  `String.valueOf`, a collection's `toString` or `equals`) are guarded at
  run time: `java.ToString`, `Equals` and `HashCode` check
  `denied_overrides.go`, the overrides the JDK declares (measured by
  reflection, `TestObjectOverridesRefusedAtRunTime`) that have no
  evidence, and stop with a `NotModelled` panic naming the member.
  This is outside the Java throwable hierarchy, including catch(Throwable).
  26 are denied (`Thread`, `ReentrantLock`, `CountDownLatch`,
  `Properties`, `ZoneRules`, `StackTraceElement`, `Clock`,
  `CompletableFuture` and others).
- **Evidence.** Case `member_evidence` gives evidence to the overrides
  whose only uses could not show a wrong answer; the round-3 routes
  programs are refused at their lines.

## D84. Fresh seeds: round 3's twelve and sixty more per generator (round 3, finding 5)

- **Question.** 40 fresh seeds per generator found twelve divergences
  (lists 114, maps 101, 105, 106, 109, 112, 128, 136, 140, queues 113,
  117, 135), one a Go type in a ClassCastException.
- **Found and fixed.** The reversed deque's `toArray` is the base's
  reversed (queues); a reversed list's sequenced methods are `List`'s
  defaults (lists 114); `EnumMap`'s entry-set `toArray` is sized by its
  size field (maps 101, 105, 106); `TreeSet`'s `removeFirst`/`removeLast`
  are `NavigableSet`'s (maps 136, 140); every runtime object a program
  can hold has its JDK class name, measured on JDK 21 (iterators,
  entries, views, stream stages: `TestRuntimeObjectsHaveJavaClasses`,
  case `jdk_internal_classes` with 120 names and five
  `ClassCastException` messages; maps 112 and the reduced TreeSet
  program). Seeds 201 to 260 of all 13 generators (780 runs, JDK 21 and
  25) found: `AbstractSet.equals` is `instanceof Set` and catches
  `ClassCastException` and `NullPointerException` (maps 214, 220, 229,
  105); `HashSet.addAll` walks its argument's iterator, so adding a set
  to itself fails fast (maps 216); unmodifiable iterators delegate
  `forEachRemaining` (lists 206, 223); `Map.copyOf` and `Set.copyOf` ask
  `isEmpty` first (maps 219); `contains`, `startsWith` and `endsWith`
  with a lone-surrogate needle (strings 203, 242); a primitive stream's
  `toArray` runs its pending sorted barrier (streams 220). The seeds that
  found a defect joined the committed seed lists.
- **The generator was wrong** (the violated precondition named):
  maps 109 and 128 used a key whose equal instances hashed apart
  (`Object.hashCode`'s contract), so `Map.copyOf`'s duplicate check
  followed the JVM's per-run salt; the key now hashes by its id. Maps
  218, 243 and 253 reached identity hashes and the salt through map
  entries (`setValue` changes an entry's hash and entries have no
  order, so a tree bin orders them by identity hash and `Set.copyOf`
  probes by its salt; a detached `EnumMap` entry prints as
  `Object.toString`): the generator keeps entries out of the hashed sets
  it builds and prints a detached entry's identity hash as a
  placeholder. Maps traces recorded again on JDK 21 and 25.
- **JDK 25.** The runtime is JDK 21's; where JDK 25 differs on the fresh
  seeds it is in the categories README names (format, bignum, numbers,
  misc, lists, concurrent, strings, uri).
- **Evidence.** Seeds 101 to 140 (520 runs) and 201 to 260 (780 runs) of
  every generator agree with JDK 21.

## D85. The sorted barrier reaches primitive streams (amends D74)

- **Question.** D74 left one approximation: a primitive stream made from
  an object stream ran the upstream `sorted()` barrier at its first
  element, so `peek().sorted().mapToInt(...).limit(0).sum()` skipped the
  peeks the JVM runs (held case `service_sorted`).
- **Choice.** A primitive stream carries the pending barrier of the
  stream it came from and runs it when its terminal operation starts, as
  the JDK's sinks do; `toArray` runs it too.
- **Evidence.** Case `stream_barriers`; `service_sorted` matches; streams
  seed 220.

## D86. No-argument exception constructors, with evidence; immutable list classes

- **Question.** D75 pruned `new IllegalStateException()` and the other
  no-argument exception constructors for want of a case; the round-3 held
  case `finally_throw` was refused for it. rt/jdbc (its D23) reported
  `List.of`'s class as `ListN` where the JDK has `List12`.
- **Choice.** The no-argument constructors of 25 modelled exceptions are
  modelled again, with case `exception_noarg` as their evidence (message,
  cause and `toString` printed, thrown and caught by supertype, a finally
  returning over a throw). The list classes were already the JDK's
  (List12 for one or two elements since D56); case
  `immutable_list_classes` records them for sizes 0 to 3 from `List.of`,
  `List.copyOf`, `Stream.toList` (always `ListN`) and
  `Collectors.toUnmodifiableList`. rt/jdbc's mask of the two names is no
  longer needed (its maker's call).
- **Evidence.** Both cases agree with JDK 21; `finally_throw` matches.

## D87. Reference identity and dispatch after erasure

The fourth review found two distinct arrays or captures comparing equal,
array keys crashing a map and erased overrides reaching Object defaults.
The existing representation can keep a live array's first element address
if even an empty allocation owns space for one element. Keep that space
in array factories and literals. A closure's entry address identifies its
code only. Use the closure data pointer for equality and identity hashing.
This relies on the gc toolchain's interface layout. Boxing every array and
function would remove that dependency at the cost of changing all users.

For Collection and Stream toArray, an argument statically typed as
raw IntFunction together with an erased Object[] result is diagnosed
at translation. A concrete array generated by that function can have
stricter stores than Object[]. The two reviewer reductions in
testdata/refusals/typed_generator and typed_generator_error cover both
an observable array class and an observable store failure.

An ambiguous pair of empty arrays without storage, or an array generator
returning a component type the erased Go result cannot represent, stops
with a named Unsupported panic. Neither is a Java exception. D27 still
applies to strings. D83 governs the Object fallback even if the receiver
has no Go method. Objects.equals checks identity before dispatch.

The JVM controls are identity_reps and dispatch_reps. The latter also
checks class names, atomic Number dispatch, Unicode identifiers and
dimension evaluation. Capture all supplied dimensions once in source
order before checking sizes, including dimensions after a zero.

## D88. java.util.regex is written clean-room and measured on the JVM (🎯T36; replaces the port of D80)

- **Question.** The audit (docs/audits/gpl-provenance-2026-12-18.md)
  found the regex engine, 4,275 lines in four files, to be a transcription
  of the JDK's GPL source. What replaces it?
- **Choice.** A new engine in `rt/java/regex*.go` (regex_class.go
  character classes and properties, regex_syntax*.go parser, regex_prog.go
  study and compiler, regex_exec.go backtracking machine, regex.go
  `Pattern`/`Matcher`): 3,831 lines, plus the generated Unicode data. It is
  a parser to a syntax tree, a length study, a program for a
  backtracking machine with an explicit choice-point stack. Nothing is
  ported: no node classes, no JDK structure.
- **Sources.** Only: the public Javadoc of `java.util.regex.Pattern`,
  `Matcher`, `MatchResult` and `PatternSyntaxException`; Unicode TS #18;
  general regex-engine literature; and the JVM's observable behaviour,
  read by running JDK 21 through the differential generators. No OpenJDK
  source (src.zip or any file, local or online) and no body of the earlier
  regex files was opened by the author of this engine; the header of
  regex.go and regex_class.go says so.
- **Method (generator coverage first).** For each construct family, probe
  the JVM, add generator operations, record the trace, write the engine,
  and iterate on the first difference per seed. Where a rule is numeric or
  structural, a JVM-versus-Go harness decides it, not reading: the
  look-behind length study (whether `(?<=a*b+)` is rejected, how a maximum
  that overflows an int wraps, which seen-ahead text a look-behind in a
  pattern holding a surrogate reaches) was fitted to 16,000 random bodies
  plus systematic tables; the property tables to a digest of every
  property name across five flag sets. New family `regexb` (3 seeds ×
  1,200): look-behind validity and matches, group loops, property digests,
  and the API edges the first family barely reached (`toString`, `hitEnd` and
  `requireEnd` after each operation, `region`, null arguments).
  `Matcher.requireEnd`, `regionStart` and `regionEnd` were added to the
  model (packs/models/jdk-util.yaml).
- **Evidence.** Generators `regex` (8 × 3,000) and `regexb` (3 × 1,200,
  now with a group-loop operation) agree with the recorded JDK 21 traces
  (0 differing operations in 100,000+), no tolerance loosened. The check
  that a difference is a regression, not a quirk of the port, is the old
  engine (master `92907d94`, a separate worktree) run on the same traces by
  `scripts/gen-diff.py`, which lists **every** differing operation per
  seed, not the first. Three seed sets recorded on the JVM (regex 101-108, 301-308,
  501-508 × 3,000; regexb 201-204, 401-404, 601-604 × 1,500): the first
  two were used to diagnose differences and so are no longer held out;
  the third was recorded last and never looked at before the final run
  (its regexb, and the regexb of the other two, use the extended
  generator). Old engine 0 and new engine 0 differing operations on every
  one of the six regex and regexb cells. Between the
  first round's engine and this one the held-out counts were 3 (set 1),
  13 (set 2) for the new engine against 0 for the old: every one was a
  regression and every one is fixed. What they were, all fitted from JVM
  observation (scripts/regexprobe diffs a probe file against the JVM):
  1. a counted loop over a capture group freezes the group once it has run
     past its minimum (greedy only, not exact counts, not `?`), but only
     within the run it happened in: not past a look-around, atomic group
     or possessive iteration, and a later iteration of an ordinary outer
     loop does not update it (nested groups are not frozen);
  2. a look-behind counts code points when the pattern text *from the
     look-behind to the end* holds a surrogate or a supplementary
     character (not an escape), reaches back as the study's maximum says,
     reaches nowhere at an overflowed maximum (but one candidate at the
     region start), and starts no earlier than the region;
  3. `(?:(X))` and `(X)` differ for a zero-length body: only the bare
     group is never set; a lazy loop over a zero-length body tries the
     body for what it leaks (and hitEnd) once the rest has failed;
  4. `\b` reads a combining mark back by UTF-16 unit, so a supplementary
     letter before a mark is not a word character.
  The class rule: the generators now carry operations for each of these, so
  seeds the engine was not fitted to catch the same regressions (with the
  freeze switched off the committed seeds report 7 differing operations).
  No residual differences remain.
- **Performance.** Benchmarks in rt/java/regex_bench_test.go, the old
  engine against the new on the same API (new over old, minimum of five
  runs of 300 ms, Apple M4 Max): alternation 0.31, Unicode class 0.18,
  digits 0.46, case folding 0.36, `split` 0.79, e-mail 0.77, words 0.78,
  capture groups `(\w+)=(\d+)` 0.96, `String.replaceAll` with groups 0.99,
  literal 1.00, `matches` on a short string 1.01, lazy 1.02; and three
  that stay over 1.0: look-around 1.18 (`(?<=id=)\d+(?=;)` evaluates the
  look-behind at every start, which the JVM's hitEnd and requireEnd
  require, so no start filter applies), the exponential `(a|aa)+b` 1.21
  (2.05 µs against 1.70; it is linear through a table of the states a
  top-level loop has failed from, kept for patterns without
  back-references), and a warm-cache compile 34 ns against 24 (a copy of
  the Pattern). The speed-ups: a first-unit filter (also through `\b`),
  ASCII tables for one-unit atoms, giving back skips positions the next
  literal cannot match even past group markers, and a repeat the next
  literal cannot overlap is not backtracked at all. The capture-group
  regressions of the first round (1.69, 1.57) came from that give-back
  walking one position at a time through the group-close record.
- **Cost.** The residuals above. The memo table is `4 bytes × text length`
  per memoised loop, allocated on first use.
- **Reversal.** Low for callers: `Pattern` and `Matcher` are unchanged. The
  engine can be swapped again against the generators.

## D89. java.util.Formatter is written clean-room and measured on the JVM (🎯T36; replaces the port of D67)

- **Question.** The audit (docs/audits/gpl-provenance-2026-12-18.md) found
  `rt/java/format.go`, 1,762 lines, to follow the JDK's `Formatter.java`
  function for function. What replaces it?
- **Choice.** Four files: `format.go` (406 lines: the exception classes,
  `Formattable`, `Formatter`, `String.format`, the print loop, padding and
  the plain conversions), `format_spec.go` (433: the specifier, its parse
  and its checks), `format_num.go` (557: integers, `BigInteger`, floating
  point, `BigDecimal`, hexadecimal floating point) and `format_time.go` (404:
  the `%t` conversions over a calendar or a temporal), 1,800 lines in all.
  The format string is parsed whole into specifiers before anything
  prints; a specifier is a value (`fspec`) that knows how to check itself
  and how to print its own message; decimal conversions work on one
  shortest-digit string (`decimal`) that is rounded, laid out as fixed or
  scientific, and zero-filled. The exported surface (`Formatter`,
  `NewFormatter`, `Format`, `ToString`, `StringFormat`, `Formattable`,
  `IllegalFormatException` and its subclasses) is unchanged.
- **Sources.** Only: the public Javadoc of `java.util.Formatter`,
  `Formattable`, `FormattableFlags` and the `IllegalFormatException`
  family; the Javadoc of `Double.toString`, `Double.toHexString`,
  `BigDecimal` and `BigInteger`; and the observable behaviour of JDK 21,
  read by running it through the differential generators (`format`,
  `formatb`) and the probe `scripts/fmtprobe` (`P.java` runs a file of
  probes, `diff.sh` runs the same file through this runtime and prints the
  probes that differ). Not opened: any OpenJDK source (`lib/src.zip` or any
  file, local or online), any GPL fork, the bodies of the earlier
  `format.go` and its helpers, and Apache Harmony's `Formatter` (optional
  in the audit, not needed). Only the earlier file's exported declarations
  and its callers (`system.go`, `io.go`, `default_locale.go`) were read, to
  keep the API.
- **Method.** The JVM first: for each conversion family a probe file, then
  generator operations where `format` did not reach (new family `formatb`,
  4 seeds × 1,500 committed: floating-point values at the edges,
  `BigDecimal` scales and zero, integers of every width, text, every `%t`
  suffix over every temporal type, malformed specifiers and index
  forms, `Formattable` and `Formatter`'s own API). Then the rewrite, then
  random probe matrices: 88,000 single-argument probes (every conversion
  letter × flag subsets × width × precision × 50 typed arguments) and 39,000
  random malformed specifier strings, all identical to the JVM's text or
  exception; 2,366 `BigDecimal` `%e` probes. What the JVM does that the
  Javadoc does not say, all fitted from observation:
  1. Digits are `Double.toString`'s shortest digits, rounded half-up at the
     precision and zero-filled; a `Float` is widened first. (`%a` rounds
     half-even on the mantissa bits, precision 0 is 1, a subnormal is
     normalised below 13 digits, and zero padding is counted before the
     precision zeros are added.)
  2. A zero `BigDecimal` prints `%g` as fixed at scale 0 and as scientific
     with exponent `-scale` otherwise; `%f` of it always has the integer
     part `0`; and a `BigDecimal` whose rounded `%e` mantissa has ten
     digits and exponent 9 prints a one-digit exponent.
  3. The whole specifier is scanned first; one that cannot be read to a
     conversion letter is an `UnknownFormatConversionException` naming the
     first character after `%`. Once a letter is reached the pending errors
     come in a fixed order (index, duplicate flag, width overflow,
     precision overflow, `t` suffix, unknown letter), and each conversion
     checks in its own order (general: alt, width, flags; `c`: precision,
     flags, width; integers: width and conflicts, precision, flags; `%`:
     precision, flags, width; `n`: precision, width, flags; date/time:
     precision, suffix, flags, width). The `<` flag overrides an index and
     messages print flags, then index; `%`'s missing-width message names no
     index.
  4. A composite `%t` suffix names its innermost field in a mismatch
     (`T` → `H`, `r` → `I`, `D` → `m`, `F` → `Y`, `c` → `a` or `Z`); a
     `Long` or `Date` is read through a Gregorian calendar with the Julian
     cutover and BC years in the default zone, and `%ts` of a `Long`
     truncates milliseconds by 1000.
  5. A width the JVM cannot allocate is `OutOfMemoryError`. Past the array
     limit the message is "Required length exceeds implementation limit"
     when the padding goes in front and the argument text is at least two
     units longer than the output so far, else "Requested array size
     exceeds VM limit" (measured over prefix lengths 0-9 and four
     conversions). Below it, this runtime refuses at a quarter of a
     gigabyte of output with "Java heap space"; the JVM's own limit is its
     heap, so that threshold is not the JVM's.
- **Evidence.** Generator seeds are compared with `scripts/gen-diff.py`,
  which lists every differing operation per seed. The committed `format`
  seeds (8 × 4,000) and `formatb` seeds (4 × 1,500) have 0 differing
  operations, no tolerance loosened. Five seed sets recorded on JDK 21,
  differing operations (new engine; old engine = master `92907d94`, a
  separate worktree):

  | set | seeds | new | old |
  |---|---|---|---|
  | format 1-8 (committed) | 8 × 4,000 | 0 | 0 |
  | format 101-108 | 8 × 4,000 | 0 | 0 |
  | format 501-508 | 8 × 4,000 | 0 | 0 |
  | format 701-708 | 8 × 4,000 | 0 | 0 |
  | **format 901-908 (final, unseen)** | 8 × 4,000 | **0** | 0 |
  | formatb 1-4 (committed) | 4 × 1,500 | 0 | 0 before it stops |
  | formatb 1-3 (3,000) | 3 × 3,000 | 0 | 0 before it stops |
  | formatb 11-18 | 8 × 4,000 | 0 | stops |
  | formatb 601-608 | 8 × 4,000 | 0 | stops |
  | formatb 801-808 | 8 × 4,000 | 0 | stops |
  | **formatb 951-958 (final, unseen)** | 8 × 4,000 | **0** | stops |

  "Stops": the old engine's process dies on a width near 2³¹ (the JVM
  throws `OutOfMemoryError`), so a seed that has one ends there and the
  rest of it cannot be counted; it has 0 differences before that point in
  every seed that gets that far. The first round of the new engine on the
  committed `format` seeds differed in about 380 operations per seed; the
  classes behind them are items 1-5. Sets that diagnosed a difference are
  no longer held out: formatb 1-3 and 11-18, and format 501-508 (the `%` missing-width message) and formatb
  801-808 (the out-of-memory message by padding side), each after one
  residual; format 101-108 and formatb 601-608 agreed on first sight. The final pair (format 901-908, formatb 951-958)
  was recorded last, not looked at, and agreed on its first run. JDK 25 traces for `formatb` are
  not recorded (no JDK 25 on this machine; `JAGO_JAVA25_HOME`); `format`'s
  are unchanged and agree.
- **Performance.** `rt/java/format_bench_test.go`, the old engine against
  the new on `StringFormat` (new over old, minimum of five runs of 300 ms,
  Apple M4 Max; ns/op old → new): plain string 73.6 → 54.6 (0.74), `%d`
  109 → 64.5 (0.59), `%,10d` 363 → 116 (0.32), mixed 479 → 184 (0.38),
  `%.2f` 235 → 117 (0.50), wide fixed 255 → 120 (0.47), huge fixed 331 →
  132 (0.40), `%e` 271 → 120 (0.44), `%g` 567 → 207 (0.36), hex 312 → 112
  (0.36), hex float 153 → 72 (0.47), left-justified 243 → 105 (0.43),
  bool/char/hash 354 → 168 (0.47), `BigDecimal` 477 → 137 (0.29),
  `BigInteger` 396 → 214 (0.54), date 438 → 175 (0.40), date-time 651 → 286
  (0.44), log line 895 → 363 (0.41). Every ratio is under 1.0; allocations
  per call fall from 7-43 to 3-8. How: the state lives on the stack, the
  specifiers parse into a fixed array before anything prints, the output
  goes into a 160-byte scratch buffer, and digits are laid out in place.
- **Cost.** The old engine was 1,762 lines in one file; this is 1,800 in
  four. The size threshold for `OutOfMemoryError` is this runtime's, not
  the JVM's (item 5). `%tZ` of a region zone other than UTC and GMT is
  still refused with `UnsupportedOperationException` (as before; D67's list).
- **Reversal.** Low: the exported surface is unchanged, and the engine
  can be swapped again against the generators.

## D-bigdecimal. BigDecimal's division, rounding and scale are written clean-room and measured on the JVM (🎯T36; replaces the port of D69)

- **Question.** The audit (docs/audits/gpl-provenance-2026-12-18.md)
  found the division and scale family of `rt/java/bigdecimal.go`
  (`stripZerosToMatchScale`, `divideAndRound`, `compareMagnitudeNormalized`,
  `divideMC`, `checkScale`, `checkScaleNonZero`, `lowBits` and what hangs
  on them) to follow the JDK's source. What replaces it?
- **Choice.** Three new files, 881 lines: `bigdecimal_round.go` (digit
  counts, powers of ten, one rounding division that every mode and every
  caller goes through, `setScale`, `round`, `stripTrailingZeros`, magnitude
  comparison, the scale checks), `bigdecimal_div.go` (`divide` in each of
  its forms, `divideToIntegralValue`, `remainder`, `add`, `subtract` and
  `multiply` with a `MathContext`) and `bigdecimal_sqrt.go` (`sqrt`, a new
  member). The 32 functions they replace were cut out of `bigdecimal.go`
  without being read; what stays (845 lines) is the arithmetic on
  `math/big`, the parser, `toString` and its relatives, the conversions and
  `BigInteger`, which the audit does not question. The exported surface is
  unchanged except for `Sqrt`. `format_num.go` was checked: it prints a
  `BigDecimal` from its digits and does its own half-up rounding on them,
  never calling these functions, so it needs no change.
- **Sources.** Only: the public Javadoc of `BigDecimal`, `MathContext` and
  `RoundingMode` (preferred scale of each operation, the rounding modes,
  the exceptions); the General Decimal Arithmetic specification
  (Cowlishaw, IBM): rounding to a precision, the ideal exponent, rounding
  of a sum with a zero operand; integer division with remainder and
  integer square root (`math/big`); and the observable behaviour of JDK 21,
  read through the generators `bignum` and `bignumb`. Not opened: any
  OpenJDK source (lib/src.zip or any file, local or online), any GPL fork,
  Apache Harmony, and the bodies of the 32 replaced functions. Two honest
  limits on that: the author knows how the JDK's `divide` is structured
  from general reading (not this task), so a few choices (the exact
  `divide(BigDecimal)` as `divide(mc)` at a bounded precision with
  `UNNECESSARY`, any failure turning into the non-terminating message) were
  chosen with that in mind, and each was checked against the traces and
  kept only where the traces agreed; and while the functions were being cut
  out, a line range of `sed` printed the six-line body of the old
  `checkScale` once (a scale outside an int throws unless the value is
  zero), which the traces confirm and which is the one fact in the new
  code that was seen before it was measured.
- **Method.** The JVM first: the existing `bignum` family already covered
  every operation, so the new family `bignumb` (4 seeds × 1,500 committed)
  adds what it reached only by chance: results on a rounding boundary in
  every mode (ties built from a divisor's half), quotients with exact and
  repeating expansions, zero dividends and divisors, precisions far above
  and below the operands', operands whose scales are thousands apart,
  scales at the limit of an int (add, subtract, multiply, divide, compare,
  `movePoint`, `scaleByPowerOfTen`, `ulp`, `toString`), and `sqrt`.
  Gate rows for `sqrt` were added to `packs/models/jdk-coverage.tsv`. What
  the JVM does that the Javadoc does not say, all fitted from observation:
  1. A zero divisor has two kinds of exception. `divide(BigDecimal)`,
     `divide(BigDecimal, MathContext)`, `divideToIntegralValue`,
     `remainder` and `divideAndRemainder` check it first ("Division by
     zero", "Division undefined" for 0/0). `divide(BigDecimal, int,
     RoundingMode)`, `divide(BigDecimal, RoundingMode)` and the legacy int
     forms do not: the division itself fails, "/ by zero" when the dividend
     (multiplied by a power of ten if the scales need it, no more than 18
     digits' worth, and not past a long) and the divisor are longs and
     "BigInteger divide by zero" when either is not, so a zero dividend with
     a scale gap above 18 gives the second. An invalid legacy rounding mode
     is "Invalid rounding mode", and is checked before the divisor.
  2. A scale outside an int is "Overflow" or "Underflow" by operation:
     for add, multiply, pow, `movePoint` and `scaleByPowerOfTen` a scale
     above the int range is "Underflow" and below it "Overflow"; for a
     result rounded to a precision (`round`, `divide` with a context, the
     context forms of add and multiply) the opposite, and the scale is
     checked before the digits are rounded, so an `UNNECESSARY` context
     reports the scale first. A zero keeps the nearest scale instead. For a
     quotient, a scale beyond ±2^32 reports the other of the two again,
     and a preferred scale outside the int range, which the JVM
     saturates, makes an in-range result an "Underflow".
  3. `setScale` and the alignment of an add by a gap of scales above an int
     is "Underflow"; a power of ten above 536,870,919 (measured by
     bisection against the JVM: 536,870,919 computes, 536,870,920 throws) is
     "BigInteger would overflow supported range", before anything is
     computed. An operand that is zero is never multiplied, so a zero with a
     huge scale gap adds without error.
  4. `add(BigDecimal, MathContext)` with a zero operand rounds the other
     and then shows it at the larger scale as far as the precision allows;
     with an operand wholly below the digits the result keeps it is
     computed with a stand-in digit below every rounding boundary, so no
     power of ten larger than the precision is formed.
  5. `sqrt` is the preferred scale `scale/2`, always stripped of trailing
     zeros down to it (even when the root is not exact: `sqrt(9999999999)`
     at 10 digits rounded up is `100000`), "Computed square root not exact."
     for an exact context that cannot be met. Not matched: `sqrt` of values
     whose scale is within a few digits of ±2^31: the JVM reports
     Underflow or Overflow by a rule that depends on the precision (not
     found), so the generators do not drive `sqrt` there.
- **Evidence.** Operations that differ from the JVM, by `scripts/gen-diff.py`
  (which lists every difference per seed); the old engine is the parent
  commit's, run in a separate worktree (`sqrt` is new, so the old engine
  was given a copy of the new `Sqrt` over its own `Round`):

  | set | seeds | new | old |
  |---|---|---|---|
  | bignum 1-8 (committed) | 8 × 4,000 | 0 | 0 |
  | bignum 101-108 | 8 × 4,000 | 0 | 0 |
  | bignum 501-508 | 8 × 4,000 | 0 | 0 |
  | **bignum 901-908 (final, unseen)** | 8 × 4,000 | **0** | 0 |
  | bignumb 1-4 (committed) | 4 × 1,500 | 0 | hangs |
  | bignumb 11-18 | 8 × 3,000 | 0 | hangs |
  | bignumb 701-708 | 8 × 3,000 | 0 | not run |
  | **bignumb 951-958 (final, unseen)** | 8 × 3,000 | **0** | hangs |

  "Hangs": the old engine does not finish `bignumb` (a seed in each of the
  three sets run was still going after 60 s): an add or subtract
  across scales that differ by about 2^31 multiplies by 10^(2^31), which
  the JVM refuses at once, and the seed times out at 60 s. That is a fault
  of the old engine this rewrite also fixes. The first round of the new
  engine on the committed `bignum` seeds differed in 596 operations: the
  Overflow/Underflow direction (item 2), the legacy-mode and zero-divisor
  messages (items 1, 3) and nothing else. Sets that found a difference
  before it was fixed (`bignumb` committed, 11-18 and 701-708) are no
  longer held out; the final pair was recorded last and agreed on its
  first run. JDK 25 traces for `bignumb` are not recorded (no JDK 25 on
  this machine).
- **Performance.** `rt/java/bigdecimal_bench_test.go`, old against new
  (new over old, minimum of five runs of 300 ms, Apple M4 Max; ns/op old →
  new; allocations in brackets): `divide(mc)` 392 → 54 (0.14, 29 → 7),
  with 34 digits 373 → 120 (0.32), exact `divide` 418 → 75 (0.18),
  `divide(scale, mode)` 99 → 37 (0.37), 30-digit dividend 840 → 217 (0.26),
  `divideToIntegralValue` 864 → 59 (0.07), `remainder` 926 → 127 (0.14),
  `setScale` 104 → 25 (0.24), to a smaller scale on a 60-digit value 222 →
  153 (0.69), widening 69 → 20 (0.28), `round` 192 → 26 (0.13), on 60 digits
  452 → 156 (0.34), `stripTrailingZeros` 84 → 22 (0.25), `add(mc)` 269 → 72
  (0.27), `multiply(mc)` 84 → 31 (0.36), a price × rate / 100 line 249 → 152
  (0.61); `pow(10)` 60 → 61 (1.02: unchanged code, noise). The speed-ups:
  digit counts without converting to a string, a cache of powers of ten,
  `int64` fast paths for the rounding division and the multiplication by a
  power of ten, and the exact quotient through one division instead of a
  gcd.
- **Cost.** The rule of item 2 for a quotient beyond ±2^32 and for a saturated
  preferred scale was fitted to a dozen cases; the generator found the
  boundaries (the inclusive 2^32) one at a time, so another may remain
  at a scale no seed has reached. `sqrt` is not matched near the ends of the
  int range (item 5).
- **Reversal.** Low: only `Sqrt` is new on the exported surface. The engine can
  be swapped again against the generators.

## D-time. The java.time core is written clean-room and measured on the JVM (🎯T36; replaces the port of D68 for these types)

- **Question.** The audit (docs/audits/gpl-provenance-2026-12-18.md) found
  `rt/java/time.go` to be ported from JDK 21's source: `LocalDateOfEpochDay`
  was `LocalDate.ofEpochDay` line for line, and 41 rare identifiers
  (`plusWithOverflow`, `curNoD`, `newNofd`, `packed1`) matched. What
  replaces it?
- **Choice.** `time.go` is cut to the type, variable and constant
  declarations (174 lines) and the 327 functions are written again in four
  files: `time_units.go` (ChronoUnit, DayOfWeek, Month, the calendar
  helpers, the epoch-day conversions), `time_date.go` (LocalDate, Period),
  `time_clock.go` (LocalTime, LocalDateTime) and `time_instant.go`
  (ZoneOffset, Instant, Duration): 2,524 lines in the four files, and 174
  stay in `time.go`, for the 2,144 that were there (more doc comments, a
  `toString` that appends into a buffer, the fast paths of the performance
  paragraph, and the members the new family needed). The functions were cut out of the file by AST line range
  without being read. The exported surface is unchanged except for
  `LocalDateTime.PlusAmount` and `MinusAmount` (new, for `plus(TemporalAmount)`)
  and the model entries listed below. `time_fields.go`, `time_offset.go`,
  `time_parse.go`, `zone.go`, `format_time.go` and `timefmt.go` were not
  touched: they compile against the same unexported helpers (`floorDiv`,
  `floorMod`, `monthLength`, `isLeap`, `pad`, `localTimeOfNanoOfDay`,
  `createPeriod`, `needUnit`, `needOffset`, `zoneOffsetOfHMS`, the
  `prolepticMonth`/`era`/`withEra`/`compare`/`with`/`plain`/`isOffset`
  methods), which keep their names and signatures. New members modelled
  for the new family (`packs/models/jdk-time.yaml`, 11 rows in
  `jdk-coverage.tsv`): `LocalTime.minusNanos`, `plus(long, unit)`,
  `minus(long, unit)`, `until`; `LocalDateTime.minusNanos`,
  `plus`/`minus(TemporalAmount)`; `Instant.minusNanos`, `until`;
  `Duration.minusNanos`, `plus(long, unit)`.
- **Sources.** Only: the Javadoc of `java.time` and `java.time.temporal`
  (ranges, the exceptions each method throws, the text forms, the rule
  that `Duration.toMillis` truncates and that `until` counts whole units);
  the ISO 8601 proleptic Gregorian calendar, with the epoch-day conversion
  derived here from the 400-year cycle of 146,097 days counted from 1 March
  (the usual "March-based year" device, shifted by a whole number of cycles
  so the arithmetic is unsigned), checked against Go's own calendar for
  years 1 to 9999 (`time_core_test.go`); and the observable behaviour of
  JDK 21, read through the generators `time` (8 × 4,000, committed) and
  the new `timeb`. Not opened: any OpenJDK source (lib/src.zip or any
  file, local or online), any GPL fork, the ThreeTen-Backport and
  Joda-Time (permitted, not used, so no notice is carried), and the bodies
  of the 327 replaced functions. Disclosures, in the spirit of D89 and
  D-bigdecimal:
  1. A command meant to show three one-line wrappers of the old file
     (`LocalDateNow`, `InstantNow`, `LocalDateTimeNow`) printed on past the
     last of them, into the head of the old `toEpochDay`: its signature and
     its first three lines (`y, m := ...`, `total := 365 * y`,
     `if y >= 0 {`). The
     new conversion was written before that and differs in structure (the
     March-based cycle count, with a month table); the `365*y + y/4 -
     y/100 + y/400` core is the standard form of the same calendar and
     appears in every treatment of it.
  2. The author knows how the JDK's `java.time` is structured from general
     reading, not from this task, so several shapes were chosen with that in
     mind: `plusDays` taking its month-adjacent path first (and so the
     message of a move past `LocalDate.MAX`: the Year range, not EpochDay);
     the `LocalDateTime` time-unit arithmetic as a sum of days and a
     nanosecond-of-day remainder, moved last into the date; `HALF_DAYS` as
     n/256 days and (n%256)×12 hours; `Instant.plus` as two `addExact`s and a
     carry; `Duration` multiplication and division through one exact
     nanosecond count and the "Exceeds capacity of Duration" message;
     `Duration.between` as nanoseconds, falling back to seconds. Each was
     kept only where the traces agreed (the seeded-fault rounds below show
     which of them the generators can tell apart from a simpler choice).
  3. What was fitted from the JVM, because the Javadoc does not say and the
     first round of a set differed: `Instant.until` in micro- and
     milliseconds truncates the whole difference toward zero, and when the
     seconds had to be adjusted for the sign of the nanoseconds the JVM
     still throws if the unadjusted seconds, scaled, overflow a long (first
     round, committed `time` and `timeb`: 4 operations); `Instant.toEpochMilli`
     counts a negative instant with a fraction from the next second up, so
     the most negative millisecond count is reachable (held-out H2: 1);
     the wording of the zone offset messages for minutes and seconds
     ("value 60 is not in the range -59 to 59", held-out H1 and H2: 1
     each); and a `Duration` whose seconds are exactly `Long.MIN_VALUE` is
     within capacity (a negative power of two has one bit less than its
     magnitude; held-out H2 with the second generator: 1, and the old
     engine has the same fault).
- **Method.** The JVM first: family 6 already covered the whole surface,
  so the new family `timeb` (4 seeds × 3,000 committed) adds what it reached
  only by chance: epoch days at the ends of the range and either side,
  leap days and month ends, additions that cross a month, a year or the
  range by one, amounts at the limits of an int and a long, every unit on
  every type (printed together, so one operation tells a family of paths
  apart), `until` in every unit with operands of opposite sign, periods and
  durations near overflow and their normalisation, `Long.MIN_VALUE` on
  every `minus`, the raw values of `compareTo` and `hashCode`, and the
  message of every exception. Its operations were shaped by a seeded-fault
  round of my own (not an independent one): the first generator let one
  single-line fault in `Duration.plus(micros)` through, so the "every unit"
  and "`Long.MIN_VALUE`" operations were added. Of 17 single-line faults in
  the new code (the `HALF_DAYS` split, the `plusDays` month path, the
  micro- and millisecond rules of `Instant` and `Duration`, the overflow of a
  unit multiplied by an amount, the `minus` of `Long.MIN_VALUE` on each type,
  the month length in `Period.between`, the day adjustment in
  `LocalDateTime.until`, the unadjusted overflow check, a negative
  `Duration`'s nanosecond conversions, the sub-day wrap of `LocalTime`
  and `LocalDateTime`), 15 were caught on the committed seeds of the final
  generators. The two survivors are an equivalent fault (`Duration.minusDays`
  negating `Long.MIN_VALUE`, which throws the same message either way) and
  one in a path nothing used (`Instant.minus(Duration)`, now a thin call of
  `minus(TemporalAmount)`). A mutation round by another provider is still
  owed.
- **Evidence.** Operations that differ from the JVM, by `scripts/gen-diff.py`
  (which lists every difference per seed); the old engine is the parent
  commit's, run in a separate worktree (given the four modelled members it
  lacked, as a shim, so it could run `timeb`):

  | set | seeds | new | old |
  |---|---|---|---|
  | time 1-8 (committed) | 8 × 4,000 | 0 | 0 |
  | timeb 1-4 (committed) | 4 × 3,000 | 0 | 0 |
  | time 102-109 (H1) | 8 × 4,000 | 0 | 0 |
  | timeb 102-107 (H1) | 6 × 3,000 | 0 | 0 |
  | time 202-209 (H2) | 8 × 4,000 | 0 | 0 |
  | timeb 202-207 (H2) | 6 × 3,000 | 0 | 1 |
  | **time 302-309 (final, unseen)** | 8 × 4,000 | **0** | 0 |
  | **timeb 302-307 (final, unseen)** | 6 × 3,000 | **0** | 0 |

  The first round of the new engine, before any fix: committed `time` 4
  (all `Instant` until in micro- and milliseconds), committed `timeb` 4
  (the same rule), H1 `time` 1 (offset message), H2 `time` 1 and `timeb` 1
  (offset message; `toEpochMilli`). H1 and H2 were then re-recorded with the
  strengthened `timeb`, and H2 found the `Long.MIN_VALUE` seconds of
  `multipliedBy` (the one operation the old engine differs on). The final
  pair F was recorded with the re-recorded H1 and H2, run only after the
  `multipliedBy` fix, and agreed on its first run; after the performance
  edits all eight sets were run again and all still agree. The old engine agrees on nearly everything because it was a
  line-by-line port; the point of the table is that the rewrite does too. JDK
  25 traces for `timeb` are not recorded (no JDK 25 on this machine); the
  `time` traces of JDK 21 and 25 are identical.
- **Performance.** `rt/java/time_bench_test.go` (37 benchmarks of the
  operations application code uses), old against new, on Apple M4 Max.
  The protocol of the brief (minimum of five runs of 300 ms) could not be
  used as written: the machine was at a load average of 60 to 175 from
  other workers throughout, and the same unchanged code moved by +-30 % from
  run to run. So the two test binaries were run alternately, benchmark by
  benchmark, 9 times of 100 ms each (25 times for the ten benchmarks that
  showed above 1.04 in the first pass), and the minimum of each kept. Result,
  ns/op old to new (new over old, allocations when they changed): DateOf 16.8→13.5 (0.80, 1); DateOfEpochDay 7.6→8.3 (1.09, 1); DateToEpochDay 9.8→8.6 (0.88, 1); DatePlusDays 10.4→10.3 (0.99, 1); DatePlusMonths 15.1→14.7 (0.97, 1); DatePlusYears 12.1→12.4 (1.02, 1); DateUntilPeriod 19.9→16.7 (0.84, 2); DateUntilDays 12.2→10.8 (0.89, 1); DateToString 83.5→42.2 (0.51, 4→2); DateDayOfWeek 3.3→2.9 (0.88, 0); DateCompare 13.4→10.4 (0.78, 1); TimePlusMinutes 6.8→6.7 (0.99, 1); TimeTruncatedTo 8.2→8.2 (1.00, 1); TimeToString 110.2→49.6 (0.45, 5→2); LdtOf 40.8→29.8 (0.73, 3); LdtPlusHours 56.5→41.4 (0.73, 3); LdtPlusMonths 36.6→30.2 (0.83, 2); LdtUntilHours 14.7→11.7 (0.80, 1); LdtUntilMonths 20.2→20.2 (1.00, 1); LdtToString 232.1→83.9 (0.36, 9→2); LdtOfEpochSecond 22.8→22.4 (0.98, 3); InstantPlusSeconds 17.8→18.5 (1.04, 1); InstantPlusMillis 11.7→9.4 (0.80, 1); InstantUntilMillis 11.7→12.4 (1.06, 1); InstantToEpochMilli 9.8→9.4 (0.96, 1); InstantToString 512.8→79.7 (0.16, 13→2); InstantTruncatedTo 15.2→11.6 (0.76, 1); DurationPlus 10.8→8.1 (0.75, 1); DurationOfMillis 13.4→9.2 (0.69, 1); DurationMultipliedBy 143.3→12.8 (0.09, 5→1); DurationDividedBy 78.0→7.7 (0.10, 6→1); DurationToString 95.7→43.0 (0.45, 5→2); DurationBetween 16.7→16.1 (0.96, 1); DurationToMillis 8.9→8.0 (0.90, 1); PeriodNormalized 8.9→7.8 (0.88, 1); PeriodPlusDate 19.0→19.1 (1.01, 2); PeriodToString 89.7→52.0 (0.58, 4→2).
  The largest ratio is 1.09 (`LocalDate.ofEpochDay`, one nanosecond: the
  month table and the unsigned divisions cost a little more than the old
  conversion's compare chain, and it was not worth another algorithm). What
  made the rest cheap: `toString` of the five types by appending into a
  stack buffer (13 allocations to 2 for `Instant`), the `Math.*Exact` checks
  with their panic moved out of line so they inline, no 64-bit division in
  the overflow check of a multiplication, a jump table on the unit's
  ordinal, a 128-bit fast path for `Duration.multipliedBy` and `dividedBy`
  (math/big only when the result may not fit), and the time-unit moves of a
  `LocalDateTime` as one (days, nanoseconds) pair.
- **Cost.** `HALF_DAYS` on a `LocalDateTime` and the micro- and millisecond
  `until` of an `Instant` rest on rules fitted to the traces; a window of
  operands in which a split other than n/256 and the unadjusted-overflow rule
  would differ is tiny (about 127 days at the ends of the range) and the
  generators have crossed it. `ZonedDateTime`, `OffsetDateTime`, the parsers
  and `DateTimeFormatter` are not part of this round (the audit's `timefmt.go`
  row stays open); the region zones come from Go's tz database and stay as
  D68 left them. Nothing of the old file's behaviour is knowingly not
  reproduced; where the old engine differed from the JVM (a `Duration` of
  `Long.MIN_VALUE` seconds multiplied) the new one follows the JVM.
- **Reversal.** Low. The rewrite keeps every exported name and the
  unexported helpers the other files call, so it can be swapped for the old
  file with `git revert` of the commit, against the same generators.
