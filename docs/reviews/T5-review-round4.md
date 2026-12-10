# T5 review, round 4

Reviewer: Grok 4.7. The change under review was written by Claude
Fable 5.2, commit `949d8a2` ("Fix the model after round 3 of the T5
review"). This round does not change product code. Rounds 1 to 3 are
[T5-review.md](T5-review.md), [T5-review-round2.md](T5-review-round2.md),
and [T5-review-round3.md](T5-review-round3.md). New sources are
[T5-round4](T5-round4/).

The binary that produced the numbers below is `bin/jago` 0.1.0-dev.
At the start of the run it printed
`84f6629f133db9bdb48ec9d08c4a23d08a465a1c`. `git diff` from `949d8a2`
to that commit, and from that commit to `HEAD` at the time of
writing, is empty for `internal/model`, `internal/frontend`,
`internal/classfile`, `internal/appjar`, and `cmd/jago`. JDK:
Temurin 21.0.13.1+2, from `/usr/libexec/java_home -v 21`. Scratch was
the directory `scratch-root` printed, `jago-review-t5r4-main`, and
was removed after this file was written.

Statements marked measured come from that run. Statements marked
judgement are this reviewer's reading of those results against the
criteria.

## The criteria

From `bullseye.yaml`, target T5, read only:

1. The front end takes attributed trees from javac after annotation
   processing, so Lombok and MapStruct output is already applied.
2. For PetClinic and for the pinned pilot service, every expression
   in the app's own sources has a resolved type and every call a
   resolved target, with no type attribution written by hand.
3. A class-file reader produces the same model shape for code with
   no source.
4. An unsupported construct is a counted diagnostic naming the file
   and line, never a silent omission.

## What was run

Measured, this turn, `GOWORK=off` on every Go command:

- `go build -o bin/jago ./cmd/jago` exited 0 at the start of the run.
- `go test ./internal/model/ ./internal/sweep/` — `internal/model`
  ok 6.082s, `internal/sweep` ok 2.709s.
- `make frontend-apt-test` — `internal/frontend` ok 1.544s. Lombok
  1.18.40 and MapStruct 1.6.3 were the jars already cached under
  `$(scratch-root)/jago-apt-libs`.

Rounds 1 to 3 were re-run (compile, frontend compare, model, probe,
`javap -c -p` against `Calls()`). The round 4 corpus was compiled
and modelled. The pilot was modelled twice.

When `-release` is omitted, `jago model` passes javac `--release`
equal to `major - 44` of the highest application class file whose
major is at least 52. Measured chosen values:

| Run | `--release` |
|---|---|
| Round 1 model | 21 |
| PetClinic | 17 |
| Round 2 | 21 |
| Round 3 | 21 |
| Round 4 `src/r4` | 21 |
| `Access` compiled for 8 / 11 / 21 | 8 / 11 / 21 |
| `CapSet` jar (major 61), no `-release` | 17 |
| same jar, forced `-release 21` | 21 |
| mixed jar (majors 61 and 65) | 21 |
| `Needs21` jar (major 52) | 8 |
| pilot, no `-release` | 17 |

## N12, N13, N14

### N12. Fixed

Round 3: `r3.Switchy$1`, the enum-switch map, was an error, file
`r3/Switchy.java`, no line, "class has no source tree", and
`jago model` exited 1.

Measured now: `CLASS r3/Switchy$1 file="" tree=false`, its only
method is `<clinit>` with `impl=true`, and it is not in the
diagnostic list. The round 3 model exits 1 only for the two planted
gaps: `OnlySrc.java:4` "source class has no class file" and
`onlyjar/OnlyJar.java:4` "class has no source tree". The round 4
model exits 0. Its three classes without a tree are the switch maps,
each `ACC_SUPER, ACC_SYNTHETIC` (flags `0x1020`), each with no
diagnostic:

- `r4.Arity$5` (`Arity.java`, the switch inside `ONE`)
- `r4.EnumSwitchNest$1`
- `r4.Switches$2`

`StringSwitch` and `Patterns` compiled to one class each. No helper
class appeared.

Judgement: the synthetic-class skip is what round 3 asked for on
this case. N12 is fixed. The same skip also swallows `package-info`,
which is N15 below, not a reopening of N12.

### N13. Fixed

Round 3: `Kind.C(1, "c")` left
`Kind$3.<init>(Ljava/lang/String;IILjava/lang/String;)V` unmatched.

Measured now, from the round 3 probe:
`METH r3/Kind$3 <init> (Ljava/lang/String;IILjava/lang/String;)V tree=15 impl=false src=(ILjava/lang/String;)V`,
and `k()` at tree line 16. The unmatched methods are only
`onlyjar/OnlyJar.<init>` and `onlyjar/OnlyJar.n`. Round 4 enum
constants of arity 0, 1, 2, and 3, including captured locals and
anonymous super-constructor arguments, each have one tree. The tree
lines are the source lines of those constructors, not merely a
unique pairing. From `Arity.java` against the probe:

| Constructor | Tree line | Source |
|---|---|---|
| `Arity()` | 68 | `Arity() {` |
| `Arity(int)` | 72 | `Arity(int a)` |
| `Arity(int, String)` | 77 | `Arity(int a, String b)` |
| `Arity(int, String, long)` | 82 | `Arity(int a, String b, long c)` |
| `Arity$1` (`ZERO`) | 7 | `ZERO {` |
| `Arity$2` (`ONE(1)`) | 12 | `ONE(1) {` |
| `Arity$3` (`TWO(2, "b")`) | 25 | `TWO(2, "b") {` |
| `Arity$3$1` (`new Base`) | 27 | the anonymous class at line 27 |
| `Arity$4` (`THREE`) | 37 | `THREE(3, "c", 4L) {` |
| `Arity$4$1Cap(String)` | 42 | `Cap(String t)` |
| `Arity$4$1Cap(int, String)` | 46 | `Cap(int m, String t)` |
| `Arity$4$1` | 55 | the anonymous `Base` at line 55 |

`Anons$1` (three super-constructor arguments, extra trailing `int`
in the class file) tree 12, source `(ILjava/lang/String;J)V`.
`Anons$2` (the same shape inside a lambda) tree 21, no extra
capture. `Anons$3` (inner class, outer instance, extra trailing
`int`) tree 41. `Anons$4` (`Named(String, int)`, the same shape as
an enum prefix) tree 50, source `(Ljava/lang/String;I)V`.
`Anons$Inner$1` tree 31, source `(ILjava/lang/String;J)V`, with a
captured `String` in the class file. The round 4 model exits 0,
cross-check 137 missing 0, unmatched empty.

Judgement: N13 is fixed, including the arities and captures this
round added.

### N14. Fixed on the pilot

The pilot, when this round started, is `spring-petclinic-rest` in
`corpus/corpus.yaml`, `pilot: true`, rev
`476026ae8bc519b197bc70d55f936b3c6449972d`, `boot_major: 4`,
`jdk: 17`. The recipe's `source_roots` lists only `src/main/java`.
The run that judges criterion 2 passed both roots the pilot README
names (`src/main/java` and
`target/generated-sources/openapi/src/main/java`) and
`-javac-arg=-Amapstruct.defaultComponentModel=spring`, and did not
pass `-release`.

Measured: exit 0. 127 classes, 123 with a source tree. 891 methods,
831 with a tree, 60 compiler-generated, 0 bytecode-only. Frontend
119 units, 23885 expressions all typed, 2590 calls all resolved,
unresolved 0. Cross-check 2590 missing 0. Diagnostics 0. Chosen
`--release` 17. The expression and call counts are the README's
23885 / 2590. Round 3, on an earlier commit and with an explicit
`-release 17` as well, reported 23873 / 2589 and one cross-check
miss, `UserMapperImpl.java:112`,
`LinkedHashSet.newLinkedHashSet(I)`.

The four classes in the jar with no tree of their own, and not
nested inside a compilation unit that does have a tree, are:

- `org/springframework/samples/petclinic/model/package-info`
- `org/springframework/samples/petclinic/repository/jdbc/package-info`
- `org/springframework/samples/petclinic/repository/jpa/package-info`
- `org/springframework/samples/petclinic/rest/package-info`

`javap -v` of the model one: flags `(0x1600) ACC_INTERFACE,
ACC_ABSTRACT, ACC_SYNTHETIC`, major 61, one attribute
(`SourceFile`), no methods. 119 tree files plus four nested classes
whose trees sit inside an outer file
(`JdbcVetRepositoryImpl$1`, `JdbcVetRepositoryImpl$2`,
`JdbcVisitRepositoryImpl$JdbcVisitRowMapperExt`,
`BindingErrorsResponse$BindingError`) are the 123 with a source.
The four package-info classes are why `with_source` is 123 of 127,
and why the diagnostics are empty. That silence is N15, not an
open N14.

A one-file stand-in, `rel.CapSet` (`new LinkedHashSet<String>(n)`),
jar major 61. Modelled with no `-release` (chosen 17) and with
forced `-release 21`. Both exit 0, cross-check 2 missing 0. Both
exported trees attribute the expression as a constructor, not the
factory:

```json
{"k": "CONSTRUCTOR", "n": "<init>", "o": "java/util/LinkedHashSet", "d": "(I)V", "g": "(I)V"}
```

A jar mixing that class (major 61) with `rel.Marker` (major 65)
chooses `--release 21` and also exits 0, cross-check 3 missing 0.

Judgement: N14 as round 3 observed it, the pilot exiting 1, is
fixed, because the default release is the jar's release and the
cross-check then matches. Forcing `--release 21` on `CapSet` did
not reproduce the factory symbol. This review did not find a source
where this JDK's javac, at `--release 21`, attributes
`newLinkedHashSet`. The round 3 miss is gone on the pilot. The
mechanism is not shown to be gone for every source shape.

The single-root run (only `src/main/java`, which is the recipe)
exits 1 before a model exists. `javac` reports 626 error lines,
starting at `OwnerMapper.java:8`, package
`org.springframework.samples.petclinic.rest.dto` does not exist
(`OwnerDto`, `OwnerFieldsDto`, `OwnerPageDto`). Judgement: that is
a recipe matter. The front end compiles the roots it is given. The
generated OpenAPI tree is a second root, and `source_roots` does
not list it. It is not a front-end defect.

## Rounds 1 to 3, regressions

Measured. Nothing that rounds 1 to 3 accepted has flipped.

`Calls()` against `javap -c -p`, sourced and unsourced:

- Round 2: 110 methods, 110 in javap, differ 0, both ways.
- Round 3: 198 methods, 198 in javap, differ 0, both ways.

Round 1 full model: exit 0, 33 classes, 32 with a source, 1733/1733
expressions, 152/152 calls, cross-check 151 missing 0, unmatched 0.
Two front-end runs: `diff` empty, both 18 units, 1733 typed, 152
resolved. Compare: scan 3054, plugin 3033, 7 kind-count mismatches
(the same `PersonMapperImpl` and `Stress` kinds as round 1), 0
untyped, 152 calls both sides, 0 without a target. The seven
only-in-scan versus only-in-plugin rows are the same
`PersonMapperImpl` calls shifted by two lines. Broken source:
`Broken.java:5` missing return value, frontend exit 1. Missing
dependency: `MissingDep.java:3` and `:6`, frontend exit 1. Partial
sources: exit 1, 11 errors, now with a line from the line-number
table where the class has code (`AnnPkg.java:3`, `LombokDto.java:6`,
`LombokDto.java:7`, `LombokPerson.java:12` and `:13`,
`PersonMapperImpl.java:10`, `UseMapper.java:3`, `InBoth.java:3`,
`OnlyInJar.java:3`) plus `OnlyInSource.java:3`. `PersonMapper.java`
is line 0: the interface has no code, so no line-number table.
Mismatch: exit 1, `removedLater()I` at `Mismatch.java:9` and
`RecordMismatch.java:9`. Trash: `OnlyInJar.java:3` and
`Trash.class` line 0, bad magic. Module: exit 0, one note, line
omitted, file `module-info.class`, "the module descriptor is not
part of the model".

PetClinic: exit 0, 30 classes, 25 with a source, 2179/2179
expressions, 296/296 calls, cross-check 296 missing 0, unmatched 0,
chosen `--release` 17. Compare: 3299 and 3299, 0 kind mismatches, 0
untyped, 296 calls both sides. Capture nodes still flagged and
typed (`PetValidator.java:66`, `Vet.java:61` and `:63`). The five
classes without a tree are the five `package-info` classes
(`model`, `owner`, the root package, `system`, `vet`). Diagnostics
are empty. Round 3 had five package-info notes. That change is N15.

Round 2: exit 0, 34 classes, 33 with a source, 1212/1212, 197/197,
cross-check 197 missing 0. Compare: scan 2221, plugin 2211, 4 kind
counts on `r2/Anno` (`ASSIGNMENT` 5 vs 3, `IDENTIFIER` 18 vs 14,
`STRING_LITERAL` 5 vs 3, `TYPE_ANNOTATION` 5 vs 3), 0 untyped, 197
calls both sides, 0 only-in-scan, 0 only-in-plugin. The diagnostic
section is empty. `r2/package-info` has `tree=false`. Same shape as
before on the kind counts. Judgement: those four counts are the
known difference between the scan and the plugin, not untyped
expressions and not calls without a target.

Round 3 primary compare: scan 2298, plugin 2298, 0 kind mismatches,
0 untyped, 285 calls both sides. Model as under N12.

Class-file damage, re-measured except the rename:

- Truncated, empty, bad magic: exit 1, line 0, files `Half.class`,
  `Zero.class`, `Trash.class`. The messages name the truncation
  offset or the bad magic. They do not say there is no line.
- Unknown opcode `0xcb`, no sources: exit 1, `r3/Empty.java` line 4,
  "bytecode of `<init>()V` could not be decoded". With the round 3
  sources as well, the same opcode is line 4, plus a cross-check
  miss `Empty.java:4 java/lang/Object.<init>()V`, and every other
  source class is "source class has no class file" at its
  declaration line.
- Duplicate entry: exit 1, line 0, file `other/Dup.class`, "earlier
  entry already defines".
- Application method kept when a library shadows it: exit 0.
  `Shadow.n` calls `Integer.parseInt` at `Shadow.java:6` in both
  `Calls()` and `SourceCalls`. The duplicate Boot entry exits 1,
  line 0, file `other/Shadow.class`, same "earlier entry" message.
- Unknown attribute: exit 1 only because the jar contains `Empty`
  and the sources are the whole round 3 tree, so every other class
  is "source class has no class file" at a real line. Cross-check
  1 missing 0.
- Rename: `go run` of `docs/reviews/T5-round3/tools/mutate.go`
  panicked `replaced 0` and exited 2. The following model saw an
  empty jar (classes 0, exit 0). Not re-measured. Not a product
  result.

## Round 4 corpus, other than the new findings

Measured. `src/r4` jar: major 65, 56 classes. Model exit 0, 56
classes, 53 with a source (the three switch maps), 185 methods, 126
with a tree, 59 implicit, 0 bytecode-only, 978/978 expressions,
137/137 calls, cross-check 137 missing 0, diagnostics empty,
unmatched empty. Chosen `--release` 21.

Compiler-made members are `impl=true` and are not reported as
unmatched. Bridges: `Bridges.self()Lr4/Box;` and
`Bridges.id(Ljava/lang/Object;)Ljava/lang/Object;` are access
`0x1040`; the written overrides have trees (`self()Lr4/Bridges;`
line 21, `id(Ljava/lang/String;)Ljava/lang/String;` line 16).
`IdImpl.id(Ljava/lang/Object;)Ljava/lang/Object;` is `0x1041`.
`Lambdas.$deserializeLambda$`, `lambda$local$0`, and
`lambda$serializable$d1d047aa$1` are `0x100a`. `Asserts.<clinit>`
is implicit; javap shows `$assertionsDisabled` written there.
Record `toString`, `hashCode`, `equals`, and accessors are
implicit, including the local record `Records$1Local`. Written
constructors have trees (`Canon` and `Compact` at lines 8 and 15,
`Extra`'s three constructors at 23, 27, and 22, `Empty` at 32,
`Generic` at 34, `Nested` at 36). Capturing local classes
`Records$2Local` and `Records$3Local` have both constructors
attached. `Sealed` and `NestAccess` (inner and static nested) are
in the model with trees. No diagnostic.

`Access` compiled and modelled at the jar's own release: release 11
and release 21 exit 0, 3 classes all with a source, 9 methods all
with a tree, 46/46 expressions, 10/10 calls, cross-check 10
missing 0. javap shows no `access$` methods and no `Access$1`.
Release 8 is N16.

`-g:none`, when the source passed is the source that was compiled:
exit 0, 1 class, cross-check 1 missing 0. No false error from the
missing line table by itself. The mismatched and jar-only cases are
N17.

`Needs21`: the jar is `List.get` compiled `--release 8` (major 52).
The source given to `jago model` is `List.getFirst`. Exit 1 before
a model exists. javac: `Needs21.java:8` cannot find symbol
`getFirst()`. Chosen `--release` 8. Judgement: the jar does not
match the source. A hard front-end error that names the file and
the line is the right failure. It is not a counted model
diagnostic, and it is not a matching program, so it is not charged
against criterion 4.

## Verdict

### 1. Attributed trees after annotation processing — MET

Measured: `frontend-apt-test` passed. Round 1 and PetClinic compares
still show every expression typed and every call resolved, after
Lombok and MapStruct. The round 2 `Anno` kind-count gaps are the
same four kinds as before, and they leave nothing untyped and no
call without a target. Judgement: criterion 1 holds.

### 2. PetClinic and the pilot — MET

Measured, PetClinic: 2179/2179 expressions, 296/296 calls,
cross-check missing 0, exit 0, `--release 17`. Measured, pilot
`spring-petclinic-rest` at `476026ae`, both source roots, the
MapStruct component-model flag, no `-release`: 23885/23885,
2590/2590, cross-check missing 0, exit 0, `--release 17`.
Judgement: both halves hold. The recipe's single source root does
not compile; that is the recipe, recorded above, and it is not
this criterion.

### 3. The same model shape with no source — MET

Measured: unsourced `Calls()` matches `javap -c -p` on the round 2
and round 3 methods, differ 0. `OnlyJar`'s `<init>` and `n` are in
the model as bytecode-only methods, with the class-level diagnostic.
The round 1 partial model still builds the classes whose trees were
not passed. Judgement: the shape is the class file when there is
no tree, which is what rounds 2 and 3 accepted. Criterion 3 holds.

### 4. A counted diagnostic naming the file and line — NOT MET

T5 cannot be marked achieved.

N12, N13, and N14 are fixed, as above. Two cases from this round
are not, and each is inside the criterion.

N15 is a silent omission. `package-info` is `ACC_SYNTHETIC` (flags
`0x1600`). The new skip tests that flag before the package-info
note, so a package declaration whose source was passed produces
neither a tree nor a diagnostic. Measured: round 1 diagnostics
empty, the one class without a tree is `ann/package-info`, and
javap of that class file still has
`RuntimeVisibleAnnotations stress.Marks(value="pkg")`. Round 2
diagnostics empty, `r2/package-info` has `tree=false`. PetClinic
diagnostics empty, five package-info classes and no notes (round 3
had the five notes). Pilot diagnostics empty, the four package-info
classes above. `module-info` is not synthetic in this way: it is
still a note, line omitted, file `module-info.class`. Judgement:
the annotation is still on the class file, and the class is still
in the model, but the source that was passed is dropped with no
counted diagnostic. Round 3 asked for that note to name a line of
the source. The note is now absent. That is "never a silent
omission", unmet.

N16 is a program javac accepts, whose jar is that compilation,
failing `jago model`. `rel.Access` at `--release 8`: exit 1,
"1 source calls are not in the compiled classes", cross-check 10
missing 1, `Access.java:30: rel/Access.hidden()V`. The same source
at releases 11 and 21 exits 0. javap of the release 8 class shows
`access$000`, `access$100`, `access$200`, a synthetic constructor
`Access(int, Access$1)`, and an empty `Access$1`. The probe:
`access$000` contains `CALL rel/Access hidden ()V`; `Inner.read`
and `Nested.read` contain `CALL rel/Access access$000` and
`SRCALL rel/Access hidden ()V` at lines 19 and 30. `Access$1` has
`tree=false` and no diagnostic. Expressions 46/46, calls 10/10
resolved. Judgement, from `CrossCheck`: source calls are a
multiset of name plus descriptor, and bytecode calls of the
top-level class and its `$` nests are the other multiset. There is
one `hidden()V` in the bytecode, inside `access$000`, and two in
the source. One is consumed. The one reported is line 30, the later
source call. The diagnostic names a file and a line. The report is
wrong: the call was compiled, and the accessor is the form the
release 8 class file uses. A matching program must not fail
`jago model`. Round 3 treated that shape of result (a legal program,
a diagnostic that names a line, a wrong reason) as this criterion
not met.

N17 is recorded so it is not lost, and it would also have to be
settled before this criterion could be met. It is not the ground
the verdict rests on while N15 and N16 stand.

- A class file with no line table, source not passed (`OnlyJar`
  compiled `-g:none`): error, line omitted, file
  `noline/OnlyJar.class`. javap shows no `LineNumberTable` and no
  `SourceFile`. The message does not say the line table is absent.
  The same class compiled with line numbers: line 5, file
  `noline/OnlyJar.java`, which is the class declaration.
- A method in the jar that is not in the source that was passed, and
  the jar was compiled `-g:none`: `extra()I`, line 5, file
  `NoLines.java`. Line 5 is `public class NoLines` in the source
  that was passed. That source has no `extra`. The line is the class
  tree's line, used because the class file has no line for the
  method. The message does not say so. The same method compiled with
  line numbers: line 11, file `NoLines.java`. Line 11 is `return 2;`
  in the jar's copy. The file named is the source that was passed,
  which ends at line 9.
- Bad magic, a truncated class, and a duplicate entry still omit
  the line, as in round 3. Those class files have no line to give
  (they are not a readable method body, or the second entry is
  rejected before one is read). The messages do not say that.
  Judgement: I do not rest this verdict on inventing a line for
  them. They stay a limit.

`PersonMapper` in the partial-sources run is the same limit as a
class with no code: line 0, file named. Classes that have a
line-number table now carry that line. That part of round 3's
request is in place, and it is what makes `OnlyJar.java:4` and
`Empty.java:4` name a line.

What would satisfy this criterion:

1. Keep the N12, N13, and N14 behaviour. A synthetic switch-map
   class is not "class has no source tree". An enum-constant
   constructor matches, including `(int, String)` and the captures
   in `Arity`. With no `-release`, javac is given the release the
   application class files were built for, and the pilot exits 0.
2. `rel.Access` compiled and modelled for release 8 exits 0. The
   source call `hidden()` is in the class file as `invokestatic
   access$000`, and `access$000` calls `hidden` once for both
   source calls (lines 19 and 30). Counting the accessor's invoke
   once per source call that lowered to it, or treating the
   accessor invocation as the source call, would do. Releases 11
   and 21 already exit 0.
3. Do not treat `package-info` as a class the compiler made up.
   The synthetic skip stays for switch maps. A package declaration
   whose source was passed gets the note back, or a tree, and the
   diagnostic names that source file and a line of it (the package
   line). `ann/package-info.java`, `r2/package-info.java`,
   PetClinic's five, and the pilot's four should not be silent.
   The class file already carries the annotation; the gap is the
   missing diagnostic.
4. For N17, a method with no line-number entry is not reported at
   the class declaration's line as if that were the method. Say
   that the class file has no line for it. A class file with no
   line table and no `SourceFile` already names the class file;
   saying why the line is absent is the rest.

## New findings

### N15. `package-info` is silent

The synthetic-class skip that fixed N12 runs before the package-info
note. javac marks `package-info` `ACC_SYNTHETIC`. Measured on
`ann/package-info` (the `stress.Marks` annotation is on the class
file, value `"pkg"`), on `r2/package-info`, on PetClinic's five
package-info classes, and on the pilot's four. No diagnostic in any
of those models. Round 3 reported the notes and objected that they
had no line. Detail under criterion 4.

### N16. Release 8 private access fails the cross-check

`rel.Access.Nested.read`, `Access.java:30`, `o.hidden()`. The
release 8 class file calls `access$000`, whose body calls `hidden`.
`Inner.read` at line 19 is the same shape and is the source call
the one bytecode `hidden()V` consumes. `jago model` exits 1. The
same source at `--release 11` and `--release 21` exits 0, with no
accessor methods. Detail under criterion 4.

### N17. No line table: the line is omitted, or it is the wrong member

`-g:none` `OnlyJar`: line omitted, file `noline/OnlyJar.class`, and
the message does not say the line table is absent. `-g:none`
`extra()`: line 5 of the source that was passed, which is the class
declaration, not `extra`. With line numbers, `extra()` is line 11,
the jar copy's line, filed against the shorter source. A matching
`-g:none` program (`NoLines` with only `f`) exits 0. Detail under
criterion 4.

## Limits that stay even after criterion 4 is met

- `module-info` is still a note with the line omitted and the file
  `module-info.class`. The front end skips `module-info.java`. The
  class file has no methods and no line-number table. This round
  does not require a line that is not there.
- `callKey` still ignores the owner of an ordinary method and the
  descriptor of a constructor. No new false pass was built on that.
  N16 is the multiset count, not that key.
- The cross-check is one way. Bytecode calls with no source call
  are not reported. That is unchanged, and it is not a silent
  omission of a source construct.
- N10 stays latent: an unmatched record canonical constructor whose
  descriptor is one parameter per instance field is implicit. No
  record in this corpus fired it. `Records$Extra`'s canonical
  constructor did attach, at line 22.
- Round 2's four `Anno` kind-count gaps remain. They are not untyped
  nodes.
- The rename mutation in `mutate.go` did not run (`replaced 0`).
  Duplicate, opcode, attribute, truncation, and the Boot shadow did.
- Forcing `-release 21` on `CapSet` attributed `<init>(I)V`, not
  `newLinkedHashSet`. This round did not reproduce the factory
  symbol on a source of its own. The pilot no longer misses it.
- Bad magic, truncation, and a duplicate class-file entry still
  omit the line. The messages name the file and the reason, and
  they do not say that no line exists.
