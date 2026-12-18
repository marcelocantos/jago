# spring-petclinic-rest reference

The oracle suite and the JVM recording for spring-petclinic-rest.
This service is not the pilot. The pilot is reitti, and its suite is
not written yet. The three operations below are the first freeze's
operations for this service, defined then in
[pilot-operations.md](../../pilot-operations.md). That file now describes
reitti, not this suite. Converter makers are not judged against this
recording. They do not edit this directory.

Revision `476026ae8bc519b197bc70d55f936b3c6449972d` (2026-12-02,
"Stop the Postman runner when the collection has no scenarios (#413)").

JDK used to build and to record: Temurin 21.0.13.1+2, 2026-11-17 LTS,
`/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`
(`/usr/libexec/java_home -v 21`). The corpus recipe lists `jdk: 17`;
the recipe note and this recording use the host Temurin 21.

The jar these recordings were made against:

```
/Volumes/Storage/worktrees/jago-clerk-pilot/target/spring-petclinic-rest-4.0.2.jar
sha256 9b833ca58dba1f837d93133ffcfd3d35d4ba482d2b39e8caf3e52b8814186324
```

`make petclinic-rest-reference` rebuilds that jar and records again. A rebuild
is not expected to keep this hash. The converter must use a jar of
this revision built by the recipe below, and must run under the
reference configuration in the next section.

## Reference configuration

The stand [stand-jvm.yaml](stand-jvm.yaml) is the configuration. Every
flag and variable:

| Item | Value |
|---|---|
| JVM | `${JAVA_HOME}/bin/java` (JDK 21) |
| JVM flags | `-XX:TieredStopAtLevel=1`, `-Xshare:auto` |
| Jar | `${PILOT_JAR}` |
| `--server.port` | the oracle's `${HTTP_PORT}` |
| `--server.address` | `127.0.0.1` (added 17 December 2026: without it the JVM listens on every interface and macOS asks the owner to allow incoming connections; it changes where the server listens, nothing a request or a response shows) |
| `--spring.profiles.active` | `postgres,jdbc` |
| `--petclinic.security.enable` | `true` |
| `--spring.docker.compose.enabled` | `false` |
| `--spring.sql.init.mode` | `never` |
| `POSTGRES_URL` | the oracle's `${JDBC_URL}` (`jdbc:postgresql://127.0.0.1:<proxy>/<case db>`, no `sslmode`) |
| `POSTGRES_USER` | the oracle's `${DB_USER}`, suite value `petclinic` |
| `POSTGRES_PASS` | the oracle's `${DB_PASSWORD}`, suite value `petclinic` |

No other Spring property, profile, or environment variable is set.
The ready probe is `GET /petclinic/actuator/health` with any status
(security is on, so the probe answers 401). PostgreSQL is
`postgres:18.3`, the image named in the recipe. The suite's `init`
loads [schema.sql](schema.sql) then [data.sql](data.sql) into the
template database. Those files are the project's
`src/main/resources/db/postgres/schema.sql` and `data.sql` at the
revision above, plus a leading comment that names the path and the
revision. The service does not run them again.

A candidate does not create the schema. It connects to the database
the oracle has already prepared and speaks the same SQL the recording
shows.

## Schema loaded by the suite, and by the application

Checked on 2026-12-10 against the jar above. A PostgreSQL 18.3
container labelled `jago-clerk` held two databases.

- `suite_init` was loaded with `corpus/suites/spring-petclinic-rest/schema.sql` and
  `data.sql` through `psql`. Nothing else was applied.
- `app_init` was empty. The jar was started with the reference
  configuration except `--spring.sql.init.mode=always`, so the
  scripts inside the jar ran.

`pg_dump --no-owner --no-privileges --no-comments` of the two
databases differed only in the `\restrict` / `\unrestrict` nonce that
PostgreSQL 18's `pg_dump` writes. Row counts matched: owners 10, pets
13, visits 4, users 1, roles 3.

The same jar then served each database, one at a time, and the three
recorded calls were sent to both. Mode `always` against `app_init` and
mode `never` against `suite_init` both returned: 401 with an empty
body for `GET /petclinic/api/owners` with no credentials; 201 and
owner id 11 for the Franklin write; 404 ProblemDetail for the visit
on pet 999999. The bodies matched once the ProblemDetail timestamp
and the port inside `type` were ignored. The reference stand stays
on `mode=never` plus the suite's `init`.

## Rebuild, record, noise, replay

One command rebuilds the jar under scratch and re-runs record, noise,
and three fresh-JVM replays:

```
cv -d -pool default -label petclinic-rest-reference petclinic-rest-reference
```

That runs `make petclinic-rest-reference`. The pieces, from the repository
root:

```
make pilot-jar          # scratch clone, private Maven cache, JDK 21, the recipe
make oracle-bin
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PILOT_JAR="$(scratch-root)/jago-clerk-pilot/target/spring-petclinic-rest-4.0.2.jar"

bin/jago-oracle record \
  --suite corpus/suites/spring-petclinic-rest/suite.yaml \
  --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml \
  --out corpus/suites/spring-petclinic-rest/reference

bin/jago-oracle noise \
  --suite corpus/suites/spring-petclinic-rest/suite.yaml \
  --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml \
  --ref corpus/suites/spring-petclinic-rest/reference \
  --out corpus/suites/spring-petclinic-rest/reference/noise.json \
  --controls 2

rm -rf corpus/suites/spring-petclinic-rest/reference/noise.json.controls

bin/jago-oracle replay \
  --suite corpus/suites/spring-petclinic-rest/suite.yaml \
  --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml \
  --ref corpus/suites/spring-petclinic-rest/reference \
  --noise corpus/suites/spring-petclinic-rest/reference/noise.json \
  --report corpus/suites/spring-petclinic-rest/reports/replay-1.json
```

Repeat the replay for `replay-2.json` and `replay-3.json`. Delete each
`*.json.recording` directory. Noise with `--controls 2` is three runs
in all (the reference plus two controls). The files in this commit
were produced by those `jago-oracle` commands against the jar named
above. `make petclinic-rest-reference` is the same sequence with the rebuild
in front.

The recipe, from [corpus.yaml](../../corpus.yaml):

```
test -n "$JAGO_CACHE"
chmod +x mvnw
./mvnw -B -DskipTests package -Dmaven.repo.local="$JAGO_CACHE/m2"
```

`JAGO_CACHE` is `<scratch-root>/jago-clerk-pilot/cache`. The clone is
`<scratch-root>/jago-clerk-pilot` at the revision above. `make
pilot-jar` does the clone, the checkout, and that build.

## What was recorded

Noise from 3 runs, 0 unstable subtrees
([reference/noise.json](reference/noise.json)). `jago-oracle
selfcheck` on that noise: 2508 checks, 100 missed, every one `tx leaf: no position outside the noise` (the 114-case recording of 17 December 2026; the 251-check figure belonged to the 17-case reference and is not comparable). Three fresh JVMs
replayed against the reference:

| Report | Result |
|---|---|
| [reports/replay-1.json](reports/replay-1.json) | PASS, 114 passed, 0 failed, 0 errors |
| [reports/replay-2.json](reports/replay-2.json) | PASS, 114 passed, 0 failed, 0 errors |
| [reports/replay-3.json](reports/replay-3.json) | PASS, 114 passed, 0 failed, 0 errors |

`sqlMode: exact` is set on the three recorded operations only. Every other case
uses the suite default, `writes`.

The three recorded operations, marked in [suite.yaml](suite.yaml):

- `owner-create`. `POST /petclinic/api/owners` as admin, body
  `{"firstName":"George","lastName":"Franklin","address":"110 W. Liberty St.","city":"Madison","telephone":"6085551023"}`.
  Expect 201. Exact SQL, including the `INSERT` and its bind values.
  A peer during `before-commit` sees 10 owners; `after-end` sees the
  commit and two Franklins; a peer afterwards reads both rows.
- `visit-rollback`. `POST /petclinic/api/owners/1/pets/999999/visits`
  as admin, body `{"date":"2013-01-01","description":"rabies shot"}`.
  Expect 404. Exact SQL includes the `INSERT` that fails with
  SQLSTATE 23503 and the `ROLLBACK`. `before-commit` does not fire
  (the service sends `ROLLBACK`, not `COMMIT`); `after-end` sees the
  rollback and 4 visits. A peer afterwards sees 4 visits and 0 for
  pet 999999.
- `owners-denied`. `GET /petclinic/api/owners` with no Authorization
  header. Expect 401, empty body. Exact SQL is only the driver's
  housekeeping `select current_catalog`. A peer sees 10 owners.

The neighbours:

- `owner-create-readback`. The seed owner by id, the v1 list and the
  v2 page for `lastName=Franklin` before and after the write, the new
  owner by the captured id, `lastName=Nobody` (404, empty body), and
  owner 999999 (404, empty body). v2 is `ORDER BY id`. v1 is not.
- `owner-create-invalid`. One defect per request, and only defects
  that produce a single `schemaValidationErrors` entry: each missing
  field, a whitespace-only first name and address, a digit in the
  first or last name, a first name of 31 characters, an address of
  256 characters, a telephone of letters, a leading `+`, or embedded
  spaces, a null first name, a null telephone, a numeric first name
  (400), a numeric telephone (201, stored), a telephone that is an
  object (500), and malformed JSON, an empty body, a JSON array, and
  a JSON string (all 500). A peer counts owners.
- `owner-create-unknown-field`. An extra `surplus` field. The write
  returns 201 and the read-back has no such field. A peer reads the
  stored columns.
- `owner-create-auth`. Wrong password, unknown user, a disabled user
  the setup inserts, a malformed `Basic` header, and no credentials.
  All 401. The body is the valid Franklin body, so a handler that
  skips authentication inserts a row. The peer counts owners.
- `owner-create-forbidden`. Setup inserts `vet` / `admin` with
  `ROLE_VET_ADMIN` only. The write is 500
  (`AuthorizationDeniedException`). `GET /petclinic/api/vets` as that
  user is 200. The peer counts owners.
- `owner-create-content-type`. `text/plain`, `application/xml`, and a
  missing Content-Type are 500
  (`HttpMediaTypeNotSupportedException`).
  `application/json;charset=UTF-8` is 201.
- `owner-create-trailing-slash`. `POST /petclinic/api/owners/` is 500
  (`NoResourceFoundException`).
- `visit-ok`. The rollback's successful twin: a visit for pet 1
  (Leo). 201, then the visit and the pet are read back. A candidate
  cannot pass the rollback by never writing.
- `visit-unknown-owner`. `POST /petclinic/api/owners/999999/pets/1/visits`
  is 201. The owner id is not checked. The visit is stored on pet 1.
- `visit-invalid`. Missing date, missing description, a 256-character
  description (400), a date `2013-13-01` (500), malformed JSON (500).
  The pet exists, so a request that skips validation inserts a row.
- `owners-denied-variants`. Wrong password, unknown user, disabled
  user, malformed `Basic`, `Bearer`, and a bare `Basic` are 401.
  `PATCH` and `PUT` as admin are 500
  (`HttpRequestMethodNotSupportedException`). An unknown path is 401
  without credentials and 500 as admin (`NoResourceFoundException`).
  `GET /petclinic/api/oops` as admin is 500. Health is 401 without
  credentials and 200 as admin, body
  `{"groups":["liveness","readiness"],"status":"UP"}`.
- `owner-create-ack-lost`. `fail: {commit: drop-commit-ack}` on the
  write. The database commits (the `after-end` peer sees the row) and
  the client gets 500 `DataAccessResourceFailureException`. The
  following list by last name is 200. This is the state target T1
  compares for a commit whose acknowledgement was lost.
- `owner-create-commit-dropped`. `fail: {commit: drop-before-commit}`.
  The connection drops before `COMMIT` reaches the database. The
  client gets 500. The list is 404. A peer sees no row.
- `owner-create-concurrent`. Two writes in one held schedule, not a
  parallel group. The first is held at `before-commit` on `owners`,
  the second runs and is awaited, then the first is released. Both
  return 201. The first insert has taken its identity value before
  the second starts, so the ids are 11 then 12. A peer reads both
  rows ordered by id.

The disabled user and the vet user are inserted by the case `setup`,
with the same bcrypt hash as the seed's `admin` (the password is
`admin`). The seed has only `admin`.

## Negative controls

Each stand is the reference stand with one change. Replay against
[reference/](reference) and [reference/noise.json](reference/noise.json).

| Stand | Change | Report | Oracle |
|---|---|---|---|
| [stand-negative-security.yaml](stand-negative-security.yaml) | `--petclinic.security.enable=false` | [reports/negative-security.json](reports/negative-security.json) | FAIL, 0 passed, 17 failed. `owners-denied` HTTP status expected 401, actual 200, and the request reads `owners`. `owner-create-auth` `no-auth` expected 401, actual 201, and the peer count goes from 10 to 15. `owner-create` header `X-Frame-Options` expected `DENY`, actual `SAMEORIGIN`. |
| [stand-negative-jpa.yaml](stand-negative-jpa.yaml) | profile `postgres,spring-data-jpa` instead of `postgres,jdbc` | [reports/negative-jpa.json](reports/negative-jpa.json) | FAIL, 5 passed, 12 failed. `owner-create` SQL expected `INSERT INTO owners (first_name, last_name, address, city, telephone) VALUES($1, $2, $3, $4, $5) RETURNING "id"`, actual `insert into owners (address,city,first_name,last_name,telephone) values ($1,$2,$3,$4,$5) RETURNING *`. `visit-rollback` names the same kind of difference on `visits`. The five cases with no write SQL (`owner-create-auth`, `owner-create-trailing-slash`, `visit-invalid`, `owners-denied`, `owners-denied-variants`) passed. |
| [stand-negative-unknown.yaml](stand-negative-unknown.yaml) | `--spring.jackson.deserialization.fail-on-unknown-properties=true` | [reports/negative-unknown.json](reports/negative-unknown.json) | FAIL, 16 passed, 1 failed. `owner-create-unknown-field` HTTP status expected 201, actual 500; the `INSERT` is absent; the owners table has 10 rows instead of 11; the peer row is absent. |

`server.error.include-message=always` was tried as the third control.
A replay of that stand reported no difference: PASS, 17 passed, 0
failed ([reports/negative-include-message.json](reports/negative-include-message.json)).
The controller advice builds ProblemDetail itself and does not use
Spring's error `message` field, so the property changes nothing the
oracle compares. That stand is not a control. The unknown-field
property replaced it.

## What the suite does not contain

- A blank value, a too-short or too-long telephone, a boolean
  telephone, an empty object, and a blank visit description. Each of
  those trips more than one constraint, and Hibernate Validator does
  not return the errors in a stable order. The control runs agreed on
  `blank-city` and a fresh replay then swapped "must match" with
  "size must be between". The single-constraint neighbours are in
  `owner-create-invalid` and `visit-invalid`.
- A visit whose `date` is the JSON number `20130101`. Jackson reads it
  as epoch days and stores `+57084-05-06` (measured: HTTP 201, body
  date `+57084-05-06`, id 5). The oracle then fails the case:
  `state: column visit_date: cannot canonicalise a value of type date
  (text format): parsing time "57084-05-0"`. The oracle was not
  edited. The request is not in the suite.
- A parallel pair of writes. Which insert takes which identity value
  depends on who runs first. The held schedule in
  `owner-create-concurrent` is the deterministic interleaving.
- `Set-Cookie` and `Date`. They are recorded and they vary, and they
  are not contract headers, so they are not compared. A candidate that
  omits the session cookie still passes. `WWW-Authenticate` is
  compared.
- SQL from startup, including Hibernate's. It is before the first step
  and is not compared. The log records it.
- The order of any interleaving other than the one held schedule.

ProblemDetail `timestamp` is masked noise. The port token inside
`type` (`http://127.0.0.1:<port>/...`) is noise: one number, and where
several responses in a case carry it they must carry the same number.
A candidate that writes a different time, or a different port, passes
those tokens. The rest of the body is compared.

## What this recording did that was not the obvious HTTP status

- `spring.sql.init.mode=never` starts the application.
  `@DependsOnDatabaseInitialization` did not refuse to boot. The
  equivalence check above is why the suite, not the application, owns
  the schema.
- The `jdbc` profile still builds a Hibernate `EntityManagerFactory`
  ("Found 0 JPA repository interfaces") and Spring Security logs a
  generated development password. The owner and visit writes measured
  in the recording are `SimpleJdbcInsert`, not Hibernate. The JPA
  negative control is what Hibernate's SQL looks like.
- `Location` is a path, `/petclinic/api/owners/11`, not an absolute URL.
- The next owner id after the seed is 11. The next visit id is 5.
- A foreign-key failure on the missing pet is 404, title
  `DataIntegrityViolationException`, detail "The requested resource
  could not be processed due to a data constraint violation".
- An unknown owner and an empty v1 list are 404 with an empty body,
  not ProblemDetail.
- Wrong content type, malformed JSON, a trailing slash, an unknown
  path, `PATCH`, `PUT`, and a user who lacks `OWNER_ADMIN` are 500
  ProblemDetail. The advice maps those exceptions itself. They are
  not 415, 400, 404, 405, or 403.
- An unknown JSON field is ignored and the row is stored. A JSON
  number telephone is coerced to a 10-digit string and stored.
- The visit handler does not check that the owner id owns the pet.
- Dropping the commit acknowledgement leaves the row and returns 500.
  Dropping the connection before `COMMIT` leaves no row and returns
  500. The following list is 200 in the first case and 404 in the
  second, because an empty v1 list is 404.
- `before-commit` on the rollback is `fired: false`. `after-end` does
  not run for `owner-create-commit-dropped`, because the transaction
  ended by disconnection.

## Added by T29.1 (17 December 2026)

The reference was recorded again with 76 new cases for the 22
operations that had none, the twelve that T29.2 closes, and three that
close gaps the seeded faults found (`owners-list-ok`,
`owner-visit-roles`, `user-add-duplicate`): 93 cases in all. Adding cases
re-records reference, noise and replays. Every case has its own data
keys. The recording used the census jar, not a rebuild, and the JVM
bound to 127.0.0.1 (`--server.address=127.0.0.1` is in every stand).
The suite now sets `ignoreResponseHeaders: [Set-Cookie]`: the random
JSESSIONID hex broke the noise model's run tokenisation and 7 of 90
cases failed JVM against JVM; the model itself is the oracle's to fix.
