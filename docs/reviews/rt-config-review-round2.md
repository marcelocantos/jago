# Review of `rt/config` — Round 2

- **Reviewer:** Gemini 4 Neon (independent review; maker is Claude Sonnet 5.5)
- **Date:** 2026-12-10
- **Reviewed commits:** `42b0e93`..`99bf1f2` on `master`
- **Contract:** [docs/design/runtime-packs.md](../design/runtime-packs.md) (`rt/config` section and general pack rules), [docs/design/principles.md](../design/principles.md), and [rt/config/README.md](../../rt/config/README.md)
- **Artifacts:** 60 new recorded review cases (inputs, real Spring Boot 4.2.0 `expected.json`, and `command.txt`), subprocess-isolated comparison runner, full results, and reproduction commands under [docs/reviews/rt-config-round2/](rt-config-round2/)

## Verdict: **REJECT**

**Judgement:** The maker did a thorough job addressing Round 1 — **14 of 15 Round 1 findings are fixed** (the 15th, L1, is documented as an unmodelled cache quirk), and all 32 sampled post-Round-1 fixtures reproduce byte-for-byte from real Spring Boot 4.2.0. However, Round 2 adversarial testing across 60 new Spring-recorded cases uncovered **two unrecoverable `fatal error: stack overflow` crashes** (one on a self-merging YAML anchor that Spring Boot 4.2 itself accepts cleanly), **four silent omissions of stock Spring Boot 4.2 features** (`env:` location resolver, `[.<ext>]`/`[encoding=...]` `FileHint` syntax, `VCAP_APPLICATION`/`VCAP_SERVICES`, and `spring.config.on-not-found=ignore`), and **multiple high-severity behavioral disagreements** (`Bind()` returning contradictory values for colliding spellings of the same key, cross-document YAML aliases silently accepted, spurious `""` map keys in `Bind()` for non-ASCII/punctuation keys and `Lookup("qk")` matching `"qk."`, empty YAML documents fabricated/mis-numbered, two `on-profile` bootstrap placeholder bugs, and semicolon `optional:` propagation). Per the pack contract ("what a pack does not implement fails loudly ... It never silently behaves differently"), these must be resolved before acceptance.

---

## 1. Maker's checks & Round 1 status (Measured)

### 1.1 Package checks (Measured)
- `GOWORK=off go vet ./rt/config/...` — **passed** (0 warnings).
- `GOWORK=off go test -count=1 ./rt/config/...` — **passed** (all unit tests, `TestInputsNeverPanic`, and all 419 fixture subtests in 2.975s).
- `GOWORK=off go vet ./rt/config/testdata/recorder` — **passed**.

### 1.2 Round 1's 15 findings re-tested against current code (Measured)
Re-ran Round 1's runner (`GOWORK=off go run docs/reviews/rt-config/runner.go docs/reviews/rt-config/fixtures`) across all 53 Round 1 cases. Result: **41 PASS**, **11 expected `*UnsupportedError` refusals** (`rev-01`..`rev-10`, `rev-49`; Round 1's runner does not special-case `unsupported` and prints the exact `*UnsupportedError`), and **1 remaining diff** (`rev-20`, L1).

| ID | Round 1 finding | Status | Observed result (Measured) |
|---|---|---|---|
| **C1** | Panic on YAML underscore scalars (`rev-19-yaml-underscore-scalars`) | **Fixed** | `PASS rev-19-yaml-underscore-scalars` (no panic; exact parity with Spring Boot 4.2). |
| **C2** | Silent omission of list/indexed `spring.config.import` (`rev-01`, `rev-02`, `rev-03`, `rev-04`, `rev-49`) | **Fixed** | All 5 fail `Load` with `*UnsupportedError(Feature="spring.config.import")`. |
| **C3** | Silent omission of YAML tags on collections (`rev-05`, `rev-06`, `rev-40`) | **Fixed** | `rev-05` (`!!set`), `rev-06` (`!!omap`), and `rev-40` (`!custom`) all fail `Load` with `*UnsupportedError(Feature="YAML tags")`. |
| **H1** | No placeholder resolution in bootstrap properties (`rev-14`, `rev-15`, `rev-16`, `rev-44`) | **Fixed** | All 4 `PASS`. |
| **H2** | `on-profile` YAML list and empty string mishandled (`rev-30-on-profile-yaml-list-and-empty`) | **Fixed** | `PASS rev-30-on-profile-yaml-list-and-empty`. |
| **H3** | `.properties` `!---` divider ignored (`rev-21`, `rev-41`) | **Fixed** | Both `PASS`. |
| **H4** | Invalid YAML octals coerced to floats (`rev-18`, `rev-47`) | **Fixed** | Both `PASS`. |
| **H5** | Empty `spring.config.location=` fell back to defaults (`rev-46-empty-config-location`) | **Fixed** | `PASS rev-46-empty-config-location`. |
| **H6** | `spring.profiles.default` not rejected in profile-specific file (`rev-32a-default-in-profile-file`) | **Fixed** | `PASS rev-32a-default-in-profile-file`. |
| **M1** | Bracketed/dotted `spring.profiles.group` dropped (`rev-29-profile-group-special-names`) | **Fixed** | `PASS rev-29-profile-group-special-names`. |
| **M2** | Surrogate pairs not joined in `.properties` keys (`rev-22-properties-unicode-and-lists`) | **Fixed** | `PASS rev-22-properties-unicode-and-lists`. |
| **M3** | YAML collection mapping key returned plain error (`rev-08-yaml-collection-key`) | **Fixed** | Fails `Load` with `*UnsupportedError(Feature="YAML mapping keys", Detail="a collection used as a mapping key")`. |
| **M4** | `Bind("")` / `Sub("")` rejected empty prefix (`rev-50`) | **Fixed** | `Bind("")` and `Sub("")` now bind all root properties ([rt/config/config.go:393-399](../../rt/config/config.go#L393-L399)), covered by `TestBindEmptyPrefixBindsEverything`. |
| **L1** | Mixed `1`/`'1'` and `true`/`'true'` YAML keys (`rev-20-yaml-mixed-type-keys`) | **Not fixed (documented limit)** | Round 1 runner still reports `Query("m.1"): Go="str", Spring="num"` and `Query("m.true"): Go="strval", Spring="boolval"`; intentionally unmodelled (see §5). |
| **L2** | Refusal audit gaps (unknown `optional:<scheme>:`, `{cipher}`, `${random.*}`) | **Partly fixed** | `{cipher}` documented in README; plain Boot verified to treat `vault:` as a file path (`config-location-unknown-scheme-*`). **However**, README's claim that "Boot has no other location resolvers here" is false — Round 2 found 4 stock Boot 4.2 silent omissions (see C2–C5 below). |

---

## 2. Fixture authenticity & refusal-recording audit

### 2.1 Re-recording of 32 post-Round-1 fixtures (Measured)
Copied **32 fixtures added since Round 1** (commit `539e11c`) across all categories into `$(scratch-root)/jago-review-config2-auth/fixtures/`, deleted their `expected.json` and `command.txt`, re-recorded them with `rt/config/testdata/recorder` against Spring Boot 4.2.0 and JDK 21, and diffed every generated `expected.json` and `command.txt` against `rt/config/testdata/fixtures/`:

- `bootstrap-placeholder-additional-location`, `bootstrap-placeholder-on-profile-from-file`, `bootstrap-placeholder-profile-file-key`, `bootstrap-spelling-config-additional-camel`, `bootstrap-spelling-profiles-bracketed-last`, `config-import-in-inactive-document`, `config-location-empty-and-additional`, `config-location-unknown-scheme-optional`, `config-name-empty`, `error-legacy-profiles-indexed`, `error-profile-name-in-group`, `error-yaml-float-underscore-dot`, `json-number-boundaries`, `legacy-profiles-in-env`, `lookup-same-source-spellings-hash-order`, `on-profile-indexed-properties`, `on-profile-shape-list-dev-and-empty`, `profile-active-yaml-empty-list-masks-lower`, `profile-default-empty`, `profile-group-yaml-bracket-key`, `properties-divider-after-continuation`, `properties-key-surrogates-and-escapes`, `random-escaped-placeholder`, `rev-16-placeholder-in-group-and-on-profile`, `rev-29-profile-group-special-names`, `unsupported-cloud-platform-with-on-profile-active`, `unsupported-config-import-active-on-profile-doc`, `unsupported-random-in-profile-include`, `yaml-aliases-51`, `yaml-nesting-block-51`, `yaml-scalar-boundaries`, `yaml-tag-omap-nested`.

**Result (measured):** **32/32** reproduced both `expected.json` and `command.txt` **byte for byte** (`TOTAL_DIFFS=0`). The committed fixtures are genuine real Spring Boot 4.2.0 recordings.

### 2.2 Soundness of recording only `{"spring_accepted": true}` for refused inputs (Judgement, grounded in sourced code)
Examined [rt/config/testdata/recorder/main.go:111-120](../../rt/config/testdata/recorder/main.go#L111-L120) and [rt/config/fixtures_test.go:108-135](../../rt/config/fixtures_test.go#L108-L135):
- **Sound for `Load`-refused cases, with one caveat:** The recorder still runs real Spring Boot 4.2 and aborts recording if Spring throws (`marked unsupported, but Spring stops`), so `{"spring_accepted": true}` genuinely witnesses that Spring accepts the input while keeping recordings deterministic when Spring produces random values (`${random.*}`, even random profile names) or timezone-dependent strings (`!!timestamp`). **Caveat:** Recording only `spring_accepted: true` does **not** verify that Spring actually *honoured* the unsupported feature rather than ignoring it as a no-op. For example, `unsupported-cloud-platform-yaml-list` (`on-cloud-platform: [kubernetes, heroku]`) and `unsupported-cloud-platform-properties-indexed` (`on-cloud-platform[0]=kubernetes`) succeed in Spring because Boot binds `on-cloud-platform` to a single `CloudPlatform` enum, not a list — discarding the output hides whether the input activated or skipped the document.
- **Weak for `unsupported_reads` cases:** When `unsupported_reads` is set (e.g. `rev-09-random-in-env`, `rev-10-random-dynamic-placeholder`, `unsupported-random-key-shadow`), `Load` succeeds and only named reads fail, yet `fixtures_test.go:108-125` returns early without asserting any non-random `queries` (even though `case.json` lists `"queries": ["k"]`), `active_profiles`, or `property_sources`.

---

## 3. Round 2 adversarial testing: 60 new Spring-recorded cases (Measured)

Recorded **60 new cases** (`r2-01` through `r2-55`, including sub-cases `r2-28a..e` and `r2-48a..b`) from real Spring Boot 4.2.0 under [docs/reviews/rt-config-round2/fixtures/](rt-config-round2/fixtures/) and ran them through `rt/config` using a subprocess-isolated runner ([docs/reviews/rt-config-round2/runner.go](rt-config-round2/runner.go), raw output in [docs/reviews/rt-config-round2/results.txt](rt-config-round2/results.txt)):

- **32 cases passed** full parity with Spring Boot 4.2.0:
  `r2-01-placeholder-profile-file-to-group-member`, `r2-03-additional-location-dir-with-profiles-and-config-subdir`, `r2-04-same-key-six-sources`, `r2-05-include-in-active-on-profile-doc`, `r2-06-include-in-inactive-on-profile-doc`, `r2-07-group-activates-on-profile-doc-with-include`, `r2-08-default-profile-expanded-by-group`, `r2-09-include-multi-source-order-and-groups`, `r2-11-bootstrap-indexed-profile-with-comma`, `r2-13-location-trailing-semicolon`, `r2-14-location-in-config-file-ignored`, `r2-15-relaxed-get-vs-bind-mixed-shapes`, `r2-17-bind-mixed-spelling-across-sources`, `r2-18-env-colliding-after-relaxing`, `r2-21-properties-continuations-separators-escapes`, `r2-22-properties-list-syntax-edges`, `r2-23-properties-divider-edges`, `r2-24-yaml-block-and-folded-scalars`, `r2-26-yaml-explicit-null-nonempty`, `r2-28a-yaml-dup-plain-string`, `r2-28b-yaml-dup-int-octal`, `r2-28c-yaml-dup-bool-yes-true`, `r2-28d-yaml-dup-flattened-dotted`, `r2-28e-yaml-dup-merge-keys`, `r2-31-yaml-merge-precedence-and-nested`, `r2-33-yaml-root-literal-with-directive-line`, `r2-34-large-properties-and-yaml`, `r2-35-placeholders-escapes-and-cycles`, `r2-36-json-placeholder-in-json-itself`, `r2-37-json-in-defaults-and-precedence`, `r2-46-silent-omission-base64-location`, `r2-49-hash-order-capacity-resize`.
- **2 cases correctly refused** with `*UnsupportedError` (expected refusals for `${random.*}` / `spring.config.import` in files):
  `r2-38-random-overridden-by-cli-and-unknown-key` (refused `${random.thing}` at `Load`, which Spring resolves from `RandomValuePropertySource`), `r2-39-import-overridden-to-empty-by-cli` (refused `spring.config.import` in `application.properties`, which Spring still imports despite empty `--spring.config.import=`).
- **2 cases crashed with fatal unrecoverable `stack overflow`**:
  `r2-30-yaml-recursive-anchor`, `r2-54-yaml-self-merge`.
- **24 other cases failed** (8 covering 4 stock Spring Boot silent omissions, 10 covering 6 high-severity behavioral disagreements, 4 covering medium-severity disagreements/over-refusals, and 1 history-cache diff in `r2-16` plus 1 combined history/Bind diff in `r2-50`).

---

## 4. New findings, ordered by severity

All observations below are **measured** against real Spring Boot 4.2.0 unless explicitly marked **sourced** or **judgement**.

### Critical

#### C1. Fatal unrecoverable stack overflow on recursive YAML anchors and self-merging mappings (`r2-54-yaml-self-merge`, `r2-30-yaml-recursive-anchor`)
- **`r2-54-yaml-self-merge`** (`a: &a\n  <<: *a\n  x: 1\n`):
  - **Spring Boot 4.2.0:** **Succeeds cleanly**, returning `a.x = "1"`.
  - **Go (`rt/config`):** **Fatal unrecoverable crash** (`fatal error: stack overflow`) in `mappingPairs` ([rt/config/yaml.go:115-150](../../rt/config/yaml.go#L115-L150)) — cannot be caught by `recover()`.
- **`r2-30-yaml-recursive-anchor`** (`a: &a [ *a ]`):
  - **Spring Boot 4.2.0:** Fails cleanly with `java.lang.IllegalStateException: java.lang.StackOverflowError`.
  - **Go (`rt/config`):** **Fatal unrecoverable crash** inside `flattenValue` ([rt/config/yaml.go:222-262](../../rt/config/yaml.go#L222-L262)) — with Go's default 1 GB stack limit it exhausts memory allocating `a[0][0]...` until killed by the OS (`SIGKILL`); with a 4 MB stack limit it immediately aborts with `fatal error: stack overflow`.
- **Cause (sourced):** `nestingDepth` ([rt/config/yaml.go:81-92](../../rt/config/yaml.go#L81-L92)) does not follow aliases, and neither `mappingPairs` nor `flattenValue` tracks active/visited `*yaml.Node` ancestors to break self-merges or reject cyclic aliases cleanly. Directly violates `TestInputsNeverPanic`'s stated invariant.

#### C2. Silent omission of stock Spring Boot 4.2 `env:` location resolver (`r2-41-silent-omission-env-location-resolver`, `r2-42-silent-omission-env-location-yaml-hint`, `r2-52-silent-omission-env-location-required`)
- Stock Spring Boot 4.2 ships `SystemEnvironmentConfigDataLocationResolver` in `META-INF/spring.factories` (**sourced** from `spring-boot-4.2.0.jar`), supporting `env:<VAR>` and `env:<VAR>[.<ext>]` in `spring.config.location` / `additional-location` / `import`.
- **Measured:**
  - `r2-41` (`--spring.config.additional-location=optional:env:MY_CFG` with `MY_CFG="from.env.loc=yes\nother.key=42"`): Spring loads `System environment variable [MY_CFG] content loaded using PropertiesPropertySourceLoader` (`from.env.loc="yes"`, `other.key="42"`). Go **silently succeeds with no error** and returns `found=false` for both keys.
  - `r2-42` (`--spring.config.additional-location=optional:env:MY_YAML[.yaml]`): Spring loads `MY_YAML` as YAML (`app.from-env-yaml="hello"`, `app.port="8081"`, `Bind("app")={"fromEnvYaml":"hello","port":"8081"}`). Go **silently succeeds** and returns `found=false` / `Bind("app")={}`.
  - `r2-52` (non-optional `--spring.config.additional-location=env:MY_CFG`): Spring succeeds (`from.req.env="yes"`); Go fails with a plain error `Unable to load config data from 'env:MY_CFG'` (not `*UnsupportedError`).
- **Cause (sourced):** `parseLocation` ([rt/config/load.go:338-370](../../rt/config/load.go#L338-L370)) does not recognise `env:`, treating `optional:env:...` as a relative file with an unknown extension and silently skipping it. This also contradicts [rt/config/README.md:109-110](../../rt/config/README.md#L109-L110) ("Boot has no other location resolvers here"). Must either be implemented or fail loudly with `*UnsupportedError`.

#### C3. Silent omission of stock Spring Boot 4.2 `FileHint` syntax (`[.<ext>]` and `[encoding=...]`) (`r2-43-silent-omission-file-hint-extension`, `r2-44-silent-omission-file-hint-encoding-utf8`, `r2-53-silent-omission-file-hint-required`)
- Stock Spring Boot 4.2 supports `FileHint` brackets (`[.properties]`, `[.yml]`, `[.yaml]`, `[encoding=UTF-8]`) on `file:`, `classpath:`, and `env:` locations (**sourced** from `org.springframework.boot.context.config.FileHint`).
- **Measured:**
  - `r2-43` (`--spring.config.additional-location=optional:file:./custom.txt[.properties]`): Spring loads `custom.txt` as properties (`hinted.key="from-txt-hint"`). Go **silently succeeds** and skips `custom.txt` (`hinted.key` `found=false`).
  - `r2-44` (`--spring.config.additional-location=optional:file:./utf8.properties[encoding=UTF-8]`): Spring loads `utf8.properties` as UTF-8 (`greeting="café-日本語"`). Go **silently succeeds** and skips `utf8.properties` (`greeting` `found=false`).
  - `r2-53` (non-optional `file:./custom.txt[.properties]`): Spring succeeds (`hinted.req="yes"`); Go returns plain error `Unable to load config data from ...` instead of loading or returning `*UnsupportedError`.
- **Cause (sourced):** `resources` ([rt/config/load.go:441-453](../../rt/config/load.go#L441-L453)) takes `path.Ext(loc.dir)` verbatim, sees `.txt[.properties]` / `.properties[encoding=UTF-8]` as unknown extensions, and silently returns `nil, nil` when `optional:`. Must either be implemented or refused with `*UnsupportedError`.

#### C4. Silent omission of stock Spring Boot 4.2 Cloud Foundry `VCAP_APPLICATION` / `VCAP_SERVICES` (`r2-47-silent-omission-vcap-env`)
- Stock Spring Boot 4.2 registers `CloudFoundryVcapEnvironmentPostProcessor` in `META-INF/spring.factories`, which automatically parses `VCAP_APPLICATION` and `VCAP_SERVICES` environment variables into a `vcap` property source.
- **Measured (`r2-47`):** With `VCAP_APPLICATION={"application_name":"demo-app","instance_index":2}` in `Environ`:
  - **Spring Boot 4.2.0:** Inserts the `vcap` property source above `systemProperties`, resolves `vcap.application.application_name="demo-app"`, `vcap.application.instance_index="2"`, and `Bind("vcap.application")={"application_name":"demo-app","instance_index":"2"}`.
  - **Go (`rt/config`):** **Silently succeeds** with no `vcap` source, returns `found=false` for both keys, and errors on `Bind("vcap.application")` because `VCAP_APPLICATION` maps to leaf `vcap.application`.
- Must either be implemented or fail `Load` with `*UnsupportedError` when `VCAP_APPLICATION` or `VCAP_SERVICES` is present in `Environ`.

#### C5. Unhandled `spring.config.on-not-found=ignore` (`r2-45-silent-omission-on-not-found-ignore`)
- Stock Spring Boot 4.2 reads `spring.config.on-not-found` (`fail` | `ignore`) in `ConfigDataEnvironment`.
- **Measured (`r2-45`):** With `--spring.config.on-not-found=ignore --spring.config.location=file:./does-not-exist/`:
  - **Spring Boot 4.2.0:** Succeeds cleanly (suppressing the missing-location error).
  - **Go (`rt/config`):** Ignores `spring.config.on-not-found` and fails with plain error `Config data location 'file:./does-not-exist/' cannot be found` (not `*UnsupportedError`).
- Must either honour `spring.config.on-not-found` or fail with `*UnsupportedError` when `spring.config.on-not-found` is set.

---

### High

#### H1. `Bind()` returns contradictory values for colliding spellings of the same canonical key in one source (`r2-48b-history-last-mapping-order2`, `r2-48a-history-last-mapping-order1`, `r2-50-history-last-mapping-flipped`)
- **Input (`r2-48b`):** `application.properties` has `app.timeoutMs=1000` and `app.timeout_ms=5000` (neither is canonical kebab-case; no cache-history ambiguity).
- **Measured:**
  - **Spring Boot 4.2.0:** `Bind("app") = {"timeoutMs": "1000", "timeout_ms": "1000"}` — both spellings bind to the single winning value. (Similarly in `r2-48a`, `r2-50`, and fresh Run E of the probe, Spring always assigns the same winning value to `retry-count`/`retryCount` and `timeout-ms`/`timeoutMs`.)
  - **Go (`rt/config`):** `Bind("app") = {"timeoutMs": "1000", "timeout_ms": "5000"}` (and in `r2-48a`/`r2-50`: `retry-count: 10, retryCount: 3, timeout-ms: 5000, timeoutMs: 1000`).
- **Cause (sourced):** `Bind` ([rt/config/config.go:418](../../rt/config/config.go#L418)) passes an adapted `*propName` `n` (whose elements still hold raw non-uniform text like `timeoutMs` and `timeout_ms`) to `e.relaxedLookup(n)`. In `s.relaxed(n)` ([rt/config/config.go:149](../../rt/config/config.go#L149)), `s.doc.values[n.canonical()]` looks up the raw non-canonical strings `"app.timeoutMs"` and `"app.timeout_ms"` directly in `s.doc.values` instead of resolving canonically, giving each colliding key its own raw value.

#### H2. `on-profile` placeholder referencing an inactive/conditional document silently succeeds instead of failing (`r2-02-bootstrap-placeholder-on-profile-from-active-doc`)
- **Input (`r2-02`):** `application.yml` doc 1 has `on-profile: a` and `target.prof: b`; doc 2 has `on-profile: ${target.prof}`; `--spring.profiles.active=a,b`.
- **Measured:**
  - **Spring Boot 4.2.0:** Fails startup with `BindException` / `InactiveConfigDataAccessException: Inactive property source '... (document #1)' cannot contain property 'target.prof'`.
  - **Go (`rt/config`):** **Silently succeeds**, leaves `${target.prof}` unresolved, and silently skips doc 2.
- **Cause (sourced):** [rt/config/load.go:695-706](../../rt/config/load.go#L695-L706) excludes `d.hasOnProfile` documents from `scope` instead of checking for inactive-source access when resolving bootstrap placeholders, as Boot's `ConfigDataEnvironmentContributorPlaceholdersResolver` does.

#### H3. `on-profile` placeholder resolving to empty string from an unconditional document breaks `spring.profiles.include` (`r2-10-on-profile-placeholder-resolves-to-empty`)
- **Input (`r2-10`):** `application.yml` doc 0 defines `cond: ''`; doc 1 has `spring.config.activate.on-profile: '${cond}'` and `spring.profiles.include: extra`.
- **Measured:**
  - **Spring Boot 4.2.0:** Resolves `${cond}` to `""` (making doc 1 unconditional), activates `["extra"]`, and loads `application-extra.properties` (`from-extra="yes"`).
  - **Go (`rt/config`):** Fails `Load` with `Inactive property source ... cannot contain property 'spring.profiles.include'`.
- **Cause (sourced):** [rt/config/load.go:678-683](../../rt/config/load.go#L678-L683) sets `d.hasOnProfile = len(d.conds) > 0` after `d.evaluate(initial)` (before doc 0 is in `scope`) and never updates `d.hasOnProfile` after `d.evaluate(scope)` at line 703.

#### H4. YAML anchors leaked across document boundaries (`r2-29-yaml-anchors-across-documents`)
- **Input (`r2-29`):** `base: &b\n  x: 1\n---\nref: *b\n`
- **Measured:**
  - **Spring Boot 4.2.0:** Fails startup with `ComposerException: found undefined alias b` (YAML anchors are per-document).
  - **Go (`rt/config`):** **Silently succeeds** and resolves `ref.x = "1"` in document #1.
- **Cause (sourced):** `gopkg.in/yaml.v3`'s `Decoder` carries anchors across `---` documents in a stream; [rt/config/yaml.go:28-70](../../rt/config/yaml.go#L28-L70) does not enforce per-document anchor scope.

#### H5. `Bind()` emits spurious `""` map keys for non-ASCII / punctuation-only keys, and `Lookup("qk")` wrongly matches `"qk."` (`r2-19-non-ascii-keys-and-profiles`, `r2-20-non-ascii-properties-unicode-escapes`, `r2-25-yaml-quoted-keys-empty-nulls`)
- **Measured:**
  - `r2-19` (`app.日本語: japanese`, `app.中文: chinese` in YAML): Spring's `Bind("app")` omits keys whose original form strips to empty (`map[ber-cool:true caf:latte cafe:plain key.café:bracketed]`); Go emits spurious **`"": "japanese"`**.
  - `r2-20` (`app.\u65e5\u672c=val-\u65e5\u672c` in `.properties`): Spring's `Bind("app")` is `map[caf:val-é]`; Go emits **`"": "val-日本"`**.
  - `r2-25` (`qk: { "~": q-tilde, "": empty-key }` in YAML): Spring's `Bind("qk")` omits `"~"` and `Lookup("qk")` returns **`found=false`**; Go's `Bind("qk")` emits spurious **`"": "q-tilde"`** and `Lookup("qk")` returns **`("empty-key", found=true)`** (colliding with `"qk."`).
- **Cause (sourced):** In [rt/config/name.go:136-142, 311-323](../../rt/config/name.go#L136-L142), `parseElements` silently drops the empty trailing segment of `"qk."` so `adaptName("qk.")` becomes `propName{["qk"]}` (matching `strictName("qk")`), and `original(i)` returns `""` for non-ASCII/punctuation-only elements which `Bind` then inserts under map key `""`.

#### H6. Multi-document YAML with empty `{}` / `[]` / `""` documents mis-numbers sources and fabricates `"document"` keys (`r2-27-yaml-empty-docs-map-vs-seq-vs-quoted`)
- **Input (`r2-27`):** Multi-doc YAML containing `{}`, `[]`, `""`, `~`, `a: 1`, `b: 2`.
- **Measured:**
  - **Spring Boot 4.2.0:** Emits 3 document sources: `(document #0)` with `[]` keys, `(document #1)` with `["a"]`, `(document #2)` with `["b"]`; `Query("document")` is `found=false`.
  - **Go (`rt/config`):** Emits 4 document sources (`#0`..`#3`), fabricating key `"document"=""` in both `#0` and `#1`, shifting `a` to `#2` and `b` to `#3`, and returning `Query("document") = ("", found=true)`.
- **Cause (sourced):** [rt/config/yaml.go:57-69](../../rt/config/yaml.go#L57-L69) drops `{}` and wraps empty `[]` and `""` under key `"document"`, diverging from Boot's `YamlProcessor` empty-document handling.

---

### Medium

#### M1. Semicolon-delimited location groups do not propagate `optional:` across `;` segments (`r2-55-location-semicolon-optional-propagation`, `r2-12-location-semicolon-whitespace`)
- **Measured:**
  - `r2-55` (`--spring.config.location=optional:file:./a/;file:./missing/`): Spring Boot 4.2.0 **succeeds** (`ka="yes"`), because `ConfigDataLocation.split()` parses `optional:` on the whole `;`-delimited entry and propagates `optional:` to every split segment. Go fails `Load` with `Config data location 'file:./missing/' cannot be found`.
  - `r2-12` (`--spring.config.location=optional:file:./a/ ; optional:file:./b/`): For the same reason, Spring treats the second segment `" optional:file:./b/"` as optional and **succeeds** (loading neither file), whereas Go fails `Load`.
- **Cause (sourced):** [rt/config/load.go:651-658](../../rt/config/load.go#L651-L658) splits on `;` before checking `optional:`, instead of parsing `optional:` on the entry and inheriting it on split segments.

#### M2. YAML sexagesimal float starting with `0:` (`0:20.5`) not parsed as float (`r2-32-yaml-sexagesimal-and-special-scalars`)
- **Measured (`r2-32`):** Plain YAML scalar `s5: 0:20.5` is parsed by Spring Boot 4.2.0 (SnakeYAML) as **`"20.5"`** (while `0:30` stays `"0:30"`). Go returns `"0:20.5"` because `yamlFlt` ([rt/config/yaml.go:271](../../rt/config/yaml.go#L271)) requires `[1-9]` instead of `[0-9]` before `:`.

#### M3. Over-refusal of `spring.config.import` when a placeholder resolves to empty (`r2-40-import-via-placeholder-resolving-to-empty`)
- **Measured (`r2-40`):** `application.properties` has `spring.config.import=${IMP:}` with `IMP` unset. Spring Boot 4.2.0 resolves `${IMP:}` to `""`, imports nothing, and succeeds (`base="yes"`). Go fails `Load` with `*UnsupportedError("spring.config.import")` because `importsIn` inspects raw text without resolving placeholders. (Judgement: low-risk over-refusal under default-deny, inconsistent with `config-import-empty-forms`.)

#### M4. Over-refusal of `--random.int=42` when overridden above the `random` source (`r2-51-random-overridden-by-cli-only`)
- **Measured (`r2-51`):** With `--random.int=42` on the command line (and no `${random.*}` placeholders), Spring Boot 4.2.0 deterministically returns **`"42"`** from `commandLineArgs` (which sits above `random` in `Sources()`). Go fails `Lookup("random.int")` with `*UnsupportedError("${random.*}")` because `rawIn` ([rt/config/config.go:245](../../rt/config/config.go#L245)) checks `strings.HasPrefix(key, "random.")` before consulting `commandLineArgs`, `spring.application.json`, and `systemEnvironment`.

---

## 5. Probe of Spring's unmodelled history-dependent "last mapping" cache (Measured + Judgement)

Probed [rt/config/README.md:123-129](../../rt/config/README.md#L123-L129) directly on real Spring Boot 4.2.0 using a realistic `application.yml` where a single file defines two spellings of the same logical keys (as happens when a developer edits an existing file in kebab-case without noticing an older camelCase or un-hyphenated key):

```yaml
app:
  timeout-ms: 5000
  timeoutMs: 1000
  retry-count: 10
  retryCount: 3
  max-pool-size: 5
  max-poolsize: 20
```

**Measured on fresh `SpringApplication` instances (Spring Boot 4.2.0):**
- **Run A:** `get("app.max-pool-size")` → **`5`**, then `get("app.max-poolsize")` → **`5`**.
- **Run B (reversed order):** `get("app.max-poolsize")` → **`20`**, then `get("app.max-pool-size")` → **`20`**!
- **Run C:** `get("app.retrycount")` (misses exact, hits `app.retryCount` via HashSet bucket order → **`3`**), then `get("app.retry-count")` (even though `app.retry-count: 10` is an exact canonical key!) → **`3`** instead of `10`!
- **Run E vs `r2-48a`:** On a fresh `Environment`, `Binder.bind("app", Map)` binds `retry-count=10, retryCount=10` (Run E). After enumerating `source_keys` in alphabetical order (`r2-48a`), the exact same `Binder.bind("app", Map)` flips to **`retry-count=3, retryCount=3`**!
- Similarly in **`r2-16-strict-name-invalid-shapes`**, `Prop("a.b-")` returned `"dot-b"` (poisoned by the preceding read of `a.b`), while `Query("a.b-")` returned `"trail-dash"`.

**Judgement:** A realistic configuration *does* exist where Spring's last-mapping cache changes what a service reads — whenever one file contains two colliding spellings of a property and two code paths query different canonical spellings (e.g. `app.max-pool-size` vs `app.max-poolsize`, or `app.retrycount` vs `app.retry-count`). Because this only arises when a single config file already contains a conflicting duplicate spelling (a misconfiguration in practice) and depends on Spring's internal single-entry cache quirk, **leaving the history-dependent cache unmodelled is an acceptable documented limit** (once **H1**'s deterministic `Bind()` bug is fixed).

---

## 6. What must change before acceptance

1. **Eliminate YAML stack overflows (`r2-54`, `r2-30`):** Track visited `*yaml.Node` ancestors in `mappingPairs` (breaking self-merges cleanly as SnakeYAML does, so `r2-54` succeeds with `a.x="1"`) and in `flattenValue` (returning an error on cyclic anchors like `r2-30` instead of crashing the process).
2. **Handle or loudly refuse stock Spring Boot 4.2 config features (`r2-41`..`r2-45`, `r2-47`, `r2-52`, `r2-53`):**
   - `env:` location scheme (`SystemEnvironmentConfigDataLocationResolver`) — implement or return `*UnsupportedError` (and correct [rt/config/README.md:109-110](../../rt/config/README.md#L109-L110));
   - `FileHint` brackets (`[.<ext>]`, `[encoding=...]`) on config locations — implement or return `*UnsupportedError`;
   - `VCAP_APPLICATION` / `VCAP_SERVICES` in `Environ` — implement or return `*UnsupportedError`;
   - `spring.config.on-not-found` — implement or return `*UnsupportedError`.
3. **Fix `Bind()` on colliding spellings in one source (`r2-48a`, `r2-48b`, `r2-50`):** In `s.relaxed(n)` ([rt/config/config.go:149](../../rt/config/config.go#L149)), only use the exact `s.doc.values[n.canonical()]` fast-path when `n` is actually canonical (no `typeNonUniform` elements), or normalize `n` before passing it from `Bind` so colliding spellings in one source always bind to the same winning value.
4. **Fix `on-profile` bootstrap placeholder bugs (`r2-02`, `r2-10`):**
   - Detect when a bootstrap `on-profile` placeholder references a key that exists only in an inactive/conditional document and return an error (`r2-02`);
   - Recompute `d.hasOnProfile = len(d.conds) > 0` after `d.evaluate(scope)` so a document whose `on-profile` placeholder resolves to empty is treated as unconditional (`r2-10`).
5. **Reject cross-document YAML aliases (`r2-29`):** Ensure aliases in one YAML document cannot resolve to anchors defined in an earlier document of the same file.
6. **Fix non-ASCII / punctuation / trailing-dot name handling (`r2-19`, `r2-20`, `r2-25`):** Do not emit empty-string `""` keys from `Bind` when an element's original form strips to empty, and do not let `"qk."` match `Lookup("qk")`.
7. **Align empty YAML document handling (`r2-27`), semicolon `optional:` propagation (`r2-55`, `r2-12`), and `0:20.5` sexagesimal float (`r2-32`).**
8. *(Recommended)* Resolve placeholders before checking `importsIn` (`r2-40`), check sources above `random` before rejecting `random.*` (`r2-51`), and assert non-unsupported queries/sources in `unsupported_reads` fixtures.
