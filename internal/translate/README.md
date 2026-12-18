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

It also does not emit Go that fails to compile. The Go of every method
is parsed, and type-checked against the runtime's source, inside
`Translate`; a method whose Go fails is emitted again as a stub with an
`internal` diagnostic that names the Java file and the method's line.
**The granularity is the Java method** (constructor, static
initialiser); the file's other methods are unaffected. Only Go in a
class's own declarations (its struct, its class object) cannot be
stubbed away, and then the diagnostic is on the class and the Result is
flagged by it (D42). The type check needs the runtime's Go source
(`Args.RuntimeDir`, this checkout by default); without it only the parse
is checked.

## Evidence

Measured, on Temurin 21.0.13 (`/usr/libexec/java_home -v 21`) for the
Java 21 cases and Temurin 25.0.5.1 for the Java 22 to 25 ones:

- 151 differential cases under [testdata/cases](testdata/cases). Each
  is a plain Java program whose standard output and exit status were
  recorded on the JVM by [record](record/main.go). `TestDifferential`
  translates each case, builds it with `go build`, runs it and compares
  standard output byte for byte and the exit status. All 151 pass (the
  nine that need Java 22 to 25 are skipped, with a message, when
  `JAGO_JAVA25_HOME` is not set). The first 103 were written by the first
  maker; the next 28 answer the first independent review
  ([docs/reviews/translator-review.md](../../docs/reviews/translator-review.md),
  rejected) and include copies of the reviewer's programs under the
  names `*_reviewer` (never edited, recorded again on the JVM); the last
  nine are the Java 22 to 25 work (D40 to D52): `unnamed_variables`,
  `unnamed_patterns`, `flexible_constructors`, `compact_source_file`,
  `gatherers_scoped_values` (release 25), and `record_patterns`,
  `sequenced_collections`, `zoned_datetime`, `jdk_additions` (release 21).
  A case that needs a newer release says so in `release.txt`.
- `TestRefusals` (on [testdata/refusals](testdata/refusals)): programs
  whose own `main` uses a refused construct, so they cannot run as
  cases: the diagnostics each must report (kind, line, message), that
  every diagnostic has a real line, and that the Go emitted around the
  refused methods builds (`CheckBuild`). The reviewer's string-identity,
  shell, native-method, covariance and zone programs are there.
- `TestStubsAndTaint` (on the case `diagnosed`): each refused construct
  is a stub in `NotEmitted`, the method that calls one is in `Tainted`,
  the rest are translated, and every diagnostic has file, line, kind,
  message and method.
- `TestThreadTokenErasure` (on the case `thread_token`): which methods
  take the token.
- `TestDeterministic`: translating the first twelve cases again gives
  identical bytes, three times.
- `TestGoCheckStubs` (on the refusal program `go_check_probe`): three
  wrong model entries, in a method, a lambda and an inner class, each
  make exactly that method a stub with an `internal` diagnostic naming the
  Java method; callers are tainted, neighbours translated.
- `TestSymbolsFields`: `Symbols`' embedded types and fields match the
  structs emitted for eleven cases.
- `TestJDKModelNamesRealMembers`: every key of every `jdk-*.yaml`
  entry (about 2,800) names a real member of the JDK, checked by
  reflection on the same JDK (the Java 22 to 25 entries on
  `JAGO_JAVA25_HOME`, reported as not checked without it).
- In `rt/java`, `TestZoneRulesAgainstJDK`: the offsets of 66 region
  zones against the JDK's own tz database (D46).
- In `rt/java`, tests against data the JDK wrote (generators under
  `rt/java/gen`, committed with their output): `TestFdlibmAgainstJDK`
  (35,060 inputs of 21 `StrictMath` functions, bit-equal),
  `TestCaseMappingAgainstJDK` (9,739 strings) and
  `TestWordBreaksAgainstJDK` (18,775), `TestFdlibmHasNoFusedMultiplyAdd`
  (the compiler's output for a fused instruction).
- [PILOT-READINESS.md](PILOT-READINESS.md): the pilot service
  (spring-petclinic-rest), run again after the repairs: in the closures
  of its three operations and in the whole application no diagnostic is
  the translator's (the refusals added by the repairs reach none of its
  code); of the 225 methods in the three closures 213 are translated
  clean, the rest wait on framework members the packs have yet to model.
  The report's `go build` step of the emitted closure did not run to
  the end in this checkout: it failed in `rt/jdbc/internal/pgwire`
  (`undefined: warmCache`), another maker's uncommitted edit, not in the
  emitted Go; the previous run's build passed.

### Generators (third and fourth rounds, D58 to D85)

Thirteen differential generators, one per family of the JDK surface, under
[testdata/gen](testdata/gen). Each is a Java program (`gen.<family>.Main
<seed> <ops>`) that draws operations from a seeded random source, runs
them, and prints each operation with its result or its exception's class
and message. [record](record/main.go) runs it on the JVM (`-gen`) and
commits the traces gzipped with their SHA-256 in `DIGESTS`, for JDK 21
and, with `JAGO_JAVA25_HOME` set, JDK 25 (a `trace-<seed>.jdk25.txt.gz`
where the two differ). `TestGenerators` translates each generator with
the translator itself, runs the Go with the same seeds and reports the
first line where the output leaves the JVM's, with the operation; a
seed that runs past `JAGO_GEN_TIMEOUT` (3 minutes) is stopped and its
goroutines dumped. `make translate-diff` replays every committed trace
(no JVM); `make translate-gen-record` rewrites them; `make
translate-gen-check` re-runs the JVM and fails if a digest moved.

| Family | Seeds × operations | Decision |
| --- | --- | --- |
| `lists` (List, ArrayList, LinkedList, the immutable and unmodifiable lists, views, `Collections`) | 10 × 5,000 | D55 to D59, D84 |
| `maps` (HashMap, LinkedHashMap, TreeMap, EnumMap, the sets, views, sequenced views) | 13 × 5,000 | D63, D64, D84 |
| `concurrent` (ConcurrentHashMap, CopyOnWriteArraySet, LinkedBlockingQueue, single-threaded) | 8 × 5,000 | D65 |
| `queues` (ArrayDeque, Deque, Queue, reversed deques) | 8 × 5,000 | D66 |
| `format` (Formatter, `String.format`, `formatted`, `printf`, Formattable) | 8 × 4,000 | D67, D89 |
| `formatb` (floating point, BigDecimal, malformed specifiers, indexes, date/time, Formattable) | 4 × 1,500 | D89 |
| `time` (every modelled java.time type) | 8 × 4,000 | D68, D-time |
| `timeb` (java.time's core at its edges: epoch days at the range limits, leap days and month ends, every unit on every type, `until` in every unit, overflow of every `Math.*Exact`, `Long.MIN_VALUE` on every `minus`, period and duration normalisation, raw `compareTo` and `hashCode`, every exception message) | 4 × 3,000 | D-time |
| `bignum` (BigDecimal, BigInteger, MathContext, RoundingMode) | 8 × 4,000 | D69, D-bigdecimal |
| `bignumb` (BigDecimal division, rounding and scale at their edges: ties, preferred scales, scales near the int limits, `sqrt`, every ArithmeticException message) | 4 × 1,500 | D-bigdecimal |
| `strings` (String, StringBuilder, StringBuffer, Character, CharSequence) | 10 × 4,000 | D70, D84 |
| `numbers` (Math, StrictMath and the number boxes) | 8 × 4,000 | D72 |
| `misc` (Optional, Objects, Arrays, UUID, Base64, StringJoiner) | 8 × 4,000 | D73 |
| `streams` (Stream, the primitive streams, Collectors) | 9 × 4,000 | D74, D84, D85 |
| `regex` (Pattern, Matcher, MatchResult, String's regex methods; patterns from a grammar of Java's syntax) | 8 × 3,000 | D80 |
| `uri` (java.net.URI: parsing, components, equals, hashCode, compareTo, normalize, resolve, toASCIIString) | 8 × 3,000 | D81 |

All 112 committed seeds agree with JDK 21. Seeds 101 to 140 and 201 to
260 of every generator (1,300 runs, recorded on JDK 21 and 25, not
committed; the eleven seeds that found a defect were then committed)
agree with JDK 21 (D84). Where JDK 25 differs see "JDK 21 against JDK
25" under Known differences.

**Default-deny by evidence, operation by operation** (D58, D75, D82).
`TestJDKCoverage` classifies every member of every `jdk-*.yaml` file
and writes the table
[packs/models/jdk-coverage.tsv](../../packs/models/jdk-coverage.tsv). A
member stays only when a program that uses it (a case, a Java 22 to 25
case, or a generator seed) agrees with the JVM as translated and
**disagrees when that member is withheld or its result perturbed**
(`JAGO_MUTATE`); the table names the program and the mutation. A use is
a call, a field read, a constructor (a superclass's too), a super call,
a lambda or method value the runtime calls through the member's
functional interface, or an application override the runtime calls
through the member. Entering the method that contains a use is not
evidence. With `JAGO_WRITE_COVERAGE=1` the test searches for evidence
(up to twelve programs per member, each skipped and perturbed: most of
an hour) and writes the table; without it, it runs each member's named
program once with the named mutation and fails unless the program uses
the member and disagrees with the JVM (about a minute and a half), or
when a member has no row. Every other member was removed, so its use is an
`unmodelled-member` diagnostic; a JDK class's own `toString`, `equals`
or `hashCode` without evidence is refused on every route, including
`Object` dispatch, concatenation and collections, at run time
(`denied_overrides.go`, D83).

The recorded outputs are never edited by hand:

```bash
GOWORK=off go run ./internal/translate/record            # every case
GOWORK=off go run ./internal/translate/record name ...   # these cases
GOWORK=off go vet ./internal/translate/... ./rt/java/... &&
GOWORK=off go test ./internal/translate/... ./rt/java/...
```

### Recording and running the Java 22 to 25 cases

The base release is 21: the recorder uses `$JAGO_JAVA_HOME`, else
`/usr/libexec/java_home -v 21`, and refuses a JDK that is not 21. A case
whose directory has `release.txt` (`25`) is recorded with `--release 25`
on the JDK in `JAGO_JAVA25_HOME`, and without that variable the recorder
skips it and says so:

```bash
export JAGO_JAVA25_HOME=/path/to/jdk-25/Contents/Home
GOWORK=off go run ./internal/translate/record unnamed_variables   # a Java 25 case
GOWORK=off go test ./internal/translate/...                       # runs them too
GOWORK=off go run ./internal/translate/record -on25               # JDK 21 cases on JDK 25
```

`go test` without `JAGO_JAVA25_HOME` skips those cases ("needs Java 25:
set JAGO_JAVA25_HOME ..."); `JAGO_JAVA_HOME` should be a JDK 21 (or
later) for the front end of the others. `-on25` changes nothing on disk:
it compiles the Java 21 cases with JDK 21 and prints the ones whose
output differs on a JDK 25 JVM (D50).

`JAGO_CASE=<regexp>` limits `TestDifferential` to matching cases and
`JAGO_KEEP=<dir>` keeps the generated module for inspection. A case
may have a `diagnostics.txt` beside it: the diagnostics the translator
must report for it (the case `diagnosed` does).

The cases, by what they exercise:

- **Arithmetic and primitives**: int_overflow, long_math, int_division,
  shifts_bits, conversions, float_double, char_arith, boxing,
  ternary_boxing, integer_api, math_api, math_fdlibm, math_ulps_reviewer,
  eval_order, wrappers_compare, equality, identity_refusals,
  format_special_values, format_hex_float, printf_rounding_reviewer.
- **Strings**: strings_utf16, string_api, string_concat, string_format,
  format_flags, string_switch, stringbuilder, text_blocks,
  char_counting, text_processing, regex_basic, string_case_mapping,
  case_locale_reviewer.
- **Classes and dispatch**: basics_classes, inheritance, polymorphism,
  interfaces, iface_members, iface_super_calls, iface_super_diamond,
  overloads, varargs, ctor_chains, static_init, init_order,
  class_init_failure, class_init_reviewer, static_members,
  nested_classes, inner_classes_more, object_methods, go_names.
- **Enums, records, generics, patterns**: enums, enum_advanced,
  records, records_more, generics, generics_more, nested_generics,
  erasure_casts, erasure_bridges, erasure_reviewer_d1, patterns,
  switch_classic.
- **Control flow and exceptions**: control_flow, labeled_flow,
  exceptions_basic, exceptions_finally, exceptions_more, finally_flow,
  npe_messages, null_handling.
- **Lambdas**: lambdas, captures, functional_compose, iterable_impl,
  iterators_custom.
- **Collections and streams**: arrays_basic, array_identity,
  arrays_sorting, collections_list, list_ops, deques, hashmap_order,
  maps_ordered, sets_maps, treemap_nav, treemap_nav_reviewer,
  views_writethrough, enummap_put, aslist_writethrough_reviewer,
  iterators_views_reviewer, toarray_fidelity, comparable_sort,
  optional_api, optional_streams, streams_more, model_probe_reviewer,
  model_probe2_reviewer, behind_refusals_reviewer.
- **BigDecimal, java.time, URI**: bigdecimal, bigdecimal_more,
  time_basic, time_more, time_offset_uuid, time_zone_ids,
  time_formatter_smart, time_iso_years, date_business, uri_objects.
- **Concurrency**: threads_basic, synchronized_blocks, atomics_locks,
  executors_futures, completable_future, concurrent_hashmap,
  concurrency_pipeline.
- **Packs and the token**: pack_templates, pack_callbacks,
  thread_token, advised_calls.
- **Whole programs**: algorithms, recursion, matrix_ops,
  linked_structures, state_machine, parser, gof_patterns,
  queue_simulation, pilot_shapes.
- **Java 22 to 25**: unnamed_variables, unnamed_patterns,
  flexible_constructors, compact_source_file, gatherers_scoped_values
  (release 25).
- **Java 21 features and JDK members added with them**: record_patterns,
  sequenced_collections, zoned_datetime, jdk_additions.
- **Refusals**: diagnosed, and under testdata/refusals the programs
  named above, `record_accessor_merge`, `go_check_probe`,
  `gatherer_custom`, `zone_regions`.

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
    // RuntimeDir: the Go source the emitted package is type-checked
    // against (the root of a module with rt/java ...); this checkout's
    // by default, "" and no checkout: only parsed.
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
| `Symbols.Classes` | internal class name to Go type, file, whether it is an interface or a shell, `Embed` (the Go type its struct embeds) and `Fields` (each declared field: Java name, Go name, Go type, descriptor, static, final, and a static field's `_ref` function; instance fields in declaration order, then static ones) |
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

Language level: what javac 25 accepts (Java 22 to 25 included, below),
minus what is listed under "Diagnosed".

### Java 22 to 25 language and API features

Each is encoded with differential cases recorded on JDK 25 (D40 to D48),
or refused with a diagnostic and a refusal program, or needs nothing:

| Feature | Release | Outcome |
| --- | --- | --- |
| Unnamed variables and patterns (`_`): lambda parameters, locals, `for`, `catch`, try-with-resources, `instanceof`, record components, `case Circle _`, several in one scope | 22 | **encoded**: `unnamed_variables`, `unnamed_patterns` |
| Statements before `super(...)`/`this(...)` (flexible constructor bodies) | 25 | **encoded**: `flexible_constructors` |
| Module import declarations (`import module java.base;`) | 25 | nothing to do (javac's): `compact_source_file` |
| Compact source files and instance `main` | 25 | **encoded** (the class is the file's; the launcher's order of `main` forms is in the test glue): `compact_source_file` |
| Markdown documentation comments (`///`) | 23 | nothing to do (the front end ignores comments): `compact_source_file` |
| Stream gatherers: `Stream.gather`, `Gatherers.windowFixed/windowSliding/fold/scan`, `Gatherer.andThen` | 24 | **encoded**: `gatherers_scoped_values`. **Refused**: a gatherer someone writes (`Gatherer.of/ofSequential`), `Gatherers.mapConcurrent`: `gatherer_custom` |
| `ScopedValue` (`where`, `run`, `call`, `get`, `isBound`, `orElse`, `orElseThrow`, `Carrier.get`) | 25 | **encoded**: `gatherers_scoped_values`. Not modelled: structured concurrency (preview in 25) |
| Sequenced collections (`getFirst`, `getLast`, `addFirst`, `putFirst`, `reversed`, `sequencedKeySet`, ...) | 21 | **encoded** to the extent in D45: `sequenced_collections` |
| Record patterns nested to any depth, generic records, `when` guards, `case null`, exhaustive sealed switches, qualified enum labels | 21 | **encoded**: `record_patterns`; a switch with two labels on a record with a non-plain accessor is **refused** (D41): `record_accessor_merge` |

Primitive patterns (JEP 507) and flexible-constructor-adjacent previews
are not final in 25 and not handled.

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
| `jdk-lang.yaml` (76 types, 725 members) | `Object` (with `wait`/`notify` and `clone`), `String`, `StringBuilder`, `StringBuffer`, `CharSequence`, the boxes, `Number`, `Math`, `StrictMath`, `Character`, `System`, `Class`, `Enum`, `Record`, `Comparable`, `Iterable`, `Runnable`, `AutoCloseable`, `Cloneable`, `Thread`, `ThreadLocal`, `Throwable` and 27 exception and error classes, `java.io.PrintStream`, `PrintWriter`, `StringWriter`, `Writer`, `IOException`, `InputStream`, `ByteArrayInputStream`, `ClassLoader` (resources), `ScopedValue`, `java.nio.charset.Charset` and `StandardCharsets` |
| `jdk-util.yaml` (60 types, 574 members) | `Collection`, `List`, `Set`, `Map`, `Map.Entry`, `Iterator`, `ListIterator`, `Queue`, `Deque`, `ArrayList`, `LinkedList`, `ArrayDeque`, `HashMap`, `LinkedHashMap`, `TreeMap`, `HashSet`, `LinkedHashSet`, `TreeSet`, `EnumMap`, `EnumSet`, the sorted and navigable interfaces, `Collections`, `Arrays`, `Objects`, `Optional` and its primitive forms, `StringJoiner`, `UUID`, `Date`, `java.util.regex.Pattern`, `Matcher`, `MatchResult`, `java.net.URI`, `Locale`, `Base64`, `Properties`, `CopyOnWriteArraySet`, `java.security.SecureRandom`, the sequenced interfaces |
| `jdk-stream.yaml` (44 types, 214 members) | `Stream`, `IntStream`, `LongStream`, `DoubleStream`, `Collectors`, `Gatherer` and the built-in `Gatherers`, `IntSummaryStatistics`, `Comparator`, the `java.util.function` interfaces with their default methods, `Callable` |
| `jdk-math.yaml` (4 types, 118 members) | `BigDecimal`, `BigInteger`, `MathContext`, `RoundingMode` |
| `jdk-time.yaml` (29 types, 492 members) | `LocalDate`, `LocalTime`, `LocalDateTime`, `Instant`, `Duration`, `Period`, `OffsetDateTime`, `ZonedDateTime`, `ZoneOffset`, `ZoneId` (fixed offsets and 591 verified region zones, D46), `ZoneRules` (`getOffset`), `Clock`, `DayOfWeek`, `Month`, `ChronoUnit`, `ChronoField`, `DateTimeFormatter` |
| `jdk-concurrent.yaml` (37 types, 287 members) | `TimeUnit`, the atomics, `LongAdder`, `Lock`, `ReentrantLock`, `Condition`, `ReentrantReadWriteLock`, `CountDownLatch`, `Semaphore`, `CyclicBarrier`, `Executor`, `ExecutorService`, `ScheduledExecutorService`, `ThreadFactory`, `Executors`, `Future`, `FutureTask`, `CompletableFuture`, `CompletionStage`, `ConcurrentHashMap`, `ConcurrentMap`, `LinkedBlockingQueue`, `BlockingQueue` |

What the runtime reproduces beyond signatures:

- **Strings** are Go strings holding WTF-8, indexed by UTF-16 code
  unit; `null` is `java.NullString`. `hashCode`, `compareTo`, case
  mapping (tables measured on the JDK, the one-to-many mappings and the
  final sigma included, D34), `String.format` with its flags (`%a`
  and the upper-case `%E %G %A` included, D31), date and time
  conversions and exceptions, `split`, `strip`, `repeat` and the rest
  follow the JDK.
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
  patterns resolved as the JDK's `ResolverStyle.SMART` (a day past the
  end of the month is clamped) and the ISO constants (`ISO_LOCAL_DATE`,
  `ISO_DATE` with its optional offset, `BASIC_ISO_DATE`) resolved
  STRICT (D33).
- **Math and StrictMath** transcendental functions are fdlibm 5.3,
  ported (D35); `sqrt`, `floor`, `ceil`, `rint`, `abs` and the
  exact-arithmetic methods are exact.
- **Views** (`Arrays.asList`, `subList`, the windows and descending
  views of `TreeMap` and `TreeSet`, `reversed()`, the keys, values and
  entries of a map, the `Collections.unmodifiable*` wrappers) read and
  write through to what they view (D36).
- **Regex** is JDK 21's `java.util.regex`, ported (D80): the parser
  with its messages and cursor, the same node graph, UTF-16 positions,
  regions, `flags()`, `hitEnd`/`requireEnd`, replacement syntax, and the
  JDK's Unicode data. Refused by name: `\N{name}`, `\X`, `\b{g}` and
  `CANON_EQ` (`(?c)`), a `regex` diagnostic for a constant pattern and an
  `UnsupportedOperationException` from `Pattern.compile` otherwise.
- **URI** is JDK 21's `java.net.URI`, ported (D81), with
  `toASCIIString`'s NFC from the JDK's normalisation data.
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
| `outside-closure` | a call, construction, class literal, lambda, field read or write, enum switch label or superclass that is an application class that was not requested (a shell, D29); a type test, a catch or a cast to one is not a use of its members |
| `thread-token` | a call that needs the token where none is in scope (a static initialiser) |
| `pack-template` | a model entry that cannot be applied (a functional type spelling type arguments whose class file is absent) |
| `go-build` | from `CheckBuild` only: the emitted Go does not compile |
| `internal` | the translator's own check of the Go it emitted (D42): a method's Go did not parse or did not type-check, the method is a stub (kind `internal`, message "generated Go does not parse/type-check: ..."); or a failure no stub removes, in a class's own declarations |
| `unsupported-construct` | the constructs below |

| Construct | What |
| --- | --- |
| `string-identity` | `==` or `!=` where both operands can be a String at run time: `String`, `Object`, `CharSequence`, `Comparable`, `Serializable`, a type variable, a wildcard, or a ternary of them (D27). Go strings have no identity, so the result cannot be reproduced. `equals`, comparison with `null`, comparison of two compile-time constants, and `==` where either side cannot be a String (an application class, a box, an array) are unaffected |
| `array-covariance` | an array used as an array of a supertype (`String[]` as `Object[]`, a `String[]` passed for a generic `T[]` or to an application method's varargs), where a copy would lose write-through and `ArrayStoreException` (D37). A JDK member that only reads its varargs is given a copy |
| `time-zone` | `ZoneId.of` of a constant region id the JDK has and the runtime does not accept: the 13 `SystemV/*` aliases (D46). Fixed offsets and the 591 verified region ids are fine |
| `fair-lock` | `new ReentrantLock(b)`, `ReentrantReadWriteLock(b)` or `Semaphore(n, b)` where `b` is not the constant `false`: the runtime does not grant in arrival order (D60) |
| `time-pattern` | `DateTimeFormatter.ofPattern` of a constant pattern with a letter or section the runtime does not implement (D60) |
| `regex` | `Pattern.compile`, `Pattern.matches` or a `String` regex method with a constant pattern using `\N{name}`, `\X`, `\b{g}` or `CANON_EQ` (D80) |
| `string-constant` | a string constant holding U+FFFD, which is how the front end gives a lone surrogate (D76) |
| `pattern` | a switch with two labels that deconstruct the same record class when one of its accessors is not a plain read (javac merges such labels differently in 21 and 25; D41); a record pattern for a type that is not a record the translator has a declaration of |
| `lambda`, `conversion` | a lambda for, or an object used as, a type the model does not describe as functional |
| (no prefix) | a class extending a framework class with no `embed`; a native method |
| `cast`, `catch`, `instanceof` | of a type with no model entry |
| `call`, `new`, `field`, `expression`, `switch`, `assignment`, `enum`, `constructor`, `method-reference`, `receiver` | forms the translator met and does not encode, each with the reason (a qualified super call on an enclosing class, a static field read through an expression with side effects, a call javac left unresolved, and similar) |

Unmodelled JDK areas a service is likely to touch, each a diagnostic
today: `java.util.Random` and `ThreadLocalRandom` (`SecureRandom`'s
constructor and `nextBytes` are modelled), reflection
(`getDeclaredMethods`, `Method`, `Field`), `Runtime`, `java.io` files
and streams (`InputStream` and `ByteArrayInputStream` are modelled),
`java.nio.file`, `java.net.http` and `java.net.URL`, parallel streams,
`PriorityQueue`, `BitSet`, `Locale`-dependent formatting (in a
non-English default locale, D61),
`DecimalFormat`, `Scanner`, a user-written `Gatherer`, and the
concurrent collections listed under "Where the work stopped".

## Known differences from the JVM

This is the one list. Each item is a place where a program can observe
something else than on the JVM, with the generator or case that shows it.
The items under "Inherent to the JVM" and "Inputs" are (a): inherent to
the JVM (its scheduler, its identity hashes, its intrinsics, its heap)
or to the input the service is run with, and named rather than matched.
The items under "Residue of a repair" are not inherent: the round-3
review judged four of them (b), needing a fix or a restriction (the
`ConcurrentHashMap` self-update deadlock, the JDK's internal casts on
polluted data, `toArray(IntFunction)`'s array type, the scheduled pool's
class), and they remain open. Where the translator can refuse instead,
it does (see "Diagnosed" and "Failing loudly" below).

**Inherent to the JVM, named**

- **Recovery from stack exhaustion** is outside the supported region.
  The fourth review's `stack_deep` caught StackOverflowError after a
  fixed depth on HotSpot while Go completed the recursion. There is no
  portable matching depth.

- **`Math.sin` and `Math.cos`** are fdlibm's (`StrictMath`'s); HotSpot's
  are intrinsics that differ by at most one ulp on about 7% of inputs
  (Temurin 21.0.13, arm64, 200,000 inputs;
  [Measure.java](../../rt/java/gen/fdlibm/Measure.java)), and they return
  the NaN `7ff0000000000001` for NaN and infinite arguments where fdlibm
  propagates or returns the default NaN (case `r2_math_sin_cos`'s finding;
  the `numbers` generator prints `StrictMath`'s exact value and whether
  `Math` is within one ulp of it). Every other `Math` and `StrictMath`
  function agreed bit for bit in the `numbers` generator, NaN payloads
  included (D72).
- **Identity hash codes** (`Object.hashCode`, `System.identityHashCode`,
  the default `toString`, and so an enum's `hashCode`) are a counter, as
  arbitrary as the JVM's, which differ between JVM runs; so is any order
  or value built on them: a `HashSet` of objects without `hashCode`,
  `MathContext.hashCode` (removed from the model, D69), the order of
  keys with equal hashes and no comparable order in a `HashMap` tree bin
  (`tieBreakOrder`, maps generator, D63), the order a `DateTimeParseException`
  lists unresolved fields in (D68), the `toString` of an `EnumMap` entry
  whose mapping was removed (maps generator, D84).
- **`Set.of` and `Map.of`** iterate in argument order; the JVM's order is
  salted per run (lists and maps generators print them sorted). The salt
  also decides whether `Set.of`, `Set.copyOf` or `Map.copyOf` finds an
  element or key whose hash code changed after it was added, or that
  broke `hashCode`'s contract (D84).
- **`ConcurrentHashMap` iteration during modification** is weakly
  consistent on both sides but sees different interleavings (D65, case
  `r2_cc_chm`; the concurrent generator does not modify during
  iteration).
- **Messages of implicit exceptions in hot code.** HotSpot may throw a
  preallocated `NullPointerException`, `ArithmeticException` or
  `ArrayIndexOutOfBoundsException` without a message once a site is hot
  (`OmitStackTraceInFastThrow`, on by default); the runtime always gives
  the message. The generators run the JVM with
  `-XX:-OmitStackTraceInFastThrow`.
- **Lengths the heap may not hold.** An array or string length below
  HotSpot's limit (2^31 - 3) that the heap cannot hold is an
  `OutOfMemoryError: Java heap space` on a JVM with that heap; the
  runtime allocates. Lengths past the limit throw as the JVM does (D73).
- **Stack traces are empty**: `getStackTrace()` returns no elements and
  an uncaught throwable prints its class and message only.
- **Monitors of values with no object header** (strings, boxes, arrays,
  runtime collections) are kept in a table and never freed; a
  `ConcurrentHashMap` update inside its own compute function deadlocks
  where the JVM throws or livelocks; cached thread pools keep an idle
  thread 60 seconds, as the JDK does.

**Inputs of the service** (configuration, not code)

- **The default locale** (D61, D79) is `JAGO_USER_LANGUAGE` and
  `JAGO_USER_COUNTRY` (unset: English). A default language other than
  English is refused at startup, by name, with exit status 3, before the
  program runs.
- **The default time zone** (D68) is `JAGO_USER_TIMEZONE` (unset: the
  region `UTC`); region zones answer from Go's tz database where the
  offsets were shown equal to the JDK's (D46, `TestZoneRulesAgainstJDK`).
- **JDK 21 against JDK 25.** The runtime is JDK 21's. Measured on JDK
  25.0.5.1 by the generators and the corpus: `%tF`'s year field and the
  Formatter parser's message for a lone `t` (format); `BigDecimal.valueOf`
  of NaN or infinity (bignum); the case mappings and `Character`
  properties of characters Unicode 16 added (strings); `Long.parseUnsignedLong`'s
  messages (numbers); `copyOfRange` of wrapping lengths and
  `UUID.fromString`'s empty group (misc); `removeFirst` and `removeLast`
  of an empty immutable list (`List.of`, `List.copyOf`), which JDK 25
  answers with `UnsupportedOperationException` (lists); the order of a
  `ConcurrentHashMap` built from a map or by `putAll` (concurrent, and
  case `concurrent_hashmap`, D50); `Integer.parseUnsignedInt`'s messages
  (numbers); a `URISyntaxException`'s input, which JDK 25 trims, and the
  NFC of the scripts Unicode 16 gave compositions (Tulu-Tigalari, Gurung
  Khema, Kirat Rai and others, uri, D81). The [round-four historical
  replay](../../docs/reviews/translator-round4/historical.md) matched
  JDK 21 on 1,300 runs and JDK 25 on 575. The other 725 transcripts
  differed. Classifying the first difference does not explain every
  subsequent difference in the same run.

**Front end, not the translator's (reported)**

- **A lone surrogate in a string constant** arrives as U+FFFD: the front
  end (`internal/frontend`) decodes the javac export's JSON strings with
  `encoding/json`. The translator refuses every string constant holding
  U+FFFD (`string-constant`, D76), so a program that writes U+FFFD on
  purpose is refused too. Strings made at run time keep their surrogates.

**Failing loudly at run time (never a wrong answer)**

- **Locale-dependent behaviour not modelled** (D47, D61, D79):
  `toLanguageTag` of a locale that is not a plain language and region;
  case mapping with an explicit Turkish, Azeri or Lithuanian `Locale`.
  A non-English default locale stops the program at startup.
- **Regex constructs not modelled** (D80): `\N{name}`, `\X`, `\b{g}`
  and `CANON_EQ` in a pattern built at run time
  (`UnsupportedOperationException` from `Pattern.compile`; a constant
  pattern is refused at translation).
- **A JDK class's `toString`, `equals` or `hashCode` without evidence**
  (D83), reached through `Object`, concatenation or a collection:
  a `NotModelled` panic naming the member (`rt/java/denied_overrides.go`).
  Java cannot catch it. An unhandled refusal exits with status 2.
- **Array identity or component type lost** (D87). Calling `toArray`
  on a collection or stream with a raw `IntFunction` and an erased
  `Object[]` result is refused at translation. Comparing two empty
  arrays without distinct backing storage or receiving a different
  array type from an erased generator can stop with `Unsupported`,
  also outside Java's exception hierarchy.
- **`toLowerCase` of a string with a capital sigma and a supplementary
  character** (D34): the JDK's word-break iterator decides a final sigma
  there in ways no rule set reproduced.
- **`DateTimeFormatter` pattern letters** outside `uyDMLdQqEahKkHmsSn`
  and optional sections `[...]` (refused at translation when the pattern
  is a constant, D60; thrown when it is built otherwise); resolving
  aligned weeks; lenient text parsing (D68).
- **`%tZ`** of a region zone other than UTC and GMT (D67).
- **Region time zones** the JDK has and Go's database lacks (D46).
- **A narrower array cast to `Object[]`** (D37).

**Residue of a repair (each the smaller of two evils, named in its
decision)**

- **Casts inside the JDK on a heap-polluted collection** (D28): javac's
  casts are reproduced; a cast the JDK's own code makes is reproduced
  only for the joiners, sorts and `toArray` (case `erasure_casts`).
- **`toArray(IntFunction)`** (D30): a generator that returns an array of
  a type other than the call's static one is not reproduced.
- **A reversed `LinkedHashMap` view** (D45): `compute`, `merge` and
  `putIfAbsent` on `reversed()` insert where the base map would.
- **A scheduled pool's class** (D47) is the plain pool's.
- **Record accessors and javac's merging** (D41): an accessor that is a
  plain read is read the number of times javac's merging reads it, which
  nothing can observe.

## Where the work stopped

Fourth round (D76 to D85, the round-3 review): every finding is fixed or
refused by name. URI is the JDK's, ported; regex is a clean-room engine
measured on the JVM (D88); each has a generator (family 12 and 13, and 12b); the evidence rule is operation-level
(D82). What that leaves:

- The four residue items the round-3 review judged (b) (see "Residue of
  a repair") are not fixed.
- The round-3 reviewer's own generators, rerun on this tree: the stream
  callback program (`flowstreams`) agrees on both seeds; `auditformat`,
  `auditlists` and `auditmaps` agree; `auditstreams` and `auditstrings`
  call overloads the model does not have and are refused; `audittime`
  differs only in the unresolved-field order of D68 (identity hashes).
- Members removed for want of operation-level evidence are diagnostics
  until a case or generator gives them some (`prune.txt` lists them).
- Concurrency beyond the types above (`CopyOnWriteArrayList`,
  `ConcurrentLinkedQueue`, the other blocking queues,
  `ConcurrentSkipListMap`, `Collections.synchronizedX`, scheduled pools of
  more than one thread, `StampedLock`, `Phaser`, `Exchanger`, parallel
  streams) is an `unmodelled-member` or `unmodelled-type` diagnostic.
- The bean descriptor API (`jdbc.RegisterBean` tables) is not built;
  "Reflection" below says where it would go.
- Array covariance (except a copy given to a JDK member that only reads
  its varargs), string identity through any type a String can arrive in,
  a record-pattern switch whose merged accessor is not a plain read, a
  user-written gatherer, `Gatherers.mapConcurrent`, `java.net.http` and
  `java.net.URL` are refused, not encoded.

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

The second pilot, reitti (Java 25 source, Spring Boot 4), has a report of
its own, [pilots/reitti/TRANSLATOR-READINESS.md](../../pilots/reitti/TRANSLATOR-READINESS.md),
generated the same way with the JDK 25 front end (`JAGO_JAVA_HOME` a JDK
25) over its three operations:

```bash
R=<the checkout, its target/reitti-app.jar and a cp.txt: pilots/reitti/jago.yaml>
JAGO_JAVA_HOME=$JAGO_JAVA25_HOME GOWORK=off go run ./internal/translate/pilot \
    -jar $R/src/target/reitti-app.jar -classpath-file $R/cp.txt -release 25 \
    -title "reitti (pilot, T10)" \
    -op 'GET /api/v1/visits' -op 'POST /settings/users' \
    -op 'POST /settings/users/{userId}/delete' \
    -o pilots/reitti/TRANSLATOR-READINESS.md \
    $R/src/src/main/java $R/src/target/generated-sources/annotations
```

Before the second round (the committed report at `24da2792`): of the
2,351 methods of the union of the three closures 2,172 translated clean,
117 stubbed and 62 tainted. After the second round: 2,189 clean, 96
stubbed, 66 tainted; 8 JDK members and types unmodelled, all
`java.net.http.*` and `java.net.URL` (D47); whole application 4,066
methods, 783 stubbed, 315 tainted, 207 JDK members and types unmodelled.
After the third round (default-deny by evidence, D75): **2,186 clean, 99
stubbed, 66 tainted; 9 JDK members and types unmodelled** (the eight
above and `Throwable.getStackTrace`, which the runtime answers with an
empty array, a Known difference now refused instead); no entry of the
translator's own; the emitted closure compiles. Whole application: 4,066
methods, 822 stubbed, 315 tainted, 223 JDK members and types unmodelled
(the members removed for want of evidence, each now a diagnostic where
it used to be a guess).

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
| [gocheck.go](gocheck.go) | the type check of the emitted package inside `Translate` |
| [pattern.go](pattern.go) | record and type patterns, unnamed patterns |
| [build.go](build.go) | the class and method tables, naming, dispatch, shells |
| [types.go](types.go), [conv.go](conv.go) | Java types, Go representations, conversions |
| [expr.go](expr.go), [call.go](call.go), [stmt.go](stmt.go) | expressions, calls and templates, statements |
| [class.go](class.go) | emission of classes, methods, constructors |
| [thread.go](thread.go) | the thread-token fixed point, file assembly |
| [npe.go](npe.go), [consts.go](consts.go) | NPE messages, constant folding |
| [record](record/main.go), [pilot](pilot/main.go) | the JVM recorder, the readiness run |
| [testdata/fakepack](testdata/fakepack) | a fake framework, its Go side and its model |
