# T4 review, round 2: the decision-point sweep

Reviewer: Grok 4.7. Maker: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago sweep` after commit `fbdb32b` ("Tighten the sweep after the T4 review").
`internal/sweep`, `internal/classfile`, `internal/appjar` and `packs/catalog.yaml` are unchanged from that commit through `fda9a44`.
Round 1: [docs/reviews/T4-review.md](docs/reviews/T4-review.md).
This round's seeds: [docs/reviews/T4-round2](docs/reviews/T4-round2/README.md).

**Verdict: T4 cannot be marked achieved.**

Criteria 3, 4 and 5 hold. Criteria 1, 2 and 6 do not hold in full.
The eleven round-1 discharges are fixed, except the import-selector name, which is only partly answered.
Two families of static mark are still the wrong discharge, and several JDK methods that sit next to listed primitives are still unflagged.

The binary is `bin/jago` built 2026-12-10 10:00 with `GOWORK=off go build -o bin/jago ./cmd/jago`.
`GOWORK=off go test -count=1 ./internal/sweep/` passed (`ok`, 1.913s).
`internal/classfile` and `internal/appjar` have no test files.
Sentences below that say "measured" are the report, the bytecode, or `javap`.
Sentences that say "judgement" are this reviewer's reading of principles §6 and of J7.

## Round 1 findings

Re-ran [docs/reviews/T4/README.md](docs/reviews/T4/README.md) into scratch `jago-review-t4r2-repro`.
Seed summary, measured: `app_classes` 33, `kept_library_classes` 3 (`rev/lib/FactoryOnly`, `rev/lib/Helper`, `rev/lib/LibCondition`), `dependency_jars` 1, primitives 39 open and 5 static, seam types 21 open, seam members 10 open, participants 8 definition-phase, 4 registered, 1 unclassified, `open_sites` 52.

The five static primitives are the five round 1 called correct: `foldedConcat` value `rev.seed.Folded`, `inlined` value `java.util.ArrayList`, the second `forName` in `concatThenFixed` value `java.lang.Integer`, `resourceFixed` value `java/lang/String.class`, and the one-argument `ServiceLoader.load` value `rev/seed/Marker`.

### 1. `threeArg` — fixed

`ReflectiveLoads.threeArg` line 63, `Class.forName("java.lang.String", true, loader)`.
Measured: primitive `java/lang/Class.forName`, status `open`, no value, pc 4.
The descriptor contains `ClassLoader`, and `discharge` returns open before the `arg0-string` rule.

### 2. `virtualDynamic` — fixed

`ReflectiveLoads.virtualDynamic` line 101, `findVirtual(String.class, methodName, ...)`.
Measured: `java/lang/invoke/MethodHandles$Lookup.findVirtual`, status `open`, no value, pc 12.
`virtualFixed` (constant name `"length"` and constant `MethodType`) is also `open`, pc 13.
The catalog rule is now `static: never`. The site is still reported. Judgement: leaving a fully constant `findVirtual` open is the conservative choice J7 states, and it is not a dropped report.

### 3. `valueOfPick` — fixed

`ReflectiveLoads.valueOfPick` line 135, `String.class.getMethod("valueOf", types)` with the type array chosen by a branch.
Measured: `java/lang/Class.getMethod`, status `open`, no value, pc 32.
The value is no longer `java/lang/String#valueOf`.

### 4. `forNameRef` — fixed

`ReflectiveLoads.forNameRef` line 89, `Class::forName`.
Measured: primitive `java/lang/Class.forName (method reference)`, status `open`.
The lambda `lambda$forNameLambda$0` line 93 stays `open`.

### 5. `trimRef` — fixed

`FrameworkUses.trimRef` line 20, `StringUtils::trimWhitespace`, under the round-1 partial model (`dynamic: [0]`).
Measured by `GOWORK=off go run -tags t4review ./docs/reviews/T4/modelcheck.go`:
status `open`, pack `review`, reason `argument 0 can name code and is not a constant at rev/seed/FrameworkUses line 20`.
Under the empty embedded model the same site is an `open` seam member.

### 6. `LibCondition` — fixed

`@Conditional(LibCondition.class)` on `WhenLib`.
Measured: `rev/lib/LibCondition` is in `kept_library_classes`.
Participant kind `definition-phase`, via `org/springframework/boot/autoconfigure/condition/SpringBootCondition`.
`ConditionOutcome.match` has sites at `LibCondition.getMatchOutcome` line 11 and `ComposedGate.getMatchOutcome` line 11.
`LibCondition` is not in `missing_classes`.

### 7. `services` — fixed

`ReflectiveLoads.services`.
Measured: line 125, one-argument `ServiceLoader.load(Marker.class)`, status `static`, value `rev/seed/Marker`.
Line 126, `ServiceLoader.load(Marker.class, loader)`, status `open`, no value.

### 8. `FactoryOnly` — fixed

`META-INF/spring.factories` inside `BOOT-INF/lib/revlib.jar`.
Measured: `rev/lib/FactoryOnly` is kept.
Participant kind `registered`, via `revlib.jar!META-INF/spring.factories`.
Two extra dependency jars that contain different `spring.factories` and `*.imports` files, naming classes that are not on the class path, do not add a participant and do not change kept classes. They change `summary.dependency_jars` only (1 versus 3 on the seed jar, 94 versus 96 on PetClinic). Both orders are byte-identical. Measured.

### 9. `findClass` and `findSystemClass` — fixed

`SubLoader.findByName` and `SubLoader.findSystem`.
Measured: `java/lang/ClassLoader.findClass` status `open` line 17, and `java/lang/ClassLoader.findSystemClass` status `open` line 21.
`loadClass` on the subclass and on the parameter stay `open`. `extends java/lang/ClassLoader` stays `open`.

### 10. `invokeExact` and `asInterfaceInstance` — fixed

Measured: `ReflectiveLoads.invokeExact` line 113, `java/lang/invoke/MethodHandle.invokeExact`, status `open`.
`handleProxy` line 121, `java/lang/invoke/MethodHandleProxies.asInterfaceInstance`, status `open`.
The `findVirtual` at line 111 and the `findStatic` at line 119 are reported `open`.

### 11. `ChosenBySelector` — partly fixed

`Picker.selectImports` returns `"rev.seed.ChosenBySelector"`.
Measured: `Picker` is a participant, kind `definition-phase`, via `ImportSelector`, and `names_classes` is `["rev.seed.ChosenBySelector"]`.
`ChosenBySelector` is an application class and is not itself a participant.

Judgement on whether that answer is adequate. It is an adequate answer to the round-1 seed. The selector stays a reported definition-phase participant, and the constant it returns is now visible on it. That class is application code, so its body was already in the sweep. Round 1 said this finding was not, by itself, a failure of criteria 1 or 5. The recording gap round 1 named is closed for that seed.

It is not an adequate general answer, and the round-2 seed shows why. See finding R3.

## Criteria

### 1. Three lists — PARTLY MET

Commands: the round-1 sweep commands in [docs/reviews/T4/README.md](docs/reviews/T4/README.md), and `bin/jago sweep -o round2.json` on the round-2 jar.

The seed report and the PetClinic report each have primitives, seam types, seam members and participants.
PetClinic, measured: `app_classes` 30, `kept_library_classes` 0, `dependency_jars` 94, `primitives_by_status` empty, seam types 84 open, seam members 43 open, `open_sites` 121, participants 7, missing classes 0.
Those counts match round 1. Reading dependency-jar `spring.factories` and `*.imports` did not pull PetClinic library classes into the sweep, and it did not add a primitive. The framework split of the 84 types is unchanged: jakarta-ee 25, spring-boot 3, spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1, spring-web 20, thymeleaf 3.
Participants are the same seven: `PetClinicRuntimeHints`, `OwnerRepository`, `PetTypeRepository`, `VetRepository`, `PetTypeFormatter`, `PetValidator`, `WebConfiguration`.

The round-1 holes in the lists are closed (findings 4, 6, 8, 9 and 10).
The lists are still incomplete on the round-2 jar. Named misses, expanded under findings:

- `ResLoader.findIt` (`findResource`) and `ResLoader.findThem` (`findResources`) produce no primitive. The same class's `loadClass`, `defineClass` and `findLoadedClass` do.
- `MissingPrims.descriptor` (`MethodType.fromMethodDescriptorString`), `unreflectGet`, `unreflectSet`, `unreflectCtor`, `beans` (`Beans.instantiate`), `moduleResource` (`Module.getResourceAsStream`) and `hidden` (`defineHiddenClassWithClassData`) produce no primitive. `unreflectMethod` and `hiddenListed` (`defineHiddenClass`) on the same class do.
- `rev.r2lib.SelectorTarget`, named by `Picker.selectImports`, is not kept, and its `Assert.notNull` is absent.

Judgement: a list that exists and omits these calls does not satisfy "reports" in the sense of principles §6.1–6.3.

### 2. Default-deny — PARTLY MET

Empty embedded model: every seam type and every seam member on the round-1 jar and on PetClinic is `open`. Measured.

Round-1 partial model, re-run. Measured member statuses are the round-1 table with one change: `StringUtils.trimWhitespace` is `open` with the reason in finding 5, where round 1 saw `pack` and an empty reason.
`Assert.notNull(Object, String)` is `pack`. `Assert.notNull(Object, Supplier)`, `Assert.isTrue`, `ClassUtils.isPresent` and `StringUtils.hasText` are `open`.
`ClassUtils.forName` is `open` with a reason that names `FrameworkUses` line 24.
`ClassUtils.resolveClassName` is `pack`. Modelled types are `pack`. Every other seam type is `open`.

Round-2 partial model (`docs/reviews/T4-round2/modelcheck.go`), dynamic indexes 1 and 2, `packs/` not edited. Measured:

| Member | Dynamic index | Sites | Status |
|---|---|---|---|
| `ReflectionUtils.findMethod(Class, String)` | 1 | `nameConstant` (class varies, name `"length"`); `lambda$nameConstantInLambda$0` the same | pack |
| `ReflectionUtils.findMethod(Class, String, Class[])` | 1 | `nameDynamic`; `lambda$nameDynamicInLambda$1` | open, argument 1 at line 28 |
| `ReflectionUtils.findField(Class, String)` | 1 | `fieldOneBranch` (name constant on one side of a local) | open, argument 1 at line 36 |
| `ReflectionUtils.findField(Class, String, Class)` | 2 | `fieldCastLiteral`, `(Class) (Object) byte[].class` | pack |
| `StringUtils.replace(String, String, String)` | 2 | `replaceDirect` and `lambda$replaceInLambda$2`, third argument `"fixed"`, first two vary | pack |
| `StringUtils.split(String, String)` | 1 | method reference `StringUtils::split` only | open, argument 1 at line 53 |
| `StringUtils.delimitedListToStringArray` (3-arg) | 2 | `delimNoOp`, third argument `id(",")` | open, argument 2 at line 57 |
| `StringUtils.delimitedListToStringArray` (2-arg) | 1 | `delimOneBranch` | open, argument 1 at line 61 |
| `ClassUtils.addResourcePathToPackagePath(Class, String)` | 1 | `pathCast`, `(String) (Object) "cfg"` | pack |
| `Assert.notNull`, `Assert.isTrue`, `ConditionOutcome.match` | unmodelled | the kept library edges | open |

A constant at index 1 or 2 discharges the member when every site has that constant, including a site inside a lambda, and including a site whose earlier arguments are not constant.
A non-constant at that index, a no-op call, a one-branch local, or a method reference opens the member.
An unmodelled member of a type the model does not mention stays open.
Judgement: this half of default-deny holds.

The hole is `rev.r2lib.SelectorTarget`. `Picker.selectImports` returns that name. The class calls `Assert.notNull`. Measured: the string is on `Picker.names_classes`, the class is not in `kept_library_classes`, and no seam site is `SelectorTarget`. Judgement: a framework call in a class the application names only by that constant is a reference default-deny does not see. Same shape as round 1's `LibCondition`, on a string instead of an annotation class literal.

### 3. Byte-identical runs — MET

| Run | SHA-256 | Bytes |
|---|---|---|
| PetClinic, two working directories, plus a third run | `7627079d67505ee5d630fa5d73b84c892b49af6d2580747736a9cc0105a53d51` | 74895 |
| Seed jar, two working directories | `2b160b283266f445121208acd32131efeff28603697fa17b73e234b059c90389` | 26133 |
| Seed plus `extra-a.jar` then `extra-b.jar`, and the reverse | `c588e28ec316a72040471feb11fad03a516cea53cd708d223b902be468ae2fd9` | |
| PetClinic plus those two jars, both orders | `fbea6e872d85194e58a4ec1519db8ed33afdb7e6475e08e5965e07f7f786415f` | |

Ignoring `summary.dependency_jars`, the extra-jar reports equal the reports of the fat jar alone. Factories and `*.imports` inside those extra jars name classes that are not on the class path and do not change another byte. Measured.
The PetClinic hash differs from round 1's `4855cb83…` (74899 bytes). The counts above are the same. Judgement: the four-byte change is the report shape after `fbdb32b`, not a PetClinic flood.

### 4. PetClinic seam contains the recorded framework types — MET

Same `jdeps -verbose:class -cp target/classes --ignore-missing-deps target/classes` as round 1.
Measured: 322 class edges, 125 targets, 121 non-application types, 40 `java.*`, 81 framework.
The names match [petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt) and [petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt).
All 81 framework types are in the seam. None of the 40 JDK types are. The seam's three extra types are `jakarta.persistence.CascadeType`, `FetchType` and `GenerationType`, each `uses: [annotation]`.
No application class is a seam type. Judgement: J8 still holds.

### 5. Seeded reflective load, custom condition, unmodelled call — MET

The round-1 jar still reports all three, under the round-1 names:

- `ReflectiveLoads.concatenated` line 28, `Class.forName("rev.seed." + part)`, status `open`.
- `PlainCondition`, participant kind `definition-phase`, via `Condition`. `ComposedGate` via `SpringBootCondition`.
- `StringUtils.hasText`, status `open`, sites `FrameworkUses.text` line 12 and `lambda$textLambda$0` line 16.

`TestSeededSitesAreReported` is in the package that passed. Judgement: the criterion asks that a jar containing one of each has all three reported. It does.

### 6. Each site is static, pack, or open — PARTLY MET

Every primitive, seam member and seam type in the round-1 reports and the round-2 report has status `static`, `pack` or `open`. Measured.
The round-1 wrong discharges (findings 1, 2, 3, 5 and 7) are gone.

The mark is still wrong on the resource and bundle sites in findings R1 and R2.
A static mark means the constant settles the call (principles §6, and J7's paragraph after the round-1 review). These constants do not.

## Regressions and over-corrections

Nothing that round 1 reported as a real site disappeared.
The seven round-1 static marks that are now open are the ones the tighten targeted: `threeArg`, `virtualDynamic`, `virtualFixed`, the `findVirtual` inside `invokeExact`, the `findStatic` inside `handleProxy`, `valueOfPick`, and the two-argument `ServiceLoader.load`. Each is still present, as `open`.

PetClinic did not gain kept library classes, primitives, or seam types. Counts are the round-1 counts.

Round-2 cases that stay open, correctly, measured on `StaticRules`, `StackCases` and the shape classes:

- One call whose argument is constant on only one path: `forNameOneBranch`, `forNameTernaryConsts` (both arms are constants; the join clears the stack), `fieldOneBranch`, `methodsOneBranch`, `getterOneBranch`, `loadOneBranch`, `resourceOneBranch`, `bundleOneBranch`.
- A constant overwritten by swap, pop or `dup_x1`, in `StackCases`: `forNameDrop`, `forNameDupX1`, `getFieldDrop`, `findGetterDrop`, `loadDrop`, `bundleDrop`, `resourceDrop`, `methodsDrop`. All `open`. `javap` shows the sequences. `forNameSwap` is `static` value `decoy`, which is the string left on top, not `java.lang.Integer`. `loadSwap` is `static` value `rev/r2/Marker`, not `java/lang/Runnable`.
- A static final that javac does not inline: `forNameOtherField` (`OtherNames.NOT_FOLDED`, `getstatic` then `forName`) and `forNameOwnField` (`StaticRules.OWN`). Both `open`.
- A folded constant that is not the argument: `forNameFoldedNearby` (`"java.lang." + "String"` stored, then `forName(name)`) `open`. `forNamePartial` (`"java.lang." + name`, `invokedynamic`) `open`.
- A value passed through a call: `forNameNoOpConst` (`id("java.lang.String")`), `fieldNoOp`, `getterNoOp`, `loadNoOp`, `bundleNoOp`, `delimNoOp`. All `open`.
- A cast of a non-constant: `forNameCastDynamic` `open`.
- `new String(...)`: `forNameWrapped`, `fieldWrapped`, `getterWrapped`, `resourceWrapped`. All `open`.
- `Class.forName(Module, "java.lang.String")` (`forNameModule`) `open`. The name is argument 1. The `arg0-string` rule does not read it, and argument 0 is the module, so the site stays open. Judgement: the result is the right mark. The rule does not understand this overload; it fails closed on it.
- `ServiceLoader.load(ModuleLayer, Marker.class)` (`loadLayer`) `open`. `ServiceLoader.load(Marker.class, loader)` (`loadWithLoader`) `open`.
- `getMethod("length")` and `getConstructor()` on `String.class` (`methodAllConstant`, `ctorAllConstant`) `open`, and `findVirtual(String.class, "length", methodType(int.class))` (`virtualAllConstant`) `open`. J7 says these stay open because parameter types are not tracked. The sites are reported.
- `Class.forName` in `Shapes.<clinit>`, `Shapes$Inner.load`, `Shapes$1.call` (anonymous), `Shapes.lambda$nestedLambda$0` (the inner lambda; the outer lambda only builds it), `Defaults.load`, `EnumBody$1.load`, `Point.<init>` and `Point.named`, `BridgeChild.load(String)` and `GenericBase.load`. The bridge `BridgeChild.load(Object)` checkcasts and calls `load(String)`; the `forName` is in the target, and that target is swept.
- `ResLoader.loadedFixed`, `findLoadedClass("java.lang.String")`, status `open` (`static: never` even though the name is constant). `defineClass` `open`.

Round-2 cases that are static, and should be, measured:

- `forNameFixed` value `java.lang.String`. `forNameFoldedArg` (`"java.lang." + "Double"`) value `java.lang.Double`. `forNameKeep` (`dup` then `pop`) value `java.lang.Integer`.
- `forNameBranchCalls`: the `flag` arm value `java.lang.String`, the other arm `open`.
- `forNameInlinedOther`: javac inlines `OtherNames.COMPILE_TIME` to `ldc "java.lang.Math"`. Status `static`, value `java.lang.Math`. Judgement: that is the right mark. The bytecode contains the constant. The parent's "a static final of another class must not be static" holds for `NOT_FOLDED`, which is assigned in `<clinit>` and stays open, and does not hold for a compile-time constant the compiler has already folded into the caller.
- `forNameCastLiteral` and `fieldCastLiteral`: `checkcast` leaves the constant on the stack (`code.go` does not pop a cast). Status `static`. Judgement: the value is that constant. A cast of a parameter stays open (`forNameCastDynamic`).
- `fieldFixed` value `rev/r2/StaticRules$Holder#n`, `declaredFixed` value `…#s`.
- `methodsFixed`, `fieldsFixed`, `ctorsFixed`, `recordsFixed` (`Point.class.getRecordComponents`) static with the class. `methodsDynamic`, `declaredFieldsDynamic`, `ctorsDynamic`, `recordsDynamic` open.
- `getterFixed`, `setterFixed`, `varFixed` value `rev/r2/StaticRules$Holder#n`. `getterDynamicName` open.
- `getterDynamicType` (`findGetter(Holder.class, "n", type)` with `type` a parameter) status `static`, value `rev/r2/StaticRules$Holder#n`. Judgement: a field name is unique in a class, so the type does not select a different member. The value names the field. This is not the `getMethod` defect round 1 found. Not a finding.
- `loadFixed` value `rev/r2/Marker`. `AppEntry.providers` value `rev/r2lib/LibMarker`.
- `resourceFixed` value `java/lang/String.class`. `resourceSystem` and `resourceSystemStream` static. Judgement: `getSystemResource` uses the system loader, so a constant name settles it.
- `bundleFixed` value `rev.r2.Messages`. `bundleLocale` (`getBundle("rev.r2.Messages", locale)`) static, same value. Judgement: the locale picks a variant of that bundle family and does not choose a loader or a `Control`. Acceptable static mark. `bundleDynamic` and `bundleNoOp` are open.
- `Point.<init>` value `java.lang.Record`, `Point.named` value `java.awt.Point`, `Shapes.<clinit>` value `java.lang.InheritableThreadLocal`, `Shapes$Nested.load` value `java.lang.StrictMath`, `EnumBody$1.load` value `java.lang.Enum`.

Kept-code edges that resolved, measured. `javap -v` on `SigHost` has no `CONSTANT_Class` for `SigOnly` or `Resource`; both names are only in `Signature` attributes. `SigOnly` is kept and its `Assert.isTrue` is an open seam site. `Resource` is a seam type, `uses: [signature]`, referenced by `SigHost`.
`HostLib` has no `CONSTANT_Class` for `SigFromLib`, `NamedByAnnot` or `LibArrayEdge`. `SigFromLib` is kept via the signature of `HostLib.refs` and its `Assert.isTrue` is reported. `NamedByAnnot` is kept via `@Conditional` on `HostLib`, is a definition-phase participant, and its `ConditionOutcome.match` is reported. `ThirdEdge` is kept via `@Points` on `NamedByAnnot` (the class literal is an annotation element, not a `CONSTANT_Class`) and its `Assert.notNull` is reported. That is two hops.
`ArrayEdge` is kept from `@ClassArray({ArrayEdge.class})` on `AnnotArrayHost`. `NestedEdge` is kept from `@Wrap(@Holds(NestedEdge.class))` on `AnnotNestedHost`. `LibArrayEdge` is kept from `@Many({LibArrayEdge.class})` on `HostLib`. Each `Assert.notNull` is reported.
`ImportsInLib` is kept and is a participant, kind `registered`, via `revlib.jar!META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports`. Its `Assert.isTrue` is reported.
`OtherNames` is kept because `StaticRules` reads its fields.

`StackCases` parsed. `unparsed_class_files` is null.

## New findings

Ordered by severity.

### R1. High. A resource lookup is static when the class or the loader is not

Seeds: `StaticRules.resourceDynamicClass` line 244, `type.getResource("fixed.txt")`.
`StaticRules.resourceLoader` line 252, `loader.getResource("META-INF/rev-r2.txt")`.
`StaticRules.resourceStreamLoader` line 256, `loader.getResourceAsStream("fixed.txt")`.
`StaticRules.resourcesLoader` line 260, `loader.getResources("META-INF/services/rev.r2.Marker")`.

Sweep: each is `static`. Values `fixed.txt`, `META-INF/rev-r2.txt`, `fixed.txt`, `META-INF/services/rev.r2.Marker`.

Why it is wrong. Measured: the catalog rule is `arg0-string`. `discharge` returns open only when the descriptor's parameter list contains `Ljava/lang/ClassLoader;`. On these four calls the loader, or the class that selects the loader and the package, is the receiver. `javap` of `resourceDynamicClass` is `aload_1`, `ldc "fixed.txt"`, `invokevirtual Class.getResource`. `Class.getResource` resolves a relative name against that class's package and that class's loader. `ClassLoader.getResource` searches that loader.
J7 says a call that takes a `ClassLoader` is always open, because the loader decides where the name resolves. These calls take the loader as the receiver.
The same rules stay open when the name is not a constant (`resourceDynamic`, `resourceOneBranch`, `resourceWrapped`, `StackCases.resourceDrop`). `getSystemResource` with a constant name is a fair static mark, and it is one.

### R2. Medium-high. `ResourceBundle.getBundle(String, Control)` and `getBundle(String, Module)` are static

Seeds: `StaticRules.bundleControl` line 288, `getBundle("rev.r2.Messages", control)`.
`StaticRules.bundleModule` line 292, `getBundle("rev.r2.Messages", module)`.

Sweep: both `static`, value `rev.r2.Messages`.

Why it is wrong. Measured: both descriptors lack `ClassLoader`, so the guard does not fire, and `arg0-string` sees the constant base name. `bundleLoader` (`getBundle(String, Locale, ClassLoader)`) is `open` on the same name. A `Control` supplies `newBundle` and the loader that reads it. A `Module` is the lookup boundary, the same role as a loader on `getBundle(String, Module)`.
Judgement: `bundleLocale` staying static is acceptable, as said above. These two are not. The base name does not settle the bundle.

### R3. Medium. The selector's returned class is listed and not kept

Seed: `rev.r2.Picker.selectImports` returns `"rev.r2lib.SelectorTarget"`.
`noise` returns `"rev.r2.Marker"`. `absent` returns `"rev.r2lib.DoesNotExist"`. `dynamic` returns `"rev.r2lib." + name`.
`SelectorTarget.use` calls `Assert.notNull`.

Sweep: `Picker.names_classes` is `["rev.r2.Marker", "rev.r2lib.SelectorTarget"]`.
`DoesNotExist` is absent (the class is not on the class path).
`SelectorTarget` is not kept. No seam site names it. `Assert.notNull` sites are `ArrayEdge`, `LibArrayEdge`, `NestedEdge` and `ThirdEdge` only.

Why it is wrong. Measured: `participant` records every `ldc` string that names a class on the class path. It does not read `selectImports`, and `closeKept` does not follow `names_classes`. A constant in `META-INF/spring/*.imports` does keep the class (`ImportsInLib`). A constant returned by the selector does not.
Judgement: the list is a hint on an open participant, and the hint is every matching string in the class, including `Marker`, which `selectImports` does not return. The framework call inside the named library class is invisible. That is the part finding 11 did not settle.

### R4. Medium. Siblings of listed primitives are still unflagged

Measured absent, each called from kept code:

| Call | Where | Listed sibling that is reported |
|---|---|---|
| `ClassLoader.findResource` | `ResLoader.findIt` | `findClass` on `SubLoader` in round 1; `loadClass` and `findLoadedClass` on `ResLoader` |
| `ClassLoader.findResources` | `ResLoader.findThem` | `getResources` is listed; this subclass hook is not |
| `MethodType.fromMethodDescriptorString("(Ljava/lang/String;)V", loader)` | `MissingPrims.descriptor` | class loading by name, same category as `Class.forName` |
| `Lookup.unreflectGetter` | `MissingPrims.unreflectGet` | `unreflect` on `unreflectMethod`, status `open` |
| `Lookup.unreflectSetter` | `MissingPrims.unreflectSet` | same |
| `Lookup.unreflectConstructor` | `MissingPrims.unreflectCtor` | same |
| `Lookup.defineHiddenClassWithClassData` | `MissingPrims.hidden` | `defineHiddenClass` on `hiddenListed`, status `open` |
| `Module.getResourceAsStream` | `MissingPrims.moduleResource` | `Class.getResource` and `ClassLoader.getResource` are listed |
| `java.beans.Beans.instantiate(loader, "rev.r2.Marker")` | `MissingPrims.beans` | class loading by name |

`Lookup.unreflectVarHandle` is not in `packs/catalog.yaml` (measured by reading the catalog). It was not seeded. It is the same shape as `unreflectGetter`.

Judgement: principles §6.1 names class loading by name, class definition from bytes, reflective member access, and resource lookup. J7's sentence that the list is enumerated is true of the mechanism. It does not name these methods. Round 1 refused to read that sentence as covering `findClass` and `invokeExact`, which were neighbours of listed entries. These are the same kind of neighbour. `findResource` is the one the round-1 fix made obvious: `findClass` was added and `findResource` was not.

## J7's two limits

**The primitive list is enumerated.** Measured: the calls in R4 produce no primitive, and the listed siblings next to them do. The sentence in J7 is an accurate description. It is not a sufficient disclosure for criterion 1. Criterion 1 asks for the JVM dynamic primitives of principles §6.1. A neighbour of a listed primitive, left off the list and not named in J7, is the gap round 1 called a silent omission. That keeps criterion 1 at PARTLY MET. It does not touch criteria 2 or 6, which are about framework references and about the mark on a site the sweep does report.

JDK entry points that belong on the list and are not: `ClassLoader.findResource`, `ClassLoader.findResources`, `MethodType.fromMethodDescriptorString`, `Lookup.unreflectGetter`, `Lookup.unreflectSetter`, `Lookup.unreflectConstructor`, `Lookup.unreflectVarHandle`, `Lookup.defineHiddenClassWithClassData`, `Module.getResourceAsStream`, and `java.beans.Beans.instantiate`.

**Service providers in a dependency jar are not kept.** Measured on the round-2 jar. `AppEntry.providers` calls `ServiceLoader.load(LibMarker.class)`. That site is `static`, value `rev/r2lib/LibMarker`. `LibMarker` is kept, because the call's class literal is a `CONSTANT_Class`. `ServiceInLib` and `ServiceCondition` are named only by `META-INF/services/rev.r2lib.LibMarker` inside `revlib.jar`. Neither name appears anywhere in the report. `ServiceCondition` extends `SpringBootCondition` and calls `ConditionOutcome.match`. That call is absent. `ImportsInLib`, named by `*.imports` in the same jar, is kept and its `Assert.isTrue` is reported. The application's own `META-INF/services/rev.r2.Marker` still registers `ServiceImpl`.

Judgement: this limit is honest and specific, and the run matches it. It does not defeat criteria 1, 2 or 6. The decision point in kept code is the `ServiceLoader` call, and that call is reported. Spring registration files (`spring.factories`, `*.imports`) are read, including from a dependency jar. A provider that implements a framework type and is registered only through `META-INF/services` in a dependency jar stays out; J7 says so, and the imports path is the one that brings a definition-phase class in without a source reference. Criteria 1 and 2 speak to participants and references the sweep's closure keeps. This limit draws that closure in a place J7 names.

## What has to change before T4 can be achieved

- A resource or bundle lookup is `static` only when every value that selects it is constant. `Class.getResource` and `ClassLoader.getResource`, `getResourceAsStream` and `getResources` stay open when the receiver is not a constant class or loader. `ResourceBundle.getBundle` overloads that take a `Control` or a `Module` stay open unless that argument is constant. Matching a `ClassLoader` parameter is not enough.
- A constant class name returned by an import selector keeps a non-framework class the way `*.imports` does, and that class is swept. The strings recorded on the participant are the ones the selector returns.
- Put the ten JDK methods named under R4 on the primitive list, or name those ten in J7 as deferred. The general sentence is already there, and it did not cover them.

The round-2 cases listed under "Regressions and over-corrections" as correctly static should stay static. In particular, an inlined compile-time constant, a folded concatenation that is the argument, a cast that leaves a constant on the stack, `findGetter` with a constant class and name, and the enumerating lookups on a constant class.

## Verdict

T4 is not achieved. Criteria 3, 4 and 5 are met. Criteria 1, 2 and 6 are partly met.
The round-1 wrong static marks, the dropped method reference, the annotation class literal, the dependency-jar `spring.factories` entry, and the four missing primitives round 1 named are fixed.
What remains are discharges of the same kind: a constant name marked resolved when the loader, the class, the `Control` or the module is not, a class named by a selector whose body is never swept, and JDK entry points that §6.1 already covers and the catalog still omits.
