# T4 round-2 review seeds

Independent of the round-1 seeds and of the maker's tests. Sources are
the input. Built jars and class files stay out of git.

`modelcheck.go` and `stackemit.go` carry `//go:build t4review`. Run
each file on its own. `go test` of this directory does not build them.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r2-*`. Remove that directory when the run is finished.

`stackemit.go` writes `rev.r2.StackCases`. Its methods are the dup/swap
cases javac does not emit. The comment at the top of that file is the
bytecode and the mark each method should get. The class is parsed, not
run.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r2-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
pet=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic
rm -rf "$dest"
mkdir -p "$dest/lib" "$dest/app-classes/rev/r2" "$dest/lib-classes"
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
  $(find docs/reviews/T4-round2/src/lib -name '*.java')
"$JAVA_HOME/bin/javac" --release 21 -g -cp "$cp:$dest/lib-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4-round2/src/app -name '*.java')
GOWORK=off go run -tags t4review ./docs/reviews/T4-round2/stackemit.go \
  "$dest/app-classes/rev/r2/StackCases.class"
cp -R docs/reviews/T4-round2/src/app/META-INF "$dest/app-classes/"
cp -R docs/reviews/T4-round2/src/lib/META-INF "$dest/lib-classes/"
jar cf "$dest/revlib.jar" -C "$dest/lib-classes" .
mkdir -p "$dest/boot/BOOT-INF/classes" "$dest/boot/BOOT-INF/lib"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp "$dest/revlib.jar" "$dest/boot/BOOT-INF/lib/"
jar cf "$dest/round2.jar" -C "$dest/boot" .
```

## Sweep and the partial model

```bash
cd "$repo"
GOWORK=off go build -o bin/jago ./cmd/jago
bin/jago sweep -o "$dest/round2.json" "$dest/round2.jar"
GOWORK=off go run -tags t4review ./docs/reviews/T4-round2/modelcheck.go \
  "$dest/round2.jar"
```

The model marks `ReflectionUtils.findMethod` and `findField`,
`StringUtils.replace`, `split` and `delimitedListToStringArray`, and
`ClassUtils.addResourcePathToPackagePath`. The dynamic indexes are 1
or 2, never 0. `Assert` is left unmodelled. `packs/` is not edited.
