# Try a conversion

One operation, checked against the JVM. The checked run is

```sh
GOWORK=off go test -count=1 -timeout 20m -run '^TestSeedVerifiedReplay$' ./internal/build
```

It records the seed application on the JVM, generates Go, serves `GET /greeting` from Go and `GET /env` from Java, replays that build, and fails the replay when the greeting body changes. The time depends on what else the machine is doing, because most of it is JVM starts: on 16 cores it took 73 s at load average 35, 85 s at 110 and 134 s at 200. It was first reported as 54 s. JDK 21 and Gradle are required. Nothing here needs Docker.

`GET /greeting` is the operation that converts. `GET /env` stays on Java because it reads Spring's `Environment`. A client gets the same response headers Java sends. For a replay, `--jago.served-by-header=true` makes each converted handler set `X-Jago-Handler` to its method key: the recording then shows which requests Go served (a proxied response does not have it), and the suite names the header in `ignoreResponseHeaders`. It is off by default, because the method key is internal. A replay with it on and a suite that does not ignore the header fails.

The build identity covers the running `jago` binary (every source and embedded file it was compiled from, its toolchain and dependency versions), the jar, each compile class-path entry's name and content, and the other inputs in [docs/design/generator.md](design/generator.md). Adding oracle evidence does not change it. Rebuilding `jago` after editing any of its sources does (`TestEditedConverterHasAnotherBuildIdentity`), as does a dependency with the same file name and other bytes. The classpath file lists absolute paths; an entry that is relative, missing or unreadable stops the build.

## Commands

`ROOT` is the jago checkout. `WORK` is an empty directory. The seed's condition assertion is honoured only with a passing oracle report of this build's identity, accepted by a reviewer other than the decision's author. The first build is `-provisional` so there is a binary to replay. The report's identity matches the second build, which omits `-provisional`.

```sh
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export GOWORK=off
cd "$ROOT"
go build -o "$WORK/jago" ./cmd/jago
go build -o "$WORK/jago-oracle" ./oracle/cmd/jago-oracle

cd "$ROOT/internal/build/testdata/seedapp"
gradle -q --no-daemon bootJar printClasspath -PseedBuildDir="$WORK/seed-build" \
  --project-cache-dir "$WORK/gradle-project" -g "$WORK/gradle-home"
JAR="$WORK/seed-build/libs/seedapp-1.0.jar"

"$WORK/jago" witness -work "$WORK/witness" -config default -o "$WORK/facts/default.json" \
  "$JAR" --server.port=0

# Fingerprints come from the plan. Two questions: op:GET /env (keep-on-java)
# and condition:seed.config.ExclaimCondition (assertion, holds: true).
# Write them into $WORK/decisions.yaml. Author and reviewer must differ.
```

`jago.yaml` names the jar, `$ROOT/internal/build/testdata/seedapp/src/main/java`, the classpath file `$WORK/seed-build/classpath.txt`, release 17, `external_code: [none]`, one reference configuration `default` with args `[--server.port=0]`, the decisions file, an output directory, `go_module: example.com/seed`, and the facts directory.

The suite (`suite.yaml`) is two cases, `GET /greeting` and `GET /env`, each expecting status 200, with `ignoreResponseHeaders: [X-Jago-Handler]`. The JVM stand is `java -jar` on `${HTTP_PORT}`. The Go stand is `jago hybrid` with a clean environment (`env -i HOME TMPDIR PATH`), because the runtime refuses a property it does not know. Do not pass `--server.address`: `jago hybrid` sets it, and a second copy makes Spring see `127.0.0.1,127.0.0.1`.

```sh
"$WORK/jago" build -provisional "$WORK/jago.yaml"          # prints the build identity
"$WORK/jago-oracle" record --suite "$WORK/suite.yaml" --stand "$WORK/stand-jvm.yaml" --out "$WORK/ref"
"$WORK/jago-oracle" noise  --suite "$WORK/suite.yaml" --stand "$WORK/stand-jvm.yaml" --ref "$WORK/ref" --out "$WORK/noise.json" --controls 1
"$WORK/jago-oracle" replay --suite "$WORK/suite.yaml" --stand "$WORK/stand-go.yaml" --ref "$WORK/ref" \
  --noise "$WORK/noise.json" --report "$WORK/report.json" --repeat=false
```

`--repeat=false` is enough here: the seed's responses have no generated values. Put the report's sha256 and `candidate_identity` on the condition's `evidence`, with a reviewer other than the decision's author. Build again without `-provisional`. The identity does not change, and `REGION.md` does not say provisional. Replay that binary with `--jago.served-by-header=true` after the `--` of the Go stand's `jago hybrid` command. Its recording has `X-Jago-Handler` on `/greeting` and not on `/env`.

Changing the greeting body and replaying fails the greeting case on the HTTP body. `/env` still passes. The test does this with a proxy in front of the same binary.

## One operation of spring-petclinic-rest

Not verified. On this tree, with the census checkout at `476026ae` under `/Volumes/Storage/worktrees/jago-census` and the decisions in [pilots/petclinic-rest/decisions.yaml](../pilots/petclinic-rest/decisions.yaml):

```sh
export JAGO_INPUTS=/Volumes/Storage/worktrees/jago-census
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
"$WORK/jago" build -inputs "$JAGO_INPUTS" "$ROOT/pilots/petclinic-rest/jago.yaml"
```

Exit 3. No Go is written. The plan's three operations (`GET /api/owners`, `POST /api/owners`, `POST /api/owners/{ownerId}/pets/{petId}/visits`) would be on the Go lane: every unit in each closure is supported. Sixteen participant assertions have no oracle evidence, so they are not honoured. Each one offers only `keep-on-java` or `assertion`, and each affects all three operations. `keep-on-java` sends those operations back to Java. An assertion needs a passing replay of this build covering all three, accepted by a reviewer other than the author. That replay does not exist for this identity.
