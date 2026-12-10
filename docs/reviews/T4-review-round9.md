# T4 review, round 9

Independent review of the default-deny sweep after commit `326e037`
(`ldc2_w` of a long or double dynamic constant). The binary was built
from a clean worktree of `2240015`, which contains that commit.
`GOWORK=off go test -count=1 ./internal/sweep/` printed `ok`. The
shared checkout had other agents' uncommitted files, including
`rt/security` and `packs/models/spring-security.yaml`, so the binary
was not built from that tree. JDK 21 is Temurin 21.0.13.1. PetClinic
was not modified: commit `1a87d29`, status clean, jar
`/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

Seeds and the commands are in [docs/reviews/T4-round9](docs/reviews/T4-round9).
Scratch was `$(scratch-root)/jago-review-t4r9-*` and was removed after
the run.

T4 cannot be marked achieved.

| # | Criterion | Verdict |
|---|---|---|
| 1 | Three lists | PARTLY MET |
| 2 | Default-deny | PARTLY MET |
| 3 | Byte-identical output | MET |
| 4 | PetClinic seam | MET |
| 5 | Seeded jar | MET |
| 6 | Status of each site | MET |

## The round-8 defect is fixed

Measured on the round-8 jar, rebuilt from its README. SHA-256
`5f65a82dff5d9b89ff2700efdaaf6427a8677e9b251219cbda0fa4d74fcc148b`.
Three working directories match.

`Wide.wideBoot` line 1 is an open primitive `constant-dynamic wideBoot`,
plus `Class.forName` and `Lookup.defineClass` inside that constant, and
the same two names are open `jdk_members`. `Wide.wideArg` line 2 is
`constant-dynamic wideArg`, plus `Class.forName` and
`ConstantBootstraps.nullConstant`, and both are open `jdk_members`.
`Wide.narrow` line 3 is unchanged: the `ldc_w` of the same bootstrap is
still those three primitives and the two `jdk_members`. `open_sites` is
10, which is the ten open primitives. The 25 open `jdk_members` are not
in that count.

A double condy takes the same instruction. Measured on this round's
`WideD.wideDouble` line 1: `constant-dynamic wideDouble` and
`Class.forName (inside a dynamic constant)`, and an open `jdk_member`
`Class.forName`. Judgement: the `ldc2_w` hole from round 8 is closed
for both widths.

## Earlier rounds

Rebuilt from their READMEs, Spring jars extracted in scratch, and swept
again. Rounds 1 to 7 are byte-identical to the reports round 8
published.

| Jar | SHA-256 |
|---|---|
| Round 1 | `8df32956b121081b5085c51c2bc40b31855bbaa612752fe59d159b1b621d8c91` |
| Round 2 | `80a5f310862df65c208b1c2c0b887d2755a26e7c0bb60849af5fa0f8ce5b797e` |
| Round 3 | `efdcd5c929f1bab4de32879cba0f28acdee604aae48a231b5254f5556dd6c8bf` |
| Round 4 | `273f2adc76207697110a476dd883563d4a2c904989479ad6b3d4d341092e50e6` |
| Round 5 | `b7f8fef5fa02b151013c8c3283975e121824685eff1be80443505ae7762bce60` |
| Round 5 beside the charset stub | `faad8d461a1560252eba44071661b600c67a2f15975161d9b444885c311bd18f` |
| Round 6 | `38880a2315e62828c24f6686f58b51c4997b1a3f176fb0c2a1152ea53e354517` |
| Round 6 beside the stubs | `7e06a40add9086ddfc0e8a61811ebf9965d45d846c10ee2b0eceb6c85e731955` |
| Round 7 | `515ca1618b3f949d1bbed94d1984ee219b924ec9ad2cd9dd1216b7bd1c9e76c6` |
| Round 7 beside the stubs | `4932ff3fdf9f36f0ec0233b83b054c16cb1441aff04127a69eb45d553918ab7c` |

Measured by search of the round-7 report: `I18NImpl.<init>` and
`I18NImpl.getString`, `JARSoundbankReader.<init>` and
`JARSoundbankReader.getSoundbank`. The round-2 report does not contain
`ServiceInLib` or `ServiceCondition`. Judgement: every site those
byte-identical reports named is still there, including round 7's three
calls, the on-path `Helper` and `JAXBContext`, and the round-6 rows.

## PetClinic

Measured. SHA-256 `8c4608917b6134c52473cc763b128c60e082d3c488396c1b7541d535e11de80c`,
the same bytes round 8 published. Summary unchanged: `app_classes` 30,
`kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam
members 44 open and 1 pack, `open_sites` 121, `jdk_members` 10 open and
30 pack, `missing_classes` empty. The seven participants are
`PetClinicRuntimeHints`, `OwnerRepository`, `PetTypeRepository`,
`VetRepository`, `PetTypeFormatter`, `PetValidator`, `WebConfiguration`.

`jdeps -verbose:class -cp target/classes --ignore-missing-deps target/classes`,
from the PetClinic tree. Measured this round. 322 class edges, 125
destinations, 121 of them outside `org.springframework.samples.petclinic`.
Those 121 are the 81 names in
[docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt)
and the 40 names in
[petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt).
All 81 framework names are in the seam. None of the 40 JDK names are.
The seam's three extra names are `CascadeType`, `FetchType`, and
`GenerationType`. Judgement: J8, the same reading as round 8.

## Byte-identical output

Measured. Rounds 1, 2, 4, 7, 7-with-stubs, 8, PetClinic, and this
round's craft jar were each swept from the repo, from `/tmp`, and from
the scratch directory. The three files match. Adding `extra-a.jar` then
`extra-b.jar` to the round-6 jar, and the reverse, match each other
(`f7cde025332f0e8481f6164f71d67442e27bf0d78fde900834aef685e4dd6ad4`).
Zeroing `summary.dependency_jars`, that body equals the plain round-6
report. Rounds 3, 5, and 6 match the round-8 bytes, which round 8
measured from three directories.

## Seeded jar

Measured. The round-1 and round-2 reports are the round-8 bytes, so the
reflective load, `LibCondition`, and the unmodelled framework calls are
still in them. `modelcheck.go` on the rebuilt jars prints the same
rows round 8 named.

Round 1: `StringUtils.trimWhitespace` open at `FrameworkUses` line 20,
`ClassUtils.forName` open at line 24, `Assert.notNull(Object, String)`
pack `review`, `Assert.notNull(Object, Supplier)` open, `Assert.isTrue`
open.

Round 2: `ReflectionUtils.findField(Class, String)` open at
`FrameworkCalls` line 36, the three-argument `findField` pack,
`findMethod(Class, String)` pack, `findMethod(Class, String, Class[])`
open at line 28, `SelectorTarget.use` line 8 `Assert.notNull` open.

## What is still in no list

These are the criterion-1 misses. Each one was executed, except the two
framework types, which the JVM resolved and loaded. The report for the
jar that ran does not contain the call or the type.

### Versioned classes in a dependency jar

`appjar.add` returns before parsing any name with the prefix
`META-INF/versions/`. Measured in the source. A multi-release jar under
`BOOT-INF/lib` was packed with nested entries stored, which is what
Spring's loader requires, and run with `java -jar` and
`JarLauncher`. The launcher printed `versioned-forName`, `only-ran`,
`older-ran`, and `future-failed java.lang.NoClassDefFoundError`.
`java.util.jar.JarFile` on JDK 21 selects the same versioned entries:
`Payload.class` and `VersionOnly.class` from `META-INF/versions/21/`,
`Older.class` from `META-INF/versions/9/`, and `FutureOnly.class`
absent. The sweep of that jar keeps `rev/r9/Payload` and lists
`VersionOnly`, `Older`, and `FutureOnly` in `missing_classes`.
`open_sites` is 0. There is no `Class.forName` primitive.

| Class and member | Line | What ran | What the sweep reported |
|---|---|---|---|
| `rev.r9.Payload.hit` | 10 | `Class.forName("java.lang.String")`, then the string `versioned-forName` | The base body, whose `hit` line 8 returns `base-no-forName` and has no call. Kept as `rev/r9/Payload`. |
| `rev.r9.VersionOnly.go` | 10 | `Class.forName("java.lang.Float")`. The class exists only under `versions/21`. | `missing_classes`. No primitive. |
| `rev.r9.Older.go` | 10 | `Class.forName("java.lang.Double")`. The class exists only under `versions/9`. | `missing_classes`. No primitive. |
| `rev.r9.AppVer.hit` | 9 | `Class.forName("java.lang.Short")`, then `app-versioned`, from a second stored boot jar whose library is a multi-release jar | The base body, whose `hit` line 8 returns `app-base`. Kept as `rev/r9/AppVer`. No primitive. |

`FutureOnly.go` line 10 would call `Class.forName("java.lang.Thread")`.
It lives under `versions/25`. The launcher failed to load the class.
Listing it in `missing_classes` matches the JVM. That row is not a miss.

A versioned copy of an application class at
`META-INF/versions/21/BOOT-INF/classes/rev/r9/AppVer.class` is a
different case. `JarFile.getJarEntry` selects that entry.
`java -jar` of the same archive printed `app-base`. The sweep sees the
base. Judgement: the launcher and the sweep agree, so this layout is a
limit. The dependency-jar rows above are the failure, because the
launcher runs the versioned body.

### A bootstrap argument that names a class

`Run.loadHidden` line 2 is `ldc2_w` of dynamic constant `loadHidden:J`.
The bootstrap is `Run.boot`, and its argument is the string
`rev.r9.lib.Hidden`. Measured: `java` printed `HIDDEN-INIT` before
`after-hidden`. `Hidden.<clinit>` line 12 is
`Class.forName("java.lang.Integer")`.

The sweep reports `constant-dynamic loadHidden` and an open
`Class.forName` at `Run.boot` line 5, whose argument is the local and
so has no value. `kept_library_classes` is empty. The strings `Hidden`
and `rev/r9/lib/Hidden` do not occur. Judgement: `closeKept` keeps a
dependency class only when an `ldc` string constant names it. A string
that is a bootstrap argument is a constant in kept code, the bootstrap
passes it to `Class.forName`, and the class that then runs is not swept.
`Hidden.<clinit>` line 12 is a dynamic call in no list.

### The last duplicate entry in one jar

`dup-benign-first.jar` has two stored entries named `rev/r9/Same.class`.
The first is 138 bytes and has no `forName`. The second is 248 bytes
and its `go` line 1 is `Class.forName("java.lang.String")`. Measured:
`URLClassLoader.getResource` returns the 248-byte entry, and those
bytes contain `forName`. The sweep of that jar has no primitive.
`dup-danger-first.jar` is the reverse pair. The JVM loads the 138-byte
entry. The sweep reports `Same.go` line 1 `Class.forName`. Judgement:
the sweep keeps the first entry of a name and the JVM keeps the last.
On the benign-first jar the call that loads is in no list.

Two distinct jars agree with the JVM. Measured: `java -cp danger.jar:benign.jar`
printed `dup-danger`, and the reverse printed `dup-benign`. A boot jar
whose `classpath.idx` lists `danger.jar` first reports `Dup.go` line 9
`Class.forName("java.lang.Byte")`. A boot jar with no index, zip order
benign then danger, reports no primitive. That pair is not a miss.

### A framework type named only by a dynamic constant

`Run.fwType` line 4 is `ldc` of dynamic constant `fwType` with
descriptor `Lorg/springframework/beans/factory/support/BeanDefinitionRegistry;`.
The bootstrap is `ConstantBootstraps.nullConstant`. Measured with
`-verbose:class` and `spring-beans` plus `spring-core` on the class
path: the JVM loaded `AliasRegistry` and `BeanDefinitionRegistry`, then
printed `after-fw`. `TOUCH-INIT` was not printed, so the same shape of
constant resolves the named class and does not run its static
initialiser. The sweep reports `constant-dynamic fwType` and
`nullConstant`. `BeanDefinitionRegistry` occurs zero times. It is not a
seam type.

`MtArg.go` line 2 is `ldc` of dynamic constant `mt` whose bootstrap
arguments are a method type `(Lorg/springframework/beans/factory/config/BeanDefinition;)V`
and a class constant `org/springframework/stereotype/Controller`.
Measured: `-verbose:class` loaded `BeanDefinition` from `spring-beans`
before the constant failed to link (`WrongMethodTypeException`, because
`nullConstant` does not take those arguments). The sweep reports
`constant-dynamic mt`, `nullConstant`, and a pack seam type
`Controller`. `BeanDefinition` occurs zero times.

The control on the invokedynamic path is reported. `NestArgs.indy`
carries a method type naming `org/springframework/core/env/Environment`,
and that name is an open seam type, use `signature`. A class constant
used as a bootstrap argument is also reported (`Service` from
`NestArgs`, `Controller` from `MtArg`), because every `CONSTANT_Class`
is collected. Judgement: the `ldc` and `ldc2_w` path walks a dynamic
constant's bootstrap handle and nested constants, and it does not read
the constant's own descriptor or a method-type argument. Those two
types are framework references in no list. That is also why criterion 2
is partly met: default-deny never sees them. Every framework reference
the walker does emit is still reported, and an unmodelled one stays
open (`ReviewFace.go`, `Ordered.getOrder`, `StringUtils` on the forms
jar; the modelcheck rows above).

## Cases that are reported

Measured on this round's jars. These are the controls, not findings.

Instruction forms from javac, on `forms.jar`. `Forms.cast`, `test`, and
`multi` put `StringUtils` on the seam (uses include `code`).
`Forms.ordered` line 39 is an open seam member `Ordered.getOrder`.
`Forms.ref` line 43 is an open primitive `Class.forName (method reference)`.
`Forms.handler` line 52 is static `Class.forName` value `java.lang.String`.
`Forms.switched` line 66 is static `Class.forName` value `java.lang.Double`.
`SuperCall.go` line 17 is an open seam member `ReviewFace.go`.
`PreviewUse.go` line 12, compiled `--enable-preview`, is static
`Class.forName`. `Attrs.invisible` reports `Hide` (a `CLASS` retention
parameter annotation). `Sig` reports `Ordered` from its signature.
`Rec` reports `Resource`. `LocalDef` reports `StringUtils` from the
annotation default.

Crafted classes whose bodies ran. `OldJsr.sub` line 2, `LiveThrow.live`
line 2, `WidePrefix.go` line 1, `Switches.table` line 2 and
`Switches.look` line 3, `BigCode.big` line 1 at pc 65530 (`code_length`
65535), `OldMajor.main` line 1 (major 45), `PreviewCraft.main` line 1
(minor 65535). Each `Class.forName` is a static primitive. The JVM
printed `JSR-RAN`, `THROW-RAN`, `WIDE-RAN`, `SWITCH-RAN`, `BIG-RAN`,
`OLD-RAN`, and `PREVIEW-RAN`.

Method handles. `Handles.hInvokeStatic` reports `Class.forName` as a
method-handle constant and as the following call. `hInvokeInterface`
reports `ScriptEngine.eval`. `hNewSpecial` reports
`URLClassLoader.<init>`. `hGetStatic` and `hPutStatic` report
`System.out`. `hGetField` reports `File.path`. The same handles as
bootstrap arguments of `NestArgs.nest` are reported the same way.
`NestArgs` also reports `Class.forName` inside the nested dynamic
constant.

`TypeOnly` reports `Component` (a `PermittedSubclasses` class index)
and `ApplicationContext` (a `NestMembers` class index). Both are seam
types. The class constant is why, not a parse of those attributes.

## Limits

These still hold. They are not the misses above.

- `summary.open_sites` ignores open `jdk_members`. Round 8 has
  `open_sites` 10 and 25 open `jdk_members`. Round 9's craft jar has
  `open_sites` 20 and 5 open `jdk_members`.
- `ConstantBootstraps.nullConstant` is both a primitive and a
  `jdk_member`. `Dyn.bootIsForName` is only the primitive. An `ldc` of a
  three-deep condy records the outer condy and the innermost primitive.
  The round-7 report's bytes are unchanged, so those rows are unchanged.
- An inherited member is attributed to the first JDK or framework
  supertype. The round-6 bytes are unchanged.
- `isJDK` still classifies a missing name under `com.sun` or `javax`
  that is not in the package list. `missing_classes` still uses
  `isJDK`, so `netscape.javascript.JSObject` and
  `com.apple.eawt.Application` stay missing on the plain round-7 jar
  while the call is an open `jdk_member`.
- The package set is every system module. Re-measured:
  `jdk.incubator.vector.JagoProbe` in `BOOT-INF/lib`, `CallProbe.go`
  line 14 is an open `jdk_member` `JagoProbe.enter`, `kept_library_classes`
  is empty, and `JagoProbe.main` printed `java.lang.String`. The
  `forName` in the body is not a row. Judgement: the same limit round 8
  recorded. The application site is on the JDK list. I do not add it to
  the misses above. The change that would close it is the boot layer's
  package set.
- Service providers in a dependency jar remain the J7 limit. The
  round-2 bytes do not contain `ServiceInLib` or `ServiceCondition`.
- The sweep does not find code that arrives as data. Not re-seeded.
- `DeadThrow.dead` line 1 `Class.forName` is reported. The JVM threw
  `NullPointerException` at the `athrow` before that instruction.
  Over-report.
- `HugeCode.big` has `code_length` 70008. The JVM rejected the class
  (`ClassFormatError: Invalid method Code length 70008`). The sweep
  parsed it and reported `Class.forName` at pc 70003. Over-report.
- `FileOnly.class` has internal name `InternalName` and calls
  `forName`. The JVM refused it (`wrong name`). The sweep reports
  `InternalName.go` line 1. Over-report.
- `TypeOnly.go` does not load `Configuration`, `Controller`, or `Bean`.
  Measured: class load printed no Spring class, then "Main method not
  found". Those names sit in a type annotation, a `Record` component
  descriptor, and an `EnclosingMethod` descriptor, with no
  `CONSTANT_Class`. `Attrs` names `org.springframework.rev.Mark` only in
  `RuntimeVisibleTypeAnnotations`. `Mark` is not a seam type. Judgement:
  the JVM does not resolve these while loading the class. A limit.
- `Run.loadTouch` names `rev.r9.lib.Touch` only as the dynamic
  constant's descriptor. Measured: `after-touch` was printed and
  `TOUCH-INIT` was not. `Touch` is not kept and not missing. Its
  `Class.forName("java.lang.Long")` did not run. A limit beside the
  `BeanDefinitionRegistry` miss, which is the same unread descriptor
  pointed at a framework type.
- A plain jar inside a plain jar is invisible to both. `NestRef` with
  `outer.jar` failed `ClassNotFoundException: rev.r9.InnerHidden`. The
  sweep lists `InnerHidden` in `missing_classes` and has no primitive.
- A boot jar inside a boot jar is visible only to the sweep.
  `java -cp mid.jar` failed to load `InnerHidden`. `java -cp deeper.jar`
  printed `nest-ref-ran`. The sweep keeps `InnerHidden` and reports
  `go` line 9 `Class.forName("java.lang.Character")`. Over-report. The
  Spring loader does not open a second level of `BOOT-INF/lib`.
- `jdk_members` still records handles that do not choose an
  implementation (`System.out` on `hGetStatic` and `hPutStatic`). The
  handles that do choose one are also reported, so this is extra, not a
  miss.

## Verdict

### 1. Three lists — PARTLY MET

The three lists are present. The round-8 `ldc2_w` calls are on them.
Rounds 1 to 7 match the published bytes. PetClinic's seam is the jdeps
list. The forms jar and the crafted controls above are reported.

Six dynamic calls that the JVM ran, and two framework types it loaded,
are in no list.

- `Payload.hit` line 10, `VersionOnly.go` line 10, `Older.go` line 10,
  `AppVer.hit` line 9. Versioned class files under `META-INF/versions/`.
- `Hidden.<clinit>` line 12. The class is named by a bootstrap argument.
- `Same.go` line 1, the second zip entry of `dup-benign-first.jar`.
- `BeanDefinitionRegistry`, the descriptor of `Run.fwType` line 4.
- `BeanDefinition`, a method-type argument of `MtArg.go` line 2.

### 2. Default-deny — PARTLY MET

Measured on the references the walker emits: unmodelled framework
calls stay open, and a modelled member is pack when the constant
settles it (the modelcheck rows, `Conditional` on the round-1 report,
the nineteen PetClinic annotations that moved to pack in round 8 and
are still there). `BeanDefinitionRegistry` and `BeanDefinition` are
framework references with no row at all, so default-deny does not see
them. Judgement: that is the same hole as the last two rows of
criterion 1, counted here because the criterion says a framework
reference is always reported.

### 3. Byte-identical output — MET

Measured. The hashes above, three working directories, and the
extra-jar order check.

### 4. PetClinic seam — MET

Measured. All 81 stored framework names are in the seam. None of the
40 JDK names are. The three annotation enums are the extras. The report
bytes are round 8's.

### 5. Seeded jar — MET

Measured. Round 1 still has the reflective load, `LibCondition`, and
the unmodelled framework calls. Round 2's modelcheck lines match.

### 6. Status of each site — MET

Measured. No status outside `static`, `pack`, and `open` in rounds 1
to 8, PetClinic, or this round's jars. `open_sites` still ignores open
`jdk_members`. A limit, the same one earlier rounds recorded. The calls
in the criterion-1 list are absent, which is that criterion, not a
fourth status.

T4 cannot be marked achieved.
