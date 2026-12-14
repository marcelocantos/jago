# Translator repair check (round four findings 1–12, 14, 16)

Independent check of the local translator repair, not a new review. The programs are the round-four reviewer's unmodified Java inputs named by those findings in [translator-review-round4.md](translator-review-round4.md), including the static-qualifier control that review kept from the round-three held21 set. No held-out service, no oracle directory, no JDK 25 run, and findings 13, 15, 17 and 18 were not rerun.

**Measured on JDK 21, one harness run of 43 programs.** The reviewer's [collect.py](translator-round4/collect.py) reports **28 matches, 13 named refusals, 2 wrong outputs, 0 failed builds.** The harness's own counts were 28 `MATCH`, 13 `MISMATCH`, 2 `REFUSED`. Eleven of those harness mismatches are D83 panics, which collect.py reclassifies as refusals because Go's stdout is a prefix of the JVM's and the stderr names `has no evidence and is not modelled (D83)`. The two that stay mismatches are the erased `toArray` generators. Every case translated twice with `determinism=same`. No case failed to build, hung, or panicked with `panic: runtime error:`.

| Outcome | Programs |
|---|---|
| Match | 28. Findings 1, 2, 3, 4, 6, 7, 8, 9 and 10 in full. Finding 11's two lock-class bridges. Finding 16's five `Number` conversions. |
| Named refusal | 13. Nine `ZoneRules` routes, `read_state`, `write_state`, `catch_deny`, and `stats_stream`. Eleven of these are process aborts (exit 2). Two never start a Go process. |
| Wrong output | 2. `typed_generator` and `typed_generator_error`. Both exit 2 with a D87 panic and no stdout. collect.py does not call that text a refusal. |
| Failed build | 0. `char_identifier` and `combining_id` built and matched. |

## What was run

cv job **4121**, label `j42-translator-repair-check`, one recipe `repair-check` with declared `[needs: cpu=2 mem=3G]`. It waited until two CPUs were free, then ran. Started 2026-12-15 10:26:49, ended 10:39:27 (+11). `cv -wait 4121` exited 0. The scratch directory was `/Volumes/Storage/worktrees/jago-j42-translator-repair-check` and was removed after this file was written.

The product copy is commit `a5aaf61009112c7b260b2ca0b10200fb2388634f` plus the working-tree `rt/java` and `internal/translate` at the moment of the snapshot. It was not taken with `git archive`. Blobs of that commit were exported with `git read-tree` and `git checkout-index`. 16,798 files outside the overlay matched that commit's git blob ids. The overlay was then copied from the working tree and checked with `diff -rq`. The job refused to start unless those overlay bytes still hashed to the manifest. After the job, the working tree's `rt/java` and `internal/translate` still hashed to the same manifest.

Commits after `a5aaf610` were left out of the copy. At snapshot time `HEAD` was `71eede9921b1858bb449074c8ac0daaf15037f9e`. After the job, the same overlay bytes, except the untracked one-line `prune.txt`, were committed as `8e2f60269f321ec295c781180583bff2fe664ef7` (`Finish the fourth-round translator repair`). That commit's parent is `c5261189`, not `a5aaf610`. The packages this harness compiles besides the overlay (`internal/frontend`, `internal/model`, `internal/jdk`, `internal/appjar`, `packs`) do not differ between `a5aaf610` and that parent. `rt/web` does, and the harness does not copy it into the generated module. `8e2f6026` also changes `packs/models/jdk-coverage.tsv` (13 rows). The only Go reference to that file is `internal/translate/coverage_test.go`, which `go build` of the harness does not compile, so this run used `a5aaf610`'s copy of the table.

Toolchain, from the job: Temurin `21.0.13.1+2-LTS` at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home` (`java.runtime.version` `21.0.13.1+2-LTS`), Go `go1.27.4 darwin/arm64`. The harness set `GOWORK=off`, `GOMAXPROCS=4` (the round-four command), and `JAVA_HOME` to that JDK. Each JVM stderr begins with the harness's `JAVA_TOOL_OPTIONS` line. The harness compares stdout and exit, not that line.

Commands, in the disposable copy:

```sh
go build -tags jagoreview -o .review/harness ./docs/reviews/translator-round2/harness
sh docs/reviews/translator-round3/cases.sh <inputs> repair
uv run --no-project python docs/reviews/translator-round4/collect.py "$PWD" <scratch>/classified repair
```

The input directory held one unmodified copy of each case. Each file was `cmp`'d with the reviewer's source before the harness ran. SHA-256 list of those inputs: `75a30343d44f7a76df6fbe1ead4dae222ec24a5d1d1fb77a7dbe95a2df90d20e`. SHA-256 of the 808-line overlay manifest: `3084836970c0e85b4e6c04440d85beaabfc422942368214615c37bec2b650829`.

The harness builds the translator from the copy, so the non-test `internal/translate` sources are what translated. It then copies `rt/java` `*.go` except `*_test.go` into the generated module and builds that. These snapshot files were hashed and were not on that path: `internal/translate/coverage_test.go`, `internal/translate/DECISIONS.md`, `internal/translate/README.md`, `internal/translate/testdata/gen/prune.txt` (one newline, untracked), `rt/java/identity_test.go` (untracked).

Files in the overlay whose bytes differ from `a5aaf610`, with SHA-256:

| File | SHA-256 |
|---|---|
| `internal/translate/DECISIONS.md` | `a1aafad2cc75935159871213acce18a0f4da5db6ab871d1f07f4755c6ff308f8` |
| `internal/translate/README.md` | `0c3d41958081e150f710e7cfeff9db53f49e7ee1b1666f2c1d6fed70e853df7a` |
| `internal/translate/build.go` | `e60c0d05eda9ca228d02bd160ecdee8ea81ad00693c54cf0b26c2e5a59cc437a` |
| `internal/translate/coverage_test.go` | `6f379752af747753717af6486398c13b834c93cb0dca5dde76e08197e23ab44e` |
| `internal/translate/expr.go` | `3e525d44c134295314d5e9caaa0b7ce48c1270654347cfbe9943c3663efb062a` |
| `rt/java/array.go` | `dba8bdab669a557fbd0f714fc1c6ddf9400e66a8f798f428770974576e8a1ecf` |
| `rt/java/blocking.go` | `d7d381969dc2203f0438887db8675d6641a5aa0df6572f1c3bbea400a0d72fbd` |
| `rt/java/charset.go` | `bd0a6169573d121f31308580415ef5560f4e0332b5e15c235f5010036a2d1465` |
| `rt/java/chm.go` | `e38d29332578b45f06271b2a8bba5739e5cf487780a810165372867ef9ebdab7` |
| `rt/java/class.go` | `f2de16eb6b43ab065bd0bb1b86bbb4cbbd52e7a1af209be7f7b59b2aace6ab05` |
| `rt/java/collection.go` | `2f38fc4cabc9001ba36546e249b82d4986b8fa54bb597ad971aab39f3d668e5e` |
| `rt/java/concurrent.go` | `54c64b7ef503f77f1ab4d58cd9276cafb7cfe624447f74cde63fa9c176c2d117` |
| `rt/java/cover.go` | `3ab5ee5ccfae4ec2c5bd3c418f69b23b9f79ca5f3aa92b3379a76f557d220643` |
| `rt/java/deque.go` | `15d6dc942d1a5167e67dfa13d541a7c324c0c09cfcc192f21a83162548ad3615` |
| `rt/java/enummap.go` | `29f58b7d681ccbc83dd07048f5efb785dcc54808a6544c1157c64d51e0c20265` |
| `rt/java/executor.go` | `88bee06b809f4f60ee96ff025e388816766cffa82fa9030e95f231e154fef310` |
| `rt/java/hashmap.go` | `507f50a38972e1ac422a8fc2b81027c9dd289f332d3f923d44c2c79def1587ba` |
| `rt/java/hashmap_tree.go` | `cb63c9c42224a22cfdab3c93d2c3d5f3e31ad624cb5daa0f0eed2e4a7f6a32ab` |
| `rt/java/immutable_maps.go` | `a69b6c77deeeeb2eedf16e21918d89fa235589d92288b199488aee350fafa550` |
| `rt/java/list_abstract.go` | `5854878c4f97e64d0bfc6814691f37e372e0c75e3723832fa3f750898e8d0e9d` |
| `rt/java/list_array.go` | `c2dc597ebb0a37c76ad201f950e9659bfdbf9a2ca83111d9def9ffe19bb8390c` |
| `rt/java/list_linked.go` | `a2f5379b6dacaf1a0889ed951d27603750084f7bb7ec4ec3ca744c6b7e50a57b` |
| `rt/java/list_misc.go` | `aac6725c4f8be1525d05ac397da2bf3e39716e43eea46fb9562a98e971ef74f5` |
| `rt/java/map_abstract.go` | `a6ebea26fbe0cf40557e404a767a6715dd016f429486d8eb1342434535feeefb` |
| `rt/java/object.go` | `929c4d6666268d06c43b651601b20f3ecc6668435b925c2ed298abbd53cc5c6f` |
| `rt/java/sequenced.go` | `62b37e733d483db85e828fb64a8daa07365b815923caeda1bb9811bca4c5c219` |
| `rt/java/stream.go` | `9962120475cac20925327cdc0b6344f7a7eb22cbc27c863030dba037388734c0` |
| `rt/java/string.go` | `220707d507e717bdbe42c4d158647f879b90e7640e7ac3d441210ae6b591d631` |
| `rt/java/system.go` | `84b1ea21093503638ebef3a95a81607caaedcf8c5aaa27df56caef9cbb697851` |
| `rt/java/throwable.go` | `f07ff49ea89012b7b92fcf61aad86d951541f650fec29e5843b012aca047d466` |
| `rt/java/treemap.go` | `d0868dda0a7ed7eb30bc8914b5595892f53af9c7676970e2e96b8d57399c7ddf` |
| `rt/java/uri.go` | `202463d0f6c35a8de728592badf43982ba291fe441edda4acd79098a69233d5e` |
| `rt/java/zone.go` | `f70237a1eb8f4bc8141fa0f0d6637398e25b667f876ea8ed0bc9c6842ca135ee` |
| `internal/translate/testdata/gen/prune.txt` (untracked) | `01ba4719c80b6fe911b091a7c05124b64eeece964e09c058ef8f9805daca546b` |
| `rt/java/identity_test.go` (untracked) | `b2ed5870b0b7eac4147eab32e60d049068c87bd1e43a660037024411210c2afe` |

Where a match row below quotes stdout, both sides produced that text and both exited 0. A trailing `\n` is written only when the bytes had one.

## Finding 1 — initialization order

Match, all seven. `simple_new` is `init-failed` (the argument that prints `bill` did not run). `simple_store` is `billinit-failed`. The two sides agree on both, which is the acceptance check.

| Case | Stdout |
|---|---|
| [init_args_order](translator-round4/challenge/init_args_order/Main.java) | `initarg2` |
| [static_write_order](translator-round4/challenge/static_write_order/Main.java) | `arginit` |
| [simple_new](translator-round4/reductions/simple_new/Main.java) | `init-failed` |
| [simple_store](translator-round4/reductions/simple_store/Main.java) | `billinit-failed` |
| [static_call_order](translator-round4/challenge/static_call_order/Main.java) | `arginit2` |
| [static_read_const](translator-round4/challenge/static_read_const/Main.java) | `17\n` |
| [init_static_qualifier](translator-round3/held21/init_static_qualifier/Main.java) | `q3\n4\n` |

## Finding 2 — empty arrays

Match. [array_empty](translator-round4/challenge/array_empty/Main.java) and [array_empty_clone](translator-round4/challenge/array_empty_clone/Main.java) both print `false\n`.

## Finding 3 — capturing lambda identity

Match. [lambda_identity](translator-round4/challenge/lambda_identity/Main.java) prints `false:2:3\n`.

## Finding 4 — negative inner dimension

Match. [nested_negative](translator-round4/challenge/nested_negative/Main.java) prints `java.lang.NegativeArraySizeException: -2\n`.

## Finding 5 — ZoneRules

No JVM match on these nine programs. One is a source diagnostic. The other eight abort at a named D83 panic, exit 2, with empty stdout, so they do not print a fabricated identity string. They also do not throw a Java exception the program can catch. That process shape is the same class of failure as finding 14.

| Case | Class | JVM stdout | Go |
|---|---|---|---|
| [boundary_rules](translator-round4/challenge/boundary_rules/Main.java) | named refusal, exit 2 | `true\n` | `panic: jago: java.time.zone.ZoneRules.equals() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]` |
| [object_print](translator-round4/challenge/object_print/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | same panic for `ZoneRules.toString()` |
| [rules_concat](translator-round4/challenge/rules_concat/Main.java) | named refusal, exit 2 | `zone=ZoneRules[currentStandardOffset=Z]\n` | same panic for `ZoneRules.toString()` |
| [rules_direct](translator-round4/reductions/rules_direct/Main.java) | named refusal, no Go process | `ZoneRules[currentStandardOffset=Z]\n` | main not emitted. Diagnostic: `cases/rules_direct/Main.java:13: unmodelled-member: method java.time.zone.ZoneRules.toString()Ljava/lang/String; has no pack model entry`. The harness's go-exit field is 0 and is not a measured exit. |
| [rules_generic](translator-round4/reductions/rules_generic/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic, as above |
| [rules_hash](translator-round4/reductions/rules_hash/Main.java) | named refusal, exit 2 | `true\n` | `ZoneRules.hashCode()` D83 panic |
| [rules_lambda](translator-round4/reductions/rules_lambda/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |
| [rules_map](translator-round4/reductions/rules_map/Main.java) | named refusal, exit 2 | `ok\n` | `ZoneRules.hashCode()` D83 panic. Go does not print `null`. |
| [rules_ref](translator-round4/reductions/rules_ref/Main.java) | named refusal, exit 2 | `ZoneRules[currentStandardOffset=Z]\n` | `ZoneRules.toString()` D83 panic |

## Finding 6 — factory clock classes

Match. [clock_class](translator-round4/challenge/clock_class/Main.java) prints `java.time.Clock$FixedClock\n`. [window_class](translator-round4/reductions/window_class/Main.java) prints `java.time.Clock$SystemClock\n`.

## Finding 7 — Objects.equals on one reference

Match. [same_equals](translator-round4/challenge/same_equals/Main.java) and [equal_skip](translator-round4/reductions/equal_skip/Main.java) both print `true\n` and exit 0. The override that prints `called` did not run. Round four had Go exiting 1 from `equal_skip` with `IllegalStateException: called`.

## Finding 8 — Unicode identifiers

Match, and both generated packages built. [char_identifier](translator-round4/challenge/char_identifier/Main.java) prints `3\n`. [combining_id](translator-round4/challenge/combining_id/Main.java) prints `4\n`. Round four's Go compiler errors on U+20AC and U+0301 did not recur.

## Finding 9 — dimension reread

Match. [dimensions](translator-round4/reductions/dimensions/Main.java) prints `1\n`.

## Finding 10 — array keys

Match. No panic. [raw_empty_identity](translator-round4/reductions/raw_empty_identity/Main.java) prints `2\n`. [array_key](translator-round4/route-controls/array_key/Main.java) prints `1\n`. [array_key_get](translator-round4/route-controls/array_key_get/Main.java) prints `3\n`.

## Finding 11 — lock classes

The two bridges match the concrete JDK class names. The two state checks do not print `true`. They abort on the lock's `toString`, exit 2. The accessor itself was admitted; the stop is the `toString` override, at run time, not a source refusal of `readLock` or `writeLock`.

| Case | Class | JVM stdout | Go |
|---|---|---|---|
| [readlock_bridge](translator-round4/reductions/readlock_bridge/Main.java) | match | `java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock\n` | same |
| [writelock_bridge](translator-round4/reductions/writelock_bridge/Main.java) | match | `java.util.concurrent.locks.ReentrantReadWriteLock$WriteLock\n` | same |
| [read_state](translator-round4/route-controls/read_state/Main.java) | named refusal, exit 2 | `true\n` | `panic: jago: java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock.toString() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]` |
| [write_state](translator-round4/route-controls/write_state/Main.java) | named refusal, exit 2 | `true\n` | the same panic for `WriteLock.toString()` |

## Finding 12 — erased array generator

Wrong output. Neither program gets a translator diagnostic. Neither prints the JVM result. Both exit 2. collect.py leaves both as `MISMATCH` because the panic text is not `jago: not translated:` and is not the D83 sentence its refusal rule looks for.

| Case | JVM stdout | Go stderr, exit 2, empty stdout |
|---|---|---|
| [typed_generator](translator-round4/reductions/typed_generator/Main.java) | `[Ljava.lang.String;\n` | `panic: jago: toArray(IntFunction) returning [Ljava.lang.String; through an erased array type is not supported (D87) [recovered, repanicked]` |
| [typed_generator_error](translator-round4/reductions/typed_generator_error/Main.java) | `java.lang.ArrayStoreException: java.lang.Integer\n` | the same D87 panic. The JVM's caught `ArrayStoreException` is not reproduced. |

## Finding 14 — D83 and catch (Throwable)

Named refusal, and the process still aborts. [catch_deny](translator-round4/challenge/catch_deny/Main.java) on the JVM prints `value=java.util.concurrent.CountDownLatch@6d06d69c[Count = 1]\n` (the `@6d06d69c` is that JVM run's identity text). Go prints nothing and exits 2:

`panic: jago: java.util.concurrent.CountDownLatch.toString() has no evidence and is not modelled (D83); the program reached it through dynamic dispatch [recovered, repanicked]`

`catch (Throwable)` did not catch it. Round four's observation, a stop before the latch text with an uncatchable failure, still holds on this program. The panic text now names D83; the exit status is still 2.

## Finding 16 — AtomicLong as a Number

The five `Number` conversions match, including the two round four reported as `ClassCastException`. `stats_stream` is still a translation-time named refusal, as round four recorded, and no Go process runs.

| Case | Class | Stdout |
|---|---|---|
| [atomic_parent](translator-round4/route-controls/atomic_parent/Main.java) | match | `-3.0:-3:4.000000001E9:4000000001\n` |
| [atomic_long_long](translator-round4/parent-values/atomic_long_long/Main.java) | match | `4\n` |
| [atomic_int_long](translator-round4/parent-values/atomic_int_long/Main.java) | match | `4\n` |
| [atomic_int_double](translator-round4/parent-values/atomic_int_double/Main.java) | match | `4.0\n` |
| [atomic_long_double](translator-round4/parent-values/atomic_long_double/Main.java) | match | `4.0\n` |
| [stats_stream](translator-round4/parent-values/stats_stream/Main.java) | named refusal, no Go process | JVM `2:14\n`. Diagnostic: `cases/stats_stream/Main.java:13: unsupported-construct: conversion: a conversion from Ljava/util/IntSummaryStatistics; to Ljava/util/function/IntConsumer;`. Main not emitted. |

## What this run does not decide

The 28 matches are stdout and exit on these programs only. A D83 panic counted above as a named refusal stops the process with exit 2; it is not a catchable Java exception and, except `rules_direct` and `stats_stream`, it is not a source diagnostic. Finding 12's two programs are still wrong outputs. Nothing here reran the member-evidence gate, the seed generators, JDK 25, or a service.
