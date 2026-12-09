# T4 review: the decision-point sweep

Reviewer: Grok 4.7. Maker: Claude Fable 5.2. Date: 2026-12-10.
Subject: `bin/jago sweep` (`internal/classfile`, `internal/appjar`,
`internal/sweep`, `packs/catalog.yaml`, `packs/models/`).
Seeds and commands: [docs/reviews/T4](docs/reviews/T4/README.md).

**Verdict: T4 cannot be marked achieved.**

Criteria 3, 4 and 5 hold. Criteria 1, 2 and 6 do not hold in full.
The sweep emits the three lists, is deterministic, covers the
re-derived PetClinic seam, and reports a reflective load, a custom
condition and an unmodelled framework call. It also marks sites
resolved statically when a deciding argument is not a constant, drops
a method reference to `Class.forName`, and never keeps a class that
the application names only as an annotation class literal. Those are
discharges and omissions, not missing columns.

Counts and statuses below are measured by this review, from
`bin/jago` built 2026-12-10 09:23 (`GOWORK=off go build -o bin/jago ./cmd/jago`)
and from `GOWORK=off go run -tags t4review ./docs/reviews/T4/modelcheck.go`
re-run the same day. `internal/sweep` does not read the uncommitted
`ModelType` fields on `packs/packs.go`. Sentences that say "judgement"
are this reviewer's reading of principles §6 and of J7/J8.

Maker tests, re-run here:

```
GOWORK=off go test ./internal/sweep/ ./internal/classfile/ ./internal/appjar/
```

`ok github.com/marcelocantos/jago/internal/sweep 1.698s`.
`internal/classfile` and `internal/appjar` have no test files.
`TestSeededSitesAreReported`, `TestDefaultDeny` and
`TestTwoRunsAreByteIdentical` are in that package and the package
passed. Those tests use the maker's seeds. The cases below are this
review's seeds.

## Criteria

### 1. Three lists — PARTLY MET

Command:

```
bin/jago sweep -o seed.json "$dest/review-seeds.jar"
bin/jago sweep -o pet.json \
  /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
```

The seed report has all three lists. Summary: `app_classes` 33,
`kept_library_classes` 1 (`rev/lib/Helper`), `dependency_jars` 1,
primitives 27 open and 12 static, seam types 21 open, seam members
10 open, participants 7 definition-phase, 3 registered, 1 unclassified,
`open_sites` 38.

PetClinic: `app_classes` 30, `kept_library_classes` 0,
`dependency_jars` 94, `primitives` null and `primitives_by_status` empty,
seam types 84 open, seam members 43 open, member sites 121,
participants 7, missing classes 0, unparsed class files null.
Framework split of the 84 types: jakarta-ee 25, spring-boot 3,
spring-framework 24, spring-data 6, spring-jdbc 2, spring-tx 1,
spring-web 20, thymeleaf 3. Participants: `PetClinicRuntimeHints`
(definition-phase via `RuntimeHintsRegistrar`); `OwnerRepository`,
`PetTypeRepository`, `VetRepository` (data-repository via `Repository`);
`PetTypeFormatter` (runtime-extension via `Formatter`); `PetValidator`
(via `Validator`); `WebConfiguration` (via `WebMvcConfigurer`).

An empty primitive list on PetClinic is the right report. `javap -c -p`
of every class under `target/classes` shows no invoke of a catalogued
primitive. Measured.

The lists are incomplete on the review jar. Named misses, each expanded
under Findings:

- `ReflectiveLoads.forNameRef` (`Class::forName`) produces no primitive.
- `SubLoader.findByName` (`findClass`) and `SubLoader.findSystem`
  (`findSystemClass`) produce no primitive.
- `ReflectiveLoads.invokeExact` (`MethodHandle.invokeExact`) and
  `ReflectiveLoads.handleProxy` (`MethodHandleProxies.asInterfaceInstance`)
  produce no primitive.
- `rev.lib.LibCondition`, reached only through `@Conditional(LibCondition.class)`
  on `WhenLib`, is not a participant and is not kept.
  `ConditionOutcome.match` inside it is absent from the seam.
- `rev.lib.FactoryOnly`, named only in the library jar's
  `META-INF/spring.factories`, is not a participant.

Judgement: a list that exists and is wrong on these cases does not
satisfy "reports" in the sense of principles §6.1–6.3.

### 2. Default-deny — PARTLY MET

The embedded model is empty (`packs/models/00-none.yaml`). On the seed
jar every seam type and every seam member is `open`. On PetClinic every
seam type (84) and every seam member (43) is `open`. Measured.

Partial model, constructed in `modelcheck.go` and passed to `sweep.Run`
(packs/ was not edited). Measured member statuses:

| Member | Status | Pack |
|---|---|---|
| `Assert.notNull(Object, String)` | pack | review |
| `Assert.notNull(Object, Supplier)` | open | |
| `Assert.isTrue(boolean, String)` | open | |
| `ClassUtils.forName` | open | review, reason: argument 0 is not constant at `FrameworkUses` line 24 |
| `ClassUtils.resolveClassName` | pack | review |
| `ClassUtils.isPresent` | open | |
| `StringUtils.hasText` | open | |
| `StringUtils.trimWhitespace` | pack | review, reason empty |
| `ConditionOutcome.match` | open | |
| `SpringBootCondition.<init>` | open | |

Types in the model (`Assert`, `ClassUtils`, `StringUtils`) are `pack`.
Every other seam type stays `open`, including `StopWatch`, `BackOff`,
`ExponentialBackOff`, `BeanCreationException`,
`BeanCreationNotAllowedException`, `BeanFactoryPostProcessor`,
`Condition`, `SpringBootCondition`, `ImportSelector`, `Ordered`,
`Resource`, `TaskDecorator`.

The unlisted overload `notNull(Object, Supplier)` stays open while the
listed overload is pack. An unlisted member of a modelled type
(`isPresent`, `hasText`, `isTrue`) stays open. An unmodelled type stays
open. That part of default-deny holds. Measured.

Two holes, judgement against "a framework reference with no model entry
is always reported":

- `StringUtils.trimWhitespace` is modelled with `dynamic: [0]`. Its only
  site is the method reference in `FrameworkUses.trimRef` (line 20).
  The report marks it `pack` with an empty reason. The argument is not
  a constant at that site, because a method reference has no call
  arguments in the caller. The model's dynamic rule is not applied.
- `LibCondition.getMatchOutcome` calls `ConditionOutcome.match`. That
  call is absent. The class is absent from `kept_library_classes` and
  from participants. The application names it: `WhenLib` is
  `@Conditional(LibCondition.class)`, and `UsesLib` is `@WhenLib`.
  The constant pool of `WhenLib` stores the name as an annotation
  element of tag `c` (a Utf8 descriptor). There is no `CONSTANT_Class`
  for `LibCondition`. The closure does not follow that edge, so the
  class is never kept and its framework calls are never seen.
  `ComposedGate` calls the same `ConditionOutcome.match` and that call
  is reported, because `ComposedGate` is an application class.

`resolveClassName("java.lang.String", loader)` is pack while `loader`
varies. The probe's model marks only argument 0 dynamic. That discharge
follows the model. It is not a sweep defect. Judgement.

### 3. Byte-identical runs — MET

Same jar, two working directories (`/tmp` and the repository), plus a
third run. SHA-256 of the JSON:

| Run | SHA-256 | Bytes |
|---|---|---|
| PetClinic `pet-a`, `pet-b`, `pet-c` | `4855cb83ec2f87ac45687469d5598329fe4e15e5eeddcb32684827e1e40c4cd4` | 74899 |
| Seed jar `seed-a`, `seed-b` | `fba9bf12072da5908ad97d2246e4f5265fc309cdb931aaa94e65f2f203c0826c` | 23901 |
| Seed plus `extra-a.jar` then `extra-b.jar`, and the reverse | `f18548639fb487e43980031df93efba789515fed90c09fa216534a9e305f643e` | 23901 |
| Same, with the extra jars containing different `META-INF/spring.factories` | same hash as the plain extra-jar pair | 23901 |
| PetClinic plus two extra jars, both orders | `ffa47bc064b9718edec6c6be66675c978a5f52857695de23fc5d1d29346f57c2` | 74899 |

Adding jars changes the file. Ignoring `summary.dependency_jars`, the
PetClinic report with two extra jars equals the report of the fat jar
alone (94 jars versus 96), and the seed report with two extra jars
equals the seed report alone (1 versus 3). Order does not matter.
Factories inside those extra jars do not change a byte. Measured.

### 4. PetClinic seam contains the recorded framework types — MET

`docs/research/measurements.md` records 121 non-app types, of which
JDK 39 and framework 82. It does not record the names. J8 says a
re-derivation with `jdeps -verbose:class` on commit `1a87d298` gives
40 JDK and 81 framework, and that the seam contains all 81 plus three
annotation enums.

Re-derived here with the probe's command:

```
jdeps -verbose:class -cp target/classes --ignore-missing-deps target/classes
```

Parser: `^\s+(\S+\.\S+)\s+->\s+(\S+)\s+`. Result: 322 class edges,
125 targets, 121 non-app types. Of those, 40 are `java.*` and 81 are
framework. Zero `javax.*` JDK packages. `jdeps` with `filter:none`
produces the same 121. The names are
[petclinic-jdeps-framework.txt](docs/reviews/T4/petclinic-jdeps-framework.txt)
and [petclinic-jdeps-jdk.txt](docs/reviews/T4/petclinic-jdeps-jdk.txt).

Every one of the 81 is in the sweep seam. None of the 40 JDK types is
in the seam. The seam has three types jdeps does not report, all with
`uses: [annotation]`: `jakarta.persistence.CascadeType`, `FetchType`,
`GenerationType`.

No application class appears as a seam type. The package
`org.springframework.samples.petclinic` shares a prefix shape with
Spring, and the kept-class check runs first, so those classes stay
application code. Measured.

Judgement: J8's account is right. 40 + 81 = 121, the same total as
measurements.md. The earlier 39/82 split counted one `java.*` type on
the framework side; the old script was not kept, so which type was
swapped is not recoverable. The criterion's "82" has no stored list.
The check the criterion can actually mean — every framework type the
measurement's tool reports is in the seam — holds for the re-derived
81, and the seam is a superset by the three enums. Requiring the seam
to contain a JDK type would contradict J7 and the measured split.

### 5. Seeded reflective load, custom condition, unmodelled call — MET

The maker's jar (their tests, package passed) reports a non-constant
`Class.forName`, a class that implements `Condition`, and
`StringUtils.hasText` as unmodelled.

This review's jar reports the same three shapes under names the maker
did not use:

- Reflective load: `ReflectiveLoads.concatenated` line 28,
  `Class.forName("rev.seed." + part)`, primitive
  `java/lang/Class.forName`, status `open`.
- Custom condition: `PlainCondition` is a participant, kind
  `definition-phase`, via `org/springframework/context/annotation/Condition`.
  `ComposedGate` is a participant via `SpringBootCondition`. `UsesPlain`
  carries `@WhenPlain`, and `WhenPlain` is `@Conditional(PlainCondition.class)`.
- Unmodelled call: `StringUtils.hasText(String)` status `open`, sites
  `FrameworkUses.text` line 12 and `lambda$textLambda$0` line 16.
  `ClassUtils.forName` at `FrameworkUses.dynamicForName` line 24 is
  also `open`.

Judgement: the criterion asks that a jar containing one of each has
all three reported. It does. The misses in findings 4, 6 and 8 are
further seeds of the same families, and they fail criteria 1 and 6.
They do not erase the three that are reported.

### 6. Each site is static, pack, or open — PARTLY MET

Every primitive, seam member and seam type in both reports has status
`static`, `pack` or `open`. There is no fourth status and no empty
status on a reported site. Measured.

The discharge is wrong on five sites. A static or pack mark means the
deciding argument is a constant, or a pack entry covers the reference
including its dynamic arguments (principles §6). These marks do not:

- `ReflectiveLoads.threeArg` line 63. `Class.forName(String, boolean, ClassLoader)`
  with a constant name `java.lang.String` and the caller's `ClassLoader`
  argument. Status `static`, value `java.lang.String`.
- `ReflectiveLoads.virtualDynamic` line 101. `findVirtual` with a
  constant class `String` and a non-constant method name. Status
  `static`, value `java/lang/String`. The constant-name call
  `virtualFixed` (line 106, name `"length"`) has the same value, so
  the report does not show that the name was ignored.
- `ReflectiveLoads.valueOfPick` line 135. `String.class.getMethod("valueOf", types)`
  where `types` is chosen by a branch (`Object.class` or `int.class`).
  Status `static`, value `java/lang/String#valueOf`.
- `ReflectiveLoads.services` line 126. `ServiceLoader.load(Marker.class, loader)`
  with a non-constant loader. Status `static`, value `rev/seed/Marker`.
  The one-argument `load(Marker.class)` on line 125 is the same value
  and is a fair static mark.
- `FrameworkUses.trimRef` line 20, under the partial model.
  `StringUtils::trimWhitespace` with `dynamic: [0]`. Status `pack`,
  pack `review`, reason empty.

Judgement: the vocabulary is present. The criterion, read against
principles §6, requires the mark to be the right discharge. These five
are the wrong discharge. The first three are the serious kind: a
non-constant class or member lookup marked resolved statically.

## Findings

Ordered by severity. "Measured" is the report or the bytecode.
"Judgement" is why that report is the wrong discharge.

### 1. High. `threeArg` — three-argument `Class.forName` marked static

Seed: `ReflectiveLoads.threeArg(ClassLoader loader)` line 63,
`Class.forName("java.lang.String", true, loader)`.

Sweep: primitive `java/lang/Class.forName`, category `class-load`,
status `static`, value `java.lang.String`, pc 4.

Why it is wrong. Measured: the catalog rule for `Class.forName` is
`static: arg0-string`, and the matcher keys on owner plus name, so
every overload inherits it. The third argument is the loader that
defines the class. A loader can answer `"java.lang.String"` with a
class that is not the bootstrap one. Judgement: the name being constant
does not resolve the class this call returns. The site has to stay open,
or the rule has to be per descriptor and has to require the loader.

### 2. High. `virtualDynamic` — `findVirtual` with a non-constant name marked static

Seed: `ReflectiveLoads.virtualDynamic(String methodName)` line 101,
`MethodHandles.lookup().findVirtual(String.class, methodName, MethodType.methodType(int.class))`.

Sweep: primitive `java/lang/invoke/MethodHandles$Lookup.findVirtual`,
status `static`, value `java/lang/String`, pc 12.

Why it is wrong. Measured: the catalog rule is `static: arg0-class`.
The method name is the next argument and is the parameter `methodName`.
`virtualFixed` (line 106, name `"length"`) is reported with the same
value. Judgement: a reflective lookup is resolved when the class and
the member are both constant. Here the member is not. Marking it static
drops the decision. `getMethod` in the same catalog uses
`recv-class+arg0-string`, so the catalog already treats a member name
as deciding for one reflective lookup and ignores it for this one.

### 3. High. `valueOfPick` — `getMethod` with non-constant parameter types marked static

Seed: `ReflectiveLoads.valueOfPick(boolean asInt)` line 135.
`String.class.getMethod("valueOf", types)` where `types` is
`Object.class` or `int.class` depending on `asInt`.

Sweep: primitive `java/lang/Class.getMethod`, status `static`,
value `java/lang/String#valueOf`, pc 32.

Why it is wrong. Measured: the catalog rule is
`recv-class+arg0-string`. The class and the name are constant. The
parameter-type array is a local filled on one side of a branch.
`declaredDynamic` (`getDeclaredMethod` with a non-constant name, line
139) stays `open`, so a non-constant name is handled and a non-constant
type array is not. Judgement: `valueOf(Object)` and `valueOf(int)` are
different methods. The value `java/lang/String#valueOf` claims the
member is resolved. It is not.

### 4. High. `forNameRef` — `Class::forName` is not reported

Seed: `ReflectiveLoads.forNameRef()` returns `Class::forName` as a
`NamedLoad` (`Class<?> load(String)`). The bootstrap method handle is
`REF_invokeStatic java/lang/Class.forName(String)Class`.

Sweep: no primitive for this site. The lambda
`n -> Class.forName(n)` (`lambda$forNameLambda$0`, line 93) is reported
`open`.

Why it is wrong. Measured: a lambda whose body contains `invokestatic`
is swept. A method reference is only a bootstrap argument. That path
records framework members and does not consult the primitive list.
Judgement: `Class.forName` is on the primitive list. J7's deferral of
unlisted JDK APIs does not cover a listed primitive invoked through a
method reference. This is an implementation miss.

### 5. High. `trimRef` — method reference marked pack while argument 0 is dynamic

Seed: `FrameworkUses.trimRef()` line 20, `return StringUtils::trimWhitespace`.
Partial model: `trimWhitespace(String)` with `dynamic: [0]`.

Sweep under that model: seam member status `pack`, pack `review`,
reason empty. Under the empty embedded model the same site is `open`
(so the site is seen as a framework member).

Why it is wrong. Measured: the only site has no constant argument 0.
The dynamic check runs for an invoke that carries a stack frame. The
method-reference path passes no frame, and the check is skipped, so
the member stays pack. Judgement: the model's rule is that a dynamic
argument which is not constant at every site stays open. This site
violates that rule. A method reference to a modelled member with a
dynamic argument is the same shape as a call whose argument is unknown.

### 6. High. `LibCondition` — annotation class literal is not a closure edge

Seed: `rev.lib.LibCondition extends SpringBootCondition` and calls
`ConditionOutcome.match()`. The only reference from application code
is `@Conditional(LibCondition.class)` on the annotation `WhenLib`,
used as `@WhenLib` on `UsesLib`.

Sweep: `LibCondition` is not a participant, not in
`kept_library_classes` (`rev/lib/Helper` is the only kept library
class), and not in `missing_classes`. `ConditionOutcome.match` appears
once, from `ComposedGate` line 11. `WhenLib` does contribute the seam
type `Conditional` (`uses: [annotation]`).

Why it is wrong. Measured: the class name is an annotation element,
not a `CONSTANT_Class`, so the closure never loads the class.
`ComposedGate` and `PlainCondition` are found because they are
application classes and their supertypes are framework extension
points. That path does not depend on the annotation that names them.
Judgement: a condition the application selects by a composed
annotation is a definition-phase participant (principles §6.3). Its
framework calls are references default-deny must report (criterion 2).
Both disappear together.

### 7. Medium. `services` — two-argument `ServiceLoader.load` marked static

Seed: `ReflectiveLoads.services(ClassLoader loader)` line 126,
`ServiceLoader.load(Marker.class, loader)`.

Sweep: both the one-argument call (line 125) and the two-argument call
are status `static`, value `rev/seed/Marker`.

Why it is wrong. Measured: the catalog rule is `static: arg0-class`
for every `load` overload. The service type is constant. The loader
argument is the parameter. Judgement: which loader is searched decides
which `META-INF/services` entries are found. The one-argument form,
which uses the caller's loader, is a fair static mark. The two-argument
form is the same family as finding 1: a descriptor-blind arg0 rule.
Less severe than finding 1 because the service interface is the type
that gets loaded, and that part is constant.

### 8. Medium-high. `FactoryOnly` — registration files in dependency jars are ignored

Seed: `rev.lib.FactoryOnly` is named only by
`src/lib/META-INF/spring.factories`
(`ApplicationContextInitializer=rev.lib.FactoryOnly`), packed inside
`BOOT-INF/lib/revlib.jar`. The application jar's own
`META-INF/spring.factories` names `rev.seed.OnlyFactories`.
`META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports`
names `rev.seed.ImportsOnly`. `META-INF/services/rev.seed.Marker` names
`rev.seed.ServiceImpl`.

Sweep: participants include `OnlyFactories`, `ImportsOnly` and
`ServiceImpl`, each kind `registered`, via those three application
resources. `FactoryOnly` is absent. Two extra dependency jars that
contain different `spring.factories` files do not change the
participant list; they change only `summary.dependency_jars`.

Why it is wrong. Measured: registration is read from the application's
resources. `appjar` stores dependency-jar metadata and the sweep does
not read it. Judgement: a class registered only through a dependency
jar's `spring.factories` is a definition-phase participant. The
application-resource path works. The dependency-jar path is a hole.
Framework jars' own factories may belong to packs; a kept library's
factory file is application-reachable configuration and is invisible.

### 9. Medium. `findClass` and `findSystemClass` are not primitives

Seed: `SubLoader.findByName` calls `findClass(name)`.
`SubLoader.findSystem` calls `findSystemClass(name)`.

Sweep: no primitive for either call. The same class's `loadClass`
(the override, line 9), `throughOverride` (line 13) and
`ReflectiveLoads.externalLoad` (line 169) are reported as
`java/lang/ClassLoader.loadClass`, status `open`. The supertype walk
does map an invoke on the subclass back to `ClassLoader.loadClass`.
`SubLoader` itself is reported as primitive `extends java/lang/ClassLoader`,
category `class-define`, status `open`.

Why it is wrong. Measured: `findClass` and `findSystemClass` are absent
from `packs/catalog.yaml`. Judgement: both load a class by name
(principles §6.1). J7 says a JDK API outside the enumerated list is
deferred to the translator. That sentence is accurate as a description
of the catalog. It is a narrow reading of §6.1, which names class
loading by name without limiting it to `loadClass` and `Class.forName`.
The requested seed, `loadClass` through a subclass, is reported. This
finding is the two neighbouring calls.

### 10. Medium. `invokeExact` and `MethodHandleProxies.asInterfaceInstance` are not primitives

Seed: `ReflectiveLoads.invokeExact` line 113 calls
`MethodHandle.invokeExact` on the handle from
`findVirtual(String.class, "length", ...)`. `handleProxy` line 121
calls `MethodHandleProxies.asInterfaceInstance(Runnable.class, run)`.

Sweep: the `findVirtual` at line 111 is reported `static`, value
`java/lang/String` (the name `"length"` is constant, so the class-only
rule happens to land on a constant member). `invokeExact` is absent.
`asInterfaceInstance` is absent. `Proxy.newProxyInstance` in
`ReflectiveLoads.proxy` line 130 is reported `open`.

Why it is wrong. Measured: neither method is in the catalog.
Judgement: `invokeExact` is reflective member access. On this
particular seed the handle was built from constants, and that
`findVirtual` is reported; a handle that arrived as a parameter would
produce no site at all. `asInterfaceInstance` builds a proxy, which
§6.1 lists next to reflective access, and `Proxy.newProxyInstance` is
already reported.

### 11. Low. `ChosenBySelector` — the class named by `ImportSelector.selectImports` is not recorded

Seed: `Picker.selectImports` returns `"rev.seed.ChosenBySelector"`.

Sweep: `Picker` is a participant, kind `definition-phase`, via
`ImportSelector`. `ChosenBySelector` is an application class and is
not a participant.

Why it is recorded here. Measured: the returned string is not read.
Judgement: the decision point, the selector, is visible. The constant
class name it contributes is not. This is a gap in what the participant
list records. It is not, by itself, a failure of criteria 1 or 5,
because the selector class is reported.

## Seeds the sweep handled correctly

Recorded so the findings are not the whole run. All measured on the
empty embedded model unless noted.

Class loading that stayed open, correctly: `concatenated` (concatenation),
`fromLocalReassigned`, `fromField`, `fromLocalOnce` (a local used once,
still open because locals are not tracked; conservative),
`ternary`, `switched`, `wrapped` (`new String(...)`),
`printThenLoad`, the first `forName` in `concatThenFixed`,
`lookupFindClass` (non-constant argument to `Lookup.findClass`),
the `<clinit>` assignment of `CLINIT` then `forName`,
`Helper.load`'s `Class.forName`. No false static from a stack that
had been used for a call or a concatenation before the `forName`.

Class loading that is static, correctly: `foldedConcat` value
`rev.seed.Folded` (two literals the compiler folded),
`inlined` value `java.util.ArrayList` (a static final inlined into the
caller), the second call in `concatThenFixed` value `java.lang.Integer`,
`resourceFixed` value `java/lang/String.class`.

Other primitives, correctly open: `defineClass` even though the name
`"rev.seed.Generated"` is constant (`static: never`);
`Proxy.newProxyInstance`; `ObjectInputStream.<init>` and `readObject`;
`ScriptEngineManager.<init>` and `ScriptEngine.eval`;
`URLClassLoader.<init>`; `System.loadLibrary` even with a constant
name (`static: never`). `extends ClassLoader` on `SubLoader`.

`Orphan.hidden` concatenates a name and calls `Class.forName`. Nothing
in the application references `Orphan`. It is not reported. The closure
is doing its job.

Framework shapes, all `open` seam types: `BeanCreationException` from
`ThrowsOnly` (`uses: [constant, signature]`);
`BeanCreationNotAllowedException` from `CatchOnly`
(`uses: [code, constant]`, a catch type);
`Resource` from `GenericOnly` (`uses: [signature]`, a generic argument);
`TaskDecorator` from `BoundOnly` (a type bound);
`StopWatch` from `ArrayOnly` (an array element type);
`BackOff` from `AnnotOnly` and `ExponentialBackOff` from
`AnnotArrayOnly` (annotation values).

Participants found: `ComposedGate`, `PlainCondition`, `Mutator`,
`MutatorChild` (transitive subclass), `IfaceBFPP`, `ViaIface`
(interface inheritance), `Picker`, and the three application
registrations `OnlyFactories`, `ImportsOnly`, `ServiceImpl`.
`OrderRank` is `unclassified` via `Ordered`.

`StringUtils.hasText` is reported both at the direct call and inside
the lambda. `StringUtils.trimWhitespace` is reported as a seam member
from the method reference (the false pack is finding 5, and it appears
only once a model marks the member pack with a dynamic argument).

Partial model, correctly: listed `notNull(Object, String)` is pack;
unlisted `notNull(Object, Supplier)` is open; `forName` stays open
with a reason that names `FrameworkUses` line 24; `isPresent` and
`hasText` stay open; unmodelled types stay open; modelled types are pack.

## J7 and J8

J7 is partly an honest reading. Measured behaviour matches the two
consequences it states. Default-deny is applied to framework references
the closure keeps, and it is not applied to the JDK as a whole.
A dependency outside every catalog prefix is kept and swept: `Helper`
is kept, and its `Class.forName` and `Assert.notNull` are reported.
The PetClinic package is not pulled into the seam by the Spring prefix.

J7 does not disclose two limits that showed up in this run. The
enumerated primitive list omits `findClass`, `findSystemClass`,
`MethodHandle.invokeExact` and `MethodHandleProxies.asInterfaceInstance`
(findings 9 and 10). And a method reference to a primitive that is on
the list is dropped (finding 4). The second is an implementation miss,
not a catalog deferral. Judgement: the JDK-deferral sentence must not
be read as covering `Class::forName`.

J8 is right. The recount in criterion 4 is the same split J8 states:
40 JDK, 81 framework, 81 of 81 in the seam, plus the three annotation
enums. Judgement, on top of that measurement: the 39/82 row in
measurements.md is the same 121 with one type on the other side, and
treating the re-derived 81 as the criterion's list is the honest
reading. The seam's three extra enums are references jdeps does not
emit; they support the sweep rather than inflate a count to chase 82.

## What has to change before T4 can be achieved

- A primitive is `static` only when every argument that selects the
  class or the member is constant. Match overloads by descriptor.
  Three-argument `Class.forName` and two-argument `ServiceLoader.load`
  have to consider the `ClassLoader`. `findVirtual` and `findStatic`
  have to require the name. `getMethod` has to require the parameter
  types, or it has to stop claiming the member is resolved.
- Run the primitive matcher on method handles stored in `invokedynamic`
  bootstrap arguments. A method reference to a modelled member whose
  model says an argument is dynamic has no constant argument and stays
  open.
- Treat an annotation element of tag `c` as a closure edge, so a
  condition named only that way is kept and classified, and the
  framework calls inside it are swept.
- Read registration files from dependency jars the application keeps,
  not only from the application's own resources.
- Put `findClass`, `findSystemClass`, `MethodHandle.invokeExact` and
  `MethodHandleProxies.asInterfaceInstance` on the primitive list, or
  write an explicit bound in the catalog that principles §6.1 does not
  require them. A silent omission is what J7 currently papers over.

## Verdict

T4 is not achieved. Criteria 3, 4 and 5 are met. Criteria 1, 2 and 6
are partly met, and the failures are discharges: non-constant lookups
marked `static` or `pack`, and framework code the application names
that the sweep never keeps. Marking T4 achieved on the maker's three
tests would grade past those cases.
