# Review of `rt/config`

- **Reviewer:** Gemini 4 Neon (independent review; maker is Claude Sonnet 5.5)
- **Date:** 2026-12-10
- **Contract:** [docs/design/runtime-packs.md](../design/runtime-packs.md) (`rt/config` section and general pack rules), [docs/design/principles.md](../design/principles.md), and [rt/config/README.md](../../rt/config/README.md)
- **Artifacts:** 53 new recorded review cases (inputs, real Spring Boot 4.2 `expected.json`, and `command.txt`), the standalone comparison runner, raw results, and reproduction commands under [docs/reviews/rt-config/](rt-config/)

## Verdict: **REJECT**

**Judgement:** `rt/config` has a strong core architecture and genuinely recorded fixtures, and it gets many subtle Spring Boot rules right (property-source precedence, relaxed lookup, profile expression syntax, YAML merge keys, JSON flattening, placeholder escapes). However, adversarial testing against real Spring Boot 4.2 uncovered **a runtime panic on valid YAML**, **silent omissions of documented-unsupported features** (notably YAML-list/indexed `spring.config.import` and collection YAML tags `!!set`/`!!omap`/`!custom`), and **multiple high-impact silent behavioral disagreements** (no placeholder resolution in `spring.profiles.*`/`spring.config.*`/`on-profile`, YAML sequence and empty `on-profile` mishandling, missing `!---` `.properties` divider, YAML invalid-octal coercion to float, empty `spring.config.location=` falling back to defaults, and `spring.profiles.default` not rejected in profile-specific files). Per the pack contract ("what a pack does not implement fails loudly ... It never silently behaves differently"), these must be fixed before acceptance.

---

## 1. Maker's checks and pack rules (Measured)

- `GOWORK=off go vet ./rt/config/...` — **passed** (0 warnings).
- `GOWORK=off go test -count=1 ./rt/config/...` — **passed** (all 4 unit tests + all 169 fixture subtests in 0.135s).
- `GOWORK=off go vet ./rt/config/testdata/recorder` — **passed**.
- **Dependencies & imports (measured):** `rt/config` imports only the Go standard library and `gopkg.in/yaml.v3` (already in `go.mod`). No imports of `internal/` or `oracle/`. No functional options; `Load` takes `*Args`.

---

## 2. Fixture authenticity verification (Measured)

Read [rt/config/testdata/recorder/Recorder.java](../../rt/config/testdata/recorder/Recorder.java) and [rt/config/testdata/recorder/main.go](../../rt/config/testdata/recorder/main.go). Both recorders genuinely execute real Spring Boot 4.2 (`Recorder.java` boots a `SpringApplication` against `BOOT-INF/lib/*` from `spring-petclinic-4.0.0-SNAPSHOT.jar` with an exact `cmd.Env`; `recordWitness` boots the full petclinic jar via `jago witness` and verifies `classpath/application*.properties` against the jar).

Re-recorded **20 existing cases** (2 `witness` cases and 18 `direct` cases) into a clean scratch directory after deleting their `expected.json` and `command.txt`, using JDK 21 (`Temurin 21.0.13.1`) and a freshly built `jago` binary:

- `application-info`, `args-syntax`, `config-location-wildcard`, `env-relaxed-names`, `error-profiles-active-in-profile-file`, `json-types-and-precedence`, `lookup-name-shapes`, `matrix-names-profiles-locations`, `multidoc-yaml-on-profile`, `on-profile-expressions`, `petclinic-default`, `petclinic-profile-args-file`, `placeholders-across-sources`, `placeholders-escapes`, `profile-group-nested`, `properties-syntax-edges`, `sub-precedence-and-shadow`, `unsupported-config-import`, `yaml-scalars-special`, `yaml-structure-edges`.

**Result (measured):** All **20/20** reproduced `expected.json` and `command.txt` **byte for byte** (0 diffs). The committed fixtures are genuinely recorded from real Spring Boot 4.2.

---

## 3. Adversarial testing: 53 new recorded cases (+ 1 scratch-only check)

Recorded 53 new cases from real Spring Boot 4.2 using `rt/config/testdata/recorder` ([docs/reviews/rt-config/fixtures/](rt-config/fixtures/)) and replayed them against `rt/config` using [docs/reviews/rt-config/runner.go](rt-config/runner.go) (full output in [docs/reviews/rt-config/results.txt](rt-config/results.txt)):

- **26 cases passed** full parity with Spring Boot 4.2:
  `rev-11-classpath-wildcard`, `rev-12-wildcard-non-trailing`, `rev-13-encrypted-cipher-value`, `rev-17-placeholder-in-json`, `rev-23-precedence-multi-source`, `rev-24-list-replace-vs-map-merge`, `rev-25-case-separator-across-sources`, `rev-26-empty-vs-missing`, `rev-27-get-vs-sub`, `rev-28-profile-group-cycles`, `rev-31-on-profile-complex-exprs`, `rev-32b-group-in-profile-file`, `rev-32c-active-in-active-on-profile-doc`, `rev-32d-group-in-inactive-on-profile-doc`, `rev-33-placeholders-cross-and-colons`, `rev-34-placeholders-backslashes`, `rev-35-env-digits-underscores-case`, `rev-36-json-nested-arrays-nulls`, `rev-37-args-empty-repeated-terminator`, `rev-38a-location-dir-no-slash-optional`, `rev-38b-location-dir-no-slash-bare`, `rev-39-long-and-deep-keys`, `rev-42-active-in-on-profile-doc-unshadowed`, `rev-43-default-in-on-profile-doc`, `rev-45-profile-group-mixed-case-override`, `rev-48-placeholder-in-application-json-arg`.
- **3 cases correctly refused** with `*UnsupportedError`:
  `rev-07-yaml-timestamp-tag` (at `Load`), `rev-09-random-in-env` (at `Lookup`/`Bind`), `rev-10-random-dynamic-placeholder` (at `Lookup`).
- **1 case refused with the wrong error type**:
  `rev-08-yaml-collection-key`.
- **23 cases failed** (1 runtime panic, 8 silent omissions of unsupported features, 14 behavioral disagreements).
- **1 additional scratch-only case (`rev-50-sub-empty-prefix`)** failed (excluded from the committed fixture directory only because Spring's `Bind("")` dumps machine-specific JVM `systemProperties` paths).

---

## 4. Findings, ordered by severity

All observations below are **measured** against real Spring Boot 4.2 unless tagged as **judgement**.

### Critical

#### C1. Runtime panic on valid YAML underscore scalars (`rev-19-yaml-underscore-scalars`)
- **Input:** `classpath/application.yml` with plain scalars `single: _`, `triple: ___`, `hexU: 0x_`, `binU: 0b_`, `octU: 0_`, `dashU: -_`, `dotU: 1._`.
- **Spring Boot 4.2:** Loads cleanly and resolves `single="_"`, `triple="___"`, `hexU="0x_"`, `binU="0b_"`, `octU="0_"`, `dashU="-_"`, `dotU="1.0"`.
- **Go (`rt/config`):** **Panics** inside `Load` with `runtime error: index out of range [0] with length 0` at [rt/config/yaml.go:325](../../rt/config/yaml.go#L325) (`yamlFloat`).
- **Cause:** `yamlFlt` ([rt/config/yaml.go:219](../../rt/config/yaml.go#L219)) matches `[0-9_]+` with both decimal and exponent parts optional, so `_`, `___`, and `-_` match as floats; `yamlFloat` strips `_` leaving `""` and indexes `v[0]`. In addition, `yamlInt` ([rt/config/yaml.go:218](../../rt/config/yaml.go#L218)) matches `0x_`, `0b_`, and `0_` (requiring at least one digit, not just `_`, is missing).

#### C2. Silent omission of `spring.config.import` in list/indexed form (`rev-01-import-yaml-list`, `rev-02-import-indexed-env`, `rev-03-import-json-array`, `rev-04-import-indexed-arg`, `rev-49-import-yaml-list-profile-file`)
- **Inputs:** `spring.config.import` configured to import `optional:file:./extra.properties` via:
  - YAML sequence in `work/application.yml` (`rev-01-import-yaml-list`)
  - YAML sequence in profile-specific `work/application-dev.yml` (`rev-49-import-yaml-list-profile-file`)
  - Environment variable `SPRING_CONFIG_IMPORT_0=...` (`rev-02-import-indexed-env`)
  - JSON array in `SPRING_APPLICATION_JSON` (`rev-03-import-json-array`)
  - Command-line argument `--spring.config.import[0]=...` (`rev-04-import-indexed-arg`)
- **Spring Boot 4.2:** Imports `extra.properties` in all five cases and returns `imported="from-extra"` (etc.).
- **Go (`rt/config`):** **Silently succeeds with no error** and returns `imported` as `found=false`. Neither honours the import nor returns `*UnsupportedError`.
- **Cause:** `checkInitialImport` ([rt/config/load.go:157-165](../../rt/config/load.go#L157-L165)) and the config-file check ([rt/config/load.go:622-624](../../rt/config/load.go#L622-L624)) call `s.relaxed(mustName(propConfigImport))`, which matches only the scalar key `spring.config.import` and never indexed keys (`spring.config.import[0]`). **Judgement:** In real Spring Boot YAML files, sequence syntax (`spring.config.import:\n  - ...`) is the idiomatic way to declare imports, making this a severe default-deny failure.

#### C3. Silent omission of unsupported YAML tags on collection nodes (`rev-05-yaml-set-tag`, `rev-06-yaml-omap-tag`, `rev-40-yaml-custom-tag-mapping`)
- **Inputs:**
  - `rev-05-yaml-set-tag`: `myset: !!set` (`? a`, `? b`)
  - `rev-06-yaml-omap-tag`: `myomap: !!omap` (`- a: 1`, `- b: 2`)
  - `rev-40-yaml-custom-tag-mapping`: `foo: !custom { a: 1 }`
- **Spring Boot 4.2:**
  - `rev-05`: loads `myset[0]="a"`, `myset[1]="b"`, `Bind("myset") = {"0":"a", "1":"b"}`.
  - `rev-06`: loads `myomap.a="1"`, `myomap.b="2"`, `Bind("myomap") = {"a":"1", "b":"2"}`.
  - `rev-40`: fails startup with `ConstructorException: could not determine a constructor for the tag !custom`.
- **Go (`rt/config`):** **Silently succeeds with no error** in all three cases, producing completely wrong data (`myset.a=""`, `myset.b=""` for `!!set`; `myomap[0].a="1"`, `myomap[1].b="2"` for `!!omap`; accepting `!custom` as a plain map).
- **Cause:** `flattenValue` ([rt/config/yaml.go:177-214](../../rt/config/yaml.go#L177-L214)) only checks tags on `ScalarNode` (via `scalarString`); it never inspects `v.Style&yaml.TaggedStyle` or `v.Tag` on `MappingNode` or `SequenceNode`. Directly contradicts [rt/config/README.md:110](../../rt/config/README.md#L110), which promises `*UnsupportedError` for `!!set`, `!!omap`, and custom tags. (Notably, the existing fixture `yaml-unsupported-tags` only contained `!!binary`, which was later implemented, leaving zero fixtures testing actual unsupported YAML tags.)

### High

#### H1. Placeholders are not resolved in bootstrap/config-loading properties (`rev-14-placeholder-in-active-profiles`, `rev-15-placeholder-in-location-and-name`, `rev-16-placeholder-in-group-and-on-profile`, `rev-44-placeholder-in-include-and-default`)
- **Inputs & measured disagreements:**
  - `rev-14-placeholder-in-active-profiles`: `application.properties` has `spring.profiles.active=${TARGET_ENV:dev}` with `TARGET_ENV=prod` in env. Spring activates `["prod"]`, loads `application-prod.properties`, and returns `from="prod"`. Go activates literal `["${TARGET_ENV:dev}"]` and returns `from="base"`.
  - `rev-15-placeholder-in-location-and-name`: `--spring.config.location=optional:file:./${CFG_DIR}/` and `--spring.config.name=${CFG_NAME}` with `CFG_DIR=custom`, `CFG_NAME=mycfg`. Spring loads `custom/mycfg.properties` (`loaded="yes"`). Go loads nothing (`loaded` not found).
  - `rev-16-placeholder-in-group-and-on-profile`: `spring.profiles.group.prod: ${SUB_PROF}` and `spring.config.activate.on-profile: ${SUB_PROF}` with `SUB_PROF=db`, `--spring.profiles.active=prod`. Spring activates `["prod", "db"]` and loads `application-db.properties` (`from-file="db-loaded"`). Go activates literal `["prod", "${SUB_PROF}"]` and never loads `application-db.properties`.
  - `rev-44-placeholder-in-include-and-default`: `spring.profiles.include=${INC_P}` and `spring.profiles.default=${DEF_P}` with `INC_P=extra`, `DEF_P=mydef`. Spring resolves `ActiveProfiles=["extra"]`, `DefaultProfiles=["mydef"]`, and loads `application-extra.properties` (`from-extra="yes"`). Go leaves literal `["${INC_P}"]` and `["${DEF_P}"]` and misses `from-extra`.
- **Cause:** `bindList` ([rt/config/load.go:215-234](../../rt/config/load.go#L215-L234)) and `parseResource` ([rt/config/load.go:457](../../rt/config/load.go#L457)) read raw values via `s.relaxed(...)` without running `placeholderResolver`. **Judgement:** `spring.profiles.active=${ENV_VAR:dev}` is one of the most common idioms in real Spring Boot deployments.

#### H2. `spring.config.activate.on-profile` YAML sequence and empty string mishandled (`rev-30-on-profile-yaml-list-and-empty`)
- **Input:** Multi-doc `application.yml` with `--spring.profiles.active=other`: doc #1 has `spring.config.activate.on-profile: [dev, prod]` (`fromList: should-not-match`); doc #2 has `spring.config.activate.on-profile: ''` (`fromEmpty: empty-doc`).
- **Spring Boot 4.2:** Keeps doc #1 **inactive** (`fromList` not found) and activates doc #2 (`fromEmpty="empty-doc"`).
- **Go (`rt/config`):** Does the **exact opposite** — activates doc #1 (`fromList="should-not-match"`) and drops doc #2 (`fromEmpty` not found).
- **Cause:** Two bugs in [rt/config/load.go](../../rt/config/load.go): (1) line 457 only reads scalar `cd.src.relaxed(mustName(propOnProfile))`, ignoring indexed `on-profile[0]`/`on-profile[1]`, so `hasOnProfile` stays `false`; (2) lines 499-512 treat an empty `onProfile` string as having zero matching clauses (`return false`) instead of matching unconditionally (Boot ignores an empty `on-profile`).

#### H3. `.properties` multi-document divider `!---` not recognized (`rev-21-properties-bang-divider`, `rev-41-properties-bang-divider-inactive`)
- **Input:** `application.properties` with base properties `a=base`, `b=keep`, followed by `!---`, `spring.config.activate.on-profile=dev`, `a=wrong-dev`, `c=wrong-only-dev`.
- **Spring Boot 4.2:**
  - When `dev` is **inactive** (`rev-41`): loads doc #0 (`a="base"`, `b="keep"`), skips doc #1 (`c` not found).
  - When `dev` is **active** (`rev-21`): loads `(document #0)` and `(document #1)` as separate sources.
- **Go (`rt/config`):**
  - When `dev` is **inactive** (`rev-41`): treats `!---` as a comment, merges both documents into one document carrying `on-profile=dev`, and **drops the entire file** (`a` and `b` both become `found=false`!).
  - When `dev` is **active** (`rev-21`): emits one unnumbered property source instead of `(document #0)` and `(document #1)`.
- **Cause:** `isDocumentDivider` ([rt/config/props.go:109-113](../../rt/config/props.go#L109-L113)) only checks `#---`, omitting `!---` (Boot's `OriginTrackedPropertiesLoader` treats both `#---` and `!---` in column 0 as document dividers).

#### H4. Invalid YAML octal scalars silently coerced to floats (`rev-18-yaml-scalars-tricky`, `rev-47-yaml-more-invalid-octals`)
- **Inputs:** Plain YAML scalars `08`, `09` (`rev-18`) and `-08`, `+09`, `008`, `018` (`rev-47`).
- **Spring Boot 4.2:** Treats all six as strings: `"08"`, `"09"`, `"-08"`, `"+09"`, `"008"`, `"018"`.
- **Go (`rt/config`):** Silently converts all six to Java-formatted floats: `"8.0"`, `"9.0"`, `"-8.0"`, `"9.0"`, `"8.0"`, `"18.0"`.
- **Cause:** `yamlFlt` ([rt/config/yaml.go:219](../../rt/config/yaml.go#L219)) makes both the decimal point and exponent optional (`[0-9_]+(?:\.[0-9_]*)?(?:[eE][-+]?[0-9]+)?`), so leading-zero integers containing `8` or `9` that fail `yamlInt` fall through and match `yamlFlt`.

#### H5. Explicitly empty `spring.config.location=` falls back to default locations (`rev-46-empty-config-location`)
- **Input:** `--spring.config.location=` with `classpath/application.properties` containing `k=from-cp`.
- **Spring Boot 4.2:** Honours the empty override and loads **no** config files (`k` not found).
- **Go (`rt/config`):** Falls back to `defaultLocations` and loads `classpath/application.properties` (`k="from-cp"`).
- **Cause:** [rt/config/load.go:527](../../rt/config/load.go#L527) checks `if v, ok := bindList(initial, mustName(propConfigLocation)); ok && len(v) > 0`, treating an empty slice as unset.

#### H6. `spring.profiles.default` in a profile-specific file is not rejected (`rev-32a-default-in-profile-file`)
- **Input:** `--spring.profiles.active=dev` with `application-dev.properties` containing `spring.profiles.default=other`.
- **Spring Boot 4.2:** Fails startup with `InvalidConfigDataPropertyException: Property 'spring.profiles.default' imported from location 'class path resource [application-dev.properties]' is invalid in a profile specific resource`.
- **Go (`rt/config`):** Silently succeeds.
- **Cause:** `checkLegacy` ([rt/config/load.go:475](../../rt/config/load.go#L475)) checks `propActiveProfiles` and `propIncludeProfiles`, omitting `propDefaultProfiles`.

### Medium

#### M1. `spring.profiles.group` with bracketed/dotted profile names dropped (`rev-29-profile-group-special-names`)
- **Input:** `--spring.profiles.active=my-prod,MyMixed,dot.name` with `spring.profiles.group[dot.name]=dotsub`.
- **Spring Boot 4.2:** `ActiveProfiles = ["my-prod", "envsub", "MyMixed", "mixedsub", "dot.name", "dotsub"]`.
- **Go (`rt/config`):** `ActiveProfiles = ["my-prod", "envsub", "MyMixed", "mixedsub", "dot.name"]` (`dotsub` silently dropped).
- **Cause:** `profileGroups` ([rt/config/load.go:706](../../rt/config/load.go#L706)) unconditionally builds `element{text: k, typ: typeUniform}`, which does not match indexed elements containing punctuation like `[dot.name]` (it should preserve the element or classify it with `typeIndexed` when non-uniform).

#### M2. Surrogate pairs in `.properties` keys are not joined (`rev-22-properties-unicode-and-lists`)
- **Input:** `key.\uD83D\uDE00=emoji-key` in `classpath/application.properties`.
- **Spring Boot 4.2:** Produces key `"key.😀"` with value `"emoji-key"`.
- **Go (`rt/config`):** Produces key `"key.\ufffd\ufffd"` (two replacement characters); `Lookup("key.😀")` returns `found=false`.
- **Cause:** `splitKeyValue` ([rt/config/props.go:131-138](../../rt/config/props.go#L131-L138)) calls `joinSurrogates` when parsing values (line 166) but omits it when parsing keys (line 136).

#### M3. Collection used as YAML mapping key does not return `*UnsupportedError` (`rev-08-yaml-collection-key`)
- **Input:** `? [a, b]\n: val` in `classpath/application.yml`.
- **Spring Boot 4.2:** Loads cleanly with key `"[[a, b]]"` = `"val"`.
- **Go (`rt/config`):** Fails at `Load` (matching the refusal intent in README line 111), but returns a wrapped plain error (`fmt.Errorf("config: unsupported YAML feature: a collection used as a mapping key")`) at [rt/config/yaml.go:138](../../rt/config/yaml.go#L138) instead of `*UnsupportedError` as promised by [rt/config/README.md:102](../../rt/config/README.md#L102).

#### M4. `Bind("")` / `Sub("")` rejects the empty prefix (measured in scratch case `rev-50-sub-empty-prefix`)
- **Input:** `Bind("")` on an environment with `app.k=v`.
- **Spring Boot 4.2:** `Binder.get(env).bind("", Bindable.mapOf(String.class, String.class))` succeeds and binds all root properties (note: on the JVM this includes unmodelled `systemProperties`).
- **Go (`rt/config`):** Returns error `config: Configuration property name '' is not valid` because `strictName("")` returns `false`.

### Low / Notes

#### L1. Mixed numeric/boolean and quoted-string keys in the same YAML mapping (`rev-20-yaml-mixed-type-keys`)
- **Input:** `m: { 1: num, '1': str, true: boolval, 'true': strval }`.
- **Measured:** In Spring Boot 4.2, `env.getProperty("m.1")` returns `"str"` before `m[1]` is queried (during `properties` enumeration) and `"num"` after `m[1]` is queried (during `queries` — verified deterministic across re-runs due to `SpringIterableConfigurationPropertySource` mapping cache interaction). Go consistently returns `"str"` for `Lookup("m.1")` and matches Spring's `Bind("m") = {"1":"num", "true":"boolval"}`. **Judgement:** Minor quirk of Spring's own cache when a single YAML map has colliding numeric and string keys; worth documenting or aligning if desired, not a blocker.

#### L2. Refusal audit summary (all features listed in contract & README)
| Feature | Contract / README requirement | Measured behavior in `rt/config` |
|---|---|---|
| `spring.config.import` (scalar) | `*UnsupportedError` | **Pass** (existing `unsupported-config-import*`) |
| `spring.config.import` (YAML list / JSON array / indexed env or arg) | `*UnsupportedError` | **FAIL — silently ignored** (`rev-01`..`04`, `rev-49`, see C2) |
| `configtree:` locations | `*UnsupportedError` | **Pass** (existing `unsupported-config-tree*`) |
| Other `ConfigDataLocationResolver`s | `*UnsupportedError` (README line 106) | **Gap (judgement):** `parseLocation` only checks `configtree:`, `classpath*:`, `classpath:`, `file:`; an unknown scheme prefixed with `optional:` (e.g. `optional:vault:...`) is treated as a relative file with unknown extension and silently skipped |
| `${random.*}` in files/args/defaults & direct `Lookup("random.*")` | `*UnsupportedError` | **Pass** (existing `unsupported-random*`, `api_test.go`) |
| `${random.*}` in env var / dynamic placeholder | `*UnsupportedError` at `Load` or read | **Pass at read** (`rev-09`, `rev-10`); `Load` does not scan `systemEnvironment` so an unread `${random.*}` in env succeeds `Load` and fails on `Lookup`/`Bind` |
| XML properties files (`application.xml`) | `*UnsupportedError` | **Pass** (existing `unsupported-xml*`) |
| `spring.config.activate.on-cloud-platform` | `*UnsupportedError` | **Pass** (existing `unsupported-cloud-platform*`) |
| YAML `!!timestamp` (explicit tag) | `*UnsupportedError` | **Pass** (`rev-07-yaml-timestamp-tag`) |
| YAML `!!set`, `!!omap`, custom tags on collections | `*UnsupportedError` | **FAIL — silently accepted with wrong output** (`rev-05`, `rev-06`, `rev-40`, see C3) |
| YAML collection used as mapping key | `*UnsupportedError` | **Partial fail — plain error, not `*UnsupportedError`** (`rev-08`, see M3) |
| Wildcards other than trailing `*/`; `classpath*:` | `*UnsupportedError` | **Pass** (`rev-11`, `rev-12`; Spring Boot 4.2 itself also rejects both) |
| Encrypted `{cipher}...` values | Mentioned in `runtime-packs.md:63`; omitted from `README.md` | **Note:** Plain Spring Boot 4.2 without Spring Cloud Config passes `{cipher}AQA123456` through verbatim (`rev-13-encrypted-cipher-value`), and `rt/config` matches plain Boot. Clarify in `README.md` or refuse `{cipher}` if Spring Cloud encryption is in scope. |

---

## 5. What must change before acceptance

1. **Fix YAML scalar regexes and `yamlFloat`/`yamlInt`** ([rt/config/yaml.go:218-219, 291-358](../../rt/config/yaml.go#L218-L219)): require at least one digit in integers/hex/bin/octal and require a `.` or exponent (and at least one digit) in floats so `_`/`___`/`0x_`/`0b_`/`0_` never panic or misparse (`rev-19`) and invalid octals like `08`/`09`/`-08`/`+09`/`008`/`018` remain strings (`rev-18`, `rev-47`).
2. **Detect `spring.config.import` in list/indexed form across all sources** ([rt/config/load.go:157-165, 622-624](../../rt/config/load.go#L157-L165)): use `bindList` or prefix matching against `spring.config.import` so YAML sequences, JSON arrays, `SPRING_CONFIG_IMPORT_0`, and `--spring.config.import[0]` all fail with `*UnsupportedError` (`rev-01`..`04`, `rev-49`).
3. **Reject unsupported YAML tags on `MappingNode` and `SequenceNode`, and return `*UnsupportedError` for collection mapping keys** ([rt/config/yaml.go:138, 177-214](../../rt/config/yaml.go#L138)): reject `!!set`, `!!omap`, and any non-core/custom tag on mappings and sequences (`rev-05`, `rev-06`, `rev-40`), and use `unsupported(...)` in `keyName` (`rev-08`).
4. **Resolve placeholders when binding bootstrap/config-loading properties** ([rt/config/load.go](../../rt/config/load.go)): resolve placeholders for `spring.config.location`, `spring.config.additional-location`, `spring.config.name`, `spring.profiles.active`, `spring.profiles.include`, `spring.profiles.default`, `spring.profiles.group.*`, and `spring.config.activate.on-profile` (`rev-14`, `rev-15`, `rev-16`, `rev-44`).
5. **Handle `spring.config.activate.on-profile` YAML lists and empty strings** ([rt/config/load.go:457-459, 495-513](../../rt/config/load.go#L457-L459)): bind `on-profile` with `bindList` so YAML sequences work, and treat an empty/blank `on-profile` as matching (`rev-30`).
6. **Support `!---` as a `.properties` document divider** ([rt/config/props.go:109-113](../../rt/config/props.go#L109-L113)) and **join UTF-16 surrogate pairs in `.properties` keys** ([rt/config/props.go:131-138](../../rt/config/props.go#L131-L138)) (`rev-21`, `rev-41`, `rev-22`).
7. **Honour explicitly empty `spring.config.location=`** ([rt/config/load.go:527](../../rt/config/load.go#L527)): check `ok` rather than `ok && len(v) > 0` (`rev-46`).
8. **Reject `spring.profiles.default` in profile-specific files** ([rt/config/load.go:475](../../rt/config/load.go#L475)) (`rev-32a`).
9. **Fix `profileGroups` element typing for bracketed/dotted profile names** ([rt/config/load.go:706](../../rt/config/load.go#L706)) (`rev-29`).
10. **Decide and document** `Bind("")` (`rev-50`), `{cipher}` values vs `runtime-packs.md`, and unknown `optional:<scheme>:` location resolvers; add real recorded fixtures in `rt/config/testdata/fixtures/` for every fix and every documented refusal (especially unsupported YAML tags).
