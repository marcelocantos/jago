# rt/config review, round 3

**Verdict: ACCEPT WITH NAMED LIMITS.**

The limits are:

1. **Mixed scalar-type YAML keys** (`rev-20-yaml-mixed-type-keys`). A map that contains both `1` and `'1'`, and both `true` and `'true'`, makes Spring's second `getProperty("m.1")` return `num` and `getProperty("m.true")` return `boolval`. Go's `Lookup` stays on the string-key values `str` and `strval`. The first read of each dotted name matches Spring, and `Bind("m")` matches on both sides (`1=num`, `true=boolval`). Round 2 accepted this as a limit. The rewrite dropped the queries from the package fixture and does not name the case in the README limits section. The behavior is acceptable for a converted service: a file with both key types is not a realistic configuration, and the binder path agrees. This review names it so the acceptance is not a silent pass. The README should name it too; that is a documentation gap, and it is not a reason to reject the behavior again.

2. **Last-mapping memory at startup**, as the README states. The one-entry cache is modelled (`r2-48a-history-last-mapping-order1`, `r2-48b-history-last-mapping-order2`, `r2-50` pass, including `Bind`). `r2-16-strict-name-invalid-shapes` still fails one query under the review runner, which sorts names before reading them (`a.b` before `a.b-`), so Go returns `dot-b` where that recording has `trail-dash`. The package test reads in the recorder's order and passes. A realistic file with two colliding spellings can still change a later read. Same judgement as round 2: acceptable once `Bind` agrees.

3. **`AnsiOutputApplicationListener` and `FileEncodingApplicationListener`.** `r3-46-ansi-enabled-bogus`: `spring.output.ansi.enabled=not-a-mode` stops Spring with `BindException` / `No enum constant ...Enabled.not-a-mode`, and `Load` succeeds. `r3-50-mandatory-file-encoding`: `spring.mandatory-file-encoding=UTF-16` stops Spring with `IllegalStateException` (the JVM charset is not UTF-16), and `Load` succeeds. The README lists both listeners as outside the inventory and says a bad value stops Boot. A legal value such as `never` does not stop Boot; this suite did not record one. `r3-51-banner-location-missing` passes, so a missing banner file stops neither side. These listeners are not config-data resolvers or post-processors, and the contract's must-match list does not include them. Acceptable, and already named by the README. A typo in the ansi value is the realistic hit, and it is rare.

4. **DevTools home files, when that jar is on the classpath.** Measured with `spring-boot-devtools-4.2.0.jar` plus `~/.config/spring-boot/spring-boot-devtools.properties` containing `from.home=devtools-home`, and `./application.properties` containing `from.file=workdir`. Spring's sources include `devtools-local: [.../spring-boot-devtools.properties]`; `getProperty("from.home")` is `devtools-home` and `from.file` is `workdir`. Go's `Load` returns `from.file=workdir`, does not find `from.home`, and returns no error. The petclinic fat jar does not contain devtools (Boot leaves it out of the repackaged artifact). The inventory says it was taken from that jar's `BOOT-INF/lib`. A converted production binary matches that classpath. An IDE run with devtools does not. Named here; the README does not mention it. `DevToolsPropertyDefaultsPostProcessor` is registered and did not add `spring.thymeleaf.cache` in this launch (restart disabled). That default set was not measured.

5. **Other modules that are not on a starting Boot 4.2 classpath, or that are not environment post-processors.** `spring-cloud-bindings-2.0.3.jar` fails SpringApplication construction: `NoClassDefFoundError: org/springframework/boot/env/EnvironmentPostProcessor` while loading `BindingFlattenedEnvironmentPostProcessor`. Boot 4.2's own release notes say the same about the Paketo buildpack. A service that has this jar does not start, so the pack's silence is not a difference against a working Boot 4.2 environment. `spring-boot-docker-compose-4.2.0` registers lifecycle listeners, not an `EnvironmentPostProcessor`. `spring-boot-testcontainers-4.2.0` registers an initializer and a dynamic-property registrar for tests, not an environment post-processor. Neither changes the environment the pack is responsible for. Judgement: acceptable. The README's inventory sentence (petclinic `BOOT-INF/lib` only) is the limit; it does not spell these jars out.

No case in this round, and none of the re-run round 1 or round 2 cases, crashed, overflowed the stack, or hung.

## What was measured and what is judgement

Measured: `go vet` and `go test`; both historical runners; the 65 new recordings and the isolate runner; a byte-for-byte re-record of 35 fixtures and 55 SnakeYAML compositions; the factories and imports of every jar in the petclinic `BOOT-INF/lib`; the 29 metadata keys under `spring.config.`, `spring.profiles.`, `spring.main.`, and `spring.application.`; the DevTools home-file run; the bindings 2.0.3 failure; the admin-key run; the adversarial probe timings.

Judgement: that the mixed-type-key difference, the startup last-mapping difference, the two listeners, and the devtools home file are acceptable limits for a pack that configures a converted binary the way the packaged Boot 4.2 service is configured; that a red 5-second test budget is not a product failure; that the eight `Bind("")` runner failures are the contracted JVM-properties refusal.

## Round 2 findings

Re-ran `docs/reviews/rt-config-round2` with its isolate runner. 57 passed, 3 failed, 0 crashed.

| Finding | Status | Evidence |
|---|---|---|
| C1 recursive YAML | fixed | `r2-54` passes. `r2-30` fails on both sides with a stack-overflow class of error, and the process stays up. The probe's self-merge returns in 1ms (`keys=2`) and its mutual alias returns `ComposerException: found undefined alias b`. |
| C2 `env:` resolver | fixed | `r2-41`, `r2-42`, `r2-52` pass. `r3-40-env-location-and-file-group` matches on every query; its only runner diff is `Bind("")`. |
| C3 file hints | fixed | `r2-43`, `r2-44`, `r2-53` pass. `r3-41-hint-latin1-profile` passes (latin-1 bytes `caf\xe9` plus a dev profile). |
| C4 `vcap` | fixed | `r2-47` passes. `r3-43-vcap-collides-with-file` passes. |
| C5 `spring.config.on-not-found` | fixed | `r2-45` passes. `r3-42` matches on the queries (the missing directory is ignored and the sibling is kept; the only diff is `Bind("")`). `r3-62` fails on both sides with `Config data location 'file:./missing/' cannot be found`. |
| H1 `Bind` on colliding spellings | fixed | `r2-48a`, `r2-48b`, `r2-50`, `r2-17`, `r3-45-colliding-spellings-two-sources` pass. `r2-16` is the one sorted-read query above, not a `Bind` split. |
| H2 `on-profile` placeholder in an inactive document | fixed | `r2-02` fails on both sides while binding `spring.config.activate.on-profile`. |
| H3 `on-profile` resolving to empty | fixed | `r2-10` passes. |
| H4 anchors across documents | fixed | `r2-29` fails on both sides with `found undefined alias b`. `r3-34` passes. |
| H5 empty bind keys and `qk` versus `qk.` | fixed | `r2-19`, `r2-20`, `r2-25` pass. |
| H6 empty YAML documents | fixed | `r2-27` passes. `r3-55-empty-docs-then-profile` matches on the queries (`a`, `b`, `from-dev`); the only diff is `Bind("")`. |
| M1 `optional:` across `;` | fixed | `r2-55`, `r2-12` pass. |
| M2 sexagesimal `0:20.5` | fixed | `r2-32` passes. |
| M3 empty import over-refusal | fixed | `r2-40` passes. `r2-39` still fails the runner because the file contains `spring.config.import` and Go refuses that feature by name while Spring imported `from-extra`. That is the contract's refusal, not an over-refusal of an empty import. |
| M4 `--random.int=42` over-refusal | fixed | `r2-51` passes. `r2-38` fails the runner because the classpath file has `k=${random.thing}` and Go refuses `${random.*}` by name. Spring recorded `random.int=42` from the argument. The contract requires the refusal. |
| History-cache probe | still the accepted limit | The probe cases `r2-48a` and `r2-48b` pass, so the per-environment cache is modelled and order-sensitive. Reads Boot's own startup makes, and this package does not, remain the README's limit. |

## Round 1, re-run

41 passed, 12 failed, 0 crashed, 53 cases.

Eleven failures are the contracted loud refusals, which this runner prints as failures: `rev-01` through `rev-04` and `rev-49` (`spring.config.import`), `rev-05` through `rev-07` (YAML tags, including `!!timestamp`), `rev-08` (a collection as a mapping key), `rev-09` and `rev-10` (`${random.*}`). Round 2 already classified these as fixed by refusal.

The one value disagreement is `rev-20-yaml-mixed-type-keys`: `Query("m.1")` Go `str`, Spring `num`; `Query("m.true")` Go `strval`, Spring `boolval`. The enumeration properties in the same recording are `m.1=str` and `m[1]=num`, and the runner's `Prop` checks matched. The second read is what diverges. The package fixture's `case.json` now says the queries were removed because of that cache effect, and its `expected.json` has `"queries": {}`. Limit 1.

## Pack checks

`GOWORK=off go vet ./rt/config/...` produced no findings. `GOWORK=off go test -count=1 ./rt/config/...` failed only `TestAdversarialInputs` at `robust_test.go:195` (`long placeholder chain: took longer than 5s`, package 44.484s). `internal/snakeyaml` passed (16.018s).

The same 50,000-placeholder chain, probed outside that budget: load 192ms (`keys=50001`), `Lookup("p0")` 234ms returning `placeholders nested too deeply`, `Bind("")` 226ms returning the JVM-properties `UnsupportedError`, and the test's full walk of the first 200 names 14.792s with `result=ok`. The contract states the depth error. It does not state a 5-second budget. The published check is red; the input does not hang and does not panic. The later adversarial inputs the test skips after `Fatalf` all return when run alone: deep JSON errors at depth 1000, 60-deep YAML errors at max depth 50, a mutual alias errors, a self-merge returns. Judgement: not a defect of the pack.

## New cases

65 cases, recorded from Spring Boot 4.2 by `rt/config/testdata/recorder`, then run through the isolate runner. 55 passed, 10 failed, 0 crashed. Inputs, `expected.json`, and `command.txt` are under `docs/reviews/rt-config-round3/fixtures/`. The runner log is `results.txt`.

The shared multi-document layout used by `r3-01` through `r3-08`, and by `r3-09`, `r3-10`, and `r3-12`, does not load a service. `spring.profiles.include` sits in an inactive `on-profile` document, and both sides raise `InactiveConfigDataAccessException` on that property. Those passes show the two sides reject the same illegal layout. They do not show a running multi-profile application. Profile-specific files that do load, and that the runner passed, are `r3-11-group-includes-negated-profile`, `r3-13-on-profile-placeholder-of-group-member`, `r3-21-list-partial-profile-yaml` (the dev file replaces `tags[1]`), `r3-41-hint-latin1-profile`, `r3-43-vcap-collides-with-file`, `r3-52-json-partial-list-versus-file`, `r3-57-env-json-file-same-nested`, `r3-58-unicode-profile-and-key`, and `r3-61-cli-beats-json-beats-env`.

Eight runner failures are only `Bind("")`. Go returns `UnsupportedError` feature `JVM system properties` (the property `CONSOLE_LOG_CHARSET`). Spring's `Binder` returns the JVM system-property map plus the case's own keys. Every query on these cases matched, which is why the runner reports one diff. The contract refuses JVM system properties, and the README refuses them at the read. These are not disagreements about the case's own configuration:

- `r3-24-yaml-every-chomping`
- `r3-25-yaml-doc-markers-inside-scalars`
- `r3-32-yaml-huge-scalar`
- `r3-37-properties-continuations-unicode`
- `r3-39-placeholder-chain-400`
- `r3-40-env-location-and-file-group`
- `r3-42-on-not-found-ignore-keeps-sibling`
- `r3-55-empty-docs-then-profile`

Two runner failures are limit 3:

- `r3-46-ansi-enabled-bogus`. Spring: `BindException` on `spring.output.ansi.enabled`, root `No enum constant org.springframework.boot.ansi.AnsiOutput.Enabled.not-a-mode`. Go: `Load` succeeds with the usual sources.
- `r3-50-mandatory-file-encoding`. Spring: `IllegalStateException: The Java Virtual Machine has not been configured to use the desired default character encoding (UTF-16)`. Go: `Load` succeeds.

The cases that passed, and that were meant to stress interactions, include the placeholder chains `r3-14` through `r3-18`, map and list binding `r3-19` through `r3-23` and `r3-52` and `r3-57`, YAML edges `r3-26` through `r3-31`, `r3-33` through `r3-36`, `r3-59`, `r3-64`, a 3,000-line properties file `r3-38`, profile groups `r3-53` and `r3-54`, a wildcard location `r3-60`, and the stale metadata keys `r3-47-show-banner-bogus`, `r3-48-web-environment-bogus`, `r3-49-beaninfo-ignore-bogus` (Boot 4.2 ignores those values too; both sides start). `r3-44-random-in-inactive-document-only` passes: a `${random.*}` that no active document uses does not refuse. `r3-63-optional-import-empty-with-profile-doc` passes: an import placeholder that resolves to empty is accepted, which is the M3 fix held on a profile document.

No new silent value disagreement turned up in the 65.

## Inventory

Derived from `META-INF/spring.factories` and `META-INF/spring/*.imports` of every jar in the petclinic `BOOT-INF/lib` (94 jars), and from `spring-configuration-metadata.json` plus `additional-spring-configuration-metadata.json` in the `spring-boot-*.jar` files.

Only `spring-boot-4.2.0.jar` registers `PropertySourceLoader` (`PropertiesPropertySourceLoader`, `YamlPropertySourceLoader`), `ConfigDataLocationResolver` (`ConfigTree`, `Standard`, `SystemEnvironment`), `ConfigDataLoader` (the same three), and `EnvironmentPostProcessor` (`CloudFoundryVcapEnvironmentPostProcessor`, `ConfigDataEnvironmentPostProcessor`, `RandomValuePropertySourceEnvironmentPostProcessor`, `SpringApplicationJsonEnvironmentPostProcessor`, `SystemEnvironmentPropertySourceEnvironmentPostProcessor`). Each of those names is a row in the README table, implemented or refused, with fixtures. No other petclinic jar registers an environment post-processor, a config-data location resolver, or a property-source loader.

The same jar's listeners include `FileEncodingApplicationListener`, `LoggingApplicationListener`, `AnsiOutputApplicationListener`, and `EnvironmentPostProcessorApplicationListener`. The first three are the README's "outside the inventory" list. `r3-46` and `r3-50` are the measurement of the first and the third. `LoggingApplicationListener` was not given its own case this round; the README assigns `logging.*` to another pack. Judgement: same kind of limit as the ansi listener, not re-measured here.

Initializers in that jar: `ConfigurationWarningsApplicationContextInitializer` (no `spring.*` string in the class file), `ContextIdApplicationContextInitializer` (reads `spring.application.name`, adds no property), `ProtocolResolverApplicationContextInitializer`. They are not environment post-processors. Autoconfigure registers `BackgroundPreinitializingApplicationListener` only.

Metadata keys in scope, 29 of them. The table covers the `spring.config.*` keys the machinery reads, including `spring.config.import` (refused) and `spring.config.on-not-found` (implemented; the key is read by `ConfigDataEnvironmentPostProcessor` and is not in the metadata file). It covers `spring.profiles.active`, `default`, `include`, `group`, and `validate`. It covers `spring.main.cloud-platform`, `environment-prefix` (an error, as Boot's; not a metadata key), `banner-mode`, `web-application-type`, `sources` (refused), and the six booleans `allow-bean-definition-overriding`, `allow-circular-references`, `keep-alive`, `lazy-initialization`, `log-startup-info`, `register-shutdown-hook`.

`spring.main.show-banner` and `spring.main.web-environment` are in the metadata file. `r3-47` and `r3-48` pass with the values `potato` and `maybe`: Boot 4.2 does not reject them, and Go does not either. `spring.beaninfo.ignore=potato` (`r3-49`) likewise passes; that key is outside the four prefixes and Boot ignores it.

`spring.application.name`, `group`, `index`, and `admin.enabled` are metadata keys. A stock Boot 4.2 run with `admin.enabled=true`, `name=pet`, `group=g`, `index=3` adds no property source. The four values are ordinary properties (`admin.jmx-name` is absent). Go would return the same file properties. The JMX admin server is actuator autoconfiguration, after the environment exists. Judgement: not an omission in this pack.

`spring.application.version` is the `applicationInfo` row.

## Are the fixtures genuine

Yes, for the samples this round re-recorded.

35 fixtures added since round 2, chosen across locations, hints, `env:`, config trees, properties, YAML, random, JSON, vcap, `spring.main`, cloud platform, JVM properties, `on-not-found`, `on-profile`, and profile groups. Re-recorded from the petclinic jar with the documented recorder. `expected.json` and `command.txt` matched the committed files byte for byte (`TOTAL_DIFFS=0`). The names are in `commands.md`.

55 SnakeYAML compositions, a stride sample of the boot profile (42 of 3220), the strict profile (8 of 242), and the defaults profile (5 of 33). The jar's sha256 is `2e194eba45a67dee19a4e272f4a04b18de8054e9f598b094382f6dae0b0e4b5e`. `Dump.java` reproduced every chosen `.expected` byte for byte (`TOTAL=55 DIFFS=0`).

The 65 new `expected.json` files were written by that same recorder in one batch, including the large scalar, the deep documents, the mutual alias, the invalid UTF-8 file, and the UTF-16 file. They were not edited after recording.

## Adversarial inputs

Nothing panicked, overflowed the Go stack, or failed to return. Deep block YAML at 49 (`r3-30`) passes; at 51 (`r3-31`) both sides error on nesting depth. A 200,000-character scalar (`r3-32`) matches on the queries. Mutual recursion (`r3-35`) and a self-merge with a sibling (`r3-36`) match. Invalid UTF-8 (`r3-28b`), a UTF-8 BOM (`r3-28`), UTF-16 with a BOM (`r3-64`), tabs (`r3-27`), flow trailing commas and comments (`r3-26`), anchors in each position (`r3-29`), and merges in each position (`r3-33`) match. A custom tag (`r3-59`) fails on both sides with `could not determine a constructor for the tag`. The probe's 50,000-placeholder chain returns the documented depth error.

## Silence

The contract says a feature the pack does not implement fails loudly by name. The stock config-data features that round 2 found silent (`env:`, file hints, `vcap`, `on-not-found`) now run, and the refused features (`import`, `${random.*}`, config trees, URL locations, XML properties, YAML tags, YAML mapping keys, wildcard classpaths, JVM system properties, `spring.main.sources`) still refuse by name. The new suite did not find another silent disagreement inside that machinery.

What remains silent is outside that machinery, and it is named above: a second `getProperty` of a mixed-type YAML key, a bad ansi mode, a mandatory file encoding the JVM does not have, and a devtools home file when the devtools jar is present. The first is a value difference on an unrealistic file. The next two are listeners the README already assigns elsewhere. The last one is a development classpath the packaged service does not have.
