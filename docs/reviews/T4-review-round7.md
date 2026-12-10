# T4 review, round 7

Independent review of the decision-point sweep after commit `29e9fb0` ("Attribute inherited members to the type that declares them; follow nested dynamic constants") and the J7 paragraph "After round 6". `29e9fb0` is an ancestor of master. Checked at the commit of this review: `internal/sweep/sweep.go` on master is still blob `4055c072`, `packs/catalog.yaml` is `3d717c02`, `packs/packs.go` is `e7e18072`, and `packs/models/jdk-util.yaml` is `4557a833`. The reviewer did not change product code.

The binary was built with `GOWORK=off go build -o <scratch>/jago ./cmd/jago` at 12:46 from a copy of that tree. `packs/models/spring-jdbc.yaml` and `packs/models/spring-tx.yaml` were rewritten in the working tree at 12:58, after the binary, and are not what this run embedded. JDK 21 is Temurin 21.0.13.1 at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. Seeds for this round are [docs/reviews/T4-round7](docs/reviews/T4-round7). Scratch was `$(scratch-root)/jago-review-t4r7-*` and was removed after the run. PetClinic was not modified: commit `1a87d298`, `git status` clean after the sweeps, jar `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

"Measured" below is a sweep report, `javap`, `jmod list`, `java --describe-module`, a boot-layer check, a hash, or a search of a report. "Judgement" is a reading of the six acceptance lines, principles section 6, and J7.

## (A) and (B) from round 6

Both are fixed.

(A) is fixed on the round-6 jar beside its `stubs.jar`. Measured. `kept_library_classes` is the same seven names in both reports (`LibCtx`, `LibFw`, `LibFwThread`, `LibLoader`, `LibThread`, `LibVal`, `LibValAbs`). Zeroing `summary.dependency_jars` (4 against 3), the two reports are the same bytes. These stay open `jdk_members` beside the stubs, at the same lines round 6 named:

- `Hide.dom` line 37, `org/w3c/dom/bootstrap/DOMImplementationRegistry.newInstance()`.
- `Hide.readerNoArg` line 41, `org/xml/sax/helpers/XMLReaderFactory.createXMLReader()`.
- `Hide.http` line 53, `com/sun/net/httpserver/HttpServer.create()`.
- `Hide.flight` line 49, `jdk/jfr/FlightRecorder.isInitialized()`. Round 6 classed this disappearance as a limit. It now stays.
- `Hide.charset` line 21, `Charset.forName`. `Hide.cipher` line 25, `Cipher.getInstance`, stays a `jdk_member` (round 6 saw it move to an open `jakarta-ee` seam member). `Hide.factoryNoArg` line 29 and `Hide.factoryNamed` line 33, `DocumentBuilderFactory.newInstance`. `Hide.naming` line 57, `InitialContext.<init>`. `Craft.unsafe`, `Unsafe.getUnsafe`, stays both a primitive and a `jdk_member`. `Hide.readerNamed` line 45, `createXMLReader(String)`, stays both.

(B) is fixed. Measured. `Handles.indyNested` line 14 is on the primitives list three times: `constant-dynamic hiddenForName (bootstrap argument)`, `java/lang/Class.forName (method reference)`, and `java/lang/invoke/ConstantBootstraps.nullConstant (method reference)`. The same line is an open `jdk_member` `Class.forName` and an open `jdk_member` `ConstantBootstraps.nullConstant`. `ldc` now walks the handles inside a constant dynamic, which round 6 left as a limit: `ldcCondy` line 11 and `ldcCondyBoot` line 12 both have `Class.forName (inside a dynamic constant)`, and `ldcCondyBoot`'s `forName` is on the `jdk_member` sites.

## Earlier rounds

Round 1. Measured. The report is byte-identical to round 6 (`d49153775f1c`). `app_classes` 33, `kept_library_classes` 3 (`FactoryOnly`, `Helper`, `LibCondition`), primitives 45 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 58. The five static primitives are the ones round 6 named, with the same values. `LibCondition` is a definition-phase participant via `SpringBootCondition`.

`modelcheck.go` injects its own partial model and runs the sweep. It is a separate run from the plain report. Measured, its stdout: `StringUtils.trimWhitespace` open at `FrameworkUses` line 20, `ClassUtils.forName` open at line 24, `Assert.notNull(Object, String)` pack `review`, `Assert.notNull(Object, Supplier)` open, `Assert.isTrue` open.

Round 2. Measured. Byte-identical to round 6 (`c1f232ddf499`). Counts are the published ones: `app_classes` 27, `kept_library_classes` 14, primitives 78 open and 31 static, seam types 12 open, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100. `modelcheck.go`: `ReflectionUtils.findField(Class, String)` open at `FrameworkCalls` line 36, the three-argument `findField` pack, `findMethod(Class, String)` pack, `findMethod(Class, String, Class[])` open at line 28, `SelectorTarget.use` line 8 `Assert.notNull` open. `ServiceInLib` and `ServiceCondition` do not occur. Judgement: the J7 limit on `META-INF/services` in a dependency jar, unchanged.

Round 3. Measured. SHA-256 prefix `efdcd5c929f1` (round 6 published `3bca300288b9`). `app_classes` 18, `kept_library_classes` 5, primitives 67 open and 5 static, seam types 3 open, seam members 2 open, one participant, `open_sites` 71. The five static sites are the ones round 6 named (`ServiceLoader.load` and `loadInstalled` value `rev/r3/Marker`, `Class.forName` value `java.lang.String`, `getBundle` value `rev.r3.Messages` for `(String)` and `(String, Locale)`). Still present: `loadClass`, `createMBean`, `instantiate`, `newBundle`, `DocumentBuilderFactory`, `XMLInputFactory`, `TransformerFactory`, `libraryLookup`, `defaultReadObject`, `readFields`, `getNestHost`, `getPermittedSubclasses`, `getEnclosingMethod`, `arrayType`, `Charset.forName`, `DriverManager`, `setProperty`, `ToolProvider`, `ObjectInputFilter`, `setURLStreamHandlerFactory`, `MessageDigest`, `Cipher.getInstance`, `getContextClassLoader`. Judgement: the hash moved because `jdk_members` moved (this report has 106 open and 6 pack). The primitive list, the seam, and `open_sites` match the counts round 6 published, and every named site is present. I do not have round 6's member list to name which `jdk_members` rows changed.

Round 4. Measured. Byte-identical to round 6 (`273f2adc7620`). Primitives 43 open, `jdk_members` 58 open and 2 pack, `open_sites` 43, no seam, no participants. The seven entry points are in the primitive list: `newNSInstance`, `RowSetProvider`, `createXMLReader`, `setLookAndFeel`, `DataFlavor`, `AbstractResourceBundleProvider`, `SealedObject`, `SignedObject`.

Round 5. Measured. SHA-256 `b7f8fef5fa02`, and beside the charset stub `faad8d461a15` (round 6 published `f62217e7f8a8` and `c5abf3019b27`). Primitives 20 open, `jdk_members` 33 open and 6 pack, `open_sites` 20. The pack members are `Boolean.valueOf`, `Object.<init>`, `System.out`, `Thread.<init>`, `Thread.currentThread`, `Objects.requireNonNull`. `getContextClassLoader`, `loadClass`, `forName`, `Charset`, and `BuiltinClassLoader` are in both the plain report and the report beside the stub. `kept_library_classes` is empty in both. Judgement: the charset stub still does not hide `Charset.forName`. The hash moved with the JDK models and the attribution walk. The entry points round 5 required are present.

## PetClinic

Measured. Summary: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam types 68 open and 16 pack (84), seam members 44 open and 1 pack (45), `open_sites` 121, seven participants (`PetClinicRuntimeHints` definition-phase, `OwnerRepository`, `PetTypeRepository`, `VetRepository` data-repository, `PetTypeFormatter`, `PetValidator`, `WebConfiguration` runtime-extension). Framework split is the round-6 split: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3. `missing_classes` empty. SHA-256 `6d3ccbfc22ab` (round 6 published `3a6ec8e4a045`).

The pack seam member is still `BindingResult.hasErrors()` at the five sites round 6 named (`OwnerController` lines 79 and 156, `PetController` lines 120 and 163, `VisitController` line 104).

`OwnerRepository.save` is now a seam member. Measured. `CrudRepository.save(Object)` is an open `spring-data` member at `OwnerController.processCreationForm` line 84, `OwnerController.processUpdateOwnerForm` line 168, and `VisitController.processNewVisitForm` line 109. `JpaRepository.saveAndFlush(Object)` is an open `spring-data` member at `PetController.processCreationForm` line 126 and `PetController.updatePetDetails` line 199. `Object.save` and `Object.saveAndFlush` do not occur. Round 6 had 43 seam members and `open_sites` 116. Two members covering those five sites bring the count to 45, and 116 plus the five sites is 121.

jdeps, from `target/classes`. Measured. 322 class edges (the `classes -> java.base` summary line excluded), 125 destinations, 121 of them outside `org.springframework.samples.petclinic`. Those 121 are exactly the 81 names in [docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt) plus the 40 names in [petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt). All 81 framework names are in the seam. None of the 40 JDK names are. The seam's three extra names are `jakarta.persistence.CascadeType`, `FetchType`, and `GenerationType`. Judgement: J8, the same reading as rounds 4, 5, and 6.

## Byte-identical output

Measured. Each of the nine jars was swept from the scratch source tree, from `/tmp`, and from the scratch work directory. The three files match. SHA-256 prefixes: round 1 `d49153775f1c`, round 2 `c1f232ddf499`, round 3 `efdcd5c929f1`, round 4 `273f2adc7620`, round 5 `b7f8fef5fa02`, round 5 with the stub `faad8d461a15`, round 6 `38880a2315e6`, round 6 with the stubs `7e06a40add90`, PetClinic `6d3ccbfc22ab`. Adding `extra-a.jar` then `extra-b.jar` to the round-6 jar, and the reverse, match each other (`f7cde025332f`). Zeroing `summary.dependency_jars`, that body equals the plain round-6 report.

## What the package list misses

`jdkPackage` (`internal/sweep/sweep.go`, the function at line 907) is a handwritten prefix list: `java/`, `jdk/`, `sun/`, `org/w3c/dom/`, `org/xml/sax/`, `org/ietf/jgss/`, a list of `com/sun/...` prefixes, and the `javax` prefixes in `jdkJavax` (line 1073). `isJDK` (line 1075) is wider: every `com/sun/`, `org/w3c/`, `org/xml/`, and `org/ietf/` name. `closeKept` does not keep a class whose name `jdkPackage` accepts. `frameworkOf` returns "" for a `jdkPackage` name before it asks the catalog, so a `javax/` name on that list is a `jdk_member` even when the catalog's `jakarta-ee` rule would have taken it.

Measured, `jmod list` of every JDK 21 module: 28176 classes, 861 packages, 32 packages that `jdkPackage` does not cover.

| Module | Packages |
|---|---|
| `java.base` | `apple/security` |
| `java.desktop` | `apple/laf`, `com/apple/eawt`, `com/apple/eawt/event`, `com/apple/eio`, `com/apple/laf`, `com/apple/laf/resources`, `com/sun/accessibility/internal/resources`, `com/sun/imageio/plugins/{bmp,common,gif,jpeg,png,tiff,wbmp}`, `com/sun/imageio/{spi,stream}`, `com/sun/media/sound`, `com/sun/swing/internal/plaf/{basic,metal,synth}/resources` |
| `java.xml` | `com/sun/java_cup/internal/runtime`, `com/sun/xml/internal/stream` and `dtd`, `dtd/nonvalidating`, `events`, `util`, `writers` |
| `java.xml.crypto` | `com/sun/org/slf4j/internal`, `org/jcp/xml/dsig/internal`, `org/jcp/xml/dsig/internal/dom` |
| `jdk.jsobject` | `netscape/javascript` |

`java --describe-module` puts the `com.sun`, `com.apple`, `apple`, and `org.jcp` packages in `contains` (concealed). `jdk.jsobject` exports `netscape.javascript`. A boot-layer check (`ModuleLayer.boot().findModule`) on the default `java` launcher resolves `java.base`, `java.desktop`, `java.xml`, `java.xml.crypto`, `java.scripting`, `java.naming`, `jdk.jsobject`, `jdk.httpserver`, and `jdk.jfr`.

The round-7 jar calls four of these, and `emit.go` also emits `Bind.newInstance` (`javax.xml.bind.JAXBContext.newInstance(String)`) plus a stub jar. The stub jar contains `Application`, `I18NImpl`, `JARSoundbankReader`, `JSObject`, and `JAXBContext`.

`Script.eval` line 11 calls `netscape.javascript.JSObject.eval(String)`, and `Script.call` line 15 calls `JSObject.call(String, Object...)`. Measured. Neither name occurs in the primitives, the `jdk_members`, or the seam, on the plain jar or beside the stubs. Without the stub, `netscape/javascript/JSObject` is in `missing_classes`. With the stub, that class is kept. `javap -public` of the JDK class: both methods are public abstract and take the script string. Judgement: this is a script engine, principles section 6 item 1. The package is exported by a module the default boot layer resolves, so the JVM runs the JDK type. The application site is in no list. A stub is not required to hide it.

`Sound.run` line 18 calls `com.sun.media.sound.JARSoundbankReader.getSoundbank(URL)`. Measured. On the plain jar it is an open `jdk_member`, because `isJDK` matches `com/sun/` and the class is not on the path. Beside the stub the class is kept and the `getSoundbank` row is gone. The same line remains only as a pack `Object.<init>`, which is the `new` on that line: the stub class has no constructor for the walk to find. `javap -c` of the JDK method: `URLClassLoader.newInstance`, `getResourceAsStream("META-INF/services/javax.sound.midi.Soundbank")`, `Class.forName(name, false, loader)`, `Class.newInstance`. Judgement: class loading by name and service lookup, section 6 item 1. The same hole as round 6's (A), in a package the new list still misses. The package is concealed in `java.desktop`, which is resolved, so a jar class of that name is not what the JVM runs.

`Img.go` line 11 calls `com.sun.imageio.plugins.common.I18NImpl.getString(String, String, String)`, and `Img.<init>` line 9 calls `I18NImpl.<init>`. Measured. Both are open `jdk_members` on the plain jar (`isJDK` again). Beside the stub both rows are gone, and `Img.<init>` joins the pack `Object.<init>` sites. `javap -c` of `getString`: `Class.forName` on the first argument, then `getResourceAsStream`. Judgement: class loading by name, section 6 item 1, hidden by a jar of that name.

`Apple.app` line 11 calls `com.apple.eawt.Application.getApplication()`. Measured. The call is in no list, with or without the stub. `javap -c`: `checkSecurity`, `getstatic sApplication`, `areturn`. Judgement: it does not choose code. The same standard as round 6's `FlightRecorder.isInitialized`, which this round now reports. Completeness of `jdk_members` for a field read is a limit.

`UseHelper.run` line 10 calls `com.sun.org.apache.jago.Helper.go`. Measured. It is an open `jdk_member` in both reports, and `Helper` is not kept. `Helper.go` is `Class.forName("java.lang.String")`. That `forName` is not a row: the class was not kept, so its body was not swept. `jmod list` has no `com/sun/org/apache/jago`. Running `java -cp <lib-classes> com.sun.org.apache.jago.Helper` prints `java.lang.String` and exits 0. Judgement: the prefix `com/sun/org/apache/` claims a package the JDK does not own, and the JVM loads it from the class path. The application site is reported, which is the standard round 6 set for a class treated as the JDK. The body is lost. That is a limit of the prefix, and it is the other face of the same mechanism.

`Bind.newInstance` line 1 calls `javax.xml.bind.JAXBContext.newInstance(String)`. Measured. It is an open `jdk_member` in both reports. The stub is in the jar and is not kept, because the prefix `xml/` matches `javax/xml/bind`. `jmod list` finds no `javax/xml/bind`, `javax/xml/soap`, or `javax/xml/ws`, and no `javax/security/jacc`, `javax/security/enterprise`, or `javax/security/auth/message`. The prefixes `xml/` and `security/` match those names anyway. Judgement: the call is reported, on the JDK list, where the catalog would have said `jakarta-ee`. Round 6 classed a coarser list as a limit when the call stays reported. I do not fail criterion 2 on it. `com/sun/mail` is absent from the modules and is not under a listed `com/sun/` prefix, so the list does not take JavaMail. `com.sun.jna` is likewise outside the listed prefixes.

I did not seed the other 29 uncovered packages. Resource bundles, LAF resources, and `apple.security` keychain natives are JDK bodies behind a covered `java.*` or `javax.*` entry (`KeyStore`, `ScriptEngine` under `javax/script`, JAXP under `javax/xml`). Judgement: an unswept internal is not, by itself, a criterion-1 failure. The three calls above are.

## Nested dynamics

`emit.go` writes `rev/r7/Dyn`. Measured, plain report and the report beside the stubs, the primitive rows match.

- `threeDeep` line 1. An `invokedynamic` whose argument is three constant-dynamics deep, ending at `Class.forName`. The report has `constant-dynamic L1`, `L2`, and `L3` as bootstrap arguments, and `Class.forName (method reference)`. `Class.forName` is an open `jdk_member` at that line.
- `threeDeepBoot` line 2. The innermost bootstrap handle is `Class.forName`. The report has `constant-dynamic B1` and `B2`, and `Class.forName (method reference)`, and the `jdk_member` at that line.
- `threeDeepSeam` line 3. Two constant-dynamics, then `StringUtils.trimWhitespace`. The report has `constant-dynamic S1` and `S2`, and an open seam member `org/springframework/util/StringUtils.trimWhitespace` at that line. `StringUtils` is in `missing_classes`. The framework handle is still recorded.
- `threeDeepDefine` line 4. An `ldc` of a constant-dynamic three deep, ending at `MethodHandles.Lookup.defineClass(byte[])`. The report has `constant-dynamic D1`, `defineClass (inside a dynamic constant)`, and an open `jdk_member` `defineClass` at that line. `D2` and `D3` do not get their own `constant-dynamic` rows. The primitive they wrap does.
- `cycle` line 5. A constant-dynamic whose argument points back at itself, plus a `Class.forName` handle. The sweep returned. The report has `constant-dynamic C1` twice, `constant-dynamic C2`, and `Class.forName (method reference)`, and the `jdk_member` at that line.
- `cycleLdc` line 6 and `ldcThree` line 7. The same graph reached by `ldc`. Both have `Class.forName (inside a dynamic constant)` and the `jdk_member`.
- `bootIsForName` line 8. The `invokedynamic` bootstrap handle is `Class.forName`. The report has one primitive, `invokedynamic java/lang/Class.forName`. It is not also a `jdk_member`. The call is on the primitives list.
- `ldcBoot` line 9. An `ldc` whose bootstrap handle is `Class.forName` and whose argument is `defineClass`. Both are primitives `(inside a dynamic constant)` and both are open `jdk_members` at that line.

`ConstantBootstraps.nullConstant` is reported as a primitive and as a `jdk_member` at every one of these sites whose bootstrap is `nullConstant`. Judgement: over-reporting, which round 5 accepted as the safe direction. `bootIsForName` missing the extra `jdk_member` row is a limit. The dynamic call itself is on the primitives list. None of these sites is a criterion-1 hole.

## Attribution

`memberRef` walks the kept owner, then `supers`. A kept type that declares the name and descriptor stops the walk. An on-path type that is not a JDK class becomes the owner when it declares the member. Otherwise the owner is the first JDK supertype other than `Object`, then the first other non-kept type, then `Object`.

Measured on the round-6 jar. `fwThroughIface` line 173, `fwThroughLib` line 187, and `fwDirect` line 161 are open seam members `org/springframework/validation/Validator.supports`. `OnChain.onChain` line 39, `OnLib.onLib` line 28, `SubThread.onTwoKept` line 21, and `BothThread.getContextClassLoader` line 47 are open `jdk_members` `Thread.getContextClassLoader`. Round 6 recorded `OnChain` as `R6FwThread.getContextClassLoader`, a class that does not declare the method. `jdkDefaultIface` line 120, `jdkDefaultTwo` line 129, and `IterClass.jdkDefaultClass` line 135 are pack `jdk_members` `Iterator.forEachRemaining`. `Object.supports`, `Object.lookup`, and `Object.save` do not occur.

`ThreadIter.onUnrelatedSuper` line 155 is an open `jdk_member` `Thread.forEachRemaining`. `Thread` does not declare `forEachRemaining`; `Iterator` does. The superclass is visited first and becomes `firstJDK`, and the walk does not ask a later JDK interface whether it declares the member. The call is reported. The owner is coarser than the declarer. Judgement: a limit, the same class round 6 accepted, narrowed to the case where the declarer is a JDK type that is not the first one.

Measured on the round-7 jar, plain and beside the stubs. `Both.go` line 11 is an open seam member `org/springframework/r7/BothFace.getContextClassLoader`. `Both` extends `Thread` and implements `BothFace`, and `BothFace` declares the method. The on-path framework interface wins over `Thread`. `OnlyFw.go` line 11 is an open seam member `org/springframework/r7/FwDecl.getContextClassLoader`, the framework class that declares it.

## Verdict

### 1. Three lists — PARTLY MET

The three lists are present, and the fourth list reports the calls round 6 lost. (A) and (B) are fixed, including `FlightRecorder.isInitialized` and the handles inside an `ldc` of a constant dynamic. Inherited members are attributed to the on-path type that declares them, and PetClinic's `save` and `saveAndFlush` are seam members on Spring Data types. Rounds 1, 2, and 4 are byte-identical to round 6. The named sites of rounds 3 and 5 are present.

Three calls are in none of the lists.

- `Script.eval` and `Script.call`, `JSObject.eval` and `JSObject.call`. No stub is required. The package is exported by `jdk.jsobject`, which the default boot layer resolves.
- `Sound.run`, `JARSoundbankReader.getSoundbank(URL)`, when the stub jar is on the path. The JDK method loads service names with `Class.forName`.
- `Img.go`, `I18NImpl.getString`, when the stub jar is on the path. The JDK method is `Class.forName` of its first argument.

T4 cannot be marked achieved.

The class of gap is the handwritten package list. Another prefix (`netscape/javascript/`, `com/sun/media/sound/`, `com/sun/imageio/plugins/common/`) would hide these three and leave the other uncovered packages, and it would not stop `xml/` and `com/sun/org/apache/` from claiming packages the JDK does not own.

The change that would satisfy me is one structural change. Build the set of packages the host JDK's resolved boot-layer modules own, package by package, from `exports`, qualified `exports`, and `contains` (`java --describe-module`, or `ModuleLayer.boot()`). Use that set in `isJDKClass`, `closeKept`, and `frameworkOf`, in place of the prefix list. A class whose package is in the set is the JDK's even when a jar ships it, and the call is a `jdk_members` row. A package the boot layer does not own is not forced into the JDK, so the catalog classifies it and a library class in it stays kept. That records `Script.eval`, `Script.call`, `Sound.run` beside the stub, and `Img.go` beside the stub, and it stops filing `javax.xml.bind` and `com.sun.org.apache.jago` as the JDK.

A limit of that fix, which I would accept: the set is the host JDK's default boot layer, not an application's `--limit-modules`.

### 2. Default-deny for a framework reference — MET

Measured. Unmodelled seeded calls stay open (`trimWhitespace`, `ClassUtils.forName`, `Assert.notNull(Object, Supplier)`, `Assert.isTrue`, the two-argument `findField`, the three-argument `findMethod`). A modelled call whose dynamic argument is a constant stays pack (`Assert.notNull(Object, String)` in the modelcheck run). `StringUtils.trimWhitespace` nested inside a constant dynamic is an open seam member. Judgement: the holes in criterion 1 are JDK entry points the package list misses. `JAXBContext.newInstance` is reported as a `jdk_member`. A call that is reported on the JDK list is the limit round 6 already accepted.

### 3. Byte-identical output — MET

Measured, on all nine jars, from three working directories, as above. Extra-jar order matches. Zeroing the jar count, the extra-jar body equals the plain report.

### 4. PetClinic seam — MET

Measured. All 81 stored jdeps framework names are in the seam, plus the three annotation enums. No stored JDK type entered the seam. `CrudRepository.save` and `JpaRepository.saveAndFlush` are seam members. Judgement: J8.

### 5. Seeded reflective load, condition, and unmodelled call — MET

Measured. The round-1 report is the round-6 report, including `LibCondition` and the unclassified participant. `ClassUtils.forName` and `StringUtils.trimWhitespace` are open in the modelcheck run. The round-2 condition and reflection seeds match the published modelcheck lines.

### 6. Each site marked static, pack, or open — MET

Measured. No status outside those three, on primitives, seam types, seam members, or `jdk_members`, in any of the nine reports or the two round-7 reports. Rounds 4 and 5 and PetClinic have no static sites. The static values on rounds 1 and 3 are the ones the earlier reviews named. `summary.open_sites` still does not count open `jdk_members`. Judgement: that is the census limit round 5 named.

## Limits that travel with this verdict

These are not the reason criterion 1 fails.

- `summary.open_sites` ignores open `jdk_members`.
- `ConstantBootstraps.nullConstant`, and other known-bootstrap handles, are reported as primitives and as `jdk_members`.
- `Dyn.bootIsForName` is recorded as the primitive `invokedynamic java/lang/Class.forName` and not also as a `jdk_member`. The `ldc` walk records the outer constant-dynamic and the innermost primitive, and does not give the middle constant-dynamics (`D2`, `D3`) their own rows.
- An inherited member whose declarer is a JDK type later in the walk than the first JDK supertype is attributed to that first supertype. `ThreadIter.onUnrelatedSuper` is `Thread.forEachRemaining`.
- `Application.getApplication` is in no list. The method is a field read. The same holds for any other call in the 32 uncovered packages that does not choose code.
- The prefixes `xml/` and `security/` file `javax.xml.bind`, `javax.xml.soap`, `javax.xml.ws`, `javax.security.jacc`, `javax.security.enterprise`, and `javax.security.auth.message` as the JDK. None of those packages is in a JDK 21 module. The calls stay reported.
- `com/sun/org/apache/` treats `com.sun.org.apache.jago.Helper` as the JDK. The JVM loaded it from the class path. `Class.forName` inside `Helper.go` is not a row. The application site is a `jdk_member`.
- Service providers in a dependency jar. `ServiceInLib` and `ServiceCondition` are absent from the round-2 report, which is byte-identical to round 6.
- The comment on `Report.JDKMembers` still says a JDK member is matched by the owner named at the call. The code walks.
- The sweep does not find code that arrives as data. J7 still says an XSLT extension function inside a stylesheet is not a call. I did not re-seed one.
