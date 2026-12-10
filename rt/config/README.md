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
| `spring.config.import`, any form that imports | refused (`spring.config.import`) as a value, a YAML list, indexed, from arguments, the environment (several spellings), JSON, default properties, a profile-specific file, an active document; an empty or inactive import is accepted, as Boot accepts it | `unsupported-config-import*`, `rev-01`..`rev-04`, `rev-49`, `r2-39`, `config-import-*`, `r2-40` |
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

Counts: 40 rows, 26 implemented and 14 refused (the random source has a
row as a post-processor and as a source). The refused features, by the
name the error carries: `wildcard class path locations`, `URL config
locations`, `file locations with URL syntax`, `directories read as config
files`, `file hint encodings`, `config trees`, `XML properties files`,
`YAML tags`, `YAML mapping keys`, `spring.config.import`, `${random.*}`,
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

## Limits

- **The last-mapping memory at startup.** Boot's startup makes reads this package
  does not (logging, auto-configuration), so the memory the first read of a
  converted application meets can differ from Boot's. It matters only when that
  read is a different spelling, equal under relaxed comparison, of the name
  Boot's startup read last. Round 2's probe (review §5) gives realistic examples:
  one file with `app.max-pool-size` and `app.max-poolsize`, read in either order.
  The reviewer judged this an acceptable documented limit.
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
- `expected.json`: what real Spring Boot 4.2 answered, written by the recorder,
  never by hand;
- `command.txt`: the exact command and, for the direct recorder, its input.

`TestFixtures` replays each case through `Load` and compares the profiles, the
sources and their keys, every enumerable property, the queries, the binds and
the profile expressions, making the reads in the recorder's order. A case with
`"unsupported"` is one Spring accepts and the package must refuse naming the
feature; with `"unsupported_reads"` the refusal is at those reads, `Load` must
succeed, their answers are recorded as `{"unsupported": true}` and everything
else Spring answered is compared. A case whose answer has an `"error"` is one on
which Spring stops; `Load` must fail.

Two recorders produce the fixtures:

- **`testdata/recorder/Recorder.java`** boots a bare `SpringApplication` (no web
  server, no beans) against the case's files, with the process environment set
  to exactly the case's `environ`, and writes the answers. A lone UTF-16
  surrogate (only a `\u` escape makes one) is written as a JSON escape.
- **`jago witness`** (the four `petclinic-*` cases) boots the real
  spring-petclinic application; the sources and keys that exist only because it
  serves HTTP are dropped.

The process id differs on every run: the recording keeps `<pid>`.

Round 1's 53 cases (`rev-*`) and round 2's 60 (`r2-*`) are re-recorded here
from their inputs; 59 of round 2's reproduce the reviewer's files byte for
byte, and `r2-38` differs only in random values (it is now a refusal case).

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
A full re-record of all 689 cases into a copy (2026-12-10, Spring Boot 4.2.0,
Temurin 21) reproduced every `expected.json` and `command.txt` byte for byte.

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
- **`spring.config.import` stays refused**, as the contract says, although the
  ported machinery would import: an import's own resolution (relative to its
  parent, profile-specific imports) has no fixtures yet. It is refused exactly
  where Boot would import.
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
