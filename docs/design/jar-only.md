# Converting from a jar with no source: design (🎯T27)

Written on 19 December 2026 by the design worker for the Overseer.
The owner, 17 December: "there will be cases where I'd only have a jar
file." Nothing here is built. Evidence is marked *measured*, *sourced*,
*recalled* or *judgement*; the central number (how many methods the
round trip verifies) is not yet measured and slice 1 exists to measure
it.

## 1. Where jago stands

Everything except one stage already works from the jar alone
([judgement-calls.md](../judgement-calls.md) J6): the sweep, the
closure analysis, the census, `jago try` and the decisions read class
files. Only the translator needs more. It turns javac's attributed
trees into Go (`internal/frontend` runs javac over the sources with an
export plugin; `internal/translate` consumes the trees), and a class
with no source is an error because its bodies have no tree.

So "jar only" is one question: where do the trees come from.

## 2. The design: decompile, then prove the decompilation

1. **Decompile** the application's own classes (never library jars)
   to Java source with an off-the-shelf decompiler.
2. **Compile that source with javac through the existing frontend.**
   The translator gets attributed trees exactly as it does today. The
   class path is the jar's own `BOOT-INF/lib`.
3. **Round trip.** Compare the classes javac just produced with the
   classes in the jar, method by method. A method whose bytecode is
   the same has a tree with the same meaning: the tree compiles to
   the original instructions, and the translator reads the tree with
   javac's own semantics. A method that differs, or whose class does
   not compile, is **not verified**.
4. **Default-deny.** An unverified method has no tree. An operation
   whose closure reaches one does not close and is reported with the
   method and the reason, like any other blocker. It stays on Java.

The decompiler is not trusted at any point. A decompiler fault can
only lower the number of operations that convert; it cannot produce a
wrong conversion. That closes the whole class "the decompiled source
means something different from the bytecode", which is the reason
this lane has been avoided elsewhere.

"The same bytecode" is compared after removing what carries no
meaning: constant-pool numbering, local-variable slot numbers
(renumbered by first use), branch offsets (turned into labels), line
numbers, stack map frames, debug tables. Declarations (names,
descriptors, flags, generic signatures, runtime annotations, record
and nest attributes) must be equal outright. `internal/classfile`
already decodes instructions; the comparison is new code there.

The compiler matters. javac of the major version that built the jar
(the class file version and the manifest's `Build-Jdk-Spec` give it)
with the matching `--release` reproduces most javac output (*recalled*
from decompiler test suites; to be measured). Classes from other
compilers (Kotlin, Groovy, ecj) will mostly fail the round trip and
are then refused, named with the compiler the class file points to.

### What is lost without source, and what happens to each

| Lost | Effect | Handling |
|---|---|---|
| Local variable names and types (unless compiled with `-g`) | None at run time | The decompiler invents them |
| Generic type arguments of locals | Erased at run time | Inferred by the decompiler; a wrong inference fails javac or the round trip, so the method is refused |
| Parameter names (unless `-parameters`) | Spring 6.1+ needs them only where the app relied on them, and such an app was built with `-parameters` | Read from the class file; the witness records what Spring bound |
| Lombok, MapStruct and other processors | None: their output is already in the bytecode | No annotation processors and no `javac_args` are needed; the generated code is ordinary code |
| Generated sources (OpenAPI, as in PetClinic REST) | None: compiled into the jar | No `source_roots` to locate |
| Source-retention annotations | None at run time | Absent, as they are for the JVM |
| Compile-time constants | Inlined at each use | The literal is in the tree; same behaviour |
| Comments, formatting, file names | None | Diagnostics name class, method and line from the line table when present |
| Lambdas, string switches, try-with-resources, records, patterns, inner-class accessors | Desugared in bytecode | The decompiler rebuilds them; the round trip verifies each method |
| Kotlin, Groovy, Scala classes | Not javac output | Refused per class; a later lane |
| Obfuscated names | May not be legal Java | Refused per class |

A manifest for a jar-only build is shorter than today's: the jar, the
reference configurations, the facts and the decisions. `source_roots`,
`classpath_file`, `release` and `javac_args` go away.

### Decisions and identity

A decision's fingerprint is taken from bytecode in this mode, and the
build identity hashes the jar and the decompiler's version in place
of the source roots. The decompiled source is an intermediate in the
work directory; it is never written to a report or the output.

### When the round trip fails

In order: (a) the operation stays on Java, which is always correct;
(b) a second decompiler setting or a second decompiler is tried, with
the same proof required; (c) an `assertion` decision may accept a
method whose only difference is one of a small named set of
reorderings, and like every assertion it needs a passed oracle report
and another reviewer; (d) if the census shows many operations held
back, the faithful bytecode lane (bytecode to Go directly, with Go's
`goto` over basic blocks) is the designed fallback. It is not built on
speculation: [strategy.md](../research/strategy.md) defers it until a
census shows it unlocks whole services.

## 3. Acceptance, as the oracle checks it

- Given only a Spring Boot executable jar, `jago build` generates Go,
  and each converted operation passes the same `jago-oracle` replay,
  against the same JVM recording, as the source-based build of the
  same application.
- For an application that has source, the set of operations that
  convert from the jar alone is reported beside the set that convert
  from source; every operation in the first set is in the second, and
  each one missing from the first names the unverified method that
  holds it back.
- Nothing is credited that the source path rejects: every diagnostic
  the source build gives for an operation, the jar-only build gives
  too.
- Seeded faults, each refused before any Go is written: a decompiled
  method edited to swap two calls; a condition inverted; a constant
  changed; a method body replaced by another method's; a class
  compiled by a different compiler. Each is reported as an unverified
  method (or class), never as a replay failure.
- Two builds from the same jar give byte-identical output.

## 4. Slices

| # | Slice | Shows | Size (judgement) |
|---|---|---|---|
| 1 | **The round-trip census.** `jago roundtrip <jar>`: decompile, recompile, compare; report per class and method: verified, differs (first differing instruction), did not compile. Run on the three sample jars | The number this design rests on: what share of application methods, and of the methods in the closures of converting operations, verify. Seeded faults refused | 1 day |
| 2 | **One operation from the jar.** `jago build` with no source roots on PetClinic REST; `GET /api/owners` passes the existing replay; the generated Go is compared with the source build's | The acceptance, at its smallest | 1 day |
| 3 | The whole application from the jar; the comparison report of section 3; FACT, which has heavy Lombok | Jar-only equals source on the samples, or names each gap | 1 to 2 days |
| 4 | `jago try` says, per operation, whether jar-only conversion would hold | Honest assessment at work, where only the jar exists | half a day |

Slice 1 is the smallest thing that shows it working, and it is also
the decision gate: if fewer than about 95% of closure methods verify
on the samples, fix the comparison or the compiler matching before
slice 2, and bring the faithful bytecode lane forward only if that
does not close the gap.

## 5. Open questions for the owner

1. **May jago take on a decompiler as a build-time tool?** This is a
   new third-party tool, which the owner reserves. Recommended:
   Vineflower (the maintained fork of JetBrains Fernflower, Apache
   2.0), pinned by version and SHA-256, fetched into the scratch
   cache the way the annotation-processor jars are, never bundled
   into jago's output. CFR (MIT) is the alternative and the second
   opinion for fallback (b). Writing our own bytecode-to-tree lifter
   is weeks of work for no gain in correctness, since the round trip
   carries the proof either way. Slice 1 cannot start without this
   answer.
2. **Whose jars?** Decompiling can be restricted by a licence.
   Recommended: jar-only conversion is for applications the owner or
   the owner's employer has the right to convert; it decompiles the
   application's own classes only (libraries are replaced by packs or
   refused, never decompiled); the decompiled source stays in the
   private work directory. The guide says so.
3. **Should the jar become the usual input even when source
   exists?** One input, no build-tool integration, no annotation
   processors, and the same thing at work as at home. Recommended:
   decide on slice 1's number. If the round trip verifies nearly
   everything on the samples, make the jar the default and keep
   source as an optional aid for the methods that do not verify.
