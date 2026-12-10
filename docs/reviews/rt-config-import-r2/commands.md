# Re-running the round-2 import review

The scenario list is [pre-run.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/pre-run.md) (commit `2bf89103`). Do not change it to chase a result. The generator is [gen/main.go](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/gen/main.go). It writes `fixtures/` and, beside that directory, [absolute-paths.json](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/absolute-paths.json). Regenerating overwrites fixture files, including the absolute paths in r2-29 and r2-36d. The recordings already in `fixtures/` are the ones this review compared.

Java was Temurin 21 at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home` (`/usr/libexec/java_home -v 21`). Boot 4.2.0 came from the petclinic jar. Boot 4.1.3's jars were copied by the recorder's `boot-4.1` Gradle build into the scratch directory.

`scratch-root` printed `/Volumes/Storage/worktrees`. The scratch directory was `/Volumes/Storage/worktrees/jago-review-config-import-r2` (private `.gradle` and `.gradle-project`, `boot-4.1/lib` with 96 jars, `rec-420`, `rec-413`, `gocache`, `gomodcache`, `replay`). It is removed at the end of the review. Rebuild it under whatever `scratch-root` prints that day.

The review built and recorded from a worktree at `69e017f8` (`/Volumes/Storage/worktrees/jago-review-config-import-r1`). That worktree is removed at the end of the review. `rt/config` there matched this checkout (`git diff 69e017f8 HEAD -- rt/config` was empty). To rerun, add a worktree of `69e017f8` under `scratch-root` and use it as `FROZEN` below. Every `go` command uses `GOWORK=off`.

## Record

`chmod 000` the two secret files first. Restore `644` before committing.

```bash
root="$(scratch-root)/jago-review-config-import-r2"
FROZEN="$(scratch-root)/jago-review-config-import-r1"   # worktree of 69e017f8
fix=/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/fixtures
java=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/bin/java
chmod 000 \
  "$fix/r2-08-unreadable-mandatory/work/secret.properties" \
  "$fix/r2-09-unreadable-optional/work/secret.properties"

# Boot 4.1.3 libraries, once. Private Gradle cache inside the scratch directory.
mkdir -p "$root/boot-4.1"
cp "$FROZEN/rt/config/testdata/recorder/boot-4.1/build.gradle" \
  "$root/boot-4.1/build.gradle"
(cd "$root/boot-4.1" && \
  GRADLE_USER_HOME="$root/.gradle" \
  gradle -p "$root/boot-4.1" -g "$root/.gradle" \
    --project-cache-dir "$root/.gradle-project" copyLibs)

cd "$FROZEN"

# 4.2.0
GOWORK=off go run ./rt/config/testdata/recorder \
  -jar /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  -java "$java" \
  -work "$root/rec-420" \
  -fixtures "$fix" \
  -parallel 3 \
  -jvm '-XX:TieredStopAtLevel=1'

# 4.1.3
GOWORK=off go run ./rt/config/testdata/recorder \
  -lib "$root/boot-4.1/lib" -line 4.1.3 \
  -java "$java" \
  -work "$root/rec-413" \
  -fixtures "$fix" \
  -parallel 3 \
  -jvm '-XX:TieredStopAtLevel=1'
```

The recorder never reads an existing `expected*.json`. Both runs exited 0. `cmp` of `expected.json` against `expected-4.1.3.json` was 63 cases, 0 diffs.

## Replay

The runner lives in the repo. Run it from a tiny module whose `go.mod` replaces `github.com/marcelocantos/jago` with the frozen tree, so a commit on the shared checkout cannot move the code under the comparison.

```bash
root="$(scratch-root)/jago-review-config-import-r2"
FROZEN="$(scratch-root)/jago-review-config-import-r1"   # worktree of 69e017f8
fix=/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/fixtures
mkdir -p "$root/replay"
cp /Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/runner/main.go \
  "$root/replay/main.go"
cd "$root/replay"
go mod init reviewrun
go mod edit -go=1.27.4
go mod edit -replace "github.com/marcelocantos/jago=$FROZEN"
GOWORK=off GOPROXY=off go mod tidy   # or with the network, if the frozen module's sums are not cached
# keep the secret files mode 000
GOWORK=off go run . "$fix" \
  /Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-config-import-r2/results.json
```

`classpath_jar` cases are packed as a zip `fs.FS`. Other class paths are `os.DirFS`. That is deliberate: `TestFixtures` ignores `classpath_jar` and always uses `DirFS`.

This run printed, for each line: MATCH 53, MISMATCH 3 (`r2-08`, `r2-09`, `r2-34`), REFUSED BY NAME 7 (`r2-11`, `r2-22`, `r2-31b`, `r2-35d`, `r2-35e`, `r2-35h`, `r2-36a`). Exit 0.
