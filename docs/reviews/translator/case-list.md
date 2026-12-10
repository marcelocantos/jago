# Pre-Run Held-Out Differential Case List

Frozen prior to running any held-out case against the translator or Go runtime.
Total held-out cases: **68**.

## 1. Integers (8)

1. `int_compound_narrow` — overflow in every arithmetic/shift/unary operator, compound assignments with implicit narrowing (`byte +=`, `byte -=`, `char *=`, `short >>>=`, `short /=`, `byte |=`, `char -=`).
2. `int_div_rem_edge` — division and remainder by zero (int/long, exception class & message), `MIN_VALUE / -1`, `MIN_VALUE % -1`, compound `/=`/`%=` on `MIN_VALUE` and `-1`, negative operands.
3. `int_shifts_mixing` — shifts (`<<`, `>>`, `>>>`) by negative and oversized counts, `int`/`long`/`char`/`byte`/`short` mixing, unary promotion before `>>>`.
4. `prim_casts_all` — casts between every pair of primitive types, including `NaN`, `+Infinity`, `-Infinity`, out-of-range doubles/floats cast to `int`/`long`/`short`/`byte`/`char`.
5. `int_cache_identity` — `Integer`/`Long`/`Short`/`Byte`/`Character`/`Boolean` cache identity (`==`/`!=` on -129, -128, 0, 127, 128) and unboxing `==`.
6. `parse_int_long_edge` — `Integer.parseInt` and `Long.parseLong` edge inputs (`""`, `"+"`, `"-"`, `"+42"`, `"-0"`, `"007"`, MIN/MAX/overflow, radices 2/16/36/invalid, whitespace, null) and exact `NumberFormatException` messages.
7. `int_math_radix` — `Math.floorMod`/`Math.floorDiv` (int/long, negative/MIN_VALUE/zero), `Integer`/`Long` `toBinaryString`/`toHexString`/`toOctalString` on negatives, `numberOfLeadingZeros`/`bitCount`/`rotateLeft`/`divideUnsigned`/`remainderUnsigned`.
8. `char_supplementary` — `Character` methods on BMP and supplementary code points (`U+1F600`, `U+10400`, `U+1D400`, `ß`, `Σ`, surrogates).

## 2. Floating Point (5)

9. `fp_tostring_magnitudes` — `Double.toString` and `Float.toString` across magnitudes, subnormals, infinities, NaN, and exponent switch points (`1e-4`, `1e-3`, `1e6`, `1e7`, etc.).
10. `fp_printf_rounding` — `%f`/`%e`/`%E`/`%g`/`%G` formatting and rounding mode on half-way values, negatives, `-0.0`, NaN, Infinity, flags/width/precision.
11. `fp_math_round_sums` — `Math.round` on float/double halves/negatives/extremes/NaN, `Math.rint`/`floor`/`ceil`, non-FMA `a * b + c` sums.
12. `fp_nan_semantics` — NaN comparisons (`<`, `<=`, `>`, `>=`, `==`, `!=`), `Double.compare`/`Float.compare`, NaN in `Arrays.sort` and `List.sort`, NaN as `HashMap` key / `HashSet` element, `Double.equals`.
13. `fp_neg_zero` — `-0.0` vs `0.0` in `==`, `<`, `>`, `Double.equals`, `Double.compare`, `Float.compare`, `hashCode`, `HashMap`, `TreeSet`, `Math.min`/`max`, `1.0/-0.0`.

## 3. Strings (8)

14. `str_surrogates_utf16` — surrogate pairs through `length`, `charAt`, `substring` (including splitting a pair), `codePointAt`, `codePointBefore`, `codePointCount`, `offsetByCodePoints`, `indexOf(int)`, `lastIndexOf(int)`, `toCharArray`.
15. `str_case_locale` — `toUpperCase`, `toLowerCase`, `equalsIgnoreCase` with `ß`, `İ`, `i`/`I`, Greek final sigma, `ﬁ`, `ǅ`.
16. `str_split_edge` — `String.split` with regex metacharacters, limits (`-1`, `0`, `1`, `2`, `5`), trailing/leading empties, empty string, non-matching delimiter.
17. `str_format_flags` — `String.format` with all flags, argument indices (`%2$s`, `%<s`, mixed), conversions, null handling, format exceptions.
18. `str_compare_hash` — `compareTo` (including UTF-16 surrogate vs BMP `U+E000` ordering!), `compareToIgnoreCase`, `hashCode` of non-ASCII/CJK/emoji, `intern`.
19. `str_identity_hidden` — `String` `==`/`!=` through `Object` variables, ternaries, `switch` on String, `null` comparisons.
20. `str_builder_surrogates` — `StringBuilder` `insert`/`delete`/`deleteCharAt`/`replace`/`reverse` with surrogate pairs, `setCharAt`, `appendCodePoint`, `substring`, `indexOf`.
21. `str_modern_concat` — text blocks with escapes (`\s`, `\`, indentation), `repeat`, `strip` vs `trim` on Unicode whitespace, `isBlank`, `chars()`/`codePoints()` streams, concatenation of null/char/primitives/boxed/null-returning `toString()` in every order.

## 4. Objects, Classes, Records, Enums, Generics, Arrays (11)

22. `obj_init_order_inherit` — 3-level inheritance static & instance initialisation order, instance initialiser blocks, overridden method called from superclass constructor observing default values, `this` escaping during construction.
23. `obj_super_diamond` — multi-level `super` calls, interface default diamond resolution (`B.super.m()`, `C.super.m()`), class-wins-over-default.
24. `obj_eq_hash_tostring` — default `equals` identity, custom `equals`/`hashCode`/`toString`, `Objects` helpers, `getClass()`, `Class.isInstance`/`cast`/`getSuperclass`.
25. `obj_records_advanced` — records with compact constructors (normalising & throwing), custom accessors, generic records, nested records in `HashMap`/`HashSet`, `null`/`-0.0`/`NaN` record components.
26. `obj_enums_advanced` — enums with constant bodies, fields/ctors, `values()` order, `valueOf` failure message, `EnumMap`/`EnumSet` order, `switch` on enum with/without default & null.
27. `obj_inner_anon_capture` — inner classes capturing outer state (`Outer.this`), multi-level inner classes, local classes capturing mutated locals via arrays, anonymous classes extending concrete classes and implementing interfaces.
28. `obj_generics_erasure` — generic methods with bounded/multi-bounded types, wildcards, raw types, heap pollution triggering `ClassCastException` at the exact read site with JVM message, multi-level generic bridge methods.
29. `arr_multidim_clone` — multidimensional/jagged arrays, dimension evaluation order, `NegativeArraySizeException`, `clone()` on arrays and `Cloneable` hierarchy, `CloneNotSupportedException`.
30. `arr_aslist_writethrough` — `Arrays.asList` write-through semantics (`set` & backing array mutation), `UnsupportedOperationException` on structural ops, `Arrays.copyOf`/`copyOfRange`/`equals`/`deepEquals`/`deepToString`/`fill`/`binarySearch`.
31. `arr_sort_stability` — `Arrays.sort` stability on equal keys, primitive `double[]` sort (`-0.0`/`0.0`/`NaN`), custom `Comparator`, comparator violating contract (`IllegalArgumentException`).
32. `arr_covariance_leak` — `String[]` passed to `Object...` varargs and mutated, `(Object[])` cast of `String[]` hidden as `Object` and storing an `Integer` (`ArrayStoreException` vs copy), `instanceof Object[]`.

## 5. Exceptions (8)

33. `exc_finally_override` — `finally` overriding returns, throws, throw-with-return, and `break`/`continue` in loops.
34. `exc_nested_suppressed` — nested try with rethrow, multi-catch, `addSuppressed`/`getSuppressed`, try-with-resources close order (3 resources), body+close exceptions, init-failure close, null resource.
35. `exc_static_init_fail` — exception in static initialiser throwing `ExceptionInInitializerError` on first use and `NoClassDefFoundError` on second use.
36. `exc_custom_chains` — custom exception hierarchy `getMessage`/`toString`/`getCause`/`initCause` across all constructor forms.
37. `exc_catch_hierarchy` — `catch` of `RuntimeException` vs `Exception` vs `Error` vs `Throwable` across JVM-raised exceptions: NPE (JEP 358 messages), `ArithmeticException`, `ArrayIndexOutOfBoundsException`, `NegativeArraySizeException`, `NumberFormatException`, `ClassCastException`, `ConcurrentModificationException`, `UnsupportedOperationException`, `NoSuchElementException`.
38. `exc_uncaught_exit` — uncaught exception escaping `main`, verifying exit status 1 and stderr shape.
39. `exc_try_in_loop_lambda` — `try`/`catch`/`finally` inside lambdas, switch expressions (`yield`), labelled `break`/`continue` crossing nested `try`/`finally` and `synchronized`.
40. `exc_npe_eval_order` — evaluation order of receiver, arguments, array/index/rhs before NPE and bounds check.

## 6. Collections and Streams (10)

41. `col_hashmap_order` — `HashMap`/`HashSet` iteration order across colliding Strings, Integers > table size, Longs, enums, records, mixed keys through growth, removal, re-insertion, `putAll`, and copy constructors with varied capacities.
42. `col_linked_hashmap` — `LinkedHashMap` insertion order and access order (`get`, `put`, `getOrDefault`, `compute`), `LinkedHashSet`.
43. `col_treemap_nav` — `TreeMap`/`TreeSet` with natural order, null-accepting comparator, null NPE, navigable methods, `subMap`/`headMap`/`tailMap` view mutations.
44. `col_immutable_of` — `List.of`/`Set.of`/`Map.of`/`copyOf` null handling, duplicate key/element exceptions, mutation `UnsupportedOperationException`, `contains(null)`/`containsKey(null)`.
45. `col_map_compute_merge` — `computeIfAbsent`/`computeIfPresent`/`compute`/`merge`/`putIfAbsent`/`replace`/`replaceAll` semantics with `null` values.
46. `col_collectors` — `Collectors.groupingBy` (1/2/3-arg), `toMap` (duplicate key message, merge, supplier, null value NPE), `partitioningBy`, `joining`, `summarizingInt`, `collectingAndThen`.
47. `col_streams_ops` — `sorted` stability, `flatMap`, `distinct`, `limit`, `skip`, `reduce`, `IntStream.range`/`rangeClosed`, `boxed`, `takeWhile`/`dropWhile`, laziness & short-circuit side-effect ordering.
48. `col_iterators_views` — `Iterator.remove` (and `IllegalStateException`), `ListIterator`, `subList` live views & CME, `Collections.unmodifiable*` live views & UOE.
49. `col_array_deque` — `ArrayDeque` full operations, `descendingIterator`, null NPE, empty `pop`/`remove` `NoSuchElementException`.
50. `col_priority_queue` — `PriorityQueue` ordering, custom comparator, `poll`/`peek`/`remove`, null NPE (expected diagnostic if unmodelled).

## 7. BigDecimal / BigInteger (4)

51. `bd_rounding_modes` — every `RoundingMode` (`UP`, `DOWN`, `CEILING`, `FLOOR`, `HALF_UP`, `HALF_DOWN`, `HALF_EVEN`, `UNNECESSARY`) on positives and negatives.
52. `bd_divide_scale_strings` — `divide` with/without scale, non-terminating exception message, `setScale` (incl. negative scale), `stripTrailingZeros` (incl. `0.00`), `toString`/`toPlainString`/`toEngineeringString`.
53. `bd_eq_cmp_ctor` — `equals` vs `compareTo`, `hashCode` in `HashSet`, `new BigDecimal(double)` vs `valueOf` vs `String`, `MathContext`, `precision`/`scale`/`unscaledValue`/`movePoint*`.
54. `bi_arithmetic_edge` — large (>128/512-bit) `BigInteger` ops, `mod` vs `remainder` on negatives, `modInverse`, `modPow`, `gcd`, `pow`, `shiftLeft`/`shiftRight` on negatives, bitwise ops, `toString(radix)`, `toByteArray`.

## 8. java.time (5)

55. `time_localdate_arith` — `LocalDate` month-end clamping, leap years (2000/1900/2024/2100), `withDayOfMonth`, `toEpochDay`/`ofEpochDay`, negative/zero years.
56. `time_period_duration` — `Period` and `Duration` normalisation, arithmetic, negative `Duration.toString` formatting, component getters.
57. `time_formatter_parse` — `DateTimeFormatter` patterns, ISO constants, `DateTimeParseException` messages, `2023-02-29` parsing.
58. `time_conversions_chrono` — `Instant`/`LocalDateTime`/`OffsetDateTime`/`ZoneOffset` conversions, `ChronoUnit.between`, `ZoneId.of` fixed offset vs region (`Europe/Paris`).
59. `time_week_fields` — `WeekFields.ISO` week-of-week-based-year and week-based-year (expected diagnostic if unmodelled).

## 9. Regex (4)

60. `regex_quantifiers_lookaround` — greedy/lazy/possessive quantifiers, atomic groups, positive/negative lookahead & lookbehind (incl. bounded variable-length lookbehind), backreferences, named groups.
61. `regex_matcher_replace` — `Matcher` `find`/`matches`/`lookingAt`/`group`/`start`/`end`/`region`/`useTransparentBounds`/`appendReplacement`/`appendTail`, `replaceAll`/`replaceFirst` with `$1`/`${name}`/`\$`/`\\`, `quoteReplacement`.
62. `regex_flags_unicode` — `Pattern` flags (compile & inline), Unicode classes (`\p{L}`, `\p{Lu}`, `\p{Nd}`, `\p{IsAlphabetic}`, `\P{ASCII}`), class intersection `[a-z&&[^bc]]`, nested union, `PatternSyntaxException` details.
63. `regex_backtrack_perf` — backtracking patterns (`(a+)+b`, `(a*)*b`, zero-width `(a*)*`) testing correctness and hang resistance.

## 10. Concurrency (5)

64. `conc_sync_wait_notify` — `synchronized` re-entrancy, `Thread.holdsLock`, deterministic `wait`/`notify`/`notifyAll` ping-pong hand-off, `IllegalMonitorStateException`.
65. `conc_executor_future` — `ExecutorService` with ordered `Future.get`, `ExecutionException` wrapping, `cancel`/`CancellationException`, `TimeoutException`, `invokeAll`, `shutdown`/`awaitTermination`.
66. `conc_completable_future` — `CompletableFuture` chains, `CompletionException` vs `ExecutionException` wrapping, non-double-wrapping, dependent execution order.
67. `conc_atomics_chm_latch` — `AtomicInteger`, `AtomicReference`, `LongAdder`, `CountDownLatch`, `ConcurrentHashMap.compute`/`computeIfAbsent`/`merge` with deterministic aggregation.
68. `conc_threadlocal_interrupt` — `ThreadLocal` per logical thread, `Thread.join`, `InterruptedException` on already-interrupted thread across `sleep`/`wait`/`CountDownLatch.await`, interrupt flag clearing, uncaught exception in spawned thread.
