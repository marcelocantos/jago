# Translator review, round 3

Subject `36ac0e5514c8fe910ed9c55497e7f60688cb114d`. Independent reviewer GPT-6.2 Astra. The held-out plan was fixed before running the product. The original JVM is the reference for all value comparisons.


## Verdict

**REJECT.** A translated static field increment drops an application call, a legal lambda interface generates uncompilable Go, and eight of fifteen harder inputs for hand-supported URI and regex members return incorrect results. The official tests passed in both JDK configurations. Fresh seeds and programs establish the failures below.

| Priority | Measured finding | Required for acceptance |
| --- | --- | --- |
| 1 | init_static_qualifier loses the effects of q() in q().x++. | Preserve expression evaluation before the static access, including exceptions, or diagnose the expression. |
| 1 | sam_f and drop_01 through drop_40 emit an adapter field and method named f. The internal diagnostic is located at Main.java line 12 but the package still fails the Go compiler. | Allocate a collision-free name or refuse without emitting invalid Go. |
| 1 | service_sorted drops three upstream callbacks. service_literal changes a lone high surrogate from 55296 to 65533. | Preserve traversal and UTF-16 units, or diagnose at the layer that can still identify the input. |
| 2 | regex_find_i, regex_region, regex_result_start, regex_flags and held21/regex_surrogate give wrong positions, replacement text, region results or flags. uri_ascii, uri_compare, uri_equal and uri_hash disagree on normalization, equality, ordering or hashing. | Repair or restrict the exposed operations and verify through callers. |
| 2 | New list, map and deque seeds disagree on exceptions, contents and diagnostic text. | Reduce the twelve witnesses below. Fix defined cases or explicitly identify the violated Java precondition for each exclusion. |
| 2 | Five removed overrides still translate in all three call forms. Two SAM descriptors have representation-only credit. | Make pruning and coverage claims match the supported dispatch routes and their JVM evidence. |

The first two mechanisms are visible in the frozen source. The static-field branch in internal/translate/expr.go returns the field before evaluating its qualifier. The application interface emitter in internal/translate/class.go writes a literal field f and then the independently named Java method on the same struct. The isolated Java sources, JVM observations and compiler results establish the product impact. [Static access](translator-round3/held21/init_static_qualifier/Main.java) · [isolated lambda](translator-round3/controls/sam_f/Main.java) · [control results](translator-round3/controls-results.json).

## Evidence inventory

Measured by an independent YAML parse, the six model files expose 2,125 distinct descriptors and the coverage table contains exactly those 2,125. Of these, 1,722 have generator credit, 401 have hand-case credit (192 case, 192 case-noargs, 17 case25) and two have neither. The latter are BooleanSupplier.getAsBoolean and ToIntBiFunction.applyAsInt. Their recorded justification is their functional-interface representation. This is an exception to the stated two-way evidence rule.

[Generator audit and sample rule](translator-round3/generator-scope.md) · [60 operation witnesses](translator-round3/coverage-witnesses.tsv) · [40 judgements on hand evidence](translator-round3/case-audit.tsv) · [complete inventory check](translator-round3/inventory.txt).

The sixty selected descriptors each have an identifiable operation, including a callback whose reduction result depends on its invocation. Only zero timeouts were found for BlockingQueue.poll(long, TimeUnit). A timed wait with a non-zero duration is unverified. Coverage attaches to entry into the enclosing translated method. A row does not certify that all paths to a member ran, that an argument reached a boundary, or that both a callback and its exception path were observed.

[The frozen held-out plan](translator-round3/PRERUN.md) names 42 Java 21 programs and eight Java 25 programs. The [known-difference assessment](translator-round3/limits.md) distinguishes the limits judged inherent from deterministic observable behaviour requiring a fix or restriction.

## Case-only evidence under harder inputs

Measured on JDK 21. Seven of the fifteen harder programs matched and eight produced different stdout with no diagnostics. All fifteen translated to identical bytes and diagnostics on a second pass. The [case results](translator-round3/hand-results.json) retain stdout, exit status and diagnostics. Each [Java input](translator-round3/hand) is named for its member.

| Program | JVM | Translated Go |
| --- | --- | --- |
| regex_find_i | true:2:56832 | true:3:98 |
| regex_region | true | false |
| regex_result_start | 0?1? | 0😀 |
| regex_flags | 320 | 0 |
| uri_ascii | http://x/%C3%A9?q=%C3%A5 | http://x/e%CC%81?q=a%CC%8A |
| uri_compare | 0 | 32 |
| uri_equal | true | false |
| uri_hash | -362406731 | -2050888491 |

The JVM accepts a region beginning inside a surrogate pair. Zero-width replacement advances to a UTF-16 position the Go matcher skips. Embedded regex flags affect the flags query. The URI programs distinguish percent-escape hex case, NFC composition before ASCII encoding, and the hash of an escaped URI with a port. A caller using a URI as a map key can observe equality as well as a different serialized value.

Matches were regex_appendtail, regex_hitend, regex_quote, regex_reset, regex_result_group, regex_start_named and uri_norm.

## Held-out Java 21 results and determinism

Measured against the JVM, 37 matched, one was refused and four differed. All 42 generated identical file bytes and diagnostics on their two translations. Every generated package built. The refusal in finally_throw identifies the removed zero-argument IllegalStateException constructor at Main.java line 12. The old harness initially labels a reached diagnostic stub as a mismatch. The recorded diagnostic and panic identify the same called method.

| Program | JVM | Translated Go | Observable difference |
| --- | --- | --- | --- |
| init_static_qualifier | `q3`, then `4` | `3`, then `4` | `q().x++` loses evaluation of the qualifier. The field increment itself succeeds. The missing call could have any application side effect. |
| service_sorted | `0:3` | `0:0` | A zero downstream limit preserves the sum but skips all three calls to an upstream peek before sorted(). A service counter or thrown callback can distinguish the paths. |
| service_literal | `55296` | `65533` | Reading charAt(1) from the request constant returns U+FFFD in place of its lone high surrogate. A UTF-16 validator would classify the value differently. |
| regex_surrogate | `0`, then `1` | `0` | A zero-width lookahead on one supplementary character skips the second UTF-16 position. |

**MATCH** anonymous_capture, boxed_conditional, concat_null, default_static, enum_body, eval_array_bounds, eval_array_null, eval_compound_byte, eval_compound_char, eval_shift_long, eval_unbox_arg, finally_break, finally_return, float_nancast, float_signedzero, generic_bridge, generic_pollution, init_ctor_dispatch, init_diamond, init_forward, inner_capture, int_min_div, label_continue, latch_handoff, record_accessor, record_nested, regex_region, regex_split, regex_unicode, resource_suppressed, sealed_guard, service_money, service_time, switch_collision, switch_null, sync_reentrant, varargs_box.

**REFUSED** finally_throw.

**MISMATCH** init_static_qualifier, regex_surrogate, service_literal, service_sorted.

[Per-case stdout, diagnostics and determinism](translator-round3/held21-results.json) · [Java sources](translator-round3/held21).

## Round two rechecked

The original thirteen programs ran on JDK 21 and through the frozen translator. For each row, the independent variations have the same suffix with prefixes var1 and var2. Across the originals and all 32 variations, the baseline environment produced 31 MATCH, five REFUSED and nine MISMATCH. The separate locale configurations below change two English matches to six runtime differences. [Per-program JVM and Go results](translator-round3/r2-results.json) · [variation sources](translator-round3/variations) · [original programs](translator-round2).

| Original | Decision | Results on original and both variations |
| --- | --- | --- |
| r2_clinit_order | FIXED | All three initialization logs match. |
| r2_col_aslist_mut | FIXED | All three backing-array mutation and exception results match. |
| r2_col_failfast | FIXED | All three iterator and mutation transcripts match. |
| r2_col_listof_copyof | FIXED | All three immutable-list validation transcripts match. |
| r2_col_sublist_nest | FIXED | All three nested-view and root contents match. |
| r2_fmt_flags | FIXED | All three flag, conversion and exception transcripts match. |
| r2_fmt_formattable | FIXED | All three custom Formattable callback transcripts match. |
| r2_fmt_index_bad | FIXED | All three argument-index transcripts match. |
| r2_model_lang | FIXED | All three language-library programs match. |
| r2_time_pattern_opt | DIAGNOSED | Main.java lines 13–15 on the original and line 14 for each variation. Refusing unsupported literal patterns is fair. |
| r2_cc_chm | NOT FIXED, acceptable named limit | The original traversal guard is 3 on the JVM and 2 in Go. Variations give 5:5 versus 4:5 and 6:6 versus 5:6. Final contents agree. A caller cannot require one traversal count during concurrent-map mutation. |
| r2_erasure_varargs_heap | NOT FIXED, loud limit | The JVM accepts the dynamic array cast. Go throws UnsupportedOperationException. Both new arrays, Integer[] and String[][], have length one on the JVM and hit the same refusal in Go. There is no source diagnostic. |
| r2_math_sin_cos | NOT FIXED, acceptable named limit | For cos(MAX_VALUE), raw bits end in ab76 on the JVM and ab75 in Go. Variation one gives 3fd7ffdfb4c5308f versus 3fd7ffdfb4c53090. Variation two gives 7ff0000000000001 versus 7ff8000000000000. The intrinsic and NaN payload do not promise exact cross-platform bits. |

Round two's additional (b) judgements were the fair-lock constructors, locale-sensitive case mapping, polluted collections and the pattern, nested-list and array-component cases in the table. Both fairness variants diagnose the three constructors at Main.java line 14. Refusal is appropriate. In Turkish, Azeri and Lithuanian, both case-mapping variations produce locale-specific text on the JVM. Go refuses the operation at runtime in all six comparisons. This removes the silent English substitution but gives neither the JVM answer nor a translation-time diagnostic. The four additional polluted-collection challenges var1_polluted, var2_polluted, min_raw and max_raw matched. Round two supplied no failing program for the wider internal-cast claim, so these four matches do not establish a general fix. [Locale pairs](translator-round3/locale.json) · [raw-collection controls](translator-round3/pollution-results.json).


## Generator evidence

On OpenJDK 21.0.13.1 all eleven families regenerated their eight committed seeds with the maker's target. All 88 uncapped JVM transcript digests agreed with the repository. The official `translate-diff` replay and coverage gate passed. An independent checksum pass over the committed compressed data agreed with all 176 declared JDK 21 and 25 digests. The latter checks storage integrity only. This review did not run pre-repair commits to estimate the maker's historical defect counts. [Regeneration](translator-round3/evidence/genuine-foreground.log) · [replay](translator-round3/evidence/replay-foreground.log) · [digest inventory](translator-round3/trace-integrity.tsv).

**Unseen maker seeds.** I chose consecutive integers 101 through 140 for every family and kept the committed operation count for that family. All 440 JVM reference runs completed. Go matched 428. Big numbers, concurrent collections, Formatter, misc, numbers, streams, strings and time each matched 40/40. Lists matched 39/40, maps 32/40 and queues 37/40. [Twelve first divergences with exact JVM and Go answers](translator-round3/fresh-divergences.tsv) · [full replay](translator-round3/evidence/fresh-replay.log) · [compressed references, seeds and digests](translator-round3/traces/maker-fresh).

| Family and seed | First failing operation | JVM versus Go |
| --- | --- | --- |
| lists 114 | #4326 reversed sequenced addFirst | ConcurrentModificationException versus UnsupportedOperationException |
| maps 101, 105, 106 | #286 EnumMap key-view bulk removal, #2073 entry-view toArray, #4237 entries compared | ArrayIndexOutOfBoundsException versus true, [RED=4] and false respectively |
| maps 109 | #2531 Map.copyOf | NullPointerException versus duplicate-key IllegalArgumentException |
| maps 112 | #4620 TreeSet constructor | Both throw ClassCastException. Go leaks its internal type name *java.unmodifiableEntry. |
| maps 128 | #4569 Set.copyOf | JVM returns a set. Go throws duplicate-element IllegalArgumentException. |
| maps 136, 140 | #2565 and #989 sequenced removeLast | Both throw ClassCastException. The source and destination class names are reversed. |
| queues 113, 117, 135 | #4323, #1635 and #3045 reversed deque toArray | JVM returns arrays containing null slots. Go throws ConcurrentModificationException. |

These are twelve trace counterexamples. They do not establish twelve independent specification violations. For example, the maker's maps key Ck tests equality by id but computes its hash modulo a separately chosen number. Equal keys can have unequal hashes. This matters for the copyOf cases. A claim about compliant keys or the earliest state corruption needs a reduced program with valid key contracts and valid iterator use. The Java-versus-Go observations stand for these generator inputs.

**Independent distributions.** I replaced the input generators and JVM recordings, and ran the frozen TestGenerators entry point unchanged. The six directed families used six seeds at 128 operations each. Seven stateful programs used two seeds at 5,000 operations each. Three follow-up programs used the same two long seeds after narrowing the operations to supported overloads. Across 56 program/seed pairs, 31 matched, seven diverged and eighteen were excluded by a translation-time diagnostic on one of five generator programs. The official test rejects those programs before replay. Extra dumps of their diagnostic stubs are not semantic comparisons. [Directed programs](translator-round3/generators) · [stateful programs](translator-round3/stateful) · [stream follow-up](translator-round3/flow) · [list and decimal follow-ups](translator-round3/more).

| Family | Inputs and observations |
| --- | --- |
| Lists | auditlists 6/6 and deeplists 2/2 matched while mutating nested views and retaining iterators. walklists was refused at line 21 for the indexed listIterator overload. |
| Maps | auditmaps 6/6 and walkmaps 2/2 matched. The tested reversed-map compute, merge, putIfAbsent, putFirst and putLast sequences produced the JVM order. |
| Formatter | auditformat 6/6 and walkformat 2/2 matched the generated flag and width combinations and exceptional paths. |
| Time | audittime matched five seeds. Seed 5 first differed at #1, quarter then year in the JVM's exception versus year then quarter in Go. All 128 differences were field order. In walktime, seed 7717 first differed at #3, JVM xBC versus runtime refusal of G. Seed 7733 first differed at #1, JVM -70002AD01AD versus the same refusal. The counts were 2,654 and 2,642 runtime refusals, plus 494 and 310 field-order differences. |
| Strings | auditstrings was refused at line 17 for insert(int, CharSequence). In walkstrings, seed 7717 first differed at #126, JVM hash -395765430, and 7733 at #50, JVM hash 1163399339. Go refused lowercasing a capital sigma alongside a supplementary character. All 398 and 438 differences respectively had that form. |
| Streams | auditstreams was refused at lines 17, 20 and 21 for findFirst, onClose and limit overloads. walkstreams was refused at line 21 for onClose. The clean flowstreams program found 141 and 133 differing upstream callback traces. At #39 in 7717 the JVM called peek with -1, null, 0. At #12 in 7733 it called peek with 1, -2, 2, 0, 2. Go called neither sequence. |
| Big numbers | walkbignum was refused at line 15 for remainder(BigDecimal, MathContext). The supported rounddecimal variation challenged all rounding modes and matched both seeds. |

The compressed paired traces preserve every differing operation in the independent runs. The adjacent diff JSON files index those operations and the four official logs give the first JVM/Go pair on each diverging seed. I discarded an exploratory recording made without javac's parameter names and repeated the experiment with the maker's debug and parameter flags so exception-text differences have comparable provenance. [Traces and indices](translator-round3/traces) · [directed log](translator-round3/evidence/audit.log) · [stateful log](translator-round3/evidence/walk.log) · [clean stream log](translator-round3/evidence/flow.log) · [list and decimal log](translator-round3/evidence/more.log).


## Removed-member enforcement

The prior model (parent of 48dc898a) had 2,418 descriptors. Its set difference against the frozen model is 293 removals and zero additions. For the forty selected removals I checked javac's fully resolved call descriptor against both inventories. This matters for Matcher.reset, whose formal parameter is CharSequence even when the source supplies a String. [Forty resolved descriptors](translator-round3/removed-descriptors.tsv) · [Java programs](translator-round3/removed) · [per-route diagnostic and emitted-body audit](translator-round3/removed-audit.tsv) · [JVM results and exact compiler errors](translator-round3/removed-results.json).

**35 of 40** produced unmodelled-member diagnostics at Main.java lines 13, 14 and 15 for direct invocation, a bound reference and a lambda respectively. **Five of 40** still emitted all three calls. All five are toString overrides on URI, Charset, AtomicInteger, AtomicIntegerArray and Pattern, specifically drop_05, drop_08, drop_18, drop_25 and drop_33. A general Object method remains available. Renaming the application interface method to evaluate lets the five controls build and return the JVM strings on all three paths. This is a failure of the literal pruning claim. These five inputs did not expose a wrong string.

Independently, **all forty original programs failed the Go build**. javac accepted all forty and each JVM run exited zero. The legal application interface names its functional method f. The adapter emits a field with that exact name. The isolated sam_f program uses only an application lambda, x -> x + 3, and no removed member. Java prints 7. The Go compiler reports “field and method with the same name f”. That control isolates the translator defect from pruning. All forty failing programs generated identical outputs on the second translation.

Six other probes exercised inheritance, an interface default, a reference or a lambda target. executor_lambda, executor_reference, matchresult_inherited, semaphore_subclass and stage_default were refused at source locations. number_widen matched through the separately supported Number.longValue when the dynamic receiver was AtomicInteger. In matchresult_inherited, a slow JVM launch under the detached runner initially timed out. The same compiled JVM program later completed normally and printed 1. [Sources](translator-round3/routes) · [route results and source locations](translator-round3/routes-results.json) · [alias and standalone control sources](translator-round3/controls).


## Java 25 and determinism

All eight release-25 programs matched their own JDK 25 recordings on both complete runs. The generated module directories compared byte for byte equal. The tests exercised compact main (6:7), instance main (9:0), flexible constructor bodies before super (7 and 76), unnamed catch (3), lambda (13), record pattern (4) and switch pattern (3). Individual case names are compact_main, instance_main, flex_ctor_field, flex_ctor_order, unnamed_catch, unnamed_lambda, unnamed_record and unnamed_switch. [Reference outputs](translator-round3/held25-results.json) · [Java](translator-round3/held25) · [first run](translator-round3/evidence/recent1.log) · [second run](translator-round3/evidence/recent2.log).

Together the **50 frozen held-outs** produced **45 MATCH, one REFUSED, four MISMATCH, zero BUILD FAILURE, zero CRASH and zero HANG**. The forty removed-member build failures and the standalone sam_f build failure are separate experiments. Determinism does not distinguish stable wrong output from stable correct output.


## Named limits and the two service-visible residues

I judge several README entries to be (b), despite its assertion that all are (a). Recursive map updates that deadlock where a JVM throws, JDK-internal casts dropped on polluted data, a different array type from toArray(IntFunction), and an observable scheduled-pool class all require a fix, a restriction or narrower evidence for the claim. Those four assessments are judgements based on the stated mechanisms. The reversed LinkedHashMap controls matched. JVM-version-sensitive library calls require an explicit version boundary. The other classifications, including the conditions on locale, timezone, memory, stack traces, monitor lifetime and exception messages, are in the [entry-by-entry assessment](translator-round3/limits.md).

Two (b) entries were measured independently end to end. In [service_literal](translator-round3/held21/service_literal/Main.java), the JVM observes UTF-16 code unit 55296 and Go observes 65533. In [service_sorted](translator-round3/held21/service_sorted/Main.java), the returned sum is zero on both sides but the JVM increments a service counter three times and Go leaves it at zero. A value-only oracle would accept the latter. The stream generator also recorded the missing callback arguments.

## Maker checks and caller compatibility

Both invocations of the maker's exact vet and uncached test commands passed with GOWORK=off. With JAGO_JAVA25_HOME unset, internal/translate took 237.814 seconds and rt/java took 18.760 seconds. With JDK 25 configured the corresponding times were 202.003 and 12.252 seconds. The other packages in those trees reported no test files. [JDK 21 configuration](translator-round3/evidence/foreground21.log) · [JDK 25 configuration](translator-round3/evidence/foreground25.log).

The frozen tree built with `go build ./rt/... ./internal/...`. The web model probes passed for Spring 6.2 and 7.0. The JDBC model probe passed for 733 members of 112 classes on Spring Boot 3.5.16. Security's member probe passed on Boot 3.5.16 and 4.1.2, with its version-specific messages about members absent on individual lines. Security's translation-and-build probe passed for three classes. The initial detached caller run timed out at the ten-minute package deadline under contention. The foreground rerun completed all three packages, including security in 337.702 seconds. [Caller log](translator-round3/evidence/callers-foreground.log).

Separate byte comparisons of every emitted generator module agreed on both translations for the eleven maker families and sixteen independent programs. The generator-only determinism pass skips replay subtests after exporting, translating and building the modules. The semantic comparisons were performed in the full runs above. [Byte comparisons](translator-round3/evidence/generator-determinism.log) · [reproduction commands](translator-round3/commands.md).


## Reduced counterexample and totals

The independent reduction of maker maps seed 112 needs only one ordinary String key and one String value. Construct a TreeSet from the entry set of Collections.unmodifiableMap(base) and catch ClassCastException. The JVM names java.util.Collections$UnmodifiableMap$UnmodifiableEntrySet$UnmodifiableEntry. Go names *java.unmodifiableEntry. Both programs exit zero and the translator issues no diagnostic. This result survives removal of collisions, concurrent activity, stale entries and custom equality. [Java](translator-round3/reductions/tree_entry_type/Main.java) · [exact exception text](translator-round3/reductions-results.json).

Three additional original round-two controls matched in the baseline configuration, r2_case_special, r2_cc_lock and r2_erasure_polluted. With the configured Turkish, Azeri and Lithuanian defaults the original r2_case_special also finished on the JVM and threw before its first output in Go. [Baseline controls](translator-round3/prior-controls-results.json) · [three configured locales](translator-round3/locale-original.json).

| JVM program cohort | MATCH | REFUSED | MISMATCH | BUILD FAILURE | CRASH / HANG |
| --- | ---: | ---: | ---: | ---: | ---: |
| Preregistered held-outs, JDK 21 and 25 | 45 | 1 | 4 | 0 | 0 |
| Harder hand-credit cases | 7 | 0 | 8 | 0 | 0 |
| Removed-member programs | 0 | 0 | 0 | 40 | 0 |
| Round-two originals and variations | 31 | 5 | 9 | 0 | 0 |
| Alias and isolated lambda controls | 5 | 0 | 0 | 1 | 0 |
| Dispatch routes | 1 | 5 | 0 | 0 | 0 |
| Additional polluted inputs and three original controls | 5 | 0 | 0 | 0 | 0 |
| Reduced TreeSet exception | 0 | 0 | 1 | 0 | 0 |
| **168 program runs at baseline settings** | **94** | **11** | **22** | **41** | **0** |

Every program in the table produced identical generated bytes on its two translations. The nine alternate-locale comparisons and the generator seed runs are outside these totals. A single adapter defect accounts for all 41 build failures. The sample was deliberately adversarial, so these counts do not estimate failure rates in applications.

## Judgement on the method

Generated differential evidence helped the covered families converge. Nine prior mismatches now match both the original and two new variations, all 88 committed seeds reproduce, and my independent distributions did not uncover another dozen new defect types. They exposed the already named sorted-stream callback loss, dynamic-pattern and sigma refusals, and unstable unresolved-field ordering. The maker's own 440 fresh seeds still found twelve divergent traces, including a TreeSet exception that leaks a Go type even with ordinary String keys. Eight of fifteen harder URI and regex hand cases returned wrong values. Entry into a method containing a JDK call is too weak a reason to admit every use of that member, and five removed overrides remain callable. The method finds and retains real repairs, but the current evidence boundary still admits silent differences. Acceptance requires the repairs or source restrictions in the priority table, operation-level evidence for the retained behaviours, and fresh JVM comparisons that check callback effects, exceptions and views as well as return values.

