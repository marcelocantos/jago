# Round 2 review commands (`rt/config`)

All commands were run from the repository root with `GOWORK=off`, JDK 21 (`/usr/libexec/java_home -v 21`, Temurin 21), and Spring Boot 4.2.0 extracted from `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`. All scratch directories were created under `$(scratch-root)/jago-review-config2-*` and deleted upon completion.

## 1. Vet and test `rt/config` and its recorder

```sh
GOWORK=off go vet ./rt/config/... && GOWORK=off go test -count=1 ./rt/config/... && GOWORK=off go vet ./rt/config/testdata/recorder
```

## 2. Re-run Round 1's runner on Round 1's 53 cases

```sh
GOWORK=off go run docs/reviews/rt-config/runner.go docs/reviews/rt-config/fixtures
```

## 3. Fixture authenticity verification (32 post-Round-1 fixtures)

Copied 32 fixtures added since commit `539e11c` into `$(scratch-root)/jago-review-config2-auth/fixtures/`, deleted `expected.json` and `command.txt` in the copy, ran `rt/config/testdata/recorder` against real Spring Boot 4.2.0, and diffed `expected.json` and `command.txt` byte-for-byte against `rt/config/testdata/fixtures/`:

```sh
SR="$(scratch-root)"
WORK="$SR/jago-review-config2-auth"
rm -rf "$WORK" && mkdir -p "$WORK/fixtures" "$WORK/rec"
JAVA="$(/usr/libexec/java_home -v 21)/bin/java"
JAR="/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"

CASES=(
  bootstrap-placeholder-additional-location
  bootstrap-placeholder-on-profile-from-file
  bootstrap-placeholder-profile-file-key
  bootstrap-spelling-config-additional-camel
  bootstrap-spelling-profiles-bracketed-last
  config-import-in-inactive-document
  config-location-empty-and-additional
  config-location-unknown-scheme-optional
  config-name-empty
  error-legacy-profiles-indexed
  error-profile-name-in-group
  error-yaml-float-underscore-dot
  json-number-boundaries
  legacy-profiles-in-env
  lookup-same-source-spellings-hash-order
  on-profile-indexed-properties
  on-profile-shape-list-dev-and-empty
  profile-active-yaml-empty-list-masks-lower
  profile-default-empty
  profile-group-yaml-bracket-key
  properties-divider-after-continuation
  properties-key-surrogates-and-escapes
  random-escaped-placeholder
  rev-16-placeholder-in-group-and-on-profile
  rev-29-profile-group-special-names
  unsupported-cloud-platform-with-on-profile-active
  unsupported-config-import-active-on-profile-doc
  unsupported-random-in-profile-include
  yaml-aliases-51
  yaml-nesting-block-51
  yaml-scalar-boundaries
  yaml-tag-omap-nested
)

for c in "${CASES[@]}"; do
  cp -R "rt/config/testdata/fixtures/$c" "$WORK/fixtures/$c"
  rm -f "$WORK/fixtures/$c/expected.json" "$WORK/fixtures/$c/command.txt"
done

GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures "$WORK/fixtures" -jar "$JAR" -java "$JAVA" -work "$WORK/rec" "${CASES[@]}"

for c in "${CASES[@]}"; do
  diff -u "rt/config/testdata/fixtures/$c/expected.json" "$WORK/fixtures/$c/expected.json"
  diff -u "rt/config/testdata/fixtures/$c/command.txt" "$WORK/fixtures/$c/command.txt"
done
rm -rf "$WORK"
```

Result: `TOTAL_CASES=32 TOTAL_DIFFS=0`.

## 4. Record all 60 Round 2 cases from real Spring Boot 4.2.0

```sh
SR="$(scratch-root)"
WORK="$SR/jago-review-config2-rec"
JAVA="$(/usr/libexec/java_home -v 21)/bin/java"
JAR="/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"

GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures docs/reviews/rt-config-round2/fixtures \
  -jar "$JAR" -java "$JAVA" -work "$WORK"
rm -rf "$WORK"
```

## 5. Run Go `rt/config` against all 60 Round 2 cases (subprocess-isolated)

```sh
SR="$(scratch-root)"
BIN="$SR/jago-review-config2-bin"
rm -rf "$BIN" && mkdir -p "$BIN"
GOWORK=off go build -o "$BIN/runner" docs/reviews/rt-config-round2/runner.go
"$BIN/runner" -isolate docs/reviews/rt-config-round2/fixtures > docs/reviews/rt-config-round2/results.txt
rm -rf "$BIN"
```

## 6. Probe Spring Boot 4.2.0 history-dependent "last mapping" cache

Booted fresh `SpringApplication` instances in `$(scratch-root)/jago-review-config2-hist` against an `application.yml` containing `app.timeout-ms: 5000`, `app.timeoutMs: 1000`, `app.retry-count: 10`, `app.retryCount: 3`, `app.max-pool-size: 5`, `app.max-poolsize: 20` and compared `env.getProperty(...)` and `Binder.get(env).bind("app", ...)` across read orders (Runs A–F; recorded in `docs/reviews/rt-config-review-round2.md` §5).
