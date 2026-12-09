# Judgement calls

Calls made during the first autonomous build pass (started 10 December
2026) without consulting the owner, for review afterwards. Newest last.
Each entry: the question, the choice, the alternatives, why, and what it
costs to reverse. Deviations from
[design/principles.md](design/principles.md) and changes to targets are
marked **DEVIATION** and **TARGET CHANGE**.

## J1. Roles, and which model holds each

**Question.** The rules say makers never grade their own work, the
oracle is not edited by anyone building a converter, corpora are chosen
by someone other than the maker, and reviews go to a different model.
Who is who in a pass run by one orchestrating agent?

**Choice.** Fixed roles, recorded in [roles.md](roles.md):

- Converter maker and architect: the orchestrator (Claude Fable 5.2),
  with Claude Sonnet 5.5 delegates for bounded pieces.
- Oracle maker: a Claude Opus 5.5 delegate. The orchestrator writes the
  contract ([design/oracle.md](design/oracle.md)) and never edits
  `oracle/`.
- Clerk (corpus selection, held-out split, reference recordings): a
  Grok 4.7 delegate.
- Defect seeder for 🎯T6, and reviewers who accept targets: Grok 4.7 or
  Gemini 4, never the model that made the piece under review.

**Alternatives.** Astra (Codex) for reviews, as the routing table
prefers: the Codex weekly window had 4% left. One model for everything
with "fresh context" as the separation: weaker than a different model.

**Why.** Opus and Fable are different models but the same vendor; the
reviewers and the clerk are a different vendor, which is where
independence matters most.

**Reversal cost.** Low. Roles are a document; pieces can be re-reviewed
by another model at any time.

## J2. Corpus selection is delegated with a written rule

**Question.** 🎯T3 needs a frozen corpus chosen before any pack exists,
with held-out families no maker reads.

**Choice.** The orchestrator wrote
[../corpus/selection-rule.md](../corpus/selection-rule.md) before any
converter code existed and has not looked at candidate services. The
clerk applies it, verifies build and boot, and assigns the held-out
split by a hash rule so nobody picks which families are held out. Notes
on held-out services live in `corpus/sealed/`, which makers do not open.

**Alternatives.** The orchestrator picks the corpus (maker choosing its
own judge). A random GitHub sample with no strata (likely to contain no
JDBC write behind an access rule, making 🎯T10 and 🎯T1 untestable).

**Reversal cost.** Medium. A corpus change is its own commit with a
reason; results measured on the old corpus would need re-running.

## J3. The oracle is proven on a purpose-built fixture service

**Question.** 🎯T2 and 🎯T6 speak of "a pinned service" that exercises
HTTP, SQL, transactions, messages, outbound calls and tenants. No
open-source service is likely to exercise all of them with explicit
SQL.

**Choice.** The oracle maker writes a small Spring Boot service
(`oracle/fixture/ledger`) that exercises every channel, and the oracle
is proven on it (two-control noise, replay, seeded defects). The corpus
pilot is recorded and replayed with the same oracle for 🎯T10. The
fixture is not part of the corpus and no converter is built against it.

**Alternatives.** Use only the corpus pilot (the message, tenant and
outbound channels would have no evidence). Search longer for a real
service with everything (cost unknown, probably fruitless).

**Why.** The oracle's sensitivity claim needs every channel exercised.
A fixture written by the oracle's maker is weaker than a third-party
service, which is why the seeded defects come from a different party
and survivors are published.

**Reversal cost.** Low. The oracle takes any service through a suite
file.

## J4. SQL and transactions are observed on the wire

**Question.** How does one recorder observe SQL, bindings and
transaction boundaries identically for a JVM and a Go binary?

**Choice.** A PostgreSQL wire-protocol proxy between the application
and the database. HTTP is observed by the driver, messages by reading
the broker, outbound calls by stub servers, state by dumping tables.

**Alternatives.** A JDBC wrapper (p6spy, datasource-proxy) on the Java
side and a pgx tracer on the Go side: two recorders, and the Go one
would live inside the thing being judged. Postgres statement logging:
loses bindings' types and connection-level transaction state.

**Why.** One recorder, outside both implementations, so the maker of
the Go side cannot influence what is recorded.

**Reversal cost.** Medium. Ties the oracle to PostgreSQL; another
database needs another proxy.
