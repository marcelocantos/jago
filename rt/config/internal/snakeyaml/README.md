# snakeyaml

A port of SnakeYAML 2.7's **reader, scanner, parser, composer and resolver**
to Go (standard library only), for `rt/config`. It turns a YAML byte stream
into a tree of nodes exactly as SnakeYAML's `Yaml.composeAll` does under
Spring Boot's settings. It stops where the constructor starts: no value
conversion, no merge-key flattening, no duplicate-key policy.

SnakeYAML is Apache 2.0 (https://bitbucket.org/snakeyaml/snakeyaml); this is
a translation of its Java sources (`reader/`, `scanner/`, `parser/`,
`composer/`, `resolver/`, plus `Tag`, `UriEncoder`, `PercentEscaper`).

```go
docs, err := snakeyaml.ComposeAll(data, &snakeyaml.Options{
    MaxAliasesForCollections: math.MaxInt, // Boot
    CodePointLimit:           math.MaxInt, // Boot
})
```

`Options` zero values are SnakeYAML's `LoaderOptions` defaults (nesting
depth 50, 50 collection aliases, 3 MB per document) with Boot's
`NoTimestampResolver` (no implicit timestamp tag; set `ImplicitTimestamps`
for the standard `Resolver`). `OriginTrackedYamlLoader` sets
`allowRecursiveKeys` and `allowDuplicateKeys=false`, which are constructor
concerns and not modelled.

`ComposeAll` returns the documents composed before an error together with
the error (`*Error`: SnakeYAML's exception class, context, problem and marks).
Callers treat the whole load as failed. It never panics: an unexpected
internal failure is an `*Error` of class `InternalError` (the tests fail on
it).

`Dump` renders documents and the error in the oracle's canonical text format.

## Oracle

`testdata/dumper/Dump.java` runs the real SnakeYAML 2.7 (`new Yaml(...).composeAll`
over `new UnicodeReader(bytes)`, which is what Boot does: `YamlProcessor`
wraps the resource stream in SnakeYAML's `UnicodeReader` and calls `loadAll`)
and prints the canonical dump: per document the node tree (kind, tag, style,
escaped value, start mark, merged, twoSteps, flow, anchor; a node printed
before is a `ref #N`, so sharing and cycles are exact) or the error (class,
context, problem, context mark, problem mark; for `ReaderException` the code
point and position). `snakeyaml.Dump` prints the same format. Three profiles:

| profile | options | Go `Options` |
|---|---|---|
| `boot` | Boot's loader options and `NoTimestampResolver` | `MaxAliasesForCollections`, `CodePointLimit` = `MaxInt32` |
| `strict` | defaults, code points 200, collection aliases 2, standard `Resolver` | `CodePointLimit: 200, MaxAliasesForCollections: 2, ImplicitTimestamps: true` |
| `defaults` | defaults, nesting depth 5, standard `Resolver` | `NestingDepthLimit: 5, ImplicitTimestamps: true` |

`testdata/command.txt` has the exact commands. The Go test (`TestCases`)
replays every input and requires the dump to equal the recorded one byte for
byte, without Java. Re-running the dumper reproduces every `.expected` byte for byte.

### Corpus (committed)

* `cases/` (boot, 3220 inputs): all 402 yaml-test-suite inputs (`suite-*`, errors
  included, whatever SnakeYAML says); 550 sampled random cases (`gen-*`);
  the rest hand-written, by prefix: `bom-*`, `utf16*`, `nobom-*`, `badutf8-*`,
  `chunk-*` (errors at 1023-character read chunk boundaries), `char-*`
  (every non-printable class in plain/quoted/comment/start/key positions),
  `yaml-directive-*`, `tag-directive-*`, `directive-*`, `tag-*` (every
  shorthand/verbatim/escape form), `anchor-*`/`alias-*` (across documents,
  recursive, self-merge, grandparent), `merge-*`, `plain-*`, `dq-*` (every
  escape, surrogate pairs, folding), `sq-*`, `block-*` (every header form,
  indentation indicators, chomping, tabs, line breaks), `indent-*`, `flow-*`,
  `explicit-*`, `comment-*`, `depth-*` (block and flow, 48..53 and 30000 deep),
  `simple-key-*`, `map-key-*` (1024-character simple key limit on one line, in
  flow, with spaces, comments, aliases), `resolver-*`, `err-*` (error text
  coverage), `digit-*` (supplementary and post-Unicode-15 digits), `big-*`,
  `boot-*` (realistic application.yml files), and more.
* `cases-strict/` (242): small code point limit, 2 collection aliases, timestamps;
  200 sampled random cases.
* `cases-defaults/` (33): nesting depth 5 and the 50-alias default.

Random differential runs (`testdata/gen`, generated into a scratch directory,
run through Java and Go with `TestDiffDir`): 108000 token-soup/structured
cases (seeds 1-6, 41-46), 112000 byte-level mutants of the corpus (seeds 11-14,
31-36; they reach encodings and malformed bytes), 24000 under the `strict`
profile (seeds 21-24), and 623 inputs left in the Go fuzz cache by
`FuzzComposeAll` runs: 244,623 inputs, 0 disagreements at the end. Every
case that ever disagreed while the port was being built is committed:
`utf16be-fffe-char`, `utf16be-reversed-bom-mid`, `utf16le-reversed-bom-mid`
(a "reversed BOM" rule I had assumed in the JDK's UTF-16 decoder does not
exist) and the 20 `digit-*` cases (see below).

One-off runs, not committed because of size (3-6 MB inputs): 14 inputs at the
default 3 MB code point limit (edges at limit-3..limit+1, per-document reset,
inside a block scalar, comment, spaces, flow); all 14 dumps equal.
`TestDefaultLimits` pins those results with generated input.

## Parity (measured)

| set | inputs | identical dumps | mismatches |
|---|---|---|---|
| committed `cases` | 3220 | 3220 | none |
| committed `cases-strict` | 242 | 242 | none |
| committed `cases-defaults` | 33 | 33 | none |
| random runs (scratch) | 244623 | 244623 | none |
| 3 MB limit one-offs (scratch) | 14 | 14 | none |

Error text matches too: every `error:` line compares class, context, problem,
both marks (and code point / position for `ReaderException`). No problem-text
mismatch is left.

## What is reproduced, and how

* **Reader.** `UnicodeReader`'s BOM sniffing (UTF-8, UTF-16BE/LE; UTF-32 is not
  recognised, so `FF FE 00 00` is UTF-16LE with a NUL, as in SnakeYAML) and the
  JDK `InputStreamReader` decoders *including how they chunk*: `StreamReader`
  reads 1023 UTF-16 units at a time, a malformed sequence discards the whole
  chunk and raises `YAMLException(MalformedInputException: Input length = N)`
  with the JDK's malformed-length rules, a truncated tail is reported on the
  following read, and a non-printable character is reported when its chunk is
  loaded. Which error wins when both a syntax error and a bad byte exist
  therefore depends on the chunk boundary, and the port loads chunks at the
  same moments (`ensureEnoughData` makes one load attempt, as in Java).
* **Scanner/parser.** Translated method by method, including SnakeYAML's
  deviations (tab handling, `%` directives, flow-level going negative on a
  stray `]`, the 1024-character simple key rule, `scanPlain` lookahead,
  persistent `%TAG` handles across documents, `%YAML 1.x` accepted for any minor).
* **Composer.** Anchors per document, `found undefined alias`, two-steps
  construction for recursive aliases, `maxAliasesForCollections`,
  nesting depth (`depth > limit` counted over all nodes, so 51 levels pass at 50),
  merge key detection (`Merged`), explicit tags: `new Tag(...)` checks
  (empty, leading/trailing characters at or below U+0020 as `IllegalArgumentException`),
  URI-encoded tag values, and the default `UnTrustedTagInspector`
  (`Global tag is not allowed` for any `tag:yaml.org,2002:` tag outside the 14
  standard ones; Boot does not change the inspector).
* **Resolver.** The Java patterns as RE2 `\A(?:...)\z` (`Matcher.matches()`
  semantics), the first-character lists, the per-tag length limits in UTF-16
  units (10, 1024, 50), and the quirk that the `'\0'` first-character entry is
  stored under `null`, so an empty plain scalar resolves via the null list.
  `NoTimestampResolver` overrides the four-argument `addImplicitResolver`;
  the dumper's copy of it is checked against Boot's bytecode (`javap`).

## Judgement calls

* **Panics as exceptions.** The scanner and parser raise SnakeYAML's exceptions
  with an internal `panic(raise{...})` recovered once in `ComposeAll`; any other
  panic is also recovered and reported as `InternalError` (so the library never
  panics), and no test input produces one.
* **Comments dropped.** `processComments` is false in every supported
  configuration, so no comment token exists; the composer's comment collectors
  are replaced by the `peekEvent` calls they make (which can raise errors one
  step earlier).
* **Time bounds.** SnakeYAML scans every possible simple key per token and copies
  the whole tag handle table per document; both are quadratic. The port keeps
  possible simple keys in insertion order and checks only the oldest (stale keys
  are always a prefix), and keeps only handles other than `!`/`!!` plus the
  current document's two. Both are equivalent to Java's behaviour (the
  random runs and `tag-directive-persist*`, `*-long-key-*` cases confirm it).
  The reader drops consumed input amortised, so memory is O(window).
  `TestPathologicalInputs` runs about 60 inputs of half a megabyte aimed at
  quadratic behaviour.
* **Recursion.** Only the composer recurses, bounded by `NestingDepthLimit`; a
  limit beyond 100000 is capped, and deeper input returns an
  `*Error` of class `StackOverflowError` instead of overflowing the Go stack.
* **Lone surrogates.** Java strings may hold lone surrogates (`"\uD83D"`); Go
  values get U+FFFD for them (adjacent escaped halves combine into one
  character, as in Java). The dumper prints a lone surrogate as `\u{FFFD}`, so
  the two cannot be told apart in the dump; resolver and tag logic never see
  the difference.
* **Digits.** `Character.isDigit` (directive versions, block scalar indentation
  indicators) is table-driven from the JDK (`javadigits.go`, generated by
  `testdata/dumper/GenDigits.java`) because Go's Unicode tables are newer
  (Unicode 17 vs Java 21's 15.0). `Integer.parseInt` reads UTF-16 units, so a
  supplementary digit passes `isDigit` and then raises an uncaught
  `NumberFormatException`, which the port reports as such (that disagreement
  was found by the `digit-*` cases).
* **Uncaught Java exceptions** that SnakeYAML lets escape are returned as
  `*Error` with the Java class name: `NumberFormatException` (`"\x` at end of
  input, `"\U80000000"`, supplementary digits), `IllegalArgumentException` (tag
  with leading/trailing space or control characters), and the
  `YAMLException` wrapping a decode failure.
* **Additions to the requested API:** `Node.Flow`, `Error.HasContextMark`,
  `ContextLine`, `ContextColumn`, `HasProblemMark`, `CodePoint`, `Position`,
  and the exported `Dump`.
* **Not ported:** constructors, representers, emitter, comment events,
  `ProcessComments`, `MergeOnCompose`, custom tag inspectors, `Mark` snippets.

## Running

```
GOWORK=off go vet ./rt/config/internal/snakeyaml/...
GOWORK=off go test -count=1 ./rt/config/internal/snakeyaml/...
GOWORK=off go test -run '^$' -fuzz FuzzComposeAll -fuzztime 60s ./rt/config/internal/snakeyaml
```
