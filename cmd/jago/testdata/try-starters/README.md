# Public starter witnesses for jago try

The Temporal fixture starts a workflow and activity through the real
Spring Boot starter and the in-process Temporal test service. The
OpenTelemetry fixture creates a local span with all exporters disabled
and loads a separate logging auto-configuration jar. Both use the
PetClinic Boot 4 fixture and listen only on IPv4 loopback.

`make starter-classpaths` resolves both into the scratch root, and
`make test` (so the gate) passes them in and fails, rather than skips,
when one is missing. By hand, resolve the POMs with Maven's `dependency:build-classpath` goal. Write
each classpath file outside the checkout using
`-Dmdep.outputFile=/absolute/path/to/classpath.txt`. Pass the Temporal
file as `JAGO_TEMPORAL_FIXTURE_CLASSPATH` and the OpenTelemetry file as
`JAGO_OTEL_FIXTURE_CLASSPATH` when running the CLI JVM tests or the gate.
Dependency resolution is a prerequisite for these witnesses. The
assessment command itself only examines its packaged input.
