# T7 census review, round 2

Reviewer: Grok 4.7. The makers were Claude Fable 5.2 (69e017f8, the defect fixes and the rerun) and Claude Sonnet 5.5 (1a0dee8f, the environment pairs). Round 1 is docs/reviews/T7-review.md, by GPT-6.2 Astra. The checks were written down before the run, in docs/reviews/T7-round2/pre-run.md, commit 125b2ad6.

Tree under review: the frozen worktree at 81b24b20 (J36 on 1a0dee8f). Builds and the regeneration ran there with `GOWORK=off`. Jars and checkouts were the cache at `/Volumes/Storage/worktrees/jago-census`, read only. JDK 25 was `/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`. Held-out names were not measured and `corpus/sealed/` was not opened.

Each paragraph is labelled measured, sourced, or judgement. Measured means this review computed it. Sourced means it is read from a file or a commit. Judgement is a conclusion.

## Acceptance

| # | Criterion (bullseye.yaml, T7) | Verdict |
|---|---|---|
| 1 | For each service: decision points as free, constrained or fixed; sites still open after static and pack discharge; framework extension interfaces; documented configuration keys consulted by definition-phase code. | PARTLY |
| 2 | For each operation taken from source declarations, including scheduled and message entry points: whether it closes, and if not the first unsupported dependency or effect by name. | PARTLY |
| 3 | Across the corpus: bean kinds and framework API references ranked by how many services use them, and how often two environments of one service need different code. | PARTLY |
| 4 | The report states plainly whether the distribution has a dense head. Few transferable write operations despite common bean kinds is recorded as a failure of the lane ladder as the headline strategy. | MET |
| 5 | The census is reproducible from the corpus file by one command. | PARTLY |

Criterion 1 stays PARTLY. Round 1 graded it PARTLY, and this round did not re-derive free, constrained and fixed, the open-site totals, the extension-interface lists, or which documented keys are consulted. The environment work below uses the candidate counts; it does not audit those four columns. (Judgement, resting on round 1 and on the scope of this round.)

Criterion 2 is PARTLY. The round-1 defects that were re-checked on the cited cases hold, and a rerun reproduces the operation count (3,544 operations, 1,904 writes). Two ruoyi operations name a method the class does not have, and two more count an overload Spring does not call. See Disagreements. (Measured.)

Criterion 3 is PARTLY. Bean-kind and framework-API rankings were not re-ranked. The environment half, which round 1 could not grade, is now in the report: 10 pairs measured, 4 not measured for the reasons the corpus paths force. On the four pairs read here, the application-bean differences the census names are the ones the annotations and property files decide, and the census misses 7 Spring Data repository beans on spring-petclinic-rest because they are not in the candidate universe. No context was booted. (Measured for the four pairs; judgement for the grade.)

Criterion 4 is MET. The verdict paragraph states that the distribution does not have a dense head (762 of 4,077 blockers for half of all uses) and that supporting every common blocker leaves 1 of 3,544 operations and 0 of 1,904 writes closing, and it records that as a failure of the lane ladder. An independent recomputation from the 13 service files agrees with every one of those integers (docs/reviews/T7-round2/criterion.json). The sentence does not claim an operation was converted, and the limits paragraph says the two readings are not an upper and a lower bound. A rerun of this tree still fails the same test (1 operation, 0 writes, head 761 of 4,072, not dense). (Measured.)

Criterion 5 is PARTLY. One command regenerates the census, and the integers that decide the ladder come back the same. The committed `docs/census/` is not what that command writes from this tree: `report.json`, `report.md`, `services/reitti.json` and `services/ruoyi.json` differ. The other 11 service files are byte-identical. (Measured.)

## Reproduction

The binary was built as `/Volumes/Storage/worktrees/jago-t7-r2/jago-census-r2` from the frozen tree. The run used real directories cloned from the cache (`-work /Volumes/Storage/worktrees/jago-t7-r2/work-real -o /Volumes/Storage/worktrees/jago-t7-r2/out-real -j 2`) and JDK 25. It exited 0.

A first attempt whose work directory was symlinks is discarded. `census.ProjectClasses` walks the checkout with `filepath.WalkDir`, which does not follow symlinks, so adoption was empty and the operation count collapsed. That run is not a finding about the committed census. The comparison below is the real-directory run. (Measured. The WalkDir behaviour is sourced from the empty adoption and from the second run.)

Byte comparison with the frozen `docs/census/`, recorded in docs/reviews/T7-round2/reproduction.json:

- Identical: the 11 service files other than reitti and ruoyi.
- Different: `report.json`, `report.md`, `services/reitti.json`, `services/ruoyi.json`.

The rerun's totals are 13 services, 3,544 operations, 1,904 writes, 4,072 distinct blockers, 364 common, 1 operation and 0 writes closing with the common set, own-call-tree 229 and 119, dense head false, half of uses at 761 blockers, half of operations and of writes at 2,862. The committed documents say 4,077 distinct blockers, head 762, half at 2,867. Closure method counts on the changed operations did not move. The rerun adds no blocker. (Measured.)

The blockers the committed census has and the rerun does not are five, and they are a subset relation (reitti's four are inside ruoyi's five):

- `framework-member` `FormLoginConfigurer.loginPage(Ljava/lang/String;)Lorg/springframework/security/config/annotation/web/configurers/FormLoginConfigurer;`
- `framework-member` `FormLoginConfigurer.successHandler(Lorg/springframework/security/web/authentication/AuthenticationSuccessHandler;)Lorg/springframework/security/config/annotation/web/configurers/AbstractAuthenticationFilterConfigurer;`
- `framework-member` `FormLoginConfigurer.permitAll()Lorg/springframework/security/config/annotation/web/configurers/AbstractAuthenticationFilterConfigurer;` (ruoyi only)
- `framework-type` `AbstractAuthenticationFilterConfigurer`
- `framework-type` `AuthenticationSuccessHandler`

284 of reitti's 295 operations and 355 of ruoyi's 370 operations lose one or more of these and nothing else. Operation counts, `app_classes`, `bean_candidates` and `modules` are unchanged on every service. (Measured.)

Mechanism. Commit 69e017f8 (2026-12-10 23:59:21 +1100) is the census whose blocker lists are still in `docs/census/`. Commit 5cad6671 (2026-12-11 00:10:19 +1100, "rt/security: model the form-login members with their erased descriptors") adds those members to `packs/models/spring-security.yaml`. `git log -S` names that commit as the one that introduced `loginPage(Ljava/lang/String;)...FormLoginConfigurer;`. It is an ancestor of the frozen head and not an ancestor of 69e017f8. At 69e017f8 the yaml does not contain that member; at the frozen head it does (the `loginPage`, `successHandler` and `permitAll` entries, and the two types, are in the file). Commit 1a0dee8f added the environment sections and did not regenerate blockers, so the documents kept the older open set beside a pack that now supports the members. A rerun of this tree resolves them. They are not common (two services; the common count stays 364), so the kill sentence is unaffected. (Sourced for the commits and the yaml; measured for the blocker delta.)

## Round-1 defects

The fixes hold on the cases round 1 cited.

- ShenYu. The sixteen POSTs inherited from `PagedController.search` and `searchAdaptor` are present in the committed shenyu operations, with the joined `@RestApi` paths. (Measured against the checkout and `services/shenyu.json`.)
- WVP. `UserController.login`, and the broadcast start and stop methods, carry `@GetMapping` then `@PostMapping`. `javap -v` of the extracted `UserController` class file shows `RuntimeVisibleAnnotations` index 0 is `GetMapping` value `["/login"]` and index 1 is `PostMapping` value `["/login"]`. The census keeps GET only. (Measured.)
- Nacos. `OidcLoginController` contributes `GET /login`, `GET /callback`, `GET /config`, and both verbs of one `@RequestMapping(value = "/logout", method = {GET, POST})`. All five are in the census. The OIDC plugin jar in the local Maven cache has no class outside `com/alibaba`, so there is no shaded class showing up as an application operation from that jar. (Measured.)
- Mall Portal. `CancelOrderReceiver` is a class-level `@RabbitListener(queues = "mall.order.cancel")` with `@RabbitHandler` on `handle`. The census names that queue and method. (Measured.)
- Ruoyi class-level listeners. `RabbitMQWebSocketMessageConsumer` and `RabbitMQSseMessageConsumer` are present. Their census names have an empty destination (`rabbit  cn/iocoder/...onMessage`, two spaces) because the queue lives in `@QueueBinding` and `operations.go` joins only `topics`, `queues` and `destination` (sourced, operations.go around the listener name). The operations are not missed. (Measured for the rows; sourced for the joiner.)
- WebSocket endpoints cited in round 1. eladmin `WebSocketServer.onMessage`, metersphere `ExportWebSocketHandler.onMessage` and the API socket, shenyu `WebsocketCollector.onMessage`, and wvp `TraceChannel.onMessage` are in the census. (Measured.)

Own sample, smaller than the pre-run list. Reitti's `PanoramaxPanelController` (`GET /panoramax/panel`) and `PanoramaxApiController` (`GET /api/v1/panoramax/nearby`) match the census rows. The pre-run's mechanical first/median/last controller sample, the whole of spring-petclinic's 17 names side by side, and a corpus-wide `messageCallbacks` inventory were not done. (Measured for the two reitti paths; the rest is what was not checked.)

Two ruoyi inventions, and two inflated counts, are in Disagreements. They are the same mechanism as a fix that went one superclass too far.

`declaredAndInherited` walks every superclass present in the loaded application, framework jars included (operations.go, the loop over `e.Class.Super`). The comment above it says application superclasses. A concrete `handleMessage` on `WebSocketHandler` or `TextWebSocketHandler` is therefore attributed to the application subclass. The message-callback table then matches the method by name only (`m.Name == method`), so every non-abstract overload of that name becomes an operation (operations.go, the `messageCallbacks` loop). (Sourced.)

The whole committed corpus has exactly two operations whose first blocker is `missing-code`. Both are the invented `handleMessage` rows below. A framework method that does exist on an adopted copy would not show up this way, and that case was not swept. (Measured for the two; the limit is stated.)

Primitive labels. The round-1 form `javax/naming/Referenceable.resetStat` does not occur (`old_referenceable_resetStat_label_present` is false in docs/reviews/T7-round2/primitives.json). `javap` of `com.alibaba.druid.pool.DruidDataSource`, taken from eladmin's nested `druid-1.2.19.jar`, shows `public void resetStat()` and `implements javax.naming.Referenceable`. `getCommitCount` is on `DruidAbstractDataSource`. The subtype note names a real interface. (Measured.)

The checker that produced primitives.json is not a clean bill and not a defect list. It reports 1,261 members checked, 1,086 present on the named class or a walked super, 175 absent, 38 subtype notes it could not confirm. The absences are the checker's: it does not strip the suffixes ` (method reference)`, ` (inside a dynamic constant)` and ` (method handle constant)` before reading the member, and it does not load a library superclass that was not itself a label owner, so `javap` says `class not found: DruidAbstractDataSource` for the Druid group. The 20 rows it calls "member absent" are those suffixed JDK labels, including `Object` methods on interfaces. They are not the round-1 defect. (Measured as the checker's output; judgement that it is not a product finding.)

`jvm-primitive native method` is an intentional category: a native method is recorded as the primitive `native method` with no member in the label (sweep.go, the `AccNative` loop). The committed blocker string therefore cannot be checked back to a method. There are 2,247 uses. (Sourced for the category; measured for the count.)

## Disagreements, by service and name

Operation identity. The reviewer's count against the committed census.

| Service | Name | Reviewer | Census |
|---|---|---|---|
| ruoyi | `message cn/iocoder/yudao/framework/websocket/core/handler/JsonWebSocketMessageHandler.handleMessage` | Not an operation. The class extends `TextWebSocketHandler` and overrides `handleTextMessage` only. `javap` of the class shows no `handleMessage`. | Present. First blocker `missing-code` of `handleMessage(Lorg/springframework/web/socket/WebSocketSession;Lorg/springframework/web/socket/WebSocketMessage;)V`. Closure 37,962 methods. |
| ruoyi | `message cn/iocoder/yudao/framework/websocket/core/session/WebSocketSessionHandlerDecorator.handleMessage` | Not an operation. The class overrides `afterConnectionEstablished` and `afterConnectionClosed`, not `handleMessage`. | Present. Same `missing-code` shape. Closure 37,962. |
| ruoyi | `message cn/iocoder/yudao/framework/websocket/core/sender/redis/RedisWebSocketMessageConsumer.onMessage` | 1. Spring calls `MessageListener.onMessage(Message, byte[])`. The typed `onMessage(T)` on the abstract superclass is the template the listener calls, not a second entry point. | 2 rows with this display name. |
| ruoyi | `message cn/iocoder/yudao/framework/sse/core/sender/redis/RedisSseMessageConsumer.onMessage` | 1, for the same reason. | 2 rows with this display name. |

If those four extra rows are removed, ruoyi's operation count is 366 against the census's 370. Both redis display names are real; the second row of each is the extra one. (Measured.)

Not counted as disagreements:

- Ruoyi HTTP names that collide (`GET /system/tenant/get-by-website`, the file upload and presign routes, `GET /system/area/tree`) are two controllers each, admin and app. Dedupe is by class and method. (Measured.)
- The blank rabbit destination is a naming gap, not a missed or invented operation. (Measured.)

Blockers, committed census against a rerun of this same tree. These are not operation disagreements. The reviewer's rerun drops them because the pack now models them; the committed census still lists them.

| Service | Blocker | Rerun of this tree | Committed census |
|---|---|---|---|
| reitti, ruoyi | `FormLoginConfigurer.loginPage(String)` | absent | present |
| reitti, ruoyi | `FormLoginConfigurer.successHandler(AuthenticationSuccessHandler)` | absent | present |
| ruoyi | `FormLoginConfigurer.permitAll()` | absent | present |
| reitti, ruoyi | type `AbstractAuthenticationFilterConfigurer` | absent | present |
| reitti, ruoyi | type `AuthenticationSuccessHandler` | absent | present |

No other blocker string differs. (Measured.)

Environment beans the census's difference list does not contain. Detail is in the next section. The seven are `SpringDataUserRepository`, `SpringDataPetRepository`, `SpringDataOwnerRepository`, `SpringDataSpecialtyRepository`, `SpringDataVetRepository`, `SpringDataVisitRepository`, `SpringDataPetTypeRepository`, each `@Profile("spring-data-jpa")` and a Spring Data `Repository`. Reviewer: registered on the h2 / spring-data-jpa side only. Census, pair `postgres-jdbc` / `h2-spring-data-jpa`: 0 application differences. (Measured from the sources; the census cell is sourced from report.md.)

## The kill criterion

Recomputed from the 13 committed `docs/census/services/*.json` files only, by docs/reviews/T7-round2/recompute.py, before opening `report.json` for the comparison. J15: a blocker is common when at least `max(2, ceil(n/3))` services use it. For 13 that is 5, and the code's `(n+2)/3` is also 5. An operation closes when every blocker it lists is in that set. (Sourced for the rule; measured for the arithmetic.)

| Quantity | Recomputation | report.json |
|---|---|---|
| Services | 13 | 13 |
| Operations | 3,544 | 3,544 |
| Writes | 1,904 | 1,904 |
| Distinct blockers | 4,077 | 4,077 |
| Common blockers | 364 | 364 |
| Operations closing with the common set | 1 | 1 |
| Writes closing | 0 | 0 |
| The one closer | `spring-petclinic-rest: * /` | (same set) |
| Own-call-tree operations / writes | 229 / 119 | 229 / 119 |
| Today (no added support) | 0 / 0 | 0 / 0 |
| Head size, dense | 762, false | 762, false |
| Half of operations, half of writes | 2,867 and 2,867 | 2,867 and 2,867 |
| Ladder fails | true | true |

The common set is exactly the prevalence-order prefix. `head_tie_straddles` is true (the equal-use run covers positions 467 through 904) and the head size stays 762. Write flags on the committed operations match the J15 verb rule: no mismatch. No held-out service file is in the directory. (Measured.)

The verdict paragraph in docs/census/report.md states those committed integers, says the distribution does not have a dense head, and records the ladder failure as the preregistered counterfactual. It does not say an operation was converted. The limits paragraph says the closure is over-wide and that the two readings are not bounds. That is no more than the data supports. (Sourced for the sentences; judgement for the fit.)

It does not match a fresh run of this tree, which would print 4,072 distinct blockers, head 761, and half at 2,862. The ladder integers (1 and 0, common 364, own 229 and 119, not dense) would be unchanged. (Measured.)

The environment sentence in the same paragraph reports 10 pairs, 1 pair with an application bean that differs, median share 0.0%, range 0.0% to 99.3%, 4 pairs not measured, undecided counted separately. Those are the pair table's figures (eladmin is 143 of 144, which is 99.3%). It does not call the share a floor. The environments section does, and it says definition-phase registrars are outside the candidate set. (Sourced.)

## Environment pairs

No Spring context was booted. Docker was up. The pre-run allowed a configuration that does not refresh inside its time box to stand on the static reading; these were not started, so there is no live bean list to compare. The evidence is the configuration files, the annotations, and `EvaluateOpen` against `Evaluate` on the jars. (Measured as an absence.)

`EvaluateOpen` agrees with `Evaluate` on the decided prefix of six real configurations. The program is docs/reviews/T7-round2/evalopen/main.go. It cannot be `go run` from that directory: `internal/` is not importable from another module. It was copied into the frozen module and run as `GOWORK=off go run ./docs/reviews/T7-round2-evalopen`. Exit 0. `Evaluate` stops at the first guard it cannot answer and does not record that candidate; the candidate it stops on is `Undecided` in `EvaluateOpen` in every run, and every earlier candidate matches. Mismatches: 0. It always stops on `messageSource` / `MessageSourceAutoConfiguration` because `ResourceBundleCondition` has no implementation. The tail after that first undecided was not compared, because `Evaluate` has no answer there. (Measured.)

| Configuration | Candidates | Absent | Registered | Undecided | Evaluate traces | Mismatches |
|---|---|---|---|---|---|---|
| spring-petclinic default | 530 | 124 | 203 | 203 | 15 | 0 |
| spring-petclinic postgres | 530 | 124 | 203 | 203 | 15 | 0 |
| spring-petclinic-rest, files' own profiles (h2, spring-data-jpa) | 670 | 151 | 293 | 226 | 46 | 0 |
| spring-petclinic-rest postgres | 670 | 155 | 289 | 226 | 46 | 0 |
| eladmin, files' own profile (dev) | 475 | 120 | 292 | 63 | 83 | 0 |
| eladmin prod | 475 | 122 | 290 | 63 | 83 | 0 |

The program loads the jar and does not call `AdoptClasses`. spring-petclinic (530) and spring-petclinic-rest (670) match the census candidate totals, and those two services adopt no module jars, so the universes are the census universes. eladmin's census total is 556 and its `modules` are `eladmin-common-2.9.jar`, `eladmin-generator-2.9.jar`, `eladmin-logging-2.9.jar`, `eladmin-tools-2.9.jar`. The jar-only run sees 475. That 81-candidate gap was not re-run with adoption, so eladmin's same and undecided totals are not claimed to match. Inside the 475, registered moves by 2 (292 against 290), which is the same width as the census's two Druid-ad beans. petclinic-rest's registered moves by 4 (293 against 289), the same width as the census's four H2-console beans. petclinic default and postgres are identical, which agrees with the census's 0 differences. (Measured.)

eladmin dev / prod. (Sourced from the yml and `RemoveDruidAdConfig`; measured against the census cell.) `application.yml` sets `spring.profiles.active=dev`. `application-dev.yml` sets `spring.datasource.druid.stat-view-servlet.enabled` true. `application-prod.yml` sets it `${DRUID_STAT_VIEW_ENABLED:false}`. `RemoveDruidAdConfig` is `@Configuration` with `@ConditionalOnProperty` havingValue true, and it declares the filter-registration `@Bean`. No `@Profile` in the eladmin Java. The census difference list is exactly those two beans, registered under dev, decided by that key, reached by 143 of 144 operations. The static reading agrees. Calling this pair's application difference a floor does not hide a further application bean this reading can see.

spring-petclinic default / postgres. No `@Profile` and no `@Conditional` on the application sources. Both sides use the same DataSource auto-configuration with a different URL. The census reports 0 application differences and 203 undecided library candidates, which include the embedded-database and pooled-datasource conditions. An application undercount of 0 follows from the annotations. A boot could still turn an undecided library condition into a difference; that was not measured. (Sourced for the annotations and the census cell; judgement for what a boot might show.)

spring-petclinic-rest postgres-jdbc / h2-spring-data-jpa. The census reports 0 application differences and 4 library differences, the H2 console beans, cause `spring.h2.console.enabled`, registered only on the h2 side. `application-h2.properties` sets that flag true; the postgres file does not. That cell agrees. (Sourced.)

The floor undercounts inside the environments the census built, by 7. The seven `SpringData*Repository` interfaces above exist only when `spring-data-jpa` is active, and Spring Data's registrar creates them. The report says registrars are outside the candidate set. The other `@Profile("spring-data-jpa")` types in that package are fragments and override interfaces, not separate scanned beans. Seven `@Repository` `@Profile("jdbc")` implementations are off on both census sides: the census profile for `postgres-jdbc` is `postgres` alone, because `application-postgres.properties` does not activate `jdbc` and the census does not read the boot command. Seven `@Profile("jpa")` implementations are off on both sides for the same reason. `petclinic.security.enable` is false in `application.properties` and neither profile file overrides it, so the security swap the boot command asks for (`enable=true`, profiles `postgres,jdbc`) is not a difference between the two environments the census built. That gap is the one J36 already states. It is not counted here as a difference inside those environments. (Sourced for the annotations and the profile rule; judgement for the count of 7.)

reitti default / docker. The census reports 0 differences and 4 undecided application beans. Those four are the `@ConditionalOnPropertyNotEmpty` sites: `RedisSocketConnectionConfiguration` (key `reitti.redis.socket-path`), `PanoramaxPanelController`, `PanoramaxService`, `PanoramaxApiController` (key the panoramax base URL). The socket path is empty on both sides, so a real evaluation would be absent on both. The panoramax URL is non-empty on both sides, so those three would be registered on both. The condition class has no Go implementation, which is why they stay undecided. They are four hidden "same"s, not hidden differences. The floor does not undercount a difference on this pair. The three panoramax operations are in the census. (Sourced for the conditions and the property files; measured for the operation rows.)

Calling the result a floor is right. Undecided is never counted as different, and registrar-created beans are absent from the universe. Where this review could decide application beans, the undercount of differences is 7 on spring-petclinic-rest and 0 on eladmin, spring-petclinic and reitti. The library undecided set (203 on petclinic, 226 on petclinic-rest, 238 on reitti, 58 on eladmin) was not re-derived, so the library floor is unquantified beyond the H2 console and the Druid stat-view key, which match. (Judgement on the word; measured for the 7 and the 0s.)

The four pairs not measured, and the corpus entries. Each reason in the report matches the rule and the path.

- kkfileview server / host-jdk. The corpus lists `server/src/main/config/application.properties`, which is on disk and is not under `src/main/resources`. host-jdk lists no file. The pair cannot be measured. The jar also contains `BOOT-INF/classes/application.properties`; the census refuses the corpus path, which is what its rule says, and the other side still has no file. (Measured for the checkout path; the packaged copy was seen in the jar listing.)
- litemall schema / druid. `litemall-db/sql/litemall_schema.sql` (and the table and data files the corpus also lists) is on disk and is not under `src/main/resources`. druid lists no file. (Measured.)
- nacos mysql / example-properties. mysql lists no file. example-properties lists `conf/application.properties`, noted as a path inside the unpacked distribution. The file on disk is `distribution/conf/application.properties`, not under `src/main/resources`. (Measured.)
- ruoyi local / schema. local lists no file. schema lists `sql/mysql/ruoyi-vue-pro.sql`, which is on disk and is not under `src/main/resources`. (Measured.)

## The added lines only

Commit 1a0dee8f (parent b5a74764, not 69e017f8) changes `docs/census` by 1,895 insertions and 0 deletions across 12 files. The commit as a whole also deletes 14 lines, all in Go (`cmd/jago/census.go` 2, `internal/census/aggregate.go` 4, `internal/census/corpus.go` 6, `internal/census/service.go` 2), not in the figures. (Measured, `git show --numstat`.)

After dropping the `environments` key, all 13 service JSON files are equal between 69e017f8 and 1a0dee8f. Every top-level key of `report.json` other than `verdict` is equal. Inside `verdict`, every pre-existing field is equal. The only new field is `environments_statement`. metersphere, shenyu and wvp are absent from that docs/census diff; they have fewer than two reference configurations. (Measured.)

J36's "1,895 lines added, none removed" is true of `docs/census` and not true of the commit as a whole. The deletions are not edits of an earlier figure. (Judgement on the sentence; measured for the counts.)

## What was not checked

- No Spring context was booted, so there is no live bean-name list for any pair. The 7 repository beans are counted from annotations, not from a refreshed context.
- eladmin's `EvaluateOpen` run used the jar without `AdoptClasses` (475 candidates against the census 556) and was not repeated with adoption.
- `Evaluate` was compared only up to its first undecided candidate. The tail was not compared.
- Library candidates were not re-derived, except the H2 console flag and the Druid stat-view flag.
- Decision points (free, constrained, fixed), open-site discharge, extension interfaces, documented-key consultation, and the bean-kind and framework-API rankings were not re-audited. Round 1's grade on criterion 1 stands.
- The pre-run's per-service sample (first, median and last controller, first listener, first endpoint, first double mapping, first inherited default) was not carried out. spring-petclinic's 17 operations were not listed name by name. `LogChannel.onMessage` on wvp was not read. A corpus-wide search for other inherited framework callbacks, beyond the two `missing-code` rows, was not done.
- The closure graph was not rebuilt. Round 1 already found it over-wide, and the report says so.
- The primitive checker was not corrected and re-run. Its 175 "absent" rows are not findings.
- Held-out services were not measured. `corpus/sealed/` was not opened.
- mall-admin and mall-portal dev/prod were not re-derived beyond the pair table. The three petclinic pairs other than default/postgres, and the two petclinic-rest pairs other than postgres-jdbc/h2, were not read file by file. Their candidate totals in the `EvaluateOpen` runs match the table where those runs exist (petclinic 530, petclinic-rest 670).
- SQL and conf files for the not-measured pairs were not confirmed absent from the jar classpath root, except the kkfileview packaged `application.properties` noted above.
