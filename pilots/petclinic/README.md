# PetClinic JPA read pilot

This experiment generates one standalone Go module for GET /vets in
spring-projects/spring-petclinic at 1a87d298. See the
[JPA read design](../../docs/design/jpa-read.md) for the wider contract.
The similarly named petclinic-rest pilot is a different application.

From the Jago root, with Java 21, Go and its module cache, a local
postgres:16 image and the census build under JAGO_INPUTS (default
$(scratch-root)/jago-census), run

```sh
timeout 590 cv -f pilots/petclinic/cvfile -d -wait -label jago-jpa-vets vets
```

The job prints its private scratch directory. The quick rule runs the
plan, batch and refusal tests first. The full rule takes about a minute
or two locally. It boots the witness once, then the actual application
twelve times (four fresh databases, a reference and two noise controls).
Each replay also runs the oracle's normal settling checks. The two
negative controls reuse the original JVM evidence.

1. Verify the SHA-256 of the corpus jar. The pilot deliberately refuses
   a different build, even at the same Git revision.
2. On an empty PostgreSQL instance, start Spring and check the repository
   dispatch, transaction, cache and fetch shape. Extract Hibernate's
   physical names, alias stems and batch size. No request runs here.
3. Emit the parameterised plans and typed Go repository into candidate
   using Jago's runtime exporter. Build that module and two test variants.
   The programs exist before the first recording. No Java process or
   recording is needed to serve a request.
4. Load the jar's PostgreSQL schema and seed into an oracle template.
   Disable Spring SQL initialization to preserve the per-case setup.
   Keep startup SQL comparison on. Compare the unmodified executable jar
   to one Go binary on the sample data, nineteen sparse keys, one vet
   without specialties, and no vets. Each process serves a cold and a
   warm request. The candidate identity is its executable SHA-256.
5. Require a reversed getter sort to differ on HTTP and a missing
   collection read to differ on SQL even in the singleton case, where
   the JSON alone cannot tell the difference. A failed start or an
   inconclusive replay fails the check.

## Scope

The controller, DTOs, getter semantics and no-argument cache policy are
explicit pilot template code. The SQL planner and batch loader consume
resolved facts. The cache shares an immutable result in a read-only
process. The identity maps live for the one repository transaction.
The suite covers sequential JSON reads with valid entities. It does
not establish MVC negotiation, exception rendering, concurrent cache
misses, null sort keys, tied specialty names, updates or eviction.
The root path is only a readiness endpoint. There is no JVM fallback.

This pilot neither changes jago build nor grants closure credit. General
repository dispatch, shared transaction contexts, findById, derived
queries, JPQL, pagination and lazy initialization still need independent
fixtures and integration into the ordinary build.

## Measured on 17 December 2026

Local cv job 4824 took 98 seconds. All four cases passed with the same
binary (SHA-256 f26037f9f170718683a69b969020229e03b70a0ea58ce1af100f61413018606b).
Neither JVM control required any noise masks. The cold request committed
one read-only transaction in each case. Warm requests issued no SQL.

| Case | Vets | Cold SELECTs | Association bind |
|---|---:|---:|---|
| sample | 6 | 2 | One array beginning with the last owner |
| sparse | 19 | 3 | Arrays of 16 and 3 keys |
| singleton | 1 | 2 | One scalar, zero rows returned |
| empty | 0 | 1 | None |

The reversed sort failed on HTTP in sample and sparse. Omitting the
association read failed on SQL and transaction grouping in all nonempty
cases, including singleton where HTTP matched. The oracle excludes driver
housekeeping and transport headers. It observes the cache through the
second request and checks returned rows through their effects on the
response. This is evidence for the pilot alone.
