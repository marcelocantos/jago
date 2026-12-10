# Translator review, round 3

Subject `36ac0e5514c8fe910ed9c55497e7f60688cb114d`. Independent reviewer GPT-6.2 Astra. The held-out plan was fixed before running the product. The original JVM is the reference for all value comparisons.


## Verdict

**REJECT.** The hand-case challenges already establish eight undiagnosed JVM differences. The Go compiler also rejected each of the forty removed-member probe packages because the generated functional-interface adapter has a field and a method both named `f`. This is one translator defect repeated in the forty programs. The sources compile and run on Java. Renaming a generated adapter field, or reporting an accurate source diagnostic, is necessary before this output meets the encoding contract.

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
