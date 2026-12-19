# jago

A transpiler from Spring Boot applications to Go.

```sh
brew install marcelocantos/tap/jago
```

`jago try` assesses a built Spring Boot jar offline. It needs no JDK
and makes no network calls. See [docs/install.md](docs/install.md).

A Spring property (a Temporal namespace, a worker package) can be
replaced by the environment, the command line, `SPRING_APPLICATION_JSON`
or a file outside the jar, so a literal in the jar decides nothing by
itself. `jago try` decides such a property only against a reference
configuration you give it with `--config-dir` (required; an empty
directory means "no other files"), `--config-arg`, `--config-env` and
`--config-sysprop` (`java -D`); without one it names the property and
quotes the packaged value.

The assessment assumes Spring Boot's standard launcher and the
framework providers it models. Anything registered or configured
beyond that comes out unconfirmed rather than converting. JPA read
support is not in this release.

## The idea

A Spring Boot application is a small amount of application code on top
of a very large framework, joined by a narrow, declarative seam. In the
one app measured so far, the app is 35 of 19,802 loaded classes and its
code references 82 framework types.

jago does not translate the framework. It converts Spring's abstractions
at their own level onto a Go runtime, translates the application's own
code faithfully, and holds the result to an oracle that compares it with
the original running on the JVM.

- **Input**: the built application, reference configurations that must
  work, and a per-app decisions file. Configuration is not baked in.
- **Output**: a Go codebase and an explicit statement of the
  configurations it supports.
- **Unit of migration**: the operation. One entry point with its
  transaction and effects converts whole or stays on Java whole.
- **Judgement**: a deterministic sweep finds every point the transpiler
  cannot resolve; the answers are recorded as data.

## Documents

| Document | What it is |
|---|---|
| [docs/design/principles.md](docs/design/principles.md) | The current design position. Governs where documents differ |
| [docs/research/strategy.md](docs/research/strategy.md) | Feasibility assessment and strategy, with 28 strategies evaluated |
| [docs/research/measurements.md](docs/research/measurements.md) | What was measured on PetClinic and on gouml's transpiler |
| [docs/research/prior-art.md](docs/research/prior-art.md) | Java→Go and Java→other translators, large mechanical ports, LLM translation results |
| [docs/research/spring-closed-world.md](docs/research/spring-closed-world.md) | What Spring AOT, Spring Data AOT, Quarkus and others resolve ahead of time |
| [docs/research/go-target-and-demand.md](docs/research/go-target-and-demand.md) | Go equivalents, published migrations, vendors, Go runtime facts |
| [docs/research/red-team-review.md](docs/research/red-team-review.md) | Independent review that corrected the first strategy draft |

## Plan

The plan is the set of targets in `bullseye.yaml`. Four can start now;
the rest wait on them.

| Target | Desired state | Waits on |
|---|---|---|
| 🎯T2 | The oracle replays a recorded JVM run against a second implementation and names every difference | |
| 🎯T3 | A frozen corpus of open-source Spring Boot services exists, with whole families held out | |
| 🎯T4 | The decision-point sweep lists every point where code can enter or be chosen by name | |
| 🎯T5 | jago reads a built app into a fully typed model of its own code | |
| 🎯T6 | The oracle detects seeded defects it was not told about | 🎯T2 |
| 🎯T7 | The census reports what stands between each corpus service and conversion. This is the main kill test | 🎯T3, 🎯T4 |
| 🎯T8 | Generated Go wiring registers the same beans as Spring under every reference configuration | 🎯T5 |
| 🎯T9 | Every open decision point is answered in the decisions file, and the pipeline is a pure function of it | 🎯T4 |
| 🎯T10 | One JDBC write, one rollback and one denied request run in Go and pass the oracle | 🎯T2, 🎯T6, 🎯T8, 🎯T9 |
| 🎯T11 | The pipeline follows a Java codebase that is still changing | 🎯T10 |
| 🎯T1 | First milestone: a held-out service's write operation runs in Go, survives an induced failure and is owned by a Go engineer while the rest ships on Java | 🎯T7, 🎯T10, 🎯T11 |

Deliberately not planned yet: a general JPA persistence runtime, a broad
bytecode lane and translation of a JDK class library. Each is taken up
only if the census shows it unlocks whole services.

## Origin

jago grew out of [gouml](https://github.com/marcelocantos/gouml), a Go
port of PlantUML produced by mechanical Java-to-Go transpilation. Its
encoding of Java semantics and its parity discipline carry over. Its
front end and hand-written JDK table do not.

## Licence

Apache 2.0.
