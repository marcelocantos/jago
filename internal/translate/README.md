# internal/translate: the faithful translator

`translate` turns the Java method bodies of an application into Go with
Java semantics, on the `rt/java` runtime. The encoding contract is
[docs/design/encoding.md](../../docs/design/encoding.md). This file
says what the translator does today: its API, the constructs and JDK
members it supports, what it diagnoses, how packs plug in, and what is
known to differ from the JVM. The judgement calls behind it are in
[DECISIONS.md](DECISIONS.md).

The translator never guesses. A construct it cannot encode, a JDK or
framework member with no model entry, and a use of code outside the
request are each a diagnostic with file, line and construct, and the
method that contains it is emitted as a stub that panics with
`*java.NotTranslated`.

## Evidence

Measured, on Temurin 21.0.13 (`/usr/libexec/java_home -v 21`):

- 103 differential cases under [testdata/cases](testdata/cases). Each
  is a plain Java program whose standard output and exit status were
  recorded on the JVM by [record](record/main.go). `TestDifferential`
  translates each case, builds it with `go build`, runs it and compares
  standard output byte for byte and the exit status. All 103 pass.
- `TestStubsAndTaint` (on the case `diagnosed`): each refused construct
  is a stub in `NotEmitted`, the method that calls one is in `Tainted`,
  the rest are translated, and every diagnostic has file, line, kind,
  message and method.
- `TestThreadTokenErasure` (on the case `thread_token`): which methods
  take the token.
- `TestDeterministic`: translating the first twelve cases again gives
  identical bytes, three times.
- `TestJDKModelNamesRealMembers`: every key of every `jdk-*.yaml`
  entry (2,137) names a real member of the JDK, checked by reflection
  on the same JDK.
- [PILOT-READINESS.md](PILOT-READINESS.md): the pilot service
  (spring-petclinic-rest). In the closures of its three operations and
  in the whole application (123 classes), no diagnostic is the
  translator's; every one is a framework member or type waiting on its
  pack. Of the 229 methods in the three closures, 201 are translated
  clean today. The emitted closure compiles (`go build`) against this
  repository's runtime.

The recorded outputs are never edited by hand:

```bash
GOWORK=off go run ./internal/translate/record            # every case
GOWORK=off go run ./internal/translate/record name ...   # these cases
GOWORK=off go vet ./internal/translate/... ./rt/java/... &&
GOWORK=off go test ./internal/translate/... ./rt/java/...
```

`JAGO_CASE=<regexp>` limits `TestDifferential` to matching cases and
`JAGO_KEEP=<dir>` keeps the generated module for inspection. A case
may have a `diagnostics.txt` beside it: the diagnostics the translator
must report for it (the case `diagnosed` does).

The cases, by what they exercise:

- **Arithmetic and primitives**: int_overflow, long_math, int_division,
  shifts_bits, conversions, float_double, char_arith, boxing,
  ternary_boxing, integer_api, math_api, eval_order, wrappers_compare,
  equality.
- **Strings**: strings_utf16, string_api, string_concat, string_format,
  format_flags, string_switch, stringbuilder, text_blocks,
  char_counting, text_processing, regex_basic.
- **Classes and dispatch**: basics_classes, inheritance, polymorphism,
  interfaces, iface_members, overloads, varargs, ctor_chains,
  static_init, init_order, static_members, nested_classes,
  inner_classes_more, object_methods, go_names.
- **Enums, records, generics, patterns**: enums, enum_advanced,
  records, records_more, generics, generics_more, nested_generics,
  patterns, switch_classic.
- **Control flow and exceptions**: control_flow, labeled_flow,
  exceptions_basic, exceptions_finally, exceptions_more, finally_flow,
  npe_messages, null_handling.
- **Lambdas**: lambdas, captures, functional_compose, iterable_impl,
  iterators_custom.
- **Collections and streams**: arrays_basic, arrays_sorting,
  collections_list, list_ops, deques, hashmap_order, maps_ordered,
  sets_maps, treemap_nav, comparable_sort, optional_api,
  optional_streams, streams_more.
- **BigDecimal, java.time, URI**: bigdecimal, bigdecimal_more,
  time_basic, time_more, time_offset_uuid, date_business, uri_objects.
- **Concurrency**: threads_basic, synchronized_blocks, atomics_locks,
  executors_futures, completable_future, concurrent_hashmap,
  concurrency_pipeline.
- **Packs and the token**: pack_templates, pack_callbacks,
  thread_token, advised_calls.
- **Whole programs**: algorithms, recursion, matrix_ops,
  linked_structures, state_machine, parser, gof_patterns,
  queue_simulation, pilot_shapes.
- **Refusals**: diagnosed.

## Go API

```go
res, err := translate.Translate(&translate.Args{
    Model:   m,        // *model.Model: class files joined with javac's trees
    Packs:   pm,       // *packs.Model: packs.LoadModel()
    Module:  "example.com/out", // the runtime is imported as Module + "/rt/java"
    Package: "app",    // optional
    Classes: classes,  // internal names of the classes to emit
    Methods: methods,  // "owner.name+descriptor"; nil: every method of Classes
    Advised: advised,  // methods Spring proxies, same form
})
```

`Translate` returns an error only for malformed arguments. Everything
else is in the result:

| Field | Meaning |
| --- | --- |
| `Files` | file name to gofmt'd source, one file per top-level class, deterministic |
| `Diagnostics` | each construct that could not be encoded: `File`, `Line`, `Class`, `Method`, `Kind`, `Message`, sorted |
| `NotEmitted` | requested methods whose body is a stub because of a diagnostic |
| `Tainted` | requested methods that were translated but can reach a stub; an operation whose closure has any `NotEmitted` or `Tainted` method stays on Java |
| `Symbols.Classes` | internal class name to Go type, file, and whether it is an interface or a shell |
| `Symbols.Methods` | `owner.name+descriptor` to Go name, static, `Thread` (first parameter is the token), Go parameter and result types, `Stub` |

A class that was not requested but whose type a requested class's
declarations mention (a supertype, a field type, a parameter) is
emitted as a **shell**: its struct or interface with every method a
stub, so the package compiles. Using a shell's members from translated
code is still an `outside-closure` diagnostic.

```go
diags, err := translate.CheckBuild(args, res, moduleDir, workDir)
```

`CheckBuild` compiles the emitted package against the runtime module
at `moduleDir` and returns the Go compiler's errors as diagnostics of
kind `go-build`, each with the generated file and line and the Java
method whose Go function holds it. Pack templates are expanded as
text, so a template that calls a method its receiver's Go type lacks is
accepted by `Translate` and found here. It does not name the model
entry; the method named calls it. A pack's test can translate a probe
over its model and call this.

### What the generators need to know

- **Names.** Java names are kept: class `Owner` is Go type `*Owner`,
  method `getName` is Go method `getName`, static `Util.max` is
  `Util_max`, a constructor is `New_Owner` (with a suffix when
  overloaded: `New_Owner__int_String`), a static field is `Owner_f`
  and from other classes `Owner_f_ref()`. An overloaded method gets a
  suffix from its parameter types. A class name that is not unique in
  the request is qualified by its package (`cases_x_Main`). Because
  the names are unexported, glue that calls translated code lives in
  the generated package. `Symbols` gives every name; do not derive
  them.
- **The thread token.** A method takes `th *java.Thread` as its first
  parameter when `Symbols.Methods[...].Thread` is set: when its body
  reaches a pack member marked `thread: true`, a `synchronized` block,
  or another such method. Every implementation of a virtual method
  agrees. An advised method always takes it.
- **Advised methods.** A call to a method in `Advised` through any
  receiver but `this` is emitted as `m__proxy(th, ...)`. The
  generators write `m__proxy` for advised methods; the translator
  writes a trivial one for the other implementations of the same
  method.
- **Entry point.** `java.RunMainThread(func(th *java.Thread) { ... })`
  runs a main method as the java launcher does: it binds the main
  thread's token, reports an uncaught throwable on standard error with
  exit status 1, and waits for the threads that are not daemons.
- **Runtime calls into translated code.** A translated method that
  overrides or implements a modelled member also has an exported
  method with the capitalised Java name (`ToString`, `Equals`,
  `HashCode`, `CompareTo`, `Run`, `MapRow`): that is what `rt/java`
  and the packs call.

## How packs plug in

Every reference from application code to a JDK or framework member is
translated through a model entry (`packs/models/*.yaml`) or diagnosed.
`packs.ModelType` has three fields this package added: `embed`, `is`
and `supers`.

### Templates

A member's `go:` is one of:

- a bare name (`Record`): a method of the receiver's Go type, called
  with the converted arguments, the token first when `thread: true`;
- a template with `$recv`, `$0`, `$1`…, `$args` (all arguments),
  `$th`, `$R` (the Go type of the call's result), `$T0`, `$T1`… (the
  Go types of the call's type arguments; for a constructor, the
  class's), and `$Nraw` / `$Nconv`: argument N in the Go type the
  application has it (an array of a subtype, say) and a func that
  converts one element of it to `any`.

Arguments are evaluated once, in Java's order, and the receiver is
null-checked after them, as the JVM does, whatever the template's
shape. A template that does not use `$recv` still has its receiver
evaluated and null-checked.

A member is found on the receiver's static type, then on its modelled
supertypes (`supers` in the model, and for types in dependency jars
the class files' own supertypes), then on the class javac names. A
library class that narrows the result of an inherited method resolves
to the inherited entry.

### Types

`go:` on a type is its Go type. It may spell type arguments
(`fakepack.RowFn[$T0]`). Generic JDK types are erased: `List<String>`
is `java.List` and its elements are `any`; the translator inserts the
casts javac inserts.

`is:` is what `instanceof` and casts assert when it is not the Go
type: a Go type, or `fn:pkg.Func` for a predicate `func(any) bool`.

### A functional interface of a pack

Two conventions, both supported and both tested with the fake pack:

1. **A Go func type.** The type's `go:` is a func type (possibly
   generic), and its functional method's template starts with
   `$recv(`: `"customize(Ljava/lang/Object;)V": {go: "$recv($0)"}`. A
   lambda or method reference is a Go func literal converted to the
   type. An application class that implements the interface converts
   by the method value of its implementation. With `thread: true` the
   func takes the token first. This fits `Customizer<T>` as
   `func(T)`.
2. **A Go interface with an adapter.** The type's `go:` is a Go
   interface whose method has the capitalised Java name and, when the
   member is `thread: true`, takes the token first:
   `MapRow(th *java.Thread, rs *ResultSet, n int32) any`. The member is
   modelled as `{go: "$recv.MapRow($th, $0, $1)", thread: true}`, and a
   second entry says how a lambda becomes one:
   `"lambda:mapRow(Ljava/sql/ResultSet;I)Ljava/lang/Object;": {go: "jdbc.RowMapperFunc($0)", thread: true}`
   where `RowMapperFunc` is a func type with that method. `$0` is the
   Go func literal; it takes the token first when the `lambda:` entry
   says `thread: true`.

This confirms the security pack's assumption (its DECISIONS S9):
interfaces the application implements take `th` and the capitalised
method name, lambdas are wrapped in `XxxFunc` adapters, and
`Customizer<T>` is `func(T)` under convention 1. One correction: the
token is passed only for members marked `thread: true`. A member that
is not marked is called without it, and if the application's
implementation needs the token it takes the one bound to the goroutine
(`java.CurrentThread()`), so a pack that calls translated code on a
goroutine of its own binds its token first: `defer java.Bind(th)()`.

### An application class that implements a pack interface

The class gets a forwarder: an exported method with the capitalised
Java name and the erased signature of the modelled member (javac's
bridge method is the one forwarded, so `mapRow` returning `Owner`
satisfies `MapRow(...) any`). When the modelled member is
`thread: true` the application's method takes the token whatever its
body does, and the forwarder passes it on. The conversion from the
class to the interface's Go type is `java.UpTo[pack.Iface](x)`.

### An application class that extends a pack class

The base type's model entry has `embed: pack.Struct`. Then:

- the application's struct embeds `pack.Struct` by value at its root
  (the struct embeds `java.Object`, which holds the self pointer);
- the base class's constructors are modelled as bare init-method names
  on the struct (`"<init>(Ljava/lang/String;)V": {go: Init}`), called
  as `this.Struct.Init(args)` from the subclass's constructor and as
  `java.New1((*pack.Struct).Init, arg)` for `new Base(...)`;
- `instanceof Base` is the assertion to `As_<Struct>() *pack.Struct`,
  which the struct declares;
- the pack's Go code calls the methods the subclass overrides through
  the self pointer: `t.Self().(Hooks).MapPrimaryKey(th, rs)`. The
  subclass has those methods because overriding a modelled member
  makes a forwarder; a method the subclass does not override is the
  struct's own, promoted;
- `super.m()` on a modelled member whose template is a bare name is
  `this.Struct.M(args)`.

`fakepack.Template` and `fakepack.Extractor` in
[testdata/fakepack](testdata/fakepack) are worked examples, with the
cases `pack_templates` and `pack_callbacks`. For the pilot's
`JdbcPetVisitExtractor extends OneToManyResultSetExtractor`, the JDBC
pack needs `embed:` on `OneToManyResultSetExtractor`, its three
abstract methods modelled with `thread: true` if the base passes the
token, and `extractData` implemented on the struct.

When the embeddable type's Go type is the pointer to its struct
(`java.lang.Thread` is `*java.Thread`), a subclass instance converts
to it with `java.AsPtr` and it goes to `any` as its self pointer.

## Supported Java

Language level: what javac 21 accepts, minus what is listed under
"Diagnosed".

- **Classes**: top-level, nested static, inner (with the enclosing
  instance), local and anonymous (capturing locals), interfaces with
  default, static and private methods, abstract classes, enums (with
  fields, constructors, constant bodies, `values`, `valueOf`,
  `ordinal`, `compareTo`, switch), records (canonical and compact
  constructors, accessors, generated `equals`, `hashCode`,
  `toString`), sealed hierarchies, generics by erasure with javac's
  casts and bridge methods.
- **Initialisation**: field initialisers and initialiser blocks in
  textual order, constructor chaining (`this(...)`, `super(...)`),
  virtual calls from a superclass constructor reaching the subclass,
  static initialisation lazily on first use, once, re-entrant for the
  initialising thread, `ExceptionInInitializerError` and
  `NoClassDefFoundError` on failure.
- **Dispatch**: virtual and interface calls, `super.m()`,
  `Iface.super.m()`, overload resolution as javac resolved it,
  varargs.
- **Statements**: blocks, local variables (`var` included), `if`,
  `while`, `do`, `for`, enhanced `for` over arrays and `Iterable`,
  labelled `break` and `continue`, `switch` statements and expressions
  (constants, strings, enums, arrows, fall-through, `yield`, type
  patterns with guards, `case null`), `return`, `throw`, `try` with
  `catch` (multi-catch included), `finally` and resources (suppressed
  exceptions included), `synchronized`, `assert` (not evaluated, as on
  a JVM without `-ea`).
- **Expressions**: all operators with Java's arithmetic (wrapping
  integers, masked shifts, integer division by zero, float to integer
  saturation, `strictfp` results without fused multiply-add,
  compile-time constant folding), compound assignment with its
  implicit cast, `++` and `--`, string concatenation, the conditional
  operator with its boxing rules, `instanceof` with a binding, casts
  with `ClassCastException`, boxing and unboxing with the `valueOf`
  caches, array creation and access with bounds and store checks,
  lambdas and method references (static, bound, unbound, constructor,
  array constructor), class literals.
- **Evaluation order**: operands and arguments left to right where Go
  would not guarantee it.
- **Exceptions**: Java throwables are Go panics of the object; Go
  run-time panics (nil dereference, index, division, type assertion)
  become the Java exceptions with the JVM's messages, including the
  helpful `NullPointerException` messages (JEP 358) computed from the
  source.
- **Threads**: `volatile` fields, `synchronized` blocks and methods,
  `wait`/`notify`, `java.lang.Thread` (also as a superclass).
- **Also**: text blocks, labelled blocks, `Object.clone()` for
  `Cloneable` classes and arrays, `getClass()`, `Class.isInstance`,
  `cast` and `getSuperclass`, class literals of application and JDK
  types.

## The JDK surface

The model files are the exact list; `TestJDKModelNamesRealMembers`
keeps them honest. A member that is not listed is diagnosed
(`unmodelled-member`), as is a type (`unmodelled-type`).

| File | Types |
| --- | --- |
| `jdk-lang.yaml` (70 types, 688 members) | `Object` (with `wait`/`notify` and `clone`), `String`, `StringBuilder`, `StringBuffer`, `CharSequence`, the boxes, `Number`, `Math`, `StrictMath`, `Character`, `System`, `Class`, `Enum`, `Record`, `Comparable`, `Iterable`, `Runnable`, `AutoCloseable`, `Cloneable`, `Thread`, `ThreadLocal`, `Throwable` and 27 exception and error classes, `java.io.PrintStream`, `PrintWriter`, `StringWriter`, `Writer`, `IOException`, `java.nio.charset.Charset` and `StandardCharsets` |
| `jdk-util.yaml` (51 types, 492 members) | `Collection`, `List`, `Set`, `Map`, `Map.Entry`, `Iterator`, `ListIterator`, `Queue`, `Deque`, `ArrayList`, `LinkedList`, `ArrayDeque`, `HashMap`, `LinkedHashMap`, `TreeMap`, `HashSet`, `LinkedHashSet`, `TreeSet`, `EnumMap`, `EnumSet`, the sorted and navigable interfaces, `Collections`, `Arrays`, `Objects`, `Optional` and its primitive forms, `StringJoiner`, `UUID`, `Date`, `java.util.regex.Pattern`, `Matcher`, `MatchResult`, `java.net.URI` |
| `jdk-stream.yaml` (42 types, 208 members) | `Stream`, `IntStream`, `LongStream`, `DoubleStream`, `Collectors`, `IntSummaryStatistics`, `Comparator`, the `java.util.function` interfaces with their default methods, `Callable` |
| `jdk-math.yaml` (4 types, 118 members) | `BigDecimal`, `BigInteger`, `MathContext`, `RoundingMode` |
| `jdk-time.yaml` (22 types, 364 members) | `LocalDate`, `LocalTime`, `LocalDateTime`, `Instant`, `Duration`, `Period`, `OffsetDateTime`, `ZoneOffset`, `ZoneId`, `DayOfWeek`, `Month`, `ChronoUnit`, `DateTimeFormatter` |
| `jdk-concurrent.yaml` (32 types, 267 members) | `TimeUnit`, the atomics, `LongAdder`, `Lock`, `ReentrantLock`, `Condition`, `ReentrantReadWriteLock`, `CountDownLatch`, `Semaphore`, `CyclicBarrier`, `Executor`, `ExecutorService`, `Executors`, `Future`, `FutureTask`, `CompletableFuture`, `CompletionStage`, `ConcurrentHashMap`, `ConcurrentMap` |

What the runtime reproduces beyond signatures:

- **Strings** are Go strings holding WTF-8, indexed by UTF-16 code
  unit; `null` is `java.NullString`. `hashCode`, `compareTo`, case
  mapping (the final sigma included), `String.format` with its flags,
  date and time conversions and exceptions, `split`, `strip`, `repeat`
  and the rest follow the JDK.
- **Collections** have Java's iteration orders: `HashMap` and
  `HashSet` reproduce the JVM's bucket order (hash spreading, resize
  points, where a new node goes in its bucket), `ConcurrentHashMap`
  its own, `LinkedHashMap` insertion order, `TreeMap` comparator
  order. Fail-fast iterators throw
  `ConcurrentModificationException`; immutable collections throw
  `UnsupportedOperationException`.
- **BigDecimal** has Java's scale and rounding rules, `toString`,
  `toPlainString`, `equals` distinct from `compareTo`, `hashCode`,
  every `RoundingMode`, `MathContext`, and the JDK's exception
  messages.
- **java.time** is ISO calendar arithmetic with Java's overflow and
  clamping, `toString` and parsing formats, `DateTimeFormatter`
  patterns and the ISO constants.
- **Regex** is a backtracking engine in Java's flavour written for
  this runtime: possessive and lazy quantifiers, atomic groups,
  lookahead and lookbehind, named groups and backreferences, flags
  (inline too), POSIX and Unicode property classes, class
  intersection, `Matcher`'s `find`/`matches`/`lookingAt`, regions,
  `appendReplacement`, replacement group syntax, and
  `PatternSyntaxException` with the JDK's description and caret.
- **Double and float to text** is Java's shortest representation
  (`Double.toString`).

### Concurrency

On logical-thread tokens. A `java.lang.Thread` the program starts is a
goroutine with its own `*java.Thread`, which is both the Java object
and the token. Tokens are never shared between goroutines.

- `Thread`: constructors, `start`, `run`, `join`, `sleep`, `interrupt`
  (waking `sleep`, `wait`, `join` and the blocking calls below),
  `isAlive`, daemons, names (`Thread-N`, `pool-N-thread-M`), uncaught
  exceptions reported as the JVM reports them, the process waiting for
  threads that are not daemons. Subclasses of `Thread` work.
- Monitors: `synchronized` blocks and methods (re-entrant, released on
  every exit), `wait`, `wait(long)`, `notify`, `notifyAll`,
  `Thread.holdsLock`, `IllegalMonitorStateException`.
- `volatile` fields are read and written under a lock chosen by the
  field's address, which orders the accesses of different goroutines.
- Atomics: `AtomicInteger`, `AtomicLong`, `AtomicBoolean`,
  `AtomicReference`, `AtomicIntegerArray`, `AtomicLongArray`,
  `LongAdder`.
- Locks and synchronisers: `ReentrantLock` with `Condition`,
  `ReentrantReadWriteLock`, `CountDownLatch`, `Semaphore`,
  `CyclicBarrier` (without breakage), `TimeUnit`.
- Executors: fixed, single-thread, cached and virtual-thread-per-task
  pools, `submit`, `execute`, `invokeAll`, `shutdown`, `shutdownNow`,
  `awaitTermination`, `close`; `Future` with `get`, timeouts and
  `cancel`; `ExecutionException`, `TimeoutException`,
  `CancellationException`, `RejectedExecutionException`.
- `CompletableFuture`: `supplyAsync`, `runAsync`, `thenApply`,
  `thenAccept`, `thenRun`, `thenCompose`, `thenCombine`,
  `thenAcceptBoth`, `runAfterBoth`, `exceptionally`, `handle`,
  `whenComplete`, the `Async` forms of apply, accept, run and handle,
  `allOf`, `anyOf`, `complete`, `completeExceptionally`, `cancel`,
  `join`, `get`, `getNow`, `orTimeout`, `completeOnTimeout`. The order
  in which dependent stages run and the wrapping of exceptions in
  `CompletionException` follow the JDK's implementation.
- `ConcurrentHashMap`, with atomic `compute`, `merge` and friends and
  weakly consistent iterators.

**A lambda runs with the token of the thread that calls it.** A lambda
whose functional interface does not pass the token (a `Runnable`, a
`Function`) reads the token bound to the running goroutine and falls
back to its creator's. The goroutines this runtime starts are bound;
`java.RunMainThread` binds main; a pack binds with `java.Bind(th)`.

## Diagnosed

Each of these is a diagnostic, never a guess. `Kind` is one of the
names in the first table; for `unsupported-construct` the message
starts with the construct, as in the second.

| Kind | What |
| --- | --- |
| `unmodelled-member`, `unmodelled-type` | a JDK or framework member or type with no model entry, or none with a Go template |
| `outside-closure` | a call, construction or field access on an application class that was not requested |
| `thread-token` | a call that needs the token where none is in scope (a static initialiser) |
| `pack-template` | a model entry that cannot be applied (a functional type spelling type arguments whose class file is absent) |
| `go-build` | from `CheckBuild` only: the emitted Go does not compile |
| `unsupported-construct` | the constructs below |

| Construct | What |
| --- | --- |
| `string-identity` | `==` or `!=` on two `String` values. Go strings have no identity, so the result cannot be reproduced; `equals` is unaffected, and comparison with `null` works |
| `array-covariance` | an array used as an array of a supertype (`String[]` as `Object[]`, a `String[]` passed for a generic `T[]`), outside a varargs argument, where the elements are copied |
| `pattern` | record deconstruction patterns |
| `lambda`, `conversion` | a lambda for, or an object used as, a type the model does not describe as functional |
| (no prefix) | a class extending a framework class with no `embed`; a native method |
| `cast`, `catch`, `instanceof` | of a type with no model entry |
| `call`, `new`, `field`, `expression`, `switch`, `assignment`, `enum`, `constructor`, `method-reference`, `receiver` | forms the translator met and does not encode, each with the reason (a qualified super call on an enclosing class, a static field read through an expression with side effects, a call javac left unresolved, and similar) |

Unmodelled JDK areas a service is likely to touch, each a diagnostic
today: `java.util.Random`, `ThreadLocalRandom` and `SecureRandom`,
reflection (`getDeclaredMethods`, `Method`, `Field`), `Runtime`,
`java.io` files and streams, `java.nio.file`, parallel streams,
`PriorityQueue`, `BitSet`, `Locale`-dependent formatting,
`DecimalFormat`, `Scanner`, and the concurrent collections listed
under "Where the work stopped".

## Known differences from the JVM

These are not diagnosed. Each is a place where a program can observe
something else than on the JVM.

- **Stack traces are empty.** `getStackTrace()` returns no elements
  and an uncaught throwable prints its class and message only.
- **Identity hash codes** (`Object.hashCode`, `System.identityHashCode`,
  the default `toString`) are a counter, as arbitrary as the JVM's.
  Iteration order of a `HashSet` of objects without `hashCode` differs,
  as it does between JVM runs.
- **HashMap and ConcurrentHashMap tree bins.** Nine or more keys in one
  bucket of a table of 64 or more may iterate in another order.
- **`Set.of` and `Map.of`** iterate in argument order; the JVM's order
  is salted per run.
- **Array covariance in varargs** copies: a method that writes into an
  `Object...` parameter does not write into the caller's `String[]`.
- **Unpaired surrogates in string literals** are lost in the front
  end's JSON export.
- **`NullPointerException` messages naming a synthetic local**
  (`"<local4>"`, for a `switch` on a null string or a `for` over a
  null array) are not reproduced: the message names the expression.
- **Views that are copies**: `Arrays.asList`, `TreeMap.headMap` and
  friends, `List.reversed`, `subList` of a concurrent collection.
- **`Math` transcendental functions** (`exp`, `log`, `sin` and the
  rest) are Go's. The JDK's are within one unit in the last place of
  the true value and so are Go's, but not always on the same side:
  measured, `Math.exp(1)` prints `2.7182818284590455` on the JVM and
  `2.718281828459045` here. `Math.pow` with a whole exponent is
  computed exactly and rounded once, which matched the JVM where
  measured; with a fractional exponent it is Go's. `sqrt`, `floor`,
  `ceil`, `rint`, `abs` and the exact-arithmetic methods are exact.
- **`Object[]` views of typed arrays** are copies: for `(Object[])
  strings` in a varargs position and for a cast or pattern binding to
  `Object[]`, a write through the view does not reach the original.
- **Regex**: Unicode blocks (`\p{InGreek}`) and scripts beyond the
  common ones are refused with `PatternSyntaxException`; `CANON_EQ` is
  not modelled.
- **Time zones**: only fixed offsets. `ZoneId.of("Europe/Paris")`
  throws `UnsupportedOperationException`. The default zone is UTC.
- **Case mapping** uses Go's Unicode tables, which can be a Unicode
  version apart from the JDK's.
- **A token for code the runtime calls on an unbound goroutine.** A
  `toString` that takes a lock, called by a pack on a goroutine whose
  token was not bound, runs with a fresh token.
- **Monitors of values with no object header** (strings, boxes,
  arrays, runtime collections) are kept in a table and never freed.
- **A `ConcurrentHashMap` update inside its own compute function**
  deadlocks; the JVM throws or livelocks.
- **Cached thread pools** keep an idle thread for 60 seconds, as the
  JDK does, so a program that never shuts one down exits a minute
  late, as on the JVM.

## Where the work stopped

The owner's order was BigDecimal, java.time, regex, concurrency.

- BigDecimal, java.time and regex are done to the extent above, each
  with differential cases.
- Concurrency is done through `ConcurrentHashMap`. **Not done**:
  `CopyOnWriteArrayList`, `ConcurrentLinkedQueue`, the blocking
  queues, `ConcurrentSkipListMap`, `Collections.synchronizedX`,
  `ScheduledExecutorService`, `ForkJoinPool` beyond the common pool,
  `StampedLock`, `Phaser`, `Exchanger`, parallel streams. Each is an
  `unmodelled-member` or `unmodelled-type` diagnostic today.
- The corpus has 103 cases. Thin or absent: regex on supplementary
  characters and the less common flags, `DateTimeFormatter` with
  localised or optional sections, very large `BigInteger` arithmetic,
  class hierarchies with several levels of generic bridges, programs
  longer than a few hundred lines. The reviewer's held-out cases will
  show what else.
- The bean descriptor API (`jdbc.RegisterBean` tables) is not built;
  "Reflection" below says where it would go.
- Record deconstruction patterns, array covariance outside varargs and
  string identity are refused, not encoded.

## Reflection (target T13)

Not built, and not foreclosed. The translator holds, per class, in
`classInfo` ([build.go](build.go)): the fields with their types and
flags, the methods and constructors with descriptors, parameter names
and flags, the superclass and interfaces, and the javac tree with its
annotations. Each emitted class has a class object created in its
`init()`:

```go
Owner_class = java.NewClass("com.acme.Owner", "Owner", java.KindClass).
    Describe(isInstance, superclass)
```

`(*java.Class).Describe` ([rt/java/class.go](../../rt/java/class.go))
is the hook: today it carries the instance test and the superclass,
which is what `Class.isInstance`, `cast` and `getSuperclass` need. A
metadata table (fields with getter and setter funcs, methods with
invokers, constructors, annotations) would be a further argument to it
or a second call next to it, emitted from the same `classInfo` in
`emitClass` ([class.go](class.go)). The `jdbc.RegisterBean`
descriptors are the same data in another shape and would be emitted
from the same place.

## Readiness run

```bash
P=/Volumes/Storage/worktrees/jago-census/spring-petclinic-rest
GOWORK=off go run ./internal/translate/pilot \
    -jar $P/src/target/spring-petclinic-rest-4.0.2.jar \
    -classpath-file $P/cp.txt -release 17 \
    -javac-arg=-Amapstruct.defaultComponentModel=spring \
    -title "spring-petclinic-rest (pilot, T10)" \
    -op 'POST /api/owners' \
    -op 'POST /api/owners/{ownerId}/pets/{petId}/visits' \
    -op 'GET /api/owners' \
    -o internal/translate/PILOT-READINESS.md \
    $P/src/src/main/java \
    $P/src/target/generated-sources/openapi/src/main/java
```

It takes about six seconds. The tool computes each operation's closure
with `internal/closure`, translates the union, compiles it with
`CheckBuild`, translates the whole application as well, and writes
every diagnostic grouped and counted: the translator's (language
constructs, JDK members) apart from the packs' (framework members and
types, and constructs refused because of a framework type).

## Layout

| File | What |
| --- | --- |
| [translate.go](translate.go) | `Args`, `Result`, `Translate`, tainting |
| [gobuild.go](gobuild.go) | `CheckBuild` |
| [build.go](build.go) | the class and method tables, naming, dispatch, shells |
| [types.go](types.go), [conv.go](conv.go) | Java types, Go representations, conversions |
| [expr.go](expr.go), [call.go](call.go), [stmt.go](stmt.go) | expressions, calls and templates, statements |
| [class.go](class.go) | emission of classes, methods, constructors |
| [thread.go](thread.go) | the thread-token fixed point, file assembly |
| [npe.go](npe.go), [consts.go](consts.go) | NPE messages, constant folding |
| [record](record/main.go), [pilot](pilot/main.go) | the JVM recorder, the readiness run |
| [testdata/fakepack](testdata/fakepack) | a fake framework, its Go side and its model |
