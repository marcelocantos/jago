# rt/config

Spring Boot's externalised configuration for generated Go code: the files
and environment variables that configure the Java service configure the Go
binary unchanged. The contract is the `rt/config` section of
[docs/design/runtime-packs.md](../../docs/design/runtime-packs.md). Where this
package differs from the wording there, it follows Boot; the differences are
listed below.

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

## API

The contract's six methods, plus the ones Go needs where Java throws.

| Method | Boot |
|---|---|
| `Load(*Args) (*Environment, error)` | the environment Boot builds for the same inputs |
| `Get(key) (string, bool)` | `Environment.getProperty`; **panics** with `*PlaceholderError` when a placeholder has no value and no default, as Boot throws on that read |
| `Lookup(key) (string, bool, error)` | `Get` that returns the `*PlaceholderError` |
| `ActiveProfiles() []string` | `getActiveProfiles` |
| `DefaultProfiles() []string` | `getDefaultProfiles` (`default`, or `spring.profiles.default`) |
| `AcceptsProfiles(expr) bool` | `acceptsProfiles(Profiles.of(expr))`; **panics** on a malformed expression |
| `Accepts(expr) (bool, error)` | `AcceptsProfiles` that returns the error |
| `Sources() []string` | property source names, highest precedence first |
| `SourceKeys(name) []string` | the sorted names in one enumerable source |
| `Keys() []string` | every name in the enumerable sources, sorted |
| `Bind(prefix) (map[string]string, error)` | the binder bound to a `Map<String,String>`; an empty map when nothing is bound; an error for an invalid prefix, or a prefix that has a value but nothing below it |
| `Sub(prefix) map[string]string` | `Bind` that **panics** on error, as Boot throws a `BindException` |

Features Boot has and this package does not return (or panic with) an
`*UnsupportedError` naming the feature, at `Load` or at the read.

## What Boot does that the contract text leaves out

Found by recording real Spring (see the fixtures); the code follows these.

- **`Get` is relaxed, not exact.** `Environment.getProperty` first asks the
  `configurationProperties` source, which matches a *canonical* name (lower-case
  letters, digits, dashes, `[index]`) against every source's names ignoring case,
  dashes and underscores. `getProperty("demo.item-price")` finds `demo.itemPrice`
  in a file and `DEMO_ITEMPRICE` in the environment. A name that is not
  canonical (`demo.itemPrice`) is looked up exactly (the environment source also
  tries `DEMO_ITEMPRICE`, dots and dashes to underscores, upper case).
  `fixtures/relaxed-lookup-canonical`, `lookup-name-shapes`.
- **`Bind`/`Sub` keys are not canonical kebab-case.** The binder keys a map by each
  name as its own source spells it: `fooBar` stays `fooBar`, an environment name
  `APP_FOO_BAR` becomes `foo.bar`, an index becomes `0`. `fixtures/sub-*`,
  `env-relaxed-names`.
- **Profile order.** `spring.profiles.include` entries come before the active ones
  (several sources: highest precedence first), groups expand depth first, and the
  list is deduplicated. `spring.profiles.active` is read from the first source
  that has it, including `on-profile` documents that are not active yet; an
  `include` in such a document stops the application.
- **File order.** Within one location, `application.properties` beats `.yml`
  beats `.yaml`; names listed later in `spring.config.name` beat earlier ones; all
  files of a profile beat all files of the earlier profile and of no profile. The
  default locations are two entries (`classpath:/;classpath:/config/` and
  `file:./;file:./config/;file:./config/*/`), and the locations of one entry
  (joined by `;`) are ordered tier by tier, not location by location: every
  `./` and `./config/` file without a profile, then every one for the first
  profile, and so on. A comma starts a new entry. A document's position in its
  file orders it.
- **Property files are ISO-8859-1.** UTF-8 text in a `.properties` file is
  misread exactly as Boot misreads it (`\uXXXX` escapes work). YAML is UTF-8.
- **Source list.** `Sources()` includes the sources Boot always has:
  `configurationProperties` first, `systemProperties` (always empty here; there are
  no JVM system properties), `systemEnvironment`, `random` (nothing in it),
  `applicationInfo` (`spring.application.pid` only, the real process id) and
  `defaultProperties` last. `Keys()` leaves out the environment, as the
  witness does.
- A property source made from a config file is named
  `Config resource '<file [path] | class path resource [path]>' via location '<as written>'`,
  with ` (document #n)` when the file has more than one non-empty document.

## Implemented

Property source precedence (command line, `SPRING_APPLICATION_JSON`, the
environment with Boot's relaxed names, config files, default properties);
`.properties` (including `#---` documents and `key[]=a,b` lists), `.yml` and
`.yaml` (multi-document, anchors and merge keys, SnakeYAML's YAML 1.1 scalar
rules, `!!str`/`!!int`/`!!float`/`!!bool`/`!!null`/`!!binary`);
`spring.config.activate.on-profile` with expressions; `spring.profiles.active`,
`default`, `include` and `group`; `spring.config.location`,
`additional-location` and `name` (from the command line, the environment,
JSON and default properties); `optional:`, `classpath:`, `file:`, bare paths,
the `*/` wildcard directory; placeholders as Spring 7 parses them (`${a:b}`,
nesting, `\` escapes, circular references, lenient inside the binder);
profile expressions; `Bind` with Boot's name matching.

## Not implemented

Each of these is an error naming the feature (`*UnsupportedError`) when a
configuration uses it, except where noted.

- `spring.config.import` in any form that is not empty: a value, a YAML list,
  `[0]` indexes, `SPRING_CONFIG_IMPORT_0`, a JSON array, in default properties,
  arguments, the environment, files and profile-specific files (an import in a
  document that does not apply is ignored, as Boot ignores it); `configtree:`
  locations in any property that names locations. Boot has no other
  location resolvers here, so an unknown scheme (`vault:`) is read as a file path.
- `${random.*}`: any file, argument, JSON or default value that contains one
  fails `Load`; one that only appears at a read (in an environment variable, or built
  from other placeholders) fails that `Lookup`/`Bind`; so does a read of any name that
  starts with `random.`. A `random` source is listed but is empty.
- XML properties files (`application.xml`).
- `spring.config.activate.on-cloud-platform`.
- YAML tags other than `!!str`, `!!int`, `!!float`, `!!bool`, `!!null`, `!!binary`,
  `!!map` and `!!seq`: `!!set`, `!!omap`, `!!pairs`, `!!timestamp` and
  custom tags are `*UnsupportedError` (Boot builds sets, ordered maps and dates from them;
  for an unknown tag Boot itself stops); and collections used as mapping keys.
- Wildcards other than a trailing `*/` of a `file:` directory; `classpath*:`.
- Not modelled, and not an error:
  - Boot's own memory of the last name it mapped. `Environment.getProperty` for a
    canonical name that has several spellings in one source (`a.bC` and `a.b-c`) can answer
    with a different spelling depending on which names were read before it
    (the one-name cache compares names relaxed); `Get` here answers by the
    rules alone: an exact spelling first, then the spelling a `java.util.HashSet`
    iterates first (lowest bucket, insertion order within a bucket). No fixture pins the
    history-dependent cases.
  - `{cipher}` values pass through unchanged, as in Boot without Spring Cloud.
  - JVM system properties (`-D`), the servlet
  and JNDI property sources, `spring.application.version` (needs a manifest),
  names of environment variables with characters other than letters, digits and
  `_` in `Bind` (they are still found by `Get`), the SnakeYAML anchors limit and
  other resource limits.
- Boot throws for a few more things (a duplicate YAML key, a location that names
  a file of an unknown extension and is not optional); those are errors from
  `Load` here too, with Go wording.

## Fixtures

`testdata/fixtures/<case>/` holds one case:

- `case.json`: the inputs that are not files (arguments, environment,
  default properties, the names to query, prefixes to bind, profile expressions);
- `work/`: the files in the application's working directory (`Args.Dir`);
- `classpath/`: the packaged resources (`Args.Classpath`);
- `expected.json`: what real Spring Boot 4.2 answered. Written by the recorder,
  never by hand;
- `command.txt`: the exact command and, for the direct recorder, the input it ran.

`TestFixtures` replays each case through `Load` and compares the profiles, the
source names and their keys, every enumerable property, the queries, the binds
and the profile expressions. Cases with `"unsupported"` in `case.json` are
inputs Spring accepts and this package must refuse; their answer is not
replayed. Cases whose expected file has an `"error"` are inputs on which Spring
stops; `Load` must fail too.

Two recorders produce the fixtures:

- **`testdata/recorder/Recorder.java`** (most cases) boots a bare
  `SpringApplication` (no web server, no beans) against the case's files, with
  the process environment set to exactly the case's `environ`, and writes the
  profiles, the sources, every enumerable name with its value, each queried name
  (value or exception), each binder map and each profile expression. It runs
  against the Spring jars in `BOOT-INF/lib` of the petclinic jar.
- **`jago witness`** (the four `petclinic-*` cases) boots the real
  spring-petclinic application and takes the profiles, sources and properties
  the witness reports. The recorder drops what exists only because it serves HTTP
  (`server.ports`, `servletConfigInitParams`, `servletContextInitParams`,
  `Management Server`, `local.server.port`, `local.management.port`). For
  those cases `classpath/` must equal the jar's packaged `application*.properties`;
  the recorder checks it.

The process id is the one value that differs on every run: the recording keeps
`<pid>` and the test compares against `os.Getpid()`.

### Re-recording

```
GOWORK=off go build -o bin/jago ./cmd/jago
work="$(scratch-root)/jago-config-rec"
GOWORK=off go run ./rt/config/testdata/recorder \
    -jar /path/to/spring-petclinic-4.0.0-SNAPSHOT.jar -jago bin/jago -work "$work" [case ...]
rm -rf "$work"
```

Run it from the repository root with a JDK 21 or later (`-java` names the
launcher). With no case names it regenerates every `expected.json` and
`command.txt`; `git diff` shows nothing when Spring and the inputs are
unchanged. To add a case, write `fixtures/<case>/case.json` and its
`work/` and `classpath/` files, then run the recorder for that case.

## Checks Boot makes that are easy to miss

- Profile names (in `active`, `default`, `include` and group members) may hold
  letters of any script, digits and `- _ . + @`; anything else, an empty name
  (`a,,b`, a trailing comma) or a leading `!` stops the application.
  An unresolvable placeholder in those properties stops it too; in
  `spring.config.name`, `location` and `on-profile` it stays as written.
- `spring.profiles.active|include|default` in a profile-specific file stops the
  application; `spring.profiles` (and `spring.profiles[0]`) stops it wherever it is set,
  command line and environment included.
- The properties that steer loading read placeholders: `spring.config.*` against the
  sources that exist before any file; the profile properties and `on-profile` against those
  and the documents that apply whatever the profile.
- An empty `spring.config.location=` means no locations; an empty `spring.config.name=` no
  file names; an empty `spring.profiles.default=` no default profile. `on-profile` may
  be a list; an empty value or empty list means "always", but an empty element
  (`' '`, `['']`, `','`) is an error.
- YAML more than 50 collections deep stops the application, as SnakeYAML's limit does;
  `%YAML` version directives are accepted and read with the 1.1 rules; `.properties` files accept
  `!---` as well as `#---`.

## Where the first implementation and Spring disagreed

Kept as cases. "First run" is the first time the Go code met the fixtures
(17 of 108 cases failed); the later rows are cases added after it passed, to
look for more.

| Case | What the first implementation did | What Spring does |
|---|---|---|
| `classpath-basic` and 13 more (`placeholders-*`, `petclinic-*`, `properties-syntax`, `sub-placeholders`) | read `${a}` as a placeholder whose name is itself a placeholder, so no `${...}` resolved | a placeholder with no placeholder inside is one simple part |
| `yaml-doc-separators`, `yaml-empty-file` | an empty or comment-only YAML document became a key `document` | such documents are dropped, and not counted in `(document #n)` |
| `unsupported-wildcard-location` (now `config-location-wildcard`) | refused a `*/` location by my own case flag | Boot supports it (it is a default location) |
| `json-types-and-precedence` | members of `SPRING_APPLICATION_JSON` in map order, so `{"q":{"r":1},"q.r":3}` gave 1 | document order; the later member wins |
| `location-order-and-forms` | split and trimmed `spring.config.location[1]` | an indexed element is one location, untrimmed; the stray space makes it a missing file |
| `lookup-name-shapes` | `a.-b` equals `a.b` | `-b` is a longer element than `b`: uniform elements compare by length first |
| `properties-syntax-edges` | `list[]=a,b,c` was one key `list[]` | it is `list[0]`, `list[1]`, `list[2]` |
| `yaml-structure-edges`, `yaml-unsupported-tags` | a `~` key was `[]`; `!!int '0x10'` stayed text; `!!binary` was an error; `""` key found | `[null]`; 16; the bytes as `104,105`; the empty name is never found |
| `properties-bom-and-blank` | stripped the UTF-8 byte order mark | keeps the bytes as part of the first key (they still match `a` by the relaxed comparison) |
| `matrix-names-profiles-locations` | location by location, each with its tiers | tier by tier within a `;` group (see "File order") |
| `config-location-unknown-extension` | an existing `x.cfg` named as a location was an unsupported-feature error | an optional location of that kind finds nothing, without error; a required one fails |

After the first independent review (53 cases in `fixtures/rev-*`, 23 of
which failed), each finding became a fixture and its siblings were swept:

| Finding | What was wrong | Pinned by |
|---|---|---|
| C1 panic on `_`, `___`, `-_`, `0x_`, `0b_`, `0_` | the float pattern matched `_`, `yamlFloat` indexed an empty string; int patterns took no digit | `rev-19-yaml-underscore-scalars`, `yaml-scalar-boundaries`, `yaml-scalar-boundaries-2`, `error-yaml-float-*`; `TestInputsNeverPanic` |
| C2 `spring.config.import` as a list, indexed, JSON array, env index | only the scalar name was looked at | `rev-01..04`, `rev-49`, `unsupported-config-import-*`, `config-import-*` (empty and inactive forms Boot accepts) |
| C3 tags on mappings and sequences | only scalars were checked | `rev-05`, `rev-06`, `rev-40`, `yaml-tag-*` |
| H1 placeholders in bootstrap properties | read raw | `rev-14..16`, `rev-44`, `bootstrap-placeholder-*`, `*-placeholder-unresolvable*` |
| H2 `on-profile` list and empty value | scalar only; empty meant "never" | `rev-30`, `on-profile-shape-*`, `on-profile-indexed-*` |
| H3 `!---` | not a divider | `rev-21`, `rev-41`, `properties-divider-*` |
| H4 `08`, `09`, `-08`, `+09`, `008`, `018` | read as floats | `rev-18`, `rev-47`, `yaml-scalar-boundaries*` |
| H5 `spring.config.location=` | fell back to the defaults | `rev-46`, `config-location-empty-*`, `config-name-empty` |
| H6 `spring.profiles.default` in a profile file | not refused | `rev-32a`, `profile-default-in-on-profile-profile-file` |
| M1 group names with brackets or dots | dropped | `rev-29`, `profile-group-bracketed-names`, `profile-group-yaml-bracket-key` |
| M2 surrogate pair in a `.properties` key | two U+FFFD | `rev-22`, `properties-key-surrogates-and-escapes` |
| M3 collection YAML key | plain error | `rev-08` (now `*UnsupportedError`) |
| M4 `Bind("")` | rejected | `TestBindEmptyPrefixBindsEverything` (Boot binds JVM system properties too, so no fixture) |
| L1 mixed `1`/`'1'` YAML keys | Boot's answer depends on read order | `rev-20` replays the enumeration and the bind only |

Findings from reading the first recordings, before any Go existed, that
changed the design: `getProperty` is relaxed for canonical names; `Bind` keys
are the source's own spelling; `include` comes before `active`; properties files
are ISO-8859-1; the `applicationInfo` source and a leading
`configurationProperties` exist; a profile document's position is its
file's, and `(document #n)` counts non-empty documents only; the profile
expression grammar rejects `&dev`, `dev &` and `a b` but accepts `a && b`.

## Checks

```
GOWORK=off go vet ./rt/config/... && GOWORK=off go test ./rt/config/...
GOWORK=off go vet ./rt/config/testdata/recorder
```

`go vet ./rt/config/...` does not look into `testdata/`, so the recorder is
vetted by its own command.
