# Commands run during Round 2 review of `rt/jdbc` and `rt/tx`

All scratch directories are created under `$(scratch-root)` (`/Volumes/Storage/worktrees/jago-review-jdbc-r2-*`) with private Gradle caches and removed on completion. All Docker containers started directly by the review are labeled `jago-review` and removed after use.

## Step 1: Maker's check & go vet

```sh
GOWORK=off go vet ./rt/jdbc/... ./rt/tx/...
# Exit 0

id=$(timeout 590 cv -d -wait -label review-jdbc-r2-test jdbc-test)
# cv job 1116: PASS in 1m17s (rt/jdbc 57.207s, rt/jdbc/internal/pgwire 0.286s, rt/tx 47.240s)

JAGO_JDBC_BOOT_LINE=4.2 GOWORK=off go test -count=1 ./rt/jdbc/... ./rt/tx/...
# Exit 0 in 36s (rt/jdbc 33.077s, rt/jdbc/internal/pgwire 0.050s, rt/tx 34.145s)
```

## Step 2: Re-recording Round 1 fix fixtures, unchanged Round 1 tests, and model probe

```sh
SCRATCH="$(scratch-root)/jago-review-jdbc-r2-step2"
mkdir -p "$SCRATCH/gradle-home" "$SCRATCH/gradle-cache" "$SCRATCH/build" "$SCRATCH/rerecorded-3.5"
cp -R rt/jdbc/testdata/recorder "$SCRATCH/recorder"

JAVA_HOME="$(/usr/libexec/java_home -v 21)" \
GRADLE_USER_HOME="$SCRATCH/gradle-home" \
gradle -q --console=plain --no-daemon \
  -p "$SCRATCH/recorder" \
  -PrecorderBuildDir="$SCRATCH/build" \
  --project-cache-dir "$SCRATCH/gradle-cache" \
  -PspringBootVersion=3.5.16 \
  bootJar recordedVersions

# Re-recorded 21 round-1-fix fixtures against jago-review labeled postgres:16 container and diffed via harness.Diff:
# 21/21 GENUINE (0 diffs)

# Ran unchanged round 1 tests in scratch copy $(scratch-root)/jago-review-jdbc-r2-r1unchanged:
# - TestReviewTxScenarios: 12/12 PASS (11.93s)
# - TestReviewJdbcTxTranslate & TestReviewJdbcTxTranslateWide: 0 diagnostics, go build PASS
# - TestReviewRefusalsAndConfigAudit: PASS
# - TestCompareAgainstRound1OriginalFixtures: 18/19 zero step/transcript/original-table diffs

# Ran maker's model probe on both Boot lines:
JAVA_HOME="$(/usr/libexec/java_home -v 21)" GOWORK=off go test -v -count=1 ./packs/probes/springjdbc/...
# PASS (733 modelled members of 112 classes on Spring Boot 3.5.16)
JAVA_HOME="$(/usr/libexec/java_home -v 21)" JAGO_JDBC_BOOT_LINE=4.2 GOWORK=off go test -v -count=1 ./packs/probes/springjdbc/...
# PASS (733 modelled members of 112 classes on Spring Boot 4.2.0)
```
