# T4 round-3 review seeds

Independent of the round-1 and round-2 seeds. Sources are the input.
Built jars and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic. Extract its nested Spring jars into the
scratch directory.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r3-*`. Remove that directory when the run is finished.

`src/lib` is a dependency jar. `src/app` is the Boot application.
`Chosen` is named by `Picker.selectImports`. `Coincidence` is named
only by a string that is not a selector return. `Chain` is named only
by a string inside `Coincidence`. `Outer.Inner` is the inner class.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r3-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
petjar=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
rm -rf "$dest"
mkdir -p "$dest/lib" "$dest/extract" "$dest/app-classes" "$dest/lib-classes"
(
  cd "$dest/extract"
  jar xf "$petjar" \
    BOOT-INF/lib/spring-beans-7.1.0.jar \
    BOOT-INF/lib/spring-boot-autoconfigure-4.2.0.jar \
    BOOT-INF/lib/spring-context-7.1.0.jar \
    BOOT-INF/lib/spring-core-7.1.0.jar
)
cp "$dest/extract"/BOOT-INF/lib/*.jar "$dest/lib/"
cp="$dest/lib/spring-beans-7.1.0.jar:$dest/lib/spring-boot-autoconfigure-4.2.0.jar:$dest/lib/spring-context-7.1.0.jar:$dest/lib/spring-core-7.1.0.jar"
"$JAVA_HOME/bin/javac" --release 21 -g -cp "$cp" -d "$dest/lib-classes" \
  $(find docs/reviews/T4-round3/src/lib -name '*.java')
# SymbolLookup is annotated PreviewFeature on this JDK, so the app
# compile needs --enable-preview. The library compile does not.
"$JAVA_HOME/bin/javac" --release 21 --enable-preview -g -cp "$cp:$dest/lib-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4-round3/src/app -name '*.java')
jar cf "$dest/revlib.jar" -C "$dest/lib-classes" .
mkdir -p "$dest/boot/BOOT-INF/classes" "$dest/boot/BOOT-INF/lib"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp "$dest/revlib.jar" "$dest/boot/BOOT-INF/lib/"
jar cf "$dest/round3.jar" -C "$dest/boot" .
```

## Sweep

```bash
cd "$repo"
GOWORK=off go build -o bin/jago ./cmd/jago
bin/jago sweep -o "$dest/round3.json" "$dest/round3.jar"
```
