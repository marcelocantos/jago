# Independent Review: Faithful Translator (`internal/translate`), Java Runtime (`rt/java`), and JDK Models (`packs/models/jdk-*.yaml`)

- **Reviewer**: Gemini 4 Neon (independent; maker: Claude Fable 5.2)
- **Reviewed revision**: `a73aa8a` (`internal/translate`, `rt/java`, `packs/models/jdk-*.yaml`)
- **JVM authority**: OpenJDK Temurin `21.0.13.1` (`/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`)
- **Verdict**: **REJECT**

---

## Executive Summary

**Verdict: REJECT.** (judgement, grounded in the measured findings below)

The translator and `rt/java` runtime are substantial and impressively faithful across common Java 21 constructs: all 103 of the maker's own cases pass, 46 of 68 held-out programs matched the JVM byte-for-byte on first run (including tricky overflow/narrowing, UTF-16 `compareTo`, inheritance initialisation, records, inner/anonymous captures, `finally` control flow, JEP 358 NPE messages, `HashMap` bucket order, `BigDecimal` rounding, regex lookaround/backtracking, and all 5 concurrency programs), determinism had 0 diffs across 68 cases, and 22 of 22 refusal probes were diagnosed.

However, under the governing contract ([docs/design/encoding.md](../../docs/design/encoding.md)) and review criterion — *"anything the translator cannot encode must be a DIAGNOSTIC naming file and line, never a guess and never a silent omission; and what it does emit must behave as the JVM does"* — this review measured **1 undocumented Go build failure**, **10 undocumented silent mis-translations / runtime mismatches / JDK model bugs** (including direct guard bypasses of the maker's own flagged decisions **D1**, **D3**, and **D16**), and **1 diagnostic missing its line number**. These are concrete defects where translated Go either fails to build or silently diverges from the JVM without a diagnostic.

### Outcome Counts (all measured)

| Suite | Total | MATCH | REFUSED | MISMATCH | BUILD_FAILURE | CRASH | HANG |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Maker's corpus (`go test`) | 103 | 103 | — | 0 | 0 | 0 | 0 |
| Maker's corpus re-recorded on Temurin 21 | 12 | 12 | — | 0 | 0 | 0 | 0 |
| Held-out differential cases ([case-list.md](translator/case-list.md)) | 68 | 46 | 13 | 8 | 1 | 0 | 0 |
| Refusal / "never silent" probes ([refusals-results.json](translator/refusals-results.json)) | 22 | — | 22 | — | — | — | — |
| Flagged-decision & behind-refusal probes ([decisions-results.json](translator/decisions-results.json)) | 7 | 3 | 0 | 4 | 0 | 0 | 0 |
| JDK model semantic audit probes ([modelcheck-results.json](translator/modelcheck-results.json)) | 2 | 0 | 0 | 2 | 0 | 0 | 0 |
| Determinism check (68 held-out cases × 2) | 68 | 68 (0 diffs) | — | — | — | — | — |

*(Note: of the 8 held-out MISMATCHes, 4 are undocumented defects — `str_identity_hidden`, `fp_printf_rounding`, `str_case_locale`, `exc_static_init_fail` — and 4 exercise behaviors explicitly listed in `README.md` under "Known differences from the JVM" — `arr_aslist_writethrough`, `arr_covariance_leak`, `col_treemap_nav`, `time_conversions_chrono`. Of the 4 decision-probe MISMATCHes, 3 are undocumented defects — `dec_d1_generics_cce`, `dec_d3_string_eq_corners`, `dec_behind_refusals` — and 1 is a documented difference — `dec_d25_math_ulps`. Both JDK model probes hit undocumented silent defects.)*

---

## 1. Verification of Maker's Checks & Recorded Outputs

### Commands run (measured)

1. `GOWORK=off go vet ./internal/translate/... ./rt/java/...` — **PASS** (exit 0, no warnings).
2. `GOWORK=off go test -v -run 'Test(StubsAndTaint|ThreadTokenErasure|Deterministic|JDKModelNamesRealMembers)' ./internal/translate/...` — **PASS** (3.94s):
   - `TestDeterministic`: PASS (1.43s)
   - `TestJDKModelNamesRealMembers`: PASS (0.32s, **2,492** JDK model entries checked against Temurin 21; note `packs/models/jdk-*.yaml` has 221 types and 2,137 member entries, consistent with `README.md`)
   - `TestStubsAndTaint`: PASS (0.91s)
   - `TestThreadTokenErasure`: PASS (0.99s)
3. `GOWORK=off go test ./internal/translate/... ./rt/java/...` — **PASS** (46.44s, all 103 differential cases pass).
4. **Re-recording verification** (measured): Copied `internal/translate/testdata` to `$(scratch-root)/jago-review-translate-step1`, compiled `./internal/translate/record`, deleted `expected.txt` and `expected.exit` for 12 diverse existing cases, re-recorded them on Temurin `21.0.13.1`, and `cmp -s`'d every output against the committed files:
   - `int_overflow` (605 B), `strings_utf16` (429 B), `hashmap_order` (3,063 B), `bigdecimal` (948 B), `time_basic` (1,526 B), `regex_basic` (2,303 B), `threads_basic` (263 B), `completable_future` (1,172 B), `concurrent_hashmap` (3,043 B), `exceptions_finally` (826 B), `records` (393 B), `generics` (294 B).
   - **Result**: **12/12 exact byte-for-byte match, 0 diffs.** The committed JVM outputs are genuine.

---

## 2. Held-Out Differential Cases (68 Cases)

The list of 68 cases was frozen in [docs/reviews/translator/case-list.md](translator/case-list.md) (commit `c86dc5c`) before running any case against the translator or Go runtime, and executed with [docs/reviews/translator/harness/main.go](translator/harness/main.go):

```bash
GOWORK=off go run docs/reviews/translator/harness/main.go \
  -mode heldout -dir docs/reviews/translator/heldout \
  -scratch "$(scratch-root)/jago-review-translate-heldout" \
  -out docs/reviews/translator/heldout-results.json
```

Raw results: [heldout-results.json](translator/heldout-results.json). Case sources, JVM recordings, diffs, and build errors: [docs/reviews/translator/heldout/](translator/heldout/).

### Complete Table of Held-Out Cases (measured)

| # | Case | Category | Outcome | Notes / Refused Construct or Mismatch |
|---:|---|---|---|---|
| 1 | `int_compound_narrow` | Integers | **MATCH** | Overflow & compound narrowing (`byte +=`, `char *=`, `short >>>=`) |
| 2 | `int_div_rem_edge` | Integers | **MATCH** | `/0`, `%0`, `MIN_VALUE / -1`, `MIN_VALUE % -1` |
| 3 | `int_shifts_mixing` | Integers | **MATCH** | Negative/oversized shift masks, unary promotion before `>>>` |
| 4 | `prim_casts_all` | Integers | **MATCH** | All primitive cast pairs incl. NaN, ±Inf, out-of-range floats |
| 5 | `int_cache_identity` | Integers | **MATCH** | Wrapper caches at -129/-128/0/127/128 and unboxing `==` |
| 6 | `parse_int_long_edge` | Integers | **MATCH** | `Integer`/`Long.parseInt`/`parseLong` edges & NFE messages |
| 7 | `int_math_radix` | Integers | **MATCH** | `floorMod`/`floorDiv`, `toBinaryString` negatives, unsigned div/rem |
| 8 | `char_supplementary` | Integers | **REFUSED** | `unmodelled-member`: `Character.isSpaceChar(I)`, `digit(II)`, `isSurrogatePair(CC)`, `toCodePoint(CC)` |
| 9 | `fp_tostring_magnitudes` | Float | **MATCH** | `Double`/`Float.toString` across magnitudes, subnormals, switches |
| 10 | `fp_printf_rounding` | Float | **MISMATCH** | **Undocumented defect F9**: `%E`/`%G` emit `NaN`/`Infinity` instead of `NAN`/`INFINITY` |
| 11 | `fp_math_round_sums` | Float | **MATCH** | `Math.round`/`rint`/`floor`/`ceil`, non-FMA sums |
| 12 | `fp_nan_semantics` | Float | **MATCH** | NaN comparisons, sorts, `Double.equals`, `HashMap`/`HashSet` keys |
| 13 | `fp_neg_zero` | Float | **REFUSED** | `unmodelled-member`: `Float.hashCode(F)I` (tested without it in `dec_behind_refusals`: MATCH) |
| 14 | `str_surrogates_utf16` | Strings | **REFUSED** | `unmodelled-member`: `String.codePointBefore(I)I` (other ops tested in `dec_behind_refusals`: MATCH) |
| 15 | `str_case_locale` | Strings | **MISMATCH** | **Undocumented defect F10**: `"ΟΣ-ΟΣ".toLowerCase()` (`ος-ος` vs `οσ-ος`) and `"ﬁle".toUpperCase()` (`ﬁLE` vs `FILE`) |
| 16 | `str_split_edge` | Strings | **MATCH** | Regex metacharacters, limits -1/0/1/2/5, trailing empties |
| 17 | `str_format_flags` | Strings | **MATCH** | All flags, `%2$s`, `%<s`, nulls, format exceptions |
| 18 | `str_compare_hash` | Strings | **MATCH** | UTF-16 surrogate vs `U+E000` `compareTo`, non-ASCII `hashCode` |
| 19 | `str_identity_hidden` | Strings | **MISMATCH** | **Undocumented defect F2 (D3 bypass)**: `Object == Object` holding distinct `String`s returns `true` instead of `false` |
| 20 | `str_builder_surrogates` | Strings | **REFUSED** | `unmodelled-member`: `StringBuilder.codePointAt(I)I` (`reverse` with surrogates tested in `dec_behind_refusals`: MATCH) |
| 21 | `str_modern_concat` | Strings | **MATCH** | Text blocks, `repeat`, `strip`/`trim`, `isBlank`, null/char/boxed concat |
| 22 | `obj_init_order_inherit` | Objects | **MATCH** | 3-level init order, virtual call from superclass ctor |
| 23 | `obj_super_diamond` | Objects | **BUILD_FAILURE** | **Undocumented defect F1**: `A.super.tag()` inside `interface B extends A` fails `go build` |
| 24 | `obj_eq_hash_tostring` | Objects | **MATCH** | `equals`/`hashCode`/`toString`, `Objects`, `getClass`, `Class.*` |
| 25 | `obj_records_advanced` | Objects | **MATCH** | Compact ctors, generic/nested records as map keys, `-0.0`/`NaN` |
| 26 | `obj_enums_advanced` | Objects | **REFUSED** | `unmodelled-member`: `EnumMap.put(Ljava/lang/Enum;Ljava/lang/Object;)Ljava/lang/Object;` (works only via `Map` type) |
| 27 | `obj_inner_anon_capture` | Objects | **MATCH** | `Outer.this`, multi-level inner, local & anonymous captures |
| 28 | `obj_generics_erasure` | Objects | **MATCH** | Bounded/multi-bounded generics, raw types, bridges, CCE at read |
| 29 | `arr_multidim_clone` | Arrays | **MATCH** | Multidim/jagged arrays, eval order, `NegativeArraySizeException`, `clone` |
| 30 | `arr_aslist_writethrough` | Arrays | **MISMATCH** | **Documented difference K1**: `Arrays.asList` is a copy, no write-through |
| 31 | `arr_sort_stability` | Arrays | **MATCH** | Stable `Arrays.sort`, `double[]` `-0.0`/`0.0`/`NaN`, custom comparator |
| 32 | `arr_covariance_leak` | Arrays | **MISMATCH** | **Documented difference K3 (D2/D23)**: varargs & `(Object[])` copies break write-through and skip `ArrayStoreException` |
| 33 | `exc_finally_override` | Exceptions | **MATCH** | `finally` overriding return, throw, break, continue |
| 34 | `exc_nested_suppressed` | Exceptions | **MATCH** | Multi-catch, 3-resource try-with-resources close order & suppressed |
| 35 | `exc_static_init_fail` | Exceptions | **MISMATCH** | **Undocumented defect F11**: 2nd-use `NoClassDefFoundError` has `getCause() == null` (JVM: non-null) |
| 36 | `exc_custom_chains` | Exceptions | **MATCH** | Custom exception hierarchy, `getCause`, `initCause` |
| 37 | `exc_catch_hierarchy` | Exceptions | **MATCH** | JVM-raised exceptions, JEP 358 NPEs, CME, UOE, NSEE |
| 38 | `exc_uncaught_exit` | Exceptions | **MATCH** | Uncaught exception exits with status 1 (stderr omits stack frames, documented) |
| 39 | `exc_try_in_loop_lambda` | Exceptions | **MATCH** | `try`/`finally` in lambdas, switch `yield`, labelled jumps crossing `synchronized` |
| 40 | `exc_npe_eval_order` | Exceptions | **MATCH** | Evaluation order before NPE & bounds check |
| 41 | `col_hashmap_order` | Collections | **MATCH** | `HashMap`/`HashSet` iteration order across collisions, growth, removals, copies |
| 42 | `col_linked_hashmap` | Collections | **REFUSED** | `unmodelled-member`: `LinkedHashMap(IFZ)V` (access-order constructor) |
| 43 | `col_treemap_nav` | Collections | **MISMATCH** | **Documented difference K2**: `TreeMap.subMap` is a copy, writes do not reach backing map |
| 44 | `col_immutable_of` | Collections | **MATCH** | Both JVM and Go exit 1 with NPE on `List.of(...).contains(null)` (line 20; lines 21–56 unreached) |
| 45 | `col_map_compute_merge` | Collections | **MATCH** | `compute*`/`merge`/`putIfAbsent`/`replace*` with `null` values |
| 46 | `col_collectors` | Collections | **MATCH** | `groupingBy` (1/2/3-arg), `toMap` (dup msg, merge, null), `partitioningBy`, `joining`, `summarizingInt` |
| 47 | `col_streams_ops` | Collections | **MATCH** | `sorted`, `flatMap`, `distinct`, `limit`/`skip`, `takeWhile`/`dropWhile`, laziness order |
| 48 | `col_iterators_views` | Collections | **MATCH** | `Iterator.remove`, `ListIterator`, live `subList` & CME, unmodifiable views |
| 49 | `col_array_deque` | Collections | **MATCH** | `ArrayDeque` full ops, `descendingIterator`, null NPE, empty NSEE |
| 50 | `col_priority_queue` | Collections | **REFUSED** | `unmodelled-type`/`unmodelled-member`: `java.util.PriorityQueue` (listed as unmodelled in README) |
| 51 | `bd_rounding_modes` | BigDecimal | **MATCH** | All 8 `RoundingMode`s on positives & negatives |
| 52 | `bd_divide_scale_strings` | BigDecimal | **MATCH** | Non-terminating divide message, negative scale, `stripTrailingZeros`, `to*String` |
| 53 | `bd_eq_cmp_ctor` | BigDecimal | **REFUSED** | `unmodelled-member`: `BigDecimal(Ljava/lang/String;Ljava/math/MathContext;)V` (rest tested in `dec_behind_refusals`: MATCH) |
| 54 | `bi_arithmetic_edge` | BigInteger | **REFUSED** | `unmodelled-member`: `divideAndRemainder`, `modInverse`, `bitCount`, `not`, `toByteArray`, `and`/`or`/`xor`, `testBit`, `setBit`, `BigInteger(I[B)` |
| 55 | `time_localdate_arith` | java.time | **MATCH** | Month-end clamping, leap years, `toEpochDay`/`ofEpochDay`, negative years |
| 56 | `time_period_duration` | java.time | **REFUSED** | `unmodelled-member`: `Period.negated()` (`Duration` negative formatting tested in `dec_behind_refusals`: MATCH) |
| 57 | `time_formatter_parse` | java.time | **REFUSED** | `unmodelled-member`: `ISO_OFFSET_DATE_TIME`, `OffsetDateTime.parse(..., Formatter)`, `DateTimeParseException.getErrorIndex()` (2023-02-29 tested in `dec_behind_refusals`: **MISMATCH F7**) |
| 58 | `time_conversions_chrono` | java.time | **MISMATCH** | **Documented difference K4 (D19)**: `ZoneId.of("Europe/Paris")` throws `UnsupportedOperationException` at runtime |
| 59 | `time_week_fields` | java.time | **REFUSED** | `unmodelled-type`/`unmodelled-member`: `WeekFields.ISO`, `LocalDate.get(TemporalField)` |
| 60 | `regex_quantifiers_lookaround` | Regex | **MATCH** | Greedy/lazy/possessive, atomic groups, lookahead/lookbehind, backrefs, named groups |
| 61 | `regex_matcher_replace` | Regex | **REFUSED** | `unmodelled-member`: `Matcher.useTransparentBounds(Z)` |
| 62 | `regex_flags_unicode` | Regex | **MATCH** | Flags, Unicode classes, class intersection `[a-z&&[^bc]]`, `PatternSyntaxException` |
| 63 | `regex_backtrack_perf` | Regex | **MATCH** | `(a+)+b`, `(a*)*b`, `(a*)*` — matched output and completed in 279ms (no hang) |
| 64 | `conc_sync_wait_notify` | Concurrency | **MATCH** | Re-entrant `synchronized`, `holdsLock`, deterministic `wait`/`notify`, `IllegalMonitorStateException` |
| 65 | `conc_executor_future` | Concurrency | **MATCH** | Ordered `Future.get`, `ExecutionException`, `cancel`, `TimeoutException`, `invokeAll` |
| 66 | `conc_completable_future` | Concurrency | **MATCH** | `CompletionException` vs `ExecutionException`, non-double-wrapping, dependent order |
| 67 | `conc_atomics_chm_latch` | Concurrency | **MATCH** | Atomics, `LongAdder`, `CountDownLatch`, `ConcurrentHashMap.compute`/`merge` |
| 68 | `conc_threadlocal_interrupt` | Concurrency | **MATCH** | Per-thread `ThreadLocal`, `InterruptedException` flag clearing, uncaught thread exception |

---

## 3. Defects and Mismatches (Ordered by Severity)

All defects below were **measured** against Temurin `21.0.13.1`. Root causes were **sourced** from `internal/translate/`, `rt/java/`, and `packs/models/jdk-*.yaml`.

### A. Undocumented Defects (Must Fix Before Acceptance)

#### F1 [CRITICAL / BUILD_FAILURE] `obj_super_diamond`: Super-interface default call inside an interface default method does not compile
- **Case**: [docs/reviews/translator/heldout/obj_super_diamond/Main.java](translator/heldout/obj_super_diamond/Main.java)
- **Java**:
  ```java
  interface A {
      default String tag() { return "A"; }
  }
  interface B extends A {
      @Override default String tag() { return "B>" + A.super.tag(); }
  }
  interface C extends A {
      @Override default String tag() { return "C>" + A.super.tag(); }
  }
  ```
- **JVM**: Compiles and prints `diamond: D[B>A,C>A] onlyA` (exit 0).
- **Go**: Translates with 0 diagnostics, then **fails `go build`** ([go.build_error.txt](translator/heldout/obj_super_diamond/go.build_error.txt)):
  ```
  cases_obj_super_diamond__Main.go:133:64: in call to java.UpTo[Main_A], P (type Main_B) does not satisfy interface{comparable; java.Selfer} (missing method Self)
  cases_obj_super_diamond__Main.go:196:64: in call to java.UpTo[Main_A], P (type Main_C) does not satisfy interface{comparable; java.Selfer} (missing method Self)
  ```
- **Root cause (sourced)**: [internal/translate/call.go:462-468](../../internal/translate/call.go#L462-L468) unconditionally emits `java.UpTo[owner.goName](this)` for `recvIfaceSupr`. Inside an interface default helper `func Main_B_tag__default(this Main_B)`, `this` already has Go interface type `Main_B` (which embeds `Main_A`, not `java.Selfer`), so `java.UpTo` cannot be called on it.

---

#### F2 [CRITICAL / SILENT MISMATCH] `str_identity_hidden` & `dec_d3_string_eq_corners`: D3 `string-identity` guard bypassed whenever either operand is not statically `String`
- **Cases**: [heldout/str_identity_hidden/Main.java](translator/heldout/str_identity_hidden/Main.java), [decisions/dec_d3_string_eq_corners/Main.java](translator/decisions/dec_d3_string_eq_corners/Main.java)
- **Java**:
  ```java
  String lit1 = "hello";
  String dyn1 = new StringBuilder("hel").append("lo").toString();
  String dyn2 = new StringBuilder("hel").append("lo").toString();
  Object o2 = dyn2;
  CharSequence cs1 = dyn1, cs2 = dyn2;
  Comparable<?> c1 = dyn1, c2 = dyn2;
  // Object == Object, String == Object, CharSequence == CharSequence, Comparable == Comparable, ternary Object == Object
  ```
- **JVM vs Go** ([str_identity_hidden/diff.txt](translator/heldout/str_identity_hidden/diff.txt), [dec_d3_string_eq_corners/diff.txt](translator/decisions/dec_d3_string_eq_corners/diff.txt)):
  - `sameObj(lit, dyn1)`: JVM `false` vs Go **`true`**
  - `sameObj(dyn1, dyn2)`: JVM `false` vs Go **`true`**
  - `diffObj(dyn1, dyn2)`: JVM `true` vs Go **`false`**
  - `ternary obj ==`: JVM `false` vs Go **`true`**
  - `CharSeq==` / `!=`: JVM `false` / `true` vs Go **`true`** / **`false`**
  - `Str==Obj` / `Obj==Str`: JVM `false` / `false` vs Go **`true`** / **`true`**
  - `Comparable==`: JVM `false` vs Go **`true`**
- **Root cause (sourced)**: [internal/translate/expr.go:761-777](../../internal/translate/expr.go#L761-L777) only emits the `string-identity` diagnostic when `ra == rStr && rb == rStr`. When either operand is `Object`, `CharSequence`, `Comparable`, or `Serializable`, it falls through to `java.Same(a, b)`, which executes Go interface `==` — comparing Go `string` values by **content**, not identity. Even `s1 == o2` (where `s1` is statically `String`!) silently passes without a diagnostic.

---

#### F3 [CRITICAL / SILENT MISMATCH] `dec_d1_generics_cce`: D1 erased generics drops a JVM `ClassCastException` on polluted generic call arguments
- **Case**: [decisions/dec_d1_generics_cce/Main.java](translator/decisions/dec_d1_generics_cce/Main.java)
- **Java**:
  ```java
  static <T> T identity(T x) { return x; }
  ...
  List<String> sl = new ArrayList<>();
  sl.add("ok");
  List raw = sl;
  raw.add(Integer.valueOf(123));
  Object okObj = identity(sl.get(1)); // line 68
  System.out.println("identity->Object ok: " + okObj);
  ```
- **JVM**: Throws uncaught `ClassCastException: class java.lang.Integer cannot be cast to class java.lang.String` at line 68 (exit status **1**).
- **Go**: Does **not** throw; prints `identity->Object ok: 123` and continues to exit status **0** ([dec_d1_generics_cce/diff.txt](translator/decisions/dec_d1_generics_cce/diff.txt)).
- **Root cause (sourced)**: Generated Go emitted `var okObj any = ...identity(sl.Get(1))` with no cast. Because `sl.get(1)` has erased return type `any` and `identity`'s erased parameter type is `any`, `conv(any -> any)` becomes a no-op, omitting the `checkcast java/lang/String` that javac inserts from `sl.get(1)`'s instantiated static type (`String`). For the same reason, `Main.<String>identity(sl.get(1))` only casts *after* `identity` returns rather than before calling it.

---

#### F4 [HIGH / SILENT GUARD BYPASS] `shell_probe`: D16 `outside-closure` check bypassed for shell class literals and shell-interface lambdas
- **Case**: [shells/shell_probe/Main.java](translator/shells/shell_probe/Main.java) (run via `harness -mode shells`)
- **Java** (`RequestedCaller` requested; `ShellBase`, `ShellOther`, `ShellSam` unrequested shells):
  ```java
  public Class<?> getShellClassLiteral() { return ShellOther.class; }
  public ShellSam makeShellLambda() { return x -> x + 1; }
  ```
- **Observed**: Both methods were translated cleanly with **zero diagnostics**, placed in neither `NotEmitted` nor `Tainted`, and compiled cleanly under `translate.CheckBuild` (`diags=0`). Only `super.baseMethod()` and `ShellOther.staticMethod()` emitted `outside-closure`. (`RequestedSub.<init>()` extending `ShellBase` also emitted no `outside-closure` diagnostic, though it was placed in `Tainted`.)
- **Root cause (sourced)**: [internal/translate/expr.go:449](../../internal/translate/expr.go#L449) (class literals) and [internal/translate/call.go:1417](../../internal/translate/call.go#L1417) (lambdas) still check `!tr.emit[c.name]` instead of `!tr.converted(c.name)`. Because `declareShells()` ([build.go:1127-1128](../../internal/translate/build.go#L1127-L1128)) sets both `tr.emit[name] = true` and `tr.shell[name] = true`, shells pass `!tr.emit[c.name]` silently.

---

#### F5 [HIGH / SILENT DATA CORRUPTION] `jdk_model_probe`: `Collection.toArray(String[])` writes `""` instead of `null` as the terminator element
- **Case**: [modelcheck/jdk_model_probe/Main.java](translator/modelcheck/jdk_model_probe/Main.java) (line 59)
- **Java**:
  ```java
  String[] into = new String[]{"x0", "x1", "x2", "x3"};
  String[] resArr = List.of("a", "b").toArray(into);
  System.out.println("toArrayInto: same=" + (resArr == into)
      + " [0]=" + resArr[0] + " [1]=" + resArr[1]
      + " [2]==null:" + (resArr[2] == null) + " [3]=" + resArr[3]);
  ```
- **JVM**: `toArrayInto: same=true [0]=a [1]=b [2]==null:true [3]=x3`
- **Go**:  `toArrayInto: same=true [0]=a [1]=b [2]==null:false [3]=x3` (`resArr[2]` is `""`, not `java.NullString`!)
- **Root cause (sourced)**: [rt/java/array.go:418-420](../../rt/java/array.go#L418-L420) (`CollectionToArrayInto`) writes `var zero E; into[len(elems)] = zero`. Under D4, the null value of `String` is `java.NullString` (`"\xff"`), not Go's zero value `""`.

---

#### F6 [HIGH / SILENT MODEL DEFECT] `jdk_model_probe` & `jdk_model_probe_part2`: `DateTimeFormatter.ISO_DATE` is wrongly aliased to `ISO_LOCAL_DATE`
- **Cases**: [modelcheck/jdk_model_probe/Main.java](translator/modelcheck/jdk_model_probe/Main.java), [modelcheck/jdk_model_probe_part2/Main.java](translator/modelcheck/jdk_model_probe_part2/Main.java)
- **Java**:
  ```java
  OffsetDateTime odt = OffsetDateTime.of(2024, 6, 15, 10, 0, 0, 0, ZoneOffset.ofHours(2));
  System.out.println("ISO_DATE.format(odt)=" + DateTimeFormatter.ISO_DATE.format(odt));
  LocalDate parsed = LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE);
  ```
- **JVM**: `ISO_DATE.format(odt)=2024-06-15+02:00` and `ISO_DATE.parse(offset)=2024-06-15` (exit 0).
- **Go**: `ISO_DATE.format(odt)` crashes with uncaught `java.time.DateTimeException: Unsupported temporal` (exit 1); `LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE)` throws `DateTimeParseException`.
- **Root cause (sourced)**: [packs/models/jdk-time.yaml](../../packs/models/jdk-time.yaml) maps `DateTimeFormatter.ISO_DATE` to `java.DateTimeFormatterISOLocalDate`, ignoring that `ISO_DATE` supports an optional offset. Additionally, [rt/java/timefmt.go:245-255](../../rt/java/timefmt.go#L245-L255) (`DateTimeFormatter.Format`) does not handle `*OffsetDateTime` at all.

---

#### F7 [HIGH / SILENT MISMATCH] `dec_behind_refusals`: `DateTimeFormatter.ofPattern` rejects `"2023-02-29"` instead of applying `ResolverStyle.SMART`
- **Case**: [decisions/dec_behind_refusals/Main.java](translator/decisions/dec_behind_refusals/Main.java) (lines 48–49)
- **Java**:
  ```java
  DateTimeFormatter df = DateTimeFormatter.ofPattern("yyyy-MM-dd");
  System.out.println("smart 2023-02-29=" + LocalDate.parse("2023-02-29", df));
  ```
- **JVM**: Prints `smart 2023-02-29=2023-02-28` (exit 0), because `DateTimeFormatter.ofPattern` defaults to `ResolverStyle.SMART` (clamping invalid day-of-month to the last valid day of the month), whereas `LocalDate.parse("2023-02-29")` uses `DateTimeFormatter.ISO_LOCAL_DATE` (`ResolverStyle.STRICT`) and throws `DateTimeParseException`.
- **Go**: Crashes with uncaught `DateTimeParseException: Text '2023-02-29' could not be parsed: Invalid date 'February 29' as '2023' is not a leap year` (exit 1).
- **Root cause (sourced)**: [rt/java/timefmt.go](../../rt/java/timefmt.go) validates dates strictly inside `ofPattern` parsing instead of implementing `ResolverStyle.SMART`.

---

#### F8 [MEDIUM / SILENT MODEL DEFECT] `jdk_model_probe` & `jdk_model_probe_part2`: `Stream.toArray(IntFunction)` and `Collection.toArray(IntFunction)` silently drop the generator argument `$0`
- **Cases**: [modelcheck/jdk_model_probe/Main.java](translator/modelcheck/jdk_model_probe/Main.java), [modelcheck/jdk_model_probe_part2/Main.java](translator/modelcheck/jdk_model_probe_part2/Main.java)
- **Java**:
  ```java
  int[] colCalled = {0};
  List.of("p", "q").toArray(n -> { colCalled[0]++; return new String[n]; });
  Stream.of("r", "s", "t").toArray(n -> { genCalls[0] += n; return new String[n]; });
  Stream.of("a").toArray(null);
  List.of("p").toArray((IntFunction<String[]>) null);
  ```
- **JVM**: `colToArrayFnCalled=1`, `streamToArrayFn ... genCalls=3`, `streamToArray(null)=NPE`, `colToArray(null)=NPE`.
- **Go**: `colToArrayFnCalled=0`, `streamToArrayFn ... genCalls=0`, `streamToArray(null)=NO_THROW`, `colToArray(null)=NO_THROW`.
- **Root cause (sourced)**: Both [packs/models/jdk-stream.yaml](../../packs/models/jdk-stream.yaml) (`java/util/stream/Stream.toArray(Ljava/util/function/IntFunction;)[Ljava/lang/Object;`) and [packs/models/jdk-util.yaml](../../packs/models/jdk-util.yaml) (`java/util/Collection.toArray(Ljava/util/function/IntFunction;)[Ljava/lang/Object;`) expand to `java.CollectionToArray[$R]($recv.ToArray())`, discarding `$0`.

---

#### F9 [MEDIUM / SILENT MISMATCH] `fp_printf_rounding`: `%E` and `%G` fail to uppercase `NaN` and `Infinity`
- **Case**: [heldout/fp_printf_rounding/Main.java](translator/heldout/fp_printf_rounding/Main.java)
- **Java**: `String.format("%E", Double.NaN)`, `String.format("%G", Double.POSITIVE_INFINITY)`, `String.format("%E", Double.NEGATIVE_INFINITY)`.
- **JVM**: `%E=NAN`, `%G=NAN`, `%E=INFINITY`, `%G=INFINITY`, `%E=-INFINITY`, `%G=-INFINITY`.
- **Go**: `%E=NaN`, `%G=NaN`, `%E=Infinity`, `%G=Infinity`, `%E=-Infinity`, `%G=-Infinity` ([fp_printf_rounding/diff.txt](translator/heldout/fp_printf_rounding/diff.txt)).
- **Root cause (sourced)**: [rt/java/format.go:496-510](../../rt/java/format.go#L496-L510) returns `"NaN"` / `"Infinity"` before checking whether `sp.conv` is uppercase (`'E'` / `'G'`).

---

#### F10 [MEDIUM / SILENT MISMATCH] `str_case_locale`: `String.toUpperCase()` / `toLowerCase()` diverge on Unicode `SpecialCasing` ligatures and Greek final sigma
- **Case**: [heldout/str_case_locale/Main.java](translator/heldout/str_case_locale/Main.java)
- **Java**: `"ΟΣ-ΟΣ".toLowerCase()` and `"ﬁle".toUpperCase()` (`U+FB01`).
- **JVM**: `ΟΣ-ΟΣ -> lo=οσ-ος (len=5)`, `ﬁle -> up=FILE (len=4)`.
- **Go**: `ΟΣ-ΟΣ -> lo=ος-ος (len=5)`, `ﬁle -> up=ﬁLE (len=3)` ([str_case_locale/diff.txt](translator/heldout/str_case_locale/diff.txt)).
- **Root cause (sourced)**: [rt/java/string.go:453-461](../../rt/java/string.go#L453-L461) hard-codes only `'ß'` and `'ŉ'` instead of Unicode's 1-to-many `SpecialCasing.txt` table (missing `ﬁ`, `ﬂ`, `ﬀ`, `ﬃ`, `ﬄ`, etc.); [rt/java/string.go:491-524](../../rt/java/string.go#L491-L524) (`finalSigma`) does not match JDK's `ConditionalSpecialCasing.isFinalCased` on hyphen-separated Greek words. (Note: `README.md` only disclaims Unicode version drift, not missing `SpecialCasing` 1-to-many mappings or broken final-sigma rules.)

---

#### F11 [LOW / SILENT MISMATCH] `exc_static_init_fail`: `NoClassDefFoundError` on second access to a failed class lacks `cause`
- **Case**: [heldout/exc_static_init_fail/Main.java](translator/heldout/exc_static_init_fail/Main.java)
- **Java**: Access `BadStatic.VAL` twice after `<clinit>` throws `IllegalStateException`; inspect `t.getCause() != null` on the second catch (`NoClassDefFoundError`).
- **JVM**: `second: java.lang.NoClassDefFoundError hasCause=true` (JDK 11+ attaches the `ExceptionInInitializerError` as cause).
- **Go**: `second: java.lang.NoClassDefFoundError hasCause=false` ([exc_static_init_fail/diff.txt](translator/heldout/exc_static_init_fail/diff.txt)).
- **Root cause (sourced)**: [rt/java/system.go:380-398](../../rt/java/system.go#L380-L398) does not store the initial failure on `ClassInit` and constructs `NoClassDefFoundError` with `InitM` only.

---

#### F12 [LOW / DIAGNOSTIC DEFECT] `ref18_native_method`: Native method diagnostic reports line `0`
- **Case**: [refusals/ref18_native_method/Main.java](translator/refusals/ref18_native_method/Main.java)
- **Observed**: `cases/ref18_native_method/Main.java:0: [unsupported-construct] native method (method=cases/ref18_native_method/Main.nat()I)`.
- **Contract**: Diagnostics must name file and line; line `0` drops the source line (line 3 in `Main.java`).

---

### B. Documented Known Differences Confirmed in Held-Out / Decision Cases

These match `README.md` ("Known differences from the JVM") and `DECISIONS.md`, but still represent silent behavioral divergences when reached (listed so the owner can weigh whether any should become diagnostics):

- **K1 (`arr_aslist_writethrough`, MISMATCH)**: `Arrays.asList` copies rather than wrapping the backing array; `list.set(1, "B")` does not update `arr[1]`, and `arr[2] = "C"` does not update `list.get(2)` ([diff.txt](translator/heldout/arr_aslist_writethrough/diff.txt)).
- **K2 (`col_treemap_nav`, MISMATCH)**: `TreeMap.subMap(20, true, 40, true)` returns a copy; `sub.put(25, ...)` does not appear in `tm` ([diff.txt](translator/heldout/col_treemap_nav/diff.txt)).
- **K3 (`arr_covariance_leak`, MISMATCH — D2/D23)**: `mutateVarargs((Object[]) s1)` copies so `s1[0]` stays `"orig"`; `(Object[]) (Object) s2` copies so `oa[0] = "mutated"` does not reach `s2[0]`, AND `oa[1] = Integer.valueOf(99)` succeeds silently instead of throwing `ArrayStoreException` ([diff.txt](translator/heldout/arr_covariance_leak/diff.txt)).
- **K4 (`time_conversions_chrono`, MISMATCH — D19)**: `ZoneId.of("Europe/Paris")` compiles cleanly and throws `UnsupportedOperationException` at runtime instead of being diagnosed at translation time ([diff.txt](translator/heldout/time_conversions_chrono/diff.txt)).
- **K5 (`dec_d25_math_ulps`, MISMATCH — D25)**: Measured 1-ULP differences reaching printed output on `Math.pow` with fractional exponents (`pow(10, -3.5)`, `pow(E, 2.5)`, `pow(1.23456, 7.89)`), `Math.log10(0.1)` (`-0.9999999999999999` vs JVM `-1.0`!), `Math.exp(1.0)`, `Math.sin`, `Math.tan`, `Math.cbrt` ([diff.txt](translator/decisions/dec_d25_math_ulps/diff.txt)). Whole-exponent `Math.pow` (`pow(1.0001, 10000)`, `pow(1.05, 30)`, `pow(1.07, 10)`, `pow(1.005, 360)`, `pow(0.9999, 10000)`) matched byte-for-byte.
- **K6 (`jdk-concurrent.yaml` silent fairness drop)**: `ReentrantLock(boolean)`, `ReentrantReadWriteLock(boolean)`, and `Semaphore(int, boolean)` silently drop the `fair` boolean argument (`java.NewReentrantLock()`, `java.NewReentrantReadWriteLock()`, `java.NewSemaphore($0)`).

---

## 4. Refusals & "Never Silent" Audit (22 Probes)

Executed via:
```bash
GOWORK=off go run docs/reviews/translator/harness/main.go \
  -mode refusals -dir docs/reviews/translator/refusals \
  -scratch "$(scratch-root)/jago-review-translate-step34" \
  -out docs/reviews/translator/refusals-results.json
```

Raw results: [refusals-results.json](translator/refusals-results.json). All 22 refusal cases were **REFUSED** (measured):

| Case | Construct / Member | Diagnostic Kind | File:Line | Taint / Stub |
|---|---|---|---|---|
| `ref01_string_eq` | `String == String` | `unsupported-construct` (`string-identity`) | `Main.java:3` | `cmp` NotEmitted, `main` Tainted |
| `ref02_string_ne` | `String != String` | `unsupported-construct` (`string-identity`) | `Main.java:3` | `cmp` NotEmitted, `main` Tainted |
| `ref03_string_ternary_eq` | `(f ? a : b) == c` (all `String`) | `unsupported-construct` (`string-identity`) | `Main.java:3` | `cmp` NotEmitted, `main` Tainted |
| `ref04_array_cov_assign` | `Object[] o = stringArr` | `unsupported-construct` (`array-covariance`) | `Main.java:3` | `widen` NotEmitted, `main` Tainted |
| `ref05_array_cov_generic` | `first(new String[]{"a"})` (`<T> T first(T[])`) | `unsupported-construct` (`array-covariance`) | `Main.java:4` | `main` NotEmitted |
| `ref06_record_deconstruct` | `o instanceof Pt(int x, int y)` | `unsupported-construct` (`pattern`) | `Main.java:5` | `sum` NotEmitted, `main` Tainted |
| `ref07_switch_deconstruct` | `case Pt(int x, int y) ->` in `switch` | `unsupported-construct` (`pattern`) | `Main.java:6` | `sum` NotEmitted, `main` Tainted |
| `ref08_unmodelled_type_random` | `java.util.Random` | `unmodelled-type` + `unmodelled-member` | `Main.java:5,6` | `main` NotEmitted |
| `ref09_unmodelled_reflection` | `Class.getDeclaredMethods()` | `unmodelled-member` | `Main.java:4` | `main` NotEmitted |
| `ref10_unmodelled_runtime` | `Runtime.availableProcessors()` | `unmodelled-member` | `Main.java:4` | `main` NotEmitted |
| `ref11_unmodelled_io_file` | `java.io.File` | `unmodelled-type` + `unmodelled-member` | `Main.java:5,6` | `main` NotEmitted |
| `ref12_unmodelled_nio_path` | `java.nio.file.Path` | `unmodelled-type` + `unmodelled-member` | `Main.java:5` | `main` NotEmitted |
| `ref13_unmodelled_parallel_stream` | `List.parallelStream()` | `unmodelled-member` | `Main.java:5` | `main` NotEmitted |
| `ref14_unmodelled_bitset` | `java.util.BitSet` | `unmodelled-type` + `unmodelled-member` | `Main.java:5,6,7` | `main` NotEmitted |
| `ref15_unmodelled_scanner` | `java.util.Scanner` | `unmodelled-type` + `unmodelled-member` | `Main.java:5,6` | `main` NotEmitted |
| `ref16_unmodelled_decimalformat` | `java.text.DecimalFormat` | `unmodelled-member` | `Main.java:5` | `main` NotEmitted |
| `ref17_unmodelled_conc_cowal` | `CopyOnWriteArrayList` | `unmodelled-type` + `unmodelled-member` | `Main.java:5,6,7` | `main` NotEmitted |
| `ref18_native_method` | `static native int nat()` | `unsupported-construct` (`native method`) | `Main.java:0` (**F12**) | `nat` NotEmitted |
| `ref19_extend_unextendable` | `class MyList extends ArrayList` | `unsupported-construct` | `Main.java:4` | `MyList.<init>` NotEmitted, `main` Tainted |
| `ref20_thread_token_in_clinit` | `synchronized` inside `static {}` | `thread-token` | `Main.java:6` | `main` Tainted |
| `ref21_qualified_outer_super` | `Outer.super.id()` from inner class | `unsupported-construct` (`call`) | `Main.java:9` | `callOuterSuper` NotEmitted, `main` Tainted |
| `ref22_static_field_side_effect` | `sideEffect().SF` | `unsupported-construct` (`expression`) | `Main.java:10` | `main` NotEmitted |

**Where "never silent" FAILED (measured)**: F2 (`String == Object`/`CharSequence`/`Comparable`), F3 (erased generic CCE), F4 (D16 shells for `.class` and lambdas), F1 (interface super default build error), and F5–F11 (runtime/model silent mismatches).

**Notable refused JDK gaps (limits, not defects)**:
- `EnumMap.put(Enum, Object)` is unmodelled in `jdk-util.yaml` despite `EnumMap` being advertised in `README.md` (`obj_enums_advanced`: works only when typed as `Map`, refused when typed as `EnumMap`).
- Also refused cleanly: `BigDecimal(String, MathContext)`, `BigInteger` bitwise/`modInverse`/`divideAndRemainder`/`toByteArray`, `Character` supplementary methods, `LinkedHashMap(int, float, boolean)` access-order ctor, `PriorityQueue`, `Float.hashCode(float)`, `Matcher.useTransparentBounds`, `StringBuilder.codePointAt`, `String.codePointBefore`, `DateTimeFormatter.ISO_OFFSET_DATE_TIME`, `OffsetDateTime.parse(CharSequence, DateTimeFormatter)`, `DateTimeParseException.getErrorIndex`, `Period.negated`, `WeekFields.ISO`.

---

## 5. Assessment of Flagged Decisions (`DECISIONS.md`)

Executed via `harness -mode decisions`, `-mode shells`, and `-mode threadtoken`. Results: [decisions-results.json](translator/decisions-results.json).

- **D1 (Erased generics) — CONDITIONAL / NEEDS FIX (judgement + measured)**:
  The core architectural choice (erasing `List<T>` to `java.List` with `any` elements rather than Go generics) is **sound** for faithfulness: wildcards, raw types, bridge methods, and heap pollution cannot be faithfully expressed in Go generics, and `docs/design/encoding.md` should be updated to match D1 once fixed. **However**, the implementation is incomplete: as `dec_d1_generics_cce` measured (**F3**), the translator only casts at the *consumer* when the target Go type differs from `any`, omitting javac's `checkcast` when a polluted expression of static type `String` (like `sl.get(1)`) is passed to an erased `any` parameter (`identity(sl.get(1))`). The translator must emit the checkcast whenever an expression's erased descriptor return type (`java.lang.Object`) is wider than its javac-attributed static type (`String`), at the expression itself — not merely at assignment/call conversion.
- **D3 (`==` on strings refused) — NEEDS FIX (judgement + measured)**:
  Refusing `String == String` is the right default-deny policy under D4, **but** as `str_identity_hidden` and `dec_d3_string_eq_corners` proved (**F2**), only checking `ra == rStr && rb == rStr` leaves a wide silent hole: `String == Object`, `Object == Object`, `CharSequence == CharSequence`, and `Comparable == Comparable` silently fall back to Go **value equality** on strings. At minimum, `String == Object` / `Object == String` must be diagnosed at translation time, and `java.Same` comparing two Go `string` values (or `Object == Object` in general) needs an explicit policy — either runtime/static refusal or boxed string identity — rather than silently returning `true` for distinct `String` objects.
- **D2 / D23 (Typed arrays, copy-on-varargs & copy-on-`(Object[])`) — ACCEPTABLE ONLY IF STRICTLY SCOPED, RISKY (judgement + measured)**:
  Refusing `String[]` → `Object[]` assignments and generic `T[]` (`ref04`, `ref05`) is sound. Copying for `(Object[]) (Object) strArr` (`D23`) and varargs (`D2`) is a pragmatic compromise, but as `arr_covariance_leak` measured (**K3**), it silently suppresses `ArrayStoreException` and breaks write-through. Acceptable only as a documented limit if the owner explicitly accepts that `(Object[])` casts of reference arrays never throw `ArrayStoreException`; otherwise reference arrays should carry element-type metadata or diagnose `(Object[])` casts.
- **D7 (Lambda thread tokens) & D9 (Anonymous/local class `capTh`) — PASS (measured + sourced)**:
  - `dec_d7_lambda_thread` **MATCHED**: a lambda, an anonymous `Runnable`, and a method reference created on `main` (while `main` held `LOCK` and had `TL="main-tl"`) all ran on worker threads seeing the worker's thread name, `"default"` `ThreadLocal`, `holdsLock(LOCK) == false`, and properly blocked on `synchronized (LOCK)` until `main` released it.
  - `threadtoken_probe` confirmed fixed-point propagation: `PureLeaf`/`PureCaller`/`PureIface`/`PureImpl`/`returnsPureLambda` have `thread=false`, while `SyncWorker.work` propagates `thread=true` to `Worker.work`, `PureWorker.work`, and `callsWorkerIface`, and `returnsLambdaUsingThread` gets `thread=true`.
  - Source inspection ([class.go:374-377](../../internal/translate/class.go#L374-L377)) confirmed `capTh` also uses `java.Cur(this.th_)`, not raw `this.th_`.
  - Residual risk (judgement): as D7 itself notes, the fallback to the creator's token silently hides a missing `java.Bind(th)` in a framework pack; in debug/test mode, panicking on an unbound goroutine when a second thread exists would catch pack bugs rather than silently using the wrong token.
- **D12 (`ConcurrentHashMap`) & D13 (`CompletableFuture`) — PASS (measured)**:
  `dec_d12_chm_edge` and `dec_d13_cf_edge` both **MATCHED** byte-for-byte on the JVM (resize/split/colliding-key order, `putAll`, `compute`/`merge`, `CompletableFuture` dependent LIFO execution order, `CompletionException` vs `ExecutionException` wrapping).
- **D16 (Shells and `outside-closure`) — NEEDS FIX (measured)**:
  The shell mechanism keeps partial closures buildable (`CheckBuild` passed with 0 errors on `shell_probe`), **but** its safety invariant failed (**F4**): `expr.go:449` and `call.go:1417` check `!tr.emit[c.name]` instead of `!tr.converted(c.name)`, silently accepting shell `.class` literals and shell-interface lambdas without diagnostics or tainting. Also `thread.go:147` scans shell method bodies (`!tr.emit[name]` instead of `!tr.converted(name)`), which can unnecessarily infect virtual slots with `thread=true`.
- **D25 (`Math.pow` whole exponents exact, others Go's) — ACCEPTABLE WITH LIMIT OR PORT FDLIBM (judgement + measured)**:
  Whole exponents matched all tested cases (`dec_d25_math_ulps`), while fractional `Math.pow`, `exp`, `log10`, `sin`, `tan`, `cbrt` showed 1-ULP mismatches including `Math.log10(0.1)` printing `-0.9999999999999999` instead of `-1.0` (**K5**). If business services print `Math.log10` or fractional `Math.pow` without rounding, this will show up as diffs in the oracle; porting fdlibm (~500 LOC, as D25 notes) would eliminate this class of diff permanently.

---

## 6. Determinism Check

Executed via:
```bash
GOWORK=off go run docs/reviews/translator/harness/main.go \
  -mode determinism -dir docs/reviews/translator/heldout \
  -scratch "$(scratch-root)/jago-review-translate-step34"
```
**Measured result**: `Determinism check across 68 cases: 0 diffs` (identical emitted file set, byte-for-byte identical Go sources, identical diagnostics, `NotEmitted`, and `Tainted` lists across two runs). Combined with `TestDeterministic` (12 maker cases × 3), determinism passes cleanly.

---

## 7. JDK Model Semantic Audit (48 Sampled Entries + Targeted Scan)

All 6 model files (`packs/models/jdk-*.yaml`) contain **221 types and 2,137 member entries**: `jdk-lang.yaml` (70/688), `jdk-util.yaml` (51/492), `jdk-time.yaml` (22/364), `jdk-concurrent.yaml` (32/267), `jdk-stream.yaml` (42/208), `jdk-math.yaml` (4/118).

We sampled **48 evenly-spaced entries** (8 per file) plus targeted suspicious templates (all templates dropping descriptor parameters or calling Go stdlib directly), inspected their `rt/java` implementations, and executed them differentially against Temurin 21 in [modelcheck/jdk_model_probe/Main.java](translator/modelcheck/jdk_model_probe/Main.java) and [modelcheck/jdk_model_probe_part2/Main.java](translator/modelcheck/jdk_model_probe_part2/Main.java).

### 48 Evenly-Spaced Sampled Entries (8 per file, measured & sourced)

| File | Entry | Template | Result |
|---|---|---|---|
| `jdk-concurrent.yaml` | `TimeUnit.NANOSECONDS` | `java.TimeUnitNanoseconds` | OK (measured) |
| `jdk-concurrent.yaml` | `AtomicInteger.decrementAndGet()I` | `DecrementAndGet` | OK (measured) |
| `jdk-concurrent.yaml` | `AtomicLong.getAndAccumulate(JLongBinaryOperator;)J` | `GetAndAccumulate` | OK (measured) |
| `jdk-concurrent.yaml` | `LongAdder.longValue()J` | `Sum` | OK (measured) |
| `jdk-concurrent.yaml` | `Lock.tryLock()Z` | `$recv.TryLock($th)` (`thread: true`) | OK (measured) |
| `jdk-concurrent.yaml` | `Semaphore.release()V` | `Release` | OK (measured) |
| `jdk-concurrent.yaml` | `CompletionStage.thenApply(Function;)CompletionStage;` | `ThenApply` | OK (measured) |
| `jdk-concurrent.yaml` | `CompletableFuture.isCompletedExceptionally()Z` | `IsCompletedExceptionally` | OK (measured) |
| `jdk-lang.yaml` | `Object.<init>()V` | `java.NewObject()` | OK (measured) |
| `jdk-lang.yaml` | `String.toCharArray()[C` | `java.StringToCharArray($recv)` | OK (measured) |
| `jdk-lang.yaml` | `StringBuffer.toString()String;` | `ToString` | OK (measured) |
| `jdk-lang.yaml` | `Long.intValue()I` | `int32(*$recv)` | OK (measured) |
| `jdk-lang.yaml` | `Boolean.logicalAnd(ZZ)Z` | `java.And($0, $1)` | OK (measured) |
| `jdk-lang.yaml` | `Math.nextDown(D)D` | `math.Nextafter($0, math.Inf(-1))` | OK (measured incl. `±0.0`, `±MIN_VALUE` sign bits, `±Inf`, `NaN`) |
| `jdk-lang.yaml` | `Class.isPrimitive()Z` | `IsPrimitive` | OK (measured) |
| `jdk-lang.yaml` | `ClassCastException.<init>()V` | `Init0` | OK (measured) |
| `jdk-math.yaml` | `RoundingMode.UP` | `java.RoundingModeUp` | OK (measured) |
| `jdk-math.yaml` | `MathContext.DECIMAL128` | `java.MathContextDecimal128` | OK (measured) |
| `jdk-math.yaml` | `BigDecimal.<init>(String;)V` | `java.NewBigDecimalString($0)` | OK (measured) |
| `jdk-math.yaml` | `BigDecimal.multiply(BigDecimal;MathContext;)BigDecimal;` | `MultiplyContext` | OK (measured) |
| `jdk-math.yaml` | `BigDecimal.scale()I` | `Scale` | OK (measured) |
| `jdk-math.yaml` | `BigDecimal.equals(Object;)Z` | `Equals` | OK (measured) |
| `jdk-math.yaml` | `BigInteger.shiftLeft(I)BigInteger;` | `ShiftLeft` | OK (measured incl. negative shift) |
| `jdk-math.yaml` | `BigInteger.remainder(BigInteger;)BigInteger;` | `Remainder` | OK (measured on negative) |
| `jdk-stream.yaml` | `Function.apply(Object;)Object;` | `$recv($0)` | OK (measured) |
| `jdk-stream.yaml` | `ToLongFunction.applyAsLong(Object;)J` | `$recv($0)` | OK (measured) |
| `jdk-stream.yaml` | `DoubleSupplier.getAsDouble()D` | `$recv()` | OK (measured) |
| `jdk-stream.yaml` | `Stream.distinct()Stream;` | `Distinct` | OK (measured) |
| `jdk-stream.yaml` | `Stream.of(Object;)Stream;` | `java.StreamOfOne($0)` | OK (measured) |
| `jdk-stream.yaml` | `IntStream.count()J` | `Count` | OK (measured) |
| `jdk-stream.yaml` | `DoubleStream.of([D)DoubleStream;` | `java.PrimStreamOf($0)` | OK (measured) |
| `jdk-stream.yaml` | `Collectors.groupingBy(Function;Supplier;Collector;)Collector;` | `java.CollectorsGroupingByInto($0, $1, $2)` | OK (measured) |
| `jdk-time.yaml` | `DateTimeException.<init>(String;)V` | `InitM` | OK (measured) |
| `jdk-time.yaml` | `Month.OCTOBER` | `java.MonthConst(9)` | OK (measured) |
| `jdk-time.yaml` | `LocalDate.isLeapYear()Z` | `IsLeapYear` | OK (measured) |
| `jdk-time.yaml` | `Period.of(III)Period;` | `java.PeriodOf($0, $1, $2)` | OK (measured) |
| `jdk-time.yaml` | `LocalTime.compareTo(LocalTime;)I` | `$recv.CompareTo(java.Ref($0))` | OK (measured) |
| `jdk-time.yaml` | `LocalDateTime.withNano(I)LocalDateTime;` | `WithNano` | OK (measured) |
| `jdk-time.yaml` | `Duration.ofHours(J)Duration;` | `java.DurationOfHours($0)` | OK (measured) |
| `jdk-time.yaml` | `DateTimeFormatter.ISO_DATE` | `java.DateTimeFormatterISOLocalDate` | **DEFECT (F6)**: drops offset support; crashes on `OffsetDateTime` |
| `jdk-util.yaml` | `Iterator.hasNext()Z` | `HasNext` | OK (measured) |
| `jdk-util.yaml` | `List.of(10 args)` | `java.ListOf([]any{$args})` | OK (measured) |
| `jdk-util.yaml` | `NavigableSet.floor(Object;)Object;` | `Floor` | OK (measured) |
| `jdk-util.yaml` | `AbstractMap$SimpleEntry.<init>(Object;Object;)V` | `java.MapEntry(java.NewMapEntry($0, $1))` | OK (measured) |
| `jdk-util.yaml` | `Optional.or(Supplier;)Optional;` | `Or` | OK (measured) |
| `jdk-util.yaml` | `Arrays.toString([J)String;` | `java.ArraysToStringLongs($0)` | OK (measured) |
| `jdk-util.yaml` | `Collections.addAll(Collection;[Object;)Z` | `java.CollectionsAddAll($0, java.ObjectArray($1raw, $1conv))` | OK (measured) |
| `jdk-util.yaml` | `Matcher.group(String;)String;` | `GroupName` | OK (measured) |

### Additional Targeted Model Scan Findings (measured & sourced)
- **`Collection.toArray(T[])`** (`jdk-util.yaml` → `rt/java/array.go:418-420`): **DEFECT F5** (`""` instead of `java.NullString` for `String[]`).
- **`Stream.toArray(IntFunction)`** & **`Collection.toArray(IntFunction)`** (`jdk-stream.yaml`, `jdk-util.yaml`): **DEFECT F8** (silently drops `$0`, skips generator and null check).
- **`ReentrantLock(Z)`**, **`ReentrantReadWriteLock(Z)`**, **`Semaphore(IZ)`** (`jdk-concurrent.yaml`): **K6** (silently drops `fair` boolean).
- **`Math.nextUp`/`nextDown`/`scalb`/`copySign`/`IEEEremainder`/`fma`**, **`String.transform`** (incl. `null` → NPE), **`Collections.reverseOrder(null)`**, **`Number.shortValue()`**: all **MATCHED** on tested inputs (measured).
- **`EnumMap.put(Enum, Object)`** (`jdk-util.yaml`): missing entry for `EnumMap`'s narrowed parameter signature (refused cleanly as `unmodelled-member`, not silent).

---

## 8. Exact Changes Required for Acceptance

To earn **ACCEPT** (or **ACCEPT WITH NAMED LIMITS** for the documented `README.md` items), the following must be fixed and verified against the JVM:

1. **Fix F1 (`internal/translate/call.go:467`)**: For `recvIfaceSupr` (`I.super.m()`), when `f.cls.isInterface` is true, pass `this` directly (or convert to `owner.goName`) instead of calling `java.UpTo[owner.goName](this)` on an interface value. Add `obj_super_diamond` (or equivalent) to the differential suite.
2. **Fix F2 (`internal/translate/expr.go:761-777`, `rt/java`)**: Close the D3 `string-identity` bypass. Diagnose `String == Object` / `Object == String` (and `CharSequence`/`Comparable` if statically known to hold strings) at translation time, and decide how `java.Same(a, b)` handles two `string` values at runtime (never silently return `true` by Go value equality for distinct strings, or explicitly refuse/document `==` on `Object`/`CharSequence`/`Comparable` if strings can flow there).
3. **Fix F3 (`internal/translate/call.go`, `expr.go`, `conv.go`)**: Under D1, whenever a call or field read's erased JVM return/field type is `java.lang.Object` (or a wider bound) while the javac-attributed expression type is a narrower concrete type (e.g. `List<String>.get(int)` returning `String`), emit the runtime type check (`java.AStr` / `java.Cast`) at the expression site itself — even when the result flows into an `any` parameter (`identity(sl.get(1))`) or `Object` variable.
4. **Fix F4 (`internal/translate/expr.go:449`, `call.go:1417`, `thread.go:147`)**: Change `!tr.emit[c.name]` to `!tr.converted(c.name)` for class literals and lambdas (and skip shell bodies in `thread.go:147`), so D16's invariant holds everywhere.
5. **Fix F5 (`rt/java/array.go:418-420`)**: In `CollectionToArrayInto`, set `into[len(elems)]` to `As[E](nil)` (so `string` receives `java.NullString`, not `""`).
6. **Fix F6 (`packs/models/jdk-time.yaml`, `rt/java/timefmt.go`)**: Implement `DateTimeFormatter.ISO_DATE` properly with optional offset support and handle `*OffsetDateTime` in `DateTimeFormatter.Format` (or remove `ISO_DATE` from `jdk-time.yaml` so it is refused rather than silently aliased to `ISO_LOCAL_DATE`).
7. **Fix F7 (`rt/java/timefmt.go`)**: Implement `ResolverStyle.SMART` (clamping invalid day-of-month like `2023-02-29` → `2023-02-28`) as the default for `DateTimeFormatter.ofPattern`, while keeping `ISO_LOCAL_DATE` strict as on the JVM.
8. **Fix F8 (`packs/models/jdk-stream.yaml`, `jdk-util.yaml`, `rt/java`)**: Invoke the `IntFunction` `$0` in `Stream.toArray(IntFunction)` and `Collection.toArray(IntFunction)` (with null check raising NPE), or refuse these overloads instead of silently dropping `$0`.
9. **Fix F9 (`rt/java/format.go:496-510`)**: Uppercase `"NAN"` and `"INFINITY"` for `%E` and `%G` conversions.
10. **Fix F10 (`rt/java/string.go:445-524`)**: Implement Unicode `SpecialCasing.txt` 1-to-many mappings (at least the standard unconditional uppercase mappings such as `ﬁ`/`ﬂ`/`ﬀ`/`ﬃ`/`ﬄ`) and match JDK's `ConditionalSpecialCasing.isFinalCased` for Greek final sigma.
11. **Fix F11 (`rt/java/system.go:380-398`)**: Retain the initial `<clinit>` throwable on `ClassInit` and attach it as the cause of `NoClassDefFoundError` on subsequent accesses.
12. **Fix F12 (`internal/translate`)**: Populate the source line number on native-method diagnostics (not `:0:`).

*(Recommended cleanup, non-blocking: add `EnumMap.put(Ljava/lang/Enum;Ljava/lang/Object;)Ljava/lang/Object;` to `jdk-util.yaml`, update `docs/design/encoding.md` to reflect D1 once F3 is fixed, and consider porting fdlibm for D25 so `Math.log10(0.1)` and fractional `Math.pow` do not drift by 1 ULP.)*
