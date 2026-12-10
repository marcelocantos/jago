# Round 2 held-out list

Frozen before any of these programs was translated. JDK preflight: Temurin 21.0.13.1, `javac` of every source below exited 0. Outcomes are not known yet. Do not edit a case after the translator run in order to change its outcome.

Each program is plain Java 21, package `cases.<name>`, class `Main`. The harness records JVM stdout, stderr and exit status, then translates commit `97015d2a`.

| Case | What it is for |
| --- | --- |
| r2_f1_iface_chain | F1: interface `B.super` from an interface that extends B |
| r2_f1_iface_diamond_args | F1: diamond `Q.super` / `R.super` with an argument |
| r2_f1_class_super | F1: a class calls `B.super` and an interface calls `A.super` |
| r2_eq_app_positions | allowed `==` on fields, array slots, returns, null |
| r2_eq_boxes_enums_records | cache boundaries, enums, record identity |
| r2_eq_generic_bound | `==` on a type variable bounded by an application type |
| r2_eq_constants_null | compile-time String constants and null |
| r2_eq_lookthrough | single-assign local of Integer; refused methods are not called |
| r2_eq_string_sites | String-capable `==` in fields, arrays, returns, wildcards, ternary, if, index |
| r2_erasure_polluted | F3: polluted `List.get` into a local, a generic call, unbox |
| r2_erasure_wildcard_raw | wildcard get and a raw field read |
| r2_erasure_generic_array | generic array store, right and wrong element |
| r2_erasure_bridge | bridge checkcast on an overridden getter |
| r2_erasure_intersection | `T extends CharSequence & Comparable<T>` |
| r2_erasure_lambda_ref_cond | checkcast in a lambda, method reference, conditional |
| r2_erasure_varargs_heap | `(Object[])` of a `String[]` held in `Object`, then a bad store |
| r2_varargs_app_refuse | `String[]` passed to an application `Object...` |
| r2_arr_covariance_refuse | `String[]` passed as `Object[]` |
| r2_col_sublist_nest | `subList` of `subList`: set, add, remove |
| r2_col_map_views | keySet/values removal, `setValue`, entry after mutation |
| r2_col_nav_windows | descendingMap, navigableKeySet, head/tail |
| r2_col_listof_copyof | `List.of` / `copyOf` null and mutation |
| r2_col_aslist_mut | `Arrays.asList` set, sort, replaceAll, raw wrong-type set |
| r2_col_failfast | iterator fail-fast on a list and a subList |
| r2_col_unmod | unmodifiable list and map follow the backing collection |
| r2_arr_clone_multi | shallow clone, multi-dimensional identity |
| r2_arr_arraycopy | overlap both ways, wrong component type, null, bounds |
| r2_arr_fill_sort_search | fill, sort, binarySearch, equals, deepToString, NaN |
| r2_fmt_flags | width, precision, grouping, hex, `%b` `%c` `%n` `%%`, BigInteger |
| r2_fmt_index_bad | argument index, `<`, bad conversions and their messages |
| r2_fmt_specials | F9: `%E` `%G` `%A` non-finite, Float, `valueOf(char[])` |
| r2_fmt_formattable | `%s` on a `Formattable` |
| r2_math_sin_cos | bits of `Math` and `StrictMath` sin/cos |
| r2_math_other | other ported functions, including round-1 inputs |
| r2_case_special | ligatures, final sigma, supplementary, ignore-case |
| r2_case_locale | Turkish, Azeri and Lithuanian `Locale` overloads |
| r2_clinit_order | hierarchy, interface defaults, constant vs non-constant |
| r2_clinit_cycle_fail | static cycle; failed init and the retry cause chain |
| r2_time_smart | `ofPattern` SMART versus ISO strict |
| r2_time_iso | `ISO_DATE` and `BASIC_ISO_DATE` with an offset |
| r2_time_duration | Duration/Period parse and normalise, Instant range, `ChronoUnit.between` |
| r2_time_pattern_opt | optional section and pattern letters the runtime may not have |
| r2_time_zone_const | constant `ZoneId.of("Europe/Paris")` |
| r2_time_zone_runtime | non-constant region id, and fixed offsets |
| r2_svc_layered | generic repository, Optional chain |
| r2_svc_streams | groupingBy, partitioningBy, flatMap, stable sort, limit/skip |
| r2_svc_parallel | `Stream.parallel` |
| r2_svc_sealed | sealed type-pattern switch, text block, instanceof |
| r2_pattern_refuse | record deconstruction pattern |
| r2_svc_exceptions | cause, suppressed, checked exception from a lambda |
| r2_svc_money | BigDecimal with MathContext |
| r2_svc_uuid_text | UUID, charsets, Character, radix, hashCode |
| r2_svc_builder | StringBuilder |
| r2_cc_chm | ConcurrentHashMap compute and iteration while putting |
| r2_cc_cf | thenCombine, handle, exceptionally, allOf |
| r2_cc_exec | single-thread executor, ordered get, failed task |
| r2_cc_latch | CountDownLatch, CyclicBarrier, Semaphore |
| r2_cc_lock | ReentrantLock Condition |
| r2_cc_threadlocal | ThreadLocal and withInitial |
| r2_cc_interrupt | interrupt of sleep, then join |
| r2_cc_sync_volatile | synchronized on the class object, volatile hand-off |
| r2_cc_timer_phaser | Phaser and ScheduledExecutorService |
| r2_diag_twenty | twenty diagnosed constructs, main calls none |
| r2_f4_shell | shell class literal, lambda and static call; only Main requested |
| r2_f12_native | native method, diagnostic line |
| r2_model_lang | JDK model sample, lang |
| r2_model_util | JDK model sample, util |
| r2_model_time_math | JDK model sample, time and math |
| r2_model_conc_stream | JDK model sample, concurrent and stream |

69 programs. `r2_f4_shell/request.txt` asks the translator for `Main` only.
