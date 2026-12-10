# T7 census review, round 2: checks fixed before the run

Reviewer: Grok 4.7. Makers of the two commits under review were Claude Fable 5.2 (69e017f8, the defect fixes and the rerun) and Claude Sonnet 5.5 (1a0dee8f, environment pairs). Round 1 was GPT-6.2 Astra (docs/reviews/T7-review.md). Astra was ahead of its allowance, so this round is on Grok.

Tree under review: the frozen worktree `/Volumes/Storage/worktrees/jago-review-census-r2` at `81b24b20` (J36 on top of `1a0dee8f`). Census code and `docs/census/` are those of `1a0dee8f`. Builds and the regeneration run from that worktree with `GOWORK=off` on every `go` command. Jars and checkouts stay the cache at `/Volumes/Storage/worktrees/jago-census`, read only: a private work directory of symlinks receives the runner's logs. JDK 25 is `/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home` (`JAGO_JAVA_HOME`). Temurin 21 is `` `/usr/libexec/java_home -v 21` ``. Held-out names (alf.io, jeecg, novel, piggymetrics, xxl-job) are not measured and `corpus/sealed/` is not opened.

The pair table in `docs/census/report.md` was on screen while this list was written, because that file is the claim under review. No cell of it is an input to a check below. Scripts and data from this round live under `docs/reviews/T7-round2/`. Nothing outside `docs/reviews/` is edited.

## 1. Reproduce

Before the run, confirm each of the 13 non-held-out checkouts is at the revision in `corpus/corpus.yaml` and that the recipe jar already exists. If either is false, stop. Do not build into the cache.

Build `GOWORK=off go build -o <scratch>/jago-census-r2 ./cmd/jago` under a new file name. Run, in the foreground:

```
JAGO_JAVA_HOME=<jdk25> <scratch>/jago-census-r2 census \
  -corpus corpus/corpus.yaml -work <private symlink work> -o <scratch>/out -j 2
```

Byte-compare every file under `<scratch>/out` with the frozen worktree's `docs/census/` (`report.md`, `report.json`, `services/*.json`). A difference is a disagreement, named by path. Also confirm the regenerated held-out list is exactly the five names and that no service file was written for them.

## 2. Round-1 defects, on the cited cases and on a sample chosen here

Operation identity is the census name (`GET /path`, `scheduled pkg/Cls.method`, `rabbit queues cls.method`, `message cls.method`, `websocket path cls.method`). An operation is missed when this reading finds it and the census has no row with that class, method descriptor and (for HTTP) verb and declared path. An operation is invented when the census has a row whose class/method/verb the bytecode does not declare. A path prefix added by a `WebMvcConfigurer` is out of scope: the census claims the declared path.

Round-1 cases, re-checked from the jars with `javap -v -p -c`, not from the round-1 tsv files:

- ShenYu. Interface default methods `PagedController.search` and `searchAdaptor`. Find every concrete application class that inherits them and does not override them. Each must be an HTTP operation. Record the verb and path from the annotations, including a composed mapping if the bytecode's `RuntimeVisibleAnnotations` points at one.
- Nacos. `OidcLoginController` in the plugin jar. List its mappings. List the plugin jar's classes, split into classes that exist as sources in the checkout and classes that do not. Adopted modules are per class: a project class counts; a shaded class must not appear as an application class. The census `modules` field and `app_classes` are the tool's claim.
- WVP. Methods that carry two mapping annotations, including the login, broadcast-start and broadcast-stop methods round 1 named. The census must have one operation per method. Record which verb the bytecode lists first and which verb the census kept.
- Mall Portal. Class-level `@RabbitListener` on `CancelOrderReceiver`, and the handler method it dispatches to.
- Ruoyi. Every `@RabbitHandler` under a class-level `@RabbitListener`.
- WebSocket. Every `@ServerEndpoint` / `javax.websocket.server.ServerEndpoint` in eladmin, metersphere and wvp, and each `@OnMessage` callback, including `WebSocketServer`, `ExportWebSocketHandler` and `TraceChannel` if they still declare one.
- Listener interfaces. The interfaces named in `internal/spring/operations.go` `messageCallbacks`. For each of the 13 services, every non-abstract application method that implements one of those interface methods is an operation of kind listener. Compare that set with the census rows whose names start with `message `.

Own sample, chosen from the checkouts before looking at census operation rows. Per service, sort matching classes by binary name and take:

- the first, the median and the last class annotated `@Controller` or `@RestController`;
- the first class-level `@RabbitListener` or `@KafkaListener`, if any;
- the first `@ServerEndpoint`, if any;
- the first implementor of a `messageCallbacks` interface, if any;
- the first method that carries two mapping annotations, if any;
- the first concrete class that inherits a mapping from an interface default method, if any.

For each chosen class, enumerate operations by reading the bytecode (annotations, inherited methods, interface defaults, class-level listener and endpoint annotations). Compare with the census by class and method descriptor.

Full inventories, not samples, on three services chosen for the defect they host: spring-petclinic (17 operations, small enough to read whole), shenyu (the inheritance defect), and mall-portal's listener and scheduled surface (the class-level listener defect). HTTP for mall-portal stays on the sample rule.

Primitive labels. From the 13 service files, take every distinct `blockers` string that is not `framework-type` or `framework-member`. For a label `owner.name` or `owner.name (on a subtype of supertype)`, the member name with the parenthetical removed must be a method `javap -private` shows on `owner` in JDK 21 or JDK 25, or on a supertype `javap` prints. A label whose member exists on neither fails. The round-1 specimen `javax/naming/Referenceable.resetStat` must not occur. Druid's `resetStat` must be attributed to its declaring class, or be named as that class's method on a subtype of the denied type, and the parenthetical must name a type that really is a supertype.

## 3. The kill criterion, recomputed without the aggregate

Input: the 13 `docs/census/services/*.json` files only. `report.json` is opened after the arithmetic, to compare.

- A blocker is one string in an operation's `blockers` array. A service uses it when at least one of its operations lists it.
- Common: used by at least `max(2, ceil(n/3))` services. For 13 that is 5. The code's `(n+2)/3` is the same integer at 13; if a future n would split them, J15's wording wins and the split is a disagreement.
- An operation closes with the common set supported when every blocker it lists is in that set (an operation with an empty list closes).
- A write is an operation with `write: true`. That flag is checked, on the sample from section 2, against J15: HTTP POST, PUT, PATCH or DELETE, or any scheduled or listener operation. A mismatch is a disagreement by name.
- Own-call-tree closing uses `own_blockers` and the same common set.
- Dense head: order blockers by occurrence count across operations (an operation contributes one per distinct blocker it lists). The head is dense when the number of blockers needed to reach half of those occurrences is at most a tenth of the distinct blockers. State the two integers.

The verdict sentences in `docs/census/report.md` (the "Verdict" paragraph and the environments paragraph) pass when every integer they state equals this recomputation or the pair recomputation in section 4, and when they do not claim a converted operation, a bound on real execution, or an environment difference the pair data does not show. "Target T7 records that outcome as a failure of the lane ladder" is the owner's sentence being applied; it overclaims if the paragraph presents that failure as measured beyond the preregistered counterfactual.

## 4. Environment pairs

The ten pairs are the unordered pairs of reference configurations in `corpus/corpus.yaml` for services that list two or more. The four that the corpus itself cannot feed as packaged `application*` files under `src/main/resources` are ruoyi `local`/`schema`, nacos `mysql`/`example-properties`, litemall `schema`/`druid`, and kkfileview `server`/`host-jdk`. Confirm each recorded reason against the corpus entry and against whether that path is in the jar. A reason that does not match the file is a disagreement.

Deep reading, four pairs:

- eladmin `dev` / `prod`
- spring-petclinic-rest `postgres-jdbc` / `h2-spring-data-jpa`
- spring-petclinic `default` / `postgres` (the report calls this pair all-same; this is where a missed difference would hurt)
- reitti `default` / `docker` (the report calls application candidates undecided here)

For each, read the listed files and the base `application.*` in the checkout, and the `@Profile` and `@Conditional*` annotations on application `@Bean` methods and `@Configuration` classes that those profiles or properties select. Classify each application bean this reading can decide as same, different or undecided, and compare that name with the census `differences` list. Library candidates are checked where the condition is a property this reading can see (the report names `spring.h2.console.enabled` and `spring.datasource.druid.stat-view-servlet.enabled`); the rest of the library universe is not re-derived by hand.

Boots, two pairs, under `$(scratch-root)/jago-t7-r2-boots` with a private Maven cache, removed at the end. Time box: 25 minutes of wall clock per configuration after the jar is already built. A context that does not refresh inside the box is recorded as not booted, and the static reading stands for that pair.

- spring-petclinic-rest, twice. Once as the h2 / spring-data-jpa configuration the files select. Once with `--spring.profiles.active=postgres,jdbc` as the corpus boot command, pointed at a throwaway Postgres if one can be started without disturbing other work. Bean names from the refreshed context. The seven repository implementations J36 says the jdbc profile swaps are the undercount to measure: count the application bean names present under one boot and not the other, and compare with the census difference list for `postgres-jdbc` / `h2-spring-data-jpa`.
- eladmin `dev` and `prod`, if MySQL and Redis from the corpus recipe can be started in the box. Otherwise say so and keep the static reading.

"Floor" is right when every bean this reading or a boot finds different is either in the census `different` list or is a bean the census's own limits say it cannot see (a profile that no listed file names, a registrar, an undecided condition). It is wrong when a bean the static evaluator could have decided is different and the census says same or undecided. The undercount is the number of such beans, stated per pair that was actually measured.

`EvaluateOpen` against `Evaluate`. A small program under `docs/reviews/T7-round2/evalopen/`, built with `GOWORK=off` from the frozen module, loads the real spring-petclinic and eladmin jars (and spring-petclinic-rest if the first two have any undecided candidate). For each configuration whose `EvaluateOpen` trace contains no `Undecided`, the set of candidates it marks `Registered` must equal the names `Evaluate` registers, and every other candidate must be `Absent`. A decided candidate that the two evaluators place differently is a disagreement, named. The unit test is not this check.

## 5. The added lines only

`git show 1a0dee8f` is the commit, not the range from `69e017f8` (other work landed between them). The commit touches 23 files and deletes 14 lines; J36's "1,895 added, none removed" is checked against that show, not assumed.

Earlier figures: take `docs/census` at `69e017f8` and at `1a0dee8f`. Drop `environments` and any report section that is only the environment appendix. Every remaining operation name, write flag, blocker list, own-blocker list, site count, decision-point count, stereotype count and the verdict integers (services, operations, writes, distinct blockers, common blockers, closings, dense-head size) must be identical. A changed integer is a disagreement. The 14 deleted lines are quoted and classified as either not a figure or a figure that changed.

## What this round does not check

Written down so a gap is not later called a pass:

- No re-derivation of the whole-corpus HTTP inventory with Spring's `RequestMappingHandlerMapping` (round 1 did that). This round's operation evidence is the cited cases, the per-service sample, and three full inventories.
- No semantic re-reading of which GETs write and which POSTs do not. The write flag is checked against the HTTP method and the operation kind only.
- No claim that a closed operation would convert. Closings are counterfactuals over the recorded blocker lists.
- Library bean differences beyond the properties named above, and boots that do not refresh in the time box.
- Whether the closure graph is over-wide. Round 1 established that; this round uses the recorded lists as the criterion's input and does not rebuild them.
- Held-out services, and any service whose jar is not already in the cache.
