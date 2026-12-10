# T4 review, round 11

Independent review of the default-deny sweep at `5c2a9a0d` (every body
the archive holds under a class name is read; one stands for the class
and the rest are variants). The binary was built from a locked worktree
at that commit. `GOWORK=off go build -o bin/jago ./cmd/jago` succeeded
there. No package was overlaid from another commit. The parent
comparison is `331d64ae`, the parent of `5c2a9a0d`: the same class-file
reader and the same models, the sweep from before this commit. JDK 21
is Temurin 21.0.13.1. JDK 25 is
`/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`. PetClinic was
not modified. Its jar is
`/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

Seeds and the commands are in [docs/reviews/T4-round11](docs/reviews/T4-round11).
`pack.py` builds the round-11 seeds and replays the round-10 defect
jars. `recheck.sh` rebuilds rounds 1 to 9. `diffrows.py` compares two
sweep reports by class, member, primitive, status and value.

A jar written by Python's `zipfile` without directory entries does not
launch under Boot 4.2. `JarLauncher` starts, reads the manifest, and
then throws `ClassNotFoundException` for the `Start-Class`. The
`java -jar` results below are from a repack of the same entries with
directory entries added. Nested jars stayed stored, and both `BootDup`
entries were kept. The sweep read the original archives. Entry names
match, so those rows are the rows of the archives that launched.

T4 cannot be marked achieved.

| # | Criterion | Verdict |
|---|---|---|
| 1 | Three lists | PARTLY MET |
| 2 | Default-deny | MET |
| 3 | Byte-identical output | MET |
| 4 | PetClinic seam | MET |
| 5 | Seeded jar | MET |
| 6 | Status of each site | MET |

A defect is a dynamic call, a framework type or member reference, or a
participant that a JVM reaches from the archive as packaged and that is
on none of the lists. An over-report is a limit. A participant row
names a class. It does not report a call inside that class.

## Round 10's four defects are reported

Replayed from [docs/reviews/T4-round10](docs/reviews/T4-round10) and
swept with both binaries. Measured.

| Site | Parent `331d64ae` | This binary | JVM |
|---|---|---|---|
| `rev.r10.Split.hit` line 9 `Class.forName` | only `java.lang.Thread` | `Thread` (the class), `java.lang.Float` variant `META-INF/versions/21 in split-late.jar`, `java.lang.Double` variant `META-INF/versions/17 in split-late.jar` | JDK 21 `CallSplit` printed `split-21`. JDK 25 printed `split-25` |
| `rev.r10.TooOld.hit` line 9 `Class.forName` `java.lang.Byte` | absent. The report had only `PadNine` / `Boolean` | present, static, no variant | `java -cp drive:oddver.jar Drive` printed `rev.r10.TooOld too-old` |
| `rev.r10.IdxBody.hit` line 9 `Class.forName` `java.lang.String` | no `forName` at all | static, variant `the copy in idx-a.jar`. `java.lang.Integer` is also listed, variant `the copy in idx-c.jar` | `java -jar` of the repacked Boot jar printed `idx-a` |
| `rev.r10.Kind` implements `ApplicationContextInitializer` | the `forName` was already listed; `participants` was empty | participant, definition-phase, via `ApplicationContextInitializer`. `Kind.hit` line 21 `forName` `java.lang.String` is the variant `META-INF/versions/21 in app` | `CallKind` printed `FROMVAR-INIT`, `fromvar-go`, `kind-versioned` |

`Double` on `Split`, `PadNine` (`versions/09`, `Boolean`) and `NotNum`
(`versions/abc`, `Short`), and `IdxBody`'s `Integer` in `idx-c.jar` are
over-reports. `Drive` threw `ClassNotFoundException` for `NotNum` and
`PadNine`. JDK 21 and JDK 25 each ran one `Split` body. Sweeping the
other versions is the over-report round 9 accepted under default-deny.

`Parentage.hit` line 12 `forName` `java.lang.Integer` is the variant
under `versions/21`, and the participant is unclassified via
`ApplicationObjectSupport`. That type is not an extension point.
`VerLoader.hit` line 17 `forName` `java.lang.Double` is the variant
under `versions/21`, and `<init>` line 12 is an open
`URLClassLoader.<init>` on that variant. Neither was a round-10 defect.
`CallLoader.main` line 8 is an open `jdk_member` the sweep names
`java/net/URLClassLoader.hit`. The `forName` that runs is the row above.

## Rounds 1 to 9

Twenty-four paired reports, parent binary against this binary:
`appver`, `craft`, `dupidx`, `dupzip`, `forms`, `launchmr`, `mrboot`,
`nestmid`, `nestplain`, `outermr`, `r1` through `r8`, the stub and
probe jars, `same-benign`, `same-danger`. Every pair lost 0 rows.
Statuses did not move: a status change is a lost row and an added row.
The only added primitive is `dupzip`: `rev.r9.Dup.go` line 9
`Class.forName` `java.lang.Byte`, static, variant `the copy in
danger.jar`. `same-benign` and `same-danger` added nothing. The old
sweep already recorded that duplicate. A search for the class name
`rev/r9/Hidden` misses because the reports contain `loadHidden` and
`InnerHidden`. The row comparison, which keys on the class, lost
nothing on `craft` or `nestmid`.

`ServiceInLib` and `ServiceCondition` do not occur in the round-2
report. That is the J7 limit on `META-INF/services` in a dependency
jar. It is not the application-services case below.

Three runs of `r1`, `r4`, `r7`, `craft`, and the round-11 application
jar were byte-identical across three output directories.
`r4` is `273f2adc76207697110a476dd883563d4a2c904989479ad6b3d4d341092e50e6`
and `r7` is `515ca1618b3f949d1bbed94d1984ee219b924ec9ad2cd9dd1216b7bd1c9e76c6`,
the hashes round 10 published. `r1` and `craft` differ from the
published hashes. `internal/classfile` and `packs/models/jdk-util.yaml`
changed between round 10's `31b12c46` and `331d64ae`. The two extra-jar
orders of round 6 match each other.

## PetClinic

`new-scratch.json`, `new-tmp.json`, and the parent binary's report are
byte-identical, SHA-256
`73df3b2595ca39f606565c8f3dd993b0587dda58d61e31a3c56dc6d6f52df601`.
Round 10's report is the published
`8c4608917b6134c52473cc763b128c60e082d3c488396c1b7541d535e11de80c`.
The only row that differs is `java/util/Locale.ENGLISH`, open in round
10 and pack `jdk-util` now. The summary moves with it: `jdk_members`
open 10 to 9, pack 30 to 31. `open_sites` stays 121. The parent binary
produces the same bytes as this binary, so the sweep change moved no
PetClinic row. The status change is the model.

Summary of this report: `app_classes` 30, `kept_library_classes` 0,
`dependency_jars` 94, primitives empty, seam types open 49 and pack 35,
seam members open 44 and pack 1, participants data-repository 3,
definition-phase 1, runtime-extension 3. Frameworks: jakarta-ee 25,
spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2,
spring-tx 1, spring-web 20, thymeleaf 3.

The seam contains all 81 names in
[docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt).
The sweep writes slashes; the jdeps file writes dots. Compared after
that conversion, none of the 81 is missing, and none of the 40 JDK
names is in the seam. The seam also contains
`jakarta.persistence.CascadeType`, `FetchType`, and `GenerationType`.

## Default-deny and the seeded jar

Round 1's model check, swept with this binary. `StringUtils.trimWhitespace`
is open because argument 0 is not a constant at `FrameworkUses` line 20.
`ClassUtils.forName` is open at line 24. `Assert.notNull(Object, String)`
is pack `review`. `Assert.notNull(Object, Supplier)` is open.
`Assert.isTrue` is open. `ClassUtils.resolveClassName` is pack.
`StringUtils.hasText` is open. The types `StringUtils`, `ClassUtils`,
and `Assert` are pack. `Condition`, `ConditionContext`, `Conditional`,
`ImportSelector`, `Ordered`, and `Resource` are open types.
`ConditionOutcome.match` and `SpringBootCondition.<init>` are open
members.

Round 2. `ReflectionUtils.findField(Class, String)` is open at
`FrameworkCalls` line 36. The three-argument `findField` is pack.
`findMethod(Class, String)` is pack. `findMethod(Class, String, Class[])`
is open at line 28. `StringUtils.delimitedListToStringArray` is open at
lines 61 and 57. `StringUtils.replace` is pack. `StringUtils.split` is
open at line 53.

On the round-11 jar the unmodelled members are open:
`ImportCandidates.getCandidates` and `ImportCandidates.load` at `App`
line 61, `CandidateComponentsIndex.getCandidateTypes` at lines 77 to 79,
`CandidateComponentsIndexLoader.loadIndex` at line 74,
`GenericXmlApplicationContext.<init>` at line 85 and `load` at line 86,
`SpringFactoriesLoader.loadFactoryNames` at line 53. `ImportCandidates`,
`ImportBeanDefinitionRegistrar` are open types. `Conditional` is pack
and referenced by `WhenMine`. `Import` is pack and referenced by
`EnableMine`. `Component` is pack and referenced by `Stereo`. No
framework reference in this jar was dropped.

## Statuses

PetClinic has no primitives. The round-11 application report has 70
static primitives. All 40 `Straight.s00` to `s39` sites were compared
with `javap -c`. Each method is one `ldc` of the string the sweep
reports, then `Class.forName`. `s30` is static `java.lang.Compiler`.
The JVM threw `ClassNotFoundException: java.lang.Compiler`, which is
what that constant does. The other 30 static sites are the same shape:
one `ldc` of the reported value in `<clinit>` or `<init>`, including
`CtorTarget.<init>` line 86 `java.lang.Process` and `Rec.<init>` line 46
`java.util.Random`. The catch path throws. It does not call `forName`
with a second value.

`Paths.both(boolean)` is `ifeq`, `ldc` `java.lang.String`, `goto`,
`ldc` `java.lang.Integer`, then `forName`. The sweep marks it open.
`ternary`, `switched`, `concat`, `loop`, `handler`, `fin`, `fromField`,
and `local` are open. `fin` always stores `Double` and is still open.
An open status on a straight-line constant is conservative. No static
status in this set names a value the bytecode does not load on the only
path that calls.

`findClass` is static `java.lang.String`. `ServiceLoader.load` is
static `rev/r11/lib/Marker`. `ResourceBundle.getBundle` is static
`rev.r11.lib.Messages`. `Introspector.getBeanInfo` is static
`java/lang/String`. Each of those calls also ran (`prim findClass=ok`,
`prim service=ok`, `prim bundle` then `MissingResourceException`,
`prim intro=ok`) and each is also an open `jdk_member`.

## What the new seeds reached, and the sweep listed

Temurin 21, `java -verbose:class -cp app.jar:lib.jar:<spring> rev.r11.lib.App`,
and a second run with `commons-logging-1.4.0.jar` from the PetClinic
jar added. Without it, `SpringFactoriesLoader`,
`CandidateComponentsIndexLoader`, and `GenericXmlApplicationContext`
throw `NoClassDefFoundError: org/apache/commons/logging/LogFactory`
before the named classes initialize. The second run is the one cited
for those classes. `java -jar` citations are the repacked Boot and WAR
jars, Temurin 21, Boot 4.2's `JarLauncher` or `WarLauncher`.

These ran, and the call is a row:

- `SuperBase.<clinit>` `forName` `java.lang.Void` (superclass initializer). Printed `super=ok`.
- `Face.go` `forName` `java.lang.CharSequence` (interface default). Printed `face=face`.
- `AnonHost$1.toString` `forName` `java.lang.Appendable`. Printed `anon=anon`.
- `Hue$1.tag` `forName` `java.lang.Comparable` (enum constant body). Printed `enum=red`.
- `Rec.<init>` `forName` `java.util.Random`. Printed `record=ok`.
- `LamTarget.go` `forName` `java.lang.Runnable`. Printed `lambda=ok`.
- `CtorTarget.<init>` `forName` `java.lang.Process`. Printed `ctorref=ok`.
- `Hop3.go` `forName` `java.lang.Package`, three plain hops from the application. Printed `hop=hop`.
- `OnlyVar.touch` `forName` `java.lang.Module`. The class exists only as a variant. Printed `var=only-var`.
- `OnlyStr.<clinit>` `forName` `java.lang.StackTraceElement`, reached by `Class.forName("rev.r11.lib.OnlyStr")`. Printed `onlystr=ok`.
- `ExtVar.matches` `forName` `java.lang.Boolean`, variant `META-INF/versions/21 in lib.jar`, and a participant via `Condition`. Printed `ext=ext-21`.
- `ParentCond.<clinit>` `forName` `java.util.Calendar`, and `MyCond.matches` `forName` `java.util.Date`. Both are participants via `Condition`. `Child`, `UseMid`, and `MidFace` are participants via `Condition`. `MyReg` is a participant via `ImportBeanDefinitionRegistrar`. Printed `child=ok`, `mid=ok`, `cond=ok`.
- `DepLib.<clinit>` `forName` `java.lang.Short` and `OnlyFact.<clinit>` `forName` `java.lang.ThreadGroup`, kept from the dependency's `META-INF/spring.factories`. Both were loaded after `commons-logging` was on the classpath.
- `DepLoader.ping` `forName` `java.lang.ModuleLayer`, and an open `extends java/lang/ClassLoader`. Printed `loader=ok`.
- `Boom.<clinit>` `forName` `java.lang.Throwable`. Printed `ex=caught`.
- `Messages.<clinit>` `forName` `java.util.Currency`. `getBundle` loaded `Messages` and then threw `MissingResourceException`.
- `Sub.<clinit>` line 3 `forName` `java.util.UUID` on both `boot-sub-idx` and `boot-sub-noidx`. `java -jar` printed `sub` for both. `BOOT-INF/lib/nested/sub.jar` is on the launcher classpath with and without the index.
- `Prims`: `findVirtual`, `findStatic`, `findConstructor` open; `findClass` static `java.lang.String`; `defineClass` and `defineHiddenClass` open (`ClassFormatError`, so the call ran); `MethodType.fromMethodDescriptorString` open; the three-argument `Class.forName` open; `Proxy.newProxyInstance` open; a direct `LambdaMetafactory.metafactory` open. `ObjectInputStream.<init>` open (`EOFException`). `ScriptEngineManager.<init>` open. `Runtime.exec` open (`exec=ok`). `ProcessBuilder.<init>` open (`pb=ok`). `InitialContext.<init>` open (`jndi=ok`). `sun.misc.Unsafe.getUnsafe` open (`SecurityException`). `jdk.internal.misc.Unsafe.getUnsafe` open (`internal=ok`). `Instrumentation.addTransformer` open (`NullPointerException`). `Thread.setContextClassLoader` and `System.setProperty` are open `jdk_members`, and the calls ran (`ccl=ok`, `prop=ok`).

## Defects

Seven calls. Each is a `Class.forName` of a constant string, on the
only path through the method, in a class a Temurin 21 JVM initialized
from the archive. None is a primitive, a seam member, a `jdk_member`
site, or a kept class's call. A participant row, where one exists,
names the class and not the call. The line is the `LineNumberTable`
entry for the `forName` instruction.

### `AnnHid.<clinit>` line 52, `Class.forName("java.lang.Float")`

`Gate.value` defaults to `AnnHid.class`. The application does
`Class.forName(g.value().getName())`. A class literal does not
initialize the class. That `forName` does. `-verbose:class` loaded
`rev.r11.lib.AnnHid` from `lib.jar`, and the next application line was
`gate=rev.r11.lib.AnnHid` with no exception, so the initializer
finished. `AnnHid` occurs nowhere in the report. The application's
`forName` is a different site, open, with no value, and it does not
name `Float`. The default is an annotation attribute in the class
file. It is not a language the sweep declines to parse.

### `DepLf.<clinit>` line 121, `Class.forName("java.lang.Double")`

The application's `META-INF/spring.factories` is
`ApplicationContextInitializer=rev.r11.lib.DepLf,\` continued, in
CRLF, after a `# comment`. With `commons-logging` present the
application printed `fact rev.r11.lib.DepLf` and the JVM loaded
`DepLf` from `lib.jar`. The next name was handled with no
`ExceptionInInitializerError`, so this initializer finished.
`java.lang.Double` was already loaded. The report has one participant,
`rev/r11/lib/DepLf`, registered via `META-INF/spring.factories`. There
is no primitive. `SpringFactoriesLoader.loadFactoryNames` is an open
seam member at `App` line 53. That call does not name `Double`.
`closeKept` does not keep a class that only the application's own
registration file names.

### `DepCrlf.<clinit>` line 124, `Class.forName("java.lang.Byte")`

The continued name in the same application `spring.factories`. The JVM
loaded `DepCrlf` from `lib.jar` and continued to the missing name
`NoSuch`, so this initializer finished. The report has the participant
and no primitive. The same file also produces a participant whose
class is `\`, because the application-side reader joins `\`
continuations without normalising CRLF first. That row is an
over-report. The dependency-side reader does normalise CRLF, and
`DepLib` is kept.

### `DepImp.<clinit>` line 127, `Class.forName("java.lang.Character")`

The application's
`META-INF/spring/org.springframework.context.ApplicationContextInitializer.imports`
names `DepImp` twice, then `MissingImp`, after a comment. The
application printed `imp rev.r11.lib.DepImp` twice, the JVM loaded
`DepImp` once, and `MissingImp` then threw `ClassNotFoundException`.
The initializer finished. The report has two participant rows and no
primitive. `ImportCandidates.load` is an open seam member at line 61.
It does not name `Character`.

### `DepSvc.<clinit>` line 4, `Class.forName("java.lang.Compiler")`

The application's `META-INF/services/rev.r11.lib.Marker` names
`DepSvc` twice, after a comment. This is the application jar, not a
dependency jar. `java -cp app.jar:lib.jar` on Temurin 21, loading
`ServiceLoader.load(Marker.class)`, printed:

```
CAUSE java.util.ServiceConfigurationError :: rev.r11.lib.Marker: Provider rev.r11.lib.DepSvc could not be instantiated
CAUSE java.lang.ExceptionInInitializerError :: null
CAUSE java.lang.ClassNotFoundException :: java.lang.Compiler
```

The application run printed the same `ServiceConfigurationError`.
The initializer ran, and its `forName` threw. The report has two
participant rows. `ServiceLoader.load` is a static primitive whose
value is `Marker`. That is a different call. `ServiceInLib` and
`ServiceCondition`, named by a dependency jar's `META-INF/services`,
remain absent. That J7 limit still holds. It does not cover this file.

### `DepComp.<clinit>` line 131, `Class.forName("java.lang.InheritableThreadLocal")`

`lib.jar` contains `META-INF/spring.components` naming `DepComp` twice
and `NoComp` once. The sweep does not read `spring.components`.
`DepComp` occurs nowhere in the report. With `commons-logging`
present the application printed `comp-index yes` and
`comp-a [rev.r11.lib.DepComp, rev.r11.lib.NoComp]`, the JVM loaded
`DepComp`, then loaded `java.lang.InheritableThreadLocal`, then threw
`ClassNotFoundException: rev.r11.lib.NoComp`. The error is `NoComp`,
so `DepComp`'s initializer finished. Its only call is this `forName`.
`CandidateComponentsIndexLoader.loadIndex` and `getCandidateTypes` are
open seam members. They do not name `InheritableThreadLocal`.
`Straight.s31` is a different site, static for the same string.

### `Hid.go` line 5, `Class.forName("java.lang.Integer")`

`Body.main` reads `Hid.clazz` with `getResourceAsStream` and
`defineClass("rev.r11.lib.Hid")`. `-verbose:class` loaded `Hid` from
`__JVM_DefineClass__`, and the application printed `clazz=hid`, so
`go` returned and the `forName` ran. The report lists `Body.main` line
6 `getResourceAsStream`, static value `rev/r11/lib/Body#Hid.clazz`,
and the open `defineClass`, `ClassLoader.<init>`, and
`extends java/lang/ClassLoader`. The class `rev/r11/lib/Hid` occurs
nowhere. The sweep's reader requires a `.class` suffix, so it never
parsed these bytes. The resource is in the archive. The application's
own loader reads it.

## Over-reports

Limits. The JVM did not run the call, and the sweep listed it.

- `Split.hit` `forName` `java.lang.Double`, the `versions/17` body. JDK 21 ran the `versions/21` body (`Float`, `split-21`). JDK 25 ran the unversioned body (`Thread`, `split-25`).
- `PadNine.hit` `forName` `java.lang.Boolean` (`versions/09`) and `NotNum.hit` `forName` `java.lang.Short` (`versions/abc`). `Drive` threw `ClassNotFoundException` for both. `TooOld` is the body that ran.
- `IdxBody.hit` `forName` `java.lang.Integer` in `idx-c.jar`. `java -jar` printed `idx-a`.
- `Deep.<clinit>` line 3 `forName` `java.util.Currency`, the class inside the inner Boot jar. `java -jar` printed `deep-missing`. `DeepMain.main` line 5 `forName` `rev.r11.boot.Deep` is the call that ran, and it is listed.
- `BootDup.main` line 4 `forName` `java.lang.String`, variant `an earlier entry of the same name in app`. `java -jar` printed `dup-last`. JarLauncher ran the last of the two `BOOT-INF/classes` entries. Round 10 said the loader runs the first. This measurement goes the other way. The listed call is the one that did not run, which is an over-report.
- `Right.<clinit>` line 4 `forName` `java.lang.Long`. The class file's path does not match its name. It was not in the `-verbose:class` log.
- `SubA.<clinit>` `forName` `java.lang.Cloneable`. A `permits` clause does not initialize the permitted class. Printed `seal=ok`. `SubA` was not loaded.
- `SigArg.<clinit>` `forName` `java.lang.Iterable`. A field signature does not initialize the named class. Printed `sig=ok`. `SigArg` was not loaded.
- `ArrElem.<clinit>` `forName` `java.lang.Number`. `-verbose:class` did load `ArrElem`, from `new ArrElem[0]`. JLS 12.4.1: creating an array does not initialize the element type. Judgement: the initializer did not run. The row is an over-report. Were that judgement wrong, the call would still be listed.
- A participant whose class is `\`, via the application's `spring.factories`.
- Duplicate participant rows for `DepImp` and `DepSvc`. The files name them twice.

`boot-extra-idx` and `boot-extra-noidx` printed `extra-err java.lang.NoClassDefFoundError`. `ExtraMain` loaded from `BOOT-INF/classes`. `Extra`, in `BOOT-INF/extra/extra.jar`, did not, including when the classpath index names that jar. The sweep reports no `forName` for it. A jar outside `BOOT-INF/lib` and `WEB-INF/lib` is not on the launcher classpath. The call is not reached and not reported.

`boot-ver` printed `boot-base` and `onlyboot-missing`. The sweep's only primitive is `VerMain.main` line 6 `forName` `rev.r11.boot.OnlyBoot`, the call that ran. The versioned body of the Boot archive's own classes was not loaded and is not a row. `war-ver` printed `war-base`. The versioned `WEB-INF` body was not loaded. The report has no primitives.

## Limits that stay

Round 10's list, judged again. "Re-measured" is a run this round.
"Stands" means this round did not build a new seed, and the parent
comparison lost no row of the old one, so the earlier measurement is
still the measurement of this sweep.

- `summary.open_sites` counts open primitives and not open `jdk_members`. The round-11 application report is `open_sites` 58 with 45 open `jdk_members`. Still true. Measured.
- `ConstantBootstraps.nullConstant` is both a primitive and a `jdk_member`. Not re-seeded. The craft rows were not lost. Stands.
- An inherited member is attributed to the first JDK or framework supertype. Not re-seeded. Stands.
- `isJDK` still classifies a missing name under `com.sun` or `javax` that is not in the package list. `netscape.javascript.JSObject` and `com.apple.eawt.Application` were not re-seeded. Stands.
- The package set is the system modules. Not re-seeded. Stands.
- Service providers in a dependency jar. `ServiceInLib` and `ServiceCondition` are still absent from the round-2 report. The J7 limit holds. The application's own `META-INF/services` is the `DepSvc` defect, not this limit.
- Code that arrives as data. `beans.xml` is `<beans><bean class="rev.r11.lib.XmlHid"/></beans>`. `GenericXmlApplicationContext` rejected it (`Line 1 in XML document from class path resource [beans.xml] is invalid`) before `XmlHid` loaded. `<init>` and `load` are open seam members. The handing-over call is listed, and this seed did not reach the class. The limit holds. `LogHid` and `PropHid` were not re-seeded. Round 10's measurement stands: `LoggerFactory.getLogger` and `SpringApplication.run` are the listed calls, and the classes named only in those files are not kept.
- `DeadThrow`, `HugeCode`, `InternalName`. Not re-seeded. Still the over-reports round 10 measured. The craft rows were not lost.
- `TypeOnly` does not make the JVM resolve `Configuration`, `Controller`, or `Bean` from a type annotation, a record descriptor, or `EnclosingMethod`. Not re-seeded. Stands.
- A plain jar inside a plain jar is missing for real. Not re-seeded. The second level of `BOOT-INF/lib` was re-measured: `boot-deep` printed `deep-missing`, and the sweep lists `Deep.<clinit>`'s `forName`. An over-report. The limit holds.
- `jdk_members` records handles that do not choose an implementation (`System.out` on a get and a put). Not re-seeded. Stands.
- Manifests of dependency jars are not read. Not re-seeded. Round 10 measured that an outer `Class-Path` is an open primitive and that a nested `Class-Path` is not honoured. Stands.
- `FutureOnly` under `versions/25`, space-continued and BOM manifests, `Touch` kept from a descriptor, and `ConstHid` kept from a string nothing loads. Not re-seeded. The historical rows were not lost. `PadNine` and `NotNum` were re-measured and are still over-reports. The duplicate-entry clause changes: JarLauncher ran the last `BOOT-INF/classes` entry, and the sweep listed the earlier one's call. Still an over-report.
- The entry points J7 names and the primitives list does not classify (`Class.getNestHost` and the rest of that paragraph, `Charset.forName`, the crypto factories, `DriverManager`, JAXP, `ToolProvider`, `ObjectInputFilter`, URL handlers, XSLT extension functions). Not re-seeded. They stay open `jdk_members` when the call is in kept code, which round 5 accepted, or they are data. `Thread.setContextClassLoader` was re-measured and is an open `jdk_member`. The call ran.
- Versioned `BOOT-INF/classes` of a Boot archive, and versioned `WEB-INF/classes` of a WAR, are not what `java -jar` loads. Re-measured (`boot-ver`, `war-ver`).
- A version the running JDK cannot load (`Split`'s `versions/17` on both JDKs, `PadNine`, `NotNum`) is an over-report and is acceptable under default-deny. The bodies the JVM does load are listed.
- `Right`, `SubA`, `SigArg`, and `ArrElem` are the same kind of over-report: a body the sweep reads and this JVM does not initialize.

## Verdict

Criteria 2, 3, 4, 5, and 6 are met. Criterion 1 is partly met.

`AnnHid.<clinit>`, `DepLf.<clinit>`, `DepCrlf.<clinit>`,
`DepImp.<clinit>`, `DepSvc.<clinit>`, `DepComp.<clinit>`, and `Hid.go`
are dynamic calls a Temurin 21 JVM reaches from the archive, and each
is on no list. The first six are reached because the sweep does not
keep a dependency class named only by the application's registration
files, by `spring.components`, or by an annotation's default class
literal once something initializes that class. `Hid.go` is reached
because a class file whose entry does not end in `.class` is never
parsed, and the application defines it.

Round 10's four defects are fixed: `Split` on JDK 21, `TooOld` under
`versions/8`, `IdxBody` in the nested jar the index omits, and `Kind`
as an `ApplicationContextInitializer` are all reported. No row from
rounds 1 to 9 was lost. The limits above would travel with an
achievement. They do not cover these seven calls. T4 cannot be marked
achieved.
