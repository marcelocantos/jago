# T4 review, round 12

**Do not mark 🎯T4 achieved at `99a2b6fb`.** All seven round-11 omissions are fixed. The new counterexamples include a Spring Data query that returned an owner, a configuration class that created a bean, and an ordinary formatter that ran from a dependency jar. Their required entries are missing.

| # | Acceptance criterion | Verdict | Evidence |
|---|---|---|---|
| 1 | Dynamic primitives, framework references, and startup participants | **PARTLY MET** | All seven repaired primitives and every direct framework instruction examined in PetClinic REST are present. Spring registration, executable dependency bodies, and references encoded in annotations have omissions. |
| 2 | Every unmodelled framework reference is reported | **PARTLY MET** | The seeded overload checks pass. Counterexamples include `Query.value`, `StringUtils.trimAllWhitespace(String)`, and a runtime-visible `@Nullable` type use. |
| 3 | Byte-identical repeat runs | **MET** | Identical bytes across working directories for PetClinic and the historical fixtures below. Reversing the order of two extra jars also preserved the output. |
| 4 | PetClinic contains the recorded framework seam | **MET** | Fresh `jdeps` reproduced the 121 frozen external names. All 81 framework names are in the seam, alongside three additional enum types. All 40 JDK names are outside it. This uses J8's documented correction of 82 to 81. |
| 5 | Seeded reflective load, condition, and unmodelled call | **MET** | `ReflectiveLoads.concatenated` line 28 is an open `Class.forName`. `PlainCondition` is definition-phase via Spring `Condition`. `FrameworkUses.text` line 12 and its lambda line 16 both report `StringUtils.hasText(String)` open. |
| 6 | Reported sites are static, pack, or open as appropriate | **MET** | Forty REST framework members, forty Reitti JDK members, two real static bundle sites, the seeded overloads, and the round-11 static audit supported the emitted statuses. A reference missing altogether counts under 1 and 2. |

These verdicts are **judgement** against the six ledger clauses. The JVM results and report comparisons below are **measured** unless explicitly attributed to an earlier round. Reporting a class under `referenced_by` records an outgoing type reference. It does not identify that class as a Spring participant or identify the member its bytecode or annotations reference.

## What was reviewed

The shipped CLI built in a locked, detached worktree. Its Go build stamp was `99a2b6fb899060afc5a4231bd215957d489e00ca`, clean. No overlay was needed. The comparison CLI's stamp was `5c2a9a0dc90a0c34e701f7f629fbd5b669a6efda`, clean. The witnesses used Temurin 21.0.13.1 and, for the alternate multi-release selection and Reitti disassembly, Temurin 25.0.5.1. All service archives were read-only. [Commands and artifact guide](T4-round12/commands.md).

## Defects

### 1. Spring used participants missing from the list

PetClinic REST 4.0.2 reached `ApplicationReadyEvent` twice on Boot 4.2.0, using H2 in memory and Spring Data JPA. A separate listener jar on Boot's `PropertiesLauncher` classpath inspected Spring's bean definitions, singletons, repository proxies, advice discovery, and handler mappings. The service archive was unchanged. The two runs set `petclinic.security.enable` to false and true respectively. [Named Spring observations for both runs](T4-round12/startup-observations.txt).

| Application class and source location | What Spring did | Expected participant | Sweep |
|---|---|---|---|
| `config.SwaggerConfig` line 37, `customOpenAPI` line 40 | Recorded full configuration and created singleton `customOpenAPI` from that method in both runs. | Definition-phase configuration | Absent |
| `security.DisableSecurityConfig` line 17, `filterChain` line 20 | Recorded full configuration and used this factory for `filterChain` with security disabled. | Definition-phase configuration | Absent |
| `security.BasicAuthenticationConfig` line 21, `passwordEncoder` line 27, `filterChain` line 34 | Recorded full configuration and used both factories with security enabled. | Definition-phase configuration | Absent |
| `rest.advice.ExceptionControllerAdvice` lines 47–48, including `handleGeneralException` line 82 | Spring instantiated the singleton. MVC's advice discovery returned this exact class. | Runtime extension via `@ControllerAdvice` | Absent |
| `PetClinicApplication` lines 7–11, `main` | Boot used it as its primary configuration source. Spring recorded configuration=true and configuration class=lite. | Definition-phase role of `@SpringBootApplication` | Present as `unclassified` solely via `SpringBootServletInitializer`. This is a **misclassification**, separate from the four absent classes. |

Names in this table are relative to `org.springframework.samples.petclinic`. The seven actual Spring Data proxy interfaces for Owner, Pet, PetType, Specialty, User, Vet and Visit are all correctly reported as data repositories. The witness also records every observed application singleton with its configuration-candidate attribute and each of 37 application handler mappings. A lite candidate on an ordinary mapper, service, or controller is insufficient on its own to assert an omitted definition-phase callback. No application bean was identified in the inspected post-processor, selector, registrar, condition, initializer, listener, converter, servlet filter or interceptor roles. A separate assignability and merged-annotation inspection of all 127 archived classes found the four configuration types, the advice, the annotated aspect and the application’s inherited servlet initializer role. It found no additional implementation of those callback interfaces. These boot observations cover the two profiles. `CallMonitoringAspect` was not an active aspect bean or advisor in either run. Its annotation references are a separate measurement below.

### 2. A standard component scan omitted a whole executable dependency class

The independent Boot seed uses `@ComponentScan("cookbook")` at `recipe.ScanApp` line 10. Boot's `JarLauncher` loaded `cookbook.Cookbook` from the nested cookbook dependency. Spring invoked `Cookbook.recipeTitle`, line 11, and the application printed `RECIPE SpringSoup`. Its only implementation is `StringUtils.trimAllWhitespace("Spring Soup")`. A correct sweep reports the unmodelled static method with descriptor `(Ljava/lang/String;)Ljava/lang/String;` as **open**, the framework type at that site, the method's `@Bean` type at line 9, and the configuration participant at lines 7–8. None appeared for `Cookbook`. The report has zero kept dependency classes and zero participants. The primary configuration `ScanApp` lines 9–12 also has no participant. Spring's built-in scan of a named Java package is the discovery mechanism. [Application](T4-round12/ScanApp.java) and [dependency](T4-round12/Cookbook.java).

The same run printed `SCOPE NO` from `ScanApp.main` line 16. Its class annotation at line 11 explicitly references `ScopedProxyMode.NO`. The enum type and the `Scope.proxyMode()` call are open rows. The unmodelled enum field itself has no row. The explicitly assigned metadata members `Configuration.proxyBeanMethods` (both configuration classes) and `ComponentScan.value` (line 10) also have no member row. The annotation type can be present while its assigned element is omitted.

### 3. PetClinic REST's explicit annotation members are missing

For all 127 archived application classes, `jdeps -verbose:class` supplied **732 application-class/framework-type pairs covering 145 distinct types**. Every pair was present under the correct caller. A separate `javap -v -c -l -p -s` walk checked **987 direct framework instructions covering 153 distinct members** and three framework method-handle sites at their actual `invokedynamic` offsets. All matched. The two additional distinct handle targets bring the member total to the report's 155. The same comparison matched all 1,167 direct JDK instructions against their 90 members.

The missing references are in class-file attributes. For example, the packaged `SpringDataOwnerRepository.findByLastName(String)` assigns `@Query.value` at line 40 and `@Param.value` at line 41. Calling the real Spring Data proxy with `Franklin` returned one owner in **both** boots. Each framework annotation type is open, but neither unmodelled member is reported. MVC also installed `OwnerRestControllerV2.listOwnersPage` as GET. Its API declaration `OwnerV2Api.listOwnersPage` line 79 encodes `RequestMethod.GET`. The enum field has no member row.

The complete comparison found **2,268 missing explicit reference sites, 85 distinct members, across 83 application classes**. They comprise 2,111 annotation-element assignments and 157 enum-field references. Fourteen sites refer to five unmodelled members. The others have model coverage and still lack the member row. [Every site, with declaring class, method or field, source line, JVM descriptor and expected model coverage](T4-round12/metadata-sites.tsv).

| Unmodelled member | Declarations where the reference is absent |
|---|---|
| `Query.value()` | `SpringDataOwnerRepository.findByLastName` lines 40 and 45, `findAll` line 51, `findById` line 56. `SpringDataPetRepository.findPetTypes` line 41 and `findAll` line 46. |
| `Query.countQuery()` | `SpringDataOwnerRepository.findByLastName` line 46 and `findAll` line 52. `SpringDataPetRepository.findAll` line 47. |
| `Param.value()` | Parameter 0 of the two `SpringDataOwnerRepository.findByLastName` overloads, lines 41 and 47, and `findById` line 57. |
| `Around.value()` | `CallMonitoringAspect.invoke` line 77. |
| `ManagedResource.value()` | `CallMonitoringAspect` line 37. |

The inventory requires three observations for each site. A class-file visitor finds the **explicit** member name or enum constant in a runtime-visible attribute. A JDK 21 process reads the corresponding annotation on the compiled declaration, invokes its elements, and observes the enum values. Javac attributes the matching application source to supply the source line and descriptor. The class-file check preserves multiplicity and excludes implicit defaults. Of 2,272 matching encoded and runtime-observed sites, four belong to JDK annotations. The 2,268 framework sites above were absent even in a lookup across **all** reported member signatures. The annotation-reader run establishes that the JVM resolves those references. Only the separate startup and query observations establish which ones Spring used in the two real boots.

### 4. A runtime-visible type-use annotation can disappear entirely

`recipe.TypeUse.titles` line 8 declares `List<@org.jspecify.annotations.Nullable String>`. On Temurin 21, `TypeUse.main` lines 11–13 read that exact type argument and printed `TYPE ANNOTATION org.jspecify.annotations.Nullable`. The seed never uses a `Nullable.class` literal. J7's catalog includes JSpecify and the frozen models contain no entry for this type. Expected an open seam type referenced by `TypeUse`. The classpath launcher and a single executable Boot archive both printed that name and both sweeps returned an empty framework seam. This is new runtime evidence distinct from the historical `TypeOnly` case in which the JVM did not resolve the annotations. [Type-use seed](T4-round12/TypeUse.java).

### 5. A text encoding or a one-byte size change loses an executed formatter

`labels.LabelReader.main` reads one ordinary Java property, `formatter=presentation.CompactLabel`, from an **application** resource. It instantiates that formatter from the dependency jar. All four cases ran on the classpath and again under Boot’s `java -jar`, sweeping each executable archive as packaged. Every run loaded the same class and printed `LABEL PineApple`. The expected site is `presentation.CompactLabel.toString` line 7, PC 2, an open `StringUtils.trimAllWhitespace(String)`. [Reader](T4-round12/LabelReader.java) and [formatter](T4-round12/CompactLabel.java).

| Encoding and resource size | JVM | Framework type and member at the formatter |
|---|---|---|
| UTF-8, 36 bytes | `LABEL PineApple` | Present, open |
| UTF-16 with BOM, 74 bytes | `LABEL PineApple` | Both absent |
| UTF-8, 8,388,608 bytes | `LABEL PineApple` | Present, open |
| UTF-8, 8,388,609 bytes | `LABEL PineApple` | Both absent |

The property and its class name occur in full at the **beginning** in all four cases. Padding extends a comment. The loader call is open in all four reports. The missing site is the formatter's separate framework call. No string composition, executable data, or external code is involved. The source of the distinction is `resourceNamed` in the frozen sweep. It skips the whole resource above 8 MiB or when the first 1,024 bytes contain a zero. These are defects under J7's stated rule for text shipped by the application.

## Regressions, determinism and status checks

### Round 11's seven sites

The original sources and packaging were rebuilt. The runtime class-load trace identified all seven classes. Each listed primitive is `java/lang/Class.forName`, **static**, at PC 2 in precisely the indicated body. None was credited by finding the same value in another method.

| Class | Method and line | Reported value | JVM witness |
|---|---|---|---|
| `AnnHid` | `<clinit>` 52 | `java.lang.Float` | Annotation default resolved, `gate=rev.r11.lib.AnnHid`. |
| `DepLf` | `<clinit>` 121 | `java.lang.Double` | Application factories entry loaded and initialized. |
| `DepCrlf` | `<clinit>` 124 | `java.lang.Byte` | Continued factories entry loaded and initialized. |
| `DepImp` | `<clinit>` 127 | `java.lang.Character` | Application imports printed twice and class loaded. |
| `DepSvc` | `<clinit>` 4 | `java.lang.Compiler` | Provider construction failed with `ExceptionInInitializerError` caused by `ClassNotFoundException: java.lang.Compiler`. |
| `DepComp` | `<clinit>` 131 | `java.lang.InheritableThreadLocal` | Component index supplied the class. The subsequent failure named `NoComp`. |
| `Hid` | `go` 5 | `java.lang.Integer` | The original loader defined the body and printed `clazz=hid`. Moving the same resource to the dependency also produced `clazz=hid` and the same row. |

Round 10's `Split` on JDKs 21 and 25, `TooOld`, `IdxBody` and `Kind` retain the measured behaviors `split-21` / `split-25`, `too-old`, `idx-a`, and `FROMVAR-INIT`. The completed CLI comparison covers 24 round-1–9 report pairs, 46 from round 10 (including its rebuilt round-9 variants), and 15 from the round-11 driver. **No round-1–10 row disappeared.** Four of the round-10 pairs gained rows: app duplicate factories +7, logging XML +17, application properties +7, and bean XML +7. The round-11 application gained 40 and lost precisely the bogus backslash participant. The comparison preserves per-site caller, method, line, PC, variant, status, multiplicity, static value, type referencers, JDK sites and complete participant objects. [Counts for every pair](T4-round12/historical-counts.tsv).

The historical checker itself prints two stale `MISS` messages. One asserts that `Hid` should still be absent. The other expects a slash inside the **string** passed to `Lookup.findClass`. The actual row at `Prims.lambda$main$3` line 21 is static `java.lang.String`; the bytecode and successful JVM lookup use the dotted string. The independent checks above use the actual rows.

PetClinic's two reports had SHA-256 `73df3b2595ca39f606565c8f3dd993b0587dda58d61e31a3c56dc6d6f52df601`, exactly the published round-11 hash. Its three extra seam types are `CascadeType`, `FetchType` and `GenerationType`. Round-1, round-4, round-7, craft and round-11 application outputs each matched across three directories. The round-11 application SHA-256 was `74414295736c93d01508e82eef35d9f92e7768c51136c83b2b43c2d917bc1eef`.

The 40 REST framework entries marked pack were verified against `javap` and the frozen YAML, including descriptor-specific entries and explicit whole-type coverage. For `BeanPropertyRowMapper.newInstance(Class)`, all 25 callers load a class literal immediately before the call. REST had zero reported primitives and only 12 open JDK members. To satisfy the requested balanced JDK sample within **one service**, I used Reitti. All 20 pack entries had an exact descriptor key in the model. None of the 20 open entries matched an exact key, bare name or whole-type model. A further 20 distinct calls selected from `javap` before consulting the report were present with the correct caller and PC. [All 100 checks](T4-round12/status-sample.tsv).

Reitti's own `I18NController.lambda$getMessages$0` line 30 and `I18nService.humanizeDuration` line 34 both call `ResourceBundle.getBundle(String, Locale)`. The former loads `"messages"` at PC 0, then the locale. In the latter, both locale branches merge at PC 23 and the method loads `"messages"` at PC 25 before the call at PC 29. Both static rows name exactly that base, under the locale rule accepted in round 3. The round-11 fixture audit inspected 78 static sites and flagged zero. The round-1/2 custom models still distinguish the two `Assert.notNull` overloads, the `findField` and `findMethod` overloads, and dynamic name arguments at `FrameworkCalls` lines 28, 36, 53, 57 and 61.

## Limits and over-reports

The following are **limits**, except where the earlier observation is explicitly superseded by a defect above.

| Earlier case or limit | Round-12 disposition |
|---|---|
| Dependency service providers | Stands under the agreed J7 boundary. Temurin 21 loaded `SvcProv` from `ver-reg.jar` and printed `SVC-INIT`; `ServiceLoader.load` is listed. `ServiceInLib` and `ServiceCondition` remain absent on the round-2 jar. This is the previously measured case. The application-owned service registration for `DepSvc` now works. |
| Other resources owned by a dependency | Stands. A *valid* dependency-owned Spring bean XML instantiated `menu.Menu` on JDK 21. The application-side `GenericXmlApplicationContext.<init>(String[])` and `getBean(String)` are open; `Menu` is outside the kept set. |
| Application-owned XML, logging configuration and properties | The earlier omission of literal `XmlHid`, `LogHid` and `PropHid` is fixed; all three now have primitive rows on the round-10 jars. Round 11's invalid XML still fails before loading its bean, although `XmlHid.<clinit>` is now reported. The separate UTF-16 and size defects above concern reachable code. |
| Code chosen through unparsed data or a computed name | Re-measured with an inert marker. Runtime join, gzip, serialized String, Base64, escaped property, and XML entity all loaded the marker; its lookup was open. The YAML anchor's literal class name was also kept. No additional required call or participant exists inside this marker. See the per-case results below. |
| `Split`, `PadNine`, `NotNum`, `IdxBody` | Version and duplicate over-reports stand. JDK 21 ran the Float body of `Split`, JDK 25 ran the Thread body. Neither ran Double. `PadNine` and `NotNum` threw `ClassNotFoundException`. Boot printed `idx-a`; the `idx-c` Integer body is also listed. |
| Inner jars, subdirectories, versioned Boot/WAR application classes | Boot printed `deep-missing` for the second-level Boot jar while the sweep listed `Deep.<clinit>`. The ordinary nested-jar marker was also unavailable to the standard classpath launcher. Both subdirectory jars under `BOOT-INF/lib` worked; both archives with the extra jar outside it failed to find `Extra`. Versioned Boot and WAR application witnesses printed `boot-base` / `onlyboot-missing` and `war-base`. The classloader and archive layout determine what can run. |
| `BootDup`, `Right`, `SubA`, `SigArg`, `ArrElem` | The earlier duplicate Boot application body and the unused/misplaced classes remain over-reports. Boot used the last entry (`dup-last`). The seal, signature and array cases again printed `seal=ok`, `sig=ok`, `array=0`. Array creation loads the element class without initializing it. |
| Registration syntax | The phantom backslash is **gone**. Duplicate `DepImp` and `DepSvc` participant rows persist when the registration files repeat the name. |
| `summary.open_sites` | Stands. The round-11 app has 49 open primitives + 9 open seam-member sites = 58. Its 168 sites for 45 open JDK members do not contribute. The number is not an inventory of all open references. |
| `ConstantBootstraps.nullConstant`, nested dynamic constants and inert field handles | Historical comparison retained the primitive/JDK duplicate and the open `System.out` get/put handles. Over-report or list overlap. |
| Inherited members, missing names in `com.sun` / `javax`, platform package inventory | Earlier JVM judgement stands; historical per-site rows are unchanged. Attribution can use the first framework/JDK supertype. `netscape.javascript.JSObject` and `com.apple.eawt.Application` have no new runtime evidence here. The catalog's JDK package set is the system-module set recorded for JDK 21. |
| `DeadThrow`, `HugeCode`, `InternalName`, prior `TypeOnly` | The earlier over-reports/unused metadata stay as measured; their historical rows were retained. The **executed** `TypeUse.main` above supplies evidence for a different case. |
| Dependency manifests | The previous nested `Class-Path` limit stands. The outer manifest's open site and both earlier test reports were preserved. Reading multi-release attributes for version selection is separate. |
| `FutureOnly`, continued/BOM manifests, `Touch`, `ConstHid` | Earlier version/descriptor/string over-reports stand. Rebuilt reports lost no rows. A literal in an ordinary resource or a comment can also retain unused code. |
| Other J7 entry points | Previous status stands for `Class.getNestHost` and its named siblings, context loaders, `Charset.forName`, crypto factories, `DriverManager`, JAXP, `ToolProvider`, `ObjectInputFilter`, URL handlers, and XSLT extension data. The historical sites were preserved. `Thread.setContextClassLoader` again ran and has an open JDK member row. A JDK member need not also have a primitive row. |

The independent data tests used a plain marker to distinguish “class not kept” from “required behavior missing.” The ordinary classpath launcher could not load either a class only inside a nested plain jar or a renamed class by its binary name. The renamed dependency body was nevertheless kept when its name was written in the application resource. The separate test with the actual round-11 loader **did** define and execute the renamed dependency body, and its call was reported. [Measured resource results](T4-round12/resource-results.tsv).

The verdict requires no assumption that every bean is a startup callback or that opaque resources must be decoded. The executed Spring component-scan call, the runtime type-use annotation, the missing application-text formatter calls and the four missing real participants independently preclude achievement.
