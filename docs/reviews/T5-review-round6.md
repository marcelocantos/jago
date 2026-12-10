# T5 review, round 6

Reviewer: Grok 4.7. The piece under review was written by Claude Fable 5.2. This round does not change product code. It judges criterion 2 on the current pinned pilot, reitti, and checks whether anything since the commit round 5 measured would move criteria 1, 3 and 4.

Round 5 (`docs/reviews/T5-review-round5.md`) judged all four criteria MET. Its pilot half of criterion 2 was spring-petclinic-rest. The corpus clerk now selects reitti (Spring Boot 4.1, Java 25, 494 source files).

Labels: a sentence marked **measured** comes from a command run in this round. A sentence marked **judgement** is a reading of that evidence, or of code that was not re-executed.

## What was run

Scratch, from `scratch-root` at the start of the run: `/Volumes/Storage/worktrees/jago-review-t5r6-main`. Removed after this review was written. The pilot checkout was not modified and was not rebuilt.

JDK: `/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`, `javac 25.0.5.1` (**measured**). Class path: `/Volumes/Storage/worktrees/jago-census/reitti/cp.txt`. Source root: `/Volumes/Storage/worktrees/jago-census/reitti/src/src/main/java`. Jar: `/Volumes/Storage/worktrees/jago-census/reitti/src/target/reitti-app.jar`.

`GOWORK=off go build -o <scratch>/bin/jago ./cmd/jago`, then `jago model` twice, exactly as `README-pilot.txt` states it: `JAGO_JAVA_HOME` set to that JDK, `-work`, `-classpath-file`, the jar, the source root. No `-release` and no `-javac-arg`. The class-file major chose release 25 (**measured**, `out/release.txt`). cv job 1095, label `t5r6-reitti`, exit 0. Commands and the reviewer's tools are in `docs/reviews/T5-round6/`.

The tree this run was started against was `3931822b817bd18090900bb2b126d5282472df57`. Blobs recorded then, and still the blobs of `HEAD` when this review was written:

| file | blob |
|---|---|
| `internal/model/model.go` | `13095b32950feada6a498b3705fb5f517f1a6959` |
| `internal/frontend/frontend.go` | `3a96b2fddf7399bb939a72a8f4884ac008baf95b` |
| `internal/classfile/code.go` | `82ae7fce87f801638155f689f83ae0b150aef6bc` |

## Product code since round 5

Round 5 measured `model.go` at that same blob, at commit `c3ef612` ("Close the last escapes found by the T4 and T5 reviews"). `git diff c3ef612..HEAD` for `internal/frontend`, `internal/model`, `internal/classfile` and `cmd/jago` is `cmd/jago/buildcmd.go`, `census.go`, `hybrid.go`, `witness.go`, and seven lines in `internal/classfile/code.go` (**measured**). `internal/frontend` and `internal/model` are unchanged.

Commit `326e037` adds, for `ldc2_w` (opcode `0x14`) of a `Dynamic` constant, a `Ref` with `Op = OpLdc` and `Const` set to that constant (`internal/classfile/code.go` lines 246–254). It does not set `Ref.Dynamic`. `Ref.IsInvoke` is `Op >= OpInvokevirtual && Op <= OpInvokedynamic`; `OpLdc` is `0x12`, so the new ref is not an invoke. `BytecodeCalls` keeps a ref only when `IsInvoke()` is true and `Dynamic == nil` (`internal/model/model.go`). The stack effect is still one wide push. **Judgement:** this cannot change typed trees, the call list, the cross-check, or diagnostics. A sweep that walks `OpLdc` refs would see the new ref. That sweep is outside T5.

`frontend-apt-test` was not re-run. Reitti has no annotation processors and no generated sources (**measured**: the model run's diagnostics are empty, and the pilot README does not pass a processor). Criterion 1's Lombok and MapStruct evidence remains round 5's run of that test, on a frontend blob that has not changed. **Judgement.**

PetClinic was not re-run. Round 5 measured it (exit 0, release 17, 2179/2179 expressions typed, 296/296 calls resolved, 0 untyped, 0 call-row diffs) on this same frontend and model. **Judgement:** that half still stands because the code that produced it did not change.

## Counts

Both model runs exited 0. stderr was empty both times (0 bytes). Diagnostics empty. `source_calls_not_in_bytecode` empty.

| | run 1 | run 2 |
|---|---|---|
| exit | 0 | 0 |
| classes | 734 | 734 |
| classes with source | 722 | 722 |
| methods | 6658 | 6658 |
| methods with a tree | 4023 | 4023 |
| compiler-generated methods | 2635 | 2635 |
| bytecode-only methods | 0 | 0 |
| units | 494 | 494 |
| expressions (tool counter) | 156271 | 156271 |
| expressions typed (tool counter) | 156271 | 156271 |
| calls | 26406 | 26406 |
| calls resolved | 26406 | 26406 |
| unresolved | none | none |
| source calls cross-checked | 26402 | 26402 |

**Measured**, byte for byte: `report_cmp=0`, `stderr_cmp=0`, `trees_diff_exit=0` (0 lines). Each tree directory is 495 files. sha256 of both is `37e72bae8d372ff71c600808f0c740286a5257fd27f420429ae3a07a979ad736`.

The tool counter is not the independent measure. `check` in `ExportPlugin.java` skips a node it calls name-only: a name inside an import or a package declaration, a symbol whose kind is `PACKAGE`, and the variable of an assignment whose grandparent is an annotation (the annotation element name). Those nodes are still written.

**Measured** by walking the exported trees with the same expression kinds the scanner uses: 160871 expression nodes, of which 4600 are name-only (3146 package symbols and 1454 annotation element names, no overlap). `160871 − 4600 = 156271`, which is the tool counter. Those 4600 nodes are written and typed. The counter omits them. It does not omit an untyped expression.

Independent scanner (`docs/reviews/T5-round6/Scan.java`, JDK 25 `javac`, the same class path, `--release` taken from the model run's `javac.args`):

```
SCAN_SUMMARY files=494 expressions=160830 untyped=0
  invocations=23736 constructors=2256 references=414
  calls_without_target=0
```

`compare_files.py`, per source file, against the exported trees:

| | scanner | exported trees |
|---|---|---|
| files | 494 | 494 |
| expressions | 160830 | 160871 |
| untyped | 0 | 0 |
| method invocations | 23736 | 23736 |
| constructor calls | 2256 | 2256 |
| method references | 414 | 414 |
| calls with no target | 0 | 0 |

Files that differ: 18. Call multisets (kind, line, owner, name, descriptor) matched on every file. Global kind deltas, and nothing else: `IDENTIFIER` 67972 vs 68007 (+35), `PARAMETERIZED_TYPE` 3146 vs 3148 (+2), `UNBOUNDED_WILDCARD` 15 vs 19 (+4). `35 + 2 + 4 = 41`.

## Why the 18 files differ

`TreeScanner.visitInstanceOf` scans the pattern when there is one, and the type otherwise. The plugin writes both `getType()` and `getPattern()`. For a pattern `instanceof`, the type tree is exported twice. **Measured:** the expression nodes under `instanceof.type` when a pattern is present sum to 41, and the per-file sum equals that file's extra count. Every extra node is typed. None of them is a call. No pattern-instanceof file is missing from the delta, and the plain `instanceof` files do not differ. This is surplus, not an omission.

| file | extra expressions |
|---|---|
| `config/FilePropertySourceInitializer.java` | 1 |
| `config/security/MagicLinkSessionValidationFilter.java` | 1 |
| `controller/MemoryBlockController.java` | 1 |
| `controller/MemoryController.java` | 1 |
| `controller/NotificationIndicatorAdvice.java` | 1 |
| `controller/api/ReittiPhotoApiController.java` | 1 |
| `controller/api/TileProxyController.java` | 3 |
| `controller/api/v2/MemoryDataController.java` | 1 |
| `controller/settings/MapStylesSettingsController.java` | 1 |
| `repository/TimelineOverviewStatisticsService.java` | 1 |
| `service/MapLibreMapStylesService.java` | 10 |
| `service/MemoryService.java` | 3 |
| `service/extension/ExtensionCatalogService.java` | 9 |
| `service/extension/ExtensionHttpClient.java` | 3 |
| `service/extension/ExtensionProxyService.java` | 1 |
| `service/h3/H3SpatialCoverageService.java` | 1 |
| `service/integration/IntervalsIcuIntegrationService.java` | 1 |
| `service/jobs/JobSchedulingService.java` | 1 |

`ExtensionCatalogService.java` is the one file whose extra is not only identifiers: `IDENTIFIER` +3, `PARAMETERIZED_TYPE` +2, `UNBOUNDED_WILDCARD` +4. That is two duplicated `Map<?, ?>` types plus one simple type, under pattern `instanceof`. **Measured** as part of the 41.

## The four calls the cross-check does not count

`26406 − 26402 = 4`. `SourceCalls` drops a reference whose owner is `Array` and whose name is `<init>` (`internal/model/model.go`), because `int[]::new` names no method and compiles to an array allocation. The four are resolved in the tree (`calls_resolved` is 26406). **Measured:**

| file:line | type of the reference |
|---|---|
| `repository/TripJdbcService.java:284` | `IntFunction<Long[]>` |
| `repository/SignificantPlaceJdbcService.java:340` | `IntFunction<Long[]>` |
| `repository/RawLocationPointJdbcService.java:314` | `IntFunction<Timestamp[]>` |
| `repository/ProcessedVisitJdbcService.java:284` | `IntFunction<Long[]>` |

Each descriptor is `(I)V`, owner `Array`, name `<init>`. They are not unresolved calls. They are a limit of the cross-check.

## Sampled calls

`sample_calls.py` drew 45 calls from the 26406. `check_samples.py` then ran `javap -p -s` on the owner and `javap -c -p -v` on the enclosing class. All 45 targets exist with the stated descriptor (**measured**). 43 sites name that owner in the invoke. Two sites name the receiver's static type instead of the declaring class; the descriptor is the same. That is the split round 5 already recorded for `callKey`, which ignores the owner of an ordinary method. The checker's "fail" was an owner window of 240 characters, not a missing method.

The sampler looked for kind `LAMBDA`. The exported kind is `LAMBDA_EXPRESSION`, so its lambda and unnamed tags never fired. That is a reviewer-tool bug. The calls it missed were taken from the trees by `extra_checks.py` and checked with `javap` by hand. They are listed after the 45.

1. `CsrfCookieFilter.java:47` `Cookie.getValue()Ljava/lang/String;` method reference. invoke found.
2. `MagicLinkAuthenticationFilter.java:82` `UserJdbcService.findById(Ljava/lang/Long;)Ljava/util/Optional;` method reference. invoke found.
3. `RememberMeKeyProvider.java:27` `RememberMeKeyProvider.generateKey()Ljava/lang/String;` method reference. invoke found.
4. `CoverageHierarchyController.java:85` `GrantedAuthority.getAuthority()Ljava/lang/String;` method reference. invoke found.
5. `LoginAttemptService.java:86` `java/lang/Record.<init>()V` record canonical super call. invoke found.
6. `CoverageHierarchyController.java:46` `java/lang/Record.<init>()V` record canonical super call. invoke found.
7. `NotificationIndicatorAdvice.java:49` `java/lang/Record.<init>()V` record canonical super call. invoke found.
8. `MemoryBlockController.java:118` `Optional.orElse(Ljava/lang/Object;)Ljava/lang/Object;` inside a switch. invoke found.
9. `MemoryController.java:394` `Model.addAttribute(Ljava/lang/String;Ljava/lang/Object;)Lorg/springframework/ui/Model;` inside a switch. invoke found.
10. `MetadataController.java:57` `Optional.orElse(Ljava/lang/Object;)Ljava/lang/Object;` switch expression. invoke found.
11. `MetadataController.java:57` `Collections.emptyMap()Ljava/util/Map;` generic method, switch expression. invoke found.
12. `TileProxyController.java:399` `String.toLowerCase()Ljava/lang/String;` switch expression. invoke found.
13. `LoginAttemptService.java:56` `AbstractAuthenticationEvent.getAuthentication()Lorg/springframework/security/core/Authentication;` pattern `instanceof`. Target exists on `AbstractAuthenticationEvent` with that descriptor. The invoke at the site is `invokevirtual AuthenticationFailureBadCredentialsEvent.getAuthentication` with the same descriptor. Source is `event.getAuthentication() instanceof UsernamePasswordAuthenticationToken`.
14. `NotificationIndicatorAdvice.java:36` `Authentication.getPrincipal()Ljava/lang/Object;` `instanceof`. invoke found.
15. `AboutController.java:60` `tools/jackson/core/type/TypeReference.<init>()V` anonymous class, the `var` initializer. invoke found.
16. `MemoryBlockImageGalleryJdbcService.java:29` `java/lang/Object.<init>()V` anonymous `RowMapper`. invoke found.
17. `QuartzConfig.java:24` `SpringBeanJobFactory.<init>()V`. The enclosing class is `public static class AutowiringSpringBeanJobFactory` (source line 21). invoke found.
18. `LoginAttemptService.java:88` `Instant.isBefore(Ljava/time/Instant;)Z` inside the record method `expired`. invoke found.
19. `CustomErrorController.java:134` `StringBuilder.append(Ljava/lang/String;)Ljava/lang/StringBuilder;` text block (a string literal whose value contains a newline; `TEXT_BLOCK` is not a javac kind). invoke found.
20. `IllegalConfigurationException.java:7` `RuntimeException.<init>(Ljava/lang/String;)V` text block. invoke found.
21. `ReittiApplication.java:14` `SpringApplication.<init>([Ljava/lang/Class;)V` varargs. invoke found.
22. `ConditionalOnPropertyNotEmptyCondition.java:28` `ConditionMessage.forCondition(Ljava/lang/Class;[Ljava/lang/Object;)L…Builder;` varargs. invoke found.
23. `ConditionalOnPropertyNotEmptyCondition.java:19` `AnnotatedTypeMetadata.getAnnotationAttributes(Ljava/lang/String;)Ljava/util/Map;` default method. invoke found.
24. `FilePropertySourceInitializer.java:21` `java/lang/Iterable.forEach(Ljava/util/function/Consumer;)V` default method. `Iterable` declares `public default void forEach(Consumer<? super T>)` with that descriptor. The invoke is `invokevirtual MutablePropertySources.forEach` with the same descriptor. Source is `getPropertySources().forEach`.
25. `FilePropertySourceInitializer.java:25` `Objects.requireNonNull(Ljava/lang/Object;)Ljava/lang/Object;` generic method. invoke found.
26. `FlywayCustomizer.java:14` `Map.of(Ljava/lang/Object;Ljava/lang/Object;)Ljava/util/Map;` generic method. invoke found.
27. `LoginAttemptService.java:36` `LoginAttemptService.<init>(ILjava/time/Duration;Ljava/time/Clock;L…NotificationProducers;)V` `this()`. invoke found.
28. `ReittiApplication.java:11` `java/lang/Object.<init>()V` `super()`. invoke found.
29. `MapStylesSettingsController.java:258` `java/lang/Enum.<init>(Ljava/lang/String;I)V` enum constructor. invoke found.
30. `UserSettingsDTO.java:32` `java/lang/Enum.<init>(Ljava/lang/String;I)V` enum nested in a record. invoke found.
31. `ReittiApplication.java:15` `SpringApplication.addInitializers([L…ApplicationContextInitializer;)V` varargs. invoke found.
32. `ReittiApplication.java:15` `FilePropertySourceInitializer.<init>()V`. invoke found.
33. `ReittiApplication.java:16` `SpringApplication.run([Ljava/lang/String;)L…ConfigurableApplicationContext;` varargs. invoke found.
34. `AppConfig.java:17` `java/lang/Object.<init>()V` `super()`. invoke found.
35. `AppConfig.java:20` `GeometryFactory.<init>(L…PrecisionModel;I)V`. invoke found.
36. `AppConfig.java:20` `PrecisionModel.<init>()V`. invoke found.
37. `AppConfig.java:25` `BCryptPasswordEncoder.<init>()V`. invoke found.
38. `AppConfig.java:30` `RedisCacheManager$RedisCacheManagerBuilder.cacheWriter(L…RedisCacheWriter;)L…RedisCacheManagerBuilder;` static nested builder. invoke found.
39. `AppConfig.java:31` `RedisCacheWriter.create(L…RedisConnectionFactory;Ljava/util/function/Consumer;)L…RedisCacheWriter;`. invoke found.
40. `AppConfig.java:32` `RedisCacheWriter$RedisCacheWriterConfigurer.immediateWrites(Z)L…Configurer;` static nested builder. invoke found.
41. `AppConfig.java:32` `RedisCacheWriter$RedisCacheWriterConfigurer.batchStrategy(L…BatchStrategy;)L…Configurer;`. invoke found.
42. `AppConfig.java:32` `BatchStrategies.scan(I)L…BatchStrategy;`. invoke found.
43. `ClearCacheOnStartupListener.java:14` `LoggerFactory.getLogger(Ljava/lang/Class;)Lorg/slf4j/Logger;`. invoke found.
44. `ClearCacheOnStartupListener.java:18` `java/lang/Object.<init>()V` `super()`. invoke found.
45. `ClearCacheOnStartupListener.java:24` `CacheManager.getCacheNames()Ljava/util/Collection;`. invoke found.

### Calls the automatic sampler missed

**Unnamed lambda**, `SignificantPlaceJdbcService.java:37`, source `(rs, _) -> new SignificantPlace(...)`. **Measured** in the tree: a `LAMBDA_EXPRESSION` of type `RowMapper<SignificantPlace>`. The first parameter is `rs`, type `ResultSet`. The second parameter's name is the empty string, symbol kind `PARAMETER`, type `I`. javac rewrites `_` to `names.empty` before attribution (`JavacParser.variableDeclaratorRest`; `Symbol.isUnnamedVariable` is `name.isEmpty()`). The empty name is javac's representation, not a name jago dropped. Across the trees, 70 parameter symbols have an empty name and all 70 are typed. Zero are untyped.

The constructor call inside that lambda resolves to `SignificantPlace.<init>(Ljava/lang/Long;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/Double;Ljava/lang/Double;Ljava/util/List;Lcom/dedicatedcode/reitti/model/geo/SignificantPlace$PlaceType;Ljava/time/ZoneId;ZLjava/lang/Long;)V`, typed `SignificantPlace`. `javap -p -s` of `SignificantPlace` has that exact descriptor. `javap -c -p -v` of `SignificantPlaceJdbcService` shows `invokedynamic #0:mapRow` in `<init>`, bootstrap `lambda$new$0`, flags `(0x100a) ACC_PRIVATE, ACC_STATIC, ACC_SYNTHETIC`, descriptor `(PointReaderWriter, ResultSet, int)SignificantPlace`. The body `invokespecial`s `SignificantPlace.<init>` with the descriptor above. The `ResultSet.getLong`, `getString`, `getDouble`, `getBoolean`, `PointReaderWriter.wktToPolygon`, `PlaceType.valueOf` and `ZoneId.of` calls in the same lambda (lines 38–49) are the same invoke instructions, with the descriptors the tree records. The local-variable table names slot 0 `pointReaderWriter` and slot 1 `rs`. Slot 2, the unnamed `int`, is absent from the table and present in the stack map as `int`.

**Switch patterns**, `IntervalsIcuHistoricalImportTask.describe` (source switch at line 114). The tree is a `SWITCH_EXPRESSION` of type `String` with four rule cases: binding pattern `HttpStatusCodeException status` (line 115), binding pattern `ResourceAccessException unreachable` (line 117), binding pattern `IllegalStateException unexpected` (line 119), and `DEFAULT_CASE_LABEL` (line 120). `javap -c -p` of `describe` is `invokedynamic typeSwitch` then a tableswitch. The calls, tree target against the invoke:

| line | tree target | bytecode |
|---|---|---|
| 115 | `String.formatted([Ljava/lang/Object;)Ljava/lang/String;` | `invokevirtual String.formatted` same descriptor |
| 116 | `RestClientResponseException.getStatusCode()Lorg/springframework/http/HttpStatusCode;` | `invokevirtual HttpStatusCodeException.getStatusCode` same descriptor. `HttpStatusCodeException` extends `RestClientResponseException` and does not declare `getStatusCode`. |
| 116 | `HttpStatusCode.value()I` | `invokeinterface HttpStatusCode.value()I` |
| 116 | `RestClientResponseException.getStatusText()Ljava/lang/String;` | `invokevirtual HttpStatusCodeException.getStatusText` same descriptor. Inherited the same way. |
| 117 | `String.formatted([Ljava/lang/Object;)Ljava/lang/String;` | `invokevirtual String.formatted` |
| 118 | `IntervalsIcuHistoricalImportTask.rootMessage(Ljava/lang/Throwable;)Ljava/lang/String;` | `invokevirtual rootMessage` same descriptor |
| 119 | `Throwable.getMessage()Ljava/lang/String;` | `invokevirtual IllegalStateException.getMessage` same descriptor. Declared on `Throwable`. |
| 120 | `Throwable.getMessage()Ljava/lang/String;` | `invokevirtual Exception.getMessage` same descriptor |
| 120 | `Object.getClass()Ljava/lang/Class;` | `invokevirtual Object.getClass` |
| 120 | `Class.getSimpleName()Ljava/lang/String;` | `invokevirtual Class.getSimpleName` |

**Interface default method**, `NotificationType.java`. `externalMessageKey` is `public default` and its body calls `messageKey()`. The tree target is `NotificationType.messageKey()Ljava/lang/String;`, typed `String`. Bytecode: `invokeinterface messageKey:()Ljava/lang/String;` inside `externalMessageKey`. `externalMessageArgs` (line 75) calls `messageArgs(Ljava/util/Map;)[Ljava/lang/Object;`, and the bytecode is `invokeinterface messageArgs` with that descriptor.

**Static nested builder**, the application's own, `JobSchedulingService.java:270` `public static class Builder` (binary name `JobSchedulingService$Metadata$Builder`). Line 270 is `Object.<init>()V`. Bytecode of the builder's constructor, line 270: `invokespecial Object.<init>:()V`. Line 291 is `new JobSchedulingService$Metadata(User, JobType, String)`. Bytecode of `build()`, line 291: `invokespecial Metadata.<init>:(User;JobType;String)V`.

**`case null, default`.** `ImmichIntegrationService.java:377`: a `SWITCH_EXPRESSION` of type `String` (line 372) whose last case has a `CONSTANT_CASE_LABEL` whose expression is a `NULL_LITERAL` of type `N`, and a `DEFAULT_CASE_LABEL`. `GeoJsonImporter.java:110`: the same pair of labels, on a switch statement (the switch node is not an expression; the null literal is typed `N`). **Measured** in the trees. These two switches were not disassembled.

**Not present in this pilot, so not exercised.** **Measured:** `flexible_constructors` empty (no `<init>` whose `this()` or `super()` is other than the first statement). `DECONSTRUCTION_PATTERN` 0, `ANY_PATTERN` 0. No `sealed` / `permits`, no `import module`, no `package-info`, no `module-info`. No class file matches the local-class binary pattern `Outer$1Name`. The indented `class` declarations in the sources are member classes, static or inner, not classes declared inside a method.

Kind census of the exported trees (**measured**): `RECORD` 2629, `MEMBER_REFERENCE` 414, `INSTANCE_OF` 54, `BINDING_PATTERN` 38, `SWITCH_EXPRESSION` 35, `YIELD` 4, string literals containing a newline 195.

## Compiler-generated methods

2635 methods the model marks compiler-generated. The categories sum to 2635 and leave nothing over (**measured**): record accessor 905, lambda 844, `<clinit>` 183, record `hashCode` 177, record `equals` 177, record `toString` 176, bridge 44, enum `values` 43, enum `valueOf` 43, enum `$values` 43. Zero record canonical constructors (javac attaches a tree to the canonical constructor, so it is not in this set), zero synthetic-other, zero other.

Twenty sampled. Each descriptor is in `javap`, and each has code. None is a method body written in the source.

| method | what it is |
|---|---|
| `AppConfig.lambda$redisCacheManagerBuilderCustomizer$0` | synthetic lambda, flags `0x100a`. Name is not a source method. |
| `AppConfig.lambda$redisCacheManagerBuilderCustomizer$1` | same. |
| `ClearCacheOnStartupListener.onApplicationEvent(ApplicationEvent)` | flags `0x1041` public, bridge, synthetic. The body invokes the specialized `onApplicationEvent(ApplicationReadyEvent)`. The source method is the specialized one. |
| `CustomOidcUserService.loadUser(OAuth2UserRequest)` | flags `0x1041`. The source method is `loadUser(OidcUserRequest)`. The bridge is the erased override. The name appears because the source method has the same simple name. |
| `MapStylesSettingsController$TileJsonUrlCheck.values()` | flags `(0x0009) ACC_PUBLIC, ACC_STATIC`, matching the model. Re-read from the method's own flags line. No `values` method in the source. |
| `UserSettingsDTO$PhotoMode.values()` | model flags `0x0009`. The checker's window also printed `ACC_PRIVATE`, which a method cannot combine with `ACC_PUBLIC`; that print mixed a neighbouring method. No `values` method in the source. |
| `TileJsonUrlCheck.valueOf(String)` and `PhotoMode.valueOf(String)` | model flags `0x0009`. `TileJsonUrlCheck.valueOf` re-read as `(0x0009) ACC_PUBLIC, ACC_STATIC`. Not source methods. |
| `TileJsonUrlCheck.$values()` and `PhotoMode.$values()` | model flags `0x100a`. `TileJsonUrlCheck.$values` re-read as `(0x100a) ACC_PRIVATE, ACC_STATIC, ACC_SYNTHETIC`. Not source methods. |
| `LoginAttemptService$Attempts.failures()` and `firstFailure()` | record accessors, flags `0x0001`. The names appear in the source as the components of `private record Attempts(int failures, Instant firstFailure)`, not as method bodies. `javap` shows `public int failures()`, `public Instant firstFailure()`, a private constructor, and `boolean expired(...)`, which is the one source method. |
| `Attempts.equals`, `hashCode`, `toString` | flags `0x0011` public final. The names are absent from the source. |
| `CoverageHierarchyController$SearchResult.equals` | flags `0x0011`. The word `equals` occurs in the outer source as `candidate.userId().equals(selectedUserId)` (line 90), which is a call, not a declaration of `SearchResult.equals`. |
| `SearchResult.hashCode` and `toString` | flags `0x0011`. Names absent from the source. |
| `ClearCacheOnStartupListener.<clinit>` and `SecurityConfig.<clinit>` | flags `0x0008`. Not source methods. |

## The 12 classes without source

All twelve are synthetic enum switch-map holders. `javap -p` shows access `0x1020` (`ACC_SUPER | ACC_SYNTHETIC`), one method `<clinit>()V`, and a `static final int[] $SwitchMap$…` field. The model gives each no tree and no diagnostic, because it skips an `ACC_SYNTHETIC` class that has no tree. Round 5 accepted that class of omission. **Measured:**

| class | field |
|---|---|
| `controller/MemoryBlockController$1` | `$SwitchMap$…BlockType` |
| `controller/settings/IntegrationsSettingsController$1` | `$SwitchMap$…ImmichAlbumResult$Status` |
| `repository/JobMetadataRepository$1` | `$SwitchMap$…JobState` |
| `service/MemoryBlockGenerationService$1` | `$SwitchMap$…SignificantPlace$PlaceType` |
| `service/MemoryService$1` | `$SwitchMap$…BlockType` |
| `service/TimelineService$1` | `$SwitchMap$…UnitSystem` |
| `service/geocoding/GeocodeService$1` | `$SwitchMap$…GeocoderType` |
| `service/notification/channel/AppriseNotificationChannel$1` | `$SwitchMap$…NotificationSeverity` |
| `service/notification/channel/NtfyNotificationChannel$1` | `$SwitchMap$…NotificationSeverity` |
| `service/security/DataAccessGuard$1` | `$SwitchMap$…MagicLinkAccessLevel` |
| `service/statistics/StatisticsReportBuilder$1` | `$SwitchMap$…StatisticsPeriod$Type` and `$SwitchMap$…HomeResolver$Source` |
| `service/statistics/StatisticsReportService$1` | `$SwitchMap$…StatisticsPeriod$Type` |

Binary names are `com/dedicatedcode/reitti/` plus the path above.

## Silent omissions

Nothing the scanner counts as an expression is missing from the trees, untyped, or a call without a target. The only per-file count difference is the 41 duplicated pattern-instanceof type nodes, named above. Constructs present in the sources and checked in the trees: records, lambdas, method references, pattern `instanceof`, switch patterns, switch expressions, `case null, default`, text blocks, `var`, generic methods, varargs, anonymous classes, static nested classes, inner classes, interface default methods, unnamed parameters. Each of those has a node, and the calls inside the ones that were disassembled have a resolved target. No diagnostic was required, and none was emitted.

`CASE`, `PATTERN_CASE_LABEL` and `DEFAULT_CASE_LABEL` nodes have no type mirror. They are not `ExpressionTree`s, so neither side counts them as expressions. The switch expression that contains them is typed. **Judgement:** not an untyped expression.

## Criteria

**1. The front end takes attributed trees from javac after annotation processing.** Still MET. **Judgement**, from an unchanged `internal/frontend` since round 5, which ran `frontend-apt-test` and judged this criterion MET. This round did not re-run that test. Reitti itself has no processors; the run still passes `-proc:full` and adds the MapStruct timestamp suppressions, and it exited 0 with empty diagnostics (**measured**).

**2. For PetClinic and for the pinned pilot, every expression in the app's own sources has a resolved type and every call a resolved target, with no type attribution written by hand.** MET.

Reitti, **measured**: the scanner found 160830 expressions, 0 untyped, 0 calls without a target, across all 494 files. The exported trees hold 160871 expression nodes, 0 untyped, 0 calls without a target, and the same invocation, constructor and reference counts on every file. The 41 extra nodes are duplicated pattern-instanceof types, all typed, named by file above. The 45 sampled calls and the hand-checked lambda, switch-pattern, default-method and builder calls each have a resolved target whose name and descriptor match `javap`. The plugin reads javac's symbols; nothing in this run writes a type by hand. The four `Array.<init>` references are resolved in the tree.

PetClinic, **judgement**: round 5 measured it on this same frontend and model, and those packages have not changed.

**3. A class-file reader produces the same model shape for code with no source.** Still MET. **Judgement.** The reader is unchanged apart from `326e037`, and that change does not enter the model, as argued above. Round 5 measured the shape agreement. This round's twelve sourceless classes are switch maps, which is the same shape round 5 described for a synthetic class with no tree.

**4. An unsupported construct is a counted diagnostic naming the file and line, never a silent omission.** Still MET. **Measured** on reitti: diagnostics empty, and the comparison found no expression the scanner has that the trees lack, and no expression or call left without a type or a target. The twelve switch maps have no tree and no diagnostic; they are compiler-generated classes, not source constructs, and round 5 accepted that. **Judgement** that this is the same limit, not a new omission.

## Whether T5 can be marked achieved

Yes, with these limits.

- The tool's own 156271 excludes 4600 name-only nodes (package qualifiers and annotation element names). They are written and typed. The independent count is 160830, plus 41 duplicated pattern-instanceof type nodes.
- A pattern `instanceof` exports its type tree as well as its pattern. `TreeScanner` visits only the pattern. The extra nodes are typed and contain no calls.
- `callKey` ignores the owner of an ordinary method, and the cross-check is one way. Two sampled invokes name the receiver's static type (`AuthenticationFailureBadCredentialsEvent.getAuthentication`, `MutablePropertySources.forEach`) where the model names the declaring class, with the same descriptor. The switch-pattern calls `getStatusCode`, `getStatusText` and `getMessage` are the same split.
- Four array constructor references (`TripJdbcService.java:284`, `SignificantPlaceJdbcService.java:340`, `RawLocationPointJdbcService.java:314`, `ProcessedVisitJdbcService.java:284`) are resolved in the tree and dropped from the cross-check.
- Twelve synthetic switch-map classes have no tree and no diagnostic.
- This pilot does not contain flexible constructor bodies, deconstruction patterns, sealed types, module imports, local classes, `package-info` or `module-info`. Those are not shown by this run.
- PetClinic, and criterion 1's processor test, were not re-run. They stand because `internal/frontend` and `internal/model` are byte-for-byte the blobs round 5 measured.
- `326e037` cannot affect the model. It can add an `OpLdc` ref that a later sweep would see.

Round 5's other travelling limits are unchanged, because the code they describe is unchanged: a `module-info` note can omit the line, `package-info` is always line 1, accessor expansion is one level, and a bad class-file header omits the line. Reitti has no `module-info` and no `package-info`, so this run does not add evidence on those two.
