# T4 review, round 3: the decision-point sweep

Reviewer: Grok 4.7. Maker: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago sweep` after commit `344be3a` ("Deny the JDK's reflective types whole in the sweep").
The binary measured here was built 2026-12-10 10:37:53 from commit `3adf410`.
`internal/sweep` is unchanged since `344be3a`. `internal/appjar` gained duplicate-class and `module-info` fields in `7e242f2`; these jars have neither, and the reports do not print those fields.
`packs/catalog.yaml` gained five framework prefixes in `f4f2bbe` (temporal, camel, ibm-mq, opentelemetry, compression). The primitive list, `dynamic_types`, `dynamic_packages` and `benign_members` are the `344be3a` text.
Round 1: [docs/reviews/T4-review.md](docs/reviews/T4-review.md). Round 2: [docs/reviews/T4-review-round2.md](docs/reviews/T4-review-round2.md).
This round's seeds: [docs/reviews/T4-round3](docs/reviews/T4-round3/README.md).

**Verdict: T4 cannot be marked achieved.**

Criteria 2, 3, 4, 5 and 6 hold. Criterion 1 does not.
R1, R2, R3 and R4 are fixed. None of round 1's eleven discharges has regressed.
Whole-type denial did not flood PetClinic. `benign_members` is sound except `ObjectInputStream.defaultReadObject` and `readFields`.
The misses below are inside principles §6 item 1. They are not covered by J7's sentence that an entry point elsewhere in the JDK is omitted. Do not narrow 🎯T4 to drop them. Naming these families in J7, in so many words, would be an open deferral; repeating "elsewhere is omitted" would not.

Sentences that say "measured" are the report, the bytecode, or `javap` on JDK 21.0.13.1+2 (`/usr/libexec/java_home -v 21`).
Sentences that say "judgement" are this reviewer's reading of principles §6 and of J7.

```
GOWORK=off go test -count=1 ./internal/sweep/ ./internal/classfile/ ./internal/appjar/
```

`ok github.com/marcelocantos/jago/internal/sweep 1.602s`.
`internal/classfile` and `internal/appjar` have no test files.
`packs/` was clean at the build. An untracked `packs/models/spring-security.yaml` appeared after it and is not in this binary. Committed `packs/models/spring-jdbc.yaml` and `packs/models/spring-tx.yaml` (`c634633`) are.

## Round 1 findings

Re-ran [docs/reviews/T4/README.md](docs/reviews/T4/README.md) into scratch `jago-review-t4r3-repro`.
Seed summary, measured: `app_classes` 33, `kept_library_classes` 3 (`rev/lib/FactoryOnly`, `rev/lib/Helper`, `rev/lib/LibCondition`), `dependency_jars` 1, primitives 45 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 58.

The five static primitives are the five round 1 called correct: `foldedConcat` value `rev.seed.Folded`, `inlined` value `java.util.ArrayList`, the second `forName` in `concatThenFixed` value `java.lang.Integer`, `resourceFixed` value `java/lang/String#java/lang/String.class`, and the one-argument `ServiceLoader.load` value `rev/seed/Marker`.

None of the eleven has regressed. Measured:

| Case | Observed |
|---|---|
| `threeArg` | `ReflectiveLoads` line 63, `Class.forName`, status `open`, pc 4 |
| `virtualDynamic` | line 101, `findVirtual`, status `open`, pc 12. `virtualFixed` line 106 is also `open` |
| `valueOfPick` | line 135, `getMethod`, status `open`, pc 32, no value |
| `forNameRef` | line 89, `Class.forName (method reference)`, status `open`. The lambda at line 93 stays `open` |
| `trimRef` | `modelcheck.go`: `StringUtils.trimWhitespace` status `open`, pack `review`, reason `argument 0 can name code and is not a constant at rev/seed/FrameworkUses line 20` |
| `LibCondition` | kept. Participant kind `definition-phase`, via `SpringBootCondition` |
| `services` | line 125 one-argument `load` status `static` value `rev/seed/Marker`; line 126 two-argument `load` status `open` |
| `FactoryOnly` | kept. Participant kind `registered`, via `revlib.jar!META-INF/spring.factories` |
| `findClass` / `findSystemClass` | `SubLoader` lines 17 and 21, both `open` |
| `invokeExact` / `asInterfaceInstance` | `invokeExact` line 113 `open`; `asInterfaceInstance` line 121 `open` |
| `ChosenBySelector` | `Picker` is definition-phase and `names_classes` is `["rev.seed.ChosenBySelector"]` |

`invokeExact`, `virtualDynamic` and `virtualFixed` also report `MethodType.methodType` (four sites). Judgement: `methodType` does not choose code. That is an over-report from the `java/lang/invoke/` package denial, not a dropped site, and PetClinic has no primitives. The seed report also contains `ScriptEngineManager.getEngineByName`, which the enumerated list does not name; the package denial catches it. Judgement: that one is a real script lookup.

## R1 to R4

Re-ran [docs/reviews/T4-round2/README.md](docs/reviews/T4-round2/README.md).
Summary, measured: `app_classes` 27, `kept_library_classes` 14, `dependency_jars` 1, primitives 78 open and 31 static, seam types 12 open, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100.

### R1 — fixed

Resource lookups whose class or loader is not a constant are `open`. Measured on `rev/r2/StaticRules`:

- `resourceDynamic` line 236, `Class.getResource`, `open`
- `resourceDynamicClass` line 244, `open`
- `resourceOneBranch` line 240, `open`
- `resourceWrapped` line 248, `open`
- `resourceLoader` line 252, `ClassLoader.getResource`, `open`
- `resourceStreamLoader` line 256, `getResourceAsStream`, `open`
- `resourcesLoader` line 260, `getResources`, `open`
- `StackCases.resourceDrop` line 10, `open`

`resourceFixed` line 232 is `static`, value `java/lang/String#java/lang/String.class`.
`resourceSystem` line 264 and `resourceSystemStream` line 268 are `static`, value `META-INF/rev-r2.txt`. Judgement: same acceptance as round 2. A constant name with no caller-supplied loader settles the lookup.

### R2 — fixed

`getBundle` with a `Control` or a `Module` is `open`. Measured:

- `bundleControl` line 288, `open`
- `bundleModule` line 292, `open`
- `bundleLoader` line 296, `open`
- `bundleDynamic` line 276, `open`
- `bundleOneBranch` line 280, `open`
- `bundleNoOp` line 300, `open`
- `StackCases.bundleDrop` line 9, `open`

`bundleFixed` line 272 and `bundleLocale` line 284 are `static`, value `rev.r2.Messages`. The locale at line 284 is not a constant. Judgement: round 2 accepted this, and J7 says the overload without a loader, module or control is static on the base name. Not a new defect.

### R3 — fixed

`rev/r2lib/SelectorTarget` is in `kept_library_classes`.
`Picker` is definition-phase, via `ImportSelector`, and `names_classes` is `["rev.r2.Marker", "rev.r2lib.SelectorTarget"]`.
`SelectorTarget.use` line 8 calls `Assert.notNull`, an `open` seam member.
`rev/r2lib/ServiceInLib` and `rev/r2lib/ServiceCondition` are inside `revlib.jar` and are absent from the report. Measured. Judgement: that is the limit J7 already states for `META-INF/services` in a dependency jar, not a regression of R3. `ImportsInLib` is kept via `*.imports`.

### R4 — fixed

Each of the ten is `open`. Measured on `rev/r2/MissingPrims` and `rev/r2/ResLoader`:

- `findResource` line 9, `findResources` line 13
- `MethodType.fromMethodDescriptorString` line 12
- `unreflectGetter` line 16, `unreflectSetter` line 20, `unreflectConstructor` line 24
- `defineHiddenClassWithClassData` line 40 (`defineHiddenClass` line 44 is also `open`)
- `Module.getResourceAsStream` line 36
- `Beans.instantiate` line 32

`unreflect` line 28 is `open` as well. `unreflectVarHandle` was not in the round-2 jar; the round-3 seed reports it (below).

The round-2 static and open controls that this review re-checked still match: `forNameFixed`, `forNameFoldedArg`, `forNameInlinedOther`, `forNameCastLiteral`, `forNameOneBranch`, `forNameModule`, `StackCases.forNameKeep` value `java.lang.Integer`, `forNameSwap` value `decoy`, `forNameDrop` and `forNameDupX1` open, `Point` and `Shapes` and `EnumBody` and `Shapes$Nested` static where the name is a constant. `modelcheck.go` for the round-2 jar still marks `ReflectionUtils.findField` at `FrameworkCalls` line 36 `open` because argument 1 is not constant, and `SelectorTarget`'s `Assert.notNull` stays `open`.

## The new design

`primitiveFor` matches a listed member on the owner and on `supers`, then returns nil for a `benign_members` hit, then matches `dynamic_types` and `dynamic_packages`. Measured in [internal/sweep/sweep.go](internal/sweep/sweep.go). `supers` only walks classes present in the application. A JDK superclass is appended and the walk stops, because that class is not in the jar. A further special case reports every member when the bytecode owner is exactly `java/net/URLClassLoader` or `java/security/SecureClassLoader`. The catalog comment says subclasses count for `ClassLoader`. The code does not do that when the first JDK superclass is `URLClassLoader` and the call's owner is the user class.

### benign_members

Judgement, after the round-3 seeds: every listed member is sound except the two deserialisation methods.

Sound, and absent from the round-3 report, measured: `Modifier.isPublic`, `Array.getLength`, `Array.get`, `Array.set`, `Array.newInstance`, `InvocationTargetException.getTargetException`, `UndeclaredThrowableException.getUndeclaredThrowable`, `MethodHandles.lookup`, `MethodHandles.publicLookup`, `WrongMethodTypeException`, `NamingException.getExplanation`, `ObjectInputStream.close` and `super.close`. `Array.newInstance` takes a `Class`, not a name. `lookup` and `publicLookup` obtain a lookup and do not choose a member. `close` does not read the stream.

Siblings that do choose code are reported, measured: `Array.getInt` (`BenignCalls` line 39), `MethodHandles.privateLookupIn` (line 51), `MethodHandles.identity` (line 55), `ObjectInputStream.readObject` (line 102), `ObjectInputStream.<init>` on `MyIn`.

Unsound, measured absent: `Holder.readObject` line 79 `defaultReadObject`, `MyIn.fields` line 89 `readFields`, and `BenignCalls.fields` line 106 `readFields`. `javap -c` of `ObjectInputStream.defaultReadObject` and `readFields` on this JDK shows both construct `ObjectInputStream$FieldValues`. `defaultReadObject` then throws a `ClassNotFoundException` stored in the handle table. `FieldValues.<init>` calls `ObjectInputStream.readObject0`. Judgement: that is deserialisation that names types, which principles §6 item 1 requires. Listing them under `benign_members` hides the call a `readObject` method actually makes. `readObject` on a parameter is reported, so the hole is specifically the benign names.

### PetClinic

Jar: `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`. Not modified.
Summary, measured: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, `primitives_by_status` empty, seam types 81 `open` and 3 `pack`, seam members 43 all `open`, `open_sites` 121, participants the same seven (`PetClinicRuntimeHints`, `OwnerRepository`, `PetTypeRepository`, `VetRepository`, `PetTypeFormatter`, `PetValidator`, `WebConfiguration`).
Framework split, measured: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3. That is the split round 2 published, when all 84 were `open`.
The three `pack` types are `org/springframework/dao/DataAccessException` and `DataIntegrityViolationException` (spring-jdbc) and `org/springframework/transaction/annotation/Transactional` (spring-tx). Judgement: those statuses come from the committed model files, not from whole-type denial.
No `java/`, `jdk/` or `sun/` type is in the seam. `javax/cache` types are in the seam and in the stored jdeps framework list. `kept_library_classes` is 0. Judgement: whole-type denial and the string-constant rule did not flood this application.

Against [docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt): all 81 names are in the seam. The only seam types absent from that file are `jakarta/persistence/CascadeType`, `FetchType` and `GenerationType`. Judgement: that is J8's honest check of criterion 4. `docs/research/measurements.md` says 82 and stores no name list.

### Entry points outside the denied types and packages

The round-3 application calls each of these. "Reported" means a primitive row exists. Absence was checked against the full primitive list of that report.

| Call | Reported | Judgement |
|---|---|---|
| `ClassProbes` `getNestHost`, `getPermittedSubclasses`, `getEnclosingMethod`, `arrayType`, `cast`, `getClasses`, `getDeclaredClasses`, `getInterfaces`, `getSuperclass`, `getModule`, `getClassLoader`, `getProtectionDomain`, `desiredAssertionStatus` | no (only the listed `getMethod` at line 59 is reported) | Disclosed limit. Each takes an already-resolved `Class` and returns metadata or operates on an object. No caller-supplied class name. §6 item 1 does not require them. J7 already says `Class` is covered by its listed methods. |
| `Outside.contextLoader`, `Thread.setContextClassLoader` and `getContextClassLoader` | no | Disclosed limit. No class name is passed. |
| `Charset.forName`, `MessageDigest.getInstance`, `KeyFactory.getInstance`, `Cipher.getInstance` | no | Disclosed limit. The argument is a charset or an algorithm name. The provider class is chosen inside the JDK. |
| `DriverManager.getConnection`, `getDrivers` | no | Disclosed limit. The argument is a JDBC URL. Same family as J7's note that a service provider is reported at the `ServiceLoader` call, not at every registry. |
| `DocumentBuilderFactory.newInstance()` | no | Disclosed limit. `javap` shows it calls `FactoryFinder.find` with the factory class and a built-in default name. The caller passes no class name. |
| `DocumentBuilderFactory.newInstance(String, ClassLoader)` (`documentsNamed`) | no | Defect. `javap` shows this overload calls `FactoryFinder.newInstance`, and `FactoryFinder.newInstance` calls `Class.forName(String, boolean, ClassLoader)`. The seed passes `com.sun.org.apache.xerces.internal.jaxp.DocumentBuilderFactoryImpl`. That is class loading by name. |
| `SAXParserFactory.newInstance(String, ClassLoader)` (`saxNamed`) | no | Defect. Same shape: `javap` shows `FactoryFinder.newInstance` on the caller's string. |
| `TransformerFactory.newInstance()` | no | Disclosed limit. `javap` shows `FactoryFinder.find` with a built-in default. |
| `TransformerFactory.newInstance(String, ClassLoader)` (`transformersNamed`) | no | Defect. `javap` shows `FactoryFinder.newInstance` on the caller's string, the Xalan implementation name. |
| `SchemaFactory.newInstance(String, String, ClassLoader)` (`schemaNamed`) | no | Defect. `javap` shows the second string passed to `SchemaFactoryFinder.createInstance`, which calls `createClass` on it. The seed's second string is `com.sun.org.apache.xerces.internal.jaxp.validation.XMLSchemaFactory`. |
| `XMLInputFactory.newInstance()`, `newFactory()`, and `newFactory(String, ClassLoader)` (`xmlInput`, `xmlInputId`) | no | Disclosed limit. `javap` shows `newFactory(String, ClassLoader)` calling `FactoryFinder.find` with the caller's string. The seed passes `XMLInputFactory.class.getName()`, which is the factory id, a service key, not an implementation class name. |
| `System.setProperty` of `javax.xml.parsers.DocumentBuilderFactory` and `jdbc.drivers` | no | Disclosed limit. The value can be a class name. The call itself does not load. The load is the factory or driver lookup, which is the row above when the class name is an argument. |
| `java.util.spi.ToolProvider.findFirst("javac")` | no | Disclosed limit. The argument is a tool name. |
| `javax.tools.ToolProvider.getSystemJavaCompiler` | yes, line 116, `open`, category `class-define` | Reported because `javax/tools/` is a denied package. |
| `MBeanServer.createMBean("rev.r3.Marker")` (`mbean`, line 120) and `MBeanServer.instantiate("rev.r3.Marker")` (`mbeanNew`, line 124) | no | Defect. `javap -public javax.management.MBeanServer` shows both take the class name as a `String` (`createMBean` has four overloads, `instantiate` has four). `javax.management` is JDK, so it is not a framework seam, and it is not a denied package. Class loading by name. |
| `ObjectInputFilter.Config.createFilter` and `setSerialFilter` | no | Disclosed limit. A filter pattern gates deserialisation. It does not load the classes it names. |
| `XMLDecoder.<init>` | yes, line 136, `open` | `XMLDecoder` is a `dynamic_type`. |
| `SymbolLookup.libraryLookup("c", Arena.global())` (`library`, line 140) | no | Defect. `javap` shows `libraryLookup(String, Arena)` and `libraryLookup(Path, Arena)`. The string form calls the private `libraryLookup` that does `RawNativeLibraries.newInstance`. Native library loading. §6 item 1 requires it. `System.load` and `Runtime.loadLibrary` are listed; this JDK 21 entry point is not, and `java.lang.foreign` is not a denied package. |
| `Runtime.exec` and `ProcessBuilder.<init>` | yes, lines 104 and 108, both `open`, category `process` | Reported. Judgement: §6 item 1 does not list processes. Not a defect either way. |
| `new URL(...)` and `URL.setURLStreamHandlerFactory` | no | Disclosed limit. The argument is a URL or a handler object, not a class name. |
| `java.lang.Compiler` | not seeded | Measured: `javap java.lang.Compiler` on this JDK prints `class not found`. There is no call to judge. |
| XSLT extension functions | not a bytecode call | Judgement: a function named inside a stylesheet is code that arrives as data. Principles §6 says the sweep does not find that. Not a defect against criterion 1. |

Also reported, because the package is denied, measured: `ScriptEngine.eval` on a `ScriptEngine` and on a user subinterface `Mine`, `ScriptEngineManager.<init>` and `getEngineByName`, `Proxy.newProxyInstance` and `getInvocationHandler`, `Instrumentation.redefineClasses`, `AnnotatedElement.getAnnotation`, `Lookup.unreflectVarHandle`, `java.rmi.Naming.lookup`, `InitialContext.<init>` and `lookup`. `Class.getAnnotation` is not reported. Judgement: `Class` is outside the denied packages and the method is not a caller-supplied name. Disclosed limit, with the other `Class` rows.

`ResourceBundle.Control.newBundle` is outside the denied types. `MyControl.byName` (line 83) and `viaSuper` (line 87) are absent from the report. `Control.getControl(FORMAT_CLASS)` (`stockControl`) is also absent. Measured with `javap -c`: `newBundle` calls private `newBundle0`, and when the format equals `java.class` (the string the seed passes) `newBundle0` calls `ClassLoader.loadClass`. Judgement: `newBundle` is class loading by name and §6 item 1 requires it. `getControl` returns a stock control and does not load a class; its absence is not a defect.

## Round-3 seeds

Summary, measured: `app_classes` 18, `kept_library_classes` 5 (`rev/r3lib/Chain`, `Chosen`, `Coincidence`, `Outer`, `Outer$Inner`), `dependency_jars` 1, primitives 47 open and 5 static, seam types 3 open, seam members 2 open, one definition-phase participant, `open_sites` 51. `missing_classes` is `ImportSelector`, `AnnotationMetadata` and `Assert`, which are not on the classpath of this jar. No unparsed class.

### only:

The five static sites are `ServiceLoader.load` and `loadInstalled` value `rev/r3/Marker`, `Class.forName` value `java.lang.String`, and `getBundle` value `rev.r3.Messages` for both `(String)` and `(String, Locale)`. Measured. The other overloads are `open`: `load` with a `ClassLoader`, `load` with a `ModuleLayer`, `ServiceLoader::load`, `forName` with a `ClassLoader`, `forName` with a `Module`, `Class::forName`, `getBundle` with a `Control`, a `Module`, a `ClassLoader`, a `Module` plus a `Locale`, and all four of locale, loader and control. Judgement: `only:` matches the descriptors in the catalog. No overload that the catalog leaves off the `only` list was marked static. `bundleLocale` is the same static mark round 2 accepted.

### Strings that name classes

`Picker.names_classes` is `["rev.r3.Marker", "rev.r3lib.Chain", "rev.r3lib.Chosen", "rev.r3lib.Outer$Inner"]`. Measured. That is every dotted string in the method that names a classpath class, not only the selector's return. `rev.r3lib.Coincidence` is kept because `Strings.log` returns that string, and `Strings` is not a participant, so the name is not in `names_classes`. `Coincidence.chain` then keeps `Chain` (the folded literal in `Picker` also names `Chain`). `Outer$Inner` keeps `Outer`. Seam members, both `open`: `Assert.isTrue` at `Coincidence` line 11, and `Assert.notNull` at `Chain` line 8, `Chosen` line 8 and `Outer$Inner` line 8. The string `org.springframework.util.StringUtils` did not become a seam type. Judgement: the rule over-keeps. A string that happens to be a class name pulls that class in, and the pull is transitive. It adds reports, so it is not a miss of the kind R3 was. It did not flood PetClinic (`kept_library_classes` 0). Not a criterion failure.

### Subclasses, super, interfaces

Measured bytecode and report:

| Call | Bytecode owner | Reported |
|---|---|---|
| `Sub.inherited` | `invokevirtual` `loadClass` on `Sub`, whose super is `ClassLoader` | yes, `ClassLoader.loadClass`, line 11 |
| `Sub.viaSuper` | `invokespecial ClassLoader.loadClass` | yes, line 15 |
| `Sub.viaSuperResource` | `invokespecial ClassLoader.findResource` | yes, line 19 |
| `Sub.defined` | `invokespecial ClassLoader.defineClass` | yes, line 23 |
| `Sub2.inherited` | `invokevirtual` `loadClass` on `Sub2`, which extends `Sub` | yes, `ClassLoader.loadClass`, line 49. The walk crosses the user superclass. |
| `SubURL.viaSuper` | `invokespecial URLClassLoader.loadClass` | yes, line 33, because the owner is exactly `URLClassLoader` |
| `SubURL.<init>` | `invokespecial URLClassLoader.<init>` | yes, line 29 |
| `SubURL.inherited` | `invokevirtual` `loadClass` on `SubURL`. `supers` yields `URLClassLoader` and stops | **no** |
| `SubURL.urls` | `invokevirtual getURLs` | **no**. Evidence for the same stop. `getURLs` does not load a class, so its absence is not itself a §6 miss |
| `onParameter` | `invokevirtual ClassLoader.loadClass` | yes, line 54 |
| `onURL` | `invokevirtual URLClassLoader.loadClass` | yes, line 58 |
| `onMLet` | `invokevirtual javax/management/loading/MLet.loadClass` | **no** |
| `onMLetAsLoader` | the same object, owner `ClassLoader` | yes, line 69 |
| `Mine.eval` | a user subinterface of `ScriptEngine` | yes, `ScriptEngine.eval` |

`MLet` extends `URLClassLoader`. Measured with `javap`. `Sub` and `Sub2` are reported as `extends java/lang/ClassLoader`. `SubURL` is not. Judgement: `SubURL.inherited` and `onMLet` are class loading by name. The catalog's claim that subclasses count does not hold for them. This is a defect against criterion 1.

## Byte-identical output

Measured. Each jar was swept from the repo, from `/tmp`, and from the scratch root. The three files match.

| Run | SHA-256 | Bytes |
|---|---|---|
| Round-1 seed, three working directories | `467477382d5dc402d47da6396c5a15b630d4ec97e0d5cf3941c3402e2b175118` | 27712 |
| Seed plus `extra-a.jar` then `extra-b.jar`, and the reverse | `1e21017048c1f6ae88dfc08e976b618299d8e844fcca4f21d35eb1b7dd779d6e` | 27712 |
| Round-2 jar, three working directories | `6a7049ea6e331e2d0b6da1e736a7bc4bd6017d9c203a028700a6e48b686d25f2` | 42234 |
| PetClinic, three working directories | `7abc94bc09abe063ee3edcf7129ac582ca9e0f8950afd644d4920ef63f06ab88` | 74997 |
| PetClinic plus those two jars, both orders | `747c30c52166cb87119e62234ac4e697f92df694638eb9303904b5a0fe273a05` | 74997 |
| Round-3 jar, three working directories | `41a5f09d33ccdcae240ba78a713c9e1c36e115ee38d11f4619ffc4f8a79714cd` | 16629 |

Ignoring `summary.dependency_jars`, the extra-jar reports equal the fat jar alone. Participants are unchanged. Dependency jars move the count from 1 to 3 on the seed and from 94 to 96 on PetClinic. Round 2 published PetClinic hash `7627079d…` (74895 bytes) when all 84 seam types were `open`. This report's counts match that review except the three types above are `pack`.

## Criteria

1. **The three lists** — PARTLY MET. The lists are present on the seed jar, the round-2 jar, the round-3 jar and PetClinic. R1 to R4 and the round-1 eleven are reported. The sweep still misses these calls in kept code, each required by principles §6 item 1: `Loaders.SubURL.inherited` (`loadClass`), `Loaders.onMLet` (`MLet.loadClass`), `Outside.mbean` (`createMBean`) and `Outside.mbeanNew` (`instantiate`), `Overloads.MyControl.byName` and `viaSuper` (`ResourceBundle.Control.newBundle`), `Outside.documentsNamed`, `saxNamed`, `transformersNamed` and `schemaNamed` (a factory class name), `Outside.library` (`SymbolLookup.libraryLookup`), and `BenignCalls` `defaultReadObject` and `readFields`. What would satisfy: report those calls, or name exactly these families in J7 as deferred. A repeated "the rest of the JDK is omitted" does not name them.

2. **Default-deny** — MET. An unmodelled framework reference is reported: the round-1 seam types are all `open`, `SelectorTarget`'s `Assert.notNull` is `open`, and the round-3 `Assert` sites are `open`. A framework type named only by a string did not become a silent seam type. The three PetClinic `pack` types have model entries.

3. **Byte-identical** — MET. The table above.

4. **PetClinic seam** — MET, on J8's reading. All 81 names in the stored jdeps framework list are in the seam, plus the three annotation enums. No JDK type entered the seam.

5. **Seeded load, condition and unmodelled call** — MET. The round-1 jar still reports `Class.forName`, keeps `LibCondition` as definition-phase, and reports `Assert` and the partial-model `trimWhitespace` as `open`.

6. **Each site static, pack, or open** — MET. Every primitive, seam type and seam member in these reports has one of those statuses. The static marks that remain are ones a constant settles, including the `getBundle(String, Locale)` mark round 2 accepted. `only:` did not mark a wider overload static. No new wrong static.

Do not narrow 🎯T4. The failing cases are the categories §6 item 1 already names: class loading by name, native library loading, and deserialisation that names types. The disclosed limits in the table are outside that list, and J7 already says the JDK beyond the denied types is not default-denied. Those limits can stay disclosed. The defects cannot hide inside that sentence.
