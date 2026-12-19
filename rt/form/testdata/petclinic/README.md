# PetClinic form fixtures

Requests to spring-projects/spring-petclinic at
1a87d2987d2cb7bd4247859db286b068cad1c40c (Apache License 2.0;
`spring-petclinic-4.0.0-SNAPSHOT.jar`, Boot 4.2.0, Spring 7.1,
Hibernate Validator 9.1.6) on Temurin 21 with its default H2 database,
recorded on 19 December 2026 with the JVM's default locale pinned to
en_AU. `meta.json` holds the date, the jar's hash and the orders seen
for one repeated request.

- `recorded/<case>.json`: the request; the headers and path variables
  the server saw; the status; and what Spring did: the model attributes
  before binding, the binder's allowed fields, and every bound object
  and `BindingResult` on entry to the handler and on leaving it.
- `recorded/<case>.html`: the response body of each 200.
- `schema.json`: the constraints and property descriptors jago's witness
  reads from the same application.
- `hibernate-validator/`: the message bundles of the jar's
  hibernate-validator-9.1.6.Final (Apache License 2.0), unchanged.

The application's own message bundles are
`rt/view/testdata/petclinic/classpath/messages`.

To record again (boots the jar once; about ten seconds):

    JAVA_HOME=<jdk 21> go run ./rt/form/internal/record -jar <jar>

The cases are in `rt/form/internal/record/cases.go`. A re-recording
changes dates, session ids and database ids. These files are frozen: a
change is its own commit with the reason.
