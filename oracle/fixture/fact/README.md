# HMCTS FACT JVM fixture

Run `cv -d -wait -label fact-record fact-record` from the jago root.
This needs Docker, Go, Git, a JDK 21 (set `JAVA_HOME` outside macOS),
and network access for the FACT checkout and its Gradle dependencies.

The command fetches [HMCTS FACT at 03060d0a](https://github.com/hmcts/fact-api/commit/03060d0a916403dc91de0089a086260e95c4b6f6)
and builds the upstream Boot jar. Flyway applies the upstream migrations
directly to disposable PostgreSQL, including the migrations that use
`COPY FROM stdin`. The script exports an INSERT-based SQL seed for the
oracle. The JVM stand boots against a fresh copy of that seed for each case,
with Flyway startup and LaunchDarkly network calls disabled.

The run directory printed in the job log contains the jar, compile classpath,
database seed, and reference recordings. All are under `scratch-root`.
The four expected statuses are 200 for `prefix=B`, 400 for a missing
prefix, 500 for `prefix=BB`, and 401 for unauthenticated `/courts/all`.
