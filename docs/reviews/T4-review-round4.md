# T4 review, round 4: the decision-point sweep

Reviewer: Grok 4.7. Maker of the fix under review: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago sweep` after commit `e2c3b40` ("Report the JDK families round 3 of the T4 review found missing").
That commit is an ancestor of `HEAD`. No later commit touches `packs/catalog.yaml`, `internal/sweep`, `internal/appjar`, `internal/classfile` or `docs/judgement-calls.md`.
The binary measured here was built with `GOWORK=off go build -o <scratch>/bin/jago ./cmd/jago` from these blobs: `internal/sweep/sweep.go` `ba81d0d276b3278e750394dbc129dd7ee2b5034a`, `packs/catalog.yaml` `0ccd423044d5910e8995d32c2dd46bb6c680a425`, `docs/judgement-calls.md` `5cd0414e249c15c1ce406cf546550680d0e128fb`. Re-checked at `e04c3d5`; the three blobs were unchanged, so the sweeps were not repeated.
Round 1: [docs/reviews/T4-review.md](docs/reviews/T4-review.md). Round 2: [docs/reviews/T4-review-round2.md](docs/reviews/T4-review-round2.md). Round 3: [docs/reviews/T4-review-round3.md](docs/reviews/T4-review-round3.md).
This round's seeds: [docs/reviews/T4-round4](docs/reviews/T4-round4/README.md).

**Verdict: T4 cannot be marked achieved.**

Criteria 2, 3, 4, 5 and 6 hold. Criterion 1 does not.
The six families round 3 named are now reported. Nothing from rounds 1 and 2 has regressed, and PetClinic's primitive list is still empty.
The misses below are inside principles §6 item 1. J7 now says the six round-3 families are reported, which is accurate, and it does not name these new ones as deferred. The generic sentence that a JDK API outside the primitive list is omitted does not cover a §6 item 1 miss. Do not narrow 🎯T4 to drop them.

Sentences that say "measured" are the sweep report, the JDK 21.0.13.1+2 bytecode (`javap -c -p` on Temurin at `/usr/libexec/java_home -v 21`), or a hash. Sentences that say "judgement" are this reviewer's reading of principles §6 and of J7.

```
GOWORK=off go test -count=1 ./internal/sweep/ ./internal/classfile/ ./internal/appjar/
```

`ok github.com/marcelocantos/jago/internal/sweep 1.630s`. `internal/classfile` and `internal/appjar` have no test files.

## The six round-3 families

All six are fixed. Measured on the round-3 jar, recompiled with `--enable-preview --release 21` and swept again. The report is 67 open primitives and 5 static (round 3 published 47 open and 5 static). The twenty added open sites are exactly the rows below. Seam types (3 open), seam members (2 open), the one definition-phase participant (`Picker`, naming `Marker`, `Chain`, `Chosen`, `Outer$Inner`), the five kept classes and the three `missing_classes` are unchanged. `open_sites` moved from 51 to 71, the same twenty.

The five static sites are still the five round 3 named: `ServiceLoader.load` and `loadInstalled` value `rev.r3.Marker`, `Class.forName` value `java.lang.String`, and `getBundle` value `rev.r3.Messages` for both `(String)` and `(String, Locale)`.

1. **Loaders reached through a JDK loader subclass.** Fixed. `Loaders.SubURL.inherited` line 38 is `ClassLoader.loadClass`, open. `Loaders.onMLet` line 63 and `onMLetAsLoader` line 69 are the same. `SubURL.viaSuper`, `onURL`, `onParameter`, `Sub` and `Sub2` stay reported.
2. **`MBeanServer.createMBean` and `instantiate`.** Fixed. `Outside.mbean` line 120 is `MBeanServer.createMBean`, open, category `instantiation-by-name`. `Outside.mbeanNew` line 124 reports both `MBeanServer.instantiate` and `MBeanServerFactory.newMBeanServer`. The `instantiate` site is the one §6 requires. `newMBeanServer` takes no class name; reporting it is the whole-package denial. Judgement: conservative over-report, not a defect.
3. **`ResourceBundle.Control.newBundle`.** Fixed. `Overloads.MyControl.byName` line 83 and `viaSuper` line 87 are `ResourceBundle$Control.newBundle`, open. `MyControl.<init>` and `stockControl` (`Control.getControl`) are also reported, because `ResourceBundle$Control` is now a dynamic type. Round 3 said `getControl`'s absence was not a defect. Judgement: reporting it is conservative.
4. **JAXP overloads that take an implementation class name.** Fixed for the four round 3 seeded: `Outside.documentsNamed` line 64 `DocumentBuilderFactory.newInstance`, `saxNamed` line 69 `SAXParserFactory.newInstance`, `transformersNamed` line 86 `TransformerFactory.newInstance`, `schemaNamed` line 91 `SchemaFactory.newInstance`. All open, category `class-load`. The no-argument calls `documents`, `transformers` and `xmlInput` stay absent, as round 3 classed them.
5. **`SymbolLookup.libraryLookup`.** Fixed. `Outside.library` line 140 reports `SymbolLookup.libraryLookup` and `Arena.global`, both open, category `native`. `Arena.global` is the whole-package denial. Judgement: conservative.
6. **`defaultReadObject` and `readFields`.** Fixed. `BenignCalls.Holder.readObject` line 79 is `defaultReadObject`. `BenignCalls.MyIn.fields` line 89 and `BenignCalls.fields` line 106 are `readFields`. All open. `close` stays unreported: `MyIn.shut`, `viaSuperClose` and `BenignCalls.shut` are absent.

`Outside.xmlInputId` line 78, `XMLInputFactory.newFactory(String, ClassLoader)`, is now reported. Round 3 classed that call as a disclosed limit because the string is `XMLInputFactory.class.getName()`, a factory id, not an implementation class name. Judgement: the new report is conservative. It is not a regression of a required site. The same bytecode shape is discussed under `when:` below.

Round 3's other disclosed absences stayed absent. Measured: the complete primitive list contains `ClassProbes.listed` (`getMethod`) and no other `java.lang.Class` probe (`getNestHost`, `getPermittedSubclasses`, `getClasses`, `getClassLoader` and the rest of `ClassProbes`). It does not contain `contextLoader`, `charset`, `digest`, `keys`, `cipher`, `driver` or `drivers`, `properties` (`System.setProperty`), `toolSpi` (`ToolProvider.findFirst`), `filter` or `filterSet`, or `url` / `handlerFactory`. `toolJavac` (`ToolProvider.getSystemJavaCompiler`) stays reported, which is the pre-existing `javax/tools/` denial, not a change to `findFirst`. `DeniedCalls` script, proxy, instrument, RMI and JNDI sites stay reported. `Runtime.exec`, `ProcessBuilder.<init>` and `XMLDecoder.<init>` stay reported.

## Rounds 1 and 2, and PetClinic

Measured. Each jar was swept from the repo, from `/tmp` and from the scratch root. The three files match. Adding `extra-a.jar` then `extra-b.jar`, and the reverse, also match each other. Zeroing `summary.dependency_jars`, the extra-jar body equals the fat-jar report for every jar below.

| Run | SHA-256 | Bytes |
|---|---|---|
| Round-1 seed, three directories | `467477382d5dc402d47da6396c5a15b630d4ec97e0d5cf3941c3402e2b175118` | 27712 |
| Round-1 plus the two extra jars, both orders | `1e21017048c1f6ae88dfc08e976b618299d8e844fcca4f21d35eb1b7dd779d6e` | 27712 |
| Round-2 jar, three directories | `6a7049ea6e331e2d0b6da1e736a7bc4bd6017d9c203a028700a6e48b686d25f2` | 42234 |
| Round-2 plus the two extra jars, both orders | `22bf04861e9a13f5d1158af0616597ef7bd15aef06a08026231e7418770461a7` | 42234 |
| Round-3 jar, three directories | `7e07e7e5979c4e715dc4e4371e15e4b6a6de6a445f053de8698da9ace457c7d7` | 22071 |
| Round-3 plus the two extra jars, both orders | `4cc76cc35c6f9d84892200e0cdf1a886726232e630b3176fc0c208bc8b82cdd8` | 22071 |
| PetClinic, three directories | `7abc94bc09abe063ee3edcf7129ac582ca9e0f8950afd644d4920ef63f06ab88` | 74997 |
| PetClinic plus the two extra jars, both orders | `747c30c52166cb87119e62234ac4e697f92df694638eb9303904b5a0fe273a05` | 74997 |
| Round-4 jar, three directories | `3c6b8902eed1803798fbd0c08766eed408870f75829e5c660a21d2b1b4bdd5b4` | 8897 |
| Round-4 plus the two extra jars, both orders | `9044f6dcc46bddb32992f35de4afae010b2158a2afdd0f954ed722c4b1535763` | 8897 |

The round-1, round-2 and PetClinic digests are the ones round 3 published. Those reports are byte-identical, so nothing in them moved. Round 3 did not publish a round-2 extra-jar digest; the one above is new, and its body equals the round-2 report. The round-3 digest changed, from `41a5f09d33ccdcae240ba78a713c9e1c36e115ee38d11f4619ffc4f8a79714cd` (16629 bytes) to the row above (22071 bytes), because the fix added the twenty sites. That is the intended change, not a reproducibility failure.

Round-1 summary, unchanged: `app_classes` 33, `kept_library_classes` 3 (`FactoryOnly`, `Helper`, `LibCondition`), `dependency_jars` 1, primitives 45 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 58. The five static primitives are still `foldedConcat` (`rev.seed.Folded`), `inlined` (`java.util.ArrayList`), the second `forName` in `concatThenFixed` (`java.lang.Integer`), `resourceFixed` (`java/lang/String#java/lang/String.class`) and the one-argument `ServiceLoader.load` (`rev.seed.Marker`). The round-1 eleven stay in that report because the bytes match: three-argument `Class.forName`, `findVirtual` on `virtualDynamic` and `virtualFixed`, `valueOfPick`'s `getMethod`, `forNameRef` and its lambda, `trimWhitespace`, `LibCondition` as definition-phase through `SpringBootCondition`, one-argument `ServiceLoader.load` static and the two-argument load open, `FactoryOnly` kept via `revlib.jar` `spring.factories`, `findClass` and `findSystemClass`, `invokeExact` and `asInterfaceInstance`, `ChosenBySelector` named by `Picker`. `MethodType.methodType` is still reported beside `invokeExact`. Judgement, carried from round 3: that is over-report from the `java/lang/invoke/` denial, not a dropped site.

`modelcheck.go` on the round-1 jar, measured: `StringUtils.trimWhitespace` open, reason "argument 0 can name code and is not a constant at rev/seed/FrameworkUses line 20"; `ClassUtils.forName` open, same reason at line 24; `Assert.notNull(Object, String)` status `pack` pack `review`; `Assert.notNull(Object, Supplier)` open; `Assert.isTrue` open.

Round-2 summary, unchanged: `app_classes` 27, `kept_library_classes` 14, `dependency_jars` 1, primitives 78 open and 31 static, seam types 12 open, seam members 13 open, participants 2 definition-phase and 2 registered, `open_sites` 100. `modelcheck.go`: `ReflectionUtils.findField(Class, String)` open, pack `round2`, reason "argument 1 can name code and is not a constant at rev/r2/FrameworkCalls line 36"; the three-argument `findField` is `pack`; `findMethod(Class, String)` is `pack`; `findMethod(Class, String, Class[])` is open because argument 1 is not constant at line 28; `SelectorTarget.use` line 8 `Assert.notNull` is open. `ServiceInLib` and `ServiceCondition` inside `revlib.jar` stay absent. Judgement: that is the J7 limit on `META-INF/services` in a dependency jar.

PetClinic, jar `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`, not modified. Summary unchanged from round 3: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, primitives empty, seam types 81 open and 3 pack, seam members 43 open, `open_sites` 121, participants the same seven (`PetClinicRuntimeHints`, `OwnerRepository`, `PetTypeRepository`, `VetRepository`, `PetTypeFormatter`, `PetValidator`, `WebConfiguration`). The three pack types are `DataAccessException` and `DataIntegrityViolationException` (spring-jdbc) and `Transactional` (spring-tx). Framework split: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3. No primitive, so the new package denials did not flood it. No JDK-looking seam type. No unparsed class. `missing_classes` empty.

jdeps this run: 125 destinations, 85 classified as framework by a prefix check and 40 as JDK. The stored list `docs/reviews/T4/petclinic-jdeps-framework.txt` has 81 names. None of those 81 are missing from this jdeps output, and none are missing from the seam. This jdeps output has four names the stored file does not: `org.springframework.samples.petclinic.model.BaseEntity`, `NamedEntity`, `Person` and `org.springframework.samples.petclinic.vet.Vet`. Those are application types. The prefix check called them framework because they do not start with `java`, `javax` or `jdk`. They are not in the seam, and they are not framework types. The seam has three names the stored file does not: `jakarta.persistence.CascadeType`, `FetchType`, `GenerationType`. Judgement: that is J8, the annotation enums jdeps omits. Not a seam regression.

Every primitive, seam type and seam member in the five reports has status `open`, `static` or `pack`. Measured: the bad-status counts are zero.

## The `when:` restriction

`primitiveFor` reports a listed primitive only when the parameter descriptor, up to and including `)`, is one of the `when:` strings. Other overloads of that method are not primitives. Measured in `internal/sweep/sweep.go`. The catalog lists `when:` for `DocumentBuilderFactory.newInstance`, `SAXParserFactory.newInstance`, `TransformerFactory.newInstance` and `DatatypeFactory.newInstance` at `(Ljava/lang/String;Ljava/lang/ClassLoader;)`, for `SchemaFactory.newInstance` and `XPathFactory.newInstance` at `(Ljava/lang/String;Ljava/lang/String;Ljava/lang/ClassLoader;)`, and for `XMLInputFactory`, `XMLOutputFactory` and `XMLEventFactory` `newFactory` at `(Ljava/lang/String;Ljava/lang/ClassLoader;)`.

The round-4 jar's complete primitive list is 32 open sites and nothing else. These `when:` calls are in it: `Factories.documentNamed` line 28, `saxNamed` line 48, `transformerNamed` line 64, `schemaNamed` line 72, `schemaW3c` line 76 (the W3C URI plus the Xerces class name), `xpathNamed` line 89, `datatypeNamed` line 97, `xmlInputFactoryId` line 105, `xmlOutputFactoryId` line 117, `xmlEventFactoryId` line 125.

These calls are absent, which is what the `when:` list says: `documentNoArg`, `documentDefault` (`newDefaultInstance` news the Xerces class directly), `documentNsNoArg`, `saxNoArg`, `saxNsNoArg`, `transformerNoArg`, `schemaLang`, `xpathNoArg`, `xpathUri`, `datatypeNoArg`, `xmlInputNoArg`, `xmlOutputNoArg`, `xmlEventNoArg`, `xmlInputInstanceId`.

Bytecode, measured, decides which of the omitted overloads load a caller-supplied class name:

- `DocumentBuilderFactory.newInstance()` and `newNSInstance()` call `FactoryFinder.find` with a hardcoded implementation name. `newDefaultInstance` news that class. Same shape for `SAXParserFactory`. Judgement: provider selection. Round 3's disclosed limit. Staying unreported is right.
- `DocumentBuilderFactory.newNSInstance(String, ClassLoader)` passes `aload_0` to `FactoryFinder.newInstance`, the same instruction sequence as `newInstance(String, ClassLoader)`, which is in `when:`. `FactoryFinder.getProviderClass` then calls `Class.forName(String, boolean, ClassLoader)` on that string. `SAXParserFactory.newNSInstance(String, ClassLoader)` is the same. `Factories.documentNsNamed` line 40 and `saxNsNamed` line 56 are absent. Judgement: this is the JAXP class-name family round 3 required, with the overload name left off the `when:` list. A defect. See below.
- `XPathFactory.newInstance(String)` calls `XPathFactoryFinder.newFactory` on the URI. `SchemaFactory.newInstance(String)` calls `SchemaFactoryFinder.newFactory` on the schema language. The three-argument overloads, which take the class name, are in `when:` and are reported (`xpathNamed`, `schemaNamed`). Judgement: the one-string overloads select among installed providers. Round 3 classed that shape as a disclosed limit. Staying unreported is right. J7 names "the no-argument JAXP factories" and does not name these two overloads. It does not claim they are reported. The general sentence covers them. Naming them beside the no-argument factories would be more exact. That wording gap is not a criterion failure.
- `DatatypeFactory.newInstance()` is the no-argument lookup. The `(String, ClassLoader)` overload is in `when:` and `datatypeNamed` is reported. `datatypeNoArg` is absent. Right.
- `XMLInputFactory.newInstance()` and `newFactory()` call `FactoryFinder.find` with a hardcoded implementation. Both `newInstance(String, ClassLoader)` and `newFactory(String, ClassLoader)` call `FactoryFinder.find(XMLInputFactory.class, aload_0, loader, null)`. The string is a factory id, not an implementation class name. `XMLOutputFactory` and `XMLEventFactory` have the same pair. `when:` lists only `newFactory`, so `xmlInputFactoryId`, `xmlOutputFactoryId` and `xmlEventFactoryId` are reported, and `xmlInputInstanceId` stays absent. Judgement: the reported StAX `newFactory` calls are conservative over-reporting of a factory id, the same limit round 3 named for `xmlInputId`. J7's phrase "the JAXP factory overloads that take an implementation class name" is inexact for these three `newFactory` entries. Not a criterion failure.

## Package denial and loader aliasing

`javax/management/` is denied whole, category `instantiation-by-name`. `java/lang/foreign/` is denied whole, category `native`. Measured on `Surface`: `segment` reports `MemorySegment.ofArray`; `arena` reports `Arena.ofConfined` and `Arena.close`; `library` reports `Arena.global` and `SymbolLookup.libraryLookup`; `mbeanCount` reports `MBeanServer.getMBeanCount`; `query` reports `ObjectName.<init>` and `MBeanServer.queryNames`; `newServer` reports `MBeanServerFactory.createMBeanServer`. `Surface.mxBean` (`ManagementFactory.getMemoryMXBean`, `MemoryMXBean.getHeapMemoryUsage`) is absent. `java.lang.management` is not under `javax/management/`. Judgement: ordinary platform MXBean reads do not flood. The members that do flood are any `javax.management` member and any `java.lang.foreign` member, including ones that do not load code. PetClinic's empty primitive list is the check that this does not hit that app. Conservative, not a defect against the criteria.

The alias in `primitiveFor` appends `java/lang/ClassLoader` when any owner is `java/net/URLClassLoader`, `java/security/SecureClassLoader`, `javax/management/loading/MLet` or `javax/management/loading/PrivateMLet`. It runs even though those classes are not in the app. Measured on `Loaders`:

- `SubSecure.inherited` line 18 and `viaSuper` line 22 and `onSecure` line 58 are `ClassLoader.loadClass`. `SubSecure.<init>` is `SecureClassLoader.<init>`. `parent` line 26 is `SecureClassLoader.getParent`.
- `Mid.<init>` and `SubMid.<init>` are `URLClassLoader.<init>`. `SubMid` extends `Mid`, which extends `URLClassLoader`, so the walk sees `URLClassLoader` as `Mid`'s superclass name and the alias fires. `SubMid.inherited` line 39 is `ClassLoader.loadClass`. `urls` line 43 is `URLClassLoader.getURLs`.
- `SubPrivate.inherited` line 53, `onPrivate` line 66 and `onMLet` line 62 are `ClassLoader.loadClass`. `SubPrivate.<init>` is `PrivateMLet.<init>`.

Judgement: `getParent` and `getURLs` do not load a class. Reporting them is the dynamic-type rule. Conservative.

`jdk.internal.loader.BuiltinClassLoader` is not in the alias list, and `supers` does not open JDK classes, so a subclass whose direct superclass is that unexported type would not be aliased to `ClassLoader`. Judgement: a residual limit. Naming it needs `--add-exports`. It is not a call ordinary kept code makes, and it is not one of the public loaders round 3 required. J7's general sentence covers it.

## Round-4 seeds: what else §6 item 1 requires

The round-4 jar has no seam and no participants (`app_classes` 10, `kept_library_classes` 0, `dependency_jars` 0, `missing_classes` empty). The 32 primitives are the `when:` factories, the loader aliases and the two denied packages, all listed above. Everything else in `Factories`, `Names` and `Serial` is absent. Each absence was checked against JDK 21 bytecode.

### Defects

These calls load code by a caller-supplied class name, or deserialise a stream that names types. The sweep does not report them. J7 does not name them.

1. **`DocumentBuilderFactory.newNSInstance(String, ClassLoader)` and `SAXParserFactory.newNSInstance(String, ClassLoader)`.** `Factories.documentNsNamed` line 40 and `saxNsNamed` line 56. Measured: both pass the caller's string to `FactoryFinder.newInstance`, the same path as the `newInstance` overloads that are reported. Absent.
2. **`RowSetProvider.newFactory(String, ClassLoader)`.** `Factories.rowsetNamed` line 133. Measured: `getFactoryClass` calls `ClassLoader.loadClass` on the factory class name and, on `ClassNotFoundException`, `Class.forName`. Absent. The no-argument `newFactory` reads a system property and then the service loader. Judgement: that no-argument shape is the disclosed limit round 3 already names (a class name from a property). `rowsetNoArg` staying absent is right.
3. **`XMLReaderFactory.createXMLReader(String)`.** `Factories.readerNamed` line 147. Measured: it calls `loadClass(loader, className)`, which calls `NewInstance.newInstance` on that string. Absent. Deprecated, and still in this JDK. The no-argument `createXMLReader` takes the class name from the `org.xml.sax.driver` property, a service provider, or a hardcoded Xerces class. Judgement: property and service selection, the same disclosed limit. `readerNoArg` staying absent is right.
4. **`UIManager.setLookAndFeel(String)`.** `Names.lookAndFeel` line 16. Measured: the string `javax.swing.plaf.metal.MetalLookAndFeel` is a fast path that news `MetalLookAndFeel`. Every other string goes to `SwingUtilities.loadSystemClass`, which is `Class.forName(String, true, context class loader)` and then `Class.newInstance`. Absent.
5. **`DataFlavor(String)`.** `Names.flavor` line 20. Measured: `initialize` reads the MIME parameter whose name is `class`. When that parameter is absent and the base type is not `application/x-java-serialized-object`, the representation is `java.io.InputStream` and no class is loaded. When the parameter is present, `tryToLoadClass` calls `Class.forName` on it. The seed passes the MIME string through as a parameter, so this run did not feed a particular `class=` value. The call is unreported either way: there is no `Names.flavor` row. Judgement: a caller-supplied class name inside the `class=` parameter is class loading by name. It is not provider selection, and it is tighter than the URL-handler limit.
6. **`AbstractResourceBundleProvider.getBundle` when a format is `java.class`.** `Names.Bundles` uses the no-argument constructor. Measured: that constructor passes only `java.properties`. `getBundle0` calls `loadResourceBundle` only when a format equals `java.class`, and that path's lambda is `Class.forName(Module, bundleName)`. The seeded `Bundles.load` line 25 therefore does not itself load a class. There is no `Names` row at all, so a provider constructed with `java.class` is unreported too. Judgement: that class-format path is the same family as `Control.newBundle`, which round 3 required even though `ResourceBundle.getBundle` was already listed. The properties-only call is resource lookup of the kind `ResourceBundle.getBundle` already covers; the defect is the class-format entry point.
7. **`SealedObject.getObject` and `SignedObject.getObject`.** `Serial.sealedCipher` line 11 is `getObject(Cipher)`. Measured: it calls `getExtObjectInputStream`, which constructs `javax.crypto.extObjectInputStream` (an `ObjectInputStream`) over the decrypted bytes, then `ObjectInput.readObject`. `Serial.sealedKey` line 15 is `getObject(Key)`, which calls `unseal`, which reaches the same `readObject`. `getObject(Key, String)` also calls `unseal`; the seed does not call that overload directly. `Serial.signed` line 19 is `SignedObject.getObject`, which is `new ObjectInputStream(bytes).readObject()`. None of the three seeded calls appear. The type names are in the byte stream, not in a Java string argument. Judgement: that is the same shape as `ObjectInputStream.readObject`, which §6 item 1 requires and which the sweep already reports when kept code calls it. A call that deserialises from inside `SealedObject` or `SignedObject` is a decision point in kept code the sweep does not see. Same precedent as `libraryLookup`: a sibling of a covered family is still required.

`SyncFactory.getInstance(String)`, `Factories.syncByName` line 137, is absent, and that absence is right. Measured: if the id is not in the `implementations` map, the method returns `new RIOptimisticProvider` and does not `Class.forName` the argument. `Class.forName(providerID, true, context loader)` runs only when the id is already registered. Judgement: selection among installed providers, the same limit as `XPathFactory.newInstance(String)`. A future change that reports every `getInstance` would be papering over a limit.

### Limits, and whether J7 names them

J7's "still true and still a limit" paragraph still matches the round-3 absences re-checked above: other `Class` methods, context class loaders, `Charset.forName`, `MessageDigest` / `KeyFactory` / `Cipher.getInstance`, `DriverManager`, the no-argument JAXP factories and factory ids set through system properties, `System.setProperty` of provider keys, `ToolProvider.findFirst`, `ObjectInputFilter`, URL handlers, XSLT extension functions, and service providers under `META-INF/services` in a dependency jar. Those stayed unreported. The paragraph is accurate.

Also limits, judged the same way, and covered by the general sentence rather than by a named entry:

- `XPathFactory.newInstance(String)` and `SchemaFactory.newInstance(String)`, as above.
- `SyncFactory.getInstance(String)`, as above.
- No-argument `RowSetProvider.newFactory` and no-argument `XMLReaderFactory.createXMLReader`.
- `AbstractResourceBundleProvider.getBundle` on the properties-only constructor.
- An unexported subclass of `jdk.internal.loader.BuiltinClassLoader`.
- `JEditorPane.createEditorKitForContentType(String)`. Not seeded. The argument is a content type; the class name is one previously registered. Judgement: a registry, the same shape as `System.setProperty` of a provider key.

J7's claim that the six round-3 families are now reported is accurate. It does not claim the seven families in the defect list are reported, and it does not defer them by name. Judgement: they cannot hide behind "a JDK API outside the primitive list is not flagged."

## Criteria

1. **The three lists** — PARTLY MET. The lists are present on the round-1 jar, the round-2 jar, the round-3 jar, the round-4 jar and PetClinic. The six families round 3 named are reported, and rounds 1 and 2 are byte-identical to the reports round 3 already accepted. The sweep still misses these calls in kept code, each required by principles §6 item 1: `Factories.documentNsNamed` and `saxNsNamed` (`newNSInstance(String, ClassLoader)`), `Factories.rowsetNamed` (`RowSetProvider.newFactory(String, ClassLoader)`), `Factories.readerNamed` (`XMLReaderFactory.createXMLReader(String)`), `Names.lookAndFeel` (`UIManager.setLookAndFeel(String)`), `Names.flavor` (`DataFlavor(String)` when the MIME type carries a `class=` parameter), `AbstractResourceBundleProvider.getBundle` after construction with format `java.class`, and `Serial.sealedCipher`, `sealedKey` and `signed` (`SealedObject.getObject`, `SignedObject.getObject`). What would satisfy: report those calls, or name exactly these families in J7 as deferred. A repeated "the rest of the JDK is omitted" does not name them.

2. **Default-deny** — MET. An unmodelled framework reference is reported. The round-1 seam types are all `open`. `trimWhitespace` and `ClassUtils.forName` are `open` with the non-constant-argument reason. `SelectorTarget`'s `Assert.notNull` is `open`. `ReflectionUtils.findField(Class, String)` is `open` for the same reason, and the constant overload is `pack`. The three PetClinic `pack` types have model entries. No JDK type entered the seam.

3. **Byte-identical** — MET. The table above. Three working directories, and both orders of two extra jars, for every jar including PetClinic.

4. **PetClinic seam** — MET, on J8's reading. All 81 names in the stored jdeps framework list are in the seam, plus the three annotation enums. The four extra names in this run's jdeps output are application types. No JDK type entered the seam. The primitive list is empty.

5. **Seeded load, condition and unmodelled call** — MET. The round-1 report is byte-identical to the one round 3 accepted, so it still reports `Class.forName`, keeps `LibCondition` as definition-phase through `SpringBootCondition`, and reports `Assert` and `trimWhitespace` as `open`.

6. **Each site static, pack, or open** — MET. Every primitive, seam type and seam member in these reports has one of those statuses. The static marks that remain are the ones round 3 already accepted, because those reports did not change by a byte. No new static mark appears in the round-3 or round-4 reports beyond the five round-3 static sites.

## What travels with this verdict

T4 stays unachieved until criterion 1 is met by reporting the seven families, or by naming exactly those families in J7 as deferred.

These limits are already disclosed and stayed disclosed. They are not a reason to refuse the target once the seven families are reported or named:

- J7's named list: other `java.lang.Class` methods, context class loaders, `Charset.forName`, `MessageDigest` / `KeyFactory` / `Cipher.getInstance`, `DriverManager`, the no-argument JAXP factories and factory ids set through system properties, `System.setProperty` of provider keys, `ToolProvider.findFirst`, `ObjectInputFilter`, URL handlers, XSLT extension functions inside a stylesheet, and `META-INF/services` providers in a dependency jar.
- `XPathFactory.newInstance(String)` and `SchemaFactory.newInstance(String)`: provider and schema-language selection. The general sentence covers them.
- `SyncFactory.getInstance(String)`: `Class.forName` only for an id already in the registry.
- No-argument `RowSetProvider.newFactory` and no-argument `XMLReaderFactory.createXMLReader`.
- The properties-only `AbstractResourceBundleProvider` constructor.
- `jdk.internal.loader.BuiltinClassLoader`, unexported, not aliased.
- The StAX `newInstance(String, ClassLoader)` factory-id overload, which stays unreported while the identical `newFactory` overload is reported.

Over-reporting that should stay noted and is not a defect: every `javax.management` member and every `java.lang.foreign` member; `ClassLoader.getParent` and `URLClassLoader.getURLs`; `ResourceBundle.Control.<init>` and `getControl`; the three StAX `newFactory(String, ClassLoader)` calls. Platform MXBean reads are not in that flood.
