# Information per unit cost

A change to a build, a test, a design pass or a review is an improvement only when the same faults still surface, and the cost of finding them goes down. Cost is CPU, RAM, disk and wall time. "Same" is a measured set of faults, not a feeling that the new check is as thorough.

## Method

1. **Cost map, before.** Time the real loop: per stage wall time, CPU, and where the seconds are serial. The critical path is the slowest stage that the next stage waits for, not the sum. Note time-to-first-failure, sleeps, polls, and admission waits separately from work.
2. **Information map.** Name the faults the stage is there to catch. Prefer faults already seeded from real bugs. Record which check kills which fault. A stage that kills nothing the others miss is a candidate to drop. A stage that kills something unique is not, however slow it is.
3. **Change one cost.** Batch, cache, isolate, or run the high-information part first. Do not delete a check because it is slow, and do not weaken a failure into a log line.
4. **Re-measure both.** The kill set is identical or larger. The cost is lower, on the same machine, with the load written down. A result that only looks faster because the machine was idle is not a result.
5. **Lock both ratchets.** The kill set becomes a test that fails when a fault starts surviving. The cost becomes a floor (the least the work needs, the critical path) that a later run is measured against. A slower typical time or a higher floor needs a written reason. An unwired check decays.

A cached result, a narrowed run, an agreement among the cases that remain, or a gate of a different tree is not a pass. A speed change ships with two runs beside the suite: one with an input withheld, which must fail, and one with a seeded fault, which must fail. The gate prints `gate-tree` and the tree hash of the commit it ran.

Wall time moves with the machine's load. A count that should not — processes started, bytes hashed, faults killed — is the better ratchet when load is unstable.

## What this found in jago (2026-12-16)

Over the last day and a half, jago's cv jobs summed to about 38 hours of elapsed time. The gate's wall clock was one package. Quiet gate cv 4341 took 993s; `rt/security` was 649s of that. Loaded gate cv 4382 took 1363s; `rt/security` was 1357s. cv 4368 died at Go's default 10 minute test timeout inside that package. The next packages were `internal/translate` (419s quiet) and `internal/build` (202s).

`TestModelProbeEveryMember` on Boot 4.2 started **159** `javap` processes, one class each, spanning **101s** of a **124s** probe (load average about 140). One JVM for 40 of those classes takes 0.30s; one JVM for 359 classes in the config jar takes 0.56s. The same probe after batching, with a disk cache keyed by the class-file bytes, the `javap` binary and the parser generation:

| | before | after, cold cache | after, four boots |
|---|---|---|---|
| what ran | Boot 4.2 probe | Boot 4.2 probe | unit test plus all four boots |
| wall | 123.8s (load ~140) | 24.6s (load ~370) | 67.3s for the probe, 70.0s for the package slice (load 487–337) |
| javap | 159 processes, 101s, 0 disk hits | 17 processes, 5.3s, 0 disk hits | 19, 15, 15, 15 processes (7.3s, 9.3s, 5.3s, 4.0s); 144–155 disk hits per boot |
| Boot 4.2 counts | 817 probes, 571 built, 218 refused, 395 public, 42 absent | same, and the 42 names match | same again |

The four-boot run passed the committed refusal table (`testdata/members/refused.tsv`: 327 public members refused). That is the check a single boot does not make.

The batch stands on those counts and on `TestJavapBatchMatchesSingle`: one batch parses the same members as one class at a time, a missing name does not drop the others, and a rewritten class file misses the disk cache. It does not stand as a gate of that tree. The 24.6s figure is one run at load about 370. `JAGO_SECURITY_PROBE_BOOTS` used to return success without the refusal table; a narrowed probe now fails (`TestNarrowedProbeIsNotAResult`). Spring's jars live outside this module, and `go test` does not hash a file outside the module, so a cached probe can survive a jar change. That hole is open.

JDK classes were still one process each after that batch (15 to 19 of a boot's processes). Following every JDK method descriptor from `warm` started 16 processes for four fixture classes, because that closure is the whole platform. The walk now fetches the JDK types an application class names, and two rounds of their supertypes, in shared JVMs, and does not follow JDK method descriptors. `TestJavapBatchMatchesSingle` locks that at 4 processes for the fixtures. On the same four-boot probe, Boot 4.2 stayed at 817 probes, 571 built, 218 refused, 395 public members and 42 absent names, with 13 javap processes and 3.4s of javap (it had been 15 processes and 4.0s).

`UseVersion` is process-wide, so the four Spring lines of the encoder differential and of the recorded replay cannot be parallel subtests. Each line is its own process, and the child is a separate test (`TestSecurityLineChild`) so a selector inherited by the parent cannot drop a line (`TestInheritedLineSelectorRunsEveryBoot`). The pass line must name that line exactly, so 4.20 is not 4.2 (`TestLineChildFailsClosed`). The parent opens the fixtures. A second run with one fixture withheld fails instead of returning the cached pass (`TestWithheldEncoderFixtureIsNotACachedPass`).

The differential's shorter bcrypt list was reverted. It kept the raw password "password" and dropped the empty password, the 73-byte password and the lone surrogate. The short list catches 1 of those 4 passwords; the full list catches 4 (`TestSeededEncoderDisagreementIsAFailure`). Prior agreement on the dropped pairs does not show that a fault in one of them is still caught. Default bcrypt again takes the same four encode passwords as every other encoder, and the same four match passwords as the other expensive encoders.

The recorded replay's op counts are the kill set on every line: hashpw 187, encode 306, matches 2868, upgrade 1064, go-matches 582, and 18 each of the three null ops. One replay line took 47.69s at load 123 to 97. The four lines then overlapped in 38.73s. One full-matrix differential line took 66.87s at load 112 to 89 and compared 30089 pairs: 30087 agreed, 2 were the same exception class, none were an admit against a deny.

An uncached run of the package alone, cv 4544, passed in 365.673s at load 28.5 (701s of CPU). The same tree in the full gate, cv 4547, ran at load 62.5 with no package cached and died at Go's 10 minute timeout: `rt/security` was still in `TestReplayOnWeb` (14s into that test) after the earlier tests had used the rest. `pilots/fact/courtsearch` did run, in 0.367s. The timeout was not raised.

The honest floor of the package is that CPU, about 701s, not the 366s wall. The wall stays under 10 minutes only while the package gets about two cores. The gate also runs `internal/build` (462s in cv 4547) and `internal/translate` (391s), so the security package does not get those cores and the wall exceeds 600s. Overlapping the four Spring lines cuts wall when cores are free. It does not cut the CPU. Cutting pairs does not either: the short list drops three of the four seeded passwords. What gets the package under 10 minutes during the gate, without dropping a check, is fewer CPU-seconds in the tests that ran before `TestReplayOnWeb`. `TestReplay` is the known 143s piece of that. A higher timeout does not. That CPU cut is not in this tree.

The 7 minute floor is still translate's quiet 419s from cv 4341, rounded up. Translate was not re-measured on a quiet machine (379s in cv 4488, 433s in cv 4520). cv 4529 is not a gate of this tree: it ran on an earlier commit, `rt/security` was the only package re-executed, and the other packages were cached. cv 4488 ran `rt/security` in 526s and then failed because `oracle/internal/pgwire` had no pgjdbc jar (`make gate` does not build `oracle-fixture`; a clean worktree fails the same way). cv 4520 ran at load 301: `TestPilot` failed on `docker run: context deadline exceeded`, and the package then hit the 10 minute timeout. The timeout was not raised.

The kill set for the loader is `TestJavapBatchMatchesSingle`. `TestModelProbeEveryMember` fails if a boot starts more than 40 `javap` processes, and if the run does not cover every line. `TestEncodersAgainstSpring` fails if a fixture op count changes or a fixture is missing. `TestPasswordEncoderDifferential` fails if Go admits a password Spring denies, or the reverse. The gate runs `cv -baseline-check` against `cvfile.baseline.json` and prints the tree hash.

Not done, because it is not shown to be free: `TestReplay` (143s) and `TestPilot`'s bcrypt; the pgwire pool's real connect backoff; `internal/translate`; the four T6 faults the oracle still misses (`stale-evict-only-from`, `err-extra-response-header`, `num-float64-arithmetic`, `sec-permit-get-accounts`). The T6 map is the existing one: 31 of 35 seeded faults detected by oracle `de182f5b`, one unjudged because a self-deadlock waits out a 600s timeout. Re-running those variants is hours each and was not repeated.

## Setup cost before HTTP replay (2026-12-16)

cv 4568 sampled the Boot 4.2 HTTP replay. The 26 configurations made
1,211 comparisons and 16 container checks. Bcrypt took 22.55 of the
24.44 sampled CPU seconds. We kept that path and its cost intact.

Two uncached runs of the same four tests measured the work around
Spring. They ran TestLookupScanIsCurrent, TestModelProbeEveryMember,
TestPathPatternDifferential and TestProbeTranslatesAndBuilds under
`/usr/bin/time -p` with GOMAXPROCS=2.

| Run | Revision | User seconds | System seconds | Elapsed seconds |
|---|---|---:|---:|---:|
| cv 4570 | 233e1266 plus the 🎯T21 ledger entry | 152.92 | 18.21 | 83.31 |
| cv 4574 | f513f887 | 66.88 | 11.76 | 41.94 |

The four Boot lines kept 971, 813, 814 and 817 probes, the same 327
refusal rows and 4,000 path pairs per line. The summary lines compared
equal after removing source locations. The second run installed one
classpath per line. Both load and daemon warmth varied. These process
times omit work in a separate Gradle daemon and cannot establish
whole-gate savings. The gate now builds the ledger fixture, runs the
security package explicitly with `-count=1` and reports its tree after
success. 🎯T21 records the independent controls still owed.

## Where else this pays

Do not start these here. The first step is the measurement, not a rewrite.

1. **sqlpipe.** The exhaustive fault tests are 78% of the native suite, and a formal check dropped from 542s to 54s only if the short run kills the same faults. First step: run both checkers on one fixed seed set and diff the kills before the gate switches to the short one.
2. **Jevons gate.** First step: the same cost map from cv history — per-package wall time and time to first failure — then the repeated work inside the slowest package.
3. **Review rounds that took five iterations.** First step: for one such review, list what each round found and which of those findings were already in the diff at round one. Those become a check before the first review. The rounds that found something new stay.
