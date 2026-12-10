# T5 review, round 5

Independent review of the source front end and the typed model
(`bin/jago frontend`, `bin/jago model`). The reviewer did not change
product code. Counts, exits, diagnostics, and `javap` lines below
were measured. The four verdicts are judgement, against the
acceptance criteria in `bullseye.yaml` and against what round 4 said
would satisfy criterion 4.

## What was run

JDK Temurin 21.0.13.1+2 (`/usr/libexec/java_home -v 21`). Scratch was
`/Volumes/Storage/worktrees/jago-review-t5r5-main` (what `scratch-root`
printed) and was removed after this file was written. The binary
measured is that directory's `bin/jago`, built with `GOWORK=off go
build -o bin/jago ./cmd/jago` while `internal/model/model.go` had blob
`13095b32950feada6a498b3705fb5f517f1a6959`. That blob is commit
`c3ef6125ad273a7384d605244c6cb023dd4fcc62` ("Close the last escapes
found by the T4 and T5 reviews"). At the time of writing, `git log`
from that commit to `HEAD` is empty for `internal/frontend`,
`internal/model`, `internal/classfile`, `internal/appjar`, and
`cmd/jago`, and those paths are clean. `HEAD` itself moved while the
review ran (the job log recorded `387d738`; later commits are other
agents' work outside these packages).

`GOWORK=off go test ./internal/model/ ./internal/sweep/` passed
(`internal/model` cached, `internal/sweep` 1.896s). `make
frontend-apt-test` passed (`internal/frontend` cached; Lombok 1.18.40
and MapStruct 1.6.3).

The first long job died in the round 1 tree scan because `Scan
--cp-file` was given a classpath file with one jar per line. `Scan`
passes that text through as javac `-cp`, so the processors were not
visible. That is a property of the review harness, not of `jago
model`: the round 1 jar had already been compiled with a
colon-separated classpath, and `javap` of `demo.LombokPerson` shows
the generated members. The classpath file was rewritten as one line
and the remaining runs, including both front ends of that jar, are
the ones reported. cv job 1013 is that failed scan. cv job 1017 is
the continuation and exited 0.

Chosen `--release`, when the command omitted `-release`, is the value
written to `javac.args`. Notes do not fail the process. A JSON line
of 0 is omitted (`line,omitempty`), so the digests print `line` as
absent.

## N15, N16, N17

**N15 is fixed.** `package-info` is a note again. It names the source
file at line 1, and the process still exits 0.

Measured notes, all severity `note`, message "no tree is exported for
package-info; its annotations are in the class file":

- Round 1 model and the partial-sources run: `ann/package-info.java`
  line 1, class `ann/package-info`.
- Round 2 model: `r2/package-info.java` line 1.
- PetClinic, five notes: `model/package-info.java`,
  `owner/package-info.java`, `package-info.java`,
  `system/package-info.java`, `vet/package-info.java`, under
  `org/springframework/samples/petclinic/`, each line 1. Model exit 0.
- Pilot, four notes: `model`, `repository/jdbc`, `repository/jpa`,
  and `rest` `package-info.java`, each line 1. Model exit 0.

`docs/reviews/T5-round3/src/r3/package-info.java` has no annotations.
`jar tf` of that round's jar has no `package-info` class, so there is
nothing to note. Switch maps are still not "class has no source
tree": see N12.

**N16 is fixed.** `docs/reviews/T5-round4/src/rel8/Access.java`
modelled against its own jar:

| run | release | exit | expressions | calls | classes / with source | methods (tree / compiler-made) | cross-check missing |
|---|---|---|---|---|---|---|---|
| r4-access-rel8 | 8 | 0 | 46/46 | 10/10 | 4/3 | 13 (9/4) | 0 |
| r4-access-rel11 | 11 | 0 | 46/46 | 10/10 | 3/3 | 9 (9/0) | 0 |
| r4-access-rel21 | 21 | 0 | 46/46 | 10/10 | 3/3 | 9 (9/0) | 0 |

`javap -c -p` of the release 8 classes shows `access$000`,
`access$100`, and `access$200`. `access$000`'s body is
`invokespecial hidden()`. The nested callers use `invokestatic` of
those three. Two source calls of `hidden()` both lower to
`access$000`, and the cross-check count is the source count.

**N17 is fixed.** `NoLines` compiled with `-g:none`, modelled against
the shorter source that only declares `f()`:

- Exit 1, two errors.
- `NoLines.java`, line omitted: `method extra()I has no source tree,
  or its tree could not be matched to it unambiguously (the class
  file has no line numbers for it)`.
- `noline/OnlyJar.class`, line omitted: `class has no source tree:
  only its class file is in the model, so its method bodies cannot
  take the source lane (the class file has no line numbers for it)`.
- `javap` of that jar: `LineNumberTable` count 0, `SourceFile` count
  0, class attributes 0. The class declaration's line is not used.

The same pair with line numbers reports `extra()` at `NoLines.java:11`
and `OnlyJar` at `onlyjar/OnlyJar.java:5`. That is the class file's
line, which round 4 already accepted. A matching `-g:none` source
(only `f()`) exits 0: 7/7 expressions, 1/1 calls, 1 class, 2 methods
with trees, 1 cross-checked call, 0 missing.

## Rounds 1 to 4, no regression

**N12 held.** Round 4 corpus model exits 0, diagnostics empty.
`r4/Arity$5`, `r4/EnumSwitchNest$1`, and `r4/Switches$2` have
`tree=false` and are not errors. `r4/Switches$1` is an anonymous
class and has a tree. `r3/Switchy$1` has `tree=false` and is not an
error. Round 3's only errors are `OnlySrc` and `OnlyJar`.

**N13 held.** `r3/Kind$3.<init>(Ljava/lang/String;IILjava/lang/String;)V`
has tree 15, not implicit, source descriptor `(ILjava/lang/String;)V`.
`r4/Arity` constructors: `(String,I)` tree 68 source `()V`;
`(String,II)` tree 72 source `(I)V`; `(String,II,String)` tree 77
source `(ILjava/lang/String;)V`; `(String,II,String,J)` tree 82 source
`(ILjava/lang/String;J)V`. `Arity$1` through `$4` and the captures
have trees. `values`, `valueOf`, and `$values` are implicit.

**N14 held.** `CapSet` with no `-release` exits 0, chosen release 17.
The exported tree's `new LinkedHashSet<String>(n)` is
`java/util/LinkedHashSet.<init>(I)V` at line 10. Forcing `-release 21`
also exits 0 and attributes the same constructor, not a factory.
`Needs21` (jar compiled `--release 8`, source calls `List.getFirst`,
no `-release`) exits 1 with javac `Needs21.java:8: error: cannot find
symbol` for `getFirst()`, chosen release 8. Round 4 did not charge
that against criterion 4. This round does not either.

**Calls() matches `javap -c -p`.** Round 3 probe, sourced and
unsourced: 198 methods, differ 0. Round 2 with the round 3 probe,
sourced and unsourced: 110 methods, differ 0. The round 2 probe's own
unsourced lines are not parsed by `javapcmp.py` (it reported 0 probe
methods and 110 extra javap methods). That is the probe's line shape,
not a product difference. Shadow app jar: cross-check 2 calls, 0
missing; the kept call is `Integer.parseInt`, the app copy.

**Round 1.** Frontend twice: 18 units, 1733/1733 expressions, 152/152
calls, unresolved empty, tree diff 0 lines. Model exit 0, release 21:
same frontend counts, 33 classes (32 with source), 156 methods (125
with trees, 31 compiler-made, 0 bytecode-only), 151 cross-checked, 0
missing, plus the `package-info` note. Compare, primary: scan 3054
nodes, plugin 3033, 7 kind-count gaps (all on `PersonMapperImpl` and
`Stress`), 0 expressions missing a type, 152 calls both sides, 0
without a target. The 7 call rows only in scan and the 7 only in the
plugin are the same members, lines shifted by 2 on generated
`PersonMapperImpl`. `Broken.java:5` incompatible types, missing
return value, exit 1. `MissingDep.java:3` package does not exist and
line 6 cannot find symbol, exit 1. Partial sources: exit 1, 11 error
diagnostics, release 21, 1065/1065 expressions, 101/101 calls, 33
classes (22 with source), 99 cross-checked, 0 missing. Errors name
`AnnPkg`, `LombokDto` and its builder, `LombokPerson` and its builder,
`PersonMapperImpl`, `UseMapper`, `InBoth`, `OnlyInJar`, and
`OnlyInSource` (source class has no class file, line 3).
`PersonMapper` omits the line and the message includes "the class
file has no line numbers for it". `Mismatch.java:9` and
`RecordMismatch.java:9`: `removedLater()I` has no source tree.
Trash: exit 1, `Trash.class`, line omitted, `classfile: bad magic`.
Module: frontend exit 0 (1 unit, 4/4, 1/1). Model exit 0, 1 class with
no source, 2 bytecode-only methods, one note `file=module-info.class`,
line omitted, "the module descriptor is not part of the model". It is
not also given the line-1 note.

**Round 2.** Frontend 16 units, 1212/1212, 197/197. Model exit 0,
release 21: 34 classes (33 with source), 110 methods (94 with trees,
16 compiler-made), 197 cross-checked, 0 missing, plus the
`package-info` note. Compare, primary: scan 2221, plugin 2211, 4
kind-count gaps all on `r2/Anno`, 0 untyped, 197 calls both sides,
call-row diffs 0.

**Round 3.** Frontend 10 units, 1212/1212, 285/285. Model (the extra
`OnlySrc` source) exit 1, release 21: 11 units, 1216/1216, 286/286,
50 classes (48 with source), 198 methods (134 with trees, 62
compiler-made, 2 bytecode-only), 281 cross-checked, 0 missing. The
two errors are `OnlySrc.java:4` (source class has no class file) and
`onlyjar/OnlyJar.java:4` (class has no source tree). Compare, primary:
2298 nodes both sides, 0 kind mismatches, 0 untyped, 285 calls both
sides, call-row diffs 0. Malformed, no sources: truncated jar reports
`Trash.class` bad magic and `r3/Half.class` truncated at offset 109,
both with the line omitted; zero-length `r3/Zero.class` is bad magic,
line omitted. Patched opcode, no sources: `r3/Empty.java:4`, unknown
opcode `0xcb` at 0. Patched opcode with the round 3 sources: exit 1,
48 errors (every other source class has no class file, plus the
opcode error), and one cross-check miss
`Empty.java:4: java/lang/Object.<init>()V`. Duplicate entry:
`other/Dup.class`, line omitted. Boot shadow of the app jar with
matching source: exit 0, release 21, 7/7, 2/2, 1 class, 2 methods, 2
cross-checked, 0 missing. Boot duplicate: `other/Shadow.class`, line
omitted, exit 1.

**Round 4 corpus.** Exit 0, release 21: 23 units, 978/978, 137/137,
56 classes (53 with source), 185 methods (126 with trees, 59
compiler-made), 137 cross-checked, 0 missing, diagnostics empty.
Mixed release jar: exit 0, release 21, 13/13, 3/3, 2 classes, 4
methods, 3 cross-checked, 0 missing.

**PetClinic.** Exit 0, release 17: 25 units, 2179/2179, 296/296, 30
classes (25 with source), 123 methods (108 with trees, 15
compiler-made), 296 cross-checked, 0 missing, plus the five
`package-info` notes. Compare, primary: 3299 nodes both sides, 0 kind
mismatches, 0 untyped, 296 calls both sides, call-row diffs 0. The
scan TSV still types the captures: `Vet.java:61` `MEMBER_SELECT`
`Stream.collect` with `capture#238`, `Vet.java:63` `METHOD_INVOCATION`
and `MEMBER_SELECT` `Collectors.toList` with the same capture, and
`PetValidator.java:66` `IDENTIFIER` `Class<capture#745 of ?>`.

A same-length rename of the UTF-8 `r3/Empty` to `r3/Emptx` exited 0
and the class loaded with no source and no diagnostic. That is the
no-source path. Round 4's `mutate.go rename` panic (`replaced 0`) was
not reproduced on this pair.

## Accessor attack

Each matching program was compiled and modelled at `--release 8` and
`--release 11`. Every one exited 0 with unresolved empty and
cross-check missing empty.

| program | release | expressions | calls | classes / with source | methods (tree / compiler-made) | cross-checked |
|---|---|---|---|---|---|---|
| rel `Priv` | 8 | 106/106 | 15/15 | 4/3 | 26 (12/14) | 15 |
| rel `Priv` | 11 | 106/106 | 15/15 | 3/3 | 15 (12/3) | 15 |
| chain `Outer` | 8 | 40/40 | 12/12 | 3/3 | 15 (9/6) | 12 |
| chain `Outer` | 11 | 40/40 | 12/12 | 3/3 | 9 (9/0) | 12 |
| deep `Top` | 8 | 27/27 | 7/7 | 4/3 | 11 (6/5) | 7 |
| deep `Top` | 11 | 27/27 | 7/7 | 3/3 | 6 (6/0) | 7 |
| prot `Sub` | 8 | 91/91 | 18/18 | 6/6 | 31 (16/15) | 18 |
| prot `Sub` | 11 | 91/91 | 18/18 | 6/6 | 30 (16/14) | 18 |
| ref `Ref` | 8 | 46/46 | 10/10 | 4/3 | 24 (13/11) | 10 |
| ref `Ref` | 11 | 46/46 | 10/10 | 3/3 | 20 (13/7) | 10 |
| ctor `Box` | 8 | 28/28 | 6/6 | 4/3 | 8 (7/1) | 6 |
| ctor `Box` | 11 | 28/28 | 6/6 | 3/3 | 7 (7/0) | 6 |
| anon `Host` | 8 | 45/45 | 10/10 | 4/4 | 13 (9/4) | 10 |
| anon `Host` | 11 | 45/45 | 10/10 | 4/4 | 9 (9/0) | 10 |

What those jars contain, from `javap -c -p`:

- `rel` release 8: `Priv$Inner` and `Priv$Nested` call `access$000`
  (`hidden`), `access$100` (`hiddenStatic`), `access$200`/`202`/`208`/`212`
  (the `secret` reads, stores, and `+=`/`++`), `access$300`/`302`
  (`name`), and `access$400`/`408` (`shared`). Private `new Priv(int)`
  is `invokespecial Priv.<init>(ILrel/Priv$1;)V`. `Priv$1` has no tree
  and no diagnostic.
- `chain` release 8: `Outer.access$000` is `invokespecial hidden()`.
  `access$108` and `access$112` are `getfield`/`iadd`/`putfield` on
  `n` and contain no invoke. `access$300` is `invokestatic stat()`.
  `Outer$Mid.access$200` is `invokespecial midHidden()`. `midHidden`
  itself calls `Outer.access$000` and `Outer.access$108`. That is a
  call reached through an accessor whose body calls another accessor,
  with a real method between them. `Outer$Mid$Inner.go` calls
  `access$200`. The model exits 0 with 0 missing, so one expansion
  per invoke is enough for this shape.
- `deep` release 8: `Top.go` reaches `Mid.mid`, which calls
  `Inner.access$100` (`secret`) and `access$200` (`v`). The private
  constructor uses a synthetic `Top$1` marker. No diagnostic.
- `prot` release 8: `Sub.access$001` is `invokespecial Base.hook()`
  (`super.hook()`). `access$100` is the virtual `hook()`. Field
  `+=`/`++` and `stat()` go through `access$` as well. `new Sub(int)`
  uses `Sub$1`, which is the anonymous class, flags `0x0020`
  (`ACC_SUPER`, not synthetic), and it has a source tree. Release 11
  still has 14 compiler-made methods (bridges) and 0 missing.
- `ref` release 8: method references to the private members lower to
  lambdas that call `access$`, plus a synthetic `Ref$1` marker. Exit
  0, 0 missing.
- `ctor` release 8: `Box$1` flags `(0x1020) ACC_SUPER, ACC_SYNTHETIC`.
  It has no tree and no diagnostic. The source `new Box(int)` matches
  the bytecode `<init>(ILctor/Box$1;)V` (the constructor key ignores
  the descriptor). Release 11 has no marker class.
- `anon` release 8: `Host$1` and `Host$Nested$1` flags `0x0020`, both
  with trees. They call `access$` for `hidden` and for `n +=`.

Six planted mismatches. Each is one source call the jar does not
make. Each exits 1 with that call in `source_calls_not_in_bytecode`
and with no other miss. Stderr is `jago: model: 1 source calls are
not in the compiled classes`. Diagnostics are empty, so the synthetic
marker is not turned into an error, and the accessor rule is not a
pass-through.

| case | jar | what was added | reported miss |
|---|---|---|---|
| miss-extra | rel release 8 | `Math.incrementExact(1)` in `Nested.read` | `Priv.java:48: java/lang/Math.incrementExact(I)I` |
| miss-list | rel release 8 | `new ArrayList<Integer>()` in `Nested.read` | `Priv.java:50: java/util/ArrayList.<init>()V` |
| miss-wrong | rel release 8 | `o.other()` instead of `o.hidden()`, `other` exists only in the source | `Priv.java:49: rel/Priv.other()V` |
| miss-twice | rel release 8 | a second `o.hidden()` in `Nested.read`; the lambda also calls `o.hidden()` | `Priv.java:63: rel/Priv.hidden()V` |
| miss-twice | rel release 11 | the same source against the nestmate jar | `Priv.java:63: rel/Priv.hidden()V` |
| miss-chain | chain release 8 | `Long.bitCount(1L)` in `Inner.go` | `Outer.java:23: java/lang/Long.bitCount(J)I` |
| miss-prot | prot release 8 | `Double.isNaN(0.0)` in `Mid.Inner.go` | `child/Sub.java:19: java/lang/Double.isNaN(D)Z` |

`miss-twice` is the count check. The source has three calls of
`hidden()`. The jar has two (one in `Nested.read`, one in the
lambda), each lowered to `access$000` on release 8. Exactly one miss
is reported. The two calls that the jar does make are not reported.

This javac (21, `--release 8`) did not emit an `access$` method whose
body invokes another `access$` method. The chain and deep programs
are the closest shape, and they pass.

## Criterion 2, the pilot

When this round started, the only `pilot: true` service in
`corpus/corpus.yaml` was `spring-petclinic-rest` at
`476026ae8bc519b197bc70d55f936b3c6449972d`. That is the service
judged. The judging run followed `README-pilot.txt` in that checkout:
both source roots (`src/main/java` and
`target/generated-sources/openapi/src/main/java`),
`-javac-arg=-Amapstruct.defaultComponentModel=spring`, no `-release`.

Measured: exit 0, chosen release 17, 119 units, 23885/23885
expressions, 2590/2590 calls, unresolved empty, 127 classes (123 with
source), 891 methods (831 with trees, 60 compiler-made, 0
bytecode-only), 2590 cross-checked, 0 missing, and the four
`package-info` notes above.

The recipe's `source_roots` lists only `src/main/java`. That run
exits 1 with 146 javac errors. The first is `OwnerMapper.java:8:
error: package org.springframework.samples.petclinic.rest.dto does
not exist`. Chosen release was still 17. This run is recorded. It is
not the criterion 2 judgement: the brief says to use the pilot
recipe as `README-pilot.txt` states it, both roots, and round 4
judged that same command.

Commit `1592750` (2026-12-10 12:29, "Re-freeze the corpus so it
matches the selection rule") moved `pilot: true` to `reitti` at
`c34a69913b2e7567ae0e74980b986c40a59503a1`. The corpus header says so.
`reitti` was not modelled. The brief said to judge the service marked
at the start and to carry a re-run if the pin moves. The move is
recorded under Limits. It is not a failure of the code on the service
that was pinned at the start.

## Verdicts

1. **MET.** The front end takes javac's trees after annotation
   processing. `frontend-apt-test` passed. The round 1 compare has
   every expression typed and every call resolved, and the generated
   Lombok and MapStruct members are in both the scan and the plugin
   (`builder`, `getName`, `getAge`, `PersonMapperImpl`). PetClinic
   and the judged pilot are the same: zero untyped expressions, zero
   unresolved calls. Judgement, from those measurements.

2. **MET** for PetClinic and for `spring-petclinic-rest` at
   `476026ae`, the service marked `pilot: true` when this round
   started. Every expression in those sources has a resolved type and
   every call a resolved target. Nothing was typed by hand; the types
   are javac's, including the PetClinic captures named above.
   `reitti`, which is the pin now, was not run. Judgement, from the
   PetClinic and pilot-both measurements.

3. **MET.** A class file with no source produces the same call list
   as `javap -c -p` (round 2, 110 methods; round 3, 198; both
   directions, differ 0). The sourced and unsourced probes of those
   jars list the same methods. Judgement, from the `javapcmp` output.

4. **MET.** N15, N16, and N17 are fixed on the runs above. N12, N13,
   and N14 still hold. The release 8 and release 11 accessor programs
   exit 0 with zero misses, covering private methods, private fields
   read and written from inner classes, nested classes, and lambdas,
   private constructors and the synthetic marker class, protected
   members across packages including `super`, method references,
   anonymous classes, and a call through an accessor to a method that
   itself calls an accessor. Six planted mismatches are each reported
   as the one call the jar does not make. An unsupported or unmatched
   construct in these runs is a counted diagnostic that names a file,
   and names a line when the class file has one. Judgement, from
   those runs. The limits below are not grounds for NOT MET: round 4
   already accepted them, or this round's brief asked for a line of
   the source file and line 1 is a line of that file.

**T5 can be marked achieved.** The pilot half of criterion 2 was
judged on `spring-petclinic-rest` at `476026ae`, the service marked
`pilot: true` when this round started. It has to be re-run if that
statement is applied to a different pilot. The pin has already moved
to `reitti`, and `reitti` is not covered by this pass.

## Limits that travel with that statement

- `reitti` (current `pilot: true`, rev `c34a699`, commit `1592750`)
  was not modelled. Do not treat it as judged.
- `module-info` is a note with the line omitted and the file
  `module-info.class`. The class file has no line-number table. Do
  not require a line that is not there. It is not also reported at
  line 1.
- `package-info` is always reported at line 1. That line is a line of
  the source file. In `ann/package-info.java` it is an annotation, in
  `r2/package-info.java` it is an annotation, and in the PetClinic
  and pilot files it is a comment. It is not the `package` keyword.
  The file named is the source file, not the class file.
- `r3/package-info.java` has no annotations, so javac emits no class
  and there is no note.
- `callKey` ignores the owner of an ordinary method and the
  descriptor of a constructor. That is why `new Box(int)` matches
  `<init>(ILctor/Box$1;)V` and why `super.hook()` matches
  `invokespecial Base.hook`.
- The cross-check is one way. A bytecode call with no source call is
  not reported. `miss-twice` names one of the three identical source
  calls (`Priv.java:63`), not the line where the extra call was
  inserted (`Priv.java:48`).
- N10 stays latent. An unmatched record canonical constructor whose
  descriptor is one parameter per instance field is implicit. No
  record in this corpus fired it.
- Round 1's seven kind-count gaps and round 2's four `Anno` gaps
  remain. Neither is an untyped expression or an unresolved call.
- Accessor expansion is one level and is not recursive. This javac
  did not put an `access$` invoke inside an `access$` method. If a
  later javac does, one-level expansion would report a false miss.
- Synthetic marker classes (`Priv$1`, `Box$1` flags `0x1020`, `Top$1`,
  `Ref$1`) have no tree and no diagnostic. That is the same skip as
  the enum switch maps.
- Forcing `-release 21` on `CapSet` still attributes
  `LinkedHashSet.<init>(I)V`. The jar calls that constructor, so the
  run exits 0. The automatic release (17) is the criterion behaviour.
- Bad magic, a truncated class file, and a duplicate class-file entry
  still omit the line and do not append the no-line-numbers sentence.
- `PersonMapper` in the partial-sources run omits the line and now
  says the class file has no line numbers. The file is named.
- With line numbers, `extra()` is reported at the class file's line
  11 in the shorter source that was passed. The file named is that
  source.
- The corpus recipe's single source root for `spring-petclinic-rest`
  does not compile (146 errors). The judging run used both roots.
- Renaming `r3/Empty` to `r3/Emptx` loads the class with no source and
  no diagnostic. That is not an omission of a source construct.
