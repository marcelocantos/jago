# T5 review, round 2

T5 cannot be marked achieved.

The front end and the model are better than in round 1. The swapped
constructor bodies are gone, the depth cut is gone, field constants
decode, a second export of the round-1 corpus is byte-identical, and
several omissions that used to vanish are now errors that make
`jago model` exit non-zero. What is left is enough to refuse the
target. A static block is attached to instance constructors and is
missing from `<clinit>`. `int[]::new` is a resolved call that makes
`jago model` fail on a program that compiles. `module-info` still
produces no diagnostic. An unknown opcode and a duplicate class file
still produce none either.

Round 1 is [T5-review.md](T5-review.md). The maker's account is J6 in
[docs/judgement-calls.md](../judgement-calls.md), the paragraphs after
"After the T5 review". J6 says the review's findings are fixed and
pinned by `internal/model/model_test.go`. That is not true of the
static block, of `module-info`, or of `int[]::new`. The maker's test
covers a static field, which is attached correctly, and does not cover
a static block.

## How this was run

JDK 21, Temurin, from `/usr/libexec/java_home -v 21`. Every Go command
used `GOWORK=off`. The binary is `go build -o bin/jago ./cmd/jago` from
commit `e2a92d43`, copied aside before the runs. `git diff e2a92d43
HEAD` is empty for `internal/frontend`, `internal/model`,
`internal/classfile`, `internal/appjar` and `cmd/jago`, so later
commits on master did not change the code under review. The fix
commit `d702440` ("Fix the front end and model after the T5 review")
is an ancestor of that tree.

`GOWORK=off go test ./internal/model/` printed `ok ... 4.164s`.
`make frontend-apt-test` printed `ok .../internal/frontend 1.644s`.

Round 1's reproduction is [T5/README.md](T5/README.md), re-run into
scratch. The new sources are under [T5-round2/](T5-round2/). Commands
are in [T5-round2/README.md](T5-round2/README.md). PetClinic was not
modified. Scratch was removed after this review was written.

Statements below are measurements except where they are marked
judgement.

## Round 1 findings

### F1. The wrong constructor body is attached — fixed

The round-1 constructors that used to be swapped now carry distinct
trees and the calls of those trees.

- `stress/EnumCtor.<init>(Ljava/lang/String;II)V` is tree line 18,
  source descriptor `(I)V`, and calls `EnumCtor.<init>(II)V` (`this()`,
  no initialisers). `(Ljava/lang/String;III)V` is tree line 22, source
  `(II)V`, and calls `java/lang/Enum.<init>`.
- `stress/Stress$Inner` `(Lstress/Stress;I)V` is tree 136, source
  `(I)V`. `(Lstress/Stress;II)V` is tree 140, source `(II)V`.
  `Stress$Inner$Deeper` is tree 147 source `()V` and tree 149 source
  `(I)V`.
- `stress/Stress$1Local.<init>` is tree 119, source `(I)V`. Round 1
  left this constructor with no tree. `methods_bytecode_only` on the
  round-1 jar with its sources is now 0 (it was 1).

Round-2 constructors whose erasures are unique also match, and the
tick in the body is the tick of that constructor: `Nest$Mid`,
`Nest$Mid$Inner`, static `Nest$Trap` (its first parameter is `Nest`,
and it is not confused with an outer `this`), `GenericCtor` (type
parameters `T` and `T extends Number`, varargs `(String, int...)`,
and `(int)`), `TrailTop`, `Recs` (compact and auxiliary),
`RecExplicit`, `Locals$1Zero`, `Locals$1One`, `Locals$1SZero`, and the
single anonymous class `Locals$1`.

The cases that still do not match fail closed. They are not given
another constructor's body. They are finding N5.

### F2. A captured type is rewritten and counted resolved — partly fixed

The string is still the upper bound. The node now has `cap: true`.
`expressions_typed` still counts it. Judgement on whether that meets
criterion 2 is under that criterion.

Measured strings, all with `cap: true`, none containing `capture#`:

- PetClinic, four nodes. `Vet.java:61` member select, type
  `(Ljava/util/stream/Collector<-L.../Specialty;Ljava/lang/Object;Ljava/util/List<L.../Specialty;>;>;)Ljava/util/List<L.../Specialty;>;`.
  `Vet.java:63` method invocation and member select,
  `Collector<Specialty, Object, List<Specialty>>`.
  `PetValidator.java:66` identifier `Ljava/lang/Class<Ljava/lang/Object;>;`.
  The independent scan of the same files still says `capture#238 of ?`,
  `capture#745 of ?`, and the other capture ids from that javac run.
- `Stress.java:60` and `:62`, two different `? extends Number` captures,
  both `Ljava/lang/Number;`. `:63` `List<? super Integer>` is
  `Ljava/util/List<Ljava/lang/Object;>;`. `:241` is
  `Ljava/lang/Class<Ljava/lang/Object;>;`.
- `Wild.java`. `List<? extends Enum<?>>.get` is `Ljava/lang/Enum<*>;`.
  `getDeclaringClass` is `Ljava/lang/Class<Ljava/lang/Enum<Ljava/lang/Object;>;>;`
  (the self-referential bound stopped at Object). The identifier at
  line 17 is `Ljava/lang/Class<Ljava/lang/Object;>;`.
  `? super Integer` get is `Ljava/lang/Object;`.
  `Comparable<? super Integer>` get is
  `Ljava/lang/Comparable<-Ljava/lang/Integer;>;`, and the identifier
  at line 28 is `Ljava/lang/Comparable<Ljava/lang/Object;>;`.
  `Self<?>` get is `Lr2/Wild$Self<*>;`; the identifier is
  `Lr2/Wild$Self<Lr2/Wild$Self<Ljava/lang/Object;>;>;`.
  `Box<?>` get is `Lr2/Wild$Box<*>;`; `self()` is
  `Lr2/Wild$Box<Lr2/Wild$Box<Ljava/lang/Object;>;>;` and the member
  select is `()Lr2/Wild$Box<Ljava/lang/Object;>;`.
  `? extends Number` is `Ljava/lang/Number;`. `? super Integer` on the
  plain list is `Ljava/lang/Object;`.

The encoder did not loop on these. A capture already in the open set
is written `Ljava/lang/Object;` ([ExportPlugin.java](../../internal/frontend/java/jago/frontend/ExportPlugin.java) around the `capturesOpen` check).

### F3. Past depth 12, a type becomes Object — fixed

`Deep.tooDeep` is 64 nested `java.util.List`s ending in `String`. The
exported method type contains 64 `Ljava/util/List<` and is that nest,
not `Object`. `useTooDeep`'s return type is `()Ljava/lang/Object;`
because the method is declared to return `Object`.

A scratch-only type of 800 nested `List`s, which javac accepted, was
exported by `jago frontend` with exit 0: 1 unit, 1607 expressions,
1607 typed, 2 calls, 2 resolved. The method type's length is 14420,
which is exactly `()` + 800 times `Ljava/util/List<` + `Ljava/lang/String;`
+ 800 times `>;`. The call in `use` has the same 800 lists. A nest of
2000 lists made javac itself overflow its parser stack, so that input
never reached the plugin. No jago stack overflow and no infinite loop
were observed.

### F4. An unmatched method of a record is marked implicit — fixed on the measured case

`RecordMismatch.removedLater()I` is now an error, file
`gap/RecordMismatch.java`, line 3, and `methods_bytecode_only` is 2
for the mismatch jar (the class and the record). `jago model` exited 1
with `2 diagnostics are errors`.

Not measured, from reading [model.go](../../internal/model/model.go)
`implicit`: every record `<init>` whose tree is nil is implicit, so a
record constructor that failed to match would not be diagnosed. Both
round-2 record constructors matched, so this path did not fire. It is
finding N10.

### F5. A source file with no class in the jar is dropped — fixed

`gap/OnlyInSource` is an error, file `gap/OnlyInSource.java`, line 3,
class `gap/OnlyInSource`, message `source class has no class file in
the application: its tree is not in the model`.

### F6. Load drops nested lists, including dimension annotations — partly fixed

The JSON keeps them. `Anno` `NEW_ARRAY` line 8 has property
`dimAnnotations` with two elements. `Node.Children("dimAnnotations")`
is nil and `Node.Walk` does not enter a `[]any`. Probe:
`TYPE_ANNOTATION walk=3 full=5` on the round-2 trees. The two missing
nodes are the dimension annotations.

Round 1's compare still shows it. Primary section for `stress/Stress`:
`TYPE_ANNOTATION` scan 7, plugin 4. `r2/Anno`: scan 5, plugin 3. This
is finding N6.

### F7. package-info and module-info disappear — partly fixed

`package-info` is a note. It does not fail `jago model`. PetClinic
exited 0 with five notes, one per package-info class. The stress model
has one note, `ann/package-info`. The round-2 model has one note,
`r2/package-info`. Every one of those notes has an empty file and line 0.

`module-info` is still silent. On round 1's `src/mod`, `jago frontend`
exited 0 with 1 unit (the class only). `jago model` of that jar with
no sources exited 0, 1 class, diagnostics empty. The front end skips
`module-info.java` while walking sources
([frontend.go](../../internal/frontend/frontend.go)), the plugin
returns before exporting it, and `appjar.add` drops
`module-info.class` before the model can see it
([appjar.go](../../internal/appjar/appjar.go)). The note in `model.go`
for a class named `module-info` is therefore unreachable for an
application class file. This is finding N3.

### F8. A nested class with no source is not diagnosed — fixed as a diagnosis

Passing only the stress and only-source roots against the full jar
diagnoses the Lombok builders by name:
`demo/LombokPerson$LombokPersonBuilder` and
`demo/LombokDto$LombokDtoBuilder`, plus the other classes whose
sources were not passed. `jago model` exited 1 with
`11 diagnostics are errors`. None of the no-source errors have a file
or a line. The class file's `SourceFile` attribute is parsed and not
used. The location gap is finding N8.

### F9. A diagnostic omits the line, and the process exits 0 — partly fixed

An error makes `jago model` exit non-zero. A note does not.

What each diagnostic carries:

| Case | Exit | File | Line | What the line is |
|---|---|---|---|---|
| Source class with no class file (`OnlyInSource`) | 1 | set | 3 | the class |
| Unmatched method (`Mismatch.removedLater`, `RecordMismatch.removedLater`) | 1 | set | 3 | the class, not a method. The removed method is not in the source that was passed |
| Unmatched local constructors (N5) | 1 | `Locals.java` | 36, 50, 64, 101 | the local class. Both constructors of a pair share that line. The descriptor is in the message |
| Class with no source, including `$` builders | 1 | empty | empty | class name only |
| `package-info` | 0 | empty | empty | class name only |
| Bad magic (`Trash.class`) | 1 | empty | empty | path is only in the message: `class file could not be read: Trash.class: classfile: bad magic` |
| `int[]::new` (N2) | 1 | `Stress.java` | 93 | a cross-check miss, not a diagnostic |

Judgement: the class line plus the descriptor names the method when
the tree was never attached, and it is a weak location when the
constructor's own line is in the tree and was refused. Criterion 4
asks for the line. For `Locals$1Many` both constructors are reported
at line 36.

`Broken.java` alone still fails in javac, exit 1, the copied file,
line 5, `missing return value`. `MissingDep.java` alone fails at
lines 3 and 6. Those are the compiler's errors, and they still fail
closed.

### F10. An unparseable class file is not a model diagnostic — partly fixed

Bad magic is an error and the command exits 1. File and line are
empty, as in the table above.

Two further class-file failures are still silent. Both are finding N4.

- A jar with `r2/Base.class` stored twice, under `r2/Base.class` and
  `other/Base.class`, same bytes. `jago model` exited 0. Classes 1.
  Diagnostics empty. `appjar.add` returns when `c.Name` is already
  present and does not append `Skipped`.
- The first byte of `Base.<init>`'s code replaced with opcode `0xCB`.
  `jago model` exited 0. Diagnostics empty. The probe reports
  `CODEERR r2/Base <init>()V classfile: unknown opcode 0xcb at 0`.
  `Calls()` of that constructor is empty. The model never reads
  `Code.Err`.

### F11. Calls() does not see field initialisers or static blocks — partly fixed

Instance field initialisers and instance blocks are attached to
constructors that do not start with `this(...)`. Static fields are
attached to `<clinit>`. A constructor that starts with `this(...)`
gets neither. That part matches javac.

Static blocks are attached as instance initialisers. The plugin writes
the block property `isStatic` (the getter is `isStatic()`, and the
property name only strips `get`). The model reads `Bool("static")`,
which is false ([model.go](../../internal/model/model.go) in the
`BLOCK` case). The translator already reads `Bool("isStatic")`
([build.go](../../internal/translate/build.go)). The maker's test uses
a static field (`List.of` on `Shapes`), which goes through
`Sym.Static` and does not catch this.

Measured:

- `Stress.<init>()V` initialisers are the field at line 17 and the
  block at line 285 (`isStatic=true`, `boolStatic=false`). Its calls
  are `Integer.parseInt` twice, `IllegalStateException.<init>`, and
  `Object.<init>`. The exception is only in the static block.
  `Stress.<clinit>()V` has `inits=0` and no calls.
- `Inits.<init>()V` tags, in order: `fieldA`, `block1`, `fieldB`,
  `block2`, `staticBlock`, `inLambda`, `inAnonField`, `inAnonInit`,
  `inAnonMethod`, `superArg`, `body`. `Inits.<clinit>` tags are
  `staticField1` and `staticField2` only.
- `EnumMany` static block tag `enumStatic` is on both non-delegating
  constructors. `<clinit>` tags are `Ainit`, `Akind`, `Bkind` (the
  constant bodies, walked into) and not `enumStatic`.
- `Iface.<clinit>` has the static field `ifaceField`. An interface
  cannot contain a static block (`initializers not allowed in
  interfaces`); that is the language, not a jago defect.

This is finding N1. The extra tags from lambdas and anonymous classes
are finding N7.

### F12. CrossCheck ignores the owner and, for constructors, the descriptor — partly fixed

A constructor key is now `"<init> "` plus the owner. The descriptor is
still not part of the key. A non-constructor key is still name plus
descriptor, owner ignored. Extra bytecode calls are still not
reported. `CrossCheck` walks `SourceCalls` of the top-level class tree
and the bytecode of that class and its `$` nest, so two constructor
bodies swapped inside one class would still pass if both invokes exist
somewhere in the nest.

The stricter constructor key is why `int[]::new` now fails. Round 1
keyed every constructor as `"<init>"` and the miss was hidden. This is
finding N2.

### F13. Constant case labels are written twice — partly fixed

The deprecated singular `getExpression` is no longer exported. Rule
and statement cases have no `expression` property.
`CaseTree.getExpressions()` is not deprecated on this JDK, so a
constant is still both an element of `expressions` and the
`constantExpression` of a `CONSTANT_CASE_LABEL`.

`Shapes`: scan `INT_LITERAL` 10, plugin 12; `STRING_LITERAL` 5, plugin
7. `Cases`: `case 1` and `case 2` each have an `INT_LITERAL` and a
label whose `constantExpression` is that same literal. `case 1, 2` has
two literals and two labels. `case null` has a `NULL_LITERAL` and a
label whose expression is a `NULL_LITERAL`. Scan `INT_LITERAL` 12,
plugin 17; `NULL_LITERAL` 1, plugin 2. Pattern and guard cases have
empty `expressions` and one `PATTERN_CASE_LABEL`. This is finding N9.

### F14. Int, boolean, and string field constants are not tagged literals — fixed

`Symbol.Constant()` on `Consts`, every field, `err=<nil>`:

| Field | Go value |
|---|---|
| `INEG` | float64 `-42` |
| `IMIN` | float64 `-2147483648` |
| `FLAG` / `NO` | `true` / `false` |
| `ODD` | `a"b\c` plus newline, U+0001, U+2028, 🙂 |
| `BLOCK` | `line "q"\nnext\n` |
| `LMIN` | Long `-9223372036854775808` |
| `LNEG` | Long `-1` |
| `NEGZ` | Double `-0` |
| `NAN` | Double NaN, raw bits `9221120237041090560` |
| `POSINF` | Double `+Inf`, raw bits `9218868437227405312` |
| `FNEG` | Float `-1.5` |
| `QUOTE` / `NUL` | Character `39` / `0` |
| `B` / `SH` | float64 `3` / `4` |

Ints, bytes and shorts come back as float64. Long, float, double and
char come back as `*frontend.Literal`. The values match the source.

### F15. A second export is not byte-identical — fixed

Two front ends of the round-1 sources: `diff -rq` produced no output
(`det_diff_lines: 0`). `PersonMapperImpl`'s `file` is
`<generated>/demo/PersonMapperImpl.java`. No absolute path and no
MapStruct timestamp in the export.

The independent scan does not pass MapStruct's timestamp suppression,
so its generated file is two lines longer. The seven calls that the
primary compare reports as only-in-scan and only-in-plugin are the
same calls: `Object.<init>`, `LombokDto.builder`, `name`, `getName`,
`age`, `getAge`, `build`. Scan lines 10, 18, 20, 20, 21, 21, 23.
Plugin lines 8, 16, 18, 18, 19, 19, 21. Not a different target.

## Criteria

### 1. Attributed trees after annotation processing — MET

Measured. `make frontend-apt-test` passed. The round-1 front end:
18 units, 1737 expressions, 1737 typed, 152 calls, 152 resolved,
`unresolved` empty, exit 0. Lombok builders and `PersonMapperImpl`
are in the model. PetClinic front end: 25 units, 2179 expressions,
2179 typed, 296 calls, 296 resolved. The primary compare is 3299
nodes on each side, 0 kind mismatches, 0 untyped expressions, 296
calls with a target, 0 only in scan, 0 only in plugin.

The round-1 expression count was 1745 in round 1 and is 1737 now. The
drop of 8 matches the removal of the deprecated singular case
`expression` nodes, not a lost Lombok or MapStruct member.

### 2. Every expression typed and every call resolved — PetClinic MET; pilot NOT YET JUDGED

PetClinic measurements. Model exit 0. Classes 30, with source 25,
methods 123, with tree 108, compiler-generated 15, bytecode-only 0.
Cross-check checked 296, missing empty. Primary compare as above.
The five diagnostics are package-info notes.

Judgement. A captured wildcard written as its upper bound, with
`cap: true` on the node, is an honest resolved type for this
criterion. The consumer is a translator that erases generics to the
JVM's view, and the flag says the string is a stand-in rather than
javac's spelling. On that reading the PetClinic half is met: every
expression has a type, every call has the target the independent walk
recorded, and the four capture nodes are flagged.

The flag does not preserve distinctions the translator might later
want. Two captures of one bound are one string (`Stress.java:60` and
`:62` are both `Number`). An unbounded `?` is `Object`
(`PetValidator.java:66`, `Wild.java:17`). A bound that mentions the
capture is cut to `Object` inside an otherwise written type
(`Wild.java:16` `Class<Enum<Object>>`, `:33` `Self<Self<Object>>`,
`:38` `Box<Box<Object>>` and `Box<Object>`). Erasure of those types
is still the raw class, so the cut does not change the JVM type. A
reading that requires the type string to be javac's `capture#` text
would score this criterion PARTLY MET. This review does not use that
reading. It also does not mark T5 achieved, because criteria 3 and 4
are not met.

Pilot. `corpus/corpus.yaml` marks `fineract` `pilot: true` at
`98fa00773b22bec7c7373e7de1b0eec542d888bf`, JDK 25, Gradle `bootJar`.
The checkout at `/Volumes/Storage/worktrees/jago-clerk-fineract` is
that revision, and
`repo/fineract-provider/build/libs/fineract-provider-1.17.0-SNAPSHOT.jar`
is present. A search of `fineract-provider/build` and
`fineract-core/build` found no compile classpath and no
`java-compiler-args`. The recipe does not emit one. The review JDK is
21. The fat jar is not a typed model of the sources. The tree was not
modified and the model was not run. NOT YET JUDGED.

### 3. The same model shape with no source — PARTLY MET

The Go types are the same either way, and a class with no source is
still a class in the model. Round-1 jar with no sources: exit 0,
33 classes, 0 with source, 156 methods, 0 diagnostics.

`Calls()` is not the same question on the two sides. On the round-2
corpus, 110 methods, unsourced `Calls()` matched `javap -c -p`
invoke instructions exactly (invokedynamic excluded): 110 same, 0 set
differences, 0 order differences. Sourced `Calls()` matched on 88,
differed as a multiset on 15, and differed only in order on 7.

The sourced differences, by name:

- Static blocks on the wrong method (N1): `Inits.<clinit>` is missing
  one `tick`; `EnumMany.<clinit>` is missing `enumStatic` and instead
  contains the constant-body calls.
- Initialisers are listed before `super()`, and a call is listed
  before the calls in its arguments. `Inits$1.<init>` and
  `Locals$1.<init>` put ticks before `Object.<init>` / `Base.<init>`.
  `javap` has the invokespecial first. `Recs(int)` lists `this(...)`
  before `tick("aux")`; `javap` evaluates the argument first.
  `RecExplicit(String)` lists `this(int)` before `String.length`.
  The compact constructor is
  `y == null ? tick("compactNull") : y.trim()`. `javap` emits the
  true branch first (`tick`, then `trim`). The tree walk emits
  `trim`, then `tick`. `Wild.box` lists `use` before `Box.self`.
  `Locals$1One(String, int)` lists `use` before `String.length`.
- Source constructor descriptors omit the synthetic outer `this` and
  the captured locals. The delegating enum constructor's `this(n, "d")`
  is source descriptor `(ILjava/lang/String;)V` and class-file
  descriptor `(Ljava/lang/String;IILjava/lang/String;)V`. `Locals.anon` reports
  `Locals$1.<init>(I)V` and `Locals$2.<init>()V`; the class files are
  `(Lr2/Locals;II)V` and `(Lr2/Locals;)V`. `CrossCheck` keys
  constructors by owner only, so these are not misses.
- Nested and lambda bodies are included (N7).
- Compiler-inserted boxing is absent from the sourced side.
  `GenericCtor(int)` assigns an `int` to an `Object` field;
  `javap` has `Integer.valueOf(I)Ljava/lang/Integer;` and the sourced
  calls do not. `Cases.rules` calls `Integer.toString(int)` on a
  bound `Integer`; `javap` also has `Integer.intValue()I`. The
  unsourced model has both. `CrossCheck` does not report the extra
  invoke.

### 4. An unsupported construct is a counted diagnostic with file and line — NOT MET

Measured silent cases:

- `module-info` (N3). No diagnostic, exit 0.
- A duplicate class file (N4). Exit 0, diagnostics empty.
- An unknown opcode (N4). Exit 0, diagnostics empty, and `Calls()` of
  that constructor is empty.
- A static block (N1). No diagnostic. The calls are attributed to the
  wrong method.

Measured diagnostics that do not name a useful line:

- No-source classes, including `$` builders: class name only.
- Bad magic: path only inside the message.
- Unmatched constructors: the local class line, shared by every
  constructor of that class.
- `package-info`: a note with no file and no line, and the process
  still exits 0. A note is not an error. Judgement: a package-info
  with no tree is the maker's stated choice, and the missing file and
  line still fail the wording of this criterion.

`int[]::new` is the opposite fault: a construct the compiler accepted
is reported as a source call missing from the class, and `jago model`
exits 1.

## New findings

Ordered by severity.

### N1. A static block is an instance initialiser

`model.go` reads `Bool("static")`. The export's property is `isStatic`.
The block is appended to `instInits` and given to every constructor
that does not delegate to `this(...)`. It is not given to `<clinit>`.
`<clinit>` with a class tree answers from `staticInits` only, so the
bytecode of the static block does not fill the gap.

Cases: `Stress.java:285` (`parseInt` of `"2"` and
`new IllegalStateException("no")` on `Stress.<init>`, `<clinit>`
empty). `Inits` line 23, tag `staticBlock`, on `Inits()` and absent
from `<clinit>`. `EnumMany` line 33, tag `enumStatic`, on both
non-delegating constructors and absent from `<clinit>`.

### N2. `int[]::new` fails `jago model`

`Stress.java:93`, `IntFunction<int[]> array = int[]::new`. The tree
symbol is `Array.<init>(I)V`. `javap` of `refs` is
`invokedynamic` of an `IntFunction`, and the synthetic
`lambda$refs$4(I)[I` is `newarray int`, not an invoke. `CrossCheck`
does not find `Array.<init>`. The model JSON's
`source_calls_not_in_bytecode` is `Stress.java:93: Array.<init>(I)V`.
Stderr: `jago: model: 1 source calls are not in the compiled classes`.
Exit 1. The front end had already counted the call resolved (152 of
152). PetClinic does not hit this. The round-2 corpus does not either
(`CROSS checked=197 missing=0`).

### N3. `module-info` is still silent

Round-1 `src/mod`: frontend 1 unit, model of the jar with no sources
1 class, diagnostics empty, exit 0. The skip is in three places, so
the note `model.go` would emit for a class named `module-info` never
sees one.

### N4. An unknown opcode and a duplicate class file are still silent

Both commands exited 0 with an empty diagnostic list. The opcode case
also drops the constructor's calls. The duplicate case keeps one copy
and does not say the other entry existed.

### N5. Some local constructors match nothing, and the error is the class line

`matchConstructors` treats a local or anonymous class as an optional
leading parameter plus any trailing suffix. When one descriptor is a
prefix of another, no pairing is unique, the tree stays nil, and
`Calls()` of that constructor falls back to bytecode. The outer
method's `Calls()` still walks the local class, so the body is
visible on the wrong method.

Unmatched, all errors, `Locals.java`:

- `Locals$1SConfuse` line 101: `<init>(II)V` and
  `<init>(Ljava/lang/String;II)V`. Source constructors `(int)` and
  `(String, int)`, plus one captured `int`.
- `Locals$1Many` line 36: `(Lr2/Locals;IILjava/lang/String;)V` and
  `(Lr2/Locals;IIILjava/lang/String;)V`. Source `(int)` and `(int, int)`,
  capturing one `int` and a `String`.
- `Locals$1Trail` line 50: both constructors. One has a trailing
  `String` parameter and both capture a `String`.
- `Locals$1LooksOuter` line 64: `(Lr2/Locals;I)V` and
  `(Lr2/Locals;Lr2/Locals;I)V`. The source's first parameter is the
  enclosing type.

`jago model` on the round-2 jar exited 1: `8 diagnostics are errors`,
`methods_bytecode_only` 8. These eight are the constructors above.
`Zero`, `One`, `SZero`, and the one-constructor anonymous class match.

### N6. `Walk` and `Children` skip a list of non-nodes

`dimAnnotations` is a `[]any` of lists of annotation nodes. It is in
the JSON and invisible to `Node.Walk`. `Anno` line 8: `any=2`,
`children=0`. `TYPE_ANNOTATION` counted by `Walk` is 3; counted by a
walker that enters `[]any` is 5. No tree getter on the 77
`com.sun.source.tree` interfaces returns a `Map`. Null elements of a
list are skipped in `value()` with no diagnostic; a real tree with a
null element was not observed.

### N7. Sourced `Calls()` includes calls that belong to other methods

`SourceCalls` walks into lambdas, anonymous classes and local classes.
`Inits()` therefore contains `inLambda`, `inAnonField`, `inAnonInit`
and `inAnonMethod`, which `javap` of `Inits()` does not invoke
(`inLambda` is `invokedynamic`; the anonymous calls are in
`Inits$1`). `lambda$new$0` also calls `tick`, from bytecode, so the
sourced model reports that tick twice. `EnumMany.<clinit>` contains
`Akind` and `Bkind` from `kind()` of the constant bodies. `javap` of
`<clinit>` does not call `kind()`. `Locals.instance` and `Locals.stat`
contain the ticks of the local classes declared inside them, including
the constructors that N5 did not attach.

Unsourced `Calls()` does not do this. It matched `javap` on all 110
methods.

### N8. Several diagnostics still have no file, or only the class line

The table under F9 is the measurement. `SourceFile` is parsed in
`classfile.go` and never copied onto the no-source diagnostic.

### N9. A constant case label is still stored twice

`expressions` from `getExpressions()`, and `labels` from the
non-deprecated label API. Counts under F13. The label's
`constantExpression` is the same literal, so a walker sees it twice.

### N10. A record constructor with no tree is implicit

Code reading of `implicit`, not a case that fired. `removedLater` on
a record is diagnosed. An `<init>` that failed to match would not be.

### N11. Compiler-inserted unboxing is only on the unsourced side

`GenericCtor(int)`: sourced calls have no `Integer.valueOf`; `javap`
does. `Cases.rules`: sourced calls have `Integer.toString(I)`; `javap`
also has `Integer.intValue()I`, from unboxing the pattern variable.
`CrossCheck` does not report bytecode calls the tree lacks.

## What must change before T5 can be marked achieved

1. Read a block as `isStatic`, and attach a static block only to
   `<clinit>`. Pin it with a static block, not only a static field.
   The cases are `Stress.java:285`, `Inits` `staticBlock`, and
   `EnumMany` `enumStatic`.
2. Do not report `Array.<init>` from `int[]::new` as missing. The
   bytecode is `newarray` inside a synthetic lambda. Do not paper
   over it by ignoring every constructor descriptor: the descriptor
   is still omitted from `callKey`, and a swapped body inside one
   class still passes.
3. Emit the `module-info` note. That means not dropping the source
   and not dropping `module-info.class` before the model runs.
4. Copy `Code.Err` and a duplicate class-file entry into the
   diagnostic list, with a file. Put a file and a line on a no-source
   class when `SourceFile` or the tree supplies one, and put the
   constructor's line on an unmatched method when its tree is known.
5. Match a local constructor with a known outer `this` and a known
   capture suffix, or keep failing closed and diagnose each source
   constructor at its own line. The cases are `Locals$1SConfuse`,
   `Locals$1Many`, `Locals$1Trail` and `Locals$1LooksOuter`.
6. Make `Calls()` on a sourced method the calls of that method:
   not the bodies of lambdas, anonymous classes and local classes
   nested in it, and not before `super()` or before the calls in its
   arguments, if the claim is that the list agrees with `javap`.
   Update J6 so it describes this.
7. Decode `dimAnnotations` as nodes `Walk` can see, or teach `Walk`
   and `Children` to enter `[]any`. Write a constant case label once.
8. Keep the flagged upper bound for captures only with the judgement
   recorded here. The self-referential cut to `Object` should stay
   visible as `cap`, which it already is.

## Measured and judgement

Measured: the test commands, both corpora, PetClinic, the module jar,
the mismatch jar, the trash jar, `Broken.java`, `MissingDep.java`,
the determinism diff, `Constant()`, the capture strings, the 64-deep
and 800-deep types, the 2000-deep javac failure, `javap` against all
110 round-2 methods on both sides, the duplicate jar, and the patched
opcode.

Judgement: a flagged upper bound meets criterion 2 for an erasing
translator; the class line is not the method line when the tree
exists and was not attached; a package-info note without a file does
not satisfy criterion 4's wording; J6 overclaims. The pilot was not
judged, for the reason under criterion 2.
