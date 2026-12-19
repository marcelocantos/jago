# measure: a participant left out of the real JVM

An assertion in [decisions.yaml](../decisions.yaml) that a
definition-phase participant "changes nothing the converted operations
do" is a claim about the original application. 🎯T29.1 found three of
the sixteen first written wrong, each from reasoning, and each caught
only when a reviewer booted the real JVM without the participant:

| Assertion | What the JVM did without it |
|---|---|
| `entityManagerFactory` | the JDBC profile's `JpaTransactionManager` opens an EntityManager on every call, reads run under `BEGIN READ ONLY`, and startup aborts without the factory |
| `methodValidationPostProcessor` | `OwnersApi` is `@Validated`: `POST /api/owners/-1/pets/1/visits` is a 500 `ConstraintViolationException` and no row with it, 201 and an insert without it |
| `authorizationProxyFactory` | `authorizeReturnObjectHintsRegistrar` needs it: startup aborts |

So `jago build` no longer accepts such an assertion on reasoning, with
or without `-provisional`. The decision must carry a `measurement:`
(report and sha256) that [decisions.Resolver.MeasurementProblem](../../../internal/decisions/decisions.go)
reads: a report of `jago-oracle replay` of the whole suite against the
original application with the participant's beans removed, that names
the participant and what was removed, with every case passed and a
passed case for every converted operation the decision can affect. A
participant whose absence changes an answer, or stops the application
starting, has no such report, so no assertion can stand on it.

## Running it

```sh
export JAVA_HOME=$(/usr/libexec/java_home -v 21)
export PILOT_JAR=<census checkout>/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar
cv -d -pool default -label petclinic-measure petclinic-measure      # all 16, eight at a time
go build -o bin/measure ./pilots/petclinic-rest/measure
bin/measure -work $(scratch-root)/jago-petclinic-measure -only meterRegistry -j 1
```

The reports go to [../measurements](../measurements), one per participant.
Add the printed `report_sha256` (`shasum -a 256`) to the decision.

How: [OmitBeans.java](OmitBeans.java) is compiled against the
application's own Spring jars and registered as an
`ApplicationContextInitializer` through its own `META-INF/spring.factories`
(on the class path by `PropertiesLauncher`, so the application's jar is
unchanged). It removes the named bean definitions after every
configuration class and registrar has run and before any bean is made,
and refuses a name that has no definition: an omission that left nothing
out would measure nothing. [stand-omit.yaml](stand-omit.yaml) is the
reference stand with that jar added. The three refuted participants are
in the tool as controls: their omission must change an answer or stop
the application, and the tool exits 1 when one passes.

`internalAutoProxyCreator` is measured by downgrading it to the
infrastructure creator, not by removing it: without any creator nothing
is `@Transactional`, which is not what the assertion is about.

## What it does not cover

- The suite is the oracle's: an effect no case reaches is not measured.
  It is why every handler with a constrained path variable now has a
  negative-id case.
- A participant that acts only under other configuration than the
  reference's (other profiles, properties).
- Whether Go reproduces what the participant does: that is the replay of
  the build, not of the JVM.
