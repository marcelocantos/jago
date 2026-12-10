# Independent review of the third-freeze census

**Keep 🎯T7 open. The frozen census fails its preregistered test.** With its 366 common blocker labels supported, the tool closes one redirect and **0 of 1,863 proxy writes**. Its own-call-tree variant closes 119 writes (6.39%). Both figures are reproducible measurements of the tool. The evidence does not establish that fewer than a tenth of actual writes can migrate, or that a strategy built around complete framework packs fails. In particular, 667 of the 3,887 distinct labels attribute a method name to a JVM class or interface that has no such member.

I reviewed Claude Fable 5.2's output at `fb351c1c` as GPT-6.2 Astra, high effort. I used the third-freeze corpus, the prescribed tool revision `ae036377`, and the prebuilt non-held-out artifacts. J15 was committed in `c0202515` before the corpus run. J15 itself records that PetClinic had already been measured. All closure yields below are static counterfactuals. The JVM checks concern declarations, method existence and filter registrations. There were no converted Go operations under test.

## Acceptance

| 🎯T7 criterion | Verdict | Evidence |
|---|---|---|
| 1. Decision states, remaining sites, extensions and documented definition-phase keys per service | **PARTLY MET** | All 13 records contain the specified inventories and counts. The three states classify *guarded candidate types* by presence in a pack. They do not establish which configuration values convert. Open-site counts include falsely attributed primitives. For custom conditions the tool records an opaque class without tracing its property reads. Reitti's `OnPropertyNotEmptyCondition.matches` reads the key named by an annotation. Its uses include `reitti.redis.socket-path` and `reitti.panoramax.base-url`. Neither appears in its consulted-key inventory. |
| 2. Every declared operation, closure and first unsupported dependency | **PARTLY MET** | All 3,499 reported rows identify a result and first blocker. The independent JVM inventory found 21 missing HTTP mappings and three surplus mappings. A class-level Rabbit listener that cancels orders is missing. Some blocker names describe nonexistent methods. |
| 3. Cross-service ranks and how often environments require different code | **PARTLY MET** | Stereotype, injected-type, extension and API ranks are present. The runner does not compare reference configurations or report an environment-pair numerator or denominator. PetClinic REST's JDBC and JPA repository implementations are a concrete pair this omission matters for. |
| 4. State the density and apply the prespecified write test | **MET** | 733 of 3,887 labels account for half of 2,239,393 operation–blocker occurrences. That exceeds the 10% dense-head cutoff. The independently calculated J15 result is zero writes. |
| 5. Reproduce from the corpus by one command | **MET for the frozen built inputs** | The foreground census command rebuilt from the prescribed source reproduced the published output. The checkout revisions and jar hashes are recorded. Cold dependency fetches and the reproducibility of the upstream builds are outside this evidence. |

## Reproduction and split

I built the frozen tool with `GOWORK=off`, used the supplied work directory and ran the corpus command in the foreground with `-j 3`. I compared file sets and bytes against Git objects, including both reports and all 13 service JSON files. Both runs exited successfully. All 15 files matched the committed bytes on both runs. There were no differences. Both runs used the same binary, input pins and selected jars. [Commands](T7/README.md) · [Input artifacts](T7/modules.json) · [Per-file comparison](T7/reproduction.tsv)

The five held-out names occur in the explicit exclusion lists in both reports. The literal name grep therefore has two hits. No service measurement file or measured payload matched those names. I did not open the held-out directories or the sealed corpus. History shows **four** previously exposed families. PiggyMetrics and XXL-JOB were added in `885adf5f`, Jeecg and Novel in `184a346a`. All four were removed in `f6dd3ded`. Jeecg and Novel were added again in `9be36a75` and removed again in `c5545121`. J33 discloses only the latter two. Later evaluation can describe all five as excluded from this freeze, but only alf.io lacks prior census output in the service-file history inspected here. That history cannot certify who has seen which service.

## Operation denominator

I matched nested jars byte for byte against the checkout's module build artifacts and checked each against a Maven aggregator declaration. I disassembled the main classes and those artifacts with `javap -v -p`. An independent reader expanded mappings, inherited and interface methods, and application-defined composed annotations. I then called the **service's packaged Spring MVC implementation** on the concrete controller classes using `MethodIntrospector` and `RequestMappingHandlerMapping`. This checks what the framework derives from a declaration. A profile, servlet prefix, component scan or deployment can still determine whether and where the handler is active. [Module checks](T7/reactor.tsv) · [Exact JVM mapping differences](T7/spring-mvc.tsv)

| Service | JVM HTTP handler methods | JVM verb/path mappings | Census HTTP mappings | Census scheduled or message rows |
|---|---:|---:|---:|---:|
| eladmin | 143 | 143 | 143 | 0 |
| kkfileview | 15 | 15 | 15 | 1 |
| litemall | 219 | 219 | 219 | 4 |
| mall-admin | 160 | 160 | 160 | 0 |
| mall-portal | 65 | 65 | 65 | 1 |
| metersphere | 1,052 | 1,052 | 1,052 | 7 |
| nacos | 427 | 436 | 431 | 17 |
| reitti | 284 | 284 | 284 | 11 |
| ruoyi | 339 | 355 | 355 | 4 |
| shenyu | 223 | 224 | 208 | 0 |
| spring-petclinic | 17 | 17 | 17 | 0 |
| spring-petclinic-rest | 37 | 37 | 37 | 0 |
| wvp-gb28181-pro | 421 | 421 | 424 | 44 |
| **Total** | **3,402** | **3,428** | **3,410** | **89** |

All 112 adopted module instances have an exact built artifact in the reactor. Nacos also ships an empty aggregator jar and its OIDC plugin. The plugin contains 25 classes compiled by the module alongside shaded dependencies (1,903 classes total). Adding those 25 to the census's 4,539 gives 4,564 project classes on this evidence. J24's all-classes rule drops the entire jar. Its conditional auto-configuration explicitly registers `OidcLoginController`. Spring resolves five mappings, including GET and POST logout. Counting every shaded class as application source would also be wrong.

Shenyu's `PagedController.search` and `searchAdaptor` supply inherited default POST handlers to eight controllers, including `AppAuthController` and `AiProxyApiKeyController`. All 16 resolve in Spring and are absent from the census. In WVP, the login, broadcast-start and broadcast-stop methods each carry both GET and POST annotations. The actual Spring resolver logs the conflict and chooses GET each time. Counting the second annotation adds three nonexistent POST routes. PetClinic REST's generated API interfaces and Shenyu's composed `@RestApi` mappings provide positive controls.

All **195 sampled rows** (15 per service, seeded by service name) matched the exact class, method and JVM descriptor from the frozen tool. All 186 HTTP samples also matched the verb and path in Spring. The remaining nine matched scheduled or listener declarations in bytecode. This sample tests precision. The full declaration comparison exposed the omissions. [Checked cases](T7/verified-paths.tsv)

Those path matches are relative to the declarations. I separately instantiated Ruoyi's own `YudaoWebAutoConfiguration.webMvcRegistrations(new WebProperties())` on the JVM and applied the resulting prefix predicates. Of 355 mappings, **328** acquire `/admin-api`, **6** acquire `/app-api`, and 21 keep their reported path. All **15 of its sampled HTTP paths** change. For example, the configured DELETE path is `/admin-api/system/user/delete`. Five verb/path labels occur twice in its declaration inventory, including GET /system/area/tree. PetClinic REST separately sets the servlet context to `/petclinic/`. The census identifies source declarations but cannot be used directly as a list of URLs to exercise against a deployment. [Configured sample paths](T7/ruoyi-configured-paths.tsv)

The registered callback surface extends beyond the 89 reported rows. Mall Portal's class-level `@RabbitListener(queues="mall.order.cancel")` dispatches to `CancelOrderReceiver.handle`, which calls `cancelOrder`. Ruoyi has two analogous `@RabbitHandler` declarations. Six `@ServerEndpoint` classes each declare an inbound WebSocket message callback, including Eladmin's `WebSocketServer`, MeterSphere's `ExportWebSocketHandler` and WVP's `TraceChannel`. Across the corpus a separate interface scan found 11 Redis message listener methods, two RocketMQ listener methods and one text WebSocket handler. WVP’s Redis callbacks include `RedisCloseStreamMsgListener.onMessage`. The scan found 86 event-listener declarations, including Reitti authentication events and a startup callback. Adding all 86 as external writes would mix distinct kinds of work. The project-method scan found no `@MessageMapping`, `@SubscribeMapping` or explicit Spring `RouterFunctions` builder call. Indirect registration remains outside that negative check. [Named callback candidates](T7/route-differences.json) · [Interface callbacks](T7/callback-contracts.tsv)

## Does the operation write?

I read 40 handlers, 20 on each side of the proxy, sampling every service on both sides and allocating extra slots to larger strata. A semantic write means that a successful business path changes shared state or issues a state-changing external command. Response bytes, local DTO mutations and ordinary access logging are excluded. [Handler readings and weights](T7/write-sample.tsv)

- **Four of 20 proxy positives were reads.** All four were MeterSphere POSTs, for report-case paging, API case references, case attachment download and bug attachment preview.
- **Three of 20 proxy negatives were writes.** Mall Portal's GET auth-code handler caches the generated value. MeterSphere's GET schedule switch calls `editSchedule`. WVP's GET PTZ handler sends a control command. WVP's similarly suggestive stream `touch` handler returns null.
- Weighting each observation by its service/verb-stratum population gives roughly **369 false positives** of 1,863 and **236 false negatives** of 1,636, or about **1,730 semantic writes**. These are coarse estimates. Several service strata have just one observation. Reclassifying verbs alone cannot rescue the full test on the measured operations. Its sole candidate is PetClinic REST's Swagger redirect, and the sample alone establishes more than ten genuine writes. Applying the sampled corrections to J25 gives roughly 154/1,730 (8.9%). With this sample the semantic-write J25 result cannot be resolved to one side of 10% with confidence.

## Are the blockers real?

I selected the smallest and largest reported closure in each service, breaking ties by operation name then index, plus the median in the four services with the most operations. The 30 lists contain **15,071 operation–blocker occurrences**. I retrieved their proposed sites from the frozen tool and checked each in JDK disassembly. Across the 30, **11,939** had the named symbol in the cited class/member scope, **2,789** attributed a nonexistent member to a JVM owner and **343** remained unresolved by the site check. Presence in a method does not establish execution on a particular request. Inheritance, method handles and annotations can also account for a missing literal at a cited site. No sampled framework label had a direct or declared-super pack entry that covered it. [Per-operation evidence](T7/site-summary.tsv) · [Site-check method](T7/check_sites.py)

**The largest naming error has a specific mechanism.** For a denied supertype or package, `sweep.primitiveFor` combines the supertype's name with the subtype member being invoked. At bytecode offset 95 in Druid's `DruidDataSource.restart(Properties)`, the JVM instruction calls the data source's own `resetStat()V`. The census calls it `javax/naming/Referenceable.resetStat`. The JDK interface declares `getReference`. Looking up each claimed member name, allowing inherited and Object methods and requiring absence on both JDK 21 and 27, found **667 of 1,085 primitive labels** with that defect, including 218 attributed to `Referenceable` and 96 to the marker interface `java.rmi.Remote`. They represent 295,248 occurrences corpus-wide. This test establishes a false dependency *name*. An affected call can still lead to real dynamic work. Granting all 667 for free leaves J15 at **1/0** operations/writes and J25 at **231/119**. The concentration result also survives (605 of 3,220 remaining labels cover half the uses). [Names](T7/absent-primitive-names.txt) · [Recomputation](T7/primitive-stress.txt)

**The closure also admits inapplicable code.** Both kkFileView's root view and its online preview inherit `TrustHostFilter.doFilter` in the published graph. The actual registration maps that filter to four paths, none of which is the root. Reitti charges a scheduled janitor for Flyway migration customization and Quartz scheduler construction. PetClinic REST charges `GET /api/v2/pets` for `EntityManager` and `Query` from a repository selected by the JPA profile, even in the sense in which J25 calls this the handler's “own” tree. The reference JDBC profile takes a different implementation. The union can be relevant to a binary that promises both environments. It is an overestimate for a JDBC request.

I computed a second graph for every sample from the independent disassembly. It follows explicit application method calls and a unique concrete project implementation of an abstract target. It counts the framework seam in method descriptors, annotations and bytecode references using the catalogue and declared models. It stops at ambiguous dispatch, library bodies and framework injection. It omits implicit callbacks, lambda targets and general filter/advice registration. Dynamic calls use the direct symbol without argument discharge. These choices make it a sensitivity test. A zero on this slice carries no claim of convertibility. The independent scan found 108 distinct-per-operation references across the 30 rows, 106 also present in the published lists. The remaining two occur in descriptors of referenced methods, in Litemall (`RequestAttributes`) and Shenyu (`ParseOptions`). Whether those types need an implementation depends on the value use. [All 30 comparisons](T7/strict.tsv)

| Operation | Full | J25 own | Independent explicit slice |
|---|---:|---:|---:|
| Eladmin GET / | 398 | 2 | 2 |
| kkFileView GET /onlinePreview | 359 | 351 | 6 |
| Litemall POST /admin/order/refund | 186 | 141 | 9 |
| Mall Admin GET /returnApply/list | 524 | 402 | 0 |
| MeterSphere POST /test-plan/api/scenario/batch/run | 1,322 | 1,254 | 7 |
| Nacos POST /v3/admin/ai/agentspecs/draft | 424 | 378 | 10 |
| Reitti scheduled DatabaseJanitorService.runJanitor | 44 | 1 | 1 |
| Ruoyi DELETE /infra/job/delete-list | 1,859 | 601 | 0 |
| Shenyu DELETE /alert/receiver/batch | 936 | 11 | 1 |
| PetClinic REST GET /api/v2/pets | 7 | 7 | 4 |

For a check that retains real request overhead, I ran kkFileView's six filter registration factories on the JVM, read their URL patterns, included its global `SecurityFilterProxy`, and added only matching application filter methods to each HTTP graph. Across all 15 routes, this yields 7–16 references, with 2–7 still uncommon. The root goes from 31 full / 0 own to **9** with matched filters. Online preview goes from 359 / 351 to **13**. This retains the matched application filter roots. It shows how the choice of a handler graph can dominate the filter adjustment. For the full corpus, 1,310,615 of 2,239,393 occurrences (58.5%) arise only in the cross-cutting phase. [Every filter comparison](T7/route-filters.tsv)

## The kill criterion and its sensitivity

For each distinct `(kind, name)` I counted the services having at least one operation with that label. J15 requires at least `max(2, ceil(13/3)) = 5` services. For J25 I used the **same common set** and tested inclusion of the operation's own blockers. I recomputed from the 13 service files, without the aggregate report as input. Empty support closes no full operation. There are **366 common labels**. [All common names](T7/common.txt) · [Stress calculations](T7/stress.txt)

| Minimum services using a blocker | Supported labels | Full ops | Full writes / 1,863 | Own ops | Own writes / 1,863 |
|---:|---:|---:|---:|---:|---:|
| 2 | 1,765 | 1 | 0 | 908 | 395 (21.2%) |
| 3 | 1,134 | 1 | 0 | 580 | 254 (13.6%) |
| 4 | 821 | 1 | 0 | 367 | 196 (10.5%) |
| **5 (J15)** | **366** | **1** | **0** | **229** | **119 (6.4%)** |
| 6 | 265 | 1 | 0 | 226 | 117 (6.3%) |

**Removing the three largest services** by operation count (MeterSphere, WVP and Nacos) leaves 1,524 operations and 778 proxy writes. Recomputing commonness on ten services gives a threshold of four, with 603 common labels. Full closure is **1/0** operations/writes. Own closure is **282/152**, or **19.5% of writes**. The 13 services also represent only 11 project families. If prevalence is computed across those families (four of eleven) while retaining the operation denominator, the full result is **1/0** and the own result **367/196**. Mall Admin alone contributes 91 of the original 119 own-only write closures. [Subset and project-family calculations](T7/extra-stress.txt) · [Subset threshold table](T7/stress.txt)

**The one full closure is PetClinic REST's wildcard root redirect.** Its only blocker is `HttpServletResponse`. I also reran the analyzer with only a type entry for that formerly unmodelled interface. The next blocker was the previously invisible member `HttpServletResponse.sendRedirect(String)` at bytecode offset 10. Crediting a type token on the published curve silently credits the calls hidden behind it. This makes the single static closure an optimistic support assumption. [Type-only probe](T7/type-only.json)

The closest remaining route there, GET /api/pettypes/{petTypeId}, lacks `EntityManager`. No other service has a full closure with common support. The nearest remaining operations in kkFileView, PetClinic and Nacos lack 10, 12 and 13 labels respectively. At the other extreme, MeterSphere's nearest lacks 580, Shenyu's 666 and Ruoyi's 709. The per-service table gives the nearest operation, example missing names and full/own counts for every service. [Per-service results](T7/nearest.tsv)

**Existing runtime packs** are already credited through their 958 declared type models, of which 267 are under `java/`. The runtime and model files were unchanged between the run's revision and this review. Looking up types, exact member descriptors, bare-name entries and declared model supertypes adds zero reported framework labels. Empty extra support therefore stays at 0/0, and existing packs plus common support stay at 1/0. Even granting a primitive purely because its member name appears in the models adds only `ClassLoader.getResourceAsStream` and changes neither J15 nor J25. A lookup model cannot establish how an open resource name resolves at a particular site. The Web pack itself documents named gaps such as `WebMvcConfigurer`. [Additional pack calculation](T7/extra-stress.txt)

**Changing the unit of support to whole families changes the answer.** I used the longest matching catalogue prefix, with open JVM primitives in a separate hypothetical family. Families are ordered by distinct services, then by operations using the family, then alphabetically. A family includes all of its rare members. This is a support assumption, not a cost estimate. [Complete family curve](T7/families.tsv)

| Support assumed | Full writes that close | Share |
|---|---:|---:|
| First 14 families | 30 | 1.6% |
| First 15, through AspectJ | 192 | 10.3% |
| All 21 families occurring in at least five services, including the whole open-JVM family | 569 | 30.5% |
| Same common framework families, with just the common JVM primitives | 34 | 1.8% |
| First 25, through Spring Messaging | 1,025 | 55.0% |
| Every framework family, with all JVM primitives still open | 97 | 5.2% |
| Every framework family, with common JVM primitives supported | 257 | 13.8% |

The own-call-tree family curve reaches a tenth at family 6 and half at family 20. Even on the full curve, exactly how many families are needed depends on the order of equally prevalent families. Alphabetical ties give 16 and 26, reverse alphabetical ties 18 and 26. Under J15's individual-label order, the corresponding full-write milestones are **2,198** and **2,456**. The own-only milestones using that same order are **428** and **2,325**.

## Reading the result

**Judgement.** I would report “Supporting every individually common blocker fails the preregistered write-closure test on this freeze.” The unqualified “the lane ladder fails as the headline strategy” is too strong. It conflates the decided test with two open questions, which code actually applies to an operation and which capabilities a pack supplies together.

Jakarta EE occurs in 13 services, Spring Framework, Boot and Web in 12 each, and Jackson, logging and the open-JVM group in 11 each. Much of the mass comes from counting infrastructure repeatedly. AspectJ appears in the full lists of 2,104 operations but in the own lists of only 92. MyBatis appears in 2,264 full and 2,159 own lists. The former points to route applicability, the latter to what the handler-side conversion must actually cover. The median proxy write carries 789 full labels and 136 own labels.

A service-focused support calculation shows what prevalence order hides. Starting with the 366 common labels, **137 more** cover the full recorded write inventories of **Litemall and Mall Admin**, closing **205 writes**. **1,376 more** cover Mall Admin, Mall Portal, MeterSphere, Reitti and both PetClinics, closing **933 writes**. I enumerated all subsets of the 13 whole-service write inventories. These are the smallest additions for that particular whole-service guarantee. They are neither measured engineering effort nor a minimum for an arbitrary selection of operations. A strategy aimed at a tenth or half could fund complete operation cohorts and the shared infrastructure those cohorts actually use. Its acceptance test would still be a translated write matching a JVM recording. [Bundle calculations](T7/extra-stress.txt)

**Limits.** The optimistic application/JDK translation assumption is fairly stated. The HTTP-write proxy errs in both directions. Calling its effect uniformly optimistic in the report is unsupported. J33 acknowledges startup pessimism, but the report's own limits paragraph omits it. J25 is a lower blocker count *inside the existing analysis* because its lists are subsets. The profile union, class-hierarchy fan-out, broad callback/constructor/accessor inclusion, and nonexistent primitive names disqualify it as a bound on actual execution. Conversely the static method finder misses operations, external registrations and effects. The full and own figures therefore do not bracket a measured conversion rate. Additional limits are service-family correlation, operation weighting by service size, untested environments, and an all-or-nothing model that cannot price a pack or predict what new blockers it will expose.

**Reporting decision.** The threshold arithmetic, the lack of a dense head for the recorded labels and the frozen-tool failure stand. The result reverses for own-call-tree support at thresholds two through four, for the own reading on the reduced corpus or with commonness by project family, and for sufficiently broad family or service-cohort support. Fixing only the 667 misnamed primitives, relaxing individual prevalence across the tested range on full closures, or crediting the current packs does not reverse it. These are competing predictions about where to invest, not evidence that any such operation has already moved to Go.
