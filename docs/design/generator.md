# The build pipeline and generators: contract

Written by the architect for the maker of `internal/build`,
`internal/gen` and the `jago build` command. It fixes the decisions
that are the architect's; everything else is the maker's, recorded in
`internal/gen/DECISIONS.md`. Sources: [principles.md](principles.md)
sections 2 to 5, [encoding.md](encoding.md),
[runtime-packs.md](runtime-packs.md), and each pack's "For the
generator" section.

## What a build is

`jago build <jago.yaml>` is a pure function of the manifest's inputs
(the built jar, the source roots and compile class path, the reference
configurations, the witness facts, the decisions file) and the
transpiler version. Two builds from the same inputs write
byte-identical output. Nothing is decided by editing output.

Stages, each failing loudly:

1. **Plan** (`internal/build.MakePlan`, exists). Every operation is
   analysed (`internal/closure`). One that closes takes the Go lane;
   one that does not is a question, answered in the decisions file or
   the build stops with the questions and writes no Go.
2. **Region.** For each reference configuration, build the
   configuration environment with `rt/config` from the jar's packaged
   resources and the configuration's arguments, environment and files,
   and evaluate the whole candidate universe
   (`spring.Index.Candidates`, `rt/wiring`). Bean sources that no
   reference configuration registers are *inactive*
   (`closure.Analysis.SetInactive`) and the plan is recomputed: their
   code belongs to no operation, and the binary refuses a
   configuration that would register one of them. A condition class
   with no Go implementation that is reached here is a question
   (kind `assertion`, pre-filled with what the witness boot observed
   for each reference configuration).
3. **Wiring** (`internal/gen.PlanWiring`, exists) for the converted
   operations, and the classification of every key its guards consult
   (`WiringPlan.Region`, exists). A reference configuration outside
   the region fails the build.
4. **Translate** (`internal/translate`) exactly the closure of the
   converted operations, with the advised methods named. Any
   diagnostic inside a converted operation's closure means the
   operation did not really close: it is reported as a blocker and the
   operation goes back to stage 1 as a question. A build never emits
   Go with a stub inside a converted operation.
5. **Generate** `main.go`, the wiring, the routes and adapters, the
   advice chain, the proxies for advised methods, the JSON
   descriptors, and `REGION.md`.
6. **Check.** The output is compiled (`translate.CheckBuild` or
   `go build`); a compile error is a build failure naming the
   generator or model entry at fault, never something to fix in the
   output.

## Decisions fixed here

- **Unconverted operations stay on Java behind the Go binary.** The Go
  binary listens where the service listened and reverse-proxies every
  request that is not a converted operation to the Java service
  (`rt/web`'s upstream), unchanged. The upstream address is
  configuration (`jago.upstream.url`); with every operation converted
  there is none.
- **Witness facts are an input, not a step.** `jago witness` writes one
  facts file per reference configuration into the manifest's `facts`
  directory; `jago build` reads them and fails if one is missing or
  was made from a different jar (record the jar's SHA-256 in the
  facts). The MVC, Jackson and validation dumps the web and JSON packs
  need are part of the facts.
- **Guards are emitted unless the region is one point.** The wiring is
  the ordered candidate list with guards, evaluated at startup. When
  the decisions file fixes the region to a single reference
  configuration, guards are evaluated at build time and the wiring is
  straight constructor calls; the binary then checks at startup that
  every key the guards consulted has the value it had, and refuses
  otherwise.
- **Refusal at startup names the key.** A configuration outside the
  region (a bean selected that Go does not implement, an inactive
  bean that would register, a constrained key outside its set, a pack
  refusing a key) stops the binary before it listens, naming the key
  or bean and the allowed set.
- **`--jago.beans`** prints the registered candidate names, sorted,
  one per line, and exits: what the wiring check compares with
  Spring's own list.
- **Frameworks that serve only their own endpoints.** A bean whose
  product only such a framework consumes (an OpenAPI description, a
  JMX export) is not cross-cutting for other operations. The catalogue
  lists these families under `self_contained`; a bean method whose
  product type belongs to one is left out of the closure of operations
  that framework does not serve. This is a judgement about each family
  and is recorded as such.
- **Annotations that act only through a framework that is absent.**
  JPA mapping annotations on a class do nothing unless a JPA provider
  bean is registered; Swagger annotations do nothing at request time;
  MapStruct and Lombok annotations are compile-time. They are modelled
  as consumed by nobody. The JPA case is sound only because a JPA
  provider bean, if a configuration registers one, has no Go
  implementation and stops the binary.
- **Logging is not compared by the oracle.** `slf4j` calls map to a
  small `rt/log` that writes Boot's default console pattern. It is a
  stand-in until the logging accommodation of 🎯T14; say so in
  `REGION.md`.
- **The decisions file is the only place judgement goes.** The maker
  may add decisions of the risk-free kinds (`keep-on-java`,
  `constrain`, `lower-lane`) as the proposing agent. An `assertion` or
  `replacement` is honoured only with a passed oracle report and a
  reviewer other than its author; until then the build refuses it,
  unless run with `-provisional`, which marks the output and the
  binary's startup banner as provisional.

## Decisions fixed after the first review

The first independent review
([../reviews/gen-review.md](../reviews/gen-review.md)) found that
neither 🎯T8 nor 🎯T9 could be marked achieved. These rulings answer
its findings; they bind the maker as the section above does.

- **Build identity.** A build has an identity: the SHA-256 of the
  transpiler version, the running converter's digest, the embedded
  packs and runtime sources, the jar's hash, the source roots' content,
  each compile class-path entry's file name and content hash (not its
  path), the reference configurations, the facts files and the
  decisions file with every `evidence` entry removed. `jago build`
  prints it, `REGION.md` carries it, and the binary answers
  `--jago.identity` with it. Adding evidence does not change it; any
  other change does.
  - The converter's digest describes the running binary, not a
    checkout beside it: the Go toolchain, the dependency versions, and
    every source and embedded file `cmd/jago` is compiled from, taken
    at compile time (`jago.ConverterSources`, `rt.Sources`; tests and
    testdata excluded). `TestConverterSourcesCoverTheBinary` holds that
    list to `go list -deps ./cmd/jago`;
    `TestEditedConverterHasAnotherBuildIdentity` edits one file at a
    time, builds `jago` and compares the identities. A commit that
    changes no such file leaves the identity alone.
  - An input that cannot be read stops the build, by name. A compile
    class-path entry is an absolute path to a jar or a class directory
    that is there; relative and missing entries and wildcards are
    refused.
  - The inputs are resolved once. The identity is computed from that
    set, javac is handed its class path and source files, and one
    traversal (`frontend.Walk`, which follows symbolic links) lists a
    tree for both. After the reference configurations are loaded, and
    again after javac, every path is read again; if a file was added,
    removed or written since the identity was computed (by hash, size,
    inode, modification and change time, so changed and put back
    counts), the build stops and names it.
  - **javac and the loaders read only what was resolved and hashed, in
    the order recorded.** What cannot be held to that is refused.
    - The class path is recorded as javac builds it: each entry followed
      at once by what its jar's `Class-Path` manifest header names, and
      by what those name, so a manifest can place a jar ahead of one
      listed earlier; a file already there is passed over, and a name
      that leads nowhere is recorded as absent in its place. javac
      reports the class path it searched, and the conversion stops if it
      is not this one.
    - javac has no source path to search: `-sourcepath` and its working
      directory are an empty directory, with `-implicit:none`, and it is
      given the hashed source files by name. It does not take a `.java`
      found on the class path, however new.
    - A `lombok.config` above a source root is recorded with that root.
    - The export plugin is first on javac's class path and is compiled
      anew for every conversion.
    - A reference configuration may read only configuration files that
      were hashed: those under its `dir`, outside the build's output and
      work directories.
    - A class-path entry, or a path a processor option names, that holds
      the output or work directory or is inside one is refused: those
      are not hashed.
  - `javac_args` is default-deny (`frontend.CheckJavacArgs`): flags that
    bring in no input are accepted, and anything else (`-processorpath`,
    module, source and boot paths, argument files, extra sources, `-J`,
    `-Xplugin`, `-d`) is refused by name. A processor option is accepted
    only from a table that says whether its value names files (MapStruct's
    options, which do not; Spring Boot's `additionalMetadataLocations`,
    comma-separated absolute paths, hashed in full). Another processor's
    option is added to the table before it can be used. Also refused:
    `JDK_JAVAC_OPTIONS`, `JAVA_TOOL_OPTIONS` and `_JAVA_OPTIONS` in the
    environment, and a `lombok.config` with an `import`.
  - Not covered: the JDK that runs `javac` and the Go toolchain on
    `PATH` that compiles the output (the one that compiled `jago` is
    covered), and the host platform. An annotation processor that opens a
    file by a path of its own choosing is not held by any of this. A
    symbolic link in a *parent* directory of an input that is pointed
    elsewhere and put back while the build runs is not noticed: each
    input's own link and file are stamped, the directories on the way to
    it are not.
- **Evidence covers the decision and the build.** An `assertion` or
  `replacement` is honoured only when its evidence names a report
  that (a) hashes to the recorded value, (b) passed with no failure
  and no error, (c) was accepted by a reviewer other than the
  decision's author, (d) judged this build: the report's candidate
  identity equals the build identity (until the oracle records the
  candidate's identity itself, the evidence entry states it, and
  `REGION.md` says the identity was stated by the reviewer and not
  recorded by the oracle), and (e) covers the decision: it has at
  least one passed case for every converted operation the decision
  can affect (the operation itself for an operation-level decision;
  for a condition or a bean, every converted operation whose wiring
  consults it). A report about another application, another build or
  other operations honours nothing.
- **Every decision is tied to code.** A `constrain` decision's
  fingerprint covers the guards and the code that read the key; a
  wrong or empty fingerprint voids it like any other. An assertion
  about a condition class must carry the keys the condition reads,
  derived by the build from the condition's code, not typed by its
  author; a condition whose reads cannot be derived takes no
  assertion at all, only `keep-on-java` for the operations it guards.
- **The kinds a question offers are the kinds the build honours.** A
  question lists a kind only if answering with it works. `lower-lane`
  for an operation is implemented or not offered.
- **Definition-phase participants are decision points.** Code that
  registers beans, filters or mappings programmatically (an
  `ImportBeanDefinitionRegistrar`, a `BeanDefinitionRegistryPostProcessor`,
  a `BeanFactoryPostProcessor`, a `ServletContextInitializer`, a
  `FilterRegistrationBean`, an import selector) and is active in a
  reference configuration is either modelled (its effect is data in a
  pack, checked against the witness) or a question. It is never
  skipped. The same holds for a condition on a bean type that an
  unfollowed selector or registrar may supply: its outcome is not
  decidable from the static universe and must not be "no".
- **The wiring check compares what T8 says.** For each configuration:
  every bean Spring registered that is an application bean or a
  framework bean some pack models, against every bean the Go wiring
  registers, by name, type and the factory that made it. A bean on
  one side only, or the same name with another type or factory, is a
  difference. The check runs the startup region check first, so a
  configuration outside the region is refused, not compared. The
  in-process form is a convenience; the form that counts runs the
  built binary.
- **A refusal names what to change.** Refusing an inactive bean names
  the keys whose values would register it and the values the region
  allows, wherever the guards make that derivable.
- **The whole output is reproducible**, the compiled binary included
  (`-trimpath`, no VCS stamping, a fixed build environment).
- **A question shows everything observed**: every blocker of an
  operation, and for a condition the keys it reads.

## What the output says about itself

`REGION.md` in the output states: the transpiler version and the
inputs' hashes; each operation and its lane, with the first blocker of
those on Java; the decision count by kind; every key the wiring
consults with its state (free, constrained, fixed), allowed set and
reference values; assertions in force; what the binary refuses; and
the known gaps of the packs it links (each pack's "not implemented"
list, by reference).
