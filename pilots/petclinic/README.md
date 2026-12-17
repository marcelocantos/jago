# Witnessed reads through the CLI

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
branches first. The refusal checks run before recording. Each operation runs in
its own directory with its own database. Four groups can run concurrently, including the independent
negative replays. Each replay has its own binary, report and database.
Only the immutable JVM recording and noise file are shared. The three JVM starts per case include schema setup and
the oracle's quiet period. The full check needs minutes because every
operation has two or more fresh data sets.
Each compiles its module before recording anything. The real application
runs three times on each data set (reference and two noise controls).
Startup, SQL reads and binds, transactions, HTTP and final state are
compared under the oracle's defaults. Database initialization uses the
suite's template so that per-case changes survive a fresh JVM start.
The oracle sets aside transport headers and driver housekeeping. It
observes the cache through the second request.

## What the applications test

* Spring PetClinic runs the original jar against the normal build. It
  verifies GET /vets with cold and warm Caffeine reads, JSON and JAXB,
  wildcards, quality values, suffixes and two different 406 responses.
  GET /, GET /owners/find, GET /owners/new and GET /oups exercise the
  shared Thymeleaf layout, form initialization and error handling.
  GET /owners/{ownerId}/edit loads the owner graph (owner, pets and
  their types, then visits in batches) and fills the form; its cases
  cover markup, astral and null values, an owner without pets, 21 pets
  across two visit batches and hex, negative and overflowing ids.
  These six handlers need no upstream. The other eleven stay on Java.
* [The roster](catalog/Roster.java) exercises the supported cached
  findAll, eager set, sorted getter and count on the same real schema
  and data. Its XML-annotated wrapper is served only as application/json.
  Sample, nineteen sparse keys, singleton and empty cases
  each exercise cold and warm GET /roster and a 406 for XML. This is a separate jar and
  its verdict grants no conversion credit to PetClinic.
* [The music library](catalog/Library.java) is an independent application.
  Its build reuses only the launcher and dependency jars. Its
  JpaRepository methods return a plain list, an optional by integer
  id, and a real PartTree text equality with descending order. Both
  databases exercise a hit and miss, two text binds, a null predicate,
  two lazy collections inside a controller transaction, and one access
  after detach. The exception handler exposes Hibernate's exception type
  and exact message, including the role and key. The second data set
  changes both the sort order and the relationship. Pages include a
  third empty database. A named JPQL equality orders by a second field.
  An annotated query with an unused argument must stay blocked.

* [The layered service](orders/Orders.java) exercises a Spring service,
  a shared persistence context, repeated and distinct identifiers,
  ordered lazy loads, rollback on a missing row, ResponseEntity,
  typed path variables and request parameters. The controller that
  computes its own answer stays on Java.

Test-only Go build overlays reverse the getter sort, omit a collection
read even when it would return zero rows, bypass the cache, change the
predicate bind, swap owner IDs in the array, change the JSON charset,
suppress the detached exception, drop read-only mode, force a redundant
count, corrupt the total and reverse the JPQL sort. Other controls
change wrapper keys, remove media negotiation, bypass identity reuse,
skip lazy loading, swap service arguments, commit on failure, change
the error status or transaction mode, misbind a path or Boolean, narrow
a long bind or result and turn Optional absence into a successful response.
The original 25 overlays are counted by fixture with the legacy jar set.
The orders app also loses vendor JSON negotiation in a separate replay.
Seventeen clinic overlays target JAXB markup, writer selection, cache
reuse, batching, links, translations, a field, a form action, error
dispatch, and for the owner graph the visit bind order, batch size,
read-only transaction, missing owner, error view, value escaping and
null values. A separate check seeds a trailing newline in JSON bodies,
which only Content-Length can show, and every declared overlay must be
shown to have replayed.
Each must produce a difference on the intended channel. Exit 2 never
counts. No overlay changes a generated file.

## Trying the read lane separately

Regenerate any unversioned witness with the current compiler. The
loader requires schema 2 because older facts predate callback,
configuration, escape and graph facts. The witness starts application code. Use only a trusted local jar whose
startup dependencies are isolated. The script assigns a loopback port,
a private database and the profile selected by the caller. The current witness supports
Spring Data JPA 4.2.0, Hibernate 7.4.15.Final, Spring JDBC 7.1.0 and
pgjdbc 42.7.14 against PostgreSQL 16. It uses a version-specific Spring
Data interceptor field to verify which query implementation was chosen.

```sh
export GOWORK=off GOPROXY=off
run="$(mktemp -d "$(scratch-root)/jago-read.XXXXXXXX")"
jar="${JAGO_INPUTS:-$(scratch-root)/jago-census}/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
go build -o "$run/jago" ./cmd/jago
mkdir "$run/fixture"
pilots/petclinic/catalog/build.sh "$run/fixture" "$jar"
jar="$run/fixture/app.jar"
internal/jparead/witness/run.sh "$run" "$jar" --spring.profiles.active=postgres
"$run/jago" closure -brief -jpa-witness "$run/mapping.json" "$jar"
"$run/jago" jpa-read -witness "$run/mapping.json" -paths /albums,/filter -out "$run/module" "$jar"
(cd "$run/module" && go build -o "$run/read" .)
```

The module needs HTTP_ADDR, JDBC_URL, DB_USER and DB_PASSWORD at runtime.
Use a local test database and bind to loopback. GET /_jago/ready is its
readiness check. Set JAGO_UPSTREAM_URL to forward residual routes.

## Boundaries

The generated module evaluates selected read plans. Both jago build and
jpa-read require all selected routes to close.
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
and exact interface invocation. Unsupported overloads, query forms
and unrelated handlers keep their blockers. See the measurements in
[the design](../../docs/design/jpa-read.md).

## Verification

Every noise entry list must exist and be empty. Separate live JVM
and Go cases check random session IDs and error clocks. They verify
the cookie format, reuse, link rewriting, language, status, body and
request-time bounds without accepting noise masks. The locale control
forgets the language on the second request. The callback fixture checks
that Spring actually applies a trimmer, an inherited model method and
an interface exception handler on the JVM, then requires named refusals.
These cases add service starts. The long run is dominated by three
JVM launches per replay case plus a PostgreSQL instance per replay
group, even for operations that execute no SQL.

Every recorded replay must
pass the oracle self-check. The denial jar covers lifecycle callbacks,
auto-apply converters, serialization annotations, merged repository
annotations, filters, transformed columns, controller caching and a
previously unknown annotation. A second jar verifies per-route isolation
and the refusal to emit a witnessed route when closure has a blocker.

Set JAGO_LEGACY_JAR to a local Boot 3.5.16 application jar with
Spring Data JPA 3.5.13, Hibernate 6.6.53.Final, Spring JDBC 6.2.19
and pgjdbc 42.7.15 to exercise the same library against both lines.
The older donor registers YAML too. The refusal suite checks an
unrestricted mapping against that writer. The positive legacy run
uses the same controller bodies with explicit JSON mappings and checks
the different provider startup and detached exception message. Its negative control substitutes the newer message.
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
