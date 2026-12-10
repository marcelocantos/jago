# T4 review, round 8

Independent review of the decision-point sweep after commit `46075e9` ("Use the JDK's own package set in the sweep; record that jago is written in Go"). The binary was built at `ba2c791`. At the commit of this review those sweep inputs are unchanged: `internal/sweep/sweep.go` blob `05cd18f2`, `internal/classfile/code.go` blob `7991da6a`, `packs/jdk-packages.txt` blob `c1b20302`, `packs/catalog.yaml` blob `353535e0`, and `packs/packs.go` blob `f693b971`. Those five paths were clean in the working tree. The reviewer did not change product code.

The binary was built with `GOWORK=off go build -o <scratch>/jago-head ./cmd/jago` from that tree, then `GOWORK=off go test -count=1 ./internal/sweep/` printed `ok github.com/marcelocantos/jago/internal/sweep 2.127s`. JDK 21 is Temurin 21.0.13.1 at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. Seeds for this round are [docs/reviews/T4-round8](docs/reviews/T4-round8). Scratch was `$(scratch-root)/jago-review-t4r8-*` and was removed after the run. PetClinic was not modified: commit `1a87d29`, `git status` clean after the sweeps, jar `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

"Measured" below is a sweep report, `javap`, a package-set dump from `ModuleLayer.boot()` and `ModuleFinder.ofSystem()`, a `java` run, a hash, `jdeps`, or a search of a report. "Judgement" is a reading of the six acceptance lines, principles section 6, and the design round 5 accepted: the only criterion-1 defect is a dynamic call that appears in neither the primitives list nor `jdk_members` nor, for a framework target, the seam. Over-reporting, coarse attribution, and unclassified open entries are limits.

Since round 7, `packs/models/spring-core.yaml`, `packs/models/slf4j.yaml`, and `packs/models/unconsumed.yaml` gained model entries, and the catalog gained a `jmx` framework (`org/springframework/jmx/`, `javax/management/`) plus `self_contained`. `IsSelfContained` is not called from `internal/sweep`. The `jmx` prefixes do not move a `javax/management` call off the JDK list: `frameworkOf` returns "" when `jdkPackage` matches, and `javax/management` is in the package file.

## Round 7's three calls

All three are fixed, on the plain round-7 jar and beside `stubs.jar`. Measured.

- `Script.eval` line 11 is an open `jdk_member` `netscape/javascript/JSObject.eval(String)`. `Script.call` line 15 is an open `jdk_member` `JSObject.call(String, Object[])`. On the plain jar `netscape/javascript/JSObject` is also in `missing_classes`. Beside the stub it is not missing, it is not kept, and the two calls stay `jdk_members`.
- `Sound.run` line 18 is an open `jdk_member` `com/sun/media/sound/JARSoundbankReader.<init>` and an open `jdk_member` `JARSoundbankReader.getSoundbank(URL)`, both plain and beside the stub. The class is not kept.
- `Img.<init>` line 9 is an open `jdk_member` `com/sun/imageio/plugins/common/I18NImpl.<init>`. `Img.go` line 11 is an open `jdk_member` `I18NImpl.getString(String, String, String)`. Both plain and beside the stub. The class is not kept.

`Apple.app` line 11, `com/apple/eawt/Application.getApplication()`, is now an open `jdk_member` in both reports. Round 7 left it unreported and judged that the method does not choose code. Judgement: over-reporting of a field read. A limit, in the safe direction.

## The two mis-filings

`com.sun.org.apache.jago.Helper` is on the class path (`revlib.jar`). Measured. It is the only `kept_library_classes` entry, plain and beside the stubs. `Helper.go` line 12 is a static primitive `java/lang/Class.forName` with value `java.lang.String`, and an open `jdk_member` `Class.forName` at that line. `java -cp <lib-classes> com.sun.org.apache.jago.Helper` printed `java.lang.String` and exited 0. The application call is not filed as a JDK member of `Helper`. Judgement: the on-path class is swept. Fixed.

`Bind.newInstance` line 1 calls `javax.xml.bind.JAXBContext.newInstance(String)`. Measured. Beside the stub it is an open `jakarta-ee` seam member, and the stub is not kept. On the plain jar, where the class is on no class path, it is an open `jdk_member`. `javax/xml/bind` is not in `packs/jdk-packages.txt`. `isJDK` still matches `javax/xml/` (`jdkJavax` contains `xml`, `internal/sweep/sweep.go` line 1067). Judgement: the call is reported. On the path the catalog wins. Off the path the prefix guess files it as the JDK. The class is not in the JDK image, so the off-path call cannot run. The same limit round 6 and round 7 accepted for a call that stays on a list.

## The package list

Regenerated on JDK 21 with [docs/reviews/T4-round8/src/tools/Packages.java](docs/reviews/T4-round8/src/tools/Packages.java), which reads `ModuleLayer.boot()`, `ModuleFinder.ofSystem()`, and `jrt:/`. Measured.

| Source | Packages |
|---|---|
| `packs/jdk-packages.txt` | 888 |
| `ModuleFinder.ofSystem()` | 888, the same set |
| `ModuleLayer.boot()` | 771 |
| `jrt:/` packages that contain a class | 861 |

Every class-bearing `jrt` package is in the file (`jrt − file` is empty). The file has 117 packages the default boot layer does not resolve, and 27 packages that contain no class file (icons, cursors, charsets, ICU data, and other resources). The unresolved system modules on the default launcher are `java.se` (0 packages), `jdk.hotspot.agent` (94), `jdk.jcmd` (8), `jdk.internal.vm.compiler` (0), `jdk.internal.vm.compiler.management` (0), `jdk.internal.vm.ci` (14), and `jdk.incubator.vector` (1). Round 7 said a boot-layer-only set would be an acceptable limit. The file is every system module, which is wider. That width is a limit, measured below, and it is not a criterion-1 failure while the application site stays a `jdk_member`.

`netscape/javascript`, `com/apple/eawt`, `com/sun/media/sound`, and `com/sun/imageio/plugins/common` are in the file. `javax/xml/bind` and `com/sun/org/apache/jago` are not.

## Names on no class path

`jdkPackage` (`internal/sweep/sweep.go` line 917) is an exact lookup of the class's package in that set. `isJDKClass` (line 895) uses it first, then returns false for a class that is on the class path, and only then falls back to `isJDK` (line 1069). `frameworkOf` (line 873) returns "" for a `jdkPackage` name before it asks the catalog, and for a name on no class path it returns "" when `isJDK` matches. `closeKept` records a missing class only when `isJDK` is false (line 848), not when `jdkPackage` is false.

The round-8 jar calls three classes that were on the compile class path and are absent from the jar. Measured.

- `Missing.plain` line 17, `com.example.absent.Ghost.enter`. The name is in `missing_classes` and in no list. The package is not a JDK package and matches no prefix.
- `Missing.sun` line 13, `com.sun.notarealpackage.Ghost.enter`. An open `jdk_member`. Not in `missing_classes`. The package is not in the 888. `isJDK` matches `com/sun/`.
- `Missing.bind` line 21, `javax.xml.bind.NotReal.enter`. An open `jdk_member`. Not in `missing_classes`. `isJDK` matches `javax/xml/`.

Judgement: a call into a class that exists nowhere cannot run. The one that matches no prefix is reported as missing. The two that match the old prefixes are reported on the JDK list and left out of `missing_classes`. An entry point cannot escape through either path. A real JDK class cannot take the guess: every package that contains a class is in the file. The guess applies to fictional names, and to classpath-absent names under the old prefixes (`javax.xml.bind.JAXBContext` on the plain round-7 jar is the same case).

`missing_classes` still uses `isJDK`, so a real JDK class outside those prefixes is listed missing on the plain jar while its call is an open `jdk_member`. Measured: `netscape/javascript/JSObject` and `com/apple/eawt/Application` on the plain round-7 jar. The JVM runs the JDK type. The call is reported. A limit of the missing-class test, not a hole in the three lists.

## Earlier rounds

Swept again with the binary from `ba2c791`. Rounds 3, 4, 5, and 6 are byte-identical to the reports [T4-review-round7.md](docs/reviews/T4-review-round7.md) published. The round-7 jar was first swept in this review; the same bytes came out of the binary built before the `jmx` catalog entry and out of the `ba2c791` binary.

| Jar | SHA-256 | Against round 7 |
|---|---|---|
| Round 1 | `8df32956b121081b5085c51c2bc40b31855bbaa612752fe59d159b1b621d8c91` | one seam type moved |
| Round 2 | `80a5f310862df65c208b1c2c0b887d2755a26e7c0bb60849af5fa0f8ce5b797e` | one seam type moved |
| Round 3 | `efdcd5c929f1bab4de32879cba0f28acdee604aae48a231b5254f5556dd6c8bf` | same bytes |
| Round 4 | `273f2adc76207697110a476dd883563d4a2c904989479ad6b3d4d341092e50e6` | same bytes |
| Round 5 | `b7f8fef5fa02b151013c8c3283975e121824685eff1be80443505ae7762bce60` | same bytes |
| Round 5 beside the charset stub | `faad8d461a1560252eba44071661b600c67a2f15975161d9b444885c311bd18f` | same bytes |
| Round 6 | `38880a2315e62828c24f6686f58b51c4997b1a3f176fb0c2a1152ea53e354517` | same bytes |
| Round 6 beside the stubs | `7e06a40add9086ddfc0e8a61811ebf9965d45d846c10ee2b0eceb6c85e731955` | same bytes |
| Round 7 | `515ca1618b3f949d1bbed94d1984ee219b924ec9ad2cd9dd1216b7bd1c9e76c6` | this round's report |
| Round 7 beside the stubs | `4932ff3fdf9f36f0ec0233b83b054c16cb1441aff04127a69eb45d553918ab7c` | this round's report |

Rounds 3, 5, and 6 matching round 7's bytes means every site round 7 named in those reports is still there, including the round-6 (A) and (B) rows, the round-3 static sites, and the round-5 `Charset.forName` beside the stub. `ServiceInLib` and `ServiceCondition` do not occur in the round-2 report. Judgement: the J7 limit on `META-INF/services` in a dependency jar, unchanged.

Round 1. Measured. `app_classes` 33, `kept_library_classes` 3 (`FactoryOnly`, `Helper`, `LibCondition`), primitives 45 open and 5 static, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified (`rev/seed/OrderRank` via `Ordered`), `open_sites` 58, `jdk_members` 31 open and 6 pack. Seam types are 20 open and 1 pack. The one difference from round 7 is `org/springframework/context/annotation/Conditional`, which moved from open to pack. `packs/models/spring-core.yaml` now has `Conditional: {all_members: true}`. The type is still in the seam. `LibCondition` is a definition-phase participant via `SpringBootCondition`.

`modelcheck.go` injects its own partial model. Measured, its stdout: `StringUtils.trimWhitespace` open at `FrameworkUses` line 20, `ClassUtils.forName` open at line 24, `Assert.notNull(Object, String)` pack `review`, `Assert.notNull(Object, Supplier)` open, `Assert.isTrue` open.

Round 2. Measured. The same counts as round 7 except seam types are 11 open and 1 pack, the same `Conditional` move. Primitives 78 open and 31 static, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100. `modelcheck.go`: `ReflectionUtils.findField(Class, String)` open at `FrameworkCalls` line 36, the three-argument `findField` pack, `findMethod(Class, String)` pack, `findMethod(Class, String, Class[])` open at line 28, `SelectorTarget.use` line 8 `Assert.notNull` open.

Round 4. Measured. Primitives 43 open, `jdk_members` 58 open and 2 pack, `open_sites` 43, no seam, no participants. The `jmx` prefix did not take these calls. Still open `jdk_members`, and still primitives: `MBeanServerFactory.createMBeanServer` (`Surface` line 44), `MBeanServer.getMBeanCount` (line 36), `MBeanServer.queryNames` (line 40), `PrivateMLet.<init>`, `MLet.loadClass`, plus `newNSInstance`, `RowSetProvider.newFactory`, `createXMLReader`, `setLookAndFeel`, `DataFlavor.<init>`, `AbstractResourceBundleProvider`, `SealedObject.getObject`, `SignedObject.getObject`, and `SymbolLookup.libraryLookup`.

Round 7 nested dynamics are unchanged. Measured on this round's report, plain and beside the stubs: `threeDeep`, `threeDeepBoot`, `cycle`, `cycleLdc`, `ldcThree`, `ldcBoot`, and `threeDeepDefine` record `Class.forName` or `defineClass`. `threeDeepSeam` records an open seam member `StringUtils.trimWhitespace`, and `StringUtils` is in `missing_classes`. `bootIsForName` line 8 is the primitive `invokedynamic java/lang/Class.forName` and is not also a `jdk_member`. `threeDeepDefine` records `constant-dynamic D1` and the `defineClass` it wraps; `D2` and `D3` have no rows of their own. `Both.go` line 11 is an open seam member `BothFace.getContextClassLoader`. `OnlyFw.go` line 11 is an open seam member `FwDecl.getContextClassLoader`. Participants `Both` and `OnlyFw` are unclassified. Judgement: the same limits round 7 recorded. None of these sites is absent from the lists.

## PetClinic

Measured. SHA-256 `8c4608917b6134c52473cc763b128c60e082d3c488396c1b7541d535e11de80c`. Summary: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam members 44 open and 1 pack (45), `open_sites` 121, `jdk_members` 10 open and 30 pack, `missing_classes` empty. Seven participants: `PetClinicRuntimeHints` definition-phase, `OwnerRepository`, `PetTypeRepository`, `VetRepository` data-repository, `PetTypeFormatter`, `PetValidator`, `WebConfiguration` runtime-extension. Framework split is unchanged: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3.

Seam types are 49 open and 35 pack (84). Round 7 had 68 open and 16 pack. Nineteen types moved from open to pack and no type left the list: `jakarta.persistence.Entity`, `Table`, `Id`, `Column`, `GeneratedValue`, `GenerationType`, `MappedSuperclass`, `ManyToOne`, `OneToMany`, `ManyToMany`, `JoinColumn`, `JoinTable`, `OrderBy`, `CascadeType`, `FetchType`, `SpringBootApplication`, `Component`, `Bean`, and `Configuration`. Those names are in `packs/models/unconsumed.yaml` and `packs/models/spring-core.yaml`. Judgement: a modelled type discharged by the pack. The seam list still contains them.

The pack seam member is still `BindingResult.hasErrors()` at `OwnerController` lines 79 and 156, `PetController` lines 120 and 163, and `VisitController` line 104. `CrudRepository.save(Object)` is an open `spring-data` member at `OwnerController` lines 84 and 168 and `VisitController` line 109. `JpaRepository.saveAndFlush(Object)` is an open `spring-data` member at `PetController` lines 126 and 199.

`jdeps -verbose:class -cp target/classes --ignore-missing-deps target/classes`, from the PetClinic tree. Measured. 322 class edges, 125 destinations, 121 of them outside `org.springframework.samples.petclinic`. Those 121 are exactly the 81 names in [docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt) plus the 40 names in [petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt). All 81 framework names are in the seam. None of the 40 JDK names are. The seam's three extra names are `jakarta.persistence.CascadeType`, `FetchType`, and `GenerationType`, now pack. Judgement: J8, the same reading as rounds 4 through 7.

## Byte-identical output

Measured on the `ba2c791` binary. Rounds 1, 2, 4, 7, 7-with-stubs, 8, and PetClinic were each swept from the repo, from the scratch directory, and from `/tmp`. The three files match. The hashes are the ones in the table above, and PetClinic's. Adding `extra-a.jar` then `extra-b.jar` to the round-6 jar, and the reverse, match each other (`f7cde025332f0e8481f6164f71d67442e27bf0d78fde900834aef685e4dd6ad4`). Zeroing `summary.dependency_jars` in both, that body equals the plain round-6 report. Rounds 3, 5, and 6 were swept once and match the round-7 bytes, which round 7 measured from three directories. `sweep.go` is the same blob.

## The search

The round-8 jar has `Surface`, a set of direct JDK calls that choose an implementation, and `Wide`, two `ldc2_w` dynamic constants of descriptor `J` plus one `ldc_w` of the same bootstrap. `javap -v -c` of `rev.r8.Wide`:

- `wideBoot` line 1: `ldc2_w #24 // Dynamic #0:wideBoot:J`. Bootstrap 0 is `Class.forName`. Its argument is `MethodHandles.Lookup.defineClass`.
- `wideArg` line 2: `ldc2_w #27 // Dynamic #1:wideArg:J`. Bootstrap 1 is `ConstantBootstraps.nullConstant`. Its argument is `Class.forName`.
- `narrow` line 3: `ldc_w #31 // Dynamic #0:narrow:Ljava/lang/Object;`, the same bootstrap as `wideBoot`.

Measured. The strings `wideBoot` and `wideArg` occur zero times in the round-8 report. `narrow` is reported: primitive `constant-dynamic narrow`, `Class.forName (inside a dynamic constant)`, and `defineClass (inside a dynamic constant)`, plus open `jdk_members` `Class.forName` and `Lookup.defineClass` at `Wide.narrow` line 3. The four open primitives are those three and `MethodHandles.privateLookupIn` at `Surface.hidden` line 95. `open_sites` is 4. The 23 open `jdk_members` are not in that count.

The other `Surface` calls are open `jdk_members`: `HttpServer.create`, `ObjectStreamClass.lookup`, `StackWalker.getInstance`, `Thread.currentThread` (pack) and `getContextClassLoader`, `InetSocketAddress.<init>`, `SelectorProvider.provider`, `Charset.forName`, `KeyStore.getInstance`, `DriverManager.getDrivers`, `LogManager.getLogManager`, `Preferences.systemRoot`, `Cipher.getInstance`, `ImageIO.getImageReadersByFormatName`, `SSLContext.getInstance`, `TrustManagerFactory.getInstance`, `RowSetProvider.newFactory`, `DocumentBuilderFactory.newInstance`, `FlightRecorder.isInitialized`. None of these names is absent.

The classfile walker emits a ref for `ldc` and `ldc_w` (opcodes `0x12` and `0x13`) when the constant is a `Dynamic`. Opcode `0x14`, `ldc2_w`, only pushes a wide stack value (`internal/classfile/code.go` line 246) and emits no ref, so `sweepRef` never runs. A nested condy of descriptor `J` that is a bootstrap argument of an `ldc` or an `invokedynamic` is already walked; round 7's `ldcBoot` is that case, and it is still reported. The hole is the `ldc2_w` instruction itself. These class files are parsed, the same standard as round 7's crafted condys. A condy of type `J` verifies as a long, and the bootstrap runs the first time the instruction executes. Judgement: `Wide.wideBoot` and `Wide.wideArg` are dynamic calls in none of the three lists. That is a criterion-1 defect. A double condy would take the same instruction. I seeded the long.

## A classpath class in an unresolved system package

`jdk/incubator/vector` is in the 888 and in `jrt`, and the module is not in the default boot layer. `jdk.incubator.vector.JagoProbe` is a classpath class, not a JDK class. `JagoProbe.enter` calls `Class.forName`. Measured. `java -cp <probe-classes> jdk.incubator.vector.JagoProbe` printed `java.lang.String` and exited 0. The same command with `--add-modules jdk.incubator.vector` failed `ClassNotFoundException: jdk.incubator.vector.JagoProbe` and exited 1, because the module then owns the package.

The sweep of a boot jar whose `CallProbe.go` calls `JagoProbe.enter`, with `JagoProbe` in `BOOT-INF/lib`: `kept_library_classes` empty, `missing_classes` empty, no primitive, `open_sites` 0. One open `jdk_member` `jdk/incubator/vector/JagoProbe.enter(String)` at `CallProbe.go` line 14, and a pack `Object.<init>` at `CallProbe.<init>` line 12. The `Class.forName` in the body is not a row. Judgement: the package set is every system module, so a classpath class in a package the boot layer does not resolve is filed as the JDK and its body is not swept, while the JVM loads that class and runs the `forName`. Round 7 classed a lost body as a limit when the application site stays a `jdk_member`. I do not fail criterion 1 on it. The change that would close the limit is to use the boot layer's package set. Round 7 would have accepted that narrower set as a limit of its own (`--limit-modules` was out of scope). It is not the change this review requires.

## Verdict

### 1. Three lists — PARTLY MET

The three lists are present. Round 7's three calls are open `jdk_members` with and without the stub jar. The on-path `com.sun.org.apache.jago.Helper` is kept and its `Class.forName` is reported. On-path `JAXBContext.newInstance` is an open `jakarta-ee` seam member. Rounds 3 through 6 match round 7's bytes. Round 4's `javax.management` calls stay `jdk_members` and primitives. PetClinic's `save`, `saveAndFlush`, and `hasErrors` are the same seam members.

Two calls are in none of the lists.

- `Wide.wideBoot` line 1, `ldc2_w` of dynamic constant `wideBoot:J`. Bootstrap `Class.forName`, argument `Lookup.defineClass`.
- `Wide.wideArg` line 2, `ldc2_w` of dynamic constant `wideArg:J`. Bootstrap `ConstantBootstraps.nullConstant`, argument `Class.forName`.

`Wide.narrow` line 3 loads the `wideBoot` bootstrap with `ldc_w` and is reported. The change that would satisfy this criterion: when the constant at an `ldc2_w` is a `Dynamic`, emit the same ref `ldc` and `ldc_w` emit, and walk its bootstrap handle and arguments. A plain long or double has no call.

T4 cannot be marked achieved.

### 2. Default-deny — MET

Measured. Unmodelled framework calls stay open: `StringUtils.trimWhitespace` (including inside a condy), `ClassUtils.forName`, `Assert.notNull(Object, Supplier)`, `Assert.isTrue`, the two-argument `findField`, the three-argument `findMethod`, and on-path `JAXBContext.newInstance`. A modelled type or member is pack (`Conditional`, the nineteen PetClinic annotations, `Assert.notNull(Object, String)` in the modelcheck run, `BindingResult.hasErrors`). Judgement: pack status on a type that now has a model entry is the pack discharging it. A call reported on the JDK list because `isJDK` still matches a name on no class path (`javax.xml.bind.JAXBContext` on the plain jar, `javax.xml.bind.NotReal`, `com.sun.notarealpackage.Ghost`) is the limit round 6 and round 7 accepted. I do not fail criterion 2 on it.

### 3. Byte-identical output — MET

Measured. The hashes above, three working directories for the jars this round's catalog can move and for rounds 4, 7, and 8, and the extra-jar order check. Parsed equality of the extra-jar report and the plain round-6 report once `dependency_jars` is zeroed.

### 4. PetClinic seam — MET

Measured. All 81 stored framework names are in the seam. None of the 40 JDK names are. The three annotation enums are the extras. `save`, `saveAndFlush`, and `hasErrors` are at the lines above. Nineteen seam types moved from open to pack and stayed in the list.

### 5. Seeded jar — MET

Measured. The round-1 report still has the reflective load, `LibCondition` as a definition-phase participant, and the unmodelled framework calls open in the modelcheck run. The round-2 condition and reflection seeds match the published modelcheck lines.

### 6. Status of each site — MET

Measured. No status outside `static`, `pack`, and `open` in rounds 1 through 8 or PetClinic. `summary.open_sites` still counts open primitives and open seam-member sites and ignores open `jdk_members`. Round 8 has `open_sites` 4 and 23 open `jdk_members`. A limit, the same one earlier rounds recorded.

## Limits

These are residue. They are not the reason criterion 1 is partly met. The reason is `Wide.wideBoot` and `Wide.wideArg`.

- `summary.open_sites` ignores open `jdk_members`.
- `ConstantBootstraps.nullConstant` and other known-bootstrap handles are both primitives and `jdk_members`. `Application.getApplication` is now an open `jdk_member`; the method does not choose code.
- `Dyn.bootIsForName` is only the primitive `invokedynamic java/lang/Class.forName`, not also a `jdk_member`. An `ldc` of a three-deep condy records the outer condy and the innermost primitive, not the middle rows.
- An inherited member whose declarer is a later JDK type than the first JDK supertype is attributed to the first. Round 7 measured `ThreadIter.onUnrelatedSuper` as `Thread.forEachRemaining`. The round-6 jar's bytes are unchanged, so that row is unchanged.
- `isJDK` remains for names on no class path. A missing name under those prefixes (`com.sun.notarealpackage.Ghost`, `javax.xml.bind.NotReal`, plain-jar `JAXBContext`) is an open `jdk_member` and is omitted from `missing_classes`. It cannot run. A missing name under no prefix (`com.example.absent.Ghost`) is `missing_classes` and is in no list.
- `missing_classes` still uses `isJDK`, so a real JDK class outside those prefixes (`netscape.javascript.JSObject`, `com.apple.eawt.Application`) is listed missing on the plain jar while the call is an open `jdk_member` and the JVM runs the JDK type.
- The package set is every system module (888), not only the default boot layer (771). 117 packages are not in the boot layer. 27 contain no class file. A classpath class in an unresolved system package is filed as the JDK and its body is not swept: `jdk.incubator.vector.JagoProbe` runs from the class path and its `Class.forName` executes, the sweep does not keep the class, and the application call is an open `jdk_member`.
- Service providers in a dependency jar (`ServiceInLib`, `ServiceCondition`) remain the J7 limit.
- The sweep does not find code that arrives as data. Not re-seeded this round.
