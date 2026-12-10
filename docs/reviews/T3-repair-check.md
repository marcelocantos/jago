# Independent check of commit 3f51f0ef (repair of R3-F3, R3-F4, R3-F5)

Checker: Sonnet 5.5 (not the author, Grok 4.7). Frozen tree: locked worktree at `3f51f0ef`. I did not read `corpus/sealed/`. I did not fix anything. Each statement is labelled **measured**, **sourced** or **judgement**.

Scripts beside this file: [replay_check.py](T3-repair-check/replay_check.py) (my own replay-list checker) and [replay_old_relaxed.py](T3-repair-check/replay_old_relaxed.py) (the old checker with one assertion relaxed).

**Not re-measured:** I did not rebuild or boot `d3f0ba05` (load average above 300, and the instruction made it optional). The clerk's statement that it built and `GET /actuator/health` returned 200 is *recalled from the commit and `oldest_boot` text, not measured by me*. I checked statically only that its pom has Boot parent 4.1.1, `java.version` 25 and `finalName` `reitti-app` (measured, `git show d3f0ba05:pom.xml`).

## Verdicts

| Check | Verdict |
|---|---|
| (a) replay list, R3-F3 | **PASS** (one residue: the new oldest build is not re-measured) |
| (b) links and stale text, R3-F4 | **PASS**, with two minor observations |
| (c) MeterSphere roots, R3-F5 | **PASS** |
| (d) suite edit | **PASS**: comments and three `note:` strings only; the reference is not stale |
| (e) nothing else changed | **PASS** |

## (a) Replay list — PASS

Fresh clone of `https://github.com/dedicatedcode/reitti` under `scratch-root` (its HEAD is now `5ce740a6`, beyond the pin, which is fine for a walk from the pin). Command: `python3 replay_check.py <clone> corpus/pilot-replay.yaml`, which runs `git log --first-parent --format=%H%x1f%P <pin>` and stops at the oldest kept SHA. Measured output:

- walk rows 93; kept 20; skips 73; 20 + 73 = 93.
- No duplicates; kept and skip sets disjoint; union equals the walk set exactly; "missing from file: []"; "extra in file: []".
- Kept SHAs are in walk order, oldest first; skips are in walk order, newest first.
- Every kept commit has one parent and changes a `.java` file under `src/main/java/` (kept problems: `[]`).
- `git merge-base --is-ancestor` on all 19 consecutive kept pairs and newest-to-pin: no failure.
- Every skip has a non-empty reason. 61 merge skips (each has two or more parents) and 12 non-merge skips.
- `6363e638` and `eafbdaa7`: skipped, reason begins "refactor". `d3f0ba05` and `5de730c4`: kept.
- The four new skips (`0ca3f86f`, `359b4ab8`, `706eb56b`, `92691ad4`): skipped; each has one parent and 0 changed main-Java files.
- DECISIONS.md totals agree with the file: 4 translation (`25e5f2a2`, `01ed52c7`, `a4d4e63d`, `359b4ab8`), 5 no-main-Java (`6c8630c5`, `9cb448e5`, `0ca3f86f`, `706eb56b`, `92691ad4`), 2 refactors, 1 documentation (`56061ab1`) = 12; 61 + 12 = 73. (measured)
- Relative to the parent commit: no kept entry other than the two removed/two added changed, no existing skip changed, and `pinned`, `linearity`, `oldest_recipe`, `recipe_changes`, `pilot` are identical. (measured by YAML comparison)

Diffs read (judgement):

- `d3f0ba05` "Sort jobs by JobState and enqueue timestamp": adds `.sorted(Comparator.comparing(JobInfo::state).thenComparing(JobInfo::enqueuedAt))` to `JobStatusController`, moves `RUNNING` first in the `JobState` enum, plus a CSS file. It changes the order of the pending-job list. **Behavioural (feature).** `JobState` is persisted by name (`JobState.valueOf(rs.getString("status"))` in `JobMetadataRepository`), so reordering the constants changes only sort order, not stored values.
- `5de730c4` "Add export support for raw location points timeline": adds a `timeline` device id, new `RawLocationPointJdbcService` query and count methods, a new `generateTimelineGpxContentStreaming`, and removes the `relevantDataOnly` request parameter, changing the device export to include both relevant and imported points. New SQL, a new code path and an interface change. **Behavioural (feature).** Its message and diff agree.
- The four new skips: `0ca3f86f` changes a Flyway migration (`V132__update_min_distance_threshold_for_interpolation.sql`) and a test; `359b4ab8` a Japanese translation; `706eb56b` the Dockerfile; `92691ad4` `workbench.js`. None touches `src/main/java`. Judgement: `0ca3f86f`'s migration is behavioural but not Java, and the rule keys on main Java, so skipping is correct. `92691ad4` and `706eb56b` carry a `feature(...)` subject but change no Java, so skipping is also correct.

Old checker `docs/reviews/T3-round3/replay.py`. Measured: against the new file it prints the nineteen-pair ancestor line, the first four skip lines, then fails at line 44 `assert row["reason"] and not java` (AssertionError) on the first refactor skip. My copy with only that assertion relaxed for reasons starting "refactor" (`replay_old_relaxed.py`) runs to the end: "93 first-parent rows, 73 named skips, 20 kept", with no "metadata differs" lines (dates and subjects agree for all 93 rows). So the refactor skips are the only reason it fails. That checker would need the same one-line change to be reusable.

## (b) Links and stale text — PASS

- Measured: `corpus/suites/spring-petclinic-rest/README.md` has `[pilot-operations.md](../../pilot-operations.md)` and `[corpus.yaml](../../corpus.yaml)`. Both resolve (`../../pilot-operations.md` and `../../corpus.yaml` exist under `corpus/`). A script resolving every relative link in the README reported all of them OK, with none missing.
- Measured: the README now begins "# spring-petclinic-rest reference" and "This service is not the pilot. The pilot is reitti". `suite.yaml` says "This service is not the pilot. The pilot is reitti." No `T10` remains in the README or `suite.yaml`.
- Observation (judgement, not a defect): "pilot" survives only as the Make target and variable names (`make pilot-jar`, `PILOT_JAR`), the scratch directory name `jago-clerk-pilot`, and the file name `pilot-operations.md`. None claims the service is the pilot. Also `cvfile` comment line 88 reads "spring-petclinic-rest reference recording. This service is not the pilot."
- Measured: the DECISIONS.md sentence names these files: `pilots/reitti/jago.yaml` and the rest of `pilots/reitti/`, `docs/pilot/reitti-closure.md`, `docs/pilot/reitti-wiring.md`, the cvfile's reitti build, `docs/census/services/metersphere.json`, `docs/census/services/shenyu.json`, `docs/census/report.md`, `docs/census/report.json`, `docs/judgement-calls.md`, `docs/roles.md`. At `dbe202bf` (`git show dbe202bf:<file>`) every one exists and contains the family name (counts: reitti 11 in `jago.yaml`, 7 in closure, 3 in wiring, 5 in cvfile; metersphere 10 and shenyu 346 in their census rows; `report.md` names reitti, metersphere, shenyu, wvp-gb28181, alf.io; `report.json` names reitti, wvp-gb28181, alf.io; `judgement-calls.md` and `roles.md` name reitti and alf.io, the first also metersphere). The parenthetical "those reports also name wvp-gb28181-pro and alf.io" is true.
- Measured: "Later census rows also name reitti and wvp-gb28181-pro" is true. At `dbe202bf` the census has no `reitti.json` or `wvp-gb28181-pro.json`; both were added in `fb351c1c` (2026-12-10), a descendant of `dbe202bf`.
- Observation (judgement): the sentence says the freeze commit "includes" those files. Measured: apart from `corpus/`, the only path the freeze commit's own diff touches is `Makefile`. The listed files are in its tree, not in its diff. "Includes" is true of the tree, and the original review used the same wording. The list is also not exhaustive: at `dbe202bf` `bullseye.yaml`, `Makefile` (comment) and `rt/jdbc/DECISIONS.md` and `rt/jdbc/README.md` also name a family. The sentence does not claim to be exhaustive, so it is true as written.
- I did not check the three historical replay reports' old recording-path strings; the commit does not claim to change them.

## (c) MeterSphere roots — PASS

Measured: `gh api repos/metersphere/metersphere/git/trees/ff4bcf55a5f10ee69cd1a900ed9e016907ce559c?recursive=1` returned `truncated: False`, 5765 entries, **15** directories ending `/src/main/java` (all under `backend/`). `corpus.yaml` metersphere `recipe.source_roots` has **15** entries, no duplicates, and the two sets are equal (only-declared `[]`, only-tree `[]`). The pin in `corpus.yaml` is `ff4bcf55a5f10ee69cd1a900ed9e016907ce559c`. I used the tree API rather than a clone.

## (d) The suite edit — PASS

- Measured: `git show 3f51f0ef -- suite.yaml` changes comment lines and three `note:` strings only. A YAML-parsed comparison of the file before and after reports exactly three differences: `/cases[0]/note` (`owner-create`), `/cases[8]/note` (`visit-rollback`) and `/cases[12]/note` (`owners-denied`). No request, expectation, SQL, name, mode or `operation` differs. The suite `name` is still `petclinic` (line 14).
- Measured: the oracle reads `Note` only into the suite struct (`oracle/internal/suite/suite.go:194-195`, "Note says what the case is for"). Nothing in `oracle/` writes it to a recording or report; the other `Note` uses are the compare layer's difference notes (`oracle/internal/model/model.go:406`, `compare.go`), which are computed text. A reference case file's keys are `case, housekeeping, http, log, messages, operation, outbound, peer, sessions, sql, sqlMode, stand, state, steps, tx`, with no note field.
- Measured: `reference/manifest.json` holds `tool`, `suite` (name), `stand`, `created` and the case names; the oracle `Manifest` struct (`oracle/internal/model/model.go:32-38`) has no content hash, and `main.go:384` compares only the suite *name*. No hash, digest or checksum code exists under `oracle/`. Grep of the committed reference and reports for the old note strings (`T10 JDBC`, `T10 rollback`, `T10 denied`, `Recorded ...`) found nothing.
- The only sha256 in the suite directory is the jar's, at `corpus/suites/spring-petclinic-rest/README.md:23`. It is not a suite hash.
- `Makefile:166-174` and `cvfile:130` pass `suite.yaml` as an argument; neither compares a content hash.
- Conclusion (judgement from the above): nothing binds the reference to the suite's content or copies `note:` text, so this edit does not make the committed reference stale. Residue: I did not run a replay to prove it.

## (e) Nothing else changed — PASS

Measured: `git diff 3f51f0ef~1 3f51f0ef -- corpus/corpus.yaml` has exactly three added lines, the three MeterSphere roots (`backend/framework/plugin/plugin-api-sdk/src/main/java`, `.../plugin-platform-sdk/...`, `.../plugin-sdk/...`) and no removed lines. So no pin, family, split assignment, feature flag or recipe command changed. The commit touches five files: `corpus/DECISIONS.md`, `corpus/corpus.yaml`, `corpus/pilot-replay.yaml`, the suite `README.md` and `suite.yaml`.

## Findings against the patch

None that is wrong. Two observations only: (1) the "freeze commit includes" wording describes the freeze tree, not its diff (see (b)); (2) the old checker `docs/reviews/T3-round3/replay.py` now fails by itself on a valid file and is not updated in this commit (it lives under `docs/reviews/`, so that is outside this patch's scope).
