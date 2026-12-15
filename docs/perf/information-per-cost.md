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

The kill set for the loader is `TestJavapBatchMatchesSingle`: a batch parses the same members as one-class `javap` (including a nested class), a missing name does not drop the others, a superclass does not inherit a subclass's chunk, and a rewritten `.class` misses the disk cache. `TestModelProbeEveryMember` fails if a boot starts more than 40 `javap` processes. The gate runs `cv -baseline-check` against `cvfile.baseline.json`. The floor there is 7 minutes, translate's quiet 419s rounded up, which is what the gate's wall clock should be once security's `javap` is no longer it. A loaded full-package run (load 523–346) still died at Go's 10 minute timeout, 600.5s, inside Boot 4.1's `javap` with the probe only 55s old. The tests ahead of it in lexical order, the encoder differential and the recorded encoder replay, had used the rest. Those are real bcrypt checks. Raising the timeout does not make them cheaper, and `UseVersion` is process-wide, so the four lines cannot run as parallel subtests.

Not done, because it is not shown to be free: that encoder work; TestPilot's bcrypt and the pgwire pool's real connect backoff; `internal/translate`; the four T6 faults the oracle still misses (`stale-evict-only-from`, `err-extra-response-header`, `num-float64-arithmetic`, `sec-permit-get-accounts`). The T6 map is the existing one: 31 of 35 seeded faults detected by oracle `de182f5b`, one unjudged because a self-deadlock waits out a 600s timeout. Re-running those variants is hours each and was not repeated. A full `make gate` after this change was not run: at this load it would spend ten minutes to die in the same encoder tests, and the default pool was already holding other jobs.

## Where else this pays

Do not start these here. The first step is the measurement, not a rewrite.

1. **sqlpipe.** The exhaustive fault tests are 78% of the native suite, and a formal check dropped from 542s to 54s only if the short run kills the same faults. First step: run both checkers on one fixed seed set and diff the kills before the gate switches to the short one.
2. **Jevons gate.** First step: the same cost map from cv history — per-package wall time and time to first failure — then the repeated work inside the slowest package.
3. **Review rounds that took five iterations.** First step: for one such review, list what each round found and which of those findings were already in the diff at round one. Those become a check before the first review. The rounds that found something new stay.
