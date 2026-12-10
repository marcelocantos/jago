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

## What the output says about itself

`REGION.md` in the output states: the transpiler version and the
inputs' hashes; each operation and its lane, with the first blocker of
those on Java; the decision count by kind; every key the wiring
consults with its state (free, constrained, fixed), allowed set and
reference values; assertions in force; what the binary refuses; and
the known gaps of the packs it links (each pack's "not implemented"
list, by reference).
