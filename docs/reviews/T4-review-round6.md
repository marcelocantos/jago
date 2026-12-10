# T4 review, round 6

Independent review of the decision-point sweep after commit `c3ef612` ("Close the last escapes found by the T4 and T5 reviews") and the J7 paragraph "After round 5". The reviewer did not change product code. The binary was rebuilt in this round from `451fb29` (`GOWORK=off go build -o <scratch>/jago ./cmd/jago`) because `packs/models/jdk-util.yaml` changed after an earlier build of the same sweep sources. Embedded at that commit: `internal/sweep/sweep.go` `7772d4e1`, `packs/catalog.yaml` `3d717c02`, `packs/packs.go` `e7e18072`, `packs/models/jdk-util.yaml` `88061752`, `docs/judgement-calls.md` `b92ac0bf`. JDK 21 is Temurin at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. `GOWORK=off go test -count=1 ./internal/sweep/` passed (1.994s). `internal/classfile` and `internal/appjar` have no test files.

Seeds for this round are [docs/reviews/T4-round6](docs/reviews/T4-round6). Scratch was `$(scratch-root)/jago-review-t4r6-*` and was removed after the run. PetClinic was not modified: commit `1a87d298`, `git status` clean before and after, jar `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

"Measured" below is a sweep report, `javap`, a hash, or a search of the packs. "Judgement" is a reading of the six acceptance lines, principles section 6, and J7.

## Round 5's four defects

All four are fixed on the round-5 jar, recompiled and swept with this binary, including beside `stub-charset.jar`.

1. Inherited JDK member, javac owner is the kept subclass. Measured. `Inherit.onSub` line 28, `Inherit$SubThread.onThis` line 15 and `Inherit$SubThread.setOnThis` line 19 are open `jdk_members` on `java/lang/Thread.getContextClassLoader` and `setContextClassLoader`. The same sweep records `CraftThread.ownedBySub` as that open member.

2. `loadClass` on a subclass of `BuiltinClassLoader`. Measured. `CraftBuiltin.ownedBySub` is an open primitive `java/lang/ClassLoader.loadClass` and an open `jdk_member` `jdk/internal/loader/BuiltinClassLoader.loadClass`. The alias in `primitiveFor` is what makes it a primitive. The `jdk_member` owner is `BuiltinClassLoader`, the first non-kept supertype.

3. `ldc` of a `MethodHandle` for `Class.forName`. Measured. `CraftRefs.ldcForName` is an open primitive `java/lang/Class.forName (method handle constant)` and an open `jdk_member` `java/lang/Class.forName(String)`.

4. A `java.*` class shipped in a dependency jar. Measured. Beside `stub-charset.jar`, `kept_library_classes` is empty (`java/nio/charset/Charset` is not kept). `CraftRefs.charset` line 6, `Refs.charsetRef` line 44 and `Refs.charset` line 84 stay open `jdk_members` `Charset.forName`. The primitive list and the `jdk_members` list are the same bytes as the plain round-5 report apart from `summary.dependency_jars` (0 against 1). `Class.forName` and both `XMLReaderFactory.createXMLReader` overloads stay. The stub jar does not contain `XMLReaderFactory`; that control is the round-6 jar below.

## Earlier rounds

Counts that round 5 published are unchanged, except the round-4 `jdk_members` total, which grew because inherited members are now recorded.

Round 1. Measured. `app_classes` 33, `kept_library_classes` 3 (`FactoryOnly`, `Helper`, `LibCondition`), `dependency_jars` 1, primitives 45 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 58. The five static primitives are `foldedConcat` value `rev.seed.Folded`, `inlined` value `java.util.ArrayList`, the second `forName` in `concatThenFixed` value `java.lang.Integer`, `resourceFixed` value `java/lang/String#java/lang/String.class`, and one-argument `ServiceLoader.load` value `rev.seed.Marker`. `modelcheck.go`: `StringUtils.trimWhitespace` open at `FrameworkUses` line 20, `ClassUtils.forName` open at line 24, `Assert.notNull(Object, String)` pack `review`, `Assert.notNull(Object, Supplier)` open, `Assert.isTrue` open.

Round 2. Measured. `app_classes` 27, `kept_library_classes` 14, `dependency_jars` 1, primitives 78 open and 31 static, seam types 12 open, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100. `modelcheck.go`: `ReflectionUtils.findField(Class, String)` open at `FrameworkCalls` line 36, the three-argument `findField` pack, `findMethod(Class, String)` pack, `findMethod(Class, String, Class[])` open at line 28, `SelectorTarget.use` line 8 `Assert.notNull` open. `ServiceInLib` and `ServiceCondition` do not occur. Judgement: that is the J7 limit on `META-INF/services` in a dependency jar, unchanged.

Round 3. Measured. `app_classes` 18, `kept_library_classes` 5, `dependency_jars` 1, primitives 67 open and 5 static, seam types 3 open, seam members 2 open, one participant (`Picker`), `open_sites` 71. The five static sites are `ServiceLoader.load` and `loadInstalled` value `rev.r3.Marker`, `Class.forName` value `java.lang.String`, and `getBundle` value `rev.r3.Messages` for `(String)` and `(String, Locale)`. `MyControl.byName` and `viaSuper` are `ResourceBundle$Control.newBundle`, open, and an open `jdk_member`. Still present: `loadClass` through a JDK loader subclass, `MBeanServer.createMBean` and `instantiate`, `newBundle`, the named-string JAXP factories (`DocumentBuilderFactory.newInstance`, `XMLInputFactory.newInstance`, `TransformerFactory.newInstance`), `SymbolLookup.libraryLookup`, `defaultReadObject` and `readFields`. When the constant-pool owner is the JDK type, these are open `jdk_members`: `getNestHost`, `getPermittedSubclasses`, `getEnclosingMethod`, `arrayType`, `Charset.forName`, `DriverManager.getConnection`, `System.setProperty`, `ToolProvider.findFirst`, `ObjectInputFilter.Config.createFilter`, `URL.setURLStreamHandlerFactory`, `MessageDigest.getInstance`, `Cipher.getInstance`, `getContextClassLoader`.

Round 4. Measured. Primitives 43 open, no seam, no participants, `open_sites` 43. The seven entry points round 4 required are in that list: `DocumentBuilderFactory.newNSInstance`, `SAXParserFactory.newNSInstance`, `RowSetProvider.newFactory`, `XMLReaderFactory.createXMLReader`, `UIManager.setLookAndFeel`, `DataFlavor.<init>`, `AbstractResourceBundleProvider.<init>` and `getBundle`, `SealedObject.getObject`, `SignedObject.getObject`. `jdk_members` is 58 open and 2 pack. Round 5 published 54 open and 2 pack for this jar. I do not have that run's member list, so I cannot name which four rows are new. The inherited calls are present now: `Loaders$SubSecure.inherited` and `parent`, `Loaders$SubMid.inherited` and `urls`, `Loaders$SubPrivate.inherited`, `Names$Bundles.load`. Judgement: a larger `jdk_members` list, with the primitive list unchanged, is the attribution fix landing on the old seeds. It is not a regression.

## PetClinic

Measured. Summary: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam types 68 open and 16 pack (84), seam members 42 open and 1 pack (43), `open_sites` 116, seven participants (`PetClinicRuntimeHints` definition-phase, `OwnerRepository`, `PetTypeRepository`, `VetRepository` data-repository, `PetTypeFormatter`, `PetValidator`, `WebConfiguration` runtime-extension). Framework split is the round-5 split: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3. `missing_classes` empty. The open `jdk_members` contain no `forName`, `loadClass`, `getMethod`, `getInstance` or `setProperty`.

The seam member count did not rise. Round 5 had 43 open seam members and `open_sites` 121. This run has 43 members, of which `BindingResult.hasErrors()` is pack `spring-web` at five sites (`OwnerController` lines 79 and 156, `PetController` lines 120 and 163, `VisitController` line 104). 121 minus those five sites is 116. Judgement: those five sites left `open_sites` because a model entry now covers `hasErrors`. The inherited-member change did not add a seam member on this jar.

What the change did add is two open `jdk_members` whose owner is `java/lang/Object`: `Object.save(Object)` at `OwnerController` lines 84 and 168 and `VisitController` line 109, and `Object.saveAndFlush(Object)` at `PetController` lines 126 and 199. Measured on the class file: `OwnerController` line 84 is `invokeinterface OwnerRepository.save`. `OwnerRepository` is an application interface whose only superinterface is `JpaRepository`. `Object` does not declare `save`. Judgement: these are real Spring Data calls reached through an application interface. They are filed under `Object` because `supers` visits the class-file superclass before interfaces, and the walk stops at the first non-kept type without asking whether that type declares the member. An interface's superclass is `Object`. They are not noise, and they are not seam members. The same shape is in the round-6 seeds (`fwThroughIface`, `onTwoIfaces`), below.

jdeps, from `target/classes`, 125 destinations. All 81 names in [docs/reviews/T4/petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt) are in this output and in the seam. None of the 40 names in [petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt) are in the seam. The seam's three extra names are `jakarta.persistence.CascadeType`, `FetchType` and `GenerationType`. The four names jdeps has and the stored file does not are `BaseEntity`, `NamedEntity`, `Person` and `Vet`. They are not seam types. Judgement: J8, the same reading as rounds 4 and 5. The criterion's "82" is that re-derivation.

## Byte-identical output

Measured. Each of the nine jars (rounds 1 to 5, round 5 beside the charset stub, round 6, round 6 beside the stubs, PetClinic) was swept from the repo, from `/tmp` and from the scratch directory. The three files match. Adding `extra-a.jar` then `extra-b.jar`, and the reverse, match each other. Zeroing `summary.dependency_jars`, the extra-jar body equals the plain report. Digit width stayed one character for every jar here (`0` to `2`, `1` to `3`, `3` to `5`, `4` to `6`, `94` to `96`), so the raw sizes match as well. SHA-256 prefixes of the plain reports: round 1 `d49153775f1c`, round 2 `c1f232ddf499`, round 3 `3bca300288b9`, round 4 `273f2adc7620`, round 5 `f62217e7f8a8`, round 5 with the stub `c5abf3019b27`, round 6 `32a9e98d0bdc`, round 6 with the stubs `d9837d47a072`, PetClinic `3a6ec8e4a045`.

## Inherited members

`memberRef` walks the kept owner and its supertypes. While the type is kept and declares a method or field of that name and descriptor, it stops. The first type that is not kept becomes the owner, whether or not it declares the member. `supers` is depth-first, superclass before interfaces. Measured on the round-6 jar unless a line says otherwise.

Fields. `Attrib$InStream.readIn` line 246 is `getfield` with javac's owner the subclass, recorded as open `jdk_member` `FilterInputStream.in`. `readSuper` line 250 names `FilterInputStream` directly and is the same member. `CraftField.fieldOnSub` and `fieldOnFilter` are the same member. `HideIn.sup` line 267 is `FilterInputStream.in`. `HideIn.own` declares its own field `in` and has no row. `OnFw.inheritedField` line 212 and `OnLibFw.inheritedField` line 223 are seam members `R6Fw.count`. `CraftStatic.staticFieldOnSub` is `getstatic` of `in` with owner `CraftStatic` (the class extends `FileDescriptor`, which javac will not emit because `FileDescriptor` is final) and is an open `jdk_member` `FileDescriptor.in`.

Methods, class chain. `Attrib$SubThread.onTwoKept` line 21 and `OnLib.onLib` line 28 are open `jdk_members` `Thread.getContextClassLoader`. `OnLib.setOnLib` line 32 is `Thread.setContextClassLoader`. `OnChain.onChain` line 39 (application class, kept library class, `R6FwThread`, `Thread`) is a seam member `org/springframework/util/R6FwThread.getContextClassLoader`. `R6FwThread` does not declare that method. The owner recorded is the framework class. `OnFw.inherited` line 208 and `OnLibFw.inherited` line 219 are seam members `R6Fw.ping`. `BothThread.getContextClassLoader` (the `super` call) line 47 is an open `jdk_member` on `Thread`. `BothThread.virt`, which declares the method, has no `jdk_member` row. `BothFw.ping` line 231 is a seam member `R6Fw.ping`. `BothFw.virt` has no seam row.

Interface defaults and inherited interface methods. `jdkDefaultIface` line 120, `jdkDefaultTwo` line 129 and `IterClass.jdkDefaultClass` line 135 are open `jdk_members` `Object.forEachRemaining`. `ThreadIter.onUnrelatedSuper` line 155 (extends `Thread`, implements `Iterator`) is `Thread.forEachRemaining`. `onTwoIfaces` line 96 and `onLibIface` line 103 are primitives `Context.lookup` and open `jdk_members` `Object.lookup`. `fwThroughIface` line 173 and `fwThroughLib` line 187 are open `jdk_members` `Object.supports`. `fwDefaultIface` line 180 is `Object.isReadable`. The direct calls `fwDirect` line 161 and `fwDefaultDirect` line 166 name `Validator` and `Resource` and are seam members. `jdkDefaultAbs`, `fwAbsLib` and `fwDefaultAbs` redeclare the member abstract on a kept type and have no row.

Static members. `StatThread.cur` is `invokestatic currentThread` with owner `StatThread` (`javap` omits the owner class when it is the current class) and is a pack `jdk_member` `Thread.currentThread`. `StatThread.pri` is `iconst_1; ireturn`. javac folded `Thread.MIN_PRIORITY`. No field reference remains.

Primitives through the same walk. `primitiveFor` does not stop when the kept type declares the member. `SubLoader.onTwoKept` line 60, `OnLibLoader.onLib` line 67 and `AbsLoader.onAbs` line 86 are primitives `ClassLoader.loadClass` and open `jdk_members`. `BothLoader.loadClass` (the `super` call) line 75 is both. `BothLoader.virt` line 79 is the primitive only. `Craft.staticDeclared` is a static primitive `ClassLoader.getSystemResource` and is not a `jdk_member`; the method body, which calls `ClassLoader.getSystemResource`, is an open `jdk_member`. `CraftSub.staticOnSub` (the class does not declare `getSystemResource`) is both a static primitive and an open `jdk_member`. `onAbsIface` line 113 (the kept interface redeclares `lookup` abstract) is a primitive and has no `jdk_member`. `Craft.unsafe` is a primitive `jdk/internal/misc/Unsafe.getUnsafe` and an open `jdk_member`.

Judgement. A member the kept type declares is correctly absent from the seam and from `jdk_members`. `primitiveFor` still reporting that call is over-reporting, which round 5 accepted as the safe direction. A call that appears under `Object`, or under `R6FwThread` which does not declare it, is a coarser owner. The brief of this round says a coarser owner is a limit. These rows appear. They are limits, and they are the reason the PetClinic seam count did not rise.

## Method handles and constant dynamics

Measured. `javap -v` of `rev/r6/Handles`: bootstrap 0 is `ConstantBootstraps.nullConstant` with argument the `Class.forName` handle; bootstrap 1 is `LambdaMetafactory.metafactory` with argument `Dynamic #0 hiddenForName`; bootstrap 2 is the same metafactory with the `forName` handle as a direct argument; bootstrap 3 is the `forName` handle and has no arguments. `indyNested` is `invokedynamic` of bootstrap 1. The report:

| Method | Line | What the report contains |
|---|---|---|
| `getField`, `putField` | 1, 3 | open `jdk_member` `FilterInputStream.in` |
| `getStatic`, `putStatic` | 2, 4 | open `jdk_member` `FileDescriptor.in` |
| `invokeVirtual` | 5 | open `jdk_member` `Thread.getContextClassLoader` |
| `invokeStatic` | 6 | open primitive `Class.forName (method handle constant)` and open `jdk_member` |
| `invokeSpecial` | 7 | open primitive `ClassLoader.loadClass (method handle constant)` and open `jdk_member` |
| `newInvokeSpecial` | 8 | open primitive `ProcessBuilder.<init> (method handle constant)`, category process, and open `jdk_member` |
| `invokeInterface` | 9 | open primitive `Context.lookup (method handle constant)` and open `jdk_member` on `Context` |
| `ldcLoadOnSub` | 10 | open primitive `ClassLoader.loadClass (method handle constant)` and open `jdk_member` `ClassLoader.loadClass` |
| `ldcCondy` | 11 | open primitive `constant-dynamic hiddenForName` |
| `ldcCondyBoot` | 12 | open primitive `constant-dynamic bootIsForName` |
| `indyDirect` | 13 | open primitive `Class.forName (method reference)` and open `jdk_member` |
| `indyNested` | 14 | nothing |

`Handles` is swept: the other thirteen methods are in the report, and the class is not in `unparsed_class_files`. The `invokedynamic` argument switch handles `MethodHandle`, `MethodType` and `ClassConst`. A `Dynamic` argument is none of those, and a known bootstrap is not itself recorded. `ldc` of a `Dynamic` is recorded as the open primitive and its bootstrap arguments are not walked. Judgement: `ldcCondy` and `ldcCondyBoot` appear, so the unwalked handle inside them is the limit round 5 already accepted for an open constant-dynamic. `indyNested` appears in no list. That is a defect. It is `Class.forName` one constant-pool wrapper deeper than the `ldc` round 5 rejected, and the known-bootstrap exemption swallows the site.

## A jar that ships a JDK name

`isJDKClass` returns true immediately only for a `java/` name. Any other name that is on the class path is not a JDK class to `memberRef`. `closeKept` refuses to keep an application class, a framework class, or a `java/` name. A `javax/` name is the catalog framework `jakarta-ee`, so a vendored `javax` class is not kept and the call becomes a seam member. `jdk/`, `sun/`, `com/sun/`, `org/w3c/`, `org/xml/` and `org/ietf/` are `isJDK` and are not frameworks. A jar that declares the method keeps the class, `memberRef` sees a kept declaration, and the call is dropped unless `primitiveFor` matches it by name.

Measured, plain round-6 report against the same jar plus `stubs.jar`. The five stub classes join `kept_library_classes`. Nothing is unparsed.

Still reported beside the stubs:

- `Hide.charset` line 21, `Charset.forName`, stays an open `jdk_member`. The round-5 fix.
- `Hide.forName` line 61, `Class.forName` value `java.lang.String`, stays a static primitive and an open `jdk_member`.
- `Hide.cipher` line 25, `Cipher.getInstance(String)`, moves from an open `jdk_member` to an open seam member, framework `jakarta-ee`.
- `Hide.factoryNoArg` line 29, `DocumentBuilderFactory.newInstance()`, moves to an open seam member.
- `Hide.factoryNamed` line 33 stays an open primitive `DocumentBuilderFactory.newInstance` and becomes an open seam member. The `jdk_member` row drops.
- `Hide.naming` line 57, `InitialContext.<init>`, stays a naming-lookup primitive and moves to an open seam member.
- `Hide.readerNamed` line 45, `createXMLReader(String)`, stays an open primitive. The `jdk_member` row drops.
- `Craft.unsafe`, `Unsafe.getUnsafe`, stays a dynamic-type primitive. The `jdk_member` row drops.

Absent from the primitives, from `jdk_members` and from the seam, beside the stubs, present as open `jdk_members` on the plain jar:

- `Hide.dom` line 37, `org/w3c/dom/bootstrap/DOMImplementationRegistry.newInstance()`. `javap` of the JDK method: it reads the system property `org.w3c.dom.DOMImplementationSourceList`, then `ClassLoader.loadClass` or `Class.forName`, then `Class.getConstructor` and `Constructor.newInstance`.
- `Hide.readerNoArg` line 41, `org/xml/sax/helpers/XMLReaderFactory.createXMLReader()`. `javap`: it reads the system property `org.xml.sax.driver`, calls `findServiceProvider`, and `loadClass` on the resulting name.
- `Hide.http` line 53, `com/sun/net/httpserver/HttpServer.create()`. `javap`: the no-argument method calls `create(InetSocketAddress, int)`, which calls `HttpServerProvider.provider()`. `provider` runs `loadProviderFromProperty` and `loadProviderAsService`.
- `Hide.flight` line 49, `jdk/jfr/FlightRecorder.isInitialized()`. `javap`: `getstatic initialized; ireturn`.

Judgement. The first three choose an implementation by a property name or a service lookup. Principles section 6 item 1 is class loading by name, service lookup, and the other ways code is chosen by name. They are the criterion-1 defect. `isInitialized` does not choose code. It disappears by the same path, and that disappearance is a limit of `jdk_members` completeness. A `javax` name does not hide the call: the catalog's `javax/` prefix moves it to an open seam member, and a listed primitive survives. Section 6 item 2 is met for those calls. Section 6 requires more than pinning `java.*`, because the entry points under `org.w3c`, `org.xml` and `com.sun` are item 1 and a jar of that name removes them. I am not asking for the stub body to be swept. The `java.*` fix records the application site and does not sweep the stub, and that is what closed round 5's fourth defect. The boot loader runs the JDK class.

## Verdict

### 1. Three lists — PARTLY MET

The three lists are present, and the fourth list reports a JDK call whose owner is kept when the member is inherited from a class, an `ldc` of a method handle, a subclass of `BuiltinClassLoader`, and a `java.*` name that a jar also ships. Round 4's seven are primitives. Rounds 1 to 3 match the published counts. An unclassified open `jdk_member` still counts as reported.

Two calls are in none of the lists.

- `Hide.dom`, `Hide.readerNoArg` and `Hide.http`, when `stubs.jar` is on the path. Each is an entry point in the JDK method `javap` shows, and the application site is gone.
- `Handles.indyNested`. The class is swept, the method is line 14, and the report has no row.

T4 cannot be marked achieved.

The change that would satisfy me is both of these, and either alone leaves a hole:

- Treat every `isJDK` name the way `java/` is treated, in `isJDKClass`, `closeKept` and `frameworkOf`. A class of that name in a dependency jar is not kept, and the call is a `jdk_members` row. That records `Hide.dom`, `Hide.readerNoArg` and `Hide.http`. It also records `Hide.flight`. I am not requiring a separate change for `isInitialized`.
- When walking an `invokedynamic` bootstrap's arguments, handle a `Dynamic` argument: record the open `constant-dynamic` primitive and walk that bootstrap's arguments, method handles and nested dynamics included, with a visited set. That records `Handles.indyNested`.

### 2. Default-deny for a framework reference — MET

Measured. Unmodelled seeded calls stay open (`trimWhitespace`, `ClassUtils.forName`, `Assert.notNull(Object, Supplier)`, `Assert.isTrue`, the two-argument `findField`, the three-argument `findMethod`). A modelled call whose dynamic argument is a constant stays pack. A vendored `javax` class moves the call to an open `jakarta-ee` seam member. Judgement: the holes in criterion 1 are JDK entry points and a method handle nested in a constant dynamic. They are not an unreported framework reference. `Object.save` on PetClinic is a framework call recorded under a JDK owner; the brief of this round classes a coarser owner as a limit, so I do not fail this criterion on it.

### 3. Byte-identical output — MET

Measured, on all nine jars, as above.

### 4. PetClinic seam — MET

Measured. All 81 stored jdeps framework names are in the seam, plus the three annotation enums. The four application types jdeps also names are not seam types. No stored JDK type entered the seam. Judgement: J8, the same reading as rounds 4 and 5.

### 5. Seeded reflective load, condition, and unmodelled call — MET

Measured. The round-1 counts are the published ones, including `LibCondition` and the unclassified participant. `ClassUtils.forName` and `StringUtils.trimWhitespace` are open. The round-2 condition and reflection seeds match the published modelcheck lines.

### 6. Each site marked static, pack, or open — MET

Measured. No status outside those three, on primitives, seam types, seam members or `jdk_members`, in any of the nine reports. The static values on rounds 1 and 3 are the ones the earlier reviews named. `summary.open_sites` still does not count open `jdk_members`. Judgement: that is the census limit round 5 named, not a failure of this criterion.

## Limits that travel with this verdict

These are not the reason criterion 1 fails.

- The first non-kept supertype wins, and it need not declare the member. Interface methods are recorded on `Object` (`fwThroughIface` is `Object.supports`, `onTwoIfaces` is `Object.lookup`, PetClinic `OwnerRepository.save` is `Object.save`). A class chain records the framework class that sits in front of the JDK class (`OnChain` is `R6FwThread.getContextClassLoader`).
- A member the kept type declares is absent from `jdk_members` and from the seam. `primitiveFor` still reports it (`BothLoader.virt`, `Craft.staticDeclared`, `onAbsIface`).
- `summary.open_sites` ignores open `jdk_members`.
- An `ldc` of a constant-dynamic is an open primitive, and the handles inside it are not separate rows (`ldcCondy`, `ldcCondyBoot`).
- A listed primitive survives a vendored class of its owner name. The `jdk_member` row for that call drops (`readerNamed`, `Unsafe.getUnsafe`, `factoryNamed`).
- `FlightRecorder.isInitialized` disappears beside a stub of that class. The method is a field read.
- A `javax` JDK type in a jar is reported as `jakarta-ee` rather than as a `jdk_member`.
- Data-borne code. J7 still says an XSLT extension function inside a stylesheet is not a call. I did not re-seed one.
- Service providers in a dependency jar. `ServiceInLib` and `ServiceCondition` are absent from the round-2 report.
- `supers` adds a direct super whose class file is absent and does not see past it. The `BuiltinClassLoader` alias covers the case round 5 named.
- An array owner is not classified as a primitive. Round 5 measured `int[].clone` as dropped, and it is not an entry point. I did not re-seed it.
- A real vendored JDK class, once its name is pinned and not kept, is not swept, so an entry point that exists only in that body is unseen. The application site is what this round requires.
- The comment on `Report.JDKMembers` still says a JDK member is matched by the owner named at the call. The code walks. Judgement: the comment is stale. It is not a behavior defect.
