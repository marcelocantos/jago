# Judgement on every entry in the frozen README

The labels below are reviewer judgement. A is a limit conditional on the stated contract (or a loud failure that depends on runtime data). B needs faithful behaviour or a source diagnostic. Sourced classifications use the frozen README and decisions. The comparisons in the main report identify what was measured independently.

| Entry | Judgement |
| --- | --- |
| Math.sin/cos finite results, non-finite raw payloads | A for the stated HotSpot port, including a platform-dependent NaN payload. Exact StrictMath is a separate claim. |
| Object identity hashes, default text and derived orders | A. A caller cannot assume a specific identity hash across JVM processes. This applies to equal-hash non-comparable tree ties and unresolved-field order driven by actual identity hashes. |
| Set.of and Map.of iteration | A for order alone. No fixed argument order is guaranteed to callers. |
| ConcurrentHashMap iterator under modification | A for weakly consistent visibility. Contents after the iteration still matter. |
| HotSpot fast-throw messages | A for dependence on JIT warm-up. Disabling fast-throw makes the comparison reproducible but does not cover arbitrary service JVM flags. |
| Heap-dependent allocation success | A for available memory. A representable negative length or overflow with sufficient memory still needs the JVM result. |
| Empty Java stack traces | A as an explicit boundary when frames would have to be invented and the JVM may omit them. Stack-dependent service logic is outside that boundary. |
| Headerless object monitors never freed | A only as a disclosed resource limit. The growth itself is an implementation property, not a JVM property. |
| Recursive ConcurrentHashMap update | B for deterministic reentrancy where the JVM detects the update and throws. An indefinitely blocked request is observable. A claim that arbitrary recursion cannot be detected does not justify unrestricted same-key cases. |
| Cached thread pool idle timeout | A. The described 60-second timeout is shared behaviour, with scheduler-dependent timing. |
| Default locale supplied as configuration | A if JVM and service configurations are paired and unsupported locale-dependent operations stop loudly. Never credit an English-only comparison for Turkish. |
| Default zone supplied as configuration | A for a paired region and supported rule versions. Different transitions on known inputs would require a fix or restriction. |
| JDK 21 against JDK 25 library differences | A for an explicitly JDK-21-only runtime. B if a service brought over from JDK 25 is accepted on a known version-sensitive API without a version constraint or diagnostic. Java 25 language support alone cannot establish JDK 25 runtime semantics. |
| Lone surrogate in a string literal | B. Loss in javac-export decoding is still service-visible. Preserve UTF-16 code units or diagnose at the last layer that can see them. |
| Locale.toLanguageTag, unmodelled casing and formatting | A for data-dependent loud failures, conditional on restricting the supported deployment region. |
| Supplementary character with capital sigma | A for a data-dependent loud refusal. A silent substituted mapping would be B. |
| Formatter pattern letters, optional sections, aligned weeks, lenient parsing | A for computed patterns with explicit runtime refusal. A literal known to be unsupported must be rejected during translation. |
| Formatter %tZ outside UTC/GMT | A for a zone that depends on the runtime argument and triggers a loud refusal. |
| Region absent from Go timezone database | A for runtime zone data, subject to the deployment restriction. |
| Narrower array held as Object cast to Object[] | A for an explicit runtime refusal whose dynamic component type is unknown. The refusal prevents the caller from proceeding with a copied array. |
| Primitive stream from a sorted object stream | B. An upstream callback can change state or throw. The change can be observed without relying on thread scheduling. |
| Casts inside JDK code on polluted collections | B wherever a retained JDK member accepts or returns something the JVM rejects at its internal cast. An unchecked Java call can still have specified runtime behaviour. |
| toArray(IntFunction) returning a different dynamic array type | B. The generator and resulting component type are observable. Restricted implementation or a source diagnostic is warranted. |
| Reversed LinkedHashMap insertion via compute, merge, putIfAbsent | Judge against the reference operation, including the order of the base and reversed views. If the JDK inserts at the same end, the claimed residue does not establish a difference. A repeatable different end would be B. |
| Scheduled pool exposing a plain pool class | B for a publicly distinguishable class name or type test on a deterministic constructor path. |
| Merged plain record accessor reads | A only for genuinely plain reads that lack observable effects. An overriding accessor with side effects has a different contract. |
