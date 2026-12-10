# Commands run during the `rt/jdbc` and `rt/tx` review

All scratch directories were created under `$(scratch-root)` (`/Volumes/Storage/worktrees/jago-review-jdbc-*`) with private `GRADLE_USER_HOME` caches, and all Docker containers launched by the review were labeled `jago-review-jdbc` and removed after use.

## 1. Maker's check (`make jdbc-test`)

```sh
id=$(cv -d -label review-jdbc-test jdbc-test)
timeout 590 cv -wait "$id"
# Exit 0 in 28s: go vet clean; rt/jdbc (16.6s), rt/jdbc/internal/pgwire (0.13s), rt/tx (20.9s)
```

## 2. Re-recording 12 existing fixtures from real Spring Boot 3.5.16 + Postgres 16

```sh
SCRATCH="$(scratch-root)/jago-review-jdbc-rerecord"
BUILD="$(scratch-root)/jago-review-jdbc-rerecord-build"
mkdir -p "$SCRATCH/gradle-home" "$BUILD"
cp -R rt/jdbc/testdata/recorder "$SCRATCH/recorder"

# Build recorder fat jar with JDK 21 and private Gradle cache
JAVA_HOME="$(/usr/libexec/java_home -v 21)" \
GRADLE_USER_HOME="$SCRATCH/gradle-home" \
gradle --no-daemon -p "$SCRATCH/recorder" -PbuildDir="$BUILD/recorder" bootJar

# Run the documented driver against a jago-review-jdbc-labeled Postgres 16 container
# (edited only container label in the scratch copy of driver/main.go; left repo untouched)
JAVA_HOME="$(/usr/libexec/java_home -v 21)" \
GOWORK=off go run "$SCRATCH/recorder/driver" \
  -jar "$BUILD/recorder/libs/recorder.jar" \
  -out "$SCRATCH/out" \
  -only '^(jdbc/(update-args|errors|batch-update-failure|generated-keys|named-parsing|resultset-getters|client-mapped-class)|tx/(rollback-rules|nested-rollback|synchronization-callbacks-use-jdbc|commit-failure|pool-exhausted))$'
```

Comparison of the 12 re-recorded fixtures against `rt/jdbc/testdata/fixtures/{jdbc,tx}/` compared every step, return value, exception, table snapshot, and compared transcript entry (ignoring only `.transcript.entries[*].raw`, `.transcript.housekeeping`, and the timing ms inside the Hikari pool timeout message in `tx/pool-exhausted`).

## 3. Recording 31 new adversarial scenarios from real Spring and comparing Go against Spring

```sh
SCRATCH="$(scratch-root)/jago-review-jdbc-scenarios"
BUILD="$(scratch-root)/jago-review-jdbc-scenarios-build"
# Added ReviewTxService.java and ReviewScenarios.java (saved in docs/reviews/rt-jdbc/)
# to a scratch copy of rt/jdbc/testdata/recorder, built with JDK 21 + Gradle 9, and ran:
JAVA_HOME="$(/usr/libexec/java_home -v 21)" \
GOWORK=off go run "$SCRATCH/recorder/driver" \
  -jar "$BUILD/recorder/libs/recorder.jar" \
  -out "$SCRATCH/fixtures" \
  -only '^(tx|jdbc)/review-'

# Copied recorded fixtures to docs/reviews/rt-jdbc/spring-fixtures/
# Placed review_tx_scenarios_test.go and review_jdbc_scenarios_test.go into scratch copies of rt/tx and rt/jdbc
# and ran against a jago-review-jdbc-labeled Postgres 16 container:
GOWORK=off go test -v -count=1 -run TestReviewTxScenarios ./rt/tx
GOWORK=off go test -v -count=1 -run TestReviewJdbcScenarios ./rt/jdbc
```

## 4. Refusals, configuration keys, relaxed binding, and URL parameters audit

```sh
# Placed review_refusals_test.go into scratch copy of rt/jdbc and ran:
GOWORK=off go test -v -count=1 -run TestReviewRefusals ./rt/jdbc
# Tested rt/jdbc.NewDataSource and rt/jdbc.NewTransactionManager with real rt/config.Load
# (application.properties camelCase/snake_case keys and SPRING_DATASOURCE_* env vars):
GOWORK=off go test -v -count=1 -run TestReviewRelaxedDatasourceAndTx ./rt/jdbc
```

## 5. Model files, witness boot, `javap`, and real `jago` translation audit

```sh
# Build jago binary in scratch
GOWORK=off go build -o "$(scratch-root)/jago-review-jdbc-witness/jago" ./cmd/jago

# Start temporary jago-review-jdbc Postgres 16 container and run witness on recorder.jar
"$(scratch-root)/jago-review-jdbc-witness/jago" witness \
  -work "$(scratch-root)/jago-review-jdbc-witness/work" \
  -o docs/reviews/rt-jdbc/witness-facts.json \
  "$BUILD/recorder/libs/recorder.jar" \
  --spring.datasource.url=jdbc:postgresql://127.0.0.1:<port>/testdb \
  --spring.datasource.username=test \
  --spring.datasource.password=test

# Compare static bean candidates with witness facts
"$(scratch-root)/jago-review-jdbc-witness/jago" candidates \
  -jar "$BUILD/recorder/libs/recorder.jar" \
  -facts docs/reviews/rt-jdbc/witness-facts.json

# Deep Go-side signature, thread:true, return shape, bean, and condition check
# (review_models_deep_test.go in scratch copy of rt/jdbc):
GOWORK=off go test -v -count=1 -run TestReviewModelsDeep ./rt/jdbc

# Verify every Java class & JVM descriptor in spring-jdbc.yaml and spring-tx.yaml against
# JDK 21 + Spring 6.2.19 + Spring Boot 3.5.16 + HikariCP 6.3.3 + pgjdbc 42.7.11 via javap -p -s

# Real jago translation + go build probe (review_translate_probe_test.go and
# review_translate_wide_probe_test.go in scratch copy of internal/translate):
GOWORK=off go test -v -run TestReviewJdbcTxTranslate ./internal/translate
GOWORK=off go test -v -run TestReviewJdbcTxTranslateWide ./internal/translate
```
