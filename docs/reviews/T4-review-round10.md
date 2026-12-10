# T4 review, round 10

Independent review of the default-deny sweep after `fa3c66c` (every
body a JVM may load, and every constant in the pool) and `63f1db8`
(native methods, and the manifest's Class-Path, agents, and
PropertiesLauncher). The binary was built from a locked worktree at
`31b12c46`, which contains both commits. Nothing under `internal/sweep`,
`internal/appjar`, `internal/classfile`, `packs/catalog.yaml`,
`packs/jdk-packages.txt`, or `cmd/jago` changed between `63f1db8` and
that commit. JDK 21 is Temurin 21.0.13.1. PetClinic was not modified.
Its jar is
`/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

Seeds and the commands are in [docs/reviews/T4-round10](docs/reviews/T4-round10):
`pack.py` builds and sweeps the round-10 jars, `followup.sh` re-runs
the cases the first packaging could not launch, `emit.go` (build tag
`t4review`) writes the class files javac cannot. Scratch was
`$(scratch-root)/jago-review-t4r10-*` and was removed after the run.

T4 cannot be marked achieved.

| # | Criterion | Verdict |
|---|---|---|
| 1 | Three lists | PARTLY MET |
| 2 | Default-deny | MET |
| 3 | Byte-identical output | MET |
| 4 | PetClinic seam | MET |
| 5 | Seeded jar | MET |
| 6 | Status of each site | MET |

A defect below is a dynamic call, or a class implementing a framework
extension interface, that a JVM reaches from the archive as packaged
and that is on none of the lists. An over-report, or a call that lives
only in data the archive names but does not contain, is a limit.

## Round 9's misses are reported

Rebuilt from [docs/reviews/T4-round9](docs/reviews/T4-round9) and swept
with this binary. Each row round 9 said was absent is now present.
Measured.

| Site | Reported |
|---|---|
| `rev.r9.Payload.hit` line 10 `Class.forName` `java.lang.String` | static, variant `META-INF/versions/21 in mr.jar` |
| `rev.r9.VersionOnly.go` line 10 `Class.forName` `java.lang.Float` | static, the class (only a versioned body exists) |
| `rev.r9.Older.go` line 10 `Class.forName` `java.lang.Double` | static |
| `rev.r9.AppVer.hit` line 9 `Class.forName` `java.lang.Short` | static, variant `META-INF/versions/21 in appver.jar` |
| `rev.r9.lib.Hidden.<clinit>` line 12 `Class.forName` `java.lang.Integer` | static. The class is kept from the bootstrap string |
| `rev.r9.Same.go` line 1, last zip entry, `Class.forName` `java.lang.String` | static, no variant, on the benign-first jar. On the danger-first jar the same call is the variant `an earlier entry of the same name in app`, and the last entry (the one the JVM loads, which has no call) stands for the class |
| `BeanDefinitionRegistry` | open seam type, referenced by `rev.r9.Run`, use `signature` |
| `BeanDefinition` | open seam type, referenced by `rev.r9.MtArg` and `rev.r9.NestArgs`, use `signature` |

`java` on the rebuilt multi-release jar, through a `URLClassLoader` of
that jar alone, printed `versioned-forName`, `only-ran`, `older-ran`,
and `future-failed` with `NoClassDefFoundError`. `JarFile` mapped
`Payload` to `META-INF/versions/21`, `VersionOnly` to `versions/21`,
`Older` to `versions/9`, and did not map `FutureOnly` on JDK 21. The
sweep keeps `FutureOnly` and reports its `Class.forName`
`java.lang.Thread` as well as the three calls that ran. Judgement:
sweeping a version the running JDK cannot load is an over-report, and
it is acceptable under default-deny. The bodies JDK 21 does load are
also listed. A limit, not a miss.

The same run of `Run` printed `HIDDEN-INIT` and did not print
`TOUCH-INIT`. `Touch.<clinit>` line 11 `Class.forName`
`java.lang.Long` is now a static row, and `Touch` is kept. Round 9
left `Touch` unkept because only the dynamic constant's descriptor
names it, and measured that resolving that constant does not run the
class's initializer. Judgement: the new row is an over-report caused
by keeping every class a descriptor names. The call that does run
(`Hidden`) is listed. A limit.

## Defects

### A versioned class in a later jar is dropped

`rev.r10.Split` is in two jars. `split-early.jar` has the class only
under `META-INF/versions/25`, and that body calls
`Class.forName("java.lang.Thread")` and returns `split-25`.
`split-late.jar` has an unversioned body with no call, a
`versions/17` body that calls `Class.forName("java.lang.Double")`, and
a `versions/21` body that calls `Class.forName("java.lang.Float")` and
returns `split-21`.

Measured. JDK 21, classpath early then late, printed `split-21`. JDK 25
printed `split-25`. The sweep reports one static `Class.forName`, value
`java.lang.Thread`, on `rev/r10/Split.hit` line 9, with no variant.
`java.lang.Float` and `java.lang.Double` occur nowhere in the report.

The loader records a versioned class from a different jar only when
the class it already has is itself versioned and the new copy arrives
as an unversioned entry (`internal/appjar/appjar.go`, the versions
loop around the `prev.Origin == origin` case, and `add` when
`prev.Version > 0`). A versioned copy from a later jar has no case, so
it is dropped. JDK 21 never loads `versions/25`, so it loads
`versions/21` from the later jar. That is the body that ran, and it is
not swept.

The control where the earlier jar has an unversioned copy agrees with
the JVM. `rev.r10.Shadow`: JDK 21 printed `shadow-21`, and the sweep
reports `Class.forName` `java.lang.Void` on the variant
`META-INF/versions/21 in shadow-early.jar`. Dropping the later jar is
right in that case. The split is the case it gets wrong.

### `META-INF/versions/8` is loaded and not read

`oddver.jar` is multi-release. `rev.r10.TooOld` exists only at
`META-INF/versions/8` and its `hit` calls
`Class.forName("java.lang.Byte")` and returns `too-old`.
`rev.r10.NotNum` is under `versions/abc`. `rev.r10.PadNine` is under
`versions/09` and calls `Class.forName("java.lang.Boolean")`.

Measured, with a `URLClassLoader` whose only URL is that jar.
`rev.r10.TooOld` loaded from `oddver.jar` and `hit` returned `too-old`,
so the `forName` ran. `PadNine` and `NotNum` were
`ClassNotFoundException`. The sweep reports one static `Class.forName`,
on `rev/r10/PadNine.hit` line 9, value `java.lang.Boolean`. `TooOld` is
not a class in the report.

`loadJar` keeps a version directory only when the directory name
parses as an integer of at least 9, and then `continue`s, so the
entry is not read as an ordinary class either
(`internal/appjar/appjar.go`, `firstVersionedRelease`). `Atoi("09")` is
9, so `versions/09` is kept and `versions/8` is skipped. The JVM does
the opposite with these two directories.

Judgement on `PadNine`: an over-report of a directory the JVM does not
load. A limit. Judgement on `TooOld`: a call the JVM runs, in no list.
A defect.

### The classpath index keeps a body the launcher does not run

`boot-idx.jar` is a Boot 4.2 jar. `IdxUse` calls `IdxBody.hit`. Three
nested jars hold `IdxBody`. Zip order is a, c, b. `idx-a` calls
`Class.forName("java.lang.String")` and returns `idx-a`. `idx-b`
returns `idx-b` and has no call. `idx-c` calls
`Class.forName("java.lang.Integer")`. `BOOT-INF/classpath.idx` lists
`idx-b`, `idx-c`, and `missing.jar`. `idx-a` is not in the index. The
manifest sets `Spring-Boot-Classpath-Index`.

The python-written jar did not launch (`ClassNotFoundException:
rev.r10.IdxUse` from `JarLauncher`, although `JarFile` could see the
class). Rebuilt with the `jar` tool, stored entries, same manifest and
the same index, `java -jar` printed `idx-a`. The same rebuild without
an index also printed `idx-a`.

The sweep of the rebuilt indexed jar keeps `rev/r10/IdxBody` and has
no primitive. It sorted the nested jars index-first, so `idx-b` stands
for the class and `idx-a` is dropped (`add` returns when the class
already came from another jar and is not versioned). The
`Class.forName("java.lang.String")` that the launcher ran is not in
the report. The sweep of the jar with no index reports that call,
static, value `java.lang.String`, which matches `java -jar` of that
jar.

Judgement: Boot 4.2's `JarLauncher` loaded the unlisted jar, in zip
order. Trusting the index and dropping the other copies removed the
call that ran.

### A versioned body is not a participant

`rev.r10.Kind` has an unversioned body with no super-type and a
`versions/21` body that implements
`ApplicationContextInitializer<ConfigurableApplicationContext>`,
declares a native `probe`, and calls `Class.forName("java.lang.String")`.
JDK 21 printed `kind-versioned` (and `FROMVAR-INIT` from the versioned
`FromVar`). The sweep reports the `forName` and the native method on
the variant `META-INF/versions/21 in app`, and it reports the seam
types `ApplicationContextInitializer`, `ConfigurableApplicationContext`,
and `Component`. `participants` is null.

`rev.r10.Parentage` is the same shape with a super-class.
`javap` of the versioned body shows `extends ApplicationObjectSupport`.
JDK 21 printed `parent-versioned`. The sweep reports
`ApplicationObjectSupport.<init>` as an open seam member on that
variant, and `Class.forName` `java.lang.Integer`. `participants` is
null. The unversioned body extends `Object`.

`participant` and `supers` walk `app.Classes[name].Class` only, the
body that stands for the class (`internal/sweep/sweep.go`). The
versioned body is swept for calls and for seam types, and it is not
asked whether it implements an extension interface.
`ApplicationContextInitializer` is a definition-phase extension point.
The class the JVM loads implements it and is not on the participant
list.

`rev.r10.VerLoader`'s versioned body extends `URLClassLoader`. The
`invokespecial` of that constructor is an open primitive on the
variant, so the call is listed. `hasSuper` looks at the primary body
only, and the synthetic `extends java/lang/ClassLoader` row is absent.
Judgement: the constructor call is the dynamic primitive, and it is
reported. Not a separate miss.

## Carried forward, still reported

Rounds 1 to 7, the stub jars, and round 8 were swept again. The report
bytes match what round 9 published.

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
| Round 8 | `5f65a82dff5d9b89ff2700efdaaf6427a8677e9b251219cbda0fa4d74fcc148b` |

Round 8's hash is the one round 9 published, not a new one. That jar
has no native method, so `63f1db8` adds no row. The round-8 probe
report (`337f8745aa25b57ffb9da50628128f15494a2a2ba51d6b1391e47baad43345e6`)
also has no native-method row. `open_sites` is still 10.

The round-6 extra-jar orders (a then b, and b then a) both hash to
`f7cde025332f0e8481f6164f71d67442e27bf0d78fde900834aef685e4dd6ad4`, the
hash round 9 published for that pair.

Searched in the new bytes. The round-7 report still has
`I18NImpl.<init>`, `I18NImpl.getString`, `JARSoundbankReader.<init>`,
and `JARSoundbankReader.getSoundbank`. The round-2 report still has
neither `ServiceInLib` nor `ServiceCondition`. The forms jar still has
`StringUtils` as an open seam type referenced by `Forms` and `LocalDef`
with use `code`, `Ordered.getOrder` at `Forms.ordered` line 39,
`Class.forName` at `Forms.ref` line 43, `Forms.handler` line 52, and
`Forms.switched` line 66, `ReviewFace.go` at `SuperCall.go` line 17,
`PreviewUse.go` line 12, `Hide`, `Ordered`, and `Resource`. The craft
jar still has `OldJsr.sub`, `LiveThrow.live`, `WidePrefix.go`,
`Switches.table` and `look`, `BigCode.big`, `OldMajor.main`,
`PreviewCraft.main`, the method-handle rows, and `TypeOnly`'s
`Component` and `ApplicationContext`.

Three working directories agree. Rounds 1, 2, 4, 7, 7-with-stubs, 8,
the craft jar, and PetClinic were swept from the repo, from `/tmp`, and
from the scratch directory. Each triple is byte-identical. `kind.jar`
from this round, swept the same three ways, hashes to
`ab969227656ad93e054062f63e8502d88456d5852dcd048b8b1ceaf960bf4260` in
all three.

## PetClinic

The report hashes to
`8c4608917b6134c52473cc763b128c60e082d3c488396c1b7541d535e11de80c`,
the bytes round 9 published, from all three directories. Summary
unchanged: `app_classes` 30, `kept_library_classes` 0,
`dependency_jars` 94, primitives empty, seam members 44 open and 1
pack, `open_sites` 121, `jdk_members` 10 open and 30 pack.
Participants: `PetClinicRuntimeHints`, `OwnerRepository`,
`PetTypeRepository`, `VetRepository`, `PetTypeFormatter`,
`PetValidator`, `WebConfiguration`.

Checked again against the lists in
[docs/reviews/T4](docs/reviews/T4). All 81 framework names are in the
seam, and so are `CascadeType`, `FetchType`, and `GenerationType`.
None of the 40 JDK names are in the seam.

## Seeded jar

The round-1 report is byte-identical to the published one, so the
seeded reflective load, the seeded condition, and the seeded
unmodelled framework call are the same rows. `modelcheck` on that
report still has `StringUtils.trimWhitespace` open at
`FrameworkUses` line 20, `ClassUtils.forName` open at line 24,
`Assert.notNull(Object, String)` pack, `Assert.notNull(Object, Supplier)`
open, and `Assert.isTrue` open. The round-2 modelcheck still has
`ReflectionUtils.findField` and `findMethod` as round 9 recorded them.

## Other cases, measured

These were run. They are not the defects above.

Plain multi-release jar, as `java -cp` and as `java -jar`, printed
`plain-21`. The sweep reports `PlainApp.hit` line 13 `Class.forName`
`java.lang.Float` on `META-INF/versions/21`. A jar with `versions/9`
and `versions/21` of one class printed `two-21`. Both `forName` calls
are reported (Short on the class, Byte on the `versions/9` variant).
The `versions/9` body does not run on JDK 21. Over-report.

`Multi-Release: true` in a different case is honoured by both. A
per-entry `Multi-Release`, after a blank line, is ignored by both: the
JVM printed `mr-base`, and the sweep has no `forName`. A continuation
line that starts with a space joins to the value `true`
(`JarFile.getManifest` printed `value=[true]`), and `java -cp` still
printed `mr-base`. The sweep treats the jar as multi-release and
reports the versioned `Class.forName` `java.lang.Character`. The base
body has no call. Over-report. A tab continuation makes
`JarFile.getManifest` throw `invalid header field`, and `java -cp`
cannot load any class from the jar. The sweep does not treat it as
multi-release, so it does not report the versioned call. A leading
UTF-8 BOM makes `getManifest` throw `invalid header field name`, and
`java -cp` cannot load the jar. The sweep still reports the versioned
`forName`. Over-report of a jar the JVM rejects.

Three duplicate entries of one name in a plain jar: the JVM printed
`tri-3` (the last). The sweep reports all three `forName` calls, the
last as the class (`java.lang.Character`) and the earlier two as
variants. Three duplicate `BOOT-INF/classes` entries in a Boot jar,
rebuilt so `JarLauncher` could read it: `java -jar` printed
`bootdup-first`. That body has no call. The last body calls
`Class.forName("java.lang.String")` and would print `bootdup-last`.
The sweep reports that call and not a variant call, because the
earlier bodies have none. Boot's loader ran the first entry. The JDK
zip reader, on the plain jar, ran the last. Judgement: the reported
call did not run. Over-report.

A class named by a folded constant (`ConcatFold`, `"a" + "b"` folded
by javac) is kept, its `<clinit>` `forName` is static, and the JVM
printed `FOLDED-INIT`. A class named by a computed concatenation
(`ConcatLive`), by `new String(char[])`, or by `new String(byte[])` is
not what the sweep keeps: those three `Class.forName` calls are open,
with no value. The JVM did run them (`LIVE-INIT`, `CHAR-INIT`,
`BYTE-INIT`). Judgement: the dynamic call is in the list. The body of
the class whose name was computed is not statically reachable. A
limit, the same rule as data. `ConstHid` is kept from a
`ConstantValue` string and its `forName` is static; the JVM did not
run `<clinit>` (`const-main` only). Over-report of the string rule.
`AnnoHold` and `OnName` did not load the named class (`anno-main`,
`onname-main`), and the sweep does not keep them. An annotation value
is a `Utf8`, not a string constant.

`KeepByName.main` line 8 `Class.forName("rev.r10.lib.ByName")` is
static, and `ByName.<clinit>` line 8 `System.loadLibrary` is open. The
JVM threw `UnsatisfiedLinkError: no r10notalib`. The call is listed.
A native method on an interface (`NatFace.probe`) and on a nested
class (`NatNest$Inner.probe`) is an open `native method`.
`java.lang.foreign` (`Linker.nativeLinker`, `SymbolLookup.loaderLookup`,
`FunctionDescriptor.ofVoid`, `Linker.downcallHandle`) ran
(`foreign-ran`, with the restricted-method warning) and each is an
open primitive. `Runtime.exec` and `ProcessBuilder.<init>` ran
(`procs-ran`) and are open primitives. A method handle of kind
`invokeInterface` to `ScriptEngine.eval` and `newInvokeSpecial` to
`ProcessBuilder.<init>` are open primitives. A field handle to
`Ordered.HIGHEST_PRECEDENCE` is an open seam member. Judgement: these
are points where code is chosen by name, and they are listed.

`CondyOob` (a dynamic constant whose bootstrap index is past the
table) is rejected, `ClassFormatError: Short length on BootstrapMethods`,
on the split class. The sweep reports `constant-dynamic oob` and the
method's `forName`. `CondySelf` loads; `main` printed `condy-forname`,
and `loop` threw `StackOverflowError` inside `BootstrapMethodInvoker`.
The sweep reports `constant-dynamic self` and does not loop.
`ModPack` (`CONSTANT_Module` and `CONSTANT_Package` in a class that is
not a module) is `ClassFormatError: Unknown constant tag 19` on JDK 21
and JDK 25. The sweep accepts the class and reports its `forName`.
`BadOp.bad` is `VerifyError: Bad instruction` at pc 7 whether the
caller is `ok` or `bad`; the sweep skips `bad` (`unknown opcode 0xfe`)
and still reports `ok`'s `forName`. Major 65 with minor 65535 ran on
JDK 21 with `--enable-preview`. Major 69.0 is
`UnsupportedClassVersionError` on JDK 21 and ran on JDK 25. The sweep
reports every one of those `forName` calls. A truncated class and an
unknown constant tag are listed under `unparsed_class_files`,
including a versioned path (`META-INF/versions/21/rev/r10/Broken.class`).
Judgement: each of these classes either never loads or never verifies.
Reporting the call is an over-report. None of them is a call the JVM
ran and the sweep dropped.

`MyLaunch` is a `Main-Class` that subclasses nothing of Boot's and
sits at the root of a Boot jar. `java -jar` printed `custom-launcher`.
The sweep reports `MyLaunch.main` line 13 `Class.forName`
`java.lang.String`. The root class was not skipped. `SubProp` extends
`PropertiesLauncher`. `java -jar` ran `PropertiesLauncher.main` and
threw `IllegalStateException: No 'loader.main' or 'Start-Class'
specified`. There is no `forName` of `SubProp`'s own. The synthetic
primitive `launcher … : the class path is set at launch` is emitted
only when `Main-Class` is exactly `PropertiesLauncher`. The launcher
classes are in this jar and their `URLClassLoader.<init>` calls are
open primitives, so the calls that ran are listed. `Start-Class`
naming `rev.r10.lib.StartLib` in a nested jar: `java -jar` printed
`start-lib`, and the sweep keeps `StartLib` and reports its `forName`.

`Add-Opens`, `Add-Exports`, `Enable-Native-Access`, and
`Automatic-Module-Name` do not name a class. `java -jar` of that jar
threw `InaccessibleObjectException`. The same program with
`--add-opens java.base/java.lang=ALL-UNNAMED` printed `opens-ok`. The
sweep reports `Class.getDeclaredField`, `Field.setAccessible`, and
`Field.getName`. The attributes are not a missed load.

A WAR layout, rebuilt so `WarLauncher` could read it, printed `war-lib`
and `war-prov`. `WEB-INF/lib-provided` is on this launcher's classpath.
The sweep reports both `forName` calls (`java.lang.String` and
`java.lang.Integer`).

Registration files. `getResources` of `META-INF/spring.factories` and
of `META-INF/spring/*.imports` in a multi-release dependency returned
the base file, not the copy under `versions/21`. The sweep's
participants are `BaseReg` and `BaseImport`, from those base files.
Two copies of `spring.factories` in one jar: both the application jar
and a dependency jar returned the last entry's bytes (`FactLast`).
The sweep of the application keeps `FactLast` only. The sweep of the
dependency keeps `FactFirst` and `FactLast` and reports both `<clinit>`
calls. `FactFirst` does not run. Over-report. `ServiceLoader.load` of
a provider in a dependency printed `SVC-INIT` and the provider's name.
The sweep reports `ServiceLoader.load` and does not keep `SvcProv`.
The provider's `forName` is not a row. That is the J7 limit, measured
again, not a new defect.

Data, re-measured with the copyright lines stripped out of the
resource, in a scratch jar only. Logback loaded `logback.xml` and
printed `LOG-INIT` before `log-main`. `GenericXmlApplicationContext`
printed `XML-INIT` and `xml-bean rev.r10.lib.XmlHid`. `SpringApplication`
with `spring.main.sources=rev.r10.lib.PropHid` printed `PROP-INIT`.
None of `LogHid`, `XmlHid`, or `PropHid` is kept. The calls that read
those files are open seam members: `LoggerFactory.getLogger` at
`LogMain.main`, `GenericXmlApplicationContext.load` and `refresh` at
`XmlMain`, and `SpringApplication.run` at `PropApp.main`. Judgement:
the dynamic call in the application is in the seam list. The class
named only in the file, and the `forName` inside that class, are the
data limit round 9 named. It still holds. It is not a criterion
failure: reading the archive cannot decide which class the framework
will instantiate from a language it does not parse, and the call that
hands the file to the framework is reported.

Class-Path. A `Class-Path: side.jar` on the outer manifest is an open
primitive `manifest Class-Path: side.jar`. With `side.jar` beside the
Boot jar, `java -jar` printed `SIDE-INIT` and `side-go`.
`Side.<clinit>` calls `Class.forName("java.lang.Long")`, and that call
is not a row; `Side` is missing. `java -jar` of this Boot 4.2 jar did
honour the outer Class-Path. The assumption that `java -jar` ignores
it is wrong for this launcher. Judgement: the open primitive is the
report that the class path is extended. The named jar is not in the
archive. Enumerating it is the limit round 9 described, and the
primitive is present, so the limit is not a criterion failure.

A `Class-Path: side.jar` on the manifest of a nested jar, with
`side.jar` in the same directory, did not load `Side`. `java -jar`
threw `NoClassDefFoundError: rev/r10/lib/Side` from `NcpRef.go`. The
sweep has no Class-Path primitive for that nested manifest and lists
`Side` as missing. Judgement: Boot's launcher does not honour
Class-Path in a nested jar. The maker's limit is real residue, not a
criterion failure. The call does not run.

Versioned `BOOT-INF/classes` of the Boot archive itself are still not
what `java -jar` loads. Round 9 measured `app-base` for that shape.
Not re-opened.

## Limits that stay

Round 9's limits, judged again.

- `summary.open_sites` counts open primitives and not open
  `jdk_members`. The craft jar is `open_sites` 20 with 6 open
  `jdk_members`. Still true.
- `ConstantBootstraps.nullConstant` is both a primitive and a
  `jdk_member`. An `ldc` of a dynamic constant records the outer
  constant and the primitive inside it. Unchanged where the bytes are
  unchanged.
- An inherited member is attributed to the first JDK or framework
  super-type. The round-6 bytes are unchanged.
- `isJDK` still classifies a missing name under `com.sun` or `javax`
  that is not in the package list. `netscape.javascript.JSObject` and
  `com.apple.eawt.Application` are still missing on the plain round-7
  jar, and the call is an open `jdk_member`.
- The package set is the system modules. Not re-seeded this round.
  Round 9's `JagoProbe` measurement stands. The call on the
  application is an open `jdk_member`. Not added to the defects.
- Service providers in a dependency jar. Re-measured. `SvcProv.<clinit>`
  ran. The sweep reports `ServiceLoader.load` and does not keep the
  provider. The J7 limit holds.
- Code that arrives as data. Re-measured, above. The limit holds.
- `DeadThrow`, `HugeCode`, `InternalName`. Still reported, and the JVM
  still does not run those calls. Over-reports.
- `TypeOnly` does not cause the JVM to resolve `Configuration`,
  `Controller`, or `Bean` from a type annotation, a record descriptor,
  or `EnclosingMethod`. Unchanged. A limit.
- A plain jar inside a plain jar, and a Boot jar inside a Boot jar.
  Not re-seeded. Round 9's measurements stand: the inner jar is
  missing for real in the plain case, and the sweep over-reports the
  second level of `BOOT-INF/lib`.
- `jdk_members` still records handles that do not choose an
  implementation (`System.out` on a get and a put). Extra, not a miss.
- Manifests of dependency jars are not read. Re-measured, above. Boot
  does not load a nested `Class-Path`. The limit holds.
- `FutureOnly` under `versions/25`, `PadNine` under `versions/09`, the
  space-continued and BOM manifests, the last duplicate entry when
  Boot's loader runs the first, `Touch` kept from a descriptor, and
  `ConstHid` kept from a string that nothing loads. Over-reports.
- The entry points J7 names and the primitives list does not classify
  (`Class.getNestHost` and the rest of that paragraph, context class
  loaders, `Charset.forName`, the crypto factories, `DriverManager`,
  JAXP, `ToolProvider`, `ObjectInputFilter`, URL handlers, XSLT
  extension functions). Not re-seeded. They stay open `jdk_members`
  when the call is in kept code, which round 5 accepted as reported,
  or they are data, which is the limit above.

## Verdict

Criteria 2, 3, 4, 5, and 6 are met. Criterion 1 is partly met.
`Split.hit` on JDK 21, `TooOld.hit` from `versions/8`, and
`IdxBody.hit` in the unlisted nested jar are dynamic calls a JVM
reaches from the archive and that are on no list. `Kind`'s loaded
body implements `ApplicationContextInitializer` and is not a
participant. T4 cannot be marked achieved.
