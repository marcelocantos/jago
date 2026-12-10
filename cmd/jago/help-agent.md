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

`jago sweep <app.jar>` lists every point where code can enter or be
chosen by name: JVM dynamic primitives in kept code, references from
kept code into replaced frameworks (each resolved by a pack or open),
and classes that take part in the framework's definition phase or
extend it. Output is JSON, sorted, byte-identical between runs.

`jago witness -work DIR -config NAME -o FACTS <app.jar> [spring args]`
boots the real application once per reference configuration and records
what Spring decided, with the MVC, JSON and validation dumps and the
jar's SHA-256. Its facts are an input of `jago build`.

`jago build [-provisional] <jago.yaml>` runs every stage of
docs/design/generator.md. It exits 3 with the plan (every open
question, structured) when a decision point has no answer, and writes
no Go then. `-provisional` honours replacement and assertion decisions
that have no accepted oracle evidence and says so in the output and at
startup; never present such a build as accepted.

`jago hybrid -go BIN -jar APP.jar -- [spring args]` runs the Java
service on an internal port and the generated binary in front of it:
one command line for an oracle stand.

`jago wiringcheck <jago.yaml> <facts.json>...` compares the guarded
wiring's registered beans with Spring's for each witness boot (T8).
