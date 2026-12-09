# T5 review corpus

Sources and commands for [the T5 review](../T5-review.md). No jars, class
files, or exported trees belong here. Scratch output goes under the
directory `scratch-root` prints, in a directory named `jago-review-t5`,
and is removed when the review is finished.

The numbers in the review were produced on 2026-12-10 with JDK 21
(`/usr/libexec/java_home -v 21`, Temurin) and `GOWORK=off` on every
`go` command. `jago` was `GOWORK=off go build -o bin/jago ./cmd/jago`
from the repository root.

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
ROOT="$(scratch-root)"
SCR="$ROOT/jago-review-t5"
mkdir -p "$SCR"
```

PetClinic is the existing tree at
`/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic`, commit
`1a87d2987d2cb7bd4247859db286b068cad1c40c`. Do not write into it.
Classpath file: `/Volumes/Storage/worktrees/jago-petclinic/cp.txt`.
Jar: `target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

## Maker's annotation-processor test

`make frontend-apt-test` downloads Lombok 1.18.40 and MapStruct 1.6.3
into `$(scratch-root)/jago-apt-libs` and runs
`go test ./internal/frontend/`. Observed: `ok ... 1.491s`.

## Review corpus

Classpath, one line, colon-separated:

- slf4j-api 2.0.17 (`https://repo1.maven.org/maven2/org/slf4j/slf4j-api/2.0.17/slf4j-api-2.0.17.jar`)
- `$ROOT/jago-apt-libs/lombok.jar`
- `$ROOT/jago-apt-libs/mapstruct.jar`
- `$ROOT/jago-apt-libs/mapstruct-processor.jar`

`@Data @Builder @Slf4j @RequiredArgsConstructor` on `LombokPerson` does
not compile: `@Builder` needs a constructor that covers `age`.
`@AllArgsConstructor` is on the source for that reason. The four
annotations named in the review brief are still present.

Compile every source except `src/bad`, `src/mod`, and `src/onlysource`
into `$SCR/classes` (`javac -encoding UTF-8 -cp "$CP" -d "$SCR/classes"`),
then `jar cf "$SCR/app.jar" -C "$SCR/classes" .`.

Front end, from the repository root:

```bash
bin/jago frontend -o "$SCR/trees" -work "$SCR/fe-work" \
  -classpath-file "$SCR/cp.txt" \
  docs/reviews/T5/src/ann docs/reviews/T5/src/demo \
  docs/reviews/T5/src/gap docs/reviews/T5/src/stress
```

Observed summary: 18 units, 1745 expressions, 1745 typed, 152 calls,
152 resolved, `unresolved` empty.

Independent walk. `Scan.java` is a second javac task (`-proc:full`)
with its own parent chains. It is not the plugin.

```bash
javac -encoding UTF-8 -d "$SCR/scan" docs/reviews/T5/tools/Scan.java
find docs/reviews/T5/src -name '*.java' \
  ! -path '*/bad/*' ! -path '*/mod/*' ! -path '*/onlysource/*' \
  > "$SCR/sources.list"
java -cp "$SCR/scan" Scan --cp-file "$SCR/cp.txt" \
  --sources "$SCR/sources.list" --classes "$SCR/scan-classes" \
  --out "$SCR/scan.tsv"
python3 docs/reviews/T5/tools/compare.py "$SCR/scan.tsv" "$SCR/trees"
```

Pass `--classes`. Without it, javac writes `.class` files beside the
sources. The PetClinic scan that produced the review's TSV did not
pass `--classes`; the 25 `.class` files it left under PetClinic
`src/main/java` were deleted afterwards. The TSV does not depend on
the class-output directory.

`compare.py`'s "nested (`$` files)" section is not evidence. This
export has no separate `$` JSON files; inner classes live in the outer
unit, and that section therefore compares the whole scan with an empty
plugin set. Use the "primary" section.

Model of the same jar:

```bash
bin/jago model -work "$SCR/model-work" -classpath-file "$SCR/cp.txt" \
  "$SCR/app.jar" \
  docs/reviews/T5/src/ann docs/reviews/T5/src/demo \
  docs/reviews/T5/src/gap docs/reviews/T5/src/stress
```

Constants against the class file: `javap -v -p -c` on
`$SCR/classes/stress/Constants.class` and `Stress.class`.

The attachment probe is `tools/dump.go.txt`. It is not a `.go` file
because `go test ./...` would compile a `package main` under this
module. To re-run it, copy it to `docs/reviews/T5/tools/dump.go`, run
`GOWORK=off go run ./docs/reviews/T5/tools/dump.go <jar> <trees-dir>`
(pass `-` when there are no trees), and delete the `.go` copy before
committing.

## PetClinic

```bash
PC=/Volumes/Storage/worktrees/jago-petclinic
bin/jago model -work "$SCR/pc-work" -classpath-file "$PC/cp.txt" \
  "$PC/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar" \
  "$PC/spring-petclinic/src/main/java"
```

The scan list is the 25 `.java` files that are not `package-info.java`.
Same `Scan` invocation as above, with `--cp-file "$PC/cp.txt"`,
`--classes` pointed at scratch, and `--sources` that list. Then
`compare.py` against `$SCR/pc-work/trees`.

## Criterion 4 cases

Each of these is a separate `jago frontend` or `jago model` run. The
review records the exit status and the diagnostic text.

- `src/bad/Broken.java` alone. javac cannot compile it.
- `src/bad/MissingDep.java` alone. The imported package is not on the class path.
- The stress jar, with source roots `src/stress` and `src/onlysource` only. `onlysource` contains `gap.OnlyInSource`, which is not in the jar. `gap.OnlyInJar` is in the jar and not in those roots.
- `variants/MismatchV1.java` renamed to `Mismatch.java` for the jar, and `variants/MismatchV2.java` renamed the same way for the later source root (the public class is `Mismatch`). Same pair for `RecordMismatch` / `RecordMismatchV2`.
- A jar containing `gap.InBoth` plus a `Trash.class` whose bytes are the text `not a class`.
- `src/mod` compiled as a module (`javac` of `module-info.java` and `stress/mod/ModClass.java`), then `jago frontend` on `src/mod`, then `jago model` on that jar with no sources.

## Determinism

Run `jago frontend` twice, on the same sources and classpath, with
distinct `-o` and `-work` directories. `diff -rq` the two tree
directories.
