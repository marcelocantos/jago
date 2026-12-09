# T5 review: the source front end and the typed model

Reviewer: Grok 4.7. Maker: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago frontend`, `bin/jago model` (`internal/frontend`,
including `internal/frontend/java`, `internal/model`,
`internal/classfile`, `internal/appjar`).
Sources and commands: [docs/reviews/T5](docs/reviews/T5/README.md).

**Verdict: T5 cannot be marked achieved.**

| Criterion | Verdict |
|---|---|
| 1. Attributed trees after annotation processing | MET |
| 2. PetClinic: every expression typed, every call resolved | NOT MET |
| 2. Pinned pilot service | NOT YET JUDGED |
| 3. Same model shape with no source | PARTLY MET |
| 4. Unsupported construct is a counted diagnostic with file and line | NOT MET |

The plugin's own counters are green on PetClinic (2179 expressions,
2179 typed, 296 calls, 296 resolved, cross-check missing 0,
diagnostics empty, exit 0). An independent javac walk agrees on every
call target and on the node inventory. Four expression types in
PetClinic's own sources are still not the type javac computed, and
the plugin counts them resolved. The same encoder drops captured types
and, past a depth of 12, rewrites a type to `java.lang.Object`. The
model attaches the wrong constructor body for an enum and for an inner
class, and the cross-check accepts that. Several omissions never
become a diagnostic that names a file and a line. `jago model` exits
0 while those diagnostics that do exist are sitting in the JSON.

Counts below are measured from `bin/jago` built 2026-12-10 with
`GOWORK=off go build -o bin/jago ./cmd/jago`, JDK 21 (Temurin).
Sentences marked judgement are this reviewer's reading of the
criterion text, of J5, and of J6.

## Criterion 1 — MET

The front end takes attributed trees from javac after annotation
processing. Lombok and MapStruct output is in those trees.

Maker test, re-run here:

```
make frontend-apt-test
```

It uses Lombok 1.18.40 and MapStruct 1.6.3 from
`$(scratch-root)/jago-apt-libs`. Observed:
`ok github.com/marcelocantos/jago/internal/frontend 1.491s`.

Review corpus, which adds `@Slf4j` and `@RequiredArgsConstructor` to
the maker's `@Data` / `@Builder` sample:

```
bin/jago frontend -o $SCR/trees -work $SCR/fe-work \
  -classpath-file $SCR/cp.txt \
  docs/reviews/T5/src/ann docs/reviews/T5/src/demo \
  docs/reviews/T5/src/gap docs/reviews/T5/src/stress
```

Summary: units 18, expressions 1745, expressions_typed 1745, calls 152,
calls_resolved 152, unresolved empty.

Measured on the exported trees and on the model built from
`$SCR/app.jar` plus those trees:

- `demo.LombokPerson` carries generated `getName`, `getAge`, `setAge`,
  `equals`, `canEqual`, `hashCode`, `toString`, `builder`,
  `<init>(Ljava/lang/String;)V` (required-args) and
  `<init>(Ljava/lang/String;I)V` (all-args), each with a tree.
  `<clinit>` is implicit. Its bytecode call is
  `org/slf4j/LoggerFactory.getLogger(Ljava/lang/Class;)Lorg/slf4j/Logger;`
  at the `@Slf4j` line. That is the generated log field.
- `demo.LombokPerson$LombokPersonBuilder` and
  `demo.LombokDto$LombokDtoBuilder` are exported, with `name`, `age`,
  and `build` attached.
- `demo.PersonMapperImpl.toDto` is exported (the processor wrote the
  class before attribution). Its calls are
  `LombokDto.builder()Ldemo/LombokDto$LombokDtoBuilder;`,
  `LombokDto$LombokDtoBuilder.name`, `LombokPerson.getName`,
  `LombokDto$LombokDtoBuilder.age`, `LombokPerson.getAge`, and
  `LombokDto$LombokDtoBuilder.build`.
- `demo.UseMapper.describe` calls `LombokDto.builder` and
  `LombokPerson.ping`.

`@Data @Builder @Slf4j @RequiredArgsConstructor` alone does not
compile: `@Builder` requires a constructor covering the non-final
`age`. The review source adds `@AllArgsConstructor`. That is a Lombok
rule, and the four requested annotations are on the class that was
exported. Judgement: the criterion is met. The processors ran before
ANALYZE, because the generated types are in the attributed trees.

## Criterion 2 — PetClinic NOT MET; pilot NOT YET JUDGED

No pilot service has been pinned. This review did not run one. The
pilot half is NOT YET JUDGED.

PetClinic command (commit `1a87d2987d2cb7bd4247859db286b068cad1c40c`,
sources `src/main/java`, jar
`target/spring-petclinic-4.0.0-SNAPSHOT.jar`, classpath
`/Volumes/Storage/worktrees/jago-petclinic/cp.txt`):

```
bin/jago model -work $SCR/pc-work -classpath-file $PC/cp.txt \
  $PC/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  $PC/spring-petclinic/src/main/java
```

Exit 0. stderr empty. classes 30, classes_with_source 25, methods 123,
methods_with_tree 108, methods_compiler_generated 15,
methods_bytecode_only 0. frontend units 25, expressions 2179,
expressions_typed 2179, calls 296, calls_resolved 296, unresolved
empty. source_calls_cross_checked 296, source_calls_not_in_bytecode
empty. diagnostics empty.

The jar contains 30 application classes. Five are `package-info`
(`petclinic`, `model`, `owner`, `system`, `vet`). The export has 25
JSON units and no `package-info` unit. Those five files in this
commit are a license header and a package statement, so this corpus
lost no package annotation. The omission itself is finding F7.

Independent walk (`docs/reviews/T5/tools/Scan.java` on the 25
non-package-info sources, then `compare.py` against
`$SCR/pc-work/trees`), primary section:

```
scan nodes 3299 plugin nodes 3299 kind mismatches 0
plugin expression nodes missing a resolved type: 0
scan calls 296 plugin calls 296 plugin calls without a target 0
call rows only in scan 0 only in plugin 0
```

A call row is the enclosing class, the line, the owner, the name, and
the descriptor. All 296 agree. That includes overload resolution as
javac performed it on this corpus. Measured.

The type half of the sentence does not hold. The scanner records four
nodes whose javac type contains `capture#`. At each of those keys the
plugin's type strings do not contain `capture`. The plugin still
counts the node typed. No diagnostic.

- `Vet.java:61` MEMBER_SELECT. javac:
  `Collector<? super Specialty, capture#319 of ?, List<Specialty>>`.
  Plugin executable type uses `Ljava/lang/Object;` for that capture.
- `Vet.java:63` METHOD_INVOCATION and MEMBER_SELECT
  (`Collectors.toList`). javac:
  `Collector<Specialty, capture#319 of ?, List<Specialty>>`.
  Plugin: `Ljava/util/stream/Collector<L...Specialty;Ljava/lang/Object;Ljava/util/List<L...Specialty;>;>;`.
- `PetValidator.java:66` IDENTIFIER. javac:
  `java.lang.Class<capture#675 of ?>`.
  Plugin: `Ljava/lang/Class<Ljava/lang/Object;>;` (and, on another
  node at the same key, `Lorg/.../owner/Pet;`).

`ExportPlugin.encode` treats a type variable whose `toString()` starts
with `capture#` as its upper bound (`ExportPlugin.java` around the
TYPEVAR case). `?` has upper bound `Object`. The counter increments
`expressionsTyped` whenever the mirror is non-null, before this
rewrite. Judgement: a non-empty type string that is not javac's type
does not satisfy "has a resolved type". The criterion is a universal
claim about PetClinic's own sources, and these four nodes are
counterexamples. NOT MET.

The stress corpus is not an acceptance corpus. It is the same encoder
and the same model on Java 21 constructs the product has to accept.
Call targets there also match the second walk: 152 of 152, only-in-scan
0, only-in-plugin 0, expression nodes the comparator walks missing a
type: 0. What that agreement does not cover:

- Captures, same rewrite. `Stress.wild`: line 60 `List.get` returns
  `capture#16 of ? extends java.lang.Number` in the scanner and
  `Ljava/lang/Number;` in the plugin. Line 62 is a different capture,
  `capture#974 of ? extends java.lang.Number`, and the plugin again
  writes `Ljava/lang/Number;`. Line 63's `List<capture#293 of ? super
  Integer>` becomes `Ljava/util/List<Ljava/lang/Object;>;`. Line 241
  `Class<capture#981 of ?>` becomes `Ljava/lang/Class<Ljava/lang/Object;>;`.
- Depth. `stress.Deep.tooDeep` is 20 nested `List`s ending in `String`.
  The method's type and its return-type tree both end in
  `Ljava/lang/Object;`. The call `tooDeep()` inside `useTooDeep` has
  an invocation type that ends in `Object`. `atCap` is 12 nested
  `List`s. The cap is `depth > 12`, so the return-type tree still ends
  in `Ljava/lang/String;`, and the call `atCap()` inside `useAtCap`
  still ends in `String`. The METHOD node's own type is an executable
  type, whose return type is encoded at depth + 1, so that string ends
  in `Object`. Both methods are counted typed. No diagnostic.
- Constructor bodies. The trees of the *call sites* in `makeInner` are
  the right four constructors (`Inner(I)V` line 156, `Inner(II)V` line
  157, `Deeper()V` line 158, `Deeper(I)V` line 159), and the scanner
  agrees. The model then attaches the wrong body to the method. See
  F1. PetClinic has no two-constructor inner or enum of that shape;
  this review did not observe a wrong attachment there.

What did hold on the stress trees, measured, so a later fix does not
reopen it without a new sample:

- Wildcards survive: `Ljava/util/List<+Ljava/lang/Number;>;` and
  `Ljava/util/List<-Ljava/lang/Integer;>;`. Type variables are `TT;`.
- The intersection cast and its lambda are
  `&Ljava/lang/Runnable;Ljava/io/Serializable;;`.
- Method references: `String::length` is
  `java/lang/String.length()I`; `Object::new` is
  `java/lang/Object.<init>()V`; `Math::max` is
  `java/lang/Math.max(II)I`; `this::toString` is
  `java/lang/Object.toString()Ljava/lang/String;`; `int[]::new` is
  constructor `Array.<init>(I)V` with expression type
  `Ljava/util/function/IntFunction<[I>;`. The scanner records the same
  element. `javap` shows `anewarray` for the array reference; both
  javac walks record javac's element, which is the target the
  criterion asks for.
- Lambda parameters, including the `var` form, are typed
  `Ljava/lang/String;` with distinct ids (82/81 at line 78, 85/84 at
  line 79).
- Shadowed locals have distinct ids: `bigger`'s parameters 54 and 53,
  the local-class constructor parameter `x` id 109, `Inner`'s `w` id
  115, `shadow`'s parameter `x` id 143, `Box.both`'s parameter `x` id
  144.
- Record-pattern bindings `r`, `w`, `h` are `BINDING_VARIABLE` of type
  `D` with distinct ids.
- `Rec`'s compact constructor `<init>(II)V` is attached, line 4, params
  `x` and `y`. `Api`'s default, static, and private methods are
  attached. `Marks`'s element methods are attached.
- Constants. Field constants match `javap -v`: `LMIN` long
  -9223372036854775808, `LNEG` -1, `NEG_ZERO` raw bits of -0.0, `NAN`
  the NaN bits, `FNEG` -1.5f, `QUOTE` char 39, `NUL` char 0. The
  literal node of `-0.0d` and of `-1.5f` is a positive literal under
  `UNARY_MINUS`; the field constant keeps the negated bits. That is
  the AST. Strings `ODD` and the text block `BLOCK` round-trip,
  including quote, backslash, newline, U+0001, U+2028, and the emoji.
  The annotation on `marked` matches `javap`'s
  RuntimeVisibleAnnotations element for element: string `z"`, int -1,
  long min, double -0.0, float -1.5, char 39, boolean true, byte 3,
  short 4, class `String`, enum `Kind.B`, array `a` / `b"c`, nested
  `@InnerAnn(v=9)`.
- Overloads `pick` / `pickv`, static-import `Math.max(II)I` and
  `max(DD)D`, varargs, inherited `Child.m` and `super`, diamond and
  `id`, and `List.of` / `ArrayList.<init>` agree with the scanner on
  owner, name, and descriptor. Generic signatures are erased in the
  descriptor, which is what the class file has.
- Enum-constant classes got distinct trees: `EnumCtor$1` is
  `<init>(I)V` at line 4, `EnumCtor$2` is `<init>(II)V` at line 9.
  The bug in F1 is the enum type's own two constructors.
- Anonymous `Stress$1` and local-class method `hi` are attached.
  Lambda synthetic methods (`lambda$lambdas$0` and the rest,
  `$deserializeLambda$`) are implicit with a nil tree. The lambda body
  remains in the enclosing method tree.

The six primary kind-count gaps on the stress corpus are not missing
nodes. `Shapes` INT_LITERAL 10 vs 14 and STRING_LITERAL 5 vs 9 are the
duplicated case labels in F13. `Stress` ASSIGNMENT, IDENTIFIER,
STRING_LITERAL, and TYPE_ANNOTATION are the dimension annotations,
which are nested lists; `compare.py` does not walk those, and the raw
JSON contains them (F6 is the later loss, inside `frontend.Load`).

## Criterion 3 — PARTLY MET

Command with source is the stress `jago model` above. Exit 0. One
diagnostic, `Stress$1Local.<init>(Lstress/Stress;ILjava/lang/String;)V`,
file set, line omitted (the field is 0; JSON `omitempty` drops it).
classes 33, classes_with_source 32, methods_with_tree 124,
methods_bytecode_only 1 (that unmatched local constructor).

Same jar, no source roots. The probe lists 33 classes, every method
`tree=nil`, diagnostics 0, skipped 0. Declarations (class names,
method names, descriptors, the `package-info` annotation count of 1)
are present either way. Measured on the two listings. A byte-level
diff of every declaration was not scripted; the comparison is the two
listings, not a hash.

With source, a consumer gets the attributed tree: expression types,
local ids, statements, control flow. Without source, it gets the class
file's declarations plus bytecode references (invoke, field, class,
constant, line from the line-number table) and no expression tree.

J6 says that outright: a tree and bytecode are not the same shape, the
body with source is the tree, the body without source is the bytecode
references, and there is no bytecode-to-Go lane. That part of J6 is an
honest reading of "the same model shape", and it states what a
consumer cannot do. Judgement.

J6 also says the body answers the same questions either way: which
methods it calls, which fields it uses, which types it uses. The code
does not. There is no fields-used or types-used query. `Method.Calls`
is the only common question, and it does not answer the same thing:

- `Stress.<init>` source calls are `Object.<init>` at line 16.
  Bytecode also has `Integer.parseInt` at line 17, from
  `int fieldX = Integer.parseInt("1")`. The field initialiser is in
  the class tree, so the cross-check sees it, and it is not on the
  method the model calls the constructor body.
- `Stress.<clinit>` source calls are empty, because `<clinit>` is
  always implicit and its tree is nil. Bytecode has `Integer.parseInt`
  at line 286 and `IllegalStateException.<init>` at line 288, from the
  static block. Lombok's `LoggerFactory.getLogger` is the same split
  on `LombokPerson.<clinit>`.
- F1: the two-arg constructors report the one-arg constructor's calls.

Judgement: PARTLY MET. Same Go struct, declarations from the class
file in both cases, and J6 is honest that translation exists only for
trees. The "same questions" sentence is not what a consumer can do.

J5 is an honest account of the design that was built: jago runs its
own javac, declarations and annotations come from the class files, and
only method bodies come from the trees. The sentence "every call
written in the source must appear in the compiled classes" describes
the intent of `CrossCheck`. The check is weaker than that sentence
(F12). Judgement.

## Criterion 4 — NOT MET

Two cases fail closed, with file and line, and a non-zero exit.

`src/bad/Broken.java` alone:

```
jago: frontend: javac failed: exit status 1
.../only-broken/Broken.java:5: error: incompatible types: missing return value
```

`src/bad/MissingDep.java` alone:

```
jago: frontend: javac failed: exit status 1
.../only-missing/MissingDep.java:3: error: package com.example.not.on.the.classpath does not exist
```

plus the two "cannot find symbol" lines at line 6. Exit 1.

Everything else asked for is silent, or it names a class and not a
file and a line, or it names a file and omits the line. `jago model`
prints diagnostics and still returns nil unless `Unresolved` is
non-empty or `CrossCheck` reports a miss (`cmd/jago/model.go`). None
of the negative cases tripped that. Exit 0 is measured on the stress
model, the gap model, the mismatch model, the corrupt jar, and the
module jar.

- Class in the jar, no source. Model of the stress jar with roots
  `src/stress` and `src/onlysource` only. Diagnostics, exit 0: the
  local-class constructor (file set, no line) and, with a class name
  and neither a file nor a line, `ann/AnnPkg`, `demo/LombokDto`,
  `demo/LombokPerson`, `demo/PersonMapper`, `demo/PersonMapperImpl`,
  `demo/UseMapper`, `gap/InBoth`, `gap/OnlyInJar`. `$` classes
  (the Lombok builders, `EnumCtor$1`, `Stress$Inner`, …) are not in
  the list. `model.go` suppresses the class-level diagnostic when the
  binary name contains `$` or ends in `package-info`.
- Source with no class in the jar. `gap.OnlyInSource.json` is in that
  run's tree directory. It is not in the diagnostics. `Build` iterates
  `app.AppClasses()` and never looks at a unit that matched nothing.
- Method whose tree does not match. Class `gap.Mismatch.removedLater()I`
  is diagnosed with the v2 source file and line 0. Record
  `gap.RecordMismatch.removedLater()I` has `tree=nil` and
  `implicit=true`, and there is no diagnostic, next to the generated
  `toString` / `hashCode` / `equals` / `x`. `implicit` returns true for
  every method of a record. Cross-check checked 2, missing 0. Exit 0.
- Plugin property the serialiser cannot encode. `value()` returns
  false for an unknown type, and the caller `continue`s
  (`ExportPlugin.java`, the property loop and the iterable loop). No
  diagnostic. The measured loss at the next boundary is F6: the plugin
  did write the dimension annotations, and `frontend.Load` drops the
  nested arrays.
- Class file that does not parse. Jar of `gap.InBoth` plus
  `Trash.class` = `not a class`. `jago model` exit 0, classes 1,
  diagnostics empty. Probe: `SKIPPED 1`, `app: Trash.class: classfile:
  bad magic`, `DIAGS 0`. `app.Skipped` is not copied into
  `model.Diagnostics`. Duplicate class names are dropped in `appjar.add`
  with no skip entry. This review did not build a duplicate jar; that
  sentence is from reading `appjar.go`.
- `module-info`. `jago frontend` on `src/mod`: units 1
  (`stress.mod.ModClass` only), expressions 4, calls 1, unresolved
  empty, exit 0. The plugin returns immediately when the binary name
  is `module-info`. `jago model` on the jar with no sources: classes
  1, diagnostics empty. `appjar.add` returns before parse for
  `module-info.class` and for `META-INF/versions/`, and it does not
  append `Skipped`.
- `package-info`. Scanner line `NOTREE ann.package-info`. No
  `ann.package-info.json`. The class file still has runtime `@Marks`
  with element `pkg` (model annotation count 1). Not diagnosed.
  PetClinic's five `package-info` classes are the same silence; see
  criterion 2.
- Depth cap and capture rewrite. A type is replaced and counted
  resolved. No file, no line. Criterion 2.

`CaseTree`'s deprecated `getExpression` throws on a rule case. The
plugin swallows the reflective exception and continues. Rule cases
still have `labels`. That swallow is why a rule case is not
double-written. It is also why a getter the plugin does not know how
to call disappears with no diagnostic. F13 is the constant-case side
of the same two getters both succeeding.

## Findings

Ordered by severity. Each one is measured unless the paragraph says
judgement.

### F1. The wrong constructor body is attached, and nothing says so

`model.go` matches a source `<init>` when the class-file descriptor
has the source descriptor's parameter body as a suffix. `HasSuffix`
is true for more than one constructor. The first source constructor
wins. No diagnostic.

- `EnumCtor.<init>(Ljava/lang/String;II)V` and
  `EnumCtor.<init>(Ljava/lang/String;III)V` both receive the tree of
  `EnumCtor(int)` at line 18, params `[n]`. Source calls of both
  methods are `EnumCtor.<init>(II)V` at line 19, which is `this(n, 0)`
  from the one-arg body. Bytecode of the two-arg method is
  `java/lang/Enum.<init>(Ljava/lang/String;I)V` at line 22, the real
  body. The one-arg bytecode is `EnumCtor.<init>(Ljava/lang/String;III)V`
  at line 19, the `this` call.
- `Stress$Inner.<init>(Lstress/Stress;I)V` and
  `<init>(Lstress/Stress;II)V` both receive `Inner(int)` at line 136.
  Source calls of the two-arg method are `Object.<init>` at line 136.
  Bytecode of that method is `Object.<init>` at line 140.
- `Stress$Inner$Deeper.<init>(Lstress/Stress$Inner;)V` and
  `<init>(...;I)V` both receive `Deeper()` at line 147. Bytecode of
  the int constructor's `Object.<init>` is line 149.

`CrossCheck` checked 152, missing 0, on this model. The call sites in
`makeInner` are the right constructors (scanner agrees). The damage
is which body `Method.Tree` points at.

The local class does not take this path. Its class-file descriptor is
`(Lstress/Stress;ILjava/lang/String;)V` because the captured `String`
is a trailing parameter, so the source `(I)V` is not a suffix.
Diagnostic: file `Stress.java`, line 0, class `stress/Stress$1Local`.
`hi()` is attached.

### F2. A captured type is rewritten and counted resolved

See criterion 2. PetClinic: `Vet.java` lines 61 and 63, capture#319
becomes `Object`. `PetValidator.java` line 66, `Class<capture#675 of ?>`
becomes `Class<Object>`. Stress: two distinct `? extends Number`
captures both become `Number`; a `? super Integer` capture becomes
`Object`; `Class<capture of ?>` becomes `Class<Object>`. The symbol of
`List.get` stays `java/util/List.get(I)Ljava/lang/Object;`, so the
call target can be right while the expression type is wrong.

### F3. Past depth 12, a type becomes Object and is counted resolved

`stress.Deep`. `tooDeep` (20 `List`s around `String`): method type,
return-type tree, and the call expression inside `useTooDeep` end in
`Ljava/lang/Object;`. `atCap` (12 `List`s): the return-type tree and
the call expression inside `useAtCap` still end in `String`; the
METHOD node's executable type ends in `Object`, because the return
type is encoded one level deeper. `encode` writes
`Ljava/lang/Object;` when `depth > 12` and returns. No unresolved
entry. `expressions_typed` still equals `expressions`.

### F4. An unmatched method of a record is marked implicit

`gap.RecordMismatch.removedLater()I`: tree nil, implicit true, no
diagnostic. The same method on class `gap.Mismatch` is diagnosed
(file set, line 0). `implicit` returns true for every method of a
record, after the generated `toString`, `hashCode`, `equals`, and
accessors, so a record method that failed to match is
indistinguishable from `x()`. Cross-check checked 2, missing 0.
Exit 0.

### F5. A source file with no class in the jar is dropped

`gap.OnlyInSource` was compiled and exported
(`gap.OnlyInSource.json` in the gap run's trees). It is absent from
the nine diagnostics. The model never walks units that did not match
an application class.

### F6. Load drops nested lists, including dimension annotations

Raw `stress.Stress.json`, `NEW_ARRAY` at lines 280 and 281:
`dimAnnotations` is a nested array of `TYPE_ANNOTATION` nodes (type
`Lstress/Marks;`). `frontend.decodeValue` appends only `*Node` and
`string` elements. A nested array matches neither, and the property
becomes an empty `[]*Node`. Probe after `Load`:
`NEW_ARRAY L280 dim=nodes(0)[]` and the same at L281.
`javap` on `marked` records the dimension type-annotations (Marks
values on `NEW`, including location ARRAY). The component
`ANNOTATED_TYPE` nodes survive. The plugin wrote the nodes. The model
does not have them. No diagnostic.

### F7. package-info and module-info disappear on both sides

Plugin: binary name ending in `package-info`, or equal to
`module-info`, returns before export. Front end's source walk also
skips `module-info.java` only; `package-info.java` is compiled and
then dropped in the plugin. `appjar.add` drops `module-info.class`
before parse, with no `Skipped` entry. The class-level "no source
tree" diagnostic is suppressed for names ending in `package-info`.

Measured: `ann.package-info` has no JSON unit; its class file keeps
`@Marks("pkg")`; the gap run does not diagnose it. `jago frontend` on
the module reports units 1. `jago model` on that jar reports classes
1 and diagnostics empty. PetClinic: 30 classes, 25 with source, 0
diagnostics; the five missing classes are the five `package-info`
classes.

### F8. A nested class with no source is not diagnosed

In the gap run, top-level classes whose sources were not passed are
diagnosed by binary name, with no file and no line. Classes whose
binary name contains `$` are not diagnosed (`model.go` the `$` check).
That includes the Lombok builders when their sources are absent.

### F9. A diagnostic that exists omits the line, and the process exits 0

`Diagnostic.Line` is `json:"line,omitempty"`. The stress-model JSON
has a diagnostic with `file` and `class` and no `line`. The probe
prints `line=0`. The mismatch-class diagnostic is the same shape.
The class-only diagnostics have no `file` either. `jago model` still
exits 0. A caller that checks the status treats F1's sibling (the
local class), F4's class form, and F8's top-level form as success.
Judgement: a counted diagnostic that does not name the line, on a
successful exit, does not meet "naming the file and line, never a
silent omission".

### F10. An unparseable class file is not a model diagnostic

`Trash.class` in the corrupt jar. `jago model`: exit 0, classes 1,
diagnostics empty. Probe: `app: Trash.class: classfile: bad magic`
on `app.Skipped`, and `DIAGS 0`. `Code.Err` is likewise not copied
into model diagnostics. This review's methods all had `codeErr=false`;
the unread field is from `model.go` / `classfile`, and the missing
copy is from reading `cmd/jago/model.go`. The bad-magic case is the
measured one.

### F11. Calls() does not see field initialisers or static blocks

Measured on `Stress.<init>`, `Stress.<clinit>`, and
`LombokPerson.<clinit>`. Details under criterion 3. `<clinit>` is
always implicit, so the source side of `Calls()` is empty whenever
the class has a static initialiser. The initialiser calls are in the
class tree and in the bytecode.

### F12. CrossCheck ignores the owner and, for constructors, the descriptor

`callKey` returns `"<init>"` for every constructor and `name+descriptor`
otherwise. The owner is not part of the key. Extra bytecode calls are
not reported. `inference()` bytecode contains `Integer.valueOf` and
`String.valueOf` that the source calls do not; the cross-check still
reports missing 0. That allowance is reasonable for boxing and string
conversion. It also means the check cannot reject them. Combined with
the constructor key, F1's swapped bodies produce missing 0.
A source call whose owner is wrong, and whose name and descriptor
match some bytecode call in the same top-level class, would pass.
This review did not plant that owner mismatch as its own fixture; the
constructor cases are the measured hole. Judgement: the cross-check
is not evidence that every source call's target is the method javac
chose. The independent walk is that evidence, and it does not look
at `Method.Tree`.

### F13. Constant case labels are written twice

`Shapes.json` CASE nodes. Rule cases (lines 22–24) have empty
`expressions` and `labels: [PATTERN_CASE_LABEL]`. Constant cases
(lines 30, 31, 41, 42) have `expression` set to the literal,
`expressions` set to a one-element list of the same literal, and
`labels: [CONSTANT_CASE_LABEL]`. A walker of every property sees the
constant twice. The deprecated getter and `getExpressions` both
succeed, and both are serialised. This is a duplicate, not a dropped
construct. It is why the stress kind counts disagree on `Shapes`
literals.

### F14. Int, boolean, and string field constants are not tagged literals

`DecodeLiteral` accepts `{"lit","v"}` only. Long, float, double, and
char field constants use that tag and round-trip, including
`Long.MIN_VALUE`. Int, boolean, and string field constants are raw
JSON (`INEG` is `-42`, `FLAG` is `true`, `ODD` is the string).
`DecodeLiteral` on those values returns an unmarshal error. The raw
JSON is still on the symbol, and the literal nodes themselves decode
(`INT_LITERAL` -42, `BOOLEAN_LITERAL` true, the unusual string and
the text block). A consumer that only calls `DecodeLiteral` misses
those three kinds. The bits are not gone.

### F15. A second export of the same sources is not byte-identical

Two `jago frontend` runs, distinct work directories.
`diff -rq`: one file differs, `demo.PersonMapperImpl.json`. The only
tree differences are the generated file path (`fe-a/classes/...` versus
`fe-b/classes/...`) and the MapStruct `@Generated` timestamp
`2026-12-10T09:38:00+1100` versus `2026-12-10T09:38:01+1100`.
`summary.json` is byte-identical. `demo.LombokPerson.json` is
byte-identical. Hand-written units are stable. Processor-stamped
units are not.

## What must change

This review does not change the front end.

1. Attach a constructor tree only on a unique descriptor match.
   An ambiguous suffix is a diagnostic with the source file and the
   constructor's line, and the method keeps no tree.
2. Stop counting a rewritten type as resolved. A capture stays a
   capture, or the node is an unresolved diagnostic at its file and
   line. The depth cap does the same instead of emitting `Object`.
3. Diagnose an unmatched method with the source file and the line,
   including records. Do not treat every unmatched record method as
   implicit.
4. Diagnose a compiled unit that matches no class in the jar, a `$`
   class with no tree, `package-info`, and `module-info`. Put
   `app.Skipped` and a class-file decode error into the same
   diagnostic list.
5. `decodeValue` fails or diagnoses when an array element is neither
   a node nor a string. Dimension annotations are the case already
   in hand.
6. `jago model` exits non-zero when that diagnostic list is non-empty.
7. Key the cross-check by owner and by constructor descriptor, or
   stop presenting it as proof of the resolved target. Put field
   initialisers and static initialisers on `<init>` / `<clinit>`, or
   change J6 so it does not say `Calls()` answers for those.
8. Serialise a case label once. `getLabels` is the current getter;
   the deprecated `getExpression` / `getExpressions` pair is what
   writes the constant twice.
9. J6 should say what a consumer can actually ask. Declarations match.
   Calls do not, for the methods in F1 and F11. There is no common
   field or type query. The missing bytecode-to-Go lane is already
   stated and is not by itself the failure.

## Measured and judgement

Measured: the commands and the JSON, TSV, `javap`, and probe lines
cited above; the four PetClinic capture sites; the stress capture
sites; `Deep`'s type tails; the three wrong constructor attachments;
the record-versus-class mismatch; `OnlyInSource`; the corrupt class;
`module-info` and `package-info`; the two javac failures; the
determinism diff; the constant bits; the Lombok and MapStruct members
and calls; 296/296 and 152/152 call agreement; 3299/3299 PetClinic
nodes.

Judgement: criterion 2 is NOT MET because a rewritten type is not
"a resolved type"; criterion 3 is PARTLY MET and J6's narrowing is
honest about trees versus bytecode and overclaims the common
questions; J5 is honest about running javac and overstates what
`CrossCheck` checks; criterion 4 is NOT MET because exit 0 plus a
class name is not "a counted diagnostic naming the file and line";
T5 is not achieved. The pilot half was not run.
