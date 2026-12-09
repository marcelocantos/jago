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
