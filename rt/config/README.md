# rt/config

Spring Boot's externalised configuration for generated Go code: the files
and environment variables that configure the Java service configure the Go
binary unchanged. The contract is the `rt/config` section of
[docs/design/runtime-packs.md](../../docs/design/runtime-packs.md).

```go
env, err := config.Load(&config.Args{
    Dir:       ".",            // ./application.* and ./config/ are read here
    Classpath: resources,      // fs.FS holding the packaged application.properties, ...
    Environ:   os.Environ(),
    Args:      os.Args[1:],
    Defaults:  map[string]string{"spring.main.banner-mode": "off"},
})
port, ok := env.Get("server.port")
```

## How it is built

The package is a port of the Spring Boot 4.2.0 (Spring Framework 7.1.0)
classes that build the `Environment`, made from their source, not from
memory. The rounds of review before it found, each time, behaviour the
earlier implementation had not known about; working from the source
removes that class of defect. The sources were the `-sources` jars of the
exact versions in the petclinic jar's `BOOT-INF/lib`.

| File | Boot / Spring classes |
|---|---|
| `name.go` | `ConfigurationPropertyName` (element types, the source-text short cut in `toString` and `equals`, relaxed comparison, hash) |
| `source.go` | `SpringConfigurationPropertySource`, `SpringIterableConfigurationPropertySource` and its mapping cache, `DefaultPropertyMapper` (with its one-entry memory), `SystemEnvironmentPropertyMapper`, `SystemEnvironmentPropertySource`, `SimpleCommandLinePropertySource`, `ApplicationInfoPropertySource`, `DefaultPropertiesPropertySource`, `ConfigurationPropertySourcesPropertySource` |
| `bind.go` | `Binder`, `IndexedElementsBinder`, `CollectionBinder`, `ArrayBinder`, `MapBinder`, `ValueObjectBinder` (for `ConfigDataProperties` and `Activate`), the lenient enum and boolean converters |
| `configdata.go` | `ConfigDataEnvironment`, `ConfigDataEnvironmentContributor(s)`, `ConfigDataImporter`, `ConfigDataEnvironmentContributorPlaceholdersResolver`, `ConfigDataProperties`, `ConfigDataActivationContext`, `Profiles`, `ProfilesValidator`, `InvalidConfigDataPropertyException`, `InactiveConfigDataAccessException` |
| `location.go`, `load.go` | `ConfigDataLocation`, `ConfigDataLocationResolvers`, `StandardConfigDataLocationResolver`, `StandardConfigDataReference`, `LocationResourceLoader`, `FileHint`, `SystemEnvironmentConfigDataLocationResolver`, the two loaders |
| `environment.go` | `SpringApplication.prepareEnvironment`, `ConfigurationPropertySourcesPropertyResolver`, `CloudPlatform`, the post-processors' order, `AbstractEnvironment`'s profile reading |
| `json.go` | `SpringApplicationJsonEnvironmentPostProcessor`, `CloudFoundryVcapEnvironmentPostProcessor`, Jackson's `parseMap` |
| `props.go` | `OriginTrackedPropertiesLoader` |
| `yaml.go`, `yamlparse.go` | SnakeYAML's `SafeConstructor` as Boot's `OriginTrackingConstructor` overrides it, `YamlProcessor.asMap` and flattening |
| `internal/snakeyaml` | SnakeYAML 2.7's reader, scanner, parser, composer and resolver, held to its own differential oracle against the real jar (see its README) |
| `placeholder.go`, `profiles.go` | Spring 7's `PlaceholderParser`, `ProfilesParser` |
| `jutil.go`, `jnum.go` | the JDK behaviour results depend on: `String.hashCode`, `HashMap` iteration order, `String.trim`, `StringUtils.cleanPath`, `Double.toString`, `Double.valueOf` |

Where Boot's behaviour depends on Java object identity or iteration order,
the port models it, because the recordings show it decides answers:

- **The last-mapping memory.** `DefaultPropertyMapper` is a JVM-wide singleton
  that remembers the last `ConfigurationPropertyName` it mapped; a name that
  equals it (relaxed) is looked up under the remembered spelling. So `Bind("app")`
  over `app.retry-count=10` and `app.retryCount=3` gives `10` to both keys, and
  `Get("app.max-poolsize")` right after `Get("app.max-pool-size")` answers the
  first spelling's value. The package keeps the same memory per `Environment`,
  so the same reads in the same order give Boot's answers. The test replays
  each fixture's reads in the recorder's order (`r2-16`, `r2-48a`, `r2-48b`,
  `r2-50` depend on it).
- **`HashSet`/`HashMap` order.** Which spelling answers a relaxed lookup when a
  source has several (`firstInHashOrder` became `hashOrder`), the order of the
  command line's and the default properties' names, and of `System.getenv()`.
- **Tracked YAML keys.** A key read from a merged mapping that was not
  constructed before is an `OriginTrackedValue`, which does not equal the plain
  `String` key of the same text: in `a: {x: own, <<: {x: merged}}` the merged
  value wins (`inv-yaml-merge-inline-after-key`). The merge also mutates the
  merged node, which later aliases see (`inv-yaml-merge-nested-unconstructed`).

## API

| Method | Boot |
|---|---|
| `Load(*Args) (*Environment, error)` | the environment `SpringApplication` builds for the same inputs |
| `Get(key) (string, bool)` | `Environment.getProperty`; **panics** with the error when Boot throws on that read (an unresolvable placeholder) |
| `Lookup(key) (string, bool, error)` | `Get` that returns the error |
| `ActiveProfiles() []string` | `getActiveProfiles` |
| `DefaultProfiles() []string` | `getDefaultProfiles` |
| `AcceptsProfiles(expr) bool` | `acceptsProfiles(Profiles.of(expr))`; **panics** on a malformed expression |
| `Accepts(expr) (bool, error)` | `AcceptsProfiles` that returns the error |
| `Sources() []string` | property source names, highest precedence first |
| `SourceKeys(name) []string` | the sorted names of one enumerable source |
| `Keys() []string` | every name in the enumerable sources except the environment, sorted |
| `Bind(prefix) (map[string]string, error)` | `Binder.get(env).bind(prefix, Map<String,String>)`: keys are each name's elements after the prefix in their original form, joined by dots, without index brackets; an empty map when nothing is bound |
| `Sub(prefix) map[string]string` | `Bind` that **panics** on error |

`Args.ApplicationVersion` is the jar manifest's `Implementation-Version`
(Boot's `spring.application.version`). An `Environment` may be read from
several goroutines; reads are serialised, because a read changes the
last-mapping memory. Features Boot has and this package does not return
(or panic with) an `*UnsupportedError` naming the feature, at `Load` or at
the read.

## Inventory

Every location resolver, config data loader, property source loader,
environment post-processor and property source type registered or created
by Boot 4.2 (from `META-INF/spring.factories` of every jar in the petclinic
`BOOT-INF/lib`; only `spring-boot-4.2.0.jar` registers any), and every
`spring.config.*`, `spring.profiles.*` and `spring.main.*` key the machinery
reads. Each row is implemented and pinned by recorded fixtures, or refused
and pinned by fixtures that prove the refusal (`"unsupported"` in
`case.json`: Spring accepted the inputs, `Load` or the read must refuse).

| Row | State | Fixtures |
|---|---|---|
| `StandardConfigDataLocationResolver`: `classpath:`, `file:`, bare paths, directories, `optional:`, `;` groups, `resource:` prefix, `*/` file wildcards, file hints `[.ext]`/`[encoding=]`, config names, profile tiers | implemented | `classpath-*`, `config-location-*`, `location-*`, `r2-03`, `r2-12`, `r2-13`, `r2-43`, `r2-44`, `r2-53`, `r2-55`, `inv-loc-*`, `inv-hint-*`, `inv-config-name-*` |
| — `classpath:` with `*/`; `classpath*:` | refused (`wildcard class path locations`; `classpath*:` stops Boot too) | `rev-11-classpath-wildcard`, `rev-12-wildcard-non-trailing` |
| — `http:`, `https:`, `ftp:`, `jar:` locations | refused (`URL config locations`) | `inv-loc-http-url` |
| — `%`, `#`, `?` or a host in a file location | refused (`file locations with URL syntax`) | `inv-loc-percent-escape`, `inv-loc-fragment` |
| — a location that is a directory read as a file | refused (`directories read as config files`; Boot reads the directory listing) | `inv-loc-required-file-is-directory` |
| — `[encoding=]` other than UTF-8, ISO-8859-1, US-ASCII | refused (`file hint encodings`) | `inv-hint-encoding-utf16` |
| `SystemEnvironmentConfigDataLocationResolver` (`env:`), with hints | implemented | `r2-41`, `r2-42`, `r2-52`, `inv-env-loc-*` |
| `ConfigTreeConfigDataLocationResolver` (`configtree:`) and its loader | refused (`config trees`) in a location, an additional location, a `;` group, indexed, from arguments, the environment (both spellings), JSON and default properties | `unsupported-config-tree`, `unsupported-configtree-*`, `inv-configtree-*` (a `configtree:` after `;` in one entry is a file path to Boot: `location-configtree-prefix-in-group`; in a file's `spring.config.location` it is never read: `inv-configtree-in-file-location`) |
| `StandardConfigDataLoader`, `SystemEnvironmentConfigDataLoader` | implemented | as the resolvers |
| `PropertiesPropertySourceLoader`, `.properties` (`OriginTrackedPropertiesLoader`) | implemented | `properties-*`, `r2-20`..`r2-23`, `rev-21`, `rev-22`, `rev-41`, `inv-props-*` |
| `PropertiesPropertySourceLoader`, `.xml` | refused (`XML properties files`) in the default locations, an additional directory, a custom name, an explicit location, a profile tier, a profile group | `unsupported-xml*` (`env:X[.xml]` is read as properties: `inv-env-loc-xml-hint`) |
| `YamlPropertySourceLoader` (SnakeYAML 2.7 + Boot's constructor) | implemented | `yaml-*`, `r2-24`..`r2-33`, `r2-54`, `inv-yaml-*`, and `internal/snakeyaml`'s 3,495 recorded compositions |
| — `!!set`, `!!omap`, `!!pairs`, `!!timestamp`; a collection or `!!binary` as a key | refused (`YAML tags`, `YAML mapping keys`) | `rev-05`..`rev-08`, `yaml-tag-*`, `yaml-unsupported-tags`, `inv-yaml-binary-key` |
| `ConfigDataEnvironmentPostProcessor` | implemented | all |
| `spring.config.import`: `ConfigDataImporter`, the import phases of `ConfigDataEnvironmentContributors`, and `StandardConfigDataLocationResolver` resolving a relative location against the importing resource | implemented for plain, `file:`, `classpath:`, `resource:` and `env:` locations (files, directories, `optional:`, `;` groups, `[hint]`s, `*/` file wildcards), declared in a config data file (packaged or not, profile-specific, a document of a multi-document file, an imported file) or by argument, environment, `SPRING_APPLICATION_JSON` or default properties; see "spring.config.import" below | `imp-*`, `config-import-*`, `r2-39`, `r2-40`, `rev-01`..`rev-04`, `rev-49`, `unsupported-config-import*` |
| — a location kind whose resolver comes from a library (`sm:`, `vault:`, `consul:`, `zookeeper:`, `configserver:`, `nacos:`, `aws-*:`, `kubernetes:`, any other `name:` prefix) as an import | refused (`spring.config.import`), wherever the import is declared; `configtree:`, `http(s):`, a `classpath:` wildcard and `.xml` keep the names of their own rows | `imp-g*`, `imp-a25`, `imp-a29` |
| `RandomValuePropertySourceEnvironmentPostProcessor` (`random`, `${random.*}`) | refused (`${random.*}`): at `Load` when a file, argument, JSON or default value holds one; at the read when the random source answers (an environment variable, a built placeholder, `random.int`) | `unsupported-random*`, `rev-09`, `rev-10`, `r2-38`, `inv-random-*` (accepted when shadowed or unused: `r2-51`, `random-escaped-placeholder`, `inv-random-inactive-document`, `inv-random-bind-prefix`) |
| `SpringApplicationJsonEnvironmentPostProcessor` | implemented | `json-*`, `r2-36`, `r2-37`, `rev-17`, `rev-36`, `rev-48`, `inv-json-*` |
| `CloudFoundryVcapEnvironmentPostProcessor` (`vcap`) | implemented | `r2-47`, `inv-vcap-*` |
| `SystemEnvironmentPropertySourceEnvironmentPostProcessor` | implemented (the prefix cannot come from properties) | `env-*`, `inv-main-environment-prefix*` |
| `CloudPlatform` detection, `spring.config.activate.on-cloud-platform` | implemented | `cloud-platform-*`, `inv-cloud-*` |
| source `configurationProperties` | implemented | all |
| source `commandLineArgs` (and `nonOptionArgs`) | implemented | `args-*`, `rev-37` |
| source `systemProperties` | refused at the read (`JVM system properties`): a Go binary has no JVM, and Boot reads these above the environment and the files | `inv-jvm-system-properties`, `inv-jvm-system-properties-shadowed`, `TestBindEmptyPrefixRefusesTheJVMProperties` |
| source `systemEnvironment` | implemented | `env-*`, `r2-18` |
| source `random` | refused, see above | |
| source `applicationInfo` | implemented (`spring.application.version` from `Args.ApplicationVersion`) | all; `TestApplicationVersion` |
| source `defaultProperties` | implemented | `defaults-*` |
| config data sources | implemented | all |
| `spring.config.location`, `additional-location`, `name` | implemented | see the resolver |
| `spring.config.on-not-found` | implemented | `r2-45`, `inv-on-not-found-*` |
| `spring.config.activate.on-profile` | implemented | `on-profile-*`, `r2-02`, `r2-10`, `inv-on-profile-*` |
| `spring.config` and `spring.config.activate` as values | implemented | `inv-spring-config-*` |
| `spring.profiles.active`, `default`, `include`, `group` | implemented | `profile-*`, `r2-01`, `r2-05`..`r2-09`, `r2-11`, `inv-profiles-*` |
| `spring.profiles.validate` | implemented | `inv-profiles-validate-*` |
| `spring.profiles` (pre-2.4) | implemented (an error, as Boot's) | `legacy-profiles-*`, `error-legacy-*` |
| `spring.main.cloud-platform` | implemented | `inv-cloud-enforced-*` |
| `spring.main.environment-prefix` | implemented (an error, as Boot's) | `inv-main-environment-prefix*` |
| `spring.main.banner-mode`, `web-application-type`, the six booleans | implemented (a value that does not convert stops `Load`; what they control belongs to other packs) | `inv-main-*` |
| `spring.main.sources` | refused (`spring.main.sources`: classes or resources Spring loads by name) | `inv-main-sources`, `inv-main-sources-empty` |

Counts: 40 rows, 27 implemented and 13 refused (the random source has a
row as a post-processor and as a source; `spring.config.import` moved from
refused to implemented, and its refused kinds have a row of their own). The refused features, by the
name the error carries: `wildcard class path locations`, `URL config
locations`, `file locations with URL syntax`, `directories read as config
files`, `file hint encodings`, `config trees`, `XML properties files`,
`YAML tags`, `YAML mapping keys`, `spring.config.import` (for the kinds a
library resolves), `${random.*}`,
`JVM system properties`, `spring.main.sources`.

### Outside the inventory

These are not part of the config data machinery; they are listed so that
nothing Boot reads is unaccounted for.

- Listeners that read configuration during startup: `LoggingApplicationListener`
  (`logging.*`, and the system properties it sets), `AnsiOutputApplicationListener`
  (`spring.output.ansi.enabled`), `FileEncodingApplicationListener`
  (`spring.mandatory-file-encoding`). A bad value stops Boot; these belong to
  the packs that implement logging and the console.
- The servlet stub sources (`servletConfigInitParams`, `servletContextInitParams`)
  of a web application: they hold nothing; the witness recorder drops them.

## spring.config.import

Implemented from Boot's `ConfigDataImporter`, `ConfigDataEnvironmentContributors`
and `StandardConfigDataLocationResolver.getResourceLocation`, and held to the
`imp-*` fixtures (the inputs are written by `testdata/importcases`, a table of
scenarios fixed before any was recorded; the answers only by the recorder).
Every fixture was recorded on **Spring Boot 4.1.3** (Spring Framework 7.0.11,
SnakeYAML 2.6; `expected-4.1.3.json`) and on **Spring Boot 4.2.0** (Spring
Framework 7.1.0, SnakeYAML 2.7; `expected.json`), and `Load` is compared with
both. The `org.springframework.boot.context.config` sources of the two are
identical, and all 233 pairs of recordings (the 215 new cases and the 18 converted ones) are byte for byte the same.

### What Boot does (measured: the fixture names)

- **A relative location is relative to the importing resource's location.**
  The directory of the declaring *reference* is prepended: a file in
  `classpath:/application.properties` imports `classpath:/oidc.properties`; one
  in `./config/` imports `file:./config/oidc.properties`; a file imported as
  `sub/a.properties` imports `sub/b.properties`; `../` works (`imp-a01`..`a11`,
  `c02`..`c04`, `d16`..`d21`, `k01`, `k05`..`k07`). A location with a scheme
  (`file:`, `classpath:`) or a leading `/` is not made relative (`imp-k02`,
  `k22`). A declaration with no resource (argument, environment, JSON, default
  properties) has no parent: the location is used as written, so a plain one is
  a path from the working directory (`imp-c09`..`c15`, `h14`).
- **The imported file beats the file that declares it**, and beats a profile
  file of the importer; the last of several imports beats the earlier ones;
  arguments and the environment beat them all; default properties lose
  (`imp-d01`..`d06`, `d15`). In a chain the deepest wins (`d07`, `d22`).
- **An import is processed where it is found**, in the first pass without
  profiles, or in the pass after them when its document applies only to a
  profile (`imp-e10`, `e13`, `e25`, `d23`). A file imported twice, a cycle and a
  self import load the file once (`imp-d08`..`d12`, `k12`).
- **Profile variants.** An imported `a.properties` also reads `a-<profile>` for
  each active profile, after `a`, and these *move up* to the file that imported
  `a`: the variant of an imported file beats the importer's own profile file
  (`imp-e01`..`e04`, `e14`, `e19`..`e23`, `k09`, `k10`, `k16`, `k17`, `k24`,
  `k28`; `imp-e03`, `e07`, `e09`, `e22` fail without the move). A variant alone
  is read when the optional base is absent (`e05`); a missing mandatory base is
  an error even then (`e06`). A variant may not set `spring.profiles.active`
  or include (`e08`) and no imported file may use `spring.profiles` (`e24`).
- **`spring.config.activate.on-profile`** works in an imported document and
  decides whether the importing document's own import is made (`imp-e10`..`e17`,
  `i07`..`i09`, `k13`..`k15`).
- **Placeholders in an import** are resolved when the document is bound
  (before any profile is known), from every source read so far, those of
  other documents included, but not from a document loaded later or one that
  does not apply: `imp-f01`..`f15` (`f04` and `f05`: not resolved, so nothing
  is imported; `f13`: an error, the property sits in an inactive document;
  `f08`: empty, so nothing).
- **Missing.** An `optional:` location that is absent is ignored; a mandatory
  file is `ConfigDataResourceNotFoundException`, a mandatory directory with no
  config file `ConfigDataLocationNotFoundException`; an existing directory
  with no config file is an empty import (not an error); a class path directory
  with no config file is not found; `spring.config.on-not-found=ignore` counts
  only when it comes from the initial environment (argument, environment), not
  from the file that declares the import (`imp-b01`..`b16`, `a15`..`a18`).
  An extensionless location is an error unless optional or given a
  `[.properties]` hint (`a19`..`a22`).

### The pilot's shape: `spring.config.import=optional:oidc.properties` in a packaged `application.properties`

The jar's `application.properties` is at `classpath:/`, so the import is
`classpath:/oidc.properties`: **only a file inside the jar is loaded**
(`imp-h01`..`h14`, class path packed as a jar, the working directory apart from
the jar's own directory).

| Where `oidc.properties` is | Loaded by Boot? | Fixture |
|---|---|---|
| nowhere | no (the import is optional: no error, no `oidc.*` keys) | `imp-h01` |
| the working directory | **no** | `imp-h02` |
| beside the jar (the jar's own directory, not the working directory) | **no** | `imp-h03` |
| on the class path (inside the jar, at its root) | **yes** | `imp-h04` |
| `./config/` | **no** | `imp-h05` |
| all five | the class path one only | `imp-h06` |

Also: mandatory and nowhere is an error (`h07`); a `oidc-dev.properties` in the
jar is read after `oidc.properties` with profile `dev` (`h09`); `file:./oidc.properties`
reads the working directory (`h13`, `h10`); `--spring.config.import=optional:oidc.properties`
reads it too, because an argument has no parent (`h14`); `./application.properties`
overriding the jar's keys does not stop the jar's import (`h12`); the same import in
the jar's `config/application.properties` reads `classpath:/config/oidc.properties` (`h11`).
A service that expects the working directory to supply `oidc.properties` is not
configured by it under Boot either; the Go binary agrees.

### Fixtures (215 new, each on both Boot lines)

| Group | What | Fixtures |
|---|---|---|
| a | location kinds: relative, `file:`, `classpath:`, `resource:`, absolute, subdirectory, `../`, directories (file and class path, two formats, missing, empty, no trailing slash), hints, extensionless, case, `;` groups, wildcards, XML (refused), class path wildcard (refused) | `imp-a01`..`a31` (31) |
| b | missing: optional, mandatory file, class path, directory, `on-not-found`, optional and mandatory for one file, empty files and values | `imp-b01`..`b16` (16) |
| c | where it is declared: profile file, class path file, `config/`, YAML scalar and list, indexed, comma list, argument, environment, `SPRING_APPLICATION_JSON` (value and array), default properties, argument and file together, several declaring files | `imp-c01`..`c21` (21) |
| d | precedence and order, chains, cycles, self and double imports, two spellings, custom and additional locations, relative to the importing file in files and on the class path, across kinds, directories chains, three levels | `imp-d01`..`d23` (23) |
| e | profiles: variants, default profile, groups, two profiles, include, a profile set by an imported file, `on-profile` documents declaring and imported, negated, legacy `spring.profiles`, variants that import | `imp-e01`..`e25` (25) |
| f | placeholders in the value: same file, environment, argument, profile file, imported file, default, unresolvable, empty, directory, profile name, inactive document, default properties | `imp-f01`..`f15` (15) |
| g | kinds that stay refused (below) | `imp-g01`..`g29` (29) |
| h | the pilot's shape | `imp-h01`..`h14` (14) |
| i | `env:` locations, `spring.config.name`, a file found through `config/*/`, `[encoding=]`, spellings and whitespace of the key and value, a YAML file importing properties importing YAML, cloud platform activation | `imp-i01`..`i12` (12) |
| k | a second batch, fixed before it was recorded: `../` and absolute paths from the class path, odd file names, several config locations, a single-file location, directory variants, config names, `dev & !prod`, null import, empty `;` parts, `resource:` directories, a wildcard parent, three levels with two profiles | `imp-k01`..`k29` (29) |

Of the 215: 29 are refusals (below), 19 are cases on which Boot stops (`Load` must fail
with Boot's message), 167 load and are compared in full (profiles, sources, every
property, the queries). 18 older cases that were recorded as refusals (`rev-01`..`rev-04`, `rev-49`,
`r2-39`, `unsupported-config-import*`) are ordinary cases now: their inputs lost the
`unsupported` tag and they were re-recorded on both lines.

### Refused by name, each with a recording and a test that shows it firing

| Import | Refusal | Fixtures |
|---|---|---|
| `configtree:` | `config trees` | `imp-g01`, `g02`, `g27` |
| `sm://`, `vault://`, `consul:`, `zookeeper:`, `configserver:`, `nacos:`, `aws-parameterstore:`, `aws-secretsmanager:`, `kubernetes:`, any `name:` prefix (also after `resource:`, as the second part of a `;` group, in a YAML list, an argument, the environment, JSON, an imported file, a profile file) | `spring.config.import` | `imp-g03`..`g14`, `g19`..`g23`, `g25`, `g26`, `g28`, `g29` |
| `http:`, `https:`, `jar:` | `URL config locations` | `imp-g15`, `g16`, `g18` |
| a `classpath:` location with `*/` | `wildcard class path locations` | `imp-a29` |
| `.xml` | `XML properties files` | `imp-a25` |

Not a refusal: `classpath*:` stops Boot too (`imp-g17`), and an import that is not made (a
document that does not apply, `imp-g24`, an empty value, `imp-b08`) is not refused.
`TestImportRefusedKindsFailByName` states the same list in code, for five
declarations of each.

### Decisions

| Question | Choice | Why |
|---|---|---|
| What is a relative import relative to? | The directory of the importing resource's reference location, as `getResourceLocation` has it | measured: `imp-a*`, `d16`..`d21`, `h*`; sourced: `StandardConfigDataLocationResolver.getResourceLocation` |
| And outside files? | No parent: used as written | `imp-c09`..`c15`, `h14` |
| Which kinds are implemented? | The standard resolver's (plain, `file:`, `classpath:`, `resource:`) and `env:` | the ones with recordings; `spring.config.location` keeps what it did before |
| Which are refused, and how widely? | Any `name:` scheme that is not one of those, `configtree:`, `http(s):`, `ftp:`, `jar:` | Boot without the library reads them as file names or stops; Boot with it resolves them differently. Neither is reproduced. The test for a library prefix is wider than Boot's `URL_PREFIX`, which has no `-` (so `aws-parameterstore:` is not a URL to Boot but is a resolver's prefix) |
| `-Dspring.config.import` (a JVM system property)? | Not available: `Args` has no system properties, and a read of them is refused already (`JVM system properties`) | a Go binary has no JVM |
| Boot lines | 4.1.3 and 4.2.0 recorded; 4.0 is not | the sources of the package are identical and so is every recording; the pilot runs 4.1 and a second service 4.2 |
| Class path directory against file | A class path resource and a file are different resources | in a jar, which is what a packaged service has, they are. In a directory-backed class path Boot compares the underlying files, so `classpath:/a.properties` and `file:./cp/a.properties` can be one resource there: not recorded, named in Limits |
| The error text | `Load`'s error carries Boot's message for the exceptions of the config data machinery (`ConfigDataResourceNotFoundException`, `ConfigDataLocationNotFoundException`, `InvalidConfigDataPropertyException`, `InactiveConfigDataAccessException`) and for the reason inside `Unable to load config data from ...`; the test checks it, without Boot's origin suffix | the failure is recorded, and the message tells which file |
| What the port was missing | `ConfigDataEnvironmentContributor.moveProfileSpecific`, filling `optionalLocations`, `ConfigDataResource.isOptional` in the not-found handling, `InvalidConfigDataPropertyException`'s message without a location | found by the fixtures (`imp-e03`, `e07`, `e09`, `e22` fail without the move) or by reading the sources next to them |
| Scenarios that were wrong | `imp-g17` (`classpath*:`) was written as a refusal; Boot stops on it too, so it is an ordinary error case now. `imp-k04` (a non-ASCII file name declared in `application.properties`) does not test what it says: Boot reads a properties file as ISO-8859-1, so the import names `cafÃ©`, finds nothing, and Go agrees; `imp-k29` declares the name in YAML and does | the only scenarios changed or added after seeing a result; both are recorded here |
| The recorder | `-lib` and `-line` record another Boot line (the libraries are resolved by `testdata/recorder/boot-4.1`); `classpath_jar` packs `classpath/` into a jar, with a `beside-jar/` directory next to it; `-parallel` and `-jvm` make recording faster and change nothing recorded (a case recorded with `-jvm` says so in `command.txt`); a refusal case keeps only Boot's exception class, never a message that holds a path | the pilot's jar is the shape to reproduce, and the machine is shared and slow |

## Limits

- **The last-mapping memory at startup.** Boot's startup makes reads this package
  does not (logging, auto-configuration), so the memory the first read of a
  converted application meets can differ from Boot's. It matters only when that
  read is a different spelling, equal under relaxed comparison, of the name
  Boot's startup read last. Round 2's probe (review §5) gives realistic examples:
  one file with `app.max-pool-size` and `app.max-poolsize`, read in either order.
  The reviewer judged this an acceptable documented limit.
- **`spring.config.import` residue.** A class path that is a directory (not a jar):
  Boot treats `classpath:/a.properties` and the same file reached as `file:` as one
  resource, so imports of both load it once; here they are two resources and load
  twice (a jar, which a packaged service has, has no such file). An absolute `file:`
  import of an existing file has no recording (a fixture's absolute path is a
  machine's); the absolute ones recorded do not exist. Imports from a JVM system
  property cannot be declared (no JVM). Kinds from a library are refused, not
  reproduced; Boot 4.0 and patch lines other than 4.1.3 and 4.2.0 were not recorded.
- **Failure text of two import failures** (the import review's `r2-08`, `r2-09`,
  `r2-34`; both sides fail, the message differs). An import that exists and cannot
  be read: Boot says `IO error on loading imports from [<declared location>]` with
  a `FileNotFoundException (Permission denied)`; this package says `IO error on
  loading file [<name>]` with an absolute path. A circular placeholder in an import
  location: Boot's message carries the chain (`Circular placeholder reference 'imp'
  in value "${imp}" <-- "optional:${imp}"`); this package names only the
  placeholder. A startup failure's text reaches a log, not a response.
- `HashMap` tree bins (eight colliding keys in one bucket) are not modelled; nor
  is the JDK's `Collator`, which no recorded input needed.
- A placeholder nested more than 1,000 deep, a resolution chain more than 10,000
  long and a YAML document that expands to more than 2^20 properties are errors;
  Boot overflows its stack or memory on them.

## Fixtures

`testdata/fixtures/<case>/` holds one case:

- `case.json`: the inputs that are not files (arguments, environment, default
  properties, names to query, prefixes to bind, profile expressions);
- `work/`: the working directory (`Args.Dir`); `classpath/`: the packaged
  resources (`Args.Classpath`);
- `expected.json`: what real Spring Boot 4.2.0 answered, written by the recorder,
  never by hand; `expected-<line>.json` (so far `expected-4.1.3.json`) is the same
  case recorded on another Boot line, and `Load` is compared with every one;
- `command.txt`: the exact command and, for the direct recorder, its input;
- `beside-jar/` (only with `"classpath_jar": true` in `case.json`): the directory
  the jar sits in, which is neither the working directory nor on the class path.

`TestFixtures` replays each case through `Load` and compares the profiles, the
sources and their keys, every enumerable property, the queries, the binds and
the profile expressions, making the reads in the recorder's order. A case with
`"unsupported"` is one Spring accepts and the package must refuse naming the
feature; with `"unsupported_reads"` the refusal is at those reads, `Load` must
succeed, their answers are recorded as `{"unsupported": true}` and everything
else Spring answered is compared. A case whose answer has an `"error"` is one on
which Spring stops; `Load` must fail, and for the exceptions of the config data
machinery the error must carry Boot's message. A refusal case on which Spring
stops (a mandatory import of a kind its class path has no resolver for) keeps
only `"spring_accepted": false` and the exception class.

Two recorders produce the fixtures:

- **`testdata/recorder/Recorder.java`** boots a bare `SpringApplication` (no web
  server, no beans) against the case's files, with the process environment set
  to exactly the case's `environ`, and writes the answers. A lone UTF-16
  surrogate (only a `\u` escape makes one) is written as a JSON escape.
  With `"classpath_jar": true` the case's `classpath/` is packed into a jar (with
  directory entries) and the jar is the class path, as in a packaged service.
- **`jago witness`** (the four `petclinic-*` cases) boots the real
  spring-petclinic application; the sources and keys that exist only because it
  serves HTTP are dropped.

The process id differs on every run: the recording keeps `<pid>`.

Round 1's 53 cases (`rev-*`) and round 2's 60 (`r2-*`) are re-recorded here
from their inputs; 59 of round 2's reproduce the reviewer's files byte for
byte, and `r2-38` differs only in random values (it is now a refusal case).

The `imp-*` cases' inputs are written by `go run ./rt/config/testdata/importcases`
(a table of scenarios; it writes no `expected*.json`).

### Re-recording

```
work="$(scratch-root)/jago-config-rec"
GOWORK=off go build -o "$work/jago" ./cmd/jago
GOWORK=off go run ./rt/config/testdata/recorder \
    -jar /path/to/spring-petclinic-4.0.0-SNAPSHOT.jar -jago "$work/jago" \
    -java "$(/usr/libexec/java_home -v 21)/bin/java" -work "$work" [case ...]
rm -rf "$work"
```

Run it from the repository root. With no case names it regenerates every
`expected.json` and `command.txt`; `-fixtures DIR` records a copy instead. To
add a case, write `fixtures/<case>/case.json` and its files, then record it.
A full re-record of the 689 cases that existed before `spring.config.import`
into a copy (2026-12-10, Spring Boot 4.2.0, Temurin 21) reproduced every
`expected.json` and `command.txt` byte for byte. After the recorder gained its new
options a sample of six of them (`args-*`, `rev-10`..`rev-12`) was re-recorded
into a copy and reproduced the same way; the 18 that were refusals were re-recorded
in place (their `command.txt` names the JVM flags they were recorded with).

Another Boot line is recorded from a directory of its jars, with `-line` naming it:

```
work="$(scratch-root)/jago-config-line"
mkdir -p "$work" && cp -R rt/config/testdata/recorder/boot-4.1/. "$work/boot-4.1"
gradle --no-daemon --project-cache-dir "$work/.gradle-project" -p "$work/boot-4.1" copyLibs   # writes "$work/boot-4.1/lib"
GOWORK=off go run ./rt/config/testdata/recorder -lib "$work/boot-4.1/lib" -line 4.1.3 \
    -java "$(/usr/libexec/java_home -v 21)/bin/java" -work "$work" [case ...]
```

It writes `expected-4.1.3.json` and `command-4.1.3.txt` next to the 4.2.0 files and
skips the witness cases. `-parallel N` and `-jvm FLAGS` speed it up. Boot 4.1.3's
libraries are the starters of the petclinic's `pom.xml` at that version.

## Round 2's findings

| Finding | What was wrong | Pinned by |
|---|---|---|
| C1 stack overflow on `a: &a [ *a ]` and `a: &a {<<: *a, x: 1}` | no cycle detection when flattening; the merge followed the alias into itself | `r2-30` (Boot fails; `Load` fails), `r2-54` (`a.x=1`), `inv-yaml-recursive-*`, `TestAdversarialInputs`; the merge now follows SnakeYAML's iterator over the node it mutates |
| C2 `env:` locations ignored | the resolver did not exist | `r2-41`, `r2-42`, `r2-52`, `inv-env-loc-*` |
| C3 file hints ignored | `FileHint` did not exist | `r2-43`, `r2-44`, `r2-53`, `inv-hint-*` |
| C4 `VCAP_*` ignored | the post-processor did not exist | `r2-47`, `inv-vcap-*` |
| C5 `spring.config.on-not-found` ignored | not read | `r2-45`, `inv-on-not-found-*` |
| H1 `Bind` gave colliding spellings different values | a name's text was its raw elements, not Boot's dashed form, so each spelling found itself; and Boot's last-mapping memory was not modelled | `r2-48a`, `r2-48b`, `r2-50`, `r2-16` |
| H2 an `on-profile` placeholder reading an inactive document succeeded | placeholders ignored inactive documents instead of failing on them | `r2-02`, `inv-spring-config-activate-empty` |
| H3 an `on-profile` placeholder resolving to empty broke `include` | the document's activation was decided before its placeholder was resolved | `r2-10` |
| H4 an alias across documents was accepted | yaml.v3 keeps anchors across documents | `r2-29` (SnakeYAML's composer) |
| H5 `""` map keys; `Lookup("qk")` found `qk.` | Boot drops an element made only of characters that are not letters or digits, and a parsed name prints as its source text (`qk.` is not `qk`) | `r2-19`, `r2-20`, `r2-25` |
| H6 empty documents mis-numbered | Boot drops a document whose value is an empty string (`""`, `~`, `[]`) but keeps `{}` | `r2-27`, `inv-yaml-root-forms` |
| M1 `optional:` not carried across `;` | `optional:` belongs to the whole entry when Boot decides whether a missing part is an error | `r2-55`, `r2-12` |
| M2 `0:20.5` not a float | the float pattern was written from memory | `r2-32` (SnakeYAML's resolver) |
| M3 an import placeholder resolving to empty was refused | imports were refused before their placeholders were resolved | `r2-40` |
| M4 `--random.int=42` refused | any name under `random.` was refused before the sources above the random source were asked | `r2-51` |
| §2.2 `unsupported_reads` cases compared nothing else | the recorder kept no answer | the recorder now keeps every other answer |

## Judgement calls

- **Port, not model.** The package was rewritten from Boot's source rather than
  repaired: two reviews had found behaviour outside the previous model, and a
  model can only be as complete as its author's knowledge.
- **SnakeYAML ported, not yaml.v3.** yaml.v3 is a different YAML implementation;
  its syntax acceptance, anchors and limits differ from SnakeYAML's. The port
  (`internal/snakeyaml`) is checked against the real jar on 3,495 recorded inputs
  and about 245,000 generated ones.
- **`spring.config.import` is implemented** (it was refused until the import work of 2026-12-10): the
  ported machinery was there, and the missing evidence was recorded; see
  "spring.config.import" for what was recorded and each decision taken.
- **Refusals over silent differences** where Go cannot behave as Boot does:
  directory listings read as files, URL locations, JVM system properties,
  `spring.main.sources`, charsets this package does not decode.
- **`on-cloud-platform` is implemented** (it was refused): the cloud platform
  detection is small and sourced, and refusing it also refused documents Boot
  ignores.
- **The `configtree:` group case** (`location-configtree-prefix-in-group`) was a
  refusal case; Boot reads a `configtree:` after `;` as a file name, which the
  port reproduces, so it became an ordinary case.

## Checks

```
GOWORK=off go vet ./rt/config/... && GOWORK=off go test -count=1 ./rt/config/...
GOWORK=off go vet ./rt/config/testdata/recorder
```

`go vet ./rt/config/...` does not look into `testdata/`, so the recorder is
vetted by its own command. `FuzzLoad` runs its seeds under `go test`; run it
with `-fuzz FuzzLoad` for more.
