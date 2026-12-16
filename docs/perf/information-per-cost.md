# Information per unit cost

A change to a build, a test, a design pass or a review is an improvement only when the same faults still surface, and the cost of finding them goes down. Cost is CPU, RAM, disk and wall time. "Same" is a measured set of faults, not a feeling that the new check is as thorough.

## Method

1. **Cost map, before.** Time the real loop: per stage wall time, CPU, and where the seconds are serial. The critical path is the slowest stage that the next stage waits for, not the sum. Note time-to-first-failure, sleeps, polls, and admission waits separately from work.
2. **Information map.** Name the faults the stage is there to catch. Prefer faults already seeded from real bugs. Record which check kills which fault. A stage that kills nothing the others miss is a candidate to drop. A stage that kills something unique is not, however slow it is.
3. **Change one cost.** Batch, cache, isolate, or run the high-information part first. Do not delete a check because it is slow, and do not weaken a failure into a log line.
4. **Re-measure both.** The kill set is identical or larger. The cost is lower, on the same machine, with the load written down. A result that only looks faster because the machine was idle is not a result.
5. **Lock both ratchets.** The kill set becomes a test that fails when a fault starts surviving. The cost becomes a floor (the least the work needs, the critical path) that a later run is measured against. A slower typical time or a higher floor needs a written reason. An unwired check decays.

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

JDK classes were still one process each after that batch (15 to 19 of a boot's processes). Following every JDK method descriptor from `warm` started 16 processes for four fixture classes, because that closure is the whole platform. The walk now fetches the JDK types an application class names, and two rounds of their supertypes, in shared JVMs, and does not follow JDK method descriptors. `TestJavapBatchMatchesSingle` locks that at 4 processes for the fixtures. On the same four-boot probe, Boot 4.2 stayed at 817 probes, 571 built, 218 refused, 395 public members and 42 absent names, with 13 javap processes and 3.4s of javap (it had been 15 processes and 4.0s).

`UseVersion` is process-wide, so the four Spring lines of the encoder differential and of the recorded replay cannot be parallel subtests. Each line is its own process, re-executing the test binary. A child that exits 0 without a `PASS` line for that line fails the parent (`TestLineChildFailsClosed`). Spring Security 7.2.0's `BCryptPasswordEncoder` rejects strengths 3 and 32 and accepts 4 and 10 (measured against `spring-security-crypto-7.2.0.jar`). The differential's default bcrypt stays strength 10 for one password. `bcrypt(4)`, which was already outside the expensive set, keeps the full password matrix. One line of the old differential, at load 112 to 89, took 66.87s and compared 30089 pairs: 30087 agreed, 2 were the same exception class, none were an admit against a deny. After the cut, at load 26 to 29, the four lines overlapped in 54.64s (the children took 49.12s, 51.67s, 54.57s and 54.64s, summing to 210s). Each line compared 29923 pairs: 29921 agreed, the same 2 exception-class pairs, and no admit/deny. The 166 pairs removed were all agreements. Each line still hashed one password at strength 10 (54 match pairs) and kept 2376 `bcrypt(4)` pairs. The recorded replay's op counts are the same map on every line, before and after: hashpw 187, encode 306, matches 2868, upgrade 1064, go-matches 582, and 18 each of the three null ops. One line took 47.69s before, at load 123 to 97. The four lines then overlapped in 38.73s (children 36.49s to 38.73s, summing to 148s).

The whole `rt/security` package then passed in 410.269s at load 26 to 29 (user CPU 689s, max RSS 1.48GB), exit 0, on Go's default 10 minute timeout. The slowest remaining test is `TestReplay` at 142.81s. Inside gate cv 4529, at load 16, the same package ran again in 358.291s. The 7 minute floor is still translate's quiet 419s from cv 4341, rounded up. Translate was not re-measured on a quiet machine this round (379s in cv 4488, 433s in cv 4520).

`make gate` is cv 4529, exit 0. Once it held the capacity pool its admitted run was 6m24s, 0.9 times the 7 minute floor, at load 16. Every package except `rt/security` was Go's test cache of a pass already recorded in this worktree (cv 4488, and cv 4520 for pgwire after `make oracle-fixture`). Two earlier attempts are not that result. cv 4488 ran `rt/security` in 526s and then failed because `oracle/internal/pgwire` had no pgjdbc jar (`make gate` does not build `oracle-fixture`; a clean worktree fails the same way). cv 4520 ran at load 301: `TestPilot` failed on `docker run: context deadline exceeded`, and the package then hit the 10 minute timeout. The timeout was not raised.

The kill set for the loader is `TestJavapBatchMatchesSingle`: a batch parses the same members as one-class `javap` (including a nested class), a missing name does not drop the others, a superclass does not inherit a subclass's chunk, a rewritten `.class` misses the disk cache, and the fixture warm starts 4 javap processes rather than one per class. `TestModelProbeEveryMember` fails if a boot starts more than 40 `javap` processes. `TestEncodersAgainstSpring` fails if a fixture op count changes. `TestPasswordEncoderDifferential` fails if Go admits a password Spring denies, or the reverse, and if the strength-10 case or the strength-4 matrix disappears. The gate runs `cv -baseline-check` against `cvfile.baseline.json`.

Not done, because it is not shown to be free: `TestReplay` (143s) and `TestPilot`'s bcrypt; the pgwire pool's real connect backoff; `internal/translate`; the four T6 faults the oracle still misses (`stale-evict-only-from`, `err-extra-response-header`, `num-float64-arithmetic`, `sec-permit-get-accounts`). The T6 map is the existing one: 31 of 35 seeded faults detected by oracle `de182f5b`, one unjudged because a self-deadlock waits out a 600s timeout. Re-running those variants is hours each and was not repeated.

## Where else this pays

Do not start these here. The first step is the measurement, not a rewrite.

1. **sqlpipe.** The exhaustive fault tests are 78% of the native suite, and a formal check dropped from 542s to 54s only if the short run kills the same faults. First step: run both checkers on one fixed seed set and diff the kills before the gate switches to the short one.
2. **Jevons gate.** First step: the same cost map from cv history — per-package wall time and time to first failure — then the repeated work inside the slowest package.
3. **Review rounds that took five iterations.** First step: for one such review, list what each round found and which of those findings were already in the diff at round one. Those become a check before the first review. The rounds that found something new stay.
