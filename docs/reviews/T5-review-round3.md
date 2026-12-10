# T5 review, round 3

Reviewer: Grok 4.7. The author of the change is Claude Fable 5.2.
This review does not change the front end or the model.

The round-1, round-2, and round-3 corpora were measured on a binary
built from `7e242f2` ("Fix the model after round 2 of the T5 review").
While this review was being written, `73f3edc` landed on `master` and
changed three files: `cmd/jago/model.go`, `internal/frontend/frontend.go`,
and `internal/model/model.go`. It passes extra javac arguments through
(`-javac-arg`, for `-Amapstruct.defaultComponentModel=spring`) and
counts a bootstrap method handle once per `invokedynamic` instead of
once per `BootstrapMethods` entry. The diff against `7e242f2` is those
two behaviours and nothing in constructor matching, diagnostics, or
`Calls()`. JDK `openjdk 21.0.13.1`.

After that commit the binary was rebuilt and three things were run
again: `go test ./internal/model/ ./internal/sweep/` (model 4.779s,
sweep 2.127s, both ok), the round-3 model, and the pilot model with
the component-model flag. Those re-runs are the ones cited for
`Kind$3`, `Switchy$1`, and the pilot. The earlier corpus numbers are
from `7e242f2`. `Calls()` and the `javap` comparison were not re-run;
that code did not change.

Acceptance, from `bullseye.yaml` target T5, unchanged:

1. The front end takes attributed trees from javac after annotation
   processing, so Lombok and MapStruct output is already applied.
2. For PetClinic and for the pinned pilot service, every expression in
   the app's own sources has a resolved type and every call a resolved
   target, with no type attribution written by hand.
3. A class-file reader produces the same model shape for code with no
   source.
4. An unsupported construct is a counted diagnostic naming the file and
   line, never a silent omission.

J6, last paragraphs, is the maker's account of criterion 3:
`Method.Calls()` always reads the class file, sourced or not, and
`SourceCalls` is the tree walk used by the cross-check and the
translator. That account matches `Calls()` in `internal/model/model.go`.
The package comment above it still says a method body is the tree when
source exists and the bytecode otherwise. The comment is stale. It is
not charged against a criterion.

## Commands

Measured this round, all exit 0 unless a later section says otherwise:

- `GOWORK=off go test ./internal/model/ ./internal/sweep/` (model
  cached, sweep 1.918s).
- `make frontend-apt-test` (`go test ./internal/frontend/`, cached).
- The round-1 and round-2 reproductions from
  [T5/README.md](T5/README.md) and [T5-round2/README.md](T5-round2/README.md),
  re-run with this binary. Sources stayed where those reviews left them.
- A new corpus in [T5-round3](T5-round3/README.md).
- PetClinic at `/Volumes/Storage/worktrees/jago-petclinic`, not modified.
  Jar `spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`,
  classpath `cp.txt`, sources `spring-petclinic/src/main/java`.
- The pilot, below.

`jago model` prints JSON and then exits non-zero when `Errors() > 0`
or the cross-check has a miss. A note alone is exit 0. Line 0 is
omitted from the JSON (`omitempty`).

## N1 to N11

### N1. A static block was filed as an instance initialiser — fixed

Measured. `Stress.<clinit>` has one init, `BLOCK` line 285,
`isStatic=true`. `r2.Inits.<clinit>` carries the static field and the
static block (`isStatic=true`); the instance field inits sit on
`<init>` with `isStatic=false`. `r2.EnumMany.<clinit>` has the three
constants and `BLOCK` line 33 `isStatic=true`. `r3.Kind.<clinit>` has
the three constants and `BLOCK` line 37 `isStatic=true`, and an
`INITCALL` of `tick` at line 38. The static block is no longer handed
to instance constructors.

### N2. `int[]::new` failed the cross-check — fixed

Measured. `SourceCalls` drops a symbol whose name is `<init>` and whose
owner is `Array`. Round 1: cross-checked 151, missing 0 (the front end
still counts 152 calls; the one excluded is `Stress`'s `int[]::new`).
Round 2: 197, missing 0. Round 3: front end 285 calls; the model of
`src/r3` plus `OnlySrc` reports front end 286 and cross-checked 281,
missing 0. The four-call gap is `Refs.arrays`: `int[]::new`,
`String[]::new`, `String[][]::new`, `Holder[]::new`, which the front
end counts and `SourceCalls` skips. `Refs.arrays` `Calls()` is
`IntFunction.apply` and `Refs.use`, matching that lowering. The fifth
call is `OnlySrc`. The round-3 model still exits 1, for `Kind$3`,
`OnlySrc`, `OnlyJar`, and `Switchy$1`, not for an array constructor.

### N3. `module-info` was silent — partly fixed

Measured. Round-1 `src/mod`: front end 1 unit (the class;
`module-info.java` is still not exported), model exit 0, one note,
file `module-info.class`, no line, message "the module descriptor is
not part of the model". The class is not loaded. The note names a
class-file name and does not name a line.

### N4. Unknown opcode and a duplicate class file were silent — fixed as "not silent"

Measured.

- Duplicate entries, both application classes: `jago model` exit 1,
  file `other/Dup.class`, no line, "class file names a class that an
  earlier entry already defines; the earlier one is used and this one
  is not in the model".
- Opcode `0xcb` with no sources: exit 1, file `r2/Base.java`, no line,
  "bytecode of `<init>()V` could not be decoded: classfile: unknown
  opcode 0xcb at 0".
- The same opcode with sources: exit 1, file `r3/Empty.java`, line 4
  (the class line), same message.
- Truncated class: file `r3/Half.class`, "truncated at offset 109
  (need 10 bytes)". Zero-length class: file `r3/Zero.class`, bad
  magic. `Trash.class`: bad magic, file set, no line.

A library copy of an application class is not this diagnostic. See the
Boot jar below.

### N5. Local constructors unmatched, reported at the class line — fixed on the round-2 cases

Measured. Round-2 model exit 0, `methods_bytecode_only` 0. The eight
constructors have distinct trees: `Locals$1Many` lines 37 and 43,
`Locals$1Trail` lines 51 and 57, `Locals$1LooksOuter` lines 65 and 70,
`Locals$1SConfuse` lines 102 and 108. A new enum-constant case does
not match. That is N13, not these eight.

### N6. `Walk` missed dimension annotations — partly fixed

Measured. `Node.Walk` enters `[]any`. Round 1: `TYPE_ANNOTATION`
walk 7, full 7 (round 2 was walk 3, full 5). Round 2: walk 5, full 5.
`Children` still returns nil for `dimAnnotations`: probe `ANY` lines
show `children=0` (`Stress` `NEW_ARRAY` lines 280 and 281, `any` 1 and
2; `r3.Generated` line 38, `any` 1). `compare.py` still undercounts
those nodes because its walker does not follow every list `Walk`
follows. That undercount is the review tool. The product walk is not
the miss round 2 reported. `Children` is still the miss.

### N7. `Calls()` walked into lambdas — fixed for `Calls()`

Measured. `Calls()` is the bytecode of that method and matches
`javap`. `r3.Generated.lambda` `Calls()` is only `Runnable.run`.
`SourceCalls` on the same tree also has `tick` at line 47. The lambda
body is `lambda$lambda$0`, `impl=true`, and its `Calls()` is `tick`.
`r2.Inits()` `Calls()` does not contain the lambda's `tick`.
`SourceCalls` still walks into lambdas and local classes. The
cross-check finds those in the nested methods. That split is the
contract in J6.

### N8. A class with no tree had no file and no line — partly fixed

Measured. Every diagnostic in this round has a file. The file of a
class with no tree is the package path plus the class file's
`SourceFile` (`onlyjar/OnlyJar.java`, `r3/Switchy.java` for
`Switchy$1`). Line is omitted for package-info notes, the module-info
note, classes with no tree, unreadable class files, duplicate entries,
and an opcode error when no source tree was passed. With a tree, a
source class missing from the jar uses the class-tree line
(`OnlySrc.java` line 4, `Mismatch.java` line 3,
`RecordMismatch.java` line 3, `Empty.java` line 4).

Judgement. A diagnostic whose line is omitted does not name a line.
The maker is right that a class file's `SourceFile` attribute has no
line, and that the model does not consult `LineNumberTable` for these
diagnostics. For package-info the source was passed and the front end
chose not to export a tree, so a line was available and was not used.
"Naming the file and line" is not met by a file alone.

### N9. Constant case labels were exported twice — fixed

Measured. Expression counts fell against round 2's plugin numbers
(round 1: 1733 expressions, was 1737; round 2: 1212, was 1218).
Round-2 compare, primary section: the only kind mismatches are
`r2/Anno` (the dimension annotations `compare.py` does not see), not
`INT_LITERAL` on cases. Round-3 compare, primary: 2298 plugin nodes
and 2298 scan nodes, 0 kind mismatches, 285 calls and 285 scan calls,
0 untyped. `Switchy` literals appear once.

### N10. An unmatched record canonical constructor is implicit — not fixed, not observed

Reading of `implicit` in `model.go`, not a fired case. A record
`<init>` whose descriptor is one parameter per instance field, in
order, is implicit whenever its tree is nil. That includes a
constructor whose tree existed and failed to match. No record in the
round-1, round-2, or round-3 corpora produced that diagnostic.

Measured records that did match: `Records$Canon` tree line 6,
`Records$Compact` line 13, `Records$Extra`'s canonical constructor
line 18 (the record header), and the extra constructors `Extra(int)`
line 19 and `Extra(String)` line 23, all `impl=false`. Written
`Generated$Own.a`, `equals`, and `toString` are `impl=false`.
`hashCode` and accessor `b()` are `impl=true` with no tree, which is
the compiler's methods. Unsourced, a canonical record constructor is
`impl=true` because there is no tree; the unmatched diagnostic
requires a tree, so it is not an error there.

### N11. Sourced and unsourced `Calls()` disagreed on boxing — fixed, by the new contract

Measured. `Inserted.box` `Calls()` is `Integer.valueOf`,
`Integer.intValue`, `Integer.valueOf`, `Inserted.use`, `Inserted.use`
on both the sourced and the unsourced model, and that is what `javap`
shows. `SourceCalls` is only the two `use` calls. `Switchy.statement`
`Calls()` includes `String.hashCode` and `String.equals`;
`SourceCalls` is the three `tick` calls. This is the contract, not the
round-2 bug.

## Round 1's fifteen

None regressed.

| | Status | What was measured |
|---|---|---|
| F1 | holds | Round-1 model exit 0, `methods_bytecode_only` 0. The round-2 local constructors above matched. |
| F2 | holds | Captures stay flagged and typed as the bound. Round-1 probe: 8 `CAP` lines (`Stress` lines 60, 61, 62, 63, 241). Round-2 probe: 22 `CAP` lines. |
| F3 | holds | `Deep800.tooDeep`'s exported type is 14420 characters and contains 800 `Ljava/util/List<`, which is `()` + 800 times `Ljava/util/List<` + `Ljava/lang/String;` + 800 times `>;`. `use`'s type is `()Ljava/lang/Object;`, as declared. The front-end summary for that run says 2 units and 3710 expressions because `-work` was placed inside the source directory, so `ExportPlugin.java` was compiled as a second unit (`jago.frontend.ExportPlugin.json` is in the output). That is the harness. The method type is the check. |
| F4, F5 | holds | Mismatch model exit 1, `Mismatch.java:3` and `RecordMismatch.java:3`, `methods_bytecode_only` 2. Partial sources: exit 1, 11 errors for classes whose trees were not passed (file set, line omitted) plus `OnlyInSource.java:3`, and one package-info note. |
| F6 | as N6 | Walk sees the annotations. `Children` does not. |
| F7 | as N3, N8 | package-info and module-info are notes with a file and no line. |
| F8 | holds | With sources, a class with no tree is an error and now has a file. Without sources the model emits no "no source" diagnostics (round-3 no-source model: 50 classes, 0 diagnostics, exit 0). |
| F9, F10 | holds | Broken source and the missing dependency exit 1. Bad magic exits 1. The legal round-1 and round-2 models exit 0. |
| F11 | as N1 | |
| F12 | holds | Cross-check missing 0 on round 1 (151), round 2 (197), round 3 (281), and PetClinic (296). |
| F13 | as N9 | |
| F14 | holds | `Symbol.Constant()` on `r2.Consts`, `err=<nil>`: `INEG` float64 `-42`, `IMIN` float64 `-2147483648`, `FLAG`/`NO` bool, `ODD` and `BLOCK` the source strings, `LMIN` Long min, `NEGZ` Double `-0`, `NAN`, `POSINF`, `FNEG` Float `-1.5`, `QUOTE`/`NUL` chars, `B`/`SH` float64 `3`/`4`. |
| F15 | holds | Two front ends of the round-1 sources: `diff -rq` wrote nothing, exit 0. |

The round-1 primary compare is 3054 scan nodes against 3033 plugin
nodes, 7 kind mismatches, 0 untyped, 152 calls both sides. The seven
are `PersonMapperImpl` (assignment, identifier, string literal) and
`Stress` (those three plus `TYPE_ANNOTATION`). The seven call rows
that disagree are the same `PersonMapperImpl` calls shifted by two
lines (scan line 10 against plugin line 8 for `Object.<init>`, and the
builder chain). Lombok and MapStruct members are present
(`LombokDto.builder`, `getName`, `getAge`, `build`). The compare
section headed "nested" reports plugin nodes 0; that section is the
tool dividing `$` classes out of the scan and not out of the plugin,
and it is not evidence.

## Criterion 3, measured against `javap`

`tools/javapcmp.py` compares every `Calls()` line in a probe log with
`javap -c -p -s`. The first parser required an owner on every invoke.
`javap` omits the owner for the class being disassembled and quotes
array owners. Those gaps were the parser, and they are not findings.
After that fix:

| Probe | Methods | Differ |
|---|---|---|
| round 2, with source | 110 | 0 |
| round 2, class files only | 110 | 0 |
| round 3, with source | 198 | 0 |
| round 3, class files only | 198 | 0 |

Sourced and unsourced `Calls()` therefore agree with each other,
because both agree with the same `javap`. What differs when the source
is absent, measured on the probe's `METH` lines, is the tree line,
`impl`, the source descriptor, and `Inits` (unsourced `Inits` is
empty; sourced `Kind.<clinit>` has four). Judgement: those fields are
the tree attachment. `Calls()` is the body query the model offers, and
it is one shape. That is what criterion 3 asks for. It does not evade
the criterion. A tree cannot list the compiler-inserted calls, and
the model no longer claims that it does.

`SourceCalls` against the source, for the methods read by hand:

- `Chain()` is `this(1)`. `Chain(int)` is `this(Integer.toString(n))`
  and `tick`. `Chain(String)` is `super(s.length())` and `tick`.
  `SourceCalls` is those calls. `Calls()` adds nothing else, and
  matches `javap`.
- `Switchy.onString` (a switch expression) is four `tick` calls on
  both sides. `statement` (a statement switch) `SourceCalls` is three
  `tick` calls; `Calls()` adds `hashCode` and `equals`. `onEnum`
  `SourceCalls` is three `tick` calls; `Calls()` adds `Kind.ordinal`
  and `MatchException.<init>`.
- `Kind(int)`, `Kind(String)`, and `Kind(int, String)` `SourceCalls`
  are the `super` or `this` delegation, `tick`, and `use`, at the
  lines written. The class-file descriptors carry the enum name and
  ordinal; the attached tree's descriptor is the one written.
- `Refs.genericRefs` `SourceCalls` includes `Holder.<init>`,
  `Two.<init>` of one argument and of two, `Box.of`, `Box.<init>`,
  and the functional `apply`/`get` calls. `Calls()` has the
  functional calls, the `use` calls, and `Integer.valueOf`, and does
  not have the constructor references as invokes. Those live on the
  lambda methods (`lambda$genericRefs$4` calls `Integer.valueOf` and
  `Box.of`), which is where `javap` puts them. Cross-check missing 0,
  so each `SourceCalls` entry was found in some bytecode or bootstrap
  handle of that top-level class. That is not a hand reading of every
  method. The methods above were read against the source.

## The new corpus, apart from the two failures

Local and anonymous classes in a constructor, after `this`, in a
static initialiser, in an instance block, in a lambda, and inside
another local class, including ones that capture a parameter, a
local, `this`, or nothing, and ones with two constructors: their
constructors have trees. The only `tree=0 impl=false` methods in the
sourced round-3 probe are `OnlyJar.<init>`, `OnlyJar.n`, and
`Kind$3.<init>`.

Records: canonical, compact, extra constructors, nested, generic
`Box` and `Pair`, and a local record. The written methods matched, as
under N10.

`Inserted` covers boxing, a for-each (the iterator calls are in
`Calls()`, the `tick` is in `SourceCalls`), try-with-resources
(`addSuppressed` is in `Calls()` only), and string concatenation (no
invoke on either side; it is `invokedynamic`).

## Malformed class files

| Input | Result |
|---|---|
| Truncated `Half.class`, empty `Zero.class` | Errors, files set, no lines. Exit 1. |
| UTF-8 name rewritten to the same length (`Empty` to `Empte`), loaded with no sources | The class loads under the internal name. No name diagnostic. |
| Unknown class attribute, length consumed | No diagnostic. The class loads and its methods match the `Empty` tree. Exit 1 only because the other `r3` sources have no class file in that directory. |
| Entry path `Other.class`, internal name `r3/Empty` | No diagnostic about the path. The class attaches to the `Empty` tree. Cross-check 1, missing 0. |
| Two application entries, same bytes | Error on the second path, as N4. |
| `BOOT-INF/classes/r3/Shadow.class` calling `Integer.parseInt`, and `BOOT-INF/lib/lib.jar` with a `Shadow` that calls `Integer.valueOf` | Exit 0, no diagnostic. `Shadow.n` `Calls()` is `Integer.parseInt`. The application class is kept and the library class is dropped. |
| The same two bodies both under `BOOT-INF/classes`, different entry paths | Exit 1. One error, file `other/Shadow.class`, no line. The first entry is kept (`parseInt`). |

Judgement. An unknown attribute that the parser can skip is not an
unsupported Java construct; the JVM ignores it too. Trusting the
internal name over the entry path is the same rule the JVM uses. A
library class shadowed by the application is how a Boot jar is
supposed to load, and dropping it without a diagnostic is not a
silent omission of a construct. The two-application-entries case is
the N4 diagnostic, and it still has no line.

## Pilot

`corpus/corpus.yaml` marks `spring-petclinic-rest` `pilot: true`,
revision `476026ae8bc519b197bc70d55f936b3c6449972d`, JDK 17 in the
row, recipe `./mvnw -B -DskipTests package`. `corpus/DECISIONS.md`
says this replaced Fineract, because Fineract's API is JAX-RS.
Fineract was not judged.

The recipe was run to completion in a scratch copy of
`/Volumes/Storage/worktrees/jago-clerk-pilot` (that revision), with
the Maven repository at the census cache. `BUILD SUCCESS` in 3.6s.
Jar `target/spring-petclinic-rest-4.0.2.jar`. The clerk's checkout
was not modified.

The recipe's `source_roots` lists only `src/main/java`. `jago model`
on that root alone exits in the front end: 146 javac errors, almost
all "package `...rest.dto` does not exist" and "package `...rest.api`
does not exist". Those packages are written by the OpenAPI generator
into `target/generated-sources/openapi`. The build also runs MapStruct
with `-Amapstruct.defaultComponentModel=spring`. `jago`'s own javac
line passes the two suppress-timestamp flags and does not pass the
component model.

On `7e242f2`, with the OpenAPI root and `mapstruct-processor` 1.6.3
on the classpath, the front end was 119 units, 23868 of 23868
expressions typed, 2592 of 2592 calls resolved. The model exited 1
with five cross-check misses: three `Mappers.getMapper` in regenerated
impls (the jar's `OwnerMapperImpl` has no `getMapper`; `javap`),
`UserMapperImpl` `LinkedHashSet.newLinkedHashSet`, and
`VetRestControllerV1.java:103` `NamedEntity.getName`. Lines 81 and 103
are both `Specialty::getName`. `javap -v` has one bootstrap handle,
`REF_invokeVirtual NamedEntity.getName:()Ljava/lang/String;`, used by
both `invokedynamic` sites, and only line 103 was missing. That was
`CrossCheck` counting each bootstrap argument once.

`73f3edc` is that count, per `invokedynamic`, and a repeatable
`-javac-arg`. Re-run against that commit, same jar and classpath, plus
`-javac-arg -Amapstruct.defaultComponentModel=spring`:

- Front end: 119 units, 23873 expressions, 23873 typed, 2589 calls,
  2589 resolved, `unresolved` empty.
- Model: 127 classes, 123 with a tree. Four package-info notes, each
  with a file and no line.
- Cross-check: 2589 checked, 1 missing. Exit 1, "1 source calls are
  not in the compiled classes". The `getMapper` misses and line 103
  are gone.

The one that remains is
`<generated>/org/springframework/samples/petclinic/mapper/UserMapperImpl.java:112`,
`LinkedHashSet.newLinkedHashSet(I)Ljava/util/LinkedHashSet;`.
Maven's generated `UserMapperImpl.java` line 112 is
`new LinkedHashSet<Role>(...)`. The exported tree is a
`METHOD_INVOCATION` of the static factory, three times in that file.
`javap` of the jar's class is `new` plus
`invokespecial LinkedHashSet."<init>":(I)V`. This JDK has
`LinkedHashSet.newLinkedHashSet(int)`. The tree names the factory.
The class file calls the constructor. The cross-check looks for the
factory and does not find it. That is N14.

## Verdicts

### 1. Attributed trees after annotation processing — MET

Measured. `make frontend-apt-test` passed. PetClinic: 2179 of 2179
expressions typed, 296 of 296 calls resolved, and the primary compare
is 3299 nodes both sides, 0 kind mismatches, 0 untyped. Round 1:
1733 of 1733 and 152 of 152, with the Lombok builder chain and
`PersonMapperImpl` present. The pilot's MapStruct impls were exported (the `<generated>` mapper
units). `73f3edc` can pass the project's
`-Amapstruct.defaultComponentModel=spring`. With that flag the three
`Mappers.getMapper` misses disappear. It does not leave a PetClinic
or round-1 expression untyped.

### 2. PetClinic and the pilot — MET

PetClinic half, measured: the counts in criterion 1, model exit 0,
cross-check 296 missing 0, five package-info notes. Capture nodes
were not re-printed for PetClinic this round. Round 1 and round 2
still flag captures as `cap` with a type, and the PetClinic compare
reports 0 untyped, the same 2179 and 296 as round 2.

Pilot half, measured on `73f3edc` with the component-model flag:
23873 of 23873 expressions typed and 2589 of 2589 calls resolved,
`unresolved` empty. The attribution is javac's. The one cross-check
miss is criterion 4, not an unresolved call. The recipe's listed
source root does not compile on its own; the judgement used the
OpenAPI sources the recipe's build had just written, and the
`-javac-arg` the project's compiler plugin passes.

### 3. The same model shape with no source — MET

Measured: the `javap` table. `Calls()` is the class file in both
cases, and the two cases agree, including compiler-inserted calls.
Judgement: `Inits`, `Tree`, and `Implicit` differing when there is no
source is the tree being absent, which is the attachment J6 describes,
not a second answer to the body query. This satisfies the criterion.

### 4. A counted diagnostic naming the file and line — NOT MET

T5 cannot be marked achieved.

The line. Package-info notes (PetClinic's five, `ann/package-info.java`,
`r2/package-info.java`), the module-info note (`module-info.class`),
`OnlyJar`, `Switchy$1`, truncated and empty class files, and duplicate
entries all name a file and omit the line. Judgement: that does not
meet "naming the file and line". For package-info the source was
passed. For `Switchy$1` the switch that caused the class is
`Switchy.onEnum`, lines 26–31, and the diagnostic does not use it.

The false errors, each a program javac accepts:

- `r3.Kind$3.<init>(Ljava/lang/String;IILjava/lang/String;)V`, the
  constant `C(1, "c")`. `jago model` exit 1. The diagnostic is an
  error, file `Kind.java`, line 15, which is the line `C(1, "c") {`.
  It does name a file and a line. `Kind$1` (`A(1)`, descriptor
  `(Ljava/lang/String;II)V`, tree line 5, source descriptor `(I)V`)
  and `Kind$2` (`B("b")`, `(Ljava/lang/String;ILjava/lang/String;)V`,
  tree line 10) matched. `Kind$3.k()` matched at line 16. The
  constructor is private, not synthetic, `impl=false`.
  Judgement, from `matchConstructors`: an anonymous class is matched
  as a local class, which tries a leading skip of 0 or 1. An enum
  constant's constructor leads with the name and the ordinal, two
  parameters. `A(1)` lines up only because skip 1 consumes a `String`
  and then an `int` that is the ordinal, and the user's `int` is left
  looking like a capture. `B("b")` lines up at skip 0 because the
  synthetic name is a `String`, like the user's argument. `(int, String)`
  lines up at neither skip. The one-argument constants matched by
  accident. The two-argument one is reported as a method with no tree.
- `r3.Switchy$1`, the enum-switch map. `javap` shows
  `$SwitchMap$r3$Kind` and a `<clinit>` that calls `Kind.values` and
  `Kind.ordinal`. No source exists for the class. `jago model` exit 1.
  Error, file `r3/Switchy.java`, no line, "class has no source tree".
  `<clinit>` is implicit, so the methods are not separately listed.
  The class is. A legal enum switch fails the model.
- `UserMapperImpl.java:112`, `new LinkedHashSet<Role>(...)`. The
  tree's symbol is `LinkedHashSet.newLinkedHashSet(I)`, and the jar's
  bytecode is `LinkedHashSet.<init>(I)V`. Exit 1 on the pilot, after
  `73f3edc` and with the component-model flag. The diagnostic names
  the `<generated>` path and line 112. The report is wrong: the
  constructor is in the class file under `<init>`, which `callKey`
  does not treat as the factory. On `7e242f2` the same pilot also
  missed the second `Specialty::getName` (one shared bootstrap
  handle, two `invokedynamic` sites). `73f3edc` counts the handle per
  call site, and that miss is gone on the re-run. It is not an open
  finding.

What would satisfy this criterion:

1. A diagnostic about a construct whose source was passed names a
   real line. Package-info is the case in hand: the file is known
   because the source was passed. A class file whose source was not
   passed needs a line from the class file's line-number table, or
   the wording is not met. Omitting the line is not naming it.
2. Do not report `Kind$3.<init>` as unmatched. Skip the enum name and
   ordinal on an anonymous enum-constant class, including when the
   user's arguments are `(int, String)`, the way a one-argument
   constant already happens to match. `Kind.java` of this corpus
   should then model with exit 0 apart from any unrelated diagnostic.
3. Do not report the enum-switch map `Switchy$1` as a missing source
   class. Treating it as compiler-generated, or as a note on
   `Switchy.onEnum`'s line, would do. `Switchy` should then model
   with exit 0.
4. Accept `new LinkedHashSet<Role>(n)` as the constructor the class
   file emits. The tree symbol `newLinkedHashSet(I)` and the bytecode
   `LinkedHashSet.<init>(I)V` are the same source expression.
   `UserMapperImpl` of this pilot should not be a cross-check miss,
   and the pilot model should exit 0 apart from the package-info
   notes. `73f3edc` already did this for the shared bootstrap handle.

## New findings

### N12. An enum switch fails `jago model`

`r3.Switchy.onEnum`, class `r3.Switchy$1`. Detail under criterion 4.
The class file is the compiler's `$SwitchMap$r3$Kind`. The diagnostic
names `r3/Switchy.java` and no line. Exit 1.

### N13. A two-argument enum constant body leaves its constructor unmatched

`Kind.C(1, "c")`, `Kind$3.<init>(Ljava/lang/String;IILjava/lang/String;)V`.
`A(1)` and `B("b")` matched. The diagnostic names `Kind.java` line 15.
Exit 1. The matcher's skip of 0 or 1 is why the one-argument constants
match and this one does not.

### N14. `new LinkedHashSet<>(n)` is a factory the class file does not call

`UserMapperImpl.java` line 112, in the pilot, is
`new LinkedHashSet<Role>(...)`. The exported tree is a
`METHOD_INVOCATION` of `java/util/LinkedHashSet.newLinkedHashSet(I)`.
`javap` of the built class is `new` and
`invokespecial LinkedHashSet."<init>":(I)V`. `jago model` exits 1
with that one cross-check miss. Measured on `73f3edc` with
`-Amapstruct.defaultComponentModel=spring`. The same run no longer
misses the second `Specialty::getName` in `VetRestControllerV1`,
which `7e242f2` missed because one bootstrap entry was shared by two
`invokedynamic` sites.

## Not charged

- N10, as above. Latent. No record fired it.
- `Children` still ignores `[]any` (N6). Walk does not.
- Unknown attribute, entry path versus internal name, and a library
  class shadowed by the application. Measured above. None is an
  unsupported construct dropped on the floor.
- `callKey` still ignores the owner of a non-constructor and the
  descriptor of a constructor. No new false pass was built on that.
- The package comment on `model` still describes the old body split.
  `Calls()` and J6 do not.
- Deep800's summary saying 2 units. The plugin was compiled because
  the work directory sat inside the source directory. The type string
  has the 800 lists.
