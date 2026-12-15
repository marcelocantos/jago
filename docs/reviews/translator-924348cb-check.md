# Translator check of 924348cb (the same 43 round-four programs)

Independent check of commit `924348cbd466c028c0495966819db755540b2600` on the programs named in [translator-repair-check.md](translator-repair-check.md). The classifier is that check's unmodified [collect.py](translator-round4/collect.py). No fifth review, no new cases, no oracle directory, no JDK 25 run, and no edit to the product or to the frozen inputs.

**Measured on JDK 21, one harness run of 43 programs.** collect.py reports **28 matches and 15 named refusals.** It prints no other class. The harness's own counts are 28 `MATCH`, 11 `MISMATCH`, 4 `REFUSED`, and no failed build, hang, or `panic: runtime error:`. Eleven of the harness mismatches are the same D83 panics as the previous check. collect.py reclassifies those eleven as refusals because Go's stdout is a prefix of the JVM's and the stderr names `has no evidence and is not modelled (D83)`. The other two harness refusals are the previous source refusals `rules_direct` and `stats_stream`. The two programs that were wrong outputs, `typed_generator` and `typed_generator_error`, are now harness `REFUSED` as well: main is not emitted, and the diagnostic is issued at translation. Every case translated twice with `determinism=same`.

| Outcome | Programs |
|---|---|
| Match | 28. The same 28 as the previous check, with the same stdout on both sides. |
| Named refusal | 15. The previous 13, unchanged, plus `typed_generator` and `typed_generator_error`. |
| Wrong output | 0. |
| Failed build | 0. |

## Objections

None to the classification. The 28 matches still match. The 13 named refusals still refuse, with the same panic or source diagnostic. The two erased array generators are rejected before a Go process exists.

One procedure note, which is not a difference in those programs. The previous check built the harness with `go build -tags jagoreview -o .review/harness ./docs/reviews/translator-round2/harness` from the product module. On this commit that command fails: `60cf91e5` (an ancestor of `924348cb`) keeps the harness in the `docs/reviews` module, and that module has no `go.sum`. The run built the same package, with the same tag, from that module:

```sh
cd docs/reviews
go build -mod=mod -tags jagoreview -o "$PRODUCT/.review/harness" ./translator-round2/harness
```

`-mod=mod` wrote `docs/reviews/go.sum` only in the scratch copy. The harness sources were not edited. The product module's `go.sum` was not replaced. cv jobs **4146** and **4149** are those two failed invocations (exit 1). They recorded no classification.

## What was run

cv job **4150**, label `j42-translator-924348cb-check`, recipe `repair-check` with `[pool: default] [needs: cpu=2 mem=3G]`. Created 2026-12-15T20:07:05.37405+11:00, finished 2026-12-15T20:07:47.950036+11:00, exit 0. `cv -wait` exited 0. This attempt's log does not contain a capacity wait. The scratch directory was `/Volumes/Storage/worktrees/jago-924348cb-check` and was removed after this file was written. `GOCACHE`, `GOMODCACHE`, and `GOTMPDIR` were directories under that scratch path.

The measured tree is commit `924348cb`, exported with `git read-tree` and `git checkout-index` into a separate index. `git write-tree` of that index was `8c3e4382e9701b7f3da70b97508568944016a727`, which is `924348cb^{tree}`. `git hash-object` of the exported `internal/translate/call.go` was `67be178ba1467e037ff601282d033784ec497b6f` before the run and the same after it, equal to `924348cb:internal/translate/call.go`.

The writable checkout's `HEAD` is `3e1df966cecf3a7f0c80df0d96514ea15c40426c`, which contains `924348cb`. `git diff --name-only 924348cb HEAD` names only `docs/judgement-calls.md` and `docs/roles.md`. `git diff --name-only 924348cb HEAD -- internal rt packs go.mod go.sum '*.go'` is empty. Those two documentation files were not in the exported tree.

Toolchain, from the job: Temurin `21.0.13.1+2-LTS` at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home` (`java.runtime.version` `21.0.13.1+2-LTS`), Go `go1.27.4 darwin/arm64`. The job set `GOWORK=off`, `GOMAXPROCS=4`, and `JAVA_HOME` to that JDK. Each JVM stderr begins with the harness's `JAVA_TOOL_OPTIONS` line. The harness compares stdout and exit, not that line.

The 43 input directories were copied from this commit's `docs/reviews` tree and `cmp`'d against those files before the harness ran. There are 43 files, each a `Main.java`. `git diff --name-only a5aaf610 924348cb` is empty for `docs/reviews/translator-round4`, `docs/reviews/translator-round3/held21/init_static_qualifier`, the harness, `cases.sh`, and `collect.py`. SHA-256 of the sorted `sha256  relative-path` list is `3d57aa984b7ed2872fef0d18bad3fe373b4189908eeca737bd691b8af93d8a9d`. That digest is this list's digest. It is not the previous check's `75a30343…` value; that preimage is not in the earlier write-up.

Commands, in the scratch copy, after the module build above:

```sh
sh docs/reviews/translator-round3/cases.sh <inputs> repair
uv run --no-project python docs/reviews/translator-round4/collect.py "$PWD" <scratch>/classified repair
```

Where a match row quotes stdout, both sides produced that text and both exited 0. The bytes include a trailing newline only where one is written below.

## The two generators

Both are named refusals at translation. The harness outcome is `REFUSED`, the note is `main not emitted`, `determinism` is `same`, and one diagnostic is recorded. `not_emitted` is `cases/<name>/Main.main([Ljava/lang/String;)V`. Go stdout and Go stderr are empty. The harness's go-exit field is 0 and is not a measured exit, the same field the previous check reported for `rules_direct` and `stats_stream`. There is no D87 panic and no Go process.

| Case | JVM stdout | Diagnostic |
|---|---|---|
| [typed_generator](translator-round4/reductions/typed_generator/Main.java) | `[Ljava.lang.String;\n` | `cases/typed_generator/Main.java:13: unsupported-construct: array-generator: raw IntFunction loses the component type of toArray (D87)` |
| [typed_generator_error](translator-round4/reductions/typed_generator_error/Main.java) | `java.lang.ArrayStoreException: java.lang.Integer\n` | `cases/typed_generator_error/Main.java:13: unsupported-construct: array-generator: raw IntFunction loses the component type of toArray (D87)` |

The JVM still prints the array class and the caught `ArrayStoreException`. Go does not reproduce either string, because main is not emitted.

## Matches (28)

| Case | Stdout |
|---|---|
| [init_args_order](translator-round4/challenge/init_args_order/Main.java) | `initarg2` |
| [static_write_order](translator-round4/challenge/static_write_order/Main.java) | `arginit` |
| [simple_new](translator-round4/reductions/simple_new/Main.java) | `init-failed` |
| [simple_store](translator-round4/reductions/simple_store/Main.java) | `billinit-failed` |
| [static_call_order](translator-round4/challenge/static_call_order/Main.java) | `arginit2` |
| [static_read_const](translator-round4/challenge/static_read_const/Main.java) | `17\n` |
| [init_static_qualifier](translator-round3/held21/init_static_qualifier/Main.java) | `q3\n4\n` |
| [array_empty](translator-round4/challenge/array_empty/Main.java) | `false\n` |
| [array_empty_clone](translator-round4/challenge/array_empty_clone/Main.java) | `false\n` |
| [lambda_identity](translator-round4/challenge/lambda_identity/Main.java) | `false:2:3\n` |
| [nested_negative](translator-round4/challenge/nested_negative/Main.java) | `java.lang.NegativeArraySizeException: -2\n` |
| [clock_class](translator-round4/challenge/clock_class/Main.java) | `java.time.Clock$FixedClock\n` |
| [window_class](translator-round4/reductions/window_class/Main.java) | `java.time.Clock$SystemClock\n` |
| [same_equals](translator-round4/challenge/same_equals/Main.java) | `true\n` |
| [equal_skip](translator-round4/reductions/equal_skip/Main.java) | `true\n` |
| [char_identifier](translator-round4/challenge/char_identifier/Main.java) | `3\n` |
| [combining_id](translator-round4/challenge/combining_id/Main.java) | `4\n` |
| [dimensions](translator-round4/reductions/dimensions/Main.java) | `1\n` |
| [raw_empty_identity](translator-round4/reductions/raw_empty_identity/Main.java) | `2\n` |
| [array_key](translator-round4/route-controls/array_key/Main.java) | `1\n` |
| [array_key_get](translator-round4/route-controls/array_key_get/Main.java) | `3\n` |
| [readlock_bridge](translator-round4/reductions/readlock_bridge/Main.java) | `java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock\n` |
| [writelock_bridge](translator-round4/reductions/writelock_bridge/Main.java) | `java.util.concurrent.locks.ReentrantReadWriteLock$WriteLock\n` |
| [atomic_parent](translator-round4/route-controls/atomic_parent/Main.java) | `-3.0:-3:4.000000001E9:4000000001\n` |
| [atomic_long_long](translator-round4/parent-values/atomic_long_long/Main.java) | `4\n` |
| [atomic_int_long](translator-round4/parent-values/atomic_int_long/Main.java) | `4\n` |
| [atomic_int_double](translator-round4/parent-values/atomic_int_double/Main.java) | `4.0\n` |
| [atomic_long_double](translator-round4/parent-values/atomic_long_double/Main.java) | `4.0\n` |

## Named refusals that were already refusals (13)

Eleven abort at the same D83 panic, exit 2, with empty Go stdout. Two never start a Go process. The JVM stdout below is this run.

| Case | Class | JVM stdout | Go |
|---|---|---|---|
| [boundary_rules](translator-round4/challenge/boundary_rules/Main.java) | named refusal, exit 2 | `true\n` | `panic: jago: java.time.zone.ZoneRules.equals() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]` |
| [object_print](translator-round4/challenge/object_print/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic, same sentence |
| [rules_concat](translator-round4/challenge/rules_concat/Main.java) | named refusal, exit 2 | `zone=ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |
| [rules_direct](translator-round4/reductions/rules_direct/Main.java) | named refusal, no Go process | `ZoneRules[currentStandardOffset=Z]\n` | `cases/rules_direct/Main.java:13: unmodelled-member: method java.time.zone.ZoneRules.toString()Ljava/lang/String; has no pack model entry` |
| [rules_generic](translator-round4/reductions/rules_generic/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |
| [rules_hash](translator-round4/reductions/rules_hash/Main.java) | named refusal, exit 2 | `true\n` | `ZoneRules.hashCode()` D83 panic |
| [rules_lambda](translator-round4/reductions/rules_lambda/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |
| [rules_map](translator-round4/reductions/rules_map/Main.java) | named refusal, exit 2 | `ok\n` | `ZoneRules.hashCode()` D83 panic. Go stdout is empty. |
| [rules_ref](translator-round4/reductions/rules_ref/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |
| [read_state](translator-round4/route-controls/read_state/Main.java) | named refusal, exit 2 | `true\n` | `panic: jago: java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock.toString() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]` |
| [write_state](translator-round4/route-controls/write_state/Main.java) | named refusal, exit 2 | `true\n` | the same panic for `WriteLock.toString()` |
| [catch_deny](translator-round4/challenge/catch_deny/Main.java) | named refusal, exit 2 | `value=java.util.concurrent.CountDownLatch@6d06d69c[Count = 1]\n` | `panic: jago: java.util.concurrent.CountDownLatch.toString() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]` |
| [stats_stream](translator-round4/parent-values/stats_stream/Main.java) | named refusal, no Go process | `2:14\n` | `cases/stats_stream/Main.java:13: unsupported-construct: conversion: a conversion from Ljava/util/IntSummaryStatistics; to Ljava/util/function/IntConsumer;` |

## What this run does not decide

The 28 matches are stdout and exit on these programs only. A D83 panic counted above as a named refusal stops the process with exit 2. It is not a catchable Java exception. Nothing here reran the member-evidence gate, the seed generators, JDK 25, or a service.
