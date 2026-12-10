# Agent rules for jago

jago converts Spring Boot applications to Go. Read
[docs/design/principles.md](docs/design/principles.md) before any design
or implementation work; it governs where it differs from the research.

## Rules

- **The original JVM is the only authority.** A result counts when the
  oracle compares it with a recorded Java run. Agreement between two
  generated outputs is not evidence.
- **Makers never grade their own work.** The agent that writes a pack, a
  rule, a replacement or a decision does not accept it. Reviews go to a
  different model.
- **Default-deny.** Anything the transpiler does not positively
  recognise is a reported decision point, never a guess.
- **Generated output is never edited by hand.** A defect in the output
  is a defect in the transpiler, a pack or a decision.
- **Judgement goes in the decisions file**, as data the deterministic
  layer consumes.
- **Report evidence with its kind**: measured, sourced, recalled or
  judgement. Name the cases, not only the counts.
- **Reference corpora and held-out cases are frozen** once created. A
  change to them is its own commit with the reason.

## Implementation language

Go is the default, in keeping with the language jago targets (owner,
10 December 2026). It is a default, not an edict: where there is a
choice, write Go; use Java where it makes sense, which so far means
code that runs inside a JVM (the javac export plugin, the Spring
witness, the Spring applications fixtures are recorded from).

## Running Java

Unlike gouml, agents here may run Java: the product is built on
observing real Spring. Run builds and boots of third-party applications
under the directory `scratch-root` prints, with a private Maven or
Gradle cache inside the task directory, and remove it when done.

## Delivery

Local commits on `master`. No push, pull request or release without an
explicit request.
