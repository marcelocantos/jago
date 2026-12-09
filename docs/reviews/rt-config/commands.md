# Commands run for the `rt/config` review

All Go commands were run from the repository root with `GOWORK=off` and JDK 21 (`/usr/libexec/java_home -v 21`, Temurin 21.0.13.1). Scratch directories were created under `$(scratch-root)` (`/Volumes/Storage/worktrees`) and removed after the review.

## 1. Maker's checks

```bash
GOWORK=off go vet ./rt/config/... && GOWORK=off go test -v -count=1 ./rt/config/...
GOWORK=off go vet ./rt/config/testdata/recorder
```

## 2. Re-recording 20 existing fixtures (byte-for-byte check)

```bash
ROOT="$(scratch-root)"
WORK="$ROOT/jago-review-config-verify"
mkdir -p "$WORK/fixtures" "$WORK/rec-work"
JAVA="$(/usr/libexec/java_home -v 21)/bin/java"
GOWORK=off go build -o "$WORK/jago" ./cmd/jago

CASES=(
  application-info
  args-syntax
  config-location-wildcard
  env-relaxed-names
  error-profiles-active-in-profile-file
  json-types-and-precedence
  lookup-name-shapes
  matrix-names-profiles-locations
  multidoc-yaml-on-profile
  on-profile-expressions
  petclinic-default
  petclinic-profile-args-file
  placeholders-across-sources
  placeholders-escapes
  profile-group-nested
  properties-syntax-edges
  sub-precedence-and-shadow
  unsupported-config-import
  yaml-scalars-special
  yaml-structure-edges
)

for c in "${CASES[@]}"; do
  cp -R "rt/config/testdata/fixtures/$c" "$WORK/fixtures/$c"
  rm -f "$WORK/fixtures/$c/expected.json" "$WORK/fixtures/$c/command.txt"
done

GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures "$WORK/fixtures" \
  -jar /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  -jago "$WORK/jago" \
  -java "$JAVA" \
  -work "$WORK/rec-work" \
  "${CASES[@]}"

for c in "${CASES[@]}"; do
  cmp -s "rt/config/testdata/fixtures/$c/expected.json" "$WORK/fixtures/$c/expected.json"
  cmp -s "rt/config/testdata/fixtures/$c/command.txt" "$WORK/fixtures/$c/command.txt"
done
```

## 3. Recording the 53 new review cases from real Spring Boot 4.2

```bash
ROOT="$(scratch-root)"
WORK="$ROOT/jago-review-config-cases"
JAVA="$(/usr/libexec/java_home -v 21)/bin/java"
mkdir -p "$WORK/rec-work"

GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures docs/reviews/rt-config/fixtures \
  -jar /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  -java "$JAVA" \
  -work "$WORK/rec-work"
```

## 4. Running `rt/config` against the 53 new recorded cases

Using `docs/reviews/rt-config/runner.go` built in a scratch Go module referencing the local repository checkout:

```bash
ROOT="$(scratch-root)"
RUNNER="$ROOT/jago-review-config-runner"
mkdir -p "$RUNNER"
cp docs/reviews/rt-config/runner.go "$RUNNER/main.go"
cp go.sum "$RUNNER/go.sum"
cat > "$RUNNER/go.mod" <<EOF
module reviewrunner

go 1.24

require (
	github.com/marcelocantos/jago v0.0.0
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/marcelocantos/jago => $(pwd)
EOF
(cd "$RUNNER" && GOWORK=off go mod tidy && GOWORK=off go build -o "$RUNNER/runner" .)
"$RUNNER/runner" docs/reviews/rt-config/fixtures
```
