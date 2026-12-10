# Independent round-three corpus review

**Keep 🎯T3 open.** All 18 pinned services built and passed their specified HTTP readiness checks. The selected family names agree with the frozen rule. The record does not support a blind five-family evaluation, and two of the pilot's twenty replay entries are refactors.

GPT-6.2 Astra reviewed Grok 4.7's freeze `dbe202bf` on the reference Mac. The acceptance text is from [the ledger](../../bullseye.yaml). “Measured” below means a check against Git objects, a clone, a command result or an HTTP response. Earlier reviewers' executions are explicitly attributed. The ratings and their implications are my judgement.

| Acceptance criterion | Verdict | Basis |
|---|---|---|
| 1. Each service has the required identity, Boot major and five feature flags | **MET** | All 18 rows pass the field and type checks. Comparing each row to the previously audited pin established that no repository, revision, Boot major or feature boolean changed. |
| 2. The rule was written and applied before converter or pack work against the corpus | **PARTLY MET** | The prospective rule and arithmetic stand. The final assignment postdates work using the corpus. The pilot replay includes two entries without a feature or bug fix. |
| 3. The split names whole service families that makers may not read or run | **PARTLY MET** | The 16 assignments, public manifest and five sealed recipes agree. Prior measurement, published reports and disclosure of the selected T1 operation limit the claim of independence. |
| 4. Every service builds and boots at its pin on the reference machine, or has an exclusion with a reason | **MET** | All 18 pinned services cloned, built, produced their declared runnable jar, booted and passed the specified HTTP check. The five exclusions have pinned revisions and reasons. |

## Membership and split

Measured all 18 records and compared the eight fields `name`, `family`, `repo`, `rev`, `boot_major`, `features`, `build_tool` and `jdk` against `15927509`. The two freezes agree on every value. The Boot 2 services are piggymetrics, ruoyi, litemall and eladmin. Boot 3 contains mall-admin, mall-portal, kkfileview, novel, metersphere, shenyu and wvp-gb28181-pro. Boot 4 contains spring-petclinic-rest, spring-petclinic, xxl-job, nacos, jeecg, reitti and alf.io. All use MVC. Explicit JDBC is recorded for spring-petclinic-rest, nacos, reitti and alf.io. The three JPA writers are the two PetClinics and eladmin. Messaging is recorded for mall-portal, novel and metersphere. Spring Security is recorded for eleven services. Earlier rounds inspected source at these pins. Those inspections support the unchanged flags, including the correction to novel's application messaging flag even though the recorded boot disables messaging. A successful HTTP probe would establish neither JDBC nor messaging use on its own.

The pre-existing candidates supported by those source and JVM checks are reitti, petclinic and alf.io. Using their lower-case UTF-8 names as inputs, I sorted by the complete SHA-256. Reitti sorts first. PetClinic sorts second but is ineligible for holdout. Alf.io therefore takes T1. Removing both assigned roles and the exempt PetClinic family leaves thirteen positions. I ran [the independent calculation](T3-round3/split.py) before opening the clerk's table. The two-service families are mall and petclinic. No family straddles the split.

| Hash prefix, in ascending order | Family | Recomputed | Clerk |
|---|---|---|---|
| 026c87e02f91 | shenyu | 1 public | 1 public |
| 029d33cff213 | mall | 2 public | 2 public |
| 2a9d88b72c29 | piggymetrics | 3 held out | 3 held out |
| 2c8cb50df2df | metersphere | 4 public | 4 public |
| 30d4d3592e4d | ruoyi | 5 public | 5 public |
| 31fed86e18bc | xxl-job | 6 held out | 6 held out |
| 498babf676bd | wvp-gb28181-pro | 7 public | 7 public |
| 569bf0af7a75 | nacos | 8 public | 8 public |
| 58389cffccfc | reitti | pilot, public | pilot, public |
| bf129c093fe7 | jeecg | 9 held out | 9 held out |
| c256e6792411 | petclinic | exempt, public | exempt, public |
| d4779aa845c0 | litemall | 10 public | 10 public |
| df4354a11ce5 | kkfileview | 11 public | 11 public |
| f2110e6cf92b | novel | 12 held out | 12 held out |
| f28ddc6cf3a3 | alf.io | T1 held out | T1 held out |
| f35bc3d31374 | eladmin | 13 public | 13 public |

Measured the manifest keys and sealed YAML inventory. Each of the five held-out rows contains exactly the public identity, build-tool/JDK, feature and split fields specified in the rule. Each of the thirteen public services has a recipe. The sealed list is exactly the five held-out services. This inventory describes the canonical recipe records. It does not prove that all related notes are sealed. The public decisions still discuss implementation and boot observations for held-out services, including novel and piggymetrics. The T1 record identifies a transactional write with an access rule. Round two measured the unauthenticated denial. The pilot remains reitti. The selection log records three higher-star qualifying JDBC-write families before onboarding-service and blog-api and the corpus is at its 18-service cap.

## Findings on independence

**R3-F1 — Four families had already been measured, and the fifth family's T1 operation was already disclosed.** Git history confirms the clerk's disclosure is complete for census execution. PiggyMetrics and xxl-job were added to the census at `885adf5f` and removed at `f6dd3ded`. Jeecg and novel were added at `184a346a`, removed at `f6dd3ded`, added again at `9be36a75`, and present at the freeze. Their JSON was subsequently removed at `c5545121`. Eladmin was measured but remains public. I found no alf.io per-service census file. However, the round-one review at `a2d417a0` identified the exact operation later sealed for alf.io, including its handler, transaction and access rule. That report predates alf.io's selection and J18 cites it. I found no evidence establishing which individuals read that row. The report at the freeze also still prints detailed results for jeecg and novel and names the previous held-out set. J24 singles out jeecg's measured class count in the diagnosis of the census. **A later evaluation can report scores on these five designated families. It cannot call the four previously measured families unseen, or claim that publication left the alf.io operation blind.** No evidence here establishes that converter makers deliberately tuned for the T1 operation.

**R3-F2 — The final corpus was frozen after implementation against corpus cases.** The rule was committed at `f3780655` and the historical replay clause at `0600c5bd`, before selection of the pilot. The original list, its repairs and the final split are separately identifiable. The final split at `dbe202bf` follows `3931822b`, which carried spring-petclinic-rest through the actual converter, and `aa120461`, which already published reitti readiness. J18 records that the first pilot's details had been sent to the pack and translator delegates. Correcting the arithmetic restores rule compliance going forward. It cannot establish the historical ordering required by criterion 2.

## Replay and pilot operations

**R3-F3 — A linear history still contains two non-behavioural entries.** Measured using a fresh upstream clone and [the first-parent checker](T3-round3/replay.py). The documented `git log --first-parent` command in the decisions file gives 87 rows from pin `c34a6991` through oldest `9339a140`, inclusive. Every SHA, author date and subject agrees. All nineteen consecutive `git merge-base --is-ancestor` calls and the newest-to-pin call exited zero. Every kept commit has one parent and changes main Java. All 67 skipped commits have a reason and the exact set of their SHAs reconciles. The 61 merge skips include the pin and the Boot parent change. The remaining six skips change no main Java. The newest kept SHA is `9f598514`. Job 1481 built, booted and received HTTP 200 on the oldest SHA using the pinned recipe and a fresh private cache. Job 1478 did the same on the pin.

I inspected these kept diffs. Classification is a judgement based on the changes, independent of the subject prefix.

| Kept SHA | What the diff does | Assessment |
|---|---|---|
| 9339a140 | Adds sparse-gap handling and synthetic stationary points | Feature |
| a0f71fd1 | Changes segmentation to preserve manual transport overrides | Bug fix |
| 15ba631e | Changes how the installation's remember-me key is persisted and used | Behavioural |
| 6363e638 | Re-nests the same OIDC decision and replaces the non-null/nonblank string test with the equivalent Spring text predicate | **Refactor. Skip.** |
| eafbdaa7 | Inlines the same local-admin predicate in the two callers and renames their private lookup. The role, empty-password and empty-external-ID conditions are identical | **Refactor. Skip.** |
| f5eac4bf | Adds a disabled-local-login test to the setup page redirect | Behavioural, plausibly a bug fix despite the generic subject |
| 6b71643d | Adds a durable Quartz job and historical import scheduling despite a tests-oriented subject | Feature |
| 7183db57 | Excludes synthetic points from the raw-point query | Behavioural |
| 9f598514 | Adds dates and coordinates to the timeline statistics returned to the UI | Feature |

I checked the six non-merge skips by diff. `6c8630c5` changes browser selection and resources, `25e5f2a2` German translations, `01ed52c7` French translations, `9cb448e5` avatar CSS, `a4d4e63d` a French label and `56061ab1` funding metadata. Sampled merge skips `c34a6991` and `9220143e` each have two parents. Their first-parent diffs respectively remove a settings operation and update the Boot parent from 4.1.1 to 4.1.2. The rule explicitly skips merges even when the joined branch changes Java. The replay file treats any remaining main-Java change as a feature if its subject lacks a fix keyword. The selection rule requires a feature or bug fix by both diff and message. Two refactors in the kept list mean the walk stopped too early.

**Pilot operations meet the wording (judgement).** The pin, the three operations and their inputs did not change. The only edit to the operations file describes where the JDK runs. I checked the pinned insert, role matchers and transactional child-then-parent deletes in the clone. Round two's live original-JVM evidence establishes (1) an authenticated admin form POST inserting a user through explicit JDBC, (2) a later foreign-key failure rolling back the earlier settings deletion with the child still present, and (3) HTTP 401 for an unauthenticated visits request after setup. The database check distinguishes a rollback from a failed first write. The successful handler uses form login and renders HTML. The service also has the separate REST/JSON interface the rule requires.

## Suite relocation and stale text

**R3-F4 — The suite moved, but two links and present-tense claims survived the move.** At the freeze only the explanatory README remains under `corpus/pilot/`. The frozen cvfile target invokes `make petclinic-rest-reference`. The Make target's record, noise and replay commands all resolve to the moved suite, stand and reference paths. The two SQL inputs exist beside the suite. I checked the target via `make -n` and inspected its inputs. Re-recording it would overwrite reference artifacts outside this review and was not part of the path check.

In the moved README both relative links to the operations file and corpus manifest resolve to nonexistent files under `corpus/suites/`. The moved suite still calls PetClinic “the pilot” and describes the three old operations as T10. The decisions file says no file outside the corpus and reviews names the added families, although the **freeze commit itself** includes the reitti pilot manifest and census rows for metersphere and shenyu. The three historical replay reports retain the old recording path in their provenance strings.

**R3-F5 — MeterSphere still omits three application dependency source roots.** The new list contains all twelve backend roots identified in round two. An independent recursive GitHub tree lookup at the exact pin returned fifteen backend `src/main/java` directories, with `truncated: false`. The omitted directories are under `backend/framework/plugin/` in the `plugin-sdk`, `plugin-api-sdk` and `plugin-platform-sdk` modules. Pinned POMs put all three in the reactor. The app depends on metersphere-sdk, which depends on the API plugin SDK. System-setting depends on the platform SDK. Both plugin SDKs depend on the base plugin SDK, with compile scope throughout. I also inspected the cold-built runnable jar from job 1682 with `unzip -Z1`. Its `BOOT-INF/lib` contains metersphere-plugin-api-sdk-3.x.jar, metersphere-plugin-platform-sdk-3.x.jar and metersphere-plugin-sdk-3.x.jar. A tool using only the twelve declared roots can miss code that ships in the service. [Pinned framework modules](https://github.com/metersphere/metersphere/blob/ff4bcf55a5f10ee69cd1a900ed9e016907ce559c/backend/framework/plugin/pom.xml)

**R3-F6 — The relocated reference target reports success when every oracle invocation fails.** I ran the freeze's unmodified Makefile from stdin in an empty scratch working directory, marked the two prerequisites up to date with `-o pilot-jar -o oracle-bin`, and used `ORACLE_BIN=/usr/bin/false`. All five oracle commands necessarily failed, the directory contained zero JSON reports, and Make exited **0**. The recipe chains commands with shell separators and returns the status of the final cleanup. The cvfile target simply runs that Make target. Its green exit alone cannot attest a live reference recording. This check wrote only to its disposable directory.

## Recipe evidence

The [runner](T3-round3/run_recipe.py) reads the recipe from the reviewed commit, resolves each declared subdirectory and runs the build and boot strings. Each job gets its own fresh upstream checkout and initially empty private cache under scratch-root. The application environment contains HOME, the specified system/Homebrew PATH and JAGO_CACHE, with Docker connection variables if supplied. There is no Maven executable on that PATH. Cold means the supplied dependency-cache directory began empty. The prescribed HOME and the Docker engine are the host's real ones. The host Maven wrapper can reuse its distribution from HOME, and Docker can reuse local image layers. No dependency repository, build output or generated configuration was copied into a fresh cache. Docker runs carry review ownership labels. Only the job's own containers are removed. Where a host port is busy the runner remaps it and records the change. “Blocked” means the previous stage failed and the downstream property was not measured. Prior rounds' passes have not been substituted for a cold run.

The five exclusions have pinned revisions and reasons. Zipkin uses Armeria, Fineract uses JAX-RS for its API, Gravitee is outside Spring Boot, DataEase needs an unavailable license SDK, and ThingsBoard depends on a private snapshot. These are sourced exclusion reasons. They were not re-admitted or rebuilt in this review.

Three runs needed a second observation. Each used the same frozen recipe throughout.

| Service | First run and first failed check | Evidence resolving it |
|---|---|---|
| MeterSphere | Job 1521, clone failed with `error: RPC failed; curl 56 Recv failure: Connection reset by peer`. Every later stage was blocked. | Job 1682 made a fresh upstream clone using a Git object reference and `--dissociate`, verified HEAD, built with an empty dependency cache and received HTTP 302. |
| spring-petclinic-rest | Job 1479's four-second HTTP client timed out with status 000. Its failure report picked up an unrelated optional logging configuration message. | The same JVM returned authenticated HTTP 200 in 8.37 s and unauthenticated HTTP 401 in 2.87 s with a longer client deadline. [Observation](T3-round3/petclinic-rest-probe.md) |
| wvp-gb28181-pro | Job 1555's clone, build, jar and dependencies passed. The JVM started. The first failed check was `ready check timed out (last HTTP 000)` at the reviewer's fifteen-minute deadline. | Job 1691 repeated the full cold run with a longer observation window. Its specified JSON POST received HTTP 400. |

The table records the observed result at each stage. “None” means the recipe declares no external dependency. An HTTP 302, 400 or 401 passes only where the recipe specifies that response. Reitti-oldest is the separate historical pilot build. It is outside the denominator of 18 services. No run required a port change.

| Service | cv job | Clone | Build | Jar | Dependencies | Boot | Ready (HTTP) | First failed attempt |
|---|---|---|---|---|---|---|---|---|
| alf.io | 1496 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| eladmin | 1634 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| jeecg | 1531 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| kkfileview | 1596 | PASS | PASS | PASS | None | PASS | PASS 200 | — |
| litemall | 1587 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| mall-admin | 1491 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| mall-portal | 1695 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| metersphere | 1521, 1682 | PASS | PASS | PASS | PASS | PASS | PASS 302 | Clone reset (1521) |
| nacos | 1598 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| novel | 1692 | PASS | PASS | PASS | PASS | PASS | PASS 401 | — |
| piggymetrics | 1681 | PASS | PASS | PASS | PASS | PASS | PASS 401 | — |
| reitti-oldest | 1481 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| reitti | 1478 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| ruoyi | 1513 | PASS | PASS | PASS | PASS | PASS | PASS 200 | — |
| shenyu | 1674 | PASS | PASS | PASS | None | PASS | PASS 200 | — |
| spring-petclinic-rest | 1479 | PASS | PASS | PASS | PASS | PASS | PASS 200/401 | 4 s HTTP timeout (1479) |
| spring-petclinic | 1703 | PASS | PASS | PASS | None | PASS | PASS 200 | — |
| wvp-gb28181-pro | 1555, 1691 | PASS | PASS | PASS | PASS | PASS | PASS 400 | Ready timeout (1555) |
| xxl-job | 1698 | PASS | PASS | PASS | PASS | PASS | PASS 302 | — |

At the end of the review, I checked both scratch locations, Docker container ownership labels and the cv job list. No round-three scratch directory, review-owned container or running review job remained.
