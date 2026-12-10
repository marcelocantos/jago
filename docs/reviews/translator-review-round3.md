# Translator review, round 3

Subject `36ac0e5514c8fe910ed9c55497e7f60688cb114d`. Independent reviewer GPT-6.2 Astra. The held-out plan was fixed before running the product. The original JVM is the reference for all value comparisons.


## Evidence inventory

Measured by an independent YAML parse, the six model files expose 2,125 distinct descriptors and the coverage table contains exactly those 2,125. Of these, 1,722 have generator credit, 401 have hand-case credit (192 case, 192 case-noargs, 17 case25) and two have neither. The latter are BooleanSupplier.getAsBoolean and ToIntBiFunction.applyAsInt. Their recorded justification is their functional-interface representation. This is an exception to the stated two-way evidence rule.

[Generator audit and sample rule](translator-round3/generator-scope.md) · [60 operation witnesses](translator-round3/coverage-witnesses.tsv) · [40 judgements on hand evidence](translator-round3/case-audit.tsv) · [complete inventory check](translator-round3/inventory.txt).

The sixty selected descriptors each have an identifiable operation, including a callback whose reduction result depends on its invocation. Only zero timeouts were found for BlockingQueue.poll(long, TimeUnit). A timed wait with a non-zero duration is unverified. Coverage attaches to entry into the enclosing translated method. A row does not certify that all paths to a member ran, that an argument reached a boundary, or that both a callback and its exception path were observed.

[The frozen held-out plan](translator-round3/PRERUN.md) names 42 Java 21 programs and eight Java 25 programs. The [known-difference assessment](translator-round3/limits.md) distinguishes the limits judged inherent from deterministic observable behaviour requiring a fix or restriction.
