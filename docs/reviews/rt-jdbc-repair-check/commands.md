# Commands run

Date 11 December 2026, machine load average about 275 throughout. Tree under test: commit 6f62023e of
/Users/marcelo/work/github.com/marcelocantos/jago (master). No file in the reviewer's directory, in rt/ or in the
repository was edited; no adaptation was needed (see "Adaptations" at the end).

S = `$(scratch-root)/jago-jdbc-check` = /Volumes/Storage/worktrees/jago-jdbc-check. Scripts used are copied in raw/
(env.sh, step1.sh, step23.sh, step4.sh, docker-wrapper.sh, gen_results.py, summ.py).

Environment for every Go/Java command (raw/env.sh):

    export S=/Volumes/Storage/worktrees/jago-jdbc-check
    export PATH=$S/bin:$PATH          # S/bin/docker adds `--label jago-jdbc-check` to every `docker run` (raw/docker-wrapper.sh)
    export JAVA_HOME=$(/usr/libexec/java_home -v 21)   # Temurin 21 (/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home)
    export GOWORK=off
    export GOCACHE=$S/gocache
    export JAGO_JDBC_SCRATCH=$S/scratch
    export GRADLE_USER_HOME=$S/gradle
    unset JAGO_SKIP_DOCKER_TESTS JAGO_JDBC_WRITE_REFUSALS

JAGO_JDBC_BOOT_LINE is set per command below. Go 1.27.4 darwin/arm64. Docker is OrbStack; PostgreSQL is postgres:16.
Containers the harness starts carry its own label `jago-jdbc` plus `jago-jdbc-check` from the wrapper (TestRoundThree
adds `jago-review-jdbc-r3` itself).

## 0. Setup (not timed; each took seconds)

    mkdir -p $S/bin $S/gradle $S/gocache $S/scratch $S/out
    for c in stock matrix; do mkdir -p $S/$c; git -C /Users/marcelo/work/github.com/marcelocantos/jago archive 6f62023e | tar -x -C $S/$c; done
    rm -rf $S/stock/corpus $S/matrix/corpus          # corpus never used; corpus/sealed never read
    (wrote $S/bin/docker, $S/env.sh and the step scripts)

Exit status 0 for every line above. Two copies: `$S/stock` (unmodified, step 1) and `$S/matrix` (prepared, steps 2-4).

## 1. Stock suites (copy `$S/stock`), one cv job per line, run in the foreground and waited for

    cd $S/stock; JAGO_JDBC_BOOT_LINE=<line> go test -json -count=1 ./rt/jdbc/... ./rt/tx/... > raw/step1-<line>.json   (raw/step1.sh)

| line | cv job | exit status | wall time | raw output |
|---|---|---|---|---|
| 3.5 | 1750 | 0 | 103 s | raw/step1-3.5.json (plain text: raw/step1-3.5.txt, status raw/step1-3.5.status) |
| 4.2 | 1752 | 0 | 105 s | raw/step1-4.2.json (plain text: raw/step1-4.2.txt, status raw/step1-4.2.status) |

## 2. prepare.py (copy `$S/matrix`)

    cd $S/matrix; python3 docs/reviews/rt-jdbc-round3/prepare.py "$PWD"       exit 0, 0.07 s
    (no Java regeneration; the gzip files under docs/reviews/rt-jdbc-round3/fixtures were unpacked as shipped)

It applied cleanly to 6f62023e. Differences from the stock copy afterwards: PoolAndSync.java and TxAndKeys.java added,
AllScenarios.java registered them, binary-matrix.json got the audit- types from types.json, and the 11
r3-binary-matrix-audit-*.json fixtures per line were unpacked. schema.sql already had `CREATE EXTENSION IF NOT EXISTS
hstore;` so prepare.py did not change it.

## 3. Matrix replay and TestRoundThree (copy `$S/matrix`), one cv job per line (raw/step23.sh)

    cd $S/matrix; JAGO_JDBC_BOOT_LINE=<line> JAGO_JDBC_ONLY=matrix-audit- go test -json -count=1 ./rt/jdbc -run '^TestFixtures$'
    cd $S/matrix; JAGO_JDBC_BOOT_LINE=<line> go test -json -count=1 -tags jagoreview ./docs/reviews/rt-jdbc-round3 -run 'TestRoundThree|TestJpaOpenInViewBoundary'

| line | cv job | step | exit status | wall time | raw output |
|---|---|---|---|---|---|
| 3.5 | 1754 | matrix replay | 0 | 10 s | raw/step2-matrix-3.5.json (.txt, .status) |
| 3.5 | 1754 | TestRoundThree, TestJpaOpenInViewBoundary | 1 | 48 s | raw/step3-round3-3.5.json (.txt, .status) |
| 4.2 | 1756 | matrix replay | 0 | 6 s | raw/step2-matrix-4.2.json (.txt, .status) |
| 4.2 | 1756 | TestRoundThree, TestJpaOpenInViewBoundary | 1 | 48 s | raw/step3-round3-4.2.json (.txt, .status) |

Exit status 1 of the second command is the failing subtest `TestRoundThree/jdbc/audit-point-projection` (and so its parent
TestRoundThree); see results.md.

## 4. Configuration trials (copy `$S/matrix`)

Classpath, compile and executable build (foreground, not timed; each completed within one tool call):

    gradle -q --no-daemon -p $S/matrix/rt/jdbc/testdata/recorder -PrecorderBuildDir=$S/cfg/build-<line> \
        --project-cache-dir $S/cfg/pc-<line> -PspringBootVersion=<3.5.16|4.2.0> probeClasspath > raw/step4-gradle-<line>.txt     exit 0 (both)
    CP=$(grep '^@@classpath ' raw/step4-gradle-<line>.txt | sed 's/^@@classpath //' | paste -sd: -)   # raw/step4-javaclasspath-<line>.txt
    cd $S/matrix/docs/reviews/rt-jdbc-round3; javac -cp "$CP" -d $S/cfg/classes-<line> ConfigProbe.java                       exit 0 (both)
    cd $S/matrix; go test -c -tags jagoreview -o $S/cfg/config-probe ./docs/reviews/rt-jdbc-round3                              exit 0

The gradle command was the driver's own invocation (rt/jdbc/testdata/recorder/driver/main.go) with the task changed to
probeClasspath, as the README says; Gradle is /opt/homebrew/bin/gradle.

PostgreSQL for the trials, labelled `jago-jdbc-check`, on a free loopback port:

    docker run -d --rm --name jago-jdbc-check-pg -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=fixture -e POSTGRES_USER=postgres postgres:16   # via the wrapper; port 33981

Trials, one cv job per line (raw/step4.sh): run in `$S/matrix/docs/reviews/rt-jdbc-round3`, with
JAGO_JDBC_BOOT_LINE=<line> and the Java classpath = `$S/cfg/classes-<line>:` + the probeClasspath joined path:

    python3 config_trials.py 127.0.0.1:33981 "$CP" $S/cfg/config-probe > raw/step4-config-<line>.tsv

| line | cv job | exit status | wall time | raw output |
|---|---|---|---|---|
| 3.5 | 1758 | 0 | 92 s | raw/step4-config-3.5.tsv (.status, .stderr empty) |
| 4.2 | 1759 | 0 | 105 s | raw/step4-config-4.2.tsv (.status, .stderr empty) |

Each TSV record is `name<TAB>java result<TAB>go result`. A Go-side error is printed by the script with a multi-line
`ERROR ...` value, so one record can span several lines of the file.

## 5. Results and cleanup

    cd docs/reviews/rt-jdbc-repair-check; python3 raw/gen_results.py > (the case tables in results.md)
    docker rm -f jago-jdbc-check-pg; docker ps -a --filter label=jago-jdbc-check (empty afterwards)
    rm -rf $S

Not run (not requested): README step 1's `-tags jagoreview` round-2 packages and mask_trials.py, steps 5 and 6,
model_live42.py, and regeneration of any fixture from Java.

## Adaptations

None. prepare.py and every step applied to 6f62023e without change, so no diff file exists.
