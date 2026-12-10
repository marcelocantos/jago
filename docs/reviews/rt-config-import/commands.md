# Commands run for `rt/config` `spring.config.import` review

Run from repository root (`/Users/marcelo/work/github.com/marcelocantos/jago`).
`GOWORK=off` used on every `go` command.
JDK 21: `$(/usr/libexec/java_home -v 21)` (`/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`).
Boot 4.2.0 source jar: `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.
Scratch directory: `$(scratch-root)/jago-review-config-import-work` (`/Volumes/Storage/worktrees/jago-review-config-import-work`), removed at the end of the review.

## Step 1: Maker's checks, diff audit, and fixture re-recording

```sh
git show --stat 95ed5e56
git show --stat 9d1e15db
git show --stat 90974ccd
git diff 95ed5e56~1 90974ccd --name-status -- rt/config/testdata/fixtures | grep -v 'rt/config/testdata/fixtures/imp-' | sort
GOWORK=off go vet ./rt/config/... && GOWORK=off go vet ./rt/config/testdata/recorder && GOWORK=off go test -count=1 ./rt/config/...
```

Boot 4.1.3 libraries resolved in scratch with private Gradle caches:

```sh
work="$(scratch-root)/jago-review-config-import-work"
mkdir -p "$work" && cp -R rt/config/testdata/recorder/boot-4.1/. "$work/boot-4.1"
cv -d -wait -label review-boot41-libs -- env JAVA_HOME="$(/usr/libexec/java_home -v 21)" \
  gradle --no-daemon --project-cache-dir "$work/.gradle-project" -g "$work/.gradle-user" \
  -p "$work/boot-4.1" copyLibs
```

Re-recording 48 committed fixtures (30 new `imp-*` fixtures across all 10 groups `a`–`k`, plus all 18 converted older refusal fixtures) on Boot 4.2.0 and Boot 4.1.3 into `"$work/rerecord"` and comparing byte for byte against `rt/config/testdata/fixtures/`:

```sh
GOWORK=off go build -o "$work/recorder" ./rt/config/testdata/recorder
cv -d -wait -label review-rerecord-420 -- env GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures "$work/rerecord" \
  -jar /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  -java "$(/usr/libexec/java_home -v 21)/bin/java" \
  -work "$work/rec420" -parallel 6 -jvm "-XX:TieredStopAtLevel=1 -XX:+UseSerialGC"
cv -d -wait -label review-rerecord-413 -- "$work/recorder" \
  -fixtures "$work/rerecord" \
  -lib "$work/boot-4.1/lib" -line 4.1.3 \
  -java "$(/usr/libexec/java_home -v 21)/bin/java" \
  -work "$work/rec413" -parallel 4 -jvm "-XX:TieredStopAtLevel=1 -XX:+UseSerialGC"
```

## Step 2: New adversarial scenarios (78 total: 73 static + 5 dynamic)

Pre-run list written in `docs/reviews/rt-config-import/scenarios.md` before recording or running.

```sh
GOWORK=off go run -tags jagoreview ./docs/reviews/rt-config-import/gen
cp -R docs/reviews/rt-config-import/fixtures "$work/new-fixtures"
# Recorded on both Boot 4.2.0 and Boot 4.1.3 via cv job review-new-73-both, then copied back and replayed:
GOWORK=off go run -tags jagoreview ./docs/reviews/rt-config-import/runner -fixtures docs/reviews/rt-config-import/fixtures
GOWORK=off go run -tags jagoreview ./docs/reviews/rt-config-import/probes \
  -lib420 "$work/rec420/lib" -lib413 "$work/boot-4.1/lib" \
  -java "$(/usr/libexec/java_home -v 21)/bin/java" \
  -javac "$(/usr/libexec/java_home -v 21)/bin/javac" \
  -work "$work/probes"
```

## Step 3: Residue audit

```sh
"$(/usr/libexec/java_home -v 21)/bin/javap" -c -p -cp "$work/rec420/lib/spring-boot-4.2.0.jar" \
  org.springframework.boot.context.config.StandardConfigDataResource
GOWORK=off go run -tags jagoreview ./docs/reviews/rt-config-import/residue \
  -lib420 "$work/rec420/lib" -lib413 "$work/boot-4.1/lib" \
  -java "$(/usr/libexec/java_home -v 21)/bin/java" \
  -work "$work/residue"
```

## Step 4: Caller build check

```sh
grep -rln '"github.com/marcelocantos/jago/rt/config"' --include='*.go' . | grep -v '^./rt/config' | sort
for pkg in ./cmd/jago ./internal/build ./rt/jdbc/jdbctest; do GOWORK=off go build "$pkg"; done
```
