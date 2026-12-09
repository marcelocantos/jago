# Corpus selection rule

Written 10 December 2026 by the converter architect, before any pack,
rule or converter existed, and before looking at any candidate. Applied
by the clerk. Once `corpus.yaml` is committed the corpus is frozen: a
change is its own commit stating the reason.

## What is eligible

A public GitHub repository is eligible when all of these hold:

1. It contains a Spring Boot service that serves HTTP through Spring MVC
   (servlet). WebFlux-only services are out of scope and are not listed.
2. Its application code is Java. A Kotlin or mixed service is recorded
   as excluded with that reason, not silently skipped.
3. It builds with Maven or Gradle from a pinned revision.
4. It is a service someone wrote to do something (an application, a
   backend, a reference or sample application with real endpoints and
   persistence), not a one-file tutorial snippet. As a floor: at least
   8 application classes and at least one endpoint that writes.
5. It has at least 15 GitHub stars, or belongs to a recognised
   organisation (spring-projects, spring-petclinic, a company, a
   foundation). This keeps out throwaway repositories; it is a floor,
   not a ranking.

## Strata

The corpus has 14 to 18 services and must contain:

- Boot major versions: at least 4 services each on Boot 2 and Boot 3,
  and at least 3 on Boot 4 (as many as can be found if fewer exist).
- Features, each present in at least 3 services: explicit SQL through
  Spring JDBC (`JdbcTemplate`, `NamedParameterJdbcTemplate`,
  `JdbcClient`) or Spring Data JDBC; JPA writes; Spring Security;
  messaging (Kafka, RabbitMQ or JMS).
- `spring-projects/spring-petclinic` at its current main, because the
  measurements so far are from it.

Within a stratum take candidates in descending order of stars and
accept the first that are eligible, build and boot. Record every
candidate considered and why it was accepted or rejected in
`corpus/considered.md`.

## Families

A family is every service that shares an origin: one repository, forks
and variants of one sample (all PetClinic variants are one family), or
one author's set of sibling repositories. At most 2 services per
family, except that one multi-service repository may contribute up to 3.

## The pilot and the held-out split

Call a service a *JDBC-write candidate* when it is a single deployable
MVC service with explicit SQL through Spring JDBC, at least one
`@Transactional` (or `TransactionTemplate`) write, at least one access
rule enforced by Spring Security, a REST/JSON interface, PostgreSQL as
its database or a database choice that is configuration only, and at
least 40 commits touching its main sources.

The corpus must contain at least 3 families with a JDBC-write
candidate. Order those families by the SHA-256 of the family name
(lower-case, UTF-8), ascending:

- the first is the **pilot family** and is not held out;
- the second is **held out** and supplies the service for 🎯T1;
- the rest follow the general rule below.

Every other family is ordered by the same hash; every third family in
that order (the 3rd, 6th, ...) is held out. Whole families are held
out, never single services. PetClinic's family is never held out
(makers have already seen it); skip it when counting.

## What the clerk publishes and what stays sealed

Published in `corpus/corpus.yaml` for every service, held out or not:
name, family, repository URL, pinned revision, Boot major version, the
features above as booleans, build tool, JDK needed, and `held_out`.
For services that are not held out, also a recipe (see
`corpus/README.md`) sufficient to build and boot it.

For held-out services the recipe, any notes, and the name of the write
operation chosen for 🎯T1 go in `corpus/sealed/`. Makers do not open
that directory until the test that uses it. The clerk chooses the 🎯T1
operation: a write behind an access rule, in one transaction.

A service that fails to build or boot on the reference machine after a
reasonable attempt (Docker allowed for its JDK and its dependencies) is
listed under `excluded` with the reason and replaced by the next
candidate in its stratum.

## Replay commits for the pilot (added 10 December 2026, before the pilot was known)

🎯T11 replays twenty historical commits of the pilot service. The
clerk chooses them, by this rule, and lists them in
`corpus/pilot-replay.yaml` (oldest first: full SHA, date, subject, and
one of `feature` or `bug-fix`):

- Walk the pilot repository's default branch backwards from the pinned
  revision.
- Take a commit when it changes at least one Java file under the
  service's main sources and is a feature or a bug fix by its diff and
  message. Skip merges, pure formatting, renames, dependency or build
  changes, documentation and tests-only commits, noting each skip.
- Stop at twenty. The pinned revision itself may be the twentieth if
  it qualifies. If fewer than twenty qualify in the whole history,
  list what there is and say so.

The first of the twenty must build and boot like the pinned revision
(same recipe); if the recipe needs a change at some revision, record
the change against that revision in the file.
