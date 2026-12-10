# T4 review, round 5: the decision-point sweep

Reviewer: Grok 4.7. Maker of the change under review: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago sweep` after commit `70bc2e7` ("Default-deny the JDK in the sweep; report round 4's entry points"), as it stands on `master`.
The binary measured here was built with `GOWORK=off go build -o <scratch>/jago ./cmd/jago` at `a3ba733`. The sweep inputs at that commit, re-checked after the sweeps finished, were `internal/sweep/sweep.go` `5ba75dfbeb900d026698ee0f821ce2705017bd23`, `packs/catalog.yaml` `3d717c02af078865faeec457e486c50c55f0cbad`, `packs/models/jdk-lang.yaml` `2f62b20133b5f8e00a842020bdbcf6c67b6469a4`, `packs/models/jdk-util.yaml` `414f77845f74ffbb3e56d64367ca6ce261772cf3`, `packs/models/jdk-concurrent.yaml` `1959a23316292a42d4e5953eaa856ca5cf2c37c1`, `docs/judgement-calls.md` `4a389788d4870953465c0b6580052d9fd35d9b1a`.
Later model additions that landed while this review was running (`List.of` / `Set.of` / `Map.of` arities, `Map.replace`, `String.lines`, unsigned and bit methods) are plain members. Rebuilding against them left the six report digests below unchanged, so those jars do not call the new members.
Round 1: [docs/reviews/T4-review.md](docs/reviews/T4-review.md). Round 2: [docs/reviews/T4-review-round2.md](docs/reviews/T4-review-round2.md). Round 3: [docs/reviews/T4-review-round3.md](docs/reviews/T4-review-round3.md). Round 4: [docs/reviews/T4-review-round4.md](docs/reviews/T4-review-round4.md).
This round's seeds: [docs/reviews/T4-round5](docs/reviews/T4-round5/README.md).

**Verdict: T4 cannot be marked achieved.**

Criteria 2, 3, 4, 5 and 6 hold. Criterion 1 is partly met.
Round 4's seven entry points are now primitives, and a JDK call whose constant-pool owner is the JDK type is reported in `jdk_members`. A call whose owner is a kept subtype is not. `Inherit.onSub`, `SubThread.onThis` and `SubThread.setOnThis` are javac 21 bytecode of `Thread.getContextClassLoader` and `setContextClassLoader`, and the report contains none of them.

Sentences that say "measured" are the sweep report, the JDK 21.0.13.1+2 bytecode (`javap -c -p` on Temurin at `/usr/libexec/java_home -v 21`), a hash, or a search of `packs/models/jdk-*.yaml`. Sentences that say "judgement" are this reviewer's reading of principles §6, of J7, and of the acceptance text in `bullseye.yaml`.

```
GOWORK=off go test -count=1 ./internal/sweep/ ./internal/classfile/ ./internal/appjar/
```

`ok github.com/marcelocantos/jago/internal/sweep 1.944s`, on the same `sweep.go` blob. `internal/classfile` and `internal/appjar` have no test files.

## Round 4's seven entry points

All seven are fixed. Measured on the round-4 jar, recompiled with `--enable-preview --release 21` and swept again. The report is 43 open primitives and nothing else. Round 4 published 32 open primitives. The eleven added sites are the rows below. Summary: `app_classes` 10, `kept_library_classes` 0, `dependency_jars` 0, no seam, no participants, `missing_classes` empty, `open_sites` 43. `jdk_members` is 54 open and 2 pack. The previous 32 primitives are still in the list (the named-string JAXP factories, the loader aliases, `URLClassLoader`, `MLet`, `PrivateMLet`, `SecureClassLoader`, and the `java/lang/foreign` and `javax/management` denials).

1. **`DocumentBuilderFactory.newNSInstance` and `SAXParserFactory.newNSInstance`.** Fixed. `Factories.documentNsNamed` line 40 and `saxNsNamed` line 56 are open, category `class-load`. The no-argument `newNSInstance` calls are open `jdk_members`, not primitives.
2. **`RowSetProvider.newFactory(String, ClassLoader)`.** Fixed. `Factories.rowsetNamed` line 133 is open, category `class-load`. The no-argument `newFactory` is an open `jdk_member`. `SyncFactory.getInstance(String)` is an open `jdk_member`, not a primitive.
3. **`XMLReaderFactory.createXMLReader(String)`.** Fixed. `Factories.readerNamed` line 147 is open, category `class-load`. The no-argument `createXMLReader` is an open `jdk_member`.
4. **`UIManager.setLookAndFeel(String)`.** Fixed. `Names.lookAndFeel` line 16 is open, category `class-load`.
5. **`DataFlavor(String)`.** Fixed. `Names.flavor` line 20 is open, category `class-load`.
6. **`AbstractResourceBundleProvider`.** Fixed. `Names.Bundles.<init>` line 23 is the constructor, and `Bundles.load` line 25 is `getBundle`. Both open, category `dynamic-type`.
7. **`SealedObject.getObject` and `SignedObject.getObject`.** Fixed. `Serial.sealedCipher` line 11, `sealedKey` line 15 and `signed` line 19 are open, category `deserialisation`.

Each of these members is also an open `jdk_member`. None of them is a pack entry. Judgement: the no-argument factories stay unclassified, and an open `jdk_member` is a reported decision point. That reading is the one under "The design change" below. It is not a regression of a site round 4 required to be a primitive.

## Rounds 1 to 3, and PetClinic

Measured. Each jar was swept from the repo, from `/tmp` and from the scratch directory. The three files match. Adding `extra-a.jar` then `extra-b.jar`, and the reverse, match each other. The raw file sizes of the extra-jar reports equal the fat-jar sizes because `summary.dependency_jars` changes from 1 to 3 and the digit width is the same. Zeroing that field, the extra-jar body equals the fat-jar report for every jar below.

| Run | SHA-256 | Bytes |
|---|---|---|
| Round-1 seed, three directories | `b6617c86cef3f036ae36a38afa9090df1296cbf000ee97ca74270b23b502ff9e` | 47901 |
| Round-1 plus the two extra jars, both orders | `492d57e3849a1a908ad20ef06d4aa83ee14915a9ef2c06c0b4e8df652c6553ee` | 47901 |
| Round-2 jar, three directories | `e151b157200de496bb86b8fdd0792accf5539ed8fe08d4d7fae51cf9a82aae1a` | 82106 |
| Round-2 plus the two extra jars, both orders | `6695319135fde791b54ce873647749b8df83f92a15d5ab60a8b7ebd8d3189c40` | 82106 |
| Round-3 jar, three directories | `f3204124bad4353af25a8bba6df631fbcc69881de4558022cb9f304e0b1a52f5` | 65377 |
| Round-3 plus the two extra jars, both orders | `d3d8e24cb8e89addaa90c706eda8cc9c73d98db6262522b9a454aa5276e1dc09` | 65377 |
| Round-4 jar, three directories | `df4b4c204c4c24bbd2c8edd0ecb92f208bd01008e0c842648e65142ac39b7334` | 32568 |
| Round-4 plus the two extra jars, both orders | `fc73d6b6c536e3595630182a0592322a5be7247fe19257931cd00a89304a4ed2` | 32568 |
| Round-5 jar, three directories | `aeedcf8277aefa1b0dfce9596aaf78abbc6b462f0f6234667d925ac8c5e4d70e` | 18252 |
| Round-5 plus the two extra jars, both orders | `cdd8605bc494451ec04381bb81929e12d9e8838f62ec1db1523f1d366abab715` | 18252 |
| PetClinic, three directories | `7b825dce8e3217b99ab4fa4b9926f136b42c72f12ac8a4ca7a2a36d3778b96cf` | 108404 |
| PetClinic plus the two extra jars, both orders | `7b0fb8f8cc7f38c38af463350bcaf1391bf6b75aad91f31b7ee1b28971f42f34` | 108404 |

The digests differ from round 4's because `jdk_members` is new and the round-4 primitive list grew by the eleven sites. The other lists did not move.

Round-1 summary: `app_classes` 33, `kept_library_classes` 3 (`FactoryOnly`, `Helper`, `LibCondition`), `dependency_jars` 1, primitives 45 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 58. The five static primitives are still `foldedConcat` (`rev.seed.Folded`), `inlined` (`java.util.ArrayList`), the second `forName` in `concatThenFixed` (`java.lang.Integer`), `resourceFixed` (`java/lang/String#java/lang/String.class`) and the one-argument `ServiceLoader.load` (`rev.seed.Marker`).

`modelcheck.go` on the round-1 jar, measured: `StringUtils.trimWhitespace` open, reason "argument 0 can name code and is not a constant at rev/seed/FrameworkUses line 20"; `ClassUtils.forName` open, same reason at line 24; `Assert.notNull(Object, String)` status `pack` pack `review`; `Assert.notNull(Object, Supplier)` open; `Assert.isTrue` open.

Round-2 summary: `app_classes` 27, `kept_library_classes` 14, `dependency_jars` 1, primitives 78 open and 31 static, seam types 12 open, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100. `modelcheck.go`: `ReflectionUtils.findField(Class, String)` open at `FrameworkCalls` line 36; the three-argument `findField` is `pack`; `findMethod(Class, String)` is `pack`; `findMethod(Class, String, Class[])` is open at line 28; `SelectorTarget.use` line 8 `Assert.notNull` is open. `ServiceInLib` and `ServiceCondition` do not occur in the round-2 report. Measured by search. Judgement: that is the J7 limit on `META-INF/services` in a dependency jar, unchanged.

Round-3 summary: `app_classes` 18, `kept_library_classes` 5, `dependency_jars` 1, primitives 67 open and 5 static, seam types 3 open, seam members 2 open, one participant (`Picker`), `open_sites` 71. The five static sites are still `ServiceLoader.load` and `loadInstalled` value `rev.r3.Marker`, `Class.forName` value `java.lang.String`, and `getBundle` value `rev.r3.Messages` for `(String)` and `(String, Locale)`. `MyControl.byName` and `viaSuper` are still `ResourceBundle$Control.newBundle`, open, and the same member is an open `jdk_member`. The six families round 3 required are still present: `loadClass` through a JDK loader subclass, `MBeanServer.createMBean` and `instantiate`, `newBundle`, the named-string JAXP factories, `SymbolLookup.libraryLookup`, `defaultReadObject` and `readFields`.

The entry points earlier rounds classed as limits, when the constant-pool owner is the JDK type, are open `jdk_members` on the round-3 jar unless a model covers them. Measured: `getNestHost`, `getPermittedSubclasses`, `getEnclosingMethod`, `arrayType`, `getClasses`, `getDeclaredClasses`, `getInterfaces`, `getModule`, `getClassLoader`, `getProtectionDomain`, `desiredAssertionStatus`, `setContextClassLoader`, `getContextClassLoader`, `Charset.forName`, `DriverManager.getConnection` and `getDrivers`, `MessageDigest.getInstance`, `KeyFactory.getInstance`, `Cipher.getInstance`, `DocumentBuilderFactory.newInstance`, `XMLInputFactory.newInstance`, `TransformerFactory.newInstance`, `System.setProperty`, `ToolProvider.findFirst`, `ObjectInputFilter$Config.createFilter` and `setSerialFilter`, `URL.<init>`, `URL.setURLStreamHandlerFactory`. `Class.getSuperclass` and `Class.cast` are pack `jdk-lang`. The three `Class.forName` overloads are open `jdk_members`, not pack.

PetClinic, jar `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`, commit `1a87d29`, not modified. Summary: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam types 81 open and 3 pack, seam members 43 open, `open_sites` 121, seven participants (`PetClinicRuntimeHints` definition-phase, `OwnerRepository`, `PetTypeRepository`, `VetRepository` data-repository, `PetTypeFormatter`, `PetValidator`, `WebConfiguration` runtime-extension). The three pack types are `DataAccessException` and `DataIntegrityViolationException` (spring-jdbc) and `Transactional` (spring-tx). Framework split: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3. No primitive. `missing_classes` empty. The open `jdk_members` contain no `forName`, `loadClass`, `getMethod`, `getInstance` or `setProperty`.

jdeps this run, from `target/classes`, 125 destinations. The stored list `docs/reviews/T4/petclinic-jdeps-framework.txt` has 81 names. None of those 81 are missing from this jdeps output, and none are missing from the seam. The seam has three names the stored file does not: `jakarta.persistence.CascadeType`, `FetchType`, `GenerationType`. This jdeps output also names `org.springframework.samples.petclinic.model.BaseEntity`, `NamedEntity`, `Person` and `org.springframework.samples.petclinic.vet.Vet`. Those four are application types. They are not in the seam. Judgement: the three annotation enums are J8, the same accounting round 4 accepted for the "82 framework types" wording. Not a seam regression. The seam's `javax/cache` types are jakarta-ee, which is what the catalog says: `javax/cache` is not in the JDK `javax` list.

Every primitive, seam type, seam member and `jdk_member` in the six reports has status `open`, `static` or `pack`. Measured: the bad-status counts are zero.

## The design change

J7, the paragraph "After round 4", says the sweep no longer relies on the primitive list for completeness. `jdk_members` lists every JDK field and method kept code uses, resolved by a pack or open, matched by the owner named at the call. The maker says a member inherited from a modelled supertype is reported open, and that the reverse does not happen: an unclassified JDK call is still reported.

Judgement, against criterion 1 and principles §6. I accept the first half. An unclassified open `jdk_member` is a decision point. Principles §6 says anything not positively recognised is a decision point, and an open row is not a discharge. `Class.forName` on the round-3 jar is open in both lists. `Charset.forName`, `System.setProperty`, `ToolProvider.findFirst` and the no-argument JAXP factories are open `jdk_members` and not primitives, and that is enough for criterion 1 when the constant-pool owner is the JDK type. I do not accept the completeness claim. The reverse of the stated over-report is measured, and it drops a call out of both lists.

The mechanism, read from `internal/sweep/sweep.go`. `memberRef` takes `elementClass` of the owner named at the call. If that class is kept, or is on the class path, or is not `isJDK`, the function returns without recording. `primitiveFor` returns nil when the owner starts with `[`. It walks supertypes only when the owner does not start with `java/`, and `supers` adds the direct superclass or interface even when that class file is absent, then stops. `URLClassLoader`, `SecureClassLoader`, `MLet` and `PrivateMLet` are aliased to `ClassLoader`. `BuiltinClassLoader` is not. An `ldc` of a `MethodHandle` only notes the owner type. A method handle that arrives as an `invokedynamic` bootstrap argument is passed to both `primitiveFor` and `memberRef`.

`summarise` counts open primitives and open seam-member sites into `summary.open_sites`. It counts `jdk_members` by status and does not add them. `internal/census/service.go` copies `Summary.OpenSites`. Measured open `jdk_member` sites that the summary counter leaves out: round 1 has 57, round 2 has 135, round 3 has 116, round 4 has 56, round 5 has 40, PetClinic has 12. Judgement: that is a census limit. Criterion 6 asks for a status on each site, and every site has one of the three statuses. It does not ask the summary counter to include the fourth list. I am not failing criterion 6 on it.

A search of `packs/models/jdk-*.yaml` finds no `dynamic:` key and no `forName`, `loadClass`, `getInstance`, `setProperty`, `newInstance`, `getObject`, `createXMLReader`, `setLookAndFeel` or `newFactory`. `all_members: true` is only on `Override`, `FunctionalInterface`, `SuppressWarnings`, `Deprecated` and `SafeVarargs`. `Class.isInstance`, `Class.cast` and `Class.getSuperclass` are plain members. Measured on the round-3 jar, `cast` and `getSuperclass` are pack `jdk-lang`. Judgement: those three do not load a class by name, so a pack mark is not a false discharge of a §6 item 1 call. `Class.forName` is not modelled as a plain member.

## Holes

The round-5 jar is `Inherit` and `Refs`, compiled with `javac --release 21 -g --add-modules jdk.httpserver,jdk.jfr`, plus the class files `emit.go` writes. `javap -c -p` is the bytecode below.

### A kept subtype is the owner javac writes

Measured. `Inherit.onSub` line 28 is `invokevirtual rev/r5/Inherit$SubThread.getContextClassLoader`. `SubThread.onThis` line 15 is `invokevirtual getContextClassLoader` with owner `Inherit$SubThread`. `SubThread.setOnThis` line 19 is `invokevirtual setContextClassLoader` with the same owner. The report contains none of these three calls, in the primitive list or in `jdk_members`.

The same methods are reported when the owner is `Thread`. `SubThread.viaSuper` line 23 is `invokespecial java/lang/Thread.getContextClassLoader`, an open `jdk_member`. `Refs.context` line 80 is `Thread.currentThread().getContextClassLoader`, an open `jdk_member`. `CraftThread.ownedByThread` is the same open member. `CraftThread.ownedBySub`, whose owner is the kept subclass, is absent. `Thread.<init>` on `SubThread` is pack `jdk-lang`, which is the constructor, not the loader call.

`loadClass` on a direct subclass of `ClassLoader` does not escape. `primitiveFor` sees `ClassLoader` as the direct super. Measured as open primitives: `CraftLoader.ownedBySub`, `CraftLoader.ownedByLoader`, `SubLoader.onThis`, `SubLoader.viaSuper`, `SubURL.onThis`, `Inherit.onLoader`, and the bound and unbound `SubLoader::loadClass` method references. `Inherit.naming` line 59 is `invokeinterface Inherit$Mine.lookup`, and `Mine` extends `javax.naming.Context`. That call is an open primitive, category `naming-lookup`, because the direct interface is `Context`.

`CraftBuiltin` extends `jdk/internal/loader/BuiltinClassLoader`. `ownedByLoader` (owner `ClassLoader`) is an open primitive. `ownedByBuiltin` (owner `BuiltinClassLoader`) is an open `jdk_member` and not a primitive: `BuiltinClassLoader` is not a dynamic type and is not aliased to `ClassLoader`. `ownedBySub` (owner `CraftBuiltin`) is in neither list. `supers` of `CraftBuiltin` adds `BuiltinClassLoader` and stops, so the walk never reaches `ClassLoader`. Round 4 called an unexported subclass of `BuiltinClassLoader` a residual limit of the primitive list. The new list misses it too when the owner is the kept subclass.

Judgement: this is a criterion 1 defect. Context class loaders are a limit J7 now says appears in `jdk_members`. That is true for an owner of `Thread` and false for the owner javac writes on a subclass. `loadClass` on a subclass of `BuiltinClassLoader` is class loading by name, principles §6 item 1, and it is in neither list. The crafted class files are in scope on the same ground as round 2: the sweep reads class files, and javac emits the first shape on its own.

### An `ldc` of a method handle

Measured. `CraftRefs.ldcForName` is `ldc` of a `MethodHandle` of kind 6 (`REF_invokeStatic`) for `java/lang/Class.forName(String)`, then `pop`. The report contains no `ldcForName` and no primitive or `jdk_member` for that instruction. `Refs.classRef` line 40, `Class::forName` through `invokedynamic`, is an open primitive and an open `jdk_member`. `Refs.charsetRef` line 44, `Charset::forName`, is an open `jdk_member`. Read from `sweepRef`: the `invokedynamic` path calls `primitiveFor` and `memberRef` on bootstrap method-handle arguments; the `ldc` path only notes the owner. A `constant-dynamic` is recorded as an open primitive named `constant-dynamic`, and its bootstrap arguments are not walked. That last sentence is the code, not a seed.

Judgement: an `ldc` of `Class.forName` chooses a class-loading method by name. It is the same entry point as the method reference, and it is in neither list. That is a defect.

### A JDK class that is also in a dependency jar

Measured. `stub-charset.jar` contains a `java/nio/charset/Charset` whose `forName` returns null and calls nothing else. Sweeping the round-5 jar with that jar keeps `java/nio/charset/Charset` (`kept_library_classes` 1, nothing skipped). The three app sites that the plain round-5 report records as open `Charset.forName` — `CraftRefs.charset`, `Refs.charset` line 84, `Refs.charsetRef` line 44 — are absent. No other member takes their place. `Class.forName` and `XMLReaderFactory.createXMLReader` stay.

`real-charset.jar` is `Charset.class` extracted from `java.base.jmod`. It is kept. The app `forName` sites are absent. The body is swept and the report has open `jdk_members` from inside `Charset`, including `CharsetProvider.charsetForName` at `lookup2`, `lookupExtendedCharset` and `defaultCharset`. The app call itself is gone.

`real-xml.jar` is `org/xml/sax/helpers/XMLReaderFactory` and `NewInstance` from `java.xml.jmod`. Both are kept (`org/xml` is `isJDK` and not a catalog framework). `Refs.readerNamed`, `createXMLReader(String)`, stays an open primitive: `primitiveFor` does not look at whether the class is on the path. The kept bodies add open primitives `Class.forName`, `ClassLoader.loadClass`, `Class.getConstructor`, `Constructor.newInstance` (`NewInstance.newInstance`) and `ServiceLoader.load` / `iterator` (`XMLReaderFactory.lambda$findServiceProvider$0`). The no-argument `createXMLReader` leaves `jdk_members`. `javax/xml/parsers/DocumentBuilderFactory` from the same module, placed in a dependency jar, moves from `jdk_members` to an open seam member, framework `jakarta-ee`. A framework class is not kept, so its body is not swept. The call stays reported.

Judgement: a listed primitive whose owner name is the JDK type survives a vendored class. An unclassified JDK call does not. `memberRef` returns when the owner is on the path, and `closeKept` then keeps a `java.*` or `org.xml.*` class because the catalog does not call it a framework. A stub body that makes no further call drops `Charset.forName` out of the report entirely. A real `Charset` moves the decision into the body, where it survives only because that body contains another open JDK call. `javax.*` types the catalog classifies as jakarta-ee move to the seam and stay reported. The stub is the defect. The real `Charset` and the real `XMLReaderFactory` are the boundary: the app site is dropped, and the report still contains a decision point only when the body or a listed primitive supplies one.

### What the same jar does report

These are open `jdk_members` on the plain round-5 jar, and they are the cases the mechanism handles. `Class.forName` (the method reference), `Class.getNestHost`, `Class.getModule`, `Module.isNamed` (also a primitive, because `Module` is a dynamic type), `System.setProperty`, `System.out` (pack `jdk-lang`), `FileDescriptor.in` from both javac and a crafted `getstatic`, `Array.newInstance` (not a primitive: it is in `benign_members`), `Charset.forName` while `Charset` is not on the path, `ToolProvider.findFirst`, `ObjectInputFilter.Config.createFilter`, `DriverManager.getDrivers`, `MessageDigest.getInstance`, `KeyFactory.getInstance`, `Cipher.getInstance`, no-argument `DocumentBuilderFactory.newInstance`, `URL.<init>`, `URL.setURLStreamHandlerFactory`, `HttpServer.create`, `FlightRecorder.isInitialized`, `Node.getNodeName`, and both `XMLReaderFactory.createXMLReader` overloads. `[Ljava/lang/String;.clone` from javac and from the crafted class is an open `jdk_member`. `[Ljava/lang/Class;.forName` is an open `jdk_member` and not a primitive. `[I.clone` is in neither list: `elementClass` of a primitive array is `""`, and `isJDK("")` is false.

Judgement: the reference-array `forName` is reported, so it is not an escape. The missing primitive classification of an array owner, and the dropped primitive-array `clone`, are limits. `clone` on an `int[]` is not a point where code enters or is chosen by name. `com.sun`, `jdk.jfr` and `org.w3c` are recorded when the owner is that type. I did not compile a `sun.misc.Unsafe` call; it needs `--add-exports`. `Unsafe` remains a dynamic type, so a call whose owner is `sun/misc/Unsafe` would be a primitive. That sentence is the catalog, not a seed.

## Verdict

### 1. Three lists — PARTLY MET

The three lists are present, and the fourth list reports a JDK call whose named owner is the JDK type. Round 4's seven are primitives. The round-3 limits named above are open `jdk_members` in that case, and I accept an unclassified open `jdk_member` as reported for this criterion. `Inherit.onSub`, `SubThread.onThis` and `SubThread.setOnThis` are calls through which a context class loader is read or installed, javac emits them with the kept subclass as owner, and they appear in neither list. `CraftBuiltin.ownedBySub` (`loadClass`), `CraftRefs.ldcForName` (`Class.forName`) and the app `Charset.forName` sites beside `stub-charset.jar` are the same defect in the other shapes the brief asked for.

The change that would satisfy me:

- When `memberRef` would return because the owner is kept or on the path, walk supertypes the way `primitiveFor` does, including the direct super whose class file is absent, and record the member on the JDK type that declares it, open unless that type's model lists the member. Alias `jdk/internal/loader/BuiltinClassLoader` to `ClassLoader` the way `URLClassLoader` already is, so a subclass two steps down is still `loadClass`.
- Run `primitiveFor` and `memberRef` on an `ldc` of a `MethodHandle`, as the `invokedynamic` path already does.
- Record an `isJDK` call in `jdk_members` even when a class of that name is also in a dependency jar, and still sweep that class's body.

Closing only the javac context-class-loader lines would leave `loadClass` on a `BuiltinClassLoader` subclass, the `ldc` of `Class.forName`, and a vendored `Charset.forName` unreported. I would not accept that as criterion 1 met.

### 2. Default-deny for a framework reference — MET

The criterion's subject is a framework reference with no model entry. Measured: the seam counts on rounds 1, 2 and 3 and on PetClinic match the post-round-4 summaries, the unmodelled seeded calls stay open (`trimWhitespace`, `ClassUtils.forName`, `Assert.notNull(Object, Supplier)`, `Assert.isTrue`, the two-argument `findField`, the three-argument `findMethod`), and a modelled call with a constant-settled argument stays pack. A `javax` type that is also a catalog framework moves to an open seam member rather than disappearing. Judgement: the JDK holes are criterion 1. They are not a framework reference, and failing criterion 2 on them would be a ground the criterion does not contain. The maker's sentence that the JDK is now default-denied like a framework is the claim criterion 1's holes refute. It does not reopen criterion 2.

### 3. Byte-identical output — MET

Measured. Three working directories match for all six jars. The two extra-jar orders match each other. The body equals the fat-jar report once `summary.dependency_jars` is zeroed.

### 4. PetClinic seam — MET

Measured. All 81 names in `docs/reviews/T4/petclinic-jdeps-framework.txt` are in the seam. The three extra seam names are the annotation enums J8 accounts for. The four application types jdeps also names are not seam types. Judgement: the same reading as round 4. The criterion's "82" is that re-derivation, and this run matches it.

### 5. Seeded reflective load, condition, and unmodelled call — MET

Measured. The round-1 counts are the published ones, including the unclassified participant and the three kept library classes (`LibCondition` among them). `ClassUtils.forName` and `StringUtils.trimWhitespace` are open. The round-2 condition and reflection seeds match the published modelcheck lines.

### 6. Each site marked static, pack, or open — MET

Measured. No status outside those three, on primitives, seam types, seam members or `jdk_members`, in any of the six reports. The static values on rounds 1 and 3 are the ones the earlier reviews named.

## Limits that travel with this verdict

These are not the reason criterion 1 fails. They stay even after the three changes above, unless a later change removes them.

- Owner matching over-reports. A member whose named owner is a JDK type is open unless that exact type's model lists it. A member inherited from a modelled supertype shows as open. That is the direction J7 states, and it is the safe one. The defect above is the other direction.
- `summary.open_sites`, and the census that copies it, ignore open `jdk_members`. The counts are the ones in the design section.
- Data-borne code. J7 still says an XSLT extension function inside a stylesheet is not a call and is not reported. I did not re-seed one.
- Service providers in a dependency jar. `ServiceInLib` and `ServiceCondition` are absent from the round-2 report. The `ServiceLoader` call in kept code is what is reported.
- `primitiveFor` stops at the first JDK type that is not on the class path. A grandparent is invisible unless an alias names it. `BuiltinClassLoader` is the case in this round.
- An array owner is not classified as a primitive. A reference array is still an open `jdk_member`. A primitive array is dropped. `int[].clone` is the measured case, and it is not an entry point.
- A real vendored JDK class drops the app call and keeps a decision point only when its body contains one. Real `Charset` still has `CharsetProvider.charsetForName`. The stub does not.
