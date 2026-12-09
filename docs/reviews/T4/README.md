# T4 review seeds

Independent seeds for the decision-point sweep review. The sources are
the input. Built jars and class files stay out of git.

`modelcheck.go` carries `//go:build t4review`, so `go test ./...` skips
this directory. `go test ./docs/reviews/T4` fails with "build constraints
exclude all Go files". Run it with `-tags t4review`, as below.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
PetClinic (do not modify it): commit `1a87d2987d2cb7bd4247859db286b068cad1c40c`
at `/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic`, jar
`target/spring-petclinic-4.0.0-SNAPSHOT.jar`.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4-*`. Remove that directory when the run is finished.

## Build the seed jar

The application is a Boot layout. `src/lib` is a dependency jar the
application reaches through `rev.seed.AppEntry`. Compile both against
the Spring jars nested in the PetClinic artifact.

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
pet=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic
rm -rf "$dest"
mkdir -p "$dest/lib" "$dest/app-classes" "$dest/lib-classes"
cd "$pet"
jar xf target/spring-petclinic-4.0.0-SNAPSHOT.jar \
  BOOT-INF/lib/spring-beans-7.1.0.jar \
  BOOT-INF/lib/spring-boot-autoconfigure-4.2.0.jar \
  BOOT-INF/lib/spring-context-7.1.0.jar \
  BOOT-INF/lib/spring-core-7.1.0.jar
cp BOOT-INF/lib/*.jar "$dest/lib/"
cd "$repo"
cp="$dest/lib/spring-beans-7.1.0.jar:$dest/lib/spring-boot-autoconfigure-4.2.0.jar:$dest/lib/spring-context-7.1.0.jar:$dest/lib/spring-core-7.1.0.jar"
"$JAVA_HOME/bin/javac" --release 21 -g -cp "$cp" -d "$dest/lib-classes" \
  $(find docs/reviews/T4/src/lib -name '*.java')
"$JAVA_HOME/bin/javac" --release 21 -g -cp "$cp:$dest/lib-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4/src/app -name '*.java')
cp -R docs/reviews/T4/src/app/META-INF "$dest/app-classes/"
cp -R docs/reviews/T4/src/lib/META-INF "$dest/lib-classes/"
jar cf "$dest/revlib.jar" -C "$dest/lib-classes" .
mkdir -p "$dest/boot/BOOT-INF/classes" "$dest/boot/BOOT-INF/lib"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp "$dest/revlib.jar" "$dest/boot/BOOT-INF/lib/"
jar cf "$dest/review-seeds.jar" -C "$dest/boot" .
```

`trimWhitespace` is deprecated in this Spring version. javac prints a
note and still writes the class.

## Sweep

```bash
cd /Users/marcelo/work/github.com/marcelocantos/jago
GOWORK=off go build -o bin/jago ./cmd/jago
bin/jago sweep -o "$dest/seed.json" "$dest/review-seeds.jar"
bin/jago sweep -o "$dest/pet.json" \
  /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
```

Two runs of one jar, including from different working directories, are
byte-identical. Passing extra jars changes only
`summary.dependency_jars`. Their order does not change the bytes, and
a `META-INF/spring.factories` inside an otherwise unreferenced
dependency jar does not add a participant.

## Partial model

`modelcheck.go` models three types and leaves other members of those
types unmodelled. It does not edit `packs/`.

```bash
GOWORK=off go run -tags t4review ./docs/reviews/T4/modelcheck.go \
  "$dest/review-seeds.jar"
```

Modelled: `Assert.notNull(Object, String)` with no dynamic argument;
`ClassUtils.forName` and `resolveClassName` with `dynamic: [0]`;
`StringUtils.trimWhitespace` with `dynamic: [0]`.
Left unmodelled on purpose: `Assert.isTrue`, `Assert.notNull(Object, Supplier)`,
`ClassUtils.isPresent`, `StringUtils.hasText`, and every other framework type.

## PetClinic jdeps recount

Same command as `docs/research/probes/petclinic-seam.sh`:

```bash
cd /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic
"$JAVA_HOME/bin/jdeps" -verbose:class -cp target/classes \
  --ignore-missing-deps target/classes >"$dest/jdeps.txt"
```

A class edge is a line matching `^\s+(\S+\.\S+)\s+->\s+(\S+)\s+`.
Header lines such as `classes -> java.base` have no dot in the source
and drop out. The parsed sets from the review run are
`petclinic-jdeps-framework.txt` (81) and `petclinic-jdeps-jdk.txt` (40).
