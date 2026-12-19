# jago: guide for coding agents

jago converts Spring Boot applications to Go. Read AGENTS.md and
docs/design/principles.md in the repository before changing it.

- The original JVM is the only authority. Never accept converted code
  on the strength of another generated output.
- Never edit generated Go. A defect in it is a defect in the
  transpiler, a pack, or the app's decisions file.
- Anything the tool does not recognise is reported, not guessed. When
  a build stops with a question, the answer goes in the decisions file.

## Commands

`jago try <app.jar>` assesses one Spring Boot executable jar offline.
It writes a versioned report (JSON with `-json` or `-o`, text otherwise):
every discovered operation, whether its static closure would convert,
the first blocker and the rest with class and line, blockers shared
by more than one operation, and unknowns (configuration-dependent,
scheduled, and routes registered in code). Closure claims are labelled
static. Unconfirmed operations have neither a positive closure claim
nor a negative conversion verdict. Only the default Spring Boot
component scan is attested. `jago ops` and `jago closure` expose
unchecked diagnostics. The default assessment does not run the
project and does not use the network. A source checkout or a thin jar is an incomplete analysis,
with the Maven and Gradle commands that produce the executable jar,
and is not reported as zero operations. `--build` opts in to running
that build. The report's `version` is 1; add fields, do not rename them.

A Spring property (a context path, a Temporal namespace, a worker
list) is decided only against the configuration the application
starts with: `--config-dir DIR` (required with any other `--config-*`
flag; an empty directory means no files outside the jar),
`--config-arg ARG`, `--config-env KEY=VALUE` and `--config-sysprop
KEY=VALUE` (for `java -D`), each repeatable. Without them a run with
routes reports `incomplete`: one configuration gap names the
properties and how many operations wait on each. jago cannot see the
`java` command line; the report states that it assumes no other `-D`.

`jago sweep <app.jar>` lists every point where code can enter or be
chosen by name: JVM dynamic primitives in kept code, references from
kept code into replaced frameworks (each resolved by a pack or open),
and classes that take part in the framework's definition phase or
extend it. Output is JSON, sorted, byte-identical between runs.

Add `-facts FACTS` once per boot to include classes found only by
Spring. For each boot, `lifecycle` compares the init and destroy
registrations on application and kept library classes with the
participant list. Check `problems` and `unresolved_hosts` before
interpreting matches. Older recordings lack this evidence. The
`unconfirmed` list gives each static role or factory phase and method
that this boot did not confirm. Another configuration may install it.
The witness can confirm a proxy's single target when it sees that same
object before and after initialization. A wrapper-only interface, an
unverified proxy target or a missing annotation identity stays
`uncertain`. The summary groups those rows by `uncertain_by_reason`.
Registrations alone cannot tell you whether a method ran. Use `-summary`
for counts per boot. By default a comparison writes its findings and
exits successfully. Add `-strict-lifecycle` to fail after reporting
mismatches, uncertain rows, missing evidence or unresolved hosts.
Unconfirmed static rows remain informational.

`scheduled_methods` lists static callback candidates by host, method
and JVM descriptor. With `-facts`, `scheduled` compares each boot's
registrations from Spring's scheduling processors and registrars.
Two triggers on one method give two observed rows and one static
method. A disabled schedule can remain unconfirmed. The comparison
covers method registration only, without asserting trigger timing or
execution. `runnables` counts anonymous and hidden synthetic callbacks
(including method references) separately. These rows never confirm a
method. Custom holders and other opaque callbacks appear in `problems`.
Unconfirmed methods remain listed even on a partial boot. The snapshot
covers existing singleton holders, excluding prototype and uncreated
lazy holders.
Use `-strict-scheduled` to fail after reporting missing evidence,
unresolved hosts or mismatches. Older facts require a fresh boot.

`jago witness -work DIR -config NAME -o FACTS <app.jar> [spring args]`
boots the real application once per reference configuration and records
what Spring decided, with the MVC, JSON and validation dumps and the
jar's SHA-256. Its facts are an input of `jago build`.

`jago build [-provisional] [-inputs DIR] <jago.yaml>` runs every stage
of docs/design/generator.md and prints the build identity. It exits 3
with the plan (every open question, structured: site, what was
observed, the kinds the build honours here and why, the fingerprint,
the operations a decision can affect) when a decision point has no
answer, and writes no Go then. A replacement or assertion is honoured
only with an oracle report of this build (its identity) that has a
passed case for every operation the decision can affect, accepted by a
reviewer other than its author (internal/gen/DECISIONS.md G19).
`-provisional` honours them without that and says so in the plan, the
output and at startup; never present such a build as accepted. `jago
plan` prints the same plan without translating; `jago decide -refresh`
re-records voided risk-free decisions with their new fingerprints.
`-inputs DIR` sets `JAGO_INPUTS`, the root a manifest's
`${JAGO_INPUTS}` paths name. The manifest's `classpath_file` lists
absolute paths of jars and class directories that are there; a relative,
missing or unreadable entry, or a wildcard, stops the build. Annotation
processors go in `classpath_file`. javac searches the class path for
classes only, in the order the identity records (a jar's manifest
`Class-Path` entries right after the jar), and never compiles a `.java`
it finds there. `javac_args` takes flags that bring in no input and the
processor options jago knows (MapStruct's, and Spring Boot's
`additionalMetadataLocations`, whose paths must be absolute and exist);
anything else, such as `-processorpath`, `-sourcepath`, `@file` or
another processor's option, is refused by name, as are
`JDK_JAVAC_OPTIONS`, `JAVA_TOOL_OPTIONS` and `_JAVA_OPTIONS`. No
class-path entry or option path may overlap the output or work
directory. A reference configuration may read configuration files only
under its `dir` and outside those two. An input that changes while the
build runs stops it, named: run it again once nothing is writing the
inputs. The build
identity covers the running `jago` binary, so evidence recorded with one
build of `jago` does not carry to another built from other sources.

`jago hybrid -go BIN -jar APP.jar -- [spring args]` runs the Java
service on an internal port and the generated binary in front of it:
one command line for an oracle stand. Add
`--jago.served-by-header=true` to the Spring arguments of a replay to
have converted handlers set `X-Jago-Handler` (list it in the suite's
`ignoreResponseHeaders`); without it no such header is sent.

`jago wiringcheck [-bin BINARY] <jago.yaml> <facts.json>...` compares
the beans the Go wiring registers with Spring's for each witness boot
(T8): every application bean and every pack-modelled framework bean, by
name, type and factory. With `-bin` it runs the built binary's
`--jago.beans` (the form that counts; a configuration the binary refuses
is reported as refused). `jago candidates <app.jar> <facts.json>`
compares the whole candidate universe, with the modelled
definition-phase participants, against a witness boot.
