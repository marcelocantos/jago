# Review: `rt/config` `spring.config.import` (round 2)

**Verdict: ACCEPT WITH NAMED LIMITS.**

Reviewer: Grok 4.7. Maker: Claude Sonnet 5.5 (commits `95ed5e56`, `9d1e15db`, `90974ccd`). Frozen tree: `/Volumes/Storage/worktrees/jago-review-config-import-r1` at `69e017f8`. This review did not re-run the maker's `go test` suite. An earlier reviewer measured that those tests pass and that 48 committed fixtures re-record byte for byte on both Boot lines; that measurement is cited, not repeated. Everything else in the earlier notes was discarded. The scenario list was written and committed (`2bf89103`, [pre-run.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/pre-run.md)) before any recording. The file's own "Count: 62" is wrong: there are 63 `### r2-` headings, and 63 fixtures were recorded. The list was not edited after the runs.

Each statement below is marked **measured** (this review, against Boot 4.1.3 and 4.2.0), **sourced** (read in the frozen tree), **cited** (the earlier reviewer's completed step), or **judgement**.

## Counts

Same outcome on Spring Boot 4.1.3 and 4.2.0. The two lines' `expected.json` files are byte-identical (`cmp`, 63 cases, 0 diffs). **Measured.**

| Outcome | Count | Scenarios |
|---|---|---|
| MATCH | 53 | listed below |
| MISMATCH | 3 | `r2-08-unreadable-mandatory`, `r2-09-unreadable-optional`, `r2-34-placeholder-circular` |
| REFUSED BY NAME | 7 | `r2-11-path-is-directory`, `r2-22-hint-utf16`, `r2-31b-placeholder-to-vault`, `r2-35d-uppercase-http`, `r2-35e-uppercase-optional`, `r2-35h-aws-parameterstore`, `r2-36a-file-percent` |
| CRASH | 0 | |

No successful load returned a different property, profile, source, or source key from Boot. The three mismatches are failures on both sides whose text does not match. The seven refusals are places Go stops with `*config.UnsupportedError` where Boot either completes or fails with a different exception. **Measured.**

### How a row was classified

The runner at [runner/main.go](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/runner/main.go) calls `config.Load` from the frozen module (`replace` in a scratch module, `GOWORK=off`). `classpath_jar` is packed as a zip `fs.FS`. Otherwise the class path is `os.DirFS`. Comparison follows `fixtures_test.go` (active profiles, property-source names, source keys, enumerable keys, property values, queries, profile expressions) and also compares default profiles, which `TestFixtures` does not. `spring.application.pid` is ignored. A Go `*UnsupportedError` is REFUSED BY NAME even when Boot also fails. Both fail and Boot's message (origin suffix stripped) or its root reason is contained in Go's error for the config-data exceptions, for `Unable to load config data from`, or for any other class whose text after `": "` is contained: MATCH. Otherwise one side's failure text that the other does not contain is MISMATCH. A panic would be CRASH. **Sourced** (runner and `fixtures_test.go`). The containment rule did not hide a difference: the three mismatches failed it because Go's text is shorter than Boot's, not the other way around. **Measured.**

## Mismatches

Both lines, same text. **Measured.**

### r2-08-unreadable-mandatory

`secret.properties` is mode `000`. The import is mandatory.

Spring:

```
java.lang.IllegalStateException: IO error on loading imports from [secret.properties]
|| java.io.FileNotFoundException: secret.properties (Permission denied)
```

Go:

```
config: IO error on loading file [secret.properties]: open <absolute path of secret.properties>: permission denied
```

### r2-09-unreadable-optional

Same file mode. The import is `optional:secret.properties`. Optional does not swallow the error on either side.

Spring:

```
java.lang.IllegalStateException: IO error on loading imports from [optional:secret.properties]
|| java.io.FileNotFoundException: secret.properties (Permission denied)
```

Go: the same `IO error on loading file [secret.properties]` as r2-08, with this fixture's absolute path. The `optional:` label is gone.

**Sourced.** [load.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/load.go) formats `IO error on loading %s` with the resource's `String()`, which is `file [<path>]`, not `imports from [<location>]`. `rt/config` at `69e017f8` is identical to this checkout (`git diff 69e017f8 HEAD -- rt/config` empty at review time). The README's error-text claim covers `ConfigDataResourceNotFoundException`, `ConfigDataLocationNotFoundException`, `InvalidConfigDataPropertyException`, `InactiveConfigDataAccessException`, and the reason inside `Unable to load config data from`. It does not cover this `IllegalStateException`. **Sourced** (README "Decisions", "The error text").

**Judgement.** Both fail closed, including the optional import. The gap is wording: `imports` versus `file`, the declared location versus the resource, and a relative name versus an absolute path. Named limit below. Not a wrong property.

### r2-34-placeholder-circular

`imp=${imp}` and `spring.config.import=optional:${imp}`.

Spring:

```
org.springframework.boot.context.properties.bind.BindException: Failed to bind properties under 'spring.config.import' to java.util.List<org.springframework.boot.context.config.ConfigDataLocation>
|| org.springframework.util.PlaceholderResolutionException: Circular placeholder reference 'imp' in value "${imp}" <-- "optional:${imp}"
```

Go:

```
Circular placeholder reference 'imp'
```

**Sourced.** [placeholder.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/placeholder.go) returns `PlaceholderError` whose text is only the key. It does not wrap a bind failure or keep the value chain.

**Judgement.** Both fail closed. A check that requires Boot's `BindException` text, or the chain `"${imp}" <-- "optional:${imp}"`, fails. Named limit below.

## Refused by name

Same feature and same Go text on both lines. **Measured.** Fairness is **judgement**.

| Scenario | Boot | Go feature | Fair? |
|---|---|---|---|
| `r2-11-path-is-directory` | Load succeeds. The directory listing is a property `inside.txt` with an empty value, plus `k=base`. | `directories read as config files`, wrapped in `IO error on loading file [extra.properties]` | Yes. README already names this for a location read as a file (`inv-loc-required-file-is-directory`). This is the same refusal on an import. |
| `r2-22-hint-utf16` | Load succeeds. `k=base` from the declaring file. The hinted file contributes a key `欽數瑲愊` with an empty value (the bytes decoded as the wrong charset). | `file hint encodings` (UTF-16) | Yes. README allows only UTF-8, ISO-8859-1, and US-ASCII. Boot's success is a garbage property. |
| `r2-31b-placeholder-to-vault` | Load succeeds. The placeholder resolves to `optional:vault://secret/app`. Nothing else is loaded (`k=base`). | `spring.config.import`, resolver `vault:` | Yes. README: library schemes are refused, not reproduced, because Boot without the library treats the text as a file name and Boot with it resolves a secret. Neither is what a port should silently do. Go is stricter: an optional vault import that Boot ignores fails the whole load. |
| `r2-35h-aws-parameterstore` | Load succeeds. `optional:aws-parameterstore:my-param` loads nothing else (`k=base`). | `spring.config.import`, resolver `aws-parameterstore:` | Yes, same policy. README already says the prefix test is wider than Boot's `URL_PREFIX` (no `-`), so Boot reads `aws-parameterstore:` as a relative path. |
| `r2-35d-uppercase-http` | Load succeeds. `optional:HTTP://127.0.0.1/x.properties` loads nothing else (`k=base`). | `URL config locations` | Yes, as the named URL refusal. Extra, measured: Go lowercases the scheme in `resource` and refuses; Boot completes. Lowercase `http:` is already a refusal fixture (`imp-g15`). |
| `r2-35e-uppercase-optional` | Both fail. Boot: `IllegalStateException: Unable to load config data from 'OPTIONAL:vault://secret/app'` with root `Incorrect ConfigDataLocationResolver chosen...`. | `spring.config.import`, resolver `OPTIONAL:` | Yes. `optional:` is case-sensitive on both sides, so it is not stripped. Both fail closed. Go names the feature; Boot names the resolver. |
| `r2-36a-file-percent` | Load succeeds. `optional:file:./a%20b.properties` is percent-decoded. Source `file [a b.properties]`, `k=space`. | `file locations with URL syntax` | Yes. README already refuses `%`, `#`, `?` in a file location rather than decoding. The measured gap is that Boot loads `k=space` and Go does not start. |

**Sourced** for the feature strings: `refuseLocationKind` in [configdata.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/configdata.go) (`importScheme` allows `-`; `resolvedSchemes` does not include `vault` or `aws-parameterstore`; the scheme is lowercased), and `resource` / `read` / `charset` in [location.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/location.go).

## MATCH (53)

Both lines. Empty diff on profiles (active and default), sources, source keys, keys, properties, queries, and profile expressions. **Measured.**

Precedence and declaration site: `r2-01-all-sites`, `r2-02-relaxed-env-spellings`, `r2-03-indexed-versus-scalar`, `r2-39-indexed-and-scalar-same-file`.

Activation: `r2-04-include-activates-later-import`, `r2-05-subdir-profile-then-dotdot`, `r2-06-import-from-profile-doc-sets-include`, `r2-07-group-in-imported`.

Missing and groups: `r2-11b-slash-on-file`, `r2-12a-group-second-missing`, `r2-12b-jar-mandatory-missing`, `r2-12c-on-not-found-json`, `r2-12d-on-not-found-defaults`, `r2-13a-optional-group-first-missing`, `r2-13b-group-mandatory-then-optional-missing`, `r2-13c-optional-group-second-missing`, `r2-14-comments-whitespace`.

Relative, jar, class path, location: `r2-15-file-scheme-not-relative`, `r2-16-jar-dotdot`, `r2-17a-classpath-dot-forms`, `r2-17b-classpath-star-slash` (both error `Location 'classpath*:/extra.properties' cannot use classpath wildcards`), `r2-18-location-additional-profile`, `r2-27-dir-classpath-dedup`.

Wildcards, hints, odd bytes: `r2-19-wildcard-order`, `r2-20-wildcard-nested-profile` (both error `Location 'file:./mods/*/cfg/application.yaml' must end with '*/'`), `r2-21-hint-misleading-profile`, `r2-41-backslash`, `r2-42-bom`.

Documents and placeholders: `r2-23-properties-doc-placeholder`, `r2-24-imported-properties-doc-imports`, `r2-24b-imported-properties-doc-inactive`, `r2-32-placeholder-earlier-yaml-doc`, `r2-44-imported-yaml-doc-placeholder`, `r2-40a-only-commas`, `r2-40b-yaml-null-item`, `r2-30-placeholder-default-scheme`, `r2-31a-placeholder-comma-list`, `r2-33a-placeholder-nested-env`, `r2-33b-placeholder-from-json`, `r2-33c-import-in-json-placeholder-from-file`, `r2-37-env-content-imports`.

Cycles and identity: `r2-25-cycle-three`, `r2-26-four-spellings`, `r2-28-symlink`, `r2-29-absolute-existing`.

Schemes that matched: `r2-35a-uppercase-file`, `r2-35b-uppercase-classpath`, `r2-35c-uppercase-configtree`, `r2-35f-uppercase-env`, `r2-35g-semicolon-configtree`, `r2-36b-file-fragment`, `r2-36c-file-host`, `r2-36d-file-triple-slash`.

Two of those matches need a narrower reading:

- **`r2-27-dir-classpath-dedup`.** Boot keeps both the `file:../classpath/a.properties` source and the `classpath:/a.properties` source, and `k=from-a`. Go matches. **Measured.** This is not the README's directory-classpath identity case (an absolute `file:` of the same underlying file as a directory class path). A relative `file:../` is a different resource. **Judgement.** The README limit stands; this scenario did not hit it.
- **`r2-36d-file-triple-slash`.** Boot loads the absolute file (`k=triple`) from `file:///<abs>/triple.properties`. Go matches. **Measured.** **Sourced:** `resource` refuses a `file:` location whose rest starts with `//` unless it starts with `///`, so three slashes are a local path.

## Named limits

Already in the README, and this round agrees they are fair. **Judgement**, on the measurements above.

- Library schemes (`vault:`, `aws-parameterstore:`, and the wider-than-`URL_PREFIX` hyphen test) are refused. Boot without the library ignores an optional one.
- `http:` / `https:` / other URL locations are refused, including uppercase `HTTP:`, which Boot ignores when optional.
- A directory imported as a file is refused. Boot reads the listing.
- A file hint whose charset is not UTF-8, ISO-8859-1, or US-ASCII is refused. Boot mis-decodes UTF-16.
- `%` in a `file:` location is refused. Boot percent-decodes and loads the file.
- A directory class path and a `file:` of the same underlying file can be one resource in Boot and two here. Not triggered by `r2-27`. Not re-measured as the absolute-identity pair.

New, not stated in the README. **Judgement.**

1. **Unreadable import, r2-08 and r2-09.** Both sides fail, optional included. Go says `IO error on loading file [<resource>]` and includes the absolute path and `permission denied`. Boot says `IO error on loading imports from [<location as declared>]` with root `FileNotFoundException: <name> (Permission denied)`.
2. **Circular placeholder in an import, r2-34.** Both sides fail. Go says `Circular placeholder reference '<key>'`. Boot says `BindException` on `spring.config.import` whose root is `PlaceholderResolutionException` with the value chain.

## Claims against the code

**Sourced** unless marked.

- The README's import section matches the code that ran: relative resolution via `resourceLocationOf`, `optional:` on a `;` group through `split` (the prefix is re-parsed per part from the whole string), profile-specific imports, and the refusal table. The 53 matches are the measurements behind the precedence, activation, placeholder, jar, and wildcard claims this list was built to stress. The 215 `imp-*` fixtures were not re-run. **Cited** that the maker's suite passes.
- **Stale package comment.** [environment.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/environment.go) lines 12–14 still say `spring.config.import` is an error that names the feature. The code imports it, and the README says it is implemented. Comment only. Not a behaviour gap.
- **`classpath_jar` is not what `go test` runs.** `fixtureArgs` in [fixtures_test.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/config/fixtures_test.go) always uses `os.DirFS` of `classpath/`. It never reads `classpath_jar`. The recorder does pack a jar. This review's runner packed a zip for the jar scenarios; `r2-12b-jar-mandatory-missing` and `r2-16-jar-dotdot` matched the jar recordings. **Measured.** **Judgement:** the Fixtures section overstates what `TestFixtures` executes. The jar path itself agreed with Boot on the two scenarios that used it here.
- **A host in a `file:` location is implemented and not pinned by a recording that reaches it.** `resource` refuses `//` that is not `///`. No fixture under `testdata/fixtures` contains `file://`. The README row cites `inv-loc-percent-escape` and `inv-loc-fragment` for `%`, `#`, `?`, and a host. Those two files are a percent-escaped directory and `file:./x#y.properties`. There is no `?` fixture. **Sourced.**
- **`r2-36c-file-host` did not reach that check.** The import is `optional:file://localhost/tmp/jago-no-such`. `fileReferences` returns no reference for an optional location that does not end in a known extension, before `resource`. Boot also loads nothing (`k=base`, import text kept). **Measured** outcome, **sourced** reason. A host location that ends in `.properties` was not recorded.
- **`r2-36b-file-fragment` is not a fragment refusal.** The properties value is `optional:file:./a.properties#frag` (`#` mid-value is not a comment). The location does not end in a known extension, so the same early return applies. Boot keeps that string and does not load `a.properties` (`k` not found). Go matches. **Measured.** The maker's fragment refusal is `inv-loc-fragment` (`file:./x#y.properties`, which does end in `.properties`). Not re-run.
- Nothing in this round was silently accepted: every Go success matched Boot's properties, and every unsupported path that ran returned `*UnsupportedError`. The host and fragment checks did not run on r2-36b and r2-36c, so they were not silently skipped past a location Boot would still resolve; both sides loaded nothing. **Measured** and **judgement**.

## What was not measured

- Spring Boot 4.0 and patch lines other than 4.1.3 and 4.2.0.
- JVM system properties (`-Dspring.config.import`). `Args` has no system properties. **Sourced.**
- The 215 `imp-*` fixtures, apart from the cited earlier result that the maker's tests pass and 48 committed fixtures re-record byte for byte.
- The README's absolute `file:` versus directory-classpath identity (one resource in Boot). `r2-27` is a different shape. `r2-29` is an absolute `file:` of an existing file and matched; it is not that pair.
- A `file://host/.../x.properties` location (known extension), so the host refusal against Boot.
- A `?` query in a file location.
- A `#` fragment on a location that still ends in a known extension, as an import. `inv-loc-fragment` exists and was not re-run.
- A mandatory (not optional) library scheme, beyond `r2-35e` where both sides already fail.
- Non-UTF-8 file contents other than the UTF-16 hint and the BOM case (`r2-42`, which matched).
- `HashMap` tree bins, `Collator`, placeholder depth, and the YAML size cap. Not in this scenario list.

## How this was run

Recorder: the frozen tree's `rt/config/testdata/recorder`, both lines, Temurin 21 (`/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`, OpenJDK 21.0.13.1). Commands, the scratch module, and the private Gradle cache are in [commands.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/commands.md). Inputs and both recordings are under [docs/reviews/rt-config-import-r2/fixtures](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/fixtures). The runner's classification is [results.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/results.json). The two `secret.properties` files are committed mode `644` so the tree is readable; a rerun of r2-08 and r2-09 has to `chmod 000` them again before recording or replaying.
