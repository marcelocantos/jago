# GPL provenance audit of jago's runtime (2026-12-18)

Scope: every file under `rt/` (and the rest of the repo where it touches JDK
material), checked for derivation from OpenJDK source (GPL-2.0 with the
Classpath exception). The owner's ruling, 18 Dec: "Avoid GPL." Matching the
JDK's observable behaviour is fine. Translating or closely transcribing its
source is not.

This is an engineering assessment of how the code was made, not legal advice.
No code was changed.

## Summary

**The runtime is not behaviour-only.** The authors' own records say that parts
of `rt/java` are ports of JDK 21 source, and the code confirms it line by line.

- **Class 2 (likely transcribed): 17 files, about 20,000 lines, plus seven
  small fragments elsewhere.** The big ones are the regex engine, `java.net.URI`,
  `java.time` and its formatter, `java.util.Formatter`, `TreeMap`, `HashMap` and
  its tree bins, `ConcurrentHashMap`, `ArrayList`, `LinkedList`, `ArrayDeque`,
  TimSort and the `BigDecimal` division family.
- **Class 3 (unclear): about 7,300 lines**, mostly collections and java.time
  support files that were "written to follow the JDK's structure".
- **Class 1 (behaviour-only or permissively licensed upstream): the rest.** That
  covers the generators, generated tables, `number.go`, `string.go`, executors,
  atomics and locks, throwables, `fdlibm.go` and the other rt packages.
- **Direct evidence that the porting was deliberate.** `time.go:13` says "ported
  from the JDK 21 source (read in lib/src.zip)". `internal/translate/DECISIONS.md`
  records it for java.time (D68, line 1714), BigDecimal (D69, line 1787), regex
  (D80, line 2101), URI (D81, line 2121) and Formatter (D67, line 1661).
- **Precedent for the same question.** `docs/judgement-calls.md:1219-1229` (J29)
  had put "translate `java.util`, `java.text`, `java.time` from OpenJDK source"
  to the owner as a GPL decision, and D66 (line 1619) says reading the JDK source
  "is reading the specification's reference implementation, not translating it".
  Later rounds (D68, D80, D81) then ported anyway.
- **The Go comments are original.** The measured overlap between Go comments and
  JDK comments is zero seven-word sequences in all but two files (see Method),
  so nothing was pasted as text. The similarity is in structure, private names
  and statement order. That lowers the risk of a literal-copy claim. It does
  not remove the risk of a derivative-work claim.
- **Licence headers are consistent but incomplete.** Every hand-written Go and
  Java file carries `Copyright 2026 Marcelo Cantos` and
  `SPDX-License-Identifier: Apache-2.0`. There is no NOTICE file. No file holds
  a copied Oracle, Sun or GPL header. `fdlibm.go` keeps Sun's notice, correctly.
  Several non-GPL ports (BCrypt, SnakeYAML, pgjdbc, HikariCP, Spring) keep no
  upstream notices.
- **Exposure to date.** The files are in git history and in tags `v0.1.0` to
  `v0.7.0`. Those tags are on `origin` (`git ls-remote --tags origin`). Whether
  the repository is public was not checked.

## Method

The JDK 21.0.13.1 `lib/src.zip` was extracted to a scratch directory outside the
repo (nothing from it is committed). Four measurements, then manual side-by-side
reading of the strongest candidates:

1. **Comment overlap.** Seven-word sequences shared between a Go file's comments
   and the matching JDK files' comments. A literal copy of text would show here.
2. **Private-name mirror.** Unexported Go function names that are also declared
   method or private-field names in a JDK file. Public API names are excluded
   by choice of the unexported set, because the Go API must match Java's names.
   Private helper names are not forced by the specification.
3. **Rare-identifier overlap.** Identifiers (length 6 or more, comments
   stripped) that appear in at most two JDK source files. Examples: `velvel`,
   `lastRun`, `marchDoy0`, `multmin`, `xppr`, `precedingBackslash`.
4. **Whole-line identity.** A Go code line equal to a JDK line after dropping
   case and punctuation. This is a strict lower bound, because Go syntax
   (`:=`, no semicolons, no casts, `if x := ...; cond`) breaks most equalities.
   Read it as "at least this much is verbatim", not as a similarity score.
5. **Manual reading.** Side by side: `TimSort.mergeLo`, `HashMap.resize`,
   `HashMap.TreeNode.balanceInsertion`, `TreeMap.fixAfterDeletion`,
   `URI.Parser.parseIPv4Address`, `LocalDate.ofEpochDay`,
   `ConcurrentHashMap.transfer`, `Collections.rotate1`,
   `Integer.parseInt`, `Properties.LineReader`, `Collectors.sumWithCompensation`.

Calibration: files known to be written from behaviour (`number.go`, `executor.go`,
`blocking.go`, `throwable.go`, `string.go`) score 0 to 1 % on whole-line identity
and their rare-identifier hits are almost all API or class names, not private helpers.

Not measured: JDK 25 (the oracle's second version), and whether older JDK
releases or other GPL projects were consulted. The audit has no evidence on
either.

## The generators and generated data (class 1)

`rt/java/gen/*/Gen.java` (7 files). None reads JDK source files. Each calls
public APIs at run time on the JVM it runs under and writes what they return.

| Generator | What it reads | Evidence |
|---|---|---|
| `chardata/Gen.java` | `Character.getType`, `getNumericValue`, `digit` and the boolean properties, every code point | `Gen.java:1-12` header; imports only `java.io`, `java.util` |
| `unicase/Gen.java` | `Character.toUpperCase/toLowerCase`, `String.toUpperCase/toLowerCase` in `Locale.ROOT`, `BreakIterator`; `ConditionalSpecialCasing.isCased` by reflection | header: "measured, not copied from the Unicode files" |
| `regexdata/Gen.java` | `Character.UnicodeScript`, `UnicodeBlock` (name maps read by reflection under `--add-opens`), `Normalizer` | reads run-time values, not source text |
| `nfc/Gen.java`, `zones/Gen.java`, `fdlibm/Gen.java`, `fdlibm/Measure.java` | `Normalizer`, `ZoneRules`, `StrictMath`/`Math` results | test vectors only |
| `classes/Gen.java` | reflection over a name list (`getSuperclass`, interfaces) | API facts |

The generated outputs are Unicode, tzdata and class-hierarchy facts, with no
creative expression to copy: `chardata_data.go`, `unicase_data.go`,
`regex_data.go`, `zone_ids.go`, `jdk_classes.go`. They carry no licence header
(they are generated). The Unicode data is under the Unicode licence and tzdata
is public domain, so this is fine as it stands. A one-line header on the
generated files would close the gap.

JVM recordings under `*/testdata` are program output, not source.

## Classification of `rt/java`

Lines are `wc -l`. "Names" is the share of the file's unexported function names
that are also declared in the matching JDK file. "Rare" is the count of
rare-identifier hits. "Verbatim" is the strict whole-line figure.

### Class 2: likely transcribed

| File (lines) | Evidence | Clean route |
|---|---|---|
| `regex_compile.go` (1600), `regex_nodes.go` (1358), `regex.go` (625), `regex_chars.go` (692) | Headers: `regex_compile.go:11` "ported from JDK 21 (D80)", `regex_nodes.go:7` "Pattern.Node and its subclasses, ported from JDK 21 one for one", `regex.go:11`, `regex_chars.go:9`. D80 (`DECISIONS.md:2101`): "the node graph node for node". Private names are `Pattern`'s own, in the same order: `peekPastWhitespace`, `parsePastWhitespace`, `parsePastLine`, `removeQEQuoting`, `expr`, `sequence`, `atom`, `group0`, `closure`, `c()`, `o()`, `x()`, `uxxxx()`, `namedChar` (`regex_compile.go:163-1566`). Names 70 % in `regex_compile.go`, 76 % of its declared identifiers appear in `Pattern.java`; 70 rare identifiers (`hasGroupRef`, `branchConn`, `firstTail`). `regex_nodes.go` mirrors `TreeInfo`, `localsPos`, `lookbehindTo`, `matchInit`, `match0/1/2`, `rmaxChars`. `regex.go` mirrors `Matcher` fields (`oldLast`, `lastAppendPosition`, `nextSearchIndex`, `hitEnd`). `regex_chars.go:161` names `rxASCII_DIGIT`, `rxASCII_WORD` after `CharPredicates`. Verbatim lines 7 %. | Rewrite from the Javadoc grammar of `java.util.regex.Pattern` (its syntax summary is a full specification), with the existing generator `regex` (8 seeds x 3,000 cases, JDK 21 and 25) as the oracle. It already pins messages, cursor positions and flags. An Apache-2.0 source exists only as a different engine: Apache Harmony's `java.util.regex` has a different node structure and different error text, so it is a structural reference, not a drop-in. Go's `regexp` is RE2 and cannot supply backtracking semantics. Expect a long job; this is the largest class 2 group (4,275 lines). |
| `uri.go` (1505) | `uri.go:8` "ported from JDK 21 (D81)". Manual read: `parseIPv4Address` (`uri.go:1357-1372`) is `URI.Parser.parseIPv4Address` statement for statement; `parseHostname` (`uri.go:1374`) has the same loop, the same `l` "start of last label", the same message text. 44 unexported functions, 36 % identical names (`parseHierarchical`, `parseServer`, `scanIPv4Address`, `compressedZeros`, `ipv6byteCount`, `requireServerAuthority`). 35 rare identifiers. 8 shared comment sequences, all from RFC 2396 wording ("non empty path query component or fragment"). | Rewrite from RFC 2396 as amended by RFC 2732, which is exactly what the `URI` Javadoc cites, with the existing `uri` generator (8 x 3,000) as the oracle. The cursor index and reason strings come from the oracle traces. Apache Harmony's `java.net.URI` is an Apache-2.0 reference but its messages differ, so the traces still decide. |
| `time.go` (2144) | `time.go:13` "ported from the JDK 21 source (read in lib/src.zip)"; D68 (`DECISIONS.md:1704-1730`). `LocalDateOfEpochDay` (`time.go:349-376`) is `LocalDate.ofEpochDay` line for line, including `zeroDay`, `adjustCycles`, `yearEst`, `doyEst`, `marchDoy0`, `marchMonth0` and the "fix estimate" step; 41 rare identifiers (`plusWithOverflow`, `curNoD`, `newNofd`, `packed1`). Verbatim lines 3 % (Go syntax hides the rest). | `java.time` began as JSR-310, which was ThreeTen and Joda-Time. The ThreeTen-Backport (BSD-3-clause, Stephen Colebourne) is the closest permissive source, and Joda-Time (Apache-2.0) covers the arithmetic. The BSD-3 notice must be kept. Check which JDK version the backport tracks, because later Oracle fixes are in GPL files only. Otherwise rewrite from the Javadoc, whose range and rounding rules are normative, and let the existing `java.time` generator (family 6) arbitrate. **Status (2026-12-18, 🎯T36): done.** Rewritten clean-room as `time_units.go` (ChronoUnit, DayOfWeek, Month, the calendar helpers), `time_date.go` (LocalDate, Period), `time_clock.go` (LocalTime, LocalDateTime) and `time_instant.go` (ZoneOffset, Instant, Duration) (D-time); `time.go` keeps only the type, variable and constant declarations. The Javadoc, the ISO calendar and JDK 21's behaviour (the `time` generator and the new `timeb`) were the sources; the ThreeTen-Backport and Joda-Time were permitted and not used, so no notice is carried. No OpenJDK source and no body of the old functions was opened; the one incidental sight (the signature and first three lines of the old `toEpochDay`) and the author's general knowledge of the JDK's structure are disclosed in D-time. `time_fields.go`, `time_offset.go`, `time_parse.go`, `zone.go` and `timefmt.go` are not part of this round. |
| `timefmt.go` (2483) | `timefmt.go:14` "DateTimeFormatter, ported from JDK 21's java.time.format"; D68 "a port of `DateTimeFormatterBuilder`'s pattern parsing". 85 unexported functions; names also in `DateTimeFormatterBuilder` (`appendFraction`, `appendValueReduced`, `appendInternal`, `appendLiteral`, 17 names) and in `Parsed` (`crossCheck`, `resolveFields`, `resolveDateFields`, `resolveFractional`, `resolveInstant`, 14 names). 87 rare identifiers (`excessDays`, `bufPos`, `baseValue`, `fixedWidth`). Verbatim lines 5 %, the highest of the java.time files. | Same as `time.go`: the ThreeTen-Backport's `DateTimeFormatterBuilder` and `Parsed` are BSD-3, and the JSR-310 rules for resolving are in the Javadoc of `DateTimeFormatter` (the resolver-style table). Verify with the existing formatter generator. |
| `format.go` (1762) | `format.go:12` "java.util.Formatter, ported from the JDK 21 source: the parser (Formatter.parse and its FORMAT_SPECIFIER expression), the checks FormatSpecifier makes as it is built, and the print methods". D67 (`DECISIONS.md:1661`) says "read in `lib/src.zip`". 54 unexported functions; 23 identical to `Formatter.java` names (`addZeros`, `adjustWidth`, `appendJustified`, `checkBadFlags`, `checkGeneral`, `checkNumeric`, `checkText`, `checkDateTime`, `failMismatch`, `failConversion`, `localizedMagnitude`, `print*`), 42 rare identifiers (`leadingSign`, `leastZero`, `newSignif`, `plainChars`, `FormattedFPDecimal`). | Rewrite from the `java.util.Formatter` Javadoc, which is a full normative description (conversion table, flags table, width and precision rules, the exceptions each case throws), with the `formatter` generator (family 5) as the oracle. Apache Harmony's `java.util.Formatter` (Apache-2.0) is an optional structural reference, but its messages differ from JDK 21's. **Status (2026-12-18, 🎯T36): done.** Rewritten clean-room as `format.go`, `format_spec.go`, `format_num.go` and `format_time.go` (D89); no OpenJDK source and no body of the old file was opened, and the sources used and not opened are in the file header and in D89. |
| `treemap.go` (1869) | `treemap.go:6` "ported for what a program observes (D63)... the red-black tree with the JDK's rebalancing and buildFromSorted, so that the shape is the JDK's". `fixAfterDeletion` (`treemap.go:915-960`) matches `TreeMap.fixAfterDeletion` (JDK `TreeMap.java:2704`) statement for statement (`sib`, `colorOf`/`leftOf`/`parentOf`, same rotation order). Names 67 % (44 of 65; `absLowFence`, `absHighFence`, `fenceKey`, `computeRedLevel`, `buildFromSorted`, `addEntryToEmptyMap`, `exportEntry`), 52 rare identifiers. | The red-black fixups are CLRS (Cormen, Leiserson, Rivest, Stein), a published algorithm; write them from the book. The JDK-specific parts are the "copy the successor's key and value into the node on delete" rule and the shape produced by `buildFromSorted`. Both can be written from their observable effect (iteration, entry identity) with the `maps` generator as the oracle. Apache Harmony's `TreeMap` is Apache-2.0 but is not red-black, so it differs in tree shape. |
| `hashmap.go` (1297, class 2 for the table core) | `resize` (`hashmap.go:306-352`) matches `HashMap.resize`: `oldCap`, `oldThr`, `newCap`, `newThr`, the threshold arithmetic, then `loHead/loTail/hiHead/hiTail` splitting. Also `putVal`, `getNode`, `removeNode`, `putMapEntries`, `tableSizeFor` (`hashmap.go:138`), `calculateHashMapCapacity`. 29 unexported functions, 10 identical names; `loHead`, `hiTail`, `newThr`, `oldThr`, `afterNodeAccess` are rare hits. D63 (`DECISIONS.md:1530`) calls the tree bins "a port of `TreeNode`". | The visible rule is small and can be written from its description: power-of-two table, `hash ^ (hash >>> 16)`, resize doubles at 0.75, a split keeps relative order, a new node goes to the tail. The header of `hashmap.go:74-82` already states it in prose. Rewrite with different names from that rule, check with the `maps` generator. Low legal risk in the split loop alone, because it is the obvious way to keep order, but the names and order mirror the JDK so it should be redone with the rest. |
| `hashmap_tree.go` (735) | `hashmap_tree.go:6` "HashMap.TreeNode, JDK 21, ported". `balanceInsertion` (`hashmap_tree.go:560-620`) uses `xp`, `xpp`, `xppl`/`xpl`, `xppr` exactly as `HashMap.TreeNode.balanceInsertion`. 14 of 15 unexported names are `HashMap` names (`balanceDeletion`, `balanceInsertion`, `comparableClassFor`, `compareComparables`, `moveRootToFront`, `putTreeVal`, `removeTreeNode`, `tieBreakOrder`, `treeify`, `untreeify`). Verbatim lines 16 %, the highest measured. | The observable rules (root first via `moveRootToFront`, new node linked after its parent, a bin of 8 treeifies when the table is 64 or more, 6 untreeifies, `tieBreakOrder` by class name then identity hash) are described in the Go header. Rewrite from CLRS red-black plus those rules; the `maps` generator holds it to the JVM. |
| `chm.go` (895) | `chm.go:11-12` "iteration order is the JDK's: the table is sized, grown and split as the JDK's is"; D12 (`DECISIONS.md:238`): "Sourced: the resize and split rules, from the JDK 21 source". `transfer` (`chm.go:176-208`) rebuilds the `lastRun`, `ln`/`hn` prepend idiom of `ConcurrentHashMap.transfer`, rewritten single-threaded. `initTable`, `addCount`, `tryPresize`, `putVal`, `replaceNode`, `sizeCtl`. 7 of 13 unexported names match; rare: `lastRun`, `runBit`, `sizeCtl`, `tryPresize`. | The JDK's `ConcurrentHashMap.java` carries two statements: the Oracle GPL header, and "Written by Doug Lea with assistance from members of JCP JSR-166 Expert Group and released to the public domain". The JSR-166 original (Doug Lea's concurrency-interest repository, CC0) is the clean source. This is an inference from the file header; confirm it from the JSR-166 repository itself before relying on it, and check which version matches JDK 21's iteration order. Otherwise rewrite from the observable rules (table size, grow points, `lastRun` split order). |
| `list_array.go` (880) | 16 unexported functions, 13 identical to `ArrayList` private names (`batchRemove`, `fastRemove`, `equalsArrayList`, `equalsRange`, `hashCodeRange`, `indexOfRange`, `lastIndexOfRange`, `replaceAllRange`, `shiftTailOverGap`, `rangeCheckForAdd`); `list_array.go:13` "the JDK's capacity, grown by the JDK's rule". 13 rare identifiers. | Rewrite from the `ArrayList` Javadoc, with the growth rule, fail-fast and `hasNext() == (cursor != size)` quirks written from their observable behaviour (the `lists` generator already pins them). Apache Harmony's `ArrayList` is Apache-2.0 but grows by a different rule, so use it only as structure. |
| `list_linked.go` (547) | 7 of 9 unexported names are `LinkedList` privates (`linkFirst`, `linkLast`, `linkBefore`, `unlink`, `checkElementIndex`, `checkPositionIndex`, `rdeque`); `lastNext`/`lastReturned` iterator fields. | Textbook doubly linked list plus the Javadoc; the `lists` generator is the oracle. Low-risk rewrite. |
| `deque.go` (620) | `deque.go:40` "ArrayDeque is java.util.ArrayDeque (JDK 21): a circular array". D66 (`DECISIONS.md:1621-1635`): "array of 16 + 1, growth by `oldCapacity + 2` below 64 and by half above, `delete`, `bulkRemove` with its two-finger compaction, `DeqIterator`, `postDelete`". 6 of 7 unexported names are `ArrayDeque` privates (`bulkRemove`, `bulkRemoveModified`, `circularClear`, `copyElements`, `delete`, `newCapacity`). | The JDK's `ArrayDeque.java` header says "Written by Josh Bloch of Google Inc. and released to the public domain" alongside the Oracle header. As with `ConcurrentHashMap`, the JSR-166 original (public domain) is the likely clean source. Verify it before use. Or rewrite from the D66 rules, which already describe the growth and delete behaviour in prose, with the `queues` generator. |
| `timsort.go` (552) | `timsort.go:6-12`: "The JDK's TimSort and ComparableTimSort..., with the same comparisons in the same order". `mergeLo` (`timsort.go:322-430`) is `TimSort.mergeLo` statement for statement: `cursor1`, `cursor2`, `dest`, `count1`, `count2`, `minGallop`, the `outer:` loop, the gallop calls and the final `switch`. Also `gallopLeft`, `gallopRight`, `mergeHi`, `mergeAt`, `mergeCollapse`, `mergeForceCollapse`, `binarySort`, `countRunAndMakeAscending`, `minRunLength`, `lastOfs`, `maxOfs`. 10 of 17 unexported names match. 8 % verbatim. | Tim Peters' `listsort.txt` and CPython's `listobject.c` (PSF licence, permissive) are the origin of this algorithm. The JDK's is Josh Bloch's port of CPython's, per its own header. Rewrite from `listsort.txt`. Run it against the JVM oracle to settle the Java constants (`MIN_MERGE` is 32 in the JDK and 64 in CPython; the stack-size thresholds; the merge-collapse invariant). Same-comparisons-in-same-order is checkable only with the oracle, so the existing `lists` generator is the judge. |
| `bigdecimal.go` (1244, the division and scale family; `math/big` does the arithmetic) | D69 (`DECISIONS.md:1786-1790`): "the algorithm is ported from JDK 21's `BigDecimal` and `BigInteger` (read in `lib/src.zip`, as D66)". `bigdecimal.go:537-600`: `stripZerosToMatchScale` (JDK `createAndStripZerosToMatchScale`), `divideAndRound`, `compareMagnitudeNormalized`, `divideMC` (JDK `divide(xs, xscale, ys, yscale, preferredScale, mc)`), `checkScale`, `checkScaleNonZero`, `scaleDiff`, `lowBits`. 6 of 20 unexported names match; 27 rare. | `BigDecimal` is specified: the Javadoc gives the result scale of each operation (preferred scale, `MathContext`, rounding modes), and the General Decimal Arithmetic specification (Cowlishaw/IBM) is the public source the class follows. Rewrite the divide, round and scale-check family from those two, with the `bignum` generator as the oracle. Apache Harmony's `BigDecimal` is Apache-2.0 and differs in places, so use it only as an arithmetic reference. The parts that sit on `math/big` are not at issue. **Status (2026-12-18, 🎯T36): done.** The family is rewritten clean-room in `bigdecimal_round.go` (digit counts, one rounding division, setScale, round, stripTrailingZeros, magnitude comparison, scale checks), `bigdecimal_div.go` (the divisions, the MathContext operations, divideToIntegralValue, remainder) and `bigdecimal_sqrt.go` (new); what stays in `bigdecimal.go` is the `math/big` arithmetic, parsing, formatting, conversions and BigInteger (D-bigdecimal). |

Total class 2 in `rt/java`: about 20,000 lines (regex 4,275; time 2,144 and
2,483; URI 1,505; Formatter 1,762; TreeMap 1,869; HashMap 1,297 and 735; CHM 895;
ArrayList 880; LinkedList 547; ArrayDeque 620; TimSort 552; BigDecimal family
about 600 of 1,244).

### Class 2: small fragments (each a few lines to a few dozen)

| Where | Evidence | Clean route |
|---|---|---|
| `stream.go:1145-1161` (`kahan`) | Uses the variable name `velvel`, which is the JDK's `Collectors.sumWithCompensation` (`Collectors.java:720`), plus the same `simple` fallback for infinities. | Kahan or Neumaier summation from the literature; the Javadoc says "uses compensated summation". Rename and re-derive; the oracle decides the last-bit results. |
| `number_bits.go:234-241`, `rt/web/numparse.go:86-98` and `:134-145` | `Integer.parseInt`'s negative-accumulation loop with `multmin`, `result < multmin`, `result < limit + digit` (the JDK's overflow guard), written three times. | Parse into a wide accumulator and range-check, or use `math/bits`; the messages (`For input string: "x"`, radix suffix) are behaviour and come from the oracle. |
| `list_misc.go:1041-1055` (`rotate`) | `Collections.rotate1`: `cycleStart`, `nMoved`, `displaced`, and the `mid`/three-reversal fallback of `rotate2`. | Bentley, *Programming Pearls*, ch. 2 (juggling and three reversals). The call order on a user's `List` is observable, so keep it and test it. |
| `props.go:195-214` | `Properties.load`'s `LineReader` loop: `keyLen`, `valueStart`, `hasSep`, `precedingBackslash`, `appendedLineBegin`, `skipWhiteSpace`. 15 % of lines verbatim. | `Properties.load` is specified line by line in its Javadoc; rewrite from that. |
| `jdk_misc.go:301-340` (`Base64Decoder.Decode`) | `decodedOutLength`'s `paddings` arithmetic, the `dp`, `sp`, `bits`, `shift = 18` decode loop and the message "Input byte[] should at least have 2 bytes for base64 bytes". | RFC 4648 plus the oracle for the messages. |
| `string.go:436` (`compareToCIImpl`) | Named for `StringUTF16.compareToCIImpl`; same code-point-pair fix-up. D70 (`DECISIONS.md:1827`) says the JDK's comparisons were followed. | The `regionMatches` and `compareToIgnoreCase` Javadoc (compare `Character.toUpperCase` then `toLowerCase` of each char) is normative. |
| `rt/security/text.go:19` (`decodeUTF8`) | "a port of the JDK's String.decodeUTF8_UTF16 with replacement". | the Unicode Standard, section 3.9, the "maximal subpart" practice, which the JDK follows. The oracle checks the replacement counts. |

### Class 3: unclear

These were written "to follow the JDK's structure" and share private names, but
the measurements were weaker or the code is small or table-driven. They need a
human to read them next to the JDK file before the owner rules.

| File (lines) | Why unclear | Lean | Clean route if needed |
|---|---|---|---|
| `enummap.go` (725) | Header "EnumMap and RegularEnumSet (JDK 21)". 6 of 10 unexported names are `EnumMap` privates (`maskNull`, `unmaskNull`, `typeCheck`, `isValidKey`, `containsMapping`, `removeMapping`). The class is small and mostly API-driven. | 2 | Rewrite from the Javadoc and the oracle (small). |
| `list_abstract.go` (641) | "follow the JDK's own structure". Names `updateSizeAndModCount`, `subListRangeCheck`, `outOfBoundsMsg`, `rangeCheckForAdd` are `AbstractList`/`ArrayList` privates. | 2 | The `AbstractList`/`AbstractCollection` Javadoc documents which methods call which ("implementation note"s); rewrite from those. Apache Harmony has `AbstractList` (Apache-2.0). |
| `sequenced.go` (777) | "exception and null behaviour of the JDK 21 sources". `afterNodeAccess` is a `LinkedHashMap` private; the rest is the `SequencedCollection` API. | 3 | Rewrite from the JDK 21 Javadoc; the class is new and small. |
| `list_misc.go` (1253) | `Arrays.asList`, `ImmutableCollections.ListN`, `Collections` wrappers. Private names are mostly API class names. | 1 or 3 | If kept, rewrite the few algorithmic parts. |
| `time_fields.go` (811) | `ChronoField` with its value ranges. Ranges and the `checkValidValue` messages are in the `ChronoField` Javadoc. Very low name and line overlap. | 1 | None needed unless the ranges were transcribed; check against the Javadoc. |
| `time_offset.go` (494), `time_parse.go` (237) | `ZoneOffset`, `Duration.parse`, `Period.parse`. The parse patterns are in the Javadoc. Zero verbatim lines, few matching names. | 1 | None needed. |
| `charset.go` (250) | The malformed-sequence handling of the JDK's UTF-8 decoder (`malformed3`, `malformed4`). | 3 | the Unicode Standard, section 3.9, plus the oracle. |
| `rt/json/timefmt.go` (1529) | "A small port of java.time.format.DateTimeFormatter... Parsing follows DateTimeFormatterBuilder's printer-parsers closely enough to fail at the same index with the same message". Low name overlap (9 %), 33 rare identifiers (field names). | 3 | After `rt/java/timefmt.go` is redone, reuse that formatter and delete this one. |
| `rt/web/datefmt.go` (354) | A `SimpleDateFormat` subset, described by behaviour. | 1 | None needed. |
| `rt/config/jutil.go` (261) | `javaSpread` (`HashMap.hash`) and `hashMapCapacity` are one-line JDK rules, each Javadoc-visible. | 1 | None needed. |

### Class 1: behaviour-only, or permissive upstream

No transcription found: `array.go`, `blocking.go`, `chardata.go`, `class.go`,
`collection.go`, `collectors.go` (except `kahan`), `comparators.go`,
`concurrent.go`, `cover.go`, `default_locale.go`, `denied_overrides.go`,
`enum.go`, `executor.go`, `functional.go`, `immutable_maps.go`,
`internal_classes.go`, `io.go`, `map_abstract.go`, `more_math_time.go`,
`more_util.go`, `nfc.go`, `number.go`, `object.go`, `scoped.go`, `string.go`
(except `compareToCIImpl`), `stringbuilder.go`, `system.go`, `thread.go`,
`throwable.go`, `unicase.go`, `zone.go`, plus the generated data files.

Evidence: whole-line identity 0 to 1 %. Executors, locks and futures are built
on goroutines, channels and mutexes, not on `AbstractQueuedSynchronizer` or
`CompletableFuture`'s completion stack, so `executor.go:544` "follow the JDK's
implementation" and D13 refer to ordering and exception wrapping, which is
behaviour. `number.go:319-360` builds `Double.toString` from Go's
`strconv.FormatFloat(-1)` shortest digits and patches the one-digit case, so the
JDK's Schubfach (`DoubleToDecimal`) is not copied. `zone.go` uses Go's tz
database and checks it against the JDK's transitions, so it is data-driven and
verified, not translated.

`fdlibm.go` (1818 lines) is a port of fdlibm 5.3 from netlib's C sources, and
says so (`fdlibm.go:8-21`). Sun's notice is quoted in the header, which is what
its licence requires ("Permission to use, copy, modify, and distribute this
software is freely granted, provided that this notice is preserved."). The names
in the file are fdlibm's C names (`atanhi`, `invln2`, `twon24`). One thing to
confirm: that the port was made from the C, not from the JDK's `FdLibm.java`,
which is a GPL Java port of the same C. The header says netlib, and the file
names it cites are C files, so this is rated class 1. The 130 rare identifiers
are fdlibm constants shared by both.

## Other packages

The only GPL source in play is OpenJDK. The ported material elsewhere is under
Apache-2.0 or BSD upstream licences.

| Where | Finding |
|---|---|
| `rt/config` (`internal/snakeyaml`) | A port of SnakeYAML 2.7 (Apache-2.0), and the code says so (`snakeyaml.go:4-8`). Spring Boot's loader is a port too (Apache-2.0). Not GPL. See the notices point below. |
| `rt/json` | A port of Jackson's parser (Apache-2.0). `timefmt.go` is the class 3 item above. |
| `rt/web`, `rt/security` | Ports of Spring (Apache-2.0) and Tomcat (Apache-2.0). JDK-derived fragments: `web/numparse.go` (class 2 fragment above), `security/text.go` (above), `web/javautil.go`, `web/datefmt.go` (behaviour). |
| `rt/jdbc` | pgjdbc (BSD-2-Clause) and HikariCP (Apache-2.0) ports, named in headers (`binary.go`, `pool_lifecycle.go:12`). `javazone.go` records behaviour measured on the JVM. |
| `rt/security/bcrypt.go` | A port of Spring's BCrypt (itself jBCrypt, ISC licence). Not GPL. |
| `internal/`, `cmd/`, `oracle/` | No JDK source use. `internal/jdk/jdk.go` only locates a JDK home. The translator front end uses `javac` from an installed JDK, which is a build tool, not linked source. |
| `internal/translate/DECISIONS.md`, `docs/` | Prose records of the ports (the evidence above). They will need updating when the code is replaced. |
| `gouml` ancestry | `README.md:76-78` says jago grew out of gouml, "a Go port of PlantUML produced by mechanical Java-to-Go transpilation", and that its "front end and hand-written JDK table do not" carry over. PlantUML is GPL-3 by default, with LGPL, Apache, EPL and MIT builds. A grep for `gouml` or `plantuml` in Go files found nothing, but the history was not checked for imported code. Worth one `git log --follow` pass on the oldest `rt/java` files. |

## Licence headers, LICENSE and NOTICE

- `LICENSE` is the full Apache License 2.0 text (not edited). `README.md:80-82`
  says "Apache 2.0". There is no NOTICE file.
- Hand-written files carry `// Copyright 2026 Marcelo Cantos` and
  `// SPDX-License-Identifier: Apache-2.0` (Go and Java generators alike).
- Nine generated Go files carry no licence header: `rt/java/chardata_data.go`,
  `unicase_data.go`, `regex_data.go`, `zone_ids.go`, `jdk_classes.go`,
  `denied_overrides.go`, `rt/web/properties_table.go`, `rt/web/status_table.go`,
  `rt/security/firewall_defined.go`. Only the first five could be argued to
  derive from JDK runtime data, and that data is Unicode, tzdata or class facts.
- Repo-wide search for `Oracle and/or its affiliates`, `GNU General Public License`,
  `Classpath exception`, `Sun Microsystems`: only `rt/java/fdlibm.go` (Sun's
  permissive notice, correctly retained) and `docs/judgement-calls.md:1226`
  (the J29 note). No copied GPL header.
- **Attribution gaps unrelated to GPL.** Apache-2.0 section 4 and the BSD and ISC
  licences require upstream notices to travel with derived code. Ports of
  SnakeYAML, Spring, Jackson, Tomcat, HikariCP, pgjdbc and jBCrypt carry no
  upstream copyright notice and there is no NOTICE file. `snakeyaml.go` names its
  upstream and licence but reproduces no notice. A NOTICE file listing each
  upstream project, its licence and its copyright line would close this. Worth
  fixing alongside the rewrite, not urgent.
- If the BSD-3 `ThreeTen-Backport` route is taken for java.time, its notice
  needs adding then.

## What I would do (for the Overseer)

1. **Treat the 17 class 2 files as needing replacement**, in this order of
   exposure and size: regex (4,275 lines), java.time with its formatter
   (4,627), `URI` (1,505), `Formatter` (1,762), the collections group (TreeMap,
   HashMap and tree bins, `ConcurrentHashMap`, ArrayList, LinkedList, ArrayDeque,
   TimSort: about 7,400), the `BigDecimal` division family.
2. **Run each rewrite clean-room.** The rewriter reads the Javadoc, the RFCs and
   the books named above, and the oracle's failing traces. It must not be given
   `lib/src.zip` or the JDK sources. Brief it that way, and say so in the brief.
   The rewriter must not be the thread that wrote the port. A different author,
   from a task statement, avoids the question of which source it remembers.
3. **Use the existing differential generators as the proof.** `lists`, `maps`,
   `queues`, `formatter`, `regex`, `uri`, `bignum` and the java.time family each
   hold their area to the JVM with fixed seeds, so a rewrite that passes them
   matches the observable behaviour, which is the stated target.
4. **Add a provenance check to the gate**, so the class cannot return. The four
   measurements above are small scripts (an hour to write). Run them against
   each new `rt/java` file and fail on private-name mirror above a threshold
   or any rare-identifier hit list longer than the API names. The scratch
   scripts used here are not committed; this audit describes them well enough
   to rebuild.
5. **Fix the paper trail with the code.** Delete "ported from the JDK 21 source"
   and `lib/src.zip` wording from file headers and `DECISIONS.md` as each
   rewrite lands (D66, D67, D68, D80, D81 and the BigDecimal entry). Add a
   standing rule to the brief: JDK source is never read; the specification and
   the oracle are the references.
6. **Release exposure is an owner question.** Tags `v0.1.0` to `v0.7.0`
   contain the class 2 files. Whether the repository is public, and whether to
   cut a release before the rewrite lands, was not checked here.
7. **Decide the middle cases after reading.** The class 3 files are small
   enough that one reader with both files open can settle each in under an hour.
