# Two JPA applications through the same generator

[The design](../../docs/design/jpa-read.md) separates static support for
a method from an oracle verdict for a particular binary. This suite runs
both. It needs Java 21, the Go module cache, local Docker image postgres:16,
and the built spring-petclinic jar at corpus revision 1a87d298 in
JAGO_INPUTS (default $(scratch-root)/jago-census). It uses no repository
downloads and runs no service containers except disposable PostgreSQL.

From the Jago root run

```sh
timeout 590 cv -f pilots/petclinic/cvfile -d -wait -label jago-jpa-two-apps vets
```

The quick rule checks the planner, closure and absence of application
branches first. The two journeys run concurrently in separate directories.
Each compiles its module before recording anything. The real application
runs three times on each data set (reference and two noise controls).
Startup, SQL reads and binds, transactions, HTTP and final state are
compared under the oracle's defaults. Database initialization uses the
suite's template so that per-case changes survive a fresh JVM start.
The oracle sets aside transport headers and driver housekeeping. It
observes the cache through the second request.

## What the applications test

* Spring PetClinic uses Repository.findAll(), a no-argument cache, an
  inherited integer id and text properties, an eager many-to-many set,
  a sorted getter, a count and a wrapper. Sample, nineteen sparse keys,
  singleton and empty cases each exercise cold and warm GET /vets.
* [The music library](catalog/Library.java) is an independent application.
  Its build reuses only the launcher and dependency jars. Its
  JpaRepository methods return a plain list, an optional by integer
  id, and a real PartTree text equality with descending order. Both
  databases exercise a hit and miss, two text binds, a null predicate,
  two lazy collections inside a controller transaction, and one access
  after detach. The exception handler exposes Hibernate's exception type
  and exact message, including the role and key. The second data set
  changes both the sort order and the relationship. An annotated query
  with a derivable name must stay blocked.

Test-only Go build overlays reverse the getter sort, omit a collection
read even when it would return zero rows, bypass the cache, change the
predicate bind, suppress the detached exception and drop read-only mode.
Each must produce a difference on the intended channel. Exit 2 never
counts. No overlay changes a generated file.

## Trying the read lane separately

The witness starts application code. Use only a trusted local jar whose
startup dependencies are isolated. The script assigns a loopback port,
a private database and the postgres profile. The current witness supports
Spring Data JPA 4.2.0, Hibernate 7.4.15.Final, Spring JDBC 7.1.0 and
pgjdbc 42.7.14 against PostgreSQL 16. It uses a version-specific Spring
Data interceptor field to verify which query implementation was chosen.

```sh
export GOWORK=off GOPROXY=off
run="$(mktemp -d "$(scratch-root)/jago-read.XXXXXXXX")"
jar="${JAGO_INPUTS:-$(scratch-root)/jago-census}/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
go build -o "$run/jago" ./cmd/jago
internal/jparead/witness/run.sh "$run" "$jar"
"$run/jago" closure -brief -jpa-witness "$run/mapping.json" "$jar"
"$run/jago" jpa-read -witness "$run/mapping.json" -paths /vets -out "$run/module" "$jar"
(cd "$run/module" && go build -o "$run/read" .)
```

The module needs HTTP_ADDR, JDBC_URL, DB_USER and DB_PASSWORD at runtime.
Use a local test database and bind to loopback. GET /_jago/ready is its
readiness check. It contains no JVM fallback.

## Boundaries

The generated module evaluates selected read plans. It is an isolated
verification candidate, separate from the full jago build pipeline.
The route compiler recognizes fixed GET handlers with one direct
repository call. The current scalar predicate is equality on one text
property, optionally with one fixed order key. Identifier lookup accepts
an Integer and a lazy or absent relationship. Only one owning set with
a batched secondary select is supported. A transaction spans one call,
plus any witnessed outer size access. The identity maps have that
lifetime. The cache assumes immutable detached results and no eviction.
The tested JSON shapes do not establish arbitrary serializers, null or
tied sort keys, general exception handling, missing parameters, advice
chains, security, write paths or concurrent requests. In particular,
the read module does not implement every cross-cutting application
component. A closure blocker remains a blocker even if a selected HTTP
case happens to pass.

A bare closure invocation has no selected configuration. The optional
witness is a trusted build input tied to its jar SHA-256, fixed handler
and exact interface invocation. Unsupported overloads, declared queries
and unrelated handlers keep their blockers. See the measurements in
[the design](../../docs/design/jpa-read.md).

## Measured 17 December 2026

Local cv job 4826 passed both suites with no variable positions in the
two JVM controls. The four PetClinic cases exercised eight requests
and the two library cases exercised eighteen. All six negative controls
produced their expected differences. The candidate binary hashes were

* PetClinic ab081f6fd5f6984b62dfb527ecf1adddd339076c72be499abad803a7ded04b2f
* Library 1221d8adbe1b927a0cf893c86ceedbc597b502f18cd9090c1dccb016f6170d28

The job took 202 seconds under load 96. The parallel library and
PetClinic checks took 151 and 196 seconds. The PetClinic reference
cases took 6.2–7.1 seconds apiece, up from 3.5–3.8 in the earlier
single-application run. This includes JVM startup, Docker and the
oracle's quiet period. No comparison was disabled for speed.

Set JAGO_LEGACY_JAR to a local Boot 3.5.16 application jar with
Spring Data JPA 3.5.13, Hibernate 6.6.53.Final, Spring JDBC 6.2.19
and pgjdbc 42.7.15 to exercise the same library against both lines.
The legacy run checks the different provider startup and detached
exception message. Its negative control substitutes the newer message.
The fixture build uses only the launcher and dependencies.

An application that checks its migration history can supply an absolute
JAGO_WITNESS_INIT SQL script for the disposable database. The loader
runs it in one transaction. FACT's 61,131-line dump took over 84 seconds
with per-statement commits. The whole witness with one transaction
took 9.6 seconds including database and JVM startup.

## Build the closed reads

Use the same jar and mapping for `jago try -json -jpa-witness mapping.json app.jar`
and `jago build -plan plan.json jago.yaml`. The try report keeps version 1
and lists the witness under analyses. Without it no repository credit is given.

```yaml
name: read
jar: app.jar
external_code: [none]
reference_configs: [{name: postgres}]
jpa_witness: mapping.json
output: candidate
go_module: generated
```

The first build exits 3 if a decision is open. Supply a keep-on-java
decision with the operation fingerprint in the plan for each unsupported
handler. Run the resulting binary with HTTP_ADDR, JDBC_URL, DB_USER and
DB_PASSWORD. Set JAGO_UPSTREAM_URL to the Java service for residual
requests. The normal build embeds the plan identity, including the
witness bytes. This lane currently accepts one profile without overrides
and cannot mix translated source and witnessed reads in one binary.
