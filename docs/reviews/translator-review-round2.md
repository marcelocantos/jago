# Translator review, round 2

Reviewer: Grok 4.7. The authors of the piece are Claude Fable 5.2 and, for the rework, Claude Sonnet 5.5. Round 1 was Gemini 4 Neon. This review did not change the translator.

Subject: commit `97015d2a` (tree measured in a locked worktree). JDK: Temurin 21.0.13.1+2, arm64. Line numbers below are from that commit.

## Verdict

**REJECT.**

The rework fixes the round-1 defects it set out to fix: qualified super compiles, string `==` is refused instead of compared by value, erased casts that this round could reach throw, shell class literals and lambdas are diagnosed, `ISO_DATE` keeps the offset, `ofPattern` is SMART, `%E`/`%G` of non-finite values match, ligatures and final sigma match, a second `NoClassDefFoundError` carries its cause, and a native-method diagnostic names a real line. `Math.pow`, `log10`, `exp`, `tan` and `cbrt` matched the JVM's `Math` on the inputs round 1 had seen diverge.

What is still emitted and still disagrees with the JVM, with no diagnostic, is enough to reject:

- Initialising a class does not initialise a superinterface that declares a default method (`r2_clinit_order`).
- `String[].class` is not an array class (`r2_model_lang`).
- `Arrays.asList("p", "q")` accepts `set` of an `Integer` (`r2_col_aslist_mut`). Documented residue. They can give the varargs array the elements' type, or refuse that call.
- A `subList` iterator does not fail-fast when the root list changes (`r2_col_failfast`).
- `subList` of `subList` throws `ConcurrentModificationException` on `add` (`r2_col_sublist_nest`). The JVM inserts. Documented as "not written through"; the measured behaviour is an uncaught exception and exit 1.
- `String.format("%x", BigInteger)` throws `IllegalFormatConversionException` (`r2_fmt_flags`).
- `String.format("%c", -1)` and `"%c"` of `Integer.MAX_VALUE` return success (`r2_fmt_index_bad`).
- `String.format("%s", formattable)` prints `toString` (`r2_fmt_formattable`).
- A constant pattern with an optional section or an unmodelled letter runs and throws `UnsupportedOperationException` (`r2_time_pattern_opt`). The pattern is a constant. Refuse it at translation, as `ZoneId.of("Europe/Paris")` is refused, or implement it.
- `new ReentrantLock(true)`, `new ReentrantReadWriteLock(true)` and `new Semaphore(n, true)` still drop the boolean (`jdk-concurrent.yaml`). That is a silent difference they can refuse.
- No-argument `toLowerCase` / `toUpperCase` ignore a Turkish (and az, lt) default locale. Measured on the JVM. The method is `java.StringToLowerCase` with no locale argument.

`List.copyOf(null)` prints a shorter `NullPointerException` message (`r2_col_listof_copyof`). Fix the message or name it. A `ConcurrentHashMap` iterator that is live during `put` took 2 steps here and 3 on the JVM (`r2_cc_chm`); the final keys matched. Name that as weakly consistent, or match one JVM. Neither of those two, alone, is the reason for the verdict.

## Counts

69 held-out programs. The harness's first labels included 6 `BUILD_FAILURE`s. Rebuilt one at a time, all six compile. Those errors were a shared build-cache race (`package … is not in std`, missing cache files), not rejected Go. Corrected counts:

| Outcome | Count | Names |
| --- | --- | --- |
| MATCH | 39 | `r2_arr_fill_sort_search`, `r2_case_special`, `r2_cc_cf`, `r2_cc_exec`, `r2_cc_interrupt`, `r2_cc_latch`, `r2_cc_lock`, `r2_cc_sync_volatile`, `r2_cc_threadlocal`, `r2_clinit_cycle_fail`, `r2_col_map_views`, `r2_col_nav_windows`, `r2_col_unmod`, `r2_eq_app_positions`, `r2_eq_boxes_enums_records`, `r2_eq_constants_null`, `r2_eq_generic_bound`, `r2_erasure_bridge`, `r2_erasure_lambda_ref_cond`, `r2_erasure_polluted`, `r2_erasure_wildcard_raw`, `r2_f1_class_super`, `r2_f1_iface_chain`, `r2_f1_iface_diamond_args`, `r2_fmt_specials`, `r2_math_other`, `r2_model_conc_stream`, `r2_model_time_math`, `r2_model_util`, `r2_svc_builder`, `r2_svc_exceptions`, `r2_svc_layered`, `r2_svc_money`, `r2_svc_sealed`, `r2_svc_streams`, `r2_svc_uuid_text`, `r2_time_duration`, `r2_time_iso`, `r2_time_smart` |
| REFUSED | 17 | `r2_arr_arraycopy`, `r2_arr_clone_multi`, `r2_arr_covariance_refuse`, `r2_case_locale`, `r2_cc_timer_phaser`, `r2_diag_twenty`, `r2_eq_lookthrough`, `r2_eq_string_sites`, `r2_erasure_generic_array`, `r2_erasure_intersection`, `r2_f12_native`, `r2_f4_shell`, `r2_pattern_refuse`, `r2_svc_parallel`, `r2_time_zone_const`, `r2_time_zone_runtime`, `r2_varargs_app_refuse` |
| MISMATCH | 13 | `r2_cc_chm`, `r2_clinit_order`, `r2_col_aslist_mut`, `r2_col_failfast`, `r2_col_listof_copyof`, `r2_col_sublist_nest`, `r2_erasure_varargs_heap`, `r2_fmt_flags`, `r2_fmt_formattable`, `r2_fmt_index_bad`, `r2_math_sin_cos`, `r2_model_lang`, `r2_time_pattern_opt` |
| BUILD_FAILURE | 0 | after the sequential rebuild |
| CRASH | 0 | |
| HANG | 0 | |

`results.json` still has the harness's first label for the six cache failures (`BUILD_FAILURE`) and for `r2_erasure_intersection` (`MISMATCH`). This table is the corrected one. Determinism: all 69 translated twice, file bytes and diagnostic text identical.

`r2_erasure_intersection` is a refusal that the harness called a mismatch because `main` calls the stub and the panic's stdout is empty. The diagnostic names `CharSequence.subSequence` at `Main.java:6`.

## 1. What was run

Measured.

- `cv` 1178 `review-translate-r2-vettest`, exit 0. `GOWORK=off go vet ./internal/translate/... ./rt/java/...` and `GOWORK=off go test -count=1 ./internal/translate/... ./rt/java/...`. `ok` translate 545.128s, `ok` rt/java 66.212s.
- `cv` 1197 `review-translate-r2-rerecord`, exit 0. Recorder: "15 cases recorded, 0 changed". Names: `iface_super_diamond`, `identity_refusals`, `erasure_casts`, `toarray_fidelity`, `format_special_values`, `string_case_mapping`, `math_fdlibm`, `time_formatter_smart`, `time_iso_years`, `time_zone_ids`, `class_init_failure`, `views_writethrough`, `array_identity`, `enummap_put`, `iterators_views_reviewer`. The worktree's `expected.txt` files were unmodified.
- `cv` 1204 `review-translate-r2-heldout`, exit 0. Harness `docs/reviews/translator-round2/harness/main.go` (`//go:build jagoreview`), compiled inside the frozen module as `./reviewrun` so it can import `internal/`. `Translate` was called twice per case. JVM and Go stdout and exit status compared. Work directory: `/Volumes/Storage/worktrees/jago-review-translate-r2-work` (removed after the review). Outputs: `docs/reviews/translator-round2/out/`.
- The six cache failures were then `go build` one package at a time and run. All six compiled. Their corrected outcomes are in the table.
- Separate JVM runs, not translated: `toLowerCase`/`toUpperCase` under `-Duser.language=tr`, and `getStackTrace().length`. Commands are in `docs/reviews/translator-round2/COMMANDS.md`.

The 69 programs were listed in `PRERUN.md` and compiled with `javac` before any translation. Sources were not edited after that. Three `javac` errors and a handful of unmodelled calls (`Instant.MIN`, `CHM.forEach(long)`, `CyclicBarrier.getNumberWaiting`, `getResolverStyle`) were removed while authoring, before the translator ran. That is disclosed so it is not mistaken for tuning to a result.

## 2. Round 1 findings

`FIXED` here means the round-1 program still matches (re-record, where this round re-recorded it) and at least two new variations in this corpus match. `REFUSED` means a diagnostic with a file and a non-zero line.

| Id | Verdict | Evidence |
| --- | --- | --- |
| F1 | FIXED | `iface_super_diamond` re-recorded, 0 bytes changed. New: `r2_f1_iface_chain`, `r2_f1_iface_diamond_args`, `r2_f1_class_super` all MATCH. |
| F2 | REFUSED | String identity through `Object` is a `string-identity` diagnostic, not value equality. `r2_eq_string_sites` (field, array element, method result, type variable, wildcard, ternary, `if`, index, static field): 9 diagnostics, lines 10–33, `main` prints `sites-host` as the JVM does. `r2_eq_lookthrough` refuses `fromString` (line 27) and the called `Integer` comparisons MATCH (`false true` for 200, `true` for 3). Legitimate reference equality MATCH: `r2_eq_app_positions`, `r2_eq_boxes_enums_records`, `r2_eq_constants_null`, `r2_eq_generic_bound`. |
| F3 | FIXED | `erasure_casts` re-recorded unchanged. New MATCH: `r2_erasure_polluted`, `r2_erasure_wildcard_raw`, `r2_erasure_bridge`, `r2_erasure_lambda_ref_cond`. `r2_erasure_generic_array` is REFUSED (`array-covariance` at lines 17, 20, 26), which is D37, not a dropped `ClassCastException`. |
| F4 | REFUSED | `r2_f4_shell` with only `Main` requested. Diagnostics: line 9 class literal, line 11 lambda, line 13 `Shell.stat()`. `main` prints `host`. |
| F5 | REGRESSION ONLY | `toarray_fidelity` re-recorded, 0 bytes changed. This round has no new `toArray` terminator program. Not marked NOT FIXED. The independent bar (two unseen variations) was not met. |
| F6 | FIXED | `time_iso_years` re-recorded unchanged. `r2_time_iso` MATCH: `ISO_DATE` formats an offset, `BASIC_ISO_DATE` parses `Z`, `ISO_LOCAL_DATE` rejects an offset. |
| F7 | FIXED | `time_formatter_smart` re-recorded unchanged. `r2_time_smart` MATCH, including `2023-02-29` and `2024-04-31` under `ofPattern`, and `ISO_LOCAL_DATE` rejecting `2023-02-29`. |
| F8 | REGRESSION ONLY | Same as F5: `toarray_fidelity` unchanged. No new `IntFunction` generator program. |
| F9 | FIXED | `format_special_values` re-recorded unchanged. `r2_fmt_specials` MATCH: `%E`/`%G`/`%A`/`%e`/`%g`/`%a` of NaN and infinities, `%f` of a `float` beside `Float.toString`, `String.valueOf(char[])`. |
| F10 | FIXED | `string_case_mapping` re-recorded unchanged. `r2_case_special` MATCH: `ΟΣ-ΟΣ`, `ﬁ ﬂ ﬀ ﬃ ﬄ`, `ß`, sigma in several positions, a supplementary character, `equalsIgnoreCase`, `compareToIgnoreCase`, `regionMatches`. Explicit `Locale` is REFUSED (`r2_case_locale`), which is the model, not a wrong mapping. |
| F11 | FIXED | `class_init_failure` re-recorded unchanged. `r2_clinit_cycle_fail` MATCH, including `second java.lang.NoClassDefFoundError>java.lang.ExceptionInInitializerError` and the same shape for an interface. |
| F12 | REFUSED | `r2_f12_native`: `Main.java:8: unsupported-construct: native method`. Line 8 is `static native int nat(int x);`. Not line 0. |
| K1 | FIXED for a real array; residue remains | `asList(arr).set`, the array write-back, `replaceAll` and `Collections.sort` MATCH in `r2_col_aslist_mut` (first four lines). The varargs-literal residue does not: see that mismatch. |
| K2 | FIXED | `views_writethrough` and `iterators_views_reviewer` re-recorded unchanged. `r2_col_nav_windows` and `r2_col_map_views` MATCH (`headSet`/`tailSet`/`descendingMap`/`navigableKeySet`, `keySet`/`values`/`entrySet` removal and `setValue`). |
| K3 | REFUSED, plus a named loud failure | `r2_arr_covariance_refuse` and `r2_varargs_app_refuse` and `r2_diag_twenty` `dCov` are `array-covariance` diagnostics. The cast through `Object` is the D37 runtime `UnsupportedOperationException` (`r2_erasure_varargs_heap`), not a silent copy. |
| K4 | REFUSED for a constant | `time_zone_ids` re-recorded unchanged. `r2_time_zone_const` and `dZone`: `Main.java:8` and `:24`, `time-zone`, `ZoneId.of("Europe/Paris")`. A non-constant id was not measured on its own: `r2_time_zone_runtime` also contains the constant `"Not/AZone"`, so the whole `main` is refused at line 20. |
| K5 | FIXED except `sin`/`cos` | `r2_math_other` MATCH against the JVM's `Math` and `StrictMath` for `pow(10,-3.5)`, `pow(E,2.5)`, `pow(1.23456,7.89)`, `pow(1.0001,10000)`, `log10(0.1)`, `exp(1)`, `tan(1)`, `cbrt(-8)`, `log`, `asin`, `acos`, `atan2`, `sinh`, `hypot`, `expm1`, `log1p`. `sin`/`cos` remain the named 1 ulp limit (`r2_math_sin_cos`). |
| K6 | NAMED LIMIT, not accepted | Both `Semaphore` constructors are `java.NewSemaphore($0)`. Both `ReentrantLock` constructors are `java.NewReentrantLock()`. Both `ReentrantReadWriteLock` constructors are `java.NewReentrantReadWriteLock()`. The boolean is discarded and nothing is diagnosed. Judgement (b): refuse the fair constructors, or implement fairness. |

## 3. Mismatches, by severity

Stdout files are under `docs/reviews/translator-round2/out/<name>/`. JVM exit is 0 and Go exit is 0 unless noted.

### r2_clinit_order

Initialising `C`, which implements `IB extends IA` where `IA` declares a default method, does not run `IA`'s static initialiser.

```java
interface IA { int A = Log.mark("IA"); default String d() { return "ia"; } }
interface IB extends IA { int B = Log.mark("IB"); }
static class C implements IB { static int Ck = Log.mark("C"); }
// main prints Const (no clinit), NotConst, IB.B, then C.Ck and new C().d()
```

JVM: `class 1 ia log=NOT IB IA C`. Go: `class 1 ia log=NOT IB C`. The first three lines match, so a constant variable does not trigger `<clinit>`, a non-constant `static final` does, and initialising `IB` does not by itself initialise `IA` on either runtime. The miss is `C`'s initialisation. Sourced: `internal/translate/class.go` writes the superclass `_clinit()` only (`class.go` around the `for k := c.super` loop) and does not initialise superinterfaces that declare default methods. JLS 12.4 says that initialising a class initialises those interfaces. Measured difference; the JLS citation is the reviewer's reading of why the JVM printed `IA`.

### r2_model_lang

`String[].class` is wrong. Every other line of this program matches (strip, repeat, isBlank, substring, `numberOfLeadingZeros`, `bitCount`, `floorDiv`, `addExact`, `isFinite`, `digit`, `StringBuilder.insert`/`delete`, `isEnum`, `startsWith`, `endsWith`, `indexOf`, `replace`).

JVM: `cls true String[] false`. Go: `cls false String; false`.

Sourced: `classLiteral` calls `java.JDKClass(arrayClassName(t))`. `arrayClassName` returns the descriptor `[Ljava.lang.String;`. `JDKClass` always registers `KindClass`, and `simple` is the tail after the last `.`, which is `String;`. `IsArray` is `kind == KindArray`. `GetSimpleName` returns `simple`.

### r2_col_sublist_nest

`set` through a nested `subList` matches (`after-set [a, b, C, d, e] | [b, C, d] | [C, d]`). `s2.add("X")` then throws an uncaught `ConcurrentModificationException` (Go exit 1, no further stdout).

JVM:

```
after-add [a, b, C, d, X, e] | [b, C, d, X] | [C, d, X]
remove java.util.ConcurrentModificationException root=[a, C, d, X, e]
```

D36's residue says a structural change through the inner view is not written through. The measurement is a thrown exception, which is worse than that residue, and the JVM's add is visible on the root. Judgement (b).

### r2_col_failfast

JVM: `view java.util.ConcurrentModificationException`. Go: `view ok`. The root iterator, the fresh iterator and `Iterator.remove` match (`root …`, `fresh b`, `removed [c, d, e]`). A `subList` iterator must notice a structural change of the backing list. Not the nested-subList residue.

### r2_col_aslist_mut

The first four lines match, including write-through of `set`, a write to the array, `replaceAll` and `sort`. Then:

```java
List raw = Arrays.asList("p", "q");
raw.set(0, Integer.valueOf(1));
```

JVM: `java.lang.ArrayStoreException` and the element stays `p`. Go: `ok` and the element is `1`. This is the D36 varargs-literal residue (the backing array is `Object[]` here and `String[]` on the JVM). Judgement (b): the call is a compile-time constant shape; use the element type or refuse the call.

### r2_fmt_formattable

```java
static class F implements Formattable {
    public void formatTo(Formatter fmt, int flags, int width, int precision) { fmt.format("FMT"); }
    public String toString() { return "TS"; }
}
String.format("%s", new F());
String.format("%S", new F());
```

JVM: `FMT` / `FMT`. Go: `TS` / `TS`. Diagnostics, both on `formatTo`, not on the `format` call: `Formatter` has no model entry, and `Formatter.format` has no member entry (`Main.java:9` and `:10`). The format call is translated and prints `toString`. That is a silent wrong answer. Refuse `%s`/`%S` when the argument's static type is `Formattable`, or implement `formatTo`.

### r2_fmt_flags

Lines through `%n` and `%%` match: width, zero-pad, precision, `%+.2f`, `%,d`, `%x`/`%X` of `int`/`Integer`/`Long` including negatives, `%b`/`%B`, `%c` of `'A'` and `66`. Then `String.format("%x", new BigInteger("-255"))` throws `IllegalFormatConversionException: x != java.math.BigInteger` (Go exit 1). JVM prints `-ff` and then `😀` for `%c` of U+1F600. The emoji conversion was not reached. `%x` of `BigInteger` is a `Formatter` conversion the JVM accepts. Diagnose it or implement it.

### r2_fmt_index_bad

Indexes, `%d` of a string, a missing argument and a broken conversion match, including the exception class and message (`UnknownFormatConversionException`, `IllegalFormatConversionException`, `MissingFormatArgumentException`). Then:

JVM: `IllegalFormatCodePointException:Code point = 0xffffffff` and `Code point = 0x7fffffff`. Go: `ok` / `ok` for `String.format("%c", -1)` and `String.format("%c", Integer.MAX_VALUE)`.

### r2_time_pattern_opt

```java
DateTimeFormatter.ofPattern("yyyy[-MM]");
DateTimeFormatter.ofPattern("yyyy-MM-dd z");
DateTimeFormatter.ofPattern("YYYY-'W'ww");
```

JVM prints `opt ok`, `zone ok`, `week ok`. Go prints `UnsupportedOperationException` for optional sections, for `'z'`, and for `'Y'`. This is the documented loud failure. Judgement (b): each pattern is a constant, and the translator already refuses a constant `ZoneId.of` at translation. A runtime exception inside a method that was emitted is a different result.

### r2_col_listof_copyof

`List.of` immutability and null rejection match, including empty exception messages, and so does `copyOf` not tracking a later `set` on the source (`[x, y] [z, y]`). One line differs. JVM: `NullPointerException:Cannot invoke "java.util.Collection.isEmpty()" because "coll" is null`. Go: `NullPointerException:` with an empty message. The known-difference entry about `"<local4>"` does not cover this message. Low. Fix or name it.

### r2_cc_chm

`compute` / `computeIfAbsent` / a null compute that leaves the key absent match (`a=1 b=2`). After `put` of a new key from inside `entrySet` iteration, both finish with `[a, ax, b, bx]`. JVM `guard=3`, Go `guard=2`. `ConcurrentHashMap` iterators are weakly consistent; the spec does not require the new key to be visited. Undocumented. Name it. Do not treat a particular count as the bug to "fix" to one JVM's interleaving. Judgement (a) once it is named.

### r2_erasure_varargs_heap

```java
String[] s = {"a", "b"};
Object held = s;
Object[] a = (Object[]) held;
```

JVM: `same true`, then `ArrayStoreException` on storing an `Integer`, element stays `a`, then `wrote c`. Go: `cast java.lang.UnsupportedOperationException:array covariance: a java.lang.String[] cannot be seen as an Object[] by this runtime`. This is the D37 named loud failure. Judgement (a): the static type of `held` is `Object`, so refusing every such cast would also refuse a real `Object[]`. A wrong success would not be acceptable; a thrown exception is what they documented.

### r2_math_sin_cos

Thirty lines. Twenty-three match bit for bit, `Math` and `StrictMath`.

One finite input, `cos` of `Double.MAX_VALUE` (`7fefffffffffffff`): JVM `Math` `bfefffe62ecfab76`, Go `Math` `bfefffe62ecfab75`, and both `StrictMath` results are `bfefffe62ecfab75`. One ulp. That is the named `sin`/`cos` limit. Accepted as (a): HotSpot's intrinsic is not fdlibm, and the port matches `StrictMath` on this input.

Non-finite inputs are not a 1 ulp story. `Math.sin`/`cos` of NaN and of both infinities return `7ff0000000000001` on this JVM and a canonical or payload-1 NaN in Go. `StrictMath` of both infinities matches (`7ff8000000000000`). The input bits of `Double.NaN` already differ: JVM `7ff8000000000000`, Go `7ff8000000000001` (Go's `math.NaN`). Ordinary `Double.toString` of either is `NaN`. The README's "at most 1 ulp" sentence does not describe these payloads. Name the `Double.NaN` payload and the non-finite `Math.sin`/`cos` payload, or make `Double.NaN` the canonical quiet NaN.

## 4. Refusals confirmed

Each of these names a file and a non-zero line. A refusal is a limit, not a defect.

| Case | Construct |
| --- | --- |
| `r2_arr_arraycopy` | `string-identity` at line 22, `dst[0] == src[0]`. Overlap, `ArrayStoreException`, null and bounds of `arraycopy` were not reached. Not a defect. Not a measurement of `arraycopy`. |
| `r2_arr_clone_multi` | `string-identity` at line 10, `a[0] == c[0]`. `clone` and the multi-dimensional identity checks were not reached. |
| `r2_arr_covariance_refuse` | `array-covariance` lines 11 and 13. |
| `r2_varargs_app_refuse` | `array-covariance` line 11, `String[]` passed to an application `Object...`. |
| `r2_erasure_generic_array` | `array-covariance` lines 17, 20, 26. |
| `r2_case_locale` | `Locale` and `toLowerCase(Locale)` / `toUpperCase(Locale)` unmodelled, lines 8–14. |
| `r2_cc_timer_phaser` | `Phaser` and `ScheduledExecutorService` unmodelled. One file, so each diagnostic is present and `main` is not emitted. |
| `r2_diag_twenty` | The twenty sites below. `main` prints `host`. |
| `r2_eq_lookthrough` | `fromString` line 27. |
| `r2_eq_string_sites` | Nine `string-identity` diagnostics, lines 10–33. |
| `r2_erasure_intersection` | `CharSequence.subSequence` unmodelled, line 6. |
| `r2_f12_native` | native method, line 8. |
| `r2_f4_shell` | class literal line 9, lambda line 11, static call line 13. |
| `r2_pattern_refuse` | `pattern: DECONSTRUCTION_PATTERN` line 10, plus "local variable x is not in scope". |
| `r2_svc_parallel` | `Stream.parallel` unmodelled. |
| `r2_time_zone_const` | `time-zone` line 8. |
| `r2_time_zone_runtime` | `time-zone` for the constant `"Not/AZone"` line 20. The non-constant `Europe/Paris` and the fixed offsets in the same method were not run. |

`r2_diag_twenty` diagnostics (all `Main.java`, line not 0), checked against the source line:

| Line | Kind | Site |
| --- | --- | --- |
| 16 | `string-identity` | `a == b` |
| 20 | `array-covariance` | `Object[] o = s` |
| 24 | `time-zone` | `ZoneId.of("Europe/Paris")` |
| 28 | `pattern` | `case Rec(int x)` (also "x is not in scope") |
| 33 | native method | `static native int nat` |
| 35 | `unmodelled-member` | `Random.nextInt` |
| 37 | `unmodelled-member` | `getDeclaredMethods` |
| 39 | `unmodelled-member` and `unmodelled-type` | `Path.of` |
| 41 | `unmodelled-member` | `new Scanner` |
| 43 | `unmodelled-member` | `new BitSet` |
| 45 | `unmodelled-member` | `new DecimalFormat` |
| 47 | `unmodelled-member` | `new PriorityQueue` |
| 49 | `unmodelled-member` | `Stream.parallel` |
| 51 | `unmodelled-member` | `new SecureRandom` |
| 53 | `unmodelled-member` | `new Phaser` |
| 55 | `unmodelled-member` | `newSingleThreadScheduledExecutor` |
| 57 | `unmodelled-member` | `Collections.synchronizedList` |
| 59 | `unmodelled-member` | `Collections.checkedList` |
| 61 | `unmodelled-member` | `new File` |
| 63 | `lambda` and `unmodelled-type` | lambda for `Readable` |
| 67–69 | `unmodelled-member`, `cast`, `catch` | `NoSuchFileException` |

That is the twenty the README's "not modelled" and "diagnosed constructs" lists were probed for. No site was accepted silently.

## 5. Determinism

Measured. The harness called `Translate` twice per case and compared file bytes and `fmt.Sprint` of the diagnostics. All 69 are `same`. No case is `differ`.

## 6. JDK model sample

Round 1's 48 entries were not reused. These members were executed on Temurin and on the translated program. `r2_model_util`, `r2_model_time_math` and `r2_model_conc_stream` MATCH as whole programs, so every member they call matched. `r2_model_lang` matches except the two class-literal members.

MATCH: `String.strip`, `repeat`, `isBlank`, `substring(int,int)`, `startsWith`, `endsWith`, `indexOf(int,int)`, `replace(char,char)`, `String.valueOf(char[])` and `valueOf(char[],int,int)` (in `r2_fmt_specials`); `Integer.numberOfLeadingZeros`, `Integer.bitCount`, `Long.bitCount`; `Math.floorDiv`, `Math.addExact`; `Double.isFinite`; `Character.digit`; `StringBuilder.insert`, `delete`; `Class.isEnum`; `Collections.reverse`, `frequency`, `nCopies`, `emptyList`, `min`, `max`; `Arrays.copyOf`, `copyOfRange`; `TreeMap.firstKey`, `ceilingEntry`; `Optional.filter`; `Map.getOrDefault`, `computeIfAbsent`, `putIfAbsent`; `Collection.removeIf`; `StringJoiner`; `Pattern.compile`/`split`; `Objects.requireNonNullElse`; `Month.length`; `LocalDate.plusDays`, `until`; `LocalTime` plus minutes; `Duration.toMillis`; `Instant.plusSeconds`; `OffsetDateTime.withOffsetSameInstant`; `Period.ofMonths`/`normalized`; `ChronoUnit.WEEKS.between`; `LocalDateTime.plusMinutes`; `BigDecimal.setScale`, `stripTrailingZeros`, `valueOf`, `multiply`, `negate`; `BigInteger.gcd`; `RoundingMode.FLOOR`; `MathContext.getPrecision`; `AtomicInteger.getAndIncrement`, `addAndGet`, `compareAndSet`; `TimeUnit.SECONDS.toMillis`, `MINUTES.toSeconds`; `ReentrantLock.lock`, `isLocked`, `isHeldByCurrentThread`, `unlock`; `CompletableFuture.complete`/`join`; `CountDownLatch.getCount`; `IntStream.range`/`sum`; `Stream.peek`, `filter`, `distinct`, `sorted`, `mapToInt`, `findFirst`, `dropWhile`, `takeWhile`, `reduce`; `Collectors.counting`, `joining`.

MISMATCH: `Class.isArray` and `Class.getSimpleName` on `String[].class`, as above.

`r2_case_locale` did not measure any model template: `main` is refused because `Locale` is unmodelled.

Service-shaped programs that matched, and so are evidence beyond single members: `r2_svc_layered` (generic repository, `Optional`), `r2_svc_streams` (`groupingBy` into a `TreeMap`, `partitioningBy` with `counting`, `flatMap`, stable `sorted`, `skip`/`limit`), `r2_svc_sealed` (sealed interface, type pattern, text block, `instanceof`), `r2_svc_exceptions` (cause, suppressed, checked exception from a lambda), `r2_svc_money` (`MathContext`, `HALF_EVEN`, `UNNECESSARY`, non-terminating divide), `r2_svc_uuid_text` (`UUID.nameUUIDFromBytes`, `fromString` error text, `getBytes` UTF-8 and ISO-8859-1, `Character.isLetter(int)`, radix parse, `Objects.hash`, `List.hashCode`, record `hashCode`), `r2_svc_builder`. Concurrency that matched: single-thread executor and `Future.get` order (`r2_cc_exec`), `Condition` (`r2_cc_lock`), `ThreadLocal` (`r2_cc_threadlocal`), interrupt of `sleep` (`r2_cc_interrupt`), `synchronized` counter 2000 and a `volatile` hand-off (`r2_cc_sync_volatile`), `CompletableFuture.thenCombine`/`handle`/`exceptionally`/`allOf` (`r2_cc_cf`), latch and `Semaphore(1)` (`r2_cc_latch`). Parallel streams are refused, not run.

## 7. Known differences

Judgement (a): acceptable named limit, because the translator cannot know and a caller may not rely on it, or because the failure is the loud one they documented and a translate-time refusal would reject programs that are fine. Judgement (b): a silent difference, or a loud one on a constant they can refuse. (b) must become a fix or a diagnostic.

| Entry | Reproduced? | Judgement |
| --- | --- | --- |
| `Math.sin` / `Math.cos` within 1 ulp of HotSpot | Yes. One finite `cos` differs by 1 ulp; `StrictMath` matches. Other sampled finites match. | (a) for finite values. The non-finite payload and `Double.NaN`'s raw bits are not described by "1 ulp". Name them. |
| Other `Math` functions bit-equal to `StrictMath` and, on this JVM, to `Math` | Yes, `r2_math_other` MATCH. | Holds on these inputs. Measured, not a limit that fired. |
| Lock fairness | Templates still drop the boolean. Not observable in a deterministic program. | (b). Refuse `ReentrantLock(true)`, `ReentrantReadWriteLock(true)`, `Semaphore(int, true)`. |
| Empty stack traces | JVM `getStackTrace().length` is 1 (`St.main`). Go: `GetStackTrace` returns an empty slice (`rt/java/throwable.go`). | (a). There are no JVM frames to report. Inventing frames would also be wrong. |
| Identity hash, default `toString` | Not printed. The implementation is a counter, as the README says. | (a). Not re-measured this round. |
| `HashMap` / `ConcurrentHashMap` tree bins | Not provoked (no bucket of 9 in a table of 64). | (a), not re-measured. |
| `Set.of` / `Map.of` iteration | Not printed. | (a), not re-measured. |
| Unpaired surrogates in literals | Not re-measured. | No new judgement. The entry stays as written. |
| `NullPointerException` text `"<local4>"` | Not provoked. | (a) for a synthetic name. It does not excuse `r2_col_listof_copyof`, whose message names the parameter `coll`. |
| Regex `\p{InGreek}`, `CANON_EQ` | Not re-measured. | No new judgement. |
| Token on an unbound goroutine | Not provoked. | (a) as a named hazard, not re-measured. |
| Monitors of headerless values never freed | Not a value difference. Not measured. | (a) as a resource limit. |
| `ConcurrentHashMap` update inside its own `compute` | Not run (it deadlocks or throws). The README warns. | (a). Detecting every reentrant update is not decidable. |
| Cached pools idle 60 seconds | Not run. The README says this matches the JDK. | Not a difference if that sentence is true. Not re-measured. |
| Non-constant region zone, `systemDefault` is UTC | Constant zones are refused (measured). Non-constant not isolated. | (a) for a non-constant, once someone measures the `UnsupportedOperationException`. Constant zones are already a diagnostic. |
| `(Object[])` of a `String[]` held as `Object` | `r2_erasure_varargs_heap`. | (a). Loud, and the static type does not say. |
| `toLowerCase` of capital sigma plus a supplementary character throws | Not the string this round used. `r2_case_special` matched sigma and a supplementary character separately. | No new failure. The loud entry was not provoked. |
| Pattern letters and optional sections | `r2_time_pattern_opt`. | (b). Constant patterns. Diagnose at translation or implement. |
| JDK-internal casts on a polluted collection, unlisted `samGenerics` | Application casts in the erasure cases matched. The residue was not provoked. | No new silent miss found. The residue stays (b) for any member that still drops a checkcast: refuse that member. Not a new measured defect. |
| `toArray(IntFunction)` generator of another array type | Maker case re-recorded unchanged. Not newly varied. | No new defect. |
| Nested `subList` structural update; `Arrays.asList(a, b, c)` component type | Both measured. The nested `add` throws; the varargs `set` succeeds. | (b). |
| `DateTimeParseException` unresolved-field order | Not provoked. | (a). A `HashMap` of identity hashes is not reproducible. Not re-measured. |
| Case mapping is root locale only | English corpus matches (`r2_case_special`). JVM with `-Duser.language=tr`: `"I".toLowerCase()` is `ı`, `"i".toUpperCase()` is `İ`. English is `i` and `I`. `StringToLowerCase` takes no locale. | (b). Read `user.language` for tr, az and lt, or refuse the no-arg methods. |
| Formatting a `Float` widens as `Formatter` does | `r2_fmt_specials` MATCH, including `%f` of `0.1f` beside `Float.toString`. | The claim holds on that input. Not a difference that fired. |

## 8. Decisions D27–D39

Looked for a silent wrong answer, not a restatement of the decision.

| Decision | What this round saw |
| --- | --- |
| D27 | Refusals where both sides can be a `String`. Reference equality where one side cannot (application class, box, enum, record, array identity that was not on the same line as a string compare, null, constants, a type variable bounded by an application class). No value-equality leak found. |
| D28 | The erasure programs that ran match, including a bridge, a raw list, a lambda, a method reference and a conditional. No new dropped checkcast found. |
| D29 | Shell class literal, shell lambda and shell static call are diagnosed. |
| D30 | Maker `toArray` case still matches the recorder. Not re-varied. |
| D31 | Non-finite `%E`/`%G`/`%A` match. Adjacent formatter holes, not claimed by D31: `%x` of `BigInteger`, `%c` of a bad code point, `%s` of `Formattable`. |
| D32 | Failed class and interface initialisers are remembered and the cause chain matches. A different hole: superinterfaces with default methods are not initialised with the class. |
| D33 | SMART versus STRICT matches (`r2_time_smart`, `r2_time_iso`). Optional sections are the (b) item above. |
| D34 | Special casing matches under the English locale. Turkish default locale does not. |
| D35 | Non-sin/cos inputs match JVM `Math`. Finite `sin`/`cos` are inside the named ulp except where they match exactly. |
| D36 | Single-level views match (`r2_col_map_views`, `r2_col_nav_windows`, `r2_col_unmod`, the array-backed `asList` lines). Nested structural `add` and the varargs component type do not. `subList` fail-fast does not. |
| D37 | Writes through a `String[]` used as `Object[]` are refused at translation. The `Object` cast fails loud. |
| D38 | Constant region ids are refused at translation. |
| D39 | Fairness is still a silent drop. That does not meet the rule that a documented silent difference is unacceptable where a diagnostic is possible. |

## Measured and judgement

Measured: the vet and test exit codes, the re-record's "0 changed", every held-out stdout and exit status, the sequential rebuild of the six cache failures, the two `Translate` passes, the diagnostic file and line for each refused case, the JVM Turkish locale run, and the JVM stack-trace length. The Go stack trace is sourced from `GetStackTrace` returning an empty slice, not from a translated program. The fairness finding is sourced from the model templates, not from a race.

Judgement, not a measurement: which named limits are (a) or (b); that weakly consistent `ConcurrentHashMap` iteration need not match one count; that empty stack traces are acceptable; that a translate-time diagnostic is preferable to a runtime `UnsupportedOperationException` for a constant pattern; that the JLS requires the interface initialisation the JVM performed.
