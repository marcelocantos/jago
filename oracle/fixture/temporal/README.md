# Temporal fixture for the oracle

`suite.yaml` runs `rt/temporal/testdata/service`: `GET /start` starts
`PublicFlow`, which runs `PublicGreeting`. Each case gets its own
Temporal dev server (`temporalio/temporal:1.11.0`, server 1.33.0). The
stand is given `${TEMPORAL_TARGET}` and `${TEMPORAL_NAMESPACE}`.

`stand-jvm.yaml` is the reference: the JVM serves the route and both
workers. The hybrid stand is written by
`internal/build`'s `TestOracleTemporalReplay`, because `jago hybrid`'s
Java arguments depend on the binary just built. That test records the
JVM, derives noise, replays the generated binary with the activity
queue cut to Go, and checks that seeded one-line differences are named
on the workflow channel. It opts in with `JAGO_TEMPORAL_E2E=1`.
